#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
temp_root="${TMPDIR:-/tmp}"
mkdir -p "$temp_root"
tmpdir="$(mktemp -d "${temp_root%/}/usage-dashboard-smoke.XXXXXX")"
gateway_pid=
provider_pid=
cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    [[ -z "$process_id" ]] || kill "$process_id" 2>/dev/null || true
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    [[ -z "$process_id" ]] || wait "$process_id" 2>/dev/null || true
  done
  rm -rf -- "$tmpdir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

read -r gateway_port provider_port < <(python3 - <<'PY'
import socket

ports = []
reservations = []
for _ in range(2):
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    reservations.append(sock)
    ports.append(sock.getsockname()[1])
print(*ports)
for sock in reservations:
    sock.close()
PY
)

cat >"$tmpdir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import sys
import time


class Provider(BaseHTTPRequestHandler):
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
        time.sleep(0.03)
        if model == "fixture-a" and any(
            "SMOKE_USAGE_DASHBOARD_FAILURE" in str(message.get("content", ""))
            for message in request.get("messages", [])
            if isinstance(message, dict)
        ):
            body = json.dumps({"error": {"message": "fixture failure"}}).encode()
            self.send_response(503)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if model == "fixture-a":
            tokens = {"prompt_tokens": 13, "completion_tokens": 5, "total_tokens": 18}
            reply = "DASHBOARD_SMOKE_A"
        elif model == "fixture-b":
            tokens = {"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10}
            reply = "DASHBOARD_SMOKE_B"
        else:
            self.send_error(400, "unexpected upstream model")
            return
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": reply}, "finish_reason": "stop"}],
            "usage": tokens,
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


HTTPServer(("127.0.0.1", int(sys.argv[1])), Provider).serve_forever()
PY

python3 - "$tmpdir/usage-costs.jsonl" "$tmpdir/seed-date" <<'PY'
import datetime
import json
import sys

seed_date = (datetime.datetime.now(datetime.timezone.utc).date() - datetime.timedelta(days=8)).isoformat()
record = {
    "id": "dashboard-smoke-history",
    "created_at": f"{seed_date}T12:00:00Z",
    "model": "dashboard-smoke-a",
    "latency_ms": 3,
    "usage": {"input_tokens": 2, "output_tokens": 1, "total_tokens": 3},
    "status": "success",
    "status_code": 200,
}
with open(sys.argv[1], "w", encoding="utf-8") as history:
    history.write(json.dumps(record) + "\n")
with open(sys.argv[2], "w", encoding="utf-8") as seed:
    seed.write(seed_date)
PY
seed_date="$(cat "$tmpdir/seed-date")"

cat >"$tmpdir/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
usage_costs: usage-costs.json
providers:
  - name: dashboard-smoke
    base_url: "http://127.0.0.1:$provider_port/v1"
    models:
      - alias: dashboard-smoke-a
        model: fixture-a
      - alias: dashboard-smoke-b
        model: fixture-b
YAML

go_cache="$temp_root/usage-dashboard-go-cache"
mkdir -p "$go_cache" "$tmpdir/go-tmp"
GOCACHE="$go_cache" GOTMPDIR="$tmpdir/go-tmp" \
  go build -o "$tmpdir/llm-router" ./cmd/llm-router

python3 "$tmpdir/provider.py" "$provider_port" >"$tmpdir/provider.log" 2>&1 & provider_pid=$!
provider_ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail --max-time 0.2 "http://127.0.0.1:$provider_port/health" >/dev/null; then
    provider_ready=1
    break
  fi
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    break
  fi
  sleep 0.05
done
if [[ "$provider_ready" != 1 ]]; then
  cat "$tmpdir/provider.log" >&2
  echo "本地测试上游未能启动" >&2
  exit 1
fi

"$tmpdir/llm-router" --config "$tmpdir/config.yaml" >"$tmpdir/gateway.log" 2>&1 & gateway_pid=$!
base_url="http://127.0.0.1:$gateway_port"
gateway_ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail --max-time 0.5 "$base_url/v1/models" >/dev/null; then
    gateway_ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    break
  fi
  sleep 0.1
done
if [[ "$gateway_ready" != 1 ]]; then
  cat "$tmpdir/gateway.log" >&2
  echo "本地网关未能启动" >&2
  exit 1
fi

python3 - "$base_url" "$seed_date" <<'PY'
import datetime
import json
import sys
import urllib.parse
import urllib.error
import urllib.request

base = sys.argv[1]
seed_date = sys.argv[2]


def request(path, body=None):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(base + path, data=data, method="GET" if data is None else "POST", headers=headers)
    with urllib.request.urlopen(req, timeout=10) as response:
        return response.read().decode(), response.headers


for alias, reply, usage in (
    ("dashboard-smoke-a", "DASHBOARD_SMOKE_A", {"prompt_tokens": 13, "completion_tokens": 5, "total_tokens": 18}),
    ("dashboard-smoke-a", "DASHBOARD_SMOKE_A", {"prompt_tokens": 13, "completion_tokens": 5, "total_tokens": 18}),
    ("dashboard-smoke-b", "DASHBOARD_SMOKE_B", {"prompt_tokens": 7, "completion_tokens": 3, "total_tokens": 10}),
):
    payload, _ = request("/v1/chat/completions", {
        "model": alias,
        "messages": [{"role": "user", "content": "SMOKE_USAGE_DASHBOARD"}],
    })
    completion = json.loads(payload)
    assert completion["choices"][0]["message"]["content"] == reply, completion
    assert completion["usage"] == usage, completion

try:
    request("/v1/chat/completions", {
        "model": "dashboard-smoke-a",
        "messages": [{"role": "user", "content": "SMOKE_USAGE_DASHBOARD_FAILURE"}],
    })
except urllib.error.HTTPError as error:
    assert error.code == 503, error
else:
    raise AssertionError("expected fixture upstream HTTP 503")

today = datetime.datetime.now(datetime.timezone.utc).date()


def trends(start, end, model=""):
    params = {"from": start, "to": end}
    if model:
        params["model"] = model
    body, _ = request("/dashboard/api/usage-trends?" + urllib.parse.urlencode(params))
    return json.loads(body)


all_trends = trends(seed_date, today.isoformat())
assert all_trends["summary"]["requests"] == 5, all_trends
assert all_trends["summary"]["failures"] == 1, all_trends
assert abs(all_trends["summary"]["failure_rate"] - 0.2) < 0.00001, all_trends
assert all_trends["summary"]["input_tokens"] == 35, all_trends
assert all_trends["summary"]["output_tokens"] == 14, all_trends
assert all_trends["summary"]["total_tokens"] == 49, all_trends
assert all_trends["available_requests"] == 5, all_trends
assert all_trends["models"] == ["dashboard-smoke-a", "dashboard-smoke-b"], all_trends

model_a = trends(seed_date, today.isoformat(), "dashboard-smoke-a")
assert model_a["model"] == "dashboard-smoke-a", model_a
assert model_a["summary"]["requests"] == 4, model_a
assert model_a["summary"]["failures"] == 1, model_a
assert abs(model_a["summary"]["failure_rate"] - 0.25) < 0.00001, model_a
assert model_a["summary"]["input_tokens"] == 28, model_a
assert model_a["summary"]["output_tokens"] == 11, model_a
assert model_a["summary"]["total_tokens"] == 39, model_a
assert model_a["available_requests"] == 5, model_a

model_b = trends(seed_date, today.isoformat(), "dashboard-smoke-b")
assert model_b["model"] == "dashboard-smoke-b", model_b
assert model_b["summary"]["requests"] == 1, model_b
assert model_b["summary"]["failures"] == 0, model_b
assert model_b["summary"]["failure_rate"] == 0, model_b
assert model_b["summary"]["input_tokens"] == 7, model_b
assert model_b["summary"]["output_tokens"] == 3, model_b
assert model_b["summary"]["total_tokens"] == 10, model_b

assert all_trends["summary"]["requests"] == model_a["summary"]["requests"] + model_b["summary"]["requests"], all_trends
assert all_trends["summary"]["failures"] == model_a["summary"]["failures"] + model_b["summary"]["failures"], all_trends
assert all_trends["summary"]["input_tokens"] == model_a["summary"]["input_tokens"] + model_b["summary"]["input_tokens"], all_trends
assert all_trends["summary"]["output_tokens"] == model_a["summary"]["output_tokens"] + model_b["summary"]["output_tokens"], all_trends
assert all_trends["summary"]["total_tokens"] == model_a["summary"]["total_tokens"] + model_b["summary"]["total_tokens"], all_trends

history_only = trends(seed_date, seed_date)
assert history_only["available_requests"] == 1, history_only
assert history_only["summary"]["requests"] == 1, history_only
assert history_only["summary"]["input_tokens"] == 2, history_only
assert history_only["summary"]["output_tokens"] == 1, history_only
assert history_only["summary"]["total_tokens"] == 3, history_only

recent_from = (today - datetime.timedelta(days=7)).isoformat()
recent = trends(recent_from, today.isoformat())
assert recent["available_requests"] == 4, recent
assert recent["summary"]["requests"] == 4, recent
assert recent["summary"]["failures"] == 1, recent
assert recent["summary"]["input_tokens"] == 33, recent
assert recent["summary"]["output_tokens"] == 13, recent
assert recent["summary"]["total_tokens"] == 46, recent

dashboard, dashboard_headers = request("/dashboard")
assert dashboard_headers.get_content_type() == "text/html", dashboard_headers
assert "调用、错误、耗时与令牌趋势" in dashboard, "管理页面未显示用量趋势面板"
assert '<script src="/usage-trends.js" defer></script>' in dashboard, "管理页面未加载用量趋势脚本"

trends_js, trends_headers = request("/usage-trends.js")
assert trends_headers.get_content_type() == "text/javascript", trends_headers
assert "usage-trends-filters" in trends_js, "趋势脚本缺少筛选表单处理"
assert "/dashboard/api/usage-trends?" in trends_js, "趋势脚本未请求趋势 API"
print("通过：仪表盘资源、双模型真实用量及模型/日期筛选")
PY

cat >"$tmpdir/browser_smoke.py" <<'PY'
import datetime
import sys
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import sync_playwright

dashboard_url = sys.argv[1]
seed_date = sys.argv[2]
today = datetime.datetime.now(datetime.timezone.utc).date().isoformat()
no_records_date = (datetime.date.fromisoformat(seed_date) + datetime.timedelta(days=1)).isoformat()
console_errors = []
page_errors = []
gateway_http_errors = []
expected_empty_message = "所选日期范围内有请求记录，但没有与所选模型匹配的请求。"

with sync_playwright() as playwright:
    browser = playwright.chromium.launch(headless=True)
    try:
        page = browser.new_page()
        page.on("console", lambda message: console_errors.append(message.text) if message.type == "error" else None)
        page.on("pageerror", lambda error: page_errors.append(str(error)))
        page.on("response", lambda response: gateway_http_errors.append(f"{response.status} {response.url}") if response.url.startswith(f"{dashboard_url}/") and response.status >= 500 else None)
        response = page.goto(f"{dashboard_url}/#usage-trends", wait_until="domcontentloaded")
        assert response is not None and response.status == 200, "Dashboard did not load successfully"
        page.wait_for_function(
            "document.querySelector('#usage-trends-status')?.textContent.startsWith('已读取')",
            timeout=15000,
        )

        date_from = page.locator("#usage-trends-from")
        date_to = page.locator("#usage-trends-to")
        model_filter = page.locator("#usage-trends-model")
        submit = page.locator("#usage-trends-filters button[type='submit']")

        def apply_filter(model, expected_status):
            with page.expect_response(
                lambda item: item.url.startswith(f"{dashboard_url}/dashboard/api/usage-trends?")
                and item.request.method == "GET"
            ) as trends_response:
                submit.click()
            api_response = trends_response.value
            assert api_response.status == 200, f"Usage trends returned HTTP {api_response.status}"
            query = parse_qs(urlsplit(api_response.request.url).query)
            assert query.get("from") == [date_from.input_value()], query
            assert query.get("to") == [date_to.input_value()], query
            assert query.get("model", [""]) == [model], query
            page.wait_for_function(
                "(expected) => document.querySelector('#usage-trends-status')?.textContent === expected",
                arg=expected_status,
                timeout=15000,
            )

        date_from.fill(seed_date)
        date_to.fill(today)
        model_filter.select_option("")
        apply_filter("", "已读取 5 次调用。")
        assert page.locator("#usage-trends-requests").inner_text() == "5"
        assert page.locator("#usage-trends-failed").inner_text() == "1"
        assert page.locator("#usage-trends-error-rate").inner_text() == "20%"
        assert page.locator("#usage-trends-calls-legend .usage-trends-legend-item span").all_inner_texts() == ["dashboard-smoke-a", "dashboard-smoke-b"]
        assert page.locator("#usage-trends-errors-legend .usage-trends-legend-item span").all_inner_texts() == ["dashboard-smoke-a", "dashboard-smoke-b"]
        assert page.locator("#usage-trends-calls svg rect").count() == 3
        assert page.locator("#usage-trends-errors svg circle").count() == 3

        model_filter.select_option("dashboard-smoke-a")
        apply_filter("dashboard-smoke-a", "已读取 4 次调用。")
        assert page.locator("#usage-trends-requests").inner_text() == "4"
        assert page.locator("#usage-trends-failed").inner_text() == "1"
        assert page.locator("#usage-trends-error-rate").inner_text() == "25%"
        assert page.locator("#usage-trends-calls-legend .usage-trends-legend-item span").all_inner_texts() == ["dashboard-smoke-a"]
        assert page.locator("#usage-trends-errors-legend .usage-trends-legend-item span").all_inner_texts() == ["dashboard-smoke-a"]
        error_titles = page.locator("#usage-trends-errors svg circle title").all_text_contents()
        assert any("33.33%" in title and "1 次失败请求" in title for title in error_titles), error_titles

        model_filter.select_option("dashboard-smoke-b")
        apply_filter("dashboard-smoke-b", "已读取 1 次调用。")
        assert page.locator("#usage-trends-requests").inner_text() == "1"
        assert page.locator("#usage-trends-failed").inner_text() == "0"
        assert page.locator("#usage-trends-error-rate").inner_text() == "0%"
        assert page.locator("#usage-trends-calls-legend .usage-trends-legend-item span").all_inner_texts() == ["dashboard-smoke-b"]
        assert page.locator("#usage-trends-errors-legend .usage-trends-legend-item span").all_inner_texts() == ["dashboard-smoke-b"]
        error_titles = page.locator("#usage-trends-errors svg circle title").all_text_contents()
        assert any("0%" in title and "0 次失败请求" in title for title in error_titles), error_titles

        page.locator("#usage-trends-model").evaluate(
            "(select) => select.add(new Option('dashboard-smoke-absent', 'dashboard-smoke-absent'))"
        )
        model_filter.select_option("dashboard-smoke-absent")
        apply_filter("dashboard-smoke-absent", expected_empty_message)
        assert page.locator("#usage-trends-requests").inner_text() == "0"
        assert page.locator("#usage-trends-calls svg").get_attribute("aria-label") == expected_empty_message
        assert page.locator("#usage-trends-errors svg").get_attribute("aria-label") == expected_empty_message

        date_from.fill(no_records_date)
        date_to.fill(no_records_date)
        apply_filter("dashboard-smoke-absent", "所选日期范围内没有已记录的请求。")
        assert page.locator("#usage-trends-requests").inner_text() == "0"
        assert page.locator("#usage-trends-calls svg").get_attribute("aria-label") == "所选日期范围内没有已记录的请求。"
        assert page.locator("#usage-trends-errors svg").get_attribute("aria-label") == "所选日期范围内没有已记录的请求。"

        page.wait_for_load_state("networkidle", timeout=15000)
        print(f"Browser errors: console.error={len(console_errors)}, pageerror={len(page_errors)}, gateway HTTP 5xx={len(gateway_http_errors)}")
        assert not console_errors, console_errors
        assert not page_errors, page_errors
        assert not gateway_http_errors, gateway_http_errors
        print("通过：Playwright 验证日期与模型筛选、失败指标、错误趋势及两种中文空状态")
    finally:
        browser.close()
PY

python3 "$tmpdir/browser_smoke.py" "$base_url" "$seed_date"
