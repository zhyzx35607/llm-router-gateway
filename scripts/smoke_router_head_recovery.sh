#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"

if [[ $# -gt 1 ]]; then
  printf 'Usage: %s [artifact-dir]\n' "$0" >&2
  exit 2
fi

tmp_root="${TMPDIR:-/tmp}"
mkdir -p "$tmp_root"
if [[ -n "${1:-}" ]]; then
  artifact_dir="$1"
elif [[ -n "${ROUTER_HEAD_RECOVERY_ARTIFACT_DIR:-}" ]]; then
  artifact_dir="$ROUTER_HEAD_RECOVERY_ARTIFACT_DIR"
else
  artifact_dir="$(mktemp -d "$tmp_root/router-head-recovery.XXXXXX")"
fi
mkdir -p "$artifact_dir"
artifact_dir="$(cd "$artifact_dir" && pwd)"
head_sha="$(git -C "$repo_root" rev-parse HEAD)"

console_chat_dir="$artifact_dir/console-chat"
connection_check_dir="$artifact_dir/connection-check"
console_chat_curl_dir="$artifact_dir/console-chat-curl"
rm -rf -- "$console_chat_dir" "$connection_check_dir" "$console_chat_curl_dir"
rm -f -- "$artifact_dir/validation.json"
mkdir -p "$console_chat_dir" "$connection_check_dir" "$console_chat_curl_dir"

printf 'Router head recovery smoke artifacts: %s\n' "$artifact_dir"
write_summary() {
  local status="$1"
  local failed_flow="${2:-}"
  local exit_status="${3:-0}"

  python3 - "$artifact_dir" "$head_sha" "$status" "$failed_flow" "$exit_status" <<'PY'
import json
import sys
from pathlib import Path

directory = Path(sys.argv[1])
flows = [
    ("console-chat", "console-chat", [
        "partial-stream.png", "completed-stream.png", "upstream-rejection.png",
        "manual-retry-in-progress.png", "manual-retry-completed.png",
        "interrupted-stream.png", "final-page.png", "browser-events.json",
        "upstream-requests.json",
    ]),
    ("connection-check", "connection-check", [
        "connection-check.png", "browser-requests.json", "upstream-requests.json",
    ]),
    ("console-chat-curl", "console-chat-curl", [
        "failed-chat.png", "failed-chat-curl.png", "failed-chat-curl.sh",
    ]),
]
summary = {
    "status": sys.argv[3],
    "head_sha": sys.argv[2],
    "exit_status": int(sys.argv[5]),
    "failed_flow": sys.argv[4] or None,
    "flows": [],
    "checks": [],
}
for flow_name, folder, evidence_files in flows:
    flow_dir = directory / folder
    validation_path = flow_dir / "validation.json"
    flow = {"name": flow_name, "status": "not-run", "check_count": 0, "evidence": []}
    try:
        validation = json.loads(validation_path.read_text(encoding="utf-8"))
        checks = validation.get("checks")
        flow["status"] = validation.get("status", "invalid")
        flow["check_count"] = len(checks) if isinstance(checks, list) else 0
    except (OSError, json.JSONDecodeError):
        checks = None
    flow["evidence"] = []
    for name in evidence_files:
        evidence_path = flow_dir / name
        try:
            if evidence_path.is_file() and evidence_path.stat().st_size > 0:
                flow["evidence"].append(name)
        except OSError:
            pass
    evidence_ok = len(flow["evidence"]) == len(evidence_files)
    checks_ok = (
        isinstance(checks, list)
        and bool(checks)
        and all(isinstance(check, dict) and check.get("passed") is True for check in checks)
    )
    flow_ok = flow["status"] == "passed" and checks_ok and evidence_ok
    summary["checks"].append({
        "name": f"{flow_name} validation and evidence",
        "passed": flow_ok,
        "detail": f"status={flow['status']}; assertions={flow['check_count']}; evidence={len(flow['evidence'])}/{len(evidence_files)}",
    })
    summary["flows"].append(flow)

(directory / "validation.json").write_text(
    json.dumps(summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
)
if summary["status"] == "passed" and not all(check["passed"] for check in summary["checks"]):
    raise SystemExit("Router head recovery validation has a failed flow or missing evidence")
PY
}

run_flow() {
  local flow_name="$1"
  local env_name="$2"
  local flow_script="$3"
  local flow_dir="$4"

  if env "$env_name=$flow_dir" bash "$repo_root/scripts/$flow_script"; then
    :
  else
    local status=$?
    write_summary failed "$flow_name" "$status"
    printf 'Router head recovery flow %s failed with status %s; artifacts retained at %s\n' \
      "$flow_name" "$status" "$artifact_dir" >&2
    exit "$status"
  fi
}

run_flow console-chat CONSOLE_CHAT_ARTIFACT_DIR smoke_console_chat.sh "$console_chat_dir"
run_flow connection-check CONNECTION_CHECK_ARTIFACT_DIR smoke_connection_check.sh "$connection_check_dir"
run_flow console-chat-curl CONSOLE_CHAT_CURL_ARTIFACT_DIR smoke_console_chat_curl.sh "$console_chat_curl_dir"

write_summary passed

printf 'Router head recovery smoke passed for HEAD %s. Artifacts retained at: %s\n' \
  "$head_sha" "$artifact_dir"
