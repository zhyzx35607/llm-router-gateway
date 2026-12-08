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
const imageFileInput = document.querySelector('#image-file');
const attachImageButton = document.querySelector('#attach-image');
const removeImageButton = document.querySelector('#remove-image');
const imagePreview = document.querySelector('#image-preview');
const imagePreviewImg = document.querySelector('#image-preview-img');
const imageName = document.querySelector('#image-name');
const modelCapability = document.querySelector('#model-capability');
const exportRequestButton = document.querySelector('#export-request');

let modelChoices = [];
let messages = [];
let generationController = null;
let latestRequest = null;
let attachedImage = null;
let imageReadVersion = 0;
let imageReading = false;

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
  attachImageButton.disabled = busy;
  removeImageButton.disabled = busy;
}

function buildRequest(prompt = promptInput.value.trim()) {
  if (!modelSelect.value || !prompt) return null;
  if (imageReading || (conversationHasImage() && !selectedModelSupportsVision())) return null;
  const content = attachedImage && !attachedImage.sent
    ? [
      { type: 'text', text: prompt },
      { type: 'image_url', image_url: { url: attachedImage.dataURL } },
    ]
    : prompt;
  return {
    model: modelSelect.value,
    messages: [...messages, { role: 'user', content }],
    stream: true,
  };
}

function selectedModelSupportsVision() {
  return modelChoices.some((model) => model.id === modelSelect.value && modelSupportsVision(model));
}

function modelSupportsVision(model) {
  return model.capabilities?.vision === true;
}

function conversationHasImage() {
  return Boolean(attachedImage) || messages.some((message) => Array.isArray(message.content)
    && message.content.some((part) => part.type === 'image_url'));
}

function updateCurlButton() {
  const request = promptInput.value.trim() ? buildRequest() : latestRequest;
  copyCurlButton.disabled = !request;
  exportRequestButton.disabled = !request;
  copyCurlButton.dataset.request = request ? JSON.stringify(request) : '';
}

function updateComposer() {
  const supportsVision = selectedModelSupportsVision();
  modelCapability.textContent = supportsVision
    ? '支持图片 · PNG、JPEG、GIF、WebP，单张不超过 5 MiB'
    : '此模型未配置图片能力，仅支持文字。图片问答请选择支持图片的模型。';
  modelCapability.classList.toggle('error', !supportsVision && conversationHasImage());
  sendButton.disabled = Boolean(generationController) || !buildRequest();
  updateCurlButton();
}

function renderModelChoices(models) {
  const selected = modelSelect.value;
  modelSelect.replaceChildren();
  for (const model of models) {
    const option = node('option');
    option.value = model.id;
    const provider = model.owned_by ? ` · ${model.owned_by}` : '';
    option.textContent = `${model.id}${provider} · ${modelSupportsVision(model) ? '支持图片' : '不支持图片'}`;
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

function addUserMessage(text, image) {
  conversationEmpty.hidden = true;
  const article = node('article', 'message user');
  const heading = node('div', 'message-heading');
  heading.append(node('span', 'message-role', '你'));
  const body = node('div', 'message-body', text);
  article.append(heading, body);
  if (image) {
    const preview = node('img', 'submitted-image');
    preview.src = image.dataURL;
    preview.alt = `提问图片 · ${image.name}`;
    article.append(preview);
  }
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
  const payload = JSON.stringify(request);
  let delimiter = 'VISION_REQUEST_JSON';
  while (payload.split('\n').includes(delimiter)) delimiter += '_END';
  return [
    `curl -N -sS ${quote(endpoint)}`,
    `-H 'Content-Type: application/json'`,
    `-H 'Accept: text/event-stream'`,
    `--data-binary @- <<'${delimiter}'`,
  ].join(' \\\n  ') + `\n${payload}\n${delimiter}`;
}

function exportRequest() {
  const serialized = copyCurlButton.dataset.request;
  if (!serialized) return;
  const payload = new Blob([JSON.stringify(JSON.parse(serialized), null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(payload);
  const link = node('a');
  link.href = url;
  link.download = 'vision-request.json';
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  setRequestStatus('已导出 vision-request.json');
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
  const submittedImage = attachedImage && !attachedImage.sent ? attachedImage : null;
  messages.push(request.messages.at(-1));
  addUserMessage(prompt, submittedImage);
  if (attachedImage) attachedImage.sent = true;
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
  clearConversation();
  promptInput.value = '';
  setRequestStatus('已新建对话');
  updateComposer();
  promptInput.focus();
});

function clearConversation() {
  imageReadVersion++;
  imageReading = false;
  messages = [];
  latestRequest = null;
  attachedImage = null;
  imageFileInput.value = '';
  imagePreviewImg.removeAttribute('src');
  imagePreview.hidden = true;
  imageName.textContent = '';
  conversation.querySelectorAll('.message').forEach((message) => message.remove());
  conversationEmpty.hidden = false;
}

async function setAttachedImage(file) {
  if (!file || generationController) return;
  const version = ++imageReadVersion;
  imageFileInput.value = '';
  if (!['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(file.type)) {
    setRequestStatus('请选择 PNG、JPEG、GIF 或 WebP 图片。', true);
    return;
  }
  if (file.size > 5 * 1024 * 1024) {
    setRequestStatus('图片不能超过 5 MiB。', true);
    return;
  }
  imageReading = true;
  updateComposer();
  const reader = new FileReader();
  reader.addEventListener('load', async () => {
    try {
      const decoded = new Image();
      decoded.src = reader.result;
      await decoded.decode();
      if (version !== imageReadVersion) return;
      if (conversationHasImage()) clearConversation();
      attachedImage = { name: file.name, dataURL: reader.result, sent: false };
      imagePreviewImg.src = attachedImage.dataURL;
      imageName.textContent = attachedImage.name;
      imagePreview.hidden = false;
      imageReading = false;
      updateComposer();
      setRequestStatus(selectedModelSupportsVision()
        ? '图片已就绪，可提问并继续追问同一张图片。'
        : '请选择支持图片的模型后提问。', !selectedModelSupportsVision());
    } catch (_) {
      if (version !== imageReadVersion) return;
      imageReading = false;
      updateComposer();
      setRequestStatus('无法解码图片，请选择有效的图片文件。', true);
    }
  });
  reader.addEventListener('error', () => {
    if (version !== imageReadVersion) return;
    imageReading = false;
    updateComposer();
    setRequestStatus('无法读取图片。', true);
  });
  reader.readAsDataURL(file);
}

imageFileInput.addEventListener('change', () => setAttachedImage(imageFileInput.files?.[0]));
attachImageButton.addEventListener('click', () => imageFileInput.click());
removeImageButton.addEventListener('click', () => {
  if (generationController) return;
  clearConversation();
  setRequestStatus('已移除图片并新建对话');
  updateComposer();
});
exportRequestButton.addEventListener('click', exportRequest);

loadModels();
updateComposer();
