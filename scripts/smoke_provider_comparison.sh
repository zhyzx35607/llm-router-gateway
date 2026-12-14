#!/usr/bin/env bash
set -Eeuo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/model-compare-provider-smoke.XXXXXX")"
gateway_pid=""
provider_pid=""

cleanup() {
  local exit_code=$?
  trap - EXIT INT TERM
  for pid in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
    fi
  done
  for pid in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$pid" ]]; then
      wait "$pid" 2>/dev/null || true
    fi
  done
  rm -rf "$tmp_dir"
  exit "$exit_code"
}
trap cleanup EXIT INT TERM

mkdir -p "$tmp_dir/artifacts" "$tmp_dir/go-cache" "$tmp_dir/go-tmp"

ports="$(python3 - <<'PY'
import socket

reservations = []
try:
    for _ in range(3):
        reservation = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        reservation.bind(("127.0.0.1", 0))
        reservations.append(reservation)
    print(*(reservation.getsockname()[1] for reservation in reservations))
finally:
    for reservation in reservations:
        reservation.close()
PY
)"
read -r gateway_port success_port failure_port <<<"$ports"
base_url="http://127.0.0.1:$gateway_port"
requests_path="$tmp_dir/upstream-requests.json"

cat >"$tmp_dir/provider.py" <<'PY'
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import sys
import threading


success_port, failure_port = (int(value) for value in sys.argv[1:3])
request_log_path = Path(sys.argv[3])
request_log_path.write_text("[]\n", encoding="utf-8")
request_history = []
request_history_lock = threading.Lock()


def record_request(entry):
    with request_history_lock:
        request_history.append(entry)
        temporary_path = request_log_path.with_name(request_log_path.name + ".tmp")
        temporary_path.write_text(
            json.dumps(request_history, ensure_ascii=False, indent=2) + "\n",
            encoding="utf-8",
        )
        temporary_path.replace(request_log_path)


class ProviderHandler(BaseHTTPRequestHandler):
    def respond(self, status, body, content_type="application/json; charset=utf-8"):
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/health":
            self.respond(200, b"ok", "text/plain; charset=utf-8")
            return
        self.respond(404, b'{"error":"not found"}')

    def do_POST(self):
        try:
            content_length = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            content_length = 0
        raw_body = self.rfile.read(content_length)
        try:
            request_body = json.loads(raw_body.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError):
            request_body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
        record_request({
            "provider": self.server.provider_name,
            "method": self.command,
            "path": self.path,
            "authorization": self.headers.get("Authorization", ""),
            "body": request_body,
        })

        if self.path != "/v1/chat/completions":
            self.respond(404, b'{"error":"not found"}')
            return
        if self.server.failing:
            self.respond(503, b'{"error":"fixture upstream failure"}')
            return

        events = [
            {"choices": [{"delta": {"content": "local success fixture answer"}}]},
            {"choices": [], "usage": {"prompt_tokens": 7, "completion_tokens": 5, "total_tokens": 12}},
            "[DONE]",
        ]
        body = b"".join(
            ("data: " + (event if isinstance(event, str) else json.dumps(event)) + "\n\n").encode("utf-8")
            for event in events
        )
        self.respond(200, body, "text/event-stream; charset=utf-8")

    def log_message(self, format_string, *args):
        return


class FixtureServer(ThreadingHTTPServer):
    allow_reuse_address = True


def make_server(port, provider_name, failing):
    server = FixtureServer(("127.0.0.1", port), ProviderHandler)
    server.provider_name = provider_name
    server.failing = failing
    return server


servers = [
    make_server(success_port, "compare-success-provider", False),
    make_server(failure_port, "compare-failure-provider", True),
]
for server in servers:
    threading.Thread(target=server.serve_forever, daemon=True).start()

try:
    threading.Event().wait()
except KeyboardInterrupt:
    pass
finally:
    for server in servers:
        server.shutdown()
        server.server_close()
PY

cat >"$tmp_dir/gateway.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"

providers:
  - name: compare-success-provider
    base_url: "http://127.0.0.1:$success_port/v1"
    api_key: local-compare-success-key
    models:
      - alias: compare-success
        model: compare-success-upstream
  - name: compare-failure-provider
    base_url: "http://127.0.0.1:$failure_port/v1"
    api_key: local-compare-failure-key
    models:
      - alias: compare-failure
        model: compare-failure-upstream
YAML

wait_for_url() {
  local url="$1"
  local label="$2"
  local pid="${3:-}"
  local attempts="${4:-120}"
  local delay="${5:-0.1}"
  local attempt
  for ((attempt = 1; attempt <= attempts; attempt += 1)); do
    if curl --silent --show-error --fail --max-time 1 "$url" >/dev/null 2>&1; then
      return 0
    fi
    if [[ -n "$pid" ]] && ! kill -0 "$pid" 2>/dev/null; then
      break
    fi
    sleep "$delay"
  done
  printf '%s did not become ready: %s\n' "$label" "$url" >&2
  return 1
}

cd "$repo_root"
GOCACHE="$tmp_dir/go-cache" GOTMPDIR="$tmp_dir/go-tmp" go build -o "$tmp_dir/llm-router" ./cmd/llm-router

python3 -u "$tmp_dir/provider.py" "$success_port" "$failure_port" "$requests_path" >"$tmp_dir/provider.log" 2>&1 &
provider_pid=$!
wait_for_url "http://127.0.0.1:$success_port/health" "success provider" "$provider_pid" 100 0.1 || {
  cat "$tmp_dir/provider.log" >&2 || true
  exit 1
}
wait_for_url "http://127.0.0.1:$failure_port/health" "failure provider" "$provider_pid" 100 0.1 || {
  cat "$tmp_dir/provider.log" >&2 || true
  exit 1
}

"$tmp_dir/llm-router" --config "$tmp_dir/gateway.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!
wait_for_url "$base_url/dashboard/api/model-compare/models" "gateway" "$gateway_pid" 120 0.25 || {
  cat "$tmp_dir/gateway.log" >&2 || true
  exit 1
}

smoke_status=0
if MODEL_COMPARE_ARTIFACT_DIR="$tmp_dir/artifacts" \
  MODEL_COMPARE_GATEWAY_URL="$base_url" \
  MODEL_COMPARE_UPSTREAM_REQUESTS_FILE="$requests_path" \
  python3 -B scripts/smoke_model_compare_browser.py; then
  smoke_status=0
else
  smoke_status=$?
fi

if ((smoke_status != 0)); then
  for artifact in "$tmp_dir/artifacts/failure.log" "$tmp_dir/artifacts/validation.json" "$tmp_dir/gateway.log" "$tmp_dir/provider.log"; do
    if [[ -f "$artifact" ]]; then
      printf '\n--- %s ---\n' "$artifact" >&2
      cat "$artifact" >&2
    fi
  done
  exit "$smoke_status"
fi

printf 'Provider comparison browser smoke passed.\n'
