#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

tmpdir="$(mktemp -d "$workspace_root/.routing-playground-smoke.XXXXXX")"
provider_pid=
gateway_pid=

cleanup() {
  local exit_code=$?
  trap - EXIT INT TERM
  if [[ -n "$gateway_pid" ]]; then
    kill -TERM -- "-$gateway_pid" 2>/dev/null || kill -TERM "$gateway_pid" 2>/dev/null || true
  fi
  if [[ -n "$provider_pid" ]]; then
    kill -TERM "$provider_pid" 2>/dev/null || true
  fi
  if [[ -n "$gateway_pid" ]]; then
    wait "$gateway_pid" 2>/dev/null || true
  fi
  if [[ -n "$provider_pid" ]]; then
    wait "$provider_pid" 2>/dev/null || true
  fi
  if ! rm -rf -- "$tmpdir"; then
    echo "无法清理冒烟测试临时目录：$tmpdir" >&2
    exit 1
  fi
  exit "$exit_code"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

mkdir -p "$tmpdir/tmp"

cat > "$tmpdir/provider.py" <<'PY'
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

port_file = Path(sys.argv[1])
requests_file = Path(sys.argv[2])


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/v1/models":
            self.send_error(404)
            return
        self.send_json(200, {"object": "list", "data": []})

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        with requests_file.open("a", encoding="utf-8") as output:
            output.write(json.dumps(request) + "\n")
        model = request["model"]
        self.send_json(200, {
            "id": "chatcmpl-routing-playground-smoke",
            "object": "chat.completion",
            "model": model,
            "choices": [{
                "index": 0,
                "message": {"role": "assistant", "content": f"selected upstream: {model}"},
                "finish_reason": "stop",
            }],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
        })

    def send_json(self, status, value):
        body = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
port_file.write_text(str(server.server_address[1]), encoding="utf-8")
server.serve_forever()
PY

python3 "$tmpdir/provider.py" "$tmpdir/provider.port" "$tmpdir/provider.jsonl" &
provider_pid=$!
for _ in $(seq 1 100); do
  if [[ -s "$tmpdir/provider.port" ]]; then
    break
  fi
  sleep 0.05
done
if [[ ! -s "$tmpdir/provider.port" ]]; then
  echo "本地兼容服务商未能启动" >&2
  exit 1
fi

provider_port="$(cat "$tmpdir/provider.port")"
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
cat > "$tmpdir/gateway.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: local
    base_url: "http://127.0.0.1:$provider_port/v1"
    models:
      - alias: incoming
        model: demo-incoming-upstream
      - alias: default
        model: demo-default-upstream
      - alias: route-model
        model: demo-route-model-upstream
      - alias: route-task
        model: demo-route-task-upstream
      - alias: route-context
        model: demo-route-context-upstream
EOF

if command -v setsid >/dev/null 2>&1; then
  setsid env TMPDIR="$tmpdir/tmp" \
    go run ./cmd/llm-router --config "$tmpdir/gateway.yaml" >"$tmpdir/gateway.log" 2>&1 &
else
  env TMPDIR="$tmpdir/tmp" \
    go run ./cmd/llm-router --config "$tmpdir/gateway.yaml" >"$tmpdir/gateway.log" 2>&1 &
fi
gateway_pid=$!
base="http://127.0.0.1:$gateway_port"

ready=0
for _ in $(seq 1 300); do
  if curl --silent --fail "$base/v1/models" >/dev/null; then
    ready=1
    break
  fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then
  cat "$tmpdir/gateway.log" >&2
  echo "网关未能启动" >&2
  exit 1
fi

post_json() {
  curl --fail --silent --show-error "$base$1" \
    -H 'Content-Type: application/json' --data-binary "$2"
}

curl --fail --silent --show-error "$base/dashboard/api/routing-rules/models" > "$tmpdir/models.json"
python3 - "$tmpdir/models.json" <<'PY'
import json
import sys
from pathlib import Path

models = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))["models"]
aliases = {model["alias"] for model in models}
expected = {"incoming", "default", "route-model", "route-task", "route-context"}
assert expected <= aliases, f"configured models missing from management API: {expected - aliases}"
PY

post_json /dashboard/api/routing-rules \
  '{"name":"按模型名分流","enabled":true,"match":{"model":"incoming"},"model":"route-model"}' >/dev/null
post_json /dashboard/api/routing-rules \
  '{"name":"按任务标签分流","enabled":true,"match":{"task":"coding"},"model":"route-task"}' >/dev/null
post_json /dashboard/api/routing-rules \
  '{"name":"按上下文长度分流","enabled":true,"match":{"context_min":20},"model":"route-context"}' >/dev/null

curl --fail --silent --show-error "$base/dashboard/api/routing-rules" > "$tmpdir/rules.json"
read -r model_rule_id task_rule_id context_rule_id < <(python3 - "$tmpdir/rules.json" <<'PY'
import json
import sys
from pathlib import Path

rules = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))["rules"]
by_name = {rule["name"]: rule["id"] for rule in rules}
names = ["按模型名分流", "按任务标签分流", "按上下文长度分流"]
assert all(name in by_name for name in names), "created rules missing from management API"
print(*(by_name[name] for name in names))
PY
)

expect_preview() {
  local request_body="$1"
  local selected_model="$2"
  local rule_name="$3"
  local result
  result="$(post_json /dashboard/api/routing-rules/preview "$request_body")"
  python3 - "$result" "$selected_model" "$rule_name" <<'PY'
import json
import sys

result = json.loads(sys.argv[1])
assert result.get("matched") is True, f"expected a rule match: {result}"
assert result.get("selected_model") == sys.argv[2], f"unexpected preview target: {result}"
rule = result.get("rule") or {}
assert rule.get("name") == sys.argv[3], f"unexpected matched rule: {result}"
PY
}

expect_no_match() {
  local result
  result="$(post_json /dashboard/api/routing-rules/preview \
    '{"model":"default","task":"writing","context_length":5}')"
  python3 - "$result" <<'PY'
import json
import sys

result = json.loads(sys.argv[1])
assert result.get("matched") is False, f"expected no matching rule: {result}"
PY
}

send_chat() {
  local index="$1"
  local request_body="$2"
  local expected_upstream_model="$3"
  local expected_alias="$4"
  curl --fail --silent --show-error "$base/v1/chat/completions" \
    -H 'Content-Type: application/json' --data-binary "$request_body" \
    -D "$tmpdir/headers-$index.txt" > "$tmpdir/response-$index.json"
  python3 - "$tmpdir/response-$index.json" "$expected_upstream_model" "$tmpdir/headers-$index.txt" "$expected_alias" "$request_body" <<'PY'
import json
import sys
from pathlib import Path

response = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
expected = f"selected upstream: {sys.argv[2]}"
actual = response.get("choices", [{}])[0].get("message", {}).get("content")
assert actual == expected, f"completion came from {actual!r}, expected {expected!r}"
headers = Path(sys.argv[3]).read_text(encoding="utf-8").lower()
assert f"x-llm-router-model: {sys.argv[4]}" in headers, headers
requested_model = json.loads(sys.argv[5])["model"]
assert f"x-llm-router-requested-model: {requested_model}" in headers, headers
PY
}

expect_preview '{"model":"incoming","task":"coding","context_length":25}' \
  route-model '按模型名分流'
send_chat 1 '{"model":"incoming","context_length":5,"messages":[{"role":"user","content":"hello"}]}' \
  demo-route-model-upstream route-model

send_chat 2 '{"model":"default","task_tag":"coding","context_length":5,"messages":[{"role":"user","content":"write code"}]}' \
  demo-route-task-upstream route-task
send_chat 3 '{"model":"default","context_length":25,"messages":[{"role":"user","content":"long context"}]}' \
  demo-route-context-upstream route-context

post_json "/dashboard/api/routing-rules/$task_rule_id/move" '{"direction":"up"}' >/dev/null
expect_preview '{"model":"incoming","task":"coding","context_length":25}' \
  route-task '按任务标签分流'
send_chat 4 '{"model":"incoming","task_tag":"coding","context_length":25,"messages":[{"role":"user","content":"write code"}]}' \
  demo-route-task-upstream route-task

post_json "/dashboard/api/routing-rules/$task_rule_id/enabled" '{"enabled":false}' >/dev/null
expect_preview '{"model":"incoming","task":"coding","context_length":25}' \
  route-model '按模型名分流'
send_chat 5 '{"model":"incoming","task_tag":"coding","context_length":25,"messages":[{"role":"user","content":"write code"}]}' \
  demo-route-model-upstream route-model

post_json "/dashboard/api/routing-rules/$model_rule_id/enabled" '{"enabled":false}' >/dev/null
expect_preview '{"model":"incoming","task_tag":"coding","context_length":25}' \
  route-context '按上下文长度分流'
send_chat 6 '{"model":"incoming","task_tag":"coding","context_length":25,"messages":[{"role":"user","content":"write code"}]}' \
  demo-route-context-upstream route-context

post_json "/dashboard/api/routing-rules/$context_rule_id/enabled" '{"enabled":false}' >/dev/null
expect_no_match
send_chat 7 '{"model":"default","task_tag":"writing","context_length":5,"messages":[{"role":"user","content":"hello"}]}' \
  demo-default-upstream default

python3 - "$tmpdir/provider.jsonl" <<'PY'
import json
import sys
from pathlib import Path

requests = [
    json.loads(line)
    for line in Path(sys.argv[1]).read_text(encoding="utf-8").splitlines()
]
actual = [request["model"] for request in requests]
expected = [
    "demo-route-model-upstream",
    "demo-route-task-upstream",
    "demo-route-context-upstream",
    "demo-route-task-upstream",
    "demo-route-model-upstream",
    "demo-route-context-upstream",
    "demo-default-upstream",
]
assert actual == expected, f"upstream model sequence was {actual}, expected {expected}"
for request in requests:
    assert "task_tag" not in request and "context_length" not in request, request
print("路由规则实跑验证通过：预览、模型名/任务/上下文匹配、优先级、启停和默认路由均符合预期。")
PY
