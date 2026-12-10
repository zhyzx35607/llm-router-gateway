#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

smoke_dir="$(mktemp -d "$workspace_root/.prompt-template-smoke.XXXXXX")"
gateway_pid=
provider_pid=

cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
  rm -rf "$smoke_dir"
}
trap cleanup EXIT

read -r gateway_port provider_port < <(python3 <<'PY'
import socket

sockets = []
try:
    for _ in range(2):
        listener = socket.socket()
        listener.bind(("127.0.0.1", 0))
        sockets.append(listener)
    print(*(listener.getsockname()[1] for listener in sockets))
finally:
    for listener in sockets:
        listener.close()
PY
)

python3 scripts/demo_provider.py \
  --name "local-model" \
  --port "$provider_port" \
  --echo-prompt >"$smoke_dir/provider.log" 2>&1 &
provider_pid=$!

python3 - "$smoke_dir/config.yaml" "$gateway_port" "$provider_port" <<'PY'
import json
import sys

config_path, gateway_port, provider_port = sys.argv[1:]
config = {
    "server": {"address": f"127.0.0.1:{gateway_port}"},
    "providers": [{
        "name": "local-smoke-provider",
        "base_url": f"http://127.0.0.1:{provider_port}/v1",
        "api_key": "",
        "models": [{"alias": "local-smoke", "model": "demo-budget-model"}],
    }],
    "prompt_templates": "prompt-templates.json",
    "model_presets": "model-presets.json",
    "chat_workspace": "chat-workspace.json",
    "prompt_batches": "prompt-batches.json",
    "usage_costs": "usage-costs.json",
}
with open(config_path, "w", encoding="utf-8") as stream:
    json.dump(config, stream)
PY

go build -o "$smoke_dir/llm-router" ./cmd/llm-router
"$smoke_dir/llm-router" --config "$smoke_dir/config.yaml" >"$smoke_dir/gateway.log" 2>&1 &
gateway_pid=$!

PROMPT_TEMPLATE_SMOKE_URL="http://127.0.0.1:$gateway_port" python3 <<'PY'
import json
import os
import time
import urllib.error
import urllib.request

base_url = os.environ["PROMPT_TEMPLATE_SMOKE_URL"].rstrip("/")


def request(path, method="GET", value=None):
    headers = {"Accept": "application/json"}
    body = None
    if value is not None:
        headers["Content-Type"] = "application/json"
        body = json.dumps(value).encode()
    req = urllib.request.Request(base_url + path, data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=30) as response:
            if response.status == 204:
                return {}
            data = response.read()
            return json.loads(data) if data else {}
    except urllib.error.HTTPError as error:
        detail = error.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {path} returned HTTP {error.code}: {detail}") from None
    except urllib.error.URLError as error:
        raise RuntimeError(f"{method} {path} failed: {error.reason}") from None


for _ in range(80):
    try:
        request("/dashboard/api/model-presets/models")
        break
    except RuntimeError:
        time.sleep(0.25)
else:
    raise RuntimeError("gateway did not become ready")

with urllib.request.urlopen(base_url + "/", timeout=10) as response:
    dashboard = response.read().decode("utf-8")
for expected in ('id="template-model"', "发送给模型", "复制回答"):
    if expected not in dashboard:
        raise RuntimeError(f"dashboard is missing template control {expected!r}")

models = request("/dashboard/api/model-presets/models").get("models", [])
if "local-smoke" not in {model.get("id") for model in models}:
    raise RuntimeError("configured local model was not available to the template model selector")

initial = {
    "name": "本地提示词烟测",
    "description": "用于验证本地端点的提示词模板。",
    "prompt": "Summarize {{topic}} for {{audience}}.",
}
created = request("/dashboard/api/prompt-templates", "POST", initial)
created = created.get("template", created)
template_id = created.get("id")
if not template_id:
    raise RuntimeError("template creation returned no id")

updated = {
    "name": "本地提示词烟测（已编辑）",
    "description": "验证创建、编辑和变量替换。",
    "prompt": "Write an update for {{audience}}.\n\nSource:\n{{topic}}",
}
saved = request(f"/dashboard/api/prompt-templates/{template_id}", "PUT", updated)
if saved.get("prompt") != updated["prompt"]:
    raise RuntimeError("edited template was not saved")

templates = request("/dashboard/api/prompt-templates").get("templates", [])
if not any(template.get("id") == template_id for template in templates):
    raise RuntimeError("saved template was missing from the template library")

duplicate = request(f"/dashboard/api/prompt-templates/{template_id}/duplicate", "POST", {})
duplicate_id = duplicate.get("id")
if not duplicate_id or duplicate.get("prompt") != updated["prompt"]:
    raise RuntimeError("template duplication did not retain the saved prompt")

values = {
    "audience": "the platform team",
    "topic": "LOCAL_PROMPT_SMOKE_MARKER\nThe routing migration passed.",
}
rendered = request(
    "/dashboard/api/prompt-templates/render",
    "POST",
    {"prompt": updated["prompt"], "values": values},
).get("rendered_prompt")
expected_prompt = updated["prompt"].replace("{{audience}}", values["audience"]).replace(
    "{{topic}}", values["topic"]
)
if rendered != expected_prompt:
    raise RuntimeError("preview did not preserve filled variable values")

result = request(
    f"/dashboard/api/prompt-templates/{template_id}/run",
    "POST",
    {"model": "local-smoke", "values": values},
)
completion = result.get("completion", {})
choices = completion.get("choices", [])
answer = choices[0].get("message", {}).get("content", "") if choices else ""
if result.get("rendered_prompt") != expected_prompt:
    raise RuntimeError("request result did not include the filled prompt")
if answer != f"local-model echo:\n{expected_prompt}":
    raise RuntimeError("local provider did not receive the substituted prompt or return it in the result")

for template_id_to_delete in (duplicate_id, template_id):
    request(f"/dashboard/api/prompt-templates/{template_id_to_delete}", "DELETE")
remaining = request("/dashboard/api/prompt-templates").get("templates", [])
if any(template.get("id") in {template_id, duplicate_id} for template in remaining):
    raise RuntimeError("deleted templates remained in the saved template library")

print("本地烟测通过：模板创建、编辑、复制、变量预览、真实网关请求、结果查看和删除均已验证。")
print(f"模型回答：{answer}")
PY
