#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
sample_image="${SAMPLE_IMAGE:-$script_dir/sample.png}"
base_url="${BASE_URL:-http://127.0.0.1:8080}"
model="${MODEL:-}"
expected_terms="${EXPECTED_TERMS:-orange cat,red bowl,vision test}"

if [[ -z "$model" ]]; then
  echo 'Set MODEL to the configured vision model alias.' >&2
  exit 2
fi
if [[ ! -f "$sample_image" ]]; then
  echo "Sample image not found: $sample_image" >&2
  exit 2
fi

BASE_URL="${base_url%/}" MODEL="$model" API_KEY="${API_KEY:-}" \
  SAMPLE_IMAGE="$sample_image" EXPECTED_TERMS="$expected_terms" python3 - <<'PY'
import base64
import json
import os
import re
import sys
import urllib.error
import urllib.request

base_url = os.environ["BASE_URL"]
model = os.environ["MODEL"]
image_path = os.environ["SAMPLE_IMAGE"]
expected_terms = [term.strip() for term in os.environ["EXPECTED_TERMS"].split(",") if term.strip()]

if not image_path.lower().endswith(".png"):
    sys.exit("sample image must be a PNG file")
with open(image_path, "rb") as image_file:
    image_bytes = image_file.read()
if not image_bytes.startswith(b"\x89PNG\r\n\x1a\n"):
    sys.exit("sample image is not a valid PNG file")
image_data = base64.b64encode(image_bytes).decode("ascii")

payload = {
    "model": model,
    "messages": [{
        "role": "user",
        "content": [
            {"type": "text", "text": "What objects are visible, and what exact words appear on the yellow sign?"},
            {"type": "image_url", "image_url": {"url": f"data:image/png;base64,{image_data}"}},
        ],
    }],
    "stream": True,
}
headers = {
    "Accept": "text/event-stream",
    "Content-Type": "application/json",
}
api_key = os.environ.get("API_KEY", "")
if api_key:
    headers["Authorization"] = f"Bearer {api_key}"

request = urllib.request.Request(
    f"{base_url}/v1/chat/completions",
    data=json.dumps(payload).encode("utf-8"),
    headers=headers,
    method="POST",
)
answer_parts = []
try:
    with urllib.request.urlopen(request, timeout=180) as response:
        if response.status < 200 or response.status >= 300:
            raise RuntimeError(f"gateway returned HTTP {response.status}")
        for raw_line in response:
            line = raw_line.decode("utf-8", errors="replace").strip()
            if not line.startswith("data:"):
                continue
            event_data = line[5:].strip()
            if event_data == "[DONE]":
                break
            try:
                event = json.loads(event_data)
            except json.JSONDecodeError:
                continue
            if event.get("error"):
                raise RuntimeError("gateway streamed an error response")
            for choice in event.get("choices", []):
                content = choice.get("delta", {}).get("content", "")
                if isinstance(content, str):
                    answer_parts.append(content)
                elif isinstance(content, list):
                    answer_parts.extend(
                        item.get("text", "") for item in content
                        if isinstance(item, dict) and isinstance(item.get("text"), str)
                    )
except urllib.error.HTTPError as error:
    raise SystemExit(f"gateway returned HTTP {error.code}") from None
except urllib.error.URLError:
    raise SystemExit("could not connect to the configured gateway") from None
except TimeoutError:
    raise SystemExit("timed out waiting for the vision model") from None
except RuntimeError as error:
    raise SystemExit(str(error)) from None

answer = "".join(answer_parts).strip()
if not answer:
    sys.exit("gateway returned no streamed text")
print(f"Model: {model}")
print(f"Answer: {answer}")

def normalize(value):
    return re.sub(r"[^a-z0-9]+", " ", value.casefold()).strip()

normalized_answer = normalize(answer)
missing = [term for term in expected_terms if normalize(term) not in normalized_answer]
if missing:
    sys.exit("answer did not mention expected sample details: " + ", ".join(missing))
print("Vision playground smoke check passed.")
PY
