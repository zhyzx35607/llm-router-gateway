(() => {
  'use strict';

  const byID = (id) => document.getElementById(id);
  const filters = byID('filters');
  const fromInput = byID('from');
  const toInput = byID('to');
  const modelInput = byID('model');
  const status = byID('load-status');
  const resultArea = byID('results');
  const pageSize = 25;
  const palette = ['#247a69', '#4c97aa', '#758bc0', '#ad80bd', '#cb9064', '#a4a34c', '#d27783', '#5c829e', '#78a88d', '#ba8065'];
  let visibleRequests = [];
  let requestPage = 0;
  let loading = false;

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
  const escapeText = (value) => String(value ?? '').replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]));

  function queryString() {
    const params = new URLSearchParams({ from: fromInput.value, to: toInput.value });
    if (modelInput.value) params.set('model', modelInput.value);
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

  function fillModels(summary, selected) {
    const names = new Set();
    for (const row of summary.days || []) if (row.model) names.add(row.model);
    for (const price of summary.prices || []) if (price.model) names.add(price.model);
    if (selected) names.add(selected);
    const sorted = [...names].sort((a, b) => a.localeCompare(b, 'zh-CN'));
    modelInput.replaceChildren(new Option('全部模型', ''), ...sorted.map((name) => new Option(name, name)));
    modelInput.value = selected;
  }

  function aggregate(rows, keys) {
    const groups = new Map();
    for (const row of rows) {
      const key = keys.map((name) => row[name] || '').join('\u0000');
      let group = groups.get(key);
      if (!group) {
        group = { date: row.date, model: row.model || '未知模型', provider: row.provider || '', requests: 0, input: null, output: null, cached: null, cost: 0, hasCost: false, unknown: 0, unpriced: 0 };
        groups.set(key, group);
      }
      group.requests += count(row.requests);
      for (const [source, target] of [['input_tokens', 'input'], ['output_tokens', 'output'], ['cached_input_tokens', 'cached']]) {
        const value = validNumber(row[source]);
        if (value !== null) group[target] = (group[target] ?? 0) + value;
      }
      const cost = validNumber(row.estimated_cost_usd);
      if (cost !== null) { group.cost += cost; group.hasCost = true; }
      group.unknown += count(row.unknown_usage_requests);
      group.unpriced += count(row.unpriced_requests);
    }
    return [...groups.values()];
  }

  function statusNotes(row) {
    const notes = [];
    if (row.unknown) notes.push(`${formatCount(row.unknown)} 笔用量未知`);
    if (row.unpriced) notes.push(`${formatCount(row.unpriced)} 笔价格未设置`);
    return notes;
  }

  function costLabel(row) {
    if (!row.hasCost) return row.unknown ? '用量未知' : (row.unpriced ? '价格未设置' : '—');
    return formatUSD(row.cost);
  }

  function renderKPIs(rows) {
    const totals = aggregate(rows, [] )[0] || { requests: 0, input: null, output: null, cached: null, cost: 0, hasCost: false, unknown: 0, unpriced: 0 };
    const costCoverageIncomplete = totals.unknown > 0 || totals.unpriced > 0;
    byID('total-cost').textContent = !rows.length ? 'USD 0.000000' : (totals.hasCost ? formatUSD(totals.cost) : (totals.unknown ? '用量未知' : '价格未设置'));
    byID('cost-note').textContent = rows.length ? (costCoverageIncomplete ? `部分费用可估算 · ${statusNotes(totals).join(' · ')}` : '范围内费用均可估算') : '所选日期没有记录';
    byID('total-requests').textContent = formatCount(totals.requests);
    byID('token-note').textContent = `${formatCount(totals.input)} 输入 · ${formatCount(totals.output)} 输出${totals.unknown ? ` · ${formatCount(totals.unknown)} 笔令牌量不完整` : ''}`;
    byID('total-tokens').textContent = (count(totals.input) + count(totals.output)).toLocaleString('zh-CN');
    byID('total-models').textContent = formatCount(new Set(rows.map((row) => row.model)).size);
    byID('model-note').textContent = rows.length ? `${formatCount(new Set(rows.map((row) => row.provider).filter(Boolean)).size)} 个服务商` : '所选日期没有记录';
  }

  function renderTrend(rows) {
    const trend = byID('trend');
    const legend = byID('legend');
    trend.replaceChildren();
    legend.replaceChildren();
    let dates = [];
    const cursor = new Date(`${fromInput.value}T00:00:00Z`);
    const end = new Date(`${toInput.value}T00:00:00Z`);
    const sparseDates = (end - cursor) / 86400000 > 366;
    if (sparseDates) {
      dates = [...new Set([fromInput.value, ...rows.map((row) => row.date), toInput.value])].sort();
    } else {
      while (cursor <= end) {
        dates.push(cursor.toISOString().slice(0, 10));
        cursor.setUTCDate(cursor.getUTCDate() + 1);
      }
    }
    const models = [...new Set(rows.map((row) => row.model || '未知模型'))].sort((a, b) => a.localeCompare(b, 'zh-CN'));
    const byDateModel = new Map();
    const totalsByModel = new Map(aggregate(rows, ['model']).map((row) => [row.model, row]));
    for (const row of rows) {
      const key = `${row.date}\u0000${row.model || '未知模型'}`;
      let aggregateRow = byDateModel.get(key);
      if (!aggregateRow) { aggregateRow = { cost: 0, hasCost: false, unknown: 0, unpriced: 0 }; byDateModel.set(key, aggregateRow); }
      const cost = validNumber(row.estimated_cost_usd);
      if (cost !== null) { aggregateRow.cost += cost; aggregateRow.hasCost = true; }
      aggregateRow.unknown += count(row.unknown_usage_requests);
      aggregateRow.unpriced += count(row.unpriced_requests);
    }
    models.forEach((model, index) => {
      const color = palette[index % palette.length];
      const entry = document.createElement('button');
      entry.type = 'button';
      entry.title = `仅查看 ${model}`;
      entry.innerHTML = `<span class="swatch" style="background:${color}"></span>${escapeText(model)} <span class="legend-amount">${escapeText(costLabel(totalsByModel.get(model)))}</span>`;
      entry.addEventListener('click', () => { if (!loading) { modelInput.value = model; load(); } });
      legend.append(entry);
    });
    byID('trend-note').textContent = (sparseDates ? '日期跨度超过一年，图表覆盖完整范围，仅显示有调用的日期及范围首尾，相邻柱形不代表连续日期。' : '') + (rows.reduce((sum, row) => sum + count(row.unknown_usage_requests) + count(row.unpriced_requests), 0)
      ? '存在未知用量或未设置单价的调用，图中仅汇总可估算费用。缺少可估算费用的日期与模型不会显示为零。'
      : '图表按日汇总可估算费用；没有调用的日期以零显示。');

    if (!rows.length) {
      trend.innerHTML = '<div class="empty-state">所选日期和模型没有调用记录。<br>试试其他日期范围，或完成一次真实网关调用。</div>';
      return;
    }
    if (!models.length) { trend.innerHTML = '<div class="empty-state">所选范围暂无模型记录。</div>'; return; }

    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    const W = Math.max(560, trend.clientWidth - 40, dates.length * 18 + 86);
    const H = 250;
    const left = 55; const right = 12; const top = 16; const bottom = 43;
    const plotH = H - top - bottom;
    const max = Math.max(0, ...dates.map((date) => models.reduce((sum, model) => sum + (byDateModel.get(`${date}\u0000${model}`)?.cost || 0), 0)));
    const axisMax = max > 0 ? max * 1.12 : 1;
    svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
    svg.style.minWidth = `${W}px`;
    svg.setAttribute('role', 'img');
    svg.setAttribute('aria-label', `所选日期内 ${models.length} 个模型的逐日估算费用趋势`);

    for (let i = 0; i <= 4; i += 1) {
      const y = top + plotH * i / 4;
      const line = document.createElementNS(ns, 'line');
      line.setAttribute('x1', String(left)); line.setAttribute('x2', String(W - right)); line.setAttribute('y1', String(y)); line.setAttribute('y2', String(y)); line.setAttribute('class', 'grid-line'); svg.append(line);
      const value = document.createElementNS(ns, 'text');
      value.setAttribute('x', String(left - 8)); value.setAttribute('y', String(y + 3)); value.setAttribute('text-anchor', 'end');
      value.textContent = max > 0 ? (axisMax * (1 - i / 4)).toPrecision(2).replace(/\.0(?=e|$)/, '') : '0'; svg.append(value);
    }
    const step = (W - left - right) / dates.length;
    const barW = Math.max(3, Math.min(18, step * .58));
    const labelEvery = Math.max(1, Math.ceil(dates.length / 12));
    dates.forEach((date, dateIndex) => {
      const x = left + step * dateIndex + (step - barW) / 2;
      let stacked = 0;
      let missing = false;
      const missingParts = [];
      models.forEach((model, modelIndex) => {
        const item = byDateModel.get(`${date}\u0000${model}`);
        if (!item) return;
        if (item.hasCost && item.cost > 0) {
          const height = Math.max(1, item.cost / axisMax * plotH);
          const bar = document.createElementNS(ns, 'rect');
          bar.setAttribute('x', String(x)); bar.setAttribute('y', String(top + plotH - (stacked + height))); bar.setAttribute('width', String(barW)); bar.setAttribute('height', String(height)); bar.setAttribute('rx', '2'); bar.setAttribute('fill', palette[modelIndex % palette.length]); bar.setAttribute('class', 'cost-bar');
          bar.setAttribute('tabindex', '0'); bar.setAttribute('role', 'img'); bar.setAttribute('aria-label', `${date}，${model}，${formatUSD(item.cost)}${item.unknown ? `，${item.unknown} 笔用量未知` : ''}${item.unpriced ? `，${item.unpriced} 笔价格未设置` : ''}`);
          const title = document.createElementNS(ns, 'title');
          title.textContent = `${date} · ${model} · ${formatUSD(item.cost)}${item.unknown ? ` · ${item.unknown} 笔用量未知` : ''}${item.unpriced ? ` · ${item.unpriced} 笔价格未设置` : ''}`;
          bar.append(title);
          svg.append(bar); stacked += height;
        }
        if (!item.hasCost && (item.unknown || item.unpriced)) { missing = true; missingParts.push(`${model}：${item.unknown ? `${item.unknown} 笔用量未知` : ''}${item.unpriced ? `${item.unknown ? '，' : ''}${item.unpriced} 笔价格未设置` : ''}`); }
      });
      if (missing) {
        const marker = document.createElementNS(ns, 'circle');
        marker.setAttribute('cx', String(x + barW / 2)); marker.setAttribute('cy', String(top + plotH - stacked - (stacked > 0 ? 6 : 0))); marker.setAttribute('r', '3'); marker.setAttribute('fill', '#d99a35');
        const title = document.createElementNS(ns, 'title');
        title.textContent = `${date} · 未估算费用：${missingParts.join('；')}`;
        marker.append(title); svg.append(marker);
      }
      if (dateIndex % labelEvery === 0 || dateIndex === dates.length - 1) {
        const label = document.createElementNS(ns, 'text'); label.setAttribute('x', String(x + barW / 2)); label.setAttribute('y', String(H - 18)); label.setAttribute('text-anchor', 'middle');
        label.textContent = date.slice(5); svg.append(label);
      }
    });
    trend.append(svg);
  }

  function setModelFilterButton(name) {
    const button = document.createElement('button');
    button.type = 'button'; button.className = 'model-name'; button.textContent = name;
    button.title = `筛选模型：${name}`;
    button.addEventListener('click', () => { if (!loading) { modelInput.value = name; load(); } });
    return button;
  }

  function renderModels(rows) {
    const body = byID('models-body');
    body.replaceChildren();
    const summary = aggregate(rows, ['model', 'provider']).sort((a, b) => (b.hasCost ? b.cost : -1) - (a.hasCost ? a.cost : -1) || a.model.localeCompare(b.model, 'zh-CN') || a.provider.localeCompare(b.provider, 'zh-CN'));
    if (!summary.length) {
      body.innerHTML = '<tr><td colspan="7"><div class="empty-state">所选日期和模型没有调用记录。</div></td></tr>';
      return;
    }
    for (const item of summary) {
      const row = document.createElement('tr');
      const modelCell = document.createElement('td');
      modelCell.append(setModelFilterButton(item.model));
      if (item.provider) { const provider = document.createElement('span'); provider.className = 'provider'; provider.textContent = item.provider; modelCell.append(provider); }
      row.append(modelCell);
      for (const value of [formatCount(item.requests), item.input === null ? '—' : formatCount(item.input), item.output === null ? '—' : formatCount(item.output), item.cached === null ? '—' : formatCount(item.cached)]) {
        const cell = document.createElement('td'); cell.className = 'number'; cell.textContent = value; row.append(cell);
      }
      const costCell = document.createElement('td'); costCell.className = 'number cost'; costCell.textContent = costLabel(item); row.append(costCell);
      const noteCell = document.createElement('td');
      const notes = statusNotes(item);
      if (notes.length) { const badge = document.createElement('span'); badge.className = 'badge warning'; badge.textContent = notes.join(' · '); noteCell.append(badge); }
      else { const badge = document.createElement('span'); badge.className = 'badge'; badge.textContent = '完整'; noteCell.append(badge); }
      row.append(noteCell);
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
      body.innerHTML = '<tr><td colspan="7"><div class="empty-state">所选日期和模型没有请求记录。</div></td></tr>';
      return;
    }
    const slice = visibleRequests.slice(requestPage * pageSize, (requestPage + 1) * pageSize);
    for (const item of slice) {
      const row = document.createElement('tr');
      const date = item.created_at ? new Date(item.created_at) : null;
      const dateCell = document.createElement('td');
      dateCell.textContent = date && Number.isFinite(date.getTime()) ? date.toLocaleString('zh-CN', { timeZone: 'UTC', hour12: false }) : '时间未知';
      row.append(dateCell);
      const modelCell = document.createElement('td');
      modelCell.append(setModelFilterButton(item.model || '未知模型'));
      if (item.provider) { const provider = document.createElement('span'); provider.className = 'provider'; provider.textContent = item.provider; modelCell.append(provider); }
      row.append(modelCell);
      const statusCell = document.createElement('td');
      const failed = item.status === 'failed' || Number(item.status_code) >= 400;
      const badge = document.createElement('span'); badge.className = `badge${failed ? ' failed' : ''}`;
      badge.textContent = item.status === 'completed' ? `已完成${item.status_code ? ` · ${item.status_code}` : ''}` : item.status === 'failed' ? `失败${item.status_code ? ` · ${item.status_code}` : ''}` : item.status_code ? `${item.status_code}` : '已记录';
      statusCell.append(badge); row.append(statusCell);
      const usage = item.usage || {};
      const input = validNumber(usage.input_tokens); const output = validNumber(usage.output_tokens);
      for (const value of [input === null ? '未知' : formatCount(input), output === null ? '未知' : formatCount(output)]) { const cell = document.createElement('td'); cell.className = 'number'; cell.textContent = value; row.append(cell); }
      const costCell = document.createElement('td'); costCell.className = 'number cost'; costCell.textContent = item.estimated_cost_usd !== null && item.estimated_cost_usd !== undefined ? formatUSD(item.estimated_cost_usd) : (item.unknown_usage ? '用量未知' : (item.unpriced ? '价格未设置' : '—')); row.append(costCell);
      const idCell = document.createElement('td'); idCell.className = 'request-id'; idCell.title = item.id || ''; idCell.textContent = item.id || '—'; row.append(idCell);
      body.append(row);
    }
  }

  function updateExportLinks() {
    const query = queryString();
    byID('summary-export').href = `/dashboard/api/usage-costs/export.csv?${query}`;
    byID('requests-export').href = `/dashboard/api/usage-costs/requests/export.csv?${query}`;
  }

  async function load() {
    if (!fromInput.value || !toInput.value || fromInput.value > toInput.value) {
      status.textContent = '请选择有效的日期范围，开始日期不能晚于结束日期。'; status.classList.add('error'); return;
    }
    if (loading) return;
    loading = true;
    for (const control of filters.elements) control.disabled = true;
    status.textContent = '正在读取网关调用记录…'; status.classList.remove('error');
    try {
      const query = queryString();
      const summaryQuery = new URLSearchParams(query);
      summaryQuery.delete('model');
      const selected = modelInput.value;
      const [summary, requestBody] = await Promise.all([
        getJSON(`/dashboard/api/usage-costs?${summaryQuery}`),
        getJSON(`/dashboard/api/usage-costs/requests?${query}`),
      ]);
      fillModels(summary, selected);
      const allRows = Array.isArray(summary.days) ? summary.days : [];
      const rows = selected ? allRows.filter((row) => row.model === selected) : allRows;
      const requests = Array.isArray(requestBody.requests) ? requestBody.requests : [];
      resultArea.hidden = false;
      renderKPIs(rows);
      renderTrend(rows);
      renderModels(rows);
      visibleRequests = requests;
      requestPage = 0;
      renderRequestPage();
      byID('pricing-basis').textContent = summary.pricing_basis || '费用为估算值，按每千令牌单价计算。未知用量与未配置单价的调用不会估算费用。';
      updateExportLinks();
      status.textContent = `已加载 ${formatCount(requests.length)} 条请求，统计时间为 UTC。`;
    } catch (error) {
      status.textContent = error.message || '无法读取用量记录，请稍后重试。'; status.classList.add('error');
      if (!resultArea.hidden) { byID('trend-note').textContent = '刷新失败，当前显示的是上一次成功加载的数据。'; }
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
  byID('previous-page').addEventListener('click', () => { requestPage -= 1; renderRequestPage(); });
  byID('next-page').addEventListener('click', () => { requestPage += 1; renderRequestPage(); });

  toInput.max = todayUTC();
  fromInput.value = `${todayUTC().slice(0, 7)}-01`;
  toInput.value = todayUTC();
  load();
})();
