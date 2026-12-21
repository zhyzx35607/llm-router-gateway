#!/usr/bin/env bash
set -euo pipefail

script_path="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
requested_artifact_dir="${MODEL_FAVORITES_ARTIFACT_DIR:-}"
if [[ -n "$requested_artifact_dir" && "${MODEL_FAVORITES_CAPTURED:-}" != 1 ]]; then
  mkdir -p "$requested_artifact_dir"
  requested_artifact_dir="$(cd "$requested_artifact_dir" && pwd)"
  run_artifact_dir="$(mktemp -d "$requested_artifact_dir/run.XXXXXX")"
  set +e
  printf '本次验收产物目录：%s\n' "$run_artifact_dir" | tee "$run_artifact_dir/smoke.log"
  MODEL_FAVORITES_CAPTURED=1 MODEL_FAVORITES_ARTIFACT_DIR="$run_artifact_dir" \
    bash "$script_path" "$@" 2>&1 | tee -a "$run_artifact_dir/smoke.log"
  pipeline_status=("${PIPESTATUS[@]}")
  status="${pipeline_status[0]}"
  if [[ "${pipeline_status[1]}" -ne 0 && "$status" -eq 0 ]]; then
    status="${pipeline_status[1]}"
  fi
  printf '%s\n' "$status" >"$run_artifact_dir/exit-code.txt"
  exit "$status"
fi

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -n "$requested_artifact_dir" ]]; then
  artifact_dir="$requested_artifact_dir"
  runtime_dir="$(mktemp -d "${TMPDIR:-/tmp}/model-favorites.XXXXXX")"
else
  runtime_dir="$(mktemp -d "${TMPDIR:-/tmp}/model-favorites.XXXXXX")"
  artifact_dir="$runtime_dir"
fi
provider_pid=
gateway_pid=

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
  rm -rf "$runtime_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cd "$workspace_root"
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
provider_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
gateway_url="http://127.0.0.1:$gateway_port"

go build -o "$runtime_dir/llm-router" ./cmd/llm-router
python3 scripts/demo_provider.py --name local-test --port "$provider_port" --latency-ms 15 --echo-prompt >"$artifact_dir/provider.log" 2>&1 &
provider_pid=$!

python3 - "$runtime_dir/gateway.yaml" "$gateway_port" "$provider_port" <<'PY'
import pathlib
import sys

config_path = pathlib.Path(sys.argv[1])
gateway_port, provider_port = sys.argv[2:]
config_path.write_text(
    f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: local-test
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: ""
    models:
      - alias: sample
        model: sample-provider-model
''',
    encoding="utf-8",
)
PY

cp "$runtime_dir/gateway.yaml" "$artifact_dir/gateway.config.yaml"
"$runtime_dir/llm-router" --config "$runtime_dir/gateway.yaml" >"$artifact_dir/gateway.log" 2>&1 &
gateway_pid=$!

ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail "$gateway_url/" >/dev/null && curl --silent --fail "$gateway_url/v1/models" >/dev/null; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$artifact_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.05
done
if [[ "$ready" != 1 ]]; then
  cat "$artifact_dir/gateway.log" >&2
  echo "Gateway dashboard did not become ready at $gateway_url" >&2
  exit 1
fi

curl --silent --show-error --fail "$gateway_url/" >"$artifact_dir/dashboard.html"
curl --silent --show-error --fail "$gateway_url/dashboard.js" >"$artifact_dir/dashboard.js"
python3 - "$artifact_dir/dashboard.html" "$artifact_dir/dashboard.js" <<'PY'
import pathlib
import sys

html = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
script = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8")
for field in (
    "model-favorites-list", "model-favorite-question-form", "favorite-model-select",
    "favorite-prompt", "favorite-send-button", "model-favorites-status",
    "model-favorites-result", "model-favorites-result-model", "model-favorites-result-time",
    "model-favorites-answer",
):
    assert f'id="{field}"' in html, f"favorites UI is missing {field}"
assert "favoriteQuestionForm.addEventListener('submit', sendFavoriteQuestion)" in script, "favorites form is not wired to its submit handler"
assert "modelListFavoritesFilter.addEventListener('click', () => {" in script, "favorites model-list filter is not wired"
PY

node - "$artifact_dir/dashboard.js" "$gateway_url" "$artifact_dir/ui-result.json" <<'JS'
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const [dashboardPath, gatewayURL, resultPath] = process.argv.slice(2);
const dashboard = fs.readFileSync(dashboardPath, 'utf8');
const prompt = '请回答：常用模型收藏冒烟测试成功。';
const calls = [];
const status = { textContent: '', isError: false };
const result = {
  hidden: true,
  model: { textContent: '' },
  time: { textContent: '' },
  error: { hidden: true, textContent: '' },
  answer: { textContent: '' },
};
const favoriteModelSelect = { value: '' };
const favoritePrompt = { value: prompt };
const favoriteModels = [];
let favoriteRequestBusy = false;
let favoriteMutationBusy = false;

async function dashboardFetch(path, options) {
  const url = new URL(path, gatewayURL);
  calls.push({ path: url.pathname, method: options?.method || 'GET', body: options?.body || '' });
  return fetch(url, options);
}

const toggleStart = dashboard.indexOf('async function toggleModelFavorite(modelID)');
const toggleEnd = dashboard.indexOf('\nasync function sendFavoriteQuestion', toggleStart);
const sendStart = toggleEnd + 1;
const sendEnd = dashboard.indexOf('\nfunction renderModels(', sendStart);
if (toggleStart === -1 || toggleEnd === -1 || sendEnd === -1) throw new Error('Could not find dashboard favorite handlers');

const context = {
  favoriteModels,
  favoriteMutationBusy,
  favoriteRequestBusy,
  favoriteModelOptions: [],
  favoriteModelSelect,
  favoritePrompt,
  favoritesResult: result,
  favoritesResultModel: result.model,
  favoritesResultTime: result.time,
  favoritesError: result.error,
  favoritesAnswer: result.answer,
  performance,
  fetch: dashboardFetch,
  renderModelList() {},
  renderModelFavorites() {},
  setFavoritesStatus(message, isError = false) {
    status.textContent = message;
    status.isError = isError;
  },
};
vm.runInNewContext(
  `${dashboard.slice(toggleStart, toggleEnd)}\n${dashboard.slice(sendStart, sendEnd)}\nthis.toggleModelFavorite = toggleModelFavorite; this.sendFavoriteQuestion = sendFavoriteQuestion;`,
  context,
);

async function main() {
  const modelResponse = await fetch(new URL('/dashboard/api/model-compare/models', gatewayURL));
  assert.equal(modelResponse.ok, true, 'gateway model list is unavailable');
  const models = (await modelResponse.json()).models;
  const model = models.find((item) => item.id === 'local-test/sample');
  assert.ok(model, 'configured local-test/sample model is unavailable');
  context.favoriteModelOptions = models;

  const emptyResponse = await fetch(new URL('/dashboard/api/model-favorites', gatewayURL));
  assert.equal(emptyResponse.ok, true, 'could not read initial favorites');
  assert.deepEqual((await emptyResponse.json()).models, [], 'temporary gateway favorites should start empty');
  await context.toggleModelFavorite(model.id);
  const favoritesResponse = await fetch(new URL('/dashboard/api/model-favorites', gatewayURL));
  assert.equal(favoritesResponse.ok, true, 'could not reload saved favorites');
  const favorites = await favoritesResponse.json();
  assert.deepEqual(favorites.models, [model.id], 'the dashboard favorite handler did not persist the model');
  assert.ok(favorites.models.includes(model.id), 'favorite model is not selectable');
  favoriteModelSelect.value = model.id;

  await context.sendFavoriteQuestion({ preventDefault() {} });
  assert.deepEqual(calls.map((call) => call.path), [
    '/dashboard/api/model-favorites',
    '/dashboard/api/model-compare/run',
  ]);
  assert.deepEqual(calls.map((call) => call.method), ['PUT', 'POST']);
  const request = JSON.parse(calls[1].body);
  assert.deepEqual(request, { model_id: model.id, prompt });
  const questionStatus = status.textContent;
  const questionStatusIsError = status.isError;
  await context.toggleModelFavorite(model.id);
  const cancelStatus = status.textContent;
  const cancelStatusIsError = status.isError;
  const unfavoritedResponse = await fetch(new URL('/dashboard/api/model-favorites', gatewayURL));
  assert.equal(unfavoritedResponse.ok, true, 'could not reload favorites after removing the model');
  assert.deepEqual((await unfavoritedResponse.json()).models, [], 'the dashboard favorite handler did not remove the model');
  assert.deepEqual(calls.map((call) => call.path), [
    '/dashboard/api/model-favorites',
    '/dashboard/api/model-compare/run',
    '/dashboard/api/model-favorites',
  ]);
  assert.deepEqual(calls.map((call) => call.method), ['PUT', 'POST', 'PUT']);
  assert.deepEqual(JSON.parse(calls[2].body), { models: [] });
  fs.writeFileSync(resultPath, JSON.stringify({
    calls,
    request,
    selectedModel: model,
    status: questionStatus,
    statusIsError: questionStatusIsError,
    cancelStatus,
    cancelStatusIsError,
    result: {
      model: result.model.textContent,
      time: result.time.textContent,
      answer: result.answer.textContent,
      error: result.error.textContent,
      errorHidden: result.error.hidden,
    },
  }));
}

main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
JS

curl --silent --show-error --fail "$gateway_url/api/requests?range=all" >"$artifact_dir/requests.json"
python3 - "$artifact_dir/ui-result.json" "$artifact_dir/requests.json" <<'PY'
import json
import pathlib
import sys

ui = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
assert ui["request"] == {"model_id": "local-test/sample", "prompt": "请回答：常用模型收藏冒烟测试成功。"}, ui
assert ui["status"] == "试问已完成。" and not ui["statusIsError"], ui
assert ui["cancelStatus"] == "已从常用模型中移除。" and not ui["cancelStatusIsError"], ui
assert ui["result"]["answer"].startswith("local-test echo:"), ui
assert "常用模型收藏冒烟测试成功" in ui["result"]["answer"], ui
assert not ui["result"]["error"] and ui["result"]["errorHidden"], ui
assert "local-test" in ui["result"]["model"] and "sample-provider-model" in ui["result"]["model"], ui
assert int(ui["result"]["time"].split()[0]) > 0, ui

requests = json.loads(pathlib.Path(sys.argv[2]).read_text(encoding="utf-8"))["requests"]
assert len(requests) == 1, requests
record = requests[0]
assert record["requested_model"] == "local-test/sample", record
assert record["model"] == "sample" and record["provider"] == "local-test", record
assert record["upstream_model"] == "sample-provider-model", record
assert record["status"] == "completed" and record["status_code"] == 200 and record["latency_ms"] > 0, record
PY

if [[ "${MODEL_FAVORITES_BROWSER:-0}" == 1 ]]; then
  python3 -B - "$gateway_url" "$artifact_dir" <<'PY'
import json
import os
from pathlib import Path
import sys
import traceback

from playwright.sync_api import expect, sync_playwright


gateway_url, output_dir = sys.argv[1:]
output = Path(output_dir)
model_id = "local-test/sample"
prompt = "请回答：真实浏览器常用模型收藏冒烟测试成功。"
answer = f"local-test echo:\n{prompt}"
events = []
browser_errors = []
http_errors = []
page = None
browser = None
playwright = None


def event(kind, **details):
    events.append({"kind": kind, **details})


def response_matches(path, method):
    return lambda response: response.url.endswith(path) and response.request.method == method


def capture_console(message):
    event("console", type=message.type, text=message.text)
    if message.type == "error":
        browser_errors.append({"type": "console.error", "text": message.text})


def capture_page_error(error):
    browser_errors.append({"type": "pageerror", "message": str(error)})
    event("pageerror", message=str(error))


def capture_response(response):
    event("response", method=response.request.method, url=response.url, status=response.status)
    if response.status >= 500:
        http_errors.append({"method": response.request.method, "url": response.url, "status": response.status})


try:
    playwright = sync_playwright().start()
    launch_options = {"headless": True}
    executable = os.environ.get("PLAYWRIGHT_CHROMIUM_EXECUTABLE")
    if executable:
        launch_options["executable_path"] = executable
    browser = playwright.chromium.launch(**launch_options)
    context = browser.new_context(viewport={"width": 1440, "height": 1100}, locale="zh-CN")
    page = context.new_page()
    page.set_default_timeout(15000)
    page.on("console", capture_console)
    page.on("pageerror", capture_page_error)
    page.on("response", capture_response)

    event("step", name="open-dashboard")
    page.goto(gateway_url + "/", wait_until="networkidle")
    expect(page.locator("#model-favorites-count")).to_have_text("0")
    expect(page.locator("#model-favorites-list .favorite-model-row")).to_have_count(0)
    star = page.get_by_role("button", name="收藏 local-test · sample", exact=True)
    expect(star).to_be_enabled()

    event("step", name="save-favorite")
    with page.expect_response(response_matches("/dashboard/api/model-favorites", "PUT")) as saved:
        star.click()
    saved_payload = saved.value.json()
    assert saved.value.status == 200 and saved.value.request.post_data_json == {"models": [model_id]} and saved_payload["models"] == [model_id], saved_payload
    expect(page.locator("#model-favorites-count")).to_have_text("1")
    expect(page.locator("#model-favorites-status")).to_have_text("已加入常用模型。")
    expect(page.locator("#favorite-model-select")).to_be_enabled()
    expect(page.locator(f'#favorite-model-select option[value="{model_id}"]')).to_have_count(1)
    page.locator(".favorites-panel").screenshot(path=str(output / "favorites-saved.png"))

    event("step", name="reload-saved-favorite")
    with page.expect_response(response_matches("/dashboard/api/model-favorites", "GET")) as reloaded:
        page.reload(wait_until="networkidle")
    reloaded_payload = reloaded.value.json()
    assert reloaded_payload["models"] == [model_id], reloaded_payload
    expect(page.locator("#model-favorites-count")).to_have_text("1")
    expect(page.locator("#model-favorites-list .favorite-model-row")).to_have_count(1)
    expect(page.locator("#favorite-model-select")).to_have_value(model_id)
    page.locator(".favorites-panel").screenshot(path=str(output / "favorites-reloaded.png"))

    event("step", name="select-favorite-and-send-question")
    page.locator("#favorite-model-select").select_option(model_id)
    page.locator("#favorite-prompt").fill(prompt)
    expect(page.locator("#favorite-model-select")).to_have_value(model_id)
    expect(page.locator("#favorite-prompt")).to_have_value(prompt)
    page.locator(".favorites-panel").screenshot(path=str(output / "favorites-selected.png"))
    with page.expect_response(response_matches("/dashboard/api/model-compare/run", "POST")) as sent:
        page.locator("#favorite-send-button").click()
    result = sent.value.json()
    assert sent.value.status == 200 and sent.value.request.post_data_json == {"model_id": model_id, "prompt": prompt}, result
    assert result.get("response") == answer and result.get("model_id") == model_id and result.get("provider") == "local-test" and result.get("upstream_model") == "sample-provider-model" and result.get("status_code") == 200 and result.get("latency_ms", 0) > 0 and not result.get("error"), result
    expect(page.locator("#model-favorites-answer")).to_have_text(answer)
    expect(page.locator("#model-favorites-result-model")).to_have_text("local-test · sample · sample-provider-model")
    expect(page.locator("#model-favorites-status")).to_have_text("试问已完成。")
    page.locator(".favorites-panel").screenshot(path=str(output / "favorites-answer.png"))

    event("step", name="remove-favorite")
    with page.expect_response(response_matches("/dashboard/api/model-favorites", "PUT")) as removed:
        page.get_by_role("button", name="取消收藏 local-test/sample", exact=True).click()
    removed_payload = removed.value.json()
    assert removed.value.status == 200 and removed.value.request.post_data_json == {"models": []} and removed_payload["models"] == [], removed_payload
    expect(page.locator("#model-favorites-count")).to_have_text("0")
    expect(page.locator("#model-favorites-status")).to_have_text("已从常用模型中移除。")
    page.locator(".favorites-panel").screenshot(path=str(output / "favorites-removed.png"))

    event("step", name="reload-and-confirm-removal")
    with page.expect_response(response_matches("/dashboard/api/model-favorites", "GET")) as removed_reload:
        page.reload(wait_until="networkidle")
    removed_reload_payload = removed_reload.value.json()
    assert removed_reload_payload["models"] == [], removed_reload_payload
    expect(page.locator("#model-favorites-count")).to_have_text("0")

    request_history = page.request.get(gateway_url + "/api/requests?range=all").json()["requests"]
    assert len(request_history) == 2, request_history
    browser_record = request_history[-1]
    assert browser_record["requested_model"] == model_id and browser_record["model"] == "sample" and browser_record["provider"] == "local-test" and browser_record["upstream_model"] == "sample-provider-model" and browser_record["status"] == "completed" and browser_record["status_code"] == 200 and browser_record["latency_ms"] > 0, browser_record
    assert not browser_errors, browser_errors
    assert not http_errors, http_errors
    event("passed", favorites_after_reload=reloaded_payload, favorites_after_removal=removed_reload_payload, request=browser_record)
except BaseException as error:
    event("failed", type=type(error).__name__, message=str(error), traceback=traceback.format_exc())
    (output / "browser-failure.log").write_text(traceback.format_exc(), encoding="utf-8")
    if page is not None and not page.is_closed():
        try:
            page.locator(".favorites-panel").screenshot(path=str(output / "favorites-failure.png"))
        except Exception:
            pass
    raise
finally:
    if browser is not None:
        browser.close()
    if playwright is not None:
        playwright.stop()
    output.joinpath("browser-events.json").write_text(json.dumps(events, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
PY
fi

echo "常用模型冒烟测试通过：仪表盘收藏、刷新读取、收藏试问和取消收藏均验证成功。"
