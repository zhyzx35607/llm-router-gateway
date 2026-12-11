#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

if [[ -z "${OPENAI_BASE_URL:-}" || -z "${OPENAI_API_KEY:-}" ]]; then
  echo "跳过真实请求重放冒烟：请设置 OPENAI_BASE_URL 和 OPENAI_API_KEY。"
  exit 0
fi

scratch="$(mktemp -d "$workspace_root/.request-replay-smoke.XXXXXX")"
gateway_pid=
cleanup() {
  if [[ -n "$gateway_pid" ]]; then
    kill "$gateway_pid" 2>/dev/null || true
    wait "$gateway_pid" 2>/dev/null || true
  fi
  rm -rf "$scratch"
}
trap cleanup EXIT INT TERM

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
            "alias": "replay-smoke-model",
            "model": model,
            "input_cost_per_1k_tokens": 0.15,
            "output_cost_per_1k_tokens": 0.6,
        }],
    }],
}
with open(config_path, "w", encoding="utf-8") as stream:
    json.dump(config, stream)
PY

mkdir -p "$scratch/npm-cache"
npm_config_cache="$scratch/npm-cache" npm install --prefix "$scratch/browser" --no-save --no-audit --no-fund playwright >/dev/null
browser_path="${PLAYWRIGHT_BROWSERS_PATH:-$scratch/browsers}"
if [[ -z "${PLAYWRIGHT_BROWSERS_PATH:-}" ]]; then
  PLAYWRIGHT_BROWSERS_PATH="$browser_path" npm_config_cache="$scratch/npm-cache" \
    "$scratch/browser/node_modules/.bin/playwright" install chromium >/dev/null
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
PLAYWRIGHT_BROWSERS_PATH="$browser_path" \
REPLAY_SMOKE_PLAYWRIGHT="$scratch/browser/node_modules/playwright" \
node <<'JS'
const { chromium } = require(process.env.REPLAY_SMOKE_PLAYWRIGHT);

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

    await page.goto(`${baseURL}/`, { waitUntil: 'domcontentloaded' });
    const historySection = page.locator('.activity.panel[aria-label="最近请求"]');
    await historySection.scrollIntoViewIfNeeded();
    await historySection.locator(`button[aria-label="显示请求详情"]`).first().click();
    const detail = historySection.locator('.request-detail').first();
    await detail.getByRole('button', { name: '重新发送' }).click();
    const temperature = page.locator(`#replay-temperature-${original.id}`);
    await temperature.waitFor({ state: 'visible' });
    if (await temperature.inputValue() !== '0.2') throw new Error('页面未恢复原请求参数。');
    const messages = page.locator(`#replay-messages-${original.id}`);
    const restoredMessages = JSON.parse(await messages.inputValue());
    if (restoredMessages.at(-1)?.content !== originalPrompt) throw new Error('页面未恢复原请求提示词。');
    restoredMessages.at(-1).content = editedPrompt;
    await messages.fill(JSON.stringify(restoredMessages, null, 2));
    await detail.getByRole('button', { name: '发送请求' }).click();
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

    const updatedHistory = await call('/api/requests?range=all');
    const replayed = updatedHistory.requests?.find((item) => item.id !== original.id && item.content?.includes('NEW_REPLAY_MARKER'));
    if (!replayed?.id || replayed.status !== 'completed') throw new Error('重放没有写入成功的新历史记录。');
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
    const reopenedMessages = JSON.parse(await page.locator(`#replay-messages-${replayed.id}`).inputValue());
    if (reopenedMessages.at(-1)?.content !== editedPrompt) {
      throw new Error('新历史记录无法再次打开并恢复修改后的提示词。');
    }
    console.log('真实上游请求重放浏览器冒烟通过。原提示词、新提示词、两次回答及耗时和令牌统计均已验证。');
  } finally {
    await browser.close();
  }
})().catch((error) => {
  console.error(`真实请求重放浏览器冒烟失败：${error.message}`);
  process.exitCode = 1;
});
JS
