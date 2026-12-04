const modelList = document.querySelector('#models');
const modelError = document.querySelector('#model-error');
const countLabel = document.querySelector('#model-count');
const selectAllButton = document.querySelector('#select-all');
const form = document.querySelector('#compare-form');
const promptField = document.querySelector('#prompt');
const imageField = document.querySelector('#images');
const imageList = document.querySelector('#image-list');
const runButton = document.querySelector('#run-button');
const runStatus = document.querySelector('#run-status');
const promptCount = document.querySelector('#prompt-count');
const resultsGrid = document.querySelector('#results');
const resultSummary = document.querySelector('#result-summary');
const downloadMarkdown = document.querySelector('#download-md');
const downloadJSON = document.querySelector('#download-json');
const previewMessagesField = document.querySelector('#preview-messages');
const maxOutputField = document.querySelector('#max-output');
const estimateButton = document.querySelector('#estimate-button');
const previewStatus = document.querySelector('#preview-status');
const previewSummary = document.querySelector('#preview-summary');
const previewResults = document.querySelector('#preview-results');
const countingMethod = document.querySelector('#counting-method');
const limitations = document.querySelector('#limitations');
const requestMaxOutputField = document.querySelector('#request-max-output');

let models = [];
let images = [];
let lastComparison = null;
let requestMessages = null;

function selectedModelIds() {
  return [...document.querySelectorAll('.model-option input:checked')].map((input) => input.value);
}

function updateModelSelection() {
  const selected = selectedModelIds().length;
  document.querySelectorAll('.model-option').forEach((option) => {
    option.classList.toggle('selected', option.querySelector('input').checked);
  });
  countLabel.textContent = `${selected} of ${models.length} selected`;
  runButton.disabled = selected < 2;
  runButton.title = selected < 2 ? 'Select at least two models' : '';
  runStatus.textContent = selected < 2 ? 'Ready when two or more models are selected' : `${selected} models ready to compare`;
}

async function loadModels() {
  try {
    const response = await fetch('/api/models');
    if (!response.ok) throw new Error(`Could not load models (${response.status})`);
    const data = await response.json();
    models = Array.isArray(data.models) ? data.models : [];
    modelList.replaceChildren();
    if (!models.length) {
      modelList.innerHTML = '<p class="muted">No models are configured yet.</p>';
      countLabel.textContent = '0 configured';
      modelError.hidden = false;
      modelError.textContent = 'Add models to the gateway configuration to start comparing.';
      return;
    }
    models.forEach((model, index) => {
      const label = document.createElement('label');
      label.className = 'model-option';
      const checkbox = document.createElement('input');
      checkbox.type = 'checkbox';
      checkbox.value = model.id;
      checkbox.checked = false;
      checkbox.addEventListener('change', updateModelSelection);
      const text = document.createElement('span');
      const name = document.createElement('span');
      name.className = 'model-name';
      name.textContent = model.name || model.id;
      const meta = document.createElement('span');
      meta.className = 'model-meta';
      meta.textContent = [model.provider || 'provider', model.route || 'default route'].join(' · ');
      text.append(name, meta);
      label.append(checkbox, text);
      modelList.append(label);
    });
    selectAllButton.hidden = false;
    modelError.hidden = true;
    updateModelSelection();
  } catch (error) {
    modelList.replaceChildren();
    modelError.hidden = false;
    modelError.textContent = error.message;
    countLabel.textContent = 'Unavailable';
  }
}

selectAllButton.addEventListener('click', () => {
  const boxes = [...document.querySelectorAll('.model-option input')];
  const shouldSelect = boxes.some((box) => !box.checked);
  boxes.forEach((box) => { box.checked = shouldSelect; });
  selectAllButton.textContent = shouldSelect ? 'Clear selection' : 'Select all';
  updateModelSelection();
});

promptField.addEventListener('input', () => {
  promptCount.textContent = `${promptField.value.length.toLocaleString()} characters`;
  requestMessages = null;
});

function parseConversation() {
  const messages = JSON.parse(previewMessagesField.value);
  if (!Array.isArray(messages) || messages.length === 0 || messages.some((message) => !message || typeof message.role !== 'string' || typeof message.content !== 'string')) {
    throw new Error('Enter a non-empty JSON array of messages with string role and content fields.');
  }
  return messages.map(({ role, content }) => ({ role, content }));
}

function displayMoney(value, currency) {
  if (value === null || value === undefined || !Number.isFinite(Number(value))) return 'Unavailable';
  return new Intl.NumberFormat(undefined, { style: 'currency', currency: currency || 'USD', minimumFractionDigits: 6, maximumFractionDigits: 8 }).format(Number(value));
}

function previewCell(text, className = '') {
  const cell = document.createElement('td');
  cell.textContent = text;
  if (className) cell.className = className;
  return cell;
}

function renderPreview(preview, messages) {
  countingMethod.textContent = preview.counting_method;
  limitations.textContent = preview.limitations;
  previewResults.replaceChildren();
  const rows = Array.isArray(preview.models) ? preview.models : [];
  rows.forEach((model) => {
    const row = document.createElement('tr');
    const modelCell = document.createElement('td');
    const name = document.createElement('strong');
    name.textContent = model.name || model.id;
    const route = document.createElement('span');
    route.className = 'preview-route';
    route.textContent = `${model.provider || 'provider'} · ${model.route || model.id}`;
    modelCell.append(name, route);
    row.append(modelCell);
    row.append(previewCell(Number(preview.input_tokens).toLocaleString()));
    row.append(previewCell(model.input_pricing_available ? displayMoney(model.input_cost, preview.currency) : 'Input pricing unavailable', model.input_pricing_available ? '' : 'unavailable'));
    row.append(previewCell(model.output_pricing_available ? `${displayMoney(model.output_cost_min, preview.currency)} – ${displayMoney(model.output_cost_max, preview.currency)}` : 'Output pricing unavailable', model.output_pricing_available ? '' : 'unavailable'));
    const totalAvailable = model.input_pricing_available && model.output_pricing_available;
    row.append(previewCell(totalAvailable ? `${displayMoney(model.total_cost_min, preview.currency)} – ${displayMoney(model.total_cost_max, preview.currency)}` : 'Total pricing unavailable', totalAvailable ? 'total-cost' : 'unavailable'));
    const actionCell = document.createElement('td');
    const copy = document.createElement('button');
    copy.type = 'button';
    copy.className = 'copy-request-button';
    copy.textContent = 'Use in request';
    copy.addEventListener('click', () => copyPreviewToRequest(model.id, messages, preview.max_output_tokens));
    actionCell.append(copy);
    row.append(actionCell);
    previewResults.append(row);
  });
  if (rows.length === 0) previewResults.innerHTML = '<tr><td colspan="6" class="empty-row">No models were selected.</td></tr>';
  previewSummary.textContent = `${Number(preview.input_tokens).toLocaleString()} estimated input tokens · ${rows.length} models · ${preview.currency || 'USD'}`;
}

function copyPreviewToRequest(modelId, messages, maxOutput) {
  requestMessages = messages;
  promptField.value = messages.map((message) => `${message.role}: ${message.content}`).join('\n\n');
  promptCount.textContent = `${promptField.value.length.toLocaleString()} characters · structured conversation copied`;
  requestMaxOutputField.value = maxOutput;
  const checkbox = [...document.querySelectorAll('.model-option input')].find((input) => input.value === modelId);
  if (checkbox && !checkbox.checked) {
    checkbox.checked = true;
    updateModelSelection();
  }
  previewStatus.textContent = `Copied ${modelId}, conversation, and ${maxOutput} max output tokens into the request workflow.`;
  document.querySelector('#compare-form').scrollIntoView({ behavior: 'smooth', block: 'center' });
  promptField.focus({ preventScroll: true });
}

estimateButton.addEventListener('click', async () => {
  let messages;
  try {
    messages = parseConversation();
  } catch (error) {
    previewStatus.textContent = error.message;
    previewStatus.classList.add('error-text');
    return;
  }
  const selected = selectedModelIds();
  if (selected.length === 0) {
    previewStatus.textContent = 'Select at least one model to estimate.';
    previewStatus.classList.add('error-text');
    return;
  }
  const maxOutput = Number.parseInt(maxOutputField.value, 10);
  if (!Number.isInteger(maxOutput) || maxOutput < 0) {
    previewStatus.textContent = 'Requested output tokens must be zero or greater.';
    previewStatus.classList.add('error-text');
    return;
  }
  estimateButton.disabled = true;
  previewStatus.classList.remove('error-text');
  previewStatus.textContent = 'Estimating locally; no provider request is sent…';
  try {
    const response = await fetch('/api/request-preview', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ models: selected, messages, max_output: maxOutput }),
    });
    if (!response.ok) throw new Error((await response.text()) || `Preview failed (${response.status})`);
    const preview = await response.json();
    renderPreview(preview, messages);
    previewStatus.textContent = 'Estimate ready. No provider request was sent.';
  } catch (error) {
    previewStatus.textContent = error.message;
    previewStatus.classList.add('error-text');
  } finally {
    estimateButton.disabled = false;
  }
});

imageField.addEventListener('change', async () => {
  const picked = [...imageField.files];
  try {
    const loaded = await Promise.all(picked.map((file) => new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve({ name: file.name, mime_type: file.type || 'application/octet-stream', data: reader.result });
      reader.onerror = () => reject(new Error(`Could not read ${file.name}`));
      reader.readAsDataURL(file);
    })));
    images = [...images, ...loaded];
    renderImages();
  } catch (error) {
    runStatus.textContent = error.message;
  }
  imageField.value = '';
});

function renderImages() {
  imageList.replaceChildren();
  imageList.hidden = images.length === 0;
  images.forEach((image, index) => {
    const chip = document.createElement('span');
    chip.className = 'image-chip';
    const name = document.createElement('span');
    name.textContent = image.name;
    const remove = document.createElement('button');
    remove.type = 'button';
    remove.setAttribute('aria-label', `Remove ${image.name}`);
    remove.textContent = '×';
    remove.addEventListener('click', () => {
      images.splice(index, 1);
      renderImages();
    });
    chip.append(name, remove);
    imageList.append(chip);
  });
}

function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>"']/g, (character) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character]);
}

function cost(value) {
  const amount = Number(value);
  return Number.isFinite(amount) ? `$${amount.toFixed(6)}` : '—';
}

function renderResult(result, pending = false) {
  const key = result.model;
  let card = [...resultsGrid.querySelectorAll('.result-card')].find((item) => item.dataset.model === key);
  if (!card) {
    card = document.createElement('article');
    card.className = 'result-card';
    card.dataset.model = key;
    resultsGrid.append(card);
  }
  if (pending) {
    card.innerHTML = `<div class="card-head"><div class="card-title-row"><h3 class="card-title">${escapeHTML(result.name || key)}</h3><span class="provider-pill">${escapeHTML(result.provider || 'pending')}</span></div><div class="route-line">${escapeHTML(result.route || key)}</div></div><div class="card-pending">Running…</div>`;
    return;
  }
  const usage = result.usage || {};
  const error = result.error || '';
  const responseText = error ? `Request failed: ${error}` : (result.response || 'No response text returned.');
  card.innerHTML = `
    <div class="card-head"><div class="card-title-row"><h3 class="card-title">${escapeHTML(result.name || key)}</h3><span class="provider-pill">${escapeHTML(result.provider || 'unknown')}</span></div><div class="route-line">Route · ${escapeHTML(result.route || '—')}</div></div>
    <div class="metric-row">
      <div class="metric"><label>Latency</label><strong>${Number.isFinite(Number(result.latency_ms)) ? `${Number(result.latency_ms).toLocaleString()} ms` : '—'}</strong></div>
      <div class="metric"><label>Tokens</label><strong>${Number(usage.total_tokens || 0).toLocaleString()} <span style="color:#98a198;font-size:9px">(${Number(usage.prompt_tokens || 0)} + ${Number(usage.completion_tokens || 0)})</span></strong></div>
      <div class="metric"><label>Est. cost</label><strong>${cost(result.estimated_cost_usd)}</strong></div>
    </div>
    <div class="response${error ? ' card-error' : ''}"></div>
    <div class="card-foot"><span>${error ? 'ERROR' : 'RESPONSE'}</span><button class="copy-button" type="button">Copy response</button></div>`;
  const response = card.querySelector('.response');
  response.textContent = responseText;
  const copyButton = card.querySelector('.copy-button');
  copyButton.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(error ? responseText : (result.response || ''));
      copyButton.textContent = 'Copied';
      setTimeout(() => { copyButton.textContent = 'Copy response'; }, 1200);
    } catch {
      copyButton.textContent = 'Copy unavailable';
    }
  });
}

function appendDelta(modelId, text) {
  let card = [...resultsGrid.querySelectorAll('.result-card')].find((item) => item.dataset.model === modelId);
  if (!card) {
    const model = models.find((item) => item.id === modelId) || {};
    renderResult({ model: modelId, name: model.name || modelId, provider: model.provider, route: model.route }, true);
    card = [...resultsGrid.querySelectorAll('.result-card')].find((item) => item.dataset.model === modelId);
  }
  let response = card.querySelector('.response');
  if (!response) {
    card.querySelector('.card-pending')?.remove();
    response = document.createElement('div');
    response.className = 'response';
    card.append(response);
  }
  response.textContent += text;
}

async function consumeComparison(response, onResult, onDelta) {
  if (!response.body) throw new Error('Streaming responses are not available in this browser.');
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = '';
  let doneEvent = false;
  const handleLine = (line) => {
    if (!line.trim()) return;
    const event = JSON.parse(line);
    if (event.type === 'result' && event.result) onResult(event.result);
    if (event.type === 'delta' && event.model) onDelta(event.model, event.text || '');
    if (event.type === 'done') doneEvent = true;
    if (event.type === 'error') throw new Error(event.error || 'Comparison failed.');
  };
  while (true) {
    const { value, done } = await reader.read();
    pending += decoder.decode(value || new Uint8Array(), { stream: !done });
    const lines = pending.split('\n');
    pending = lines.pop();
    lines.forEach(handleLine);
    if (done) break;
  }
  if (pending.trim()) handleLine(pending);
  if (!doneEvent) throw new Error('The comparison stream ended before completion.');
}

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  const selected = selectedModelIds();
  const prompt = promptField.value.trim();
  if (selected.length < 2 || !prompt) return;
  const requestImages = images.map(({ name, mime_type, data }) => ({ name, mime_type, data }));
  runButton.disabled = true;
  runButton.querySelector('span:first-child').textContent = 'Comparing…';
  document.querySelector('.live-dot').classList.add('running');
  runStatus.textContent = `Running ${selected.length} models in parallel`;
  resultsGrid.replaceChildren();
  const chosenModels = selected.map((id) => models.find((model) => model.id === id)).filter(Boolean);
  chosenModels.forEach((model) => renderResult({ model: model.id, name: model.name, provider: model.provider, route: model.route }, true));
  const received = [];
  lastComparison = { prompt, images: requestImages.map(({ name }) => name), models: selected, results: received, created_at: new Date().toISOString() };
  downloadMarkdown.disabled = true;
  downloadJSON.disabled = true;
  resultSummary.textContent = 'Waiting for responses…';
  try {
    const response = await fetch('/api/model-compare', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/x-ndjson' },
      body: JSON.stringify({ models: selected, prompt, messages: requestMessages || undefined, max_output: Number.parseInt(requestMaxOutputField.value, 10) || 0, images: requestImages }),
    });
    if (!response.ok) {
      const detail = await response.text();
      throw new Error(detail || `Comparison request failed (${response.status})`);
    }
    await consumeComparison(response, (result) => {
      received.push(result);
      renderResult(result);
      resultSummary.textContent = `${received.length} of ${selected.length} responses received`;
      runStatus.textContent = `${received.length} of ${selected.length} finished`;
    }, (model, text) => {
      appendDelta(model, text);
      runStatus.textContent = `Receiving ${model}…`;
    });
    const failures = received.filter((result) => result.error).length;
    resultSummary.textContent = `${received.length} responses · ${failures} errors`;
    runStatus.textContent = failures ? 'Comparison finished with errors' : 'Comparison complete';
    downloadMarkdown.disabled = received.length === 0;
    downloadJSON.disabled = received.length === 0;
  } catch (error) {
    runStatus.textContent = error.message;
    resultSummary.textContent = 'Comparison could not finish';
    if (received.length) {
      downloadMarkdown.disabled = false;
      downloadJSON.disabled = false;
    } else {
      const note = document.createElement('div');
      note.className = 'empty-state';
      note.innerHTML = '<p></p>';
      note.querySelector('p').textContent = error.message;
      resultsGrid.replaceChildren(note);
    }
  } finally {
    runButton.disabled = selectedModelIds().length < 2;
    runButton.querySelector('span:first-child').textContent = 'Compare responses';
    document.querySelector('.live-dot').classList.remove('running');
  }
});

function download(filename, content, mimeType) {
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob([content], { type: mimeType }));
  link.download = filename;
  link.click();
  URL.revokeObjectURL(link.href);
}

function safeFilename(value) {
  return value.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 44) || 'comparison';
}

downloadJSON.addEventListener('click', () => {
  if (!lastComparison) return;
  download(`${safeFilename(lastComparison.prompt)}.json`, JSON.stringify(lastComparison, null, 2), 'application/json');
});

downloadMarkdown.addEventListener('click', () => {
  if (!lastComparison) return;
  const lines = [`# Model comparison`, '', `**Prompt:** ${lastComparison.prompt}`, '', `**Models:** ${lastComparison.models.join(', ')}`, ''];
  for (const result of lastComparison.results) {
    lines.push(`## ${result.name || result.model}`, '', `- Provider: ${result.provider || '—'}`, `- Route: ${result.route || '—'}`, `- Latency: ${result.latency_ms ?? '—'} ms`, `- Tokens: ${result.usage?.total_tokens ?? '—'} (prompt ${result.usage?.prompt_tokens ?? '—'}, completion ${result.usage?.completion_tokens ?? '—'})`, `- Estimated cost: ${cost(result.estimated_cost_usd)}`, '');
    if (result.error) lines.push(`**Error:** ${result.error}`, '');
    lines.push('```text', result.response || '', '```', '');
  }
  download(`${safeFilename(lastComparison.prompt)}.md`, lines.join('\n'), 'text/markdown');
});

loadModels();
