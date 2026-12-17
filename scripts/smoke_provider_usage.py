#!/usr/bin/env python3
import datetime
import http.server
import json
import os
import pathlib
import socket
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request


ROOT = pathlib.Path(__file__).resolve().parents[1]
PROVIDER = "provider-usage-smoke-provider"
MODEL_ALIAS = "provider-usage-smoke-model"
UPSTREAM_MODEL = "fixture-provider-usage-model"


class FixtureProvider(http.server.BaseHTTPRequestHandler):
    requests = []
    requests_lock = threading.Lock()

    def do_GET(self):
        if self.path in {"/health", "/v1/models"}:
            self.send_json(200, {"data": []})
            return
        self.send_error(404)

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        prompt = " ".join(str(message.get("content", "")) for message in request.get("messages", []))
        with self.requests_lock:
            self.requests.append((request.get("model"), prompt))
        if request.get("model") != UPSTREAM_MODEL:
            self.send_json(400, {"error": {"message": "unexpected fixture model"}})
        elif "PROVIDER_USAGE_FAIL_MARKER" in prompt:
            self.send_json(503, {"error": {"message": "intentional local fixture failure"}})
        else:
            self.send_json(
                200,
                {
                    "choices": [
                        {
                            "message": {"role": "assistant", "content": "PROVIDER_USAGE_SMOKE_REPLY"},
                            "finish_reason": "stop",
                        }
                    ],
                    "usage": {"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10},
                },
            )

    def send_json(self, status, body):
        encoded = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def log_message(self, *_args):
        pass


def unused_port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def http_request(base_url, path, body=None, method="GET"):
    encoded = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if encoded is not None:
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(base_url + path, data=encoded, method=method, headers=headers)
    try:
        response = urllib.request.urlopen(request, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        return response.status, response.headers, response.read()


def wait_for_gateway(process, base_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            return False, f"gateway exited early with status {process.returncode}"
        try:
            status, _headers, _body = http_request(base_url, "/v1/models")
            if status == 200:
                return True, None
            last_error = f"HTTP {status}"
        except (OSError, urllib.error.URLError) as error:
            last_error = str(error)
        time.sleep(0.1)
    return False, f"gateway did not become ready within {timeout} seconds: {last_error}"


def request_completion(base_url, marker, expected_status):
    status, headers, response_body = http_request(
        base_url,
        "/v1/chat/completions",
        {"model": MODEL_ALIAS, "messages": [{"role": "user", "content": marker}]},
        "POST",
    )
    assert status == expected_status, (status, response_body.decode(errors="replace"))
    request_id = headers.get("X-LLM-Router-Request-ID")
    assert request_id, "chat completion did not return a request ID"
    assert headers.get("X-LLM-Router-Provider") == PROVIDER, headers
    assert headers.get("X-LLM-Router-Model") == MODEL_ALIAS, headers
    if expected_status == 200:
        response = json.loads(response_body)
        assert response["choices"][0]["message"]["content"] == "PROVIDER_USAGE_SMOKE_REPLY", response
        assert response["usage"]["total_tokens"] == 10, response
    return request_id


def invoke_provider_usage(binary, config_path, start, end):
    return subprocess.run(
        [str(binary), "provider-usage", "--config", str(config_path), "--from", start, "--to", end],
        check=True,
        capture_output=True,
        text=True,
    ).stdout


def run_smoke():
    with tempfile.TemporaryDirectory(prefix="provider-usage-smoke-") as temporary:
        temp_dir = pathlib.Path(temporary)
        for directory in ("go-cache", "go-tmp"):
            (temp_dir / directory).mkdir()
        environment = os.environ.copy()
        environment["GOCACHE"] = str(temp_dir / "go-cache")
        environment["GOTMPDIR"] = str(temp_dir / "go-tmp")
        binary = temp_dir / "llm-router"
        subprocess.run(
            ["go", "build", "-o", str(binary), "./cmd/llm-router"],
            cwd=ROOT,
            check=True,
            env=environment,
        )

        provider = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FixtureProvider)
        provider_thread = threading.Thread(target=provider.serve_forever, daemon=True)
        provider_thread.start()
        gateway = None
        gateway_log_path = temp_dir / "gateway.log"
        try:
            config_path = temp_dir / "config.yaml"
            usage_path = temp_dir / "usage-costs.json"
            gateway_ready = False
            for attempt in range(5):
                gateway_port = unused_port()
                config_path.write_text(
                    "\n".join(
                        [
                            "server:",
                            f'  address: "127.0.0.1:{gateway_port}"',
                            f"usage_costs: {json.dumps(str(usage_path))}",
                            "model_fallbacks: fallbacks.json",
                            "providers:",
                            f"  - name: {PROVIDER}",
                            f'    base_url: "http://127.0.0.1:{provider.server_address[1]}/v1"',
                            "    models:",
                            f"      - alias: {MODEL_ALIAS}",
                            f"        model: {UPSTREAM_MODEL}",
                            "",
                        ]
                    ),
                    encoding="utf-8",
                )
                with gateway_log_path.open("w", encoding="utf-8") as gateway_log:
                    gateway = subprocess.Popen(
                        [str(binary), "--config", str(config_path)],
                        stdout=gateway_log,
                        stderr=subprocess.STDOUT,
                        env=environment,
                    )
                base_url = f"http://127.0.0.1:{gateway_port}"
                gateway_ready, readiness_error = wait_for_gateway(gateway, base_url)
                if gateway_ready:
                    break
                gateway_log_contents = gateway_log_path.read_text(encoding="utf-8").strip()
                if (
                    gateway.poll() is not None
                    and "address already in use" in gateway_log_contents.lower()
                    and attempt < 4
                ):
                    gateway = None
                    continue
                raise AssertionError(
                    "local llm-router gateway did not become ready; "
                    f"{readiness_error}; gateway log={gateway_log_contents or '<empty>'}"
                )
            assert gateway_ready, "local gateway did not become ready"

            request_ids = [
                request_completion(base_url, "PROVIDER_USAGE_SUCCESS_MARKER_1", 200),
                request_completion(base_url, "PROVIDER_USAGE_FAIL_MARKER", 503),
                request_completion(base_url, "PROVIDER_USAGE_SUCCESS_MARKER_2", 200),
            ]
            assert len(set(request_ids)) == 3, request_ids
            assert FixtureProvider.requests == [
                (UPSTREAM_MODEL, "PROVIDER_USAGE_SUCCESS_MARKER_1"),
                (UPSTREAM_MODEL, "PROVIDER_USAGE_FAIL_MARKER"),
                (UPSTREAM_MODEL, "PROVIDER_USAGE_SUCCESS_MARKER_2"),
            ], FixtureProvider.requests

            today = datetime.datetime.now(datetime.timezone.utc).date().isoformat()
            report = invoke_provider_usage(binary, config_path, today, today)
            normalized_report = " ".join(report.split())
            expected_row = f"{PROVIDER} {MODEL_ALIAS} 3 66.67% 2 14 0 6 0 20 0 1"
            assert f"统计范围（UTC，含首尾日期）：{today} 至 {today}" in normalized_report, report
            assert expected_row in normalized_report, report

            empty_report = invoke_provider_usage(binary, config_path, "2000-01-01", "2000-01-01")
            assert "所选日期范围内没有服务商和模型用量记录。" in empty_report, empty_report
            assert PROVIDER not in empty_report and MODEL_ALIAS not in empty_report, empty_report
            assert FixtureProvider.requests == [
                (UPSTREAM_MODEL, "PROVIDER_USAGE_SUCCESS_MARKER_1"),
                (UPSTREAM_MODEL, "PROVIDER_USAGE_FAIL_MARKER"),
                (UPSTREAM_MODEL, "PROVIDER_USAGE_SUCCESS_MARKER_2"),
            ], "provider-usage unexpectedly contacted the upstream"

            print("provider-usage CLI output:")
            print(report, end="" if report.endswith("\n") else "\n")
            print("provider-usage empty-range CLI output:")
            print(empty_report, end="" if empty_report.endswith("\n") else "\n")
            print(
                "provider-usage smoke passed: provider/model, 3 requests, 66.67% success, "
                "2 reported usage records, total tokens 20"
            )
        finally:
            if gateway is not None and gateway.poll() is None:
                gateway.terminate()
                try:
                    gateway.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    gateway.kill()
                    gateway.wait(timeout=5)
            provider.shutdown()
            provider.server_close()
            provider_thread.join(timeout=5)


if __name__ == "__main__":
    run_smoke()
