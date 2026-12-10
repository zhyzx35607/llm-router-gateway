#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

tmpdir="$(mktemp -d "$workspace_root/.routing-presets-smoke.XXXXXX")"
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
  rm -rf "$tmpdir"
}
trap cleanup EXIT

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
        self.send_json(200, {
            "id": "chatcmpl-routing-presets-smoke",
            "object": "chat.completion",
            "model": request["model"],
            "choices": [{"index": 0, "message": {"role": "assistant", "content": "ok"}, "finish_reason": "stop"}],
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
      - alias: fast
        model: demo-fast-upstream
      - alias: careful
        model: demo-careful-upstream
routing_presets: routing-presets.json
EOF

go build -o "$tmpdir/llm-router" ./cmd/llm-router
"$tmpdir/llm-router" --config "$tmpdir/gateway.yaml" > "$tmpdir/gateway.log" 2>&1 &
gateway_pid=$!
base="http://127.0.0.1:$gateway_port"
ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail "$base/v1/models" >/dev/null; then
    ready=1
    break
  fi
  sleep 0.05
done
if [[ "$ready" != 1 ]]; then
  cat "$tmpdir/gateway.log" >&2
  echo "网关未能启动" >&2
  exit 1
fi

curl --fail --silent --show-error "$base/dashboard/api/routing-presets" \
  -H 'Content-Type: application/json' \
  --data-binary '{"name":"fast-task","provider":"local","model":"fast","temperature":0.2,"max_tokens":64}' >/dev/null
curl --fail --silent --show-error "$base/dashboard/api/routing-presets" \
  -H 'Content-Type: application/json' \
  --data-binary '{"name":"careful-task","provider":"local","model":"careful","temperature":0.7,"max_tokens":256}' >/dev/null

for preset in fast-task careful-task; do
  curl --fail --silent --show-error -X POST \
    "$base/dashboard/api/routing-presets/$preset/activate" \
    -H 'Content-Type: application/json' --data-binary '{}' >/dev/null
  curl --fail --silent --show-error "$base/v1/chat/completions" \
    -H 'Content-Type: application/json' \
    --data-binary '{"model":"auto","messages":[{"role":"user","content":"hello"}]}' \
    > "$tmpdir/$preset-response.json"
done

python3 - "$tmpdir/provider.jsonl" "$tmpdir/fast-task-response.json" "$tmpdir/careful-task-response.json" <<'PY'
import json
import sys
from pathlib import Path

requests_path, fast_response_path, careful_response_path = map(Path, sys.argv[1:])
requests = [json.loads(line) for line in requests_path.read_text(encoding="utf-8").splitlines()]
expected = [
    ("demo-fast-upstream", 0.2, 64, fast_response_path),
    ("demo-careful-upstream", 0.7, 256, careful_response_path),
]
assert len(requests) == len(expected), f"upstream received {len(requests)} calls, expected 2"
for request, (model, temperature, max_tokens, response_path) in zip(requests, expected):
    assert request.get("model") == model, f"upstream received model {request.get('model')!r}, expected {model!r}"
    assert request.get("temperature") == temperature, f"upstream received wrong temperature for {model}"
    assert request.get("max_tokens") == max_tokens, f"upstream received wrong max_tokens for {model}"
    response = json.loads(response_path.read_text(encoding="utf-8"))
    assert response.get("model") == model, f"gateway response model {response.get('model')!r}, expected {model!r}"
    assert response.get("choices", [{}])[0].get("message", {}).get("content") == "ok", "gateway lost completion content"

print("路由方案切换验证通过：fast-task -> demo-fast-upstream，careful-task -> demo-careful-upstream。")
PY
