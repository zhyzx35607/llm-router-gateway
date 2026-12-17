#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/usage-report-smoke.XXXXXX")"
trap 'rm -rf "$tmp_dir"' EXIT

cd "$repo_root"
mkdir -p "$tmp_dir/go-cache" "$tmp_dir/go-tmp"
GOCACHE="$tmp_dir/go-cache" GOTMPDIR="$tmp_dir/go-tmp" go build -o "$tmp_dir/llm-router" ./cmd/llm-router

python3 - "$tmp_dir/llm-router" "$tmp_dir" <<'PY'
import datetime
import http.server
import json
import math
import pathlib
import socket
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from playwright.sync_api import sync_playwright


binary = pathlib.Path(sys.argv[1])
temp_dir = pathlib.Path(sys.argv[2])


class FixtureProvider(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        model = request.get("model")
        prompt = " ".join(str(message.get("content", "")) for message in request.get("messages", []))
        if model not in {"fixture-primary", "fixture-backup"}:
            self.send_error(400, "unexpected fixture model")
            return
        time.sleep(0.04 if model == "fixture-primary" else 0.06)
        if model == "fixture-primary" and "REPORT_FALLBACK_MARKER" in prompt:
            status = 503
            body = {"error": {"message": "intentional local fixture failure"}}
        else:
            status = 200
            body = {
                "choices": [{"message": {"role": "assistant", "content": "USAGE_REPORT_SMOKE_REPLY"}, "finish_reason": "stop"}],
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


def complete(base_url, marker):
    status, headers, body = http_request(
        base_url,
        "/v1/chat/completions",
        {"model": "usage-report-model", "messages": [{"role": "user", "content": marker}]},
        "POST",
    )
    assert status == 200, (marker, status, body.decode(errors="replace"))
    response = json.loads(body)
    assert response["choices"][0]["message"]["content"] == "USAGE_REPORT_SMOKE_REPLY", response
    assert response["usage"]["total_tokens"] == 10, response
    request_id = headers.get("X-LLM-Router-Request-ID")
    assert request_id, "chat completion did not return a request ID"
    return request_id


def assert_summary(actual, attempts):
    failures = sum(
        str(attempt.get("outcome", "")).strip().lower() == "failed"
        or int(attempt.get("status_code", 0)) >= 400
        for attempt in attempts
    )
    latencies = [
        int(attempt["latency_ms"])
        for attempt in attempts
        if attempt.get("latency_ms") is not None and int(attempt["latency_ms"]) >= 0
    ]
    expected = {
        "requests": len(attempts),
        "successes": len(attempts) - failures,
        "failures": failures,
        "success_rate": (len(attempts) - failures) / len(attempts) if attempts else 0,
        "latency_samples": len(latencies),
        "average_latency_ms": sum(latencies) / len(latencies) if latencies else None,
    }
    for key, value in expected.items():
        actual_value = actual.get(key)
        if isinstance(value, float):
            assert actual_value is not None and math.isclose(float(actual_value), value, rel_tol=1e-9, abs_tol=1e-9), (key, actual_value, value)
        else:
            assert actual_value == value, (key, actual_value, value)


def wait_for_gateway(process, base_url, log_path, timeout=20):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            return False, f"gateway exited with status {process.returncode}"
        try:
            status, _headers, _body = http_request(base_url, "/v1/models")
            if status == 200:
                return True, None
            last_error = f"HTTP {status}"
        except (OSError, urllib.error.URLError) as error:
            last_error = str(error)
        time.sleep(0.1)
    log = log_path.read_text(encoding="utf-8") if log_path.exists() else ""
    return False, f"gateway did not become ready: {last_error}; log={log.strip() or '<empty>'}"


provider = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FixtureProvider)
provider_port = provider.server_address[1]
provider_thread = threading.Thread(target=provider.serve_forever, daemon=True)
provider_thread.start()

gateway = None
try:
    config_path = temp_dir / "config.yaml"
    usage_path = temp_dir / "usage-costs.json"
    gateway_log_path = temp_dir / "gateway.log"
    gateway_ready = False
    for attempt_number in range(5):
        gateway_port = unused_port()
        config_path.write_text(
            "\n".join(
                [
                    "server:",
                    f'  address: "127.0.0.1:{gateway_port}"',
                    f"usage_costs: {json.dumps(str(usage_path))}",
                    "model_fallbacks: fallbacks.json",
                    "providers:",
                    "  - name: usage-report-primary-provider",
                    f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                    "    models:",
                    "      - alias: usage-report-model",
                    "        model: fixture-primary",
                    "        fallback_models: [usage-report-backup-model]",
                    "  - name: usage-report-backup-provider",
                    f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                    "    models:",
                    "      - alias: usage-report-backup-model",
                    "        model: fixture-backup",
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
            )
        base_url = f"http://127.0.0.1:{gateway_port}"
        gateway_ready, readiness_error = wait_for_gateway(gateway, base_url, gateway_log_path)
        if gateway_ready:
            break
        log_contents = gateway_log_path.read_text(encoding="utf-8").lower()
        if gateway.poll() is not None and "address already in use" in log_contents and attempt_number < 4:
            gateway = None
            continue
        raise AssertionError(readiness_error)
    assert gateway_ready, "local gateway did not become ready"

    direct_id = complete(base_url, "REPORT_DIRECT_MARKER")
    fallback_id = complete(base_url, "REPORT_FALLBACK_MARKER")
    assert direct_id != fallback_id, "real chat requests did not receive distinct IDs"

    today = datetime.datetime.now(datetime.timezone.utc).date()
    date_filter = {
        "from": (today - datetime.timedelta(days=1)).isoformat(),
        "to": today.isoformat(),
    }
    history = get_json(base_url, "/api/requests", {"range": "all"})["requests"]
    history_by_id = {record["id"]: record for record in history}
    assert set(history_by_id) == {direct_id, fallback_id}, "request history does not match the real chat responses"
    assert len(history_by_id[direct_id].get("attempts", [])) == 1, history_by_id[direct_id]
    fallback_attempts = history_by_id[fallback_id].get("attempts", [])
    assert len(fallback_attempts) == 2, history_by_id[fallback_id]
    assert fallback_attempts[0]["outcome"] == "failed" and fallback_attempts[0]["status_code"] == 503, fallback_attempts
    assert fallback_attempts[1]["outcome"] == "completed" and fallback_attempts[1]["status_code"] == 200, fallback_attempts

    attempts_by_group = {}
    all_attempts = []
    for record in history:
        for attempt in record.get("attempts", []):
            normalized = {
                **attempt,
                "model": attempt.get("upstream_model") or attempt.get("model"),
                "request_id": record["id"],
            }
            all_attempts.append(normalized)
            group = (normalized["model"], normalized["provider"])
            attempts_by_group.setdefault(group, []).append(normalized)
    assert len(all_attempts) == 3, all_attempts
    assert set(attempts_by_group) == {
        ("fixture-primary", "usage-report-primary-provider"),
        ("fixture-backup", "usage-report-backup-provider"),
    }, attempts_by_group

    summary = get_json(base_url, "/dashboard/api/model-health-summary", date_filter)
    assert set(summary["request_ids"]) == {direct_id, fallback_id}, summary
    assert_summary(summary["summary"], all_attempts)
    assert summary["summary"]["requests"] == 3, summary
    assert summary["summary"]["successes"] == 2 and summary["summary"]["failures"] == 1, summary
    api_models = {(row["model"], row["provider"]): row for row in summary["models"]}
    assert set(api_models) == set(attempts_by_group), summary
    for group, attempts in attempts_by_group.items():
        assert_summary(api_models[group], attempts)
        expected_ids = {attempt["request_id"] for attempt in attempts}
        assert set(api_models[group]["request_ids"]) == expected_ids, api_models[group]

    report = subprocess.run(
        [str(binary), "usage-report", "--config", str(config_path), "--from", date_filter["from"], "--to", date_filter["to"]],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    normalized_report = " ".join(report.split())
    expected_range = f"统计范围（UTC，含首尾日期）：{date_filter['from']} 至 {date_filter['to']}"
    assert expected_range in normalized_report, report
    report_models = {}
    for line in report.splitlines():
        fields = line.split()
        if len(fields) == 5 and fields[2].isdigit():
            group = (fields[1], fields[0])
            report_models[group] = {
                "requests": int(fields[2]),
                "success_rate": float(fields[3].removesuffix("%")) / 100,
                "average_latency_ms": None if fields[4] == "—" else float(fields[4]),
            }
    assert set(report_models) == set(api_models), (report, api_models)
    for group, api_model in api_models.items():
        cli_model = report_models[group]
        assert cli_model["requests"] == api_model["requests"], (group, cli_model, api_model)
        assert math.isclose(cli_model["success_rate"], api_model["success_rate"], rel_tol=1e-9, abs_tol=0.000051), (group, cli_model, api_model)
        if api_model["average_latency_ms"] is None:
            assert cli_model["average_latency_ms"] is None, (group, cli_model, api_model)
        else:
            assert cli_model["average_latency_ms"] is not None
            assert math.isclose(cli_model["average_latency_ms"], api_model["average_latency_ms"], rel_tol=1e-9, abs_tol=0.0051), (group, cli_model, api_model)

    invalid_date = subprocess.run(
        [str(binary), "usage-report", "--config", str(config_path), "--from", "invalid-date"],
        capture_output=True,
        text=True,
    )
    assert invalid_date.returncode != 0 and "日期范围无效" in invalid_date.stderr, invalid_date

    browser_errors = []
    server_errors = []
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=True)
        page = browser.new_page()
        page.on("console", lambda message: browser_errors.append(message.text) if message.type == "error" else None)
        page.on("pageerror", lambda error: browser_errors.append(str(error)))
        page.on("response", lambda response: server_errors.append(f"{response.status} {response.url}") if response.status >= 500 else None)
        page.goto(base_url + "/#requests", wait_until="domcontentloaded")
        page.wait_for_function("document.querySelector('#request-health-requests')?.textContent.trim() === '3'")
        assert "fixture-primary" in page.locator("#request-health-models").inner_text()
        assert "fixture-backup" in page.locator("#request-health-models").inner_text()
        assert page.locator("#request-health-success-rate").inner_text() == "66.7%"

        page.locator("#request-health-from").fill("2000-01-01")
        page.locator("#request-health-to").fill("2000-01-01")
        page.locator("#request-health-filters button[type=submit]").click()
        page.wait_for_function("document.querySelector('#request-health-requests')?.textContent.trim() === '0'")
        assert "暂无" in page.locator("#request-health-models").inner_text()

        page.locator("#request-health-from").fill(date_filter["from"])
        page.locator("#request-health-to").fill(date_filter["to"])
        page.locator("#request-health-filters button[type=submit]").click()
        page.wait_for_function("document.querySelector('#request-health-requests')?.textContent.trim() === '3'")
        browser.close()
    assert not browser_errors, browser_errors
    assert not server_errors, server_errors
    print("usage-report smoke passed: 2 real chats, 3 upstream attempts; CLI/API/UI agree (2/3 successes, 66.7%)")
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
PY
