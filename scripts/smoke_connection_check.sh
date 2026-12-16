#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -n "${CONNECTION_CHECK_ARTIFACT_DIR:-}" ]]; then
  artifact_dir="$CONNECTION_CHECK_ARTIFACT_DIR"
  mkdir -p "$artifact_dir"
else
  artifact_dir="$(mktemp -d "${TMPDIR:-/tmp}/connection-check-smoke.XXXXXX")"
fi
export CONNECTION_CHECK_ARTIFACT_DIR="$artifact_dir"

printf 'Connection check smoke artifacts: %s\n' "$artifact_dir"
if python3 "$repo_root/scripts/smoke_connection_check.py"; then
  status=0
else
  status=$?
fi

printf 'Artifacts retained at: %s\n' "$artifact_dir"
exit "$status"
