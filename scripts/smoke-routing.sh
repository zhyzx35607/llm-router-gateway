#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

router_binary="$workspace_root/.router-demo.$$"
public_pid=
private_pid=
gateway_pid=

cleanup() {
  for process_id in "$gateway_pid" "$public_pid" "$private_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$public_pid" "$private_pid"; do
    if [[ -n "$process_id" ]]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
  rm -f "$router_binary"
}
trap cleanup EXIT

go build -o "$router_binary" ./cmd/llm-router
python3 scripts/demo_provider.py --name public --port 9011 --latency-ms 40 &
public_pid=$!
python3 scripts/demo_provider.py --name private --port 9012 --latency-ms 10 &
private_pid=$!
"$router_binary" --config examples/demo.yaml &
gateway_pid=$!

ready=0
for _ in $(seq 1 60); do
  if curl --silent --fail http://127.0.0.1:9011/health >/dev/null && \
    curl --silent --fail http://127.0.0.1:9012/health >/dev/null && \
    curl --silent --fail http://127.0.0.1:8080/v1/models >/dev/null; then
    ready=1
    break
  fi
  sleep 0.25
done
if [[ "$ready" != 1 ]]; then
  echo "Gateway did not start on 127.0.0.1:8080" >&2
  exit 1
fi

echo "cheap profile"
curl --fail --silent --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Profile: cheap' \
  -d '{"model":"budget","messages":[{"role":"user","content":"hello"}]}'
echo

echo "fast profile"
curl --fail --silent --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Profile: fast' \
  -d '{"model":"budget","messages":[{"role":"user","content":"hello"}]}'
echo

curl --fail --silent --show-error 'http://127.0.0.1:8080/api/requests?range=all' |
  python3 -c 'import json, sys; rows = json.load(sys.stdin)["requests"]; by_profile = {row["profile"]: row for row in rows}; assert set(by_profile) >= {"cheap", "fast"}; assert (by_profile["cheap"]["provider"], by_profile["cheap"]["model"]) == ("public", "budget"); assert (by_profile["fast"]["provider"], by_profile["fast"]["model"]) == ("private", "rapid"); assert all(by_profile[name]["status_code"] == 200 and by_profile[name]["latency_ms"] >= 0 and by_profile[name]["estimated_cost_usd"] > 0 for name in ("cheap", "fast")); print("dashboard confirmed both profiles, providers, latency, status, and estimated cost")'

echo "Open http://127.0.0.1:8080/ to inspect the dashboard while the demo is running."
