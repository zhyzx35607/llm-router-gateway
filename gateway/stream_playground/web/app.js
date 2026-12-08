const modelSelect = document.querySelector('#model-select');
const modelStatus = document.querySelector('#model-status');
const conversation = document.querySelector('#conversation');
const conversationEmpty = document.querySelector('#conversation-empty');
const messageForm = document.querySelector('#message-form');
const promptInput = document.querySelector('#prompt');
const requestStatus = document.querySelector('#request-status');
const sendButton = document.querySelector('#send-message');
const stopButton = document.querySelector('#stop-generation');
const copyCurlButton = document.querySelector('#copy-curl');
const refreshModelsButton = document.querySelector('#refresh-models');
const clearConversationButton = document.querySelector('#clear-conversation');

let modelChoices = [];
let messages = [];
let generationController = null;
let latestRequest = null;

function node(tag, className = '', text = '') {
  const result = document.createElement(tag);
  if (className) result.className = className;
  if (text) result.textContent = text;
  return result;
}

function formatElapsed(milliseconds) {
  const elapsed = Math.max(0, milliseconds);
  return elapsed < 1000 ? `${Math.round(elapsed)} 毫秒` : `${(elapsed / 1000).toFixed(2)} 秒`;
}

function setRequestStatus(message, isError = false) {
  requestStatus.textContent = message;
  requestStatus.classList.toggle('error', isError);
}

function setBusy(busy) {
  sendButton.disabled = busy || !modelSelect.value;
  stopButton.hidden = !busy;
  promptInput.disabled = busy;
  modelSelect.disabled = busy || modelChoices.length === 0;
  refreshModelsButton.disabled = busy;
  clearConversationButton.disabled = busy;
}

function buildRequest(prompt = promptInput.value.trim()) {
  if (!modelSelect.value || !prompt) return null;
  return {
    model: modelSelect.value,
    messages: [...messages, { role: 'user', content: prompt }],
    stream: true,
  };
}

function updateCurlButton() {
  const request = buildRequest() || latestRequest;
  copyCurlButton.disabled = !request;
  copyCurlButton.dataset.request = request ? JSON.stringify(request) : '';
}

function updateComposer() {
  sendButton.disabled = Boolean(generationController) || !modelSelect.value || !promptInput.value.trim();
  updateCurlButton();
}

function renderModelChoices(models) {
  const selected = modelSelect.value;
  modelSelect.replaceChildren();
  for (const model of models) {
    const option = node('option');
    option.value = model.id;
    option.textContent = model.owned_by ? `${model.id} · ${model.owned_by}` : model.id;
    modelSelect.append(option);
  }
  if (models.some((model) => model.id === selected)) modelSelect.value = selected;
  else if (models.length) modelSelect.selectedIndex = 0;
  modelSelect.disabled = models.length === 0 || Boolean(generationController);
  modelChoices = models;
  if (!models.length) {
    modelSelect.add(new Option('没有可用的已配置模型', ''));
    modelSelect.disabled = true;
    modelStatus.textContent = '网关没有返回可用模型。请先配置模型，再重新读取。';
    modelStatus.classList.add('error');
  } else {
    modelStatus.textContent = `已读取 ${models.length} 个网关模型`;
    modelStatus.classList.remove('error');
  }
  updateComposer();
}

async function loadModels() {
  refreshModelsButton.disabled = true;
  modelStatus.textContent = '正在读取 `/v1/models`…';
  modelStatus.classList.remove('error');
  try {
    const result = await fetch('/v1/models', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`读取模型失败（HTTP ${result.status}）`);
    const payload = await result.json();
    renderModelChoices(Array.isArray(payload.data) ? payload.data.filter((model) => model && model.id) : []);
  } catch (error) {
    modelStatus.textContent = error.message || '无法读取网关模型。';
    modelStatus.classList.add('error');
  } finally {
    refreshModelsButton.disabled = Boolean(generationController);
  }
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (_) {
    const fallback = node('textarea');
    fallback.value = text;
    fallback.setAttribute('readonly', '');
    fallback.style.position = 'fixed';
    fallback.style.left = '-9999px';
    document.body.append(fallback);
    fallback.select();
    let copied = false;
    try {
      copied = document.execCommand('copy');
    } catch (_) {
      copied = false;
    }
    fallback.remove();
    return copied;
  }
}

function addUserMessage(text) {
  conversationEmpty.hidden = true;
  const article = node('article', 'message user');
  const heading = node('div', 'message-heading');
  heading.append(node('span', 'message-role', '你'));
  const body = node('div', 'message-body', text);
  article.append(heading, body);
  conversation.append(article);
  conversation.scrollTop = conversation.scrollHeight;
}

function addAssistantMessage(model) {
  conversationEmpty.hidden = true;
  const article = node('article', 'message assistant');
  const heading = node('div', 'message-heading');
  heading.append(node('span', 'message-role', `助手 · ${model}`));
  const body = node('div', 'message-body pending');
  const tools = node('div', 'answer-tools');
  const copyButton = node('button', 'copy-answer', '复制完整回答');
  copyButton.type = 'button';
  copyButton.disabled = true;
  tools.append(copyButton);

  const metrics = node('div', 'metrics');
  const firstTokenMetric = makeMetric('首字延迟', '等待中');
  const totalMetric = makeMetric('总耗时', '进行中');
  const usageMetric = makeMetric('服务端用量', '未提供', 'usage');
  metrics.append(firstTokenMetric.element, totalMetric.element, usageMetric.element);
  const error = node('div', 'message-error');
  error.hidden = true;
  const stopped = node('div', 'stopped-label', '已停止生成');
  stopped.hidden = true;

  article.append(heading, body, tools, metrics, error, stopped);
  conversation.append(article);
  conversation.scrollTop = conversation.scrollHeight;

  let answer = '';
  copyButton.addEventListener('click', async () => {
    if (!answer) return;
    const copied = await copyText(answer);
    copyButton.textContent = copied ? '已复制完整回答' : '复制失败';
    window.setTimeout(() => { copyButton.textContent = '复制完整回答'; }, 1500);
  });

  return {
    append(text) {
      answer += text;
      body.textContent = answer;
      body.classList.remove('pending');
      copyButton.disabled = !answer;
      conversation.scrollTop = conversation.scrollHeight;
      return answer;
    },
    answer: () => answer,
    firstToken: (value) => firstTokenMetric.set(value),
    total: (value) => totalMetric.set(value),
    usage: (value) => usageMetric.set(value),
    stop() {
      stopped.hidden = false;
      body.classList.remove('pending');
    },
    fail(message) {
      error.textContent = message;
      error.hidden = false;
      body.classList.remove('pending');
    },
  };
}

function makeMetric(label, value, extraClass = '') {
  const element = node('span', `metric ${extraClass}`.trim());
  const labelNode = node('span', '', `${label}：`);
  const valueNode = node('strong', '', value);
  element.append(labelNode, valueNode);
  return { element, set: (next) => { valueNode.textContent = next; } };
}

function usageText(usage) {
  if (!usage || typeof usage !== 'object' || Array.isArray(usage)) return '未提供';
  const consumed = new Set();
  const readCount = (keys) => {
    for (const key of keys) {
      consumed.add(key);
      const value = usage[key];
      if (value === null || value === undefined || value === '' || typeof value === 'boolean') continue;
      const number = Number(value);
      if (Number.isFinite(number)) return number;
    }
    return null;
  };
  const fields = [];
  for (const [keys, label] of [
    [['prompt_tokens', 'input_tokens'], '输入令牌'],
    [['completion_tokens', 'output_tokens'], '输出令牌'],
    [['total_tokens'], '合计令牌'],
    [['cached_tokens', 'cache_read_input_tokens', 'cached_input_tokens'], '缓存输入令牌'],
  ]) {
    const count = readCount(keys);
    if (count !== null) fields.push(`${label} ${count.toLocaleString()}`);
  }
  for (const key of ['prompt_tokens_details', 'input_tokens_details']) {
    consumed.add(key);
    const cached = usage[key]?.cached_tokens;
    if (cached !== null && cached !== undefined && fields.every((field) => !field.startsWith('缓存输入令牌 '))) {
      const count = Number(cached);
      if (Number.isFinite(count)) fields.push(`缓存输入 ${count.toLocaleString()}`);
    }
  }
  consumed.add('completion_tokens_details');
  const reasoning = usage.completion_tokens_details?.reasoning_tokens;
  if (reasoning !== null && reasoning !== undefined) {
    const count = Number(reasoning);
    if (Number.isFinite(count)) fields.push(`推理令牌 ${count.toLocaleString()}`);
  }
  const extras = Object.fromEntries(Object.entries(usage).filter(([key]) => !consumed.has(key)));
  if (Object.keys(extras).length) fields.push(`其他字段 ${JSON.stringify(extras)}`);
  return fields.length ? fields.join(' · ') : '未提供';
}

function parseEvent(rawEvent) {
  const data = rawEvent.split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).replace(/^ /, ''))
    .join('\n');
  if (!data || data === '[DONE]') return null;
  try {
    return JSON.parse(data);
  } catch (error) {
    throw new Error('无法解析模型返回的流式数据。');
  }
}

function consumeEvent(rawEvent, onDelta, onUsage) {
  const chunk = parseEvent(rawEvent);
  if (!chunk) return;
  if (chunk.error) {
    const message = typeof chunk.error === 'string' ? chunk.error : chunk.error.message;
    throw new Error(message || '模型服务返回了流式错误。');
  }
  if (chunk.usage && typeof chunk.usage === 'object') onUsage(chunk.usage);
  const delta = chunk.choices?.[0]?.delta?.content;
  if (typeof delta === 'string' && delta) onDelta(delta);
}

async function readStream(result, onDelta, onUsage) {
  if (!result.body) throw new Error('网关没有返回流式响应体。');
  const reader = result.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  while (true) {
    const { value, done } = await reader.read();
    buffer += decoder.decode(value || new Uint8Array(), { stream: !done })
      .replace(/\r\n/g, '\n')
      .replace(/\r/g, '\n');
    let boundary = buffer.indexOf('\n\n');
    while (boundary !== -1) {
      consumeEvent(buffer.slice(0, boundary), onDelta, onUsage);
      buffer = buffer.slice(boundary + 2);
      boundary = buffer.indexOf('\n\n');
    }
    if (done) break;
  }
  if (buffer.trim()) consumeEvent(buffer, onDelta, onUsage);
}

function curlCommand(request) {
  const quote = (value) => `'${value.replaceAll("'", "'\\''")}'`;
  const endpoint = `${window.location.origin}/v1/chat/completions`;
  return [
    `curl -N -sS ${quote(endpoint)}`,
    `-H 'Content-Type: application/json'`,
    `-H 'Accept: text/event-stream'`,
    `-d ${quote(JSON.stringify(request))}`,
  ].join(' \\\n  ');
}

async function copyCurl() {
  const serialized = copyCurlButton.dataset.request;
  if (!serialized) return;
  try {
    const copied = await copyText(curlCommand(JSON.parse(serialized)));
    setRequestStatus(copied ? '已复制当前网关的 curl 请求' : '复制失败，请检查浏览器剪贴板权限。', !copied);
  } catch (_) {
    setRequestStatus('无法生成 curl 请求。', true);
  }
}

async function sendMessage(event) {
  event.preventDefault();
  const prompt = promptInput.value.trim();
  const request = buildRequest(prompt);
  if (!request || generationController) return;

  latestRequest = request;
  messages.push({ role: 'user', content: prompt });
  addUserMessage(prompt);
  promptInput.value = '';
  updateCurlButton();
  const assistant = addAssistantMessage(request.model);
  const startedAt = performance.now();
  let firstTokenSeen = false;
  let receivedUsage = false;
  const controller = new AbortController();
  generationController = controller;
  setBusy(true);
  setRequestStatus('正在连接模型…');
  const timer = window.setInterval(() => assistant.total(formatElapsed(performance.now() - startedAt)), 100);

  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
      body: JSON.stringify(request),
      signal: controller.signal,
    });
    if (!result.ok) {
      const detail = await result.text();
      throw new Error(detail || `请求失败（HTTP ${result.status}）`);
    }
    setRequestStatus(`正在接收 ${request.model} 的回答…`);
    await readStream(result, (delta) => {
      if (!firstTokenSeen) {
        firstTokenSeen = true;
        assistant.firstToken(formatElapsed(performance.now() - startedAt));
      }
      assistant.append(delta);
    }, (usage) => {
      receivedUsage = true;
      assistant.usage(usageText(usage));
    });
    if (!firstTokenSeen) assistant.firstToken('未生成');
    if (!receivedUsage) assistant.usage('未提供');
    assistant.total(formatElapsed(performance.now() - startedAt));
    if (assistant.answer()) messages.push({ role: 'assistant', content: assistant.answer() });
    setRequestStatus('回答完成');
  } catch (error) {
    assistant.total(formatElapsed(performance.now() - startedAt));
    if (controller.signal.aborted || error.name === 'AbortError') {
      if (!firstTokenSeen) assistant.firstToken('未生成');
      if (!receivedUsage) assistant.usage('未提供');
      if (assistant.answer()) messages.push({ role: 'assistant', content: assistant.answer() });
      assistant.stop();
      setRequestStatus('已停止生成，可以继续提问。');
    } else {
      if (!firstTokenSeen) assistant.firstToken('未生成');
      if (!receivedUsage) assistant.usage('未提供');
      if (assistant.answer()) messages.push({ role: 'assistant', content: assistant.answer() });
      assistant.fail(error.message || '请求失败，请检查网关和模型配置。');
      setRequestStatus('请求失败，可以检查后重试。', true);
    }
  } finally {
    window.clearInterval(timer);
    if (generationController === controller) generationController = null;
    setBusy(false);
    updateComposer();
    promptInput.focus();
  }
}

messageForm.addEventListener('submit', sendMessage);
promptInput.addEventListener('input', updateComposer);
promptInput.addEventListener('keydown', (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') messageForm.requestSubmit();
});
modelSelect.addEventListener('change', updateComposer);
refreshModelsButton.addEventListener('click', loadModels);
copyCurlButton.addEventListener('click', copyCurl);
stopButton.addEventListener('click', () => generationController?.abort());
clearConversationButton.addEventListener('click', () => {
  if (generationController) return;
  messages = [];
  latestRequest = null;
  conversation.querySelectorAll('.message').forEach((message) => message.remove());
  conversationEmpty.hidden = false;
  setRequestStatus('已新建对话');
  updateComposer();
  promptInput.focus();
});

loadModels();
updateComposer();
