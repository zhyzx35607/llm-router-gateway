#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/model-health-check-smoke.XXXXXX")"
provider_pid=""
gateway_pid=""
smoke_api_key="model-health-smoke-secret"

cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
  rm -rf "$tmp_dir"
  echo "Cleanup: local gateway/provider stopped; temporary files removed."
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$repo_root"
echo "Building model-health-check smoke binary..."
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/provider.py" <<'PY'
import http.server
import json
import pathlib
import socket
import sys
import threading
import time

state_path = pathlib.Path(sys.argv[1])
port_path = pathlib.Path(sys.argv[2])
requests_path = pathlib.Path(sys.argv[3])
expected_key = "Bearer " + __import__("os").environ["MODEL_HEALTH_SMOKE_API_KEY"]
requests_lock = threading.Lock()


class Handler(http.server.BaseHTTPRequestHandler):
    def record_request(self, mode, auth_matches, advertised_models):
        with requests_lock, requests_path.open("a", encoding="utf-8") as requests_file:
            requests_file.write(json.dumps({
                "method": self.command,
                "path": self.path,
                "mode": mode,
                "auth_matches": auth_matches,
                "advertised_models": advertised_models,
            }) + "\n")

    def do_GET(self):
        mode = state_path.read_text(encoding="utf-8").strip()
        auth_matches = self.headers.get("Authorization") == expected_key
        advertised_models = ["smoke-upstream-model", "smoke-secondary-upstream-model"] if mode in {"success", "slow"} and auth_matches else []
        self.record_request(mode, auth_matches, advertised_models)
        if self.path != "/v1/models":
            self.send_error(404)
            return
        if not auth_matches:
            self.send_error(401)
            return
        if mode == "rejected":
            self.send_error(403)
            return
        if mode == "disconnect":
            self.connection.shutdown(socket.SHUT_RDWR)
            self.connection.close()
            return
        if mode == "slow":
            time.sleep(1.1)

        body = json.dumps({"data": [
            {"id": "smoke-upstream-model"},
            {"id": "smoke-secondary-upstream-model"},
        ]}).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        mode = state_path.read_text(encoding="utf-8").strip()
        auth_matches = self.headers.get("Authorization") == expected_key
        self.record_request(mode, auth_matches, [])
        self.send_error(405)

    def log_message(self, format, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
port_path.write_text(str(server.server_address[1]), encoding="utf-8")
server.serve_forever()
PY

printf 'success\n' > "$tmp_dir/provider-state"
MODEL_HEALTH_SMOKE_API_KEY="$smoke_api_key" python3 "$tmp_dir/provider.py" \
  "$tmp_dir/provider-state" "$tmp_dir/provider.port" "$tmp_dir/provider-requests.jsonl" \
  > "$tmp_dir/provider.log" 2>&1 &
provider_pid=$!

for _ in $(seq 1 100); do
  if [[ -s "$tmp_dir/provider.port" ]]; then
    break
  fi
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    echo "Local model fixture failed to start; details withheld to avoid leaking credentials." >&2
    exit 1
  fi
  sleep 0.05
done
if [[ ! -s "$tmp_dir/provider.port" ]]; then
  echo "Local model fixture did not become ready." >&2
  exit 1
fi

provider_port="$(<"$tmp_dir/provider.port")"

cat > "$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:0"
providers:
  - name: model-health-smoke
    base_url: http://127.0.0.1:$provider_port/v1
    api_key: \${MODEL_HEALTH_SMOKE_API_KEY}
    models:
      - alias: smoke-model
        model: smoke-upstream-model
      - alias: smoke-secondary-model
        model: smoke-secondary-upstream-model
EOF

env -i PATH="$PATH" HOME="$tmp_dir" TMPDIR="$tmp_dir" \
  MODEL_HEALTH_SMOKE_API_KEY="$smoke_api_key" \
  "$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" \
  > "$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

gateway_url=""
ready=0
for _ in $(seq 1 120); do
  if [[ -z "$gateway_url" ]]; then
    gateway_url="$(sed -n 's|^模型路由网关正在监听 \(127\.0\.0\.1:[1-9][0-9]*\)$|http://\1|p' "$tmp_dir/gateway.log")"
  fi
  if [[ -n "$gateway_url" ]] && curl --silent --fail --connect-timeout 1 --max-time 2 \
    "$gateway_url/" -o "$tmp_dir/index.html"; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    echo "Gateway exited before becoming ready; details withheld to avoid leaking credentials." >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then
  echo "Gateway did not become ready at the local address." >&2
  exit 1
fi

if ! curl --silent --show-error --fail --connect-timeout 1 --max-time 5 \
  "$gateway_url/dashboard.js" -o "$tmp_dir/dashboard.js"; then
  echo "Dashboard JavaScript did not load successfully." >&2
  exit 1
fi

python3 - "$tmp_dir/index.html" "$tmp_dir/dashboard.js" <<'PY'
from pathlib import Path
import sys

page = Path(sys.argv[1]).read_text(encoding="utf-8")
script = Path(sys.argv[2]).read_text(encoding="utf-8")
assert 'class="model-health-check"' in page, "Dashboard is missing the model-health-check section"
assert "model-health-check" in script, "Dashboard script does not reference the model-health-check API/UI"
PY

post_model_health_check() {
  local model="$1"
  local output_path="$2"
  curl --silent --show-error --connect-timeout 2 --max-time 20 \
    -H 'Content-Type: application/json' \
    -d "{\"model\":\"$model\"}" \
    -o "$output_path" -w '%{http_code}' \
    "$gateway_url/dashboard/api/model-health-check"
}

set_fixture_state() {
  printf '%s\n' "$1" > "$tmp_dir/provider-state.next"
  mv "$tmp_dir/provider-state.next" "$tmp_dir/provider-state"
}

check_configured_model() {
  local mode="$1"
  local model="$2"
  local upstream_model="$3"
  local expected_status="$4"
  local expected_message="$5"
  local response_path="$tmp_dir/$model-$mode.json"
  local response_status
  set_fixture_state "$mode"
  response_status="$(post_model_health_check "$model" "$response_path")"
  if [[ "$response_status" != "200" ]]; then
    echo "Model health check $mode case returned HTTP $response_status." >&2
    exit 1
  fi
python3 - "$response_path" "$mode" "$model" "$upstream_model" "$expected_status" "$expected_message" <<'PY'
import json
from pathlib import Path
import sys

payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
mode, expected_model, expected_upstream_model, expected_status, expected_message = sys.argv[2:]
status = payload.get("status")
if mode in {"success", "slow"}:
    assert status in {"healthy", "degraded"}, payload
    if mode == "slow":
        assert status == "degraded", payload
        assert payload.get("duration_ms", 0) >= 1000, payload
        assert payload.get("message") == "模型可用，但服务商响应较慢。", payload
    elif status == "degraded":
        assert payload.get("message") == "模型可用，但服务商响应较慢。", payload
    else:
        assert payload.get("message") == expected_message, payload
else:
    assert status == expected_status, payload
    assert payload.get("message") == expected_message, payload
assert payload.get("model") == expected_model, payload
assert payload.get("provider") == "model-health-smoke", payload
assert payload.get("upstream_model") == expected_upstream_model, payload
assert type(payload.get("duration_ms")) is int and payload["duration_ms"] >= 0, payload
if mode in {"success", "slow"}:
    assert (status == "degraded") == (payload["duration_ms"] >= 1000), payload
print(f'Model health check {mode}: status={status}, duration_ms={payload["duration_ms"]}')
PY
}

check_configured_model success smoke-model smoke-upstream-model healthy '模型已在服务商模型列表中，可访问。'
check_configured_model success smoke-secondary-model smoke-secondary-upstream-model healthy '模型已在服务商模型列表中，可访问。'
check_configured_model slow smoke-model smoke-upstream-model degraded '模型可用，但服务商响应较慢。'
check_configured_model rejected smoke-model smoke-upstream-model unavailable '无法检查服务商模型列表，请检查 API 地址、认证或网络。'
check_configured_model disconnect smoke-model smoke-upstream-model unavailable '无法检查服务商模型列表，请检查 API 地址、认证或网络。'

before_unconfigured="$(wc -l < "$tmp_dir/provider-requests.jsonl")"
unconfigured_status="$(post_model_health_check smoke-unconfigured "$tmp_dir/unconfigured.json")"
if [[ "$unconfigured_status" != "200" ]]; then
  echo "Unconfigured model returned HTTP $unconfigured_status; expected a health-check result." >&2
  exit 1
fi
python3 - "$tmp_dir/unconfigured.json" <<'PY'
import json
from pathlib import Path
import sys

payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
assert payload.get("status") == "unconfigured", payload
assert payload.get("message") == "未找到已配置模型，请检查模型别名并刷新模型列表。", payload
assert "duration_ms" not in payload, payload
print("Unconfigured model returned actionable Chinese guidance and omitted the check duration.")
PY
after_unconfigured="$(wc -l < "$tmp_dir/provider-requests.jsonl")"
if [[ "$before_unconfigured" != "$after_unconfigured" ]]; then
  echo "Unconfigured model unexpectedly contacted the upstream fixture." >&2
  exit 1
fi

TMPDIR="$tmp_dir" MODEL_HEALTH_SMOKE_API_KEY="$smoke_api_key" python3 - "$gateway_url" \
  "$tmp_dir/provider-state" "$tmp_dir/provider-requests.jsonl" <<'PY'
import json
import os
from pathlib import Path
import sys
from playwright.sync_api import sync_playwright

gateway_url, state_path, requests_path = sys.argv[1:]
secret = os.environ["MODEL_HEALTH_SMOKE_API_KEY"]
console_errors = []
page_errors = []
http_failures = []
browser_requests = []
api_responses = []
page_texts = []


def set_fixture_state(mode):
    state_file = Path(state_path)
    next_file = state_file.with_name(state_file.name + ".browser-next")
    next_file.write_text(mode + "\n", encoding="utf-8")
    next_file.replace(state_file)


def inject_unconfigured_alias(route):
    response = route.fetch()
    payload = response.json()
    assert isinstance(payload, dict) and isinstance(payload.get("data"), list), payload
    if not any(isinstance(model, dict) and model.get("id") == "smoke-unconfigured" for model in payload["data"]):
        payload["data"].append({"id": "smoke-unconfigured", "object": "model"})
    route.fulfill(
        status=response.status,
        content_type="application/json",
        body=json.dumps(payload, ensure_ascii=False),
    )


with sync_playwright() as playwright:
    browser = playwright.chromium.launch(headless=True)
    page = browser.new_page()
    page.on("console", lambda message: console_errors.append(message.text) if message.type == "error" else None)
    page.on("pageerror", lambda error: page_errors.append(str(error)))
    page.on("response", lambda response: http_failures.append(
        f"HTTP {response.status} {response.url}"
    ) if response.status >= 500 else None)
    page.on("request", lambda request: browser_requests.append({
        "url": request.url,
        "method": request.method,
        "post_data": request.post_data or "",
        "headers": request.all_headers(),
    }))
    page.route("**/v1/models", inject_unconfigured_alias)
    page.goto(gateway_url, wait_until="domcontentloaded", timeout=30000)
    page.wait_for_function(
        "Array.from(document.querySelector('#model-health-check-model').options).some(option => option.value === 'smoke-unconfigured')",
        timeout=30000,
    )
    model_select = page.locator("#model-health-check-model")
    configured_models = model_select.locator("option").evaluate_all(
        "options => options.map(option => option.value)"
    )
    assert "smoke-model" in configured_models, configured_models
    assert "smoke-secondary-model" in configured_models, configured_models
    check_button = page.locator("#model-health-check-button")
    badge = page.locator("#model-health-check-result-badge")
    status = page.locator("#model-health-check-status")
    result = page.locator("#model-health-check-result")
    result_duration = page.locator("#model-health-check-result-duration")
    result_message = page.locator("#model-health-check-result-message")

    outcomes = {
        "healthy": {
            "badge": "连通正常",
            "api_message": "模型已在服务商模型列表中，可访问。",
            "message": "服务商模型列表中发现此模型。轻量检查未调用聊天生成，完整生成情况仍需以实际请求为准。",
            "status": "检查完成。",
        },
        "degraded": {
            "badge": "响应较慢",
            "api_message": "模型可用，但服务商响应较慢。",
            "message": "服务商模型列表中发现此模型，但上游响应较慢。轻量检查未调用聊天生成；若问题持续，请检查服务商端点或稍后重试。",
            "status": "检查完成。",
        },
        "unavailable": {
            "badge": "暂不可用",
            "api_message": "无法检查服务商模型列表，请检查 API 地址、认证或网络。",
            "message": "上游暂未确认该模型可用，可能是服务商端点不可达、模型未发布或配置不匹配。请核对模型配置，或稍后重试。",
            "status": "检查未通过，请查看下方建议。",
        },
        "unconfigured": {
            "badge": "尚未配置",
            "api_message": "未找到已配置模型，请检查模型别名并刷新模型列表。",
            "message": "未找到已配置模型。请确认模型别名已启用，并刷新模型列表后重试。",
            "status": "模型尚未配置，请查看下方建议。",
        },
    }

    def run_check(model, expected_status):
        model_select.select_option(model)
        with page.expect_response(
            lambda response: response.url.endswith("/dashboard/api/model-health-check")
            and response.request.method == "POST",
            timeout=30000,
        ) as response_info:
            check_button.click()
        response = response_info.value
        response_body = response.text()
        api_responses.append(response_body)
        assert response.status == 200, (response.status, response_body)
        payload = json.loads(response_body)
        actual_status = payload.get("status")
        if expected_status == "healthy":
            assert actual_status in {"healthy", "degraded"}, payload
        else:
            assert actual_status == expected_status, payload
        expected = outcomes[actual_status]
        assert payload.get("message") == expected["api_message"], payload
        if actual_status in {"healthy", "degraded"}:
            assert type(payload.get("duration_ms")) is int and payload["duration_ms"] >= 0, payload
            assert (actual_status == "degraded") == (payload["duration_ms"] >= 1000), payload
        page.wait_for_function(
            "expected => document.querySelector('#model-health-check-result-badge').textContent === expected",
            arg=expected["badge"],
            timeout=30000,
        )
        assert result.is_visible(), "Model health check result is hidden"
        assert status.inner_text() == expected["status"], status.inner_text()
        assert result_message.inner_text() == expected["message"], result_message.inner_text()
        if actual_status == "unconfigured":
            assert "duration_ms" not in payload, payload
            assert result_duration.inner_text() == "未执行", result_duration.inner_text()
        else:
            assert type(payload.get("duration_ms")) is int and payload["duration_ms"] >= 0, payload
            assert result_duration.inner_text() == f'{payload["duration_ms"]} 毫秒', result_duration.inner_text()
        page_texts.append(page.locator("body").inner_text())

    set_fixture_state("success")
    run_check("smoke-model", "healthy")
    run_check("smoke-secondary-model", "healthy")

    set_fixture_state("slow")
    run_check("smoke-model", "degraded")

    set_fixture_state("rejected")
    run_check("smoke-model", "unavailable")

    set_fixture_state("disconnect")
    run_check("smoke-model", "unavailable")

    before_unconfigured = len(Path(requests_path).read_text(encoding="utf-8").splitlines())
    run_check("smoke-unconfigured", "unconfigured")
    after_unconfigured = len(Path(requests_path).read_text(encoding="utf-8").splitlines())
    assert before_unconfigured == after_unconfigured, (before_unconfigured, after_unconfigured)

    page.route("**/v1/models", lambda route: route.fulfill(
        status=200, content_type="application/json", body="{invalid-json",
    ))
    page.locator("#refresh-models").click()
    page.wait_for_function(
        "document.querySelector('#model-health-check-status').textContent === '模型列表加载失败。请检查网关连接后刷新页面重试。'",
        timeout=30000,
    )
    assert model_select.inner_text() == "模型列表加载失败", model_select.inner_text()
    assert model_select.is_disabled() and check_button.is_disabled(), "Failed model loading left health check controls enabled"
    assert result.is_hidden(), "Failed model loading retained an old health check result"
    page_texts.append(page.locator("body").inner_text())
    browser.close()

assert not console_errors, console_errors
assert not page_errors, page_errors
assert not http_failures, http_failures
browser_activity = json.dumps({"requests": browser_requests, "responses": api_responses, "page_texts": page_texts})
assert secret not in browser_activity, "Smoke API key appeared in browser traffic or visible page text"
check_requests = [
    request for request in browser_requests
    if request["url"].endswith("/dashboard/api/model-health-check")
]
assert len(check_requests) == 6, check_requests
assert [json.loads(request["post_data"]).get("model") for request in check_requests] == [
    "smoke-model", "smoke-secondary-model", "smoke-model", "smoke-model", "smoke-model", "smoke-unconfigured"
], check_requests
print("Dashboard browser flow passed for both configured models, slow response, HTTP rejection, disconnect, unconfigured models, and model-list loading failure.")
PY

MODEL_HEALTH_SMOKE_API_KEY="$smoke_api_key" python3 - \
  "$tmp_dir/smoke-model-success.json" "$tmp_dir/smoke-secondary-model-success.json" "$tmp_dir/smoke-model-slow.json" "$tmp_dir/smoke-model-rejected.json" "$tmp_dir/smoke-model-disconnect.json" "$tmp_dir/unconfigured.json" \
  "$tmp_dir/index.html" "$tmp_dir/dashboard.js" "$tmp_dir/provider.log" \
  "$tmp_dir/gateway.log" "$tmp_dir/provider-requests.jsonl" <<'PY'
import json
import os
from pathlib import Path
import sys

secret = os.environ["MODEL_HEALTH_SMOKE_API_KEY"]
paths = [Path(path) for path in sys.argv[1:]]
for path in paths:
    if path.exists():
        content = path.read_text(encoding="utf-8", errors="replace")
        assert secret not in content, f"A response, page, script, or log leaked the smoke API key ({path.name})"

requests = [json.loads(line) for line in paths[-1].read_text(encoding="utf-8").splitlines()]
assert len(requests) == 10, requests
assert all(request["method"] == "GET" and request["path"] == "/v1/models" for request in requests), requests
assert all(request["auth_matches"] for request in requests), requests
assert [request["mode"] for request in requests] == ["success", "success", "slow", "rejected", "disconnect"] * 2, requests
assert [request["advertised_models"] for request in requests] == [
    ["smoke-upstream-model", "smoke-secondary-upstream-model"],
    ["smoke-upstream-model", "smoke-secondary-upstream-model"],
    ["smoke-upstream-model", "smoke-secondary-upstream-model"], [], [],
    ["smoke-upstream-model", "smoke-secondary-upstream-model"],
    ["smoke-upstream-model", "smoke-secondary-upstream-model"],
    ["smoke-upstream-model", "smoke-secondary-upstream-model"], [], [],
], requests
print("Local fixture observed ten authenticated GET /v1/models checks across both configured models and skipped the unconfigured model.")
PY

echo "Model-health-check smoke passed using only the local fixture and no external credentials."
