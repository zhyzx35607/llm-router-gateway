#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-explanation-smoke.XXXXXX")"
tmp_dir="$(cd "$tmp_dir" && pwd)"
upstream_pid=""

cleanup() {
  if [[ -n "$upstream_pid" ]]; then
    kill "$upstream_pid" 2>/dev/null || true
    wait "$upstream_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/counting_upstream.py" <<'PY'
import http.server
import pathlib
import sys
import threading

request_count = 0
count_lock = threading.Lock()


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/count":
            with count_lock:
                body = str(request_count).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        self.record_request()

    def do_POST(self):
        self.record_request()

    def do_PUT(self):
        self.record_request()

    def do_DELETE(self):
        self.record_request()

    def record_request(self):
        global request_count
        with count_lock:
            request_count += 1
        self.send_response(501)
        self.end_headers()

    def log_message(self, format, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
pathlib.Path(sys.argv[1]).write_text(str(server.server_address[1]), encoding="utf-8")
server.serve_forever()
PY

python3 "$tmp_dir/counting_upstream.py" "$tmp_dir/upstream.port" >"$tmp_dir/upstream.log" 2>&1 &
upstream_pid=$!
for _ in $(seq 1 100); do
  if [[ -s "$tmp_dir/upstream.port" ]]; then
    break
  fi
  if ! kill -0 "$upstream_pid" 2>/dev/null; then
    cat "$tmp_dir/upstream.log" >&2
    echo "counting upstream did not start" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ ! -s "$tmp_dir/upstream.port" ]]; then
  cat "$tmp_dir/upstream.log" >&2
  echo "counting upstream did not become ready" >&2
  exit 1
fi
upstream_port="$(<"$tmp_dir/upstream.port")"

cat > "$tmp_dir/profiles.json" <<'JSON'
{
  "profiles": [
    {
      "name": "fast",
      "model_priorities": ["rapid", "budget", "steady"]
  },
  {
    "name": "blocked",
    "model_priorities": ["rapid", "budget", "steady"],
    "excluded_providers": ["public", "backup", "private"]
    }
  ]
}
JSON

cat > "$tmp_dir/model-fallbacks.json" <<'JSON'
{
  "models": [
    {
      "alias": "rapid",
      "provider": "private",
      "fallback_models": ["steady", "budget"]
    }
  ]
}
JSON

cat > "$tmp_dir/config.yaml" <<EOF
routing_profiles: profiles.json
model_fallbacks: model-fallbacks.json
providers:
  - name: public
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: budget
        model: demo-budget-model
  - name: backup
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: steady
        model: demo-steady-model
  - name: private
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: rapid
        model: demo-fast-model
EOF

cat > "$tmp_dir/input.json" <<'JSON'
[
  {"model": "budget", "profile": "fast"},
  {"model": "not-configured"},
  {"model": "budget", "profile": "blocked"}
]
JSON

if ! "$tmp_dir/llm-router" route-preview \
  --config "$tmp_dir/config.yaml" \
  --input-file "$tmp_dir/input.json" >"$tmp_dir/preview.out" 2>&1; then
  cat "$tmp_dir/preview.out" >&2
  echo "route-preview explanation command failed" >&2
  exit 1
fi

python3 - "$tmp_dir/preview.out" <<'PY'
import pathlib
import re
import sys

output = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
if "批量路由预览：共 3 条请求（只读，不调用上游）" not in output:
    raise SystemExit(f"missing batch preview header:\n{output}")

expected = {
    "matched_rule": '路由策略 "fast"',
    "selected": "服务商 private，模型 rapid（上游模型 demo-fast-model）",
    "selection_reason": '选择原因：路由策略 "fast" 选择了优先级第 1 位的模型 "rapid"。',
    "candidate_order": [
        "【选中】服务商 private，模型 rapid（上游模型 demo-fast-model）",
        "备用：服务商 backup，模型 steady（上游模型 demo-steady-model）",
        "备用：服务商 public，模型 budget（上游模型 demo-budget-model）",
    ],
}

# Collect candidate rows within the first request explanation and verify the
# configured fallback sequence is kept ahead of profile-derived alternatives.
first_explanation = output.split('[2] 模型 "not-configured"：', 1)[0]
if '[1] 模型 "budget"：命中服务商 "private"，模型 "rapid"（上游模型 "demo-fast-model"）' not in first_explanation:
    raise SystemExit(f"missing matched route for 'budget':\n{output}")
if "匹配规则：" + expected["matched_rule"] not in first_explanation:
    raise SystemExit(f"missing or incorrect matched rule:\n{output}")
if "选中路由：" + expected["selected"] not in first_explanation:
    raise SystemExit(f"missing or incorrect selected route:\n{output}")
selection_reason = next(
    (line for line in first_explanation.splitlines() if line.startswith("选择原因：")),
    "",
)
if selection_reason != expected["selection_reason"]:
    raise SystemExit(f"missing or incorrect selection reason:\n{output}")

candidate_order = re.findall(r"^\s+\d+\. (.+)$", first_explanation, re.MULTILINE)
if candidate_order != expected["candidate_order"]:
    raise SystemExit(f"unexpected fallback order: {candidate_order!r}\n{output}")

unknown_model = next(
    (line for line in output.splitlines() if line.startswith('[2] 模型 "not-configured"：')),
    "",
)
expected_unknown_model = '[2] 模型 "not-configured"：未匹配（[unknown_model] 未找到模型别名 "not-configured"。）'
if unknown_model != expected_unknown_model:
    raise SystemExit(f"missing unknown-model reason code and message:\n{output}")

no_available_route = next(
    (line for line in output.splitlines() if line.startswith('[3] 模型 "budget"：')),
    "",
)
expected_no_available_route = '[3] 模型 "budget"：未匹配（[no_available_route] 路由策略 "blocked" 在排除指定服务商后没有可用模型。）'
if no_available_route != expected_no_available_route:
    raise SystemExit(f"missing strategy-mismatch reason code and message:\n{output}")

print(output, end="" if output.endswith("\n") else "\n")
PY

"$tmp_dir/llm-router" route-preview \
  --config "$tmp_dir/config.yaml" \
  --model budget \
  --profile fast >"$tmp_dir/single-matched.out"
grep -Fq '只读预览：不会向上游发送请求。' "$tmp_dir/single-matched.out"
grep -Fq '选中路由：服务商 private，模型 rapid（上游模型 demo-fast-model）' "$tmp_dir/single-matched.out"

"$tmp_dir/llm-router" route-preview \
  --config "$tmp_dir/config.yaml" \
  --model not-configured >"$tmp_dir/single-unmatched.out"
grep -Fq '只读预览：不会向上游发送请求。' "$tmp_dir/single-unmatched.out"
grep -Fq '匹配状态：未匹配' "$tmp_dir/single-unmatched.out"
grep -Fq '[unknown_model] 未找到模型别名 "not-configured"。' "$tmp_dir/single-unmatched.out"

upstream_requests="$(curl --silent --show-error --fail "http://127.0.0.1:$upstream_port/count")"
if [[ "$upstream_requests" != "0" ]]; then
  echo "route explanation unexpectedly called the upstream ($upstream_requests requests)" >&2
  exit 1
fi

printf 'upstream_requests=%s\n' "$upstream_requests"
echo "route explanation confirmed matched routing, unmatched input, fallback order, and zero upstream requests."
