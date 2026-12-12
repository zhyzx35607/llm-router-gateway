#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

if [[ -z "${OPENAI_BASE_URL:-}" || -z "${OPENAI_API_KEY:-}" ]]; then
  echo "跳过真实请求重放冒烟：请设置 OPENAI_BASE_URL 和 OPENAI_API_KEY。"
  exit 0
fi

scratch="$(mktemp -d "${TMPDIR:-/tmp}/request-replay-smoke.XXXXXX")"
gateway_pid=
cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$scratch"
}
trap cleanup EXIT INT TERM
validation_dir="$scratch/validation"
mkdir -p "$scratch/tmp" "$scratch/xdg-cache" "$scratch/xdg-config" "$scratch/xdg-data" "$validation_dir"
mkdir -p "$scratch/go-mod-cache" "$scratch/go-cache"
export TMPDIR="$scratch/tmp"
export XDG_CACHE_HOME="$scratch/xdg-cache"
export XDG_CONFIG_HOME="$scratch/xdg-config"
export XDG_DATA_HOME="$scratch/xdg-data"
export GOMODCACHE="${GOMODCACHE:-$scratch/go-mod-cache}"
export GOCACHE="$scratch/go-cache"

port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"

OPENAI_BASE_URL="$OPENAI_BASE_URL" \
OPENAI_API_KEY="$OPENAI_API_KEY" \
REPLAY_SMOKE_UPSTREAM_MODEL="${REPLAY_SMOKE_UPSTREAM_MODEL:-}" \
python3 - "$scratch/config.yaml" "$port" <<'PY'
import json
import os
import sys
import urllib.error
import urllib.request

config_path, port = sys.argv[1:]
base_url = os.environ["OPENAI_BASE_URL"].rstrip("/")
api_key = os.environ["OPENAI_API_KEY"]
model = os.environ["REPLAY_SMOKE_UPSTREAM_MODEL"]
if not model:
    request = urllib.request.Request(
        base_url + "/models",
        headers={"Authorization": "Bearer " + api_key},
    )
    try:
        with urllib.request.urlopen(request, timeout=20) as response:
            models = json.loads(response.read()).get("data", [])
        available = [item.get("id") for item in models if isinstance(item.get("id"), str) and item["id"]]
    except (urllib.error.HTTPError, urllib.error.URLError, json.JSONDecodeError, TimeoutError):
        available = []
    preferred = ["gpt-4o-mini", "gpt-4.1-mini"]
    model = next((candidate for candidate in preferred if candidate in available), "")
    if not model and available:
        model = available[0]
if not model:
    raise SystemExit("无法从上游模型目录选择模型，请设置 REPLAY_SMOKE_UPSTREAM_MODEL。")

config = {
    "server": {"address": f"127.0.0.1:{port}"},
    "providers": [{
        "name": "replay-smoke-provider",
        "base_url": base_url,
        "api_key": "${OPENAI_API_KEY}",
        "models": [{
            "alias": alias,
            "model": model,
            "input_cost_per_1k_tokens": 0.15,
            "output_cost_per_1k_tokens": 0.6,
        } for alias in ("replay-smoke-model", "replay-smoke-alternate")],
    }],
}
with open(config_path, "w", encoding="utf-8") as stream:
    json.dump(config, stream)
PY

browser_path="${PLAYWRIGHT_BROWSERS_PATH:-$scratch/browsers}"
playwright_module=""
playwright_cli=""
if [[ -n "${REPLAY_SMOKE_PLAYWRIGHT:-}" ]]; then
  playwright_module="$REPLAY_SMOKE_PLAYWRIGHT"
elif node -e 'require.resolve("playwright")' >/dev/null 2>&1; then
  playwright_module="playwright"
elif python3 -c 'import playwright' >/dev/null 2>&1 && \
  [[ -f "$(python3 -c 'import pathlib, playwright; print(pathlib.Path(playwright.__file__).parent / "driver/package/index.js")')" ]]; then
  playwright_module="$(python3 -c 'import pathlib, playwright; print(pathlib.Path(playwright.__file__).parent / "driver/package")')"
else
  npm_cache="$scratch/npm-cache"
  mkdir -p "$npm_cache"
  NPM_CONFIG_CACHE="$npm_cache" npm_config_cache="$npm_cache" \
    npm install --prefix "$scratch/browser" --no-save --no-audit --no-fund playwright >/dev/null
  playwright_module="$scratch/browser/node_modules/playwright"
  playwright_cli="$scratch/browser/node_modules/.bin/playwright"
fi
if ! PLAYWRIGHT_BROWSERS_PATH="$browser_path" node - "$playwright_module" <<'JS'
const { chromium } = require(process.argv[2]);
const fs = require('node:fs');
process.exit(fs.existsSync(chromium.executablePath()) ? 0 : 1);
JS
then
  if [[ "$browser_path" == "${PLAYWRIGHT_BROWSERS_PATH:-}" ]]; then
    echo "预装 Playwright Chromium 与当前驱动不匹配，拒绝重复下载浏览器。" >&2
    exit 1
  fi
  if [[ -z "$playwright_cli" ]]; then
    npm_cache="$scratch/npm-cache"
    mkdir -p "$npm_cache"
    NPM_CONFIG_CACHE="$npm_cache" npm_config_cache="$npm_cache" \
      npm install --prefix "$scratch/browser" --no-save --no-audit --no-fund playwright >/dev/null
    playwright_module="$scratch/browser/node_modules/playwright"
    playwright_cli="$scratch/browser/node_modules/.bin/playwright"
  fi
  PLAYWRIGHT_BROWSERS_PATH="$browser_path" \
    "$playwright_cli" install --only-shell chromium >/dev/null
fi

go build -o "$scratch/llm-router" ./cmd/llm-router
OPENAI_API_KEY="$OPENAI_API_KEY" "$scratch/llm-router" --config "$scratch/config.yaml" >"$scratch/gateway.log" 2>&1 &
gateway_pid=$!
base_url="http://127.0.0.1:$port"
ready=0
for _ in $(seq 1 100); do
  if curl --fail --silent "$base_url/v1/models" >/dev/null 2>&1; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    break
  fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then
  echo "真实请求重放冒烟中的网关未能启动。" >&2
  cat "$scratch/gateway.log" >&2
  exit 1
fi

REPLAY_SMOKE_URL="$base_url" \
REPLAY_SMOKE_ARTIFACT_DIR="$validation_dir" \
PLAYWRIGHT_BROWSERS_PATH="$browser_path" \
REPLAY_SMOKE_PLAYWRIGHT="$playwright_module" \
node <<'JS'
const { chromium } = require(process.env.REPLAY_SMOKE_PLAYWRIGHT);
const fs = require('node:fs');
const path = require('node:path');

const baseURL = process.env.REPLAY_SMOKE_URL;
const timeout = 180000;

async function call(path, options) {
  const response = await fetch(`${baseURL}${path}`, options);
  if (!response.ok) {
    const body = await response.text();
    throw new Error(`${path} 返回 HTTP ${response.status}：${body}`);
  }
  return response.json();
}

(async () => {
  const browser = await chromium.launch({ headless: true });
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(timeout);
    const models = await call('/v1/models');
    if (!models.data?.some((item) => item.id === 'replay-smoke-model')) {
      throw new Error('网关未提供冒烟模型。');
    }

    const originalPrompt = '请只输出字符串 OLD_REPLAY_MARKER，不要添加其他内容。';
    const editedPrompt = '请只输出字符串 NEW_REPLAY_MARKER，不要添加其他内容。';
    const initial = await call('/v1/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        model: 'replay-smoke-model',
        messages: [{ role: 'user', content: originalPrompt }],
        temperature: 0.2,
        max_tokens: 20,
      }),
    });
    const initialAnswer = initial.choices?.[0]?.message?.content || '';
    if (!initialAnswer.includes('OLD_REPLAY_MARKER')) throw new Error('真实上游没有按原提示词返回回答。');

    const history = await call('/api/requests?range=all');
    const original = history.requests?.find((item) => item.content?.includes('OLD_REPLAY_MARKER'));
    if (!original?.id || original.status !== 'completed') throw new Error('实际请求未进入成功历史记录。');
    const originalDetail = await call(`/api/requests/${encodeURIComponent(original.id)}`);
    const originalMessages = originalDetail.replay_request?.messages || [];
    if (originalDetail.replay_request?.temperature !== 0.2 || originalMessages.at(-1)?.content !== originalPrompt) {
      throw new Error('详情 API 未恢复原请求提示词和温度。');
    }
    if (!original.usage?.total_tokens || !Number.isFinite(Number(original.latency_ms))) {
      throw new Error('原请求历史记录缺少令牌用量或耗时。');
    }
    if (original.provider !== 'replay-smoke-provider' || !original.upstream_model) {
      throw new Error('原请求未记录正式服务商和上游模型路由。');
    }

    await page.goto(`${baseURL}/`, { waitUntil: 'domcontentloaded' });
    const historySection = page.locator('.activity.panel[aria-label="最近请求"]');
    await historySection.scrollIntoViewIfNeeded();
    await historySection.locator(`button[aria-label="显示请求详情"]`).first().click();
    const detail = historySection.locator('.request-detail').first();
    await detail.getByRole('button', { name: '重新发送' }).click();
    await detail.locator('.request-replay-advanced summary').click();
    const temperature = page.locator(`#replay-temperature-${original.id}`);
    await temperature.waitFor({ state: 'visible' });
    if (await temperature.inputValue() !== '0.2') throw new Error('页面未恢复原请求参数。');
    const messages = page.locator(`#replay-messages-${original.id}`);
    const restoredMessages = JSON.parse(await messages.inputValue());
    if (restoredMessages.at(-1)?.content !== originalPrompt) throw new Error('页面未恢复原请求提示词。');
    const prompt = page.locator(`#replay-prompt-${original.id}`);
    if (await prompt.inputValue() !== originalPrompt) throw new Error('页面未恢复可直接编辑的提示词。');
    await prompt.fill(editedPrompt);
    await page.locator(`#replay-model-${original.id}`).fill('replay-smoke-alternate');
    const replayResponse = page.waitForResponse((response) => response.url() === `${baseURL}/v1/chat/completions` && response.request().method() === 'POST');
    await detail.getByRole('button', { name: '发送请求' }).click();
    const replayHTTP = await replayResponse;
    const replayID = replayHTTP.headers()['x-llm-router-request-id'];
    if (!replayHTTP.ok() || !replayID || replayHTTP.headers()['x-llm-router-model'] !== 'replay-smoke-alternate') {
      throw new Error('管理页重放未经过正式聊天路由或未返回精确请求编号。');
    }
    await detail.getByText('请求完成，新记录已写入请求历史。').waitFor();
    await detail.getByText('原请求', { exact: true }).waitFor();
    await detail.getByText('新请求', { exact: true }).waitFor();
    const comparison = detail.locator('.request-replay-comparison');
    const originalCard = comparison.locator('.request-replay-result').nth(0);
    const replayedCard = comparison.locator('.request-replay-result').nth(1);
    if (!(await originalCard.innerText()).includes('OLD_REPLAY_MARKER')) {
      throw new Error('对比区域未显示原请求回答。');
    }
    if (!(await replayedCard.innerText()).includes('NEW_REPLAY_MARKER')) {
      throw new Error('对比区域未显示修改提示词后的新回答。');
    }
    for (const card of [originalCard, replayedCard]) {
      const facts = await card.locator('.request-replay-facts').innerText();
      if (!facts.includes('耗时') || !facts.includes('令牌')) throw new Error('新旧请求对比缺少耗时或令牌统计。');
    }
    fs.mkdirSync(process.env.REPLAY_SMOKE_ARTIFACT_DIR, { recursive: true });
    const screenshot = path.join(process.env.REPLAY_SMOKE_ARTIFACT_DIR, 'request-replay-comparison.png');
    await comparison.screenshot({ path: screenshot });

    const updatedHistory = await call('/api/requests?range=all');
    const replayed = updatedHistory.requests?.find((item) => item.id === replayID);
    if (!replayed?.id || replayed.status !== 'completed') throw new Error('重放没有写入成功的新历史记录。');
    if (!replayed.content?.includes('NEW_REPLAY_MARKER') || replayed.model !== 'replay-smoke-alternate' || replayed.provider !== original.provider || replayed.upstream_model !== original.upstream_model) {
      throw new Error('重放没有使用修改后的模型和提示词，或正式路由信息不一致。');
    }
    const replayedDetail = await call(`/api/requests/${encodeURIComponent(replayed.id)}`);
    const replayedMessages = replayedDetail.replay_request?.messages || [];
    if (replayedMessages.at(-1)?.content !== editedPrompt) throw new Error('新记录未保存修改后的提示词。');
    if (!replayed.usage?.total_tokens || !Number.isFinite(Number(replayed.latency_ms))) {
      throw new Error('新请求历史记录缺少令牌用量或耗时。');
    }
    if (!replayedDetail.request?.content || replayedDetail.request.content !== replayed.content) {
      throw new Error('新记录缺少回答内容。');
    }
    const newRowButton = historySection.locator('button[aria-label="显示请求详情"]').first();
    await newRowButton.click();
    const newDetail = historySection.locator('.request-detail').first();
    await newDetail.getByRole('button', { name: '重新发送' }).click();
    if (await page.locator(`#replay-prompt-${replayed.id}`).inputValue() !== editedPrompt) {
      throw new Error('新历史记录无法再次打开并恢复修改后的提示词。');
    }
    console.log(`真实上游请求重放浏览器冒烟通过：管理页修改模型和提示词、正式路由、精确历史关联、两次回答及耗时和令牌统计。对比截图：${screenshot}`);
  } finally {
    await browser.close();
  }
})().catch((error) => {
  console.error(`真实请求重放浏览器冒烟失败：${error.message}`);
  process.exitCode = 1;
});
JS
