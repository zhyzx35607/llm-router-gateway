#!/usr/bin/env python3
import datetime
import http.server
import json
import math
import pathlib
import socket
import statistics
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request


ROOT = pathlib.Path(__file__).resolve().parents[1]


class FixtureProvider(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/health":
            self.send_error(404)
            return
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"ok")

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        model = request.get("model")
        messages = request.get("messages", [])
        prompt = " ".join(str(message.get("content", "")) for message in messages)
        if model not in {"fixture-success", "fixture-backup", "fixture-other"}:
            self.send_error(400)
            return
        failure_marker = "HEALTH_FALLBACK_FAILURE_MARKER" in prompt
        primary_fallback_marker = model == "fixture-success" and "HEALTH_FALLBACK_SUCCESS_MARKER" in prompt
        time.sleep(0.09 if failure_marker or primary_fallback_marker else 0.06)
        if failure_marker or primary_fallback_marker:
            status = 503
            body = {"error": {"message": "intentional local fixture failure"}}
        else:
            status = 200
            body = {
                "choices": [{"message": {"role": "assistant", "content": "HEALTH_SMOKE_REPLY"}, "finish_reason": "stop"}],
                "usage": {"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10},
            }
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
    assert status == 200, (path, status)
    return json.loads(body)


def complete(base_url, model, marker, expected_status):
    status, headers, response_body = http_request(
        base_url,
        "/v1/chat/completions",
        {"model": model, "messages": [{"role": "user", "content": marker}]},
        "POST",
    )
    assert status == expected_status, (model, status)
    request_id = headers.get("X-LLM-Router-Request-ID")
    assert request_id, "chat completion did not return a request ID"
    if expected_status == 200:
        result = json.loads(response_body)
        assert result["choices"][0]["message"]["content"] == "HEALTH_SMOKE_REPLY"
        assert result["usage"]["total_tokens"] == 10
    return request_id


def attempts_from(records):
    attempts = []
    for record in records:
        record_attempts = record.get("attempts") or [{
            "model": record.get("model"),
            "upstream_model": record.get("upstream_model"),
            "provider": record.get("provider"),
            "outcome": record.get("status"),
            "status_code": record.get("status_code", 0),
            "latency_ms": record.get("latency_ms"),
        }]
        for attempt in record_attempts:
            attempts.append({
                **attempt,
                "model": attempt.get("upstream_model") or attempt.get("model"),
                "outcome": attempt.get("outcome") or attempt.get("status"),
                "request_id": record["id"],
            })
    return attempts


def summarize(attempts):
    requests = len(attempts)
    failures = sum(
        str(attempt.get("outcome", "")).strip().lower() == "failed"
        or int(attempt.get("status_code", 0)) >= 400
        for attempt in attempts
    )
    latencies = [int(attempt["latency_ms"]) for attempt in attempts if attempt.get("latency_ms") is not None and int(attempt["latency_ms"]) >= 0]
    return {
        "requests": requests,
        "successes": requests - failures,
        "failures": failures,
        "success_rate": (requests - failures) / requests if requests else 0,
        "average_latency_ms": sum(latencies) / len(latencies) if latencies else None,
        "median_latency_ms": statistics.median(latencies) if latencies else None,
        "min_latency_ms": min(latencies) if latencies else None,
        "max_latency_ms": max(latencies) if latencies else None,
        "latency_samples": len(latencies),
    }


def assert_summary(actual, expected_attempts):
    expected = summarize(expected_attempts)
    for key, value in expected.items():
        actual_value = actual.get(key)
        if isinstance(value, float):
            assert actual_value is not None and math.isclose(float(actual_value), value, rel_tol=1e-9, abs_tol=1e-9), (key, actual_value, value)
        else:
            assert actual_value == value, (key, actual_value, value)


def run_smoke():
    with tempfile.TemporaryDirectory(prefix="model-health-summary-smoke-") as temporary:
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
            subprocess.run(["go", "build", "-o", str(binary), "./cmd/llm-router"], cwd=ROOT, check=True)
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
                            "  - name: health-smoke-provider",
                            f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                            "    models:",
                            "      - alias: health-smoke-model",
                            "        model: fixture-success",
                            "        fallback_models: [health-smoke-backup-model]",
                            "      - alias: health-smoke-other-model",
                            "        model: fixture-other",
                            "  - name: health-smoke-backup-provider",
                            f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                            "    models:",
                            "      - alias: health-smoke-backup-model",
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
                if (
                    gateway_exit_code is not None
                    and "address already in use" in gateway_log_contents.lower()
                    and attempt < 4
                ):
                    gateway = None
                    continue
                raise AssertionError(
                    "local llm-router gateway did not become ready; "
                    f"{readiness_error}; exit status={gateway_exit_code}; "
                    f"gateway log={gateway_log_contents or '<empty>'}"
                )
            if not ready:
                raise AssertionError("local llm-router gateway did not become ready")

            request_ids = {
                complete(base_url, "health-smoke-model", "HEALTH_SUCCESS_MARKER_1", 200),
                complete(base_url, "health-smoke-model", "HEALTH_FALLBACK_FAILURE_MARKER", 503),
                complete(base_url, "health-smoke-model", "HEALTH_FALLBACK_SUCCESS_MARKER", 200),
                complete(base_url, "health-smoke-other-model", "HEALTH_SUCCESS_MARKER_2", 200),
            }
            assert len(request_ids) == 4, "chat completions did not return distinct request IDs"
            today = datetime.datetime.now(datetime.timezone.utc).date()
            date_filter = {
                "from": (today - datetime.timedelta(days=1)).isoformat(),
                "to": today.isoformat(),
            }
            history = get_json(base_url, "/api/requests", {"range": "all"})["requests"]
            history_by_id = {record["id"]: record for record in history}
            assert set(history_by_id) == request_ids, "request history IDs do not match real debug responses"

            result = get_json(base_url, "/dashboard/api/model-health-summary", date_filter)
            assert set(result["request_ids"]) == request_ids, result
            assert_summary(result["summary"], attempts_from(history))
            grouped_attempts = {}
            grouped_request_ids = {}
            for record in history:
                for attempt in record.get("attempts", []):
                    key = (attempt.get("upstream_model") or attempt["model"], attempt["provider"])
                    grouped_attempts.setdefault(key, []).append({
                        **attempt,
                        "model": key[0],
                        "request_id": record["id"],
                    })
                    grouped_request_ids.setdefault(key, set()).add(record["id"])
            model_summaries = {(row["model"], row["provider"]): row for row in result["models"]}
            assert set(model_summaries) == set(grouped_attempts), result
            for key, attempts in grouped_attempts.items():
                row = model_summaries[key]
                assert set(row["request_ids"]) == grouped_request_ids[key], row
                assert_summary(row, attempts)

            primary_model_filter = {
                **date_filter,
                "model": "fixture-success",
            }
            primary_filtered = get_json(base_url, "/dashboard/api/model-health-summary", primary_model_filter)
            primary_attempts = grouped_attempts[("fixture-success", "health-smoke-provider")]
            assert len(primary_filtered["models"]) == 1, primary_filtered
            assert_summary(primary_filtered["summary"], primary_attempts)
            assert_summary(primary_filtered["models"][0], primary_attempts)
            assert set(primary_filtered["request_ids"]) == grouped_request_ids[("fixture-success", "health-smoke-provider")], primary_filtered
            assert primary_filtered["summary"]["requests"] == 3
            assert primary_filtered["summary"]["successes"] == 1
            assert primary_filtered["summary"]["failures"] == 2

            backup_provider_filter = {
                **date_filter,
                "provider": "health-smoke-backup-provider",
            }
            backup_filtered = get_json(base_url, "/dashboard/api/model-health-summary", backup_provider_filter)
            backup_attempts = grouped_attempts[("fixture-backup", "health-smoke-backup-provider")]
            assert len(backup_filtered["models"]) == 1, backup_filtered
            assert_summary(backup_filtered["summary"], backup_attempts)
            assert_summary(backup_filtered["models"][0], backup_attempts)
            assert set(backup_filtered["request_ids"]) == grouped_request_ids[("fixture-backup", "health-smoke-backup-provider")], backup_filtered
            assert backup_filtered["summary"]["requests"] == 2
            assert backup_filtered["summary"]["successes"] == 1
            assert backup_filtered["summary"]["failures"] == 1

            for request_id in result["request_ids"]:
                detail = get_json(base_url, f"/api/requests/{urllib.parse.quote(request_id, safe='')}")["request"]
                record = history_by_id[request_id]
                for field in ("id", "created_at", "model", "provider", "upstream_model", "latency_ms", "status_code", "status"):
                    assert detail.get(field) == record.get(field), (request_id, field, detail.get(field), record.get(field))
                assert detail.get("attempts", []) == record.get("attempts", []), request_id
                assert len(detail.get("attempts", [])) == len(record.get("attempts", [])), request_id

            empty = get_json(
                base_url,
                "/dashboard/api/model-health-summary",
                {**date_filter, "model": "health-smoke-no-match"},
            )
            assert empty["summary"]["requests"] == 0 and empty["models"] == [] and empty["request_ids"] == [], empty
            print("本地上游调用表现冒烟通过：fallback 尝试统计、模型/服务商筛选和历史详情一致。")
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
