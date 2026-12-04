#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

if [[ -z "${PROMPT_BATCH_URL:-}" || -z "${PROMPT_BATCH_MODEL:-}" ]]; then
  echo "Set PROMPT_BATCH_URL and PROMPT_BATCH_MODEL to a running llm-router gateway configured with a real provider." >&2
  echo "This smoke sends provider requests; fixture and demo providers do not count as an end-to-end run." >&2
  exit 2
fi

tmpdir="$workspace_root/.prompt-batch-smoke.$$"
mkdir -p "$tmpdir"
trap 'rm -rf "$tmpdir"' EXIT

go build -o "$tmpdir/llm-router" ./cmd/llm-router

curl --fail --silent --show-error "${PROMPT_BATCH_URL%/}/v1/models" |
  python3 -c 'import json, os, sys; models = {row["id"] for row in json.load(sys.stdin)["data"]}; model = os.environ["PROMPT_BATCH_MODEL"]; assert model in models, f"{model!r} is not configured on the gateway"; print(f"using configured model {model}")'

"$tmpdir/llm-router" batch \
  --url "$PROMPT_BATCH_URL" \
  --input examples/prompt_batches/prompts.csv \
  --model "$PROMPT_BATCH_MODEL" \
  --prompt-column prompt \
  --id-column case_id \
  --csv-out "$tmpdir/answers.csv" \
  --jsonl-out "$tmpdir/answers.jsonl"

python3 - "$tmpdir/answers.csv" "$tmpdir/answers.jsonl" <<'PY'
import csv
import json
import sys

csv_path, jsonl_path = sys.argv[1:]
expected = {
    "alpha-74": "PROMPT_BATCH_ALPHA_74",
    "beta-31": "PROMPT_BATCH_BETA_31",
}
with open(csv_path, newline="", encoding="utf-8") as stream:
    rows = list(csv.DictReader(stream))
assert {row["case_id"] for row in rows} == set(expected), rows
for row in rows:
    assert row["batch_status"] == "succeeded", row
    answer = row["answer"]
    assert answer and expected[row["case_id"]] in answer, row
    assert row["prompt"].strip() != answer.strip(), row

with open(jsonl_path, encoding="utf-8") as stream:
    records = [json.loads(line) for line in stream if line.strip()]
assert {record["case_id"] for record in records} == set(expected), records
assert all(record["batch_status"] == "succeeded" and record["answer"] for record in records)
print("CSV and JSONL contain both provider answers with their original case IDs")
PY
