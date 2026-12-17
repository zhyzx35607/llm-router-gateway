#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/endpoint-check-smoke.XXXXXX")"
provider_pid=""
gateway_pid=""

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
echo "Building endpoint-check smoke binary..."
go build -o "$tmp_dir/llm-router" ./cmd/llm-router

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
requests_lock = threading.Lock()


class Handler(http.server.BaseHTTPRequestHandler):
    def record_request(self, mode):
        with requests_lock, requests_path.open("a", encoding="utf-8") as requests_file:
            requests_file.write(json.dumps({"method": self.command, "path": self.path, "mode": mode}) + "\n")

    def do_GET(self):
        mode = state_path.read_text(encoding="utf-8").strip() if self.path == "/v1/models" else "200"
        self.record_request(mode)
        if self.path not in ("/v1/models", "/healthy/v1/models"):
            self.send_error(404)
            return
        if self.headers.get("Authorization") != "Bearer smoke-only-token":
            self.send_error(401)
            return
        if mode == "disconnect":
            self.connection.shutdown(socket.SHUT_RDWR)
            self.connection.close()
            return
        status = int(mode)
        body = json.dumps({"data": []} if status == 200 else {"error": "smoke outage"}).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        self.record_request("unexpected")
        self.send_error(405)

    def log_message(self, format, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
port_path.write_text(str(server.server_address[1]), encoding="utf-8")
server.serve_forever()
PY

printf '200\n' > "$tmp_dir/provider-status"
python3 "$tmp_dir/provider.py" "$tmp_dir/provider-status" "$tmp_dir/provider.port" "$tmp_dir/provider-requests.jsonl" > "$tmp_dir/provider.log" 2>&1 &
provider_pid=$!
for _ in $(seq 1 100); do
  if [[ -s "$tmp_dir/provider.port" ]]; then
    break
  fi
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    cat "$tmp_dir/provider.log" >&2
    echo "Local endpoint fixture failed to start" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ ! -s "$tmp_dir/provider.port" ]]; then
  cat "$tmp_dir/provider.log" >&2
  echo "Local endpoint fixture did not become ready" >&2
  exit 1
fi
provider_port="$(<"$tmp_dir/provider.port")"
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"

cat > "$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: endpoint-smoke
    base_url: http://127.0.0.1:$provider_port/v1
    api_key: smoke-only-token
    models:
      - alias: smoke-model
        model: smoke-model
  - name: endpoint-control
    base_url: http://127.0.0.1:$provider_port/healthy/v1
    api_key: smoke-only-token
    models:
      - alias: control-model
        model: control-model
EOF

set_provider_status() {
  printf '%s\n' "$1" > "$tmp_dir/provider-status.next"
  mv "$tmp_dir/provider-status.next" "$tmp_dir/provider-status"
}

check_cli_result() {
  local scope="$1"
  local fixture_state="$2"
  local expected_exit=0
  local exit_status
  local output_path="$tmp_dir/cli-$scope-$fixture_state.txt"
  local command=("$tmp_dir/llm-router" endpoint-check --config "$tmp_dir/config.yaml")
  if [[ "$scope" == "single" ]]; then
    command+=(--provider endpoint-smoke)
  fi
  if [[ "$fixture_state" != "200" ]]; then
    expected_exit=2
  fi
  if "${command[@]}" > "$output_path" 2>&1; then
    exit_status=0
  else
    exit_status=$?
  fi

  if [[ "$exit_status" -ne "$expected_exit" ]]; then
    cat "$output_path" >&2
    echo "CLI endpoint check returned $exit_status; expected $expected_exit ($scope/$fixture_state)" >&2
    exit 1
  fi

  python3 - "$output_path" "$scope" "$fixture_state" <<'PY'
from pathlib import Path
import re
import sys

output = Path(sys.argv[1]).read_text(encoding="utf-8")
expected = {"endpoint-smoke": "success" if sys.argv[3] == "200" else "unreachable"}
if sys.argv[2] == "all":
    expected["endpoint-control"] = "success"
results = re.findall(r"^目标：([^|]+) \| 状态：([^（]+)（([^）]+)） \| 耗时：(\d+) ms \| 提示：(.+)$", output, re.MULTILINE)
assert len(results) == len(expected), output
assert {name for name, *_ in results} == set(expected), output
for name, label, status, duration, message in results:
    assert status == expected[name], output
    assert label == {"success": "成功", "unreachable": "不可达"}[status], output
    assert int(duration) >= 0 and message, output
assert "smoke-only-token" not in output, "CLI output exposed the configured API key"
PY
  printf 'CLI endpoint-check [%s/%s], exit=%s:\n' "$scope" "$fixture_state" "$exit_status"
  cat "$output_path"
}

for scope in single all; do
  for fixture_state in 200 disconnect 200 503 200; do
    set_provider_status "$fixture_state"
    check_cli_result "$scope" "$fixture_state"
  done
done

"$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" > "$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!
dashboard_url="http://127.0.0.1:$gateway_port"
ready=0
for _ in $(seq 1 120); do
  if curl --silent --fail --max-time 2 "$dashboard_url/" >/dev/null; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    echo "Gateway failed to start" >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "Gateway did not become ready at $dashboard_url" >&2
  exit 1
fi

check_api_result() {
  local scope="$1"
  local fixture_state="$2"
  local response_path="$tmp_dir/api-$scope-$fixture_state.json"
  local request_body='{}'
  local response_status
  if [[ "$scope" == "single" ]]; then
    request_body='{"provider":"endpoint-smoke"}'
  fi
  response_status="$(curl --silent --show-error --fail --max-time 15 \
    -H 'Content-Type: application/json' \
    -d "$request_body" \
    -o "$response_path" -w '%{http_code}' \
    "$dashboard_url/dashboard/api/endpoint-check")"
  [[ "$response_status" == "200" ]]
  python3 - "$response_path" "$scope" "$fixture_state" <<'PY'
import json
from pathlib import Path
import sys

payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
scope, fixture_state = sys.argv[2:]
expected = {"endpoint-smoke": ("success", 200) if fixture_state == "200" else ("unreachable", 0 if fixture_state == "disconnect" else 503)}
if scope == "all":
    expected["endpoint-control"] = ("success", 200)
results = payload.get("results")
assert isinstance(results, list) and len(results) == len(expected), payload
assert {result.get("name") for result in results} == set(expected), payload
assert "smoke-only-token" not in json.dumps(payload), "API response exposed the configured API key"
for result in results:
    assert (result.get("status"), result.get("status_code")) == expected[result["name"]], result
    assert isinstance(result.get("duration_ms"), int) and result["duration_ms"] >= 0, result
    assert isinstance(result.get("message"), str) and result["message"], result
    print(f'Dashboard API [{scope}/{fixture_state}], HTTP 200: {json.dumps(result, ensure_ascii=False)}')
PY
}

for scope in single all; do
  for fixture_state in 200 disconnect 200 503 200; do
    set_provider_status "$fixture_state"
    check_api_result "$scope" "$fixture_state"
  done
done

cat > "$tmp_dir/browser_smoke.py" <<'PY'
import pathlib
import sys

from playwright.sync_api import sync_playwright

dashboard_url = sys.argv[1]
state_path = pathlib.Path(sys.argv[2])
console_errors = []
page_errors = []
gateway_http_errors = []

with sync_playwright() as playwright:
    browser = playwright.chromium.launch(headless=True)
    try:
        page = browser.new_page()
        page.on("console", lambda message: console_errors.append(message.text) if message.type == "error" else None)
        page.on("pageerror", lambda error: page_errors.append(str(error)))
        page.on("response", lambda response: gateway_http_errors.append(f"{response.status} {response.url}") if response.url.startswith(f"{dashboard_url}/") and response.status >= 500 else None)
        response = page.goto(f"{dashboard_url}/#endpoint-check", wait_until="domcontentloaded")
        assert response is not None and response.status == 200, "Dashboard did not load successfully"
        page.wait_for_function(
            "['endpoint-smoke', 'endpoint-control'].every((name) => Array.from(document.querySelector('#endpoint-check-provider').options).some((option) => option.value === name))",
            timeout=15000,
        )
        provider = page.locator("#endpoint-check-provider")
        button = page.locator("#endpoint-check-button")
        assert button.locator("span").first.inner_text() == "检查连通性"

        for scope in ("single", "all"):
            selected_provider = "endpoint-smoke" if scope == "single" else ""
            provider.select_option(selected_provider)
            for fixture_state in ("200", "disconnect", "200", "503", "200"):
                next_state = state_path.with_suffix(".next")
                next_state.write_text(f"{fixture_state}\n", encoding="utf-8")
                next_state.replace(state_path)
                expected = {"endpoint-smoke": ("success", 200) if fixture_state == "200" else ("unreachable", 0 if fixture_state == "disconnect" else 503)}
                if scope == "all":
                    expected["endpoint-control"] = ("success", 200)
                successes = sum(status == "success" for status, _ in expected.values())
                summary = f"检查完成：{len(expected)} 个目标，{successes} 个可访问。"
                with page.expect_response(lambda response: response.url == f"{dashboard_url}/dashboard/api/endpoint-check" and response.request.method == "POST") as check_response:
                    button.click()
                response = check_response.value
                assert response.status == 200, f"Endpoint API returned HTTP {response.status}"
                assert response.request.post_data_json == ({"provider": selected_provider} if selected_provider else {})
                results = response.json()["results"]
                assert len(results) == len(expected) and {result["name"] for result in results} == set(expected), results
                page.wait_for_function(
                    """(summary) => {
                      const button = document.querySelector('#endpoint-check-button');
                      return document.querySelector('#endpoint-check-status')?.textContent === summary &&
                        button?.disabled === false &&
                        button?.querySelector('span')?.textContent === '重新检查';
                    }""",
                    arg=summary,
                    timeout=10000,
                )
                cards = page.locator("#endpoint-check-results .endpoint-check-card")
                assert cards.count() == len(expected), "Unexpected result card count"
                for result in results:
                    assert (result["status"], result["status_code"]) == expected[result["name"]], result
                    assert isinstance(result["duration_ms"], int) and result["duration_ms"] >= 0, result
                    card = cards.filter(has=page.locator(".endpoint-check-name", has_text=result["name"]))
                    assert card.is_visible(), "Endpoint check result card is not visible"
                    assert card.locator(".endpoint-check-name").inner_text() == result["name"]
                    badge = card.locator(".endpoint-check-badge")
                    badge_label = "可访问" if result["status"] == "success" else "暂时不可达"
                    assert badge.inner_text() == badge_label
                    assert result["status"] in badge.get_attribute("class").split()
                    duration = f'{result["duration_ms"]} 毫秒'
                    http_status = f'HTTP {result["status_code"]}' if result["status_code"] else "未收到响应"
                    assert card.locator(".endpoint-check-details dd").nth(0).inner_text() == duration
                    assert card.locator(".endpoint-check-details dd").nth(1).inner_text() == http_status
                    assert result["message"] and card.locator(".endpoint-check-reason").inner_text() == result["message"]
                    print(f'Dashboard browser [{scope}/{fixture_state}]: {result["name"]} | {badge_label} | {duration} | {http_status} | {result["message"]}')
                assert "smoke-only-token" not in page.locator("#endpoint-check-results").inner_text()
                assert provider.input_value() == selected_provider, "Selected provider was not retained"
                print(f"Dashboard browser summary: {summary} | button=重新检查 | scope={scope}")

        page.wait_for_load_state("networkidle", timeout=15000)
        print(f"Browser errors: console.error={len(console_errors)}, pageerror={len(page_errors)}, gateway HTTP 5xx={len(gateway_http_errors)}")
        assert not console_errors, console_errors
        assert not page_errors, page_errors
        assert not gateway_http_errors, gateway_http_errors
        print("Dashboard browser interaction: single/all success → TCP disconnect → recheck success; upstream HTTP 503 → recheck success")
    finally:
        browser.close()
PY

python3 "$tmp_dir/browser_smoke.py" "$dashboard_url" "$tmp_dir/provider-status"

python3 - "$tmp_dir/provider-requests.jsonl" <<'PY'
import json
from pathlib import Path
import sys

requests = [json.loads(line) for line in Path(sys.argv[1]).read_text(encoding="utf-8").splitlines()]
assert requests and all(request["method"] == "GET" and request["path"] in ("/v1/models", "/healthy/v1/models") for request in requests), requests
disconnects = sum(request["mode"] == "disconnect" for request in requests)
assert disconnects >= 6, requests
print(f"Local fixture: {disconnects} real TCP disconnects observed; only GET /models probes, zero model inference requests.")
PY

echo "Endpoint-check smoke passed without external credentials or model inference."
