const $ = (selector) => document.querySelector(selector);

const estimateForm = $('#estimate-form');
const promptField = $('#prompt');
const systemPromptField = $('#system-prompt');
const maxOutputField = $('#max-output-tokens');
const estimateButton = $('#estimate-button');
const estimateStatus = $('#estimate-status');
const modelCount = $('#model-count');
const resultsEmpty = $('#results-empty');
const modelResults = $('#model-results');
const estimateSummary = $('#estimate-summary');
const estimateMethod = $('#estimate-method');
const estimateLimitations = $('#estimate-limitations');
const pricingRows = $('#pricing-rows');
const pricingStatus = $('#pricing-status');
const requestResult = $('#request-result');
const requestStatus = $('#request-status');
const requestResponse = $('#request-response');

let models = [];
let prices = [];

function priceKey(model, provider) {
  return `${provider || ''}\u0000${model || ''}`;
}

function setStatus(element, message, isError = false) {
  element.textContent = message;
  element.classList.toggle('error', isError);
}

async function jsonRequest(url, options = {}) {
  const response = await fetch(url, options);
  const text = await response.text();
  let payload;
  try { payload = text ? JSON.parse(text) : {}; } catch { payload = { error: text }; }
  if (!response.ok) {
    throw new Error(payload.error || payload.message || text || `请求失败（${response.status}）`);
  }
  return payload;
}

function displayMoney(value, currency = 'USD') {
  const amount = Number(value);
  if (value === null || value === undefined || !Number.isFinite(amount)) return '未配置';
  return new Intl.NumberFormat('zh-CN', {
    style: 'currency', currency, minimumFractionDigits: 6, maximumFractionDigits: 8,
  }).format(amount);
}

function displayRange(min, max, currency) {
  if (min === null || min === undefined || max === null || max === undefined) return '未配置完整价格';
  return `${displayMoney(min, currency)} – ${displayMoney(max, currency)}`;
}

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function priceField(label, value) {
  const input = document.createElement('input');
  input.type = 'number';
  input.min = '0';
  input.step = 'any';
  input.inputMode = 'decimal';
  input.className = 'price-input';
  input.setAttribute('aria-label', label);
  input.placeholder = '留空';
  input.value = value ?? '';
  return input;
}

function renderPriceEditor() {
  pricingRows.replaceChildren();
  if (!models.length) {
    const row = document.createElement('tr');
    const empty = element('td', 'table-empty', '当前没有已配置模型。');
    empty.colSpan = 5;
    row.append(empty);
    pricingRows.append(row);
    return;
  }

  const byPrice = new Map(prices.map((price) => [priceKey(price.model, price.provider), price]));
  for (const model of models) {
    const alias = model.alias || model.name || model.id;
    const price = byPrice.get(priceKey(alias, model.provider)) || {};
    const row = document.createElement('tr');
    const name = document.createElement('td');
    name.append(element('span', 'price-model', model.name || alias));
    name.append(element('span', 'price-provider', [model.provider, model.upstream_model].filter(Boolean).join(' · ')));
    row.append(name);
    const input = priceField(`${alias} 输入单价`, price.input_usd_per_1k);
    const output = priceField(`${alias} 输出单价`, price.output_usd_per_1k);
    const cached = priceField(`${alias} 缓存输入单价`, price.cached_input_usd_per_1k);
    for (const field of [input, output, cached]) {
      const cell = document.createElement('td');
      cell.append(field);
      row.append(cell);
    }
    const action = document.createElement('td');
    const button = element('button', 'save-button', '保存');
    button.type = 'button';
    button.addEventListener('click', () => savePrice(model, alias, [input, output, cached], button));
    action.append(button);
    row.append(action);
    pricingRows.append(row);
  }
}

function readPriceField(field) {
  if (!field.value.trim()) return null;
  const value = Number(field.value);
  if (!Number.isFinite(value) || value < 0) return NaN;
  return value;
}

async function savePrice(model, alias, fields, button) {
  const [input, output, cached] = fields.map(readPriceField);
  if ([input, output, cached].some(Number.isNaN)) {
    setStatus(pricingStatus, '单价必须是大于或等于零的数字，或留空。', true);
    return;
  }
  if ((input === null) !== (output === null)) {
    setStatus(pricingStatus, '输入和输出单价需要同时填写，或同时留空。', true);
    return;
  }
  if (input === null && cached !== null) {
    setStatus(pricingStatus, '填写缓存输入单价前，请先填写输入和输出单价。', true);
    return;
  }

  button.disabled = true;
  setStatus(pricingStatus, `正在保存 ${alias} 的单价…`);
  try {
    const result = await jsonRequest('/dashboard/api/usage-costs/prices', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        model: alias, provider: model.provider,
        input_usd_per_1k: input, output_usd_per_1k: output,
        cached_input_usd_per_1k: cached,
      }),
    });
    if (Array.isArray(result.prices)) prices = result.prices;
    renderPriceEditor();
    clearEstimate();
    setStatus(pricingStatus, `${alias} 的价格已保存，请重新估算查看更新后的费用。`);
  } catch (error) {
    setStatus(pricingStatus, error.message || '保存模型单价失败。', true);
  } finally {
    button.disabled = false;
  }
}

function clearEstimate() {
  modelResults.replaceChildren();
  estimateSummary.hidden = true;
  estimateLimitations.textContent = '';
  resultsEmpty.hidden = false;
  requestResult.hidden = true;
}

function costItem(label, value, unavailable = false) {
  const item = element('div', 'cost-item');
  item.append(element('span', 'cost-label', label));
  item.append(element('span', unavailable ? 'cost-value unavailable' : 'cost-value', value));
  return item;
}

function renderEstimate(preview, snapshot) {
  const rows = Array.isArray(preview.models) ? preview.models : [];
  modelResults.replaceChildren();
  resultsEmpty.hidden = rows.length > 0;
  estimateSummary.hidden = false;
  estimateSummary.textContent = `约 ${Number(preview.input_tokens).toLocaleString('zh-CN')} 个输入令牌 · 最多 ${Number(preview.max_output_tokens).toLocaleString('zh-CN')} 个输出令牌 · ${rows.length} 个模型`;
  estimateMethod.textContent = preview.counting_method || '令牌数为估算值，实际分词可能不同。';
  estimateLimitations.textContent = preview.limitations || '';
  for (const model of rows) {
    const card = element('article', 'model-card');
    const header = element('div', 'model-card-header');
    const title = document.createElement('div');
    title.append(element('h3', 'model-name', model.name || model.id));
    title.append(element('span', 'model-meta', [model.provider, model.route].filter(Boolean).join(' · ')));
    const totalAvailable = model.input_pricing_available && model.output_pricing_available;
    const total = element('div', 'model-cost', totalAvailable
      ? displayRange(model.total_cost_min, model.total_cost_max, preview.currency)
      : '未配置完整价格');
    total.append(element('small', '', '预计总费用范围'));
    header.append(title, total);
    card.append(header);

    const grid = element('div', 'cost-grid');
    grid.append(costItem('输入令牌', Number(preview.input_tokens).toLocaleString('zh-CN')));
    grid.append(costItem('输入费用', model.input_pricing_available
      ? displayMoney(model.input_cost, preview.currency) : '未配置', !model.input_pricing_available));
    grid.append(costItem('输出费用范围', model.output_pricing_available
      ? displayRange(model.output_cost_min, model.output_cost_max, preview.currency) : '未配置', !model.output_pricing_available));
    card.append(grid);

    const actions = element('div', 'model-actions');
    const send = element('button', 'send-button', '发送真实请求');
    send.type = 'button';
    send.addEventListener('click', () => runRequest(model.id, model.name || model.id, snapshot, send));
    actions.append(send);
    card.append(actions);
    modelResults.append(card);
  }
}

async function runRequest(modelID, modelName, snapshot, button) {
  button.disabled = true;
  requestResult.hidden = false;
  requestResponse.textContent = '';
  setStatus(requestStatus, `正在通过网关向 ${modelName} 发送请求…`);
  requestResult.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  try {
    const result = await jsonRequest('/dashboard/api/model-compare/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        model_id: modelID,
        prompt: snapshot.prompt,
        system_prompt: snapshot.systemPrompt,
        max_output_tokens: snapshot.maxOutputTokens,
      }),
    });
    if (result.error) throw new Error(result.error);
    const usage = result.usage
      ? `实际用量：输入 ${result.usage.prompt_tokens ?? '未知'} · 输出 ${result.usage.completion_tokens ?? '未知'} · 总计 ${result.usage.total_tokens ?? '未知'} 令牌`
      : '上游未返回实际令牌用量。';
    const cost = result.estimated_cost_usd === null || result.estimated_cost_usd === undefined
      ? '实际费用未配置。' : `按当前价格估算：${displayMoney(result.estimated_cost_usd)}。`;
    setStatus(requestStatus, `${result.name || modelName} 已完成 · ${usage} · ${cost}`);
    requestResponse.textContent = result.response || '模型未返回文本内容。';
  } catch (error) {
    setStatus(requestStatus, error.message || '网关请求失败。', true);
    requestResponse.textContent = '';
  } finally {
    button.disabled = false;
  }
}

async function loadPage() {
  try {
    const [modelPayload, costPayload] = await Promise.all([
      jsonRequest('/dashboard/api/model-compare/models', { headers: { Accept: 'application/json' } }),
      jsonRequest('/dashboard/api/usage-costs', { headers: { Accept: 'application/json' } }),
    ]);
    models = Array.isArray(modelPayload.models) ? modelPayload.models : [];
    prices = Array.isArray(costPayload.prices) ? costPayload.prices : [];
    modelCount.textContent = `${models.length} 个已配置模型`;
    estimateButton.disabled = models.length === 0;
    renderPriceEditor();
    setStatus(pricingStatus, `已读取 ${prices.length} 条模型价格配置。`);
    setStatus(estimateStatus, models.length ? '输入提示词后即可估算所有已配置模型。' : '网关尚未配置模型。', models.length === 0);
  } catch (error) {
    modelCount.textContent = '读取失败';
    estimateButton.disabled = true;
    pricingRows.replaceChildren();
    const row = document.createElement('tr');
    const cell = element('td', 'table-empty', error.message || '无法读取模型和价格。');
    cell.colSpan = 5;
    row.append(cell);
    pricingRows.append(row);
    setStatus(estimateStatus, error.message || '无法读取已配置模型。', true);
    setStatus(pricingStatus, error.message || '无法读取模型价格。', true);
  }
}

estimateForm.addEventListener('submit', async (event) => {
  event.preventDefault();
  const prompt = promptField.value.trim();
  const systemPrompt = systemPromptField.value.trim();
  const maxOutput = Number(maxOutputField.value);
  if (!prompt) {
    setStatus(estimateStatus, '请输入用户提示词。', true);
    promptField.focus();
    return;
  }
  if (!Number.isInteger(maxOutput) || maxOutput < 1 || maxOutput > 1000000) {
    setStatus(estimateStatus, '最大输出令牌数必须是 1 到 1,000,000 之间的整数。', true);
    maxOutputField.focus();
    return;
  }

  estimateButton.disabled = true;
  setStatus(estimateStatus, '正在根据当前价格估算；尚未发送模型请求…');
  requestResult.hidden = true;
  const snapshot = { prompt, systemPrompt, maxOutputTokens: maxOutput };
  try {
    const preview = await jsonRequest('/dashboard/api/request-cost-estimator/estimate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ prompt, system_prompt: systemPrompt, max_output_tokens: maxOutput }),
    });
    renderEstimate(preview, snapshot);
    setStatus(estimateStatus, '估算完成。选择任一模型即可向网关发送真实请求。');
  } catch (error) {
    clearEstimate();
    setStatus(estimateStatus, error.message || '费用估算失败。', true);
  } finally {
    estimateButton.disabled = models.length === 0;
  }
});

loadPage();
