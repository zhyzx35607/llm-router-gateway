#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/key-usage-smoke.XXXXXX")"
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

sockets = [socket.socket() for _ in range(2)]
for sock in sockets:
    sock.bind(("127.0.0.1", 0))
print(*(sock.getsockname()[1] for sock in sockets))
for sock in sockets:
    sock.close()
PY
)

cat >"$tmpdir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import sys

class Provider(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200 if self.path == "/health" else 404)
        self.end_headers()

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        tokens = {"fixture-alpha": (100, 20, 10), "fixture-beta": (50, 10, 5)}[request["model"]]
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "SMOKE_REPLY"}, "finish_reason": "stop"}],
            "usage": {
                "prompt_tokens": tokens[0],
                "completion_tokens": tokens[1],
                "total_tokens": tokens[0] + tokens[1],
                "prompt_tokens_details": {"cached_tokens": tokens[2]},
            },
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
  - name: smoke-provider
    base_url: "http://127.0.0.1:$provider_port/v1"
    models:
      - alias: alpha
        model: fixture-alpha
        input_cost_per_1k_tokens: 0.001
        output_cost_per_1k_tokens: 0.002
        cached_input_cost_per_1k_tokens: 0.0005
      - alias: beta
        model: fixture-beta
        input_cost_per_1k_tokens: 0.001
        output_cost_per_1k_tokens: 0.002
        cached_input_cost_per_1k_tokens: 0.0005
YAML

go build -o "$tmpdir/llm-router" ./cmd/llm-router
python3 "$tmpdir/provider.py" "$provider_port" >"$tmpdir/provider.log" 2>&1 & provider_pid=$!
provider_ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail "http://127.0.0.1:$provider_port/health" >/dev/null; then provider_ready=1; break; fi
  sleep 0.1
done
if [[ "$provider_ready" != 1 ]]; then cat "$tmpdir/provider.log" >&2; echo "测试上游未能启动" >&2; exit 1; fi
"$tmpdir/llm-router" --config "$tmpdir/config.yaml" >"$tmpdir/gateway.log" 2>&1 & gateway_pid=$!
base_url="http://127.0.0.1:$gateway_port"
ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail "$base_url/v1/models" >/dev/null; then ready=1; break; fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then cat "$tmpdir/gateway.log" >&2; echo "网关未能启动" >&2; exit 1; fi

python3 - "$base_url" <<'PY'
import csv
import datetime
import hashlib
import io
import json
import math
import sys
import urllib.error
import urllib.parse
import urllib.request

base = sys.argv[1]
key_a = "router-smoke-alpha"
key_b = "router-smoke-beta"

def request(path, body=None, key=None, expected_status=200):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    if key:
        headers["Authorization"] = "Bearer " + key
    req = urllib.request.Request(base + path, data=data, headers=headers)
    try:
        response = urllib.request.urlopen(req, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        text = response.read().decode()
        assert key_a not in text and key_b not in text, (path, "响应包含密钥原文")
        assert response.status == expected_status, (path, response.status, text)
        return text

def complete(key, model):
    result = json.loads(request("/v1/chat/completions", {
        "model": model,
        "messages": [{"role": "user", "content": "KEY_USAGE_SMOKE"}],
    }, key))
    assert result["choices"][0]["message"]["content"] == "SMOKE_REPLY", result
    assert result["usage"]["prompt_tokens"] > 0, result

complete(key_a, "alpha")
complete(key_a, "beta")
complete(key_b, "beta")

today = datetime.datetime.now(datetime.timezone.utc).date()
start = today.isoformat()
tomorrow = (today + datetime.timedelta(days=1)).isoformat()
key_a_id = "key_" + hashlib.sha256(key_a.encode()).hexdigest()
key_b_id = "key_" + hashlib.sha256(key_b.encode()).hexdigest()

def key_usage(key_id="", from_date=start, to_date=start):
    query = urllib.parse.urlencode({"key_id": key_id, "from": from_date, "to": to_date})
    return json.loads(request("/dashboard/api/key-usage?" + query))

def key_summaries(day):
    query = urllib.parse.urlencode({"from": day, "to": day})
    return json.loads(request("/dashboard/api/key-usage/keys?" + query))["keys"]

def assert_totals(row, requests, inputs, outputs, cached, cost):
    assert row["requests"] == requests, row
    assert (row["input_tokens"], row["output_tokens"], row["cached_input_tokens"]) == (inputs, outputs, cached), row
    assert math.isclose(row["estimated_cost_usd"], cost, abs_tol=1e-12), row
    assert row["unknown_usage_requests"] == row["unpriced_requests"] == 0, row

keys = {row["id"]: row for row in key_summaries(start)}
assert set(keys) == {key_a_id, key_b_id}, keys
assert_totals(keys[key_a_id], 2, 150, 30, 15, 0.0002025)
assert_totals(keys[key_b_id], 1, 50, 10, 5, 0.0000675)
assert keys[key_a_id]["label"] != key_a and keys[key_b_id]["label"] != key_b

all_usage = key_usage()
assert all_usage["requests"] == 3, all_usage
assert {(row["model"], row["requests"]) for row in all_usage["models"]} == {("alpha", 1), ("beta", 2)}, all_usage
assert [row["date"] for row in all_usage["daily"]] == [start], all_usage
assert_totals(all_usage["daily"][0], 3, 200, 40, 20, 0.00027)
assert len(all_usage["records"]) == 3, all_usage

selected = key_usage(key_a_id)
assert selected["key_id"] == key_a_id and selected["requests"] == 2, selected
assert [row["date"] for row in selected["daily"]] == [start], selected
assert_totals(selected["daily"][0], 2, 150, 30, 15, 0.0002025)
models = {row["model"]: row for row in selected["models"]}
assert set(models) == {"alpha", "beta"}, models
assert_totals(models["alpha"], 1, 100, 20, 10, 0.000135)
assert_totals(models["beta"], 1, 50, 10, 5, 0.0000675)
assert len(selected["records"]) == 2, selected
assert {row["model"] for row in selected["records"]} == {"alpha", "beta"}, selected
assert all(row["key_label"] == keys[key_a_id]["label"] and row["status_code"] == 200 for row in selected["records"]), selected
assert sum(row["tokens"]["input"] for row in selected["records"]) == 150, selected
for row in selected["records"]:
    assert math.isclose(row["estimated_cost_usd"], models[row["model"]]["estimated_cost_usd"], abs_tol=1e-12), row
    assert not row["unknown_usage"] and not row["unpriced"], row

csv_path = "/dashboard/api/key-usage/export.csv?" + urllib.parse.urlencode({
    "key_id": key_a_id, "from": start, "to": start,
})
csv_text = request(csv_path)
rows = list(csv.DictReader(io.StringIO(csv_text)))
assert len(rows) == 2, rows
assert {row["模型"] for row in rows} == {"alpha", "beta"}, rows
assert all(row["密钥标签"] == keys[key_a_id]["label"] and row["HTTP 状态码"] == "200" for row in rows), rows
for row in rows:
    assert math.isclose(float(row["估算费用（USD）"]), models[row["模型"]]["estimated_cost_usd"], abs_tol=1e-12), row
    assert row["用量未知"] == row["价格未配置"] == "否", row

all_keys_csv = "/dashboard/api/key-usage/export.csv?" + urllib.parse.urlencode({"from": start, "to": start})
assert "请选择一个密钥" in request(all_keys_csv, expected_status=400)

assert key_summaries(tomorrow) == []
empty = key_usage(key_a_id, tomorrow, tomorrow)
assert empty["requests"] == 0 and empty["records"] == [], empty
dashboard = request("/dashboard")
assert 'id="key-usage-key"' in dashboard and 'id="key-usage-export"' in dashboard
print("通过：双密钥真实请求、仪表盘筛选、令牌与估算费用、模型分布、明细、日期范围、CSV 和密钥脱敏")
PY
