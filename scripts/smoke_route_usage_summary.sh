#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-usage-summary-smoke.XXXXXX")"
upstream_pid=""
cleanup() {
  if [[ -n "$upstream_pid" ]]; then
    kill "$upstream_pid" 2>/dev/null || true
    wait "$upstream_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT

cd "$repo_root"
echo "正在构建路由目标请求摘要 CLI 冒烟程序……"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/upstream.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import sys

port_path = Path(sys.argv[1])
request_log = Path(sys.argv[2])
request_log.touch()


class Handler(BaseHTTPRequestHandler):
    def handle_request(self):
        with request_log.open("a", encoding="utf-8") as output:
            output.write(f"{self.command} {self.path}\n")
        body = b'{"data":[]}'
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_GET = handle_request
    do_POST = handle_request
    do_PUT = handle_request
    do_PATCH = handle_request
    do_DELETE = handle_request
    do_OPTIONS = handle_request

    def log_message(self, format, *args):
        pass


server = HTTPServer(("127.0.0.1", 0), Handler)
port_path.write_text(str(server.server_port), encoding="utf-8")
server.serve_forever()
PY
python3 "$tmp_dir/upstream.py" "$tmp_dir/upstream-port" "$tmp_dir/upstream-requests.txt" &
upstream_pid=$!
for _ in {1..100}; do
  [[ -s "$tmp_dir/upstream-port" ]] && break
  if ! kill -0 "$upstream_pid" 2>/dev/null; then
    echo "本地上游请求计数器未能启动" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ ! -s "$tmp_dir/upstream-port" ]]; then
  echo "本地上游请求计数器启动超时" >&2
  exit 1
fi
upstream_url="http://127.0.0.1:$(cat "$tmp_dir/upstream-port")/v1"

cat > "$tmp_dir/config.yaml" <<YAML
usage_costs: "$tmp_dir/usage-costs.json"
providers:
  - name: summary-primary
    base_url: "$upstream_url"
    models:
      - alias: shared-model
        model: upstream-shared-primary
      - alias: unused-model
        model: upstream-unused
  - name: summary-secondary
    base_url: "$upstream_url"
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
assert not (directory / "upstream-requests.txt").read_text(encoding="utf-8"), "CLI contacted the configured upstream fixture"

print("通过：CLI 真实入口读取本地记录，正确汇总最近调用时间和零调用目标；空记录、过滤均正确，且未向上游发送请求")
PY
