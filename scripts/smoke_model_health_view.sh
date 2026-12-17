#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/model-health-view-smoke.XXXXXX")"
tmp_dir="$(cd "$tmp_dir" && pwd)"
trap 'rm -rf "$tmp_dir"' EXIT

cat >"$tmp_dir/config.yaml" <<YAML
providers:
  - name: smoke-provider
    base_url: http://127.0.0.1:1/v1
    models:
      - alias: smoke-alias
        model: upstream-model-a
usage_costs: "$tmp_dir/usage-costs.json"
YAML

cat >"$tmp_dir/usage-costs.jsonl" <<'JSONL'
{"id":"smoke-success-a","created_at":"2026-12-15T10:00:00Z","model":"smoke-alias","provider":"smoke-provider","status":"completed","latency_ms":100,"usage":null,"attempts":[{"model":"smoke-alias","provider":"smoke-provider","upstream_model":"upstream-model-a","latency_ms":100,"status_code":200,"outcome":"completed"}]}
{"id":"smoke-failure-a","created_at":"2026-12-15T11:00:00Z","model":"smoke-alias","provider":"smoke-provider","status":"failed","status_code":502,"latency_ms":300,"usage":null,"attempts":[{"model":"smoke-alias","provider":"smoke-provider","upstream_model":"upstream-model-a","latency_ms":300,"status_code":502,"outcome":"failed"}]}
{"id":"smoke-success-b","created_at":"2026-12-15T12:00:00Z","model":"smoke-alias","provider":"smoke-provider","status":"completed","latency_ms":50,"usage":null,"attempts":[{"model":"smoke-alias","provider":"smoke-provider","upstream_model":"upstream-model-b","latency_ms":50,"status_code":200,"outcome":"completed"}]}
JSONL

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router
"$tmp_dir/llm-router" model-health --config "$tmp_dir/config.yaml" --from 2026-12-15 --to 2026-12-15 >"$tmp_dir/summary.txt"
"$tmp_dir/llm-router" model-health --config "$tmp_dir/config.yaml" --from 2026-12-14 --to 2026-12-14 >"$tmp_dir/empty.txt"

python3 - "$tmp_dir/summary.txt" "$tmp_dir/empty.txt" <<'PY'
from pathlib import Path
import re
import sys

summary = Path(sys.argv[1]).read_text(encoding="utf-8")
empty = Path(sys.argv[2]).read_text(encoding="utf-8")
summary_lines = summary.splitlines()

for model in ("upstream-model-a", "upstream-model-b"):
    assert any(model in line for line in summary_lines), f"missing {model} in summary:\n{summary}"

model_a_rows = [line for line in summary_lines if "upstream-model-a" in line]
assert model_a_rows, f"missing model-a summary row:\n{summary}"
model_a_numbers = [
    number
    for line in model_a_rows
    for number in re.findall(r"(?<![\w.])-?\d+(?:\.\d+)?", line)
]
assert "2" in model_a_numbers, f"model-a request count is not 2:\n{summary}"
assert any(re.search(r"(?:^|\s)2\s+50\.00%\s+200\.00(?:\s|$)", line) for line in model_a_rows), (
    f"model-a request count, success rate, or average latency is incorrect:\n{summary}"
)
assert any(number in ("50", "50.0", "50.00") for number in model_a_numbers), (
    f"model-a success rate is not 50%:\n{summary}"
)
assert any(number in ("200", "200.0", "200.00") for number in model_a_numbers), (
    f"model-a average latency is not 200 ms:\n{summary}"
)

assert re.search(r"(?:没有|暂无|无).*(?:记录|数据)|(?:no records|no data|empty)", empty, re.I), (
    f"empty date range has no explicit empty status:\n{empty}"
)

print(summary, end="")
print(empty, end="")
print("Model health CLI smoke passed: persisted outcomes, latency, models, and empty range.")
PY
