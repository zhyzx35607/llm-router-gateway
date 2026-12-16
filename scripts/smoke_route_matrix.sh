#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-matrix-smoke.XXXXXX")"
tmp_dir="$(cd "$tmp_dir" && pwd)"
upstream_pid=""

cleanup() {
  if [[ -n "$upstream_pid" ]]; then
    kill "$upstream_pid" 2>/dev/null || true
    wait "$upstream_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/counting_upstream.py" <<'PY'
import http.server
import pathlib
import sys
import threading

request_count = 0
count_lock = threading.Lock()


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/count":
            with count_lock:
                body = str(request_count).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        self.record_request()

    def do_POST(self):
        self.record_request()

    def do_PUT(self):
        self.record_request()

    def do_DELETE(self):
        self.record_request()

    def record_request(self):
        global request_count
        with count_lock:
            request_count += 1
        self.send_response(501)
        self.end_headers()

    def log_message(self, format, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
pathlib.Path(sys.argv[1]).write_text(str(server.server_address[1]), encoding="utf-8")
server.serve_forever()
PY

python3 "$tmp_dir/counting_upstream.py" "$tmp_dir/upstream.port" >"$tmp_dir/upstream.log" 2>&1 &
upstream_pid=$!
for _ in $(seq 1 100); do
  if [[ -s "$tmp_dir/upstream.port" ]]; then
    break
  fi
  if ! kill -0 "$upstream_pid" 2>/dev/null; then
    cat "$tmp_dir/upstream.log" >&2
    echo "counting upstream did not start" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ ! -s "$tmp_dir/upstream.port" ]]; then
  cat "$tmp_dir/upstream.log" >&2
  echo "counting upstream did not become ready" >&2
  exit 1
fi
upstream_port="$(<"$tmp_dir/upstream.port")"

cat > "$tmp_dir/profiles.json" <<'JSON'
{
  "profiles": [
    {
      "name": "fast",
      "model_priorities": ["rapid", "budget"]
    }
  ]
}
JSON

cat > "$tmp_dir/config.yaml" <<EOF
routing_profiles: profiles.json
providers:
  - name: public
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: budget
        model: demo-budget-model
      - alias: shared
        model: demo-public-shared-model
  - name: private
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: rapid
        model: demo-fast-model
      - alias: shared
        model: demo-private-shared-model
EOF

cat > "$tmp_dir/input.json" <<'JSON'
[
  {"model": "budget", "profile": "fast"},
  {"model": "shared", "provider": "private"},
  {"model": "not-configured"}
]
JSON

if ! "$tmp_dir/llm-router" route-preview \
  --config "$tmp_dir/config.yaml" \
  --input-file "$tmp_dir/input.json" >"$tmp_dir/preview.out" 2>&1; then
  cat "$tmp_dir/preview.out" >&2
  echo "route-preview matrix command failed" >&2
  exit 1
fi

python3 - "$tmp_dir/preview.out" <<'PY'
import pathlib
import re
import sys

output = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
if "批量路由预览：共 3 条请求（只读，不调用上游）" not in output:
    raise SystemExit(f"missing batch preview header:\n{output}")

results = {}
unmatched = set()
for line in output.splitlines():
    match = re.fullmatch(
        r'\[\d+\] 模型 "([^"]+)"：命中服务商 "([^"]+)"，模型 "([^"]+)"（上游模型 "([^"]+)"）',
        line,
    )
    if match:
        requested_model, provider, model, upstream_model = match.groups()
        results[requested_model] = (provider, model, upstream_model)
        continue
    match = re.match(r'^\[\d+\] 模型 "([^"]+)"：未匹配（', line)
    if match:
        unmatched.add(match.group(1))

expected_routes = {
    "budget": ("private", "rapid", "demo-fast-model"),
    "shared": ("private", "shared", "demo-private-shared-model"),
}
for requested_model, (provider, model, upstream_model) in expected_routes.items():
    actual = results.get(requested_model)
    expected = (provider, model, upstream_model)
    if actual != expected:
        raise SystemExit(f"unexpected route for model {requested_model!r}; expected {expected!r}, got {actual!r}:\n{output}")

if "not-configured" not in unmatched:
    raise SystemExit(f"missing unmatched-model result for 'not-configured':\n{output}")
print(output, end="" if output.endswith("\n") else "\n")
PY

upstream_requests="$(curl --silent --show-error --fail "http://127.0.0.1:$upstream_port/count")"
if [[ "$upstream_requests" != "0" ]]; then
  echo "route preview unexpectedly called the upstream ($upstream_requests requests)" >&2
  exit 1
fi

printf 'upstream_requests=%s\n' "$upstream_requests"
echo "route matrix confirmed profile routing, provider pinning, unmatched models, and zero upstream requests."
