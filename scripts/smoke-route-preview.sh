#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

cli_binary="$workspace_root/.route-preview-smoke.$$"
trap 'rm -f "$cli_binary"' EXIT

go build -o "$cli_binary" ./cmd/gateway
output=$("$cli_binary" route-preview \
  --config examples/demo.yaml \
  --model budget \
  --profile fast \
  --message 'Explain a rainbow in one sentence.')
printf '%s\n' "$output"

for expected in \
  'Matched rule: fast' \
  'Selected: private / rapid (upstream: demo-fast-model)' \
  'Fallback: public / budget (upstream: demo-budget-model)'; do
  if ! grep -Fq "$expected" <<<"$output"; then
    printf 'route preview output did not contain: %s\n' "$expected" >&2
    exit 1
  fi
done

echo 'route preview confirmed the sample rule, provider, model, and fallback.'
