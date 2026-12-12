const byID = (id) => document.getElementById(id);
const filterForm = byID('filters');
const fromInput = byID('from');
const toInput = byID('to');
const modelInput = byID('model');
const statusLine = byID('load-status');
const results = byID('results');
const exportLink = byID('export-link');
const daysBody = byID('days-body');
const pricesBody = byID('prices-body');
const money = new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 6 });
const integers = new Intl.NumberFormat('zh-CN');
let currentPrices = [];
let initialModel = '';

function utcDate(date) {
  return `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, '0')}-${String(date.getUTCDate()).padStart(2, '0')}`;
}

function setDefaultRange() {
  const params = new URLSearchParams(location.search);
  const today = new Date();
  const start = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() - 6));
  fromInput.value = params.get('from') || utcDate(start);
  toInput.value = params.get('to') || utcDate(today);
  initialModel = params.get('model') || '';
}

function queryString(model = modelInput.value) {
  const query = new URLSearchParams({ from: fromInput.value, to: toInput.value });
  if (model) query.set('model', model);
  return query.toString();
}

async function jsonRequest(url, options = {}) {
  const response = await fetch(url, options);
  let body;
  try { body = await response.json(); } catch { body = {}; }
  if (!response.ok) throw new Error(body.error || `请求失败（${response.status}）`);
  return body;
}

function node(tag, className, text) {
  const item = document.createElement(tag);
  if (className) item.className = className;
  if (text !== undefined) item.textContent = text;
  return item;
}

function valueOrUnknown(value) {
  return value === null || value === undefined ? '未知' : integers.format(value);
}

function formatCost(value) {
  return value === null || value === undefined ? '未知' : `$${money.format(value)}`;
}

function knownCost(row) {
  return row.known_estimated_cost_usd !== undefined ? row.known_estimated_cost_usd : row.estimated_cost_usd;
}

function renderModelOptions(rows, prices, selected) {
  const models = new Set();
  for (const row of rows) if (row.model) models.add(row.model);
  for (const price of prices) if (price.model) models.add(price.model);
  if (selected) models.add(selected);
  modelInput.replaceChildren(new Option('全部模型', ''));
  [...models].sort((a, b) => a.localeCompare(b, 'zh-CN')).forEach((model) => {
    modelInput.add(new Option(model, model));
  });
  modelInput.value = models.has(selected) ? selected : '';
}

function renderMetrics(rows) {
  const totals = rows.reduce((sum, row) => {
    sum.requests += row.requests || 0;
    sum.input += row.input_tokens || 0;
    sum.output += row.output_tokens || 0;
    sum.unknownUsage += row.unknown_usage_requests || 0;
    sum.unpriced += row.unpriced_requests || 0;
    const cost = knownCost(row);
    if (cost !== null && cost !== undefined) {
      sum.cost += cost;
      sum.hasKnownCost = true;
    }
    return sum;
  }, { requests: 0, input: 0, output: 0, unknownUsage: 0, unpriced: 0, cost: 0, hasKnownCost: false });

  byID('total-requests').textContent = integers.format(totals.requests);
  byID('request-note').textContent = `${rows.length} 个日期 / 模型组合`;
  byID('total-input').textContent = integers.format(totals.input);
  byID('input-note').textContent = totals.unknownUsage ? `另有 ${integers.format(totals.unknownUsage)} 个请求用量未知` : '来自上游返回用量';
  byID('total-output').textContent = integers.format(totals.output);
  byID('output-note').textContent = totals.unknownUsage ? `另有 ${integers.format(totals.unknownUsage)} 个请求用量未知` : '来自上游返回用量';
  byID('total-cost').textContent = totals.hasKnownCost || !rows.length ? formatCost(totals.cost) : '未知';
  const unknownCosts = totals.unknownUsage + totals.unpriced;
  byID('cost-note').textContent = unknownCosts
    ? `已知费用小计；完整费用另有 ${integers.format(totals.unknownUsage)} 个用量未知、${integers.format(totals.unpriced)} 个未配置单价的请求`
    : rows.length ? '当前筛选范围全部请求均可估算' : '所选日期范围没有调用记录';
}

function renderRows(rows) {
  daysBody.replaceChildren();
  byID('empty-days').hidden = rows.length > 0;
  for (const row of rows) {
    const tr = document.createElement('tr');
    const model = node('span', 'model-name', row.model || '未知模型');
    const provider = node('span', 'provider-name', row.provider || '未标明服务商');
    const modelCell = document.createElement('td');
    modelCell.append(model, provider);
    const cells = [
      row.date,
      modelCell,
      integers.format(row.requests || 0),
      valueOrUnknown(row.input_tokens),
      valueOrUnknown(row.output_tokens),
      valueOrUnknown(row.cached_input_tokens),
      formatCost(row.estimated_cost_usd),
      formatCost(knownCost(row)),
      integers.format(row.unknown_usage_requests || 0),
      integers.format(row.unpriced_requests || 0),
    ];
    for (let i = 0; i < cells.length; i++) {
      const td = document.createElement('td');
      if (i >= 2) td.className = 'number';
      if ((i === 6 && row.estimated_cost_usd == null) || (i === 7 && knownCost(row) == null)) td.classList.add('unknown');
      if (cells[i] instanceof Node) td.append(cells[i]); else td.textContent = cells[i];
      tr.append(td);
    }
    daysBody.append(tr);
  }
}

const palette = ['#6e59e8', '#16a085', '#e19032', '#d35b80', '#3187b7', '#7b9d38', '#9666ad', '#b46a45'];
function renderTrend(rows) {
  const trend = byID('trend');
  const legend = byID('legend');
  trend.replaceChildren();
  legend.replaceChildren();
  if (!rows.length) {
    trend.append(node('p', 'trend-empty', '所选日期范围没有可绘制的模型调用。'));
    byID('trend-note').textContent = '';
    return;
  }

  const models = [...new Set(rows.map((row) => row.model))].sort((a, b) => a.localeCompare(b, 'zh-CN'));
  const colorFor = new Map(models.map((model, index) => [model, palette[index % palette.length]]));
  const byDate = new Map();
  let unknown = 0;
  for (const row of rows) {
    if (!byDate.has(row.date)) byDate.set(row.date, []);
    byDate.get(row.date).push(row);
    unknown += row.unknown_usage_requests || 0;
    unknown += row.unpriced_requests || 0;
  }
  const max = [...byDate.values()].reduce((largest, group) => {
    const total = group.reduce((sum, row) => sum + (knownCost(row) || 0), 0);
    return Math.max(largest, total);
  }, 0);
  const chart = node('div', 'chart');
  chart.setAttribute('role', 'img');
  chart.setAttribute('aria-label', '各日期已知费用按模型堆叠展示，未知费用单独计数');
  const dates = [...byDate.keys()].sort();
  for (const date of dates) {
    const group = node('div', 'chart-day');
    const stack = node('div', 'bar-stack');
    const rowsForDate = byDate.get(date);
    const knownTotal = rowsForDate.reduce((sum, row) => sum + (knownCost(row) || 0), 0);
    let unknownCount = 0;
    for (const row of rowsForDate) unknownCount += (row.unknown_usage_requests || 0) + (row.unpriced_requests || 0);
    for (const row of rowsForDate) {
      const cost = knownCost(row);
      if (cost == null || cost <= 0) continue;
      const segment = node('span', 'bar-segment');
      segment.style.backgroundColor = colorFor.get(row.model);
      segment.style.height = `${max ? (cost / max) * 100 : 0}%`;
      const fullCost = row.estimated_cost_usd == null ? '未知' : formatCost(row.estimated_cost_usd);
      segment.title = `${row.model} · 完整费用 ${fullCost} · 已知费用小计 ${formatCost(cost)} · ${integers.format(row.requests)} 次调用`;
      stack.append(segment);
    }
    if (unknownCount) {
      const mark = node('span', 'unknown-mark', '?');
      mark.title = `${integers.format(unknownCount)} 个请求的费用未知`;
      stack.append(mark);
    }
    if (!knownTotal && !unknownCount) stack.append(node('span', 'zero-mark'));
    const fullCost = unknownCount ? '未知' : formatCost(knownTotal);
    stack.title = `${date} · 完整费用 ${fullCost} · 已知费用小计 ${formatCost(knownTotal)} · ${integers.format(unknownCount)} 个请求费用未知`;
    group.append(stack, node('span', 'chart-date', date.slice(5)));
    chart.append(group);
  }
  trend.append(chart);
  for (const model of models) {
    const item = node('span', 'legend-item');
    const swatch = node('i', 'legend-swatch');
    swatch.style.backgroundColor = colorFor.get(model);
    item.append(swatch, document.createTextNode(model));
    legend.append(item);
  }
  byID('trend-note').textContent = unknown
    ? `“？”表示费用未知，共 ${integers.format(unknown)} 个请求；柱形显示已知费用小计，完整费用仍标为未知。`
    : '各柱按日期显示已知费用小计；将鼠标移至柱形查看明细。';
}

function renderPriceEditor(prices) {
  currentPrices = prices;
  pricesBody.replaceChildren();
  for (const price of prices) {
    const tr = document.createElement('tr');
    const modelCell = document.createElement('td');
    modelCell.append(node('span', 'model-name', price.model));
    modelCell.append(node('span', 'provider-name', price.provider || '所有服务商'));
    tr.append(modelCell);
    const fields = [];
    for (const value of [price.input_usd_per_1k, price.output_usd_per_1k, price.cached_input_usd_per_1k]) {
      const td = node('td', 'number');
      const input = document.createElement('input');
      input.type = 'number';
      input.min = '0';
      input.step = 'any';
      input.inputMode = 'decimal';
      input.setAttribute('aria-label', `${price.model} 单价 USD / 1K`);
      input.placeholder = '未设置';
      if (value !== null && value !== undefined) input.value = value;
      fields.push(input);
      td.append(input);
      tr.append(td);
    }
    const action = document.createElement('td');
    const save = node('button', 'save-button', '保存');
    save.type = 'button';
    save.addEventListener('click', () => savePrice(price, fields, save));
    action.append(save);
    tr.append(action);
    pricesBody.append(tr);
  }
}

function priceValue(input) {
  if (!input.value.trim()) return null;
  const value = Number(input.value);
  return Number.isFinite(value) && value >= 0 ? value : NaN;
}

async function savePrice(price, fields, button) {
  const [input, output, cached] = fields.map(priceValue);
  if ([input, output, cached].some(Number.isNaN)) {
    byID('price-status').textContent = '单价必须是大于或等于零的数字，或留空。';
    byID('price-status').classList.add('error');
    return;
  }
  if ((input === null) !== (output === null) || (input === null && cached !== null)) {
    byID('price-status').textContent = '输入和输出单价需要同时填写；清除它们时，缓存单价也必须留空。';
    byID('price-status').classList.add('error');
    return;
  }
  button.disabled = true;
  byID('price-status').textContent = `正在保存 ${price.model} 的单价…`;
  byID('price-status').classList.remove('error');
  try {
    const result = await jsonRequest('/dashboard/api/usage-costs/prices', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        model: price.model,
        provider: price.provider,
        input_usd_per_1k: input,
        output_usd_per_1k: output,
        cached_input_usd_per_1k: cached,
      }),
    });
    renderPriceEditor(result.prices || currentPrices);
    byID('price-status').textContent = `${price.model} 的单价已保存，历史记录已按新单价重算。`;
    byID('price-status').classList.remove('error');
    await loadCalendar(false);
  } catch (error) {
    byID('price-status').textContent = error.message || '保存模型单价失败。';
    byID('price-status').classList.add('error');
  } finally {
    button.disabled = false;
  }
}

async function loadCalendar(syncAddress = true) {
  if (!fromInput.value || !toInput.value) return;
  if (fromInput.value > toInput.value) {
    statusLine.textContent = '开始日期不能晚于结束日期。';
    statusLine.className = 'load-status error';
    return;
  }
  statusLine.textContent = '正在读取网关调用记录…';
  statusLine.className = 'load-status';
  const selected = modelInput.value || initialModel;
  try {
    const data = await jsonRequest(`/dashboard/api/usage-calendar?${queryString(selected)}`, { headers: { Accept: 'application/json' } });
    const rows = Array.isArray(data.days) ? data.days : [];
    const prices = Array.isArray(data.prices) ? data.prices : [];
    renderModelOptions(rows, prices, selected);
    renderMetrics(rows);
    renderRows(rows);
    renderTrend(rows);
    renderPriceEditor(prices);
    byID('pricing-basis').textContent = data.pricing_basis || '费用按当前保存的模型单价估算。';
    byID('export-link').href = `/dashboard/api/usage-calendar/export.csv?${queryString()}`;
    byID('timezone').textContent = `统计时区：${data.time_zone || 'UTC'}`;
    results.hidden = false;
    statusLine.textContent = rows.length ? `已读取 ${integers.format(rows.length)} 条逐日模型记录。` : '当前日期范围没有记录。';
    statusLine.className = 'load-status';
    if (syncAddress) history.replaceState(null, '', `${location.pathname}?${queryString()}`);
    initialModel = '';
  } catch (error) {
    results.hidden = true;
    statusLine.textContent = error.message || '读取模型用量失败，请稍后重试。';
    statusLine.className = 'load-status error';
  }
}

filterForm.addEventListener('submit', (event) => {
  event.preventDefault();
  loadCalendar();
});
modelInput.addEventListener('change', () => loadCalendar());
document.querySelectorAll('[data-range]').forEach((button) => {
  button.addEventListener('click', () => {
    const today = new Date();
    const end = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate()));
    let start;
    if (button.dataset.range === 'month') start = new Date(Date.UTC(end.getUTCFullYear(), end.getUTCMonth(), 1));
    else start = new Date(end.getTime() - (Number(button.dataset.range) - 1) * 24 * 60 * 60 * 1000);
    fromInput.value = utcDate(start);
    toInput.value = utcDate(end);
    loadCalendar();
  });
});

setDefaultRange();
loadCalendar(false);
