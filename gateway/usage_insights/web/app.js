(() => {
  'use strict';

  const byID = (id) => document.getElementById(id);
  const filterForm = byID('filters');
  const fromInput = byID('from');
  const toInput = byID('to');
  const modelInput = byID('model');
  const statusInput = byID('status-filter');
  const keywordInput = byID('keyword');
  const statusLine = byID('load-status');
  const results = byID('results');
  const integerFormat = new Intl.NumberFormat('zh-CN');
  const decimalFormat = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 });
  let activeController;

  function utcDate(date) {
    return `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, '0')}-${String(date.getUTCDate()).padStart(2, '0')}`;
  }

  function setInitialFilters() {
    const params = new URLSearchParams(location.search);
    const today = new Date();
    const start = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() - 6));
    fromInput.value = params.get('from') || utcDate(start);
    toInput.value = params.get('to') || utcDate(today);
    statusInput.value = params.get('status') || '';
    keywordInput.value = params.get('q') || '';
    return params.get('model') || '';
  }

  function queryString() {
    const params = new URLSearchParams();
    params.set('from', fromInput.value);
    params.set('to', toInput.value);
    if (modelInput.value) params.set('model', modelInput.value);
    if (statusInput.value) params.set('status', statusInput.value);
    if (keywordInput.value.trim()) params.set('q', keywordInput.value.trim());
    return params.toString();
  }

  function displayQuery() {
    const query = queryString();
    byID('csv-export').href = `/dashboard/api/usage-insights/export.csv?${query}`;
    byID('markdown-export').href = `/dashboard/api/usage-insights/export.md?${query}`;
    history.replaceState(null, '', `${location.pathname}?${query}`);
  }

  async function fetchJSON(url, signal) {
    const response = await fetch(url, { headers: { Accept: 'application/json' }, cache: 'no-store', signal });
    let body;
    try { body = await response.json(); } catch { body = {}; }
    if (!response.ok) throw new Error(body.error || `读取失败（${response.status}）`);
    return body;
  }

  function formatInteger(value) {
    const number = Number(value);
    return Number.isFinite(number) ? integerFormat.format(number) : '—';
  }

  function formatLatency(value) {
    const number = Number(value);
    return value === null || value === undefined || !Number.isFinite(number) ? '—' : `${decimalFormat.format(number)} 毫秒`;
  }

  function formatRate(value) {
    const number = Number(value);
    if (value === null || value === undefined || !Number.isFinite(number)) return '—';
    return `${decimalFormat.format(number <= 1 ? number * 100 : number)}%`;
  }

  function formatTime(value) {
    if (!value) return '—';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return String(value);
    return `${date.toISOString().replace('T', ' ').replace(/\.\d{3}Z$/, '')} UTC`;
  }

  function isFailure(request) {
    return request.status === 'failed' || Number(request.status_code) >= 400;
  }

  function statusLabel(request) {
    if (isFailure(request)) {
      const code = Number(request.status_code);
      return `失败${Number.isFinite(code) && code > 0 ? ` · ${code}` : ''}`;
    }
    if (request.status === 'completed' || request.status === 'success') return '成功';
    return request.status || '已记录';
  }

  function addCell(row, content, className) {
    const cell = document.createElement('td');
    if (className) cell.className = className;
    cell.textContent = content;
    row.append(cell);
  }

  function renderTable(body, rows) {
    body.replaceChildren();
    for (const item of rows) {
      const row = document.createElement('tr');
      addCell(row, formatTime(item.created_at));

      const modelCell = document.createElement('td');
      const model = document.createElement('span');
      model.className = 'model-name';
      model.textContent = item.model || '未知模型';
      const provider = document.createElement('span');
      provider.className = 'provider-name';
      provider.textContent = item.provider || '未标明服务商';
      modelCell.append(model, provider);
      row.append(modelCell);

      const failure = isFailure(item);
      const state = document.createElement('td');
      const badge = document.createElement('span');
      badge.className = failure ? 'badge failed' : 'badge';
      badge.textContent = statusLabel(item);
      state.append(badge);
      row.append(state);

      addCell(row, formatLatency(item.latency_ms), 'number');
      const requestID = document.createElement('td');
      requestID.className = 'request-id';
      requestID.textContent = item.id || '—';
      if (item.id) requestID.title = item.id;
      row.append(requestID);
      body.append(row);
    }
  }

  function renderModels(models, selected) {
    const options = [...new Set(Array.isArray(models) ? models.filter(Boolean) : [])];
    if (selected && !options.includes(selected)) options.push(selected);
    options.sort((a, b) => a.localeCompare(b, 'zh-CN'));
    modelInput.replaceChildren(new Option('全部模型', ''));
    options.forEach((model) => modelInput.add(new Option(model, model)));
    modelInput.value = selected;
  }

  function render(data) {
    const summary = data.summary || {};
    const requests = Array.isArray(data.requests) ? data.requests : [];
    const failures = Array.isArray(data.failures) ? data.failures : [];
    const requestTotal = summary.requests;
    const successes = summary.successes;
    const failed = summary.failures;

    byID('request-count').textContent = formatInteger(requestTotal);
    byID('request-note').textContent = `${formatInteger(successes)} 次成功 · ${formatInteger(failed)} 次失败`;
    byID('success-rate').textContent = formatRate(summary.success_rate);
    byID('success-note').textContent = `成功 ${formatInteger(successes)} 次 / 请求 ${formatInteger(requestTotal)} 次`;
    byID('average-latency').textContent = formatLatency(summary.average_latency_ms);
    byID('latency-range').textContent = `${formatLatency(summary.min_latency_ms)} – ${formatLatency(summary.max_latency_ms)}`;
    byID('latency-note').textContent = `最小值 ${formatLatency(summary.min_latency_ms)} · 最大值 ${formatLatency(summary.max_latency_ms)}`;

    renderTable(byID('requests-body'), requests);
    renderTable(byID('failures-body'), failures);
    byID('request-list-count').textContent = `（${formatInteger(requests.length)} 条）`;
    byID('failure-count').textContent = `（${formatInteger(failures.length)} 条）`;
    byID('empty-requests').hidden = requests.length > 0;
    byID('empty-failures').hidden = failures.length > 0;
    renderModels(data.models, modelInput.value);
  }

  async function loadInsights() {
    if (!filterForm.reportValidity()) return;
    if (fromInput.value > toInput.value) {
      statusLine.textContent = '开始日期不能晚于结束日期。';
      statusLine.className = 'load-status error';
      results.hidden = true;
      return;
    }

    if (activeController) activeController.abort();
    activeController = new AbortController();
    displayQuery();
    statusLine.textContent = '正在读取网关请求记录…';
    statusLine.className = 'load-status';
    results.hidden = true;

    try {
      const data = await fetchJSON(`/dashboard/api/usage-insights?${queryString()}`, activeController.signal);
      render(data);
      results.hidden = false;
      const count = data.summary && Number.isFinite(Number(data.summary.requests)) ? Number(data.summary.requests) : 0;
      statusLine.textContent = `查询完成 · ${integerFormat.format(count)} 条匹配请求`;
    } catch (error) {
      if (error.name === 'AbortError') return;
      statusLine.textContent = error.message || '读取请求记录失败，请稍后重试。';
      statusLine.className = 'load-status error';
    }
  }

  filterForm.addEventListener('submit', (event) => {
    event.preventDefault();
    loadInsights();
  });

  document.querySelectorAll('[data-range]').forEach((button) => {
    button.addEventListener('click', () => {
      const today = new Date();
      const end = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate()));
      const start = button.dataset.range === 'month'
        ? new Date(Date.UTC(end.getUTCFullYear(), end.getUTCMonth(), 1))
        : new Date(end.getTime() - (Number(button.dataset.range) - 1) * 24 * 60 * 60 * 1000);
      fromInput.value = utcDate(start);
      toInput.value = utcDate(end);
      loadInsights();
    });
  });

  const initialModel = setInitialFilters();
  renderModels([], initialModel);
  loadInsights();
})();
