const latencyModelList = document.querySelector('#provider-latency-models');
const latencyModelCount = document.querySelector('#provider-latency-model-count');
const latencyModelStatus = document.querySelector('#provider-latency-model-status');
const latencyForm = document.querySelector('#provider-latency-form');
const latencyPrompt = document.querySelector('#provider-latency-prompt');
const latencyRunButton = document.querySelector('#provider-latency-run');
const latencyRunStatus = document.querySelector('#provider-latency-run-status');
const latencyCopyButton = document.querySelector('#provider-latency-copy');
const latencyResults = document.querySelector('#provider-latency-results');
const latencyResultsSummary = document.querySelector('#provider-latency-results-summary');

let latencyModels = [];
let lastLatencyComparison = null;
let latencyRunning = false;

function selectedLatencyModels() {
  const selectedIDs = new Set([...latencyModelList.querySelectorAll('input:checked')].map((input) => input.value));
  return latencyModels.filter((model) => selectedIDs.has(model.id));
}

function updateLatencyControls() {
  const selectedCount = selectedLatencyModels().length;
  const hasPrompt = Boolean(latencyPrompt.value.trim());
  latencyModelList.querySelectorAll('.provider-latency-model-option').forEach((option) => {
    const checkbox = option.querySelector('input');
    option.classList.toggle('selected', checkbox.checked);
    checkbox.disabled = latencyRunning;
  });
  latencyModelCount.textContent = `${selectedCount} 个已选`;
  latencyRunButton.disabled = latencyRunning || selectedCount < 2 || !hasPrompt;
  latencyPrompt.disabled = latencyRunning;
  latencyRunButton.querySelector('span:first-child').textContent = latencyRunning ? '正在测速…' : '开始测速';
  if (!latencyRunning && latencyModels.length) {
    latencyRunStatus.textContent = selectedCount < 2
      ? '至少选择两个模型并输入问题。'
      : (hasPrompt ? `已选择 ${selectedCount} 个模型，可以开始测速。` : '请输入共同问题。');
  }
}

function createLatencyModelOption(model) {
  const label = document.createElement('label');
  label.className = 'provider-latency-model-option';
  const checkbox = document.createElement('input');
  checkbox.type = 'checkbox';
  checkbox.value = model.id;
  checkbox.addEventListener('change', updateLatencyControls);
  const copy = document.createElement('span');
  copy.className = 'provider-latency-model-copy';
  const name = document.createElement('span');
  name.className = 'provider-latency-model-name';
  name.textContent = model.name || model.id;
  const details = document.createElement('span');
  details.className = 'provider-latency-model-details';
  details.textContent = [model.provider, model.alias || model.id, model.upstream_model].filter(Boolean).join(' · ');
  copy.append(name, details);
  label.append(checkbox, copy);
  return label;
}

async function loadLatencyModels() {
  try {
    const response = await fetch('/dashboard/api/provider-latency/models', { headers: { Accept: 'application/json' } });
    const raw = await response.text();
    let payload = {};
    try { payload = raw ? JSON.parse(raw) : {}; } catch { /* HTTP details are shown below. */ }
    if (!response.ok) throw new Error(payload.error || raw || `网关返回 ${response.status}`);
    latencyModels = Array.isArray(payload.models) ? payload.models.filter((model) => model && model.id) : [];
    latencyModelList.replaceChildren();
    if (!latencyModels.length) {
      latencyModelCount.textContent = '暂无模型';
      latencyModelStatus.textContent = '网关尚未配置可用模型。';
      latencyModelStatus.classList.add('error');
      latencyRunStatus.textContent = '请先在网关配置中添加模型。';
      return;
    }
    latencyModels.forEach((model) => latencyModelList.append(createLatencyModelOption(model)));
    latencyModelStatus.textContent = '所有模型都会收到相同的问题。每项测量均来自一次真实网关请求。';
    latencyModelStatus.classList.remove('error');
    updateLatencyControls();
  } catch (error) {
    latencyModelList.replaceChildren();
    latencyModelCount.textContent = '加载失败';
    latencyModelStatus.textContent = error instanceof TypeError ? '无法连接网关，请检查服务后重试。' : (error.message || '无法读取已配置模型。');
    latencyModelStatus.classList.add('error');
    latencyRunStatus.textContent = '无法读取模型，请检查网关后刷新页面。';
    latencyRunButton.disabled = true;
  }
}

function metricValue(result, keys) {
  for (const key of keys) {
    const value = result[key];
    if (value !== undefined && value !== null && value !== '' && Number.isFinite(Number(value))) return Number(value);
  }
  return null;
}

function formatMilliseconds(value) {
  return value === null ? '—' : `${new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 }).format(value)} 毫秒`;
}

function normalizedLatencyResult(model, result = {}) {
  return {
    ...result,
    model_id: result.model_id || model.id,
    name: result.name || model.name || result.model_id || model.id,
    provider: result.provider || model.provider || '',
    ttft_ms: metricValue(result, ['ttft_ms', 'first_token_ms', 'time_to_first_token_ms']),
    total_ms: metricValue(result, ['total_ms', 'latency_ms', 'total_latency_ms']),
    status_code: metricValue(result, ['status_code', 'http_status']),
    status: result.status || '',
    content: result.content ?? result.response ?? result.text ?? '',
    error: result.error || '',
  };
}

function resultFailed(result) {
  const status = String(result.status || '').toLowerCase();
  return Boolean(result.error) || (result.status_code !== null && result.status_code >= 400) || ['error', 'failed', 'failure'].includes(status);
}

function latencyStatusLabel(result) {
  if (result.status_code !== null) return `${resultFailed(result) ? '失败' : '成功'} · HTTP ${result.status_code}`;
  return resultFailed(result) ? '失败' : (result.status || '完成');
}

function createLatencyResultCard(result) {
  const failed = resultFailed(result);
  const card = document.createElement('article');
  card.className = `provider-latency-card${failed ? ' failed' : ''}`;
  const heading = document.createElement('div');
  heading.className = 'provider-latency-card-heading';
  const modelCopy = document.createElement('div');
  modelCopy.className = 'provider-latency-model-heading-copy';
  const name = document.createElement('div');
  name.className = 'provider-latency-model-title';
  name.textContent = result.name;
  const subtitle = document.createElement('div');
  subtitle.className = 'provider-latency-model-subtitle';
  subtitle.textContent = [result.provider, result.model_id].filter(Boolean).join(' · ');
  modelCopy.append(name, subtitle);
  const status = document.createElement('span');
  status.className = `provider-latency-result-status${failed ? ' failed' : ''}`;
  status.textContent = latencyStatusLabel(result);
  heading.append(modelCopy, status);

  const metrics = document.createElement('div');
  metrics.className = 'provider-latency-metrics';
  for (const [label, value] of [['首字延迟', result.ttft_ms], ['总耗时', result.total_ms]]) {
    const metric = document.createElement('div');
    metric.className = 'provider-latency-metric';
    const metricLabel = document.createElement('div');
    metricLabel.className = 'provider-latency-metric-label';
    metricLabel.textContent = label;
    const metricValueElement = document.createElement('div');
    metricValueElement.className = 'provider-latency-metric-value';
    metricValueElement.textContent = formatMilliseconds(value);
    metric.append(metricLabel, metricValueElement);
    metrics.append(metric);
  }
  card.append(heading, metrics);
  if (result.error) {
    const error = document.createElement('pre');
    error.className = 'provider-latency-error';
    error.textContent = result.error;
    card.append(error);
  }
  const content = document.createElement('pre');
  content.className = `provider-latency-content${result.content ? '' : ' empty'}`;
  content.textContent = result.content || '模型未返回文本内容。';
  card.append(content);
  return card;
}

function renderLatencyResults(results) {
  latencyResults.replaceChildren();
  if (!results.length) {
    const empty = document.createElement('div');
    empty.className = 'provider-latency-empty';
    empty.textContent = '网关没有返回测量结果。';
    latencyResults.append(empty);
    return;
  }
  results.forEach((result) => latencyResults.append(createLatencyResultCard(result)));
}

function copyLatencyText(text) {
  if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(text);
  const temporary = document.createElement('textarea');
  temporary.value = text;
  temporary.setAttribute('readonly', '');
  temporary.style.position = 'fixed';
  temporary.style.opacity = '0';
  document.body.append(temporary);
  temporary.select();
  const copied = document.execCommand('copy');
  temporary.remove();
  return copied ? Promise.resolve() : Promise.reject(new Error('复制失败'));
}

function latencyCopyContent(comparison) {
  const lines = ['模型响应速度对比', `问题：${comparison.prompt}`, ''];
  for (const result of comparison.results) {
    lines.push(
      `模型：${result.name}（${result.model_id}）`,
      `状态：${latencyStatusLabel(result)}`,
      `首字延迟：${formatMilliseconds(result.ttft_ms)}`,
      `总耗时：${formatMilliseconds(result.total_ms)}`,
      result.error ? `错误：${result.error}` : '返回内容：',
      result.content || '',
      '',
    );
  }
  return lines.join('\n');
}

latencyPrompt.addEventListener('input', updateLatencyControls);
latencyForm.addEventListener('submit', async (event) => {
  event.preventDefault();
  const models = selectedLatencyModels();
  const prompt = latencyPrompt.value.trim();
  if (models.length < 2 || !prompt || latencyRunning) return;
  latencyRunning = true;
  latencyCopyButton.disabled = true;
  latencyRunStatus.textContent = '正在通过网关请求所选模型…';
  latencyResultsSummary.textContent = `正在请求 ${models.length} 个模型。`;
  renderLatencyResults(models.map((model) => normalizedLatencyResult(model, { status: '请求中' })));
  updateLatencyControls();
  try {
    const response = await fetch('/dashboard/api/provider-latency/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ model_ids: models.map((model) => model.id), prompt }),
    });
    const raw = await response.text();
    let payload = {};
    try { payload = raw ? JSON.parse(raw) : {}; } catch { /* Use the response text as the error detail. */ }
    if (!response.ok) throw new Error(payload.error || raw || `网关返回 ${response.status}`);
    const byID = new Map(models.map((model) => [model.id, model]));
    const results = (Array.isArray(payload.results) ? payload.results : []).map((result) => {
      const model = byID.get(result.model_id) || { id: result.model_id || 'unknown' };
      return normalizedLatencyResult(model, result);
    });
    lastLatencyComparison = { prompt, results };
    renderLatencyResults(results);
    const failures = results.filter(resultFailed).length;
    latencyResultsSummary.textContent = `${results.length} 个模型已完成${failures ? `，${failures} 个请求失败` : ''}。`;
    latencyRunStatus.textContent = failures ? '测速完成，部分请求失败。' : '测速完成。';
    latencyRunStatus.classList.toggle('error', failures > 0);
    latencyCopyButton.disabled = !results.length;
  } catch (error) {
    const message = error instanceof TypeError ? '无法连接网关，请检查服务后重试。' : (error.message || '请求失败');
    const results = models.map((model) => normalizedLatencyResult(model, { status: '失败', error: message }));
    lastLatencyComparison = { prompt, results };
    renderLatencyResults(results);
    latencyResultsSummary.textContent = '测速请求失败。';
    latencyRunStatus.textContent = message;
    latencyRunStatus.classList.add('error');
    latencyCopyButton.disabled = false;
  } finally {
    latencyRunning = false;
    updateLatencyControls();
  }
});

latencyCopyButton.addEventListener('click', async () => {
  if (!lastLatencyComparison) return;
  try {
    await copyLatencyText(latencyCopyContent(lastLatencyComparison));
    latencyCopyButton.textContent = '已复制';
    window.setTimeout(() => { latencyCopyButton.textContent = '复制对比结果'; }, 1400);
  } catch {
    latencyResultsSummary.textContent = '复制失败，请检查浏览器剪贴板权限。';
  }
});

loadLatencyModels();
