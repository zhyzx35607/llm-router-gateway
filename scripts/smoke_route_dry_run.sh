#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

bash "$repo_root/scripts/smoke_route_explanation.sh"
bash "$repo_root/scripts/smoke_route_preview.sh"
bash "$repo_root/scripts/smoke_route_policy_compare.sh"

echo "路由只读预览冒烟通过：命令行与网页命中、未匹配说明均已验证，且没有发起上游请求。"
