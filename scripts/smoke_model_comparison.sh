#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_root="${TMPDIR:-/tmp}"
tmp_dir="$(mktemp -d "${tmp_root%/}/llm-router-model-comparison-smoke.XXXXXX")"
gateway_pid=""
provider_pid=""

cleanup() {
  status=$?
  trap - EXIT INT TERM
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
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

read -r gateway_port provider_port < <(python3 - <<'PY'
import socket

reservations = []
ports = []
for _ in range(2):
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    reservations.append(sock)
    ports.append(sock.getsockname()[1])
print(*ports)
for sock in reservations:
    sock.close()
PY
)

cat >"$tmp_dir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import sys


class Provider(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def _respond(self, status, body=b"", content_type="application/json"):
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if body:
            self.wfile.write(body)

    def do_GET(self):
        if self.path == "/health":
            self._respond(204, b"")
            return
        self._respond(404, json.dumps({"error": "not found"}).encode())

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self._respond(404, json.dumps({"error": "not found"}).encode())
            return
        if self.headers.get("Authorization") != "Bearer smoke-secret":
            self._respond(401, json.dumps({"error": "bad credentials"}).encode())
            return
        try:
            request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        except (ValueError, json.JSONDecodeError):
            self._respond(400, json.dumps({"error": "invalid JSON"}).encode())
            return
        if request.get("stream") is not True or request.get("stream_options", {}).get("include_usage") is not True:
            self._respond(400, json.dumps({"error": "expected streaming request with usage"}).encode())
            return
        model = request.get("model")
        if model == "fixture-fail":
            self._respond(503, json.dumps({"error": "fixture upstream failure"}).encode())
            return
        if model not in {"fixture-fast", "fixture-steady"}:
            self._respond(404, json.dumps({"error": "unknown model"}).encode())
            return

        events = [
            {"choices": [{"delta": {"content": f"answer:{model}"}}]},
            {"choices": [], "usage": {"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8}},
            "[DONE]",
        ]
        body = b"".join(
            ("data: " + (event if isinstance(event, str) else json.dumps(event)) + "\n\n").encode()
            for event in events
        )
        self._respond(200, body, "text/event-stream")

    def log_message(self, _format, *_args):
        pass


ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), Provider).serve_forever()
PY

cat >"$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:${gateway_port}"

providers:
  - name: smoke-local
    base_url: http://127.0.0.1:${provider_port}/v1
    api_key: smoke-secret
    models:
      - alias: smoke-fast
        model: fixture-fast
      - alias: smoke-steady
        model: fixture-steady
      - alias: smoke-fail
        model: fixture-fail
EOF

cd "$repo_root"
go build -o "$tmp_dir/gateway" ./cmd/llm-router
python3 "$tmp_dir/provider.py" "$provider_port" >"$tmp_dir/provider.log" 2>&1 &
provider_pid=$!

provider_ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail --max-time 0.2 "http://127.0.0.1:$provider_port/health" >/dev/null 2>&1; then
    provider_ready=1
    break
  fi
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    cat "$tmp_dir/provider.log" >&2
    echo "local OpenAI-compatible provider exited before becoming ready" >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$provider_ready" != 1 ]]; then
  cat "$tmp_dir/provider.log" >&2
  echo "local OpenAI-compatible provider did not become ready" >&2
  exit 1
fi

"$tmp_dir/gateway" -config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!
base_url="http://127.0.0.1:$gateway_port"
gateway_ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail --max-time 0.2 "$base_url/dashboard/api/model-compare/models" >/dev/null 2>&1; then
    gateway_ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    echo "gateway exited before becoming ready" >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$gateway_ready" != 1 ]]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "gateway did not become ready at $base_url" >&2
  exit 1
fi

python3 - "$base_url" <<'PY'
from concurrent.futures import ThreadPoolExecutor
import json
import sys
import urllib.error
import urllib.request


base_url = sys.argv[1]
endpoint = base_url + "/dashboard/api/model-compare/run"


def get_models():
    request = urllib.request.Request(
        base_url + "/dashboard/api/model-compare/models",
        headers={"Accept": "application/json"},
    )
    with urllib.request.urlopen(request, timeout=5) as response:
        assert response.status == 200
        return json.load(response)["models"]


models = get_models()
by_alias = {model["alias"]: model for model in models}
expected_aliases = {"smoke-fast", "smoke-steady", "smoke-fail"}
assert set(by_alias) == expected_aliases, models


def run_model(alias):
    model = by_alias[alias]
    body = json.dumps({
        "model_id": model["id"],
        "prompt": "Return a short fixture answer.",
        "system_prompt": "Be deterministic.",
    }).encode()
    request = urllib.request.Request(
        endpoint,
        data=body,
        headers={"Accept": "application/json", "Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=10) as response:
            return response.status, json.load(response)
    except urllib.error.HTTPError as error:
        return error.code, json.loads(error.read())


def assert_success(alias, result):
    status, payload = result
    upstream_model = by_alias[alias]["upstream_model"]
    assert status == 200, (alias, status, payload)
    assert payload["model_id"] == by_alias[alias]["id"], payload
    assert payload["upstream_model"] == upstream_model, payload
    assert payload["response"] == "answer:" + upstream_model, payload
    assert payload["usage"]["total_tokens"] == 8, payload
    assert not payload.get("error"), payload


with ThreadPoolExecutor(max_workers=2) as pool:
    initial_results = list(pool.map(run_model, ["smoke-fast", "smoke-steady"]))
for alias, result in zip(["smoke-fast", "smoke-steady"], initial_results):
    assert_success(alias, result)

with ThreadPoolExecutor(max_workers=2) as pool:
    mixed_results = list(pool.map(run_model, ["smoke-fast", "smoke-fail"]))
successful = [result for result in mixed_results if result[0] == 200]
failed = [result for result in mixed_results if result[0] != 200]
assert len(successful) == 1 and len(failed) == 1, mixed_results
assert_success("smoke-fast", successful[0])
failure_status, failure_payload = failed[0]
assert failure_status == 502, (failure_status, failure_payload)
assert failure_payload["model_id"] == by_alias["smoke-fail"]["id"], failure_payload
assert failure_payload.get("error") == "上游返回 HTTP 503", failure_payload
assert "fixture upstream failure" not in json.dumps(failure_payload), failure_payload

print("PASS: two model results returned; a failing model did not suppress the successful result.")
PY
