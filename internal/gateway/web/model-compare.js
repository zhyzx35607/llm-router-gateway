const compareModelList = document.querySelector('#compare-models');
const compareModelCount = document.querySelector('#compare-model-count');
const compareModelStatus = document.querySelector('#compare-model-status');
const compareForm = document.querySelector('#model-compare-form');
const comparePrompt = document.querySelector('#compare-prompt');
const compareSystemPrompt = document.querySelector('#compare-system-prompt');
const compareFollowupForm = document.querySelector('#compare-followup-form');
const compareFollowupPrompt = document.querySelector('#compare-followup-prompt');
const compareFollowupRunButton = document.querySelector('#compare-followup-run');
const compareFollowupStatus = document.querySelector('#compare-followup-status');
const compareTurns = document.querySelector('#compare-turns');
const compareRunButton = document.querySelector('#compare-run');
const compareRunStatus = document.querySelector('#compare-run-status');
const compareResults = document.querySelector('#compare-results');
const compareResultsSummary = document.querySelector('#compare-results-summary');
const compareSnapshot = document.querySelector('#compare-snapshot');
const compareExportButton = document.querySelector('#compare-export-markdown');
const compareExportCSVButton = document.querySelector('#compare-export-csv');
const compareHistorySelect = document.querySelector('#compare-history-select');
const compareHistoryOpenButton = document.querySelector('#compare-history-open');
const compareHistorySaveButton = document.querySelector('#compare-history-save');
const compareHistoryDeleteButton = document.querySelector('#compare-history-delete');
const compareHistoryStatus = document.querySelector('#compare-history-status');
const compareConfirmation = document.querySelector('#compare-confirmation');
const compareConfirmationPrompt = document.querySelector('#compare-confirmation-prompt');
const compareConfirmationSystemWrap = document.querySelector('#compare-confirmation-system-wrap');
const compareConfirmationSystem = document.querySelector('#compare-confirmation-system');
const compareConfirmationModels = document.querySelector('#compare-confirmation-models');
const compareConfirmationCancel = document.querySelector('#compare-confirmation-cancel');
const compareConfirmationSubmit = document.querySelector('#compare-confirmation-submit');
const modelComparePlaygroundStatus = document.querySelector('#playground-compare-status');

let compareModels = [];
let lastComparison = null;
let comparisonHistory = [];
let comparisonRunning = false;
let pendingComparison = null;
const compareHistoryStorageKey = 'llm-router-gateway.model-compare.history.v1';
const compareRequestTimeoutMS = 60_000;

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
    checkbox.disabled = comparisonRunning || (!checkbox.checked && selected >= 2);
  });
  compareModelCount.textContent = `${selected} / 2 个已选`;
  compareRunButton.disabled = comparisonRunning || selected !== 2 || !hasPrompt;
  comparePrompt.disabled = comparisonRunning;
  compareSystemPrompt.disabled = comparisonRunning;
  if (compareFollowupPrompt && compareFollowupRunButton) {
    const canFollowup = Boolean(lastComparison);
    compareFollowupPrompt.disabled = comparisonRunning || !canFollowup;
    compareFollowupRunButton.disabled = comparisonRunning || !canFollowup || !compareFollowupPrompt.value.trim();
    if (compareFollowupStatus && !comparisonRunning) {
      compareFollowupStatus.textContent = canFollowup ? '追问会分别发送给这两个模型。' : '完成一轮对照后可以继续追问。';
      compareFollowupStatus.classList.remove('error');
    }
  }
  compareRunButton.querySelector('span:first-child').textContent = comparisonRunning ? '正在对照…' : '开始对照';
  if (!comparisonRunning && compareModels.length) {
    compareRunStatus.textContent = selected < 2
      ? '至少选择两个模型并输入问题。'
      : (selected > 2 ? '最多选择两个模型。' : '已选择两个模型，可提交问题。');
  }
  updateCompareHistoryControls();
}

function updateCompareHistoryControls() {
  const hasSelectedRecord = comparisonHistory.some((record) => record.id === compareHistorySelect.value);
  compareHistorySelect.disabled = comparisonHistory.length === 0;
  compareHistoryOpenButton.disabled = !hasSelectedRecord || comparisonRunning;
  compareHistoryDeleteButton.disabled = !hasSelectedRecord || comparisonRunning;
  compareHistorySaveButton.disabled = !lastComparison || comparisonRunning;
}

function invalidateComparison() {
  if (!lastComparison) return;
  lastComparison = null;
  compareResults.replaceChildren();
  clearPreviousComparisonTurns();
  compareResultsSummary.textContent = '请求或模型已更改，请重新执行对照。';
  compareSnapshot.hidden = true;
  compareSnapshot.textContent = '';
  compareExportButton.disabled = true;
  compareExportCSVButton.disabled = true;
  updateCompareControls();
  compareRunStatus.textContent = '请求或模型已更改；旧结果已失效，请重新执行对照。';
}

function handleCompareEdit() {
  updateCompareControls();
  invalidateComparison();
}

function setPlaygroundCompareStatus(message, isError = false) {
  modelComparePlaygroundStatus.textContent = message;
  modelComparePlaygroundStatus.classList.toggle('error', isError);
}

function showCompareConfirmation(prompt, systemPrompt, source) {
  const selected = selectedCompareModels();
  if (selected.length !== 2) {
    const message = '请先在模型对照区选择两个模型，再发起对照。';
    compareRunStatus.textContent = message;
    compareRunStatus.classList.add('error');
    if (source === 'playground') {
      setPlaygroundCompareStatus(message, true);
      document.querySelector('#model-compare').scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
    return;
  }
  if (!prompt.trim()) {
    const message = '请先输入共同问题，再发起对照。';
    compareRunStatus.textContent = message;
    compareRunStatus.classList.add('error');
    if (source === 'playground') setPlaygroundCompareStatus(message, true);
    comparePrompt.focus();
    return;
  }

  pendingComparison = {
    models: [...selected],
    prompt: prompt.trim(),
    systemPrompt: systemPrompt.trim(),
    source,
  };
  compareConfirmationPrompt.textContent = pendingComparison.prompt;
  compareConfirmationSystem.textContent = pendingComparison.systemPrompt;
  compareConfirmationSystemWrap.hidden = !pendingComparison.systemPrompt;
  compareConfirmationModels.replaceChildren();
  pendingComparison.models.forEach((model) => {
    const item = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'compare-confirmation-model-name';
    name.textContent = model.name || model.alias || model.id;
    const details = document.createElement('span');
    details.className = 'compare-confirmation-model-details';
    details.textContent = [model.provider || '服务商未知', model.alias || model.id, model.upstream_model || '上游模型未知'].join(' · ');
    item.append(name, details);
    compareConfirmationModels.append(item);
  });
  compareConfirmationSubmit.disabled = false;
  compareRunStatus.classList.remove('error');
  compareConfirmation.showModal();
}

function renderCompareHistory(selectedID = '') {
  compareHistorySelect.replaceChildren();
  if (!comparisonHistory.length) {
    const empty = document.createElement('option');
    empty.value = '';
    empty.textContent = '暂无本地记录';
    compareHistorySelect.append(empty);
  } else {
    comparisonHistory.forEach((record) => {
      const option = document.createElement('option');
      option.value = record.id;
      const promptSummary = String(record.prompt || '').replace(/\s+/g, ' ').slice(0, 42);
      option.textContent = `${record.createdAt || '未记录时间'} · ${promptSummary || '无问题文本'}`;
      compareHistorySelect.append(option);
    });
    compareHistorySelect.value = comparisonHistory.some((record) => record.id === selectedID)
      ? selectedID
      : comparisonHistory[0].id;
  }
  updateCompareHistoryControls();
}

function persistCompareHistory() {
  try {
    localStorage.setItem(compareHistoryStorageKey, JSON.stringify(comparisonHistory.slice(0, 20)));
    return true;
  } catch {
    compareHistoryStatus.textContent = '无法保存到浏览器本地存储；请检查浏览器存储空间或隐私设置。';
    compareHistoryStatus.classList.add('error');
    return false;
  }
}

function saveComparisonHistory(comparison) {
  if (!comparison.id) comparison.id = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  comparisonHistory = [comparison, ...comparisonHistory.filter((record) => record.id !== comparison.id)].slice(0, 20);
  const saved = persistCompareHistory();
  renderCompareHistory(comparison.id);
  if (saved) {
    compareHistoryStatus.textContent = '本地记录已保存到当前浏览器；其他浏览器或设备无法访问。';
    compareHistoryStatus.classList.remove('error');
  }
  return saved;
}

function readComparisonHistory() {
  try {
    const stored = JSON.parse(localStorage.getItem(compareHistoryStorageKey) || '[]');
    comparisonHistory = Array.isArray(stored)
      ? stored.filter((record) => record && typeof record.id === 'string' && Array.isArray(record.results))
      : [];
  } catch {
    comparisonHistory = [];
    compareHistoryStatus.textContent = '无法读取本地记录；浏览器本地存储不可用或记录格式无效。';
    compareHistoryStatus.classList.add('error');
  }
  renderCompareHistory();
}

function createCompareModelOption(model) {
  const label = document.createElement('label');
  label.className = 'compare-model-option';
  const checkbox = document.createElement('input');
  checkbox.type = 'checkbox';
  checkbox.value = model.id;
  checkbox.addEventListener('change', handleCompareEdit);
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

function reportedNumber(value) {
  return value !== undefined && value !== null && value !== '' && Number.isFinite(Number(value))
    ? Number(value)
    : null;
}

function formatReportedCost(value) {
  const amount = reportedNumber(value);
  return amount === null
    ? null
    : `${new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 8 }).format(amount)} USD`;
}

function compareResultStatus(result) {
  return ['pending', 'running', 'failed', 'completed'].includes(result.status)
    ? result.status
    : (result.error ? 'failed' : 'completed');
}

function compareStatusLabel(status) {
  return {
    pending: '等待回答',
    running: '正在生成',
    failed: '调用失败',
    completed: '已完成',
  }[status];
}

function updateComparisonSummary(comparison) {
  const counts = { pending: 0, running: 0, failed: 0, completed: 0 };
  comparison.results.forEach((result) => { counts[compareResultStatus(result)] += 1; });
  const summary = [
    [counts.completed, '个回答已完成'],
    [counts.failed, '个调用失败'],
    [counts.running, '个正在生成'],
    [counts.pending, '个等待回答'],
  ].filter(([count]) => count > 0).map(([count, label]) => `${count} ${label}`);
  compareResultsSummary.textContent = summary.length ? `${summary.join('，')}。` : '暂无模型结果。';
}

function comparisonTurns(comparison) {
  if (Array.isArray(comparison.turns) && comparison.turns.length) return comparison.turns;
  return [{ prompt: comparison.prompt || '', results: comparison.results || [] }];
}

function comparisonLatestResults(comparison) {
  const turns = comparisonTurns(comparison);
  return Array.isArray(comparison.results) ? comparison.results : (turns[turns.length - 1]?.results || []);
}

function clearPreviousComparisonTurns() {
  compareTurns?.querySelectorAll('.compare-turn-history').forEach((turn) => turn.remove());
}

function modelForCompareResult(result) {
  return compareModels.find((candidate) => candidate.id === result.model_id) || {
    id: result.model_id || result.alias || 'unknown',
    name: result.name || result.model_id,
    provider: result.provider,
    alias: result.alias,
    upstream_model: result.upstream_model,
  };
}

function renderPreviousComparisonTurns(comparison) {
  if (!compareTurns) return;
  clearPreviousComparisonTurns();
  const turns = comparisonTurns(comparison);
  const currentTurn = compareResults.closest('.compare-turn');
  const currentHeading = currentTurn?.querySelector('.compare-results-heading .eyebrow');
  if (currentHeading) currentHeading.textContent = `第 ${turns.length} 轮`;
  turns.slice(0, -1).forEach((turn, index) => {
    const section = document.createElement('section');
    section.className = 'compare-turn compare-turn-history';
    const heading = document.createElement('div');
    heading.className = 'compare-results-heading';
    const headingCopy = document.createElement('div');
    const eyebrow = document.createElement('p');
    eyebrow.className = 'eyebrow';
    eyebrow.textContent = `第 ${index + 1} 轮`;
    const title = document.createElement('h3');
    title.textContent = '模型回答';
    headingCopy.append(eyebrow, title);
    heading.append(headingCopy);
    const prompt = document.createElement('pre');
    prompt.className = 'compare-snapshot compare-turn-prompt';
    prompt.textContent = turn.prompt || '';
    const results = document.createElement('div');
    results.className = 'compare-results compare-turn-results';
    section.append(heading, prompt, results);
    compareTurns.insertBefore(section, currentTurn);
    (turn.results || []).forEach((result) => {
      const model = modelForCompareResult(result);
      const card = makeResultCard(model, results);
      setCompareCardResult(card, model, result, null);
    });
  });
}

function updateLiveComparisonResult(result) {
  if (!lastComparison) return;
  const index = lastComparison.results.findIndex((candidate) => candidate.model_id === result.model_id);
  if (index < 0) return;
  lastComparison.results[index] = result;
  updateComparisonSummary(lastComparison);
}

function makeResultCard(model, container = compareResults) {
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
  const firstResponse = document.createElement('span');
  firstResponse.className = 'compare-result-first-response';
  firstResponse.textContent = '首段响应 —';
  const latency = document.createElement('span');
  latency.className = 'compare-result-latency';
  latency.textContent = '总耗时 —';
  const usage = document.createElement('span');
  usage.className = 'compare-result-usage';
  usage.textContent = '用量不可用';
  const cost = document.createElement('span');
  cost.className = 'compare-result-cost';
  cost.textContent = '费用未估算';
  meta.append(firstResponse, latency, usage, cost);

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
  container.append(card);
  return card;
}

async function copyCompareText(text) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Clipboard API is unavailable on insecure HTTP pages or may be denied.
  }

  const temporary = document.createElement('textarea');
  temporary.value = text;
  temporary.setAttribute('readonly', '');
  temporary.style.position = 'fixed';
  temporary.style.left = '-9999px';
  document.body.append(temporary);
  let copied = false;
  try {
    temporary.select();
    copied = document.execCommand('copy');
  } catch {
    copied = false;
  } finally {
    temporary.remove();
  }
  return copied;
}

async function copyCompareAnswer(card, button) {
  const response = card.querySelector('.compare-result-response').textContent;
  button.textContent = await copyCompareText(response) ? '已复制' : '复制失败';
  window.setTimeout(() => { button.textContent = '复制回答'; }, 1500);
}

function setCompareCardResult(card, model, result, elapsedMS) {
  const errorText = result.error || '';
  const statusValue = compareResultStatus(result);
  const failed = statusValue === 'failed';
  const inProgress = statusValue === 'pending' || statusValue === 'running';
  const response = typeof result.response === 'string' ? result.response : '';
  const totalMS = reportedNumber(result.latency_ms) ?? (reportedNumber(elapsedMS) === null ? null : Math.round(Number(elapsedMS)));
  const firstResponseMS = reportedNumber(result.first_response_ms);
  const status = card.querySelector('.compare-result-status');
  const firstResponse = card.querySelector('.compare-result-first-response');
  const latency = card.querySelector('.compare-result-latency');
  const usage = card.querySelector('.compare-result-usage');
  const cost = card.querySelector('.compare-result-cost');
  const modelDetails = card.querySelector('.compare-result-model');
  const error = card.querySelector('.compare-result-error');
  const content = card.querySelector('.compare-result-response');
  const copy = card.querySelector('.compare-copy-button');
  const actualName = modelDisplayName(model, result);
  const actualDetails = [result.provider || model.provider, result.alias || result.model_id || model.alias || model.id].filter(Boolean);
  if (result.upstream_model || model.upstream_model) actualDetails.push(result.upstream_model || model.upstream_model);
  card.querySelector('.compare-result-name').textContent = actualName;
  modelDetails.textContent = actualDetails.join(' · ');
  firstResponse.textContent = firstResponseMS === null ? '首段响应 —' : `首段响应 ${firstResponseMS.toLocaleString()} 毫秒`;
  latency.textContent = totalMS === null ? '总耗时 —' : `总耗时 ${totalMS.toLocaleString()} 毫秒`;
  const reportedUsage = result.usage && typeof result.usage === 'object' ? result.usage : null;
  const tokenCount = (key) => {
    const value = reportedNumber(reportedUsage?.[key]);
    return value === null ? '—' : value.toLocaleString();
  };
  if (reportedUsage && ['prompt_tokens', 'completion_tokens', 'total_tokens'].some((key) => reportedUsage[key] !== undefined && reportedUsage[key] !== null)) {
    usage.textContent = `输入 ${tokenCount('prompt_tokens')} · 输出 ${tokenCount('completion_tokens')} · 合计 ${tokenCount('total_tokens')} 令牌`;
  } else {
    usage.textContent = '用量不可用';
  }
  const estimatedCost = result.estimated_cost_usd;
  const costBasis = result.cost_basis || result.estimated_cost_basis || result.pricing_basis || '按已配置的输入、输出令牌单价估算';
  cost.textContent = formatReportedCost(estimatedCost) === null
    ? '费用未估算'
    : `估算费用 ${formatReportedCost(estimatedCost)}（${costBasis}）`;
  card.classList.toggle('is-error', failed);
  card.classList.toggle('is-pending', inProgress);
  status.className = `compare-result-status ${statusValue === 'completed' ? 'complete' : statusValue}`;
  status.textContent = compareStatusLabel(statusValue);
  error.hidden = !failed;
  error.textContent = failed ? (errorText || '调用失败，未返回错误详情。') : '';
  content.textContent = response || (inProgress
    ? (statusValue === 'running' ? '正在等待模型回答…' : '等待模型返回回答…')
    : (failed ? '该模型未返回回答。' : '模型返回了空回答。'));
  content.classList.toggle('is-placeholder', !response);
  copy.disabled = statusValue !== 'completed' || !response;
  return {
    ...result,
    model_id: result.model_id || model.id,
    name: actualName,
    provider: result.provider || model.provider,
    alias: result.alias || model.alias || model.id,
    upstream_model: result.upstream_model || model.upstream_model,
    response,
    first_response_ms: firstResponseMS,
    latency_ms: totalMS,
    usage: reportedUsage,
    estimated_cost_usd: estimatedCost ?? null,
    cost_basis: reportedNumber(estimatedCost) === null ? '' : costBasis,
    error: errorText,
    status: statusValue,
  };
}

async function requestCompareModel(model, requestPayload, card) {
  const startedAt = performance.now();
  const controller = new AbortController();
  const timeoutID = window.setTimeout(() => controller.abort(), compareRequestTimeoutMS);
  updateLiveComparisonResult(setCompareCardResult(card, model, {
    ...(lastComparison?.results.find((result) => result.model_id === model.id) || {}),
    status: 'running',
  }, null));
  try {
    const response = await fetch('/dashboard/api/model-compare/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ model_id: model.id, ...requestPayload }),
      signal: controller.signal,
    });
    const raw = await response.text();
    let payload = {};
    try { payload = raw ? JSON.parse(raw) : {}; } catch { /* Use the response text as the error detail. */ }
    if (!response.ok) {
      const detail = payload && typeof payload === 'object' ? payload : {};
      const result = setCompareCardResult(card, model, {
        ...detail,
        status: 'failed',
        error: response.status === 429
          ? '请求过于频繁（429），请稍后重试。'
          : detail.error || raw || `网关返回 ${response.status}`,
      }, performance.now() - startedAt);
      updateLiveComparisonResult(result);
      return result;
    }
    const detail = payload && typeof payload === 'object' ? payload : {};
    const result = setCompareCardResult(card, model, {
      ...detail,
      status: detail.error ? 'failed' : 'completed',
    }, performance.now() - startedAt);
    updateLiveComparisonResult(result);
    return result;
  } catch (error) {
    const message = error.name === 'AbortError'
      ? '模型请求超时，请稍后重试。'
      : (error instanceof TypeError ? '无法连接网关，请检查服务后重试。' : (error.message || '请求失败'));
    const result = setCompareCardResult(card, model, { model_id: model.id, status: 'failed', error: message }, performance.now() - startedAt);
    updateLiveComparisonResult(result);
    return result;
  } finally {
    window.clearTimeout(timeoutID);
  }
}

function buildFollowupRequest(comparison, model, prompt) {
  const messages = [];
  if (comparison.systemPrompt) messages.push({ role: 'system', content: comparison.systemPrompt });
  messages.push({ role: 'user', content: comparison.prompt });
  const turns = comparisonTurns(comparison);
  const initialResult = (turns[0]?.results || []).find((candidate) => candidate.model_id === model.id);
  if (initialResult && compareResultStatus(initialResult) === 'completed' && !initialResult.error) {
    messages.push({ role: 'assistant', content: typeof initialResult.response === 'string' ? initialResult.response : '' });
  }
  turns.slice(1).forEach((turn) => {
    const result = (turn.results || []).find((candidate) => candidate.model_id === model.id);
    if (!result || compareResultStatus(result) !== 'completed' || result.error) return;
    messages.push({ role: 'user', content: turn.prompt || '' });
    messages.push({ role: 'assistant', content: typeof result.response === 'string' ? result.response : '' });
  });
  messages.push({ role: 'user', content: prompt });
  return {
    request: {
      model: model.upstream_model || model.alias || model.id,
      messages,
      stream: true,
      stream_options: { include_usage: true },
    },
  };
}

function markdownFence(value) {
  const fences = String(value || '').match(/`+/g) || [];
  const longest = fences.reduce((maximum, fence) => Math.max(maximum, fence.length), 0);
  return '`'.repeat(Math.max(3, longest + 1));
}

function markdownContent(comparison) {
  const turns = comparisonTurns(comparison);
  const lines = ['# 模型对照结果', '', `- 导出时间：${comparison.createdAt}`, ''];
  if (turns.length === 1) {
    lines.push('## 问题', '', markdownFence(comparison.prompt), comparison.prompt, markdownFence(comparison.prompt), '');
  }
  if (comparison.systemPrompt) {
    const fence = markdownFence(comparison.systemPrompt);
    lines.push('## 系统提示', '', fence, comparison.systemPrompt, fence, '');
  }
  const appendResult = (result, heading = '##') => {
    const details = [result.provider, result.alias || result.model_id, result.upstream_model].filter(Boolean).join(' · ');
    const usage = result.usage;
    const usageSummary = usage && ['prompt_tokens', 'completion_tokens', 'total_tokens'].some((key) => usage[key] !== undefined && usage[key] !== null)
      ? `输入 ${usage.prompt_tokens ?? '—'} · 输出 ${usage.completion_tokens ?? '—'} · 合计 ${usage.total_tokens ?? '—'} 令牌`
      : '不可用';
    const costSummary = formatReportedCost(result.estimated_cost_usd) || '未估算';
    const costBasis = result.cost_basis || '按已配置的输入、输出令牌单价估算';
    const status = compareResultStatus(result);
    lines.push(`${heading} ${result.name || result.model_id}`, '', `- 模型：${details || result.model_id}`, `- 状态：${compareStatusLabel(status)}`, `- 首段响应：${result.first_response_ms ?? '—'} 毫秒`, `- 总耗时：${result.latency_ms ?? '—'} 毫秒`, `- 用量：${usageSummary}`, `- 估算费用：${costSummary}${result.estimated_cost_usd == null ? '' : `（${costBasis}）`}`);
    if (status === 'failed') {
      const error = result.error || '调用失败，未返回错误详情。';
      lines.push('', '错误信息：', '', markdownFence(error), error, markdownFence(error), '');
      return;
    }
    if (status === 'pending' || status === 'running') {
      lines.push('', status === 'pending' ? '尚未开始请求。' : '模型仍在生成回答。', '');
      return;
    }
    lines.push('', '回答：', '', markdownFence(result.response), result.response || '（空回答）', markdownFence(result.response), '');
  };
  turns.forEach((turn, index) => {
    if (turns.length > 1) {
      const fence = markdownFence(turn.prompt);
      lines.push(`## 第 ${index + 1} 轮`, '', '### 问题', '', fence, turn.prompt || '', fence, '');
    }
    (turn.results || []).forEach((result) => appendResult(result, turns.length > 1 ? '###' : '##'));
  });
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

function csvCell(value) {
  let text = String(value ?? '');
  if (/^[=+\-@\t\r]/.test(text)) text = `'${text}`;
  return `"${text.replace(/"/g, '""')}"`;
}

function csvContent(comparison) {
  const columns = [
    '导出时间', '问题', '系统提示', '模型名称', '服务商', '模型别名', '上游模型', '状态', '首段响应（毫秒）', '总耗时（毫秒）',
    '输入令牌', '输出令牌', '总令牌', '估算费用（USD）', '估价依据', '回答', '错误信息',
  ];
  const rows = comparison.results.map((result) => [
    comparison.createdAt,
    comparison.prompt,
    comparison.systemPrompt,
    result.name || result.model_id,
    result.provider,
    result.alias || result.model_id,
    result.upstream_model,
    compareStatusLabel(compareResultStatus(result)),
    result.first_response_ms,
    result.latency_ms,
    result.usage?.prompt_tokens,
    result.usage?.completion_tokens,
    result.usage?.total_tokens,
    result.estimated_cost_usd,
    result.cost_basis,
    result.response,
    result.error,
  ]);
  return [columns, ...rows].map((row) => row.map(csvCell).join(',')).join('\r\n');
}

function saveCompareCSV() {
  if (!lastComparison) return;
  const blob = new Blob([`\uFEFF${csvContent(lastComparison)}`], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = '模型对照.csv';
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function displayComparison(comparison) {
  lastComparison = comparison;
  const turns = comparisonTurns(comparison);
  const latestResults = comparisonLatestResults(comparison);
  comparison.results = latestResults;
  if (!Array.isArray(comparison.turns)) comparison.turns = turns;
  comparePrompt.value = comparison.prompt || '';
  compareSystemPrompt.value = comparison.systemPrompt || '';
  const selectedIDs = new Set(latestResults.map((result) => result.model_id).filter(Boolean));
  compareModelList.querySelectorAll('input[type="checkbox"]').forEach((checkbox) => {
    checkbox.checked = selectedIDs.has(checkbox.value);
  });
  compareResults.replaceChildren();
  latestResults.forEach((result) => {
    const model = modelForCompareResult(result);
    const card = makeResultCard(model);
    setCompareCardResult(card, model, result, null);
  });
  renderPreviousComparisonTurns(comparison);
  const currentTurn = turns[turns.length - 1] || { prompt: comparison.prompt || '' };
  const snapshotLines = [`${turns.length > 1 ? '初始问题' : '本次问题'}：\n${comparison.prompt || ''}`];
  if (comparison.systemPrompt) snapshotLines.push(`系统提示：\n${comparison.systemPrompt}`);
  if (turns.length > 1) snapshotLines.push(`本轮追问：\n${currentTurn.prompt || ''}`);
  snapshotLines.push(`所选模型：\n${latestResults.map((result) => `${result.provider || '服务商未知'} · ${result.alias || result.model_id}（${result.upstream_model || '上游名称未知'}）`).join('、')}`);
  compareSnapshot.textContent = snapshotLines.join('\n\n');
  compareSnapshot.hidden = false;
  compareExportButton.disabled = !latestResults.length;
  compareExportCSVButton.disabled = !latestResults.length;
  updateComparisonSummary(comparison);
  updateCompareControls();
  compareRunStatus.textContent = '已打开本地对比记录。';
}

async function runComparison(selected, prompt, systemPrompt, isFollowup = false) {
  if (comparisonRunning) return;
  if (selected.length !== 2) {
    const message = '请先在模型对照区选择两个模型，再发起对照。';
    compareRunStatus.textContent = message;
    compareRunStatus.classList.add('error');
    return;
  }

  comparisonRunning = true;
  compareSnapshot.hidden = true;
  compareSnapshot.textContent = '';
  compareRunStatus.textContent = isFollowup
    ? `正在同时向 ${selected.length} 个模型发送追问…`
    : `正在同时请求 ${selected.length} 个模型…`;
  compareRunStatus.classList.remove('error');
  compareResultsSummary.textContent = '回答会在各自完成后显示。';
  compareResults.replaceChildren();
  const resultsForTurn = selected.map((model) => ({
      model_id: model.id,
      name: model.name || model.id,
      provider: model.provider,
      alias: model.alias || model.id,
      upstream_model: model.upstream_model,
      response: '',
      error: '',
      first_response_ms: null,
      latency_ms: null,
      usage: null,
      estimated_cost_usd: null,
      cost_basis: '',
      status: 'pending',
  }));
  if (isFollowup && lastComparison) {
    lastComparison.turns = comparisonTurns(lastComparison);
    lastComparison.turns.push({ prompt, results: resultsForTurn });
    lastComparison.results = resultsForTurn;
  } else {
    lastComparison = {
      prompt,
      systemPrompt,
      createdAt: new Date().toLocaleString('zh-CN'),
      turns: [{ prompt, results: resultsForTurn }],
      results: resultsForTurn,
    };
  }
  const cards = selected.map((model) => [model, makeResultCard(model)]);
  renderPreviousComparisonTurns(lastComparison);
  const latestTurnNumber = lastComparison.turns.length;
  compareSnapshot.textContent = `${latestTurnNumber > 1 ? '初始问题' : '本次问题'}：\n${lastComparison.prompt}${lastComparison.systemPrompt ? `\n\n系统提示：\n${lastComparison.systemPrompt}` : ''}${latestTurnNumber > 1 ? `\n\n本轮追问：\n${prompt}` : ''}\n\n所选模型：\n${selected.map((model) => `${model.provider || '服务商未知'} · ${model.alias || model.id}（${model.upstream_model || '上游名称未知'}）`).join('、')}`;
  compareSnapshot.hidden = false;
  compareExportButton.disabled = false;
  compareExportCSVButton.disabled = false;
  updateComparisonSummary(lastComparison);
  updateCompareControls();

  const results = await Promise.all(cards.map(([model, card]) => requestCompareModel(
    model,
    isFollowup ? buildFollowupRequest(lastComparison, model, prompt) : { prompt, system_prompt: systemPrompt },
    card,
  )));
  const failures = results.filter((result) => result.error).length;
  compareRunStatus.textContent = failures
    ? (isFollowup ? '追问已完成，部分模型调用失败。' : '对照已完成，部分模型调用失败。')
    : (isFollowup ? '两个模型均已完成追问。' : '所有模型均已完成回答。');
  comparisonRunning = false;
  renderPreviousComparisonTurns(lastComparison);
  compareSnapshot.hidden = false;
  updateCompareControls();
  saveComparisonHistory(lastComparison);
}

compareForm.addEventListener('submit', (event) => {
  event.preventDefault();
  if (comparisonRunning) return;
  showCompareConfirmation(comparePrompt.value, compareSystemPrompt.value, 'compare-form');
});

compareFollowupForm?.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (comparisonRunning || !lastComparison) return;
  const prompt = compareFollowupPrompt.value.trim();
  if (!prompt) return;
  const selected = comparisonLatestResults(lastComparison).map(modelForCompareResult);
  if (selected.length !== 2) {
    compareFollowupStatus.textContent = '当前记录未包含两个模型结果，无法继续追问。';
    compareFollowupStatus.classList.add('error');
    return;
  }
  await runComparison(selected, prompt, lastComparison.systemPrompt || '', true);
  compareFollowupPrompt.value = '';
  updateCompareControls();
});

compareConfirmationCancel.addEventListener('click', () => compareConfirmation.close());
compareConfirmation.addEventListener('cancel', () => {
  pendingComparison = null;
});
compareConfirmation.addEventListener('close', () => {
  if (!comparisonRunning) pendingComparison = null;
});
compareConfirmationSubmit.addEventListener('click', async () => {
  if (!pendingComparison || comparisonRunning) return;
  const confirmed = pendingComparison;
  pendingComparison = null;
  compareConfirmation.close();
  if (comparePrompt.value.trim() !== confirmed.prompt || compareSystemPrompt.value.trim() !== confirmed.systemPrompt) {
    comparePrompt.value = confirmed.prompt;
    compareSystemPrompt.value = confirmed.systemPrompt;
    handleCompareEdit();
  }
  if (confirmed.source === 'playground') setPlaygroundCompareStatus('已确认，正在请求所选模型…');
  await runComparison(confirmed.models, confirmed.prompt, confirmed.systemPrompt);
  if (confirmed.source === 'playground') {
    setPlaygroundCompareStatus('对照已完成；请在模型回答区查看各模型结果。');
    compareResults.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
});

window.addEventListener('model-compare:playground', (event) => {
  const detail = event.detail || {};
  if (detail.hasImage) {
    setPlaygroundCompareStatus('已附加图片；多模型对照暂不支持图片。请先移除图片，或使用“发送消息”调用当前模型。', true);
    return;
  }
  comparePrompt.value = String(detail.prompt || '');
  compareSystemPrompt.value = String(detail.systemPrompt || '');
  handleCompareEdit();
  showCompareConfirmation(comparePrompt.value, compareSystemPrompt.value, 'playground');
});

comparePrompt.addEventListener('input', handleCompareEdit);
compareSystemPrompt.addEventListener('input', handleCompareEdit);
compareFollowupPrompt?.addEventListener('input', updateCompareControls);
compareHistorySelect.addEventListener('change', updateCompareHistoryControls);
compareHistoryOpenButton.addEventListener('click', () => {
  const comparison = comparisonHistory.find((record) => record.id === compareHistorySelect.value);
  if (comparison) displayComparison(comparison);
});
compareHistorySaveButton.addEventListener('click', () => {
  if (!lastComparison) return;
  saveComparisonHistory(lastComparison);
});
compareHistoryDeleteButton.addEventListener('click', () => {
  const selectedID = compareHistorySelect.value;
  if (!selectedID) return;
  comparisonHistory = comparisonHistory.filter((record) => record.id !== selectedID);
  const saved = persistCompareHistory();
  renderCompareHistory();
  if (saved) {
    compareHistoryStatus.textContent = '已删除所选本地记录。';
    compareHistoryStatus.classList.remove('error');
  }
});
compareExportButton.addEventListener('click', saveCompareMarkdown);
compareExportCSVButton.addEventListener('click', saveCompareCSV);
readComparisonHistory();
loadCompareModels();
