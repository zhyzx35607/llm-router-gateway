#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-usage-summary-smoke.XXXXXX")"
trap 'rm -rf "$tmp_dir"' EXIT

cd "$repo_root"
echo "正在构建路由目标请求摘要 CLI 冒烟程序……"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/config.yaml" <<YAML
usage_costs: "$tmp_dir/usage-costs.json"
providers:
  - name: summary-primary
    base_url: "http://127.0.0.1:1/v1"
    models:
      - alias: shared-model
        model: upstream-shared-primary
      - alias: unused-model
        model: upstream-unused
  - name: summary-secondary
    base_url: "http://127.0.0.1:1/v1"
    models:
      - alias: shared-model
        model: upstream-shared-secondary
YAML

"$tmp_dir/llm-router" route-usage-summary --config "$tmp_dir/config.yaml" > "$tmp_dir/empty.txt"

cat > "$tmp_dir/usage-costs.jsonl" <<'JSONL'
{"id":"primary-first","created_at":"2026-12-15T08:00:00Z","model":"shared-model","provider":"summary-primary","usage":null}
{"id":"primary-second","created_at":"2026-12-16T09:30:00Z","model":"shared-model","provider":"summary-primary","usage":null}
{"id":"secondary-only","created_at":"2026-12-16T10:00:00Z","model":"shared-model","provider":"summary-secondary","usage":null}
{"id":"unconfigured-target","created_at":"2026-12-16T11:00:00Z","model":"stray-model","provider":"outside-provider","usage":null}
JSONL

"$tmp_dir/llm-router" route-usage-summary --config "$tmp_dir/config.yaml" > "$tmp_dir/all.txt"
"$tmp_dir/llm-router" route-usage-summary --config "$tmp_dir/config.yaml" --provider summary-primary > "$tmp_dir/provider.txt"
"$tmp_dir/llm-router" route-usage-summary --config "$tmp_dir/config.yaml" --model shared-model > "$tmp_dir/model.txt"
"$tmp_dir/llm-router" route-usage-summary --config "$tmp_dir/config.yaml" --provider summary-primary --model shared-model > "$tmp_dir/provider-model.txt"

cat "$tmp_dir/all.txt"

python3 - "$tmp_dir" <<'PY'
from pathlib import Path
import sys

directory = Path(sys.argv[1])


def normalized(name):
    return " ".join((directory / name).read_text(encoding="utf-8").split())


empty_output = normalized("empty.txt")
assert empty_output == (
    "服务商 路由目标模型 请求次数 最近调用时间 "
    "summary-primary shared-model 0 暂无调用记录 "
    "summary-primary unused-model 0 暂无调用记录 "
    "summary-secondary shared-model 0 暂无调用记录"
), empty_output

all_output = normalized("all.txt")
assert "服务商 路由目标模型 请求次数 最近调用时间" in all_output, all_output
assert "summary-primary shared-model 2 2026-12-16T09:30:00Z" in all_output, all_output
assert "summary-primary unused-model 0 暂无调用记录" in all_output, all_output
assert "summary-secondary shared-model 1 2026-12-16T10:00:00Z" in all_output, all_output
assert "outside-provider" not in all_output and "stray-model" not in all_output, all_output

provider_output = normalized("provider.txt")
assert "summary-primary shared-model 2 2026-12-16T09:30:00Z" in provider_output, provider_output
assert "summary-primary unused-model 0 暂无调用记录" in provider_output, provider_output
assert "summary-secondary" not in provider_output, provider_output

model_output = normalized("model.txt")
assert "summary-primary shared-model 2 2026-12-16T09:30:00Z" in model_output, model_output
assert "summary-secondary shared-model 1 2026-12-16T10:00:00Z" in model_output, model_output
assert "unused-model" not in model_output, model_output

combined_output = normalized("provider-model.txt")
assert "summary-primary shared-model 2 2026-12-16T09:30:00Z" in combined_output, combined_output
assert "summary-secondary" not in combined_output and "unused-model" not in combined_output, combined_output

print("通过：本地路由目标请求摘要、最近调用时间、空记录集、无记录提示及 provider/model 过滤")
PY
