#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export SAMPLE_IMAGE="${SAMPLE_IMAGE:-$script_dir/../../gateway/vision_playground/examples/color-count.png}"
export BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
export MODEL="${MODEL:-}"

if [[ -z "$MODEL" ]]; then
  echo '未完成真实视觉模型验收，请设置 MODEL 为网关中已配置的视觉模型别名。' >&2
  exit 2
fi

python3 - <<'PY'
import base64
import json
import os
from pathlib import Path
import re
import subprocess
import sys

base_url = os.environ["BASE_URL"].rstrip("/")
model = os.environ["MODEL"]
image_path = Path(os.environ["SAMPLE_IMAGE"])
if not image_path.is_file():
    sys.exit("未完成真实视觉模型验收，找不到原创样例图片。")
image_bytes = image_path.read_bytes()
if not image_bytes.startswith(b"\x89PNG\r\n\x1a\n"):
    sys.exit("验收样例必须是 PNG 图片。")

# curl 直接执行待复制请求使用的 OpenAI 多模态格式，凭据只在运行时加入。
def call(messages):
    payload = {"model": model, "messages": messages, "stream": True}
    command = ["curl", "--silent", "--show-error", "--fail-with-body", "--no-buffer",
               "--max-time", "180", f"{base_url}/v1/chat/completions",
               "-H", "Content-Type: application/json", "--data-binary", "@-"]
    if os.environ.get("API_KEY"):
        command.extend(["-H", "Authorization: Bearer " + os.environ["API_KEY"]])
    response = subprocess.run(command, input=json.dumps(payload, ensure_ascii=False),
                              text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if response.returncode:
        sys.exit("未完成真实视觉模型验收，curl 请求失败，请检查网关、模型能力和上游配置。")
    pieces = []
    completed = False
    for line in response.stdout.splitlines():
        if not line.startswith("data:"):
            continue
        data = line[5:].strip()
        if data == "[DONE]":
            completed = True
            break
        event = json.loads(data)
        if event.get("error"):
            sys.exit("未完成真实视觉模型验收，上游在流式回答中返回错误。")
        for choice in event.get("choices", []):
            content = choice.get("delta", {}).get("content", "")
            if isinstance(content, str):
                pieces.append(content)
    answer = "".join(pieces).strip()
    if not completed or not answer:
        sys.exit("未完成真实视觉模型验收，未取得完整的流式文字回答。")
    return answer

messages = [{
    "role": "user",
    "content": [
        {"type": "text", "text": "识别图片中每一种几何形状的颜色和数量。只输出 JSON 对象，键用英文形状名 circle、square、triangle，每个值包含 color（英文颜色名）和 count（整数）。"},
        {"type": "image_url", "image_url": {
            "url": "data:image/png;base64," + base64.b64encode(image_bytes).decode("ascii")}},
    ],
}]
answer = call(messages)
print("首次视觉回答：" + answer)
match = re.search(r"\{.*\}", answer, re.S)
try:
    counts = json.loads(match.group() if match else answer)
except json.JSONDecodeError:
    sys.exit("验收失败，模型未按要求给出可核对的颜色数量 JSON。")
expected = {"circle": ("red", 3), "square": ("blue", 2), "triangle": ("yellow", 1)}
for shape, (color, count) in expected.items():
    actual = counts.get(shape, {})
    if str(actual.get("color", "")).casefold() != color or actual.get("count") != count:
        sys.exit("验收失败，模型识别的颜色或数量与原创图片不符。")

messages.extend([
    {"role": "assistant", "content": answer},
    {"role": "user", "content": "继续看同一张图片，所有几何形状共有多少个？只回答一个整数。"},
])
followup = call(messages)
print("同图追问回答：" + followup)
if re.findall(r"\d+", followup) != ["6"]:
    sys.exit("验收失败，同图追问未识别出六个形状。")
print("真实视觉模型验收通过，curl 图片请求、颜色数量和携图历史追问均已验证。")
PY
