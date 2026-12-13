#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
temp_root="${TMPDIR:-/tmp}"
mkdir -p "$temp_root"
tmpdir="$(mktemp -d "${temp_root%/}/usage-insights-smoke.XXXXXX")"
gateway_pid=
provider_pid=
cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    [[ -z "$process_id" ]] || kill "$process_id" 2>/dev/null || true
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    [[ -z "$process_id" ]] || wait "$process_id" 2>/dev/null || true
  done
  rm -rf "$tmpdir"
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
        if model == "fixture-failure":
            body = json.dumps({"error": {"message": "fixture upstream intentional failure"}}).encode()
            self.send_response(500)
        elif model == "fixture-success":
            body = json.dumps({
                "choices": [{"message": {"role": "assistant", "content": "INSIGHTS_SMOKE_REPLY"}, "finish_reason": "stop"}],
                "usage": {"prompt_tokens": 11, "completion_tokens": 4, "total_tokens": 15},
            }).encode()
            self.send_response(200)
        else:
            self.send_error(400, "unexpected upstream model")
            return
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


HTTPServer(("127.0.0.1", int(sys.argv[1])), Provider).serve_forever()
PY

cat >"$tmpdir/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
usage_costs: usage-costs.json
providers:
  - name: insights-fixture
    base_url: "http://127.0.0.1:$provider_port/v1"
    models:
      - alias: insights-success
        model: fixture-success
      - alias: insights-failure
        model: fixture-failure
YAML

mkdir -p "$tmpdir/go-cache" "$tmpdir/go-tmp"
GOCACHE="$tmpdir/go-cache" GOTMPDIR="$tmpdir/go-tmp" \
  go build -o "$tmpdir/llm-router" ./cmd/llm-router

python3 "$tmpdir/provider.py" "$provider_port" >"$tmpdir/provider.log" 2>&1 & provider_pid=$!
provider_ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail --max-time 0.2 "http://127.0.0.1:$provider_port/health" >/dev/null; then
    provider_ready=1
    break
  fi
  sleep 0.05
done
if [[ "$provider_ready" != 1 ]]; then
  cat "$tmpdir/provider.log" >&2
  echo "本地 OpenAI 兼容测试上游未能启动" >&2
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
  echo "本地 llm-router 网关未能启动" >&2
  exit 1
fi

python3 - "$base_url" <<'PY'
import csv
import datetime
import io
import json
import math
import sys
import urllib.error
import urllib.parse
import urllib.request

base = sys.argv[1]


def request(path, body=None, method="GET", expected_status=200):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(base + path, data=data, method=method, headers=headers)
    try:
        response = urllib.request.urlopen(req, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        text = response.read().decode("utf-8")
        assert response.status == expected_status, (path, response.status, text)
        return text


def complete(model, marker, expected_status):
    body = {"model": model, "messages": [{"role": "user", "content": marker}]}
    text = request("/v1/chat/completions", body, "POST", expected_status)
    if expected_status == 200:
        result = json.loads(text)
        assert result["choices"][0]["message"]["content"] == "INSIGHTS_SMOKE_REPLY", result
        assert result["usage"]["total_tokens"] == 15, result
    else:
        assert "fixture upstream intentional failure" in text, text
    return text


complete("insights-success", "INSIGHTS_SUCCESS_MARKER", 200)
complete("insights-failure", "INSIGHTS_FAILURE_MARKER", 500)

today = datetime.datetime.now(datetime.timezone.utc).date()
date_range = {
    "from": (today - datetime.timedelta(days=7)).isoformat(),
    "to": today.isoformat(),
}


def get_json(path, params):
    query = urllib.parse.urlencode(params)
    return json.loads(request(path + "?" + query))


all_data = get_json("/dashboard/api/usage-insights", date_range)
summary = all_data["summary"]
assert summary["requests"] == 2, all_data
assert summary["successes"] == 1, all_data
assert summary["failures"] == 1, all_data
assert math.isclose(float(summary["success_rate"]), 0.5, abs_tol=0.001), all_data
assert len(all_data["requests"]) == 2, all_data
assert len(all_data["failures"]) == 1, all_data
assert all_data["summary"]["average_latency_ms"] >= 0, all_data

requests_by_model = {item["model"]: item for item in all_data["requests"]}
assert set(requests_by_model) == {"insights-success", "insights-failure"}, all_data
assert requests_by_model["insights-success"]["status_code"] == 200, requests_by_model
failed_request = requests_by_model["insights-failure"]
assert failed_request["status_code"] == 500, failed_request
assert failed_request["status"] == "failure", failed_request
failure = all_data["failures"][0]
assert failure["model"] == "insights-failure", failure
assert failure["status_code"] == 500, failure

filters = {
    **date_range,
    "model": "insights-failure",
    "status": "failed",
    "keyword": "insights-failure",
}
filtered = get_json("/dashboard/api/usage-insights", filters)
filtered_summary = filtered["summary"]
assert filtered_summary["requests"] == 1, filtered
assert filtered_summary["successes"] == 0, filtered
assert filtered_summary["failures"] == 1, filtered
assert math.isclose(float(filtered_summary["success_rate"]), 0.0, abs_tol=0.001), filtered
assert len(filtered["requests"]) == 1 and len(filtered["failures"]) == 1, filtered
assert filtered["requests"][0]["model"] == "insights-failure", filtered
assert filtered["requests"][0]["status_code"] == 500, filtered

query = urllib.parse.urlencode(filters)
csv_text = request("/dashboard/api/usage-insights/export.csv?" + query)
csv_rows = list(csv.DictReader(io.StringIO(csv_text)))
assert len(csv_rows) == 1, csv_rows
csv_row = csv_rows[0]
assert csv_row["模型"] == "insights-failure", csv_row
assert csv_row["状态"] == "failure" and csv_row["HTTP 状态码"] == "500", csv_row

markdown = request("/dashboard/api/usage-insights/export.md?" + query)
assert "请求数：1" in markdown and "失败：1" in markdown, markdown
assert "insights-failure" in markdown and "failure" in markdown and "500" in markdown, markdown

page = request("/")
assert "<title>模型网关" in page, page
assert 'id="requests"' in page and 'id="request-insights-filters"' in page, page
assert 'id="request-insights-from"' in page and 'id="request-insights-to"' in page, page
assert 'id="request-insights-model"' in page and 'id="request-insights-status"' in page, page
assert 'id="request-insights-keyword"' in page, page
assert 'id="request-insights-total"' in page and 'id="request-insights-success-rate"' in page, page
assert 'id="request-insights-failures"' in page, page
assert '/dashboard/api/usage-insights/export.csv' in page, page
assert '/dashboard/api/usage-insights/export.md' in page, page
assert 'src="/dashboard.js"' in page, page

print(json.dumps({
    "overall_summary": summary,
    "overall_requests": [
        {"model": item["model"], "status": item["status"], "status_code": item["status_code"]}
        for item in all_data["requests"]
    ],
    "failed_details": all_data["failures"],
    "filtered_summary": filtered_summary,
    "filtered_request_count": len(filtered["requests"]),
    "dashboard_page_verified": True,
    "csv_rows": len(csv_rows),
    "markdown_contains_failure": True,
}, ensure_ascii=False, sort_keys=True))
PY
