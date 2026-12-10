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

model_alias="${USAGE_BREAKDOWN_MODEL_ALIAS:-smoke-model}"
input_rate="${USAGE_BREAKDOWN_INPUT_USD_PER_1K:-0.00015}"
output_rate="${USAGE_BREAKDOWN_OUTPUT_USD_PER_1K:-0.0006}"
port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"

OPENAI_BASE_URL="$upstream_base_url" \
OPENAI_API_KEY="$upstream_api_key" \
USAGE_BREAKDOWN_UPSTREAM_MODEL="${USAGE_BREAKDOWN_UPSTREAM_MODEL:-}" \
USAGE_BREAKDOWN_MODEL_ALIAS="$model_alias" \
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
            "alias": os.environ["USAGE_BREAKDOWN_MODEL_ALIAS"],
            "model": model,
            "input_cost_per_1k_tokens": float(os.environ["USAGE_BREAKDOWN_INPUT_USD_PER_1K"]),
            "output_cost_per_1k_tokens": float(os.environ["USAGE_BREAKDOWN_OUTPUT_USD_PER_1K"]),
        }],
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
USAGE_BREAKDOWN_MODEL_ALIAS="$model_alias" \
USAGE_BREAKDOWN_INPUT_USD_PER_1K="$input_rate" \
USAGE_BREAKDOWN_OUTPUT_USD_PER_1K="$output_rate" \
python3 <<'PY'
import csv
import datetime
import io
import json
import math
import os
import urllib.error
import urllib.parse
import urllib.request

base_url = os.environ["USAGE_BREAKDOWN_SMOKE_URL"].rstrip("/")
model = os.environ["USAGE_BREAKDOWN_MODEL_ALIAS"]
input_rate = float(os.environ["USAGE_BREAKDOWN_INPUT_USD_PER_1K"])
output_rate = float(os.environ["USAGE_BREAKDOWN_OUTPUT_USD_PER_1K"])

def request(path, body=None):
    headers = {"Accept": "application/json"}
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

chat_body, _ = request("/v1/chat/completions", {
    "model": model,
    "messages": [{"role": "user", "content": "请用一句话介绍你自己，并说明你可以帮用户完成什么任务。"}],
})
chat = json.loads(chat_body)
choices = chat.get("choices") or []
answer = choices[0].get("message", {}).get("content") if choices else None
assert isinstance(answer, str) and answer.strip(), chat
usage = chat.get("usage") or {}
input_tokens = usage.get("prompt_tokens", usage.get("input_tokens"))
output_tokens = usage.get("completion_tokens", usage.get("output_tokens"))
assert isinstance(input_tokens, int) and input_tokens > 0, chat
assert isinstance(output_tokens, int) and output_tokens > 0, chat

today = datetime.datetime.now(datetime.timezone.utc).date()
date = today.isoformat()
query = urllib.parse.urlencode({"from": date, "to": date, "model": model})
summary_body, _ = request("/dashboard/api/usage-costs?" + query)
summary = json.loads(summary_body)
assert summary["currency"] == "USD", summary
rows = summary["days"]
assert len(rows) == 1, summary
row = rows[0]
assert row["date"] == date and row["model"] == model, row
assert row["requests"] == 1, row
assert row["input_tokens"] == input_tokens and row["output_tokens"] == output_tokens, row
expected_cost = input_tokens * input_rate / 1000 + output_tokens * output_rate / 1000
assert math.isclose(row["estimated_cost_usd"], expected_cost, rel_tol=1e-8, abs_tol=1e-12), row

requests_body, _ = request("/dashboard/api/usage-costs/requests?" + query)
requests = json.loads(requests_body)["requests"]
assert len(requests) == 1, requests
record = requests[0]
assert record["model"] == model and record["provider"] == "smoke-provider", record
assert "key_id" not in record, record
assert record["usage"]["input_tokens"] == input_tokens, record
assert record["usage"]["output_tokens"] == output_tokens, record
assert math.isclose(record["estimated_cost_usd"], expected_cost, rel_tol=1e-8, abs_tol=1e-12), record

empty_model = urllib.parse.urlencode({"from": date, "to": date, "model": "no-such-model"})
assert json.loads(request("/dashboard/api/usage-costs?" + empty_model)[0])["days"] == []
tomorrow = (today + datetime.timedelta(days=1)).isoformat()
empty_date = urllib.parse.urlencode({"from": tomorrow, "to": tomorrow, "model": model})
assert json.loads(request("/dashboard/api/usage-costs/requests?" + empty_date)[0])["requests"] == []

csv_body, headers = request("/dashboard/api/usage-costs/requests/export.csv?" + query)
assert "text/csv" in headers.get("Content-Type", ""), headers
csv_rows = list(csv.reader(io.StringIO(csv_body.decode("utf-8-sig"))))
assert len(csv_rows) == 2, csv_rows
csv_header, csv_record = csv_rows
assert csv_header == [
    "请求 ID", "请求时间", "服务商", "模型", "状态", "HTTP 状态码", "输入令牌",
    "输出令牌", "缓存输入令牌", "估算费用（USD）", "用量未知", "价格未配置",
], csv_header
assert csv_record[0] == record["id"], csv_record
assert csv_record[1].startswith(date + "T"), csv_record
assert csv_record[2] == "smoke-provider" and csv_record[3] == model, csv_record
assert csv_record[4] == record["status"] and csv_record[5] == str(record["status_code"]), csv_record
assert csv_record[6] == str(input_tokens) and csv_record[7] == str(output_tokens), csv_record
cached_input_tokens = record["usage"].get("cached_input_tokens")
assert csv_record[8] == ("" if cached_input_tokens is None else str(cached_input_tokens)), csv_record
assert csv_record[11] == "否", csv_record
assert math.isclose(float(csv_record[9]), expected_cost, rel_tol=1e-8, abs_tol=1e-12), csv_record
assert csv_record[10] == "否", csv_record

page, _ = request("/usage-breakdown/")
html = page.decode("utf-8")
assert "模型用量与费用" in html and "费用趋势" in html and "模型明细" in html and "请求明细" in html, html
print(f"通过：真实模型调用已记录，/usage-breakdown/ 页面入口、日期与模型筛选、令牌/费用汇总、请求详情及 CSV 导出正常（{model}，{input_tokens}+{output_tokens} tokens，USD {expected_cost:.8f}）。")
PY
