const modelSelect = document.querySelector('#model-select');
const modelList = document.querySelector('#model-list');
const modelCount = document.querySelector('#model-count');
const requestsBody = document.querySelector('#requests-body');
const requestCount = document.querySelector('#request-count');
const requestRange = document.querySelector('#request-range');
const connectionLabel = document.querySelector('#connection-label');
const connection = document.querySelector('.connection');
const response = document.querySelector('#response');
const responseMeta = document.querySelector('#response-meta');
const chatStatus = document.querySelector('#chat-status');
const sendButton = document.querySelector('#send-button');
const chatForm = document.querySelector('#chat-form');
const streamMode = document.querySelector('#stream-mode');

let modelIds = [];
let expandedRequest = null;

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function setConnection(state, label) {
  connection.classList.toggle('is-connected', state === 'connected');
  connection.classList.toggle('is-error', state === 'error');
  connectionLabel.textContent = label;
}

function formatTokens(usage) {
  if (!usage || typeof usage !== 'object') return '—';
  const total = Number(usage.total_tokens);
  if (Number.isFinite(total)) return `${total.toLocaleString()} total`;
  const prompt = Number(usage.prompt_tokens);
  const completion = Number(usage.completion_tokens);
  if (Number.isFinite(prompt) || Number.isFinite(completion)) {
    return `${Number.isFinite(prompt) ? prompt : 0} in · ${Number.isFinite(completion) ? completion : 0} out`;
  }
  return '—';
}

function formatCost(value) {
  if (value === null || value === undefined) return '—';
  const cost = Number(value);
  if (!Number.isFinite(cost)) return '—';
  return new Intl.NumberFormat(undefined, {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: 6,
    maximumFractionDigits: 6,
  }).format(cost);
}

function modelProvider(model) {
  if (typeof model.owned_by === 'string' && model.owned_by) return model.owned_by;
  if (typeof model.provider === 'string' && model.provider) return model.provider;
  return 'configured';
}

function renderModels(models) {
  modelIds = models.map((model) => model.id).filter((id) => typeof id === 'string' && id.length > 0);
  modelCount.textContent = String(modelIds.length);
  modelSelect.replaceChildren();

  if (!modelIds.length) {
    modelSelect.add(new Option('No configured models', ''));
    modelSelect.disabled = true;
    modelList.replaceChildren(element('p', 'empty-state', 'No model aliases are configured yet.'));
    return;
  }

  modelSelect.disabled = false;
  modelList.replaceChildren();
  for (const model of models) {
    if (!modelIds.includes(model.id)) continue;
    modelSelect.add(new Option(model.id, model.id));

    const row = element('div', 'model-row-item');
    const main = element('div', 'model-main');
    main.append(element('div', 'model-name', model.id));
    main.append(element('div', 'model-description', 'Configured alias'));
    row.append(main, element('span', 'model-provider', modelProvider(model)));
    modelList.append(row);
  }
}

async function loadModels() {
  modelSelect.disabled = true;
  try {
    const result = await fetch('/v1/models', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`Model list returned ${result.status}`);
    const payload = await result.json();
    renderModels(Array.isArray(payload.data) ? payload.data : []);
    setConnection('connected', 'Gateway connected');
  } catch (error) {
    modelSelect.replaceChildren(new Option('Unable to load models', ''));
    modelList.replaceChildren(element('p', 'empty-state', 'Could not load configured models. Check the gateway and refresh.'));
    modelCount.textContent = '—';
    setConnection('error', 'Gateway unavailable');
    console.error('Could not load models:', error);
  }
}

function requestCell(model, subtitle = '') {
  const cell = element('td');
  cell.append(element('div', 'request-model', model || 'Unknown model'));
  if (subtitle) cell.append(element('div', 'request-sub', subtitle));
  return cell;
}

function requestDetail(request) {
  const row = element('tr', 'request-detail-row');
  const cell = element('td');
  cell.colSpan = 11;
  const detail = element('div', 'request-detail');
  detail.append(element('div', 'request-detail-label', 'Response content'));
  const content = typeof request.content === 'string' && request.content.length
    ? request.content
    : 'No response content was recorded.';
  detail.append(element('p', 'request-detail-content', content));
  cell.append(detail);
  row.append(cell);
  return row;
}

function renderRequests(items) {
  requestsBody.replaceChildren();
  const totalCost = items.reduce((total, request) => {
    const cost = request.estimated_cost_usd;
    return total + (typeof cost === 'number' && Number.isFinite(cost) ? cost : 0);
  }, 0);
  const fallbacks = items.filter((request) => request.fallback === true || request.fallback_event === true).length;
  requestCount.textContent = `${items.length} ${items.length === 1 ? 'request' : 'requests'} · ${formatCost(totalCost)} estimated · ${fallbacks} ${fallbacks === 1 ? 'fallback' : 'fallbacks'}`;

  if (!items.length) {
    const row = element('tr');
    row.append(element('td', 'table-empty', 'No requests in this time range.'));
    row.firstChild.colSpan = 11;
    requestsBody.append(row);
    return;
  }

  for (const request of items) {
    const row = element('tr');
    const createdAt = request.created_at || request.time;
    const date = createdAt ? new Date(createdAt) : null;
    row.append(element('td', 'request-time', date && Number.isFinite(date.getTime()) ? date.toLocaleString() : '—'));
    row.append(element('td', 'request-profile', request.profile || 'default'));
    row.append(requestCell(request.requested_model || request.model || '—'));
    row.append(element('td', 'request-provider', request.provider || request.upstream || '—'));
    row.append(element('td', 'request-routed-model', request.routed_model || request.selected_model || request.model || '—'));
    const latency = Number(request.latency_ms);
    row.append(element('td', 'request-latency', Number.isFinite(latency) ? `${latency.toLocaleString()} ms` : '—'));
    row.append(element('td', 'request-tokens', formatTokens(request.usage)));
    row.append(element('td', 'request-cost', formatCost(request.estimated_cost_usd)));
    row.append(element('td', 'request-fallback', request.fallback === true || request.fallback_event === true ? 'Yes' : 'No'));

    const statusCode = Number(request.status_code);
    const status = request.status === 'failed' || (Number.isFinite(statusCode) && statusCode >= 400) ? 'failed' : 'completed';
    const statusCell = element('td');
    statusCell.append(element('span', `status-pill${status === 'failed' ? ' failed' : ''}`, status));
    row.append(statusCell);

    const buttonCell = element('td');
    const button = element('button', 'detail-button', expandedRequest === request.id ? '⌄' : '›');
    button.type = 'button';
    button.setAttribute('aria-label', expandedRequest === request.id ? 'Hide response content' : 'Show response content');
    button.addEventListener('click', () => {
      expandedRequest = expandedRequest === request.id ? null : request.id;
      renderRequests(items);
    });
    buttonCell.append(button);
    row.append(buttonCell);
    requestsBody.append(row);
    if (expandedRequest === request.id) requestsBody.append(requestDetail(request));
  }
}

async function loadRequests() {
  try {
    const query = new URLSearchParams({ range: requestRange.value });
    const result = await fetch(`/api/requests?${query}`, { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`Request history returned ${result.status}`);
    const payload = await result.json();
    renderRequests(Array.isArray(payload.requests) ? payload.requests : []);
    document.querySelector('#last-updated').textContent = `Updated ${new Date().toLocaleTimeString()}`;
  } catch (error) {
    requestCount.textContent = 'Request history unavailable';
    console.error('Could not load recent requests:', error);
  }
}

function setChatStatus(message, isError = false) {
  chatStatus.textContent = message;
  chatStatus.classList.toggle('error', isError);
}

function appendResponse(text) {
  const placeholder = response.querySelector('.response-placeholder');
  if (placeholder) placeholder.remove();
  response.append(document.createTextNode(text));
  response.scrollTop = response.scrollHeight;
}

function parseSSEEvent(rawEvent) {
  const data = rawEvent.split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).trimStart())
    .join('\n');
  if (!data || data === '[DONE]') return null;
  return JSON.parse(data);
}

async function streamResponse(result) {
  if (!result.body) throw new Error('The upstream returned an empty response stream.');
  const reader = result.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  while (true) {
    const { value, done } = await reader.read();
    buffer += decoder.decode(value || new Uint8Array(), { stream: !done }).replace(/\r\n/g, '\n');
    let boundary;
    while ((boundary = buffer.indexOf('\n\n')) !== -1) {
      const rawEvent = buffer.slice(0, boundary);
      buffer = buffer.slice(boundary + 2);
      try {
        const chunk = parseSSEEvent(rawEvent);
        if (!chunk) continue;
        const delta = chunk.choices?.[0]?.delta?.content;
        if (typeof delta === 'string') appendResponse(delta);
        if (chunk.usage) responseMeta.textContent = `${formatTokens(chunk.usage)} tokens`;
      } catch (error) {
        console.error('Could not parse a streamed response chunk:', error);
      }
    }
    if (done) break;
  }
}

async function sendMessage(event) {
  event.preventDefault();
  const model = modelSelect.value;
  const prompt = document.querySelector('#prompt').value.trim();
  if (!model || !prompt) return;

  sendButton.disabled = true;
  setChatStatus('Waiting for model…');
  response.replaceChildren(element('span', 'response-placeholder', 'Waiting for response…'));
  responseMeta.textContent = '';
  const stream = streamMode.checked;

  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: stream ? 'text/event-stream' : 'application/json' },
      body: JSON.stringify({
        model,
        messages: [{ role: 'user', content: prompt }],
        stream,
      }),
    });
    if (!result.ok) {
      const detail = await result.text();
      throw new Error(detail || `Request returned ${result.status}`);
    }

    if (stream) {
      await streamResponse(result);
    } else {
      const payload = await result.json();
      const content = payload.choices?.[0]?.message?.content;
      if (typeof content === 'string') appendResponse(content);
      if (payload.usage) responseMeta.textContent = `${formatTokens(payload.usage)} tokens`;
    }
    if (response.querySelector('.response-placeholder')) response.replaceChildren(element('span', 'response-placeholder', 'The model returned no text.'));
    setChatStatus('Response complete');
    await loadRequests();
  } catch (error) {
    response.replaceChildren(element('span', 'response-placeholder', error.message || 'The request could not be completed.'));
    setChatStatus('Request failed', true);
    console.error('Chat request failed:', error);
    await loadRequests();
  } finally {
    sendButton.disabled = false;
  }
}

document.querySelector('#refresh-models').addEventListener('click', loadModels);
document.querySelector('#refresh-requests').addEventListener('click', loadRequests);
requestRange.addEventListener('change', loadRequests);
chatForm.addEventListener('submit', sendMessage);

loadModels();
loadRequests();
window.setInterval(loadRequests, 5000);
