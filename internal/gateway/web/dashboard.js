const modelSelect = document.querySelector('#model-select');
const modelList = document.querySelector('#model-list');
const modelCount = document.querySelector('#model-count');
const modelListFavoritesFilter = document.querySelector('#model-list-favorites-filter');
const modelFavoritesCount = document.querySelector('#model-favorites-count');
const modelFavoritesList = document.querySelector('#model-favorites-list');
const favoriteModelSelect = document.querySelector('#favorite-model-select');
const favoriteQuestionForm = document.querySelector('#model-favorite-question-form');
const favoritePrompt = document.querySelector('#favorite-prompt');
const favoriteSendButton = document.querySelector('#favorite-send-button');
const favoritesStatus = document.querySelector('#model-favorites-status');
const favoritesResult = document.querySelector('#model-favorites-result');
const favoritesResultModel = document.querySelector('#model-favorites-result-model');
const favoritesResultTime = document.querySelector('#model-favorites-result-time');
const favoritesError = document.querySelector('#model-favorites-error');
const favoritesAnswer = document.querySelector('#model-favorites-answer');
const requestsBody = document.querySelector('#requests-body');
const requestCount = document.querySelector('#request-count');
const requestInsightsForm = document.querySelector('#request-insights-filters');
const requestInsightsFrom = document.querySelector('#request-insights-from');
const requestInsightsTo = document.querySelector('#request-insights-to');
const requestInsightsModel = document.querySelector('#request-insights-model');
const requestInsightsStatus = document.querySelector('#request-insights-status');
const requestInsightsKeyword = document.querySelector('#request-insights-keyword');
const requestInsightsMessage = document.querySelector('#request-insights-message');
const requestInsightsTotal = document.querySelector('#request-insights-total');
const requestInsightsOutcomes = document.querySelector('#request-insights-outcomes');
const requestInsightsSuccessRate = document.querySelector('#request-insights-success-rate');
const requestInsightsAverageLatency = document.querySelector('#request-insights-average-latency');
const requestInsightsLatencyRange = document.querySelector('#request-insights-latency-range');
const requestInsightsAverageFirstToken = document.querySelector('#request-insights-average-first-token');
const requestInsightsFirstTokenRange = document.querySelector('#request-insights-first-token-range');
const requestInsightsFailureCount = document.querySelector('#request-insights-failure-count');
const requestInsightsFailures = document.querySelector('#request-insights-failures');
const requestInsightsModelTimings = document.querySelector('#request-insights-model-timings');
const requestInsightsCSV = document.querySelector('#request-insights-csv');
const requestInsightsMarkdown = document.querySelector('#request-insights-markdown');
const requestHealthForm = document.querySelector('#request-health-filters');
const requestHealthFrom = document.querySelector('#request-health-from');
const requestHealthTo = document.querySelector('#request-health-to');
const requestHealthModel = document.querySelector('#request-health-model');
const requestHealthProvider = document.querySelector('#request-health-provider');
const requestHealthMessage = document.querySelector('#request-health-message');
const requestHealthModels = document.querySelector('#request-health-models');
const requestHealthRequests = document.querySelector('#request-health-requests');
const requestHealthSuccesses = document.querySelector('#request-health-successes');
const requestHealthFailures = document.querySelector('#request-health-failures');
const requestHealthSuccessRate = document.querySelector('#request-health-success-rate');
const requestHealthAverageLatency = document.querySelector('#request-health-average-latency');
const requestHealthMedianLatency = document.querySelector('#request-health-median-latency');
const requestHealthMinLatency = document.querySelector('#request-health-min-latency');
const requestHealthMaxLatency = document.querySelector('#request-health-max-latency');
const requestHealthLatencySamples = document.querySelector('#request-health-latency-samples');
const linkedRequestID = new URLSearchParams(window.location.search).get('request_id');
const connectionLabel = document.querySelector('#connection-label');
const connection = document.querySelector('.connection');
const response = document.querySelector('#response');
const responseModel = document.querySelector('#response-model');
const responseMeta = document.querySelector('#response-meta');
const responseTime = document.querySelector('#response-time');
const responseErrorPanel = document.querySelector('#response-error');
const playgroundHistoryList = document.querySelector('#playground-history-list');
const playgroundHistoryClear = document.querySelector('#playground-history-clear');
const fallbackPrimary = document.querySelector('#fallback-primary');
const fallbackAddModel = document.querySelector('#fallback-add-model');
const fallbackAddButton = document.querySelector('#fallback-add');
const fallbackOrder = document.querySelector('#fallback-order');
const fallbackStatus = document.querySelector('#fallback-status');
const fallbackSaveButton = document.querySelector('#fallback-save');
const chatStatus = document.querySelector('#chat-status');
const sendButton = document.querySelector('#send-button');
const stopStreamButton = document.querySelector('#stop-stream-button');
const playgroundCompareButton = document.querySelector('#playground-compare');
const playgroundCompareStatus = document.querySelector('#playground-compare-status');
const providerComparisonModelList = document.querySelector('#provider-comparison-models');
const providerComparisonSelectionStatus = document.querySelector('#provider-comparison-selection-status');
const providerComparisonStatus = document.querySelector('#provider-comparison-status');
const providerComparisonRunButton = document.querySelector('#provider-comparison-run');
const providerComparisonResultsWrap = document.querySelector('#provider-comparison-results-wrap');
const providerComparisonResults = document.querySelector('#provider-comparison-results');
const providerComparisonConfirmation = document.querySelector('#provider-comparison-confirmation');
const providerComparisonConfirmationRequest = document.querySelector('#provider-comparison-confirmation-request');
const providerComparisonConfirmationModels = document.querySelector('#provider-comparison-confirmation-models');
const providerComparisonConfirmationCancel = document.querySelector('#provider-comparison-confirmation-cancel');
const providerComparisonConfirmationSubmit = document.querySelector('#provider-comparison-confirmation-submit');
const providerComparisonRequestTimeoutMS = 65000;
const connectionCheckRequestTimeoutMS = 65000;
const modelHealthCheckRequestTimeoutMS = 20000;
const copyRequestButton = document.querySelector('#copy-request');
const exportRequestButton = document.querySelector('#export-request');
const chatForm = document.querySelector('#chat-form');
const promptInput = document.querySelector('#prompt');
const promptLabel = chatForm.querySelector('label[for="prompt"]');
const chatMessagesField = document.querySelector('#chat-messages-field');
const chatMessagesInput = document.querySelector('#chat-messages');
const chatMessagesExitButton = document.querySelector('#chat-messages-exit');
const curlImportInput = document.querySelector('#curl-import-input');
const curlImportButton = document.querySelector('#curl-import-button');
const curlImportStatus = document.querySelector('#curl-import-status');
const gatewayTarget = document.querySelector('#gateway-target');
const refreshModelsButton = document.querySelector('#refresh-models');
const streamMode = document.querySelector('#stream-mode');
const chatPresetSelect = document.querySelector('#chat-preset-select');
const chatPresetSummary = document.querySelector('#chat-preset-summary');
const chatNoModelsMessage = document.querySelector('#chat-no-models');
const imageFileInput = document.querySelector('#image-file');
const attachImageButton = document.querySelector('#attach-image');
const imagePreview = document.querySelector('#image-preview');
const imagePreviewImg = document.querySelector('#image-preview-img');
const imageName = document.querySelector('#image-name');
const removeImageButton = document.querySelector('#remove-image');
const healthList = document.querySelector('#provider-health-list');
const healthMessage = document.querySelector('#health-message');
const healthRefresh = document.querySelector('#refresh-provider-health');
const modelAliasForm = document.querySelector('#model-alias-form');
const modelAliasNameInput = document.querySelector('#model-alias-name');
const modelAliasTargetSelect = document.querySelector('#model-alias-target');
const modelAliasEnabledInput = document.querySelector('#model-alias-enabled');
const modelAliasNoModelsMessage = document.querySelector('#model-alias-no-models');
const modelAliasFormTitle = document.querySelector('#model-alias-form-title');
const modelAliasSaveButton = document.querySelector('#model-alias-save');
const modelAliasCancelButton = document.querySelector('#model-alias-cancel');
const modelAliasList = document.querySelector('#model-alias-list');
const modelAliasCount = document.querySelector('#model-alias-count');
const modelAliasMessage = document.querySelector('#model-alias-message');
const presetForm = document.querySelector('#preset-form');
const presetNameInput = document.querySelector('#preset-name');
const presetProviderSelect = document.querySelector('#preset-provider');
const presetModelSelect = document.querySelector('#preset-model');
const presetTemperatureInput = document.querySelector('#preset-temperature');
const presetMaxTokensInput = document.querySelector('#preset-max-tokens');
const presetSystemPromptInput = document.querySelector('#preset-system-prompt');
const presetNoModelsMessage = document.querySelector('#preset-no-models');
const presetFormTitle = document.querySelector('#preset-form-title');
const presetSaveButton = document.querySelector('#preset-save');
const presetCancelButton = document.querySelector('#preset-cancel');
const presetList = document.querySelector('#preset-list');
const presetCount = document.querySelector('#preset-count');
const presetMessage = document.querySelector('#preset-message');
const presetImportFile = document.querySelector('#preset-import-file');
const presetImportButton = document.querySelector('#preset-import');
const presetExportButton = document.querySelector('#preset-export');
const routePreviewForm = document.querySelector('#route-preview-form');
const routePreviewModel = document.querySelector('#route-preview-model');
const routePreviewModelField = document.querySelector('#route-preview-single-model-field');
const routePreviewModelsField = document.querySelector('#route-preview-model-set-field');
const routePreviewModelsInput = document.querySelector('#route-preview-models-set');
const routePreviewCompareProfiles = document.querySelector('#route-preview-compare-profiles');
const routePreviewProfile = document.querySelector('#route-preview-profile');
const routePreviewProvider = document.querySelector('#route-preview-provider');
const routePreviewMessage = document.querySelector('#route-preview-message');
const routePreviewStatus = document.querySelector('#route-preview-status');
const routePreviewResult = document.querySelector('#route-preview-result');
const routePreviewButton = document.querySelector('#preview-route-button');
const copyRoutePreviewButton = document.querySelector('#copy-route-preview-request');
const routePreviewCurl = document.querySelector('#route-preview-curl');
let routePreviewModels = [];
const endpointCheckProvider = document.querySelector('#endpoint-check-provider');
const endpointCheckButton = document.querySelector('#endpoint-check-button');
const endpointCheckStatus = document.querySelector('#endpoint-check-status');
const endpointCheckResults = document.querySelector('#endpoint-check-results');
let endpointCheckBusy = false;
let endpointCheckHasRun = false;
const requestCurlForm = document.querySelector('#request-curl-form');
const requestCurlModel = document.querySelector('#request-curl-model');
const requestCurlTemperature = document.querySelector('#request-curl-temperature');
const requestCurlMaxTokens = document.querySelector('#request-curl-max-tokens');
const requestCurlStream = document.querySelector('#request-curl-stream');
const requestCurlSystem = document.querySelector('#request-curl-system');
const requestCurlMessage = document.querySelector('#request-curl-message');
const requestCurlGenerate = document.querySelector('#request-curl-generate');
const requestCurlRun = document.querySelector('#request-curl-run');
const requestCurlStop = document.querySelector('#request-curl-stop');
const requestCurlStatus = document.querySelector('#request-curl-status');
const requestCurlResult = document.querySelector('#request-curl-result');
const requestCurlCode = document.querySelector('#request-curl-code code');
const requestCurlResponse = document.querySelector('#request-curl-response');
const requestCurlResponseStatus = document.querySelector('#request-curl-response-status');
const requestCurlResponseCode = document.querySelector('#request-curl-response-code code');
const requestCurlResponseMeta = document.querySelector('#request-curl-response-meta');
const requestCurlCopy = document.querySelector('#request-curl-copy');
const requestCurlTabs = [...document.querySelectorAll('[data-request-curl-language]')];
const connectionCheckModel = document.querySelector('#connection-check-model');
const connectionCheckLoadButton = document.querySelector('#connection-check-load');
const connectionCheckSendButton = document.querySelector('#connection-check-send');
const connectionCheckStatus = document.querySelector('#connection-check-status');
const connectionCheckForm = document.querySelector('#connection-check-form');
const connectionCheckMessage = document.querySelector('#connection-check-message');
const connectionCheckCurlButton = document.querySelector('#connection-check-copy-curl');
const connectionCheckCurlStatus = document.querySelector('#connection-check-copy-status');
const connectionCheckRetryButton = document.querySelector('#connection-check-retry');
const connectionCheckResult = document.querySelector('#connection-check-result');
const connectionCheckPrompt = document.querySelector('#connection-check-prompt');
const connectionCheckResponse = document.querySelector('#connection-check-response');
const connectionCheckIncomplete = document.querySelector('#connection-check-incomplete');
const connectionCheckError = document.querySelector('#connection-check-error');
const connectionCheckRouteDetails = document.querySelector('#connection-check-route-details');
const connectionCheckRouteSummary = document.querySelector('#connection-check-route-summary');
const connectionCheckRouteAttempts = document.querySelector('#connection-check-route-attempts');
const providerLiveProbeForm = document.querySelector('#provider-live-probe-form');
const providerLiveProbeProvider = document.querySelector('#provider-live-probe-provider');
const providerLiveProbeModel = document.querySelector('#provider-live-probe-model');
const providerLiveProbeMode = document.querySelector('#provider-live-probe-mode');
const providerLiveProbeMessage = document.querySelector('#provider-live-probe-message');
const providerLiveProbeLoadButton = document.querySelector('#provider-live-probe-load');
const providerLiveProbeSendButton = document.querySelector('#provider-live-probe-send');
const providerLiveProbeStatus = document.querySelector('#provider-live-probe-status');
const providerLiveProbeResult = document.querySelector('#provider-live-probe-result');
const providerLiveProbeMeta = document.querySelector('#provider-live-probe-meta');
const providerLiveProbeResponse = document.querySelector('#provider-live-probe-response');
const providerLiveProbeError = document.querySelector('#provider-live-probe-error');
let providerLiveProbeProviders = [];
let providerLiveProbeBusy = false;
let providerLiveProbeLoadingModels = false;
const modelHealthCheckModel = document.querySelector('#model-health-check-model');
const modelHealthCheckButton = document.querySelector('#model-health-check-button');
const modelHealthCheckStatus = document.querySelector('#model-health-check-status');
const modelHealthCheckResult = document.querySelector('#model-health-check-result');
const modelHealthCheckResultModel = document.querySelector('#model-health-check-result-model');
const modelHealthCheckResultBadge = document.querySelector('#model-health-check-result-badge');
const modelHealthCheckResultDuration = document.querySelector('#model-health-check-result-duration');
const modelHealthCheckResultMessage = document.querySelector('#model-health-check-result-message');
const requestTemplateJSON = document.querySelector('#request-template-json');
const requestTemplateViewCurl = document.querySelector('#request-template-view-curl');
const requestTemplateCurl = document.querySelector('#request-template-curl');
const requestTemplateCurlText = document.querySelector('#request-template-curl-text');
const requestTemplateCurlStatus = document.querySelector('#request-template-curl-status');
const requestTemplateCopyCurl = document.querySelector('#request-template-copy-curl');
const requestTemplateReplay = document.querySelector('#request-template-replay');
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
const templateSendButton = document.querySelector('#template-send');
const templatePreview = document.querySelector('#template-preview');
const templatePreviewCount = document.querySelector('#template-preview-count');
const templatePreviewText = document.querySelector('#template-preview-text');
const templateRenderStatus = document.querySelector('#template-render-status');
const templateOpenChatButton = document.querySelector('#template-open-chat');
const templateResult = document.querySelector('#template-result');
const templateResultModel = document.querySelector('#template-result-model');
const templateCopyResultButton = document.querySelector('#template-copy-result');
const templateResultStatus = document.querySelector('#template-result-status');
const templateResultText = document.querySelector('#template-result-text');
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
const usageModel = document.querySelector('#usage-model');
const usageMessage = document.querySelector('#usage-message');
const usageSummaryBody = document.querySelector('#usage-summary-body');
const usageRequestBody = document.querySelector('#usage-request-body');
const usageRequestCount = document.querySelector('#usage-request-count');
const usagePricesBody = document.querySelector('#usage-prices-body');
const keyUsageKey = document.querySelector('#key-usage-key');
const keyUsageFrom = document.querySelector('#key-usage-from');
const keyUsageTo = document.querySelector('#key-usage-to');
const keyUsageMessage = document.querySelector('#key-usage-message');
const keyUsageRequestCount = document.querySelector('#key-usage-request-count');
const keyUsageInputTokens = document.querySelector('#key-usage-input-tokens');
const keyUsageOutputTokens = document.querySelector('#key-usage-output-tokens');
const keyUsageTotalTokens = document.querySelector('#key-usage-total-tokens');
const keyUsageCost = document.querySelector('#key-usage-cost');
const keyUsageCostDetail = document.querySelector('#key-usage-cost-detail');
const keyUsageComparison = document.querySelector('#key-usage-comparison');
const keyUsageModels = document.querySelector('#key-usage-models');
const keyUsageDays = document.querySelector('#key-usage-days');
const keyUsageRequests = document.querySelector('#key-usage-request-rows');
const keyUsageDetailLabel = document.querySelector('#key-usage-detail-label');
const keyUsageExport = document.querySelector('#key-usage-export');
let keyUsageLoadSequence = 0;
let keyUsageLoadedQuery = null;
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
const audioTranscriptionFileName = document.querySelector('#audio-transcription-file-name');
const audioTranscriptionPlayer = document.querySelector('#audio-transcription-player');
const audioTranscriptionStatus = document.querySelector('#audio-transcription-status');
const audioTranscriptionSubmit = document.querySelector('#audio-transcription-submit');
const audioTranscriptionText = document.querySelector('#audio-transcription-text');
const audioTranscriptionCopy = document.querySelector('#audio-transcription-copy');
const audioTranscriptionDownload = document.querySelector('#audio-transcription-download');
const maxAudioTranscriptionBytes = 25 * 1024 * 1024;

let chatModels = [];
let providerComparisonModels = [];
let providerComparisonBusy = false;
let pendingProviderComparison = null;
let attachedImage = null;
let imageReadVersion = 0;
let importedModelID = '';
let importedChatDraft = false;
let chatMessagesMode = false;
let playgroundBusy = false;
const playgroundHistoryStorageKey = 'dashboard.playgroundRequestHistory.v1';
const playgroundHistoryLimit = 10;
let playgroundHistoryEpoch = 0;
const playgroundHistoryReplayRequests = new Map();
let playgroundHistory = readPlaygroundHistory();
let curlImportNotice = '尚未导入请求。';
let curlImportNoticeIsError = false;
let configuredModels = [];
let favoriteModels = [];
let favoriteModelOptions = [];
let showingFavoriteModelsOnly = false;
let favoriteMutationBusy = false;
let favoriteRequestBusy = false;
let fallbackDrafts = new Map();
let fallbackSettingsLoaded = false;
let modelAliases = [];
let modelAliasTargets = [];
let editingModelAlias = null;
let editingPreset = null;
let modelPresets = [];
let selectedChatPresetName = localStorage.getItem('dashboard.selectedModelPreset') || '';
let expandedRequest = null;
let requestsCache = [];
let linkedRequestLookup = null;
let linkedRequestFocused = false;
let requestInsightsDefaultDateRange = null;
let requestInsightsDateFiltersApplied = false;
let requestInsightsLoadSequence = 0;
let requestHealthLoadSequence = 0;
const requestReplayStates = new Map();
const requestRedactedCurlStates = new Map();
let requestTemplateReplayState = null;
let providerHealth = null;
let savedConversations = [];
let activeConversation = null;
let generationController = null;
let playgroundRequestController = null;
let conversationBusy = false;
let promptTemplates = [];
let selectedPromptTemplateID = '';
let editingPromptTemplateID = '';
let requestCurlExamples = { curl: '', python: '', javascript: '' };
let requestTemplateCurlController = null;
let requestTemplateCurlVersion = 0;
let requestCurlLanguage = 'curl';
let requestCurlRequest = null;
let requestCurlController = null;
let requestCurlRunning = false;
let connectionCheckModels = [];
let connectionCheckModelsLoading = false;
let connectionCheckBusy = false;
let connectionCheckRequest = null;
let modelHealthCheckBusy = false;
let renderedTemplatePrompt = null;
let promptTemplateRunVersion = 0;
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

const chatImportParameters = element('div', 'preset-form chat-import-parameters');
const chatImportParameterGrid = element('div', 'preset-defaults');
const chatTemperatureInput = document.createElement('input');
const chatMaxTokensInput = document.createElement('input');

chatImportParameters.hidden = true;
for (const parameter of [
  { input: chatTemperatureInput, id: 'chat-temperature', label: '温度（可选）', min: '0', max: '2', step: 'any' },
  { input: chatMaxTokensInput, id: 'chat-max-tokens', label: '最大输出长度（可选）', min: '1', step: '1' },
]) {
  const field = element('div');
  const label = element('label', 'field-label', parameter.label);
  label.htmlFor = parameter.id;
  parameter.input.id = parameter.id;
  parameter.input.type = 'number';
  parameter.input.min = parameter.min;
  if (parameter.max) parameter.input.max = parameter.max;
  parameter.input.step = parameter.step;
  parameter.input.autocomplete = 'off';
  field.append(label, parameter.input);
  chatImportParameterGrid.append(field);
}
chatImportParameters.append(chatImportParameterGrid, element('p', 'chat-preset-summary', '留空表示不发送该参数。'));
const chatImageAttachment = chatForm.querySelector('.image-attachment');
if (chatImageAttachment) chatForm.insertBefore(chatImportParameters, chatImageAttachment);
gatewayTarget.textContent = `POST ${window.location.origin}/v1/chat/completions`;

function setConnection(state, label) {
  connection.classList.toggle('is-connected', state === 'connected');
  connection.classList.toggle('is-error', state === 'error');
  connectionLabel.textContent = label;
}

function selectedChatPreset() {
  return modelPresets.find((preset) => preset.name === selectedChatPresetName) || null;
}

function applySelectedChatPreset() {
  const preset = selectedChatPreset();
  if (!preset) {
    chatPresetSummary.textContent = '选择预设后会自动填入模型、温度、最大输出长度和系统提示词。';
    updateCopyRequestButton();
    return;
  }

  const modelAvailable = chatModels.some((model) => model.id === preset.model);
  if (modelAvailable && modelSelect.options.length) modelSelect.value = preset.model;
  const systemPrompt = preset.system_prompt ? `系统提示词：${preset.system_prompt}` : '未设置系统提示词';
  const availability = modelAvailable ? '' : '；此模型别名当前不可用，请检查网关配置';
  chatPresetSummary.textContent = `当前预设：${preset.name} · ${preset.provider} / ${preset.model} · 温度 ${preset.temperature} · 最大输出 ${preset.max_tokens} 个令牌 · ${systemPrompt}${availability}`;
  updateCopyRequestButton();
}

function renderChatPresetOptions() {
  chatPresetSelect.replaceChildren(new Option('不使用预设', ''));
  for (const preset of modelPresets) {
    chatPresetSelect.add(new Option(`${preset.name} · ${preset.model}`, preset.name));
  }
  if (modelPresets.some((preset) => preset.name === selectedChatPresetName)) {
    chatPresetSelect.value = selectedChatPresetName;
  } else {
    selectedChatPresetName = '';
    localStorage.removeItem('dashboard.selectedModelPreset');
    chatPresetSelect.value = '';
  }
  applySelectedChatPreset();
}

function selectChatPreset(name, focusPlayground = false) {
  if (chatMessagesMode && name) return;
  selectedChatPresetName = modelPresets.some((preset) => preset.name === name) ? name : '';
  if (selectedChatPresetName) localStorage.setItem('dashboard.selectedModelPreset', selectedChatPresetName);
  else localStorage.removeItem('dashboard.selectedModelPreset');
  chatPresetSelect.value = selectedChatPresetName;
  applySelectedChatPreset();
  if (focusPlayground) {
    document.querySelector('#playground').scrollIntoView({ behavior: 'smooth', block: 'start' });
    promptInput.focus({ preventScroll: true });
  }
}

function chatDraftValidationError() {
  if (!modelSelect.value) return '请选择一个可用模型。';
  if (!chatModels.some((model) => model.id === modelSelect.value)) return '导入的模型别名尚未配置，请选择可用模型后再继续。';
  if (attachedImage) return '消息列表不支持图片；请先切换回单条消息或移除图片。';
  try {
    CurlImport.validateMessages(JSON.parse(chatMessagesInput.value));
  } catch (error) {
    return error.message || '消息 JSON 无效。';
  }
  if (chatTemperatureInput.value && !chatTemperatureInput.validity.valid) return '温度必须是零到二之间的有限数字。';
  if (chatMaxTokensInput.value && !chatMaxTokensInput.validity.valid) return '最大输出长度必须是正整数。';
  return '';
}

function currentChatRequest() {
  if (!modelSelect.value) return null;
  if (chatMessagesMode) {
    if (chatDraftValidationError()) return null;
    const request = {
      model: modelSelect.value,
      messages: CurlImport.validateMessages(JSON.parse(chatMessagesInput.value)),
      stream: streamMode.checked,
    };
    if (chatTemperatureInput.value) request.temperature = Number(chatTemperatureInput.value);
    if (chatMaxTokensInput.value) request.max_tokens = Number(chatMaxTokensInput.value);
    return request;
  }

  const prompt = promptInput.value.trim();
  if (!prompt) return null;
  const preset = selectedChatPreset();
  if (preset && (preset.model !== modelSelect.value || !chatModels.some((model) => model.id === preset.model))) return null;
  if (attachedImage && !selectedModelSupportsVision()) return null;
  const content = attachedImage
    ? [
      { type: 'text', text: prompt },
      { type: 'image_url', image_url: { url: attachedImage.dataURL } },
    ]
    : prompt;
  return {
    model: preset ? preset.name : modelSelect.value,
    messages: [{ role: 'user', content }],
    stream: streamMode.checked,
    ...(preset ? { temperature: preset.temperature, max_tokens: preset.max_tokens } : {}),
  };
}

function selectedProviderComparisonIDs() {
  return [...providerComparisonModelList.querySelectorAll('input[type="checkbox"]:checked')].map((input) => input.value);
}

function renderProviderComparisonModels(selectedIDs = selectedProviderComparisonIDs()) {
  providerComparisonModelList.replaceChildren();
  if (!providerComparisonModels.length) {
    providerComparisonModelList.append(element('p', 'compare-empty', '没有可用于比较的已配置服务商模型。'));
    return;
  }

  for (const model of providerComparisonModels) {
    const option = element('label', 'compare-model-option');
    const checkbox = element('input');
    checkbox.type = 'checkbox';
    checkbox.value = model.id;
    checkbox.checked = selectedIDs.includes(model.id);
    checkbox.disabled = providerComparisonBusy || (!checkbox.checked && selectedIDs.length >= 2);
    const copy = element('span', 'compare-model-copy');
    copy.append(element('span', 'compare-model-name', model.name || model.id));
    copy.append(element('span', 'compare-model-details', [model.provider, model.upstream_model].filter(Boolean).join(' · ') || model.id));
    option.classList.toggle('selected', checkbox.checked);
    option.append(checkbox, copy, element('span', 'compare-model-check', '✓'));
    providerComparisonModelList.append(option);
  }
}

function updateProviderComparisonSelectionStatus() {
  const selectedCount = selectedProviderComparisonIDs().length;
  if (!providerComparisonModels.length) {
    providerComparisonSelectionStatus.textContent = '当前没有可选模型。';
    return;
  }
  providerComparisonSelectionStatus.textContent = `已选择 ${selectedCount} / 2 个模型。`;
}

function updateProviderComparisonButton() {
  const selectedCount = selectedProviderComparisonIDs().length;
  providerComparisonRunButton.disabled = providerComparisonBusy
    || providerComparisonModels.length === 0
    || selectedCount !== 2
    || currentChatRequest() === null;
  playgroundCompareButton.disabled = providerComparisonBusy;
  providerComparisonRunButton.querySelector('span:first-child').textContent = providerComparisonBusy ? '正在对比…' : '并排比较';
}

function setProviderComparisonStatus(message, isError = false) {
  providerComparisonStatus.textContent = message;
  providerComparisonStatus.classList.toggle('error', isError);
  playgroundCompareStatus.textContent = message;
  playgroundCompareStatus.classList.toggle('error', isError);
}

async function loadProviderComparisonModels() {
  providerComparisonSelectionStatus.textContent = '正在读取模型列表…';
  providerComparisonSelectionStatus.classList.remove('error');
  providerComparisonRunButton.disabled = true;
  try {
    const result = await fetch('/dashboard/api/model-compare/models', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取服务商模型列表'));
    const payload = await result.json();
    providerComparisonModels = Array.isArray(payload.models)
      ? payload.models.filter((model) => model && typeof model.id === 'string' && model.id.trim())
      : [];
    renderProviderComparisonModels([]);
    updateProviderComparisonSelectionStatus();
    updateProviderComparisonButton();
    if (!providerComparisonModels.length) setProviderComparisonStatus('请先配置服务商模型，再进行比较。', true);
    else setProviderComparisonStatus('选择两个模型，并核对上方请求内容后开始比较。');
  } catch (error) {
    providerComparisonModels = [];
    providerComparisonModelList.replaceChildren(element('p', 'compare-empty', '模型列表暂时无法读取，请刷新页面重试。'));
    providerComparisonSelectionStatus.textContent = error.message || '无法读取服务商模型列表。';
    providerComparisonSelectionStatus.classList.add('error');
    setProviderComparisonStatus('模型列表加载失败。', true);
  }
}

function createProviderComparisonResultCard(model, result, pending = false) {
  const failed = !pending && Boolean(result?.error);
  const statusCode = Number(result?.status_code) || 0;
  const timedOut = statusCode === 408 || statusCode === 504 || result?.timed_out;
  const card = element('article', `compare-result-card${pending ? ' is-pending' : failed ? ' is-error' : ''}`);
  card.dataset.modelId = model.id;
  const heading = element('div', 'compare-result-card-heading');
  const identity = element('div', 'compare-result-identity');
  identity.append(element('h4', 'compare-result-name', result?.name || model.name || model.id));
  identity.append(element('span', 'compare-result-model', [result?.provider || model.provider, model.alias || model.id].filter(Boolean).join(' · ')));
  identity.append(element('span', 'compare-result-model compare-result-actual-model', `${pending ? '上游模型' : '模型'}：${result?.actual_model || result?.upstream_model || model.upstream_model || model.id}`));
  const statusLabel = pending ? '请求中' : !failed ? '成功' : timedOut ? '超时' : statusCode === 429 ? '限流' : '失败';
  const status = element('span', `compare-result-status ${pending ? 'pending' : failed ? 'failed' : ''}`, statusLabel);
  heading.append(identity, status);
  card.append(heading);

  const metadata = element('div', 'compare-result-meta');
  metadata.append(element('span', 'compare-result-latency', pending ? '等待响应…' : Number.isFinite(Number(result?.latency_ms)) ? `耗时：${Math.round(Number(result.latency_ms))} 毫秒` : '耗时未知'));
  if (!pending && statusCode) metadata.append(element('span', '', `HTTP ${statusCode}`));
  card.append(metadata);

  if (!pending && result?.error) {
    card.append(element('pre', 'compare-result-error', result.error));
  }
  const content = result?.response || result?.content;
  card.append(element('pre', `compare-result-response${pending ? ' is-placeholder' : ''}`, pending ? '正在等待该模型的响应…' : (typeof content === 'string' && content ? content : failed ? '该模型未返回回答。' : '模型未返回文本内容。')));
  return card;
}

function showProviderComparisonConfirmation() {
  if (providerComparisonBusy || providerComparisonConfirmation.open) return;
  const request = currentChatRequest();
  const modelIDs = selectedProviderComparisonIDs();
  if (!request) {
    setProviderComparisonStatus('请先填写并校验有效的调试台请求。', true);
    (chatMessagesMode ? chatMessagesInput : promptInput).focus();
    updateProviderComparisonButton();
    return;
  }
  if (modelIDs.length !== 2) {
    setProviderComparisonStatus('请在下方选择两个模型，再发起对比。', true);
    document.querySelector('#provider-comparison').scrollIntoView({ behavior: 'smooth', block: 'start' });
    return;
  }

  const selectedModels = modelIDs.map((id) => providerComparisonModels.find((model) => model.id === id)).filter(Boolean);
  if (selectedModels.length !== 2) return;
  const snapshot = JSON.parse(JSON.stringify(request));
  const preset = chatMessagesMode ? null : selectedChatPreset();
  if (preset?.system_prompt) snapshot.messages.unshift({ role: 'system', content: preset.system_prompt });
  pendingProviderComparison = { models: selectedModels.map((model) => ({ ...model })), request: snapshot };
  const { model: requestedModel, ...sharedRequest } = snapshot;
  providerComparisonConfirmationRequest.textContent = JSON.stringify(sharedRequest, null, 2);
  providerComparisonConfirmationModels.replaceChildren();
  selectedModels.forEach((model) => {
    const item = element('li');
    item.append(element('span', 'compare-confirmation-model-name', model.name || model.id));
    item.append(element('span', 'compare-confirmation-model-details', [model.provider, model.alias || model.id, model.upstream_model].filter(Boolean).join(' · ')));
    providerComparisonConfirmationModels.append(item);
  });
  providerComparisonConfirmation.showModal();
}

function providerComparisonErrorMessage(statusCode, detail = '') {
  if (statusCode === 429) return `服务商限流（HTTP 429）${detail ? `：${detail}` : '，请稍后重试。'}`;
  if (statusCode === 408 || statusCode === 504) return `请求超时（HTTP ${statusCode}）${detail ? `：${detail}` : '，请稍后重试。'}`;
  return detail || (statusCode ? `请求失败（HTTP ${statusCode}）。` : '无法连接网关，请检查连接后重试。');
}

async function requestProviderComparisonModel(model, request) {
  const startedAt = performance.now();
  const controller = new AbortController();
  const timeoutID = window.setTimeout(() => controller.abort(), providerComparisonRequestTimeoutMS);
  try {
    const response = await fetch('/dashboard/api/model-compare/run', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ model_id: model.id, request }),
      signal: controller.signal,
    });
    const raw = await response.text();
    let payload;
    try { payload = raw ? JSON.parse(raw) : {}; } catch { throw new Error(`网关返回了无法读取的响应（HTTP ${response.status}）。`); }
    if (!payload || typeof payload !== 'object' || Array.isArray(payload)) throw new Error('网关未返回有效的模型结果。');
    const statusCode = Number(payload.status_code) || response.status;
    const failed = !response.ok || Boolean(payload.error) || statusCode >= 400;
    if (!failed && typeof payload.response !== 'string') throw new Error('网关未返回有效的模型回答。');
    return {
      ...payload,
      model_id: model.id,
      status_code: statusCode,
      latency_ms: payload.latency_ms ?? Math.round(performance.now() - startedAt),
      error: failed ? providerComparisonErrorMessage(statusCode, typeof payload.error === 'string' ? payload.error : '') : '',
    };
  } catch (error) {
    const timedOut = controller.signal.aborted || error.name === 'AbortError';
    return {
      model_id: model.id,
      latency_ms: Math.round(performance.now() - startedAt),
      timed_out: timedOut,
      error: timedOut ? '请求超时（65 秒），请稍后重试。' : error instanceof TypeError ? '无法连接网关，请检查连接后重试。' : error.message || '比较请求失败。',
    };
  } finally {
    window.clearTimeout(timeoutID);
  }
}

async function runProviderComparison(comparison) {
  if (providerComparisonBusy || !comparison) return;
  const { models: selectedModels, request } = comparison;
  const modelIDs = selectedModels.map((model) => model.id);
  providerComparisonBusy = true;
  renderProviderComparisonModels(modelIDs);
  updateProviderComparisonButton();
  const cards = selectedModels.map((model) => createProviderComparisonResultCard(model, null, true));
  providerComparisonResults.replaceChildren(...cards);
  providerComparisonResultsWrap.hidden = false;
  providerComparisonResultsWrap.scrollIntoView({ behavior: 'smooth', block: 'start' });
  setProviderComparisonStatus('正在发送真实上游请求；请稍候，可能产生费用。');
  const resultsByID = new Map();
  try {
    await Promise.allSettled(selectedModels.map(async (model, index) => {
      const result = await requestProviderComparisonModel(model, request);
      resultsByID.set(model.id, result);
      cards[index].replaceWith(createProviderComparisonResultCard(model, result));
      setProviderComparisonStatus(`正在对比：${resultsByID.size} / 2 个模型已返回。`);
    }));
    const successCount = selectedModels.filter((model) => resultsByID.has(model.id) && !resultsByID.get(model.id).error).length;
    const failureCount = selectedModels.length - successCount;
    setProviderComparisonStatus(failureCount ? `比较完成：${successCount} 个成功，${failureCount} 个失败。` : `比较完成：${successCount} 个模型均已返回。`, failureCount > 0);
  } finally {
    providerComparisonBusy = false;
    renderProviderComparisonModels(modelIDs);
    updateProviderComparisonButton();
  }
}

function updateCopyRequestButton() {
  const validationError = chatMessagesMode ? chatDraftValidationError() : '';
  const available = !validationError && currentChatRequest() !== null;
  copyRequestButton.disabled = !available;
  exportRequestButton.disabled = !available;
  updateProviderComparisonButton();
  if (chatMessagesMode) {
    curlImportStatus.textContent = validationError || curlImportNotice;
    curlImportStatus.classList.toggle('error', Boolean(validationError) || curlImportNoticeIsError);
  }
}

function setChatMessagesMode(enabled) {
  chatMessagesMode = enabled;
  chatMessagesField.hidden = !enabled;
  chatMessagesExitButton.hidden = !enabled;
  promptLabel.hidden = enabled;
  promptInput.hidden = enabled;
  promptInput.required = !enabled;
  chatImportParameters.hidden = !enabled;
  chatPresetSelect.disabled = enabled;
  attachImageButton.disabled = enabled;
  updateCopyRequestButton();
}

function renderChatModelOptions(selectedModel = modelSelect.value) {
  const models = attachedImage
    ? chatModels.filter((model) => healthCapabilities(model).vision)
    : chatModels;
  const preset = selectedChatPreset();
  if (preset && models.some((model) => model.id === preset.model)) selectedModel = preset.model;
  modelSelect.replaceChildren();

  if (!models.length) {
    if (importedChatDraft && importedModelID) modelSelect.add(new Option(`${importedModelID}（未配置）`, importedModelID));
    else modelSelect.add(new Option(attachedImage ? '没有支持图片的模型' : '尚未配置模型', ''));
    modelSelect.disabled = true;
    chatNoModelsMessage.hidden = chatModels.length > 0;
    return;
  }

  chatNoModelsMessage.hidden = true;
  modelSelect.disabled = false;
  for (const model of models) modelSelect.add(new Option(model.id, model.id));
  if (models.some((model) => model.id === selectedModel)) modelSelect.value = selectedModel;
  else if (importedChatDraft && importedModelID) {
    modelSelect.add(new Option(`${importedModelID}（未配置）`, importedModelID));
    modelSelect.value = importedModelID;
  } else modelSelect.selectedIndex = 0;
}

function setCurlImportNotice(message, isError = false) {
  curlImportNotice = message;
  curlImportNoticeIsError = isError;
  curlImportStatus.textContent = message;
  curlImportStatus.classList.toggle('error', isError);
}

function importCurlRequest() {
  if (attachedImage) {
    setCurlImportNotice('请先移除图片附件，再导入文本消息；图片与 cURL 消息列表不能同时发送。', true);
    return;
  }
  try {
    const request = CurlImport.parse(curlImportInput.value);
    const previousPreset = selectedChatPresetName;
    selectedChatPresetName = '';
    localStorage.removeItem('dashboard.selectedModelPreset');
    chatPresetSelect.value = '';
    importedModelID = request.model;
    importedChatDraft = true;
    chatMessagesInput.value = JSON.stringify(request.messages, null, 2);
    chatTemperatureInput.value = request.temperature === undefined ? '' : String(request.temperature);
    chatMaxTokensInput.value = request.max_tokens === undefined ? '' : String(request.max_tokens);
    streamMode.checked = request.stream;
    setChatMessagesMode(true);
    renderChatModelOptions(request.model);
    curlImportInput.value = '';
    const notices = ['已导入请求草稿；实际发送仅使用本页同源网关。', ...request.warnings];
    if (!chatModels.some((model) => model.id === request.model)) notices.push('导入的模型别名尚未配置；选择可用模型后才能发送。');
    if (previousPreset) notices.push('原调用预设已停用；消息与参数以导入内容为准。');
    setCurlImportNotice(notices.join(' '));
    updateCopyRequestButton();
  } catch (error) {
    setCurlImportNotice(error.message || '无法解析此 cURL 命令。', true);
  }
}

function selectedModelSupportsVision() {
  return chatModels.some((model) => model.id === modelSelect.value && healthCapabilities(model).vision);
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
  attachImageButton.textContent = attachedImage ? '更换图片' : '添加图片';
  renderChatModelOptions();
  updateCopyRequestButton();
}

function setAttachedImage(file) {
  if (!file) return;
  const readVersion = ++imageReadVersion;
  if (!['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(file.type)) {
    setChatStatus('请选择 PNG、JPEG、GIF 或 WebP 图片。', true);
    imageFileInput.value = '';
    return;
  }
  if (file.size > 5 * 1024 * 1024) {
    setChatStatus('图片大小不能超过 5 MB。', true);
    imageFileInput.value = '';
    return;
  }

  const reader = new FileReader();
  reader.addEventListener('load', () => {
    if (readVersion !== imageReadVersion) return;
    attachedImage = { name: file.name, dataURL: reader.result };
    imageFileInput.value = '';
    updateImagePreview();
    setChatStatus(modelSelect.disabled ? '尚未配置支持图片的模型。' : `Attached ${file.name}`, modelSelect.disabled);
  });
  reader.addEventListener('error', () => {
    if (readVersion === imageReadVersion) setChatStatus('无法读取此图片。', true);
  });
  reader.readAsDataURL(file);
}

function healthStatus(value) {
  return ['healthy', 'degraded', 'unavailable'].includes(value) ? value : 'unavailable';
}

function healthStatusLabel(value) {
  return ({ healthy: '健康', degraded: '状态降级', unavailable: '不可用' })[healthStatus(value)];
}

function healthTime(value) {
  if (!value) return '尚未检查';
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
    messages: [{ role: 'user', content: '你好！' }],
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
    button.textContent = '已复制';
    window.setTimeout(() => { button.textContent = '复制请求'; }, 1400);
  } else {
    healthMessage.classList.add('error');
    healthMessage.textContent = '无法复制请求，请检查浏览器剪贴板权限。';
  }
}

function renderProviderHealth(payload) {
  providerHealth = payload || { providers: [] };
  const providers = Array.isArray(providerHealth.providers) ? providerHealth.providers : [];
  syncEndpointCheckProviders();
  const counts = { healthy: 0, degraded: 0, unavailable: 0 };
  for (const provider of providers) {
    for (const model of provider.models || []) counts[healthStatus(model.status || provider.status)]++;
  }
  document.querySelector('#health-provider-count').textContent = String(providers.length);
  document.querySelector('#health-healthy-count').textContent = String(counts.healthy);
  document.querySelector('#health-degraded-count').textContent = String(counts.degraded);
  document.querySelector('#health-unavailable-count').textContent = String(counts.unavailable);
  document.querySelector('#health-last-checked').textContent = `上次检查：${healthTime(providerHealth.checked_at)}`;
  healthList.replaceChildren();

  let rendered = 0;
  for (const provider of providers) {
    const models = filteredHealthModels(provider);
    if ((provider.models || []).length && !models.length) continue;
    rendered++;
    const card = element('article', 'health-provider-card');
    const head = element('div', 'health-provider-head');
    const info = element('div');
    info.append(element('div', 'health-provider-name', provider.name || '服务商'));
    const meta = element('div', 'health-provider-meta');
    meta.append(
      element('span', '', `检查时间：${healthTime(provider.checked_at || providerHealth.checked_at)}`),
      element('span', '', `探测耗时：${healthLatency(provider.latency_ms)}`),
    );
    info.append(meta);
    if (provider.error) info.append(element('p', 'health-failure', provider.error));
    const status = healthStatus(provider.status);
    head.append(info, element('span', `health-badge ${status}`, healthStatusLabel(status)));
    card.append(head);

    const modelList = element('div', 'health-model-list');
    for (const model of models) {
      const modelStatus = healthStatus(model.status || provider.status);
      const row = element('div', 'health-model');
      const modelInfo = element('div', 'health-model-info');
      modelInfo.append(element('div', 'health-model-name', model.alias || model.id || '未知模型'));
      const detail = element('div', 'health-model-detail', `${healthStatusLabel(modelStatus)} · ${healthLatency(model.latency_ms)}`);
      if (model.error) {
        detail.textContent += ` · ${model.error}`;
        detail.title = model.error;
      }
      modelInfo.append(detail);

      const capabilityList = element('div', 'health-capabilities');
      const capabilities = healthCapabilities(model);
      for (const [key, label] of [['text', '文本'], ['vision', '图像'], ['tools', '工具调用']]) {
        if (capabilities[key]) capabilityList.append(element('span', 'health-capability', label));
      }

      const copy = element('button', 'health-copy', '复制请求');
      copy.type = 'button';
      copy.disabled = modelStatus === 'unavailable';
      copy.title = copy.disabled ? '此模型不可用' : '复制兼容 OpenAI 格式的请求';
      copy.addEventListener('click', () => copyHealthRequest(model, copy));
      row.append(modelInfo, capabilityList, copy);
      modelList.append(row);
    }
    if (!(provider.models || []).length) {
      modelList.append(element('p', 'health-empty', provider.error || '此服务商未返回模型。'));
    }
    card.append(modelList);
    healthList.append(card);
  }

  if (!rendered) {
    const empty = element('div', 'health-empty');
    const title = element('strong', '', providers.length ? '没有符合筛选条件的模型' : '尚未检查服务商');
    const hint = element('span', '', providers.length ? '请更换状态或能力筛选条件。' : '运行检查以查看已配置的服务商和模型。');
    empty.append(title, hint);
    healthList.append(empty);
  }
}

async function loadProviderHealth() {
  const result = await fetch('/dashboard/api/provider-health', { headers: { Accept: 'application/json' } });
  if (!result.ok) throw new Error(`读取服务商状态失败（${result.status}）`);
  renderProviderHealth(await result.json());
}

async function checkProviders() {
  healthRefresh.disabled = true;
  healthRefresh.textContent = '检查中…';
  healthMessage.classList.remove('error');
  healthMessage.textContent = '正在探测已配置的服务商…';
  try {
    const result = await fetch('/dashboard/api/provider-health/check', {
      method: 'POST',
      headers: { Accept: 'application/json' },
    });
    if (!result.ok) throw new Error(`检查服务商失败（${result.status}）`);
    renderProviderHealth(await result.json());
    healthMessage.textContent = '服务商检查完成。';
  } catch (error) {
    healthMessage.classList.add('error');
    healthMessage.textContent = error.message || '服务商检查失败。';
  } finally {
    healthRefresh.disabled = false;
    healthRefresh.innerHTML = '运行检查 <span aria-hidden="true">↻</span>';
  }
}

function formatTokens(usage) {
  if (!usage || typeof usage !== 'object') return '用量未知';
  const total = Number(usage.total_tokens);
  if (Number.isFinite(total)) return `${total.toLocaleString()} 合计`;
  const prompt = Number(usage.prompt_tokens);
  const completion = Number(usage.completion_tokens);
  const parts = [];
  if (Number.isFinite(prompt)) parts.push(`${prompt.toLocaleString()} 输入`);
  if (Number.isFinite(completion)) parts.push(`${completion.toLocaleString()} 输出`);
  return parts.length ? parts.join(' · ') : '用量未知';
}

function formatUsage(usage) {
  if (!usage || typeof usage !== 'object') return '';
  const fields = [
    ['prompt_tokens', '输入'],
    ['completion_tokens', '输出'],
    ['total_tokens', '合计'],
  ];
  const details = fields.flatMap(([key, label]) => {
    const value = usage[key];
    const count = Number(value);
    return value !== null && value !== undefined && value !== '' && Number.isFinite(count)
      ? [`${label} ${count.toLocaleString()}`]
      : [];
  });
  return details.length ? `${details.join(' · ')} 令牌` : '';
}

function formatElapsed(milliseconds) {
  const elapsed = Math.max(0, milliseconds);
  return elapsed < 1000 ? `${Math.round(elapsed).toLocaleString()} ms` : `${(elapsed / 1000).toFixed(2)} s`;
}

function curlCommand(request, payloadFile = '', provider = '') {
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
    ...(provider ? [`-H ${quote(`X-Router-Provider: ${provider}`)}`] : []),
    bodyArgument,
  ].join(` ${continuation}\n  `);
}

function connectionCheckCurlCommand(request) {
  const quote = (value) => `'${String(value).replaceAll("'", "'\\''")}'`;
  const endpoint = `${window.location.origin}/v1/chat/completions`;
  const continuation = String.fromCharCode(92);
  return [
    `curl -N -sS ${quote(endpoint)}`,
    `-H ${quote('Content-Type: application/json')}`,
    `-H ${quote('Accept: text/event-stream')}`,
    `-H ${quote('X-Gateway-Trial-Diagnostics: 1')}`,
    '-H "Authorization: Bearer ${GATEWAY_API_KEY}"',
    `--data-binary ${quote(JSON.stringify(request))}`,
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

async function generateRequestCurlCommand(request, signal) {
  const result = await fetch('/dashboard/api/request-curl', {
    method: 'POST',
    credentials: 'omit',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify(request),
    signal,
  });
  if (!result.ok) throw new Error(await responseError(result, '无法生成 cURL 命令'));
  const payload = await result.json();
  if (!payload || typeof payload.curl !== 'string' || !payload.curl) {
    throw new Error('网关返回的 cURL 命令格式无效。');
  }
  return payload.curl;
}

function invalidateRequestTemplateCurl() {
  requestTemplateCurlVersion++;
  requestTemplateCurlController?.abort();
  requestTemplateCurlController = null;
  requestTemplateViewCurl.disabled = !requestTemplateJSON.value.trim();
  requestTemplateCurl.hidden = true;
  requestTemplateCurlText.value = '';
  requestTemplateCopyCurl.disabled = true;
  requestTemplateCurlStatus.textContent = '';
  requestTemplateCurlStatus.classList.remove('error');
}

async function viewRequestTemplateCurl() {
  const version = requestTemplateCurlVersion + 1;
  invalidateRequestTemplateCurl();
  requestTemplateCurl.hidden = false;
  requestTemplateViewCurl.disabled = true;
  requestTemplateCurlStatus.textContent = '正在生成 cURL 命令…';

  let request;
  try {
    request = JSON.parse(requestTemplateJSON.value);
  } catch {
    requestTemplateCurlStatus.textContent = '请求内容必须是有效的 JSON。';
    requestTemplateCurlStatus.classList.add('error');
    requestTemplateViewCurl.disabled = !requestTemplateJSON.value.trim();
    return;
  }
  if (!request || typeof request !== 'object' || Array.isArray(request)) {
    requestTemplateCurlStatus.textContent = '请求内容必须是 JSON 对象。';
    requestTemplateCurlStatus.classList.add('error');
    requestTemplateViewCurl.disabled = !requestTemplateJSON.value.trim();
    return;
  }

  const controller = new AbortController();
  requestTemplateCurlController = controller;
  try {
    const command = await generateRequestCurlCommand(request, controller.signal);
    if (controller.signal.aborted || version !== requestTemplateCurlVersion) return;
    requestTemplateCurlText.value = command;
    requestTemplateCopyCurl.disabled = false;
    requestTemplateCurlStatus.textContent = 'cURL 命令已生成。';
  } catch (error) {
    if (!controller.signal.aborted && version === requestTemplateCurlVersion) {
      requestTemplateCurlStatus.textContent = error.message || '无法生成 cURL 命令。';
      requestTemplateCurlStatus.classList.add('error');
    }
  } finally {
    if (version === requestTemplateCurlVersion) {
      requestTemplateCurlController = null;
      requestTemplateViewCurl.disabled = !requestTemplateJSON.value.trim();
    }
  }
}

async function copyRequestTemplateCurl() {
  const command = requestTemplateCurlText.value;
  const version = requestTemplateCurlVersion;
  if (!command) return;
  if (await copyText(command)) {
    if (version === requestTemplateCurlVersion) requestTemplateCurlStatus.textContent = '已复制 cURL 命令。';
    return;
  }
  if (version !== requestTemplateCurlVersion) return;
  requestTemplateCurlText.focus();
  requestTemplateCurlText.select();
  requestTemplateCurlStatus.textContent = '无法自动复制；命令已选中，可手动复制。';
  requestTemplateCurlStatus.classList.add('error');
}

async function copyCurrentRequest() {
  const request = currentChatRequest();
  if (!request) return;
  const hasImage = Boolean(attachedImage);
  const copied = await copyText(curlCommand(request, hasImage ? 'playground-request.json' : ''));
  if (copied) {
    copyRequestButton.textContent = '已复制';
    setChatStatus(hasImage ? '已复制 curl 命令。运行前请先导出 playground-request.json。' : '已复制 curl 请求。');
    window.setTimeout(() => { copyRequestButton.textContent = '复制 curl 命令'; }, 1400);
  } else {
    setChatStatus('无法复制请求。', true);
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
  setChatStatus('已导出 playground-request.json。');
}

function currentRoutePreviewRequest() {
  if (routePreviewCompareProfiles.checked) {
    const models = [...new Set(routePreviewModelsInput.value
      .split(/[\n,]+/)
      .map((model) => model.trim())
      .filter(Boolean))];
    return models.length ? { models, compare_profiles: true } : null;
  }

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
  const compareProfiles = routePreviewCompareProfiles.checked;
  routePreviewModelField.hidden = compareProfiles;
  routePreviewModel.disabled = compareProfiles;
  routePreviewModel.required = !compareProfiles;
  routePreviewModelsField.hidden = !compareProfiles;
  routePreviewModelsInput.disabled = !compareProfiles;
  routePreviewModelsInput.required = compareProfiles;
  routePreviewProfile.disabled = compareProfiles;
  routePreviewProviderHelp().hidden = !compareProfiles;
  document.querySelector('#route-preview-profile-help').hidden = !compareProfiles;
  routePreviewMessage.required = !compareProfiles;
  document.querySelector('#route-preview-compare-help').hidden = !compareProfiles;

  const request = currentRoutePreviewRequest();
  updateRoutePreviewProviders();
  copyRoutePreviewButton.disabled = compareProfiles || request === null;
  routePreviewButton.disabled = request === null;
  routePreviewCurl.textContent = request
    ? compareProfiles ? '比较模式只检查路由策略，不会生成请求 curl。' : curlCommand(request, '', routePreviewProvider.value)
    : compareProfiles ? '请输入至少一个请求模型以比较路由策略。' : '请输入模型和示例消息以生成请求。';
  routePreviewResult.hidden = true;
  document.querySelector('#route-preview-comparisons-result').hidden = true;
}

function routePreviewProviderHelp() {
  return document.querySelector('#route-preview-provider-help');
}

function updateRoutePreviewProviders() {
  const model = routePreviewModel.value.trim();
  const previousProvider = routePreviewProvider.value;
  const providers = [...new Set(routePreviewModels
    .filter((option) => !model || option.alias === model)
    .map((option) => option.provider)
    .filter((provider) => typeof provider === 'string' && provider))];
  routePreviewProvider.replaceChildren(new Option('按路由配置选择', ''));
  for (const provider of providers) routePreviewProvider.add(new Option(provider, provider));
  routePreviewProvider.disabled = routePreviewCompareProfiles.checked || !model || providers.length === 0;
  if (providers.includes(previousProvider)) routePreviewProvider.value = previousProvider;
}

function endpointCheckProviderNames(additionalNames = []) {
  const names = [
    ...routePreviewModels.map((model) => model.provider),
    ...(providerHealth?.providers || []).map((provider) => provider.name),
    ...additionalNames,
  ];
  return [...new Set(names.filter((name) => typeof name === 'string' && name.trim()).map((name) => name.trim()))];
}

function syncEndpointCheckProviders(additionalNames = []) {
  const previousProvider = endpointCheckProvider.value;
  const providers = endpointCheckProviderNames(additionalNames);
  endpointCheckProvider.replaceChildren(new Option('全部目标', ''));
  for (const provider of providers) endpointCheckProvider.add(new Option(provider, provider));
  if (providers.includes(previousProvider)) endpointCheckProvider.value = previousProvider;
  endpointCheckProvider.disabled = endpointCheckBusy || providers.length === 0;
  endpointCheckButton.disabled = endpointCheckBusy || providers.length === 0;
  if (!endpointCheckBusy && !endpointCheckHasRun) {
    setEndpointCheckStatus(providers.length
      ? `已读取 ${providers.length} 个已配置服务商，可开始检查。`
      : '没有发现可检查的已配置服务商。');
  }
}

function setEndpointCheckStatus(message, isError = false) {
  endpointCheckStatus.textContent = message;
  endpointCheckStatus.classList.toggle('error', isError);
}

function endpointCheckStatusLabel(status) {
  if (status === 'success') return '可访问';
  if (status === 'unreachable') return '暂时不可达';
  if (status === 'config_error') return '配置错误';
  return '未知状态';
}

function renderEndpointCheckResult(result) {
  const status = ['success', 'unreachable', 'config_error'].includes(result.status) ? result.status : 'unknown';
  const card = element('article', `endpoint-check-card ${status}`);
  const heading = element('div', 'endpoint-check-card-heading');
  heading.append(
    element('h3', 'endpoint-check-name', result.name || '未命名目标'),
    element('span', `endpoint-check-badge ${status}`, endpointCheckStatusLabel(result.status)),
  );

  const details = element('dl', 'endpoint-check-details');
  details.append(
    element('dt', '', '检查耗时'),
    element('dd', '', `${Number.isFinite(result.duration_ms) ? result.duration_ms : 0} 毫秒`),
    element('dt', '', 'HTTP 状态码'),
    element('dd', '', Number.isFinite(result.status_code) && result.status_code > 0 ? `HTTP ${result.status_code}` : '未收到响应'),
  );
  card.append(heading, details, element('p', 'endpoint-check-reason', result.message || '没有提供原因说明。'));
  return card;
}

async function runEndpointCheck() {
  if (endpointCheckBusy) return;
  const provider = endpointCheckProvider.value;
  endpointCheckBusy = true;
  endpointCheckHasRun = true;
  endpointCheckProvider.disabled = true;
  endpointCheckButton.disabled = true;
  endpointCheckButton.querySelector('span').textContent = '检查中…';
  endpointCheckResults.replaceChildren();
  endpointCheckResults.hidden = true;
  setEndpointCheckStatus(provider ? `正在检查 ${provider}…` : '正在检查全部目标…');

  try {
    const result = await fetch('/dashboard/api/endpoint-check', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(provider ? { provider } : {}),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法检查路由目标'));
    const payload = await result.json();
    const results = Array.isArray(payload.results) ? payload.results : [];
    syncEndpointCheckProviders(results.map((entry) => entry.name));
    if (!results.length) {
      setEndpointCheckStatus('没有可检查的已配置服务商。');
      return;
    }
    for (const entry of results) endpointCheckResults.append(renderEndpointCheckResult(entry));
    endpointCheckResults.hidden = false;
    const successes = results.filter((entry) => entry.status === 'success').length;
    setEndpointCheckStatus(`检查完成：${results.length} 个目标，${successes} 个可访问。`);
  } catch (error) {
    setEndpointCheckStatus(error.message || '检查路由目标失败，请稍后重试。', true);
  } finally {
    endpointCheckBusy = false;
    endpointCheckButton.querySelector('span').textContent = endpointCheckHasRun ? '重新检查' : '检查连通性';
    syncEndpointCheckProviders();
  }
}

function setRoutePreviewStatus(message, isError = false) {
  routePreviewStatus.textContent = message;
  routePreviewStatus.classList.toggle('error', isError);
}

function renderRoutePreview(payload) {
  const matched = payload.matched !== false;
  const selected = payload.selected || {};
  document.querySelector('#route-preview-rule').textContent = matched
    ? payload.matched_rule || '直接选择模型'
    : '未匹配';
  document.querySelector('#route-preview-selected-wrap').hidden = !matched;
  document.querySelector('#route-preview-selected').textContent = matched
    ? `${selected.provider || '未知服务商'} / ${selected.model || '未知模型'}`
    : '';
  document.querySelector('#route-preview-upstream').textContent = matched && selected.upstream_model
    ? `上游模型：${selected.upstream_model}`
    : '';
  const reason = !matched && payload.unmatched_reason && typeof payload.unmatched_reason.message === 'string'
    ? payload.unmatched_reason.message.trim()
    : typeof payload.reason === 'string'
    ? payload.reason.trim()
    : payload.reason && typeof payload.reason === 'object'
      ? JSON.stringify(payload.reason)
      : '';
  document.querySelector('#route-preview-reason-label').textContent = matched ? '选择原因' : '未匹配原因';
  document.querySelector('#route-preview-reason').textContent = reason;
  document.querySelector('#route-preview-reason-wrap').hidden = !reason;

  const fallbackList = document.querySelector('#route-preview-fallback');
  fallbackList.replaceChildren();
  document.querySelector('#route-preview-fallback-wrap').hidden = !matched;
  if (matched) {
    for (const route of payload.fallback || []) {
      const item = element('li', '', `${route.provider} / ${route.model}`);
      if (route.upstream_model) item.append(element('span', 'route-preview-upstream', `上游模型：${route.upstream_model}`));
      fallbackList.append(item);
    }
    if (!fallbackList.childElementCount) {
      fallbackList.append(element('li', 'route-preview-no-fallback', '未配置备用路由'));
    }
  }
  routePreviewResult.hidden = false;
  return matched;
}

function routePreviewComparisonReason(comparison) {
  if (comparison.unmatched_reason && typeof comparison.unmatched_reason.message === 'string') {
    return comparison.unmatched_reason.message.trim();
  }
  if (typeof comparison.reason === 'string') return comparison.reason.trim();
  if (comparison.reason && typeof comparison.reason === 'object') return JSON.stringify(comparison.reason);
  return '';
}

function renderRoutePreviewComparison(comparison) {
  const matched = comparison.matched === true;
  const card = element('article', `route-preview-comparison ${matched ? 'matched' : 'unmatched'}`);
  const heading = element('h4', 'route-preview-comparison-profile', comparison.profile || '未命名策略');
  const status = element('span', 'route-preview-comparison-status', matched ? '已匹配' : '未匹配');
  card.append(heading, status);

  if (matched) {
    const selected = comparison.selected || {};
    card.append(element('p', 'route-preview-comparison-route', `${selected.provider || '未知服务商'} / ${selected.model || '未知模型'}`));
    if (selected.upstream_model) {
      card.append(element('p', 'route-preview-comparison-upstream', `上游模型：${selected.upstream_model}`));
    }
    if (comparison.matched_rule) {
      card.append(element('p', 'route-preview-comparison-detail', `匹配规则：${comparison.matched_rule}`));
    }
    if (Array.isArray(comparison.fallback) && comparison.fallback.length) {
      const fallbackLabel = element('p', 'route-preview-comparison-detail', '备用路由');
      const fallbackList = element('ol', 'route-preview-comparison-fallback');
      for (const route of comparison.fallback) {
        const item = element('li', '', `${route.provider || '未知服务商'} / ${route.model || '未知模型'}`);
        if (route.upstream_model) item.append(element('span', 'route-preview-upstream', `上游模型：${route.upstream_model}`));
        fallbackList.append(item);
      }
      card.append(fallbackLabel, fallbackList);
    }
  }

  const reason = routePreviewComparisonReason(comparison);
  if (reason) card.append(element('p', 'route-preview-comparison-reason', reason));
  return card;
}

function renderRoutePreviewComparisons(payload) {
  const result = document.querySelector('#route-preview-comparisons-result');
  const output = document.querySelector('#route-preview-comparisons');
  const groups = Array.isArray(payload.model_comparisons)
    ? payload.model_comparisons
    : Array.isArray(payload.requests)
      ? payload.requests
      : payload.requested_model
        ? [{ requested_model: payload.requested_model, comparisons: payload.comparisons }]
        : [];
  const comparisonCount = groups.reduce((count, group) => count + (Array.isArray(group.comparisons) ? group.comparisons.length : 0), 0);
  const matchedCount = groups.reduce((count, group) => count + (Array.isArray(group.comparisons)
    ? group.comparisons.filter((comparison) => comparison.matched === true).length
    : 0), 0);
  output.replaceChildren();

  if (comparisonCount === 0) {
    output.append(element('p', 'route-preview-comparison-empty', payload.message || '没有可显示的路由策略比较结果。'));
    result.hidden = false;
    return { comparisonCount, matchedCount };
  }

  for (const group of groups) {
    const comparisons = Array.isArray(group.comparisons) ? group.comparisons : [];
    if (!comparisons.length) continue;
    const groupSection = element('section', 'route-preview-comparison-group');
    groupSection.setAttribute('aria-label', `模型 ${group.requested_model || '未知'} 的路由策略比较`);
    groupSection.append(element('h3', 'route-preview-comparison-model', group.requested_model || '未知请求模型'));
    const policyResults = element('div', 'route-preview-comparison-policies');
    for (const comparison of comparisons) policyResults.append(renderRoutePreviewComparison(comparison));
    groupSection.append(policyResults);
    output.append(groupSection);
  }
  result.hidden = false;
  return { comparisonCount, matchedCount };
}

async function previewRoute(event) {
  event.preventDefault();
  const request = currentRoutePreviewRequest();
  if (!request) return;

  const compareProfiles = routePreviewCompareProfiles.checked;
  routePreviewButton.disabled = true;
  routePreviewResult.hidden = true;
  document.querySelector('#route-preview-comparisons-result').hidden = true;
  setRoutePreviewStatus(compareProfiles ? '正在比较路由策略…' : '正在检查当前路由配置…');
  try {
    const headers = { Accept: 'application/json', 'Content-Type': 'application/json' };
    if (!compareProfiles && routePreviewProvider.value) headers['X-Router-Provider'] = routePreviewProvider.value;
    const result = await fetch('/dashboard/api/route-preview', {
      method: 'POST',
      headers,
      body: JSON.stringify(request),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法预览路由'));
    const payload = await result.json();
    if (compareProfiles) {
      const { comparisonCount, matchedCount } = renderRoutePreviewComparisons(payload);
      setRoutePreviewStatus(payload.message
        || (comparisonCount === 0
          ? '没有可显示的路由策略比较结果。'
          : matchedCount === 0
            ? `已比较 ${comparisonCount} 个路由策略结果，但没有匹配的策略。`
            : `路由策略比较已完成：${matchedCount} 个匹配，${comparisonCount - matchedCount} 个未匹配；未联系服务商。`));
    } else {
      const matched = renderRoutePreview(payload);
      setRoutePreviewStatus(matched ? '路由预览已完成，未发送请求。' : '当前配置没有匹配的路由。');
    }
  } catch (error) {
    setRoutePreviewStatus(error.message || '无法预览路由。', true);
  } finally {
    routePreviewButton.disabled = currentRoutePreviewRequest() === null;
  }
}

async function copyRoutePreviewRequest() {
  if (routePreviewCompareProfiles.checked) return;
  const request = currentRoutePreviewRequest();
  if (!request) return;
  const copied = await copyText(curlCommand(request, '', routePreviewProvider.value));
  if (copied) {
    copyRoutePreviewButton.textContent = '已复制';
    window.setTimeout(() => { copyRoutePreviewButton.textContent = '复制 curl 命令'; }, 1400);
  } else {
    setRoutePreviewStatus('无法复制请求，请检查浏览器剪贴板权限。', true);
  }
}

async function loadRoutePreviewOptions() {
  try {
    const result = await fetch('/dashboard/api/route-preview', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`Route preview options returned ${result.status}`);
    const payload = await result.json();
    const models = Array.isArray(payload.models) ? payload.models : [];
    routePreviewModels = models;
    syncEndpointCheckProviders();
    const modelOptions = document.querySelector('#route-preview-models');
    modelOptions.replaceChildren();
    for (const model of models) {
      const option = element('option');
      option.value = model.alias;
      option.label = model.provider ? `${model.provider} · ${model.upstream_model || model.alias}` : model.alias;
      modelOptions.append(option);
    }

    const previousProfile = routePreviewProfile.value;
    routePreviewProfile.replaceChildren(new Option('直接选择模型', ''));
    for (const profile of Array.isArray(payload.profiles) ? payload.profiles : []) {
      routePreviewProfile.add(new Option(profile.name, profile.name));
    }
    if ([...routePreviewProfile.options].some((option) => option.value === previousProfile)) {
      routePreviewProfile.value = previousProfile;
    }
    updateRoutePreviewRequest();
  } catch (error) {
    setRoutePreviewStatus(error.message || '无法读取路由预览选项。', true);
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

function fallbackModelEntries() {
  const entries = new Map();
  for (const model of configuredModels) {
    if (typeof model.id !== 'string' || !model.id) continue;
    const entry = { alias: model.id, provider: typeof model.provider === 'string' ? model.provider : 'configured' };
    entries.set(JSON.stringify([entry.provider, entry.alias]), entry);
  }
  return [...entries.values()].sort((a, b) => a.provider.localeCompare(b.provider) || a.alias.localeCompare(b.alias));
}

function fallbackModelKey(model) {
  return JSON.stringify([model.provider, model.alias]);
}

function selectedFallbackPrimary() {
  return fallbackModelEntries().find((model) => fallbackModelKey(model) === fallbackPrimary.value) || null;
}

function currentFallbackDraft() {
  const primary = selectedFallbackPrimary();
  return primary ? (fallbackDrafts.get(fallbackModelKey(primary)) || []) : [];
}

function renderFallbackSettings() {
  const entries = fallbackModelEntries();
  const previous = fallbackPrimary.value;
  fallbackPrimary.replaceChildren();
  for (const model of entries) {
    const option = new Option(`${model.provider} · ${model.alias}`, fallbackModelKey(model));
    fallbackPrimary.add(option);
  }
  if (entries.some((model) => fallbackModelKey(model) === previous)) fallbackPrimary.value = previous;
  else if (entries.length) fallbackPrimary.value = fallbackModelKey(entries[0]);
  fallbackPrimary.disabled = entries.length === 0 || !fallbackSettingsLoaded;
  fallbackSaveButton.disabled = entries.length === 0 || !fallbackSettingsLoaded;

  const primary = selectedFallbackPrimary();
  if (!primary) {
    fallbackPrimary.add(new Option('暂无已配置模型', ''));
    fallbackAddModel.replaceChildren(new Option('请先配置模型', ''));
    fallbackAddModel.disabled = true;
    fallbackAddButton.disabled = true;
    fallbackOrder.replaceChildren(element('li', 'fallback-empty', '暂无已配置模型。'));
    fallbackSaveButton.disabled = true;
    return;
  }

  const selected = currentFallbackDraft();
  const aliasCounts = new Map();
  for (const model of entries) aliasCounts.set(model.alias, (aliasCounts.get(model.alias) || 0) + 1);
  const available = entries.filter((model) => model.alias !== primary.alias
    && aliasCounts.get(model.alias) === 1 && !selected.includes(model.alias));
  fallbackAddModel.replaceChildren();
  if (!available.length) fallbackAddModel.add(new Option('没有可添加的备用模型', ''));
  for (const model of available) fallbackAddModel.add(new Option(`${model.provider} · ${model.alias}`, model.alias));
  fallbackAddModel.disabled = !available.length || !fallbackSettingsLoaded;
  fallbackAddButton.disabled = !available.length || !fallbackSettingsLoaded;

  fallbackOrder.replaceChildren();
  if (!selected.length) {
    fallbackOrder.append(element('li', 'fallback-empty', '尚未设置备用模型。'));
  } else {
    selected.forEach((alias, index) => {
      const row = element('li');
      const target = entries.find((model) => model.alias === alias);
      row.append(element('span', 'fallback-model-name', target ? `${target.provider} · ${alias}` : alias));
      for (const [label, delta] of [['上移', -1], ['下移', 1]]) {
        const move = element('button', '', label);
        move.type = 'button';
        move.disabled = index + delta < 0 || index + delta >= selected.length || !fallbackSettingsLoaded;
        move.setAttribute('aria-label', `${label}备用模型 ${alias}`);
        move.addEventListener('click', () => {
          const reordered = [...currentFallbackDraft()];
          [reordered[index], reordered[index + delta]] = [reordered[index + delta], reordered[index]];
          fallbackDrafts.set(fallbackModelKey(primary), reordered);
          renderFallbackSettings();
        });
        row.append(move);
      }
      const remove = element('button', '', '移除');
      remove.type = 'button';
      remove.disabled = !fallbackSettingsLoaded;
      remove.setAttribute('aria-label', `移除备用模型 ${alias}`);
      remove.addEventListener('click', () => {
        fallbackDrafts.set(fallbackModelKey(primary), currentFallbackDraft().filter((item) => item !== alias));
        renderFallbackSettings();
      });
      row.append(remove);
      fallbackOrder.append(row);
    });
  }
}

function setFallbackStatus(message, isError = false) {
  fallbackStatus.textContent = message;
  fallbackStatus.classList.toggle('error', isError);
}

async function loadModelFallbacks() {
  fallbackSettingsLoaded = false;
  renderFallbackSettings();
  const result = await fetch('/dashboard/api/model-fallbacks', { headers: { Accept: 'application/json' } });
  if (!result.ok) throw new Error(await responseError(result, '读取故障切换设置失败'));
  const payload = await result.json();
  fallbackDrafts = new Map();
  for (const model of Array.isArray(payload.models) ? payload.models : []) {
    if (typeof model.alias !== 'string') continue;
    const primary = { alias: model.alias, provider: model.provider || 'configured' };
    const key = fallbackModelKey(primary);
    const fallbacks = Array.isArray(model.fallback_models) ? model.fallback_models.filter((alias) => typeof alias === 'string') : [];
    fallbackDrafts.set(key, [...fallbacks]);
  }
  fallbackSettingsLoaded = true;
  renderFallbackSettings();
  setFallbackStatus('已读取模型故障切换设置。');
}

async function saveModelFallbacks() {
  const primary = selectedFallbackPrimary();
  if (!fallbackSettingsLoaded || !primary) return;
  const fallbacks = currentFallbackDraft();
  fallbackSaveButton.disabled = true;
  setFallbackStatus(`正在保存 ${primary.alias} 的备用顺序…`);
  try {
    const result = await fetch('/dashboard/api/model-fallbacks', {
      method: 'PUT',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ model: primary.alias, provider: primary.provider, fallback_models: fallbacks }),
    });
    if (!result.ok) throw new Error(await responseError(result, '保存故障切换设置失败'));
    const payload = await result.json();
    const saved = payload.model || {};
    const savedPrimary = { alias: saved.alias || primary.alias, provider: saved.provider || primary.provider };
    const savedFallbacks = Array.isArray(saved.fallback_models) ? saved.fallback_models : fallbacks;
    fallbackDrafts.set(fallbackModelKey(savedPrimary), [...savedFallbacks]);
    renderFallbackSettings();
    setFallbackStatus(savedFallbacks.length
      ? `已保存 ${savedPrimary.alias} 的备用顺序：${savedFallbacks.join(' → ')}。`
      : `已清除 ${savedPrimary.alias} 的备用模型。`);
  } catch (error) {
    setFallbackStatus(error.message || '保存故障切换设置失败。', true);
  } finally {
    fallbackSaveButton.disabled = !fallbackModelEntries().length;
  }
}

function setFavoritesStatus(message, isError = false) {
  favoritesStatus.textContent = message;
  favoritesStatus.classList.toggle('error', isError);
}

function renderModelList() {
  const models = favoriteModelOptions.length
    ? favoriteModelOptions.filter((model) => !showingFavoriteModelsOnly || favoriteModels.includes(model.id))
    : chatModels.map((model) => ({ id: model.id, alias: model.id, provider: model.owned_by || '' }))
      .filter((model) => !showingFavoriteModelsOnly || favoriteModels.includes(model.id));
  modelCount.textContent = String(favoriteModelOptions.length || chatModels.length);
  modelList.replaceChildren();
  if (!models.length) {
    modelList.append(element('p', 'empty-state', showingFavoriteModelsOnly ? '尚未收藏可用模型。' : '尚未配置模型别名。'));
    return;
  }

  for (const model of models) {
    const row = element('div', 'model-row-item');
    const main = element('div', 'model-main');
    main.append(element('div', 'model-name', model.alias || model.id));
    const chatModel = chatModels.find((item) => item.id === model.alias);
    main.append(element('div', 'model-description', [model.upstream_model, chatModel && healthCapabilities(chatModel).vision ? '支持图片' : ''].filter(Boolean).join(' · ') || '已配置的别名'));
    const toggle = element('button', 'model-favorite-toggle', favoriteModels.includes(model.id) ? '★' : '☆');
    toggle.type = 'button';
    toggle.setAttribute('aria-pressed', String(favoriteModels.includes(model.id)));
    toggle.setAttribute('aria-label', `${favoriteModels.includes(model.id) ? '取消收藏' : '收藏'} ${model.provider ? `${model.provider} · ` : ''}${model.alias || model.id}`);
    toggle.title = favoriteModels.includes(model.id) ? '取消收藏' : '加入常用模型';
    toggle.disabled = favoriteMutationBusy || !favoriteModelOptions.length;
    toggle.addEventListener('click', () => toggleModelFavorite(model.id));
    row.append(main, element('span', 'model-provider', model.provider || ''), toggle);
    modelList.append(row);
  }
}

function updateModelHealthCheckControls() {
  const hasModel = chatModels.some((model) => model.id === modelHealthCheckModel.value);
  modelHealthCheckModel.disabled = modelHealthCheckBusy || chatModels.length === 0;
  modelHealthCheckButton.disabled = modelHealthCheckBusy || !hasModel;
  modelHealthCheckButton.querySelector('span').textContent = modelHealthCheckBusy ? '检查中…' : '检查连通性';
}

function setModelHealthCheckStatus(message, isError = false) {
  modelHealthCheckStatus.textContent = message;
  modelHealthCheckStatus.classList.toggle('error', isError);
}

function resetModelHealthCheckResult() {
  modelHealthCheckResult.hidden = true;
  modelHealthCheckResult.className = 'model-health-check-result';
  modelHealthCheckResultModel.textContent = '';
  modelHealthCheckResultBadge.textContent = '';
  modelHealthCheckResultBadge.className = 'model-health-check-badge';
  modelHealthCheckResultDuration.textContent = '';
  modelHealthCheckResultMessage.textContent = '';
}

function renderModelHealthCheckModels() {
  const previousModel = modelHealthCheckModel.value;
  const models = chatModels.map((model) => model.id);
  modelHealthCheckModel.replaceChildren();
  if (!models.length) {
    modelHealthCheckModel.add(new Option('暂无已配置模型', ''));
    setModelHealthCheckStatus('尚无可检查的模型别名。请先在网关中配置并启用模型，再刷新页面。', true);
    resetModelHealthCheckResult();
    updateModelHealthCheckControls();
    return;
  }

  for (const model of models) modelHealthCheckModel.add(new Option(model, model));
  if (models.includes(previousModel)) modelHealthCheckModel.value = previousModel;
  if (!models.includes(previousModel)) {
    resetModelHealthCheckResult();
    setModelHealthCheckStatus('选择模型后可进行轻量上游连通性检查。');
  }
  updateModelHealthCheckControls();
}

function modelHealthCheckOutcome(status) {
  if (status === 'unconfigured') {
    return {
      status: 'unconfigured',
      label: '尚未配置',
      message: '未找到已配置模型。请确认模型别名已启用，并刷新模型列表后重试。',
    };
  }
  if (status === 'healthy') {
    return {
      status: 'healthy',
      label: '连通正常',
      message: '服务商模型列表中发现此模型。轻量检查未调用聊天生成，完整生成情况仍需以实际请求为准。',
    };
  }
  if (status === 'degraded') {
    return {
      status: 'degraded',
      label: '响应较慢',
      message: '服务商模型列表中发现此模型，但上游响应较慢。轻量检查未调用聊天生成；若问题持续，请检查服务商端点或稍后重试。',
    };
  }
  if (status === 'unavailable') {
    return {
      status: 'unavailable',
      label: '暂不可用',
      message: '上游暂未确认该模型可用，可能是服务商端点不可达、模型未发布或配置不匹配。请核对模型配置，或稍后重试。',
    };
  }
  return {
    status: 'unknown',
    label: '结果未知',
    message: '网关未能确认该模型的连通状态。请检查网关版本与模型配置后重试。',
  };
}

function showModelHealthCheckResult(model, outcome, durationMS) {
  modelHealthCheckResult.className = `model-health-check-result ${outcome.status}`;
  modelHealthCheckResultModel.textContent = model;
  modelHealthCheckResultBadge.className = `model-health-check-badge ${outcome.status}`;
  modelHealthCheckResultBadge.textContent = outcome.label;
  modelHealthCheckResultDuration.textContent = Number.isFinite(durationMS) && durationMS >= 0
    ? `${Math.round(durationMS)} 毫秒`
    : '未执行';
  modelHealthCheckResultMessage.textContent = outcome.message;
  modelHealthCheckResult.hidden = false;
}

function modelHealthCheckHTTPFailure(status) {
  if (status === 400 || status === 404) {
    return '该模型可能已被移除或尚未配置。请刷新模型列表，并确认模型别名已启用。';
  }
  if (status === 401 || status === 403) {
    return '网关拒绝了此次检查。请确认当前页面已连接到正确的网关，并检查访问权限。';
  }
  if (status === 429) return '检查请求过于频繁，请稍后重试。';
  if (status >= 500) return '网关暂时无法完成检查。请确认网关运行正常后重试。';
  return `检查请求未成功（HTTP ${status}）。请检查模型配置后重试。`;
}

async function runModelHealthCheck() {
  if (modelHealthCheckBusy) return;
  const model = modelHealthCheckModel.value;
  if (!chatModels.some((entry) => entry.id === model)) {
    setModelHealthCheckStatus('请先选择当前已配置的模型别名。', true);
    return;
  }

  modelHealthCheckBusy = true;
  updateModelHealthCheckControls();
  resetModelHealthCheckResult();
  setModelHealthCheckStatus(`正在检查 ${model} 的上游连通性…`);
  const controller = new AbortController();
  const startedAt = performance.now();
  const timeoutID = window.setTimeout(() => controller.abort(), modelHealthCheckRequestTimeoutMS);
  try {
    const result = await fetch('/dashboard/api/model-health-check', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      signal: controller.signal,
      body: JSON.stringify({ model }),
    });
    const elapsedMS = performance.now() - startedAt;
    if (!result.ok) {
      const outcome = {
        status: 'unknown',
        label: '检查未完成',
        message: modelHealthCheckHTTPFailure(result.status),
      };
      showModelHealthCheckResult(model, outcome, elapsedMS);
      setModelHealthCheckStatus('模型连通性检查未完成，请查看下方建议。', true);
      return;
    }

    let payload;
    try {
      payload = await result.json();
    } catch {
      payload = null;
    }
    if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
      const outcome = {
        status: 'unknown',
        label: '结果未知',
        message: '网关返回的检查结果无法识别。请确认网关版本支持模型连通性检查后重试。',
      };
      showModelHealthCheckResult(model, outcome, performance.now() - startedAt);
      setModelHealthCheckStatus('模型连通性检查未完成，请查看下方建议。', true);
      return;
    }

    const outcome = modelHealthCheckOutcome(payload.status);
    const durationMS = outcome.status === 'unconfigured' ? undefined : payload.duration_ms;
    showModelHealthCheckResult(model, outcome, durationMS);
    const completed = outcome.status === 'healthy' || outcome.status === 'degraded';
    const statusMessage = completed
      ? '检查完成。'
      : outcome.status === 'unconfigured'
        ? '模型尚未配置，请查看下方建议。'
        : '检查未通过，请查看下方建议。';
    setModelHealthCheckStatus(statusMessage, !completed && outcome.status !== 'unconfigured');
  } catch {
    const timedOut = controller.signal.aborted;
    const outcome = {
      status: 'unknown',
      label: '检查未完成',
      message: timedOut
        ? '检查超时。请确认服务商端点可访问后稍后重试。'
        : '无法连接到网关检查接口。请确认网关正在运行，并检查当前页面的网络连接。',
    };
    showModelHealthCheckResult(model, outcome, performance.now() - startedAt);
    setModelHealthCheckStatus('模型连通性检查未完成，请查看下方建议。', true);
  } finally {
    window.clearTimeout(timeoutID);
    modelHealthCheckBusy = false;
    updateModelHealthCheckControls();
  }
}

function renderModelFavorites() {
  const selectedModel = favoriteModelSelect.value;
  const availableModels = favoriteModelOptions.filter((model) => favoriteModels.includes(model.id));
  modelFavoritesCount.textContent = String(favoriteModels.length);
  modelFavoritesList.replaceChildren();
  if (!favoriteModels.length) {
    modelFavoritesList.append(element('p', 'empty-state', '点击模型旁的星标，将它加入常用列表。'));
  } else {
    for (const modelID of favoriteModels) {
      const row = element('div', 'favorite-model-row');
      const model = favoriteModelOptions.find((option) => option.id === modelID);
      const name = element('span', 'favorite-model-name', model ? `${model.provider} · ${model.alias || model.name || model.id}` : modelID);
      name.title = model ? `${model.provider} · ${model.alias || model.name || model.id} → ${model.upstream_model}` : modelID;
      row.append(name);
      if (model) {
        row.append(element('span', 'favorite-model-state', '可用'));
      } else {
        row.append(element('span', 'favorite-model-state', '当前不可用'));
      }
      const remove = element('button', 'favorite-remove', '移除');
      remove.type = 'button';
      remove.disabled = favoriteMutationBusy;
      remove.setAttribute('aria-label', `取消收藏 ${modelID}`);
      remove.addEventListener('click', () => toggleModelFavorite(modelID));
      row.append(remove);
      modelFavoritesList.append(row);
    }
  }

  favoriteModelSelect.replaceChildren();
  if (!availableModels.length) {
    favoriteModelSelect.add(new Option(favoriteModels.length ? '没有可用的常用模型' : '请先收藏一个模型', ''));
    favoriteModelSelect.disabled = true;
    favoriteSendButton.disabled = true;
    return;
  }
  favoriteModelSelect.disabled = favoriteMutationBusy || favoriteRequestBusy;
  favoriteSendButton.disabled = favoriteMutationBusy || favoriteRequestBusy;
  for (const model of availableModels) favoriteModelSelect.add(new Option(`${model.provider} · ${model.alias || model.name || model.id}`, model.id));
  if (availableModels.some((model) => model.id === selectedModel)) favoriteModelSelect.value = selectedModel;
  else favoriteModelSelect.selectedIndex = 0;
}

async function loadFavoriteModelOptions() {
  try {
    const result = await fetch('/dashboard/api/model-compare/models', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取已配置模型'));
    const payload = await result.json();
    favoriteModelOptions = Array.isArray(payload.models) ? payload.models.filter((model) => model && typeof model.id === 'string') : [];
    renderModelList();
    renderModelFavorites();
  } catch (error) {
    setFavoritesStatus(error.message || '无法读取已配置模型。', true);
  }
}

async function loadModelFavorites() {
  try {
    const result = await fetch('/dashboard/api/model-favorites', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取常用模型'));
    const payload = await result.json();
    favoriteModels = Array.isArray(payload.models) ? [...new Set(payload.models.filter((model) => typeof model === 'string' && model.trim()).map((model) => model.trim()))] : [];
    renderModelList();
    renderModelFavorites();
  } catch (error) {
    setFavoritesStatus(error.message || '无法读取常用模型。', true);
  }
}

async function toggleModelFavorite(modelID) {
  if (favoriteMutationBusy) return;
  const previous = favoriteModels;
  favoriteModels = favoriteModels.includes(modelID)
    ? favoriteModels.filter((model) => model !== modelID)
    : [...favoriteModels, modelID].sort((left, right) => left.localeCompare(right));
  favoriteMutationBusy = true;
  renderModelList();
  renderModelFavorites();
  setFavoritesStatus('正在保存常用模型…');
  try {
    const result = await fetch('/dashboard/api/model-favorites', {
      method: 'PUT',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ models: favoriteModels }),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法保存常用模型'));
    const payload = await result.json();
    if (Array.isArray(payload.models)) favoriteModels = payload.models;
    setFavoritesStatus(favoriteModels.includes(modelID) ? '已加入常用模型。' : '已从常用模型中移除。');
  } catch (error) {
    favoriteModels = previous;
    setFavoritesStatus(error.message || '无法保存常用模型。', true);
  } finally {
    favoriteMutationBusy = false;
    renderModelList();
    renderModelFavorites();
  }
}

async function sendFavoriteQuestion(event) {
  event.preventDefault();
  const modelID = favoriteModelSelect.value;
  const prompt = favoritePrompt.value.trim();
  if (!modelID || !prompt || favoriteRequestBusy) return;

  const selectedModel = favoriteModelOptions.find((model) => model.id === modelID);
  const startedAt = performance.now();
  favoriteRequestBusy = true;
  renderModelFavorites();
  setFavoritesStatus('正在向所选模型发送真实请求…');
  favoritesResult.hidden = false;
  favoritesResultModel.textContent = selectedModel
    ? `${selectedModel.provider} · ${selectedModel.alias || selectedModel.name || selectedModel.id} → ${selectedModel.upstream_model}`
    : modelID;
  favoritesResultTime.textContent = '请求中…';
  favoritesError.hidden = true;
  favoritesError.textContent = '';
  favoritesAnswer.textContent = '';

  try {
    const response = await fetch('/dashboard/api/model-compare/run', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ model_id: modelID, prompt }),
    });
    const raw = await response.text();
    let payload = {};
    try { payload = raw ? JSON.parse(raw) : {}; } catch { /* Show the HTTP response text as the error detail. */ }
    const elapsedMS = Math.round(performance.now() - startedAt);
    const latencyMS = Number.isFinite(Number(payload.latency_ms)) ? Number(payload.latency_ms) : elapsedMS;
    favoritesResultModel.textContent = [payload.provider || selectedModel?.provider, payload.alias || selectedModel?.alias || selectedModel?.name, payload.upstream_model || selectedModel?.upstream_model]
      .filter(Boolean)
      .join(' · ');
    favoritesResultTime.textContent = `${latencyMS} 毫秒`;
    if (!response.ok || payload.error) {
      favoritesError.textContent = payload.error || raw || `网关返回 ${response.status}`;
      favoritesError.hidden = false;
      setFavoritesStatus('试问未成功，请查看错误详情。', true);
      return;
    }
    favoritesAnswer.textContent = payload.response || '模型返回了空回答。';
    setFavoritesStatus('试问已完成。');
  } catch (error) {
    favoritesResultTime.textContent = `${Math.round(performance.now() - startedAt)} 毫秒`;
    favoritesError.textContent = error.message || '请求失败。';
    favoritesError.hidden = false;
    setFavoritesStatus('试问未成功，请查看错误详情。', true);
  } finally {
    favoriteRequestBusy = false;
    renderModelFavorites();
  }
}

function renderModels(models) {
  const selectedModel = modelSelect.value;
  chatModels = models.filter((model) => typeof model.id === 'string' && model.id.length > 0);
  renderModelHealthCheckModels();
  modelCount.textContent = String(chatModels.length);
  renderRequestCurlModels();
  renderAudioSpeechModels(audioSpeechModel.value);
  renderAudioTranscriptionModels(audioTranscriptionModel.value);
  renderConversationModelOptions(activeConversation?.model || conversationModel.value);
  renderTemplateModelChoices(templateModel.value);
  renderBatchModelChoices();
  newChatButton.disabled = chatModels.length === 0;

  if (!chatModels.length) {
    renderChatModelOptions();
    modelList.replaceChildren(element('p', 'empty-state', '尚未配置模型别名。'));
    renderModelFavorites();
    renderPresetModelChoices();
    renderChatPresetOptions();
    updateCopyRequestButton();
    return;
  }

  renderChatModelOptions(selectedModel);
  renderChatPresetOptions();
  renderModelList();
  renderModelFavorites();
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

function renderRequestCurlModels() {
  const selectedModel = requestCurlModel.value;
  requestCurlModel.replaceChildren();
  if (!chatModels.length) {
    requestCurlModel.add(new Option('尚未配置模型别名', ''));
    invalidateRequestCurlExample();
    setRequestCurlStatus('尚未配置模型，无法生成代码示例。');
    return;
  }

  for (const model of chatModels) requestCurlModel.add(new Option(model.id, model.id));
  if (chatModels.some((model) => model.id === selectedModel)) requestCurlModel.value = selectedModel;
  if (selectedModel !== requestCurlModel.value) invalidateRequestCurlExample();
  if (!selectedModel) setRequestCurlStatus('填写用户消息后生成代码示例。');
}

function updateRequestCurlControls() {
  requestCurlModel.disabled = !requestCurlModel.value;
  requestCurlGenerate.disabled = requestCurlModel.disabled || Boolean(requestCurlController);
  requestCurlRun.disabled = requestCurlGenerate.disabled || !requestCurlRequest;
  requestCurlStop.hidden = !requestCurlRunning;
}

function setRequestCurlStatus(message, isError = false) {
  requestCurlStatus.textContent = message;
  requestCurlStatus.classList.toggle('error', isError);
}

function setRequestCurlResponseStatus(message, isError = false) {
  requestCurlResponseStatus.textContent = message;
  requestCurlResponseStatus.classList.toggle('error', isError);
}

function updateConnectionCheckControls() {
  connectionCheckModel.disabled = connectionCheckModelsLoading || connectionCheckBusy || connectionCheckModels.length === 0;
  connectionCheckLoadButton.disabled = connectionCheckModelsLoading || connectionCheckBusy;
  connectionCheckSendButton.disabled = connectionCheckModelsLoading || connectionCheckBusy
    || !connectionCheckModels.includes(connectionCheckModel.value)
    || !connectionCheckMessage.value.trim();
  connectionCheckMessage.disabled = connectionCheckBusy;
  connectionCheckRetryButton.disabled = connectionCheckBusy || !connectionCheckMessage.value.trim()
    || !connectionCheckModels.includes(connectionCheckModel.value);
}

function setConnectionCheckStatus(message, isError = false) {
  connectionCheckStatus.textContent = message;
  connectionCheckStatus.classList.toggle('error', isError);
}

function connectionCheckModelsFailure(status) {
  if (status === 401 || status === 403) {
    return `读取模型列表被拒绝（HTTP ${status}）。请检查网关访问权限，并确认当前页面连接到正确的网关。`;
  }
  if (status === 404) return '找不到模型列表接口（HTTP 404）。请确认当前服务地址和网关版本。';
  if (status === 429) return '读取模型列表受到限流（HTTP 429）。请稍后重试，避免连续刷新。';
  if (status === 408 || status === 504) return `读取模型列表超时（HTTP ${status}）。请检查网关状态后重试。`;
  if (status >= 500) return `网关读取模型列表时发生错误（HTTP ${status}）。请检查网关状态后重试。`;
  return `读取模型列表失败（HTTP ${status}）。请检查网关状态后重试。`;
}

function connectionCheckChatFailure(status) {
  if (status === 400) return '网关或上游拒绝了试聊请求（HTTP 400）。请确认所选模型支持聊天补全。';
  if (status === 401 || status === 403) {
    return `试聊请求被拒绝（HTTP ${status}）。请检查网关访问权限和服务商配置，不要在页面中填写服务商密钥。`;
  }
  if (status === 404) return '找不到聊天接口或所选模型（HTTP 404）。请检查模型是否已启用，或改选其他模型。';
  if (status === 408 || status === 504) return `试聊请求超时（HTTP ${status}）。请检查服务商状态后重新发送。`;
  if (status === 429) return '试聊请求受到限流或额度限制（HTTP 429）。请检查网关或服务商额度后再试。';
  if (status >= 500) return `网关或上游服务发生错误（HTTP ${status}）。请检查服务商状态及网关日志后重试。`;
  return `试聊请求失败（HTTP ${status}）。请检查网关状态和模型配置后重新发送。`;
}

function connectionCheckStreamFailure(error, controller, responseReceived, receivedText) {
  if (controller.signal.aborted) {
    return receivedText
      ? '试聊请求超时（65 秒），已保留已收到的回答。请检查服务商状态后重新发送。'
      : '试聊请求超时（65 秒）。请检查服务商状态后重新发送。';
  }
  if (error.name === 'SyntaxError' || error.message === '网关返回的流式响应格式无效。') {
    return '网关返回的流式响应格式无效。请检查网关或上游服务后重新发送。';
  }
  if (error instanceof TypeError) {
    if (responseReceived) {
      return receivedText
        ? '读取模型响应流时连接中断，已保留已收到的回答。请检查网络后重新发送。'
        : '读取模型响应流时连接中断。请检查网络后重新发送。';
    }
    return '无法连接到网关聊天接口。请确认网关正在运行，并检查当前页面的网络连接后重新发送。';
  }
  if (error.message === '模型没有返回流式响应。') {
    return '网关没有返回模型响应数据流。请检查网关或上游服务后重新发送。';
  }
  if (error.message === '模型生成过程中返回错误。') {
    return '模型在生成回答时返回错误。请检查服务商状态及网关日志后重新发送。';
  }
  return '试聊过程中发生错误。请检查网关或上游服务后重新发送。';
}

function readTrialRouteDetails(result) {
  const encoded = result.headers.get('X-Gateway-Trial-Route-Details');
  if (!encoded) return null;
  try {
    const base64 = encoded.replace(/-/g, '+').replace(/_/g, '/');
    const binary = atob(base64 + '='.repeat((4 - base64.length % 4) % 4));
    const bytes = Uint8Array.from(binary, (character) => character.charCodeAt(0));
    const attempts = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes));
    if (!Array.isArray(attempts) || attempts.length === 0) return null;
    return attempts.map((attempt) => {
      if (!attempt || typeof attempt !== 'object' || Array.isArray(attempt)
        || !Number.isFinite(attempt.attempt) || attempt.attempt < 1
        || typeof attempt.model !== 'string'
        || typeof attempt.upstream !== 'string'
        || (attempt.upstream_model !== undefined && typeof attempt.upstream_model !== 'string')
        || !Number.isFinite(attempt.duration_ms) || attempt.duration_ms < 0
        || typeof attempt.result !== 'string'
        || (attempt.status_code !== undefined && !Number.isFinite(attempt.status_code))) {
        throw new Error('Invalid trial route details');
      }
      return attempt;
    });
  } catch {
    return null;
  }
}

function readRequestCurlRouteMetadata(result) {
  return {
    model: result.headers.get('X-LLM-Router-Model') || '',
    provider: result.headers.get('X-LLM-Router-Provider') || '',
    upstreamModel: result.headers.get('X-LLM-Router-Upstream-Model') || '',
    attempts: readTrialRouteDetails(result),
  };
}

function formatRequestCurlResponseMeta(replayed, route, elapsed, requestedModel, streaming = false) {
  const details = [
    replayed?.model ? `响应模型：${replayed.model}` : '',
    `请求模型：${requestedModel}`,
    route?.model ? `路由模型：${route.model}` : '',
    route?.provider ? `服务商：${route.provider}` : '',
    route?.upstreamModel ? `上游模型：${route.upstreamModel}` : '',
    formatUsage(replayed?.usage),
    `本次请求总耗时：${formatElapsed(elapsed)}`,
  ].filter(Boolean);
  if (route?.attempts?.length) {
    const outcomes = route.attempts.map((attempt) => {
      const labels = { success: '成功', succeeded: '成功', streaming: '流式连接已建立', failure: '失败', failed: '失败', error: '失败' };
      const resultLabel = labels[attempt.result.toLowerCase()] || attempt.result;
      const upstream = attempt.upstream_model ? ` / ${attempt.upstream_model}` : '';
      const statusCode = Number.isFinite(attempt.status_code) ? `，HTTP ${attempt.status_code}` : '';
      return `第 ${attempt.attempt} 次：${attempt.model} → ${attempt.upstream}${upstream}（${resultLabel}${statusCode}，${attempt.duration_ms} 毫秒）`;
    });
    const snapshotLabel = streaming && route.attempts.some((attempt) => attempt.result.toLowerCase() === 'streaming')
      ? '（响应开始时记录，不代表回答已完成）' : '';
    details.push(`路由尝试${snapshotLabel}：${outcomes.join('；')}`);
  }
  return details.join('\n');
}

function renderTrialRouteDetails(result) {
  connectionCheckRouteDetails.hidden = true;
  connectionCheckRouteSummary.textContent = '';
  connectionCheckRouteAttempts.replaceChildren();
  const attempts = readTrialRouteDetails(result);
  if (!attempts) return false;

  connectionCheckRouteSummary.textContent = attempts.length === 1
    ? '本次请求仅尝试了 1 个上游，未尝试其他上游。'
    : `本次请求按以下顺序尝试了 ${attempts.length} 个上游。`;
  if (attempts.some((attempt) => attempt.result.toLowerCase() === 'streaming')) {
    connectionCheckRouteSummary.textContent += '流式连接的结果与耗时记录于响应开始时，不代表回答已完成。';
  }
  for (const attempt of attempts) {
    const item = document.createElement('li');
    const heading = document.createElement('strong');
    heading.textContent = `第 ${attempt.attempt} 次 · ${attempt.model || '未提供模型名'}`;
    const upstream = document.createElement('span');
    upstream.textContent = `上游：${attempt.upstream || '未提供上游名称'}${attempt.upstream_model ? ` · 上游模型：${attempt.upstream_model}` : ''}`;
    const outcome = document.createElement('span');
    const knownResults = { success: '成功', succeeded: '成功', streaming: '流式连接已建立', failure: '失败', failed: '失败', error: '失败' };
    const resultLabel = knownResults[attempt.result.toLowerCase()] || attempt.result;
    outcome.textContent = `结果：${resultLabel}${Number.isFinite(attempt.status_code) ? `（HTTP ${attempt.status_code}）` : ''} · 耗时：${attempt.duration_ms} 毫秒`;
    item.append(heading, upstream, outcome);
    connectionCheckRouteAttempts.append(item);
  }
  connectionCheckRouteDetails.hidden = false;
  connectionCheckResult.hidden = false;
  return true;
}

function resetConnectionCheckResult() {
  connectionCheckResult.hidden = true;
  connectionCheckCurlButton.hidden = true;
  connectionCheckCurlStatus.textContent = '';
  connectionCheckRequest = null;
  connectionCheckRetryButton.hidden = true;
  connectionCheckPrompt.textContent = '';
  connectionCheckResponse.textContent = '';
  connectionCheckIncomplete.hidden = true;
  connectionCheckError.hidden = true;
  connectionCheckError.textContent = '';
  connectionCheckRouteDetails.hidden = true;
  connectionCheckRouteSummary.textContent = '';
  connectionCheckRouteAttempts.replaceChildren();
}

async function copyConnectionCheckCurl() {
  if (!connectionCheckRequest) return;
  const request = connectionCheckRequest;
  const copied = await copyText(connectionCheckCurlCommand(request));
  if (connectionCheckRequest !== request) return;
  connectionCheckCurlStatus.textContent = copied
    ? '已复制。GATEWAY_API_KEY 是网关客户端标识，不是上游服务商密钥。'
    : '复制失败，请检查浏览器剪贴板权限。';
}

async function loadConnectionCheckModels() {
  if (connectionCheckModelsLoading || connectionCheckBusy) return;
  connectionCheckModelsLoading = true;
  updateConnectionCheckControls();
  setConnectionCheckStatus('正在读取网关模型列表…');
  resetConnectionCheckResult();
  const controller = new AbortController();
  const timeoutID = window.setTimeout(() => controller.abort(), connectionCheckRequestTimeoutMS);
  try {
    const result = await fetch('/v1/models', {
      headers: { Accept: 'application/json' },
      signal: controller.signal,
    });
    if (!result.ok) {
      connectionCheckModels = [];
      connectionCheckModel.replaceChildren(new Option('无法读取模型列表', ''));
      setConnectionCheckStatus(connectionCheckModelsFailure(result.status), true);
      return;
    }
    let payload;
    try {
      payload = await result.json();
    } catch {
      connectionCheckModels = [];
      connectionCheckModel.replaceChildren(new Option('模型列表格式异常', ''));
      setConnectionCheckStatus('网关返回的模型列表不是有效 JSON。请检查网关版本后重试。', true);
      return;
    }
    if (!payload || !Array.isArray(payload.data)) {
      connectionCheckModels = [];
      connectionCheckModel.replaceChildren(new Option('模型列表格式异常', ''));
      setConnectionCheckStatus('网关返回的模型列表格式异常。请检查网关版本后重试。', true);
      return;
    }
    const previousModel = connectionCheckModel.value;
    connectionCheckModels = [...new Set(payload.data.flatMap((model) => {
      const id = typeof model?.id === 'string' ? model.id.trim() : '';
      return id ? [id] : [];
    }))];
    connectionCheckModel.replaceChildren();
    if (!connectionCheckModels.length) {
      connectionCheckModel.add(new Option('暂无可用模型', ''));
      setConnectionCheckStatus('模型列表接口可访问，但没有可用模型别名。请先在网关配置中添加并启用服务商模型。', true);
      return;
    }
    for (const model of connectionCheckModels) connectionCheckModel.add(new Option(model, model));
    if (connectionCheckModels.includes(previousModel)) connectionCheckModel.value = previousModel;
    setConnectionCheckStatus(`已读取 ${connectionCheckModels.length} 个模型别名；选择模型并输入消息后可开始真实试聊。`);
  } catch {
    connectionCheckModels = [];
    connectionCheckModel.replaceChildren(new Option('无法读取模型列表', ''));
    const message = controller.signal.aborted
      ? '读取模型列表超时（65 秒）。请检查网关状态后重试。'
      : '无法连接到网关模型列表接口。请确认网关正在运行，并检查当前页面的网络连接后重试。';
    setConnectionCheckStatus(message, true);
  } finally {
    window.clearTimeout(timeoutID);
    connectionCheckModelsLoading = false;
    updateConnectionCheckControls();
  }
}

async function runConnectionCheck() {
  if (connectionCheckBusy || connectionCheckModelsLoading) return;
  const model = connectionCheckModel.value;
  const message = connectionCheckMessage.value.trim();
  if (!connectionCheckModels.includes(model)) {
    setConnectionCheckStatus('请先读取模型列表并选择一个可用模型。', true);
    return;
  }
  if (!message) {
    setConnectionCheckStatus('请输入一条消息后再发送。', true);
    connectionCheckMessage.focus();
    return;
  }
  connectionCheckBusy = true;
  updateConnectionCheckControls();
  resetConnectionCheckResult();
  const request = {
    model,
    messages: [{ role: 'user', content: message }],
    stream: true,
  };
  connectionCheckRequest = request;
  connectionCheckPrompt.textContent = message;
  connectionCheckResult.hidden = false;
  setConnectionCheckStatus('正在等待模型响应…');
  const controller = new AbortController();
  const timeoutID = window.setTimeout(() => controller.abort(), connectionCheckRequestTimeoutMS);
  let receivedDone = false;
  let receivedText = false;
  let responseReceived = false;
  let failed = false;
  const startedAt = performance.now();
  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'X-Gateway-Trial-Diagnostics': '1',
      },
      signal: controller.signal,
      body: JSON.stringify(request),
    });
    responseReceived = true;
    renderTrialRouteDetails(result);
    if (!result.ok) {
      failed = true;
      setConnectionCheckStatus(connectionCheckChatFailure(result.status), true);
      connectionCheckError.textContent = connectionCheckChatFailure(result.status);
      connectionCheckError.hidden = false;
      return;
    }
    if (!result.headers.get('Content-Type')?.toLowerCase().includes('text/event-stream')) {
      throw new Error('网关返回的流式响应格式无效。');
    }
    if (!result.body) throw new Error('模型没有返回流式响应。');
    const reader = result.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    const consumeEvent = (rawEvent) => {
      const event = parseSSEEvent(rawEvent);
      if (!event) return;
      if (event.done) {
        receivedDone = true;
        return;
      }
      const chunk = event.chunk;
      if (chunk?.error) throw new Error('模型生成过程中返回错误。');
      const delta = responseContent(chunk.choices?.[0]?.delta?.content);
      if (delta) {
        connectionCheckResponse.append(document.createTextNode(delta));
        receivedText = true;
      }
    };
    while (!receivedDone) {
      const { value, done } = await reader.read();
      buffer = (buffer + decoder.decode(value || new Uint8Array(), { stream: !done })).replace(/\r\n/g, '\n');
      let boundary;
      while ((boundary = buffer.indexOf('\n\n')) !== -1) {
        const rawEvent = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        consumeEvent(rawEvent);
        if (receivedDone) break;
      }
      if (done) break;
    }
    if (!receivedDone && buffer.trim()) consumeEvent(buffer);
    if (receivedDone) {
      setConnectionCheckStatus(receivedText ? '回答完成。' : '回答完成，模型未返回文本内容。');
    } else {
      failed = true;
      const errorMessage = '流式响应结束但未收到 [DONE]，回答可能不完整。';
      setConnectionCheckStatus(errorMessage, true);
      connectionCheckError.textContent = errorMessage;
      connectionCheckError.hidden = false;
    }
  } catch (error) {
    failed = true;
    const errorMessage = connectionCheckStreamFailure(error, controller, responseReceived, receivedText);
    setConnectionCheckStatus(errorMessage, true);
    connectionCheckError.textContent = errorMessage;
    connectionCheckError.hidden = false;
  } finally {
    window.clearTimeout(timeoutID);
    connectionCheckStatus.textContent += ` 本次请求总耗时：${Math.max(0, Math.round(performance.now() - startedAt))} 毫秒（发送至完成或失败）。`;
    connectionCheckBusy = false;
    connectionCheckIncomplete.hidden = !failed;
    connectionCheckCurlButton.hidden = !failed || !connectionCheckRequest;
    connectionCheckRetryButton.hidden = !failed;
    updateConnectionCheckControls();
  }
}

function invalidateRequestCurlExample() {
  const hadExample = requestCurlRequest || requestCurlController;
  requestCurlController?.abort();
  requestCurlController = null;
  requestCurlRunning = false;
  requestCurlRequest = null;
  requestCurlExamples = { curl: '', python: '', javascript: '' };
  requestCurlResult.hidden = true;
  requestCurlResponse.hidden = true;
  requestCurlCode.textContent = '';
  requestCurlResponseCode.textContent = '';
  requestCurlResponseMeta.textContent = '';
  requestCurlCopy.disabled = true;
  updateRequestCurlControls();
  if (hadExample) setRequestCurlStatus('请求参数已更改，请重新生成示例。');
  setRequestCurlResponseStatus('');
}

function renderRequestCurlExample(language = requestCurlLanguage) {
  requestCurlLanguage = requestCurlExamples[language] === undefined ? 'curl' : language;
  const activeTab = requestCurlTabs.find((tab) => tab.dataset.requestCurlLanguage === requestCurlLanguage);
  for (const tab of requestCurlTabs) {
    const active = tab === activeTab;
    tab.classList.toggle('active', active);
    tab.setAttribute('aria-selected', String(active));
    tab.tabIndex = active ? 0 : -1;
  }

  requestCurlCode.textContent = requestCurlExamples[requestCurlLanguage] || '';
  requestCurlCode.parentElement.setAttribute('aria-labelledby', activeTab?.id || 'request-curl-tab-curl');
  requestCurlCopy.disabled = !requestCurlCode.textContent;
}

async function generateRequestCurlExamples(event) {
  event.preventDefault();
  if (requestCurlController || !requestCurlForm.reportValidity()) return;
  if (!requestCurlModel.value) {
    setRequestCurlStatus('请选择已配置的模型。', true);
    return;
  }

  const message = requestCurlMessage.value;
  const system = requestCurlSystem.value;
  if (!message.trim()) {
    requestCurlMessage.setCustomValidity('请输入用户消息。');
    requestCurlMessage.reportValidity();
    requestCurlMessage.setCustomValidity('');
    return;
  }

  const messages = [];
  if (system.trim()) messages.push({ role: 'system', content: system });
  messages.push({ role: 'user', content: message });
  const request = {
    model: requestCurlModel.value,
    messages,
    temperature: Number(requestCurlTemperature.value),
    max_tokens: Number(requestCurlMaxTokens.value),
    stream: requestCurlStream.checked,
  };

  invalidateRequestCurlExample();
  const controller = new AbortController();
  requestCurlController = controller;
  updateRequestCurlControls();
  setRequestCurlStatus('正在生成代码示例…');
  try {
    const result = await fetch('/dashboard/api/request-curl', {
      method: 'POST',
      credentials: 'omit',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(request),
      signal: controller.signal,
    });
    if (!result.ok) throw new Error(await responseError(result, '无法生成请求示例'));
    const examples = await result.json();
    if (controller.signal.aborted) return;
    if (!examples || !['curl', 'python', 'javascript'].every((key) => typeof examples[key] === 'string')) {
      throw new Error('网关返回的代码示例格式无效。');
    }
    requestCurlExamples = examples;
    requestCurlRequest = request;
    renderRequestCurlExample();
    requestCurlResult.hidden = false;
    setRequestCurlStatus('代码示例已生成；试运行会向当前网关发送真实请求。');
  } catch (error) {
    if (!controller.signal.aborted) setRequestCurlStatus(error.message || '无法生成请求示例。', true);
  } finally {
    if (!controller.signal.aborted) {
      requestCurlController = null;
      updateRequestCurlControls();
    }
  }
}

async function runRequestCurlExample() {
  if (!requestCurlRequest || requestCurlController) return;
  const request = requestCurlRequest;
  const controller = new AbortController();
  requestCurlController = controller;
  requestCurlRunning = true;
  updateRequestCurlControls();
  requestCurlResponse.hidden = false;
  requestCurlResponseCode.textContent = '';
  requestCurlResponseMeta.textContent = '';
  setRequestCurlResponseStatus('正在向当前网关发送真实请求…');
  const started = performance.now();
  let route = null;
  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: request.stream ? 'text/event-stream' : 'application/json',
        'X-Gateway-Trial-Diagnostics': '1',
      },
      body: JSON.stringify(request),
      signal: controller.signal,
    });
    route = readRequestCurlRouteMetadata(result);
    const replayed = await replayResponse(result, request.stream, (content) => {
      if (requestCurlController === controller && !controller.signal.aborted) requestCurlResponseCode.append(content);
    });
    if (requestCurlController !== controller) return;
    requestCurlResponseCode.textContent = replayed.content || '（模型未返回文本内容）';
    const incomplete = request.stream && !replayed.complete;
    requestCurlResponseMeta.textContent = formatRequestCurlResponseMeta(
      replayed,
      route,
      performance.now() - started,
      request.model,
      request.stream,
    );
    if (incomplete) {
      setRequestCurlResponseStatus('流式响应未收到 [DONE] 结束标记，内容可能不完整。', true);
      setRequestCurlStatus('试运行未能确认流式响应完成。', true);
      return;
    }
    setRequestCurlResponseStatus('请求成功。');
    setRequestCurlStatus('试运行已完成。');
  } catch (error) {
    if (requestCurlController !== controller) return;
    const replayed = error.partialReplay || null;
    if (replayed?.content) requestCurlResponseCode.textContent = replayed.content;
    requestCurlResponseMeta.textContent = formatRequestCurlResponseMeta(
      replayed,
      route,
      performance.now() - started,
      request.model,
      request.stream,
    );
    const message = controller.signal.aborted
      ? (replayed?.content ? '试运行已停止；已收到的文本已保留，响应未完成。' : '试运行已停止，响应未完成。')
      : replayed
        ? (replayed.content ? '流式响应中断，已收到的文本已保留，但回答未完成。' : '流式响应中断，回答未完成。')
        : error.message || '试运行请求失败。';
    setRequestCurlResponseStatus(message, true);
    setRequestCurlStatus(controller.signal.aborted
      ? '试运行已停止，响应未完成。'
      : replayed ? '试运行流式响应不完整。' : '试运行失败。', true);
  } finally {
    if (requestCurlController === controller) {
      requestCurlController = null;
      requestCurlRunning = false;
      updateRequestCurlControls();
    }
  }
}

function selectRequestCurlLanguage(language, focusTab = false) {
  if (!requestCurlTabs.some((tab) => tab.dataset.requestCurlLanguage === language)) return;
  renderRequestCurlExample(language);
  if (focusTab) requestCurlTabs.find((tab) => tab.dataset.requestCurlLanguage === language)?.focus();
}

async function copyRequestCurlExample() {
  const text = requestCurlExamples[requestCurlLanguage];
  if (!text) return;
  const copied = await copyText(text);
  if (copied) setRequestCurlStatus('代码已复制。');
  else setRequestCurlStatus('无法复制代码。', true);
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
  audioTranscriptionFileName.textContent = file?.name || '尚未选择录音';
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
    batchModelSelect.add(new Option('尚未配置模型', ''));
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
  presetNoModelsMessage.hidden = providers.length > 0;
  if (!providers.length) {
    presetProviderSelect.add(new Option('尚未配置服务商', ''));
    presetProviderSelect.disabled = true;
    presetModelSelect.replaceChildren(new Option('尚未配置模型', ''));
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
  const preset = modelPresets.find((item) => item.name === name);
  return curlCommand({
    model: name,
    ...(preset ? { temperature: preset.temperature, max_tokens: preset.max_tokens } : {}),
    messages: [{ role: 'user', content: '你好！' }],
  });
}

function setPresetMessage(message, isError = false) {
  presetMessage.textContent = message;
  presetMessage.classList.toggle('error', isError);
}

function setModelAliasMessage(message, isError = false) {
  modelAliasMessage.textContent = message;
  modelAliasMessage.classList.toggle('error', isError);
}

function renderModelAliasTargets(selectedProvider = '', selectedModelAlias = '') {
  modelAliasNoModelsMessage.hidden = modelAliasTargets.length > 0;
  modelAliasTargetSelect.replaceChildren();
  if (!modelAliasTargets.length) {
    modelAliasTargetSelect.add(new Option('尚未配置模型', ''));
    modelAliasTargetSelect.disabled = true;
    modelAliasSaveButton.disabled = true;
    return;
  }

  modelAliasTargetSelect.disabled = false;
  modelAliasTargets.forEach((target, index) => {
    const label = `${target.provider} / ${target.alias} → ${target.upstream_model}`;
    modelAliasTargetSelect.add(new Option(label, String(index)));
  });
  const selectedIndex = modelAliasTargets.findIndex((target) =>
    target.provider === selectedProvider && target.alias === selectedModelAlias);
  modelAliasTargetSelect.value = String(selectedIndex >= 0 ? selectedIndex : 0);
  modelAliasSaveButton.disabled = false;
}

function resetModelAliasForm() {
  editingModelAlias = null;
  modelAliasForm.reset();
  modelAliasEnabledInput.checked = true;
  modelAliasFormTitle.textContent = '新建别名';
  modelAliasSaveButton.querySelector('span').textContent = '新建别名';
  modelAliasCancelButton.hidden = true;
  renderModelAliasTargets();
}

function editModelAlias(alias) {
  editingModelAlias = alias.name;
  modelAliasNameInput.value = alias.name;
  modelAliasEnabledInput.checked = alias.enabled;
  renderModelAliasTargets(alias.provider, alias.model_alias);
  modelAliasFormTitle.textContent = `编辑：${alias.name}`;
  modelAliasSaveButton.querySelector('span').textContent = '保存修改';
  modelAliasCancelButton.hidden = false;
  modelAliasNameInput.focus();
  setModelAliasMessage(`正在编辑“${alias.name}”。`);
}

function renderModelAliases(aliases) {
  modelAliases = Array.isArray(aliases) ? aliases : [];
  modelAliasCount.textContent = String(modelAliases.length);
  modelAliasList.replaceChildren();
  if (!modelAliases.length) {
    modelAliasList.append(element('p', 'empty-state', '还没有模型别名。填写左侧表单，为已配置模型创建易记名称。'));
    return;
  }

  for (const alias of modelAliases) {
    const card = element('article', 'alias-card');
    const heading = element('div', 'alias-card-heading');
    const identity = element('div', 'alias-identity');
    identity.append(element('h4', 'alias-name', alias.name));
    identity.append(element('span', `alias-status${alias.enabled ? '' : ' disabled'}`, alias.enabled ? '已启用' : '已停用'));
    heading.append(identity);

    const target = modelAliasTargets.find((item) => item.provider === alias.provider && item.alias === alias.model_alias);
    const routing = element('div', 'alias-routing');
    routing.append(element('span', 'alias-detail-label', '服务商'));
    routing.append(element('code', 'alias-target-value', alias.provider || '—'));
    routing.append(element('span', 'alias-detail-label', '配置模型别名'));
    routing.append(element('code', 'alias-target-value', alias.model_alias || '—'));
    routing.append(element('span', 'alias-detail-label', '上游模型'));
    routing.append(element('code', 'alias-target-value alias-upstream-value', target?.upstream_model || '未找到目标模型'));

    const actions = element('div', 'alias-actions');
    actions.append(presetButton('编辑', 'text-button', () => editModelAlias(alias)));
    actions.append(presetButton(alias.enabled ? '停用' : '启用', 'text-button', () => toggleModelAlias(alias)));
    actions.append(presetButton('删除', 'text-button alias-delete', () => deleteModelAlias(alias)));
    card.append(heading, routing, actions);
    modelAliasList.append(card);
  }
}

async function loadModelAliases() {
  try {
    const result = await fetch('/dashboard/api/model-aliases', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取模型别名'));
    const payload = await result.json();
    modelAliasTargets = Array.isArray(payload.models) ? payload.models : [];
    renderModelAliasTargets();
    renderModelAliases(payload.aliases);
    return true;
  } catch (error) {
    modelAliasTargets = [];
    modelAliases = [];
    renderModelAliasTargets();
    modelAliasCount.textContent = '—';
    modelAliasList.replaceChildren(element('p', 'empty-state', '无法读取模型别名，请检查网关状态后刷新页面。'));
    setModelAliasMessage(error.message || '无法读取模型别名。', true);
    return false;
  }
}

async function saveModelAlias(event) {
  event.preventDefault();
  if (!modelAliasForm.reportValidity()) return;
  const target = modelAliasTargets[Number(modelAliasTargetSelect.value)];
  if (!target) return;
  const alias = {
    name: modelAliasNameInput.value.trim(),
    provider: target.provider,
    model_alias: target.alias,
    enabled: modelAliasEnabledInput.checked,
  };
  const oldName = editingModelAlias;
  const editing = oldName !== null;
  modelAliasSaveButton.disabled = true;
  try {
    const path = editing
      ? `/dashboard/api/model-aliases/${encodeURIComponent(oldName)}`
      : '/dashboard/api/model-aliases';
    const result = await fetch(path, {
      method: editing ? 'PUT' : 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(alias),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法保存模型别名'));
    resetModelAliasForm();
    if (await loadModelAliases()) setModelAliasMessage(`别名“${alias.name}”已${editing ? '更新' : '创建'}。`);
  } catch (error) {
    setModelAliasMessage(error.message || '无法保存模型别名。', true);
  } finally {
    modelAliasSaveButton.disabled = modelAliasTargets.length === 0;
  }
}

async function toggleModelAlias(alias) {
  const updated = { ...alias, enabled: !alias.enabled };
  try {
    const result = await fetch(`/dashboard/api/model-aliases/${encodeURIComponent(alias.name)}`, {
      method: 'PUT',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(updated),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法更新模型别名状态'));
    if (editingModelAlias === alias.name) resetModelAliasForm();
    if (await loadModelAliases()) setModelAliasMessage(`别名“${alias.name}”已${updated.enabled ? '启用' : '停用'}。`);
  } catch (error) {
    setModelAliasMessage(error.message || '无法更新模型别名状态。', true);
  }
}

async function deleteModelAlias(alias) {
  if (!window.confirm(`确定删除模型别名“${alias.name}”吗？`)) return;
  try {
    const result = await fetch(`/dashboard/api/model-aliases/${encodeURIComponent(alias.name)}`, {
      method: 'DELETE',
      headers: { Accept: 'application/json' },
    });
    if (!result.ok) throw new Error(await responseError(result, '无法删除模型别名'));
    if (editingModelAlias === alias.name) resetModelAliasForm();
    if (await loadModelAliases()) setModelAliasMessage(`别名“${alias.name}”已删除。`);
  } catch (error) {
    setModelAliasMessage(error.message || '无法删除模型别名。', true);
  }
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
    button.textContent = '已复制';
    window.setTimeout(() => { button.textContent = '复制请求示例'; }, 1400);
    setPresetMessage(`已复制“${preset.name}”的请求示例。`);
  } else {
    setPresetMessage('无法复制请求示例，请检查浏览器剪贴板权限。', true);
  }
}

function renderPresets(presets) {
  presets = Array.isArray(presets) ? presets : [];
  modelPresets = presets;
  renderChatPresetOptions();
  presetCount.textContent = String(presets.length);
  presetList.replaceChildren();
  if (!presets.length) {
    presetList.append(element('p', 'empty-state', '还没有预设。请先配置模型，然后填写左侧表单创建。'));
    return;
  }

  for (const preset of presets) {
    const card = element('article', 'preset-card');
    const heading = element('div', 'preset-card-heading');
    const identity = element('div', 'preset-identity');
    identity.append(element('h4', 'preset-name', preset.name));
    identity.append(element('span', 'model-provider', preset.provider || '已配置'));
    heading.append(identity);

    const routed = element('div', 'preset-routing');
    routed.append(element('span', 'preset-detail-label', '已配置模型'));
    routed.append(element('code', 'preset-configured-model', preset.model || '—'));
    routed.append(element('span', 'preset-detail-label', '上游模型'));
    routed.append(element('code', 'preset-upstream-model', preset.upstream_model || '—'));
    const defaults = element('div', 'preset-defaults-summary');
    defaults.append(element('span', '', `温度 ${preset.temperature}`));
    defaults.append(element('span', '', `最大输出 ${preset.max_tokens} 个令牌`));

    if (preset.system_prompt) {
      const systemPrompt = element('div', 'preset-system-prompt');
      systemPrompt.append(element('span', 'preset-detail-label', '系统提示词'));
      systemPrompt.append(element('pre', 'preset-system-prompt-content', preset.system_prompt));
      card.append(heading, routed, defaults, systemPrompt);
    } else {
      card.append(heading, routed, defaults);
    }

    const example = element('div', 'preset-example');
    const exampleHeading = element('div', 'preset-example-heading');
    exampleHeading.append(element('span', '', '请求中的模型字段'));
    const copy = presetButton('复制请求示例', 'health-copy', () => copyPresetExample(preset, copy));
    exampleHeading.append(copy);
    const code = element('pre', 'preset-example-code');
    code.textContent = presetRequestExample(preset.name);
    example.append(exampleHeading, code);

    const actions = element('div', 'preset-actions');
    actions.append(
      presetButton('在请求调试台使用', 'text-button preset-use', () => selectChatPreset(preset.name, true)),
      presetButton('编辑', 'text-button', () => editPreset(preset)),
      presetButton('复制', 'text-button', () => duplicatePreset(preset)),
      presetButton('删除', 'text-button preset-delete', () => deletePreset(preset)),
    );
    card.append(example, actions);
    presetList.append(card);
  }
}

async function loadPresets() {
  try {
    const result = await fetch('/dashboard/api/model-presets', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取模型预设'));
    const payload = await result.json();
    renderPresets(payload.presets);
  } catch (error) {
    presetList.replaceChildren(element('p', 'empty-state', '无法读取预设，请检查网关状态后刷新页面。'));
    presetCount.textContent = '—';
    setPresetMessage(error.message || '无法读取模型预设。', true);
  }
}

async function exportPresets() {
  try {
    const result = await fetch('/dashboard/api/model-presets', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法导出模型预设'));
    const payload = await result.json();
    const file = new Blob([`${JSON.stringify({ presets: payload.presets || [] }, null, 2)}\n`], { type: 'application/json' });
    const url = URL.createObjectURL(file);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'model-presets.json';
    link.click();
    URL.revokeObjectURL(url);
    setPresetMessage('已导出 model-presets.json。');
  } catch (error) {
    setPresetMessage(error.message || '无法导出模型预设。', true);
  }
}

async function importPresets() {
  const file = presetImportFile.files?.[0];
  if (!file) return;
  try {
    const payload = JSON.parse(await file.text());
    const presets = Array.isArray(payload) ? payload : payload.presets;
    if (!Array.isArray(presets)) throw new Error('JSON 文件应包含 presets 数组。');
    const result = await fetch('/dashboard/api/model-presets/import', {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ presets }),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法导入模型预设'));
    const imported = await result.json();
    await loadPresets();
    setPresetMessage(`已导入 ${Array.isArray(imported.presets) ? imported.presets.length : presets.length} 个模型预设。`);
  } catch (error) {
    setPresetMessage(error.message || '无法导入模型预设。', true);
  } finally {
    presetImportFile.value = '';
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
  batchPreviewCount.textContent = `${batchPreviewRows.length} 行`;
  if (!batchPreviewRows.length) {
    batchPreviewBody.append(element('tr', '', ''));
    const cell = element('td', 'batch-empty', batchPromptColumn.value ? '此 CSV 中没有数据行。' : '请选择提示词列以预览数据行。');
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
  setBatchMessage(batchPromptColumn.value ? '正在刷新提示词预览…' : '正在读取 CSV 列…');
  try {
    const result = await fetch('/dashboard/api/prompt-batches/preview', { method: 'POST', body: formData, headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法预览此 CSV'));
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
      batchIDColumn.replaceChildren(new Option('使用行号', ''), ...headers.map((header) => new Option(header, header)));
      batchIDColumn.disabled = false;
      if (idColumn) batchIDColumn.value = idColumn;
      await previewBatchFile();
      return;
    }
    batchHeaders = headers.length ? headers : batchHeaders;
    const rows = Array.isArray(payload.rows) ? payload.rows : [];
    showBatchPreview(rows);
    setBatchMessage(`已准备好 ${rows.length} 条提示词，将使用 ${batchModelSelect.value || '已配置的模型'}。`);
  } catch (error) {
    if (version !== batchPreviewVersion) return;
    batchPreviewRows = [];
    showBatchPreview([]);
    setBatchMessage(error.message || '无法预览此 CSV。', true);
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
  batchPromptColumn.replaceChildren(new Option(batchFile ? '正在读取列…' : '请先选择 CSV 文件', ''));
  batchPromptColumn.disabled = true;
  batchIDColumn.replaceChildren(new Option('使用行号', ''));
  batchIDColumn.disabled = true;
  batchPreviewCount.textContent = '暂无数据行';
  batchPreviewBody.replaceChildren();
  const empty = element('td', 'batch-empty', batchFile ? '正在读取 CSV 列…' : '请选择 CSV 文件以查看提示词。');
  empty.colSpan = 3;
  const row = element('tr');
  row.append(empty);
  batchPreviewBody.append(row);
  updateBatchRunButton();
  if (batchFile) previewBatchFile();
  else setBatchMessage('请选择 CSV 文件并映射对应列。');
}

async function runPromptBatch(event) {
  event.preventDefault();
  if (!batchFile || !batchPreviewRows.length || !batchModelSelect.value) return;
  batchRunButton.disabled = true;
  batchRunButton.querySelector('span').textContent = '正在启动…';
  setBatchMessage(`正在保存 ${batchPreviewRows.length} 条提示词…`);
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
    if (!result.ok) throw new Error(await responseError(result, '无法启动此批任务'));
    const payload = await result.json();
    const batch = payload.batch || payload;
    if (!batch.id) throw new Error('网关未返回批任务编号。');
    setBatchMessage(`批任务已保存，正在处理 ${batchPreviewRows.length} 条提示词。`);
    batchNameInput.value = '';
    await loadPromptBatches();
    await openPromptBatch(batch.id);
  } catch (error) {
    setBatchMessage(error.message || '无法启动此批任务。', true);
  } finally {
    batchRunButton.querySelector('span').textContent = '运行批任务';
    updateBatchRunButton();
  }
}

function batchIsInProgress(batch) {
  const status = String(batch?.status || '').toLowerCase();
  if (['pending', 'running', 'queued'].includes(status)) return true;
  return (batch?.rows || []).some((row) => ['pending', 'running', 'queued'].includes(String(row.status || '').toLowerCase()));
}

function formatBatchDate(value) {
  if (!value) return '刚刚';
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? date.toLocaleString() : String(value);
}

function batchProgress(batch) {
  const rows = Array.isArray(batch.rows) ? batch.rows : [];
  const complete = rows.filter((row) => ['succeeded', 'failed'].includes(String(row.status || '').toLowerCase())).length;
  return `${complete}/${rows.length} 已完成`;
}

function batchStatusLabel(value) {
  return ({
    saved: '已保存',
    pending: '等待中',
    queued: '排队中',
    running: '运行中',
    succeeded: '成功',
    completed: '已完成',
    completed_with_errors: '部分失败',
    failed: '失败',
  })[String(value || '').toLowerCase()] || '状态未知';
}

function renderPromptBatchList(batches) {
  batchList.replaceChildren();
  if (!batches.length) {
    batchList.append(element('p', 'batch-empty-note', '尚无已保存的批任务。上传 CSV 文件即可运行第一个批任务。'));
    return;
  }
  for (const batch of batches) {
    const item = element('article', `batch-list-item${batch.id === activeBatchID ? ' active' : ''}`);
    item.dataset.batchId = batch.id;
    const open = element('button', 'batch-list-open', batch.name || `批任务 ${batch.id}`);
    open.type = 'button';
    open.addEventListener('click', () => openPromptBatch(batch.id));
    const meta = element('span', 'batch-list-meta', `${batch.model || '模型'} · ${batchStatusLabel(batch.status || 'saved')} · ${formatBatchDate(batch.created_at)}`);
    item.append(open, meta);
    batchList.append(item);
  }
}

async function loadPromptBatches() {
  try {
    const result = await fetch('/dashboard/api/prompt-batches', { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取批任务历史'));
    const payload = await result.json();
    renderPromptBatchList(Array.isArray(payload.batches) ? payload.batches : []);
  } catch (error) {
    batchList.replaceChildren(element('p', 'batch-empty-note error', error.message || '无法读取已保存的批任务。'));
  }
}

function batchRowCanRerun(row) {
  return String(row.status || '').toLowerCase() === 'failed';
}

function updateBatchRerunButton() {
  batchRerunButton.disabled = selectedBatchRows.size === 0;
  batchRerunButton.textContent = selectedBatchRows.size
    ? `重新运行所选的 ${selectedBatchRows.size} 条失败记录`
    : '重新运行所选失败记录';
}

function renderPromptBatch(batch) {
  const rows = Array.isArray(batch.rows) ? batch.rows : [];
  batchResults.hidden = false;
  batchResultsTitle.textContent = batch.name || `批任务 ${batch.id}`;
  batchResultsMeta.textContent = `${batch.model || '已配置模型'} · ${batchStatusLabel(batch.status || 'saved')} · ${formatBatchDate(batch.created_at)} · ${batchProgress(batch)}`;
  batchExportCSV.href = `/dashboard/api/prompt-batches/${encodeURIComponent(batch.id)}/export.csv`;
  batchExportJSONL.href = `/dashboard/api/prompt-batches/${encodeURIComponent(batch.id)}/export.jsonl`;
  batchResultsBody.replaceChildren();
  if (!rows.length) {
    const empty = element('td', 'batch-empty', '此批任务没有数据行。');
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
      checkbox.setAttribute('aria-label', `选择失败记录 ${row.id || row.row_number} 并重新运行`);
      checkbox.addEventListener('change', () => {
        if (checkbox.checked) selectedBatchRows.add(row.row_number);
        else selectedBatchRows.delete(row.row_number);
        updateBatchRerunButton();
      });
      selectCell.append(checkbox);
    }
    const status = String(row.status || 'pending').toLowerCase();
    const statusCell = element('td');
    statusCell.append(element('span', `batch-status ${status}`, batchStatusLabel(status)));
    const usage = row.usage || {};
    let tokenText = usage.total_tokens === undefined || usage.total_tokens === null ? '—' : `${usage.total_tokens} 合计`;
    if (usage.prompt_tokens !== undefined && usage.prompt_tokens !== null) tokenText += ` · ${usage.prompt_tokens} 输入`;
    if (usage.completion_tokens !== undefined && usage.completion_tokens !== null) tokenText += ` · ${usage.completion_tokens} 输出`;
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
    contentCell.append(element('div', 'batch-prompt-label', '提示词'), element('p', 'batch-prompt-text', String(row.prompt || '')));
    if (row.response) contentCell.append(element('div', 'batch-response-label', '回答'), element('p', 'batch-response-text', String(row.response)));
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
    batchResultsTitle.textContent = '正在加载批任务…';
    batchResultsMeta.textContent = '';
    setBatchResultsMessage('正在加载已保存的响应…');
    if (batchPollTimer) {
      window.clearInterval(batchPollTimer);
      batchPollTimer = null;
    }
    window.setTimeout(() => batchResults.scrollIntoView({ block: 'nearest', behavior: 'smooth' }), 0);
  }
  const request = ++promptBatchRequest;
  try {
    const result = await fetch(`/dashboard/api/prompt-batches/${encodeURIComponent(id)}`, { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(await responseError(result, '无法读取批任务结果'));
    const payload = await result.json();
    const batch = payload.batch || payload;
    if (request !== promptBatchRequest || id !== activeBatchID) return;
    renderPromptBatch(batch);
    setBatchResultsMessage(batchIsInProgress(batch) ? '正在使用已配置的模型处理提示词…结果会自动刷新。' : '响应已保存。选择失败记录即可重新运行。');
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
    setBatchResultsMessage(error.message || '无法读取批任务结果。', true);
  }
}

function renderPromptBatchListState() {
  for (const item of batchList.querySelectorAll('.batch-list-item')) item.classList.toggle('active', item.dataset.batchId === activeBatchID);
}

async function rerunSelectedBatchRows() {
  if (!activeBatchID || !selectedBatchRows.size) return;
  const rowNumbers = [...selectedBatchRows];
  batchRerunButton.disabled = true;
  setBatchResultsMessage(`正在重新运行所选的 ${rowNumbers.length} 行…`);
  try {
    const result = await fetch(`/dashboard/api/prompt-batches/${encodeURIComponent(activeBatchID)}/rerun`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ row_numbers: rowNumbers }),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法重新运行所选记录'));
    selectedBatchRows = new Set();
    setBatchResultsMessage(`正在重新运行所选的 ${rowNumbers.length} 行…`);
    await loadPromptBatches();
    await openPromptBatch(activeBatchID);
  } catch (error) {
    setBatchResultsMessage(error.message || '无法重新运行所选记录。', true);
    updateBatchRerunButton();
  }
}

function resetPresetForm() {
  editingPreset = null;
  presetForm.reset();
  presetFormTitle.textContent = '新建预设';
  presetSaveButton.querySelector('span').textContent = '新建预设';
  presetCancelButton.hidden = true;
  renderPresetModelChoices();
}

function editPreset(preset) {
  editingPreset = preset.name;
  presetNameInput.value = preset.name;
  renderPresetModelChoices(preset.provider, preset.model);
  presetTemperatureInput.value = preset.temperature;
  presetMaxTokensInput.value = preset.max_tokens;
  presetSystemPromptInput.value = preset.system_prompt || '';
  presetFormTitle.textContent = `编辑：${preset.name}`;
  presetSaveButton.querySelector('span').textContent = '保存修改';
  presetCancelButton.hidden = false;
  presetNameInput.focus();
  setPresetMessage(`正在编辑“${preset.name}”。`);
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
    system_prompt: presetSystemPromptInput.value,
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
    if (!result.ok) throw new Error(await responseError(result, '无法保存模型预设'));
    resetPresetForm();
    await loadPresets();
    setPresetMessage(`预设“${preset.name}”已${editing ? '更新' : '创建'}。`);
  } catch (error) {
    setPresetMessage(error.message || '无法保存模型预设。', true);
  } finally {
    presetSaveButton.disabled = presetModelSelect.disabled;
  }
}

async function duplicatePreset(preset) {
  const name = window.prompt(`请输入“${preset.name}”副本的名称：`, `${preset.name}-copy`);
  if (!name || !name.trim()) return;
  try {
    const result = await fetch(`/dashboard/api/model-presets/${encodeURIComponent(preset.name)}/duplicate`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: name.trim() }),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法复制模型预设'));
    await loadPresets();
    setPresetMessage(`已将预设“${preset.name}”复制为“${name.trim()}”。`);
  } catch (error) {
    setPresetMessage(error.message || '无法复制模型预设。', true);
  }
}

async function deletePreset(preset) {
  if (!window.confirm(`确定删除模型预设“${preset.name}”吗？`)) return;
  try {
    const result = await fetch(`/dashboard/api/model-presets/${encodeURIComponent(preset.name)}`, {
      method: 'DELETE',
      headers: { Accept: 'application/json' },
    });
    if (!result.ok) throw new Error(await responseError(result, '无法删除模型预设'));
    if (editingPreset === preset.name) resetPresetForm();
    await loadPresets();
    setPresetMessage(`预设“${preset.name}”已删除。`);
  } catch (error) {
    setPresetMessage(error.message || '无法删除模型预设。', true);
  }
}

async function loadModels() {
  fallbackSettingsLoaded = false;
  renderFallbackSettings();
  modelSelect.disabled = true;
  try {
    const [result, presetModelsResult] = await Promise.all([
      fetch('/v1/models', { headers: { Accept: 'application/json' } }),
      fetch('/dashboard/api/model-presets/models', { headers: { Accept: 'application/json' } }),
    ]);
    if (!result.ok) throw new Error(`读取模型列表失败（${result.status}）`);
    if (!presetModelsResult.ok) throw new Error(`读取已配置的服务商模型失败（${presetModelsResult.status}）`);
    const payload = await result.json();
    const presetModels = await presetModelsResult.json();
    configuredModels = Array.isArray(presetModels.models) ? presetModels.models : [];
    renderModels(Array.isArray(payload.data) ? payload.data : []);
    renderPresetModelChoices();
    setConnection('connected', '网关已连接');
    loadModelFallbacks().catch((error) => {
      renderFallbackSettings();
      setFallbackStatus(error.message || '读取故障切换设置失败。', true);
    });
  } catch {
    configuredModels = [];
    chatModels = [];
    modelHealthCheckModel.replaceChildren(new Option('模型列表加载失败', ''));
    resetModelHealthCheckResult();
    setModelHealthCheckStatus('模型列表加载失败。请检查网关连接后刷新页面重试。', true);
    updateModelHealthCheckControls();
    renderRequestCurlModels();
    setRequestCurlStatus('无法读取模型列表，请检查网关后刷新页面。', true);
    renderPresetModelChoices();
    renderChatModelOptions();
    renderConversationModelOptions();
    renderTemplateModelChoices();
    renderAudioSpeechModels();
    newChatButton.disabled = true;
    updateCopyRequestButton();
    renderAudioTranscriptionModels();
    renderFallbackSettings();
    setFallbackStatus('网关不可用，无法读取故障切换设置。', true);
    modelList.replaceChildren(element('p', 'empty-state', '无法读取已配置的模型，请检查网关后刷新页面。'));
    modelCount.textContent = '—';
    setConnection('error', '网关不可用');
  }
}

function requestCell(model, subtitle = '') {
  const cell = element('td');
  cell.append(element('div', 'request-model', model || '未知模型'));
  if (subtitle) cell.append(element('div', 'request-sub', subtitle));
  return cell;
}

const replayNumberFields = [
  ['temperature', '温度'],
  ['top_p', 'Top P'],
  ['max_tokens', '最大令牌数'],
  ['max_completion_tokens', '最大完成令牌数'],
  ['n', '候选数量'],
  ['presence_penalty', '存在惩罚'],
  ['frequency_penalty', '频率惩罚'],
  ['seed', '随机种子'],
];
const replaySimpleFields = [...replayNumberFields.map(([name]) => name), 'stop', 'stream'];

function createReplayState() {
  return {
    opened: false,
    loading: false,
    busy: false,
    status: '',
    error: false,
    originalPayload: null,
    draft: null,
    result: null,
    newRecord: null,
    replayCurlController: null,
    replayCurlVersion: 0,
    replayCurlCommand: '',
    replayCurlStatus: '',
    replayCurlError: false,
    replayCurlGenerating: false,
    bundle: null,
    bundleRequestSnapshot: null,
    bundleReadyStatus: '',
    bundleStatus: '导出当前编辑内容以生成重放包，或导入已有 JSON 重放包。',
    bundleError: false,
    bundleStale: false,
    bundleResult: null,
  };
}

function replayState(request) {
  if (!requestReplayStates.has(request.id)) requestReplayStates.set(request.id, createReplayState());
  return requestReplayStates.get(request.id);
}

function requestFailed(request) {
  const statusCode = Number(request.status_code);
  return request.status === 'failed'
    || request.status === 'failure'
    || (Number.isFinite(statusCode) && statusCode >= 400);
}

function requestRedactedCurlState(request) {
  if (!requestRedactedCurlStates.has(request.id)) {
    requestRedactedCurlStates.set(request.id, {
      loading: false,
      loaded: false,
      command: '',
      status: '正在读取可用的脱敏请求快照…',
      error: false,
    });
  }
  return requestRedactedCurlStates.get(request.id);
}

function redactedCurlCommand(replayRequest, replayRequestJSON) {
  const quote = (value) => `'${String(value).replaceAll("'", "'\\''")}'`;
  const endpoint = `${window.location.origin}/v1/chat/completions`;
  const provider = replayRequest.router_provider;
  if (typeof provider === 'string' && /[\r\n]/.test(provider)) {
    throw new Error('记录中的服务商路由值无效，无法生成 cURL 命令。');
  }
  const stream = replayRequest.stream === true;
  const continuation = String.fromCharCode(92);
  const headers = [
    `${stream ? 'curl -N' : 'curl'} --fail --show-error -X POST ${quote(endpoint)}`,
    `-H ${quote('Content-Type: application/json')}`,
    '-H "Authorization: Bearer ${GATEWAY_API_KEY}"',
  ];
  if (typeof provider === 'string' && provider.trim()) {
    headers.push(`-H ${quote(`X-Router-Provider: ${provider.trim()}`)}`);
  }
  headers.push('--data-binary @- <<\'JSON\'');
  const command = headers.join(` ${continuation}\n  `);
  return `${command}\n${replayRequestJSON}\nJSON`;
}

async function loadRequestRedactedCurl(id, state) {
  if (state.loading || state.loaded) return;
  state.loading = true;
  state.status = '正在读取可用的脱敏请求快照…';
  try {
    const result = await fetch(`/api/requests/${encodeURIComponent(id)}`, { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`无法读取请求详情（${result.status}）`);
    const payload = await result.json();
    const replayRequest = payload?.replay_request;
    if (!replayRequest || typeof replayRequest !== 'object' || Array.isArray(replayRequest)) {
      throw new Error('记录中没有可用的脱敏请求快照，无法生成 cURL 命令。');
    }
    if (typeof replayRequest.model !== 'string' || !replayRequest.model.trim()) {
      throw new Error('记录缺少有效的模型别名，无法生成 cURL 命令。');
    }
    if (typeof payload?.replay_request_curl_json !== 'string' || !payload.replay_request_curl_json.trim()) {
      throw new Error('记录中没有可用的脱敏请求快照，无法生成 cURL 命令。');
    }
    state.command = redactedCurlCommand(replayRequest, payload.replay_request_curl_json);
    state.status = '已生成可复跑命令；认证凭据使用 GATEWAY_API_KEY 环境变量，执行或分享前请检查保留的请求正文。';
    state.error = false;
  } catch (error) {
    state.status = error.message || '无法生成脱敏 cURL 命令。';
    state.error = true;
  } finally {
    state.loading = false;
    state.loaded = true;
    renderRequests(requestsCache);
  }
}

function renderRequestRedactedCurl(request) {
  const state = requestRedactedCurlState(request);
  const section = element('section', 'request-detail-redacted-curl-panel');
  section.append(element('div', 'request-detail-label', '失败请求脱敏 cURL 命令'));
  section.append(element('p', 'request-detail-redacted-curl-note', '安全提示：点击“复制脱敏 cURL”只会将下方命令写入剪贴板，不会发起请求。命令保留已记录的请求正文、模型及生成参数，并通过 POST /v1/chat/completions 发送；记录的服务商路由会转换为 X-Router-Provider 请求头。导出仅移除可识别的凭据字段、认证头与 URL 凭据；认证头只引用本机 GATEWAY_API_KEY 环境变量。消息自由文本仍可能包含密钥、个人信息或业务机密，执行或分享前请检查并按需清理。展开详情只读取历史快照，不会自动重试请求。'));
  const command = element('textarea');
  command.id = 'request-detail-redacted-curl';
  command.rows = Math.max(5, state.command.split('\n').length);
  command.readOnly = true;
  command.spellcheck = false;
  command.value = state.command;
  command.hidden = !state.command;
  command.setAttribute('aria-label', '失败请求脱敏 cURL 命令');
  section.append(command);
  const actions = element('div', 'request-detail-redacted-curl-actions');
  const copy = element('button', 'text-button', '复制脱敏 cURL');
  copy.id = 'request-detail-redacted-curl-copy';
  copy.type = 'button';
  copy.disabled = !state.command;
  const status = element('p', `request-replay-status${state.error ? ' error' : ''}`, state.status);
  status.id = 'request-detail-redacted-curl-status';
  status.setAttribute('role', 'status');
  status.setAttribute('aria-live', 'polite');
  copy.addEventListener('click', async () => {
    if (!state.command) return;
    if (await copyText(state.command)) {
      status.textContent = '已复制脱敏 cURL 命令；执行前请确认 GATEWAY_API_KEY 已设置，执行或分享前请检查请求正文。';
      status.classList.remove('error');
    } else {
      status.textContent = '复制失败，请手动选择并复制命令。';
      status.classList.add('error');
    }
  });
  actions.append(copy, status);
  section.append(actions);
  if (!state.loaded) loadRequestRedactedCurl(request.id, state);
  return section;
}

function loadTemplateReplay(payload) {
  if (requestTemplateReplayState) invalidateReplayCurl(requestTemplateReplayState);
  requestTemplateReplayState = payload ? createReplayState() : null;
  if (requestTemplateReplayState) {
    initializeReplayDraft(requestTemplateReplayState, payload);
    requestTemplateReplayState.opened = true;
  }
  renderTemplateReplay();
}

function renderTemplateReplay() {
  const state = requestTemplateReplayState;
  requestTemplateReplay.replaceChildren();
  requestTemplateReplay.hidden = !state?.opened;
  if (!state?.opened) return;
  requestTemplateReplay.append(element('h3', '', '请求重放'));
  requestTemplateReplay.append(createReplayEditor('template', state));
  if (state.newRecord) requestTemplateReplay.append(createRouteJourney(state.newRecord));
  if (state.result) {
    requestTemplateReplay.append(element('div', 'request-detail-label', '响应内容'));
    requestTemplateReplay.append(element('p', 'request-detail-content', state.result.content || '模型未返回文本内容。'));
  }
}

function renderReplayState(state) {
  if (state === requestTemplateReplayState) renderTemplateReplay();
  else renderRequests(requestsCache);
}

function replayBundleFailure(action, error) {
  const message = error.message || '网关未返回详细错误信息';
  const suggestions = {
    导出: '请检查消息和其他参数是否为有效 JSON，并确认网关可用后重试。',
    导入: '请确认文件是完整的 JSON 重放包且包含有效请求；修复文件格式或重新导出后再导入。',
    运行: '请检查重放包中的模型是否可用、网关服务商配置和凭据是否正确，并确认上游服务可连接。',
  };
  return `${action}重放包失败：${message} 建议：${suggestions[action]}`;
}

function downloadReplayBundle(bundle, id) {
  const file = new Blob([`${JSON.stringify(bundle, null, 2)}\n`], { type: 'application/json;charset=utf-8' });
  const url = URL.createObjectURL(file);
  const link = element('a');
  link.href = url;
  link.download = `request-replay-bundle-${id}.json`;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

async function exportReplayBundle(id, state) {
  if (state.busy) return;
  let request;
  try {
    request = replayRequestBody(state);
  } catch (error) {
    state.bundleStatus = replayBundleFailure('导出', error);
    state.bundleError = true;
    renderReplayState(state);
    return;
  }
  const metadata = { source: id === 'template' ? 'request-template-replay' : 'request-history-replay' };
  if (id !== 'template') metadata.request_id = id;
  state.busy = true;
  state.bundleStatus = '正在导出 JSON 重放包…';
  state.bundleError = false;
  renderReplayState(state);
  try {
    const result = await fetch('/dashboard/api/request-replay/bundle/export', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ request, metadata }),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法导出 JSON 重放包'));
    const payload = await result.json();
    if (!payload.bundle || typeof payload.bundle !== 'object' || Array.isArray(payload.bundle)) {
      throw new Error('导出接口未返回有效的重放包。');
    }
    state.bundle = payload.bundle;
    state.bundleRequestSnapshot = JSON.stringify(request);
    state.bundleStale = false;
    state.bundleResult = null;
    state.bundleReadyStatus = '重放包已下载；也可以直接运行当前重放包。';
    state.bundleStatus = state.bundleReadyStatus;
    state.bundleError = false;
    downloadReplayBundle(payload.bundle, id);
  } catch (error) {
    state.bundleStatus = replayBundleFailure('导出', error);
    state.bundleError = true;
  } finally {
    state.busy = false;
    renderReplayState(state);
  }
}

async function importReplayBundleFile(id, state, input) {
  const file = input.files?.[0];
  if (!file || state.busy) return;
  state.busy = true;
  state.bundleStatus = '正在读取并导入 JSON 重放包…';
  state.bundleError = false;
  renderReplayState(state);
  try {
    const text = await file.text();
    let parsed;
    try {
      parsed = JSON.parse(text);
    } catch {
      throw new Error('文件内容不是有效 JSON，请检查引号、逗号和括号是否完整。');
    }
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('文件顶层必须是 JSON 对象，请选择重放包 JSON 文件。');
    }
    const result = await fetch('/dashboard/api/request-replay/bundle/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ bundle: text }),
    });
    if (!result.ok) throw new Error(await responseError(result, '无法导入 JSON 重放包'));
    const payload = await result.json();
    if (!payload.request || typeof payload.request !== 'object' || Array.isArray(payload.request)) {
      throw new Error('导入接口未返回有效请求，请重新导出该重放包。');
    }
    const importedBundle = payload.bundle && typeof payload.bundle === 'object' && !Array.isArray(payload.bundle)
      ? payload.bundle
      : parsed;
    const bundle = { ...importedBundle, request: payload.request };
    initializeReplayDraft(state, payload.request);
    state.bundle = bundle;
    state.bundleRequestSnapshot = JSON.stringify(replayRequestBody(state));
    state.bundleStale = false;
    state.bundleResult = null;
    state.result = null;
    state.newRecord = null;
    invalidateReplayCurl(state);
    state.bundleReadyStatus = '重放包已导入，请核对请求字段后点击“运行重放包”；导入不会自动发送请求。';
    state.bundleStatus = state.bundleReadyStatus;
    state.bundleError = false;
    state.opened = true;
  } catch (error) {
    state.bundleStatus = replayBundleFailure('导入', error);
    state.bundleError = true;
  } finally {
    state.busy = false;
    input.value = '';
    renderReplayState(state);
  }
}

async function runReplayBundle(state) {
  if (state.busy || !state.bundle || state.bundleStale) return;
  state.busy = true;
  state.bundleResult = null;
  state.bundleStatus = '正在通过网关运行重放包…';
  state.bundleError = false;
  const started = performance.now();
  renderReplayState(state);
  try {
    const result = await fetch('/dashboard/api/request-replay/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ bundle: state.bundle }),
    });
    if (!result.ok) throw new Error(await responseError(result, '重放包运行失败'));
    const payload = await result.json();
    const completion = payload.completion && typeof payload.completion === 'object' ? payload.completion : payload;
    if (completion.error) {
      const message = typeof completion.error === 'object' ? completion.error.message : completion.error;
      throw new Error(message || '上游返回错误。');
    }
    const content = responseContent(completion.choices?.[0]?.message?.content);
    state.bundleResult = {
      content,
      model: completion.model || state.bundle.request?.model || '',
      latencyMs: performance.now() - started,
      completion,
    };
    state.bundleStatus = '重放包运行完成。';
    state.bundleError = false;
  } catch (error) {
    state.bundleStatus = replayBundleFailure('运行', error);
    state.bundleError = true;
  } finally {
    state.busy = false;
    renderReplayState(state);
  }
}

function createReplayBundleControls(id, state) {
  const section = element('section', 'request-replay-bundle');
  const actions = element('div', 'request-replay-bundle-actions');
  const exportButton = element('button', 'text-button', '导出 JSON 重放包');
  exportButton.type = 'button';
  exportButton.disabled = state.busy;
  exportButton.addEventListener('click', () => exportReplayBundle(id, state));
  const importButton = element('button', 'text-button', '导入 JSON 重放包');
  importButton.type = 'button';
  importButton.disabled = state.busy;
  const fileInput = element('input');
  fileInput.type = 'file';
  fileInput.accept = '.json,application/json';
  fileInput.hidden = true;
  fileInput.disabled = state.busy;
  fileInput.addEventListener('change', () => importReplayBundleFile(id, state, fileInput));
  importButton.addEventListener('click', () => fileInput.click());
  const runButton = element('button', 'text-button', state.busy && state.bundleStatus.startsWith('正在通过网关运行') ? '正在运行…' : '运行重放包');
  runButton.type = 'button';
  runButton.disabled = state.busy || !state.bundle || state.bundleStale;
  runButton.addEventListener('click', () => runReplayBundle(state));
  actions.append(exportButton, importButton, runButton, fileInput);
  const status = element('p', `request-replay-status${state.bundleError ? ' error' : ''}`, state.bundleStatus);
  status.dataset.replayBundleStatus = 'true';
  runButton.dataset.replayBundleRun = 'true';
  status.setAttribute('role', 'status');
  status.setAttribute('aria-live', 'polite');
  section.append(actions, status);
  return section;
}

function renderReplayBundleResult(state) {
  if (!state.bundleResult) return null;
  const result = element('section', 'request-replay-bundle-result');
  result.append(element('h4', '', '重放包运行结果'));
  const facts = element('div', 'request-replay-facts');
  facts.append(element('span', '', `模型 ${state.bundleResult.model || '—'}`));
  facts.append(element('span', '', `耗时 ${formatElapsed(state.bundleResult.latencyMs)}`));
  result.append(facts, element('p', 'request-detail-content', state.bundleResult.content || '模型未返回文本内容。'));
  const details = element('details', 'request-replay-bundle-raw');
  details.append(element('summary', '', '查看完整 JSON 响应'));
  const raw = element('pre', 'request-replay-bundle-raw-content', JSON.stringify(state.bundleResult.completion, null, 2));
  details.append(raw);
  result.append(details);
  return result;
}

function invalidateReplayCurl(state) {
  state.replayCurlVersion++;
  state.replayCurlController?.abort();
  state.replayCurlController = null;
  state.replayCurlCommand = '';
  state.replayCurlStatus = '';
  state.replayCurlError = false;
  state.replayCurlGenerating = false;
}

async function viewReplayCurl(state, replayResult) {
  if (state.busy || state.result !== replayResult || state.replayCurlCommand) return;
  state.replayCurlController?.abort();
  const version = ++state.replayCurlVersion;
  const controller = new AbortController();
  state.replayCurlController = controller;
  state.replayCurlCommand = '';
  state.replayCurlStatus = '正在生成 cURL 命令…';
  state.replayCurlError = false;
  state.replayCurlGenerating = true;
  try {
    const command = await generateRequestCurlCommand(replayResult.request, controller.signal);
    if (controller.signal.aborted || version !== state.replayCurlVersion || state.result !== replayResult) return;
    state.replayCurlCommand = command;
    state.replayCurlStatus = 'cURL 命令已生成。';
  } catch (error) {
    if (!controller.signal.aborted && version === state.replayCurlVersion && state.result === replayResult) {
      state.replayCurlStatus = error.message || '无法生成 cURL 命令。';
      state.replayCurlError = true;
    }
  } finally {
    if (version === state.replayCurlVersion) {
      state.replayCurlController = null;
      state.replayCurlGenerating = false;
      renderRequests(requestsCache);
    }
  }
}

async function copyReplayCurl(state, replayResult, requestID) {
  const command = state.replayCurlCommand;
  const version = state.replayCurlVersion;
  if (!command || state.busy || state.result !== replayResult) return;
  if (await copyText(command)) {
    if (version !== state.replayCurlVersion || state.result !== replayResult) return;
    state.replayCurlStatus = '已复制 cURL 命令。';
    state.replayCurlError = false;
  } else {
    if (version !== state.replayCurlVersion || state.result !== replayResult) return;
    state.replayCurlStatus = '无法自动复制；命令已选中，可手动复制。';
    state.replayCurlError = true;
  }
  renderRequests(requestsCache);
  if (state.replayCurlStatus === '无法自动复制；命令已选中，可手动复制。') {
    const commandInput = [...document.querySelectorAll('[data-replay-curl-request]')]
      .find((input) => input.dataset.replayCurlRequest === requestID);
    commandInput?.focus();
    commandInput?.select();
  }
}

function initializeReplayDraft(state, payload) {
  const extra = Object.fromEntries(Object.entries(payload).filter(([key]) => !['model', 'messages', 'router_provider', ...replaySimpleFields].includes(key)));
  state.originalPayload = payload;
  state.draft = {
    model: payload.model || '',
    messages: JSON.stringify(payload.messages || [], null, 2),
    extra: JSON.stringify(extra, null, 2),
    values: Object.fromEntries(replaySimpleFields.map((key) => [
      key,
      key === 'stream' ? Boolean(payload.stream) : (payload[key] === undefined ? '' : JSON.stringify(payload[key])),
    ])),
  };
}

function replayPrompt(messagesJSON) {
  try {
    const messages = JSON.parse(messagesJSON);
    if (!Array.isArray(messages)) return null;
    for (let index = messages.length - 1; index >= 0; index--) {
      const message = messages[index];
      if (message?.role !== 'user') continue;
      if (typeof message.content === 'string') return { messages, index, text: message.content };
      if (Array.isArray(message.content)) {
        const part = message.content.findIndex((item) => item?.type === 'text' && typeof item.text === 'string');
        if (part !== -1) return { messages, index, part, text: message.content[part].text };
      }
    }
  } catch {
    // 完整消息 JSON 编辑中可能暂时无效，仍由提交时显示具体错误。
  }
  return null;
}

function replayField(labelText, input, className = '') {
  const wrapper = element('div', `replay-field${className ? ` ${className}` : ''}`);
  const label = element('label', 'field-label', labelText);
  label.htmlFor = input.id;
  wrapper.append(label, input);
  return wrapper;
}

function createReplayEditor(id, state) {
  const form = element('form', 'request-replay-form');
  form.noValidate = true;
  const modelInput = element('input');
  modelInput.id = `replay-model-${id}`;
  modelInput.type = 'text';
  const modelOptions = element('datalist');
  modelOptions.id = `replay-model-options-${id}`;
  modelInput.setAttribute('list', modelOptions.id);
  modelInput.value = state.draft.model;
  modelInput.disabled = state.busy;
  modelInput.dataset.replayField = 'model';
  modelInput.required = true;
  const availableModels = new Set([
    ...chatModels.map((model) => model.id),
    ...configuredModels.map((model) => model.id),
  ]);
  for (const model of availableModels) {
    if (typeof model === 'string' && model.length > 0) modelOptions.append(new Option(model, model));
  }
  form.append(replayField('模型', modelInput, 'replay-model-field'), modelOptions);

  const prompt = replayPrompt(state.draft.messages);
  const promptInput = element('textarea');
  promptInput.id = `replay-prompt-${id}`;
  promptInput.rows = 4;
  promptInput.value = prompt?.text || '';
  promptInput.disabled = !prompt || state.busy;
  promptInput.placeholder = '没有可直接编辑的用户文本，请展开完整消息修改。';
  promptInput.dataset.replayField = 'prompt';
  form.append(replayField('提示词（最近一段用户文本）', promptInput, 'replay-prompt-field'));

  const advanced = element('details', 'request-replay-advanced');
  advanced.open = Boolean(state.advancedOpen) || !prompt;
  advanced.addEventListener('toggle', () => { state.advancedOpen = advanced.open; });
  const advancedSummary = element('summary', '', '完整消息与生成参数');
  advancedSummary.addEventListener('click', (event) => {
    if (state.busy) event.preventDefault();
  });
  advanced.append(advancedSummary);
  const advancedFields = element('div', 'request-replay-advanced-fields');
  const messagesInput = element('textarea');
  messagesInput.id = `replay-messages-${id}`;
  messagesInput.rows = 8;
  messagesInput.value = state.draft.messages;
  messagesInput.disabled = state.busy;
  messagesInput.dataset.replayField = 'messages';
  messagesInput.spellcheck = false;
  advancedFields.append(replayField('消息（JSON）', messagesInput, 'replay-messages-field'));

  const params = element('div', 'request-replay-params');
  for (const [name, label] of replayNumberFields) {
    const input = element('input');
    input.id = `replay-${name}-${id}`;
    input.type = 'number';
    input.step = 'any';
    input.value = state.draft.values[name];
    input.disabled = state.busy;
    input.dataset.replayField = name;
    params.append(replayField(label, input));
  }
  const stopInput = element('input');
  stopInput.id = `replay-stop-${id}`;
  stopInput.type = 'text';
  stopInput.value = state.draft.values.stop;
  stopInput.disabled = state.busy;
  stopInput.placeholder = 'JSON 字符串或数组';
  stopInput.dataset.replayField = 'stop';
  params.append(replayField('停止序列（JSON）', stopInput));

  const streamLabel = element('label', 'replay-stream-field');
  const streamInput = element('input');
  streamInput.type = 'checkbox';
  streamInput.checked = state.draft.values.stream;
  streamInput.disabled = state.busy;
  streamInput.dataset.replayField = 'stream';
  streamLabel.append(streamInput, element('span', '', '流式响应'));
  params.append(streamLabel);
  advancedFields.append(params);

  const extraInput = element('textarea');
  extraInput.id = `replay-extra-${id}`;
  extraInput.rows = 5;
  extraInput.value = state.draft.extra;
  extraInput.disabled = state.busy;
  extraInput.dataset.replayField = 'extra';
  extraInput.spellcheck = false;
  advancedFields.append(replayField('其他请求参数（JSON）', extraInput, 'replay-extra-field'));
  advanced.append(advancedFields);
  form.append(advanced);

  const actions = element('div', 'request-replay-actions');
  const status = element('p', `request-replay-status${state.error ? ' error' : ''}`, state.status);
  status.setAttribute('role', 'status');
  status.setAttribute('aria-live', 'polite');
  const send = element('button', 'send-button', state.busy ? '正在发送…' : '发送请求');
  send.type = 'submit';
  send.disabled = state.busy;
  const close = element('button', 'text-button', '收起编辑');
  close.type = 'button';
  close.disabled = state.busy;
  close.addEventListener('click', () => {
    state.opened = false;
    renderReplayState(state);
  });
  actions.append(status, send, close);
  form.append(actions);

  form.addEventListener('input', (event) => {
    updateReplayDraft(state, event.target);
    updateReplayBundleValidity(state, form);
  });
  form.addEventListener('change', (event) => {
    updateReplayDraft(state, event.target);
    updateReplayBundleValidity(state, form);
  });
  form.addEventListener('submit', (event) => sendReplayRequest(event, id, state));
  form.append(createReplayBundleControls(id, state));
  const bundleResult = renderReplayBundleResult(state);
  if (bundleResult) form.append(bundleResult);
  return form;
}

function updateReplayBundleValidity(state, form) {
  if (!state.bundle) return;
  let matchesSnapshot = false;
  try {
    matchesSnapshot = JSON.stringify(replayRequestBody(state)) === state.bundleRequestSnapshot;
  } catch {
    matchesSnapshot = false;
  }
  if (!matchesSnapshot) {
    if (!state.bundleStale) state.bundleResult = null;
    state.bundleStale = true;
    state.bundleStatus = '请求内容已更改，当前重放包已失效；请重新导出或导入。';
  } else {
    state.bundleStale = false;
    state.bundleStatus = state.bundleReadyStatus || '当前重放包可运行。';
  }
  state.bundleError = false;
  const status = form.querySelector('[data-replay-bundle-status]');
  if (status) {
    status.textContent = state.bundleStatus;
    status.classList.remove('error');
  }
  const runButton = form.querySelector('[data-replay-bundle-run]');
  if (runButton) runButton.disabled = state.busy || state.bundleStale;
}

function updateReplayDraft(state, input) {
  const field = input.dataset.replayField;
  if (!field || !state.draft) return;
  if (field === 'prompt') {
    const prompt = replayPrompt(state.draft.messages);
    if (!prompt) return;
    if (prompt.part === undefined) prompt.messages[prompt.index].content = input.value;
    else prompt.messages[prompt.index].content[prompt.part].text = input.value;
    state.draft.messages = JSON.stringify(prompt.messages, null, 2);
    input.form.querySelector('[data-replay-field="messages"]').value = state.draft.messages;
  } else if (field === 'model' || field === 'messages' || field === 'extra') {
    state.draft[field] = input.value;
    if (field === 'messages') {
      const prompt = replayPrompt(input.value);
      const promptInput = input.form.querySelector('[data-replay-field="prompt"]');
      promptInput.value = prompt?.text || '';
      promptInput.disabled = !prompt;
    }
  }
  else state.draft.values[field] = field === 'stream' ? input.checked : input.value;
}

function replayRequestBody(state) {
  const body = { ...state.originalPayload };
  const model = state.draft.model.trim();
  if (!model) throw new Error('请填写模型名称。');
  body.model = model;
  try {
    body.messages = JSON.parse(state.draft.messages);
  } catch {
    throw new Error('消息必须是有效的 JSON。');
  }
  if (!Array.isArray(body.messages) || !body.messages.length) throw new Error('至少需要一条消息。');
  for (const name of replayNumberFields.map(([key]) => key)) {
    const raw = state.draft.values[name];
    if (raw === '') delete body[name];
    else {
      const value = Number(raw);
      if (!Number.isFinite(value)) throw new Error(`${name} 必须是有效数字。`);
      body[name] = value;
    }
  }
  const stop = state.draft.values.stop.trim();
  if (stop) {
    try {
      body.stop = JSON.parse(stop);
    } catch {
      throw new Error('停止序列必须是有效的 JSON。');
    }
  } else {
    delete body.stop;
  }
  body.stream = state.draft.values.stream;
  let extra;
  try {
    extra = JSON.parse(state.draft.extra || '{}');
  } catch {
    throw new Error('其他请求参数必须是有效的 JSON。');
  }
  if (!extra || typeof extra !== 'object' || Array.isArray(extra)) throw new Error('其他请求参数必须是 JSON 对象。');
  for (const key of Object.keys(body)) {
    if (!['model', 'messages', ...replaySimpleFields].includes(key)) delete body[key];
  }
  return Object.assign({}, extra, body);
}

function responseContent(content) {
  if (typeof content === 'string') return content;
  if (Array.isArray(content)) return content.map((part) => part?.text || '').join('');
  return '';
}

async function replayResponse(result, stream, onContent = null) {
  if (!result.ok) throw new Error(await responseError(result, '请求失败'));
  if (!stream) {
    const payload = await result.json();
    if (payload.error) throw new Error(payload.error.message || payload.error);
    const content = responseContent(payload.choices?.[0]?.message?.content);
    if (content) onContent?.(content);
    return {
      content,
      usage: payload.usage || null,
      model: payload.model || '',
      complete: true,
    };
  }
  if (!result.body) throw new Error('上游未返回响应数据流。');
  const reader = result.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let content = '';
  let usage = null;
  let model = '';
  let complete = false;
  const consume = (rawEvent) => {
    const event = parseSSEEvent(rawEvent);
    if (!event) return;
    if (event.done) {
      complete = true;
      return;
    }
    const chunk = event.chunk;
    const delta = responseContent(conversationStreamDelta(chunk));
    content += delta;
    if (delta) onContent?.(delta);
    if (chunk.usage) usage = chunk.usage;
    if (chunk.model) model = chunk.model;
  };
  try {
    while (true) {
      const { value, done } = await reader.read();
      buffer = (buffer + decoder.decode(value, { stream: !done })).replace(/\r\n/g, '\n');
      let boundary;
      while ((boundary = buffer.indexOf('\n\n')) !== -1) {
        const rawEvent = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        consume(rawEvent);
        if (complete) break;
      }
      if (done || complete) break;
    }
    if (!complete && buffer.trim()) consume(buffer);
  } catch (error) {
    const interruption = new Error('流式响应中断，内容可能不完整。');
    interruption.partialReplay = { content, usage, model, complete: false };
    interruption.cause = error;
    throw interruption;
  } finally {
    if (complete) await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
  return { content, usage, model, complete };
}

async function sendReplayRequest(event, id, state) {
  event.preventDefault();
  if (state.busy) return;
  let body;
  try {
    body = replayRequestBody(state);
  } catch (error) {
    state.status = error.message;
    state.error = true;
    renderReplayState(state);
    return;
  }
  const originalModel = typeof state.originalPayload.model === 'string' ? state.originalPayload.model : '';
  const provider = body.model === originalModel && typeof state.originalPayload.router_provider === 'string'
    ? state.originalPayload.router_provider.trim()
    : '';
  delete body.router_provider;
  const started = performance.now();
  let requestID = '';
  invalidateReplayCurl(state);
  state.busy = true;
  state.result = null;
  state.newRecord = null;
  state.status = '正在通过网关发送请求…';
  state.error = false;
  renderReplayState(state);
  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: body.stream ? 'text/event-stream' : 'application/json',
        ...(provider ? { 'X-Router-Provider': provider } : {}),
      },
      body: JSON.stringify(body),
    });
    requestID = result.headers.get('X-LLM-Router-Request-ID');
    const replayed = await replayResponse(result, body.stream);
    state.result = { ...replayed, latencyMs: performance.now() - started, submittedModel: body.model, request: body };
    state.status = '请求完成，新记录已写入请求历史。';
    state.error = false;
  } catch (error) {
    state.status = error.message || '无法完成此请求。';
    state.error = true;
  } finally {
    if (requestID) {
      try {
        const detail = await fetch(`/api/requests/${encodeURIComponent(requestID)}`, { headers: { Accept: 'application/json' } });
        if (detail.ok) state.newRecord = (await detail.json()).request || null;
      } catch {
        state.newRecord = null;
      }
    }
    const items = await loadRequests();
    state.newRecord ||= items.find((request) => request.id === requestID) || null;
    state.busy = false;
    renderReplayState(state);
  }
}

function renderReplayComparison(original, state) {
  if (!state.result) return null;
  const comparison = element('div', 'request-replay-comparison');
  const card = (title, content, record, fallbackLatency) => {
    const section = element('section', 'request-replay-result');
    section.append(element('h4', '', title));
    const facts = element('div', 'request-replay-facts');
    const usage = record?.usage || (title === '新请求' ? state.result.usage : null);
    const latency = Number(record?.latency_ms);
    const model = record?.model || (title === '新请求' ? state.result.submittedModel : original.model);
    facts.append(element('span', '', `模型 ${model || '—'}`));
    facts.append(element('span', '', `耗时 ${Number.isFinite(latency) ? formatElapsed(latency) : formatElapsed(fallbackLatency)}`));
    facts.append(element('span', '', `令牌 ${formatTokens(usage)}`));
    if (Number.isFinite(usage?.prompt_tokens)) facts.append(element('span', '', `输入 ${usage.prompt_tokens.toLocaleString('zh-CN')}`));
    if (Number.isFinite(usage?.completion_tokens)) facts.append(element('span', '', `输出 ${usage.completion_tokens.toLocaleString('zh-CN')}`));
    facts.append(element('span', '', `费用 ${formatCost(record?.estimated_cost_usd)}`));
    section.append(facts);
    if (title === '新请求' && record) section.append(createRouteJourney(record));
    section.append(element('p', 'request-detail-content', content || '模型未返回文本内容。'));
    if (title === '新请求') {
      const replayResult = state.result;
      const curl = element('div', 'request-replay-curl');
      const curlActions = element('div', 'request-replay-curl-actions');
      const viewCurl = element('button', 'text-button', state.replayCurlGenerating ? '正在生成…' : '查看 cURL');
      viewCurl.type = 'button';
      viewCurl.disabled = state.busy || state.replayCurlGenerating || Boolean(state.replayCurlCommand);
      viewCurl.addEventListener('click', () => viewReplayCurl(state, replayResult));
      const copyCurl = element('button', 'text-button', '复制 cURL');
      copyCurl.type = 'button';
      copyCurl.disabled = state.busy || !state.replayCurlCommand;
      copyCurl.addEventListener('click', () => copyReplayCurl(state, replayResult, original.id));
      curlActions.append(viewCurl, copyCurl);
      curl.append(curlActions);
      const command = element('textarea');
      command.rows = 5;
      command.readOnly = true;
      command.spellcheck = false;
      command.value = state.replayCurlCommand;
      command.hidden = !state.replayCurlCommand;
      command.dataset.replayCurlRequest = original.id;
      command.setAttribute('aria-label', '重放请求 cURL 命令');
      curl.append(command);
      const curlStatus = element('p', `request-replay-status${state.replayCurlError ? ' error' : ''}`, state.replayCurlStatus);
      curlStatus.setAttribute('role', 'status');
      curlStatus.setAttribute('aria-live', 'polite');
      curl.append(curlStatus);
      section.append(curl);
    }
    return section;
  };
  comparison.append(card('原请求', original.content || '', original, 0));
  comparison.append(card('新请求', state.result.content, state.newRecord, state.result.latencyMs));
  const actions = element('div', 'request-replay-export-actions');
  const status = element('p', 'request-replay-status');
  status.setAttribute('role', 'status');
  status.setAttribute('aria-live', 'polite');
  const copy = element('button', 'text-button', '复制重放请求 JSON');
  copy.type = 'button';
  copy.disabled = state.busy;
  copy.addEventListener('click', async () => {
    if (await copyText(JSON.stringify(state.result.request, null, 2))) {
      status.textContent = '已复制本次实际发送的重放请求。';
    } else {
      status.textContent = '无法复制请求。';
      status.classList.add('error');
    }
  });
  const exportMarkdown = element('button', 'text-button', '导出对比 Markdown');
  exportMarkdown.type = 'button';
  exportMarkdown.disabled = state.busy;
  exportMarkdown.addEventListener('click', () => {
    const report = replayComparisonMarkdown(original, state);
    const file = new Blob([report], { type: 'text/markdown;charset=utf-8' });
    const url = URL.createObjectURL(file);
    const link = element('a');
    link.href = url;
    link.download = `request-replay-${original.id}.md`;
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    status.textContent = '已导出重放对比 Markdown。';
  });
  actions.append(copy, exportMarkdown, status);
  comparison.append(actions);
  return comparison;
}

function replayMarkdownCodeBlock(value, language = '') {
  const runs = String(value).match(/`+/g) || [];
  const fence = '`'.repeat(Math.max(3, ...runs.map((run) => run.length + 1)));
  return `${fence}${language}\n${value}\n${fence}`;
}

function replayComparisonMarkdown(original, state) {
  const originalLatency = Number(original.latency_ms);
  const replayLatency = Number(state.newRecord?.latency_ms);
  const originalUsage = original.usage || null;
  const replayUsage = state.newRecord?.usage || state.result.usage || null;
  const section = (title, content, record, latency, usage) => [
    `## ${title}`,
    `- 模型：${record?.model || (title === '新请求' ? state.result.submittedModel : original.model) || '—'}`,
    `- 耗时：${Number.isFinite(latency) ? formatElapsed(latency) : '—'}`,
    `- 令牌：${formatTokens(usage)}`,
    `- 费用：${formatCost(record?.estimated_cost_usd)}`,
    '',
    replayMarkdownCodeBlock(content || '模型未返回文本内容。', 'text'),
  ].join('\n');
  return [
    '# 历史请求重放对比',
    `- 原请求 ID：${original.id}`,
    `- 重放请求 ID：${state.newRecord?.id || '尚未取得历史记录'}`,
    '',
    '## 重放请求',
    replayMarkdownCodeBlock(JSON.stringify(state.result.request, null, 2), 'json'),
    '',
    section('原请求', original.content || '', original, originalLatency, originalUsage),
    '',
    section('新请求', state.result.content || '', state.newRecord, Number.isFinite(replayLatency) ? replayLatency : state.result.latencyMs, replayUsage),
    '',
  ].join('\n');
}

function createRouteJourney(request) {
  const journey = element('section', 'route-journey');
  journey.dataset.requestId = request.id;
  const attempts = Array.isArray(request.attempts) ? request.attempts : [];
  const final = attempts[attempts.length - 1];
  const succeeded = final?.outcome === 'completed';
  const summary = !attempts.length ? '未记录' : (succeeded ? (attempts.length > 1 ? '切换后成功' : '直接成功') : '全部失败');
  const heading = element('div', 'route-journey-heading');
  heading.append(element('h4', '', '路由经过'));
  heading.append(element('span', `route-journey-summary${attempts.length && !succeeded ? ' failed' : ''}`, summary));
  journey.append(heading, element('p', 'route-journey-request-id', `请求 ID：${request.id}`));
  const list = element('ol', 'request-detail-attempts');
  for (const [index, attempt] of attempts.entries()) {
    const item = element('li', 'request-detail-attempt route-journey-attempt');
    item.append(element('span', 'request-detail-attempt-model', `${index + 1}. 模型 ${attempt.model || '—'} · 服务商 ${attempt.provider || '—'} · 实际模型 ${attempt.upstream_model || '—'}`));
    const code = Number(attempt.status_code);
    const latency = Number(attempt.latency_ms);
    const status = code > 0 ? `HTTP ${code}` : '未收到响应';
    const duration = Number.isFinite(latency) && latency >= 0 ? `${latency} ms` : '耗时未记录';
    const completed = attempt.outcome === 'completed';
    item.append(element('span', `request-detail-attempt-result${completed ? '' : ' failed'}`, `${completed ? '成功' : '失败'} · ${status} · ${duration}`));
    if (attempt.reason) item.append(element('span', 'route-journey-reason', attempt.reason));
    list.append(item);
  }
  journey.append(list);
  const outcome = !attempts.length
    ? '旧记录未保存尝试明细，无法判断路由结果。'
    : (succeeded ? `最终服务商：${final.provider || '—'} · 响应模型：${final.model || '—'}` : '无成功服务商。');
  journey.append(element('p', 'route-journey-final', outcome));
  return journey;
}

function requestDetail(request) {
  const row = element('tr', 'request-detail-row');
  const cell = element('td');
  cell.colSpan = 13;
  const detail = element('div', 'request-detail');
  const requestedModel = request.requested_model || request.model || '—';
  const routedModel = request.routed_model || request.selected_model || request.model || '—';
  const upstreamModel = request.upstream_model || '';
  const didFallback = typeof request.fallback === 'boolean'
    ? request.fallback
    : (request.fallback_event === true || requestedModel !== routedModel);
  const routing = element('div', 'request-detail-routing');
  const addFact = (label, value, className = '') => {
    const fact = element('div', `request-detail-fact${className ? ` ${className}` : ''}`);
    fact.append(element('div', 'request-detail-fact-label', label));
    fact.append(element('div', 'request-detail-fact-value', value));
    routing.append(fact);
  };
  addFact('请求模型', requestedModel);
  addFact('最终响应模型', routedModel, didFallback ? 'fallback-used' : '');
  if (upstreamModel) addFact('实际模型 ID', upstreamModel);
  addFact('故障切换', didFallback ? '已切换' : '未切换', didFallback ? 'fallback-used' : '');
  const firstTokenLatency = requestInsightsLatencyDetail(request.first_token_ms);
  addFact('总延迟', requestInsightsLatencyDetail(request.latency_ms));
  addFact('首 Token 等待', firstTokenLatency);
  addFact('后续输出耗时', requestOutputDuration(request.output_duration_ms));
  if (request.error_summary) addFact('错误摘要', request.error_summary, 'request-detail-reason request-detail-error-summary');
  if (request.fallback_reason) addFact('切换原因', request.fallback_reason, 'request-detail-reason');
  detail.append(routing);
  detail.append(createRouteJourney(request));
  if (requestFailed(request)) detail.append(renderRequestRedactedCurl(request));
  const replay = replayState(request);
  detail.append(element('div', 'request-detail-label', '响应内容'));
  const content = typeof request.content === 'string' && request.content.length
    ? request.content
    : '未记录响应内容。';
  if (replay.result) {
    detail.append(renderReplayComparison(request, replay));
  } else {
    detail.append(element('p', 'request-detail-content', content));
  }
  const replayActions = element('div', 'request-replay-toolbar');
  const replayButton = element('button', 'text-button', replay.loading ? '正在带入…' : (replay.opened ? '收起调试' : '带入调试'));
  replayButton.type = 'button';
  replayButton.disabled = replay.loading || replay.busy;
  replayButton.addEventListener('click', () => {
    if (replay.opened) {
      replay.opened = false;
      renderRequests(requestsCache);
      return;
    }
    if (replay.originalPayload) {
      replay.opened = true;
      renderRequests(requestsCache);
      return;
    }
    loadReplayRequest(request.id, replay);
  });
  replayActions.append(replayButton);
  if (replay.status && !replay.opened) {
    replayActions.append(element('p', `request-replay-status${replay.error ? ' error' : ''}`, replay.status));
  }
  detail.append(replayActions);
  if (replay.opened) {
    if (replay.draft) detail.append(createReplayEditor(request.id, replay));
    else detail.append(element('p', 'request-replay-status', replay.status || '正在恢复请求…'));
  }
  cell.append(detail);
  row.append(cell);
  return row;
}

async function loadReplayRequest(id, state) {
  state.loading = true;
  state.status = '';
  state.error = false;
  renderRequests(requestsCache);
  try {
    const result = await fetch(`/api/requests/${encodeURIComponent(id)}`, { headers: { Accept: 'application/json' } });
    if (!result.ok) throw new Error(`无法读取请求详情（${result.status}）`);
    const payload = await result.json();
    if (!payload.replay_request || typeof payload.replay_request !== 'object') {
      throw new Error('这条历史记录没有可恢复的输入快照，输入无法带入调试。');
    }
    initializeReplayDraft(state, payload.replay_request);
    state.opened = true;
    state.status = '已将快照中留存的请求字段带入调试编辑器；未留存的字段不会恢复。不会自动发送；确认后点击“发送请求”才会发出，并使用当前网关认证。';
  } catch (error) {
    state.status = error.message || '无法恢复原请求。';
    state.error = true;
  } finally {
    state.loading = false;
    renderRequests(requestsCache);
  }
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
    ? `预估费用 ${formatCost(totalCost)}${unknownCosts ? ` · ${unknownCosts} 次费用未知` : ''}`
    : (items.length ? '用量未知' : formatCost(0));
  requestCount.textContent = `${items.length} 次请求 · ${costLabel} · ${fallbacks} 次回退`;

  if (!items.length) {
    const row = element('tr');
    row.append(element('td', 'table-empty', '当前筛选范围内暂无请求。'));
    row.firstChild.colSpan = 13;
    requestsBody.append(row);
    return;
  }

  for (const request of items) {
    const row = element('tr');
    if (linkedRequestID && String(request.id) === linkedRequestID) row.id = `request-${linkedRequestID}`;
    const createdAt = request.created_at || request.time;
    const date = createdAt ? new Date(createdAt) : null;
    row.append(element('td', 'request-time', date && Number.isFinite(date.getTime()) ? date.toLocaleString() : '—'));
    row.append(element('td', 'request-profile', request.profile || 'default'));
    const requestedModel = request.requested_model || request.model || '—';
    const upstreamModel = request.upstream_model ? `实际模型 ID：${request.upstream_model}` : '';
    row.append(requestCell(requestedModel, upstreamModel));
    row.append(element('td', 'request-provider', request.provider || request.upstream || '—'));
    row.append(element('td', 'request-routed-model', request.routed_model || request.selected_model || request.model || '—'));
    row.append(element('td', 'request-latency', requestInsightsLatency(request.latency_ms)));
    row.append(element('td', 'request-latency', requestInsightsLatency(request.first_token_ms)));
    row.append(element('td', 'request-latency', requestOutputDuration(request.output_duration_ms)));
    row.append(element('td', 'request-tokens', formatTokens(request.usage)));
    const hasCompleteUsage = request.usage && Number.isFinite(Number(request.usage.prompt_tokens)) && Number.isFinite(Number(request.usage.completion_tokens));
    row.append(element('td', 'request-cost', hasCompleteUsage ? formatCost(request.estimated_cost_usd) : '用量未知'));
    row.append(element('td', 'request-fallback', request.fallback === true || request.fallback_event === true ? '是' : '否'));

    const status = requestFailed(request) ? 'failed' : 'completed';
    const statusCell = element('td');
    statusCell.append(element('span', `status-pill${status === 'failed' ? ' failed' : ''}`, status === 'failed' ? '失败' : '已完成'));
    if (request.error_summary) statusCell.append(element('div', 'request-error-summary', request.error_summary));
    row.append(statusCell);

    const buttonCell = element('td');
    const button = element('button', 'detail-button', expandedRequest === request.id ? '⌄' : '›');
    button.type = 'button';
    button.setAttribute('aria-label', expandedRequest === request.id ? '隐藏请求详情' : '显示请求详情');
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

function utcDateValue(date) {
  return `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, '0')}-${String(date.getUTCDate()).padStart(2, '0')}`;
}

function initializeRequestHealthFilters() {
  const today = new Date();
  const start = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() - 6));
  requestHealthFrom.value = utcDateValue(start);
  requestHealthTo.value = utcDateValue(today);
}

function requestHealthQuery() {
  const query = new URLSearchParams({ from: requestHealthFrom.value, to: requestHealthTo.value });
  if (requestHealthModel.value.trim()) query.set('model', requestHealthModel.value.trim());
  if (requestHealthProvider.value.trim()) query.set('provider', requestHealthProvider.value.trim());
  return query;
}

function requestHealthLatency(value) {
  return requestLatencyValue(value) === null ? '暂无有效数据' : requestInsightsLatency(value);
}

function requestHealthRate(value) {
  const rate = Number(value);
  return Number.isFinite(rate) ? `${(rate * 100).toLocaleString('zh-CN', { maximumFractionDigits: 1 })}%` : '—';
}

function setRequestHealthEmpty(message) {
  requestHealthModels.replaceChildren();
  const row = element('tr');
  const cell = element('td', 'table-empty', message);
  cell.colSpan = 12;
  row.append(cell);
  requestHealthModels.append(row);
}

function requestHealthLinks(ids) {
  const requestIDs = Array.isArray(ids)
    ? [...new Set(ids.filter((id) => id !== null && id !== undefined && String(id) !== '').map(String))]
    : [];
  if (!requestIDs.length) return element('span', 'request-health-no-links', '暂无关联请求');

  const details = element('details', 'request-health-request-links');
  details.append(element('summary', '', `查看关联请求（${requestIDs.length}）`));
  const linkList = element('div', 'request-health-id-list');
  for (const requestID of requestIDs) {
    const link = element('a', '', requestID);
    link.href = `/?request_id=${encodeURIComponent(requestID)}#requests`;
    link.setAttribute('aria-label', `查看关联请求 ${requestID}`);
    linkList.append(link);
  }
  details.append(linkList);
  return details;
}

function renderRequestHealth(data) {
  const summary = data.summary || {};
  const models = Array.isArray(data.models) ? data.models : [];
  requestHealthRequests.textContent = requestInsightsInteger(summary.requests);
  requestHealthSuccesses.textContent = requestInsightsInteger(summary.successes);
  requestHealthFailures.textContent = requestInsightsInteger(summary.failures);
  requestHealthSuccessRate.textContent = requestHealthRate(summary.success_rate);
  requestHealthAverageLatency.textContent = requestHealthLatency(summary.average_latency_ms);
  requestHealthMedianLatency.textContent = requestHealthLatency(summary.median_latency_ms);
  requestHealthMinLatency.textContent = requestHealthLatency(summary.min_latency_ms);
  requestHealthMaxLatency.textContent = requestHealthLatency(summary.max_latency_ms);
  requestHealthLatencySamples.textContent = requestInsightsInteger(summary.latency_samples);
  requestHealthModels.replaceChildren();
  if (!models.length) {
    setRequestHealthEmpty('所选日期和上游模型/服务商筛选范围内暂无上游尝试记录。');
    return;
  }

  for (const model of models) {
    const row = element('tr');
    row.append(
      element('td', 'request-health-provider', model.provider || '—'),
      element('td', 'request-health-model', model.model || '—'),
      element('td', 'usage-token-count', requestInsightsInteger(model.requests)),
      element('td', 'usage-token-count', requestInsightsInteger(model.successes)),
      element('td', 'usage-token-count', requestInsightsInteger(model.failures)),
      element('td', 'usage-token-count', requestHealthRate(model.success_rate)),
      element('td', 'request-latency', requestHealthLatency(model.average_latency_ms)),
      element('td', 'request-latency', requestHealthLatency(model.median_latency_ms)),
      element('td', 'request-latency', requestHealthLatency(model.min_latency_ms)),
      element('td', 'request-latency', requestHealthLatency(model.max_latency_ms)),
      element('td', 'usage-token-count', requestInsightsInteger(model.latency_samples)),
    );
    const requestCell = element('td', 'request-health-links-cell');
    requestCell.append(requestHealthLinks(model.request_ids));
    row.append(requestCell);
    requestHealthModels.append(row);
  }
}

async function loadRequestHealth() {
  const from = requestHealthFrom.value;
  const to = requestHealthTo.value;
  if (!from || !to || from > to) {
    requestHealthMessage.textContent = '开始日期不能晚于结束日期。';
    requestHealthMessage.classList.add('error');
    return;
  }

  const sequence = ++requestHealthLoadSequence;
  const query = requestHealthQuery();
  requestHealthMessage.classList.remove('error');
  requestHealthMessage.textContent = '正在读取上游尝试数据…';
  setRequestHealthEmpty('正在加载上游尝试数据…');
  try {
    const response = await fetch(`/dashboard/api/model-health-summary?${query}`, {
      headers: { Accept: 'application/json' },
      cache: 'no-store',
    });
    const data = await response.json();
    if (!response.ok) throw new Error(data.error || `上游尝试数据读取失败（${response.status}）`);
    if (sequence !== requestHealthLoadSequence) return;
    renderRequestHealth(data);
    requestHealthMessage.textContent = `查询完成 · ${requestInsightsInteger(data.summary?.requests)} 次上游尝试`;
  } catch (error) {
    if (sequence !== requestHealthLoadSequence) return;
    requestHealthMessage.classList.add('error');
    requestHealthMessage.textContent = error.message || '读取上游尝试数据失败，请稍后重试。';
    setRequestHealthEmpty('上游尝试数据暂不可用。');
  }
}

function initializeRequestInsightsFilters() {
  const params = new URLSearchParams(window.location.search);
  const today = new Date();
  const start = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() - 6));
  requestInsightsDefaultDateRange = { from: utcDateValue(start), to: utcDateValue(today) };
  requestInsightsDateFiltersApplied = Boolean(params.get('from') || params.get('to'));
  requestInsightsFrom.value = params.get('from') || requestInsightsDefaultDateRange.from;
  requestInsightsTo.value = params.get('to') || requestInsightsDefaultDateRange.to;
  const selectedModel = params.get('model') || '';
  if (selectedModel && !Array.from(requestInsightsModel.options).some((option) => option.value === selectedModel)) {
    requestInsightsModel.add(new Option(selectedModel, selectedModel));
  }
  requestInsightsModel.value = selectedModel;
  requestInsightsStatus.value = params.get('status') || 'all';
  requestInsightsKeyword.value = params.get('keyword') || '';
}

function requestInsightsQuery() {
  const query = new URLSearchParams();
  query.set('from', requestInsightsFrom.value);
  query.set('to', requestInsightsTo.value);
  if (requestInsightsModel.value) query.set('model', requestInsightsModel.value);
  if (requestInsightsStatus.value && requestInsightsStatus.value !== 'all') query.set('status', requestInsightsStatus.value);
  if (requestInsightsKeyword.value.trim()) query.set('keyword', requestInsightsKeyword.value.trim());
  return query;
}

function requestInsightsHasFilters(query) {
  return requestInsightsDateFiltersApplied
    || query.get('from') !== requestInsightsDefaultDateRange.from
    || query.get('to') !== requestInsightsDefaultDateRange.to
    || query.has('model') || query.has('status') || query.has('keyword');
}

function setRequestInsightsCSVEnabled(enabled) {
  requestInsightsCSV.setAttribute('aria-disabled', String(!enabled));
  if (enabled) {
    requestInsightsCSV.href = requestInsightsCSV.dataset.exportUrl;
    requestInsightsCSV.removeAttribute('tabindex');
  } else {
    requestInsightsCSV.removeAttribute('href');
    requestInsightsCSV.setAttribute('tabindex', '-1');
  }
}

function updateRequestInsightsLinks(query) {
  const queryString = query.toString();
  requestInsightsCSV.dataset.exportUrl = `/dashboard/api/usage-insights/export.csv?${queryString}`;
  requestInsightsMarkdown.href = `/dashboard/api/usage-insights/export.md?${queryString}`;
  if (linkedRequestID) query.set('request_id', linkedRequestID);
  const locationQuery = query.toString();
  history.replaceState(null, '', `${window.location.pathname}${locationQuery ? `?${locationQuery}` : ''}${window.location.hash}`);
}

function renderRequestInsightsModels(models) {
  const selected = requestInsightsModel.value;
  const options = [...new Set(Array.isArray(models) ? models.filter(Boolean) : [])];
  if (selected && !options.includes(selected)) options.push(selected);
  options.sort((left, right) => left.localeCompare(right, 'zh-CN'));
  requestInsightsModel.replaceChildren(new Option('全部模型', ''));
  for (const model of options) requestInsightsModel.add(new Option(model, model));
  requestInsightsModel.value = selected;
}

function requestInsightsInteger(value) {
  const number = Number(value);
  return Number.isFinite(number) ? Math.trunc(number).toLocaleString('zh-CN') : '—';
}

function requestInsightsLatency(value) {
  const latency = requestLatencyValue(value);
  return latency === null ? '—' : formatElapsed(latency);
}

function requestInsightsLatencyDetail(value) {
  const latency = requestLatencyValue(value);
  return latency === null ? '未记录' : formatElapsed(latency);
}

function requestOutputDuration(value) {
  const duration = requestLatencyValue(value);
  return duration === null ? '暂无数据' : formatElapsed(duration);
}

function requestLatencyValue(value) {
  if (value === null || value === undefined || value === '') return null;
  const latency = Number(value);
  return Number.isFinite(latency) && latency >= 0 ? latency : null;
}

function renderRequestInsightsModelTimings(firstTokenSummaries, latencySummaries) {
  requestInsightsModelTimings.replaceChildren();
  const byModel = new Map();
  for (const summary of firstTokenSummaries) {
    if (!summary?.model) continue;
    byModel.set(summary.model, {
      firstTokenMedian: summary.median_first_token_ms,
      firstTokenSamples: summary.first_token_samples,
      totalMedian: null,
      totalSamples: 0,
    });
  }
  for (const summary of latencySummaries) {
    if (!summary?.model) continue;
    const timings = byModel.get(summary.model) || {
      firstTokenMedian: null,
      firstTokenSamples: 0,
      totalMedian: null,
      totalSamples: 0,
    };
    timings.totalMedian = summary.median_latency_ms;
    timings.totalSamples = summary.latency_samples;
    byModel.set(summary.model, timings);
  }
  if (!byModel.size) {
    const row = element('tr');
    const empty = element('td', 'table-empty', '所选日期和模型范围内暂无请求数据。');
    empty.colSpan = 5;
    row.append(empty);
    requestInsightsModelTimings.append(row);
    return;
  }

  const models = [...byModel.keys()].sort((left, right) => left.localeCompare(right, 'zh-CN'));
  for (const model of models) {
    const timings = byModel.get(model);
    const row = element('tr');
    row.append(
      element('td', 'usage-model', model),
      element('td', 'request-latency', requestLatencyValue(timings.firstTokenMedian) === null ? '暂无有效数据' : requestInsightsLatency(timings.firstTokenMedian)),
      element('td', 'usage-token-count', requestInsightsInteger(timings.firstTokenSamples)),
      element('td', 'request-latency', requestLatencyValue(timings.totalMedian) === null ? '暂无有效数据' : requestInsightsLatency(timings.totalMedian)),
      element('td', 'usage-token-count', requestInsightsInteger(timings.totalSamples)),
    );
    requestInsightsModelTimings.append(row);
  }
}

function renderRequestInsightsFailureRows(failures) {
  requestInsightsFailures.replaceChildren();
  if (!failures.length) {
    const row = element('tr');
    row.append(element('td', 'table-empty', '当前筛选范围内暂无失败请求。'));
    row.firstChild.colSpan = 8;
    requestInsightsFailures.append(row);
    return;
  }
  for (const failure of failures) {
    const row = element('tr');
    const date = failure.created_at ? new Date(failure.created_at) : null;
    row.append(element('td', 'request-time', date && Number.isFinite(date.getTime()) ? date.toLocaleString() : '—'));
    row.append(element('td', 'request-id', failure.id || '—'));
    row.append(element('td', 'request-model', failure.model || '—'));
    row.append(element('td', 'request-provider', failure.provider || '—'));
    const statusCell = element('td', '', Number(failure.status_code) > 0 ? String(failure.status_code) : '—');
    if (failure.error_summary) statusCell.append(element('div', 'request-error-summary', failure.error_summary));
    row.append(statusCell);
    row.append(element('td', 'request-latency', requestInsightsLatency(failure.latency_ms)));
    row.append(element('td', 'request-latency', requestInsightsLatency(failure.first_token_ms)));
    row.append(element('td', 'request-latency', requestOutputDuration(failure.output_duration_ms)));
    requestInsightsFailures.append(row);
  }
}

function renderRequestInsights(data) {
  const summary = data.summary || {};
  const failures = Array.isArray(data.failures) ? data.failures : [];
  const successRate = Number(summary.success_rate);
  requestInsightsTotal.textContent = requestInsightsInteger(summary.requests);
  requestInsightsOutcomes.textContent = `成功 ${requestInsightsInteger(summary.successes)} · 失败 ${requestInsightsInteger(summary.failures)}`;
  requestInsightsSuccessRate.textContent = Number.isFinite(successRate) ? `${(successRate * 100).toLocaleString('zh-CN', { maximumFractionDigits: 1 })}%` : '—';
  requestInsightsAverageLatency.textContent = requestInsightsLatency(summary.average_latency_ms);
  requestInsightsLatencyRange.textContent = `最小 ${requestInsightsLatency(summary.min_latency_ms)} · 最大 ${requestInsightsLatency(summary.max_latency_ms)}`;
  requestInsightsAverageFirstToken.textContent = requestInsightsLatency(summary.average_first_token_ms);
  requestInsightsFirstTokenRange.textContent = `最小 ${requestInsightsLatency(summary.min_first_token_ms)} · 最大 ${requestInsightsLatency(summary.max_first_token_ms)}`;
  requestInsightsFailureCount.textContent = `（${requestInsightsInteger(failures.length)} 条）`;
  renderRequestInsightsFailureRows(failures);
  renderRequestInsightsModels(data.models);
  renderRequestInsightsModelTimings(
    Array.isArray(data.first_token_by_model) ? data.first_token_by_model : [],
    Array.isArray(data.latency_by_model) ? data.latency_by_model : [],
  );
}

async function loadRequests() {
  const loadSequence = ++requestInsightsLoadSequence;
  const query = requestInsightsQuery();
  const hasFilters = requestInsightsHasFilters(query);
  setRequestInsightsCSVEnabled(false);
  if (!query.get('from') || !query.get('to') || query.get('from') > query.get('to')) {
    requestInsightsMessage.textContent = '开始日期不能晚于结束日期。';
    requestInsightsMessage.classList.add('error');
    return requestsCache;
  }
  updateRequestInsightsLinks(new URLSearchParams(query));
  requestInsightsMessage.classList.remove('error');
  requestInsightsMessage.textContent = '正在读取网关请求记录…';
  try {
    const [insightsResult, historyResult] = await Promise.all([
      fetch(`/dashboard/api/usage-insights?${query}`, { headers: { Accept: 'application/json' }, cache: 'no-store' }),
      fetch('/api/requests?range=all', { headers: { Accept: 'application/json' }, cache: 'no-store' }).catch(() => null),
    ]);
    if (loadSequence !== requestInsightsLoadSequence) return requestsCache;
    if (!insightsResult.ok) throw new Error(`用量洞察读取失败（${insightsResult.status}）`);
    const insights = await insightsResult.json();

    let history = [];
    if (historyResult?.ok) {
      const historyPayload = await historyResult.json();
      history = Array.isArray(historyPayload.requests) ? historyPayload.requests : [];
    }
    const historyByID = new Map(history.map((request) => [String(request.id), request]));
    const failures = Array.isArray(insights.failures) ? insights.failures : [];
    insights.failures = failures.map((failure) => {
      const historyRequest = historyByID.get(String(failure.id));
      return historyRequest
        ? { ...failure, ...historyRequest, id: failure.id, error_summary: failure.error_summary }
        : failure;
    });
    const insightRequests = Array.isArray(insights.requests) ? insights.requests : [];
    const requests = insightRequests.map((request) => {
      const historyRequest = historyByID.get(String(request.id));
      return historyRequest
        ? { ...request, ...historyRequest, id: request.id, error_summary: request.error_summary }
        : request;
    });
    if (linkedRequestID && !hasFilters && !requests.some((request) => String(request.id) === linkedRequestID)) {
      if (!linkedRequestLookup) {
        linkedRequestLookup = fetch(`/api/requests/${encodeURIComponent(linkedRequestID)}`, { headers: { Accept: 'application/json' } })
          .then(async (detail) => detail.ok ? (await detail.json()).request : null)
          .catch(() => null);
      }
      const linkedRequest = await linkedRequestLookup;
      if (linkedRequest && String(linkedRequest.id) === linkedRequestID) requests.push(linkedRequest);
    }
    if (loadSequence !== requestInsightsLoadSequence) return requestsCache;
    renderRequestInsights(insights);
    if (linkedRequestID && requests.some((request) => String(request.id) === linkedRequestID)) {
      expandedRequest = linkedRequestID;
    }
    requestsCache = requests;
    renderRequests(requestsCache);
    if (linkedRequestID && !linkedRequestFocused) {
      const linkedRow = document.getElementById(`request-${linkedRequestID}`);
      if (linkedRow) {
        linkedRow.scrollIntoView({ block: 'center' });
        linkedRequestFocused = true;
      }
    }
    requestInsightsMessage.classList.remove('error');
    setRequestInsightsCSVEnabled(insightRequests.length > 0);
    requestInsightsMessage.textContent = insightRequests.length
      ? `查询完成 · ${requestInsightsInteger(insights.summary?.requests)} 条匹配请求`
      : '查询完成 · 当前筛选无匹配请求，无法导出 CSV。';
    document.querySelector('#last-updated').textContent = `Updated ${new Date().toLocaleTimeString()}`;
    return requestsCache;
  } catch (error) {
    if (loadSequence !== requestInsightsLoadSequence) return requestsCache;
    requestInsightsMessage.classList.add('error');
    requestInsightsMessage.textContent = error.message || '读取请求记录失败，请稍后重试。';
    requestCount.textContent = '请求历史暂不可用';
    console.error('Could not load request insights:', error);
    return requestsCache;
  }
}

function localDateValue(date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function usageQuery(from, to, model = '') {
  const query = new URLSearchParams();
  if (from) query.set('from', from);
  if (to) query.set('to', to);
  if (model) query.set('model', model);
  return query.toString();
}

function keyUsageQuery(from, to, keyID = '') {
  const query = new URLSearchParams(usageQuery(from, to));
  if (keyID) query.set('key_id', keyID);
  return query.toString();
}

function formatKeyUsageCount(value) {
  const number = usageNumber(value);
  return number === null ? '—' : Math.trunc(number).toLocaleString('zh-CN');
}

function setKeyUsageEmpty(body, message) {
  body.replaceChildren();
  const cell = element('td', 'table-empty', message);
  cell.colSpan = body.closest('table')?.tHead?.rows[0]?.cells.length || 1;
  const row = element('tr');
  row.append(cell);
  body.append(row);
}

function renderKeyUsageKeys(keys, selectedKey) {
  keyUsageKey.replaceChildren(new Option('全部密钥', ''));
  const keyIDs = new Set();
  for (const key of keys) {
    const keyID = typeof key.id === 'string' ? key.id : '';
    if (!keyID || keyIDs.has(keyID)) continue;
    keyIDs.add(keyID);
    keyUsageKey.add(new Option(key.label || '未知密钥', keyID));
  }
  if (selectedKey && !keyIDs.has(selectedKey)) {
    keyUsageKey.add(new Option('所选密钥', selectedKey));
  }
  keyUsageKey.value = selectedKey;
}

function sumKeyUsageTokens(rows, field) {
  const values = rows.map((item) => usageNumber(item[field])).filter((value) => value !== null);
  return values.length ? values.reduce((total, value) => total + value, 0) : null;
}

function sumKeyUsageCounts(rows, field) {
  return rows.reduce((total, item) => total + (usageNumber(item[field]) || 0), 0);
}

function sumKeyUsageCosts(rows, field) {
  let total = 0;
  let found = false;
  for (const item of rows) {
    const value = usageNumber(item[field]);
    if (value === null) continue;
    total += value;
    found = true;
  }
  return found ? total : null;
}

function keyUsageCostSummary(item) {
  const requests = usageNumber(item.requests) || 0;
  const unknown = usageNumber(item.unknown_usage_requests) || 0;
  const unpriced = usageNumber(item.unpriced_requests) || 0;
  const estimated = usageNumber(item.estimated_cost_usd);
  const known = usageNumber(item.known_estimated_cost_usd);
  const value = estimated !== null
    ? formatUSD(estimated)
    : known !== null
      ? `已知小计：${formatUSD(known)}`
      : requests === 0
        ? formatUSD(0)
        : '未完整估算';
  const reasons = [];
  if (unknown > 0) reasons.push(`用量未知 ${formatKeyUsageCount(unknown)} 次`);
  if (unpriced > 0) reasons.push(`价格未设置 ${formatKeyUsageCount(unpriced)} 次`);
  if (!reasons.length && estimated === null && requests > 0) reasons.push('费用数据不完整');
  return { value, detail: reasons.join(' · '), incomplete: estimated === null && requests > 0 };
}

function appendKeyUsageCostCell(row, item) {
  const cell = element('td', 'key-usage-cost-cell');
  const cost = keyUsageCostSummary(item);
  cell.append(element('span', cost.incomplete ? 'key-usage-cost-incomplete' : '', cost.value));
  if (cost.detail) cell.append(element('small', 'usage-unknown', cost.detail));
  row.append(cell);
}

function keyUsageItemTotalTokens(item) {
  const input = usageNumber(item.input_tokens);
  const output = usageNumber(item.output_tokens);
  return input === null || output === null ? null : input + output;
}

function keyUsageTokenValue(tokens, field) {
  return formatKeyUsageCount(tokens ? tokens[field] : null);
}

function renderKeyUsageSummary(payload) {
  const daily = Array.isArray(payload.daily) ? payload.daily : [];
  const requests = usageNumber(payload.requests) || 0;
  keyUsageRequestCount.textContent = formatKeyUsageCount(payload.requests);
  const inputTokens = sumKeyUsageTokens(daily, 'input_tokens');
  const outputTokens = sumKeyUsageTokens(daily, 'output_tokens');
  keyUsageInputTokens.textContent = formatKeyUsageCount(inputTokens);
  keyUsageOutputTokens.textContent = formatKeyUsageCount(outputTokens);
  keyUsageTotalTokens.textContent = formatKeyUsageCount(
    inputTokens === null || outputTokens === null ? null : inputTokens + outputTokens,
  );

  const unknown = usageNumber(payload.unknown_usage_requests) ?? sumKeyUsageCounts(daily, 'unknown_usage_requests');
  const unpriced = usageNumber(payload.unpriced_requests) ?? sumKeyUsageCounts(daily, 'unpriced_requests');
  const known = usageNumber(payload.known_estimated_cost_usd) ?? sumKeyUsageCosts(daily, 'known_estimated_cost_usd');
  const explicitEstimated = usageNumber(payload.estimated_cost_usd);
  const estimated = explicitEstimated !== null
    ? explicitEstimated
    : requests === 0
      ? 0
      : unknown === 0 && unpriced === 0
        ? known
        : null;
  const cost = keyUsageCostSummary({
    requests,
    estimated_cost_usd: estimated,
    known_estimated_cost_usd: known,
    unknown_usage_requests: unknown,
    unpriced_requests: unpriced,
  });
  keyUsageCost.textContent = cost.value;
  keyUsageCost.classList.toggle('key-usage-cost-incomplete', cost.incomplete);
  keyUsageCostDetail.textContent = cost.detail;

  keyUsageModels.replaceChildren();
  const models = Array.isArray(payload.models) ? payload.models : [];
  if (!models.length) {
    setKeyUsageEmpty(keyUsageModels, '所选日期没有模型用量记录。');
  } else {
    for (const item of models) {
      const row = element('tr');
      for (const value of [item.model, item.provider || '—', formatKeyUsageCount(item.requests), formatKeyUsageCount(keyUsageItemTotalTokens(item))]) {
        row.append(element('td', '', value ?? '—'));
      }
      appendKeyUsageCostCell(row, item);
      keyUsageModels.append(row);
    }
  }

  keyUsageDays.replaceChildren();
  if (!daily.length) {
    setKeyUsageEmpty(keyUsageDays, '所选日期没有用量记录。');
  } else {
    for (const item of daily) {
      const row = element('tr');
      for (const value of [item.date, formatKeyUsageCount(item.requests), formatKeyUsageCount(item.input_tokens), formatKeyUsageCount(item.output_tokens), formatKeyUsageCount(keyUsageItemTotalTokens(item))]) {
        row.append(element('td', '', value ?? '—'));
      }
      appendKeyUsageCostCell(row, item);
      keyUsageDays.append(row);
    }
  }
}

function renderKeyUsageComparison(keys, selectedKey, totalRequests) {
  keyUsageComparison.replaceChildren();
  if (!keys.length) {
    setKeyUsageEmpty(keyUsageComparison, '所选日期没有密钥用量记录。');
    return;
  }
  const sortedKeys = [...keys].sort((first, second) => {
    const requestDifference = (usageNumber(second.requests) || 0) - (usageNumber(first.requests) || 0);
    return requestDifference || String(first.label || '').localeCompare(String(second.label || ''), 'zh-CN');
  });
  for (const key of sortedKeys) {
    const row = element('tr', key.id === selectedKey ? 'key-usage-selected-row' : '');
    const labelCell = element('td');
    const labelButton = element('button', 'key-usage-key-button', key.label || '未知密钥');
    labelButton.type = 'button';
    labelButton.setAttribute('aria-label', `查看 ${key.label || '未知密钥'} 的请求明细`);
    labelButton.addEventListener('click', () => {
      keyUsageKey.value = key.id;
      loadKeyUsage();
    });
    labelCell.append(labelButton);
    row.append(labelCell);
    const requests = usageNumber(key.requests) || 0;
    const percent = totalRequests > 0 ? `${((requests / totalRequests) * 100).toFixed(1)}%` : '—';
    for (const value of [
      formatKeyUsageCount(requests),
      percent,
      formatKeyUsageCount(key.input_tokens),
      formatKeyUsageCount(key.output_tokens),
      formatKeyUsageCount(keyUsageItemTotalTokens(key)),
    ]) {
      row.append(element('td', '', value));
    }
    appendKeyUsageCostCell(row, key);
    keyUsageComparison.append(row);
  }
}

function clearKeyUsageData(message) {
  keyUsageRequestCount.textContent = '—';
  keyUsageInputTokens.textContent = '—';
  keyUsageOutputTokens.textContent = '—';
  keyUsageTotalTokens.textContent = '—';
  keyUsageCost.textContent = '—';
  keyUsageCost.classList.remove('key-usage-cost-incomplete');
  keyUsageCostDetail.textContent = '';
  setKeyUsageEmpty(keyUsageComparison, message);
  setKeyUsageEmpty(keyUsageModels, message);
  setKeyUsageEmpty(keyUsageDays, message);
  setKeyUsageEmpty(keyUsageRequests, message);
  keyUsageDetailLabel.textContent = '选择密钥后显示明细';
}

function renderKeyUsageRequests(requests, selectedKey, keyLabel) {
  keyUsageRequests.replaceChildren();
  if (!selectedKey) {
    keyUsageDetailLabel.textContent = '选择密钥后显示明细';
    setKeyUsageEmpty(keyUsageRequests, '选择一个密钥查看请求明细。');
    return;
  }
  if (!requests.length) {
    keyUsageDetailLabel.textContent = `${keyLabel} · 0 条记录`;
    setKeyUsageEmpty(keyUsageRequests, '所选日期没有该密钥的请求记录。');
    return;
  }

  keyUsageDetailLabel.textContent = `${keyLabel} · ${requests.length.toLocaleString('zh-CN')} 条记录`;
  for (const request of requests) {
    const row = element('tr');
    let createdAt = request.time || '—';
    const parsedDate = new Date(createdAt);
    if (createdAt !== '—' && Number.isFinite(parsedDate.getTime())) {
      createdAt = parsedDate.toLocaleString('zh-CN', { timeZone: 'UTC', hour12: false });
    }
    const tokens = request.tokens;
    const inputTokens = usageNumber(tokens?.input);
    const outputTokens = usageNumber(tokens?.output);
    const totalTokens = inputTokens === null || outputTokens === null ? null : inputTokens + outputTokens;
    for (const value of [createdAt, request.model || '—', request.provider || '—', formatKeyUsageCount(request.status_code), keyUsageTokenValue(tokens, 'input'), keyUsageTokenValue(tokens, 'output'), formatKeyUsageCount(totalTokens)]) {
      row.append(element('td', '', value ?? '—'));
    }
    const estimated = usageNumber(request.estimated_cost_usd);
    const costCell = element('td', request.unknown_usage || request.unpriced ? 'usage-unknown' : 'usage-cost-value',
      estimated !== null ? formatUSD(estimated) : request.unknown_usage ? '用量未知' : request.unpriced ? '价格未设置' : '—');
    row.append(costCell);
    keyUsageRequests.append(row);
  }
}

async function loadKeyUsage() {
  const loadSequence = ++keyUsageLoadSequence;
  const from = keyUsageFrom.value;
  const to = keyUsageTo.value;
  const selectedKey = keyUsageKey.value;
  keyUsageLoadedQuery = null;
  keyUsageExport.disabled = true;
  clearKeyUsageData('正在读取密钥用量…');
  if (from && to && from > to) {
    keyUsageMessage.classList.add('error');
    keyUsageMessage.textContent = '开始日期不能晚于结束日期。';
    return;
  }

  keyUsageMessage.classList.remove('error');
  keyUsageMessage.textContent = '正在读取密钥用量…';
  try {
    const query = keyUsageQuery(from, to, selectedKey);
    const dateQuery = usageQuery(from, to);
    const [keysResult, usageResult] = await Promise.all([
      fetch(`/dashboard/api/key-usage/keys${dateQuery ? `?${dateQuery}` : ''}`, { headers: { Accept: 'application/json' } }),
      fetch(`/dashboard/api/key-usage${query ? `?${query}` : ''}`, { headers: { Accept: 'application/json' } }),
    ]);
    if (!keysResult.ok) throw new Error(await responseError(keysResult, '读取密钥列表失败'));
    if (!usageResult.ok) throw new Error(await responseError(usageResult, '读取密钥用量失败'));
    const [keysPayload, payload] = await Promise.all([keysResult.json(), usageResult.json()]);
    if (loadSequence !== keyUsageLoadSequence) return;
    const keys = Array.isArray(keysPayload.keys) ? keysPayload.keys : [];
    const records = Array.isArray(payload.records) ? payload.records : [];
    renderKeyUsageKeys(keys, selectedKey);
    renderKeyUsageComparison(keys, selectedKey, sumKeyUsageCounts(keys, 'requests'));
    renderKeyUsageSummary(payload);
    const keyLabel = keys.find((key) => key.id === selectedKey)?.label || '所选密钥';
    renderKeyUsageRequests(records, selectedKey, keyLabel);
    keyUsageLoadedQuery = query;
    keyUsageExport.disabled = !selectedKey;
    keyUsageMessage.textContent = selectedKey
      ? `已读取 ${keyLabel} 在所选日期内的用量。`
      : `已读取全部密钥在所选日期内的用量，共 ${formatKeyUsageCount(payload.requests)} 次请求。`;
  } catch (error) {
    if (loadSequence !== keyUsageLoadSequence) return;
    keyUsageLoadedQuery = null;
    keyUsageMessage.classList.add('error');
    keyUsageMessage.textContent = error.message || '读取密钥用量失败。';
    clearKeyUsageData('密钥用量暂时无法读取，请刷新重试。');
    console.error('Could not load API key usage:', error);
  }
}

function invalidateKeyUsageFilters() {
  keyUsageLoadSequence++;
  keyUsageLoadedQuery = null;
  keyUsageExport.disabled = true;
  keyUsageMessage.classList.remove('error');
  keyUsageMessage.textContent = '日期范围已修改，请应用筛选。';
  clearKeyUsageData('日期范围已修改，请应用筛选。');
}

function resetKeyUsageFilters() {
  const today = new Date().toISOString().slice(0, 10);
  keyUsageKey.value = '';
  keyUsageFrom.value = `${today.slice(0, 7)}-01`;
  keyUsageTo.value = today;
  loadKeyUsage();
}

function exportKeyUsageCSV() {
  const from = keyUsageFrom.value;
  const to = keyUsageTo.value;
  const keyID = keyUsageKey.value;
  if (!keyID) {
    keyUsageMessage.classList.add('error');
    keyUsageMessage.textContent = '请先选择一个密钥。';
    return;
  }
  if (keyUsageLoadedQuery !== keyUsageQuery(from, to, keyID)) {
    keyUsageMessage.classList.add('error');
    keyUsageMessage.textContent = '筛选条件已更改或数据尚未加载，请先应用筛选。';
    return;
  }
  if (from && to && from > to) {
    keyUsageMessage.classList.add('error');
    keyUsageMessage.textContent = '开始日期不能晚于结束日期。';
    return;
  }
  const query = keyUsageQuery(from, to, keyID);
  window.location.href = `/dashboard/api/key-usage/export.csv?${query}`;
}

async function getUsageCosts(from, to, model = '') {
  const query = usageQuery(from, to, model);
  const result = await fetch(`/dashboard/api/usage-costs${query ? `?${query}` : ''}`, {
    headers: { Accept: 'application/json' },
  });
  if (!result.ok) throw new Error(await responseError(result, '读取用量账单失败'));
  return result.json();
}

async function getUsageRequests(from, to, model = '') {
  const query = usageQuery(from, to, model);
  const result = await fetch(`/dashboard/api/usage-costs/requests${query ? `?${query}` : ''}`, {
    headers: { Accept: 'application/json' },
  });
  if (!result.ok) throw new Error(await responseError(result, '读取请求明细失败'));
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

function usageRequestStatus(request) {
  const status = String(request.status || '').toLowerCase();
  const statusCode = Number(request.status_code);
  const failed = status === 'failed' || (Number.isFinite(statusCode) && statusCode >= 400);
  const label = status === 'failed' ? '失败' : status === 'completed' ? '已完成' : (request.status || (statusCode ? (failed ? '失败' : '已完成') : '未知'));
  return { failed, label: statusCode ? `${label}（${statusCode}）` : label };
}

function usageRequestCost(request) {
  const cost = usageNumber(request.estimated_cost_usd);
  if (cost !== null) return formatUSD(cost);
  if (request.unknown_usage) return '用量未知';
  if (request.unpriced) return '价格未设置';
  return '—';
}

function usageRequestTime(value) {
  const date = value ? new Date(value) : null;
  if (!date || !Number.isFinite(date.getTime())) return value || '—';
  return date.toLocaleString('zh-CN', { timeZone: 'UTC', hour12: false });
}

function usageRequestTokens(request) {
  const usage = request.usage || {};
  return {
    input: usageNumber(usage.input_tokens),
    output: usageNumber(usage.output_tokens),
    cached: usageNumber(usage.cached_input_tokens),
  };
}

function appendUsageRequestFact(container, label, value) {
  const fact = element('div', 'usage-request-fact');
  fact.append(element('span', '', label), element('strong', '', value || '—'));
  container.append(fact);
}

function renderUsageRequests(requests) {
  usageRequestBody.replaceChildren();
  usageRequestCount.textContent = `${requests.length.toLocaleString('zh-CN')} 条请求`;
  if (!requests.length) {
    const empty = element('td', 'table-empty', '所选日期和模型范围内暂无请求记录。');
    empty.colSpan = 10;
    const row = element('tr');
    row.append(empty);
    usageRequestBody.append(row);
    return;
  }

  for (const request of requests) {
    const row = element('tr');
    const time = usageRequestTime(request.created_at);
    const modelCell = element('td');
    modelCell.append(element('div', 'usage-model', request.model || '未知模型'));
    if (request.provider) modelCell.append(element('div', 'usage-provider', request.provider));
    const status = usageRequestStatus(request);
    const statusCell = element('td');
    statusCell.append(element('span', `usage-request-status${status.failed ? ' failed' : ''}`, status.label));
    const tokens = usageRequestTokens(request);
    row.append(
      element('td', 'usage-date', time),
      modelCell,
      statusCell,
      element('td', 'request-latency', requestInsightsLatency(request.latency_ms)),
      element('td', 'request-latency', requestInsightsLatency(request.first_token_ms)),
      element('td', 'request-latency', requestOutputDuration(request.output_duration_ms)),
      element('td', 'usage-token-count', tokens.input === null ? '未知' : tokens.input.toLocaleString('zh-CN')),
      element('td', 'usage-token-count', tokens.output === null ? '未知' : tokens.output.toLocaleString('zh-CN')),
      element('td', 'usage-cost-value', usageRequestCost(request)),
    );

    const detailCell = element('td');
    const toggle = element('button', 'text-button usage-request-toggle', '查看');
    toggle.type = 'button';
    toggle.setAttribute('aria-expanded', 'false');
    detailCell.append(toggle);
    const facts = element('div', 'usage-request-facts');
    appendUsageRequestFact(facts, '请求 ID', request.id);
    appendUsageRequestFact(facts, '时间（UTC）', time);
    appendUsageRequestFact(facts, '模型', request.model || '未知模型');
    appendUsageRequestFact(facts, '服务商', request.provider || '—');
    appendUsageRequestFact(facts, '状态', status.label);
    appendUsageRequestFact(facts, '总延迟', requestInsightsLatencyDetail(request.latency_ms));
    appendUsageRequestFact(facts, '首 Token 等待', requestInsightsLatencyDetail(request.first_token_ms));
    appendUsageRequestFact(facts, '后续输出耗时', requestOutputDuration(request.output_duration_ms));
    appendUsageRequestFact(facts, '输入令牌', tokens.input === null ? '用量未知' : tokens.input.toLocaleString('zh-CN'));
    appendUsageRequestFact(facts, '输出令牌', tokens.output === null ? '用量未知' : tokens.output.toLocaleString('zh-CN'));
    appendUsageRequestFact(facts, '缓存输入令牌', tokens.cached === null ? '未记录' : tokens.cached.toLocaleString('zh-CN'));
    appendUsageRequestFact(facts, '估算费用', usageRequestCost(request));
    if (request.unknown_usage) appendUsageRequestFact(facts, '费用说明', '缺少令牌用量或用量数据无效');
    else if (request.unpriced) appendUsageRequestFact(facts, '费用说明', '尚未设置该模型的输入和输出单价');
    row.append(detailCell);
    const detailRow = element('tr', 'usage-request-detail-row');
    detailRow.hidden = true;
    const detailCellContent = element('td');
    detailCellContent.colSpan = 10;
    detailCellContent.append(facts);
    detailRow.append(detailCellContent);
    toggle.addEventListener('click', () => {
      detailRow.hidden = !detailRow.hidden;
      toggle.setAttribute('aria-expanded', String(!detailRow.hidden));
      toggle.textContent = detailRow.hidden ? '查看' : '收起';
    });
    usageRequestBody.append(row);
    usageRequestBody.append(detailRow);
  }
}

function renderUsageModelOptions(summary, routeModels, prices, selectedModel) {
  const names = new Set();
  const addModel = (value) => {
    const name = typeof value === 'string' ? value : value?.model || value?.alias || '';
    if (name) names.add(name);
  };
  for (const model of Array.isArray(summary.days) ? summary.days : []) addModel(model);
  for (const model of Array.isArray(summary.models) ? summary.models : []) addModel(model);
  for (const model of routeModels) addModel(model);
  for (const price of prices) addModel(price);
  if (selectedModel) names.add(selectedModel);

  usageModel.replaceChildren(new Option('全部模型', ''));
  for (const name of [...names].sort((a, b) => a.localeCompare(b))) {
    usageModel.add(new Option(name, name));
  }
  usageModel.value = selectedModel;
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
    await Promise.all([loadUsageCosts(), loadKeyUsage()]);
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
  const model = usageModel.value;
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
    const [selected, month, requestsPayload, available, routeResult] = await Promise.all([
      getUsageCosts(from, to, model),
      from === monthFrom && to === today ? getUsageCosts(from, to, model) : getUsageCosts(monthFrom, today, model),
      getUsageRequests(from, to, model),
      model ? getUsageCosts(from, to) : Promise.resolve(null),
      fetch('/dashboard/api/route-preview', { headers: { Accept: 'application/json' } }),
    ]);
    const routePayload = routeResult.ok ? await routeResult.json() : { models: [] };
    const selectedRows = Array.isArray(selected.days) ? selected.days : [];
    const monthRows = Array.isArray(month.days) ? month.days : [];
    const prices = Array.isArray(selected.prices) ? selected.prices : [];
    const routeModels = Array.isArray(routePayload.models) ? routePayload.models : [];
    renderUsageSummary(selectedRows, monthRows, today);
    renderUsageRows(selectedRows);
    renderUsageRequests(Array.isArray(requestsPayload.requests) ? requestsPayload.requests : []);
    renderUsageModelOptions(available || selected, routeModels, prices, model);
    renderUsagePrices(routeModels, prices);
    document.querySelector('#usage-pricing-basis').textContent = selected.pricing_basis || '费用按当前填写的单价回算；缓存单价留空时按输入单价计。';
    usageMessage.textContent = `${selectedRows.length} 条按日、按模型汇总记录，${requestsPayload.requests?.length || 0} 条单次请求记录。`;
  } catch (error) {
    usageMessage.classList.add('error');
    usageMessage.textContent = error.message || '读取用量账单失败。';
    usageSummaryBody.replaceChildren();
    const empty = element('td', 'table-empty', '账单暂时无法读取，请刷新重试。');
    empty.colSpan = 8;
    const row = element('tr');
    row.append(empty);
    usageSummaryBody.append(row);
    usageRequestCount.textContent = '请求记录暂不可用';
    const requestEmpty = element('td', 'table-empty', '请求明细暂时无法读取，请刷新重试。');
    requestEmpty.colSpan = 10;
    const requestRow = element('tr');
    requestRow.append(requestEmpty);
    usageRequestBody.replaceChildren(requestRow);
    console.error('Could not load usage costs:', error);
  }
}

function exportUsageCSV() {
  if (usageFrom.value && usageTo.value && usageFrom.value > usageTo.value) {
    usageMessage.classList.add('error');
    usageMessage.textContent = '开始日期不能晚于结束日期。';
    return;
  }
  const query = usageQuery(usageFrom.value, usageTo.value, usageModel.value);
  window.location.href = `/dashboard/api/usage-costs/export.csv${query ? `?${query}` : ''}`;
}

function exportUsageRequestsCSV() {
  if (usageFrom.value && usageTo.value && usageFrom.value > usageTo.value) {
    usageMessage.classList.add('error');
    usageMessage.textContent = '开始日期不能晚于结束日期。';
    return;
  }
  const query = usageQuery(usageFrom.value, usageTo.value, usageModel.value);
  window.location.href = `/dashboard/api/usage-costs/requests/export.csv${query ? `?${query}` : ''}`;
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
  submittedImage.alt = `已提交的图片：${image.name}`;
  response.append(submittedImage);
}

function parseSSEEvent(rawEvent) {
  const data = rawEvent.split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).trimStart())
    .join('\n');
  if (!data) return null;
  if (data.trim() === '[DONE]') return { done: true };
  return { done: false, chunk: JSON.parse(data) };
}

function renderStreamEvent(rawEvent, onText) {
  try {
    const event = parseSSEEvent(rawEvent);
    if (!event) return false;
    if (event.done) return true;
    const chunk = event.chunk;
    const delta = chunk.choices?.[0]?.delta?.content;
    if (typeof delta === 'string' && delta) {
      appendResponse(delta);
      onText(delta);
    }
    if (chunk.usage) responseMeta.textContent = formatUsage(chunk.usage);
    return false;
  } catch (error) {
    console.error('Could not parse a streamed response chunk:', error);
    return false;
  }
}

async function streamResponse(result, startedAt, onFirstContent) {
  if (!result.body) throw new Error('上游未返回响应数据流。');
  const reader = result.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let completed = false;
  let firstContentElapsed = null;
  const consumeEvent = (rawEvent) => {
    completed = renderStreamEvent(rawEvent, (text) => {
      if (firstContentElapsed === null && text.trim()) {
        firstContentElapsed = performance.now() - startedAt;
        onFirstContent(firstContentElapsed);
        responseTime.textContent = `首段正文：${formatElapsed(firstContentElapsed)}（网关观测） · 正在生成`;
      }
    }) || completed;
  };

  while (true) {
    const { value, done } = await reader.read();
    buffer = (buffer + decoder.decode(value || new Uint8Array(), { stream: !done })).replace(/\r\n/g, '\n');
    let boundary;
    while ((boundary = buffer.indexOf('\n\n')) !== -1) {
      const rawEvent = buffer.slice(0, boundary);
      buffer = buffer.slice(boundary + 2);
      consumeEvent(rawEvent);
    }
    if (done) break;
  }
  if (buffer.trim()) consumeEvent(buffer);
  return { completed, firstContentElapsed };
}

function updateChatResponseTime(startedAt, stream, firstContentElapsed) {
  const total = formatElapsed(performance.now() - startedAt);
  responseTime.textContent = stream
    ? `首段正文：${firstContentElapsed === null ? '未收到' : formatElapsed(firstContentElapsed)}（网关观测） · 总耗时：${total}`
    : `耗时：${total}`;
}

function showStreamInterruption(startedAt, firstContentElapsed, stopped) {
  updateChatResponseTime(startedAt, true, firstContentElapsed);
  const message = stopped
    ? '已停止生成，已保留已收到的正文。'
    : '上游响应中断，已保留已收到的正文。';
  const placeholder = response.querySelector('.response-placeholder');
  if (placeholder) placeholder.textContent = stopped ? '已停止生成，尚未收到正文。' : '上游响应中断，尚未收到正文。';
  responseErrorPanel.textContent = message;
  responseErrorPanel.hidden = false;
  setChatStatus(message, !stopped);
}

function showResponseRoute(result, requestedModel, responseModelName = '') {
  const routedModel = result.headers.get('X-LLM-Router-Model') || responseModelName || requestedModel;
  const requested = result.headers.get('X-LLM-Router-Requested-Model') || requestedModel;
  const fallbackHeader = result.headers.get('X-LLM-Router-Fallback') || '';
  const didFallback = fallbackHeader
    ? ['true', '1', 'yes'].includes(fallbackHeader.toLowerCase())
    : routedModel !== requested;
  responseModel.textContent = didFallback
    ? `模型：${routedModel}（故障切换自 ${requested}）`
    : `模型：${routedModel}`;
  responseModel.classList.toggle('fallback-used', didFallback);
}

function normalizePlaygroundHistoryEntry(entry) {
  if (!entry || typeof entry !== 'object' || typeof entry.id !== 'string' || typeof entry.createdAt !== 'string') return null;
  const createdAt = new Date(entry.createdAt);
  if (Number.isNaN(createdAt.getTime())) return null;
  const statusValues = ['已完成', '请求失败', '已停止', '已中断'];
  const actionValues = ['发送', '重放'];
  return {
    id: entry.id.slice(0, 80),
    createdAt: createdAt.toISOString(),
    model: typeof entry.model === 'string' ? entry.model.slice(0, 120) : '',
    stream: entry.stream === true,
    messageCount: Number.isInteger(entry.messageCount) ? Math.min(Math.max(entry.messageCount, 0), 100) : 0,
    hasImage: entry.hasImage === true,
    action: actionValues.includes(entry.action) ? entry.action : '发送',
    status: statusValues.includes(entry.status) ? entry.status : '已完成',
    durationMs: Number.isFinite(entry.durationMs) ? Math.max(0, Math.round(entry.durationMs)) : 0,
  };
}

function readPlaygroundHistory() {
  try {
    const saved = JSON.parse(localStorage.getItem(playgroundHistoryStorageKey) || '[]');
    return Array.isArray(saved)
      ? saved.map(normalizePlaygroundHistoryEntry).filter(Boolean).slice(0, playgroundHistoryLimit)
      : [];
  } catch {
    return [];
  }
}

function persistPlaygroundHistory() {
  try {
    localStorage.setItem(playgroundHistoryStorageKey, JSON.stringify(playgroundHistory));
  } catch {
    setChatStatus('无法保存本地请求摘要；本页仍可继续使用。', true);
  }
}

function renderPlaygroundHistory() {
  playgroundHistoryList.replaceChildren();
  playgroundHistoryClear.disabled = playgroundHistory.length === 0;
  if (!playgroundHistory.length) {
    playgroundHistoryList.append(element('p', 'playground-history-empty', '本页还没有发送过请求。'));
    return;
  }

  for (const entry of playgroundHistory) {
    const item = element('div', 'playground-history-item');
    item.setAttribute('role', 'listitem');
    const details = element('div', 'playground-history-details');
    const model = element('span', 'playground-history-model', entry.model || '未知模型');
    const metadata = [
      new Date(entry.createdAt).toLocaleString('zh-CN', { hour12: false }),
      entry.action,
      `${entry.messageCount} 条消息`,
      entry.stream ? '流式' : '非流式',
      entry.hasImage ? '含图片' : '',
      `${entry.durationMs} 毫秒`,
    ].filter(Boolean);
    const meta = element('span', 'playground-history-meta', metadata.join(' · '));
    const statusClass = entry.status === '请求失败' ? 'failed'
      : entry.status === '已停止' ? 'stopped'
        : entry.status === '已中断' ? 'interrupted' : '';
    const status = element('span', `playground-history-status${statusClass ? ` ${statusClass}` : ''}`, entry.status);
    details.append(model, meta, status);

    const replay = element('button', 'text-button playground-history-replay', '重放');
    replay.type = 'button';
    const replayRequest = playgroundHistoryReplayRequests.get(entry.id);
    replay.disabled = !replayRequest || sendButton.disabled;
    replay.title = replayRequest ? '在当前页面重新发送此请求' : '刷新页面后只保留摘要，无法重放';
    replay.addEventListener('click', () => replayPlaygroundHistoryEntry(entry.id));
    item.append(details, replay);
    playgroundHistoryList.append(item);
  }
}

function savePlaygroundHistoryEntry(request, submittedImage, action, status, startedAt, historyEpoch) {
  if (historyEpoch !== playgroundHistoryEpoch) return;
  const entry = normalizePlaygroundHistoryEntry({
    id: globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`,
    createdAt: new Date().toISOString(),
    model: request.model,
    stream: request.stream,
    messageCount: request.messages?.length || 0,
    hasImage: Boolean(submittedImage),
    action,
    status,
    durationMs: performance.now() - startedAt,
  });
  if (!entry) return;
  playgroundHistoryReplayRequests.set(entry.id, {
    request: JSON.parse(JSON.stringify(request)),
    submittedImage: submittedImage ? { dataURL: submittedImage.dataURL } : null,
  });
  playgroundHistory = [entry, ...playgroundHistory].slice(0, playgroundHistoryLimit);
  const keptIDs = new Set(playgroundHistory.map((historyEntry) => historyEntry.id));
  for (const id of playgroundHistoryReplayRequests.keys()) {
    if (!keptIDs.has(id)) playgroundHistoryReplayRequests.delete(id);
  }
  persistPlaygroundHistory();
}

async function replayPlaygroundHistoryEntry(id) {
  const snapshot = playgroundHistoryReplayRequests.get(id);
  if (!snapshot || sendButton.disabled) return;
  await executeChatRequest(
    JSON.parse(JSON.stringify(snapshot.request)),
    snapshot.submittedImage ? { dataURL: snapshot.submittedImage.dataURL } : null,
    '重放',
  );
}

async function executeChatRequest(request, submittedImage, action) {
  const historyEpoch = playgroundHistoryEpoch;
  const startedAt = performance.now();
  const stream = request.stream;
  const controller = stream ? new AbortController() : null;
  let streamStarted = false;
  let firstContentElapsed = null;
  let historyStatus = '已完成';
  playgroundRequestController = controller;
  sendButton.disabled = true;
  renderPlaygroundHistory();
  stopStreamButton.hidden = !stream;
  stopStreamButton.disabled = !stream;
  setChatStatus('正在等待模型响应…');
  response.replaceChildren();
  appendSubmittedImage(submittedImage);
  response.append(element('span', 'response-placeholder', '正在等待响应…'));
  responseModel.textContent = `模型：${request.model}`;
  responseMeta.textContent = '';
  responseTime.textContent = '';
  responseErrorPanel.textContent = '';
  responseErrorPanel.hidden = true;

  try {
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: stream ? 'text/event-stream' : 'application/json' },
      body: JSON.stringify(request),
      ...(controller ? { signal: controller.signal } : {}),
    });
    if (!result.ok) {
      const detail = await result.text();
      throw new Error(detail || `请求失败（${result.status}）`);
    }

    if (stream) {
      streamStarted = true;
      const streamResult = await streamResponse(result, startedAt, (elapsed) => {
        firstContentElapsed = elapsed;
      });
      firstContentElapsed = streamResult.firstContentElapsed;
      if (!streamResult.completed) {
        showStreamInterruption(startedAt, firstContentElapsed, false);
        historyStatus = controller.signal.aborted ? '已停止' : '已中断';
        await loadRequests();
        return;
      }
      showResponseRoute(result, request.model);
    } else {
      const payload = await result.json();
      const content = payload.choices?.[0]?.message?.content;
      if (typeof content === 'string') appendResponse(content);
      if (payload.usage) responseMeta.textContent = formatUsage(payload.usage);
      showResponseRoute(result, request.model, payload.model || '');
    }
    updateChatResponseTime(startedAt, stream, firstContentElapsed);
    if (response.querySelector('.response-placeholder')) response.replaceChildren(element('span', 'response-placeholder', '模型未返回文本内容。'));
    setChatStatus('响应完成');
    await loadRequests();
  } catch (error) {
    const stopped = controller?.signal.aborted || error.name === 'AbortError';
    if (streamStarted && (stopped || streamStarted)) {
      showStreamInterruption(startedAt, firstContentElapsed, stopped);
      historyStatus = stopped ? '已停止' : '已中断';
      if (!stopped) console.error('Chat stream was interrupted:', error);
      await loadRequests();
      return;
    }
    updateChatResponseTime(startedAt, stream, firstContentElapsed);
    response.replaceChildren();
    appendSubmittedImage(submittedImage);
    response.append(element('span', 'response-placeholder', '请求失败，请查看上方错误信息。'));
    responseErrorPanel.textContent = error.message || '无法完成此请求。';
    responseErrorPanel.hidden = false;
    setChatStatus('请求失败', true);
    historyStatus = '请求失败';
    console.error('Chat request failed:', error);
    await loadRequests();
  } finally {
    if (playgroundRequestController === controller) playgroundRequestController = null;
    stopStreamButton.hidden = true;
    stopStreamButton.disabled = true;
    sendButton.disabled = false;
    savePlaygroundHistoryEntry(request, submittedImage, action, historyStatus, startedAt, historyEpoch);
    renderPlaygroundHistory();
  }
}

async function sendMessage(event) {
  event.preventDefault();
  const request = currentChatRequest();
  if (!request) return;
  const submittedImage = attachedImage;
  await executeChatRequest(request, submittedImage, '发送');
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
    templateModel.add(new Option('尚未配置模型', ''));
    templateModel.disabled = true;
    templateSendButton.disabled = true;
    return;
  }
  for (const model of chatModels) templateModel.add(new Option(model.id, model.id));
  if (chatModels.some((model) => model.id === selected)) templateModel.value = selected;
  else templateModel.selectedIndex = 0;
  templateModel.disabled = false;
  templateSendButton.disabled = !selectedPromptTemplateID;
}

function clearTemplatePreview() {
  renderedTemplatePrompt = null;
  templatePreview.hidden = true;
  templatePreviewText.textContent = '';
  templateRenderStatus.textContent = '';
  templateRenderStatus.classList.remove('error');
  templateOpenChatButton.disabled = true;
  clearTemplateResult();
}

function clearTemplateResult() {
  promptTemplateRunVersion++;
  templateResult.hidden = true;
  templateResultModel.textContent = '';
  templateResultStatus.textContent = '';
  templateResultStatus.classList.remove('error');
  templateResultText.textContent = '';
  templateCopyResultButton.disabled = true;
  templateCopyResultButton.textContent = '复制回答';
  templateSendButton.disabled = !templateModel.value || !selectedPromptTemplateID;
}

function renderTemplateFields(names) {
  templateFields.replaceChildren();
  if (!names.length) {
    templateFields.append(element('p', 'template-no-fields', '此模板没有可填写字段。'));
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
    input.placeholder = `填写${name.replaceAll('_', ' ')}`;
    input.addEventListener('input', clearTemplatePreview);
    field.append(label, input);
    templateFields.append(field);
  }
}

function renderPromptTemplateLibrary() {
  templateCount.textContent = String(promptTemplates.length);
  templateList.replaceChildren();
  if (!promptTemplates.length) {
    templateListStatus.textContent = '尚无已保存的提示词模板。请新建模板或导入 JSON 文件。';
    return;
  }
  templateListStatus.textContent = '';
  for (const template of promptTemplates) {
    const item = element('div', `template-list-item${template.id === selectedPromptTemplateID ? ' active' : ''}`);
    const open = element('button', 'template-list-open', template.name || '未命名模板');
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

  templateSelectedName.textContent = template.name || '未命名模板';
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
  templateEditorTitle.textContent = template ? '编辑模板' : '新建模板';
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
    if (!result.ok) throw new Error(await responseError(result, '无法读取模板'));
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
    templateListStatus.textContent = error.message || '无法读取模板';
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
    if (!result.ok) throw new Error(await responseError(result, '无法保存模板'));
    const saved = await result.json();
    editingPromptTemplateID = '';
    await loadPromptTemplates(saved.id || selectedPromptTemplateID);
    setTemplateMessage(`已保存“${saved.name || body.name}”。`);
  } catch (error) {
    setTemplateEditorMessage(error.message || '无法保存模板', true);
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
    if (!result.ok) throw new Error(await responseError(result, '无法复制模板'));
    const duplicate = await result.json();
    await loadPromptTemplates(duplicate.id);
    setTemplateMessage(`已复制“${template.name}”。`);
  } catch (error) {
    setTemplateMessage(error.message || '无法复制模板', true);
  }
}

async function deletePromptTemplate() {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  if (!template || !window.confirm(`确定删除模板“${template.name}”吗？`)) return;
  try {
    const result = await promptTemplateRequest(`/dashboard/api/prompt-templates/${encodeURIComponent(template.id)}`, 'DELETE');
    if (!result.ok) throw new Error(await responseError(result, '无法删除模板'));
    selectedPromptTemplateID = '';
    await loadPromptTemplates();
    setTemplateMessage(`已删除“${template.name}”。`);
  } catch (error) {
    setTemplateMessage(error.message || '无法删除模板', true);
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
  templateRenderStatus.textContent = '正在生成预览…';
  try {
    const result = await promptTemplateRequest('/dashboard/api/prompt-templates/render', 'POST', {
      prompt: template.prompt,
      values,
    });
    if (!result.ok) throw new Error(await responseError(result, '无法生成提示词'));
    const payload = await result.json();
    renderedTemplatePrompt = typeof payload.rendered_prompt === 'string' ? payload.rendered_prompt : '';
    templatePreviewText.textContent = renderedTemplatePrompt;
    templatePreviewCount.textContent = `${renderedTemplatePrompt.length.toLocaleString()} 个字符`;
    templatePreview.hidden = false;
    templateRenderStatus.textContent = '预览内容与即将在对话中使用的提示词一致。';
    templateOpenChatButton.disabled = !templateModel.value;
  } catch (error) {
    renderedTemplatePrompt = null;
    templatePreview.hidden = false;
    templatePreviewText.textContent = '';
    templateRenderStatus.textContent = error.message || '无法生成提示词';
    templateRenderStatus.classList.add('error');
    templateOpenChatButton.disabled = true;
  } finally {
    templateRenderButton.disabled = false;
  }
}

async function runPromptTemplate() {
  const template = promptTemplates.find((item) => item.id === selectedPromptTemplateID);
  if (!template || !templateModel.value) return;
  const values = Object.fromEntries(
    [...templateFields.querySelectorAll('[data-template-field]')]
      .map((input) => [input.dataset.templateField, input.value]),
  );
  const requestVersion = ++promptTemplateRunVersion;
  const model = templateModel.value;
  templateSendButton.disabled = true;
  templateResult.hidden = false;
  templateResultModel.textContent = model;
  templateResultStatus.textContent = '正在发送请求…';
  templateResultStatus.classList.remove('error');
  templateResultText.textContent = '';
  templateCopyResultButton.disabled = true;
  templateCopyResultButton.textContent = '复制回答';

  try {
    const result = await promptTemplateRequest(
      `/dashboard/api/prompt-templates/${encodeURIComponent(template.id)}/run`,
      'POST',
      { model, values },
    );
    if (!result.ok) throw new Error(await responseError(result, '模型请求失败'));
    const payload = await result.json();
    if (requestVersion !== promptTemplateRunVersion) return;

    renderedTemplatePrompt = typeof payload.rendered_prompt === 'string' ? payload.rendered_prompt : '';
    templatePreviewText.textContent = renderedTemplatePrompt;
    templatePreviewCount.textContent = `${renderedTemplatePrompt.length.toLocaleString()} 个字符`;
    templatePreview.hidden = false;
    templateRenderStatus.textContent = '已发送的提示词';
    templateOpenChatButton.disabled = !templateModel.value;

    const content = payload.completion?.choices?.[0]?.message?.content;
    const answer = typeof content === 'string'
      ? content
      : (Array.isArray(content)
        ? content.map((part) => typeof part?.text === 'string' ? part.text : '').join('')
        : '');
    templateResultModel.textContent = payload.completion?.model || model;
    templateResultText.textContent = answer;
    templateResultStatus.textContent = answer ? '请求完成' : '请求完成，模型未返回文本内容。';
    templateCopyResultButton.disabled = !answer;
  } catch (error) {
    if (requestVersion !== promptTemplateRunVersion) return;
    templateResultStatus.textContent = error.message || '模型请求失败';
    templateResultStatus.classList.add('error');
  } finally {
    if (requestVersion === promptTemplateRunVersion) {
      templateSendButton.disabled = !templateModel.value || !selectedPromptTemplateID;
    }
  }
}

async function copyPromptTemplateResult() {
  if (!templateResultText.textContent) return;
  const copied = await copyText(templateResultText.textContent);
  templateCopyResultButton.textContent = copied ? '已复制' : '复制失败';
  if (!copied) templateResultStatus.textContent = '复制失败，请检查浏览器剪贴板权限。';
}

function openRenderedTemplateInChat() {
  if (renderedTemplatePrompt === null || !templateModel.value) return;
  renderConversationModelOptions(templateModel.value);
  conversationModel.value = templateModel.value;
  conversationPrompt.value = renderedTemplatePrompt;
  preserveConversationPrompt = true;
  setConversationStatus('模板提示词已准备就绪，可以发送。');
  document.querySelector('#chat-workspace').scrollIntoView({ behavior: 'smooth', block: 'start' });
  conversationPrompt.focus({ preventScroll: true });
}

async function importPromptTemplates() {
  const file = templateImportFile.files?.[0];
  if (!file) return;
  try {
    const imported = JSON.parse(await file.text());
    const result = await promptTemplateRequest('/dashboard/api/prompt-templates/import', 'POST', imported);
    if (!result.ok) throw new Error(await responseError(result, '无法导入模板'));
    const payload = await result.json();
    await loadPromptTemplates(payload.templates?.[0]?.id || selectedPromptTemplateID);
    setTemplateMessage(`已导入 ${payload.imported ?? payload.templates?.length ?? 0} 个模板。`);
  } catch (error) {
    setTemplateMessage(error.message || '无法导入模板', true);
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
    conversationModel.add(new Option('尚未配置模型', ''));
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
    title: conversationTitle.value.trim() || '新对话',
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
    conversationMessages.append(element('p', 'conversation-empty', '请先配置模型，然后开始对话。'));
    return;
  }

  for (const message of messages) {
    const item = element('article', `conversation-message ${message.role === 'assistant' ? 'assistant' : 'user'}`);
    const heading = element('div', 'conversation-message-heading');
    heading.append(element('span', '', message.role === 'assistant' ? '助手' : '你'));
    if (message.model) heading.append(element('span', 'conversation-message-model', message.model));
    if (message.role === 'assistant') {
      const status = element('span', 'conversation-message-status');
      renderConversationMessageStatus(message, status);
      heading.append(status);
    }
    const text = element('p', 'conversation-message-text', message.content || '');
    item.append(heading, text);
    if (message.role === 'assistant') {
      const details = element('p', 'conversation-message-details');
      renderConversationMessageDetails(message, details);
      item.append(details);
    }
    conversationMessages.append(item);
  }
  conversationMessages.scrollTop = conversationMessages.scrollHeight;
}

function renderSavedConversations() {
  conversationList.replaceChildren();
  if (!savedConversations.length) {
    conversationListStatus.textContent = '尚无已保存的对话';
    return;
  }
  conversationListStatus.textContent = '';
  for (const conversation of savedConversations) {
    const item = element('div', `conversation-item${conversation.id === activeConversation?.id ? ' active' : ''}`);
    const open = element('button', 'conversation-open', conversation.title || '新对话');
    open.type = 'button';
    open.title = conversation.title || '新对话';
    open.addEventListener('click', () => openConversation(conversation.id));
    const updated = conversation.updated_at ? new Date(conversation.updated_at) : null;
    const updatedLabel = updated && Number.isFinite(updated.getTime()) ? updated.toLocaleDateString() : '';
    item.append(open, element('span', 'conversation-item-meta', updatedLabel));

    const actions = element('div', 'conversation-item-actions');
    const rename = element('button', 'text-button', '重命名');
    rename.type = 'button';
    rename.addEventListener('click', () => renameConversation(conversation));
    const remove = element('button', 'text-button', '删除');
    remove.type = 'button';
    remove.addEventListener('click', () => deleteConversation(conversation));
    actions.append(rename, remove);
    item.append(actions);
    conversationList.append(item);
  }
}

function renderActiveConversation() {
  conversationTitle.value = activeConversation?.title || '新对话';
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
    if (!result.ok) throw new Error(await responseError(result, '无法读取对话'));
    const payload = await result.json();
    savedConversations = Array.isArray(payload.chats) ? payload.chats : [];
    renderSavedConversations();
    if (!activeConversation && savedConversations.length) await openConversation(savedConversations[0].id);
    else if (!activeConversation) renderActiveConversation();
  } catch (error) {
    conversationListStatus.textContent = error.message || '无法读取已保存的对话';
    setConversationStatus('对话存储不可用', true);
  }
}

async function openConversation(id) {
  if (conversationBusy || !id) return;
  try {
    const result = await conversationRequest(`/dashboard/api/chats/${encodeURIComponent(id)}`);
    if (!result.ok) throw new Error(await responseError(result, '无法打开对话'));
    activeConversation = await result.json();
    renderActiveConversation();
    setConversationStatus('已重新打开对话');
  } catch (error) {
    setConversationStatus(error.message || '无法打开对话', true);
  }
}

async function createConversation() {
  const body = {
    title: conversationTitle.value.trim() || '新对话',
    system_instruction: systemInstruction.value,
    model: conversationModel.value,
    messages: [],
  };
  const result = await conversationRequest('/dashboard/api/chats', 'POST', body);
  if (!result.ok) throw new Error(await responseError(result, '无法创建对话'));
  activeConversation = await result.json();
  renderActiveConversation();
  await loadSavedConversations();
  setConversationStatus('对话已保存');
  return activeConversation;
}

async function createNewConversation() {
  if (conversationBusy) return;
  if (!conversationModel.value) {
    setConversationStatus('请先配置模型，再开始对话。', true);
    return;
  }
  activeConversation = null;
  conversationTitle.value = '新对话';
  systemInstruction.value = '';
  renderConversationMessages();
  try {
    await createConversation();
  } catch (error) {
    setConversationStatus(error.message || '无法创建对话', true);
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
  if (!result.ok) throw new Error(await responseError(result, '无法保存对话'));
  const saved = await result.json();
  activeConversation = { ...activeConversation, ...saved };
  const index = savedConversations.findIndex((conversation) => conversation.id === activeConversation.id);
  if (index === -1) savedConversations.unshift(activeConversation);
  else savedConversations[index] = activeConversation;
  renderSavedConversations();
}

async function saveConversationFields() {
  if (!activeConversation?.id || conversationBusy) return;
  activeConversation.title = conversationTitle.value.trim() || '新对话';
  activeConversation.system_instruction = systemInstruction.value;
  activeConversation.model = conversationModel.value;
  try {
    await saveCurrentConversation();
    setConversationStatus('对话已保存');
  } catch (error) {
    setConversationStatus(error.message || '无法保存对话', true);
  }
}

async function renameConversation(conversation) {
  const title = window.prompt('对话名称', conversation.title || '新对话');
  if (title === null || !title.trim()) return;
  if (activeConversation?.id === conversation.id) conversationTitle.value = title.trim();
  else {
    try {
      const path = `/dashboard/api/chats/${encodeURIComponent(conversation.id)}`;
      const detailsResult = await conversationRequest(path);
      if (!detailsResult.ok) throw new Error(await responseError(detailsResult, '无法读取对话'));
      const details = await detailsResult.json();
      const result = await conversationRequest(path, 'PUT', { ...details, title: title.trim() });
      if (!result.ok) throw new Error(await responseError(result, '无法重命名对话'));
      await result.json();
      await loadSavedConversations();
      return;
    } catch (error) {
      setConversationStatus(error.message || '无法重命名对话', true);
      return;
    }
  }
  await saveConversationFields();
}

async function deleteConversation(conversation) {
  if (!window.confirm(`确定删除对话“${conversation.title || '新对话'}”吗？`)) return;
  try {
    const result = await conversationRequest(`/dashboard/api/chats/${encodeURIComponent(conversation.id)}`, 'DELETE');
    if (!result.ok) throw new Error(await responseError(result, '无法删除对话'));
    if (activeConversation?.id === conversation.id) activeConversation = null;
    await loadSavedConversations();
    renderActiveConversation();
    setConversationStatus('对话已删除');
  } catch (error) {
    setConversationStatus(error.message || '无法删除对话', true);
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
    throw new Error(message || '服务商返回了流式响应错误。');
  }
  return chunk?.choices?.[0]?.delta?.content;
}

function renderConversationMessageDetails(message, detailsNode) {
  if (!detailsNode) return;
  const details = [
    message.route_model ? `实际路由模型：${message.route_model}` : '',
    message.provider ? `服务商：${message.provider}` : '',
    message.upstream_model ? `上游模型：${message.upstream_model}` : '',
    Number.isFinite(message.latency_ms) ? `耗时：${formatElapsed(message.latency_ms)}` : '',
    formatUsage(message.usage),
  ].filter(Boolean);
  if (message.route_attempts?.length) {
    const attempts = message.route_attempts.map((attempt) => {
      const labels = { success: '成功', succeeded: '成功', failure: '失败', failed: '失败', error: '失败' };
      const outcome = labels[attempt.result?.toLowerCase()] || attempt.result || '未知';
      const upstreamModel = attempt.upstream_model ? ` / ${attempt.upstream_model}` : '';
      const statusCode = Number.isFinite(attempt.status_code) ? `，HTTP ${attempt.status_code}` : '';
      return `第 ${attempt.attempt} 次：${attempt.model} → ${attempt.upstream}${upstreamModel}（${outcome}${statusCode}，${attempt.duration_ms} ms）`;
    });
    const snapshotLabel = message.route_attempts_at_start ? '（响应开始时记录）' : '';
    details.push(`路由尝试${snapshotLabel}：${attempts.join('；')}`);
  }
  detailsNode.textContent = details.join('\n');
  detailsNode.hidden = details.length === 0;
}

async function streamConversationResponse(result, assistant, responseNode) {
  if (!result.body) throw new Error('上游未返回响应数据流。');
  const reader = result.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let complete = false;
  const consume = (rawEvent) => {
    const event = parseSSEEvent(rawEvent);
    if (!event) return;
    if (event.done) {
      complete = true;
      return;
    }
    const chunk = event.chunk;
    const delta = conversationStreamDelta(chunk);
    if (typeof delta === 'string' && delta) {
      assistant.content += delta;
      responseNode.append(document.createTextNode(delta));
      conversationMessages.scrollTop = conversationMessages.scrollHeight;
    }
    if (chunk?.usage) assistant.usage = chunk.usage;
    if (chunk?.model) assistant.response_model = chunk.model;
  };
  try {
    while (true) {
      const { value, done } = await reader.read();
      buffer = (buffer + decoder.decode(value || new Uint8Array(), { stream: !done })).replace(/\r\n/g, '\n');
      let boundary;
      while ((boundary = buffer.indexOf('\n\n')) !== -1) {
        const rawEvent = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        consume(rawEvent);
        if (complete) break;
      }
      if (done || complete) break;
    }
    if (!complete && buffer.trim()) consume(buffer);
  } catch (error) {
    error.partialStream = { content: assistant.content, complete: false };
    throw error;
  } finally {
    if (complete) await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
  return { complete };
}

function renderConversationMessageStatus(message, statusNode) {
  if (!statusNode) return;
  const labels = { streaming: '正在生成…', incomplete: '回答未完成', complete: '已完成' };
  statusNode.textContent = labels[message.completion_status] || '已完成';
  statusNode.classList.toggle('pending', message.completion_status === 'streaming');
  statusNode.classList.toggle('incomplete', message.completion_status === 'incomplete');
}

function applyConversationRouteMetadata(result, assistant) {
  assistant.route_model = result.headers.get('X-LLM-Router-Model') || '';
  assistant.provider = result.headers.get('X-LLM-Router-Provider') || '';
  assistant.upstream_model = result.headers.get('X-LLM-Router-Upstream-Model') || '';
  assistant.route_attempts = readTrialRouteDetails(result) || [];
  assistant.route_attempts_at_start = true;
}

function updateConversationMessagePresentation(assistant, detailsNode, statusNode) {
  renderConversationMessageDetails(assistant, detailsNode);
  renderConversationMessageStatus(assistant, statusNode);
}

async function sendConversationMessage(event) {
  event.preventDefault();
  const content = preserveConversationPrompt ? conversationPrompt.value : conversationPrompt.value.trim();
  const model = conversationModel.value;
  if (!content.trim() || !model || conversationBusy) return;

  let assistant = null;
  let responseNode = null;
  let detailsNode = null;
  let statusNode = null;
  let startedAt = null;
  try {
    if (!activeConversation?.id) await createConversation();
    activeConversation.title = conversationTitle.value.trim() || '新对话';
    if (activeConversation.title === '新对话') {
      activeConversation.title = content.split('\n')[0].slice(0, 60) || '新对话';
      conversationTitle.value = activeConversation.title;
    }
    activeConversation.system_instruction = systemInstruction.value;
    activeConversation.model = model;
    activeConversation.messages.push({ role: 'user', content, model, created_at: new Date().toISOString() });
    conversationPrompt.value = '';
    preserveConversationPrompt = false;
    await saveCurrentConversation();

    assistant = {
      role: 'assistant', content: '', model, completion_status: 'streaming',
      created_at: new Date().toISOString(),
    };
    activeConversation.messages.push(assistant);
    renderConversationMessages();
    const messageNode = conversationMessages.lastElementChild;
    responseNode = messageNode.querySelector('.conversation-message-text');
    detailsNode = messageNode.querySelector('.conversation-message-details');
    statusNode = messageNode.querySelector('.conversation-message-status');
    const messages = [];
    if (activeConversation.system_instruction.trim()) {
      messages.push({ role: 'system', content: activeConversation.system_instruction });
    }
    for (const message of activeConversation.messages.slice(0, -1)) {
      messages.push({ role: message.role, content: message.content });
    }

    setConversationBusy(true);
    setConversationStatus('正在等待模型响应…');
    generationController = new AbortController();
    startedAt = performance.now();
    const result = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'X-Gateway-Trial-Diagnostics': '1',
      },
      body: JSON.stringify({ model, messages, stream: true }),
      signal: generationController.signal,
    });
    applyConversationRouteMetadata(result, assistant);
    updateConversationMessagePresentation(assistant, detailsNode, statusNode);
    if (!result.ok) throw new Error(await responseError(result, `请求失败（${result.status}）`));
    const streamed = await streamConversationResponse(result, assistant, responseNode);
    assistant.latency_ms = performance.now() - startedAt;
    assistant.completion_status = streamed.complete ? 'complete' : 'incomplete';
    updateConversationMessagePresentation(assistant, detailsNode, statusNode);
    if (streamed.complete) setConversationStatus(assistant.content ? '响应完成' : '模型未返回文本内容。');
    else setConversationStatus('流式响应结束但未收到 [DONE]，回答未完成。', true);
    await loadRequests();
  } catch (error) {
    const hasPartialContent = Boolean(assistant?.content);
    if (assistant && startedAt !== null && hasPartialContent) {
      assistant.latency_ms = performance.now() - startedAt;
      assistant.completion_status = 'incomplete';
      updateConversationMessagePresentation(assistant, detailsNode, statusNode);
    }
    if (error.name === 'AbortError') {
      setConversationStatus(hasPartialContent ? '已停止生成，部分回答已保留（未完成）。' : '已停止生成');
    } else {
      setConversationStatus(hasPartialContent
        ? '流式响应中断，部分回答已保留（未完成）。'
        : error.message || '无法完成此请求。', true);
    }
  } finally {
    generationController = null;
    if (activeConversation?.messages?.at(-1)?.role === 'assistant' && !activeConversation.messages.at(-1).content) {
      activeConversation.messages.pop();
      renderConversationMessages();
    }
    try {
      await saveCurrentConversation();
    } catch (error) {
      setConversationStatus(error.message || '无法保存对话', true);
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
document.querySelector('#usage-request-export').addEventListener('click', exportUsageRequestsCSV);
document.querySelector('#key-usage-refresh').addEventListener('click', loadKeyUsage);
document.querySelector('#key-usage-apply').addEventListener('click', loadKeyUsage);
document.querySelector('#key-usage-reset').addEventListener('click', resetKeyUsageFilters);
keyUsageFrom.addEventListener('change', invalidateKeyUsageFilters);
keyUsageTo.addEventListener('change', invalidateKeyUsageFilters);
keyUsageKey.addEventListener('change', loadKeyUsage);
keyUsageExport.addEventListener('click', exportKeyUsageCSV);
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
  if (batchPreviewRows.length) setBatchMessage(`${batchPreviewRows.length} 条提示词已就绪，模型：${batchModelSelect.value}。`);
  updateBatchRunButton();
});
batchForm.addEventListener('submit', runPromptBatch);
batchRerunButton.addEventListener('click', rerunSelectedBatchRows);
requestInsightsForm.addEventListener('submit', (event) => {
  event.preventDefault();
  if (!requestInsightsForm.reportValidity()) return;
  requestInsightsDateFiltersApplied = true;
  loadRequests();
});
requestHealthForm.addEventListener('submit', (event) => {
  event.preventDefault();
  if (!requestHealthForm.reportValidity()) return;
  loadRequestHealth();
});
audioSpeechForm.addEventListener('submit', generateAudioSpeech);
audioSpeechModel.addEventListener('change', handleAudioSpeechParameterChange);
audioSpeechVoice.addEventListener('change', handleAudioSpeechParameterChange);
audioSpeechInput.addEventListener('input', handleAudioSpeechParameterChange);
audioSpeechCopyCurl.addEventListener('click', copyAudioSpeechCurl);
promptInput.addEventListener('input', updateCopyRequestButton);
chatMessagesInput.addEventListener('input', updateCopyRequestButton);
chatTemperatureInput.addEventListener('input', updateCopyRequestButton);
chatMaxTokensInput.addEventListener('input', updateCopyRequestButton);
curlImportButton.addEventListener('click', importCurlRequest);
chatMessagesExitButton.addEventListener('click', () => {
  if (!window.confirm('切换后将改为发送单条消息；导入的消息仍保留在编辑器中，但不会随单条消息发送。')) return;
  importedChatDraft = false;
  importedModelID = '';
  setChatMessagesMode(false);
  setCurlImportNotice('已切换为单条消息模式。');
  renderChatModelOptions();
  updateCopyRequestButton();
});
modelSelect.addEventListener('change', () => {
  if (importedChatDraft) importedModelID = modelSelect.value;
  const preset = selectedChatPreset();
  if (preset && modelSelect.value !== preset.model) selectChatPreset('');
  updateCopyRequestButton();
});
chatPresetSelect.addEventListener('change', () => selectChatPreset(chatPresetSelect.value));
streamMode.addEventListener('change', updateCopyRequestButton);
imageFileInput.addEventListener('change', () => setAttachedImage(imageFileInput.files?.[0]));
attachImageButton.addEventListener('click', () => imageFileInput.click());
removeImageButton.addEventListener('click', () => {
  imageReadVersion++;
  attachedImage = null;
  imageFileInput.value = '';
  updateImagePreview();
  setChatStatus('已移除图片。');
});
copyRequestButton.addEventListener('click', copyCurrentRequest);
exportRequestButton.addEventListener('click', exportCurrentRequest);
stopStreamButton.addEventListener('click', () => playgroundRequestController?.abort());
chatForm.addEventListener('submit', sendMessage);
playgroundHistoryClear.addEventListener('click', () => {
  playgroundHistoryEpoch += 1;
  playgroundHistory = [];
  playgroundHistoryReplayRequests.clear();
  try {
    localStorage.removeItem(playgroundHistoryStorageKey);
  } catch {
    setChatStatus('无法清除本地请求摘要。', true);
  }
  renderPlaygroundHistory();
});
renderPlaygroundHistory();
providerComparisonModelList.addEventListener('change', (event) => {
  if (!event.target.matches('input[type="checkbox"]')) return;
  const selectedIDs = selectedProviderComparisonIDs();
  renderProviderComparisonModels(selectedIDs);
  updateProviderComparisonSelectionStatus();
  updateProviderComparisonButton();
});
providerComparisonRunButton.addEventListener('click', showProviderComparisonConfirmation);
playgroundCompareButton.addEventListener('click', showProviderComparisonConfirmation);
providerComparisonConfirmationCancel.addEventListener('click', () => {
  pendingProviderComparison = null;
  providerComparisonConfirmation.close();
});
providerComparisonConfirmation.addEventListener('cancel', () => {
  pendingProviderComparison = null;
});
providerComparisonConfirmation.addEventListener('close', () => {
  pendingProviderComparison = null;
});
providerComparisonConfirmationSubmit.addEventListener('click', async () => {
  if (!pendingProviderComparison || providerComparisonBusy) return;
  const comparison = pendingProviderComparison;
  pendingProviderComparison = null;
  providerComparisonConfirmation.close();
  await runProviderComparison(comparison);
});
fallbackPrimary.addEventListener('change', () => {
  renderFallbackSettings();
  const primary = selectedFallbackPrimary();
  setFallbackStatus(primary ? `正在编辑 ${primary.alias} 的备用顺序。` : '选择首选模型以设置备用顺序。');
});
fallbackAddButton.addEventListener('click', () => {
  const primary = selectedFallbackPrimary();
  const alias = fallbackAddModel.value;
  if (!primary || !alias || currentFallbackDraft().includes(alias)) return;
  fallbackDrafts.set(fallbackModelKey(primary), [...currentFallbackDraft(), alias]);
  renderFallbackSettings();
  setFallbackStatus(`已将 ${alias} 加入备用顺序，保存后生效。`);
});
fallbackSaveButton.addEventListener('click', saveModelFallbacks);
routePreviewForm.addEventListener('submit', previewRoute);
endpointCheckButton.addEventListener('click', runEndpointCheck);
endpointCheckProvider.addEventListener('change', () => {
  endpointCheckButton.querySelector('span').textContent = endpointCheckHasRun ? '重新检查' : '检查连通性';
});
routePreviewModel.addEventListener('input', updateRoutePreviewRequest);
routePreviewModelsInput.addEventListener('input', updateRoutePreviewRequest);
routePreviewCompareProfiles.addEventListener('change', updateRoutePreviewRequest);
routePreviewProfile.addEventListener('change', updateRoutePreviewRequest);

function setProviderLiveProbeStatus(message, isError = false) {
  providerLiveProbeStatus.textContent = message;
  providerLiveProbeStatus.classList.toggle('error', isError);
}

function setProviderLiveProbeError(message) {
  providerLiveProbeError.textContent = message || '';
  providerLiveProbeError.hidden = !message;
}

function updateProviderLiveProbeControls() {
  const locked = providerLiveProbeBusy || providerLiveProbeLoadingModels;
  const hasProvider = Boolean(providerLiveProbeProvider.value);
  const hasModel = Boolean(providerLiveProbeModel.value);
  providerLiveProbeProvider.disabled = locked || !providerLiveProbeProviders.length;
  providerLiveProbeModel.disabled = locked || !hasProvider;
  providerLiveProbeMode.disabled = locked;
  providerLiveProbeMessage.disabled = locked;
  providerLiveProbeLoadButton.disabled = locked;
  providerLiveProbeSendButton.disabled = locked || !hasProvider || !hasModel || !providerLiveProbeMessage.value.trim();
}

function renderProviderLiveProbeModels(providers) {
  providerLiveProbeProviders = Array.isArray(providers) ? providers : [];
  providerLiveProbeProvider.replaceChildren();
  if (!providerLiveProbeProviders.length) {
    providerLiveProbeProvider.add(new Option('没有可用服务商', ''));
    providerLiveProbeProvider.disabled = true;
    providerLiveProbeModel.replaceChildren(new Option('请先读取服务商模型', ''));
    providerLiveProbeModel.disabled = true;
    updateProviderLiveProbeControls();
    return;
  }
  providerLiveProbeProvider.add(new Option('请选择服务商', ''));
  providerLiveProbeProviders.forEach((provider) => {
    if (provider && typeof provider.name === 'string' && provider.name) {
      providerLiveProbeProvider.add(new Option(provider.name, provider.name));
    }
  });
  providerLiveProbeProvider.disabled = false;
  providerLiveProbeModel.replaceChildren(new Option('请先选择服务商', ''));
  providerLiveProbeModel.disabled = true;
  updateProviderLiveProbeControls();
}

function renderProviderLiveProbeModelsForProvider() {
  const provider = providerLiveProbeProviders.find((item) => item && item.name === providerLiveProbeProvider.value);
  const models = provider && Array.isArray(provider.models) ? provider.models : [];
  providerLiveProbeModel.replaceChildren();
  if (!models.length) {
    providerLiveProbeModel.add(new Option('没有可用模型', ''));
    providerLiveProbeModel.disabled = true;
    updateProviderLiveProbeControls();
    return;
  }
  providerLiveProbeModel.add(new Option('请选择模型', ''));
  models.forEach((item) => {
    if (!item || typeof item.alias !== 'string' || !item.alias) return;
    const label = item.model && item.model !== item.alias ? `${item.alias}（${item.model}）` : item.alias;
    providerLiveProbeModel.add(new Option(label, item.alias));
  });
  providerLiveProbeModel.disabled = false;
  updateProviderLiveProbeControls();
}

async function loadProviderLiveProbeModels() {
  if (providerLiveProbeBusy || providerLiveProbeLoadingModels) return;
  providerLiveProbeLoadingModels = true;
  updateProviderLiveProbeControls();
  setProviderLiveProbeStatus('正在读取服务商模型…');
  try {
    const result = await fetch('/dashboard/api/provider-live-probe/models', { headers: { Accept: 'application/json' } });
    const payload = await result.json().catch(() => ({}));
    if (!result.ok) throw new Error(payload.error || `读取失败（HTTP ${result.status}）`);
    renderProviderLiveProbeModels(payload.providers);
    setProviderLiveProbeStatus(providerLiveProbeProviders.length ? '已读取服务商模型；请手动选择后发送探测。' : '当前没有可用的服务商模型。', !providerLiveProbeProviders.length);
  } catch (error) {
    renderProviderLiveProbeModels([]);
    setProviderLiveProbeStatus(`读取服务商模型失败：${error.message || '请稍后重试。'}`, true);
  } finally {
    providerLiveProbeLoadingModels = false;
    updateProviderLiveProbeControls();
  }
}

function resetProviderLiveProbeResult() {
  providerLiveProbeResult.hidden = true;
  providerLiveProbeMeta.textContent = '';
  providerLiveProbeResponse.textContent = '';
  setProviderLiveProbeError('');
}

function formatProviderLiveProbeMeta(payload, mode) {
  const facts = [];
  if (mode === 'stream') facts.push('流式');
  else facts.push('普通');
  if (Number.isFinite(Number(payload.elapsed_ms))) facts.push(`耗时 ${payload.elapsed_ms} ms`);
  if (Number.isFinite(Number(payload.status_code))) facts.push(`上游状态 ${payload.status_code}`);
  return facts.join(' · ');
}

async function runProviderLiveProbe(event) {
  event.preventDefault();
  if (providerLiveProbeBusy || providerLiveProbeLoadingModels || !providerLiveProbeProvider.value || !providerLiveProbeModel.value || !providerLiveProbeMessage.value.trim()) return;
  providerLiveProbeBusy = true;
  updateProviderLiveProbeControls();
  resetProviderLiveProbeResult();
  providerLiveProbeResult.hidden = false;
  providerLiveProbeResponse.textContent = '';
  const provider = providerLiveProbeProvider.value;
  const model = providerLiveProbeModel.value;
  const mode = providerLiveProbeMode.value === 'stream' ? 'stream' : 'regular';
  const message = providerLiveProbeMessage.value.trim();
  setProviderLiveProbeStatus('正在调用真实上游，请稍候…');
  try {
    const result = await fetch('/dashboard/api/provider-live-probe', {
      method: 'POST',
      headers: { Accept: mode === 'stream' ? 'text/event-stream' : 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ provider, model, message, stream: mode === 'stream' }),
    });
    if (!result.ok) {
      const payload = await result.json().catch(() => ({}));
      throw new Error(payload.error || `探测失败（HTTP ${result.status}）`);
    }
    if (mode === 'stream') await consumeProviderLiveProbeStream(result);
    else {
      const payload = await result.json().catch(() => ({}));
      providerLiveProbeMeta.textContent = formatProviderLiveProbeMeta(payload, mode);
      if (!result.ok || payload.error) throw new Error(payload.error || `探测失败（HTTP ${result.status}）`);
      providerLiveProbeResponse.textContent = payload.content || '';
      setProviderLiveProbeError(payload.error || '');
      setProviderLiveProbeStatus('探测完成。');
    }
  } catch (error) {
    const message = `探测失败：${error.message || '请稍后重试。'}`;
    setProviderLiveProbeError(message);
    setProviderLiveProbeStatus(message, true);
  } finally {
    providerLiveProbeBusy = false;
    updateProviderLiveProbeControls();
  }
}

async function consumeProviderLiveProbeStream(response) {
  if (!response.body) throw new Error('流式响应不可用。');
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let terminalPayload = null;
  const processRecord = (record) => {
    const data = record.split(/\r?\n/)
      .filter((line) => line.startsWith('data:'))
      .map((line) => line.slice(5).replace(/^ /, ''))
      .join('\n');
    if (!data || data === '[DONE]') return;
    let payload;
    try {
      payload = JSON.parse(data);
    } catch {
      return;
    }
    if (payload.delta) providerLiveProbeResponse.textContent += payload.delta;
    if (payload.done) {
      terminalPayload = payload;
      if (payload.error) setProviderLiveProbeError(payload.error);
    }
  };
  while (true) {
    const chunk = await reader.read();
    buffer += decoder.decode(chunk.value || new Uint8Array(), { stream: !chunk.done });
    const records = buffer.split(/\r?\n\r?\n/);
    buffer = records.pop() || '';
    records.forEach(processRecord);
    if (chunk.done) break;
  }
  if (buffer) processRecord(buffer);
  if (!terminalPayload) throw new Error('流式响应未正常结束。');
  providerLiveProbeMeta.textContent = formatProviderLiveProbeMeta(terminalPayload, 'stream');
  if (terminalPayload.error) {
    const message = `探测失败：${terminalPayload.error}`;
    setProviderLiveProbeError(message);
    setProviderLiveProbeStatus(message, true);
  } else {
    setProviderLiveProbeStatus('探测完成。');
  }
}
routePreviewProvider.addEventListener('change', updateRoutePreviewRequest);
routePreviewMessage.addEventListener('input', updateRoutePreviewRequest);
copyRoutePreviewButton.addEventListener('click', copyRoutePreviewRequest);
requestCurlForm.addEventListener('submit', generateRequestCurlExamples);
requestCurlForm.addEventListener('input', invalidateRequestCurlExample);
connectionCheckLoadButton.addEventListener('click', loadConnectionCheckModels);
connectionCheckForm.addEventListener('submit', (event) => {
  event.preventDefault();
  runConnectionCheck();
});
connectionCheckRetryButton.addEventListener('click', runConnectionCheck);
connectionCheckCurlButton.addEventListener('click', copyConnectionCheckCurl);
connectionCheckMessage.addEventListener('input', updateConnectionCheckControls);
connectionCheckModel.addEventListener('change', () => {
  resetConnectionCheckResult();
  setConnectionCheckStatus('选择模型并输入消息后即可开始试聊。');
  updateConnectionCheckControls();
});
providerLiveProbeLoadButton.addEventListener('click', loadProviderLiveProbeModels);
providerLiveProbeForm.addEventListener('submit', runProviderLiveProbe);
providerLiveProbeProvider.addEventListener('change', () => {
  renderProviderLiveProbeModelsForProvider();
  resetProviderLiveProbeResult();
  setProviderLiveProbeStatus('选择模型并输入消息后即可开始手动探测。');
});
providerLiveProbeModel.addEventListener('change', () => {
  resetProviderLiveProbeResult();
  setProviderLiveProbeStatus('选择模型并输入消息后即可开始手动探测。');
  updateProviderLiveProbeControls();
});
providerLiveProbeMode.addEventListener('change', resetProviderLiveProbeResult);
providerLiveProbeMessage.addEventListener('input', updateProviderLiveProbeControls);
modelHealthCheckModel.addEventListener('change', () => {
  resetModelHealthCheckResult();
  setModelHealthCheckStatus('选择模型后可进行轻量上游连通性检查。');
  updateModelHealthCheckControls();
});
modelHealthCheckButton.addEventListener('click', runModelHealthCheck);
requestCurlTabs.forEach((tab) => {
  tab.addEventListener('click', () => selectRequestCurlLanguage(tab.dataset.requestCurlLanguage));
  tab.addEventListener('keydown', (event) => {
    const currentIndex = requestCurlTabs.indexOf(tab);
    let nextIndex = currentIndex;
    if (event.key === 'ArrowRight') nextIndex = (currentIndex + 1) % requestCurlTabs.length;
    else if (event.key === 'ArrowLeft') nextIndex = (currentIndex - 1 + requestCurlTabs.length) % requestCurlTabs.length;
    else if (event.key === 'Home') nextIndex = 0;
    else if (event.key === 'End') nextIndex = requestCurlTabs.length - 1;
    else return;
    event.preventDefault();
    selectRequestCurlLanguage(requestCurlTabs[nextIndex].dataset.requestCurlLanguage, true);
  });
});
requestCurlCopy.addEventListener('click', copyRequestCurlExample);
requestCurlRun.addEventListener('click', runRequestCurlExample);
requestCurlStop.addEventListener('click', () => requestCurlController?.abort());
requestTemplateJSON.addEventListener('input', invalidateRequestTemplateCurl);
requestTemplateViewCurl.addEventListener('click', viewRequestTemplateCurl);
requestTemplateCopyCurl.addEventListener('click', copyRequestTemplateCurl);
healthRefresh.addEventListener('click', checkProviders);
modelListFavoritesFilter.addEventListener('click', () => {
  showingFavoriteModelsOnly = !showingFavoriteModelsOnly;
  modelListFavoritesFilter.setAttribute('aria-pressed', String(showingFavoriteModelsOnly));
  renderModelList();
});
favoriteQuestionForm.addEventListener('submit', sendFavoriteQuestion);
modelAliasForm.addEventListener('submit', saveModelAlias);
modelAliasCancelButton.addEventListener('click', resetModelAliasForm);
presetProviderSelect.addEventListener('change', () => renderPresetModelChoices(presetProviderSelect.value));
presetForm.addEventListener('submit', savePreset);
presetCancelButton.addEventListener('click', resetPresetForm);
presetImportButton.addEventListener('click', () => presetImportFile.click());
presetImportFile.addEventListener('change', importPresets);
presetExportButton.addEventListener('click', exportPresets);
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
templateSendButton.addEventListener('click', runPromptTemplate);
templateCopyResultButton.addEventListener('click', copyPromptTemplateResult);
templateOpenChatButton.addEventListener('click', openRenderedTemplateInChat);
templateModel.addEventListener('change', () => {
  templateOpenChatButton.disabled = renderedTemplatePrompt === null || !templateModel.value;
  clearTemplateResult();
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
loadProviderComparisonModels();
loadFavoriteModelOptions();
loadModelFavorites();
loadModelAliases();
loadPromptTemplates();
loadPromptBatches();
loadSavedConversations();
loadRoutePreviewOptions();
loadPresets();
initializeRequestInsightsFilters();
initializeRequestHealthFilters();
loadRequests();
loadRequestHealth();
const usageToday = new Date().toISOString().slice(0, 10);
usageFrom.value = `${usageToday.slice(0, 7)}-01`;
usageTo.value = usageToday;
keyUsageFrom.value = `${usageToday.slice(0, 7)}-01`;
keyUsageTo.value = usageToday;
loadUsageCosts();
loadKeyUsage();
loadProviderHealth().catch((error) => {
  healthMessage.classList.add('error');
  healthMessage.textContent = error.message || '无法读取服务商健康状态。';
  renderProviderHealth({ providers: [] });
});
window.setInterval(loadRequests, 5000);
