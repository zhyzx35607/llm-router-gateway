#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

tmpdir="$(mktemp -d "$workspace_root/.model-fallback.XXXXXX")"
gateway_pid=
preferred_pid=
backup_pid=
cleanup() {
  for process_id in "$gateway_pid" "$preferred_pid" "$backup_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$preferred_pid" "$backup_pid"; do
    if [[ -n "$process_id" ]]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
  rm -rf "$tmpdir"
}
trap cleanup EXIT

free_port() {
  python3 - <<'PY'
import socket
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    print(sock.getsockname()[1])
PY
}

gateway_port="$(free_port)"
preferred_port="$(free_port)"
backup_port="$(free_port)"
go build -o "$tmpdir/llm-router" ./cmd/llm-router

cat > "$tmpdir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
model_fallbacks: "$tmpdir/model-fallbacks.json"
routing_profiles: "$tmpdir/profiles.json"
providers:
  - name: preferred-provider
    base_url: "http://127.0.0.1:$preferred_port/v1"
    models:
      - alias: preferred
        model: demo-preferred
      - alias: direct
        model: demo-direct
  - name: backup-provider
    base_url: "http://127.0.0.1:$backup_port/v1"
    models:
      - alias: backup
        model: demo-backup
  - name: policy-provider
    base_url: "http://127.0.0.1:1/v1"
    models:
      - alias: policy
        model: demo-policy
EOF

cat > "$tmpdir/profiles.json" <<'EOF'
{"profiles":[{"name":"fallback-check","model_priorities":["preferred","backup","policy"]}]}
EOF

python3 examples/model_fallback/provider.py --name 首选 --port "$preferred_port" --fail-if 触发备用 > "$tmpdir/preferred.log" 2>&1 &
preferred_pid=$!
python3 examples/model_fallback/provider.py --name 备用 --port "$backup_port" > "$tmpdir/backup.log" 2>&1 &
backup_pid=$!

gateway_url="http://127.0.0.1:$gateway_port"
start_gateway() {
  "$tmpdir/llm-router" --config "$tmpdir/config.yaml" > "$tmpdir/gateway.log" 2>&1 &
  gateway_pid=$!
}
wait_for_gateway() {
  for _ in $(seq 1 80); do
    if curl --silent --fail "$gateway_url/v1/models" >/dev/null; then
      return 0
    fi
    sleep 0.1
  done
  cat "$tmpdir/gateway.log" >&2
  echo "网关未能启动" >&2
  return 1
}
start_gateway
wait_for_gateway

curl --fail --silent --show-error -X PUT "$gateway_url/dashboard/api/model-fallbacks" \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","provider":"preferred-provider","fallback_models":["backup"]}' > "$tmpdir/fallback-setting.json"
curl --fail --silent --show-error "$gateway_url/dashboard/api/model-fallbacks" > "$tmpdir/fallbacks.json"
python3 - "$tmpdir/fallback-setting.json" "$tmpdir/fallbacks.json" <<'PY'
import json
import sys
from pathlib import Path

updated = json.loads(Path(sys.argv[1]).read_text())
settings = json.loads(Path(sys.argv[2]).read_text())
assert updated["model"]["alias"] == "preferred", updated
assert updated["model"]["fallback_models"] == ["backup"], updated
preferred = next(model for model in settings["models"] if model["alias"] == "preferred")
assert preferred["fallback_models"] == ["backup"], settings
print("已通过模型配置接口保存并读取备用顺序")
PY

# Confirm the dashboard setting is persisted on disk and loaded by a fresh gateway process.
kill "$gateway_pid"
wait "$gateway_pid" 2>/dev/null || true
gateway_pid=
start_gateway
wait_for_gateway
curl --fail --silent --show-error "$gateway_url/dashboard/api/model-fallbacks" > "$tmpdir/fallbacks-after-restart.json"
python3 - "$tmpdir/fallbacks-after-restart.json" <<'PY'
import json
import sys
from pathlib import Path

settings = json.loads(Path(sys.argv[1]).read_text())
preferred = next(model for model in settings["models"] if model["alias"] == "preferred")
assert preferred["fallback_models"] == ["backup"], settings
print("网关重启后仍读取到已保存的备用顺序")
PY

curl --fail --silent --show-error -X POST "$gateway_url/dashboard/api/route-preview" \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","router_profile":"fallback-check"}' > "$tmpdir/route-preview.json"
python3 - "$tmpdir/route-preview.json" <<'PY'
import json
import sys
from pathlib import Path

preview = json.loads(Path(sys.argv[1]).read_text())
aliases = [hop["model"] for hop in preview["fallback"]]
assert preview["selected"]["model"] == "preferred", preview
assert aliases == ["backup", "policy"], preview
keys = [(hop["provider"], hop["model"]) for hop in preview["fallback"]]
assert len(keys) == len(set(keys)), preview
print("路由预览通过：首选模型的已配置备用顺序优先，并与策略候选去重合并")
PY

curl --fail --silent --show-error -D "$tmpdir/preferred-headers.txt" -o "$tmpdir/preferred-response.json" -X POST "$gateway_url/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","messages":[{"role":"user","content":"正常请求"}]}'
curl --fail --silent --show-error -D "$tmpdir/fallback-headers.txt" -o "$tmpdir/fallback-response.json" -X POST "$gateway_url/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","messages":[{"role":"user","content":"触发备用"}]}'
curl --fail --silent --show-error -D "$tmpdir/direct-headers.txt" -o "$tmpdir/direct-response.json" -X POST "$gateway_url/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"model":"direct","messages":[{"role":"user","content":"无备用模型时保持原路由"}]}'
curl --fail --silent --show-error "$gateway_url/api/requests?range=all" > "$tmpdir/requests.json"
python3 - "$tmpdir/preferred-response.json" "$tmpdir/fallback-response.json" "$tmpdir/direct-response.json" "$tmpdir/requests.json" "$tmpdir/preferred-headers.txt" "$tmpdir/fallback-headers.txt" "$tmpdir/direct-headers.txt" <<'PY'
import json
import sys
from pathlib import Path

def latency_ms(attempt):
    latency = attempt.get("latency_ms")
    assert type(latency) is int and latency >= 0, attempt
    return latency

preferred_response, fallback_response, direct_response, history = (
    json.loads(Path(path).read_text()) for path in sys.argv[1:5]
)
preferred_headers, fallback_headers = (
    Path(path).read_text().lower() for path in sys.argv[5:7]
)
direct_headers = Path(sys.argv[7]).read_text().lower()
assert "x-llm-router-requested-model: preferred" in preferred_headers, preferred_headers
assert "x-llm-router-model: preferred" in preferred_headers, preferred_headers
assert "x-llm-router-fallback: false" in preferred_headers, preferred_headers
assert "x-llm-router-requested-model: preferred" in fallback_headers, fallback_headers
assert "x-llm-router-model: backup" in fallback_headers, fallback_headers
assert "x-llm-router-fallback: true" in fallback_headers, fallback_headers
assert "x-llm-router-requested-model: direct" in direct_headers, direct_headers
assert "x-llm-router-model: direct" in direct_headers, direct_headers
assert "x-llm-router-fallback: false" in direct_headers, direct_headers
preferred_content = preferred_response["choices"][0]["message"]["content"]
fallback_content = fallback_response["choices"][0]["message"]["content"]
direct_content = direct_response["choices"][0]["message"]["content"]
assert preferred_content == "首选 已处理模型 demo-preferred", preferred_content
assert fallback_content == "备用 已处理模型 demo-backup", fallback_content
assert direct_content == "首选 已处理模型 demo-direct", direct_content

rows = [row for row in history["requests"] if row.get("requested_model") == "preferred"]
assert len(rows) == 2, rows
preferred = next(row for row in rows if row["content"] == preferred_content)
fallback = next(row for row in rows if row["content"] == fallback_content)
assert preferred["provider"] == "preferred-provider" and preferred["model"] == "preferred", preferred
assert preferred["fallback"] is False and preferred["status_code"] == 200, preferred
preferred_latency = latency_ms(preferred["attempts"][0])
assert preferred["attempts"] == [{
    "model": "preferred", "provider": "preferred-provider", "upstream_model": "demo-preferred",
    "status_code": 200, "outcome": "completed", "latency_ms": preferred_latency,
}], preferred
assert fallback["provider"] == "backup-provider" and fallback["model"] == "backup", fallback
assert fallback["fallback"] is True and fallback["status_code"] == 200, fallback
assert fallback.get("fallback_reason"), fallback
fallback_latencies = [latency_ms(attempt) for attempt in fallback["attempts"]]
assert fallback["attempts"] == [
    {"model": "preferred", "provider": "preferred-provider", "upstream_model": "demo-preferred", "status_code": 503, "outcome": "failed", "reason": "上游返回 HTTP 503", "latency_ms": fallback_latencies[0]},
    {"model": "backup", "provider": "backup-provider", "upstream_model": "demo-backup", "status_code": 200, "outcome": "completed", "latency_ms": fallback_latencies[1]},
], fallback
direct = next(row for row in history["requests"] if row.get("requested_model") == "direct")
assert direct["provider"] == "preferred-provider" and direct["model"] == "direct", direct
assert direct["fallback"] is False and direct["status_code"] == 200, direct
direct_latency = latency_ms(direct["attempts"][0])
assert direct["attempts"] == [{
    "model": "direct", "provider": "preferred-provider", "upstream_model": "demo-direct",
    "status_code": 200, "outcome": "completed", "latency_ms": direct_latency,
}], direct
print("HTTP 冒烟通过：正常请求与无备用模型均直达主模型；首选返回 503 后按顺序尝试备用并成功响应")
PY
