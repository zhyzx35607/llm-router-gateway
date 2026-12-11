(() => {
  'use strict';

  const byID = (id) => document.getElementById(id);
  const filters = byID('filters');
  const fromInput = byID('from');
  const toInput = byID('to');
  const modelInput = byID('model');
  const clientInput = byID('client');
  const status = byID('load-status');
  const resultArea = byID('results');
  const pageSize = 25;
  const palette = ['#247a69', '#4c97aa', '#758bc0', '#ad80bd', '#cb9064', '#a4a34c', '#d27783', '#5c829e', '#78a88d', '#ba8065'];
  let visibleRequests = [];
  let breakdownRows = [];
  let requestPage = 0;
  let loading = false;
  let sort = { key: 'estimated_cost_usd', direction: 'desc' };

  const validNumber = (value) => value === null || value === undefined || value === '' ? null : (Number.isFinite(Number(value)) ? Number(value) : null);
  const count = (value) => validNumber(value) ?? 0;
  const formatCount = (value) => count(value).toLocaleString('zh-CN');
  const formatUSD = (value) => validNumber(value) === null ? '—' : `USD ${Number(value).toFixed(6)}`;
  const todayUTC = () => new Date().toISOString().slice(0, 10);
  const dayBefore = (date, days) => {
    const value = new Date(`${date}T00:00:00Z`);
    value.setUTCDate(value.getUTCDate() - days);
    return value.toISOString().slice(0, 10);
  };

  function queryString() {
    const params = new URLSearchParams({ from: fromInput.value, to: toInput.value });
    if (modelInput.value) params.set('model', modelInput.value);
    if (clientInput.value) params.set('client_id', clientInput.value);
    return params.toString();
  }

  async function getJSON(url) {
    const response = await fetch(url, { headers: { Accept: 'application/json' } });
    if (!response.ok) {
      let message = `读取失败（${response.status}）`;
      try { message = (await response.json()).error || message; } catch { /* Use HTTP status. */ }
      throw new Error(message);
    }
    return response.json();
  }

  function fillFilters(data) {
    const selectedModel = modelInput.value;
    const modelNames = Array.isArray(data.models) ? [...data.models] : [];
    if (selectedModel && !modelNames.includes(selectedModel)) modelNames.push(selectedModel);
    modelNames.sort((a, b) => a.localeCompare(b, 'zh-CN'));
    modelInput.replaceChildren(new Option('全部模型', ''), ...modelNames.map((name) => new Option(name, name)));
    modelInput.value = selectedModel;

    const selectedClient = clientInput.value;
    const clients = Array.isArray(data.clients) ? [...data.clients] : [];
    if (selectedClient && !clients.some((client) => client.client_id === selectedClient)) {
      clients.push({ client_id: selectedClient, client_label: selectedClient });
    }
    clientInput.replaceChildren(new Option('全部客户端', ''), ...clients.map((client) => new Option(client.client_label, client.client_id)));
    clientInput.value = selectedClient;
  }

  function aggregate(rows, keys) {
    const groups = new Map();
    for (const row of rows) {
      const key = keys.map((name) => row[name] || '').join('\u0000');
      let group = groups.get(key);
      if (!group) {
        group = { date: row.date, model: row.model || '未知模型', provider: row.provider || '', requests: 0, cost: 0, hasCost: false, unknown: 0, unpriced: 0 };
        groups.set(key, group);
      }
      group.requests += count(row.requests);
      const cost = validNumber(row.estimated_cost_usd);
      if (cost !== null) { group.cost += cost; group.hasCost = true; }
      group.unknown += count(row.unknown_usage_requests);
      group.unpriced += count(row.unpriced_requests);
    }
    return [...groups.values()];
  }

  function statusNotes(row) {
    const notes = [];
    if (count(row.unknown_usage_requests) > 0) notes.push(`${formatCount(row.unknown_usage_requests)} 笔用量未知`);
    if (count(row.unpriced_requests) > 0) notes.push(`${formatCount(row.unpriced_requests)} 笔价格未设置`);
    return notes;
  }

  function metricCost(summary) {
    const cost = validNumber(summary.estimated_cost_usd);
    if (cost !== null) return formatUSD(cost);
    if (count(summary.unknown_usage_requests) > 0) return '用量未知';
    if (count(summary.unpriced_requests) > 0) return '价格未设置';
    return formatUSD(0);
  }

  function renderKPIs(data) {
    const summary = data.summary || {};
    const hasRecords = count(summary.requests) > 0;
    const incomplete = count(summary.unknown_usage_requests) > 0 || count(summary.unpriced_requests) > 0;
    byID('total-cost').textContent = metricCost(summary);
    byID('cost-note').textContent = !hasRecords ? '所选条件没有记录' : (incomplete ? `部分费用可估算 · ${statusNotes(summary).join(' · ')}` : '范围内费用均可估算');
    byID('total-requests').textContent = formatCount(summary.requests);
    const inputTokens = validNumber(summary.input_tokens);
    const outputTokens = validNumber(summary.output_tokens);
    const knownTokenTotal = (inputTokens ?? 0) + (outputTokens ?? 0);
    byID('token-note').textContent = `${inputTokens === null ? '—' : formatCount(inputTokens)} 输入 · ${outputTokens === null ? '—' : formatCount(outputTokens)} 输出${count(summary.unknown_usage_requests) ? ` · ${formatCount(summary.unknown_usage_requests)} 笔用量不完整` : ''}`;
    byID('total-tokens').textContent = inputTokens === null && outputTokens === null ? '—' : knownTokenTotal.toLocaleString('zh-CN');
    const latency = validNumber(summary.average_latency_ms);
    byID('total-latency').textContent = latency === null ? '—' : `${Math.round(latency).toLocaleString('zh-CN')} ms`;
    const modelCount = new Set(data.rows.map((row) => row.model).filter(Boolean)).size;
    const clientCount = new Set(data.rows.map((row) => row.client_id).filter(Boolean)).size;
    byID('latency-note').textContent = `${formatCount(modelCount)} 个模型 · ${formatCount(clientCount)} 个客户端`;
  }

  function renderTrend(requests) {
    const trend = byID('trend');
    const legend = byID('legend');
    trend.replaceChildren();
    legend.replaceChildren();
    const rows = requests.map((item) => ({
      date: item.created_at ? new Date(item.created_at).toISOString().slice(0, 10) : '',
      model: item.model || '未知模型',
      provider: item.provider || '',
      requests: 1,
      estimated_cost_usd: item.estimated_cost_usd,
      unknown_usage_requests: item.unknown_usage ? 1 : 0,
      unpriced_requests: item.unpriced ? 1 : 0,
    })).filter((row) => row.date);
    const cursor = new Date(`${fromInput.value}T00:00:00Z`);
    const end = new Date(`${toInput.value}T00:00:00Z`);
    const sparseDates = (end - cursor) / 86400000 > 366;
    let dates = [];
    if (sparseDates) {
      dates = [...new Set([fromInput.value, ...rows.map((row) => row.date), toInput.value])].sort();
    } else {
      while (cursor <= end) {
        dates.push(cursor.toISOString().slice(0, 10));
        cursor.setUTCDate(cursor.getUTCDate() + 1);
      }
    }

    const models = [...new Set(rows.map((row) => row.model))].sort((a, b) => a.localeCompare(b, 'zh-CN'));
    const byDateModel = new Map();
    const totalsByModel = new Map(aggregate(rows, ['model']).map((row) => [row.model, row]));
    for (const row of rows) {
      const key = `${row.date}\u0000${row.model}`;
      let item = byDateModel.get(key);
      if (!item) { item = { cost: 0, hasCost: false, unknown: 0, unpriced: 0 }; byDateModel.set(key, item); }
      const cost = validNumber(row.estimated_cost_usd);
      if (cost !== null) { item.cost += cost; item.hasCost = true; }
      item.unknown += row.unknown_usage_requests;
      item.unpriced += row.unpriced_requests;
    }
    models.forEach((model, index) => {
      const item = totalsByModel.get(model);
      const entry = document.createElement('button');
      entry.type = 'button';
      entry.title = `仅查看 ${model}`;
      const swatch = document.createElement('span');
      swatch.className = 'swatch';
      swatch.style.background = palette[index % palette.length];
      const label = document.createElement('span');
      label.textContent = model;
      const amount = document.createElement('span');
      amount.className = 'legend-amount';
      amount.textContent = item.hasCost ? formatUSD(item.cost) : (item.unknown ? '用量未知' : '价格未设置');
      entry.append(swatch, label, amount);
      entry.addEventListener('click', () => { if (!loading) { modelInput.value = model; load(); } });
      legend.append(entry);
    });
    byID('trend-note').textContent = (sparseDates ? '日期跨度超过一年，图表仅显示有调用的日期及范围首尾。' : '') + (rows.some((row) => row.unknown_usage_requests || row.unpriced_requests)
      ? '图表仅汇总可估算费用，未知用量或未设置单价的调用不计入费用。'
      : '图表按日汇总可估算费用；没有调用的日期以零显示。');

    if (!rows.length) {
      trend.innerHTML = '<div class="empty-state">所选条件没有调用记录。<br>试试其他日期范围，或完成一次真实网关调用。</div>';
      return;
    }

    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    const width = Math.max(560, trend.clientWidth - 40, dates.length * 18 + 86);
    const height = 250;
    const left = 55; const right = 12; const top = 16; const bottom = 43;
    const plotHeight = height - top - bottom;
    const maximum = Math.max(0, ...dates.map((date) => models.reduce((sum, model) => sum + (byDateModel.get(`${date}\u0000${model}`)?.cost || 0), 0)));
    const axisMaximum = maximum > 0 ? maximum * 1.12 : 1;
    svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
    svg.style.minWidth = `${width}px`;
    svg.setAttribute('role', 'img');
    svg.setAttribute('aria-label', `所选日期内 ${models.length} 个模型的逐日估算费用趋势`);

    for (let i = 0; i <= 4; i += 1) {
      const y = top + plotHeight * i / 4;
      const line = document.createElementNS(ns, 'line');
      line.setAttribute('x1', String(left)); line.setAttribute('x2', String(width - right)); line.setAttribute('y1', String(y)); line.setAttribute('y2', String(y)); line.setAttribute('class', 'grid-line'); svg.append(line);
      const value = document.createElementNS(ns, 'text');
      value.setAttribute('x', String(left - 8)); value.setAttribute('y', String(y + 3)); value.setAttribute('text-anchor', 'end');
      value.textContent = maximum > 0 ? (axisMaximum * (1 - i / 4)).toPrecision(2).replace(/\.0(?=e|$)/, '') : '0'; svg.append(value);
    }
    const step = (width - left - right) / dates.length;
    const barWidth = Math.max(3, Math.min(18, step * .58));
    const labelEvery = Math.max(1, Math.ceil(dates.length / 12));
    dates.forEach((date, dateIndex) => {
      const x = left + step * dateIndex + (step - barWidth) / 2;
      let stacked = 0;
      let missing = false;
      models.forEach((model, modelIndex) => {
        const item = byDateModel.get(`${date}\u0000${model}`);
        if (!item) return;
        if (item.hasCost && item.cost > 0) {
          const barHeight = Math.max(1, item.cost / axisMaximum * plotHeight);
          const bar = document.createElementNS(ns, 'rect');
          bar.setAttribute('x', String(x)); bar.setAttribute('y', String(top + plotHeight - (stacked + barHeight))); bar.setAttribute('width', String(barWidth)); bar.setAttribute('height', String(barHeight)); bar.setAttribute('rx', '2'); bar.setAttribute('fill', palette[modelIndex % palette.length]); bar.setAttribute('class', 'cost-bar');
          const title = document.createElementNS(ns, 'title');
          title.textContent = `${date} · ${model} · ${formatUSD(item.cost)}`;
          bar.append(title); svg.append(bar); stacked += barHeight;
        }
        if (!item.hasCost && (item.unknown || item.unpriced)) missing = true;
      });
      if (missing) {
        const marker = document.createElementNS(ns, 'circle');
        marker.setAttribute('cx', String(x + barWidth / 2)); marker.setAttribute('cy', String(top + plotHeight - stacked - (stacked > 0 ? 6 : 0))); marker.setAttribute('r', '3'); marker.setAttribute('fill', '#d99a35');
        const title = document.createElementNS(ns, 'title');
        title.textContent = `${date} · 存在未估算费用的调用`;
        marker.append(title); svg.append(marker);
      }
      if (dateIndex % labelEvery === 0 || dateIndex === dates.length - 1) {
        const label = document.createElementNS(ns, 'text'); label.setAttribute('x', String(x + barWidth / 2)); label.setAttribute('y', String(height - 18)); label.setAttribute('text-anchor', 'middle');
        label.textContent = date.slice(5); svg.append(label);
      }
    });
    trend.append(svg);
  }

  function filterTo(clientID, model) {
    if (loading) return;
    clientInput.value = clientID || '';
    modelInput.value = model || '';
    load();
  }

  function makeFilterButton(label, title, onClick) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'model-name';
    button.textContent = label;
    button.title = title;
    button.addEventListener('click', onClick);
    return button;
  }

  function compareRows(left, right, key) {
    const a = left[key];
    const b = right[key];
    if (a === null || a === undefined) return b === null || b === undefined ? 0 : 1;
    if (b === null || b === undefined) return -1;
    if (typeof a === 'string') return a.localeCompare(b, 'zh-CN');
    return a - b;
  }

  function renderBreakdownRows() {
    const body = byID('models-body');
    body.replaceChildren();
    const rows = [...breakdownRows].sort((a, b) => {
      const leftMissing = a[sort.key] === null || a[sort.key] === undefined;
      const rightMissing = b[sort.key] === null || b[sort.key] === undefined;
      if (leftMissing !== rightMissing) return leftMissing ? 1 : -1;
      const direction = sort.direction === 'asc' ? 1 : -1;
      const order = compareRows(a, b, sort.key) * direction;
      if (order !== 0) return order;
      return compareRows(a, b, 'client_label') || compareRows(a, b, 'client_id') ||
        compareRows(a, b, 'model') || compareRows(a, b, 'provider');
    });
    for (const header of document.querySelectorAll('[data-sort]')) {
      const active = header.dataset.sort === sort.key;
      header.setAttribute('aria-sort', active ? (sort.direction === 'asc' ? 'ascending' : 'descending') : 'none');
      header.querySelector('button').textContent = `${header.dataset.label}${active ? (sort.direction === 'asc' ? ' ↑' : ' ↓') : ''}`;
    }
    if (!rows.length) {
      body.innerHTML = '<tr><td colspan="9"><div class="empty-state">所选条件没有调用记录。</div></td></tr>';
      return;
    }
    for (const item of rows) {
      const row = document.createElement('tr');
      const clientCell = document.createElement('td');
      clientCell.append(makeFilterButton(item.client_label, `筛选客户端：${item.client_label}`, () => filterTo(item.client_id, modelInput.value)));
      const clientID = document.createElement('span');
      clientID.className = 'provider';
      clientID.textContent = item.client_id;
      clientCell.append(clientID);
      row.append(clientCell);

      const modelCell = document.createElement('td');
      modelCell.append(makeFilterButton(item.model || '未知模型', `筛选模型：${item.model}`, () => filterTo(clientInput.value, item.model)));
      if (item.provider) {
        const provider = document.createElement('span');
        provider.className = 'provider';
        provider.textContent = item.provider;
        modelCell.append(provider);
      }
      row.append(modelCell);
      for (const value of [formatCount(item.requests), item.input_tokens === null ? '—' : formatCount(item.input_tokens), item.output_tokens === null ? '—' : formatCount(item.output_tokens)]) {
        const cell = document.createElement('td');
        cell.className = 'number';
        cell.textContent = value;
        row.append(cell);
      }
      const latencyCell = document.createElement('td');
      latencyCell.className = 'number';
      latencyCell.textContent = validNumber(item.average_latency_ms) === null ? '—' : `${Math.round(item.average_latency_ms).toLocaleString('zh-CN')} ms`;
      row.append(latencyCell);
      const costCell = document.createElement('td');
      costCell.className = 'number cost';
      costCell.textContent = validNumber(item.estimated_cost_usd) === null
        ? (item.unknown_usage_requests ? '用量未知' : (item.unpriced_requests ? '价格未设置' : '—'))
        : formatUSD(item.estimated_cost_usd);
      row.append(costCell);
      const noteCell = document.createElement('td');
      const notes = statusNotes(item);
      const badge = document.createElement('span');
      badge.className = `badge${notes.length ? ' warning' : ''}`;
      badge.textContent = notes.length ? notes.join(' · ') : '完整';
      noteCell.append(badge);
      row.append(noteCell);
      const actionCell = document.createElement('td');
      const action = document.createElement('button');
      action.type = 'button';
      action.className = 'text-button';
      action.textContent = '查看请求';
      action.addEventListener('click', () => {
        filterTo(item.client_id, item.model);
        byID('requests-title').scrollIntoView({ behavior: 'smooth', block: 'start' });
      });
      actionCell.append(action);
      row.append(actionCell);
      body.append(row);
    }
  }

  function renderRequestPage() {
    const body = byID('requests-body');
    body.replaceChildren();
    const pages = Math.max(1, Math.ceil(visibleRequests.length / pageSize));
    requestPage = Math.min(requestPage, pages - 1);
    byID('request-count').textContent = `${visibleRequests.length.toLocaleString('zh-CN')} 条`;
    const pagination = byID('pagination');
    pagination.hidden = visibleRequests.length <= pageSize;
    byID('page-label').textContent = `第 ${requestPage + 1} / ${pages} 页`;
    byID('previous-page').disabled = requestPage === 0;
    byID('next-page').disabled = requestPage >= pages - 1;
    if (!visibleRequests.length) {
      body.innerHTML = '<tr><td colspan="9"><div class="empty-state">所选条件没有请求记录。</div></td></tr>';
      return;
    }
    const slice = visibleRequests.slice(requestPage * pageSize, (requestPage + 1) * pageSize);
    for (const item of slice) {
      const row = document.createElement('tr');
      const date = item.created_at ? new Date(item.created_at) : null;
      const dateCell = document.createElement('td');
      dateCell.textContent = date && Number.isFinite(date.getTime()) ? date.toLocaleString('zh-CN', { timeZone: 'UTC', hour12: false }) : '时间未知';
      row.append(dateCell);
      const clientCell = document.createElement('td');
      clientCell.textContent = item.client_label || '未知客户端';
      row.append(clientCell);
      const modelCell = document.createElement('td');
      modelCell.append(makeFilterButton(item.model || '未知模型', `筛选模型：${item.model}`, () => filterTo(clientInput.value, item.model)));
      if (item.provider) {
        const provider = document.createElement('span');
        provider.className = 'provider';
        provider.textContent = item.provider;
        modelCell.append(provider);
      }
      row.append(modelCell);
      const statusCell = document.createElement('td');
      const failed = item.status === 'failed' || Number(item.status_code) >= 400;
      const badge = document.createElement('span');
      badge.className = `badge${failed ? ' failed' : ''}`;
      badge.textContent = item.status === 'completed' ? `已完成${item.status_code ? ` · ${item.status_code}` : ''}` : item.status === 'failed' ? `失败${item.status_code ? ` · ${item.status_code}` : ''}` : item.status_code ? `${item.status_code}` : '已记录';
      statusCell.append(badge);
      row.append(statusCell);
      for (const value of [item.input_tokens, item.output_tokens]) {
        const cell = document.createElement('td');
        cell.className = 'number';
        cell.textContent = value === null || value === undefined ? '未知' : formatCount(value);
        row.append(cell);
      }
      const latencyCell = document.createElement('td');
      latencyCell.className = 'number';
      latencyCell.textContent = validNumber(item.latency_ms) === null ? '—' : `${formatCount(item.latency_ms)} ms`;
      row.append(latencyCell);
      const costCell = document.createElement('td');
      costCell.className = 'number cost';
      costCell.textContent = validNumber(item.estimated_cost_usd) !== null ? formatUSD(item.estimated_cost_usd) : (item.unknown_usage ? '用量未知' : (item.unpriced ? '价格未设置' : '—'));
      row.append(costCell);
      const idCell = document.createElement('td');
      const link = document.createElement('a');
      link.className = 'request-id';
      link.href = `/dashboard/?request_id=${encodeURIComponent(item.id)}#requests`;
      link.title = `在仪表盘中查看请求 ${item.id}`;
      link.textContent = item.id || '—';
      idCell.append(link);
      row.append(idCell);
      body.append(row);
    }
  }

  function updateExportLinks() {
    const query = queryString();
    byID('summary-export').href = `/dashboard/api/usage-breakdown/export.csv?${query}`;
    byID('requests-export').href = `/dashboard/api/usage-breakdown/requests/export.csv?${query}`;
  }

  async function load() {
    if (!fromInput.value || !toInput.value || fromInput.value > toInput.value) {
      status.textContent = '请选择有效的日期范围，开始日期不能晚于结束日期。';
      status.classList.add('error');
      return;
    }
    if (loading) return;
    loading = true;
    for (const control of filters.elements) control.disabled = true;
    status.textContent = '正在读取网关调用记录…';
    status.classList.remove('error');
    try {
      const data = await getJSON(`/dashboard/api/usage-breakdown?${queryString()}`);
      fillFilters(data);
      breakdownRows = Array.isArray(data.rows) ? data.rows : [];
      visibleRequests = Array.isArray(data.requests) ? data.requests : [];
      resultArea.hidden = false;
      renderKPIs(data);
      renderTrend(visibleRequests);
      renderBreakdownRows();
      requestPage = 0;
      renderRequestPage();
      byID('pricing-basis').textContent = data.pricing_basis || '费用按当前保存的模型单价估算。未知用量或未设置单价的调用不会估算费用。';
      updateExportLinks();
      status.textContent = `已加载 ${formatCount(visibleRequests.length)} 条请求，统计时间为 UTC。`;
    } catch (error) {
      status.textContent = error.message || '无法读取用量记录，请稍后重试。';
      status.classList.add('error');
      if (!resultArea.hidden) byID('trend-note').textContent = '刷新失败，当前显示的是上一次成功加载的数据。';
    } finally {
      loading = false;
      for (const control of filters.elements) control.disabled = false;
    }
  }

  filters.addEventListener('submit', (event) => { event.preventDefault(); load(); });
  for (const button of document.querySelectorAll('[data-range]')) {
    button.addEventListener('click', () => {
      if (loading) return;
      const today = todayUTC();
      toInput.value = today;
      fromInput.value = button.dataset.range === 'month' ? `${today.slice(0, 7)}-01` : dayBefore(today, Number(button.dataset.range) - 1);
      load();
    });
  }
  for (const header of document.querySelectorAll('[data-sort]')) {
    header.querySelector('button').addEventListener('click', () => {
      if (sort.key === header.dataset.sort) sort.direction = sort.direction === 'asc' ? 'desc' : 'asc';
      else {
        sort.key = header.dataset.sort;
        sort.direction = header.dataset.sort === 'estimated_cost_usd' ? 'desc' : 'asc';
      }
      renderBreakdownRows();
    });
  }
  byID('previous-page').addEventListener('click', () => { requestPage -= 1; renderRequestPage(); });
  byID('next-page').addEventListener('click', () => { requestPage += 1; renderRequestPage(); });

  const params = new URLSearchParams(window.location.search);
  const today = todayUTC();
  toInput.max = today;
  fromInput.value = params.get('from') || `${today.slice(0, 7)}-01`;
  toInput.value = params.get('to') || today;
  const initialModel = params.get('model') || '';
  const initialClient = params.get('client_id') || '';
  if (initialModel) modelInput.add(new Option(initialModel, initialModel));
  if (initialClient) clientInput.add(new Option(initialClient, initialClient));
  modelInput.value = initialModel;
  clientInput.value = initialClient;
  load();
})();
