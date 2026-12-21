#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "$workspace_root/.playground-smoke.XXXXXX")"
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
  rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

cd "$workspace_root"
gateway_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
provider_port="$(python3 -c 'import socket; sock = socket.socket(); sock.bind(("127.0.0.1", 0)); print(sock.getsockname()[1]); sock.close()')"
gateway_url="http://127.0.0.1:$gateway_port"

go build -o "$tmp_dir/llm-router" ./cmd/llm-router
python3 scripts/demo_provider.py --name local-test --port "$provider_port" --latency-ms 15 --echo-prompt >"$tmp_dir/provider.log" 2>&1 &
provider_pid=$!

python3 - "$tmp_dir/gateway.yaml" "$gateway_port" "$provider_port" <<'PY'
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

"$tmp_dir/llm-router" --config "$tmp_dir/gateway.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail "$gateway_url/" >/dev/null && curl --silent --fail "$gateway_url/v1/models" >/dev/null; then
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
  echo "Gateway dashboard did not become ready at $gateway_url" >&2
  exit 1
fi

curl --silent --show-error --fail "$gateway_url/" >"$tmp_dir/dashboard.html"
curl --silent --show-error --fail "$gateway_url/dashboard.js" >"$tmp_dir/dashboard.js"
python3 - "$tmp_dir/dashboard.html" "$tmp_dir/dashboard.js" <<'PY'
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

node - "$tmp_dir/dashboard.js" "$gateway_url" "$tmp_dir/ui-result.json" <<'JS'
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

curl --silent --show-error --fail "$gateway_url/api/requests?range=all" >"$tmp_dir/requests.json"
python3 - "$tmp_dir/ui-result.json" "$tmp_dir/requests.json" <<'PY'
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

echo "常用模型冒烟测试通过：仪表盘收藏、刷新读取、收藏试问和取消收藏均验证成功。"
