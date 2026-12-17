#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/request-csv-smoke.XXXXXX")"
trap 'rm -rf "$tmp_dir"' EXIT

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router
python3 - "$tmp_dir" <<'PY'
import csv
import hashlib
import io
import json
import math
import os
import pathlib
import subprocess
import sys


temp_dir = pathlib.Path(sys.argv[1])
config_path = temp_dir / "config.yaml"
prices_path = temp_dir / "usage-costs.json"
records_path = prices_path.with_suffix(".jsonl")
provider = "request-csv-fixture-provider"
model = "request-csv-model"
private_prompt = "REQUEST_CSV_SMOKE_PRIVATE_PROMPT"
private_secret = "fixture-private-api-token-never-export"
private_key_id = "key_" + hashlib.sha256(private_secret.encode("utf-8")).hexdigest()
private_project = "REQUEST_CSV_SMOKE_PRIVATE_PROJECT"
private_attempt_reason = "REQUEST_CSV_SMOKE_PRIVATE_ATTEMPT_REASON"

config_path.write_text(
    "\n".join(
        [
            "usage_costs: usage-costs.json",
            "providers:",
            f"  - name: {provider}",
            "    base_url: http://127.0.0.1:1/v1",
            f"    api_key: {json.dumps(private_secret)}",
            "    models:",
            f"      - alias: {model}",
            "        model: fixture-model",
            "      - alias: unpriced-model",
            "        model: fixture-unpriced-model",
            "",
        ]
    ),
    encoding="utf-8",
)
prices_path.write_text(
    json.dumps(
        {
            "prices": [
                {
                    "provider": provider,
                    "model": model,
                    "input_usd_per_1k": 0.001,
                    "output_usd_per_1k": 0.002,
                    "cached_input_usd_per_1k": 0.0002,
                }
            ]
        }
    ),
    encoding="utf-8",
)


def record(request_id, created_at, **overrides):
    fixture = {
        "id": request_id,
        "created_at": created_at,
        "provider": provider,
        "model": model,
        "status": "completed",
        "status_code": 200,
        "latency_ms": 84,
        "usage": {
            "input_tokens": 100,
            "output_tokens": 20,
            "cached_input_tokens": 10,
            "total_tokens": 120,
        },
        "key_id": private_key_id,
        "project": private_project,
        "attempts": [
            {
                "model": model,
                "provider": provider,
                "upstream_model": "fixture-model",
                "latency_ms": 84,
                "status_code": 503,
                "outcome": "failed",
                "reason": private_attempt_reason,
            }
        ],
        "prompt": private_prompt,
        "api_key": private_secret,
        "request_body": {"messages": [{"role": "user", "content": private_prompt}]},
        "headers": {"Authorization": f"Bearer {private_secret}"},
    }
    fixture.update(overrides)
    return fixture


fixtures = [
    record("utc-start", "2026-12-10T00:00:00Z"),
    record("before-range", "2026-12-09T23:59:59.999999999Z"),
    record(
        "unknown-usage",
        "2026-12-11T12:00:00Z",
        status="failed",
        status_code=0,
        latency_ms=None,
        usage=None,
    ),
    record("after-range", "2026-12-13T00:00:00Z"),
    record("utc-end", "2026-12-12T23:59:59.999999999Z", latency_ms=153),
    record(
        "utc-offset-in-range",
        "2026-12-09T23:30:00-02:00",
        status="failed",
        status_code=503,
        latency_ms=0,
        usage={"input_tokens": 0, "output_tokens": 0, "cached_input_tokens": 0, "total_tokens": 0},
    ),
    record("utc-offset-before-range", "2026-12-10T00:30:00+02:00"),
    record("utc-offset-after-range", "2026-12-12T23:30:00-02:00"),
    record(
        "unpriced",
        "2026-12-11T14:00:00Z",
        model="unpriced-model",
        latency_ms=10,
        usage={"input_tokens": 50, "output_tokens": 5, "total_tokens": 55},
    ),
]
records_path.write_text("".join(json.dumps(fixture) + "\n" for fixture in fixtures), encoding="utf-8")


def export_range(start_date, end_date):
    command = [
        str(temp_dir / "llm-router"), "request-csv",
        "--config", str(config_path), "--from", start_date, "--to", end_date,
    ]
    result = subprocess.run(
        command,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        encoding="utf-8",
        env={**os.environ, "TZ": "Pacific/Honolulu"},
        timeout=180,
    )
    assert result.returncode == 0, f"request-csv failed ({result.returncode}): {result.stderr}; stdout={result.stdout!r}"
    for sentinel in (private_prompt, private_secret, private_key_id, private_project, private_attempt_reason):
        assert sentinel not in result.stdout + result.stderr, f"request-csv leaked sensitive fixture data: {sentinel}"
    return result


export = export_range("2026-12-10", "2026-12-12")
assert export.stderr == "", export.stderr
reader = csv.DictReader(io.StringIO(export.stdout, newline=""), strict=True)
required_columns = {
    "请求 ID", "请求时间", "服务商", "模型", "状态", "HTTP 状态码", "延迟（毫秒）",
    "输入令牌", "输出令牌", "缓存输入令牌", "总令牌", "估算费用（USD）", "用量未知", "价格未配置",
}
assert reader.fieldnames and required_columns.issubset(reader.fieldnames), reader.fieldnames
assert len(reader.fieldnames) == len(set(reader.fieldnames)), reader.fieldnames
for column in reader.fieldnames:
    for forbidden in ("prompt", "提示词", "credential", "凭据", "api key", "api_key", "secret", "密钥", "key_id", "authorization", "request_body", "project", "项目", "attempt", "reason", "原因"):
        assert forbidden not in column.lower(), f"sensitive column in request CSV: {column}"

rows = list(reader)
expected_costs = {"utc-start": 0.000132, "utc-end": 0.000132, "utc-offset-in-range": 0, "unknown-usage": None, "unpriced": None}
assert len(rows) == len(expected_costs), rows
assert {row["请求 ID"] for row in rows} == set(expected_costs), rows
fixtures_by_id = {fixture["id"]: fixture for fixture in fixtures}
metadata_columns = {
    "请求时间": "created_at", "服务商": "provider", "模型": "model", "状态": "status", "延迟（毫秒）": "latency_ms",
}
token_columns = {"输入令牌": "input_tokens", "输出令牌": "output_tokens", "缓存输入令牌": "cached_input_tokens", "总令牌": "total_tokens"}
for row in rows:
    assert None not in row, row
    fixture = fixtures_by_id[row["请求 ID"]]
    for column, field in metadata_columns.items():
        expected = fixture.get(field)
        assert row[column] == ("" if expected is None else str(expected)), (column, row)
    assert row["HTTP 状态码"] == (str(fixture["status_code"]) if fixture["status_code"] > 0 else ""), row
    for column, field in token_columns.items():
        expected = (fixture.get("usage") or {}).get(field)
        assert row[column] == ("" if expected is None else str(expected)), (column, row)
    expected_cost = expected_costs[row["请求 ID"]]
    if expected_cost is None:
        assert row["估算费用（USD）"] == "", row
    else:
        assert math.isclose(float(row["估算费用（USD）"]), expected_cost, rel_tol=0, abs_tol=1e-12), row
    assert row["用量未知"] == ("是" if fixture["usage"] is None else "否"), row
    assert row["价格未配置"] == ("是" if fixture["model"] == "unpriced-model" else "否"), row

empty = export_range("2000-01-01", "2000-01-01")
empty_rows = list(csv.reader(io.StringIO(empty.stdout, newline=""), strict=True))
assert empty_rows == [reader.fieldnames], empty_rows
assert empty.stderr == "所选日期范围内没有匹配的请求记录；CSV 仅包含表头。\n", empty.stderr
print("request-csv 冒烟通过：5 条独立请求、UTC 首尾日期筛选、元数据/令牌/费用、敏感字段排除，以及空范围仅输出表头")
PY
