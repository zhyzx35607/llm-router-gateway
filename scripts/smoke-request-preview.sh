#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "$repo_root/.request-preview-smoke.XXXXXX")"
provider_pid=""
gateway_pid=""
cleanup() {
  if [[ -n "$provider_pid" ]]; then
    kill "$provider_pid" 2>/dev/null || true
    wait "$provider_pid" 2>/dev/null || true
  fi
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

cd "$repo_root"
go build -o "$tmp_dir/gateway" ./cmd/gateway

# This known conversation has 15 role/content characters, 1 message and one
# conversation: ceil(15/4) + 4 + 3 = 11 estimated input tokens.
"$tmp_dir/gateway" estimate \
  --messages examples/request_preview/conversation.json \
  --max-output 500 > "$tmp_dir/estimate.json"

python3 - "$tmp_dir/estimate.json" <<'PY'
import json
import math
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    result = json.load(stream)

assert result["input_tokens"] == 11, result
assert result["max_output_tokens"] == 500, result
assert result["currency"] == "USD", result
assert result["counting_method"] and result["limitations"], result
models = {model["id"]: model for model in result["models"]}
fast = models["fixture-fast"]
assert math.isclose(fast["input_cost"], 0.0000011, rel_tol=0, abs_tol=1e-12), fast
assert fast["output_cost_min"] == 0, fast
assert math.isclose(fast["output_cost_max"], 0.0001, rel_tol=0, abs_tol=1e-12), fast
assert math.isclose(fast["total_cost_min"], 0.0000011, rel_tol=0, abs_tol=1e-12), fast
assert math.isclose(fast["total_cost_max"], 0.0001011, rel_tol=0, abs_tol=1e-12), fast
PY

# The dashboard preview API shares the same estimator and pricing config.
dashboard_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
dashboard_url="http://127.0.0.1:$dashboard_port"
"$tmp_dir/gateway" -config gateway/model_compare/fixtures/config.json -addr "127.0.0.1:$dashboard_port" >"$tmp_dir/dashboard.log" 2>&1 &
gateway_pid=$!
for _ in $(seq 1 100); do
  if curl --silent --fail "$dashboard_url/healthz" >/dev/null; then
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/dashboard.log" >&2
    exit 1
  fi
  sleep 0.05
done
if ! curl --silent --fail "$dashboard_url/healthz" >/dev/null; then
  cat "$tmp_dir/dashboard.log" >&2
  echo "dashboard did not become ready at $dashboard_url" >&2
  exit 1
fi
curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -d '{"models":["fixture-fast"],"messages":[{"role":"user","content":"hello world"}],"max_output":500}' \
  "$dashboard_url/api/request-preview" > "$tmp_dir/dashboard-preview.json"
python3 - "$tmp_dir/estimate.json" "$tmp_dir/dashboard-preview.json" <<'PY'
import json
import math
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    cli = json.load(stream)
with open(sys.argv[2], encoding="utf-8") as stream:
    dashboard = json.load(stream)
assert cli["input_tokens"] == dashboard["input_tokens"] == 11
assert cli["max_output_tokens"] == dashboard["max_output_tokens"] == 500
cli_fast = next(model for model in cli["models"] if model["id"] == "fixture-fast")
dashboard_fast = next(model for model in dashboard["models"] if model["id"] == "fixture-fast")
for key in ("input_cost", "output_cost_min", "output_cost_max", "total_cost_min", "total_cost_max"):
    assert math.isclose(cli_fast[key], dashboard_fast[key], rel_tol=0, abs_tol=1e-12), (key, cli_fast, dashboard_fast)
PY

# Point every configured OpenAI model at a local request recorder. The cost
# result should remain available without the estimate making an HTTP request.
python3 - "$tmp_dir" <<'PY' >"$tmp_dir/provider.log" 2>&1 &
import http.server
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
hits = root / "provider-hits"

class Recorder(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        hits.write_text(hits.read_text() + "POST\n" if hits.exists() else "POST\n", encoding="utf-8")
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b'{"choices":[]}')

    def log_message(self, *_):
        pass

server = http.server.HTTPServer(("127.0.0.1", 0), Recorder)
(root / "provider-port").write_text(str(server.server_port), encoding="ascii")
server.serve_forever()
PY
provider_pid=$!
for _ in $(seq 1 100); do
  [[ -s "$tmp_dir/provider-port" ]] && break
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    cat "$tmp_dir/provider.log" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ ! -s "$tmp_dir/provider-port" ]]; then
  cat "$tmp_dir/provider.log" >&2
  echo "provider recorder did not start" >&2
  exit 1
fi
python3 - "$tmp_dir" <<'PY'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
config = json.loads(pathlib.Path("gateway/model_compare/fixtures/config.json").read_text(encoding="utf-8"))
base_url = f"http://127.0.0.1:{(root / 'provider-port').read_text(encoding='ascii')}"
for model in config["models"]:
    model.update(provider="openai", base_url=base_url, model=model["id"])
(root / "recording-config.json").write_text(json.dumps(config), encoding="utf-8")
PY
"$tmp_dir/gateway" estimate \
  --messages examples/request_preview/conversation.json \
  --max-output 500 \
  --config "$tmp_dir/recording-config.json" > "$tmp_dir/recorded-estimate.json"
if [[ -e "$tmp_dir/provider-hits" ]]; then
  echo "estimation unexpectedly sent a provider request" >&2
  cat "$tmp_dir/provider-hits" >&2
  exit 1
fi
python3 - "$tmp_dir/recorded-estimate.json" <<'PY'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as stream:
    result = json.load(stream)
assert result["input_tokens"] == 11, result
assert len(result["models"]) == 3, result
PY

printf 'Request preview smoke test passed.\n'
