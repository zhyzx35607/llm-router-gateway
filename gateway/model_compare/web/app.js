const modelList = document.querySelector('#models');
const modelError = document.querySelector('#model-error');
const countLabel = document.querySelector('#model-count');
const selectAllButton = document.querySelector('#select-all');
const form = document.querySelector('#compare-form');
const promptField = document.querySelector('#prompt');
const imageField = document.querySelector('#images');
const imageList = document.querySelector('#image-list');
const runButton = document.querySelector('#run-button');
const runStatus = document.querySelector('#run-status');
const promptCount = document.querySelector('#prompt-count');
const resultsGrid = document.querySelector('#results');
const resultSummary = document.querySelector('#result-summary');
const downloadMarkdown = document.querySelector('#download-md');
const downloadJSON = document.querySelector('#download-json');
const previewMessagesField = document.querySelector('#preview-messages');
const maxOutputField = document.querySelector('#max-output');
const estimateButton = document.querySelector('#estimate-button');
const previewStatus = document.querySelector('#preview-status');
const previewSummary = document.querySelector('#preview-summary');
const previewResults = document.querySelector('#preview-results');
const countingMethod = document.querySelector('#counting-method');
const limitations = document.querySelector('#limitations');
const requestMaxOutputField = document.querySelector('#request-max-output');

let models = [];
let images = [];
let lastComparison = null;
let requestMessages = null;

function selectedModelIds() {
  return [...document.querySelectorAll('.model-option input:checked')].map((input) => input.value);
}

function updateModelSelection() {
  const selected = selectedModelIds().length;
  document.querySelectorAll('.model-option').forEach((option) => {
    option.classList.toggle('selected', option.querySelector('input').checked);
  });
  countLabel.textContent = `已选择 ${selected} / ${models.length} 个模型`;
  runButton.disabled = selected < 2;
  runButton.title = selected < 2 ? '请至少选择两个模型' : '';
  runStatus.textContent = selected < 2 ? '至少选择两个模型即可开始' : `已选择 ${selected} 个模型，可以开始对比`;
}

async function loadModels() {
  try {
    const response = await fetch('/api/models');
    if (!response.ok) throw new Error(`加载模型失败（HTTP ${response.status}）`);
    const data = await response.json();
    models = Array.isArray(data.models) ? data.models : [];
    modelList.replaceChildren();
    if (!models.length) {
      modelList.innerHTML = '<p class="muted">尚未配置模型。</p>';
      countLabel.textContent = '已配置 0 个模型';
      modelError.hidden = false;
      modelError.textContent = '请先在网关配置中添加模型，再开始对比。';
      return;
    }
    models.forEach((model) => {
      const label = document.createElement('label');
      label.className = 'model-option';
      const checkbox = document.createElement('input');
      checkbox.type = 'checkbox';
      checkbox.value = model.id;
      checkbox.checked = false;
      checkbox.addEventListener('change', updateModelSelection);
      const text = document.createElement('span');
      const name = document.createElement('span');
      name.className = 'model-name';
      name.textContent = model.name || model.id;
      const meta = document.createElement('span');
      meta.className = 'model-meta';
      meta.textContent = [model.provider || '模型服务', model.route || '默认路由'].join(' · ');
      text.append(name, meta);
      label.append(checkbox, text);
      modelList.append(label);
    });
    selectAllButton.hidden = false;
    modelError.hidden = true;
    updateModelSelection();
  } catch (error) {
    modelList.replaceChildren();
    modelError.hidden = false;
    modelError.textContent = error.message.startsWith('加载模型失败') ? error.message : '无法加载模型，请检查网络连接后重试。';
    countLabel.textContent = '暂不可用';
  }
}

selectAllButton.addEventListener('click', () => {
  const boxes = [...document.querySelectorAll('.model-option input')];
  const shouldSelect = boxes.some((box) => !box.checked);
  boxes.forEach((box) => { box.checked = shouldSelect; });
  selectAllButton.textContent = shouldSelect ? '清空选择' : '全选';
  updateModelSelection();
});

promptField.addEventListener('input', () => {
  promptCount.textContent = `${promptField.value.length.toLocaleString()} 个字符`;
  requestMessages = null;
});

function parseConversation() {
  let messages;
  try {
    messages = JSON.parse(previewMessagesField.value);
  } catch {
    throw new Error('对话消息 JSON 格式无效，请检查语法。');
  }
  if (!Array.isArray(messages) || messages.length === 0 || messages.some((message) => !message || typeof message.role !== 'string' || typeof message.content !== 'string')) {
    throw new Error('请输入至少包含一条消息的 JSON 数组；每条消息都必须包含字符串类型的 role 和 content 字段。');
  }
  return messages.map(({ role, content }) => ({ role, content }));
}

function displayMoney(value) {
  if (value === null || value === undefined || !Number.isFinite(Number(value))) return '不可用';
  const amount = new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 6, maximumFractionDigits: 8 }).format(Number(value));
  return `USD ${amount}`;
}

function previewCell(text, className = '') {
  const cell = document.createElement('td');
  cell.textContent = text;
  if (className) cell.className = className;
  return cell;
}

function renderPreview(preview, messages) {
  countingMethod.textContent = '字符估算法：每个令牌约按 4 个 Unicode 字符计算，每条消息另加 4 个令牌，每段对话另加 3 个令牌。';
  limitations.textContent = '仅为近似估算；不同模型服务的分词器和请求格式可能不同。图片和工具负载未计入。';
  previewResults.replaceChildren();
  const rows = Array.isArray(preview.models) ? preview.models : [];
  rows.forEach((model) => {
    const row = document.createElement('tr');
    const modelCell = document.createElement('td');
    const name = document.createElement('strong');
    name.textContent = model.name || model.id;
    const route = document.createElement('span');
    route.className = 'preview-route';
    route.textContent = `${model.provider || '模型服务'} · ${model.route || model.id}`;
    modelCell.append(name, route);
    row.append(modelCell);
    row.append(previewCell(Number(preview.input_tokens).toLocaleString()));
    row.append(previewCell(model.input_pricing_available ? displayMoney(model.input_cost) : '输入费用不可用', model.input_pricing_available ? '' : 'unavailable'));
    row.append(previewCell(model.output_pricing_available ? `${displayMoney(model.output_cost_min)} – ${displayMoney(model.output_cost_max)}` : '输出费用不可用', model.output_pricing_available ? '' : 'unavailable'));
    const totalAvailable = model.input_pricing_available && model.output_pricing_available;
    row.append(previewCell(totalAvailable ? `${displayMoney(model.total_cost_min)} – ${displayMoney(model.total_cost_max)}` : '总费用不可用', totalAvailable ? 'total-cost' : 'unavailable'));
    const actionCell = document.createElement('td');
    const copy = document.createElement('button');
    copy.type = 'button';
    copy.className = 'copy-request-button';
    copy.textContent = '用于请求';
    copy.addEventListener('click', () => copyPreviewToRequest(model.id, messages, preview.max_output_tokens));
    actionCell.append(copy);
    row.append(actionCell);
    previewResults.append(row);
  });
  if (rows.length === 0) previewResults.innerHTML = '<tr><td colspan="6" class="empty-row">未选择模型。</td></tr>';
  previewSummary.textContent = `${Number(preview.input_tokens).toLocaleString()} 个预估输入令牌 · ${rows.length} 个模型 · 费用单位：美元（USD）`;
}

function copyPreviewToRequest(modelId, messages, maxOutput) {
  requestMessages = messages;
  const roleLabels = { system: '系统', developer: '开发者', user: '用户', assistant: '助手', tool: '工具' };
  promptField.value = messages.map((message) => `${roleLabels[message.role] || message.role}: ${message.content}`).join('\n\n');
  promptCount.textContent = `${promptField.value.length.toLocaleString()} 个字符 · 已复制结构化对话`;
  requestMaxOutputField.value = maxOutput;
  const checkbox = [...document.querySelectorAll('.model-option input')].find((input) => input.value === modelId);
  if (checkbox && !checkbox.checked) {
    checkbox.checked = true;
    updateModelSelection();
  }
  previewStatus.textContent = `已将模型 ${modelId}、对话内容和最大输出令牌数 ${maxOutput} 填入请求表单。`;
  document.querySelector('#compare-form').scrollIntoView({ behavior: 'smooth', block: 'center' });
  promptField.focus({ preventScroll: true });
}

estimateButton.addEventListener('click', async () => {
  let messages;
  try {
    messages = parseConversation();
  } catch (error) {
    previewStatus.textContent = error.message;
    previewStatus.classList.add('error-text');
    return;
  }
  const selected = selectedModelIds();
  if (selected.length === 0) {
    previewStatus.textContent = '请至少选择一个模型进行预估。';
    previewStatus.classList.add('error-text');
    return;
  }
  const maxOutput = Number.parseInt(maxOutputField.value, 10);
  if (!Number.isInteger(maxOutput) || maxOutput < 0) {
    previewStatus.textContent = '请求的输出令牌数必须大于或等于 0。';
    previewStatus.classList.add('error-text');
    return;
  }
  estimateButton.disabled = true;
  previewStatus.classList.remove('error-text');
  previewStatus.textContent = '正在本地估算，不会向模型服务发送请求…';
  try {
    const response = await fetch('/api/request-preview', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ models: selected, messages, max_output: maxOutput }),
    });
    if (!response.ok) throw new Error(`预估请求失败（HTTP ${response.status}）。`);
    const preview = await response.json();
    renderPreview(preview, messages);
    previewStatus.textContent = '预估完成，未向模型服务发送请求。';
  } catch (error) {
    previewStatus.textContent = error.message.startsWith('预估请求失败') ? error.message : '预估失败，请检查输入内容和网络连接后重试。';
    previewStatus.classList.add('error-text');
  } finally {
    estimateButton.disabled = false;
  }
});

imageField.addEventListener('change', async () => {
  const picked = [...imageField.files];
  try {
    const loaded = await Promise.all(picked.map((file) => new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve({ name: file.name, mime_type: file.type || 'application/octet-stream', data: reader.result });
      reader.onerror = () => reject(new Error(`无法读取图片：${file.name}`));
      reader.readAsDataURL(file);
    })));
    images = [...images, ...loaded];
    renderImages();
  } catch (error) {
    runStatus.textContent = error.message.startsWith('无法读取图片') ? error.message : '读取图片失败。';
  }
  imageField.value = '';
});

function renderImages() {
  imageList.replaceChildren();
  imageList.hidden = images.length === 0;
  images.forEach((image, index) => {
    const chip = document.createElement('span');
    chip.className = 'image-chip';
    const name = document.createElement('span');
    name.textContent = image.name;
    const remove = document.createElement('button');
    remove.type = 'button';
    remove.setAttribute('aria-label', `移除图片：${image.name}`);
    remove.textContent = '×';
    remove.addEventListener('click', () => {
      images.splice(index, 1);
      renderImages();
    });
    chip.append(name, remove);
    imageList.append(chip);
  });
}

function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character]);
}

function cost(value) {
  const amount = Number(value);
  return Number.isFinite(amount) ? `USD ${amount.toFixed(6)}` : '—';
}

function renderResult(result, pending = false) {
  const key = result.model;
  let card = [...resultsGrid.querySelectorAll('.result-card')].find((item) => item.dataset.model === key);
  if (!card) {
    card = document.createElement('article');
    card.className = 'result-card';
    card.dataset.model = key;
    resultsGrid.append(card);
  }
  if (pending) {
    card.innerHTML = `<div class="card-head"><div class="card-title-row"><h3 class="card-title">${escapeHTML(result.name || key)}</h3><span class="provider-pill">${escapeHTML(result.provider || '待处理')}</span></div><div class="route-line">${escapeHTML(result.route || key)}</div></div><div class="card-pending">正在运行…</div>`;
    return;
  }
  const usage = result.usage || {};
  const error = result.error || '';
  const responseText = error ? `请求失败：${error}` : (result.response || '模型未返回文本响应。');
  card.innerHTML = `
    <div class="card-head"><div class="card-title-row"><h3 class="card-title">${escapeHTML(result.name || key)}</h3><span class="provider-pill">${escapeHTML(result.provider || '未知')}</span></div><div class="route-line">路由 · ${escapeHTML(result.route || '—')}</div></div>
    <div class="metric-row">
      <div class="metric"><label>延迟</label><strong>${Number.isFinite(Number(result.latency_ms)) ? `${Number(result.latency_ms).toLocaleString()} 毫秒` : '—'}</strong></div>
      <div class="metric"><label>令牌用量</label><strong>${Number(usage.total_tokens || 0).toLocaleString()} <span style="color:#98a198;font-size:9px">（${Number(usage.prompt_tokens || 0)} + ${Number(usage.completion_tokens || 0)}）</span></strong></div>
      <div class="metric"><label>预估费用（USD）</label><strong>${cost(result.estimated_cost_usd)}</strong></div>
    </div>
    <div class="response${error ? ' card-error' : ''}"></div>
    <div class="card-foot"><span>${error ? '错误' : '响应'}</span><button class="copy-button" type="button">复制响应</button></div>`;
  const response = card.querySelector('.response');
  response.textContent = responseText;
  const copyButton = card.querySelector('.copy-button');
  copyButton.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(error ? responseText : (result.response || ''));
      copyButton.textContent = '已复制';
      setTimeout(() => { copyButton.textContent = '复制响应'; }, 1200);
    } catch {
      copyButton.textContent = '无法复制';
    }
  });
}

function appendDelta(modelId, text) {
  let card = [...resultsGrid.querySelectorAll('.result-card')].find((item) => item.dataset.model === modelId);
  if (!card) {
    const model = models.find((item) => item.id === modelId) || {};
    renderResult({ model: modelId, name: model.name || modelId, provider: model.provider, route: model.route }, true);
    card = [...resultsGrid.querySelectorAll('.result-card')].find((item) => item.dataset.model === modelId);
  }
  let response = card.querySelector('.response');
  if (!response) {
    card.querySelector('.card-pending')?.remove();
    response = document.createElement('div');
    response.className = 'response';
    card.append(response);
  }
  response.textContent += text;
}

async function consumeComparison(response, onResult, onDelta) {
  if (!response.body) throw new Error('当前浏览器不支持流式响应。');
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = '';
  let doneEvent = false;
  const handleLine = (line) => {
    if (!line.trim()) return;
    const event = JSON.parse(line);
    if (event.type === 'result' && event.result) onResult(event.result);
    if (event.type === 'delta' && event.model) onDelta(event.model, event.text || '');
    if (event.type === 'done') doneEvent = true;
    if (event.type === 'error') throw new Error(event.error ? `对比失败：${event.error}` : '模型对比失败。');
  };
  while (true) {
    const { value, done } = await reader.read();
    pending += decoder.decode(value || new Uint8Array(), { stream: !done });
    const lines = pending.split('\n');
    pending = lines.pop();
    lines.forEach(handleLine);
    if (done) break;
  }
  if (pending.trim()) handleLine(pending);
  if (!doneEvent) throw new Error('响应数据流在完成前意外结束。');
}

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  const selected = selectedModelIds();
  const prompt = promptField.value.trim();
  if (selected.length < 2 || !prompt) return;
  const requestImages = images.map(({ name, mime_type, data }) => ({ name, mime_type, data }));
  runButton.disabled = true;
  runButton.querySelector('span:first-child').textContent = '正在对比…';
  document.querySelector('.live-dot').classList.add('running');
  runStatus.textContent = `正在并行运行 ${selected.length} 个模型`;
  resultsGrid.replaceChildren();
  const chosenModels = selected.map((id) => models.find((model) => model.id === id)).filter(Boolean);
  chosenModels.forEach((model) => renderResult({ model: model.id, name: model.name, provider: model.provider, route: model.route }, true));
  const received = [];
  lastComparison = { prompt, images: requestImages.map(({ name }) => name), models: selected, results: received, created_at: new Date().toISOString() };
  downloadMarkdown.disabled = true;
  downloadJSON.disabled = true;
  resultSummary.textContent = '正在等待响应…';
  try {
    const response = await fetch('/api/model-compare', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/x-ndjson' },
      body: JSON.stringify({ models: selected, prompt, messages: requestMessages || undefined, max_output: Number.parseInt(requestMaxOutputField.value, 10) || 0, images: requestImages }),
    });
    if (!response.ok) {
      throw new Error(`对比请求失败（HTTP ${response.status}）。`);
    }
    await consumeComparison(response, (result) => {
      received.push(result);
      renderResult(result);
      resultSummary.textContent = `已收到 ${received.length} / ${selected.length} 个响应`;
      runStatus.textContent = `已完成 ${received.length} / ${selected.length} 个模型`;
    }, (model, text) => {
      appendDelta(model, text);
      runStatus.textContent = `正在接收 ${model} 的响应…`;
    });
    const failures = received.filter((result) => result.error).length;
    resultSummary.textContent = `收到 ${received.length} 个响应 · ${failures} 个错误`;
    runStatus.textContent = failures ? '对比完成，但有错误' : '对比完成';
    downloadMarkdown.disabled = received.length === 0;
    downloadJSON.disabled = received.length === 0;
  } catch (error) {
    runStatus.textContent = error.message.startsWith('对比请求失败') || error.message.startsWith('对比失败：') || error.message === '当前浏览器不支持流式响应。' || error.message === '响应数据流在完成前意外结束。' ? error.message : '对比失败，请检查网络连接和模型配置后重试。';
    resultSummary.textContent = '对比未能完成';
    if (received.length) {
      downloadMarkdown.disabled = false;
      downloadJSON.disabled = false;
    } else {
      const note = document.createElement('div');
      note.className = 'empty-state';
      note.innerHTML = '<p></p>';
      note.querySelector('p').textContent = runStatus.textContent;
      resultsGrid.replaceChildren(note);
    }
  } finally {
    runButton.disabled = selectedModelIds().length < 2;
    runButton.querySelector('span:first-child').textContent = '对比响应';
    document.querySelector('.live-dot').classList.remove('running');
  }
});

function download(filename, content, mimeType) {
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob([content], { type: mimeType }));
  link.download = filename;
  link.click();
  URL.revokeObjectURL(link.href);
}

function safeFilename(value) {
  return value.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 44) || '模型对比';
}

downloadJSON.addEventListener('click', () => {
  if (!lastComparison) return;
  download(`${safeFilename(lastComparison.prompt)}.json`, JSON.stringify(lastComparison, null, 2), 'application/json');
});

downloadMarkdown.addEventListener('click', () => {
  if (!lastComparison) return;
  const lines = [`# 模型对比`, '', `**提示词：** ${lastComparison.prompt}`, '', `**模型：** ${lastComparison.models.join(', ')}`, ''];
  for (const result of lastComparison.results) {
    lines.push(`## ${result.name || result.model}`, '', `- 服务提供方：${result.provider || '—'}`, `- 路由：${result.route || '—'}`, `- 延迟：${result.latency_ms ?? '—'} 毫秒`, `- 令牌用量：${result.usage?.total_tokens ?? '—'}（提示词 ${result.usage?.prompt_tokens ?? '—'}，补全 ${result.usage?.completion_tokens ?? '—'}）`, `- 预估费用（美元，USD）：${cost(result.estimated_cost_usd)}`, '');
    if (result.error) lines.push(`**错误：** ${result.error}`, '');
    lines.push('```text', result.response || '', '```', '');
  }
  download(`${safeFilename(lastComparison.prompt)}.md`, lines.join('\n'), 'text/markdown');
});

loadModels();
