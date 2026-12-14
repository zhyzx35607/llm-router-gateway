const modelSelect = document.querySelector('#model-select');
const modelStatus = document.querySelector('#model-status');
const presetSelect = document.querySelector('#preset-select');
const presetCurrent = document.querySelector('#preset-current');
const presetStatus = document.querySelector('#preset-status');
const presetDialog = document.querySelector('#preset-dialog');
const presetForm = document.querySelector('#preset-form');
const presetDialogTitle = document.querySelector('#preset-dialog-title');
const presetNameInput = document.querySelector('#preset-name-input');
const presetModelInput = document.querySelector('#preset-model-input');
const presetTemperatureInput = document.querySelector('#preset-temperature-input');
const presetMaxTokensInput = document.querySelector('#preset-max-tokens-input');
const presetSystemPromptInput = document.querySelector('#preset-system-prompt-input');
const presetFormError = document.querySelector('#preset-form-error');
const conversation = document.querySelector('#conversation');
const conversationEmpty = document.querySelector('#conversation-empty');
const messageForm = document.querySelector('#message-form');
const promptInput = document.querySelector('#prompt');
const requestStatus = document.querySelector('#request-status');
const sendButton = document.querySelector('#send-message');
const stopButton = document.querySelector('#stop-generation');
const copyCurlButton = document.querySelector('#copy-curl');
const refreshModelsButton = document.querySelector('#refresh-models');
const refreshPresetsButton = document.querySelector('#refresh-presets');
const clearConversationButton = document.querySelector('#clear-conversation');
const newPresetButton = document.querySelector('#new-preset');
const editPresetButton = document.querySelector('#edit-preset');
const duplicatePresetButton = document.querySelector('#duplicate-preset');
const deletePresetButton = document.querySelector('#delete-preset');
const exportPresetsButton = document.querySelector('#export-presets');
const importPresetsButton = document.querySelector('#import-presets-button');
const importPresetsFile = document.querySelector('#import-presets-file');

let modelChoices = [];
let presetModels = [];
let presets = [];
let manualModelSelection = '';
let editingPreset = '';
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
  sendButton.disabled = busy || !hasRequestModel();
  stopButton.hidden = !busy;
  promptInput.disabled = busy;
  modelSelect.disabled = busy || modelChoices.length === 0 || Boolean(selectedPreset());
  presetSelect.disabled = busy;
  refreshModelsButton.disabled = busy;
  refreshPresetsButton.disabled = busy;
  newPresetButton.disabled = busy;
  editPresetButton.disabled = busy || !selectedPreset();
  duplicatePresetButton.disabled = busy || !selectedPreset();
  deletePresetButton.disabled = busy || !selectedPreset();
  exportPresetsButton.disabled = busy || presets.length === 0;
  importPresetsButton.disabled = busy;
  clearConversationButton.disabled = busy;
}

function selectedPreset() {
  return presets.find((preset) => preset.name === presetSelect.value) || null;
}

function presetModelIsConfigured(preset) {
  return Boolean(preset?.upstream_model && modelChoices.some((model) => model.id === preset.model));
}

function hasRequestModel() {
  const preset = selectedPreset();
  return preset ? presetModelIsConfigured(preset) : modelChoices.some((model) => model.id === modelSelect.value);
}

function buildRequest(prompt = promptInput.value.trim()) {
  const preset = selectedPreset();
  if (!hasRequestModel() || !prompt) return null;
  return {
    model: preset ? preset.name : modelSelect.value,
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
  sendButton.disabled = Boolean(generationController) || !hasRequestModel() || !promptInput.value.trim();
  modelSelect.disabled = Boolean(generationController) || modelChoices.length === 0 || Boolean(selectedPreset());
  editPresetButton.disabled = Boolean(generationController) || !selectedPreset();
  duplicatePresetButton.disabled = Boolean(generationController) || !selectedPreset();
  deletePresetButton.disabled = Boolean(generationController) || !selectedPreset();
  exportPresetsButton.disabled = Boolean(generationController) || presets.length === 0;
  updateCurlButton();
}

function renderModelChoices(models) {
  const activePreset = selectedPreset();
  const previousManual = [manualModelSelection, modelSelect.value]
    .find((candidate) => models.some((model) => model.id === candidate));
  modelSelect.replaceChildren();
  for (const model of models) {
    const option = node('option');
    option.value = model.id;
    option.textContent = model.owned_by ? `${model.id} · ${model.owned_by}` : model.id;
    modelSelect.append(option);
  }
  manualModelSelection = previousManual || models[0]?.id || '';
  modelChoices = models;
  if (activePreset && presetModelIsConfigured(activePreset)) modelSelect.value = activePreset.model;
  else if (manualModelSelection) modelSelect.value = manualModelSelection;
  modelSelect.disabled = models.length === 0 || Boolean(generationController) || Boolean(selectedPreset());
  if (!models.length) {
    modelSelect.add(new Option('没有可用的已配置模型', ''));
    modelSelect.disabled = true;
    modelStatus.textContent = '网关尚未配置模型。请返回仪表盘添加服务商和模型，再重新读取。';
    modelStatus.classList.add('error');
  } else {
    modelStatus.textContent = `已读取 ${models.length} 个网关模型`;
    modelStatus.classList.remove('error');
  }
  renderCurrentPreset();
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

function setPresetStatus(message, isError = false) {
  presetStatus.textContent = message;
  presetStatus.classList.toggle('error', isError);
}

function storeSelectedPreset(name) {
  try {
    if (name) localStorage.setItem('stream-playground:selected-preset', name);
    else localStorage.removeItem('stream-playground:selected-preset');
  } catch (_) {
    // Presets remain usable when browser storage is unavailable.
  }
}

function renderCurrentPreset() {
  const preset = selectedPreset();
  presetCurrent.replaceChildren();
  if (!preset) {
    if (!modelChoices.length) {
      presetCurrent.append(document.createTextNode('尚未配置可用模型。'));
      const link = node('a', '', '返回仪表盘添加服务商和模型');
      link.href = '/#model-presets';
      presetCurrent.append(document.createTextNode(' '), link, document.createTextNode('，完成后重新读取。'));
    } else {
      presetCurrent.textContent = '当前未选择预设；直接选择已配置模型发送请求。';
    }
    editPresetButton.disabled = true;
    duplicatePresetButton.disabled = true;
    deletePresetButton.disabled = true;
    return;
  }
  const details = [`${preset.provider} / ${preset.model}`, `温度 ${preset.temperature}`, `最大输出 ${preset.max_tokens}`];
  if (preset.system_prompt) details.push('已设置系统提示');
  if (presetModelIsConfigured(preset)) {
    presetCurrent.textContent = `当前预设：${preset.name} · ${details.join(' · ')}`;
  } else {
    presetCurrent.textContent = `预设“${preset.name}”引用的模型当前不可用，请编辑预设或重新配置服务商和模型。`;
  }
  editPresetButton.disabled = Boolean(generationController);
  duplicatePresetButton.disabled = Boolean(generationController);
  deletePresetButton.disabled = Boolean(generationController);
}

function selectPreset(name, persist = true) {
  presetSelect.value = name;
  const preset = selectedPreset();
  if (preset && presetModelIsConfigured(preset)) modelSelect.value = preset.model;
  else if (manualModelSelection && modelChoices.some((model) => model.id === manualModelSelection)) modelSelect.value = manualModelSelection;
  else if (modelChoices.length) {
    manualModelSelection = modelChoices[0].id;
    modelSelect.value = manualModelSelection;
  } else {
    manualModelSelection = '';
    modelSelect.value = '';
  }
  if (persist) storeSelectedPreset(preset?.name || '');
  const url = new URL(window.location.href);
  if (url.searchParams.has('preset')) {
    url.searchParams.delete('preset');
    window.history.replaceState({}, '', `${url.pathname}${url.search}${url.hash}`);
  }
  latestRequest = null;
  renderCurrentPreset();
  updateComposer();
}

function renderPresetChoices(preferredName = '') {
  presetSelect.replaceChildren(new Option('不使用预设，直接选择模型', ''));
  for (const preset of presets) {
    const option = new Option(`${preset.name} · ${preset.provider} / ${preset.model}`, preset.name);
    presetSelect.add(option);
  }
  const selected = presets.find((preset) => preset.name === preferredName);
  presetSelect.value = selected ? selected.name : '';
  if (selected && presetModelIsConfigured(selected)) {
    if (modelChoices.some((model) => model.id === selected.model)) modelSelect.value = selected.model;
  } else if (manualModelSelection && modelChoices.some((model) => model.id === manualModelSelection)) {
    modelSelect.value = manualModelSelection;
  } else if (modelChoices.length) {
    manualModelSelection = modelChoices[0].id;
    modelSelect.value = manualModelSelection;
  }
  renderCurrentPreset();
}

async function responseError(response, fallback) {
  const body = await response.text();
  try {
    const payload = JSON.parse(body);
    const detail = payload?.error;
    if (typeof detail === 'string' && detail.trim()) return detail;
    if (detail && typeof detail.message === 'string' && detail.message.trim()) return detail.message;
    if (detail && typeof detail === 'object') return JSON.stringify(detail);
    if (typeof payload?.message === 'string' && payload.message.trim()) return payload.message;
    return body || fallback;
  } catch (_) {
    return body || fallback;
  }
}

async function loadPresets() {
  refreshPresetsButton.disabled = true;
  setPresetStatus('正在读取已保存预设…');
  try {
    const result = await fetch('/dashboard/api/model-presets', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, `读取预设失败（HTTP ${result.status}）`));
    const payload = await result.json();
    presets = Array.isArray(payload.presets) ? payload.presets : [];
    const queryPreset = new URLSearchParams(window.location.search).get('preset');
    let preferredName = queryPreset;
    if (!preferredName) {
      try { preferredName = localStorage.getItem('stream-playground:selected-preset') || ''; } catch (_) { preferredName = ''; }
    }
    if (!presets.some((preset) => preset.name === preferredName)) preferredName = '';
    renderPresetChoices(preferredName);
    if (preferredName) storeSelectedPreset(preferredName);
    else storeSelectedPreset('');
    setPresetStatus(presets.length ? `已读取 ${presets.length} 个预设` : '还没有已保存的预设，可以新建或导入 JSON。');
  } catch (error) {
    presets = [];
    renderPresetChoices('');
    setPresetStatus(error.message || '无法读取预设。', true);
  } finally {
    refreshPresetsButton.disabled = Boolean(generationController);
    updateComposer();
  }
}

async function loadPresetModels() {
  const result = await fetch('/dashboard/api/model-presets/models', { headers: { Accept: 'application/json' } });
  if (!result.ok) throw new Error(await responseError(result, `读取服务商模型失败（HTTP ${result.status}）`));
  const payload = await result.json();
  presetModels = Array.isArray(payload.models) ? payload.models : [];
  return presetModels;
}

function renderPresetModelOptions(preferredProvider = '', preferredModel = '') {
  presetModelInput.replaceChildren();
  for (const model of presetModels) {
    const option = new Option(`${model.id} · ${model.provider}${model.upstream_model ? `（${model.upstream_model}）` : ''}`, `${model.provider}\n${model.id}`);
    presetModelInput.add(option);
  }
  const match = presetModels.find((model) => model.provider === preferredProvider && model.id === preferredModel);
  if (match) presetModelInput.value = `${match.provider}\n${match.id}`;
  else if (presetModels.length) presetModelInput.selectedIndex = 0;
  presetModelInput.disabled = presetModels.length === 0;
}

async function openPresetDialog(preset = null) {
  presetFormError.hidden = true;
  presetFormError.textContent = '';
  try {
    if (!presetModels.length) await loadPresetModels();
    renderPresetModelOptions(preset?.provider || '', preset?.model || manualModelSelection || '');
    if (preset && !presetModels.some((model) => model.provider === preset.provider && model.id === preset.model)) {
      throw new Error('此预设关联的模型已不在网关配置中，请先更新模型配置。');
    }
    editingPreset = preset?.name || '';
    presetDialogTitle.textContent = preset ? '编辑预设' : '新建预设';
    presetNameInput.value = preset?.name || '';
    presetTemperatureInput.value = String(preset?.temperature ?? 0.7);
    presetMaxTokensInput.value = String(preset?.max_tokens ?? 1024);
    presetSystemPromptInput.value = preset?.system_prompt || '';
    if (!preset && manualModelSelection) {
      const target = presetModels.find((model) => model.id === manualModelSelection);
      if (target) presetModelInput.value = `${target.provider}\n${target.id}`;
    }
    if (!presetModels.length) throw new Error('网关尚未配置模型，请先添加服务商和模型。');
    presetDialog.showModal();
    presetNameInput.focus();
  } catch (error) {
    setPresetStatus(error.message || '无法打开预设编辑器。', true);
  }
}

function readPresetForm() {
  const [provider, model] = presetModelInput.value.split('\n');
  return {
    name: presetNameInput.value.trim(),
    provider,
    model,
    temperature: Number(presetTemperatureInput.value),
    max_tokens: Number(presetMaxTokensInput.value),
    system_prompt: presetSystemPromptInput.value,
  };
}

async function savePreset(event) {
  event.preventDefault();
  if (!presetForm.reportValidity()) return;
  const preset = readPresetForm();
  const editingName = editingPreset;
  const endpoint = editingName
    ? `/dashboard/api/model-presets/${encodeURIComponent(editingName)}`
    : '/dashboard/api/model-presets';
  const method = editingName ? 'PUT' : 'POST';
  const button = document.querySelector('#save-preset');
  button.disabled = true;
  presetFormError.hidden = true;
  try {
    const result = await fetch(endpoint, {
      method,
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(preset),
    });
    if (!result.ok) throw new Error(await responseError(result, `保存预设失败（HTTP ${result.status}）`));
    presetDialog.close();
    await loadPresets();
    selectPreset(preset.name);
    setPresetStatus(`已保存并选择预设“${preset.name}”。`);
  } catch (error) {
    presetFormError.textContent = error.message || '保存预设失败。';
    presetFormError.hidden = false;
  } finally {
    button.disabled = false;
  }
}

async function duplicateSelectedPreset() {
  const preset = selectedPreset();
  if (!preset) return;
  const name = window.prompt('请输入副本名称（英文、数字、连字符或下划线）：', `${preset.name}-copy`);
  if (!name) return;
  try {
    const result = await fetch(`/dashboard/api/model-presets/${encodeURIComponent(preset.name)}/duplicate`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ name: name.trim() }),
    });
    if (!result.ok) throw new Error(await responseError(result, `复制预设失败（HTTP ${result.status}）`));
    await loadPresets();
    selectPreset(name.trim());
    setPresetStatus(`已复制并选择预设“${name.trim()}”。`);
  } catch (error) {
    setPresetStatus(error.message || '复制预设失败。', true);
  }
}

async function deleteSelectedPreset() {
  const preset = selectedPreset();
  if (!preset || !window.confirm(`确定删除预设“${preset.name}”吗？`)) return;
  try {
    const result = await fetch(`/dashboard/api/model-presets/${encodeURIComponent(preset.name)}`, { method: 'DELETE' });
    if (!result.ok) throw new Error(await responseError(result, `删除预设失败（HTTP ${result.status}）`));
    await loadPresets();
    setPresetStatus(`已删除预设“${preset.name}”。`);
  } catch (error) {
    setPresetStatus(error.message || '删除预设失败。', true);
  }
}

function exportPresets() {
  const data = {
    version: 1,
    presets: presets.map(({ name, provider, model, temperature, max_tokens, system_prompt }) => ({
      name, provider, model, temperature, max_tokens, system_prompt: system_prompt || '',
    })),
  };
  const blob = new Blob([`${JSON.stringify(data, null, 2)}\n`], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const link = node('a');
  link.href = url;
  link.download = 'model-presets.json';
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
  setPresetStatus(`已导出 ${presets.length} 个预设为 JSON 文件。`);
}

function importedPreset(value) {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('预设条目必须是 JSON 对象。');
  const preset = {
    name: String(value.name || '').trim(),
    provider: String(value.provider || '').trim(),
    model: String(value.model || value.model_alias || '').trim(),
    temperature: Number(value.temperature),
    max_tokens: Number(value.max_tokens ?? value.max_output_tokens),
    system_prompt: String(value.system_prompt || ''),
  };
  if (!preset.name || !preset.provider || !preset.model || !Number.isFinite(preset.temperature) || !Number.isInteger(preset.max_tokens)) {
    throw new Error('预设必须包含 name、provider、model、temperature 和 max_tokens。');
  }
  return preset;
}

async function importPresets(file) {
  if (!file) return;
  try {
    const payload = JSON.parse(await file.text());
    const entries = Array.isArray(payload) ? payload : Array.isArray(payload?.presets) ? payload.presets : [payload];
    if (!entries.length) throw new Error('JSON 文件中没有预设。');
    const imported = entries.map(importedPreset);
    const result = await fetch('/dashboard/api/model-presets/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ presets: imported }),
    });
    if (!result.ok) throw new Error(await responseError(result, `导入预设失败（HTTP ${result.status}）`));
    const response = await result.json();
    await loadPresets();
    const count = Array.isArray(response.presets) ? response.presets.length : imported.length;
    setPresetStatus(`已成功导入 ${count} 个预设。`);
  } catch (error) {
    setPresetStatus(error.message || '无法读取 JSON 文件。', true);
  } finally {
    importPresetsFile.value = '';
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
      stopped.textContent = '已停止生成，已保留已生成内容';
      stopped.hidden = false;
      body.classList.remove('pending');
    },
    interrupt() {
      stopped.textContent = '上游响应中断，已保留已生成内容';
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
  if (!usage || typeof usage !== 'object') return '未提供';
  const names = [
    ['prompt_tokens', '输入'],
    ['completion_tokens', '输出'],
    ['total_tokens', '合计'],
    ['cached_tokens', '缓存输入'],
  ];
  const fields = names.flatMap(([key, label]) => {
    if (!Object.prototype.hasOwnProperty.call(usage, key)) return [];
    const value = usage[key];
    if (value === null || value === undefined || value === '') return [];
    const number = Number(value);
    return Number.isFinite(number) ? [`${label} ${number.toLocaleString()}`] : [];
  });
  return fields.length ? `${fields.join(' · ')} 令牌` : '未提供';
}

function parseEvent(rawEvent) {
  const data = rawEvent.split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).replace(/^ /, ''))
    .join('\n');
  if (!data) return { done: false, chunk: null };
  if (data.trim() === '[DONE]') return { done: true, chunk: null };
  try {
    return { done: false, chunk: JSON.parse(data) };
  } catch (error) {
    throw new Error('无法解析模型返回的流式数据。');
  }
}

function deltaText(value) {
  if (typeof value === 'string') return value;
  if (!Array.isArray(value)) return '';
  return value.map((part) => {
    if (typeof part === 'string') return part;
    if (!part || typeof part !== 'object') return '';
    if (typeof part.text === 'string') return part.text;
    if (part.text && typeof part.text.value === 'string') return part.text.value;
    if (typeof part.content === 'string') return part.content;
    return '';
  }).join('');
}

function consumeEvent(rawEvent, onDelta, onUsage) {
  const event = parseEvent(rawEvent);
  if (event.done) return true;
  const chunk = event.chunk;
  if (!chunk) return false;
  if (chunk.error) {
    const message = typeof chunk.error === 'string' ? chunk.error : chunk.error?.message;
    throw new Error(message || '模型服务返回了流式错误。');
  }
  if (chunk.usage && typeof chunk.usage === 'object') onUsage(chunk.usage);
  const delta = deltaText(chunk.choices?.[0]?.delta?.content ?? chunk.choices?.[0]?.text);
  if (delta) onDelta(delta);
  return false;
}

async function readStream(result, onDelta, onUsage) {
  if (!result.body) throw new Error('网关没有返回流式响应体。');
  const reader = result.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let doneSeen = false;
  while (true) {
    const { value, done } = await reader.read();
    buffer += decoder.decode(value || new Uint8Array(), { stream: !done })
      .replace(/\r\n/g, '\n')
      .replace(/\r/g, '\n');
    let boundary = buffer.indexOf('\n\n');
    while (boundary !== -1) {
      doneSeen = consumeEvent(buffer.slice(0, boundary), onDelta, onUsage) || doneSeen;
      buffer = buffer.slice(boundary + 2);
      boundary = buffer.indexOf('\n\n');
    }
    if (done) break;
  }
  if (buffer.trim()) doneSeen = consumeEvent(buffer, onDelta, onUsage) || doneSeen;
  if (!doneSeen) {
    const error = new Error('上游流式响应提前结束，未收到完成标记。');
    error.code = 'STREAM_INTERRUPTED';
    throw error;
  }
  return { done: true };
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
      throw new Error(await responseError(result, `请求失败（HTTP ${result.status}）`));
    }
    setRequestStatus(`正在接收 ${request.model} 的回答…`);
    await readStream(result, (delta) => {
      if (controller.signal.aborted) return;
      if (!firstTokenSeen) {
        firstTokenSeen = true;
        assistant.firstToken(formatElapsed(performance.now() - startedAt));
      }
      assistant.append(delta);
    }, (usage) => {
      if (controller.signal.aborted) return;
      receivedUsage = true;
      assistant.usage(usageText(usage));
    });
    if (controller.signal.aborted) {
      const error = new Error('生成已停止。');
      error.name = 'AbortError';
      throw error;
    }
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
    } else if (error.code === 'STREAM_INTERRUPTED') {
      if (!firstTokenSeen) assistant.firstToken('未生成');
      if (!receivedUsage) assistant.usage('未提供');
      if (assistant.answer()) messages.push({ role: 'assistant', content: assistant.answer() });
      assistant.interrupt();
      setRequestStatus('上游响应中断，已保留已生成内容。', true);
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
modelSelect.addEventListener('change', () => {
  manualModelSelection = modelSelect.value;
  latestRequest = null;
  updateComposer();
});
presetSelect.addEventListener('change', () => selectPreset(presetSelect.value));
refreshModelsButton.addEventListener('click', loadModels);
refreshPresetsButton.addEventListener('click', loadPresets);
newPresetButton.addEventListener('click', () => openPresetDialog());
editPresetButton.addEventListener('click', () => openPresetDialog(selectedPreset()));
duplicatePresetButton.addEventListener('click', duplicateSelectedPreset);
deletePresetButton.addEventListener('click', deleteSelectedPreset);
exportPresetsButton.addEventListener('click', exportPresets);
importPresetsButton.addEventListener('click', () => importPresetsFile.click());
importPresetsFile.addEventListener('change', () => importPresets(importPresetsFile.files?.[0]));
presetForm.addEventListener('submit', savePreset);
document.querySelector('#close-preset-dialog').addEventListener('click', () => presetDialog.close());
document.querySelector('#cancel-preset-dialog').addEventListener('click', () => presetDialog.close());
document.querySelector('#preset-dialog').addEventListener('close', () => { editingPreset = ''; });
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
loadPresets();
updateComposer();
