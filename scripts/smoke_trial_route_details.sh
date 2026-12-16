#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
python3 - "$repo_root" <<'PY'
import base64
import json
import os
import re
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from contextlib import ExitStack
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


repo_root = Path(sys.argv[1]).resolve()
primary = "primary-provider"
backup = "backup-provider"
models = {
    primary: ("preferred", "primary-upstream-model"),
    backup: ("backup", "backup-upstream-model"),
}
api_keys = {primary: "trial-primary-key", backup: "trial-backup-key"}
diagnostic_header = "X-Gateway-Trial-Route-Details"
scenario_text = {
    "direct": "TRIAL_ROUTE_DIRECT_MARKER",
    "fallback": "TRIAL_ROUTE_FALLBACK_MARKER",
    "all-fail": "TRIAL_ROUTE_ALL_FAIL_MARKER",
}
response_delay = 0.05
received = []
received_lock = threading.Lock()


class Upstream(BaseHTTPRequestHandler):
    def do_POST(self):
        started = time.monotonic()
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        prompt = body["messages"][-1]["content"]
        scenario = next((name for name, marker in scenario_text.items() if marker in prompt), "unknown")
        provider = self.server.provider
        if scenario == "direct":
            status = 200 if provider == primary else 599
        elif scenario == "fallback":
            status = 503 if provider == primary else 200
        elif scenario == "all-fail":
            status = 503 if provider == primary else 429
        else:
            status = 400
        auth_ok = self.headers.get("Authorization") == f"Bearer {api_keys[provider]}"
        time.sleep(response_delay)
        if status == 200 and auth_ok:
            response_body = {
                "id": "chatcmpl-trial-smoke",
                "object": "chat.completion",
                "model": body.get("model", ""),
                "choices": [{"index": 0, "finish_reason": "stop", "message": {
                    "role": "assistant", "content": f"controlled success from {provider}",
                }}],
                "usage": {"prompt_tokens": 2, "completion_tokens": 2, "total_tokens": 4},
            }
        else:
            response_body = {"error": {"message": "controlled upstream failure"}}
            if not auth_ok:
                status = 401
        payload = json.dumps(response_body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)
        observed_ms = int((time.monotonic() - started) * 1000)
        with received_lock:
            received.append({
                "provider": provider,
                "scenario": scenario,
                "method": self.command,
                "path": self.path,
                "model": body.get("model", ""),
                "status_code": status,
                "duration_ms": observed_ms,
                "auth_ok": auth_ok,
            })

    def log_message(self, *_):
        pass


def decode_attempts(response):
    encoded = response.headers.get(diagnostic_header)
    assert encoded, f"response is missing {diagnostic_header}"
    unpadded = encoded.rstrip("=")
    assert re.fullmatch(r"[A-Za-z0-9_-]+", unpadded), "diagnostic header is not base64url"
    try:
        raw = base64.urlsafe_b64decode(unpadded + "=" * (-len(unpadded) % 4))
        attempts = json.loads(raw)
    except (ValueError, json.JSONDecodeError) as error:
        raise AssertionError(f"diagnostic header is not base64url JSON: {error}") from error
    assert isinstance(attempts, list), "diagnostic JSON must be an array"
    return attempts


def assert_result(value, expected_success):
    successes = {"completed", "success", "succeeded", "ok"}
    failures = {"failed", "failure", "error"}
    accepted = successes if expected_success else failures
    assert isinstance(value, str) and value.lower() in accepted, (
        f"attempt result {value!r} does not match upstream outcome"
    )


def check_scenario(http, gateway_url, name, route, expected_gateway_status):
    marker = scenario_text[name]
    body = {
        "model": models[primary][0],
        "messages": [{"role": "user", "content": marker}],
        "stream": False,
    }
    request = urllib.request.Request(
        gateway_url + "/v1/chat/completions",
        data=json.dumps(body).encode("utf-8"),
        headers={
            "Content-Type": "application/json",
            "X-Gateway-Trial-Diagnostics": "1",
        },
        method="POST",
    )
    start_index = len(received)
    try:
        response = http.open(request, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    response_body = response.read()
    gateway_status = response.getcode()
    assert gateway_status == expected_gateway_status, (
        f"{name}: gateway returned HTTP {gateway_status}, expected {expected_gateway_status}: "
        f"{response_body[:300]!r}"
    )
    attempts = decode_attempts(response)
    actual_upstream = received[start_index:]
    expected_upstream = [
        {
            "provider": provider,
            "scenario": name,
            "method": "POST",
            "path": "/v1/chat/completions",
            "model": models[provider][1],
            "status_code": status,
        }
        for provider, status in route
    ]
    actual_projection = [
        {key: record[key] for key in expected_upstream[0]}
        for record in actual_upstream
    ]
    assert actual_projection == expected_upstream, (
        f"{name}: upstream calls differ from configured route: {actual_projection!r}"
    )
    assert len(attempts) == len(actual_upstream), (
        f"{name}: got {len(attempts)} diagnostics for {len(actual_upstream)} upstream requests"
    )
    required_fields = {"attempt", "model", "upstream", "upstream_model", "duration_ms", "result"}
    allowed_fields = required_fields | {"status_code"}
    for index, ((provider, status), attempt, observed) in enumerate(zip(route, attempts, actual_upstream), 1):
        assert required_fields <= attempt.keys(), f"{name}: attempt {index} omits required fields"
        assert attempt.keys() <= allowed_fields, f"{name}: attempt {index} contains unsafe/uncontracted fields"
        assert attempt["attempt"] == index, f"{name}: attempt numbering/order is incorrect"
        assert attempt["model"] == models[provider][0], f"{name}: model at attempt {index} is incorrect"
        assert attempt["upstream"] == provider, f"{name}: upstream at attempt {index} is incorrect"
        assert attempt["upstream_model"] == models[provider][1], (
            f"{name}: actual upstream model at attempt {index} is incorrect"
        )
        assert attempt.get("status_code") == observed["status_code"] == status, (
            f"{name}: diagnostic status does not match upstream response"
        )
        assert_result(attempt["result"], expected_success=status == 200)
        duration_ms = attempt["duration_ms"]
        assert type(duration_ms) is int and duration_ms > 0, f"{name}: invalid attempt duration"
        assert duration_ms >= observed["duration_ms"] - 5, (
            f"{name}: diagnostic duration {duration_ms}ms is shorter than upstream handling "
            f"({observed['duration_ms']}ms)"
        )
        assert observed["auth_ok"], f"{name}: gateway did not send the configured upstream credential"
        assert marker not in json.dumps(attempts), f"{name}: private prompt leaked into diagnostics"
        assert all(key not in json.dumps(attempts) for key in api_keys.values()), (
            f"{name}: an upstream credential leaked into diagnostics"
        )
    print(f"  {name}: gateway HTTP {gateway_status}, {len(attempts)} diagnostic attempt(s) verified")


def main():
    with tempfile.TemporaryDirectory(prefix="trial-route-details-smoke.") as temp:
        root = Path(temp)
        binary = root / "llm-router"
        subprocess.run(["go", "build", "-o", str(binary), "./cmd/llm-router"],
                       cwd=repo_root, check=True)

        upstreams = []
        threads = []
        gateway = None
        log_file = None
        try:
            providers = []
            for provider in (primary, backup):
                upstream = ThreadingHTTPServer(("127.0.0.1", 0), Upstream)
                upstream.daemon_threads = True
                upstream.provider = provider
                thread = threading.Thread(target=upstream.serve_forever, daemon=True)
                thread.start()
                upstreams.append(upstream)
                threads.append(thread)
                model = {"alias": models[provider][0], "model": models[provider][1]}
                if provider == primary:
                    model["fallback_models"] = [models[backup][0]]
                providers.append({
                    "name": provider,
                    "base_url": f"http://127.0.0.1:{upstream.server_port}/v1",
                    "api_key": api_keys[provider],
                    "models": [model],
                })

            with socket.socket() as listener:
                listener.bind(("127.0.0.1", 0))
                address = f"127.0.0.1:{listener.getsockname()[1]}"
            config = root / "gateway.yaml"
            config.write_text(json.dumps({
                "server": {"address": address},
                "providers": providers,
            }), encoding="utf-8")
            gateway_url = f"http://{address}"
            log_file = (root / "gateway.log").open("w+", encoding="utf-8")
            gateway = subprocess.Popen(
                [str(binary), "--config", str(config)],
                cwd=root,
                env={**os.environ, "HOME": temp, "TMPDIR": temp},
                stdout=log_file,
                stderr=subprocess.STDOUT,
            )
            http = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            for _ in range(100):
                if gateway.poll() is not None:
                    log_file.flush()
                    raise RuntimeError(f"gateway exited during startup:\n{(root / 'gateway.log').read_text()}")
                try:
                    with http.open(gateway_url + "/v1/models", timeout=1):
                        break
                except (urllib.error.URLError, TimeoutError):
                    time.sleep(0.05)
            else:
                raise RuntimeError("gateway did not become ready")

            print("Trial route-details smoke:")
            check_scenario(http, gateway_url, "direct", [(primary, 200)], 200)
            check_scenario(http, gateway_url, "fallback", [(primary, 503), (backup, 200)], 200)
            check_scenario(http, gateway_url, "all-fail", [(primary, 503), (backup, 429)], 429)
            print("Trial route-details smoke passed.")
        finally:
            if gateway is not None:
                gateway.terminate()
                try:
                    gateway.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    gateway.kill()
                    gateway.wait(timeout=5)
            if log_file is not None:
                log_file.close()
            for upstream in upstreams:
                upstream.shutdown()
                upstream.server_close()
            for thread in threads:
                thread.join(timeout=2)


main()
PY
