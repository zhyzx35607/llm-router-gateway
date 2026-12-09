#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
tmpdir="$(mktemp -d "$workspace_root/.key-usage-smoke.XXXXXX")"
gateway_pid=
provider_pid=
cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then kill "$process_id" 2>/dev/null || true; fi
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then wait "$process_id" 2>/dev/null || true; fi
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

cat > "$tmpdir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import sys

class Provider(BaseHTTPRequestHandler):
    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        tokens = {"alpha-upstream": (11, 3), "beta-upstream": (7, 2)}[request["model"]]
        body = json.dumps({
            "choices": [{"message": {"role": "assistant", "content": "SMOKE_REPLY"}}],
            "usage": {"prompt_tokens": tokens[0], "completion_tokens": tokens[1], "total_tokens": sum(tokens)},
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

cat > "$tmpdir/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
key_usage: "$tmpdir/key-usage.jsonl"
providers:
  - name: smoke-provider
    base_url: "http://127.0.0.1:$provider_port/v1"
    models:
      - alias: alpha
        model: alpha-upstream
      - alias: beta
        model: beta-upstream
YAML

go build -o "$tmpdir/llm-router" ./cmd/llm-router
python3 "$tmpdir/provider.py" "$provider_port" > "$tmpdir/provider.log" 2>&1 & provider_pid=$!
"$tmpdir/llm-router" --config "$tmpdir/config.yaml" > "$tmpdir/gateway.log" 2>&1 & gateway_pid=$!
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
import sys
import urllib.parse
import urllib.request

base = sys.argv[1]
key_a = "smoke-secret-key-alpha"
key_b = "smoke-secret-key-beta"

def request(path, body=None, key=None):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    if key is not None:
        headers["Authorization"] = "Bearer " + key
    req = urllib.request.Request(base + path, data=data, headers=headers)
    with urllib.request.urlopen(req) as response:
        return response.read().decode()

def completion(key, model):
    result = json.loads(request("/v1/chat/completions", {
        "model": model,
        "messages": [{"role": "user", "content": "KEY_USAGE_SMOKE"}],
    }, key))
    assert result["choices"][0]["message"]["content"] == "SMOKE_REPLY", result
    assert "usage" in result, result

completion(key_a, "alpha")
completion(key_a, "alpha")
completion(key_b, "beta")

today = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")
tomorrow = (datetime.datetime.now(datetime.timezone.utc).date() + datetime.timedelta(days=1)).isoformat()
key_a_id = "key_" + hashlib.sha256(key_a.encode()).hexdigest()
key_b_id = "key_" + hashlib.sha256(key_b.encode()).hexdigest()

def key_usage(key_id=None, start=today, end=today):
    params = {"from": start, "to": end}
    if key_id is not None:
        params["key_id"] = key_id
    path = "/dashboard/api/key-usage?" + urllib.parse.urlencode(params)
    return json.loads(request(path))

all_usage = key_usage()
assert all_usage["summary"]["requests"] == 3, all_usage
assert sorted((item["key_id"], item["requests"]) for item in all_usage["keys"]) == sorted([(key_a_id, 2), (key_b_id, 1)]), all_usage
models = {(item["model"], item["requests"]) for item in all_usage["summary"]["models"]}
assert models == {("alpha", 2), ("beta", 1)}, all_usage
assert all_usage["summary"]["days"] == [{
    "date": today, "requests": 3, "input_tokens": 29, "output_tokens": 8, "total_tokens": 37,
}], all_usage
assert all_usage["requests"] == [], all_usage

selected = key_usage(key_a_id)
assert selected["summary"]["requests"] == 2, selected
assert [(item["model"], item["requests"]) for item in selected["summary"]["models"]] == [("alpha", 2)], selected
assert len(selected["requests"]) == 2 and all(item["key_id"] == key_a_id for item in selected["requests"]), selected
assert all(item["provider"] == "smoke-provider" and item["status_code"] == 200 for item in selected["requests"]), selected
assert sum(item["total_tokens"] for item in selected["requests"]) == 28, selected

other_key = key_usage(key_b_id)
assert other_key["summary"]["requests"] == 1, other_key
assert [(item["model"], item["requests"]) for item in other_key["summary"]["models"]] == [("beta", 1)], other_key
assert len(other_key["requests"]) == 1 and other_key["requests"][0]["key_id"] == key_b_id, other_key

empty = key_usage(key_a_id, tomorrow, tomorrow)
assert empty["summary"]["requests"] == 0 and empty["summary"]["models"] == [] and empty["requests"] == [], empty

csv_path = "/dashboard/api/key-usage/export.csv?" + urllib.parse.urlencode({"from": today, "to": today, "key_id": key_a_id})
csv_text = request(csv_path)
rows = list(csv.DictReader(io.StringIO(csv_text)))
assert len(rows) == 2, csv_text
assert all(row["密钥 ID"] == key_a_id and row["模型"] == "alpha" and row["服务商"] == "smoke-provider" for row in rows), rows
assert all(row["状态码"] == "200" and row["输入令牌"] == "11" and row["输出令牌"] == "3" and row["总令牌"] == "14" for row in rows), rows
assert key_a not in csv_text and key_b not in csv_text, csv_text
assert key_a not in json.dumps(all_usage) and key_b not in json.dumps(selected), "API 响应暴露了密钥原文"

print("通过：双密钥真实请求、日期筛选、用量统计、模型分布、请求明细、CSV 与密钥脱敏")
PY
