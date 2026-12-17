#!/bin/sh
set -eu

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-preview-smoke.XXXXXX")"
tmp_dir="$(cd "$tmp_dir" && pwd)"
upstream_pid=""
gateway_pid=""

cleanup() {
  for process_id in "$gateway_pid" "$upstream_pid"; do
    if [ -n "$process_id" ]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$upstream_pid"; do
    if [ -n "$process_id" ]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
  rm -rf "$tmp_dir"
}
trap cleanup 0
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/counting_upstream.py" <<'PY'
import http.server
import pathlib
import sys
import threading

count = 0
lock = threading.Lock()


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        global count
        if self.path == "/count":
            with lock:
                body = str(count).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        self.record_request()

    def do_POST(self):
        self.record_request()

    def record_request(self):
        global count
        with lock:
            count += 1
        self.send_response(501)
        self.end_headers()

    def log_message(self, format, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
pathlib.Path(sys.argv[1]).write_text(str(server.server_address[1]), encoding="utf-8")
server.serve_forever()
PY

python3 -B "$tmp_dir/counting_upstream.py" "$tmp_dir/upstream.port" >"$tmp_dir/upstream.log" 2>&1 &
upstream_pid=$!
attempt=0
while [ "$attempt" -lt 100 ]; do
  if [ -s "$tmp_dir/upstream.port" ]; then
    break
  fi
  if ! kill -0 "$upstream_pid" 2>/dev/null; then
    cat "$tmp_dir/upstream.log" >&2
    echo "counting upstream did not start" >&2
    exit 1
  fi
  sleep 0.05
  attempt=$((attempt + 1))
done
if [ ! -s "$tmp_dir/upstream.port" ]; then
  cat "$tmp_dir/upstream.log" >&2
  echo "counting upstream did not become ready" >&2
  exit 1
fi
upstream_port="$(cat "$tmp_dir/upstream.port")"
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"

cat > "$tmp_dir/profiles.json" <<'JSON'
{
  "profiles": [
    {
      "name": "fast",
      "model_priorities": ["rapid", "budget"]
    }
  ]
}
JSON

cat > "$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
routing_profiles: profiles.json
usage_costs: "$tmp_dir/usage-costs.json"
providers:
  - name: public
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: budget
        model: demo-budget-model
  - name: private
    base_url: http://127.0.0.1:$upstream_port/v1
    models:
      - alias: rapid
        model: demo-fast-model
EOF

cat > "$tmp_dir/requests.json" <<'JSON'
[
  {"model":"budget","profile":"fast"},
  {"model":"not-configured"}
]
JSON

"$tmp_dir/llm-router" route-preview \
  --config "$tmp_dir/config.yaml" \
  --input-file "$tmp_dir/requests.json" > "$tmp_dir/preview.out"
grep -Fq '批量路由预览：共 2 条请求（只读，不调用上游）' "$tmp_dir/preview.out"
grep -Fq '[1] 模型 "budget"：命中服务商 "private"，模型 "rapid"（上游模型 "demo-fast-model"）' "$tmp_dir/preview.out"
grep -Fq '匹配规则：路由策略 "fast"' "$tmp_dir/preview.out"
grep -Fq '[2] 模型 "not-configured"：未匹配（[unknown_model] 未找到模型别名 "not-configured"。）' "$tmp_dir/preview.out"
cat "$tmp_dir/preview.out"

dashboard_url="http://127.0.0.1:$gateway_port"
"$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!
ready=0
attempt=0
while [ "$attempt" -lt 100 ]; do
  if curl --silent --fail "$dashboard_url/dashboard/api/route-preview" >"$tmp_dir/catalog.json"; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.05
  attempt=$((attempt + 1))
done
if [ "$ready" != 1 ]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "gateway did not become ready at $dashboard_url" >&2
  exit 1
fi

curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -d '{"model":"budget","router_profile":"fast"}' \
  "$dashboard_url/dashboard/api/route-preview" > "$tmp_dir/profile-preview.json"
python3 - "$tmp_dir/profile-preview.json" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    result = json.load(stream)

assert result["matched_rule"] == "fast", result
assert result["selected"] == {
    "provider": "private",
    "model": "rapid",
    "upstream_model": "demo-fast-model",
}, result
assert result["fallback"] == [{
    "provider": "public",
    "model": "budget",
    "upstream_model": "demo-budget-model",
}], result
print("profile_api_preview=" + json.dumps(result, ensure_ascii=False, sort_keys=True))
PY

curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Provider: public' \
  -d '{"model":"budget","router_profile":"fast"}' \
  "$dashboard_url/dashboard/api/route-preview" > "$tmp_dir/provider-preview.json"
python3 - "$tmp_dir/provider-preview.json" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as stream:
    result = json.load(stream)

assert result["matched_rule"] == "direct model alias", result
assert result["selected"] == {
    "provider": "public",
    "model": "budget",
    "upstream_model": "demo-budget-model",
}, result
assert result["fallback"] == [], result
print("provider_api_preview=" + json.dumps(result, ensure_ascii=False, sort_keys=True))
PY

curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -d '{"name":"Smoke coding route","enabled":true,"match":{"task":"coding","context_min":100,"context_max":200},"model":"rapid"}' \
  "$dashboard_url/dashboard/api/routing-rules" > "$tmp_dir/routing-rule.json"
curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -d '{"model":"budget","task_tag":"coding","context_length":120}' \
  "$dashboard_url/dashboard/api/routing-rules/preview" > "$tmp_dir/routing-rule-task-tag-hit.json"
curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Task: coding' \
  -d '{"model":"budget","context_length":120}' \
  "$dashboard_url/dashboard/api/routing-rules/preview" > "$tmp_dir/routing-rule-header-hit.json"
curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Task: coding' \
  -d '{"model":"budget","task_tag":"uncategorized","context_length":120}' \
  "$dashboard_url/dashboard/api/routing-rules/preview" > "$tmp_dir/routing-rule-task-tag-miss.json"
curl --silent --show-error --fail \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Task: coding' \
  -d '{"model":"budget","context_length":80}' \
  "$dashboard_url/dashboard/api/routing-rules/preview" > "$tmp_dir/routing-rule-context-miss.json"
python3 - \
  "$tmp_dir/routing-rule-task-tag-hit.json" \
  "$tmp_dir/routing-rule-header-hit.json" \
  "$tmp_dir/routing-rule-task-tag-miss.json" \
  "$tmp_dir/routing-rule-context-miss.json" <<'PY'
import json
import sys

def load(path):
    with open(path, encoding="utf-8") as stream:
        return json.load(stream)

task_tag_hit, header_hit, task_tag_miss, context_miss = map(load, sys.argv[1:])
for matched in (task_tag_hit, header_hit):
    assert matched["matched"] is True, matched
    assert matched["selected_model"] == "rapid", matched
    assert matched["rule"]["id"], matched
    assert matched["rule"]["name"] == "Smoke coding route", matched
    assert matched["rule"]["model"] == "rapid", matched
    assert matched["rule"]["match"] == {
        "task": "coding",
        "context_min": 100,
        "context_max": 200,
    }, matched
for unmatched in (task_tag_miss, context_miss):
    assert unmatched["matched"] is False, unmatched
    assert unmatched["selected_model"] == "", unmatched
    assert "rule" not in unmatched, unmatched
print("routing_rules_api_task_tag_hit=" + json.dumps(task_tag_hit, ensure_ascii=False, sort_keys=True))
print("routing_rules_api_header_hit=" + json.dumps(header_hit, ensure_ascii=False, sort_keys=True))
print("routing_rules_api_task_tag_miss=" + json.dumps(task_tag_miss, ensure_ascii=False, sort_keys=True))
print("routing_rules_api_context_miss=" + json.dumps(context_miss, ensure_ascii=False, sort_keys=True))
PY

"$tmp_dir/llm-router" usage-report --config "$tmp_dir/config.yaml" > "$tmp_dir/usage-report.out"
grep -Fq '所选日期范围内没有上游调用记录。' "$tmp_dir/usage-report.out"
if [ -s "$tmp_dir/usage-costs.jsonl" ]; then
  cat "$tmp_dir/usage-report.out" >&2
  echo "route preview unexpectedly created usage records" >&2
  exit 1
fi

upstream_requests="$(curl --silent --show-error --fail "http://127.0.0.1:$upstream_port/count")"
if [ "$upstream_requests" != "0" ]; then
  echo "route preview unexpectedly called the upstream ($upstream_requests requests)" >&2
  exit 1
fi

printf 'upstream_requests=%s\n' "$upstream_requests"
printf 'usage_records=0\n'
echo "route preview CLI confirmed matched and unmatched results without upstream calls or usage records."
