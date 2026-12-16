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
import urllib.parse
import urllib.request


ROOT = pathlib.Path(__file__).resolve().parents[1]
PRIMARY_ALIAS = "performance-primary-model"
BACKUP_ALIAS = "performance-backup-model"
PRIMARY_PROVIDER = "performance-primary"
BACKUP_PROVIDER = "performance-backup"


class FixtureProvider(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path in {"/health", "/v1/models"}:
            body = json.dumps({"data": []}).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        self.send_error(404)

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        time.sleep(0.03)
        if request.get("model") == "fixture-primary":
            status = 503
            body = {"error": {"message": "intentional local fixture failure"}}
        elif request.get("model") == "fixture-backup":
            status = 200
            body = {
                "choices": [{"message": {"role": "assistant", "content": "PERFORMANCE_SMOKE_REPLY"}, "finish_reason": "stop"}],
                "usage": {"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10},
            }
        else:
            status = 400
            body = {"error": {"message": "unknown local fixture model"}}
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


def get_json(base_url, path, params=None):
    query = "" if not params else "?" + urllib.parse.urlencode(params)
    status, _headers, body = http_request(base_url, path + query)
    assert status == 200, (path, status, body.decode(errors="replace"))
    return json.loads(body)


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
            last_error = error
        time.sleep(0.1)
    return False, f"gateway did not become ready within {timeout} seconds: {last_error}"


def request_completion(base_url):
    status, headers, response_body = http_request(
        base_url,
        "/v1/chat/completions",
        {"model": PRIMARY_ALIAS, "messages": [{"role": "user", "content": "PERFORMANCE_SMOKE_MARKER"}]},
        "POST",
    )
    assert status == 200, (status, response_body.decode(errors="replace"))
    response = json.loads(response_body)
    assert response["choices"][0]["message"]["content"] == "PERFORMANCE_SMOKE_REPLY", response
    request_id = headers.get("X-LLM-Router-Request-ID")
    assert request_id, "chat completion did not return a request ID"
    return request_id


def assert_summary(actual, requests, successes, failures):
    assert actual["requests"] == requests, actual
    assert actual["successes"] == successes, actual
    assert actual["failures"] == failures, actual
    assert actual["success_rate"] == (successes / requests if requests else 0), actual


def run_smoke():
    with tempfile.TemporaryDirectory(prefix="provider-performance-view-smoke-") as temporary:
        temp_dir = pathlib.Path(temporary)
        provider = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FixtureProvider)
        provider_port = provider.server_address[1]
        provider_thread = threading.Thread(target=provider.serve_forever, daemon=True)
        provider_thread.start()

        binary = temp_dir / "llm-router"
        config_path = temp_dir / "config.yaml"
        gateway_log_path = temp_dir / "gateway.log"
        gateway_log = None
        gateway = None
        try:
            environment = os.environ.copy()
            subprocess.run(
                ["go", "build", "-o", str(binary), "./cmd/llm-router"],
                cwd=ROOT,
                check=True,
                env=environment,
            )
            ready = False
            for attempt in range(5):
                gateway_port = unused_port()
                config_path.write_text(
                    "\n".join(
                        [
                            "server:",
                            f'  address: "127.0.0.1:{gateway_port}"',
                            f"usage_costs: {json.dumps(str(temp_dir / 'usage-costs.json'))}",
                            "model_fallbacks: fallbacks.json",
                            "providers:",
                            f"  - name: {PRIMARY_PROVIDER}",
                            f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                            "    models:",
                            f"      - alias: {PRIMARY_ALIAS}",
                            "        model: fixture-primary",
                            f"        fallback_models: [{BACKUP_ALIAS}]",
                            f"  - name: {BACKUP_PROVIDER}",
                            f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                            "    models:",
                            f"      - alias: {BACKUP_ALIAS}",
                            "        model: fixture-backup",
                            "",
                        ]
                    ),
                    encoding="utf-8",
                )
                gateway_log = gateway_log_path.open("w", encoding="utf-8")
                gateway = subprocess.Popen(
                    [str(binary), "--config", str(config_path)], stdout=gateway_log, stderr=subprocess.STDOUT
                )
                gateway_log.close()
                gateway_log = None
                base_url = f"http://127.0.0.1:{gateway_port}"
                ready, readiness_error = wait_for_gateway(gateway, base_url)
                if ready:
                    break
                gateway_log_contents = gateway_log_path.read_text(encoding="utf-8").strip()
                gateway_exit_code = gateway.poll()
                if gateway_exit_code is not None and "address already in use" in gateway_log_contents.lower() and attempt < 4:
                    gateway = None
                    continue
                raise AssertionError(
                    "local llm-router gateway did not become ready; "
                    f"{readiness_error}; exit status={gateway_exit_code}; "
                    f"gateway log={gateway_log_contents or '<empty>'}"
                )
            if not ready:
                raise AssertionError("local llm-router gateway did not become ready")

            request_id = request_completion(base_url)
            today = datetime.datetime.now(datetime.timezone.utc).date().isoformat()
            date_filter = {"from": today, "to": today}

            result = get_json(base_url, "/dashboard/api/model-health-summary", date_filter)
            assert_summary(result["summary"], 2, 1, 1)
            assert result["request_ids"] == [request_id], result
            rows = {(row["provider"], row["model"]): row for row in result["models"]}
            assert set(rows) == {
                (PRIMARY_PROVIDER, "fixture-primary"),
                (BACKUP_PROVIDER, "fixture-backup"),
            }, result
            assert_summary(rows[(PRIMARY_PROVIDER, "fixture-primary")], 1, 0, 1)
            assert_summary(rows[(BACKUP_PROVIDER, "fixture-backup")], 1, 1, 0)
            assert rows[(PRIMARY_PROVIDER, "fixture-primary")]["request_ids"] == [request_id]
            assert rows[(BACKUP_PROVIDER, "fixture-backup")]["request_ids"] == [request_id]
            assert result["summary"]["latency_samples"] == 2
            assert rows[(PRIMARY_PROVIDER, "fixture-primary")]["latency_samples"] == 1
            assert rows[(BACKUP_PROVIDER, "fixture-backup")]["latency_samples"] == 1

            primary_filter = get_json(
                base_url,
                "/dashboard/api/model-health-summary",
                {**date_filter, "model": "fixture-primary"},
            )
            assert_summary(primary_filter["summary"], 1, 0, 1)
            assert len(primary_filter["models"]) == 1
            assert primary_filter["models"][0]["model"] == "fixture-primary"

            backup_filter = get_json(
                base_url,
                "/dashboard/api/model-health-summary",
                {**date_filter, "provider": BACKUP_PROVIDER},
            )
            assert_summary(backup_filter["summary"], 1, 1, 0)
            assert len(backup_filter["models"]) == 1
            assert backup_filter["models"][0]["provider"] == BACKUP_PROVIDER

            detail = get_json(base_url, f"/api/requests/{urllib.parse.quote(request_id, safe='')}")["request"]
            attempts = detail["attempts"]
            assert len(attempts) == 2, detail
            assert (
                attempts[0]["provider"],
                attempts[0]["model"],
                attempts[0]["upstream_model"],
                attempts[0]["outcome"],
                attempts[0]["status_code"],
            ) == (
                PRIMARY_PROVIDER,
                PRIMARY_ALIAS,
                "fixture-primary",
                "failed",
                503,
            ), attempts
            assert (
                attempts[1]["provider"],
                attempts[1]["model"],
                attempts[1]["upstream_model"],
                attempts[1]["outcome"],
                attempts[1]["status_code"],
            ) == (
                BACKUP_PROVIDER,
                BACKUP_ALIAS,
                "fixture-backup",
                "completed",
                200,
            ), attempts
            assert all(attempt["latency_ms"] >= 0 for attempt in attempts), attempts

            empty = get_json(
                base_url,
                "/dashboard/api/model-health-summary",
                {**date_filter, "model": "performance-smoke-no-match"},
            )
            assert_summary(empty["summary"], 0, 0, 0)
            assert empty["models"] == [] and empty["request_ids"] == [], empty

            html_status, _headers, html = http_request(base_url, "/")
            script_status, _headers, script = http_request(base_url, "/dashboard.js")
            assert html_status == 200 and "近期上游调用表现".encode() in html
            assert script_status == 200 and "次上游尝试".encode() in script
            print("本地上游调用表现冒烟通过：fallback 尝试统计、精确筛选、路由详情和空结果。")
        finally:
            if gateway is not None:
                gateway.terminate()
                try:
                    gateway.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    gateway.kill()
                    gateway.wait(timeout=5)
            if gateway_log is not None:
                gateway_log.close()
            provider.shutdown()
            provider.server_close()
            provider_thread.join(timeout=2)


if __name__ == "__main__":
    run_smoke()
