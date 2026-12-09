#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

if [[ "$#" -ne 2 ]]; then
  printf '用法：bash scripts/smoke-model-playground.sh <模型别名一> <模型别名二>\n' >&2
  printf '示例：bash scripts/smoke-model-playground.sh cloud cloud-4.1-mini\n' >&2
  exit 2
fi

base_url="${BASE_URL:-http://127.0.0.1:8080}"
python3 - "$base_url" "$1" "$2" <<'PY'
import json
import sys
import time
import urllib.error
import urllib.request

base_url, *models = sys.argv[1:]
base_url = base_url.rstrip("/")
prompt = "请用三句话解释为什么天空通常是蓝色，并在每句话中换行。"


def get_json(path):
    request = urllib.request.Request(base_url + path, headers={"Accept": "application/json"})
    with urllib.request.urlopen(request, timeout=15) as response:
        return json.load(response)


def request_history():
    return get_json("/api/requests?range=all").get("requests", [])


def stream_model(model):
    body = json.dumps({
        "model": model,
        "messages": [{"role": "user", "content": prompt}],
        "stream": True,
        "stream_options": {"include_usage": True},
    }).encode()
    request = urllib.request.Request(
        base_url + "/v1/chat/completions",
        data=body,
        headers={
            "Accept": "text/event-stream",
            "Content-Type": "application/json",
        },
    )
    started = time.monotonic()
    first_token = None
    answer = []
    usage = None
    with urllib.request.urlopen(request, timeout=180) as response:
        if response.status != 200:
            raise RuntimeError(f"模型 {model} 返回 HTTP {response.status}")
        print(f"\n模型 {model} 的流式回答", flush=True)
        for line in response:
            if not line.startswith(b"data:"):
                continue
            payload = line[5:].strip()
            if payload == b"[DONE]":
                break
            try:
                chunk = json.loads(payload)
            except json.JSONDecodeError:
                continue
            if chunk.get("usage") is not None:
                usage = chunk["usage"]
            choices = chunk.get("choices", [])
            if not choices:
                continue
            delta = choices[0].get("delta", {}).get("content", "")
            if not isinstance(delta, str) or not delta:
                continue
            if first_token is None:
                first_token = time.monotonic() - started
            answer.append(delta)
            print(delta, end="", flush=True)

    elapsed = time.monotonic() - started
    full_answer = "".join(answer)
    if not full_answer:
        raise RuntimeError(f"模型 {model} 未返回回答内容")
    print("\n完整回答", flush=True)
    print(full_answer, flush=True)
    first_token_text = "未收到回答" if first_token is None else f"{first_token:.2f} 秒"
    print(f"首字等待时间 {first_token_text}")
    print(f"总耗时 {elapsed:.2f} 秒")
    print("上游用量 " + (json.dumps(usage, ensure_ascii=False) if usage else "未提供"))


try:
    page = urllib.request.urlopen(base_url + "/model-playground", timeout=15)
    with page:
        if page.status != 200:
            raise RuntimeError(f"模型试用页返回 HTTP {page.status}")
    configured = {item.get("id") for item in get_json("/v1/models").get("data", [])}
    missing = [model for model in models if model not in configured]
    if missing:
        raise RuntimeError("网关未配置模型别名：" + ", ".join(missing))
    previous_ids = {item.get("id") for item in request_history()}

    print(f"网关 {base_url}")
    print("共同提示词 " + prompt)
    for model in models:
        stream_model(model)

    new_records = [
        item for item in request_history()
        if item.get("id") not in previous_ids and item.get("model") in models
    ]
    for model in models:
        records = [item for item in new_records if item.get("model") == model]
        completed = [item for item in records if item.get("status") == "completed"]
        if not completed:
            raise RuntimeError(f"请求记录中未找到模型 {model} 的成功调用")
        record = completed[-1]
        print(f"请求记录 {model} 状态={record.get('status')} HTTP={record.get('status_code')} 耗时={record.get('latency_ms')} 毫秒")
        print("记录用量 " + (json.dumps(record["usage"], ensure_ascii=False) if record.get("usage") else "未提供"))

    print("真实模型双模型流式冒烟完成。")
except (urllib.error.HTTPError, urllib.error.URLError, TimeoutError, RuntimeError, json.JSONDecodeError) as error:
    detail = getattr(error, "reason", None) or error
    if isinstance(error, urllib.error.HTTPError):
        try:
            detail = error.read().decode("utf-8", errors="replace") or error
        except OSError:
            detail = error
    print(f"真实模型实测未完成。网关或上游返回错误：{detail}", file=sys.stderr)
    sys.exit(1)
PY
