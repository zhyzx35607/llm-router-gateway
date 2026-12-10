const modelList = document.querySelector('#model-list');
const modelStatus = document.querySelector('#model-status');
const selectionCount = document.querySelector('#selection-count');
const refreshModelsButton = document.querySelector('#refresh-models');
const playgroundForm = document.querySelector('#playground-form');
const promptInput = document.querySelector('#prompt');
const sendButton = document.querySelector('#send-request');
const requestStatus = document.querySelector('#request-status');
const resultsGrid = document.querySelector('#results-grid');
const resultsNote = document.querySelector('#results-note');

let models = [];
let selectedModelKeys = new Set();
let isRunning = false;

function modelKey(model) {
  return JSON.stringify([model.provider, model.alias]);
}

refreshModelsButton.addEventListener('click', loadModels);
playgroundForm.addEventListener('submit', runComparison);
promptInput.addEventListener('input', updateFormState);
promptInput.addEventListener('keydown', (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault();
    if (!sendButton.disabled) playgroundForm.requestSubmit();
  }
});

loadModels();

async function loadModels() {
  refreshModelsButton.disabled = true;
  modelList.disabled = true;
  modelStatus.className = 'status-line';
  modelStatus.textContent = '正在读取网关模型…';

  try {
    const response = await fetch('/dashboard/api/route-preview');
    const body = await response.json();
    if (!response.ok) throw new Error(body.error || '读取模型列表失败');
    if (!Array.isArray(body.models)) throw new Error('网关返回的模型列表格式不正确');

    const previouslySelected = selectedModelKeys;
    models = body.models.filter((model) => model && typeof model.alias === 'string' && model.alias.trim());
    selectedModelKeys = new Set(models.filter((model) => previouslySelected.has(modelKey(model))).map(modelKey));
    renderModels();
    modelStatus.textContent = models.length ? '已读取 ' + models.length + ' 个模型，可选择 1 至 3 个。' : '当前没有已配置的模型。';
  } catch (error) {
    models = [];
    selectedModelKeys.clear();
    renderModels();
    modelStatus.className = 'status-line error';
    modelStatus.textContent = '无法读取模型列表：' + error.message;
  } finally {
    refreshModelsButton.disabled = false;
    updateFormState();
  }
}

function renderModels() {
  modelList.replaceChildren();
  models.forEach((model) => {
    const label = document.createElement('label');
    const key = modelKey(model);
    label.className = 'model-option' + (selectedModelKeys.has(key) ? ' selected' : '');

    const checkbox = document.createElement('input');
    checkbox.type = 'checkbox';
    checkbox.checked = selectedModelKeys.has(key);
    checkbox.value = key;
    checkbox.setAttribute('aria-label', '选择提供商 ' + (model.provider || '未提供') + ' 的模型 ' + model.alias);
    checkbox.addEventListener('change', () => {
      if (checkbox.checked) {
        if (selectedModelKeys.size >= 3) {
          checkbox.checked = false;
          return;
        }
        selectedModelKeys.add(key);
      } else {
        selectedModelKeys.delete(key);
      }
      renderModels();
      updateFormState();
    });

    const copy = document.createElement('span');
    copy.className = 'model-option-copy';
    const alias = document.createElement('span');
    alias.className = 'model-alias';
    alias.textContent = model.alias;
    const route = document.createElement('span');
    route.className = 'model-route';
    route.textContent = '提供商 ' + (model.provider || '未提供') + ' · 上游模型 ' + (model.upstream_model || '未提供');
    copy.append(alias, route);
    label.append(checkbox, copy);
    modelList.append(label);
  });

  const limitReached = selectedModelKeys.size >= 3;
  modelList.querySelectorAll('input[type="checkbox"]').forEach((checkbox) => {
    checkbox.disabled = limitReached && !checkbox.checked;
  });
  modelList.disabled = models.length === 0 || isRunning;
  selectionCount.textContent = '已选择 ' + selectedModelKeys.size + ' / 3';
}

function updateFormState() {
  if (isRunning) return;
  const hasPrompt = promptInput.value.trim().length > 0;
  sendButton.disabled = selectedModelKeys.size === 0 || !hasPrompt || models.length === 0;
  if (selectedModelKeys.size === 0) {
    requestStatus.textContent = '选择至少一个模型并输入问题';
  } else if (!hasPrompt) {
    requestStatus.textContent = '已选择 ' + selectedModelKeys.size + ' 个模型，请输入问题';
  } else {
    requestStatus.textContent = '将通过网关并发请求 ' + selectedModelKeys.size + ' 个模型';
  }
  requestStatus.className = 'request-status';
}

async function runComparison(event) {
  event.preventDefault();
  if (isRunning || sendButton.disabled) return;

  const prompt = promptInput.value;
  const selectedModels = models.filter((model) => selectedModelKeys.has(modelKey(model)));
  if (selectedModels.length < 1 || selectedModels.length > 3) return;

  isRunning = true;
  refreshModelsButton.disabled = true;
  promptInput.disabled = true;
  modelList.disabled = true;
  sendButton.disabled = true;
  sendButton.textContent = '请求中…';
  requestStatus.className = 'request-status';
  requestStatus.textContent = '正在并发请求 ' + selectedModels.length + ' 个模型…';
  resultsNote.textContent = '正在将同一提示词发送到所选模型。';
  resultsGrid.replaceChildren();

  const resultCards = selectedModels.map(createResultCard);
  resultCards.forEach((result) => resultsGrid.append(result.card));
  const outcomes = await Promise.all(selectedModels.map((model, index) => runModel(model, prompt, resultCards[index])));
  const succeeded = outcomes.filter(Boolean).length;
  const failed = outcomes.length - succeeded;

  isRunning = false;
  refreshModelsButton.disabled = false;
  promptInput.disabled = false;
  renderModels();
  sendButton.textContent = '再次试用';
  updateFormState();
  requestStatus.textContent = failed ? '试用结束：成功 ' + succeeded + ' 个，失败 ' + failed + ' 个。' : '试用完成：' + succeeded + ' 个模型均已返回。';
  resultsNote.textContent = '本次并发请求已结束，可复制各栏完整回答。';
}

function createResultCard(model) {
  const card = document.createElement('article');
  card.className = 'result-card';

  const header = document.createElement('header');
  header.className = 'card-head';
  const heading = document.createElement('h3');
  heading.className = 'card-title';
  heading.textContent = model.alias;
  const provider = document.createElement('span');
  provider.className = 'card-provider';
  provider.textContent = '提供商 ' + (model.provider || '未提供') + ' · 上游模型 ' + (model.upstream_model || '未提供');
  heading.append(provider);
  const status = document.createElement('span');
  status.className = 'card-status';
  status.textContent = '连接中';
  header.append(heading, status);

  const metricGrid = document.createElement('div');
  metricGrid.className = 'metric-grid';
  const firstToken = createMetric('首字等待', '等待文本');
  const totalTime = createMetric('总耗时', '计时中');
  const usage = createMetric('实际用量', '等待模型返回');
  usage.container.classList.add('usage');
  metricGrid.append(firstToken.container, totalTime.container, usage.container);

  const response = document.createElement('div');
  response.className = 'response response-placeholder';
  response.textContent = '等待流式回答…';
  const error = document.createElement('p');
  error.className = 'card-error';
  error.hidden = true;
  const footer = document.createElement('footer');
  footer.className = 'card-foot';
  const copyStatus = document.createElement('span');
  copyStatus.textContent = '回答会随着生成逐段显示';
  const copyButton = document.createElement('button');
  copyButton.className = 'copy-button';
  copyButton.type = 'button';
  copyButton.textContent = '复制回答';
  copyButton.disabled = true;
  copyButton.addEventListener('click', () => copyResponse(response.textContent, copyButton));
  footer.append(copyStatus, copyButton);

  card.append(header, metricGrid, response, error, footer);
  return { card, status, firstToken: firstToken.value, totalTime: totalTime.value, usage: usage.value, response, error, copyButton };
}

function createMetric(label, initialValue) {
  const container = document.createElement('div');
  container.className = 'metric';
  const name = document.createElement('span');
  name.className = 'metric-label';
  name.textContent = label;
  const value = document.createElement('span');
  value.className = 'metric-value';
  value.textContent = initialValue;
  container.append(name, value);
  return { container, value };
}

async function runModel(model, prompt, result) {
  const startedAt = performance.now();
  const updateTotalTime = () => {
    result.totalTime.textContent = formatDuration(performance.now() - startedAt);
  };
  const timer = window.setInterval(updateTotalTime, 100);

  try {
    const response = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'X-Router-Provider': model.provider
      },
      body: JSON.stringify({
        model: model.alias,
        messages: [{ role: 'user', content: prompt }],
        stream: true,
        stream_options: { include_usage: true }
      })
    });

    if (!response.ok) {
      const detail = await response.text();
      throw new Error('网关返回 HTTP ' + response.status + (detail ? '：' + detail.slice(0, 1000) : ''));
    }
    if (!response.body) throw new Error('浏览器无法读取流式响应');

    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    let dataLines = [];
    let hasText = false;

    const dispatchEvent = () => {
      if (dataLines.length === 0) return;
      const data = dataLines.join('\n');
      dataLines = [];
      if (data === '[DONE]') return;

      let chunk;
      try {
        chunk = JSON.parse(data);
      } catch {
        return;
      }

      if (chunk.error) {
        const message = typeof chunk.error === 'string' ? chunk.error : chunk.error.message;
        if (message) throw new Error('模型服务返回错误：' + message);
      }

      if (chunk.usage && typeof chunk.usage === 'object') {
        result.usage.textContent = formatUsage(chunk.usage);
      }
      const delta = chunk.choices && chunk.choices[0] && chunk.choices[0].delta
        ? chunk.choices[0].delta.content
        : '';
      let content = '';
      if (typeof delta === 'string') {
        content = delta;
      } else if (Array.isArray(delta)) {
        for (const part of delta) {
          if (typeof part === 'string') {
            content += part;
            continue;
          }
          if (part && part.type === 'text' && typeof part.text === 'string') {
            content += part.text;
          }
        }
      }
      if (!content) return;

      if (!hasText) {
        hasText = true;
        result.firstToken.textContent = formatDuration(performance.now() - startedAt);
        result.response.textContent = '';
        result.response.classList.remove('response-placeholder');
        result.status.textContent = '正在生成';
      }
      result.response.textContent += content;
      result.copyButton.disabled = false;
      result.response.scrollTop = result.response.scrollHeight;
    };

    const consumeLine = (line) => {
      if (line === '') {
        dispatchEvent();
      } else if (line.startsWith(':')) {
        return;
      } else if (line.startsWith('data:')) {
        let value = line.slice(5);
        if (value.startsWith(' ')) value = value.slice(1);
        dataLines.push(value);
      }
    };

    const consumeAvailableLines = () => {
      while (true) {
        const lineEnd = buffer.search(/[\r\n]/);
        if (lineEnd < 0) return;
        if (buffer[lineEnd] === '\r' && lineEnd === buffer.length - 1) return;
        const delimiterLength = buffer[lineEnd] === '\r' && buffer[lineEnd + 1] === '\n' ? 2 : 1;
        consumeLine(buffer.slice(0, lineEnd));
        buffer = buffer.slice(lineEnd + delimiterLength);
      }
    };

    while (true) {
      const part = await reader.read();
      if (part.done) break;
      buffer += decoder.decode(part.value, { stream: true });
      consumeAvailableLines();
    }
    buffer += decoder.decode();
    if (buffer.length) consumeLine(buffer);
    dispatchEvent();

    if (!hasText) {
      result.response.textContent = '模型服务没有返回文本内容。';
      result.response.classList.add('response-placeholder');
      result.firstToken.textContent = '未返回文本';
    }
    result.status.className = 'card-status complete';
    result.status.textContent = '已完成';
    return true;
  } catch (error) {
    result.status.className = 'card-status failed';
    result.status.textContent = '请求失败';
    result.error.textContent = error.message;
    result.error.hidden = false;
    if (!result.response.textContent || result.response.textContent === '等待流式回答…') {
      result.response.textContent = '未收到回答';
      result.firstToken.textContent = '未返回文本';
    }
    result.response.classList.add('response-placeholder');
    return false;
  } finally {
    window.clearInterval(timer);
    updateTotalTime();
    if (result.usage.textContent === '等待模型返回') result.usage.textContent = '未返回用量';
  }
}

function formatDuration(milliseconds) {
  if (milliseconds < 1000) return Math.round(milliseconds) + ' 毫秒';
  return (milliseconds / 1000).toFixed(2) + ' 秒';
}

function formatUsage(usage) {
  const values = [];
  const input = usage.prompt_tokens ?? usage.input_tokens;
  const output = usage.completion_tokens ?? usage.output_tokens;
  if (Number.isFinite(input)) values.push('输入 ' + input);
  if (Number.isFinite(output)) values.push('输出 ' + output);
  if (Number.isFinite(usage.total_tokens)) values.push('合计 ' + usage.total_tokens);
  return values.length ? values.join(' · ') + ' 令牌' : '模型已返回用量';
}

async function copyResponse(content, button) {
  if (!content) return;
  const originalText = button.textContent;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(content);
      } catch {
        copyWithTemporaryTextarea(content);
      }
    } else {
      copyWithTemporaryTextarea(content);
    }
    button.textContent = '已复制';
  } catch {
    button.textContent = '复制失败';
  }
  window.setTimeout(() => {
    button.textContent = originalText;
  }, 1600);
}

function copyWithTemporaryTextarea(content) {
  const temporaryInput = document.createElement('textarea');
  temporaryInput.value = content;
  temporaryInput.setAttribute('readonly', '');
  temporaryInput.style.position = 'fixed';
  temporaryInput.style.opacity = '0';
  document.body.append(temporaryInput);
  temporaryInput.select();
  const copied = document.execCommand('copy');
  temporaryInput.remove();
  if (!copied) throw new Error('浏览器未能复制文本');
}
