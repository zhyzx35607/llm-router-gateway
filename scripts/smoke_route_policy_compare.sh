#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-policy-compare-smoke.XXXXXX")"
tmp_dir="$(cd "$tmp_dir" && pwd)"
upstream_pid=""
gateway_pid=""

cleanup() {
  for process_id in "$gateway_pid" "$upstream_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$upstream_pid"; do
    if [[ -n "$process_id" ]]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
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

python3 "$tmp_dir/counting_upstream.py" "$tmp_dir/upstream.port" >"$tmp_dir/upstream.log" 2>&1 &
upstream_pid=$!
for _ in {1..100}; do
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
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"

cat > "$tmp_dir/profiles.json" <<'JSON'
{
  "profiles": [
    {"name": "fast", "model_priorities": ["rapid", "steady", "budget"]},
    {"name": "budget-first", "model_priorities": ["budget", "steady", "rapid"]},
    {"name": "request-model"},
    {
      "name": "blocked",
      "model_priorities": ["rapid", "steady", "budget"],
      "excluded_providers": ["rapid-provider", "steady-provider", "budget-provider"]
    }
  ]
}
JSON

cat > "$tmp_dir/requests.json" <<'JSON'
[
  {"model": "budget"},
  {"model": "unknown-model"}
]
JSON

cat > "$tmp_dir/config.yaml" <<EOF
server:
  address: "127.0.0.1:$gateway_port"
routing_profiles: profiles.json
providers:
  - name: rapid-provider
    base_url: http://127.0.0.1:$upstream_port/v1
    api_key: smoke-test-key
    models:
      - alias: rapid
        model: upstream-rapid
        fallback_models: [budget, steady]
  - name: steady-provider
    base_url: http://127.0.0.1:$upstream_port/v1
    api_key: smoke-test-key
    models:
      - alias: steady
        model: upstream-steady
  - name: budget-provider
    base_url: http://127.0.0.1:$upstream_port/v1
    api_key: smoke-test-key
    models:
      - alias: budget
        model: upstream-budget
        fallback_models: [steady, rapid]
EOF

dashboard_url="http://127.0.0.1:$gateway_port"
"$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!
ready=0
for _ in {1..100}; do
  if curl --silent --fail "$dashboard_url/dashboard/api/route-preview" >"$tmp_dir/catalog.json"; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ "$ready" != 1 ]]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "gateway did not become ready at $dashboard_url" >&2
  exit 1
fi

curl --silent --show-error --fail "$dashboard_url/dashboard" > "$tmp_dir/dashboard.html"
python3 - "$tmp_dir/dashboard.html" <<'PY'
from pathlib import Path
import sys

page = Path(sys.argv[1]).read_text(encoding="utf-8")
assert "<title>模型网关</title>" in page, "dashboard page did not contain the expected title"
assert 'id="route-preview"' in page, "dashboard page did not contain the route preview"
PY

"$tmp_dir/llm-router" route-preview \
  --config "$tmp_dir/config.yaml" \
  --input-file "$tmp_dir/requests.json" \
  --compare-profiles > "$tmp_dir/cli-comparison.txt"

python3 - "$dashboard_url" "$tmp_dir/requests.json" "$tmp_dir/api-comparisons.json" <<'PY'
import json
import sys
from urllib.request import Request, urlopen

dashboard_url, request_path, output_path = sys.argv[1:]
requests = json.loads(open(request_path, encoding="utf-8").read())
payload = json.dumps({
    "models": [route_request["model"] for route_request in requests],
    "compare_profiles": True,
}).encode()
request = Request(
    dashboard_url + "/dashboard/api/route-preview",
    data=payload,
    headers={"Content-Type": "application/json"},
    method="POST",
)
with urlopen(request) as response:
    assert response.status == 200, f"comparison API returned HTTP {response.status}"
    results = json.load(response)

with open(output_path, "w", encoding="utf-8") as stream:
    json.dump(results, stream, ensure_ascii=False)
PY

python3 - "$dashboard_url" "$tmp_dir/requests.json" <<'PY'
import json
import sys
from playwright.sync_api import sync_playwright

dashboard_url, requests_path = sys.argv[1:]
with open(requests_path, encoding="utf-8") as stream:
    requests = json.load(stream)
console_errors = []
page_errors = []
server_errors = []
comparison_posts = []

with sync_playwright() as playwright:
    browser = playwright.chromium.launch(headless=True)
    page = browser.new_page()
    page.on("console", lambda message: console_errors.append(message.text) if message.type == "error" else None)
    page.on("pageerror", lambda error: page_errors.append(str(error)))
    page.on("response", lambda response: server_errors.append(f"{response.status} {response.url}") if response.status >= 500 else None)
    page.on("request", lambda request: comparison_posts.append(json.loads(request.post_data or "{}"))
            if request.method == "POST" and request.url.split("?", 1)[0].endswith("/dashboard/api/route-preview") else None)

    try:
        page.goto(f"{dashboard_url}/dashboard#route-preview", wait_until="domcontentloaded")
        page.locator("#route-preview-compare-profiles").check()
        page.locator("#route-preview-models-set").fill("\n".join(request["model"] for request in requests))
        page.locator("#preview-route-button").click()
        page.locator("#route-preview-comparisons-result .route-preview-comparison").first.wait_for(timeout=15000)

        assert len(comparison_posts) == 1, f"dashboard should submit one comparison request, got {comparison_posts}"
        assert comparison_posts[0] == {
            "models": [request["model"] for request in requests],
            "compare_profiles": True,
        }, comparison_posts

        groups = page.locator(".route-preview-comparison-group").evaluate_all("""elements => elements.map(group => ({
          model: group.querySelector('.route-preview-comparison-model')?.textContent.trim(),
          comparisons: [...group.querySelectorAll('.route-preview-comparison')].map(card => ({
            profile: card.querySelector('.route-preview-comparison-profile')?.textContent.trim(),
            status: card.querySelector('.route-preview-comparison-status')?.textContent.trim(),
            route: card.querySelector('.route-preview-comparison-route')?.textContent.trim() || '',
            fallback: [...card.querySelectorAll('.route-preview-comparison-fallback > li')].map(item => item.firstChild.textContent.trim()),
            reason: card.querySelector('.route-preview-comparison-reason')?.textContent.trim() || '',
          })),
        }))""")

        expected_profiles = ["fast", "budget-first", "request-model", "blocked"]
        assert [group["model"] for group in groups] == [request["model"] for request in requests], groups
        assert sum(len(group["comparisons"]) for group in groups) == len(requests) * len(expected_profiles), groups
        for group in groups:
            comparisons = group["comparisons"]
            model = group["model"]
            assert [comparison["profile"] for comparison in comparisons] == expected_profiles, comparisons
            for comparison in comparisons:
                should_match = comparison["profile"] in {"fast", "budget-first"} or (
                    model == "budget" and comparison["profile"] == "request-model"
                )
                assert comparison["status"] == ("已匹配" if should_match else "未匹配"), comparison
                if should_match:
                    assert comparison["route"], comparison
                    assert comparison["fallback"], comparison
                else:
                    assert comparison["reason"], comparison

            if model == "budget":
                by_profile = {comparison["profile"]: comparison for comparison in comparisons}
                assert by_profile["fast"]["route"] == "rapid-provider / rapid", by_profile
                assert by_profile["fast"]["fallback"] == ["budget-provider / budget", "steady-provider / steady"], by_profile
                assert by_profile["budget-first"]["route"] == "budget-provider / budget", by_profile
                assert by_profile["budget-first"]["fallback"] == ["steady-provider / steady", "rapid-provider / rapid"], by_profile
                assert by_profile["request-model"]["route"] == "budget-provider / budget", by_profile
                assert by_profile["blocked"]["status"] == "未匹配", by_profile

        assert not console_errors, f"browser console errors: {console_errors}"
        assert not page_errors, f"browser page errors: {page_errors}"
        assert not server_errors, f"browser HTTP 5xx responses: {server_errors}"
        print("dashboard compare UI rendered selected routes, fallback order, and unmatched reasons.")
    finally:
        browser.close()
PY

python3 - "$tmp_dir/api-comparisons.json" "$tmp_dir/cli-comparison.txt" "$tmp_dir/requests.json" <<'PY'
import json
from pathlib import Path
import sys

api_path, cli_path, requests_path = sys.argv[1:]
api_result = json.loads(Path(api_path).read_text(encoding="utf-8"))
cli_output = Path(cli_path).read_text(encoding="utf-8")
requests = json.loads(Path(requests_path).read_text(encoding="utf-8"))
expected_profiles = ["fast", "budget-first", "request-model", "blocked"]
hop = lambda provider, model: {
    "provider": provider,
    "model": model,
    "upstream_model": f"upstream-{model}",
}

api_results = api_result["model_comparisons"]
assert len(api_results) == len(requests), (len(api_results), len(requests))
assert "策略对比：共 2 条请求，对比 4 个路由策略" in cli_output, cli_output

for request_index, (route_request, model_result) in enumerate(zip(requests, api_results), start=1):
    model = route_request["model"]
    assert model_result["requested_model"] == model, model_result
    comparisons = model_result["comparisons"]
    assert [result["profile"] for result in comparisons] == expected_profiles, comparisons
    assert f'[{request_index}] 模型 "{model}"：' in cli_output, cli_output

    for result in comparisons:
        profile = result["profile"]
        if profile == "fast":
            expected = (True, hop("rapid-provider", "rapid"), [hop("budget-provider", "budget"), hop("steady-provider", "steady")])
        elif profile == "budget-first":
            expected = (True, hop("budget-provider", "budget"), [hop("steady-provider", "steady"), hop("rapid-provider", "rapid")])
        elif profile == "request-model" and model == "budget":
            expected = (True, hop("budget-provider", "budget"), [hop("steady-provider", "steady"), hop("rapid-provider", "rapid")])
        else:
            expected = (False, None, [])

        matched, selected, fallbacks = expected
        assert result["matched"] is matched, result
        assert result.get("selected") == selected if matched else "selected" not in result, result
        assert result["fallback"] == fallbacks, result
        if not matched:
            expected_reason = "no_available_route" if profile in {"blocked", "request-model"} else "unknown_model"
            assert result["unmatched_reason"]["code"] == expected_reason, result

        if matched:
            fallback_text = " -> ".join(
                f'{item["provider"]}/{item["model"]}（上游模型 {item["upstream_model"]}）'
                for item in fallbacks
            ) or "无"
            cli_line = (
                f'策略 "{profile}"：选中 {selected["provider"]}/{selected["model"]}'
                f'（上游模型 {selected["upstream_model"]}）；备用顺序：{fallback_text}'
            )
            assert cli_line in cli_output, cli_output
        else:
            expected_reason = "no_available_route" if profile in {"blocked", "request-model"} else "unknown_model"
            assert f'策略 "{profile}"：未匹配（[{expected_reason}]' in cli_output, cli_output

print("CLI and dashboard API comparisons agree for all fixture requests and profiles.")
PY

upstream_requests="$(curl --silent --show-error --fail "http://127.0.0.1:$upstream_port/count")"
if [[ "$upstream_requests" != "0" ]]; then
  echo "route comparisons unexpectedly called the upstream ($upstream_requests requests)" >&2
  exit 1
fi

printf 'upstream_requests=%s\n' "$upstream_requests"
echo "route policy comparison smoke passed with zero upstream requests."
