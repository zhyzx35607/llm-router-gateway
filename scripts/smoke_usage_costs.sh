#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
tmpdir="$workspace_root/.usage-cost-smoke.$$"
mkdir -p "$tmpdir"
gateway_pid=
provider_pid=
cleanup() {
  for pid in "$gateway_pid" "$provider_pid"; do [[ -z "$pid" ]] || kill "$pid" 2>/dev/null || true; done
  for pid in "$gateway_pid" "$provider_pid"; do [[ -z "$pid" ]] || wait "$pid" 2>/dev/null || true; done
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
for sock in reservations: sock.close()
PY
)

cat >"$tmpdir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
import json, sys

class Provider(BaseHTTPRequestHandler):
    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        marker = request["messages"][-1]["content"]
        usage = None if marker == "SMOKE_UNKNOWN" else (
            {"prompt_tokens": 50} if marker == "SMOKE_PARTIAL" else {
            "prompt_tokens": 200 if marker == "SMOKE_STREAM" else 100,
            "completion_tokens": 40 if marker == "SMOKE_STREAM" else 20,
            "total_tokens": 240 if marker == "SMOKE_STREAM" else 120,
            "prompt_tokens_details": {"cached_tokens": 20 if marker == "SMOKE_STREAM" else 10},
            })
        if request.get("stream"):
            chunks = [{"choices": [{"delta": {"content": "SMOKE_STREAM_REPLY"}}]}, {"choices": [{"delta": {}, "finish_reason": "stop"}], "usage": usage}, "[DONE]"]
            self.send_response(200); self.send_header("Content-Type", "text/event-stream"); self.end_headers()
            for chunk in chunks:
                data = chunk if isinstance(chunk, str) else json.dumps(chunk)
                self.wfile.write(("data: " + data + "\n\n").encode()); self.wfile.flush()
            return
        result = {"choices": [{"message": {"role": "assistant", "content": "SMOKE_REPLY"}, "finish_reason": "stop"}]}
        if usage is not None: result["usage"] = usage
        body = json.dumps(result).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)

    def log_message(self, *_args): pass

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
        currency: USD
        input_cost_per_1m_tokens: 0.4
        output_cost_per_1m_tokens: 1.6
        cached_input_cost_per_1m_tokens: 0.1
      - alias: smoke-eur
        model: fixture-eur-model
        currency: EUR
        input_cost_per_1m_tokens: 0.4
        output_cost_per_1m_tokens: 1.6
        cached_input_cost_per_1m_tokens: 0.1
      - alias: smoke-unknown-only
        model: fixture-unknown-model
YAML

go build -o "$tmpdir/llm-router" ./cmd/llm-router
python3 "$tmpdir/provider.py" "$provider_port" & provider_pid=$!
"$tmpdir/llm-router" --config "$tmpdir/config.yaml" >"$tmpdir/gateway.log" 2>&1 & gateway_pid=$!
base_url="http://127.0.0.1:$gateway_port"
ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail "$base_url/v1/models" >/dev/null; then ready=1; break; fi
  sleep 0.25
done
if [[ "$ready" != 1 ]]; then cat "$tmpdir/gateway.log" >&2; echo "网关未能启动" >&2; exit 1; fi

python3 - "$base_url" <<'PY'
import csv, datetime, io, json, math, sys, urllib.request

base = sys.argv[1]
def request(path, body=None, method="GET"):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data=data, method=method,
        headers={"Content-Type": "application/json", "Accept": "application/json"})
    with urllib.request.urlopen(req) as response: return response.read().decode()

normal = json.loads(request("/v1/chat/completions", {"model":"smoke-model", "messages":[{"role":"user", "content":"SMOKE_NORMAL"}]}, "POST"))
assert normal["usage"]["prompt_tokens"] == 100 and normal["usage"]["completion_tokens"] == 20, normal
stream = request("/v1/chat/completions", {"model":"smoke-model", "stream":True, "messages":[{"role":"user", "content":"SMOKE_STREAM"}]}, "POST")
chunks = [line[6:] for line in stream.splitlines() if line.startswith("data: ")]
usage = [json.loads(chunk)["usage"] for chunk in chunks if chunk != "[DONE]" and "usage" in json.loads(chunk)]
assert usage and usage[-1]["prompt_tokens"] == 200 and usage[-1]["completion_tokens"] == 40, stream
unknown = json.loads(request("/v1/chat/completions", {"model":"smoke-model", "messages":[{"role":"user", "content":"SMOKE_UNKNOWN"}]}, "POST"))
assert "usage" not in unknown, unknown
partial = json.loads(request("/v1/chat/completions", {"model":"smoke-model", "messages":[{"role":"user", "content":"SMOKE_PARTIAL"}]}, "POST"))
assert partial["usage"] == {"prompt_tokens":50}, partial
eur = json.loads(request("/v1/chat/completions", {"model":"smoke-eur", "messages":[{"role":"user", "content":"SMOKE_EUR"}]}, "POST"))
assert eur["usage"]["prompt_tokens"] == 100 and eur["usage"]["completion_tokens"] == 20, eur
unknown_only = json.loads(request("/v1/chat/completions", {"model":"smoke-unknown-only", "messages":[{"role":"user", "content":"SMOKE_UNKNOWN"}]}, "POST"))
assert "usage" not in unknown_only, unknown_only

today = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")
query = f"?from={today}&to={today}"
month_from = f"{today[:7]}-01"
before = json.loads(request("/dashboard/api/usage-costs" + query))
assert set(before["currencies"]) == {"EUR", "USD"}, before
seeded_price, = [price for price in before["prices"] if price["model"] == "smoke-model" and price["provider"] == "fixture"]
assert (seeded_price["currency"], seeded_price["input_cost_per_1m_tokens"], seeded_price["output_cost_per_1m_tokens"], seeded_price["cached_input_cost_per_1m_tokens"]) == ("USD", 0.4, 1.6, 0.1), seeded_price
usd_rows = [row for row in before["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert len(usd_rows) == 1, before
row = usd_rows[0]
assert (row["provider"], row["currency"]) == ("fixture", "USD"), row
assert (row["input_tokens"], row["output_tokens"], row["cached_input_tokens"]) == (350, 60, 30), row
assert row["requests"] == 4 and row["unknown_usage_requests"] == 2, row
assert math.isclose(row["estimated_cost"], 0.000207, abs_tol=1e-10), row
eur_row, = [row for row in before["days"] if row["date"] == today and row["model"] == "smoke-eur"]
assert eur_row["currency"] == "EUR" and math.isclose(eur_row["estimated_cost"], 0.000069, abs_tol=1e-10), eur_row
unknown_row, = [row for row in before["days"] if row["date"] == today and row["model"] == "smoke-unknown-only"]
assert unknown_row["requests"] == 1 and unknown_row["unknown_usage_requests"] == 1 and unknown_row["estimated_cost"] is None, unknown_row
month = json.loads(request(f"/dashboard/api/usage-costs?from={month_from}&to={today}"))
month_rows = [row for row in month["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert month_rows == usd_rows, month
filtered = json.loads(request(f"/dashboard/api/usage-costs?from={today}&to={today}&provider=fixture&model=smoke-model"))
assert filtered["days"] == usd_rows, filtered
tomorrow = (datetime.datetime.now(datetime.timezone.utc).date() + datetime.timedelta(days=1)).isoformat()
assert json.loads(request(f"/dashboard/api/usage-costs?from={tomorrow}&to={tomorrow}"))["days"] == [], "date filter included records outside the selected range"

request("/dashboard/api/usage-costs/prices", {"model":"smoke-model", "provider":"fixture", "currency":"USD",
    "input_cost_per_1m_tokens":0.8, "output_cost_per_1m_tokens":3.2, "cached_input_cost_per_1m_tokens":0.2}, "PUT")
normal_after_price = json.loads(request("/v1/chat/completions", {"model":"smoke-model", "messages":[{"role":"user", "content":"SMOKE_NORMAL_AFTER_PRICE"}]}, "POST"))
assert normal_after_price["usage"]["prompt_tokens"] == 100 and normal_after_price["usage"]["completion_tokens"] == 20, normal_after_price
after = json.loads(request("/dashboard/api/usage-costs" + query))
assert "发生时保存的单价和币种" in after["pricing_basis"], after
assert "未返回缓存令牌数" in after["pricing_basis"], after
assert {p["model"]: p for p in after["prices"]}["smoke-model"]["input_cost_per_1m_tokens"] == 0.8, after
row, = [row for row in after["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert row["currency"] == "USD" and math.isclose(row["estimated_cost"], 0.000345, abs_tol=1e-10), row
assert row["unknown_usage_requests"] == 2, row
month_after = json.loads(request(f"/dashboard/api/usage-costs?from={month_from}&to={today}"))
month_row, = [row for row in month_after["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert math.isclose(month_row["estimated_cost"], 0.000345, abs_tol=1e-10), month_row

csv_text = request("/dashboard/api/usage-costs/export.csv?from=" + today + "&to=" + today + "&provider=fixture&model=smoke-model")
csv_row, = csv.DictReader(io.StringIO(csv_text))
assert csv_row["币种"] == "USD" and math.isclose(float(csv_row["估算费用"]), 0.000345, abs_tol=1e-10), csv_row
assert csv_row["服务商"] == "fixture" and csv_row["输入令牌"] == "450" and csv_row["输出令牌"] == "80" and csv_row["用量未知请求"] == "2", csv_row
unknown_csv, = csv.DictReader(io.StringIO(request("/dashboard/api/usage-costs/export.csv?from=" + today + "&to=" + today + "&provider=fixture&model=smoke-unknown-only")))
assert unknown_csv["用量未知请求"] == "1" and unknown_csv["估算费用"] == "", unknown_csv
records = json.loads(request("/api/requests?range=all"))["requests"]
assert any(item.get("usage") is None for item in records), records
assert any((item.get("usage") or {}) == {"prompt_tokens":50} for item in records), records
assert any((item.get("usage") or {}).get("cached_tokens") == 10 for item in records), records
assert any((item.get("usage") or {}).get("cached_tokens") == 20 for item in records), records
dashboard = request("/dashboard")
assert "用量账单" in dashboard, "仪表盘缺少用量账单入口"
assert 'id="usage-coverage"' in dashboard and 'id="usage-provider-filter"' in dashboard, dashboard
dashboard_js = request("/dashboard.js")
assert "#usage-coverage" in dashboard_js and "estimated_cost" in dashboard_js, "仪表盘未接入用量汇总字段"
print("通过：普通/流式请求、用量未知、发生时价格快照、USD/EUR 分开汇总、日期/服务商/模型筛选、页面资源和 CSV")
PY
