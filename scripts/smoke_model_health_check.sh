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
GOCACHE="$tmp_dir/go-cache" go build -o "$tmp_dir/llm-router" ./cmd/llm-router

cat > "$tmp_dir/provider.py" <<'PY'
import http.server
import json
import pathlib
import socket
import sys
import threading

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
        advertised_models = ["smoke-upstream-model"] if mode == "success" and auth_matches else []
        self.record_request(mode, auth_matches, advertised_models)
        if self.path != "/v1/models":
            self.send_error(404)
            return
        if not auth_matches:
            self.send_error(401)
            return
        if mode == "disconnect":
            self.connection.shutdown(socket.SHUT_RDWR)
            self.connection.close()
            return

        body = json.dumps({"data": [{"id": "smoke-upstream-model"}]}).encode("utf-8")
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
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"

cat > "$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: model-health-smoke
    base_url: http://127.0.0.1:$provider_port/v1
    api_key: \${MODEL_HEALTH_SMOKE_API_KEY}
    models:
      - alias: smoke-model
        model: smoke-upstream-model
EOF

gateway_url="http://127.0.0.1:$gateway_port"
env -i PATH="$PATH" HOME="$tmp_dir" TMPDIR="$tmp_dir" \
  MODEL_HEALTH_SMOKE_API_KEY="$smoke_api_key" \
  "$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" \
  > "$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

ready=0
for _ in $(seq 1 120); do
  if curl --silent --fail --connect-timeout 1 --max-time 2 \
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

set_fixture_state success
success_status="$(post_model_health_check smoke-model "$tmp_dir/success.json")"
if [[ "$success_status" != "200" ]]; then
  echo "Model health check success case returned HTTP $success_status." >&2
  exit 1
fi
python3 - "$tmp_dir/success.json" healthy <<'PY'
import json
from pathlib import Path
import sys

payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
assert payload.get("status") == sys.argv[2], payload
assert isinstance(payload.get("message"), str) and payload["message"].strip(), payload
assert isinstance(payload.get("duration_ms"), int) and payload["duration_ms"] >= 0, payload
print(f'Model health check success: status={payload["status"]}, duration_ms={payload["duration_ms"]}')
PY

set_fixture_state disconnect
failure_status="$(post_model_health_check smoke-model "$tmp_dir/failure.json")"
if [[ "$failure_status" != "200" ]]; then
  echo "Model health check connection-failure case returned HTTP $failure_status." >&2
  exit 1
fi
python3 - "$tmp_dir/failure.json" unavailable <<'PY'
import json
from pathlib import Path
import sys

payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
assert payload.get("status") == sys.argv[2], payload
assert isinstance(payload.get("message"), str) and payload["message"].strip(), payload
assert isinstance(payload.get("duration_ms"), int) and payload["duration_ms"] >= 0, payload
print(f'Model health check connection failure: status={payload["status"]}, duration_ms={payload["duration_ms"]}')
PY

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
assert "未找到已配置模型" in payload.get("message", ""), payload
print("Unconfigured model: actionable Chinese status returned without contacting an upstream.")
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
    check_button = page.locator("#model-health-check-button")
    badge = page.locator("#model-health-check-result-badge")
    status = page.locator("#model-health-check-status")
    result_message = page.locator("#model-health-check-result-message")

    def run_check(model, expected_status, expected_badge, expected_http):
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
        assert response.status == expected_http, (response.status, response_body)
        if expected_http == 200:
            payload = json.loads(response_body)
            assert payload.get("status") == expected_status, payload
        page.wait_for_function(
            "expected => document.querySelector('#model-health-check-result-badge').textContent === expected",
            arg=expected_badge,
            timeout=30000,
        )
        page_texts.append(page.locator("body").inner_text())
        return response_body

    set_fixture_state("success")
    run_check("smoke-model", "healthy", "连通正常", 200)
    assert "检查完成" in status.inner_text(), status.inner_text()

    set_fixture_state("disconnect")
    run_check("smoke-model", "unavailable", "暂不可用", 200)
    assert "检查未通过" in status.inner_text(), status.inner_text()

    before_unconfigured = len(Path(requests_path).read_text(encoding="utf-8").splitlines())
    run_check("smoke-unconfigured", "unconfigured", "尚未配置", 200)
    assert "未找到已配置模型" in result_message.inner_text(), result_message.inner_text()
    after_unconfigured = len(Path(requests_path).read_text(encoding="utf-8").splitlines())
    assert before_unconfigured == after_unconfigured, (before_unconfigured, after_unconfigured)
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
assert len(check_requests) == 3, check_requests
assert [json.loads(request["post_data"]).get("model") for request in check_requests] == [
    "smoke-model", "smoke-model", "smoke-unconfigured"
], check_requests
print("Dashboard browser flow passed: healthy, unavailable, and unconfigured outcomes; no console/page/HTTP errors or credential leaks.")
PY

MODEL_HEALTH_SMOKE_API_KEY="$smoke_api_key" python3 - \
  "$tmp_dir/success.json" "$tmp_dir/failure.json" "$tmp_dir/unconfigured.json" \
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
assert len(requests) == 4, requests
assert all(request["method"] == "GET" and request["path"] == "/v1/models" for request in requests), requests
assert all(request["auth_matches"] for request in requests), requests
assert [request["mode"] for request in requests] == ["success", "disconnect", "success", "disconnect"], requests
assert requests[0]["advertised_models"] == ["smoke-upstream-model"], requests
assert requests[1]["advertised_models"] == [], requests
assert requests[2]["advertised_models"] == ["smoke-upstream-model"], requests
assert requests[3]["advertised_models"] == [], requests
print("Local fixture observed four authenticated GET /v1/models checks; both unconfigured checks made none.")
PY

echo "Model-health-check smoke passed using only the local fixture and no external credentials."
