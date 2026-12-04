#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "$repo_root/.smoke-model-compare.XXXXXX")"
server_pid=""
cleanup() {
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
base_url="http://127.0.0.1:$port"
cd "$repo_root"
go build -o "$tmp_dir/model-compare" ./cmd/model-compare
go build -o "$tmp_dir/gateway" ./cmd/gateway
"$tmp_dir/gateway" -config gateway/model_compare/fixtures/config.json -addr "127.0.0.1:$port" >"$tmp_dir/gateway.log" 2>&1 &
server_pid=$!
for _ in $(seq 1 100); do
  if curl --silent --fail "$base_url/api/models" >/dev/null; then
    break
  fi
  if ! kill -0 "$server_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.1
done
if ! curl --silent --fail "$base_url/api/models" >/dev/null; then
  cat "$tmp_dir/gateway.log" >&2
  echo "gateway did not become ready at $base_url" >&2
  exit 1
fi

curl --silent --show-error --fail "$base_url/" >"$tmp_dir/dashboard.html"
curl --silent --show-error --fail "$base_url/app.css" >"$tmp_dir/dashboard.css"
curl --silent --show-error --fail "$base_url/app.js" >"$tmp_dir/dashboard.js"
rg --quiet 'href="/app\.css"' "$tmp_dir/dashboard.html"
rg --quiet 'src="/app\.js"' "$tmp_dir/dashboard.html"
rg --quiet 'id="images"[^>]*accept="image/\*"' "$tmp_dir/dashboard.html"
rg --quiet 'id="download-md"' "$tmp_dir/dashboard.html"
rg --quiet 'id="download-json"' "$tmp_dir/dashboard.html"
rg --quiet '\.metric-row' "$tmp_dir/dashboard.css"
rg --quiet "event.type === 'delta'" "$tmp_dir/dashboard.js"
rg --quiet 'navigator\.clipboard\.writeText' "$tmp_dir/dashboard.js"
rg --quiet 'downloadMarkdown\.addEventListener' "$tmp_dir/dashboard.js"
rg --quiet 'downloadJSON\.addEventListener' "$tmp_dir/dashboard.js"
rg --quiet 'latency_ms' "$tmp_dir/dashboard.js"
rg --quiet 'usage\.total_tokens' "$tmp_dir/dashboard.js"
rg --quiet 'estimated_cost_usd' "$tmp_dir/dashboard.js"

curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  --data '{"models":["fixture-fast","fixture-balanced","fixture-reasoning"],"prompt":"Describe this image","images":[{"name":"sample.png","mime_type":"image/png","data":"data:image/png;base64,aGVsbG8="}]}' \
  "$base_url/api/model-compare" >"$tmp_dir/stream.ndjson"
python3 - "$tmp_dir/stream.ndjson" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    events = [json.loads(line) for line in stream if line.strip()]
assert {event["model"] for event in events if event["type"] == "delta"} == {
    "fixture-fast", "fixture-balanced", "fixture-reasoning"
}
assert {event["result"]["model"] for event in events if event["type"] == "result"} == {
    "fixture-fast", "fixture-balanced", "fixture-reasoning"
}
assert events[-1]["type"] == "done"
PY

models="fixture-fast,fixture-balanced,fixture-reasoning"
prompt="Explain why comparing language models on the same prompt is useful."
"$tmp_dir/model-compare" --url "$base_url" --models "$models" --prompt "$prompt" --format markdown >"$tmp_dir/result.md"
"$tmp_dir/model-compare" --url "$base_url" --models "$models" --prompt "$prompt" --format json >"$tmp_dir/result.json"
rg --quiet '^# Model comparison' "$tmp_dir/result.md"
rg --quiet 'fixture-fast' "$tmp_dir/result.md"
rg --quiet 'Estimated cost:' "$tmp_dir/result.md"
python3 - "$tmp_dir/result.json" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    data = json.load(stream)
assert len(data["results"]) == 3, data
assert {result["model"] for result in data["results"]} == {
    "fixture-fast", "fixture-balanced", "fixture-reasoning"
}
for result in data["results"]:
    assert result["provider"] and result["route"]
    assert result["latency_ms"] >= 0
    assert result["usage"]["total_tokens"] > 0
    assert result["estimated_cost_usd"] >= 0
    assert result["response"]
    assert not result.get("error"), result
PY
printf 'Model comparison smoke test passed.\n'
