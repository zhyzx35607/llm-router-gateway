const modelSelect = document.querySelector('#model-select');
const modelList = document.querySelector('#model-list');
const modelCount = document.querySelector('#model-count');
const requestsBody = document.querySelector('#requests-body');
const requestCount = document.querySelector('#request-count');
const requestRange = document.querySelector('#request-range');
const connectionLabel = document.querySelector('#connection-label');
const connection = document.querySelector('.connection');
const response = document.querySelector('#response');
const responseModel = document.querySelector('#response-model');
const responseMeta = document.querySelector('#response-meta');
const responseTime = document.querySelector('#response-time');
const responseErrorPanel = document.querySelector('#response-error');
const chatStatus = document.querySelector('#chat-status');
const sendButton = document.querySelector('#send-button');
const copyRequestButton = document.querySelector('#copy-request');
const exportRequestButton = document.querySelector('#export-request');
const chatForm = document.querySelector('#chat-form');
const promptInput = document.querySelector('#prompt');
const streamMode = document.querySelector('#stream-mode');
const imageFileInput = document.querySelector('#image-file');
const attachImageButton = document.querySelector('#attach-image');
const imagePreview = document.querySelector('#image-preview');
const imagePreviewImg = document.querySelector('#image-preview-img');
const imageName = document.querySelector('#image-name');
const removeImageButton = document.querySelector('#remove-image');
const healthList = document.querySelector('#provider-health-list');
const healthMessage = document.querySelector('#health-message');
const healthRefresh = document.querySelector('#refresh-provider-health');
const presetForm = document.querySelector('#preset-form');
const presetNameInput = document.querySelector('#preset-name');
const presetProviderSelect = document.querySelector('#preset-provider');
const presetModelSelect = document.querySelector('#preset-model');
const presetTemperatureInput = document.querySelector('#preset-temperature');
const presetMaxTokensInput = document.querySelector('#preset-max-tokens');
const presetFormTitle = document.querySelector('#preset-form-title');
const presetSaveButton = document.querySelector('#preset-save');
const presetCancelButton = document.querySelector('#preset-cancel');
const presetList = document.querySelector('#preset-list');
const presetCount = document.querySelector('#preset-count');
const presetMessage = document.querySelector('#preset-message');
const routePreviewForm = document.querySelector('#route-preview-form');
const routePreviewModel = document.querySelector('#route-preview-model');
const routePreviewProfile = document.querySelector('#route-preview-profile');
const routePreviewMessage = document.querySelector('#route-preview-message');
const routePreviewStatus = document.querySelector('#route-preview-status');
const routePreviewResult = document.querySelector('#route-preview-result');
const routePreviewButton = document.querySelector('#preview-route-button');
const copyRoutePreviewButton = document.querySelector('#copy-route-preview-request');
const routePreviewCurl = document.querySelector('#route-preview-curl');
const conversationModel = document.querySelector('#conversation-model');
const conversationTitle = document.querySelector('#conversation-title');
const systemInstruction = document.querySelector('#system-instruction');
const conversationMessages = document.querySelector('#conversation-messages');
const conversationPrompt = document.querySelector('#conversation-prompt');
const conversationForm = document.querySelector('#conversation-form');
const conversationStatus = document.querySelector('#conversation-status');
const conversationList = document.querySelector('#conversation-list');
const conversationListStatus = document.querySelector('#conversation-list-status');
const stopGenerationButton = document.querySelector('#stop-generation');
const sendConversationButton = document.querySelector('#send-conversation');
const newChatButton = document.querySelector('#new-chat');
const exportChatMarkdownButton = document.querySelector('#export-chat-markdown');
const exportChatJSONButton = document.querySelector('#export-chat-json');
const templateImportFile = document.querySelector('#template-import-file');
const templateImportButton = document.querySelector('#template-import');
const templateExportButton = document.querySelector('#template-export');
const templateNewButton = document.querySelector('#template-new');
const templateCount = document.querySelector('#template-count');
const templateListStatus = document.querySelector('#template-list-status');
const templateList = document.querySelector('#template-list');
const templateMessage = document.querySelector('#template-message');
const templateEmpty = document.querySelector('#template-empty');
const templateBuilder = document.querySelector('#template-builder');
const templateSelectedName = document.querySelector('#template-selected-name');
const templateSelectedDescription = document.querySelector('#template-selected-description');
const templateEditButton = document.querySelector('#template-edit');
const templateDuplicateButton = document.querySelector('#template-duplicate');
const templateDeleteButton = document.querySelector('#template-delete');
const templateModel = document.querySelector('#template-model');
const templateFields = document.querySelector('#template-fields');
const templateRenderButton = document.querySelector('#template-render');
const templatePreview = document.querySelector('#template-preview');
const templatePreviewCount = document.querySelector('#template-preview-count');
const templatePreviewText = document.querySelector('#template-preview-text');
const templateRenderStatus = document.querySelector('#template-render-status');
const templateOpenChatButton = document.querySelector('#template-open-chat');
const templateEditor = document.querySelector('#template-editor');
const templateEditorTitle = document.querySelector('#template-editor-title');
const templateNameInput = document.querySelector('#template-name');
const templateDescriptionInput = document.querySelector('#template-description');
const templatePromptInput = document.querySelector('#template-prompt');
const templateEditorMessage = document.querySelector('#template-editor-message');
const templateCancelButton = document.querySelector('#template-cancel');
const batchForm = document.querySelector('#batch-form');
const batchFileInput = document.querySelector('#batch-file');
const batchPromptColumn = document.querySelector('#batch-prompt-column');
const batchIDColumn = document.querySelector('#batch-id-column');
const batchModelSelect = document.querySelector('#batch-model');
const batchNameInput = document.querySelector('#batch-name');
const batchMessage = document.querySelector('#batch-message');
const batchRunButton = document.querySelector('#batch-run');
const batchPreviewBody = document.querySelector('#batch-preview-body');
const batchPreviewCount = document.querySelector('#batch-preview-count');
const batchList = document.querySelector('#batch-list');
const batchResults = document.querySelector('#batch-results');
const batchResultsTitle = document.querySelector('#batch-results-title');
const batchResultsMeta = document.querySelector('#batch-results-meta');
const batchResultsMessage = document.querySelector('#batch-results-message');
const batchResultsBody = document.querySelector('#batch-results-body');
const batchRerunButton = document.querySelector('#batch-rerun');
const batchExportCSV = document.querySelector('#batch-export-csv');
const batchExportJSONL = document.querySelector('#batch-export-jsonl');
const usageFrom = document.querySelector('#usage-from');
const usageTo = document.querySelector('#usage-to');
const usageMessage = document.querySelector('#usage-message');
const usageSummaryBody = document.querySelector('#usage-summary-body');
const usagePricesBody = document.querySelector('#usage-prices-body');
const audioSpeechForm = document.querySelector('#audio-speech-form');
const audioSpeechModel = document.querySelector('#audio-speech-model');
const audioSpeechVoice = document.querySelector('#audio-speech-voice');
const audioSpeechInput = document.querySelector('#audio-speech-input');
const audioSpeechAvailability = document.querySelector('#audio-speech-availability');
const audioSpeechStatus = document.querySelector('#audio-speech-status');
const audioSpeechSubmit = document.querySelector('#audio-speech-submit');
const audioSpeechPlayer = document.querySelector('#audio-speech-player');
const audioSpeechDownload = document.querySelector('#audio-speech-download');
const audioSpeechCurl = document.querySelector('#audio-speech-curl-code code');
const audioSpeechCopyCurl = document.querySelector('#audio-speech-copy-curl');
const audioTranscriptionForm = document.querySelector('#audio-transcription-form');
const audioTranscriptionModel = document.querySelector('#audio-transcription-model');
const audioTranscriptionLanguage = document.querySelector('#audio-transcription-language');
const audioTranscriptionFile = document.querySelector('#audio-transcription-file');
const audioTranscriptionPlayer = document.querySelector('#audio-transcription-player');
const audioTranscriptionStatus = document.querySelector('#audio-transcription-status');
const audioTranscriptionSubmit = document.querySelector('#audio-transcription-submit');
const audioTranscriptionText = document.querySelector('#audio-transcription-text');
const audioTranscriptionCopy = document.querySelector('#audio-transcription-copy');
const audioTranscriptionDownload = document.querySelector('#audio-transcription-download');
const maxAudioTranscriptionBytes = 25 * 1024 * 1024;

let chatModels = [];
let attachedImage = null;
let imageReadVersion = 0;
let configuredModels = [];
let editingPreset = null;
let expandedRequest = null;
let providerHealth = null;
let savedConversations = [];
let activeConversation = null;
let generationController = null;
let conversationBusy = false;
let promptTemplates = [];
let selectedPromptTemplateID = '';
let editingPromptTemplateID = '';
let renderedTemplatePrompt = null;
let preserveConversationPrompt = false;
let batchFile = null;
let batchPreviewRows = [];
let batchHeaders = [];
let activeBatchID = '';
let batchPollTimer = null;
let batchPreviewVersion = 0;
let selectedBatchRows = new Set();
let audioPreviewURL = '';
let audioTranscriptionBusy = false;
let audioSpeechURL = '';
let audioSpeechBusy = false;
const healthFilters = { status: 'all', capability: 'all' };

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

function currentChatRequest() {
  const prompt = promptInput.value.trim();
  if (!modelSelect.value || !prompt) return null;
  if (attachedImage && !selectedModelSupportsVision()) return null;
  const content = attachedImage
    ? [
      { type: 'text', text: prompt },
      { type: 'image_url', image_url: { url: attachedImage.dataURL } },
    ]
    : prompt;
  return {
    model: modelSelect.value,
    messages: [{ role: 'user', content }],
    stream: streamMode.checked,
  };
}

function updateCopyRequestButton() {
  const available = currentChatRequest() !== null;
  copyRequestButton.disabled = !available;
  exportRequestButton.disabled = !available;
}

function selectedModelSupportsVision() {
  return chatModels.some((model) => model.id === modelSelect.value && healthCapabilities(model).vision);
}

function renderChatModelOptions(selectedModel = modelSelect.value) {
  const models = attachedImage
    ? chatModels.filter((model) => healthCapabilities(model).vision)
    : chatModels;
  modelSelect.replaceChildren();

  if (!models.length) {
    modelSelect.add(new Option(attachedImage ? 'No vision-capable models' : 'No configured models', ''));
    modelSelect.disabled = true;
    return;
  }

  modelSelect.disabled = false;
  for (const model of models) modelSelect.add(new Option(model.id, model.id));
  if (models.some((model) => model.id === selectedModel)) modelSelect.value = selectedModel;
  else modelSelect.selectedIndex = 0;
}

function updateImagePreview() {
  if (attachedImage) {
    imagePreviewImg.src = attachedImage.dataURL;
    imageName.textContent = attachedImage.name;
    imagePreview.hidden = false;
  } else {
    imagePreviewImg.removeAttribute('src');
    imageName.textContent = '';
    imagePreview.hidden = true;
  }
  attachImageButton.textContent = attachedImage ? 'Replace image' : 'Attach image';
  renderChatModelOptions();
  updateCopyRequestButton();
}

function setAttachedImage(file) {
  if (!file) return;
  const readVersion = ++imageReadVersion;
  if (!['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(file.type)) {
    setChatStatus('Choose a PNG, JPEG, GIF, or WebP image', true);
    imageFileInput.value = '';
    return;
  }
  if (file.size > 5 * 1024 * 1024) {
    setChatStatus('Image must be 5 MB or smaller', true);
    imageFileInput.value = '';
    return;
  }

  const reader = new FileReader();
  reader.addEventListener('load', () => {
    if (readVersion !== imageReadVersion) return;
    attachedImage = { name: file.name, dataURL: reader.result };
    imageFileInput.value = '';
    updateImagePreview();
    setChatStatus(modelSelect.disabled ? 'No vision-capable model is configured' : `Attached ${file.name}`, modelSelect.disabled);
  });
  reader.addEventListener('error', () => {
    if (readVersion === imageReadVersion) setChatStatus('Could not read this image', true);
  });
  reader.readAsDataURL(file);
}

function healthStatus(value) {
  return ['healthy', 'degraded', 'unavailable'].includes(value) ? value : 'unavailable';
}

function healthTime(value) {
  if (!value) return 'Never checked';
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? date.toLocaleString() : String(value);
}

function healthLatency(value) {
  const latency = Number(value);
  return value === null || value === undefined || value === '' || !Number.isFinite(latency)
    ? '—'
    : `${Math.round(latency)} ms`;
}

function healthCapabilities(model) {
  const capabilities = model.capabilities || {};
  return {
    text: Boolean(capabilities.text),
    vision: Boolean(capabilities.vision),
    tools: Boolean(capabilities.tools ?? capabilities.tool_calling ?? capabilities.tool_call),
  };
}

function filteredHealthModels(provider) {
  return (provider.models || []).filter((model) => {
    const status = healthStatus(model.status || provider.status);
    if (healthFilters.status !== 'all' && healthFilters.status !== status) return false;
    if (healthFilters.capability !== 'all' && !healthCapabilities(model)[healthFilters.capability]) return false;
    return true;
  });
}

function requestExample(model) {
  const body = JSON.stringify({
    model: model.alias || model.id,
    messages: [{ role: 'user', content: 'Hello!' }],
  }, null, 2);
  const quotedBody = `'${body.replaceAll("'", "'\\''")}'`;
  const continuation = String.fromCharCode(92);
  return [
    `curl '${window.location.origin}/v1/chat/completions' ${continuation}`,
    `  -H 'Content-Type: application/json' ${continuation}`,
    `  -d ${quotedBody}`,
  ].join('\n');
}

async function copyHealthRequest(model, button) {
  const snippet = requestExample(model);
  const copied = await copyText(snippet);
  if (copied) {
    button.textContent = 'Copied';
    window.setTimeout(() => { button.textContent = 'Copy request'; }, 1400);
  } else {
    healthMessage.classList.add('error');
    healthMessage.textContent = 'Could not copy the request. Check browser clipboard permissions.';
  }
}

function renderProviderHealth(payload) {
  providerHealth = payload || { providers: [] };
  const providers = Array.isArray(providerHealth.providers) ? providerHealth.providers : [];
  const counts = { healthy: 0, degraded: 0, unavailable: 0 };
  for (const provider of providers) {
    for (const model of provider.models || []) counts[healthStatus(model.status || provider.status)]++;
  }
  document.querySelector('#health-provider-count').textContent = String(providers.length);
  document.querySelector('#health-healthy-count').textContent = String(counts.healthy);
  document.querySelector('#health-degraded-count').textContent = String(counts.degraded);
  document.querySelector('#health-unavailable-count').textContent = String(counts.unavailable);
  document.querySelector('#health-last-checked').textContent = `Last checked: ${healthTime(providerHealth.checked_at)}`;
  healthList.replaceChildren();

  let rendered = 0;
  for (const provider of providers) {
    const models = filteredHealthModels(provider);
    if ((provider.models || []).length && !models.length) continue;
    rendered++;
    const card = element('article', 'health-provider-card');
    const head = element('div', 'health-provider-head');
    const info = element('div');
    info.append(element('div', 'health-provider-name', provider.name || 'Provider'));
    const meta = element('div', 'health-provider-meta');
    meta.append(
      element('span', '', `Checked ${healthTime(provider.checked_at || providerHealth.checked_at)}`),
      element('span', '', `Probe ${healthLatency(provider.latency_ms)}`),
    );
    info.append(meta);
    if (provider.error) info.append(element('p', 'health-failure', provider.error));
    const status = healthStatus(provider.status);
    head.append(info, element('span', `health-badge ${status}`, status));
    card.append(head);

    const modelList = element('div', 'health-model-list');
    for (const model of models) {
      const modelStatus = healthStatus(model.status || provider.status);
      const row = element('div', 'health-model');
      const modelInfo = element('div', 'health-model-info');
      modelInfo.append(element('div', 'health-model-name', model.alias || model.id || 'Unknown model'));
      const detail = element('div', 'health-model-detail', `${modelStatus} · ${healthLatency(model.latency_ms)}`);
      if (model.error) {
        detail.textContent += ` · ${model.error}`;
        detail.title = model.error;
      }
      modelInfo.append(detail);

      const capabilityList = element('div', 'health-capabilities');
      const capabilities = healthCapabilities(model);
      for (const [key, label] of [['text', 'Text'], ['vision', 'Vision'], ['tools', 'Tools']]) {
        if (capabilities[key]) capabilityList.append(element('span', 'health-capability', label));
      }

      const copy = element('button', 'health-copy', 'Copy request');
      copy.type = 'button';
      copy.disabled = modelStatus === 'unavailable';
      copy.title = copy.disabled ? 'This model is unavailable' : 'Copy an OpenAI-compatible request';
      copy.addEventListener('click', () => copyHealthRequest(model, copy));
      row.append(modelInfo, capabilityList, copy);
      modelList.append(row);
    }
    if (!(provider.models || []).length) {
      modelList.append(element('p', 'health-empty', provider.error || 'No models were returned by this provider.'));
    }
    card.append(modelList);
    healthList.append(card);
  }

  if (!rendered) {
    const empty = element('div', 'health-empty');
    const title = element('strong', '', providers.length ? 'No models match these filters' : 'No provider checks yet');
    const hint = element('span', '', providers.length ? 'Choose another status or capability filter.' : 'Run checks to inspect configured providers and models.');
    empty.append(title, hint);
    healthList.append(empty);
  }
}

async function loadProviderHealth() {
  const result = await fetch('/dashboard/api/provider-health', { headers: { Accept: 'application/json' } });
  if (!result.ok) throw new Error(`Provider health returned ${result.status}`);
  renderProviderHealth(await result.json());
}

async function checkProviders() {
  healthRefresh.disabled = true;
  healthRefresh.textContent = 'Checking…';
  healthMessage.classList.remove('error');
  healthMessage.textContent = 'Probing configured providers…';
  try {
    const result = await fetch('/dashboard/api/provider-health/check', {
      method: 'POST',
      headers: { Accept: 'application/json' },
    });
    if (!result.ok) throw new Error(`Provider check returned ${result.status}`);
    renderProviderHealth(await result.json());
    healthMessage.textContent = 'Provider checks completed.';
  } catch (error) {
    healthMessage.classList.add('error');
    healthMessage.textContent = error.message || 'Provider checks failed.';
  } finally {
    healthRefresh.disabled = false;
    healthRefresh.innerHTML = 'Run checks <span aria-hidden="true">↻</span>';
  }
}

function formatTokens(usage) {
  if (!usage || typeof usage !== 'object') return '用量未知';
  const total = Number(usage.total_tokens);
  if (Number.isFinite(total)) return `${total.toLocaleString()} total`;
  const prompt = Number(usage.prompt_tokens);
  const completion = Number(usage.completion_tokens);
  const parts = [];
  if (Number.isFinite(prompt)) parts.push(`${prompt.toLocaleString()} in`);
  if (Number.isFinite(completion)) parts.push(`${completion.toLocaleString()} out`);
  return parts.length ? parts.join(' · ') : '用量未知';
}

function formatUsage(usage) {
  if (!usage || typeof usage !== 'object') return '';
  const fields = [
    ['prompt_tokens', 'Prompt'],
    ['completion_tokens', 'Completion'],
    ['total_tokens', 'Total'],
  ];
  const details = fields.flatMap(([key, label]) => {
    const value = usage[key];
    const count = Number(value);
    return value !== null && value !== undefined && value !== '' && Number.isFinite(count)
      ? [`${label} ${count.toLocaleString()}`]
      : [];
  });
  return details.length ? `${details.join(' · ')} tokens` : '';
}

function formatElapsed(milliseconds) {
  const elapsed = Math.max(0, milliseconds);
  return elapsed < 1000 ? `${Math.round(elapsed).toLocaleString()} ms` : `${(elapsed / 1000).toFixed(2)} s`;
}

function curlCommand(request, payloadFile = '') {
  const quote = (value) => `'${value.replaceAll("'", "'\\''")}'`;
  const endpoint = `${window.location.origin}/v1/chat/completions`;
  const accept = request.stream ? 'text/event-stream' : 'application/json';
  const continuation = String.fromCharCode(92);
  const bodyArgument = payloadFile
    ? `--data-binary @${payloadFile}`
    : `-d ${quote(JSON.stringify(request))}`;
  return [
    `curl ${request.stream ? '-N ' : ''}${quote(endpoint)}`,
    `-H 'Content-Type: application/json'`,
    `-H ${quote(`Accept: ${accept}`)}`,
    bodyArgument,
  ].join(` ${continuation}\n  `);
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (_) {
    const input = element('textarea');
    input.value = text;
    input.setAttribute('readonly', '');
    input.style.position = 'fixed';
    input.style.left = '-9999px';
    document.body.append(input);
    let copied = false;
    try {
      input.select();
      copied = document.execCommand('copy');
    } catch (_) {
      copied = false;
    }
    input.remove();
    return copied;
  }
}

async function copyCurrentRequest() {
  const request = currentChatRequest();
  if (!request) return;
  const hasImage = Boolean(attachedImage);
  const copied = await copyText(curlCommand(request, hasImage ? 'playground-request.json' : ''));
  if (copied) {
    copyRequestButton.textContent = 'Copied';
    setChatStatus(hasImage ? 'Curl copied. Export playground-request.json before running it.' : 'Curl request copied');
    window.setTimeout(() => { copyRequestButton.textContent = 'Copy curl'; }, 1400);
  } else {
    setChatStatus('Could not copy the request', true);
  }
}

function exportCurrentRequest() {
  const request = currentChatRequest();
  if (!request) return;
  const payload = new Blob([JSON.stringify(request, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(payload);
  const link = element('a');
  link.href = url;
  link.download = 'playground-request.json';
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  setChatStatus('Exported playground-request.json');
}

function currentRoutePreviewRequest() {
  const model = routePreviewModel.value.trim();
  const message = routePreviewMessage.value.trim();
  if (!model || !message) return null;

  const request = {
    model,
    messages: [{ role: 'user', content: message }],
  };
  if (routePreviewProfile.value) request.router_profile = routePreviewProfile.value;
  return request;
}

function updateRoutePreviewRequest() {
  const request = currentRoutePreviewRequest();
  copyRoutePreviewButton.disabled = request === null;
  routePreviewCurl.textContent = request
    ? curlCommand(request)
    : 'Enter a model and representative message to prepare a request.';
}

function setRoutePreviewStatus(message, isError = false) {
  routePreviewStatus.textContent = message;
  routePreviewStatus.classList.toggle('error', isError);
}

function renderRoutePreview(payload) {
  const selected = payload.selected || {};
  document.querySelector('#route-preview-rule').textContent = payload.matched_rule || 'Direct model selection';
  document.querySelector('#route-preview-selected').textContent = `${selected.provider || 'Unknown provider'} / ${selected.model || 'Unknown model'}`;
  document.querySelector('#route-preview-upstream').textContent = selected.upstream_model
    ? `Upstream model ${selected.upstream_model}`
    : '';

  const fallbackList = document.querySelector('#route-preview-fallback');
  fallbackList.replaceChildren();
  for (const route of payload.fallback || []) {
    const item = element('li', '', `${route.provider} / ${route.model}`);
    if (route.upstream_model) item.append(element('span', 'route-preview-upstream', `Upstream model ${route.upstream_model}`));
    fallbackList.append(item);
  }
  if (!fallbackList.childElementCount) {
    fallbackList.append(element('li', 'route-preview-no-fallback', 'No fallback route configured'));
  }
  routePreviewResult.hidden = false;
}

async function previewRoute(event) {
  event.preventDefault();
  const request = currentRoutePreviewRequest();
  if (!request) return;

  routePreviewButton.disabled = true;
  routePreviewResult.hidden = true;
  setRoutePreviewStatus('Checking the current routing configuration…');
  try {
    const result = await fetch('/dashboard/api/route-preview', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(request),
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not preview route'));
    renderRoutePreview(await result.json());
    setRoutePreviewStatus('Route preview completed without sending the request.');
  } catch (error) {
    setRoutePreviewStatus(error.message || 'Could not preview route.', true);
  } finally {
    routePreviewButton.disabled = false;
  }
}

async function copyRoutePreviewRequest() {
  const request = currentRoutePreviewRequest();
  if (!request) return;
  const copied = await copyText(curlCommand(request));
  if (copied) {
    copyRoutePreviewButton.textContent = 'Copied';
    window.setTimeout(() => { copyRoutePreviewButton.textContent = 'Copy curl'; }, 1400);
  } else {
    setRoutePreviewStatus('Could not copy the request. Check browser clipboard permissions.', true);
  }
}

async function loadRoutePreviewOptions() {
  try {
    const result = await fetch('/dashboard/api/route-preview', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`Route preview options returned ${result.status}`);
    const payload = await result.json();
    const models = Array.isArray(payload.models) ? payload.models : [];
    const modelOptions = document.querySelector('#route-preview-models');
    modelOptions.replaceChildren();
    for (const model of models) {
      const option = element('option');
      option.value = model.alias;
      option.label = model.provider ? `${model.provider} · ${model.upstream_model || model.alias}` : model.alias;
      modelOptions.append(option);
    }

    const previousProfile = routePreviewProfile.value;
    routePreviewProfile.replaceChildren(new Option('Direct model selection', ''));
    for (const profile of Array.isArray(payload.profiles) ? payload.profiles : []) {
      routePreviewProfile.add(new Option(profile.name, profile.name));
    }
    if ([...routePreviewProfile.options].some((option) => option.value === previousProfile)) {
      routePreviewProfile.value = previousProfile;
    }
    updateRoutePreviewRequest();
  } catch (error) {
    setRoutePreviewStatus(error.message || 'Could not load route preview options.', true);
  }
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
  const selectedModel = modelSelect.value;
  chatModels = models.filter((model) => typeof model.id === 'string' && model.id.length > 0);
  modelCount.textContent = String(chatModels.length);
  renderAudioSpeechModels(audioSpeechModel.value);
  renderAudioTranscriptionModels(audioTranscriptionModel.value);
  renderConversationModelOptions(activeConversation?.model || conversationModel.value);
  renderTemplateModelChoices(templateModel.value);
  renderBatchModelChoices();
  newChatButton.disabled = chatModels.length === 0;

  if (!chatModels.length) {
    renderChatModelOptions();
    modelList.replaceChildren(element('p', 'empty-state', 'No model aliases are configured yet.'));
    renderPresetModelChoices();
    updateCopyRequestButton();
    return;
  }

  renderChatModelOptions(selectedModel);
  modelList.replaceChildren();
  for (const model of chatModels) {
    const row = element('div', 'model-row-item');
    const main = element('div', 'model-main');
    main.append(element('div', 'model-name', model.id));
    main.append(element('div', 'model-description', healthCapabilities(model).vision ? 'Vision-capable model' : 'Configured alias'));
    row.append(main, element('span', 'model-provider', modelProvider(model)));
    modelList.append(row);
  }
  renderPresetModelChoices();
  updateCopyRequestButton();
}

function renderAudioTranscriptionModels(selected = '') {
  audioTranscriptionModel.replaceChildren();
  if (!chatModels.length) {
    audioTranscriptionModel.add(new Option('暂无已配置模型', ''));
    audioTranscriptionModel.disabled = true;
    updateAudioTranscriptionControls();
    return;
  }

  audioTranscriptionModel.disabled = audioTranscriptionBusy;
  for (const model of chatModels) audioTranscriptionModel.add(new Option(model.id, model.id));
  audioTranscriptionModel.value = chatModels.some((model) => model.id === selected) ? selected : chatModels[0].id;
  updateAudioTranscriptionControls();
}

function speechModels() {
  return configuredModels.filter((model) =>
    typeof model.id === 'string' && model.id.length > 0
      && typeof model.provider === 'string' && model.provider.length > 0
      && Boolean(model.capabilities?.speech));
}

function speechModelKey(model) {
  return JSON.stringify([model.provider, model.id]);
}

function selectedSpeechModel() {
  const selectedKey = audioSpeechModel.value;
  return speechModels().find((model) => speechModelKey(model) === selectedKey) || null;
}

function renderAudioSpeechModels(selected = '') {
  const models = speechModels();
  audioSpeechModel.replaceChildren();
  if (!models.length) {
    audioSpeechModel.add(new Option('暂无支持语音合成的模型', ''));
    audioSpeechModel.disabled = true;
    audioSpeechAvailability.textContent = chatModels.length
      ? '当前已配置模型均不支持语音合成。请配置支持语音合成的上游模型。'
      : '暂无已配置模型。请先配置支持语音合成的上游模型。';
    updateAudioSpeechControls();
    renderAudioSpeechCurl();
    return;
  }

  audioSpeechModel.disabled = audioSpeechBusy;
  for (const model of models) {
    audioSpeechModel.add(new Option(`${model.id} · ${model.upstream_model || model.id} · ${modelProvider(model)}`, speechModelKey(model)));
  }
  const preferredModel = models.find((model) => model.id === 'speech') || models[0];
  audioSpeechModel.value = models.some((model) => speechModelKey(model) === selected) ? selected : speechModelKey(preferredModel);
  const unsupportedNotice = configuredModels.length > models.length
    ? '其他已配置上游模型不支持语音合成，未显示在此列表中。'
    : '';
  audioSpeechAvailability.textContent = `已找到 ${models.length} 个支持语音合成的已配置模型。${unsupportedNotice}`;
  updateAudioSpeechControls();
  renderAudioSpeechCurl();
}

function updateAudioSpeechControls() {
  const hasModel = Boolean(selectedSpeechModel());
  const hasInput = Boolean(audioSpeechInput.value.trim());
  audioSpeechModel.disabled = audioSpeechBusy || speechModels().length === 0;
  audioSpeechVoice.disabled = audioSpeechBusy;
  audioSpeechInput.disabled = audioSpeechBusy;
  audioSpeechSubmit.disabled = audioSpeechBusy || !hasModel || !hasInput;
  audioSpeechSubmit.querySelector('span').textContent = audioSpeechBusy ? '正在生成…' : '生成语音';
  audioSpeechCopyCurl.disabled = !hasModel || !hasInput;
}

function audioSpeechCurlCommand() {
  const model = selectedSpeechModel();
  if (!model) return '';
  const quote = (value) => `'${String(value).replaceAll("'", "'\\''")}'`;
  const body = JSON.stringify({
    model: model.id,
    input: audioSpeechInput.value,
    voice: audioSpeechVoice.value,
    response_format: 'mp3',
  });
  const endpoint = `${window.location.origin}/v1/audio/speech`;
  const continuation = String.fromCharCode(92);
  return [
    `curl --fail --show-error ${quote(endpoint)}`,
    `-H 'Content-Type: application/json'`,
    `-H 'Accept: audio/mpeg'`,
    `-H ${quote(`X-Router-Provider: ${model.provider}`)}`,
    `-d ${quote(body)}`,
    `-o 'speech.mp3'`,
  ].join(` ${continuation}\n  `);
}

function renderAudioSpeechCurl() {
  if (!audioSpeechModel.value) {
    audioSpeechCurl.textContent = '请选择支持语音合成的模型后生成 curl 示例。';
  } else if (!audioSpeechInput.value.trim()) {
    audioSpeechCurl.textContent = '请输入试听文本后生成对应的 curl 示例。';
  } else {
    audioSpeechCurl.textContent = audioSpeechCurlCommand();
  }
  updateAudioSpeechControls();
}

function setAudioSpeechStatus(message, isError = false) {
  audioSpeechStatus.textContent = message;
  audioSpeechStatus.classList.toggle('error', isError);
}

function clearAudioSpeechOutput() {
  if (audioSpeechURL) URL.revokeObjectURL(audioSpeechURL);
  audioSpeechURL = '';
  audioSpeechPlayer.removeAttribute('src');
  audioSpeechPlayer.hidden = true;
  audioSpeechDownload.removeAttribute('href');
  audioSpeechDownload.hidden = true;
}

function handleAudioSpeechParameterChange() {
  const hadAudio = Boolean(audioSpeechURL);
  clearAudioSpeechOutput();
  renderAudioSpeechCurl();
  if (hadAudio) setAudioSpeechStatus('参数已更改，请重新生成语音。');
}

async function generateAudioSpeech(event) {
  event.preventDefault();
  const model = selectedSpeechModel();
  if (!model || !audioSpeechInput.value.trim() || audioSpeechBusy) return;

  const request = {
    model: model.id,
    input: audioSpeechInput.value,
    voice: audioSpeechVoice.value,
    response_format: 'mp3',
  };
  audioSpeechBusy = true;
  clearAudioSpeechOutput();
  updateAudioSpeechControls();
  setAudioSpeechStatus('正在生成语音…');
  try {
    const result = await fetch('/v1/audio/speech', {
      method: 'POST',
      headers: {
        Accept: 'audio/mpeg',
        'Content-Type': 'application/json',
        'X-Router-Provider': model.provider,
      },
      body: JSON.stringify(request),
    });
    if (!result.ok) throw new Error(await responseError(result, '语音生成失败'));
    const audio = await result.blob();
    if (!audio.size) throw new Error('语音服务返回了空文件。');

    audioSpeechURL = URL.createObjectURL(audio);
    audioSpeechPlayer.src = audioSpeechURL;
    audioSpeechPlayer.hidden = false;
    audioSpeechDownload.href = audioSpeechURL;
    audioSpeechDownload.hidden = false;
    setAudioSpeechStatus('生成完成，可以试听或下载 MP3。');
  } catch (error) {
    setAudioSpeechStatus(error.message || '语音生成失败，请检查模型和上游服务。', true);
  } finally {
    audioSpeechBusy = false;
    updateAudioSpeechControls();
  }
}

async function copyAudioSpeechCurl() {
  if (audioSpeechCopyCurl.disabled) return;
  const copied = await copyText(audioSpeechCurl.textContent);
  setAudioSpeechStatus(copied ? '已复制对应当前参数的 curl 命令。' : '复制失败，请检查浏览器剪贴板权限。', !copied);
}

function updateAudioTranscriptionControls() {
  const file = audioTranscriptionFile.files?.[0];
  const hasFile = Boolean(file);
  const fileIsWithinLimit = !file || file.size <= maxAudioTranscriptionBytes;
  audioTranscriptionFile.disabled = audioTranscriptionBusy;
  audioTranscriptionLanguage.disabled = audioTranscriptionBusy;
  audioTranscriptionModel.disabled = audioTranscriptionBusy || chatModels.length === 0;
  audioTranscriptionSubmit.disabled = audioTranscriptionBusy || !hasFile || !fileIsWithinLimit || !audioTranscriptionModel.value;
  audioTranscriptionSubmit.querySelector('span').textContent = audioTranscriptionBusy ? '正在转写…' : '开始转写';
}

function setAudioTranscriptionStatus(message, isError = false) {
  audioTranscriptionStatus.textContent = message;
  audioTranscriptionStatus.classList.toggle('error', isError);
}

function setAudioPreview(file) {
  if (audioPreviewURL) URL.revokeObjectURL(audioPreviewURL);
  audioPreviewURL = '';
  if (!file) {
    audioTranscriptionPlayer.removeAttribute('src');
    audioTranscriptionPlayer.hidden = true;
    return;
  }

  audioPreviewURL = URL.createObjectURL(file);
  audioTranscriptionPlayer.src = audioPreviewURL;
  audioTranscriptionPlayer.hidden = false;
}

function handleAudioTranscriptionFileChange() {
  const file = audioTranscriptionFile.files?.[0];
  setAudioPreview(file);
  audioTranscriptionText.value = '';
  audioTranscriptionCopy.disabled = true;
  audioTranscriptionDownload.disabled = true;
  if (file && file.size > maxAudioTranscriptionBytes) {
    setAudioTranscriptionStatus(`${file.name} 超过 25 MiB 限制，请选择更小的录音文件。`, true);
  } else {
    setAudioTranscriptionStatus(file ? `已选择 ${file.name}，可试听后开始转写。` : '请选择录音文件并提交。');
  }
  updateAudioTranscriptionControls();
}

async function transcribeAudio(event) {
  event.preventDefault();
  const file = audioTranscriptionFile.files?.[0];
  if (!file || !audioTranscriptionModel.value || audioTranscriptionBusy) return;
  if (file.size > maxAudioTranscriptionBytes) {
    setAudioTranscriptionStatus('录音文件超过 25 MiB 限制，请选择更小的文件。', true);
    return;
  }

  const formData = new FormData();
  formData.set('file', file);
  formData.set('model', audioTranscriptionModel.value);
  const language = audioTranscriptionLanguage.value.trim();
  if (language) formData.set('language', language);

  audioTranscriptionBusy = true;
  audioTranscriptionText.value = '';
  audioTranscriptionCopy.disabled = true;
  audioTranscriptionDownload.disabled = true;
  updateAudioTranscriptionControls();
  setAudioTranscriptionStatus('正在上传录音并转写…');
  try {
    const result = await fetch('/v1/audio/transcriptions', {
      method: 'POST',
      headers: { Accept: 'application/json, text/plain' },
      body: formData,
    });
    if (!result.ok) throw new Error(await responseError(result, '转写请求失败'));
    const body = await result.text();
    let text = body;
    if (result.headers.get('content-type')?.includes('application/json')) {
      const payload = JSON.parse(body);
      text = payload.text;
    }
    if (typeof text !== 'string') throw new Error('转写服务未返回文本结果。');

    audioTranscriptionText.value = text;
    audioTranscriptionCopy.disabled = !text;
    audioTranscriptionDownload.disabled = !text;
    setAudioTranscriptionStatus(text ? '转写完成，可以复制文本或下载 TXT。' : '转写完成，结果为空。');
  } catch (error) {
    setAudioTranscriptionStatus(error.message || '转写失败，请检查模型和上游服务。', true);
  } finally {
    audioTranscriptionBusy = false;
    updateAudioTranscriptionControls();
  }
}

async function copyAudioTranscription() {
  if (!audioTranscriptionText.value) return;
  const copied = await copyText(audioTranscriptionText.value);
  setAudioTranscriptionStatus(copied ? '已复制转写文本。' : '复制失败，请检查浏览器剪贴板权限。', !copied);
}

function downloadAudioTranscription() {
  if (!audioTranscriptionText.value) return;
  const file = new Blob([audioTranscriptionText.value], { type: 'text/plain;charset=utf-8' });
  const url = URL.createObjectURL(file);
  const link = element('a');
  link.href = url;
  link.download = '语音转写.txt';
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function renderBatchModelChoices(selected = batchModelSelect.value) {
  batchModelSelect.replaceChildren();
  if (!chatModels.length) {
    batchModelSelect.add(new Option('No configured models', ''));
    batchModelSelect.disabled = true;
    batchRunButton.disabled = true;
    return;
  }
  batchModelSelect.disabled = false;
  for (const model of chatModels) batchModelSelect.add(new Option(model.id, model.id));
  batchModelSelect.value = chatModels.some((model) => model.id === selected) ? selected : chatModels[0].id;
  updateBatchRunButton();
}

function renderPresetModelChoices(selectedProvider = presetProviderSelect.value, selectedModel = presetModelSelect.value) {
  const providers = [...new Set(configuredModels.map(modelProvider))];
  presetProviderSelect.replaceChildren();
  if (!providers.length) {
    presetProviderSelect.add(new Option('No configured providers', ''));
    presetProviderSelect.disabled = true;
    presetModelSelect.replaceChildren(new Option('No configured models', ''));
    presetModelSelect.disabled = true;
    presetSaveButton.disabled = true;
    return;
  }

  presetProviderSelect.disabled = false;
  for (const provider of providers) presetProviderSelect.add(new Option(provider, provider));
  const provider = providers.includes(selectedProvider) ? selectedProvider : providers[0];
  presetProviderSelect.value = provider;
  const models = configuredModels.filter((model) => modelProvider(model) === provider);
  presetModelSelect.replaceChildren();
  for (const model of models) presetModelSelect.add(new Option(model.id, model.id));
  presetModelSelect.disabled = models.length === 0;
  presetSaveButton.disabled = presetModelSelect.disabled;
  if (models.some((model) => model.id === selectedModel)) presetModelSelect.value = selectedModel;
  else if (models.length) presetModelSelect.selectedIndex = 0;
}

function presetRequestExample(name) {
  return curlCommand({
    model: name,
    messages: [{ role: 'user', content: 'Hello!' }],
  });
}

function setPresetMessage(message, isError = false) {
  presetMessage.textContent = message;
  presetMessage.classList.toggle('error', isError);
}

function presetButton(label, className, onClick) {
  const button = element('button', className, label);
  button.type = 'button';
  button.addEventListener('click', onClick);
  return button;
}

async function copyPresetExample(preset, button) {
  const copied = await copyText(presetRequestExample(preset.name));
  if (copied) {
    button.textContent = 'Copied';
    window.setTimeout(() => { button.textContent = 'Copy request'; }, 1400);
    setPresetMessage(`Request example for “${preset.name}” copied.`);
  } else {
    setPresetMessage('Could not copy the request. Check browser clipboard permissions.', true);
  }
}

function renderPresets(presets) {
  presets = Array.isArray(presets) ? presets : [];
  presetCount.textContent = String(presets.length);
  presetList.replaceChildren();
  if (!presets.length) {
    presetList.append(element('p', 'empty-state', 'No presets yet. Create one from a configured provider and model.'));
    return;
  }

  for (const preset of presets) {
    const card = element('article', 'preset-card');
    const heading = element('div', 'preset-card-heading');
    const identity = element('div', 'preset-identity');
    identity.append(element('h4', 'preset-name', preset.name));
    identity.append(element('span', 'model-provider', preset.provider || 'configured'));
    heading.append(identity);

    const routed = element('div', 'preset-routing');
    routed.append(element('span', 'preset-detail-label', 'Configured model'));
    routed.append(element('code', 'preset-configured-model', preset.model || '—'));
    routed.append(element('span', 'preset-detail-label', 'Resolved upstream'));
    routed.append(element('code', 'preset-upstream-model', preset.upstream_model || '—'));
    const defaults = element('div', 'preset-defaults-summary');
    defaults.append(element('span', '', `Temperature ${preset.temperature}`));
    defaults.append(element('span', '', `Max tokens ${preset.max_tokens}`));

    const example = element('div', 'preset-example');
    const exampleHeading = element('div', 'preset-example-heading');
    exampleHeading.append(element('span', '', 'Use as the request model'));
    const copy = presetButton('Copy request', 'health-copy', () => copyPresetExample(preset, copy));
    exampleHeading.append(copy);
    const code = element('pre', 'preset-example-code');
    code.textContent = presetRequestExample(preset.name);
    example.append(exampleHeading, code);

    const actions = element('div', 'preset-actions');
    actions.append(
      presetButton('Edit', 'text-button', () => editPreset(preset)),
      presetButton('Duplicate', 'text-button', () => duplicatePreset(preset)),
      presetButton('Delete', 'text-button preset-delete', () => deletePreset(preset)),
    );
    card.append(heading, routed, defaults, example, actions);
    presetList.append(card);
  }
}

async function loadPresets() {
  try {
    const result = await fetch('/dashboard/api/model-presets', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, 'Could not load model presets'));
    const payload = await result.json();
    renderPresets(payload.presets);
  } catch (error) {
    presetList.replaceChildren(element('p', 'empty-state', 'Could not load model presets. Check the gateway and refresh.'));
    presetCount.textContent = '—';
    setPresetMessage(error.message || 'Could not load model presets.', true);
  }
}

async function responseError(result, fallback) {
  const text = await result.text();
  if (!text) return `${fallback} (${result.status})`;
  try {
    const payload = JSON.parse(text);
    return payload.error || payload.message || text;
  } catch (_) {
    return text;
  }
}

function setBatchMessage(message, isError = false) {
  batchMessage.textContent = message;
  batchMessage.classList.toggle('error', isError);
}

function setBatchResultsMessage(message, isError = false) {
  batchResultsMessage.textContent = message;
  batchResultsMessage.classList.toggle('error', isError);
}

function updateBatchRunButton() {
  batchRunButton.disabled = !batchFile || !batchPromptColumn.value || !batchModelSelect.value || !batchPreviewRows.length;
}

function guessColumn(headers, candidates, fallback = '') {
  const match = headers.find((header) => candidates.includes(header.trim().toLowerCase().replaceAll(' ', '_')));
  return match || fallback;
}

function showBatchPreview(rows) {
  batchPreviewRows = Array.isArray(rows) ? rows : [];
  batchPreviewBody.replaceChildren();
  batchPreviewCount.textContent = `${batchPreviewRows.length} ${batchPreviewRows.length === 1 ? 'row' : 'rows'}`;
  if (!batchPreviewRows.length) {
    batchPreviewBody.append(element('tr', '', ''));
    const cell = element('td', 'batch-empty', batchPromptColumn.value ? 'No data rows found in this CSV.' : 'Choose the prompt column to preview rows.');
    cell.colSpan = 3;
    batchPreviewBody.firstElementChild.append(cell);
    updateBatchRunButton();
    return;
  }
  for (const row of batchPreviewRows) {
    const tr = element('tr');
    tr.append(element('td', 'batch-row-number', String(row.row_number ?? row.index ?? '—')));
    tr.append(element('td', 'batch-identifier', String(row.id ?? '')));
    tr.append(element('td', 'batch-prompt-text', String(row.prompt ?? '')));
    batchPreviewBody.append(tr);
  }
  updateBatchRunButton();
}

async function previewBatchFile() {
  if (!batchFile) return;
  const version = ++batchPreviewVersion;
  const formData = new FormData();
  formData.append('csv', batchFile);
  if (batchPromptColumn.value) formData.append('prompt_column', batchPromptColumn.value);
  if (batchIDColumn.value) formData.append('id_column', batchIDColumn.value);
  batchPromptColumn.disabled = true;
  batchIDColumn.disabled = true;
  batchRunButton.disabled = true;
  setBatchMessage(batchPromptColumn.value ? 'Refreshing the exact prompt preview…' : 'Reading CSV columns…');
  try {
    const result = await fetch('/dashboard/api/prompt-batches/preview', { method: 'POST', body: formData, headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, 'Could not preview this CSV'));
    const payload = await result.json();
    if (version !== batchPreviewVersion) return;
    const headers = Array.isArray(payload.headers) ? payload.headers : [];
    if (!batchPromptColumn.value && headers.length) {
      batchHeaders = headers;
      const previousPrompt = batchPromptColumn.value;
      const promptColumn = guessColumn(headers, ['prompt', 'question', 'input', 'user_prompt', 'message'], headers[0]);
      const idColumn = guessColumn(headers, ['id', 'identifier', 'row_id', 'key']);
      batchPromptColumn.replaceChildren(...headers.map((header) => new Option(header, header)));
      batchPromptColumn.disabled = false;
      batchPromptColumn.value = headers.includes(previousPrompt) ? previousPrompt : promptColumn;
      batchIDColumn.replaceChildren(new Option('Use row number', ''), ...headers.map((header) => new Option(header, header)));
      batchIDColumn.disabled = false;
      if (idColumn) batchIDColumn.value = idColumn;
      await previewBatchFile();
      return;
    }
    batchHeaders = headers.length ? headers : batchHeaders;
    const rows = Array.isArray(payload.rows) ? payload.rows : [];
    showBatchPreview(rows);
    setBatchMessage(`${rows.length} prompts ready for ${batchModelSelect.value || 'a configured model'}.`);
  } catch (error) {
    if (version !== batchPreviewVersion) return;
    batchPreviewRows = [];
    showBatchPreview([]);
    setBatchMessage(error.message || 'Could not preview this CSV.', true);
  } finally {
    if (version === batchPreviewVersion) {
      batchPromptColumn.disabled = !batchHeaders.length;
      batchIDColumn.disabled = !batchHeaders.length;
      updateBatchRunButton();
    }
  }
}

function handleBatchFileChange() {
  batchFile = batchFileInput.files?.[0] || null;
  batchPreviewVersion++;
  batchHeaders = [];
  batchPreviewRows = [];
  batchPromptColumn.replaceChildren(new Option(batchFile ? 'Reading columns…' : 'Choose a CSV first', ''));
  batchPromptColumn.disabled = true;
  batchIDColumn.replaceChildren(new Option('Use row number', ''));
  batchIDColumn.disabled = true;
  batchPreviewCount.textContent = 'No rows';
  batchPreviewBody.replaceChildren();
  const empty = element('td', 'batch-empty', batchFile ? 'Reading CSV columns…' : 'Choose a CSV file to inspect its prompts.');
  empty.colSpan = 3;
  const row = element('tr');
  row.append(empty);
  batchPreviewBody.append(row);
  updateBatchRunButton();
  if (batchFile) previewBatchFile();
  else setBatchMessage('Choose a CSV file to map its columns.');
}

async function runPromptBatch(event) {
  event.preventDefault();
  if (!batchFile || !batchPreviewRows.length || !batchModelSelect.value) return;
  batchRunButton.disabled = true;
  batchRunButton.querySelector('span').textContent = 'Starting…';
  setBatchMessage(`Saving ${batchPreviewRows.length} prompts…`);
  try {
    const result = await fetch('/dashboard/api/prompt-batches', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({
        name: batchNameInput.value.trim(),
        model: batchModelSelect.value,
        headers: batchHeaders,
        prompt_column: batchPromptColumn.value,
        id_column: batchIDColumn.value,
        rows: batchPreviewRows.map((row) => ({
          row_number: row.row_number,
          id: row.id,
          prompt: row.prompt,
          values: row.values,
        })),
      }),
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not start this batch'));
    const payload = await result.json();
    const batch = payload.batch || payload;
    if (!batch.id) throw new Error('The gateway did not return a batch ID.');
    setBatchMessage(`Batch saved. ${batchPreviewRows.length} prompts are running.`);
    batchNameInput.value = '';
    await loadPromptBatches();
    await openPromptBatch(batch.id);
  } catch (error) {
    setBatchMessage(error.message || 'Could not start this batch.', true);
  } finally {
    batchRunButton.querySelector('span').textContent = 'Run batch';
    updateBatchRunButton();
  }
}

function batchIsInProgress(batch) {
  const status = String(batch?.status || '').toLowerCase();
  if (['pending', 'running', 'queued'].includes(status)) return true;
  return (batch?.rows || []).some((row) => ['pending', 'running', 'queued'].includes(String(row.status || '').toLowerCase()));
}

function formatBatchDate(value) {
  if (!value) return 'Just now';
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? date.toLocaleString() : String(value);
}

function batchProgress(batch) {
  const rows = Array.isArray(batch.rows) ? batch.rows : [];
  const complete = rows.filter((row) => ['succeeded', 'failed'].includes(String(row.status || '').toLowerCase())).length;
  return `${complete}/${rows.length} complete`;
}

function renderPromptBatchList(batches) {
  batchList.replaceChildren();
  if (!batches.length) {
    batchList.append(element('p', 'batch-empty-note', 'No saved batches yet. Upload a CSV to run your first one.'));
    return;
  }
  for (const batch of batches) {
    const item = element('article', `batch-list-item${batch.id === activeBatchID ? ' active' : ''}`);
    item.dataset.batchId = batch.id;
    const open = element('button', 'batch-list-open', batch.name || `Batch ${batch.id}`);
    open.type = 'button';
    open.addEventListener('click', () => openPromptBatch(batch.id));
    const meta = element('span', 'batch-list-meta', `${batch.model || 'Model'} · ${batch.status || 'saved'} · ${formatBatchDate(batch.created_at)}`);
    item.append(open, meta);
    batchList.append(item);
  }
}

async function loadPromptBatches() {
  try {
    const result = await fetch('/dashboard/api/prompt-batches', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, 'Could not load batch history'));
    const payload = await result.json();
    renderPromptBatchList(Array.isArray(payload.batches) ? payload.batches : []);
  } catch (error) {
    batchList.replaceChildren(element('p', 'batch-empty-note error', error.message || 'Could not load saved batches.'));
  }
}

function batchRowCanRerun(row) {
  return String(row.status || '').toLowerCase() === 'failed';
}

function updateBatchRerunButton() {
  batchRerunButton.disabled = selectedBatchRows.size === 0;
  batchRerunButton.textContent = selectedBatchRows.size
    ? `Rerun ${selectedBatchRows.size} selected unsuccessful`
    : 'Rerun selected unsuccessful';
}

function renderPromptBatch(batch) {
  const rows = Array.isArray(batch.rows) ? batch.rows : [];
  batchResults.hidden = false;
  batchResultsTitle.textContent = batch.name || `Batch ${batch.id}`;
  batchResultsMeta.textContent = `${batch.model || 'Configured model'} · ${batch.status || 'saved'} · ${formatBatchDate(batch.created_at)} · ${batchProgress(batch)}`;
  batchExportCSV.href = `/dashboard/api/prompt-batches/${encodeURIComponent(batch.id)}/export.csv`;
  batchExportJSONL.href = `/dashboard/api/prompt-batches/${encodeURIComponent(batch.id)}/export.jsonl`;
  batchResultsBody.replaceChildren();
  if (!rows.length) {
    const empty = element('td', 'batch-empty', 'This saved batch has no rows.');
    empty.colSpan = 7;
    const tr = element('tr');
    tr.append(empty);
    batchResultsBody.append(tr);
    updateBatchRerunButton();
    return;
  }
  for (const row of rows) {
    const tr = element('tr');
    const selectCell = element('td', 'batch-select-cell');
    if (batchRowCanRerun(row)) {
      const checkbox = element('input', 'batch-row-select');
      checkbox.type = 'checkbox';
      checkbox.checked = selectedBatchRows.has(row.row_number);
      checkbox.setAttribute('aria-label', `Select unsuccessful row ${row.id || row.row_number} to rerun`);
      checkbox.addEventListener('change', () => {
        if (checkbox.checked) selectedBatchRows.add(row.row_number);
        else selectedBatchRows.delete(row.row_number);
        updateBatchRerunButton();
      });
      selectCell.append(checkbox);
    }
    const status = String(row.status || 'pending').toLowerCase();
    const statusCell = element('td');
    statusCell.append(element('span', `batch-status ${status}`, status));
    const usage = row.usage || {};
    let tokenText = usage.total_tokens === undefined || usage.total_tokens === null ? '—' : `${usage.total_tokens} total`;
    if (usage.prompt_tokens !== undefined && usage.prompt_tokens !== null) tokenText += ` · ${usage.prompt_tokens} in`;
    if (usage.completion_tokens !== undefined && usage.completion_tokens !== null) tokenText += ` · ${usage.completion_tokens} out`;
    const cost = row.estimated_cost_usd === null || row.estimated_cost_usd === undefined
      ? '—'
      : `$${Number(row.estimated_cost_usd).toFixed(6)}`;
    tr.append(
      selectCell,
      element('td', 'batch-identifier', String(row.id ?? row.row_number ?? '')),
      statusCell,
      element('td', 'batch-metric', row.elapsed_ms === undefined || row.elapsed_ms === null ? '—' : `${row.elapsed_ms} ms`),
      element('td', 'batch-metric', tokenText),
      element('td', 'batch-metric', cost),
    );
    const contentCell = element('td', 'batch-answer-cell');
    contentCell.append(element('div', 'batch-prompt-label', 'Prompt'), element('p', 'batch-prompt-text', String(row.prompt || '')));
    if (row.response) contentCell.append(element('div', 'batch-response-label', 'Answer'), element('p', 'batch-response-text', String(row.response)));
    if (row.error) contentCell.append(element('p', 'batch-error', String(row.error)));
    tr.append(contentCell);
    batchResultsBody.append(tr);
  }
  updateBatchRerunButton();
}

let promptBatchRequest = 0;
async function openPromptBatch(id, polling = false) {
  if (!polling) {
    activeBatchID = id;
    selectedBatchRows = new Set();
    batchResults.hidden = false;
    batchResultsTitle.textContent = 'Loading batch…';
    batchResultsMeta.textContent = '';
    setBatchResultsMessage('Loading saved responses…');
    if (batchPollTimer) {
      window.clearInterval(batchPollTimer);
      batchPollTimer = null;
    }
    window.setTimeout(() => batchResults.scrollIntoView({ block: 'nearest', behavior: 'smooth' }), 0);
  }
  const request = ++promptBatchRequest;
  try {
    const result = await fetch(`/dashboard/api/prompt-batches/${encodeURIComponent(id)}`, { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, 'Could not load batch results'));
    const payload = await result.json();
    const batch = payload.batch || payload;
    if (request !== promptBatchRequest || id !== activeBatchID) return;
    renderPromptBatch(batch);
    setBatchResultsMessage(batchIsInProgress(batch) ? 'Running prompts through the configured model… Results refresh automatically.' : 'Saved responses are ready. Select failed rows to rerun them.');
    renderPromptBatchListState();
    if (batchIsInProgress(batch) && !batchPollTimer) {
      batchPollTimer = window.setInterval(() => openPromptBatch(id, true), 1500);
    }
    if (!batchIsInProgress(batch) && batchPollTimer) {
      window.clearInterval(batchPollTimer);
      batchPollTimer = null;
    }
    if (!batchIsInProgress(batch)) await loadPromptBatches();
  } catch (error) {
    if (request !== promptBatchRequest) return;
    setBatchResultsMessage(error.message || 'Could not load batch results.', true);
  }
}

function renderPromptBatchListState() {
  for (const item of batchList.querySelectorAll('.batch-list-item')) item.classList.toggle('active', item.dataset.batchId === activeBatchID);
}

async function rerunSelectedBatchRows() {
  if (!activeBatchID || !selectedBatchRows.size) return;
  const rowNumbers = [...selectedBatchRows];
  batchRerunButton.disabled = true;
  setBatchResultsMessage(`Rerunning ${rowNumbers.length} selected rows…`);
  try {
    const result = await fetch(`/dashboard/api/prompt-batches/${encodeURIComponent(activeBatchID)}/rerun`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ row_numbers: rowNumbers }),
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not rerun selected rows'));
    selectedBatchRows = new Set();
    setBatchResultsMessage(`Rerunning ${rowNumbers.length} selected rows…`);
    await loadPromptBatches();
    await openPromptBatch(activeBatchID);
  } catch (error) {
    setBatchResultsMessage(error.message || 'Could not rerun selected rows.', true);
    updateBatchRerunButton();
  }
}

function resetPresetForm() {
  editingPreset = null;
  presetForm.reset();
  presetFormTitle.textContent = 'Create a preset';
  presetSaveButton.querySelector('span').textContent = 'Create preset';
  presetCancelButton.hidden = true;
  renderPresetModelChoices();
}

function editPreset(preset) {
  editingPreset = preset.name;
  presetNameInput.value = preset.name;
  renderPresetModelChoices(preset.provider, preset.model);
  presetTemperatureInput.value = preset.temperature;
  presetMaxTokensInput.value = preset.max_tokens;
  presetFormTitle.textContent = `Edit ${preset.name}`;
  presetSaveButton.querySelector('span').textContent = 'Save changes';
  presetCancelButton.hidden = false;
  presetNameInput.focus();
  setPresetMessage(`Editing “${preset.name}”.`);
}

async function savePreset(event) {
  event.preventDefault();
  if (!presetForm.reportValidity()) return;
  const preset = {
    name: presetNameInput.value.trim(),
    provider: presetProviderSelect.value,
    model: presetModelSelect.value,
    temperature: Number(presetTemperatureInput.value),
    max_tokens: Number(presetMaxTokensInput.value),
  };
  const editing = editingPreset !== null;
  const path = editing
    ? `/dashboard/api/model-presets/${encodeURIComponent(editingPreset)}`
    : '/dashboard/api/model-presets';
  presetSaveButton.disabled = true;
  try {
    const result = await fetch(path, {
      method: editing ? 'PUT' : 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(preset),
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not save model preset'));
    resetPresetForm();
    await loadPresets();
    setPresetMessage(`Preset “${preset.name}” ${editing ? 'updated' : 'created'}.`);
  } catch (error) {
    setPresetMessage(error.message || 'Could not save model preset.', true);
  } finally {
    presetSaveButton.disabled = presetModelSelect.disabled;
  }
}

async function duplicatePreset(preset) {
  const name = window.prompt(`Name the copy of “${preset.name}”:`, `${preset.name}-copy`);
  if (!name || !name.trim()) return;
  try {
    const result = await fetch(`/dashboard/api/model-presets/${encodeURIComponent(preset.name)}/duplicate`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: name.trim() }),
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not duplicate model preset'));
    await loadPresets();
    setPresetMessage(`Preset “${preset.name}” duplicated as “${name.trim()}”.`);
  } catch (error) {
    setPresetMessage(error.message || 'Could not duplicate model preset.', true);
  }
}

async function deletePreset(preset) {
  if (!window.confirm(`Delete model preset “${preset.name}”?`)) return;
  try {
    const result = await fetch(`/dashboard/api/model-presets/${encodeURIComponent(preset.name)}`, {
      method: 'DELETE',
      headers: { Accept: 'application/json' },
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not delete model preset'));
    if (editingPreset === preset.name) resetPresetForm();
    await loadPresets();
    setPresetMessage(`Preset “${preset.name}” deleted.`);
  } catch (error) {
    setPresetMessage(error.message || 'Could not delete model preset.', true);
  }
}

async function loadModels() {
  modelSelect.disabled = true;
  try {
    const [result, presetModelsResult] = await Promise.all([
      fetch('/v1/models', { headers: { Accept: 'application/json' } }),
      fetch('/dashboard/api/model-presets/models', { headers: { Accept: 'application/json' } }),
    ]);
    if (!result.ok) throw new Error(`Model list returned ${result.status}`);
    if (!presetModelsResult.ok) throw new Error(`Configured provider models returned ${presetModelsResult.status}`);
    const payload = await result.json();
    const presetModels = await presetModelsResult.json();
    configuredModels = Array.isArray(presetModels.models) ? presetModels.models : [];
    renderModels(Array.isArray(payload.data) ? payload.data : []);
    renderPresetModelChoices();
    setConnection('connected', 'Gateway connected');
  } catch (error) {
    configuredModels = [];
    chatModels = [];
    renderPresetModelChoices();
    renderChatModelOptions();
    renderConversationModelOptions();
    renderTemplateModelChoices();
    renderAudioSpeechModels();
    newChatButton.disabled = true;
    updateCopyRequestButton();
    renderAudioTranscriptionModels();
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
  const ratedRequests = items.filter((request) => typeof request.estimated_cost_usd === 'number' && Number.isFinite(request.estimated_cost_usd));
  const totalCost = ratedRequests.reduce((total, request) => {
    const cost = request.estimated_cost_usd;
    return total + cost;
  }, 0);
  const fallbacks = items.filter((request) => request.fallback === true || request.fallback_event === true).length;
  const unknownCosts = items.length - ratedRequests.length;
  const costLabel = ratedRequests.length
    ? `${formatCost(totalCost)} estimated${unknownCosts ? ` · ${unknownCosts} unknown` : ''}`
    : (items.length ? '用量未知' : formatCost(0));
  requestCount.textContent = `${items.length} ${items.length === 1 ? 'request' : 'requests'} · ${costLabel} · ${fallbacks} ${fallbacks === 1 ? 'fallback' : 'fallbacks'}`;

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
    const hasCompleteUsage = request.usage && Number.isFinite(Number(request.usage.prompt_tokens)) && Number.isFinite(Number(request.usage.completion_tokens));
    row.append(element('td', 'request-cost', hasCompleteUsage ? formatCost(request.estimated_cost_usd) : '用量未知'));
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

function localDateValue(date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function usageQuery(from, to) {
  const query = new URLSearchParams();
  if (from) query.set('from', from);
  if (to) query.set('to', to);
  return query.toString();
}

async function getUsageCosts(from, to) {
  const result = await fetch(`/dashboard/api/usage-costs?${usageQuery(from, to)}`, {
    headers: { Accept: 'application/json' },
  });
  if (!result.ok) throw new Error(await responseError(result, '读取用量账单失败'));
  return result.json();
}

function usageNumber(value) {
  if (value === null || value === undefined || value === '') return null;
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function formatUSD(value) {
  const amount = usageNumber(value);
  return amount === null ? '—' : `USD ${amount.toFixed(6)}`;
}

function usageTotals(rows) {
  const totals = { requests: 0, unknown: 0, unpriced: 0, input: 0, output: 0, cached: 0, cost: 0, hasCost: false };
  for (const row of rows) {
    totals.requests += Number(row.requests) || 0;
    totals.unknown += Number(row.unknown_usage_requests) || 0;
    totals.unpriced += Number(row.unpriced_requests) || 0;
    for (const [key, target] of [['input_tokens', 'input'], ['output_tokens', 'output'], ['cached_input_tokens', 'cached']]) {
      const number = usageNumber(row[key]);
      if (number !== null) totals[target] += number;
    }
    const cost = usageNumber(row.estimated_cost_usd);
    if (cost !== null) {
      totals.cost += cost;
      totals.hasCost = true;
    }
  }
  return totals;
}

function usageSummaryLabel(rows) {
  if (!rows.length) return { cost: '无记录', detail: '0 笔请求' };
  const totals = usageTotals(rows);
  const cost = totals.hasCost ? formatUSD(totals.cost) : (totals.unknown ? '用量未知' : '价格未设置');
  const notes = [];
  if (totals.unknown) notes.push(`${totals.unknown} 笔用量未知`);
  if (totals.unpriced) notes.push(`${totals.unpriced} 笔价格未设置`);
  return { cost, detail: `${totals.requests} 笔请求${notes.length ? ` · ${notes.join(' · ')}` : ''}` };
}

function renderUsageSummary(selectedRows, monthRows, today) {
  const todayRows = monthRows.filter((row) => row.date === today);
  const monthPrefix = today.slice(0, 7);
  const currentMonthRows = monthRows.filter((row) => typeof row.date === 'string' && row.date.startsWith(monthPrefix));
  const selected = usageSummaryLabel(selectedRows);
  const day = usageSummaryLabel(todayRows);
  const month = usageSummaryLabel(currentMonthRows);
  document.querySelector('#usage-today-cost').textContent = day.cost;
  document.querySelector('#usage-today-detail').textContent = day.detail;
  document.querySelector('#usage-month-cost').textContent = month.cost;
  document.querySelector('#usage-month-detail').textContent = month.detail;
  document.querySelector('#usage-range-cost').textContent = selected.cost;
  document.querySelector('#usage-range-detail').textContent = selected.detail;
}

function renderUsageRows(rows) {
  usageSummaryBody.replaceChildren();
  if (!rows.length) {
    const empty = element('td', 'table-empty', '所选日期没有用量记录。');
    empty.colSpan = 8;
    const tr = element('tr');
    tr.append(empty);
    usageSummaryBody.append(tr);
    return;
  }

  const sorted = [...rows].sort((a, b) => String(b.date || '').localeCompare(String(a.date || '')) || String(a.model || '').localeCompare(String(b.model || '')) || String(a.provider || '').localeCompare(String(b.provider || '')));
  for (const item of sorted) {
    const row = element('tr');
    row.append(element('td', 'usage-date', item.date || '—'));
    const modelCell = element('td');
    modelCell.append(element('div', 'usage-model', item.model || '未知模型'));
    if (item.provider) modelCell.append(element('div', 'usage-provider', item.provider));
    row.append(modelCell);
    const unknown = Number(item.unknown_usage_requests) || 0;
    for (const key of ['input_tokens', 'output_tokens', 'cached_input_tokens']) {
      const count = usageNumber(item[key]);
      row.append(element('td', 'usage-token-count', count === null ? (unknown ? '用量未知' : '—') : count.toLocaleString()));
    }
    row.append(element('td', 'usage-token-count', String(Number(item.requests) || 0)));
    row.append(element('td', unknown ? 'usage-unknown' : 'usage-token-count', unknown ? `${unknown} 笔用量未知` : '0'));
    const cost = usageNumber(item.estimated_cost_usd);
    const unpriced = Number(item.unpriced_requests) || 0;
    const costCell = element('td', 'usage-cost-value');
    costCell.append(element('div', '', cost !== null ? formatUSD(cost) : (unknown ? '用量未知' : (unpriced ? '价格未设置' : '—'))));
    if (unpriced && cost !== null) costCell.append(element('div', 'usage-provider', `${unpriced} 笔价格未设置`));
    row.append(costCell);
    usageSummaryBody.append(row);
  }
}

function usagePriceValue(value) {
  const number = usageNumber(value);
  return number === null ? '' : String(number);
}

function makePriceInput(label, value) {
  const input = element('input', 'usage-price-input');
  input.type = 'number';
  input.min = '0';
  input.step = 'any';
  input.inputMode = 'decimal';
  input.setAttribute('aria-label', label);
  input.placeholder = '未设置';
  input.value = usagePriceValue(value);
  return input;
}

function usagePriceKey(model, provider = '') {
  return `${provider}\u0000${model}`;
}

function renderUsagePrices(models, prices) {
  usagePricesBody.replaceChildren();
  const priceByModel = new Map(prices.map((price) => [usagePriceKey(price.model, price.provider || ''), price]));
  const entries = new Map();
  for (const model of models) {
    if (model?.alias) entries.set(usagePriceKey(model.alias, model.provider || ''), { model: model.alias, provider: model.provider || '', upstream: model.upstream_model || '' });
  }
  for (const price of prices) {
    const key = usagePriceKey(price?.model, price?.provider || '');
    if (price?.model && !entries.has(key)) entries.set(key, { model: price.model, provider: price.provider || '', upstream: '' });
  }
  const sorted = [...entries.values()].sort((a, b) => a.model.localeCompare(b.model) || a.provider.localeCompare(b.provider));
  if (!sorted.length) {
    const empty = element('td', 'table-empty', '没有可配置单价的模型。');
    empty.colSpan = 5;
    const row = element('tr');
    row.append(empty);
    usagePricesBody.append(row);
    return;
  }

  for (const model of sorted) {
    const price = priceByModel.get(usagePriceKey(model.model, model.provider)) || {};
    const row = element('tr', 'usage-price-row');
    const name = element('td');
    name.append(element('div', 'usage-model', model.model));
    if (model.provider) name.append(element('div', 'usage-provider', model.provider));
    row.append(name);
    for (const [label, value] of [
      ['输入单价（USD / 1K）', price.input_usd_per_1k],
      ['输出单价（USD / 1K）', price.output_usd_per_1k],
      ['缓存输入单价（USD / 1K）', price.cached_input_usd_per_1k],
    ]) {
      const cell = element('td');
      cell.append(makePriceInput(`${model.model} ${label}`, value));
      row.append(cell);
    }
    const action = element('td');
    const save = element('button', 'text-button usage-price-save', '保存');
    save.type = 'button';
    save.addEventListener('click', () => saveUsagePrice(model, row, save));
    action.append(save);
    row.append(action);
    usagePricesBody.append(row);
  }
}

async function saveUsagePrice(model, row, button) {
  const [input, output, cached] = [...row.querySelectorAll('.usage-price-input')].map((field) => {
    if (!field.value.trim()) return null;
    const number = Number(field.value);
    return Number.isFinite(number) && number >= 0 ? number : NaN;
  });
  if ([input, output, cached].some((value) => Number.isNaN(value))) {
    usageMessage.classList.add('error');
    usageMessage.textContent = '单价必须是大于或等于零的数字，或留空。';
    return;
  }
  button.disabled = true;
  usageMessage.classList.remove('error');
  usageMessage.textContent = `正在保存 ${model.model} 的单价…`;
  try {
    const result = await fetch('/dashboard/api/usage-costs/prices', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ model: model.model, provider: model.provider, input_usd_per_1k: input, output_usd_per_1k: output, cached_input_usd_per_1k: cached }),
    });
    if (!result.ok) throw new Error(await responseError(result, '保存模型单价失败'));
    usageMessage.textContent = `已保存 ${model.model} 的单价，所选日期账单已按当前价格重新估算。`;
    await loadUsageCosts();
  } catch (error) {
    usageMessage.classList.add('error');
    usageMessage.textContent = error.message || '保存模型单价失败。';
  } finally {
    button.disabled = false;
  }
}

async function loadUsageCosts() {
  const from = usageFrom.value;
  const to = usageTo.value;
  if (from && to && from > to) {
    usageMessage.classList.add('error');
    usageMessage.textContent = '开始日期不能晚于结束日期。';
    return;
  }
  usageMessage.classList.remove('error');
  usageMessage.textContent = '正在读取用量账单…';
  try {
    const today = new Date().toISOString().slice(0, 10);
    const monthFrom = `${today.slice(0, 7)}-01`;
    const [selected, month, routeResult] = await Promise.all([
      getUsageCosts(from, to),
      from === monthFrom && to === today ? getUsageCosts(from, to) : getUsageCosts(monthFrom, today),
      fetch('/dashboard/api/route-preview', { headers: { Accept: 'application/json' } }),
    ]);
    const routePayload = routeResult.ok ? await routeResult.json() : { models: [] };
    const selectedRows = Array.isArray(selected.days) ? selected.days : [];
    const monthRows = Array.isArray(month.days) ? month.days : [];
    renderUsageSummary(selectedRows, monthRows, today);
    renderUsageRows(selectedRows);
    renderUsagePrices(Array.isArray(routePayload.models) ? routePayload.models : [], Array.isArray(selected.prices) ? selected.prices : []);
    document.querySelector('#usage-pricing-basis').textContent = selected.pricing_basis || '费用按当前填写的单价回算；缓存单价留空时按输入单价计。';
    usageMessage.textContent = selectedRows.length ? `已读取 ${selectedRows.length} 条按日、按模型汇总记录。` : '所选日期暂无用量记录。';
  } catch (error) {
    usageMessage.classList.add('error');
    usageMessage.textContent = error.message || '读取用量账单失败。';
    usageSummaryBody.replaceChildren();
    const empty = element('td', 'table-empty', '账单暂时无法读取，请刷新重试。');
    empty.colSpan = 8;
    const row = element('tr');
    row.append(empty);
    usageSummaryBody.append(row);
    console.error('Could not load usage costs:', error);
  }
}

function exportUsageCSV() {
  if (usageFrom.value && usageTo.value && usageFrom.value > usageTo.value) {
    usageMessage.classList.add('error');
    usageMessage.textContent = '开始日期不能晚于结束日期。';
    return;
  }
  const query = usageQuery(usageFrom.value, usageTo.value);
  window.location.href = `/dashboard/api/usage-costs/export.csv${query ? `?${query}` : ''}`;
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

function appendSubmittedImage(image) {
  if (!image) return;
  const submittedImage = element('img', 'submitted-image');
  submittedImage.src = image.dataURL;
  submittedImage.alt = `Submitted image: ${image.name}`;
  response.append(submittedImage);
}

function parseSSEEvent(rawEvent) {
  const data = rawEvent.split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).trimStart())
    .join('\n');
  if (!data || data === '[DONE]') return null;
  return JSON.parse(data);
}

function renderStreamEvent(rawEvent) {
  try {
    const chunk = parseSSEEvent(rawEvent);
    if (!chunk) return;
    const delta = chunk.choices?.[0]?.delta?.content;
    if (typeof delta === 'string') appendResponse(delta);
    if (chunk.usage) responseMeta.textContent = formatUsage(chunk.usage);
  } catch (error) {
    console.error('Could not parse a streamed response chunk:', error);
  }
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
      renderStreamEvent(rawEvent);
    }
    if (done) break;
  }
  if (buffer.trim()) renderStreamEvent(buffer);
}

async function sendMessage(event) {
  event.preventDefault();
  const request = currentChatRequest();
  if (!request) return;
  const submittedImage = attachedImage;

  const startedAt = performance.now();
  sendButton.disabled = true;
  setChatStatus('Waiting for model…');
  response.replaceChildren();
  appendSubmittedImage(submittedImage);
  response.append(element('span', 'response-placeholder', 'Waiting for response…'));
  responseModel.textContent = `Model ${request.model}`;
  responseMeta.textContent = '';
  responseTime.textContent = '';
  responseErrorPanel.textContent = '';
  responseErrorPanel.hidden = true;
  const stream = request.stream;

  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: stream ? 'text/event-stream' : 'application/json' },
      body: JSON.stringify(request),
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
      if (payload.usage) responseMeta.textContent = formatUsage(payload.usage);
    }
    responseTime.textContent = `Elapsed ${formatElapsed(performance.now() - startedAt)}`;
    if (response.querySelector('.response-placeholder')) response.replaceChildren(element('span', 'response-placeholder', 'The model returned no text.'));
    setChatStatus('Response complete');
    await loadRequests();
  } catch (error) {
    responseTime.textContent = `Elapsed ${formatElapsed(performance.now() - startedAt)}`;
    response.replaceChildren();
    appendSubmittedImage(submittedImage);
    response.append(element('span', 'response-placeholder', 'The request failed. See the error above.'));
    responseErrorPanel.textContent = error.message || 'The request could not be completed.';
    responseErrorPanel.hidden = false;
    setChatStatus('Request failed', true);
    console.error('Chat request failed:', error);
    await loadRequests();
  } finally {
    sendButton.disabled = false;
  }
}

function promptTemplateRequest(path, method = 'GET', body) {
  const headers = { Accept: 'application/json' };
  const options = { method, headers };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  return fetch(path, options);
}

function setTemplateMessage(message, isError = false) {
  templateMessage.textContent = message;
  templateMessage.classList.toggle('error', isError);
}

function setTemplateEditorMessage(message, isError = false) {
  templateEditorMessage.textContent = message;
  templateEditorMessage.classList.toggle('error', isError);
}

function renderTemplateModelChoices(selected = templateModel.value) {
  templateModel.replaceChildren();
  if (!chatModels.length) {
    templateModel.add(new Option('No configured models', ''));
    templateModel.disabled = true;
    return;
  }
  for (const model of chatModels) templateModel.add(new Option(model.id, model.id));
  if (chatModels.some((model) => model.id === selected)) templateModel.value = selected;
  else templateModel.selectedIndex = 0;
  templateModel.disabled = false;
}

function clearTemplatePreview() {
  renderedTemplatePrompt = null;
  templatePreview.hidden = true;
  templatePreviewText.textContent = '';
  templateRenderStatus.textContent = '';
  templateRenderStatus.classList.remove('error');
  templateOpenChatButton.disabled = true;
}

function renderTemplateFields(names) {
  templateFields.replaceChildren();
  if (!names.length) {
    templateFields.append(element('p', 'template-no-fields', 'This template has no fill-in fields.'));
    return;
  }
  for (const name of names) {
    const field = element('div', 'template-field');
    const inputID = `template-value-${name}`;
    const label = element('label', 'field-label', name.replaceAll('_', ' '));
    label.htmlFor = inputID;
    const input = element('textarea');
    input.id = inputID;
    input.rows = 3;
    input.dataset.templateField = name;
    input.placeholder = `Enter ${name.replaceAll('_', ' ')}`;
    input.addEventListener('input', clearTemplatePreview);
    field.append(label, input);
    templateFields.append(field);
  }
}

function renderPromptTemplateLibrary() {
  templateCount.textContent = String(promptTemplates.length);
  templateList.replaceChildren();
  if (!promptTemplates.length) {
    templateListStatus.textContent = 'No saved templates yet. Create one or import a JSON file.';
    return;
  }
  templateListStatus.textContent = '';
  for (const template of promptTemplates) {
    const item = element('div', `template-list-item${template.id === selectedPromptTemplateID ? ' active' : ''}`);
    const open = element('button', 'template-list-open', template.name || 'Untitled template');
    open.type = 'button';
    open.addEventListener('click', () => selectPromptTemplate(template.id));
    item.append(open);
    if (template.description) item.append(element('p', 'template-list-description', template.description));
    templateList.append(item);
  }
}

function renderSelectedPromptTemplate() {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  const hasTemplate = Boolean(template);
  templateEmpty.hidden = hasTemplate;
  templateBuilder.hidden = !hasTemplate;
  templateEditor.hidden = true;
  if (!template) return;

  templateSelectedName.textContent = template.name || 'Untitled template';
  templateSelectedDescription.textContent = template.description || '';
  renderTemplateFields(template.fields || []);
  clearTemplatePreview();
}

function selectPromptTemplate(id) {
  selectedPromptTemplateID = id;
  editingPromptTemplateID = '';
  setTemplateMessage('');
  renderPromptTemplateLibrary();
  renderSelectedPromptTemplate();
}

function startPromptTemplateEditor(template = null) {
  editingPromptTemplateID = template?.id || '';
  templateEmpty.hidden = true;
  templateBuilder.hidden = true;
  templateEditor.hidden = false;
  templateEditorTitle.textContent = template ? 'Edit template' : 'New template';
  templateNameInput.value = template?.name || '';
  templateDescriptionInput.value = template?.description || '';
  templatePromptInput.value = template?.prompt || '';
  setTemplateEditorMessage('');
  templateNameInput.focus();
}

function cancelPromptTemplateEditor() {
  editingPromptTemplateID = '';
  setTemplateEditorMessage('');
  renderSelectedPromptTemplate();
}

async function loadPromptTemplates(selectedID = selectedPromptTemplateID) {
  try {
    const result = await promptTemplateRequest('/dashboard/api/prompt-templates');
    if (!result.ok) throw new Error(await responseError(result, 'Could not load templates'));
    const payload = await result.json();
    promptTemplates = Array.isArray(payload.templates) ? payload.templates : [];
    selectedPromptTemplateID = promptTemplates.some((item) => item.id === selectedID)
      ? selectedID
      : (promptTemplates[0]?.id || '');
    renderPromptTemplateLibrary();
    renderSelectedPromptTemplate();
  } catch (error) {
    promptTemplates = [];
    selectedPromptTemplateID = '';
    renderPromptTemplateLibrary();
    renderSelectedPromptTemplate();
    templateListStatus.textContent = error.message || 'Could not load templates';
  }
}

async function savePromptTemplate(event) {
  event.preventDefault();
  const body = {
    name: templateNameInput.value.trim(),
    description: templateDescriptionInput.value.trim(),
    prompt: templatePromptInput.value,
  };
  const path = editingPromptTemplateID
    ? `/dashboard/api/prompt-templates/${encodeURIComponent(editingPromptTemplateID)}`
    : '/dashboard/api/prompt-templates';
  try {
    const result = await promptTemplateRequest(path, editingPromptTemplateID ? 'PUT' : 'POST', body);
    if (!result.ok) throw new Error(await responseError(result, 'Could not save template'));
    const saved = await result.json();
    editingPromptTemplateID = '';
    await loadPromptTemplates(saved.id || selectedPromptTemplateID);
    setTemplateMessage(`Saved “${saved.name || body.name}”.`);
  } catch (error) {
    setTemplateEditorMessage(error.message || 'Could not save template', true);
  }
}

async function duplicatePromptTemplate() {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  if (!template) return;
  try {
    const result = await promptTemplateRequest(
      `/dashboard/api/prompt-templates/${encodeURIComponent(template.id)}/duplicate`,
      'POST',
      {},
    );
    if (!result.ok) throw new Error(await responseError(result, 'Could not duplicate template'));
    const duplicate = await result.json();
    await loadPromptTemplates(duplicate.id);
    setTemplateMessage(`Duplicated “${template.name}”.`);
  } catch (error) {
    setTemplateMessage(error.message || 'Could not duplicate template', true);
  }
}

async function deletePromptTemplate() {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  if (!template || !window.confirm(`Delete template “${template.name}”?`)) return;
  try {
    const result = await promptTemplateRequest(`/dashboard/api/prompt-templates/${encodeURIComponent(template.id)}`, 'DELETE');
    if (!result.ok) throw new Error(await responseError(result, 'Could not delete template'));
    selectedPromptTemplateID = '';
    await loadPromptTemplates();
    setTemplateMessage(`Deleted “${template.name}”.`);
  } catch (error) {
    setTemplateMessage(error.message || 'Could not delete template', true);
  }
}

async function renderPromptTemplate() {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  if (!template) return;
  const values = Object.fromEntries(
    [...templateFields.querySelectorAll('[data-template-field]')]
      .map((input) => [input.dataset.templateField, input.value]),
  );
  templateRenderButton.disabled = true;
  templateRenderStatus.classList.remove('error');
  templateRenderStatus.textContent = 'Rendering…';
  try {
    const result = await promptTemplateRequest('/dashboard/api/prompt-templates/render', 'POST', {
      prompt: template.prompt,
      values,
    });
    if (!result.ok) throw new Error(await responseError(result, 'Could not render prompt'));
    const payload = await result.json();
    renderedTemplatePrompt = typeof payload.rendered_prompt === 'string' ? payload.rendered_prompt : '';
    templatePreviewText.textContent = renderedTemplatePrompt;
    templatePreviewCount.textContent = `${renderedTemplatePrompt.length.toLocaleString()} characters`;
    templatePreview.hidden = false;
    templateRenderStatus.textContent = 'Preview matches the prompt that will be opened in chat.';
    templateOpenChatButton.disabled = !templateModel.value;
  } catch (error) {
    renderedTemplatePrompt = null;
    templatePreview.hidden = false;
    templatePreviewText.textContent = '';
    templateRenderStatus.textContent = error.message || 'Could not render prompt';
    templateRenderStatus.classList.add('error');
    templateOpenChatButton.disabled = true;
  } finally {
    templateRenderButton.disabled = false;
  }
}

function openRenderedTemplateInChat() {
  if (renderedTemplatePrompt === null || !templateModel.value) return;
  renderConversationModelOptions(templateModel.value);
  conversationModel.value = templateModel.value;
  conversationPrompt.value = renderedTemplatePrompt;
  preserveConversationPrompt = true;
  setConversationStatus('Template prompt is ready to send');
  document.querySelector('#chat-workspace').scrollIntoView({ behavior: 'smooth', block: 'start' });
  conversationPrompt.focus({ preventScroll: true });
}

async function importPromptTemplates() {
  const file = templateImportFile.files?.[0];
  if (!file) return;
  try {
    const imported = JSON.parse(await file.text());
    const result = await promptTemplateRequest('/dashboard/api/prompt-templates/import', 'POST', imported);
    if (!result.ok) throw new Error(await responseError(result, 'Could not import templates'));
    const payload = await result.json();
    await loadPromptTemplates(payload.templates?.[0]?.id || selectedPromptTemplateID);
    setTemplateMessage(`Imported ${payload.imported ?? payload.templates?.length ?? 'templates'}.`);
  } catch (error) {
    setTemplateMessage(error.message || 'Could not import templates', true);
  } finally {
    templateImportFile.value = '';
  }
}

function exportPromptTemplates() {
  const link = element('a');
  link.href = '/dashboard/api/prompt-templates/export';
  link.download = 'prompt-templates.json';
  link.click();
}

function renderConversationModelOptions(selectedModel = conversationModel.value) {
  conversationModel.replaceChildren();
  if (!chatModels.length) {
    conversationModel.add(new Option('No configured models', ''));
    conversationModel.disabled = true;
    return;
  }
  for (const model of chatModels) conversationModel.add(new Option(model.id, model.id));
  if (chatModels.some((model) => model.id === selectedModel)) conversationModel.value = selectedModel;
  else conversationModel.selectedIndex = 0;
  conversationModel.disabled = conversationBusy;
}

function setConversationStatus(message, isError = false) {
  conversationStatus.textContent = message;
  conversationStatus.classList.toggle('error', isError);
}

function conversationPayload() {
  return {
    title: conversationTitle.value.trim() || 'New conversation',
    system_instruction: systemInstruction.value,
    model: conversationModel.value,
    messages: activeConversation?.messages || [],
  };
}

function conversationRequest(path, method = 'GET', body) {
  const headers = { Accept: 'application/json' };
  const options = { method, headers };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  return fetch(path, options);
}

function renderConversationMessages() {
  conversationMessages.replaceChildren();
  const messages = activeConversation?.messages || [];
  updateConversationExportButtons();
  if (!messages.length) {
    conversationMessages.append(element('p', 'conversation-empty', 'Start a conversation with a configured model.'));
    return;
  }

  for (const message of messages) {
    const item = element('article', `conversation-message ${message.role === 'assistant' ? 'assistant' : 'user'}`);
    const heading = element('div', 'conversation-message-heading');
    heading.append(element('span', '', message.role === 'assistant' ? 'Assistant' : 'You'));
    if (message.model) heading.append(element('span', 'conversation-message-model', message.model));
    item.append(heading, element('p', 'conversation-message-text', message.content || ''));
    conversationMessages.append(item);
  }
  conversationMessages.scrollTop = conversationMessages.scrollHeight;
}

function renderSavedConversations() {
  conversationList.replaceChildren();
  if (!savedConversations.length) {
    conversationListStatus.textContent = 'No saved conversations yet';
    return;
  }
  conversationListStatus.textContent = '';
  for (const conversation of savedConversations) {
    const item = element('div', `conversation-item${conversation.id === activeConversation?.id ? ' active' : ''}`);
    const open = element('button', 'conversation-open', conversation.title || 'New conversation');
    open.type = 'button';
    open.title = conversation.title || 'New conversation';
    open.addEventListener('click', () => openConversation(conversation.id));
    const updated = conversation.updated_at ? new Date(conversation.updated_at) : null;
    const updatedLabel = updated && Number.isFinite(updated.getTime()) ? updated.toLocaleDateString() : '';
    item.append(open, element('span', 'conversation-item-meta', updatedLabel));

    const actions = element('div', 'conversation-item-actions');
    const rename = element('button', 'text-button', 'Rename');
    rename.type = 'button';
    rename.addEventListener('click', () => renameConversation(conversation));
    const remove = element('button', 'text-button', 'Delete');
    remove.type = 'button';
    remove.addEventListener('click', () => deleteConversation(conversation));
    actions.append(rename, remove);
    item.append(actions);
    conversationList.append(item);
  }
}

function renderActiveConversation() {
  conversationTitle.value = activeConversation?.title || 'New conversation';
  systemInstruction.value = activeConversation?.system_instruction || '';
  renderConversationModelOptions(activeConversation?.model || conversationModel.value);
  renderConversationMessages();
  renderSavedConversations();
}

function updateConversationExportButtons() {
  const disabled = conversationBusy || !activeConversation?.messages?.length;
  exportChatMarkdownButton.disabled = disabled;
  exportChatJSONButton.disabled = disabled;
}

async function loadSavedConversations() {
  try {
    const result = await conversationRequest('/dashboard/api/chats');
    if (!result.ok) throw new Error(await responseError(result, 'Could not load conversations'));
    const payload = await result.json();
    savedConversations = Array.isArray(payload.chats) ? payload.chats : [];
    renderSavedConversations();
    if (!activeConversation && savedConversations.length) await openConversation(savedConversations[0].id);
    else if (!activeConversation) renderActiveConversation();
  } catch (error) {
    conversationListStatus.textContent = error.message || 'Could not load saved conversations';
    setConversationStatus('Conversation storage is unavailable', true);
  }
}

async function openConversation(id) {
  if (conversationBusy || !id) return;
  try {
    const result = await conversationRequest(`/dashboard/api/chats/${encodeURIComponent(id)}`);
    if (!result.ok) throw new Error(await responseError(result, 'Could not open conversation'));
    activeConversation = await result.json();
    renderActiveConversation();
    setConversationStatus('Conversation reopened');
  } catch (error) {
    setConversationStatus(error.message || 'Could not open conversation', true);
  }
}

async function createConversation() {
  const body = {
    title: conversationTitle.value.trim() || 'New conversation',
    system_instruction: systemInstruction.value,
    model: conversationModel.value,
    messages: [],
  };
  const result = await conversationRequest('/dashboard/api/chats', 'POST', body);
  if (!result.ok) throw new Error(await responseError(result, 'Could not create conversation'));
  activeConversation = await result.json();
  renderActiveConversation();
  await loadSavedConversations();
  setConversationStatus('Conversation saved');
  return activeConversation;
}

async function createNewConversation() {
  if (conversationBusy) return;
  if (!conversationModel.value) {
    setConversationStatus('Configure a model before starting a chat', true);
    return;
  }
  activeConversation = null;
  conversationTitle.value = 'New conversation';
  systemInstruction.value = '';
  renderConversationMessages();
  try {
    await createConversation();
  } catch (error) {
    setConversationStatus(error.message || 'Could not create conversation', true);
  }
}

async function saveCurrentConversation() {
  if (!activeConversation?.id) return;
  const payload = conversationPayload();
  const result = await conversationRequest(
    `/dashboard/api/chats/${encodeURIComponent(activeConversation.id)}`,
    'PUT',
    payload,
  );
  if (!result.ok) throw new Error(await responseError(result, 'Could not save conversation'));
  const saved = await result.json();
  activeConversation = { ...activeConversation, ...saved };
  const index = savedConversations.findIndex((conversation) => conversation.id === activeConversation.id);
  if (index === -1) savedConversations.unshift(activeConversation);
  else savedConversations[index] = activeConversation;
  renderSavedConversations();
}

async function saveConversationFields() {
  if (!activeConversation?.id || conversationBusy) return;
  activeConversation.title = conversationTitle.value.trim() || 'New conversation';
  activeConversation.system_instruction = systemInstruction.value;
  activeConversation.model = conversationModel.value;
  try {
    await saveCurrentConversation();
    setConversationStatus('Conversation saved');
  } catch (error) {
    setConversationStatus(error.message || 'Could not save conversation', true);
  }
}

async function renameConversation(conversation) {
  const title = window.prompt('Conversation name', conversation.title || 'New conversation');
  if (title === null || !title.trim()) return;
  if (activeConversation?.id === conversation.id) conversationTitle.value = title.trim();
  else {
    try {
      const path = `/dashboard/api/chats/${encodeURIComponent(conversation.id)}`;
      const detailsResult = await conversationRequest(path);
      if (!detailsResult.ok) throw new Error(await responseError(detailsResult, 'Could not load conversation'));
      const details = await detailsResult.json();
      const result = await conversationRequest(path, 'PUT', { ...details, title: title.trim() });
      if (!result.ok) throw new Error(await responseError(result, 'Could not rename conversation'));
      await result.json();
      await loadSavedConversations();
      return;
    } catch (error) {
      setConversationStatus(error.message || 'Could not rename conversation', true);
      return;
    }
  }
  await saveConversationFields();
}

async function deleteConversation(conversation) {
  if (!window.confirm(`Delete conversation “${conversation.title || 'New conversation'}”?`)) return;
  try {
    const result = await conversationRequest(`/dashboard/api/chats/${encodeURIComponent(conversation.id)}`, 'DELETE');
    if (!result.ok) throw new Error(await responseError(result, 'Could not delete conversation'));
    if (activeConversation?.id === conversation.id) activeConversation = null;
    await loadSavedConversations();
    renderActiveConversation();
    setConversationStatus('Conversation deleted');
  } catch (error) {
    setConversationStatus(error.message || 'Could not delete conversation', true);
  }
}

function exportConversation(format) {
  if (!activeConversation?.id) return;
  const path = `/dashboard/api/chats/${encodeURIComponent(activeConversation.id)}/export?format=${format}`;
  const link = element('a');
  link.href = path;
  link.click();
}

function setConversationBusy(busy) {
  conversationBusy = busy;
  conversationTitle.disabled = busy;
  systemInstruction.disabled = busy;
  conversationModel.disabled = busy || !chatModels.length;
  conversationPrompt.disabled = busy;
  sendConversationButton.disabled = busy;
  newChatButton.disabled = busy || !chatModels.length;
  stopGenerationButton.hidden = !busy;
  updateConversationExportButtons();
}

function conversationStreamDelta(chunk) {
  if (chunk?.error) {
    const message = typeof chunk.error === 'string' ? chunk.error : chunk.error.message;
    throw new Error(message || 'The provider returned a streaming error.');
  }
  return chunk?.choices?.[0]?.delta?.content;
}

async function streamConversationResponse(result, assistant, responseNode) {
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
      const delta = conversationStreamDelta(parseSSEEvent(rawEvent));
      if (typeof delta === 'string') {
        assistant.content += delta;
        responseNode.append(document.createTextNode(delta));
        conversationMessages.scrollTop = conversationMessages.scrollHeight;
      }
    }
    if (done) break;
  }
  if (buffer.trim()) {
    const delta = conversationStreamDelta(parseSSEEvent(buffer));
    if (typeof delta === 'string') {
      assistant.content += delta;
      responseNode.append(document.createTextNode(delta));
    }
  }
}

async function sendConversationMessage(event) {
  event.preventDefault();
  const content = preserveConversationPrompt ? conversationPrompt.value : conversationPrompt.value.trim();
  const model = conversationModel.value;
  if (!content.trim() || !model || conversationBusy) return;

  try {
    if (!activeConversation?.id) await createConversation();
    activeConversation.title = conversationTitle.value.trim() || 'New conversation';
    if (activeConversation.title === 'New conversation') {
      activeConversation.title = content.split('\n')[0].slice(0, 60) || 'New conversation';
      conversationTitle.value = activeConversation.title;
    }
    activeConversation.system_instruction = systemInstruction.value;
    activeConversation.model = model;
    activeConversation.messages.push({ role: 'user', content, model, created_at: new Date().toISOString() });
    conversationPrompt.value = '';
    preserveConversationPrompt = false;
    await saveCurrentConversation();

    const assistant = { role: 'assistant', content: '', model, created_at: new Date().toISOString() };
    activeConversation.messages.push(assistant);
    renderConversationMessages();
    const responseNode = conversationMessages.lastElementChild.querySelector('.conversation-message-text');
    const messages = [];
    if (activeConversation.system_instruction.trim()) {
      messages.push({ role: 'system', content: activeConversation.system_instruction });
    }
    for (const message of activeConversation.messages.slice(0, -1)) {
      messages.push({ role: message.role, content: message.content });
    }

    setConversationBusy(true);
    setConversationStatus('Waiting for model…');
    generationController = new AbortController();
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
      body: JSON.stringify({ model, messages, stream: true }),
      signal: generationController.signal,
    });
    if (!result.ok) throw new Error(await responseError(result, `Request returned ${result.status}`));
    await streamConversationResponse(result, assistant, responseNode);
    setConversationStatus(assistant.content ? 'Response complete' : 'The model returned no text');
    await loadRequests();
  } catch (error) {
    if (error.name === 'AbortError') setConversationStatus('Generation stopped');
    else setConversationStatus(error.message || 'The request could not be completed', true);
  } finally {
    generationController = null;
    if (activeConversation?.messages?.at(-1)?.role === 'assistant' && !activeConversation.messages.at(-1).content) {
      activeConversation.messages.pop();
      renderConversationMessages();
    }
    try {
      await saveCurrentConversation();
    } catch (error) {
      setConversationStatus(error.message || 'Could not save conversation', true);
    }
    setConversationBusy(false);
  }
}

document.querySelector('#refresh-models').addEventListener('click', loadModels);
document.querySelector('#refresh-requests').addEventListener('click', loadRequests);
document.querySelector('#refresh-batches').addEventListener('click', loadPromptBatches);
document.querySelector('#usage-refresh').addEventListener('click', loadUsageCosts);
document.querySelector('#usage-apply').addEventListener('click', loadUsageCosts);
document.querySelector('#usage-export').addEventListener('click', exportUsageCSV);
audioTranscriptionForm.addEventListener('submit', transcribeAudio);
audioTranscriptionFile.addEventListener('change', handleAudioTranscriptionFileChange);
audioTranscriptionModel.addEventListener('change', updateAudioTranscriptionControls);
audioTranscriptionCopy.addEventListener('click', copyAudioTranscription);
audioTranscriptionDownload.addEventListener('click', downloadAudioTranscription);
window.addEventListener('pagehide', () => {
  if (audioPreviewURL) URL.revokeObjectURL(audioPreviewURL);
});
batchFileInput.addEventListener('change', handleBatchFileChange);
batchPromptColumn.addEventListener('change', previewBatchFile);
batchIDColumn.addEventListener('change', previewBatchFile);
batchModelSelect.addEventListener('change', () => {
  if (batchPreviewRows.length) setBatchMessage(`${batchPreviewRows.length} prompts ready for ${batchModelSelect.value}.`);
  updateBatchRunButton();
});
batchForm.addEventListener('submit', runPromptBatch);
batchRerunButton.addEventListener('click', rerunSelectedBatchRows);
requestRange.addEventListener('change', loadRequests);
audioSpeechForm.addEventListener('submit', generateAudioSpeech);
audioSpeechModel.addEventListener('change', handleAudioSpeechParameterChange);
audioSpeechVoice.addEventListener('change', handleAudioSpeechParameterChange);
audioSpeechInput.addEventListener('input', handleAudioSpeechParameterChange);
audioSpeechCopyCurl.addEventListener('click', copyAudioSpeechCurl);
promptInput.addEventListener('input', updateCopyRequestButton);
modelSelect.addEventListener('change', updateCopyRequestButton);
streamMode.addEventListener('change', updateCopyRequestButton);
imageFileInput.addEventListener('change', () => setAttachedImage(imageFileInput.files?.[0]));
attachImageButton.addEventListener('click', () => imageFileInput.click());
removeImageButton.addEventListener('click', () => {
  imageReadVersion++;
  attachedImage = null;
  imageFileInput.value = '';
  updateImagePreview();
  setChatStatus('Image removed');
});
copyRequestButton.addEventListener('click', copyCurrentRequest);
exportRequestButton.addEventListener('click', exportCurrentRequest);
chatForm.addEventListener('submit', sendMessage);
routePreviewForm.addEventListener('submit', previewRoute);
routePreviewModel.addEventListener('input', updateRoutePreviewRequest);
routePreviewProfile.addEventListener('change', updateRoutePreviewRequest);
routePreviewMessage.addEventListener('input', updateRoutePreviewRequest);
copyRoutePreviewButton.addEventListener('click', copyRoutePreviewRequest);
healthRefresh.addEventListener('click', checkProviders);
presetProviderSelect.addEventListener('change', () => renderPresetModelChoices(presetProviderSelect.value));
presetForm.addEventListener('submit', savePreset);
presetCancelButton.addEventListener('click', resetPresetForm);
newChatButton.addEventListener('click', createNewConversation);
conversationForm.addEventListener('submit', sendConversationMessage);
stopGenerationButton.addEventListener('click', () => generationController?.abort());
conversationTitle.addEventListener('change', saveConversationFields);
systemInstruction.addEventListener('change', saveConversationFields);
conversationModel.addEventListener('change', saveConversationFields);
exportChatMarkdownButton.addEventListener('click', () => exportConversation('markdown'));
exportChatJSONButton.addEventListener('click', () => exportConversation('json'));
templateNewButton.addEventListener('click', () => startPromptTemplateEditor());
templateCancelButton.addEventListener('click', cancelPromptTemplateEditor);
templateEditor.addEventListener('submit', savePromptTemplate);
templateEditButton.addEventListener('click', () => {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  if (template) startPromptTemplateEditor(template);
});
templateDuplicateButton.addEventListener('click', duplicatePromptTemplate);
templateDeleteButton.addEventListener('click', deletePromptTemplate);
templateRenderButton.addEventListener('click', renderPromptTemplate);
templateOpenChatButton.addEventListener('click', openRenderedTemplateInChat);
templateModel.addEventListener('change', () => {
  templateOpenChatButton.disabled = renderedTemplatePrompt === null || !templateModel.value;
});
templateImportButton.addEventListener('click', () => templateImportFile.click());
templateImportFile.addEventListener('change', importPromptTemplates);
templateExportButton.addEventListener('click', exportPromptTemplates);
conversationPrompt.addEventListener('input', () => { preserveConversationPrompt = false; });
document.querySelectorAll('.health-filter').forEach((button) => button.addEventListener('click', () => {
  const group = button.dataset.filter;
  healthFilters[group] = button.dataset.value;
  document.querySelectorAll(`.health-filter[data-filter="${group}"]`).forEach((sibling) => {
    const active = sibling === button;
    sibling.classList.toggle('active', active);
    sibling.setAttribute('aria-pressed', String(active));
  });
  if (providerHealth) renderProviderHealth(providerHealth);
}));

loadModels();
loadPromptTemplates();
loadPromptBatches();
loadSavedConversations();
loadRoutePreviewOptions();
loadPresets();
loadRequests();
const usageToday = new Date().toISOString().slice(0, 10);
usageFrom.value = `${usageToday.slice(0, 7)}-01`;
usageTo.value = usageToday;
loadUsageCosts();
loadProviderHealth().catch((error) => {
  healthMessage.classList.add('error');
  healthMessage.textContent = error.message || 'Could not load provider health.';
  renderProviderHealth({ providers: [] });
});
window.setInterval(loadRequests, 5000);
