#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

# 默认使用本机 Ollama；也支持显式指定其他真实 OpenAI 兼容模型端点。
upstream_base_url="${USAGE_BREAKDOWN_BASE_URL:-${OPENAI_BASE_URL:-http://127.0.0.1:11434/v1}}"
upstream_api_key="${OPENAI_API_KEY:-}"

scratch="$(mktemp -d "$workspace_root/.usage-breakdown-smoke.XXXXXX")"
gateway_pid=
cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$scratch"
}
trap cleanup EXIT

model_alias_a="${USAGE_BREAKDOWN_MODEL_ALIAS_A:-${USAGE_BREAKDOWN_MODEL_ALIAS:-smoke-model-a}}"
model_alias_b="${USAGE_BREAKDOWN_MODEL_ALIAS_B:-smoke-model-b}"
client_key_a="${USAGE_BREAKDOWN_CLIENT_KEY_A:-usage-breakdown-client-a}"
client_key_b="${USAGE_BREAKDOWN_CLIENT_KEY_B:-usage-breakdown-client-b}"
input_rate="${USAGE_BREAKDOWN_INPUT_USD_PER_1K:-0.00015}"
output_rate="${USAGE_BREAKDOWN_OUTPUT_USD_PER_1K:-0.0006}"
port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"

OPENAI_BASE_URL="$upstream_base_url" \
OPENAI_API_KEY="$upstream_api_key" \
USAGE_BREAKDOWN_UPSTREAM_MODEL="${USAGE_BREAKDOWN_UPSTREAM_MODEL:-}" \
USAGE_BREAKDOWN_MODEL_ALIAS_A="$model_alias_a" \
USAGE_BREAKDOWN_MODEL_ALIAS_B="$model_alias_b" \
USAGE_BREAKDOWN_INPUT_USD_PER_1K="$input_rate" \
USAGE_BREAKDOWN_OUTPUT_USD_PER_1K="$output_rate" \
python3 - "$scratch/config.json" "$port" <<'PY'
import json
import ipaddress
import os
import sys
import urllib.parse
import urllib.request

config_path, port = sys.argv[1:]
base_url = os.environ["OPENAI_BASE_URL"].rstrip("/")
api_key = os.environ["OPENAI_API_KEY"]
model = os.environ["USAGE_BREAKDOWN_UPSTREAM_MODEL"]
endpoint = urllib.parse.urlsplit(base_url)
try:
    local_endpoint = endpoint.hostname == "localhost" or ipaddress.ip_address(endpoint.hostname or "").is_loopback
except ValueError:
    local_endpoint = False
if endpoint.scheme not in ("http", "https") or not endpoint.hostname:
    raise SystemExit("请将 USAGE_BREAKDOWN_BASE_URL 或 OPENAI_BASE_URL 设置为真实模型的 HTTP(S) 兼容端点。")
if not local_endpoint and not api_key:
    raise SystemExit("外部模型端点需设置 OPENAI_API_KEY；本机 Ollama 等无认证端点可留空。")
if not model:
    headers = {"Authorization": "Bearer " + api_key} if api_key else {}
    request = urllib.request.Request(base_url + "/models", headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            models = json.loads(response.read()).get("data", [])
        available = [item.get("id") for item in models if isinstance(item.get("id"), str) and item["id"]]
    except Exception as error:
        raise SystemExit("无法读取真实模型目录；请先启动本地模型服务，或设置 USAGE_BREAKDOWN_BASE_URL 与 USAGE_BREAKDOWN_UPSTREAM_MODEL。") from error
    if not available:
        raise SystemExit("模型目录为空；请先在本地服务中下载模型，或设置 USAGE_BREAKDOWN_UPSTREAM_MODEL。")
    model = "gpt-4o-mini" if "gpt-4o-mini" in available else available[0]

config = {
    "server": {"address": f"127.0.0.1:{port}"},
    "usage_costs": "usage-costs.json",
    "providers": [{
        "name": "smoke-provider",
        "base_url": base_url,
        "api_key": "${OPENAI_API_KEY}",
        "models": [{
            "alias": alias,
            "model": model,
            "input_cost_per_1k_tokens": float(os.environ["USAGE_BREAKDOWN_INPUT_USD_PER_1K"]),
            "output_cost_per_1k_tokens": float(os.environ["USAGE_BREAKDOWN_OUTPUT_USD_PER_1K"]),
        } for alias in (os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_A"], os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_B"])],
    }],
}
with open(config_path, "w", encoding="utf-8") as stream:
    json.dump(config, stream)
PY

mkdir -p "$scratch/go-cache" "$scratch/go-mod" "$scratch/go-tmp"
GOCACHE="$scratch/go-cache" \
GOMODCACHE="$scratch/go-mod" \
GOTMPDIR="$scratch/go-tmp" \
  go build -o "$scratch/llm-router" ./cmd/llm-router
(cd "$scratch" && OPENAI_API_KEY="$upstream_api_key" exec "$scratch/llm-router" --config "$scratch/config.json") >"$scratch/gateway.log" 2>&1 &
gateway_pid=$!
base_url="http://127.0.0.1:$port"

ready=0
for _ in $(seq 1 100); do
  if curl --fail --silent "$base_url/v1/models" >/dev/null 2>&1; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    break
  fi
  sleep 0.25
done
if [[ "$ready" != 1 ]]; then
  echo "网关未能启动，日志如下：" >&2
  cat "$scratch/gateway.log" >&2
  exit 1
fi

USAGE_BREAKDOWN_SMOKE_URL="$base_url" \
USAGE_BREAKDOWN_MODEL_ALIAS_A="$model_alias_a" \
USAGE_BREAKDOWN_MODEL_ALIAS_B="$model_alias_b" \
USAGE_BREAKDOWN_CLIENT_KEY_A="$client_key_a" \
USAGE_BREAKDOWN_CLIENT_KEY_B="$client_key_b" \
USAGE_BREAKDOWN_INPUT_USD_PER_1K="$input_rate" \
USAGE_BREAKDOWN_OUTPUT_USD_PER_1K="$output_rate" \
python3 <<'PY'
import csv
import datetime
import hashlib
import io
import json
import math
import os
import urllib.error
import urllib.parse
import urllib.request

base_url = os.environ["USAGE_BREAKDOWN_SMOKE_URL"].rstrip("/")
model_a = os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_A"]
model_b = os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_B"]
client_key_a = os.environ["USAGE_BREAKDOWN_CLIENT_KEY_A"]
client_key_b = os.environ["USAGE_BREAKDOWN_CLIENT_KEY_B"]
input_rate = float(os.environ["USAGE_BREAKDOWN_INPUT_USD_PER_1K"])
output_rate = float(os.environ["USAGE_BREAKDOWN_OUTPUT_USD_PER_1K"])

def request(path, body=None, client_key=None):
    headers = {"Accept": "application/json"}
    if client_key:
        headers["Authorization"] = "Bearer " + client_key
    data = None
    if body is not None:
        headers["Content-Type"] = "application/json"
        data = json.dumps(body).encode()
    req = urllib.request.Request(base_url + path, data=data, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=180) as response:
            return response.read(), response.headers
    except urllib.error.HTTPError as error:
        detail = error.read().decode("utf-8", "replace")
        raise RuntimeError(f"{path} 返回 HTTP {error.code}：{detail}") from error

today = datetime.datetime.now(datetime.timezone.utc).date()
from_date = (today - datetime.timedelta(days=1)).isoformat()
to_date = (today + datetime.timedelta(days=1)).isoformat()
common_filters = {"from": from_date, "to": to_date}

def query(filters):
    return urllib.parse.urlencode(filters)

def get_breakdown(filters):
    body, _ = request("/dashboard/api/usage-breakdown?" + query(filters))
    return json.loads(body)

def send_chat(model, client_key, prompt):
    body, headers = request("/v1/chat/completions", {
        "model": model,
        "messages": [{"role": "user", "content": prompt}],
        "max_tokens": 32,
    }, client_key)
    chat = json.loads(body)
    choices = chat.get("choices") or []
    answer = choices[0].get("message", {}).get("content") if choices else None
    assert isinstance(answer, str) and answer.strip(), chat
    usage = chat.get("usage") or {}
    input_tokens = usage.get("prompt_tokens", usage.get("input_tokens"))
    output_tokens = usage.get("completion_tokens", usage.get("output_tokens"))
    assert isinstance(input_tokens, int) and input_tokens > 0, chat
    assert isinstance(output_tokens, int) and output_tokens > 0, chat
    request_id = headers.get("X-LLM-Router-Request-ID")
    assert request_id, headers
    return {
        "id": request_id,
        "model": model,
        "client_id": "key_" + hashlib.sha256(client_key.encode()).hexdigest(),
        "input_tokens": input_tokens,
        "output_tokens": output_tokens,
        "estimated_cost_usd": input_tokens * input_rate / 1000 + output_tokens * output_rate / 1000,
    }

record_a = send_chat(model_a, client_key_a, "请用一句简短的话介绍你自己。")
record_b = send_chat(model_b, client_key_b, "请用一句简短的话说明你能帮助用户完成什么。")
records = [record_a, record_b]

all_data = get_breakdown(common_filters)
all_requests = all_data["requests"]
by_id = {record["id"]: record for record in all_requests}
assert set(by_id) == {record_a["id"], record_b["id"]}, all_data
assert all_data["summary"]["requests"] == 2, all_data
assert sorted(all_data["models"]) == sorted([model_a, model_b]), all_data
assert {client["client_id"] for client in all_data["clients"]} == {record_a["client_id"], record_b["client_id"]}, all_data

expected_input = sum(record["input_tokens"] for record in records)
expected_output = sum(record["output_tokens"] for record in records)
expected_cost = sum(record["estimated_cost_usd"] for record in records)
summary = all_data["summary"]
assert summary["input_tokens"] == expected_input and summary["output_tokens"] == expected_output, summary
assert math.isclose(summary["estimated_cost_usd"], expected_cost, rel_tol=1e-8, abs_tol=1e-12), summary
assert isinstance(summary["average_latency_ms"], (int, float)) and summary["average_latency_ms"] >= 0, summary
assert len(all_data["rows"]) == 2, all_data

for expected in records:
    actual = by_id[expected["id"]]
    assert actual["client_id"] == expected["client_id"], actual
    assert actual["model"] == expected["model"] and actual["provider"] == "smoke-provider", actual
    assert actual["input_tokens"] == expected["input_tokens"], actual
    assert actual["output_tokens"] == expected["output_tokens"], actual
    assert actual["latency_ms"] >= 0 and actual["status"] == "completed", actual
    assert math.isclose(actual["estimated_cost_usd"], expected["estimated_cost_usd"], rel_tol=1e-8, abs_tol=1e-12), actual
    assert client_key_a not in json.dumps(actual) and client_key_b not in json.dumps(actual), actual

filtered_a = get_breakdown({**common_filters, "model": model_a, "client_id": record_a["client_id"]})
assert [item["id"] for item in filtered_a["requests"]] == [record_a["id"]], filtered_a
assert filtered_a["summary"]["requests"] == 1, filtered_a
assert len(filtered_a["rows"]) == 1 and filtered_a["rows"][0]["model"] == model_a, filtered_a
assert filtered_a["rows"][0]["client_id"] == record_a["client_id"], filtered_a
filtered_b = get_breakdown({**common_filters, "model": model_b, "client_id": record_b["client_id"]})
assert [item["id"] for item in filtered_b["requests"]] == [record_b["id"]], filtered_b
assert filtered_b["summary"]["requests"] == 1 and len(filtered_b["rows"]) == 1, filtered_b
assert filtered_b["rows"][0]["model"] == model_b and filtered_b["rows"][0]["client_id"] == record_b["client_id"], filtered_b
wrong_client = get_breakdown({**common_filters, "model": model_a, "client_id": record_b["client_id"]})
assert wrong_client["summary"]["requests"] == 0 and wrong_client["requests"] == [], wrong_client
empty_date = get_breakdown({"from": "1900-01-01", "to": "1900-01-01"})
assert empty_date["summary"]["requests"] == 0 and empty_date["requests"] == [], empty_date

filtered_query = query({**common_filters, "model": model_a, "client_id": record_a["client_id"]})
csv_body, headers = request("/dashboard/api/usage-breakdown/requests/export.csv?" + filtered_query)
assert "text/csv" in headers.get("Content-Type", ""), headers
request_csv_text = csv_body.decode("utf-8-sig")
assert all(key not in request_csv_text for key in (client_key_a, client_key_b)), "request export must not contain raw API client keys"
csv_rows = list(csv.reader(io.StringIO(csv_body.decode("utf-8-sig"))))
assert len(csv_rows) == 2, csv_rows
csv_record = "\n".join(csv_rows[1])
assert record_a["id"] in csv_record and record_a["client_id"] in csv_record and model_a in csv_record, csv_rows

summary_csv_body, summary_headers = request("/dashboard/api/usage-breakdown/export.csv?" + filtered_query)
assert "text/csv" in summary_headers.get("Content-Type", ""), summary_headers
summary_csv_text = summary_csv_body.decode("utf-8-sig")
assert all(key not in summary_csv_text for key in (client_key_a, client_key_b)), "summary export must not contain raw API client keys"
summary_csv_rows = list(csv.reader(io.StringIO(summary_csv_body.decode("utf-8-sig"))))
assert len(summary_csv_rows) >= 2, summary_csv_rows
summary_csv_text = "\n".join(",".join(row) for row in summary_csv_rows)
assert model_a in summary_csv_text and record_a["client_id"] in summary_csv_text, summary_csv_rows

page, _ = request("/usage-breakdown/")
html = page.decode("utf-8")
assert "模型用量与费用" in html and "请求明细" in html, html
print(f"通过：两个客户端完成真实模型调用，按客户端、模型和日期筛选可与请求 ID/令牌/延迟/费用明细对账，汇总及两种 CSV 导出正常（{model_a}/{model_b}，{expected_input}+{expected_output} tokens，USD {expected_cost:.8f}）。")
PY
