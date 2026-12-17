#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
tmpdir="$(mktemp -d "$workspace_root/.usage-trends-smoke.XXXXXX")"
gateway_pid=
provider_pid=
cleanup() {
  for pid in "$gateway_pid" "$provider_pid"; do
    [[ -z "$pid" ]] || kill "$pid" 2>/dev/null || true
  done
  for pid in "$gateway_pid" "$provider_pid"; do
    [[ -z "$pid" ]] || wait "$pid" 2>/dev/null || true
  done
  rm -rf "$tmpdir"
}
trap cleanup EXIT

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
        if request.get("model") != "fixture-model":
            self.send_error(400, "unexpected upstream model")
            return
        # Ensure the gateway records a measurable, non-zero response latency.
        time.sleep(0.04)
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "SMOKE_REPLY"}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 13, "completion_tokens": 5, "total_tokens": 18},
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

cat >"$tmpdir/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
usage_costs: usage-costs.json
providers:
  - name: fixture
    base_url: "http://127.0.0.1:$provider_port/v1"
    models:
      - alias: smoke-model
        model: fixture-model
YAML

mkdir -p "$tmpdir/go-tmp"
GOTMPDIR="$tmpdir/go-tmp" go build -o "$tmpdir/llm-router" ./cmd/llm-router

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
  echo "本地测试上游未能启动" >&2
  exit 1
fi

"$tmpdir/llm-router" --config "$tmpdir/config.yaml" >"$tmpdir/gateway.log" 2>&1 & gateway_pid=$!
base_url="http://127.0.0.1:$gateway_port"
gateway_ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail "$base_url/v1/models" >/dev/null; then
    gateway_ready=1
    break
  fi
  sleep 0.25
done
if [[ "$gateway_ready" != 1 ]]; then
  cat "$tmpdir/gateway.log" >&2
  echo "本地网关未能启动" >&2
  exit 1
fi

python3 - "$base_url" <<'PY'
import csv
import datetime
import io
import json
import sys
import urllib.parse
import urllib.request

base = sys.argv[1]


def request(path, body=None, method="GET"):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(base + path, data=data, method=method, headers=headers)
    with urllib.request.urlopen(req, timeout=10) as response:
        return response.read().decode()


completion = json.loads(request(
    "/v1/chat/completions",
    {"model": "smoke-model", "messages": [{"role": "user", "content": "SMOKE_USAGE_TRENDS"}]},
    "POST",
))
assert completion["choices"][0]["message"]["content"] == "SMOKE_REPLY", completion
assert completion["usage"] == {"prompt_tokens": 13, "completion_tokens": 5, "total_tokens": 18}, completion

# Use a recent date range so a request that lands across UTC midnight remains included.
today = datetime.datetime.now(datetime.timezone.utc).date()
query = urllib.parse.urlencode({
    "from": (today - datetime.timedelta(days=7)).isoformat(),
    "to": today.isoformat(),
    "model": "smoke-model",
})
trends = json.loads(request("/dashboard/api/usage-trends?" + query))
assert trends["summary"]["requests"] == 1, trends
assert trends["summary"]["input_tokens"] == 13, trends
assert trends["summary"]["output_tokens"] == 5, trends
assert trends["summary"]["total_tokens"] == 18, trends
assert trends["summary"]["average_latency_ms"] >= 20, trends
assert trends["model"] == "smoke-model", trends
rows = trends["daily"]
assert len(rows) == 1, trends
row = rows[0]
assert row["model"] == "smoke-model" and row["requests"] == 1, row
assert (row["input_tokens"], row["output_tokens"], row["total_tokens"]) == (13, 5, 18), row
assert row["average_latency_ms"] >= 20, row

csv_text = request("/dashboard/api/usage-trends/export.csv?" + query)
csv_rows = list(csv.DictReader(io.StringIO(csv_text)))
assert len(csv_rows) == 1, csv_text
csv_row = csv_rows[0]
assert csv_row["模型"] == "smoke-model" and csv_row["调用次数"] == "1", csv_row
assert (csv_row["输入令牌"], csv_row["输出令牌"], csv_row["总令牌"]) == ("13", "5", "18"), csv_row
assert float(csv_row["平均耗时（毫秒）"]) >= 20, csv_row

dashboard = request("/dashboard")
assert "调用、错误、耗时与令牌趋势" in dashboard, "管理页面未显示用量与错误趋势面板"
print("通过：真实网关请求、模型筛选趋势统计与 CSV 导出")
PY
