(() => {
  'use strict';

  const byID = (id) => document.getElementById(id);
  const form = byID('usage-trends-filters');
  if (!form) return;

  const fromInput = byID('usage-trends-from');
  const toInput = byID('usage-trends-to');
  const modelInput = byID('usage-trends-model');
  const status = byID('usage-trends-status');
  const results = byID('usage-trends-results');
  const palette = ['#b9f27c', '#55a6ba', '#9c82d5', '#e09a68', '#d4778c', '#75b293', '#d4c15d', '#6c91c5', '#bf82b7', '#71bdc4'];
  const svgNS = 'http://www.w3.org/2000/svg';
  let loadID = 0;
  let loading = false;

  const valueOrNull = (value) => value === null || value === undefined || value === '' || !Number.isFinite(Number(value)) ? null : Number(value);
  const number = (value) => valueOrNull(value) ?? 0;
  const formatCount = (value) => number(value).toLocaleString('zh-CN');
  const formatLatency = (value) => {
    const ms = valueOrNull(value);
    return ms === null ? '—' : `${ms.toLocaleString('zh-CN', { maximumFractionDigits: 1 })} 毫秒`;
  };
  const formatPercent = (value) => {
    const rate = valueOrNull(value);
    return rate === null ? '—' : `${(rate * 100).toLocaleString('zh-CN', { maximumFractionDigits: 2 })}%`;
  };
  const formatPercentNumber = (value) => `${value.toLocaleString('zh-CN', { maximumFractionDigits: 2 })}%`;
  const formatShort = (value) => {
    if (value >= 1_000_000) return `${(value / 1_000_000).toLocaleString('zh-CN', { maximumFractionDigits: 1 })}M`;
    if (value >= 1_000) return `${(value / 1_000).toLocaleString('zh-CN', { maximumFractionDigits: 1 })}k`;
    return Math.round(value).toLocaleString('zh-CN');
  };
  const todayUTC = () => new Date().toISOString().slice(0, 10);
  const dateOffset = (date, days) => {
    const result = new Date(`${date}T00:00:00Z`);
    result.setUTCDate(result.getUTCDate() + days);
    return result.toISOString().slice(0, 10);
  };
  const modelName = (row) => row.model || '未知模型';

  function getQuery() {
    const query = new URLSearchParams({ from: fromInput.value, to: toInput.value });
    if (modelInput.value) query.set('model', modelInput.value);
    return query;
  }

  function updateExportLink() {
    byID('usage-trends-export').href = `/dashboard/api/usage-trends/export.csv?${getQuery()}`;
  }

  async function getJSON(url) {
    const response = await fetch(url, { headers: { Accept: 'application/json' } });
    if (!response.ok) {
      let message = `读取失败（${response.status}）`;
      try { message = (await response.json()).error || message; } catch { /* Keep the HTTP status. */ }
      throw new Error(message);
    }
    return response.json();
  }

  function fillModels(names, selected) {
    const sorted = [...new Set(names.filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN'));
    modelInput.replaceChildren(new Option('全部模型', ''), ...sorted.map((name) => new Option(name, name)));
    if (selected && !sorted.includes(selected)) modelInput.add(new Option(selected, selected));
    modelInput.value = selected || '';
  }

  function svgNode(tag, attributes = {}) {
    const node = document.createElementNS(svgNS, tag);
    for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, String(value));
    return node;
  }

  function addTitle(node, text) {
    const title = svgNode('title');
    title.textContent = text;
    node.append(title);
    return node;
  }

  function makeLegend(target, models) {
    target.replaceChildren();
    models.forEach((model, index) => {
      const item = document.createElement('span');
      item.className = 'usage-trends-legend-item';
      item.title = model;
      const mark = document.createElement('i');
      mark.className = 'usage-trends-legend-mark';
      mark.style.backgroundColor = palette[index % palette.length];
      const label = document.createElement('span');
      label.textContent = model;
      item.append(mark, label);
      target.append(item);
    });
  }

  function makeDateAxis(svg, dates, x, baseline, plotWidth) {
    const step = Math.max(1, Math.ceil(dates.length / 8));
    dates.forEach((date, index) => {
      if (index % step !== 0 && index !== dates.length - 1) return;
      const label = svgNode('text', { x: x(index), y: baseline + 20, 'text-anchor': 'middle', class: 'axis-label' });
      label.textContent = date.slice(5);
      svg.append(label);
    });
    svg.append(svgNode('line', { x1: 48, y1: baseline, x2: 48 + plotWidth, y2: baseline, class: 'axis-line' }));
  }

  function noChartData(container, message) {
    const svg = svgNode('svg', { viewBox: '0 0 940 190', role: 'img', 'aria-label': message });
    const label = svgNode('text', { x: 470, y: 99, 'text-anchor': 'middle', class: 'chart-empty' });
    label.textContent = message;
    svg.append(label);
    container.replaceChildren(svg);
  }

  function groupMetric(rows, selector) {
    const values = new Map();
    const models = new Set();
    rows.forEach((row) => {
      const date = row.date;
      const model = modelName(row);
      models.add(model);
      const amount = selector(row);
      if (amount === null) return;
      const key = `${date}\u0000${model}`;
      values.set(key, (values.get(key) || 0) + amount);
    });
    return { values, models: [...models].sort((a, b) => a.localeCompare(b, 'zh-CN')) };
  }

  function renderStackedChart(container, legend, rows, dates, selector, label, emptyMessage) {
    const grouped = groupMetric(rows, selector);
    const models = grouped.models.filter((model) => dates.some((date) => (grouped.values.get(`${date}\u0000${model}`) || 0) > 0));
    makeLegend(legend, models);
    if (!models.length || !dates.length) { noChartData(container, emptyMessage); return; }

    const width = 940;
    const height = 190;
    const left = 48;
    const right = 8;
    const top = 9;
    const baseline = 152;
    const plotWidth = width - left - right;
    const plotHeight = baseline - top;
    const slotWidth = plotWidth / dates.length;
    const totals = dates.map((date) => models.reduce((sum, model) => sum + (grouped.values.get(`${date}\u0000${model}`) || 0), 0));
    const maximum = Math.max(...totals, 0);
    if (!maximum) { noChartData(container, emptyMessage); return; }
    const upper = Math.ceil(maximum / 4) * 4 || 1;
    const svg = svgNode('svg', { viewBox: `0 0 ${width} ${height}`, role: 'img', 'aria-label': `${label}趋势` });
    for (let tick = 0; tick <= 4; tick += 1) {
      const y = baseline - (plotHeight * tick / 4);
      svg.append(svgNode('line', { x1: left, y1: y, x2: width - right, y2: y, class: tick === 0 ? 'axis-line' : 'grid-line' }));
      const text = svgNode('text', { x: left - 7, y: y + 3, 'text-anchor': 'end', class: 'axis-label' });
      text.textContent = formatShort(upper * tick / 4);
      svg.append(text);
    }
    const barWidth = Math.max(1.5, Math.min(21, slotWidth * 0.68));
    dates.forEach((date, dateIndex) => {
      let stackHeight = 0;
      const center = left + slotWidth * (dateIndex + 0.5);
      models.forEach((model, modelIndex) => {
        const value = grouped.values.get(`${date}\u0000${model}`) || 0;
        if (!value) return;
        const barHeight = value / upper * plotHeight;
        const rect = svgNode('rect', {
          x: center - barWidth / 2,
          y: baseline - stackHeight - barHeight,
          width: barWidth,
          height: Math.max(0.7, barHeight),
          rx: Math.min(2, barWidth / 3),
          fill: palette[models.indexOf(model) % palette.length],
        });
        addTitle(rect, `${date} · ${model} · ${formatCount(value)} ${label}`);
        svg.append(rect);
        stackHeight += barHeight;
      });
    });
    makeDateAxis(svg, dates, (index) => left + slotWidth * (index + 0.5), baseline, plotWidth);
    container.replaceChildren(svg);
  }

  function renderLatencyChart(container, legend, rows, dates, emptyRequestMessage) {
    const byModelDate = new Map();
    const modelSet = new Set();
    rows.forEach((row) => {
      const latency = valueOrNull(row.average_latency_ms);
      const model = modelName(row);
      modelSet.add(model);
      if (latency !== null) byModelDate.set(`${model}\u0000${row.date}`, latency);
    });
    const models = [...modelSet].filter((model) => dates.some((date) => byModelDate.has(`${model}\u0000${date}`))).sort((a, b) => a.localeCompare(b, 'zh-CN'));
    makeLegend(legend, models);
    if (!models.length || !dates.length) { noChartData(container, emptyRequestMessage || '所选范围没有响应耗时记录'); return; }

    const width = 940;
    const height = 190;
    const left = 48;
    const right = 8;
    const top = 9;
    const baseline = 152;
    const plotWidth = width - left - right;
    const plotHeight = baseline - top;
    const slotWidth = plotWidth / Math.max(1, dates.length - 1);
    const values = [...byModelDate.values()];
    const maximum = Math.max(...values, 1);
    const upper = Math.ceil(maximum / 4) * 4 || 1;
    const svg = svgNode('svg', { viewBox: `0 0 ${width} ${height}`, role: 'img', 'aria-label': '每日平均响应耗时趋势' });
    for (let tick = 0; tick <= 4; tick += 1) {
      const y = baseline - (plotHeight * tick / 4);
      svg.append(svgNode('line', { x1: left, y1: y, x2: width - right, y2: y, class: tick === 0 ? 'axis-line' : 'grid-line' }));
      const text = svgNode('text', { x: left - 7, y: y + 3, 'text-anchor': 'end', class: 'axis-label' });
      text.textContent = formatShort(upper * tick / 4);
      svg.append(text);
    }
    const x = (index) => dates.length <= 1 ? left + plotWidth / 2 : left + slotWidth * index;
    models.forEach((model, modelIndex) => {
      const color = palette[modelIndex % palette.length];
      let path = '';
      let segmentOpen = false;
      dates.forEach((date, index) => {
        const value = byModelDate.get(`${model}\u0000${date}`);
        if (value === undefined) { segmentOpen = false; return; }
        const px = x(index);
        const py = baseline - (value / upper * plotHeight);
        path += `${segmentOpen ? ' L' : ' M'}${px.toFixed(2)} ${py.toFixed(2)}`;
        segmentOpen = true;
        const circle = svgNode('circle', { cx: px, cy: py, r: 2.6, fill: color, class: 'series-dot' });
        addTitle(circle, `${date} · ${model} · ${formatLatency(value)}`);
        svg.append(circle);
      });
      if (path) svg.append(svgNode('path', { d: path, stroke: color, class: 'series-line' }));
    });
    makeDateAxis(svg, dates, x, baseline, plotWidth);
    container.replaceChildren(svg);
  }

  function renderErrorChart(container, legend, rows, dates, emptyRequestMessage) {
    const byModelDate = new Map();
    const modelSet = new Set();
    rows.forEach((row) => {
      const errorRate = valueOrNull(row.failure_rate);
      const model = modelName(row);
      modelSet.add(model);
      if (errorRate !== null) {
        byModelDate.set(`${model}\u0000${row.date}`, {
          errorRate,
          failedRequests: valueOrNull(row.failures),
        });
      }
    });
    const models = [...modelSet].filter((model) => dates.some((date) => byModelDate.has(`${model}\u0000${date}`))).sort((a, b) => a.localeCompare(b, 'zh-CN'));
    makeLegend(legend, models);
    if (!models.length || !dates.length) {
      noChartData(container, emptyRequestMessage || '所选范围没有可用的错误率记录');
      return;
    }

    const width = 940;
    const height = 190;
    const left = 48;
    const right = 8;
    const top = 9;
    const baseline = 152;
    const plotWidth = width - left - right;
    const plotHeight = baseline - top;
    const slotWidth = plotWidth / Math.max(1, dates.length - 1);
    const maximum = Math.max(...[...byModelDate.values()].map((point) => point.errorRate * 100), 0);
    const upper = maximum > 0 ? Math.ceil(maximum / 4) * 4 : 1;
    const svg = svgNode('svg', { viewBox: `0 0 ${width} ${height}`, role: 'img', 'aria-label': '每日错误率趋势' });
    for (let tick = 0; tick <= 4; tick += 1) {
      const tickY = baseline - (plotHeight * tick / 4);
      svg.append(svgNode('line', { x1: left, y1: tickY, x2: width - right, y2: tickY, class: tick === 0 ? 'axis-line' : 'grid-line' }));
      const text = svgNode('text', { x: left - 7, y: tickY + 3, 'text-anchor': 'end', class: 'axis-label' });
      text.textContent = formatPercentNumber(upper * tick / 4);
      svg.append(text);
    }
    const positionAt = (index) => dates.length <= 1 ? left + plotWidth / 2 : left + slotWidth * index;
    models.forEach((model, modelIndex) => {
      const color = palette[modelIndex % palette.length];
      let path = '';
      let segmentOpen = false;
      dates.forEach((date, index) => {
        const point = byModelDate.get(`${model}\u0000${date}`);
        if (point === undefined) { segmentOpen = false; return; }
        const px = positionAt(index);
        const py = baseline - ((point.errorRate * 100) / upper * plotHeight);
        path += `${segmentOpen ? ' L' : ' M'}${px.toFixed(2)} ${py.toFixed(2)}`;
        segmentOpen = true;
        const circle = svgNode('circle', { cx: px, cy: py, r: 2.6, fill: color, class: 'series-dot' });
        const failedRequests = point.failedRequests === null ? '失败请求数未知' : `${formatCount(point.failedRequests)} 次失败请求`;
        addTitle(circle, `${date} · ${model} · ${formatPercent(point.errorRate)} · ${failedRequests}`);
        svg.append(circle);
      });
      if (path) svg.append(svgNode('path', { d: path, stroke: color, class: 'series-line' }));
    });
    makeDateAxis(svg, dates, positionAt, baseline, plotWidth);
    container.replaceChildren(svg);
  }

  function dateRange(from, to) {
    const result = [];
    const cursor = new Date(`${from}T00:00:00Z`);
    const end = new Date(`${to}T00:00:00Z`);
    while (cursor <= end) {
      result.push(cursor.toISOString().slice(0, 10));
      cursor.setUTCDate(cursor.getUTCDate() + 1);
    }
    return result;
  }

  function render(data) {
    const summary = data.summary || {};
    const rows = Array.isArray(data.daily) ? data.daily : [];
    const from = data.from || fromInput.value;
    const to = data.to || toInput.value;
    const selected = data.model || modelInput.value;
    fromInput.value = from;
    toInput.value = to;
    fillModels([...(data.models || []), ...rows.map(modelName), ...(selected ? [selected] : [])], selected);
    byID('usage-trends-requests').textContent = formatCount(summary.requests);
    byID('usage-trends-failed').textContent = formatCount(summary.failures);
    byID('usage-trends-error-rate').textContent = formatPercent(summary.failure_rate);
    byID('usage-trends-latency').textContent = formatLatency(summary.average_latency_ms);
    byID('usage-trends-input').textContent = valueOrNull(summary.input_tokens) === null ? '—' : formatCount(summary.input_tokens);
    byID('usage-trends-output').textContent = valueOrNull(summary.output_tokens) === null ? '—' : formatCount(summary.output_tokens);

    const dates = dateRange(from, to);
    const availableRequests = valueOrNull(data.available_requests);
    const requests = number(summary.requests);
    const emptyRequestMessage = selected && availableRequests > 0
      ? '所选日期范围内有请求记录，但没有与所选模型匹配的请求。'
      : '所选日期范围内没有已记录的请求。';
    const emptyChartMessage = requests ? '所选范围没有调用记录' : emptyRequestMessage;
    renderStackedChart(byID('usage-trends-calls'), byID('usage-trends-calls-legend'), rows, dates, (row) => valueOrNull(row.requests), '调用', emptyChartMessage);
    renderErrorChart(byID('usage-trends-errors'), byID('usage-trends-errors-legend'), rows, dates, requests ? null : emptyRequestMessage);
    renderLatencyChart(byID('usage-trends-latency-chart'), byID('usage-trends-latency-legend'), rows, dates, requests ? null : emptyRequestMessage);
    renderStackedChart(byID('usage-trends-tokens'), byID('usage-trends-tokens-legend'), rows, dates, (row) => valueOrNull(row.total_tokens), '令牌', '所选范围没有令牌用量记录');
    updateExportLink();
  }

  async function load() {
    if (!fromInput.value || !toInput.value || fromInput.value > toInput.value) {
      status.textContent = '请选择有效的日期范围，开始日期不能晚于结束日期。';
      status.classList.add('error');
      return;
    }
    if (loading) return;
    loading = true;
    const currentLoad = ++loadID;
    form.querySelectorAll('input, select, button').forEach((control) => { control.disabled = true; });
    status.textContent = '正在读取网关调用记录…';
    status.classList.remove('error');
    updateExportLink();
    try {
      const data = await getJSON(`/dashboard/api/usage-trends?${getQuery()}`);
      if (currentLoad !== loadID) return;
      render(data);
      results.hidden = false;
      const requests = number(data.summary?.requests);
      const selected = data.model || modelInput.value;
      const availableRequests = valueOrNull(data.available_requests);
      status.textContent = requests
        ? `已读取 ${formatCount(requests)} 次调用。`
        : selected && availableRequests > 0
          ? '所选日期范围内有请求记录，但没有与所选模型匹配的请求。'
          : '所选日期范围内没有已记录的请求。';
    } catch (error) {
      if (currentLoad !== loadID) return;
      results.hidden = true;
      status.textContent = error.message || '读取调用记录失败。';
      status.classList.add('error');
    } finally {
      if (currentLoad === loadID) {
        loading = false;
        form.querySelectorAll('input, select, button').forEach((control) => { control.disabled = false; });
      }
    }
  }

  form.addEventListener('submit', (event) => { event.preventDefault(); load(); });
  form.querySelectorAll('input, select').forEach((control) => control.addEventListener('change', updateExportLink));
  form.querySelectorAll('[data-usage-range]').forEach((button) => button.addEventListener('click', () => {
    const today = todayUTC();
    toInput.value = today;
    fromInput.value = dateOffset(today, 1 - Number(button.dataset.usageRange));
    load();
  }));

  const today = todayUTC();
  toInput.value = today;
  fromInput.value = dateOffset(today, -6);
  updateExportLink();
  load();
})();
