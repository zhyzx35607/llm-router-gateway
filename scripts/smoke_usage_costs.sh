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
        input_cost_per_1k_tokens: 0.001
        output_cost_per_1k_tokens: 0.002
        cached_input_cost_per_1k_tokens: 0.0002
      - alias: smoke-model-two
        model: fixture-model-two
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
import csv, datetime, hashlib, io, json, math, sys, urllib.request

base = sys.argv[1]
def request(path, body=None, method="GET", headers=None):
    data = None if body is None else json.dumps(body).encode()
    request_headers = {"Content-Type": "application/json", "Accept": "application/json"}
    if headers:
        request_headers.update(headers)
    req = urllib.request.Request(base + path, data=data, method=method,
        headers=request_headers)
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

today = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")
query = f"?from={today}&to={today}"
month_from = f"{today[:7]}-01"
before = json.loads(request("/dashboard/api/usage-costs" + query))
assert before["currency"] == "USD", before
seeded_price, = [price for price in before["prices"] if price["model"] == "smoke-model" and price["provider"] == "fixture"]
assert (seeded_price["input_usd_per_1k"], seeded_price["output_usd_per_1k"], seeded_price["cached_input_usd_per_1k"]) == (0.001, 0.002, 0.0002), seeded_price
rows = [row for row in before["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert len(rows) == 1, before
row = rows[0]
assert row["provider"] == "fixture", row
assert (row["input_tokens"], row["output_tokens"], row["cached_input_tokens"]) == (350, 60, 30), row
assert row["requests"] == 4 and row["unknown_usage_requests"] == 2, row
assert math.isclose(row["estimated_cost_usd"], 0.000396, abs_tol=1e-10), row
month = json.loads(request(f"/dashboard/api/usage-costs?from={month_from}&to={today}"))
month_rows = [row for row in month["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert month_rows == rows, month
tomorrow = (datetime.datetime.now(datetime.timezone.utc).date() + datetime.timedelta(days=1)).isoformat()
assert json.loads(request(f"/dashboard/api/usage-costs?from={tomorrow}&to={tomorrow}"))["days"] == [], "date filter included records outside the selected range"

request("/dashboard/api/usage-costs/prices", {"model":"smoke-model", "provider":"fixture", "input_usd_per_1k":0.002,
    "output_usd_per_1k":0.004, "cached_input_usd_per_1k":0.0004}, "PUT")
after = json.loads(request("/dashboard/api/usage-costs" + query))
assert "当前保存的每千令牌单价" in after["pricing_basis"], after
assert "未返回缓存令牌数" in after["pricing_basis"], after
assert {p["model"]: p for p in after["prices"]}["smoke-model"]["input_usd_per_1k"] == 0.002, after
row = next(row for row in after["days"] if row["date"] == today and row["model"] == "smoke-model")
assert math.isclose(row["estimated_cost_usd"], 0.000792, abs_tol=1e-10), row
assert row["unknown_usage_requests"] == 2, row
month_after = json.loads(request(f"/dashboard/api/usage-costs?from={month_from}&to={today}"))
month_row, = [row for row in month_after["days"] if row["date"] == today and row["model"] == "smoke-model"]
assert math.isclose(month_row["estimated_cost_usd"], 0.000792, abs_tol=1e-10), month_row

csv_text = request("/dashboard/api/usage-costs/export.csv" + query)
csv_row, = csv.DictReader(io.StringIO(csv_text))
assert math.isclose(float(csv_row["估算费用（USD）"]), 0.000792, abs_tol=1e-10), csv_row
assert csv_row["服务商"] == "fixture" and csv_row["输入令牌"] == "350" and csv_row["输出令牌"] == "60" and csv_row["用量未知请求"] == "2", csv_row
records = json.loads(request("/api/requests?range=all"))["requests"]
assert any(item.get("usage") is None for item in records), records
assert any((item.get("usage") or {}) == {"prompt_tokens":50} for item in records), records
assert any((item.get("usage") or {}).get("cached_tokens") == 10 for item in records), records
assert any((item.get("usage") or {}).get("cached_tokens") == 20 for item in records), records
dashboard = request("/dashboard")
assert "用量账单" in dashboard, "仪表盘缺少用量账单入口"

key_a = "router-smoke-alpha-20261209"
key_b = "router-smoke-beta-20261209"
key_a_id = "key_" + hashlib.sha256(key_a.encode()).hexdigest()
key_b_id = "key_" + hashlib.sha256(key_b.encode()).hexdigest()
for model, marker, key in (
    ("smoke-model", "KEY_USAGE_ALPHA_ONE", key_a),
    ("smoke-model-two", "KEY_USAGE_ALPHA_TWO", key_a),
    ("smoke-model", "KEY_USAGE_BETA_ONE", key_b),
):
    completion = json.loads(request("/v1/chat/completions", {
        "model": model, "messages": [{"role": "user", "content": marker}],
    }, "POST", {"Authorization": "Bearer " + key}))
    assert completion["choices"][0]["finish_reason"] == "stop", completion

key_list_text = request("/dashboard/api/key-usage/keys")
key_list = json.loads(key_list_text)["keys"]
keys_by_id = {row["id"]: row for row in key_list}
assert keys_by_id[key_a_id]["requests"] == 2, key_list
assert keys_by_id[key_b_id]["requests"] == 1, key_list
assert key_a not in key_list_text and key_b not in key_list_text, key_list_text

key_query = f"?key_id={key_a_id}&from={today}&to={today}"
key_usage_text = request("/dashboard/api/key-usage" + key_query)
key_usage = json.loads(key_usage_text)
assert key_usage["key_id"] == key_a_id and key_usage["requests"] == 2, key_usage
assert {row["model"]: row["requests"] for row in key_usage["models"]} == {
    "smoke-model": 1, "smoke-model-two": 1,
}, key_usage
assert key_usage["daily"] == [{"date": today, "requests": 2,
    "input_tokens": 200, "output_tokens": 40, "cached_input_tokens": 20}], key_usage
assert len(key_usage["records"]) == 2, key_usage
assert {row["model"] for row in key_usage["records"]} == {"smoke-model", "smoke-model-two"}, key_usage
assert all(row["status_code"] == 200 and row["tokens"]["input"] == 100 and row["tokens"]["output"] == 20
    for row in key_usage["records"]), key_usage
assert key_a not in key_usage_text and key_b not in key_usage_text, key_usage_text

key_csv_text = request("/dashboard/api/key-usage/export.csv" + key_query)
key_csv = list(csv.DictReader(io.StringIO(key_csv_text)))
assert len(key_csv) == 2, key_csv
assert {row["模型"] for row in key_csv} == {"smoke-model", "smoke-model-two"}, key_csv
assert all(row["密钥标签"] == keys_by_id[key_a_id]["label"] for row in key_csv), key_csv
assert all(row["输入令牌"] == "100" and row["输出令牌"] == "20" for row in key_csv), key_csv
assert key_a not in key_csv_text and key_b not in key_csv_text, key_csv_text

tomorrow = (datetime.datetime.now(datetime.timezone.utc).date() + datetime.timedelta(days=1)).isoformat()
empty_key_usage = json.loads(request(f"/dashboard/api/key-usage?key_id={key_a_id}&from={tomorrow}&to={tomorrow}"))
assert empty_key_usage["requests"] == 0 and empty_key_usage["records"] == [], empty_key_usage
print("通过：普通/流式请求、未知用量、单价配置、日期汇总与 CSV，以及双密钥筛选、模型分布、明细和 CSV")
PY
