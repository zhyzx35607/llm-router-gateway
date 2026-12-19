#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/smoke-provider-latency.XXXXXX")"
gateway_pid=""
upstream_pid=""
cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  if [[ -n "$upstream_pid" ]]; then
    kill "$upstream_pid" 2>/dev/null || true
    wait "$upstream_pid" 2>/dev/null || true
  fi
  rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

read -r gateway_port upstream_port <<<"$(python3 - <<'PY'
import socket

ports = []
for _ in range(2):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        ports.append(sock.getsockname()[1])
print(*ports)
PY
)"
base_url="http://127.0.0.1:$gateway_port"
cat >"$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: smoke
    base_url: "http://127.0.0.1:$upstream_port/v1"
    api_key: ""
    models:
      - alias: latency-fast
        model: smoke-fast
      - alias: latency-steady
        model: smoke-steady
EOF

cd "$repo_root"
go build -o "$tmp_dir/llm-router" ./cmd/llm-router
python3 -u - "$upstream_port" >"$tmp_dir/upstream.log" 2>&1 <<'PY' &
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import sys
import time


class Provider(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        model = request.get("model", "unknown")
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.end_headers()
        for delay, content in ((0.16, f"本地端点：{model}"), (0.04, " 已完成")):
            time.sleep(delay)
            chunk = {
                "choices": [{"index": 0, "delta": {"content": content}, "finish_reason": None}]
            }
            self.wfile.write(("data: " + json.dumps(chunk, ensure_ascii=False) + "\n\n").encode())
            self.wfile.flush()
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()

    def log_message(self, *_args):
        return


ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), Provider).serve_forever()
PY
upstream_pid=$!
"$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

ready=false
for _ in $(seq 1 100); do
  if curl --silent --fail "$base_url/dashboard/api/provider-latency/models" >"$tmp_dir/models.json"; then
    ready=true
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$ready" != true ]]; then
  cat "$tmp_dir/gateway.log" >&2
  printf '网关未能在预期时间内启动。\n' >&2
  exit 1
fi

curl --silent --show-error --fail "$base_url/" >"$tmp_dir/dashboard.html"
curl --silent --show-error --fail "$base_url/provider-latency.css" >"$tmp_dir/provider-latency.css"
curl --silent --show-error --fail "$base_url/provider-latency.js" >"$tmp_dir/provider-latency.js"
grep -Fq 'id="provider-latency"' "$tmp_dir/dashboard.html"
grep -Fq 'src="/provider-latency.js"' "$tmp_dir/dashboard.html"
grep -Fq 'href="/provider-latency.css"' "$tmp_dir/dashboard.html"
grep -Fq '复制对比结果' "$tmp_dir/dashboard.html"
grep -Fq "['首字延迟', result.ttft_ms], ['总耗时', result.total_ms]" "$tmp_dir/provider-latency.js"
grep -Fq 'result.content ||' "$tmp_dir/provider-latency.js"
grep -Fq 'navigator.clipboard?.writeText' "$tmp_dir/provider-latency.js"

python3 - "$base_url" "$tmp_dir/models.json" <<'PY'
import json
import sys
import urllib.request

base_url, models_path = sys.argv[1:]
with open(models_path, encoding="utf-8") as models_file:
    models = json.load(models_file).get("models", [])
assert {model["name"] for model in models} == {"latency-fast", "latency-steady"}, models
request = urllib.request.Request(
    base_url + "/dashboard/api/provider-latency/run",
    data=json.dumps({
        "model_ids": [model["id"] for model in models],
        "prompt": "请返回本地延迟测试结果。",
    }, ensure_ascii=False).encode(),
    headers={"Content-Type": "application/json", "Accept": "application/json"},
)
with urllib.request.urlopen(request, timeout=15) as response:
    assert response.status == 200
    payload = json.load(response)

results = payload.get("results", [])
assert len(results) == 2, payload
for result in results:
    model = result["upstream_model"]
    assert result["status"] == "success", result
    assert result["status_code"] == 200, result
    assert result["ttft_ms"] > 0, result
    assert result["total_ms"] >= result["ttft_ms"], result
    assert f"本地端点：{model} 已完成" == result["content"], result
    print(
        f"{result['name']} HTTP {result['status_code']}，"
        f"首字 {result['ttft_ms']} ms，总耗时 {result['total_ms']} ms，"
        f"内容 {result['content']}"
    )
PY

printf '模型响应速度对比页面真实网关冒烟测试通过。\n'
