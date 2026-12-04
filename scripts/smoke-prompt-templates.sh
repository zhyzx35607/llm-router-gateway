#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

if [[ -z "${OPENAI_BASE_URL:-}" || -z "${OPENAI_API_KEY:-}" ]]; then
  echo "Set OPENAI_BASE_URL and OPENAI_API_KEY to a reachable OpenAI-compatible provider." >&2
  echo "PROMPT_TEMPLATE_MODEL selects the gateway model alias (default cloud)." >&2
  echo "PROMPT_TEMPLATE_UPSTREAM_MODEL selects the provider model (default gpt-4o-mini)." >&2
  exit 2
fi

smoke_dir="$workspace_root/.prompt-template-smoke.$$"
mkdir -p "$smoke_dir"
gateway_pid=

cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$smoke_dir"
}
trap cleanup EXIT

model_alias="${PROMPT_TEMPLATE_MODEL:-cloud}"
upstream_model="${PROMPT_TEMPLATE_UPSTREAM_MODEL:-}"
port="${PROMPT_TEMPLATE_SMOKE_PORT:-$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')}"

python3 - "$smoke_dir/config.yaml" "$port" "$model_alias" "$upstream_model" <<'PY'
import json
import os
import sys
import urllib.error
import urllib.request

config_path, port, alias, upstream_model = sys.argv[1:]
if not upstream_model:
    models_url = os.environ["OPENAI_BASE_URL"].rstrip("/") + "/models"
    models_request = urllib.request.Request(
        models_url,
        headers={"Authorization": "Bearer " + os.environ["OPENAI_API_KEY"]},
    )
    try:
        with urllib.request.urlopen(models_request, timeout=15) as response:
            available = json.loads(response.read()).get("data", [])
        model_ids = [item.get("id") for item in available if isinstance(item.get("id"), str) and item["id"]]
    except (urllib.error.HTTPError, urllib.error.URLError, json.JSONDecodeError):
        model_ids = []
    upstream_model = "gpt-4o-mini" if "gpt-4o-mini" in model_ids else (model_ids[0] if model_ids else "gpt-4o-mini")
config = {
    "server": {"address": f"127.0.0.1:{port}"},
    "providers": [{
        "name": "smoke-provider",
        "base_url": os.environ["OPENAI_BASE_URL"],
        "api_key": "${OPENAI_API_KEY}",
        "models": [{"alias": alias, "model": upstream_model}],
    }],
    "prompt_templates": "prompt-templates.json",
    "chat_workspace": "chat-workspace.json",
}
with open(config_path, "w", encoding="utf-8") as stream:
    json.dump(config, stream)
PY

mkdir -p "$smoke_dir/go-cache" "$smoke_dir/go-tmp" "$smoke_dir/go-mod"
GOCACHE="$smoke_dir/go-cache" GOTMPDIR="$smoke_dir/go-tmp" GOMODCACHE="$smoke_dir/go-mod" \
  go build -o "$smoke_dir/llm-router" ./cmd/llm-router
"$smoke_dir/llm-router" --config "$smoke_dir/config.yaml" >"$smoke_dir/gateway.log" 2>&1 &
gateway_pid=$!
base_url="http://127.0.0.1:$port"

ready=0
for _ in $(seq 1 80); do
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
  echo "Prompt template smoke could not start the gateway." >&2
  exit 1
fi

PROMPT_TEMPLATE_SMOKE_URL="$base_url" PROMPT_TEMPLATE_SMOKE_MODEL="$model_alias" python3 <<'PY'
import json
import os
import time
import urllib.error
import urllib.parse
import urllib.request

base_url = os.environ["PROMPT_TEMPLATE_SMOKE_URL"].rstrip("/")
model = os.environ["PROMPT_TEMPLATE_SMOKE_MODEL"]


def request(path, method="GET", value=None):
    headers = {"Accept": "application/json"}
    body = None
    if value is not None:
        headers["Content-Type"] = "application/json"
        body = json.dumps(value).encode()
    req = urllib.request.Request(base_url + path, data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=120) as response:
            if response.status == 204:
                return {}
            return json.loads(response.read())
    except urllib.error.HTTPError as error:
        raise RuntimeError(f"{method} {path} returned HTTP {error.code}") from None
    except urllib.error.URLError as error:
        raise RuntimeError(f"{method} {path} failed: {error.reason}") from None


models = request("/dashboard/api/model-presets/models").get("models", [])
if model not in {item.get("id") for item in models}:
    raise RuntimeError(f"configured gateway model {model!r} is unavailable")

template_prompt = (
    "Create a three-bullet summary for {{audience}}. Keep each bullet grounded in the source text.\n\n"
    "Source text:\n{{source_text}}"
)
template_input = {
    "name": "Prompt template smoke",
    "description": "A saved template created by the end-to-end smoke check.",
    "prompt": template_prompt,
}
created = request("/dashboard/api/prompt-templates", "POST", template_input)
template = created.get("template", created)
template_id = template.get("id")
if not template_id:
    raise RuntimeError("template creation returned no id")

templates = request("/dashboard/api/prompt-templates").get("templates", [])
if not any(item.get("id") == template_id for item in templates):
    raise RuntimeError("created template was not present in the saved template library")

values = {
    "audience": "a new teammate",
    "source_text": "PROMPT_TEMPLATE_SMOKE_SOURCE\nA short project update with two completed tasks and one open question.",
}
rendered = request(
    "/dashboard/api/prompt-templates/render",
    "POST",
    {"prompt": template_prompt, "values": values},
).get("rendered_prompt")
expected = template_prompt.replace("{{audience}}", values["audience"]).replace(
    "{{source_text}}", values["source_text"]
)
if rendered != expected:
    raise RuntimeError("template rendering did not preserve the filled multiline values")

completion = request(
    "/v1/chat/completions",
    "POST",
    {"model": model, "messages": [{"role": "user", "content": rendered}], "stream": False},
)
choices = completion.get("choices", [])
answer = choices[0].get("message", {}).get("content", "") if choices else ""
if not isinstance(answer, str) or not answer.strip():
    raise RuntimeError("configured provider returned no assistant response")

chat = request(
    "/dashboard/api/chats",
    "POST",
    {"title": "Prompt template smoke", "system_instruction": "", "model": model, "messages": []},
)
chat_id = chat.get("id")
if not chat_id:
    raise RuntimeError("conversation creation returned no id")
messages = [
    {"role": "user", "content": rendered, "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())},
    {"role": "assistant", "content": answer, "model": model, "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())},
]
chat_path = "/dashboard/api/chats/" + urllib.parse.quote(chat_id, safe="")
request(
    chat_path,
    "PUT",
    {"title": "Prompt template smoke", "system_instruction": "", "model": model, "messages": messages},
)
saved = request(chat_path)
if not any(message.get("role") == "user" and message.get("content") == rendered for message in saved.get("messages", [])):
    raise RuntimeError("saved conversation did not contain the exact rendered prompt")

print(f"Created and rendered template {template_id}, sent a provider request, and verified conversation {chat_id}.")
PY
