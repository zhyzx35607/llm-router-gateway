const compareModelList = document.querySelector('#compare-models');
const compareModelCount = document.querySelector('#compare-model-count');
const compareModelStatus = document.querySelector('#compare-model-status');
const compareForm = document.querySelector('#model-compare-form');
const comparePrompt = document.querySelector('#compare-prompt');
const compareSystemPrompt = document.querySelector('#compare-system-prompt');
const compareRunButton = document.querySelector('#compare-run');
const compareRunStatus = document.querySelector('#compare-run-status');
const compareResults = document.querySelector('#compare-results');
const compareResultsSummary = document.querySelector('#compare-results-summary');
const compareSnapshot = document.querySelector('#compare-snapshot');
const compareExportButton = document.querySelector('#compare-export-markdown');

let compareModels = [];
let lastComparison = null;
let comparisonRunning = false;

function selectedCompareModels() {
  const selectedIDs = new Set([...compareModelList.querySelectorAll('input:checked')].map((input) => input.value));
  return compareModels.filter((model) => selectedIDs.has(model.id));
}

function updateCompareControls() {
  const selected = selectedCompareModels().length;
  const hasPrompt = Boolean(comparePrompt.value.trim());
  compareModelList.querySelectorAll('.compare-model-option').forEach((option) => {
    const checkbox = option.querySelector('input');
    option.classList.toggle('selected', checkbox.checked);
    checkbox.disabled = comparisonRunning || (!checkbox.checked && selected >= 3);
  });
  compareModelCount.textContent = `${selected} / 3 个已选`;
  compareRunButton.disabled = comparisonRunning || selected < 2 || !hasPrompt;
  comparePrompt.disabled = comparisonRunning;
  compareSystemPrompt.disabled = comparisonRunning;
  compareRunButton.querySelector('span:first-child').textContent = comparisonRunning ? '正在对照…' : '开始对照';
  if (!comparisonRunning && compareModels.length) {
    compareRunStatus.textContent = selected < 2
      ? '至少选择两个模型并输入问题。'
      : (selected >= 3 ? '已选满三个模型，可提交问题。' : `已选择 ${selected} 个模型。`);
  }
}

function createCompareModelOption(model) {
  const label = document.createElement('label');
  label.className = 'compare-model-option';
  const checkbox = document.createElement('input');
  checkbox.type = 'checkbox';
  checkbox.value = model.id;
  checkbox.addEventListener('change', updateCompareControls);
  const copy = document.createElement('span');
  copy.className = 'compare-model-copy';
  const name = document.createElement('span');
  name.className = 'compare-model-name';
  name.textContent = model.name || model.id;
  const details = document.createElement('span');
  details.className = 'compare-model-details';
  details.textContent = [model.provider, model.alias || model.id, model.upstream_model].filter(Boolean).join(' · ');
  copy.append(name, details);
  const mark = document.createElement('span');
  mark.className = 'compare-model-check';
  mark.setAttribute('aria-hidden', 'true');
  mark.textContent = '✓';
  label.append(checkbox, copy, mark);
  return label;
}

async function loadCompareModels() {
  try {
    const result = await fetch('/dashboard/api/model-compare/models', { headers: { Accept: 'application/json' } });
    const raw = await result.text();
    let payload = {};
    try { payload = raw ? JSON.parse(raw) : {}; } catch { /* Keep the HTTP detail below. */ }
    if (!result.ok) throw new Error(payload.error || raw || `网关返回 ${result.status}`);
    compareModels = Array.isArray(payload.models) ? payload.models.filter((model) => model && model.id) : [];
    compareModelList.replaceChildren();
    if (!compareModels.length) {
      compareModelCount.textContent = '暂无模型';
      compareModelStatus.textContent = '网关尚未配置可用模型。';
      compareModelStatus.classList.add('error');
      compareRunStatus.textContent = '请先在网关配置中添加模型。';
      return;
    }
    compareModels.forEach((model) => compareModelList.append(createCompareModelOption(model)));
    compareModelStatus.textContent = '每个模型都会收到相同的问题和系统提示。';
    compareModelStatus.classList.remove('error');
    updateCompareControls();
  } catch (error) {
    compareModelList.replaceChildren();
    compareModelCount.textContent = '加载失败';
    compareModelStatus.textContent = error instanceof TypeError ? '无法连接网关，请检查服务后重试。' : (error.message || '无法读取已配置模型。');
    compareModelStatus.classList.add('error');
    compareRunStatus.textContent = '无法读取模型，请检查网关后刷新页面。';
    compareRunButton.disabled = true;
  }
}

function modelDisplayName(model, result = {}) {
  return result.name || model.name || result.model_id || model.id;
}

function makeResultCard(model) {
  const card = document.createElement('article');
  card.className = 'compare-result-card is-pending';
  card.dataset.modelId = model.id;
  const heading = document.createElement('div');
  heading.className = 'compare-result-card-heading';
  const identity = document.createElement('div');
  identity.className = 'compare-result-identity';
  const name = document.createElement('h4');
  name.className = 'compare-result-name';
  name.textContent = model.name || model.id;
  const actualModel = document.createElement('span');
  actualModel.className = 'compare-result-model';
  actualModel.textContent = [model.provider, model.alias || model.id, model.upstream_model].filter(Boolean).join(' · ');
  identity.append(name, actualModel);
  const status = document.createElement('span');
  status.className = 'compare-result-status pending';
  status.textContent = '等待回答';
  heading.append(identity, status);

  const meta = document.createElement('div');
  meta.className = 'compare-result-meta';
  const latency = document.createElement('span');
  latency.className = 'compare-result-latency';
  latency.textContent = '耗时 —';
  meta.append(latency);

  const error = document.createElement('p');
  error.className = 'compare-result-error';
  error.hidden = true;
  const response = document.createElement('pre');
  response.className = 'compare-result-response';
  response.textContent = '等待模型返回回答…';
  const actions = document.createElement('div');
  actions.className = 'compare-result-actions';
  const copy = document.createElement('button');
  copy.className = 'text-button compare-copy-button';
  copy.type = 'button';
  copy.disabled = true;
  copy.textContent = '复制回答';
  copy.addEventListener('click', () => copyCompareAnswer(card, copy));
  actions.append(copy);

  card.append(heading, meta, error, response, actions);
  compareResults.append(card);
  return card;
}

async function copyCompareAnswer(card, button) {
  const response = card.querySelector('.compare-result-response').textContent;
  try {
    await navigator.clipboard.writeText(response);
    button.textContent = '已复制';
  } catch {
    button.textContent = '复制失败';
  }
  window.setTimeout(() => { button.textContent = '复制回答'; }, 1500);
}

function setCompareCardResult(card, model, result, elapsedMS) {
  const errorText = result.error || '';
  const failed = Boolean(errorText);
  const response = typeof result.response === 'string' ? result.response : '';
  const latencyMS = Number.isFinite(Number(result.latency_ms)) ? Number(result.latency_ms) : Math.round(elapsedMS);
  const status = card.querySelector('.compare-result-status');
  const latency = card.querySelector('.compare-result-latency');
  const modelDetails = card.querySelector('.compare-result-model');
  const error = card.querySelector('.compare-result-error');
  const content = card.querySelector('.compare-result-response');
  const copy = card.querySelector('.compare-copy-button');
  const actualName = modelDisplayName(model, result);
  const actualDetails = [result.provider || model.provider, result.alias || result.model_id || model.alias || model.id].filter(Boolean);
  if (result.upstream_model || model.upstream_model) actualDetails.push(result.upstream_model || model.upstream_model);
  card.querySelector('.compare-result-name').textContent = actualName;
  modelDetails.textContent = actualDetails.join(' · ');
  latency.textContent = `耗时 ${latencyMS.toLocaleString()} 毫秒`;
  card.classList.toggle('is-error', failed);
  card.classList.remove('is-pending');
  status.className = `compare-result-status ${failed ? 'failed' : 'complete'}`;
  status.textContent = failed ? '调用失败' : '已完成';
  error.hidden = !failed;
  error.textContent = failed ? errorText : '';
  content.textContent = response || (failed ? '该模型未返回回答。' : '模型返回了空回答。');
  content.classList.toggle('is-placeholder', !response);
  copy.disabled = failed || !response;
  return {
    ...result,
    model_id: result.model_id || model.id,
    name: actualName,
    provider: result.provider || model.provider,
    alias: result.alias || model.alias || model.id,
    upstream_model: result.upstream_model || model.upstream_model,
    response,
    latency_ms: latencyMS,
    error: errorText,
  };
}

async function requestCompareModel(model, prompt, systemPrompt, card) {
  const startedAt = performance.now();
  card.querySelector('.compare-result-status').textContent = '正在生成';
  card.querySelector('.compare-result-status').classList.add('running');
  try {
    const response = await fetch('/dashboard/api/model-compare/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ model_id: model.id, prompt, system_prompt: systemPrompt }),
    });
    const raw = await response.text();
    let payload = {};
    try { payload = raw ? JSON.parse(raw) : {}; } catch { /* Use the response text as the error detail. */ }
    if (!response.ok) throw new Error(payload.error || raw || `网关返回 ${response.status}`);
    return setCompareCardResult(card, model, payload, performance.now() - startedAt);
  } catch (error) {
    const message = error instanceof TypeError ? '无法连接网关，请检查服务后重试。' : (error.message || '请求失败');
    return setCompareCardResult(card, model, { model_id: model.id, error: message }, performance.now() - startedAt);
  }
}

function markdownFence(value) {
  const fences = String(value || '').match(/`+/g) || [];
  const longest = fences.reduce((maximum, fence) => Math.max(maximum, fence.length), 0);
  return '`'.repeat(Math.max(3, longest + 1));
}

function markdownContent(comparison) {
  const lines = [
    '# 模型对照结果',
    '',
    `- 导出时间：${comparison.createdAt}`,
    '',
    '## 问题',
    '',
    markdownFence(comparison.prompt),
    comparison.prompt,
    markdownFence(comparison.prompt),
    '',
  ];
  if (comparison.systemPrompt) {
    const fence = markdownFence(comparison.systemPrompt);
    lines.push('## 系统提示', '', fence, comparison.systemPrompt, fence, '');
  }
  for (const result of comparison.results) {
    const details = [result.provider, result.alias || result.model_id, result.upstream_model].filter(Boolean).join(' · ');
    lines.push(`## ${result.name || result.model_id}`, '', `- 模型：${details || result.model_id}`, `- 耗时：${result.latency_ms ?? '—'} 毫秒`);
    if (result.error) {
      lines.push(`- 状态：调用失败`, '', '错误信息：', '', markdownFence(result.error), result.error, markdownFence(result.error), '');
      continue;
    }
    lines.push('', '回答：', '', markdownFence(result.response), result.response || '（空回答）', markdownFence(result.response), '');
  }
  return lines.join('\n');
}

function saveCompareMarkdown() {
  if (!lastComparison) return;
  const blob = new Blob([markdownContent(lastComparison)], { type: 'text/markdown;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = '模型对照.md';
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

compareForm.addEventListener('submit', async (event) => {
  event.preventDefault();
  const selected = selectedCompareModels();
  const prompt = comparePrompt.value.trim();
  const systemPrompt = compareSystemPrompt.value.trim();
  if (selected.length < 2 || selected.length > 3 || !prompt || comparisonRunning) return;

  comparisonRunning = true;
  lastComparison = null;
  compareExportButton.disabled = true;
  compareSnapshot.hidden = true;
  compareSnapshot.textContent = '';
  compareRunStatus.textContent = `正在同时请求 ${selected.length} 个模型…`;
  compareRunStatus.classList.remove('error');
  compareResultsSummary.textContent = '回答会在各自完成后显示。';
  compareResults.replaceChildren();
  const cards = selected.map((model) => [model, makeResultCard(model)]);
  updateCompareControls();

  const results = await Promise.all(cards.map(([model, card]) => requestCompareModel(model, prompt, systemPrompt, card)));
  const failures = results.filter((result) => result.error).length;
  lastComparison = { prompt, systemPrompt, createdAt: new Date().toLocaleString('zh-CN'), results };
  const snapshotLines = [`本次问题：\n${prompt}`];
  if (systemPrompt) snapshotLines.push(`系统提示：\n${systemPrompt}`);
  snapshotLines.push(`所选模型：${results.map((result) => `${result.provider} · ${result.alias || result.model_id}（${result.upstream_model || '上游名称未知'}）`).join('、')}`);
  compareSnapshot.textContent = snapshotLines.join('\n\n');
  compareSnapshot.hidden = false;
  compareExportButton.disabled = results.length === 0;
  compareResultsSummary.textContent = failures
    ? `${results.length - failures} 个回答已完成，${failures} 个调用失败。`
    : `${results.length} 个回答均已完成。`;
  compareRunStatus.textContent = failures ? '对照已完成，部分模型调用失败。' : '所有模型均已完成回答。';
  comparisonRunning = false;
  updateCompareControls();
});

comparePrompt.addEventListener('input', updateCompareControls);
compareExportButton.addEventListener('click', saveCompareMarkdown);
loadCompareModels();
