#!/usr/bin/env bash
set -euo pipefail

if [[ -z "${OPENAI_API_KEY:-}" && -z "${USAGE_COSTS_API_KEY:-}" && -z "${USAGE_COSTS_BASE_URL:-}" && -z "${GOAL_PROXY_BASE_URL:-}" ]]; then
  echo "请设置 OPENAI_API_KEY，或指定无需凭据的 USAGE_COSTS_BASE_URL。" >&2
  exit 2
fi

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
provider_base_url="${USAGE_COSTS_BASE_URL:-${GOAL_PROXY_BASE_URL:-${OPENAI_BASE_URL:-https://api.openai.com/v1}}}"
if [[ -n "${USAGE_COSTS_PROVIDER:-}" ]]; then
  export USAGE_COSTS_PROVIDER
elif [[ -n "${USAGE_COSTS_BASE_URL:-}" || -n "${GOAL_PROXY_BASE_URL:-}" ]]; then
  export USAGE_COSTS_PROVIDER="openai-compatible"
else
  export USAGE_COSTS_PROVIDER="openai"
fi
export USAGE_COSTS_MODEL="${USAGE_COSTS_MODEL:-gpt-4o-mini}"
if [[ -n "${USAGE_COSTS_API_KEY+x}" ]]; then
  export USAGE_COSTS_API_KEY
elif [[ -z "${USAGE_COSTS_BASE_URL:-}" && -z "${GOAL_PROXY_BASE_URL:-}" ]]; then
  export USAGE_COSTS_API_KEY="${OPENAI_API_KEY:-}"
else
  export USAGE_COSTS_API_KEY=""
fi
verification_dir="$workspace_root/.tmp-verification"
mkdir -p "$verification_dir"
runtime_dir="$(mktemp -d "$verification_dir/usage-costs-live.XXXXXX")"
gateway_pid=
cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$runtime_dir"
}
trap cleanup EXIT

gateway_port="$(python3 - <<'PY'
import socket
sock = socket.socket()
sock.bind(("127.0.0.1", 0))
print(sock.getsockname()[1])
sock.close()
PY
)"

cat >"$runtime_dir/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
usage_costs: usage-costs.json
providers:
  - name: ${USAGE_COSTS_PROVIDER}
    base_url: "${provider_base_url}"
    api_key: "\${USAGE_COSTS_API_KEY}"
    models:
      - alias: live-usage-costs-smoke
        model: ${USAGE_COSTS_MODEL}
YAML

go build -o "$runtime_dir/llm-router" ./cmd/llm-router
"$runtime_dir/llm-router" --config "$runtime_dir/config.yaml" >"$runtime_dir/gateway.log" 2>&1 & gateway_pid=$!
base_url="http://127.0.0.1:$gateway_port"
ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail "$base_url/v1/models" >/dev/null; then ready=1; break; fi
  sleep 0.25
done
if [[ "$ready" != 1 ]]; then
  echo "真实供应商冒烟网关未能启动。" >&2
  exit 1
fi

python3 - "$base_url" "$workspace_root/docs/usage-costs-live-evidence.md" <<'PY'
import csv, datetime, io, json, math, os, sys, urllib.error, urllib.parse, urllib.request

base, evidence_path = sys.argv[1:]
model = "live-usage-costs-smoke"
provider = os.environ["USAGE_COSTS_PROVIDER"]
upstream_model = os.environ["USAGE_COSTS_MODEL"]
rates = {"currency": "USD", "input_cost_per_1m_tokens": 1.0,
         "output_cost_per_1m_tokens": 2.0, "cached_input_cost_per_1m_tokens": 1.0}

def request(path, body=None, method="GET", accept="application/json"):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data=data, method=method,
        headers={"Content-Type": "application/json", "Accept": accept})
    try:
        with urllib.request.urlopen(req, timeout=180) as response:
            return response.status, response.read().decode()
    except urllib.error.HTTPError as error:
        raise RuntimeError(f"网关请求返回 HTTP {error.code}：{path}") from None
    except urllib.error.URLError as error:
        raise RuntimeError(f"网关请求未完成：{path}（{error.reason.__class__.__name__}）") from None

def json_request(path, body=None, method="GET"):
    status, content = request(path, body, method)
    if status != 200:
        raise RuntimeError(f"网关请求返回 HTTP {status}：{path}")
    return json.loads(content)

def check_usage(value, label):
    usage = value.get("usage")
    if not isinstance(usage, dict):
        raise RuntimeError(f"{label} 响应未返回用量")
    required = ("prompt_tokens", "completion_tokens", "total_tokens")
    if any(not isinstance(usage.get(key), int) or usage[key] < 0 for key in required):
        raise RuntimeError(f"{label} 响应用量字段不完整")
    return usage

def read_stream(content):
    usage = None
    for line in content.splitlines():
        if not line.startswith("data: ") or line[6:] == "[DONE]":
            continue
        try:
            chunk = json.loads(line[6:])
        except json.JSONDecodeError:
            continue
        if isinstance(chunk.get("usage"), dict):
            usage = chunk["usage"]
    if usage is None:
        raise RuntimeError("流式响应未返回用量")
    return check_usage({"usage": usage}, "流式")

json_request("/dashboard/api/usage-costs/prices", {
    "model": model, "provider": provider, **rates,
}, "PUT")

normal_payload = {"model": model, "messages": [{"role": "user", "content": "只回复 OK。"}],
                  "max_tokens": 8, "temperature": 0}
normal_status, normal_text = request("/v1/chat/completions", normal_payload, "POST")
if normal_status != 200:
    raise RuntimeError(f"普通请求返回 HTTP {normal_status}")
normal_usage = check_usage(json.loads(normal_text), "普通")

stream_payload = {**normal_payload, "stream": True, "stream_options": {"include_usage": True}}
stream_status, stream_text = request("/v1/chat/completions", stream_payload, "POST", "text/event-stream")
if stream_status != 200:
    raise RuntimeError(f"流式请求返回 HTTP {stream_status}")
stream_usage = read_stream(stream_text)

today = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")
query = urllib.parse.urlencode({"from": today, "to": today, "provider": provider, "model": model})
summary = json_request("/dashboard/api/usage-costs?" + query)
rows = [row for row in summary["days"] if row["date"] == today and row["model"] == model]
if len(rows) != 1:
    raise RuntimeError("仪表盘汇总未返回唯一的今日模型记录")
row = rows[0]
if row["requests"] != 2 or row["unknown_usage_requests"] != 0 or row["currency"] != "USD":
    raise RuntimeError("仪表盘汇总请求数、用量覆盖或币种不符")
known_usage_requests = row["requests"] - row["unknown_usage_requests"]
coverage = known_usage_requests * 100 / row["requests"]
input_sum = normal_usage["prompt_tokens"] + stream_usage["prompt_tokens"]
output_sum = normal_usage["completion_tokens"] + stream_usage["completion_tokens"]
expected_cost = (input_sum * rates["input_cost_per_1m_tokens"] +
                 output_sum * rates["output_cost_per_1m_tokens"]) / 1_000_000
if row["input_tokens"] != input_sum or row["output_tokens"] != output_sum:
    raise RuntimeError("仪表盘令牌汇总与真实请求响应不符")
if not math.isclose(row["estimated_cost"], expected_cost, rel_tol=1e-10, abs_tol=1e-12):
    raise RuntimeError("仪表盘费用与按已知价格手算的结果不符")

csv_status, csv_text = request("/dashboard/api/usage-costs/export.csv?" + query, accept="text/csv")
if csv_status != 200:
    raise RuntimeError(f"CSV 导出返回 HTTP {csv_status}")
csv_rows = list(csv.DictReader(io.StringIO(csv_text)))
if len(csv_rows) != 1 or csv_rows[0]["币种"] != "USD":
    raise RuntimeError("CSV 未返回唯一的 USD 汇总记录")
if int(csv_rows[0]["输入令牌"]) != input_sum or int(csv_rows[0]["输出令牌"]) != output_sum:
    raise RuntimeError("CSV 令牌汇总与真实请求响应不符")
if not math.isclose(float(csv_rows[0]["估算费用"]), expected_cost, rel_tol=1e-10, abs_tol=1e-12):
    raise RuntimeError("CSV 费用与按已知价格手算的结果不符")

dashboard_status, dashboard_html = request("/dashboard")
if dashboard_status != 200 or "用量账单" not in dashboard_html or 'id="usage-coverage"' not in dashboard_html:
    raise RuntimeError("主仪表盘未提供用量账单页面")

now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
formula = (f"(({normal_usage['prompt_tokens']} + {stream_usage['prompt_tokens']}) × 1.0 + "
           f"({normal_usage['completion_tokens']} + {stream_usage['completion_tokens']}) × 2.0) ÷ 1,000,000")
report = f"""# 真实供应商用量账单冒烟证据

- 执行时间：{now}
- 供应商模型：{provider} `{upstream_model}`
- 普通请求：HTTP {normal_status}；输入 {normal_usage['prompt_tokens']}、输出 {normal_usage['completion_tokens']}、合计 {normal_usage['total_tokens']} 令牌
- 流式请求：HTTP {stream_status}；输入 {stream_usage['prompt_tokens']}、输出 {stream_usage['completion_tokens']}、合计 {stream_usage['total_tokens']} 令牌
- 用于验收的单价：USD 1.0 / 百万输入令牌，USD 2.0 / 百万输出令牌；缓存输入单价与输入单价相同。此单价只用于验收计算，不表示供应商当前账单价格。
- 手算：`{formula} = USD {expected_cost:.12f}`
- 仪表盘 API：今日已知用量覆盖率 {coverage:.1f}%（{known_usage_requests}/{row['requests']}），输入 {row['input_tokens']}、输出 {row['output_tokens']} 令牌，估算费用 USD {row['estimated_cost']:.12f}
- CSV：HTTP {csv_status}，币种 USD；令牌数、币种和费用与仪表盘汇总一致
- 页面：主仪表盘 HTTP {dashboard_status}，包含“用量账单”入口
- 凭据与模型回答正文未写入此证据文件。
"""
with open(evidence_path, "w", encoding="utf-8") as evidence:
    evidence.write(report)
print("通过：真实供应商普通与流式请求、令牌汇总、手算费用及 CSV 均一致。")
print("脱敏证据已保存到 docs/usage-costs-live-evidence.md")
PY
