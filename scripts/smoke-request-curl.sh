#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/request-curl-smoke.XXXXXX")"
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
  rm -rf -- "$tmp_dir"
}
trap cleanup EXIT INT TERM

cd "$workspace_root"
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
gateway_url="http://127.0.0.1:$gateway_port"

cat >"$tmp_dir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])


class EchoProvider(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        if self.headers.get("Authorization"):
            self.send_error(401)
            return

        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        (root / "forwarded.json").write_text(
            json.dumps(request, ensure_ascii=False), encoding="utf-8"
        )
        response = {
            "id": "request-curl-smoke-response",
            "object": "chat.completion",
            "choices": [{
                "index": 0,
                "message": {"role": "assistant", "content": "request-curl-smoke-ok"},
                "finish_reason": "stop",
            }],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
        }
        body = json.dumps(response).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


server = ThreadingHTTPServer(("127.0.0.1", 0), EchoProvider)
(root / "provider-port").write_text(str(server.server_port), encoding="ascii")
server.serve_forever()
PY

python3 -u "$tmp_dir/provider.py" "$tmp_dir" >"$tmp_dir/provider.log" 2>&1 &
provider_pid=$!
provider_ready=0
for _ in $(seq 1 100); do
  if [[ -s "$tmp_dir/provider-port" ]]; then
    provider_ready=1
    break
  fi
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    cat "$tmp_dir/provider.log" >&2
    echo "Request-curl smoke provider did not start." >&2
    exit 1
  fi
  sleep 0.05
done
if [[ "$provider_ready" != 1 ]]; then
  cat "$tmp_dir/provider.log" >&2
  echo "Request-curl smoke provider did not start." >&2
  exit 1
fi
provider_port="$(cat "$tmp_dir/provider-port")"

python3 - "$tmp_dir/config.yaml" "$gateway_port" "$provider_port" <<'PY'
import pathlib
import sys

config_path = pathlib.Path(sys.argv[1])
gateway_port, provider_port = sys.argv[2:]
config_path.write_text(
    f'''server:
  address: "127.0.0.1:{gateway_port}"
providers:
  - name: request-curl-smoke
    base_url: "http://127.0.0.1:{provider_port}/v1"
    api_key: ""
    models:
      - alias: request-curl-smoke
        model: fixture-upstream-model
''',
    encoding="utf-8",
)
PY

go build -o "$tmp_dir/llm-router" ./cmd/llm-router
"$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

gateway_ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail "$gateway_url/" >/dev/null; then
    gateway_ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ "$gateway_ready" != 1 ]]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "Request-curl smoke gateway did not start at $gateway_url." >&2
  exit 1
fi

python3 - "$tmp_dir/request.json" <<'PY'
import json
import pathlib
import sys

request = {
    "model": "request-curl-smoke",
    "messages": [
        {"role": "system", "content": "Return the exact local smoke response."},
        {"role": "user", "content": "Echo this text: curl smoke's \"quoted\" message."},
    ],
    "temperature": 0.25,
    "max_tokens": 23,
    "stream": False,
}
pathlib.Path(sys.argv[1]).write_text(
    json.dumps(request, ensure_ascii=False), encoding="utf-8"
)
PY

curl --silent --show-error --fail \
  --header 'Content-Type: application/json' \
  --data-binary "@$tmp_dir/request.json" \
  "$gateway_url/dashboard/api/request-curl" >"$tmp_dir/examples.json"

python3 - "$tmp_dir/examples.json" "$tmp_dir/request.json" "$tmp_dir/generated-curl.sh" "$tmp_dir/generated-example.py" "$gateway_url" <<'PY'
import json
import pathlib
import sys

examples_path, request_path, curl_path, python_path = map(pathlib.Path, sys.argv[1:5])
gateway_url = sys.argv[5]
examples = json.loads(examples_path.read_text(encoding="utf-8"))
request = json.loads(request_path.read_text(encoding="utf-8"))
assert set(examples) == {"curl", "python", "javascript"}, examples.keys()
assert all(examples[name] for name in examples), "one or more generated examples are empty"

for language, example in examples.items():
    assert f"{gateway_url}/v1/chat/completions" in example, language
    assert "GATEWAY_API_KEY" in example, language
    assert "fixture-upstream-model" not in example, language
    assert "curl smoke" in example, language

compile(examples["python"], "generated_example.py", "exec")
curl_path.write_text(examples["curl"] + "\n", encoding="utf-8")
python_path.write_text(examples["python"], encoding="utf-8")
PY

# The generated command uses the gateway's client-key environment variable.
# The local gateway does not authenticate it, and the local provider has no key.
GATEWAY_API_KEY="request-curl-smoke-client" bash "$tmp_dir/generated-curl.sh" >"$tmp_dir/response.json"

python3 - "$tmp_dir/request.json" "$tmp_dir/forwarded.json" "$tmp_dir/response.json" <<'PY'
import json
import pathlib
import sys

request_path, forwarded_path, response_path = map(pathlib.Path, sys.argv[1:])
request = json.loads(request_path.read_text(encoding="utf-8"))
forwarded = json.loads(forwarded_path.read_text(encoding="utf-8"))
response = json.loads(response_path.read_text(encoding="utf-8"))

expected = dict(request)
expected["model"] = "fixture-upstream-model"
assert forwarded == expected, {"expected": expected, "forwarded": forwarded}
assert response["choices"][0]["message"]["content"] == "request-curl-smoke-ok", response
PY

echo "Request-curl smoke passed. The API generated all three examples, and the generated cURL request reached the credential-free local provider with the expected JSON."
