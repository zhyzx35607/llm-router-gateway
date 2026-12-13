#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/request-templates-smoke.XXXXXX")"
provider_pid=
gateway_pid=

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
  rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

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
gateway_url="http://127.0.0.1:$gateway_port"

go build -o "$tmp_dir/llm-router" ./cmd/llm-router
python3 scripts/demo_provider.py \
  --name "request-template-local" \
  --port "$provider_port" \
  --echo-prompt >"$tmp_dir/provider.log" 2>&1 &
provider_pid=$!

python3 - "$tmp_dir/gateway.yaml" "$gateway_port" "$provider_port" <<'PY'
import sys
from pathlib import Path

config_path = Path(sys.argv[1])
gateway_port, provider_port = sys.argv[2:]
config_path.write_text(
    f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: local-smoke-provider
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: ""
    models:
      - alias: local-smoke
        model: demo-request-template-model

request_templates: request-templates.json
''',
    encoding="utf-8",
)
PY

start_gateway() {
  "$tmp_dir/llm-router" --config "$tmp_dir/gateway.yaml" >"$tmp_dir/gateway.log" 2>&1 &
  gateway_pid=$!
  for _ in $(seq 1 100); do
    if curl --silent --fail "$gateway_url/v1/models" >/dev/null; then
      return
    fi
    if ! kill -0 "$gateway_pid" 2>/dev/null; then
      cat "$tmp_dir/gateway.log" >&2
      echo "Gateway exited before becoming ready" >&2
      exit 1
    fi
    sleep 0.05
  done
  cat "$tmp_dir/gateway.log" >&2
  echo "Gateway did not become ready at $gateway_url" >&2
  exit 1
}

start_gateway

REQUEST_TEMPLATE_SMOKE_URL="$gateway_url" REQUEST_TEMPLATE_SMOKE_DIR="$tmp_dir" python3 <<'PY'
import json
import os
import time
import urllib.error
import urllib.request
from pathlib import Path

base_url = os.environ["REQUEST_TEMPLATE_SMOKE_URL"].rstrip("/")
scratch = Path(os.environ["REQUEST_TEMPLATE_SMOKE_DIR"])
request_payload = {
    "model": "local-smoke",
    "messages": [
        {"role": "system", "content": "Be concise."},
        {"role": "user", "content": "REQUEST_TEMPLATE_SMOKE_MARKER"},
    ],
    "temperature": 0.65,
    "max_tokens": 47,
}


def request(path, method="GET", value=None):
    headers = {"Accept": "application/json"}
    body = None
    if value is not None:
        headers["Content-Type"] = "application/json"
        body = json.dumps(value).encode()
    req = urllib.request.Request(base_url + path, data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=30) as response:
            data = response.read()
            return json.loads(data) if data else {}
    except urllib.error.HTTPError as error:
        detail = error.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {path} returned HTTP {error.code}: {detail}") from None
    except urllib.error.URLError as error:
        raise RuntimeError(f"{method} {path} failed: {error.reason}") from None


for attempt in range(80):
    try:
        request("/dashboard/api/request-templates")
        break
    except RuntimeError:
        if attempt == 79:
            raise RuntimeError("gateway request-template API did not become ready")
        time.sleep(0.25)

# Produce a real history record, then use its replay payload as a template,
# matching the dashboard's create-from-history flow.
completion = request("/v1/chat/completions", "POST", request_payload)
answer = completion.get("choices", [{}])[0].get("message", {}).get("content")
if answer != "request-template-local echo:\nREQUEST_TEMPLATE_SMOKE_MARKER":
    raise RuntimeError(f"local provider did not echo the history request: {answer!r}")

history = request("/api/requests?range=all").get("requests", [])
record = next((item for item in history if item.get("content") == answer), None)
if record is None:
    raise RuntimeError("real chat request was not recorded in history")
if record.get("model") != "local-smoke" or record.get("upstream_model") != "demo-request-template-model":
    raise RuntimeError(f"history did not retain configured model routing: {record}")
detail = request(f"/api/requests/{record['id']}")
replay_request = detail.get("replay_request")
if not isinstance(replay_request, dict):
    raise RuntimeError("request history did not expose its replay payload")
for key in ("model", "messages", "temperature", "max_tokens"):
    if replay_request.get(key) != request_payload.get(key):
        raise RuntimeError(f"history replay payload lost {key}: {replay_request}")

created = request(
    "/dashboard/api/request-templates",
    "POST",
    {
        "name": "Request from history",
        "description": "Created from a real local request history entry.",
        "request": replay_request,
    },
)
template_id = created.get("id")
if not template_id:
    raise RuntimeError("template creation returned no id")

updated_value = {
    "name": "Request from history (updated)",
    "description": "Updated and persisted across a gateway restart.",
    "request": replay_request,
}
updated = request(f"/dashboard/api/request-templates/{template_id}", "PUT", updated_value)
if updated.get("name") != updated_value["name"] or updated.get("request") != replay_request:
    raise RuntimeError("template update did not preserve the saved request")

templates = request("/dashboard/api/request-templates").get("templates", [])
if not any(item.get("id") == template_id for item in templates):
    raise RuntimeError("saved template was missing from the template list")
(scratch / "template-id").write_text(template_id, encoding="utf-8")
PY

kill "$gateway_pid" 2>/dev/null || true
wait "$gateway_pid" 2>/dev/null || true
gateway_pid=
start_gateway

REQUEST_TEMPLATE_SMOKE_URL="$gateway_url" REQUEST_TEMPLATE_SMOKE_DIR="$tmp_dir" python3 <<'PY'
import json
import os
import urllib.error
import urllib.request
from pathlib import Path

base_url = os.environ["REQUEST_TEMPLATE_SMOKE_URL"].rstrip("/")
scratch = Path(os.environ["REQUEST_TEMPLATE_SMOKE_DIR"])
template_id = (scratch / "template-id").read_text(encoding="utf-8")


def request(path, method="GET", value=None):
    headers = {"Accept": "application/json"}
    body = None
    if value is not None:
        headers["Content-Type"] = "application/json"
        body = json.dumps(value).encode()
    req = urllib.request.Request(base_url + path, data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=30) as response:
            data = response.read()
            return json.loads(data) if data else {}
    except urllib.error.HTTPError as error:
        detail = error.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {path} returned HTTP {error.code}: {detail}") from None


templates = request("/dashboard/api/request-templates").get("templates", [])
saved = next((item for item in templates if item.get("id") == template_id), None)
if saved is None:
    raise RuntimeError("saved request template was not reloaded after gateway restart")
if saved.get("name") != "Request from history (updated)":
    raise RuntimeError(f"updated template name was not persisted: {saved}")
payload = saved.get("request")
if not isinstance(payload, dict):
    raise RuntimeError("reloaded template has no request payload")
if payload.get("model") != "local-smoke":
    raise RuntimeError(f"saved model setting was not retained: {payload}")
if payload.get("temperature") != 0.65 or payload.get("max_tokens") != 47:
    raise RuntimeError(f"saved generation settings were not retained: {payload}")
if payload.get("messages") != [
    {"role": "system", "content": "Be concise."},
    {"role": "user", "content": "REQUEST_TEMPLATE_SMOKE_MARKER"},
]:
    raise RuntimeError(f"saved messages were not retained: {payload}")

completion = request("/v1/chat/completions", "POST", payload)
answer = completion.get("choices", [{}])[0].get("message", {}).get("content")
if answer != "request-template-local echo:\nREQUEST_TEMPLATE_SMOKE_MARKER":
    raise RuntimeError(f"saved request did not produce the expected echo: {answer!r}")

history = request("/api/requests?range=all").get("requests", [])
record = next((item for item in history if item.get("content") == answer), None)
if record is None:
    raise RuntimeError("submitted saved request was not recorded in gateway history")
if record.get("model") != "local-smoke" or record.get("upstream_model") != "demo-request-template-model":
    raise RuntimeError(f"saved request used unexpected model routing: {record}")
replay = request(f"/api/requests/{record['id']}").get("replay_request", {})
for key in ("model", "messages", "temperature", "max_tokens"):
    if replay.get(key) != payload.get(key):
        raise RuntimeError(f"submitted request did not retain {key}: {replay}")

print("Request-template smoke test passed: history capture, create/update/list, restart persistence, and replay.")
print(f"Local provider response: {answer}")
PY
