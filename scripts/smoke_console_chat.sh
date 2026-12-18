#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -n "${CONSOLE_CHAT_ARTIFACT_DIR:-}" ]]; then
  artifact_dir="$CONSOLE_CHAT_ARTIFACT_DIR"
  mkdir -p "$artifact_dir"
else
  artifact_dir="$(mktemp -d "${TMPDIR:-/tmp}/console-chat-smoke.XXXXXX")"
fi
export CONSOLE_CHAT_ARTIFACT_DIR="$artifact_dir"

printf 'Console chat smoke artifacts: %s\n' "$artifact_dir"
if python3 "$repo_root/scripts/smoke_console_chat.py"; then
  status=0
else
  status=$?
fi

printf 'Artifacts retained at: %s\n' "$artifact_dir"
exit "$status"
