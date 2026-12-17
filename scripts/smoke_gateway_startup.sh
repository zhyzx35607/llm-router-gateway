#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/gateway-startup-smoke.XXXXXX")"
gateway_pid=""

cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"

cat > "$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: ci-smoke-provider
    base_url: http://127.0.0.1:9/v1
    models:
      - alias: ci-smoke-model
        model: ci-smoke-upstream-model
EOF

gateway_url="http://127.0.0.1:$gateway_port"
env -i PATH="$PATH" HOME="$tmp_dir" TMPDIR="$tmp_dir" \
  "$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

ready=0
for _ in $(seq 1 100); do
  if curl --silent --show-error --fail --connect-timeout 1 --max-time 2 \
    "$gateway_url/v1/models" >"$tmp_dir/models.json" 2>/dev/null; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    echo "gateway exited before becoming ready" >&2
    exit 1
  fi
  sleep 0.05
done

if [[ "$ready" != 1 ]]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "gateway did not become ready at $gateway_url" >&2
  exit 1
fi

python3 - "$tmp_dir/models.json" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    response = json.load(stream)

assert response["object"] == "list", response
assert [model["id"] for model in response["data"]] == ["ci-smoke-model"], response
assert response["data"][0]["owned_by"] == "ci-smoke-provider", response
PY

echo "真实网关入口启动并通过 /v1/models 验证。"
