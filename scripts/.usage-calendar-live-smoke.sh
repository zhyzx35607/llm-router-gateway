#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

# 默认使用本机 Ollama；也支持显式指定两个真实 OpenAI 兼容模型端点。
upstream_base_url_a="${USAGE_BREAKDOWN_BASE_URL_A:-${USAGE_BREAKDOWN_BASE_URL:-${OPENAI_BASE_URL:-http://127.0.0.1:11434/v1}}}"
upstream_base_url_b="${USAGE_BREAKDOWN_BASE_URL_B:-${USAGE_BREAKDOWN_BASE_URL:-${OPENAI_BASE_URL:-http://127.0.0.1:11434/v1}}}"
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

OPENAI_BASE_URL_A="$upstream_base_url_a" \
OPENAI_BASE_URL_B="$upstream_base_url_b" \
OPENAI_API_KEY="$upstream_api_key" \
USAGE_BREAKDOWN_UPSTREAM_MODEL="${USAGE_BREAKDOWN_UPSTREAM_MODEL:-}" \
USAGE_BREAKDOWN_UPSTREAM_MODEL_A="${USAGE_BREAKDOWN_UPSTREAM_MODEL_A:-}" \
USAGE_BREAKDOWN_UPSTREAM_MODEL_B="${USAGE_BREAKDOWN_UPSTREAM_MODEL_B:-}" \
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
base_url_a = os.environ["OPENAI_BASE_URL_A"].rstrip("/")
base_url_b = os.environ["OPENAI_BASE_URL_B"].rstrip("/")
api_key = os.environ["OPENAI_API_KEY"]
default_model = os.environ["USAGE_BREAKDOWN_UPSTREAM_MODEL"]
model_a = os.environ["USAGE_BREAKDOWN_UPSTREAM_MODEL_A"] or default_model
model_b = os.environ["USAGE_BREAKDOWN_UPSTREAM_MODEL_B"] or default_model

def is_local_endpoint(base_url):
    endpoint = urllib.parse.urlsplit(base_url)
    try:
        local_endpoint = endpoint.hostname == "localhost" or ipaddress.ip_address(endpoint.hostname or "").is_loopback
    except ValueError:
        local_endpoint = False
    if endpoint.scheme not in ("http", "https") or not endpoint.hostname:
        raise SystemExit("请将 USAGE_BREAKDOWN_BASE_URL_A/B 或 OPENAI_BASE_URL 设置为真实模型的 HTTP(S) 兼容端点。")
    return local_endpoint

for base_url in {base_url_a, base_url_b}:
    if not is_local_endpoint(base_url) and not api_key:
        raise SystemExit("外部模型端点需设置 OPENAI_API_KEY；本机 Ollama 等无认证端点可留空。")

def list_models(base_url):
    headers = {"Authorization": "Bearer " + api_key} if api_key else {}
    request = urllib.request.Request(base_url + "/models", headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            models = json.loads(response.read()).get("data", [])
        return [item.get("id") for item in models if isinstance(item.get("id"), str) and item["id"]]
    except Exception as error:
        raise SystemExit("无法读取真实模型目录；请先启动本地模型服务，或设置 USAGE_BREAKDOWN_UPSTREAM_MODEL_A/B。") from error

models_a = list_models(base_url_a) if not model_a else []
models_b = list_models(base_url_b) if not model_b else []
if not model_a:
    if not models_a:
        raise SystemExit("模型 A 的模型目录为空；请先在服务中下载模型，或设置 USAGE_BREAKDOWN_UPSTREAM_MODEL_A。")
    model_a = "gpt-4o-mini" if "gpt-4o-mini" in models_a else models_a[0]
if not model_b:
    if base_url_a == base_url_b and len(models_a) > 1 and models_a[0] == model_a:
        model_b = models_a[1]
    elif models_b:
        model_b = models_b[0]
    else:
        raise SystemExit("模型 B 的模型目录为空；请先在服务中下载模型，或设置 USAGE_BREAKDOWN_UPSTREAM_MODEL_B。")
if model_a == model_b:
    raise SystemExit("模型 A/B 指向相同上游模型 ID；请设置两个不同的 USAGE_BREAKDOWN_UPSTREAM_MODEL_A/B。")

alias_a = os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_A"]
alias_b = os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_B"]
if not alias_a or not alias_b or alias_a == alias_b:
    raise SystemExit("USAGE_BREAKDOWN_MODEL_ALIAS_A/B 必须是两个不同的网关模型别名。")

config = {
    "server": {"address": f"127.0.0.1:{port}"},
    "usage_costs": "usage-costs.json",
    "providers": [{
        "name": f"smoke-provider-{suffix}",
        "base_url": base_url,
        "api_key": "${OPENAI_API_KEY}",
        "models": [{
            "alias": alias,
            "model": model,
            "input_cost_per_1k_tokens": float(os.environ["USAGE_BREAKDOWN_INPUT_USD_PER_1K"]),
            "output_cost_per_1k_tokens": float(os.environ["USAGE_BREAKDOWN_OUTPUT_USD_PER_1K"]),
        }],
    } for suffix, base_url, alias, model in (
        ("a", base_url_a, os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_A"], model_a),
        ("b", base_url_b, os.environ["USAGE_BREAKDOWN_MODEL_ALIAS_B"], model_b),
    )],
}
with open(config_path, "w", encoding="utf-8") as stream:
    json.dump(config, stream)
print(f"真实模型配置：{alias_a} -> {model_a}；{alias_b} -> {model_b}。")
PY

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
today_text = today.isoformat()
single_day = {"from": today_text, "to": today_text}
wide_range = {
    "from": (today - datetime.timedelta(days=1)).isoformat(),
    "to": (today + datetime.timedelta(days=1)).isoformat(),
}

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
        "client_label": "密钥 · " + hashlib.sha256(client_key.encode()).hexdigest()[:8],
        "input_tokens": input_tokens,
        "output_tokens": output_tokens,
        "estimated_cost_usd": input_tokens * input_rate / 1000 + output_tokens * output_rate / 1000,
    }

records = []
for client_key, client_name in ((client_key_a, "客户端 A"), (client_key_b, "客户端 B")):
    for model, model_name in ((model_a, "模型 A"), (model_b, "模型 B")):
        record = send_chat(model, client_key, f"请用一句简短的话介绍你自己。验收组合：{client_name}、{model_name}。")
        record["client_name"] = client_name
        record["provider"] = "smoke-provider-a" if model == model_a else "smoke-provider-b"
        records.append(record)

def close(actual, expected, context):
    assert isinstance(actual, (int, float)) and math.isclose(actual, expected, rel_tol=1e-8, abs_tol=1e-12), (context, actual, expected)

def assert_breakdown(data, expected_records, context):
    actual_by_id = {item["id"]: item for item in data["requests"]}
    assert set(actual_by_id) == {item["id"] for item in expected_records}, (context, data)

    for expected in expected_records:
        actual = actual_by_id[expected["id"]]
        assert actual["client_id"] == expected["client_id"], (context, actual)
        assert actual["client_label"] == expected["client_label"], (context, actual)
        assert actual["model"] == expected["model"] and actual["provider"] == expected["provider"], (context, actual)
        assert actual["status"] == "completed" and actual["status_code"] == 200, (context, actual)
        assert isinstance(actual["latency_ms"], int) and actual["latency_ms"] >= 0, (context, actual)
        assert actual["input_tokens"] == expected["input_tokens"], (context, actual)
        assert actual["output_tokens"] == expected["output_tokens"], (context, actual)
        close(actual["estimated_cost_usd"], expected["estimated_cost_usd"], (context, actual))
        assert datetime.datetime.fromisoformat(actual["created_at"].replace("Z", "+00:00")).date() == today, actual
        assert client_key_a not in json.dumps(actual) and client_key_b not in json.dumps(actual), actual

    input_tokens = sum(item["input_tokens"] for item in expected_records)
    output_tokens = sum(item["output_tokens"] for item in expected_records)
    expected_cost = sum(item["estimated_cost_usd"] for item in expected_records)
    summary = data["summary"]
    assert summary["requests"] == len(expected_records), (context, summary)
    if expected_records:
        assert summary["input_tokens"] == input_tokens and summary["output_tokens"] == output_tokens, (context, summary)
    else:
        assert summary["input_tokens"] is None and summary["output_tokens"] is None, (context, summary)
    assert summary["unknown_usage_requests"] == 0 and summary["unpriced_requests"] == 0, (context, summary)
    latencies = [actual_by_id[item["id"]]["latency_ms"] for item in expected_records]
    if latencies:
        close(summary["average_latency_ms"], sum(latencies) / len(latencies), (context, summary))
        close(summary["estimated_cost_usd"], expected_cost, (context, summary))
    else:
        assert summary["average_latency_ms"] is None and summary["estimated_cost_usd"] is None, (context, summary)

    expected_groups = {}
    for item in expected_records:
        key = (item["client_id"], item["model"], item["provider"])
        expected_groups.setdefault(key, []).append(item)
    actual_groups = {(row["client_id"], row["model"], row["provider"]): row for row in data["rows"]}
    assert set(actual_groups) == set(expected_groups), (context, data["rows"])
    for key, group in expected_groups.items():
        row = actual_groups[key]
        assert row["client_label"] == group[0]["client_label"], (context, row)
        assert row["requests"] == len(group), (context, row)
        assert row["input_tokens"] == sum(item["input_tokens"] for item in group), (context, row)
        assert row["output_tokens"] == sum(item["output_tokens"] for item in group), (context, row)
        close(row["average_latency_ms"], sum(actual_by_id[item["id"]]["latency_ms"] for item in group) / len(group), (context, row))
        close(row["estimated_cost_usd"], sum(item["estimated_cost_usd"] for item in group), (context, row))
        assert row["unknown_usage_requests"] == 0 and row["unpriced_requests"] == 0, (context, row)

def csv_rows(path, filters, expected_header, expected_keys):
    body, headers = request(path + "?" + query(filters))
    assert "text/csv" in headers.get("Content-Type", ""), headers
    text_body = body.decode("utf-8-sig")
    assert all(key not in text_body for key in (client_key_a, client_key_b)), (path, "raw API client key leaked")
    parsed = list(csv.reader(io.StringIO(text_body)))
    assert parsed and parsed[0] == expected_header, (path, parsed)
    assert all(len(row) == len(expected_header) for row in parsed[1:]), (path, parsed)
    assert len(parsed) - 1 == expected_keys, (path, parsed)
    return [dict(zip(expected_header, row)) for row in parsed[1:]]

request_header = ["请求 ID", "请求时间", "客户端", "客户端标识", "服务商", "模型", "状态", "HTTP 状态码", "延迟（毫秒）", "输入令牌", "输出令牌", "估算费用（USD）", "用量未知", "价格未配置"]
summary_header = ["客户端", "客户端标识", "服务商", "模型", "请求数", "输入令牌", "输出令牌", "平均延迟（毫秒）", "估算费用（USD）", "用量未知请求", "价格未配置请求"]

def assert_exports(filters, data, context):
    request_rows = csv_rows("/dashboard/api/usage-breakdown/requests/export.csv", filters, request_header, len(data["requests"]))
    request_by_id = {row["请求 ID"]: row for row in request_rows}
    assert set(request_by_id) == {item["id"] for item in data["requests"]}, (context, request_rows)
    for item in data["requests"]:
        row = request_by_id[item["id"]]
        assert row["请求时间"] == item["created_at"]
        assert row["客户端"] == item["client_label"] and row["客户端标识"] == item["client_id"]
        assert row["服务商"] == item["provider"] and row["模型"] == item["model"]
        assert row["状态"] == item["status"]
        assert row["HTTP 状态码"] == (str(item["status_code"]) if item["status_code"] > 0 else "")
        assert row["延迟（毫秒）"] == (str(item["latency_ms"]) if item["latency_ms"] is not None else "")
        assert row["输入令牌"] == (str(item["input_tokens"]) if item["input_tokens"] is not None else "")
        assert row["输出令牌"] == (str(item["output_tokens"]) if item["output_tokens"] is not None else "")
        close(float(row["估算费用（USD）"]), item["estimated_cost_usd"], (context, row))
        assert row["用量未知"] == ("是" if item["unknown_usage"] else "否")
        assert row["价格未配置"] == ("是" if item["unpriced"] else "否")

    summary_rows = csv_rows("/dashboard/api/usage-breakdown/export.csv", filters, summary_header, len(data["rows"]))
    summary_by_key = {(row["客户端标识"], row["模型"], row["服务商"]): row for row in summary_rows}
    assert set(summary_by_key) == {(row["client_id"], row["model"], row["provider"]) for row in data["rows"]}, (context, summary_rows)
    for item in data["rows"]:
        row = summary_by_key[(item["client_id"], item["model"], item["provider"])]
        assert row["客户端"] == item["client_label"]
        assert row["请求数"] == str(item["requests"])
        assert row["输入令牌"] == (str(item["input_tokens"]) if item["input_tokens"] is not None else "")
        assert row["输出令牌"] == (str(item["output_tokens"]) if item["output_tokens"] is not None else "")
        close(float(row["平均延迟（毫秒）"]), item["average_latency_ms"], (context, row))
        close(float(row["估算费用（USD）"]), item["estimated_cost_usd"], (context, row))
        assert row["用量未知请求"] == str(item["unknown_usage_requests"])
        assert row["价格未配置请求"] == str(item["unpriced_requests"])

single_day_data = get_breakdown(single_day)
assert_breakdown(single_day_data, records, "UTC 单日")
assert sorted(single_day_data["models"]) == sorted([model_a, model_b]), single_day_data["models"]
assert {client["client_id"] for client in single_day_data["clients"]} == {item["client_id"] for item in records}, single_day_data["clients"]
assert_exports(single_day, single_day_data, "UTC 单日完整结果")

wide_data = get_breakdown(wide_range)
assert_breakdown(wide_data, records, "扩展日期范围")
assert_exports(wide_range, wide_data, "扩展日期范围完整结果")

for client_id in {item["client_id"] for item in records}:
    filters = {**single_day, "client_id": client_id}
    data = get_breakdown(filters)
    expected = [item for item in records if item["client_id"] == client_id]
    assert_breakdown(data, expected, "按客户端筛选")
    assert_exports(filters, data, "按客户端筛选导出")
for model in (model_a, model_b):
    filters = {**single_day, "model": model}
    data = get_breakdown(filters)
    expected = [item for item in records if item["model"] == model]
    assert_breakdown(data, expected, "按模型筛选")
    assert_exports(filters, data, "按模型筛选导出")
for expected in records:
    filters = {**single_day, "model": expected["model"], "client_id": expected["client_id"]}
    data = get_breakdown(filters)
    assert_breakdown(data, [expected], "按客户端和模型筛选")
    assert_exports(filters, data, "按客户端和模型筛选导出")

for adjacent_date in ((today - datetime.timedelta(days=1)).isoformat(), (today + datetime.timedelta(days=1)).isoformat()):
    empty_date = get_breakdown({"from": adjacent_date, "to": adjacent_date})
    assert_breakdown(empty_date, [], "无匹配 UTC 日期")

first = single_day_data["requests"][0]
deep_link = "/dashboard/?request_id=" + urllib.parse.quote(first["id"], safe="") + "#requests"
dashboard, _ = request(deep_link)
assert b'id="requests"' in dashboard, "dashboard deep link target is missing"
detail_body, _ = request("/api/requests/" + urllib.parse.quote(first["id"], safe=""))
detail = json.loads(detail_body)["request"]
assert detail["id"] == first["id"] and detail["model"] == first["model"], detail
assert detail["status"] == first["status"] and detail["status_code"] == first["status_code"], detail
assert detail["usage"]["prompt_tokens"] == first["input_tokens"]
assert detail["usage"]["completion_tokens"] == first["output_tokens"]
assert "estimated_cost_usd" in detail, detail

calendar_body, calendar_headers = request("/dashboard/api/usage-calendar?" + query(single_day))
assert "application/json" in calendar_headers.get("Content-Type", ""), calendar_headers
calendar = json.loads(calendar_body)
assert calendar.get("time_zone") == "UTC", calendar
calendar_rows = calendar.get("days", [])
assert len(calendar_rows) == 2, calendar_rows
expected_by_model = {model: [item for item in records if item["model"] == model] for model in (model_a, model_b)}
actual_by_model = {row["model"]: row for row in calendar_rows}
assert set(actual_by_model) == set(expected_by_model), calendar_rows
for model, expected in expected_by_model.items():
    row = actual_by_model[model]
    assert row["date"] == today_text and row["requests"] == len(expected), row
    assert row["input_tokens"] == sum(item["input_tokens"] for item in expected), row
    assert row["output_tokens"] == sum(item["output_tokens"] for item in expected), row
    close(row["estimated_cost_usd"], sum(item["estimated_cost_usd"] for item in expected), ("日历", row))
    filtered_body, _ = request("/dashboard/api/usage-calendar?" + query({**single_day, "model": model}))
    filtered = json.loads(filtered_body)
    assert [item["model"] for item in filtered["days"]] == [model], filtered

calendar_csv, calendar_csv_headers = request("/dashboard/api/usage-calendar/export.csv?" + query(single_day))
assert "text/csv" in calendar_csv_headers.get("Content-Type", ""), calendar_csv_headers
calendar_records = list(csv.reader(io.StringIO(calendar_csv.decode("utf-8-sig"))))
calendar_header = ["日期", "服务商", "模型", "请求数", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用（USD）", "已知费用小计（USD）", "用量未知请求", "价格未配置请求"]
assert calendar_records[0] == calendar_header and len(calendar_records) == 3, calendar_records
csv_by_model = {row[2]: row for row in calendar_records[1:]}
for model, expected in expected_by_model.items():
    row = csv_by_model[model]
    assert row[0] == today_text and int(row[3]) == len(expected), row
    assert int(row[4]) == sum(item["input_tokens"] for item in expected)
    assert int(row[5]) == sum(item["output_tokens"] for item in expected)
    close(float(row[7]), sum(item["estimated_cost_usd"] for item in expected), ("日历 CSV", row))
    close(float(row[8]), sum(item["estimated_cost_usd"] for item in expected), ("已知费用小计", row))
    assert row[9:] == ["0", "0"], row
calendar_page, _ = request("/usage-calendar/")
calendar_html = calendar_page.decode("utf-8")
for text in ("开始日期", "结束日期", "逐日模型明细", "导出 CSV", "统计时区：UTC"):
    assert text in calendar_html, text
print(f"新用量日历真实核对通过：UTC 单日含两个模型各 2 次；日期与模型筛选、界面、CSV、令牌和手算费用一致（USD {sum(item['estimated_cost_usd'] for item in records):.8f}）。")

page, _ = request("/usage-breakdown/")
html = page.decode("utf-8")
assert "模型用量与费用" in html and "请求明细" in html, html
expected_input = single_day_data["summary"]["input_tokens"]
expected_output = single_day_data["summary"]["output_tokens"]
expected_cost = single_day_data["summary"]["estimated_cost_usd"]
print(f"通过：{len(records)} 次真实请求覆盖 2 个 API 客户端 × 2 个模型；按客户端、模型和 UTC 日期筛选及两类 CSV 逐字段对账，明细跳转、令牌、延迟、费用均匹配（{model_a}/{model_b}，{expected_input}+{expected_output} tokens，USD {expected_cost:.8f}）。")
for client_name in ("客户端 A", "客户端 B"):
    for model in (model_a, model_b):
        selected = [record for record in records if record["client_name"] == client_name and record["model"] == model]
        details = {item["id"]: item for item in single_day_data["requests"]}
        request_item = details[selected[0]["id"]]
        print(f"  {client_name} / {model}：输入 {request_item['input_tokens']}、输出 {request_item['output_tokens']} tokens；延迟 {request_item['latency_ms']} ms；估算费用 USD {request_item['estimated_cost_usd']:.8f}。")
print(f"  单日汇总：{single_day_data['summary']['requests']} 次，平均延迟 {single_day_data['summary']['average_latency_ms']:.2f} ms，输入 {expected_input}、输出 {expected_output} tokens，估算费用 USD {expected_cost:.8f}。")
PY
