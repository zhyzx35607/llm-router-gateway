#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/request-usage-summary-smoke.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT
tmpdir="$(cd "$tmpdir" && pwd)"

cd "$workspace_root"
mkdir -p "$tmpdir/go-cache" "$tmpdir/go-tmp"
GOCACHE="$tmpdir/go-cache" GOTMPDIR="$tmpdir/go-tmp" go build -o "$tmpdir/llm-router" ./cmd/llm-router

python3 - "$tmpdir" <<'PY'
import json
import os
import pathlib
import subprocess
import sys

temporary = pathlib.Path(sys.argv[1])
fixture_dir = temporary / "fixtures"
fixture_dir.mkdir()
config_path = fixture_dir / "gateway.yaml"
records_path = fixture_dir / "summary-fixture.jsonl"
model = "smoke-model"
secondary_model = "smoke-model-secondary"
private_marker = "REQUEST_USAGE_SUMMARY_SMOKE_PRIVATE_"
provider = private_marker + "PROVIDER"
upstream_model = private_marker + "UPSTREAM_MODEL"

config_path.write_text(
    f"""\
providers:
  - name: {provider}
    base_url: http://127.0.0.1:1/v1
    api_key: {private_marker}CREDENTIAL
    models:
      - alias: {model}
        model: {upstream_model}
      - alias: {secondary_model}
        model: {upstream_model}_SECONDARY
usage_costs: summary-fixture.json
""",
    encoding="utf-8",
)

# The first two timestamps are the first and last instants of the UTC range.
records = [
    {
        "id": private_marker + "REQUEST_ONE",
        "created_at": "2026-12-09T22:00:00-02:00",
        "model": model,
        "project": private_marker + "PROJECT",
        "provider": provider,
        "key_id": private_marker + "KEY_ID",
        "status": "completed",
        "status_code": 200,
        "latency_ms": 30,
        "usage": {"input_tokens": 13, "output_tokens": 7, "total_tokens": 20, "cached_input_tokens": 4},
        "request_body": {"messages": [{"role": "user", "content": private_marker + "PROMPT"}]},
        "attempts": [
            {
                "model": model,
                "provider": private_marker + "FIRST_PROVIDER",
                "upstream_model": private_marker + "FIRST_UPSTREAM_MODEL",
                "latency_ms": 10,
                "status_code": 503,
                "outcome": "failed",
                "reason": private_marker + "ATTEMPT_REASON",
            },
            {
                "model": model,
                "provider": provider,
                "upstream_model": upstream_model,
                "latency_ms": 20,
                "status_code": 200,
                "outcome": "completed",
            },
        ],
    },
    {
        "id": private_marker + "REQUEST_TWO",
        "created_at": "2026-12-12T01:59:59.999999999+02:00",
        "model": model,
        "provider": provider,
        "status": "failed",
        "status_code": 503,
        "latency_ms": 90,
        "usage": {"input_tokens": 7, "total_tokens": 12},
    },
    {
        "id": private_marker + "REQUEST_THREE",
        "created_at": "2026-12-11T12:00:00Z",
        "model": secondary_model,
        "status_code": 200,
    },
    {
        "id": private_marker + "REQUEST_BEFORE",
        "created_at": "2026-12-10T01:59:59.999999999+02:00",
        "model": model,
        "status_code": 200,
    },
    {
        "id": private_marker + "REQUEST_AFTER",
        "created_at": "2026-12-11T22:00:00-02:00",
        "model": model,
        "status_code": 200,
    },
]
with records_path.open("w", encoding="utf-8") as records_file:
    for record in records:
        records_file.write(json.dumps(record) + "\n")
fixture_contents = {path: path.read_bytes() for path in fixture_dir.iterdir()}


def verify_report(start, end, expected_lines, *args):
    command = [
        str(temporary / "llm-router"), "request-usage-summary",
        "--config", str(config_path), "--from", start, "--to", end, *args,
    ]
    result = subprocess.run(
        command, cwd=fixture_dir, stdin=subprocess.DEVNULL, capture_output=True,
        encoding="utf-8", env={**os.environ, "TZ": "Pacific/Honolulu"}, timeout=30,
    )
    if private_marker in result.stdout or private_marker in result.stderr:
        raise SystemExit("request-usage-summary smoke failed: output exposed private fixture data")
    if result.returncode != 0 or result.stderr:
        raise SystemExit(f"request-usage-summary smoke failed ({result.returncode}): {result.stderr}")
    actual = [" ".join(line.split()) for line in result.stdout.splitlines()]
    expected = [f"统计范围（UTC，含首尾日期）：{start} 至 {end}", *expected_lines]
    if actual != expected:
        raise SystemExit(f"request-usage-summary smoke failed: expected {expected!r}, got {actual!r}")
    if set(fixture_dir.iterdir()) != set(fixture_contents):
        raise SystemExit("request-usage-summary smoke failed: fixture file list changed")
    for path, contents in fixture_contents.items():
        if not path.is_file() or path.read_bytes() != contents:
            raise SystemExit(f"request-usage-summary smoke failed: {path.name} changed")
    return result.stdout


columns = (
    "模型别名 请求数 成功数 失败数 成功率 平均延迟（毫秒） 最小延迟（毫秒） 最大延迟（毫秒） 延迟样本数 "
    "输入令牌合计 输入覆盖请求数 输出令牌合计 输出覆盖请求数 总令牌合计 总量覆盖请求数 "
    "缓存输入令牌合计 缓存输入覆盖请求数 有效用量请求数 用量未知请求数"
)
primary_metrics = "2 1 1 50.00% 60.00 30 90 2 20 2 7 1 32 2 4 1 2 0"
empty_report = ["所选日期范围内没有匹配的请求记录。"]
start, end = "2026-12-10", "2026-12-11"
report = verify_report(start, end, [
    columns,
    "合计 3 2 1 66.67% 60.00 30 90 2 20 2 7 1 32 2 4 1 2 1",
    f"{model} {primary_metrics}",
    f"{secondary_model} 1 1 0 100.00% 未知 未知 未知 0 未知 0 未知 0 未知 0 未知 0 0 1",
])
verify_report(start, end, [columns, f"合计 {primary_metrics}", f"{model} {primary_metrics}"], "--model", model)
verify_report(start, end, empty_report, "--model", "smoke")
verify_report("2026-12-08", "2026-12-08", empty_report)

missing_log_dir = temporary / "missing-log"
missing_log_dir.mkdir()
missing_config = missing_log_dir / "gateway.yaml"
missing_config.write_text("providers: []\n", encoding="utf-8")
missing_log_files = {path.name for path in missing_log_dir.iterdir()}
missing_log_command = [
    str(temporary / "llm-router"), "request-usage-summary",
    "--config", str(missing_config), "--from", start, "--to", end,
]
missing_log_result = subprocess.run(
    missing_log_command, cwd=missing_log_dir, stdin=subprocess.DEVNULL,
    capture_output=True, encoding="utf-8",
    env={**os.environ, "TZ": "Pacific/Honolulu"}, timeout=30,
)
if private_marker in missing_log_result.stdout or private_marker in missing_log_result.stderr:
    raise SystemExit("request-usage-summary smoke failed: output exposed private fixture data")
if missing_log_result.returncode != 0 or missing_log_result.stderr:
    raise SystemExit(f"request-usage-summary smoke failed ({missing_log_result.returncode}): {missing_log_result.stderr}")
missing_log_lines = [" ".join(line.split()) for line in missing_log_result.stdout.splitlines()]
if missing_log_lines != [f"统计范围（UTC，含首尾日期）：{start} 至 {end}", *empty_report]:
    raise SystemExit(f"request-usage-summary smoke failed: unexpected missing-log output {missing_log_lines!r}")
if {path.name for path in missing_log_dir.iterdir()} != missing_log_files:
    raise SystemExit("request-usage-summary smoke failed: default missing log created files")

print(report, end="")
print("request-usage-summary smoke passed (UTC date bounds, model totals, exact filter, empty range, privacy, read-only fixtures, missing default log)")
PY
