const modelSelect = document.querySelector('#model-select');
const modelStatus = document.querySelector('#model-status');
const refreshModelsButton = document.querySelector('#refresh-models');
const playgroundForm = document.querySelector('#playground-form');
const promptInput = document.querySelector('#prompt');
const sendButton = document.querySelector('#send-request');
const requestStatus = document.querySelector('#request-status');
const chatMessages = document.querySelector('#chat-messages');
const sessionList = document.querySelector('#session-list');
const sessionsStatus = document.querySelector('#sessions-status');
const chatTitle = document.querySelector('#chat-title');
const newSessionButton = document.querySelector('#new-session');
const renameSessionButton = document.querySelector('#rename-session');
const deleteSessionButton = document.querySelector('#delete-session');

const lastModelStorageKey = 'llm-router.model-playground.last-model';
let models = [];
let sessions = [];
let activeSession = null;
let isRunning = false;

refreshModelsButton.addEventListener('click', loadModels);
newSessionButton.addEventListener('click', createSession);
renameSessionButton.addEventListener('click', renameSession);
deleteSessionButton.addEventListener('click', deleteSession);
modelSelect.addEventListener('change', saveSelectedModel);
playgroundForm.addEventListener('submit', sendMessage);
promptInput.addEventListener('input', updateFormState);
promptInput.addEventListener('keydown', (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault();
    if (!sendButton.disabled) playgroundForm.requestSubmit();
  }
});

initialize();

async function initialize() {
  await Promise.all([loadModels(), loadSessions()]);
}

function modelKey(model) {
  return JSON.stringify([model.provider || '', model.alias]);
}

function selectedModel() {
  return models.find((model) => modelKey(model) === modelSelect.value);
}

async function loadModels() {
  refreshModelsButton.disabled = true;
  modelSelect.disabled = true;
  modelStatus.className = 'model-status';
  modelStatus.textContent = '正在读取网关模型…';

  try {
    const response = await fetch('/dashboard/api/route-preview');
    const body = await response.json();
    if (!response.ok) throw new Error(body.error || '读取模型列表失败');
    if (!Array.isArray(body.models)) throw new Error('网关返回的模型列表格式不正确');
    models = body.models.filter((model) => model && typeof model.alias === 'string' && model.alias.trim());
    renderModelOptions();
    modelStatus.textContent = models.length ? '已读取 ' + models.length + ' 个可用模型。' : '当前没有已配置的模型。';
  } catch (error) {
    models = [];
    renderModelOptions();
    modelStatus.className = 'model-status error';
    modelStatus.textContent = '无法读取模型列表：' + error.message;
  } finally {
    refreshModelsButton.disabled = false;
    updateFormState();
  }
}

function renderModelOptions() {
  const previous = modelSelect.value || localStorage.getItem(lastModelStorageKey) || '';
  modelSelect.replaceChildren();
  if (!models.length) {
    modelSelect.add(new Option('尚未配置模型', ''));
    modelSelect.disabled = true;
    return;
  }
  for (const model of models) {
    const label = (model.provider ? model.provider + ' · ' : '') + model.alias;
    modelSelect.add(new Option(label, modelKey(model)));
  }
  const savedModel = activeSession?.model && models.find((model) =>
    model.alias === activeSession.model && (!activeSession.provider || model.provider === activeSession.provider));
  if (savedModel) modelSelect.value = modelKey(savedModel);
  else if (activeSession?.model && activeSession.provider) {
    modelSelect.add(new Option('不可用模型：' + activeSession.provider + ' · ' + activeSession.model, ''));
    modelSelect.selectedIndex = modelSelect.options.length - 1;
  }
  else if (models.some((model) => modelKey(model) === previous)) modelSelect.value = previous;
  else modelSelect.selectedIndex = 0;
  modelSelect.disabled = isRunning;
  rememberModel();
}

function rememberModel() {
  if (modelSelect.value) localStorage.setItem(lastModelStorageKey, modelSelect.value);
  updateFormState();
}

async function saveSelectedModel() {
  rememberModel();
  const model = selectedModel();
  if (!activeSession || !model || isRunning) return;
  if (activeSession.model === model.alias && (activeSession.provider || '') === (model.provider || '')) return;
  activeSession.model = model.alias;
  activeSession.provider = model.provider || '';
  setBusy(true);
  let status = '已保存本轮模型；发送后可在会话中查看实际路由结果。';
  try {
    await saveActiveSession();
  } catch (error) {
    status = '无法保存本轮模型：' + error.message;
  }
  setBusy(false);
  setRequestStatus(status, status.startsWith('无法'));
}

async function sessionRequest(path, method = 'GET', body) {
  const headers = { Accept: 'application/json' };
  const options = { method, headers };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  const response = await fetch(path, options);
  if (!response.ok) {
    const detail = await response.text();
    let message = detail;
    try { message = JSON.parse(detail).error || detail; } catch { /* 网关可能返回纯文本错误。 */ }
    throw new Error(message || 'HTTP ' + response.status);
  }
  return response.status === 204 ? {} : response.json();
}

async function loadSessions() {
  sessionsStatus.textContent = '正在读取已保存会话…';
  try {
    const payload = await sessionRequest('/dashboard/api/chat-sessions');
    sessions = Array.isArray(payload.sessions) ? payload.sessions : [];
    renderSessions();
    if (sessions.length) await openSession(sessions[0].id);
    else await createSession();
  } catch (error) {
    sessionsStatus.textContent = '无法读取会话：' + error.message;
    sessionsStatus.className = 'sessions-status error';
    setRequestStatus('会话存储暂不可用：' + error.message, true);
  }
}

function renderSessions() {
  sessionList.replaceChildren();
  if (!sessions.length) {
    sessionsStatus.textContent = '还没有保存的会话';
    sessionsStatus.className = 'sessions-status';
    return;
  }
  sessionsStatus.textContent = '';
  sessionsStatus.className = 'sessions-status';
  for (const session of sessions) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'session-item' + (session.id === activeSession?.id ? ' active' : '');
    button.setAttribute('aria-current', session.id === activeSession?.id ? 'page' : 'false');
    const title = document.createElement('span');
    title.className = 'session-item-title';
    title.textContent = session.title || '新会话';
    const updatedAt = document.createElement('span');
    updatedAt.className = 'session-item-date';
    const updated = session.updated_at ? new Date(session.updated_at) : null;
    updatedAt.textContent = updated && Number.isFinite(updated.getTime()) ? updated.toLocaleString() : '';
    button.append(title, updatedAt);
    button.addEventListener('click', () => openSession(session.id));
    sessionList.append(button);
  }
}

async function openSession(id) {
  if (isRunning || !id) return;
  try {
    activeSession = await sessionRequest('/dashboard/api/chat-sessions/' + encodeURIComponent(id));
    if (!Array.isArray(activeSession.messages)) activeSession.messages = [];
    renderModelOptions();
    renderActiveSession();
    setRequestStatus('已恢复会话，可以继续聊天。');
  } catch (error) {
    setRequestStatus('无法打开会话：' + error.message, true);
  }
}

async function createSession() {
  if (isRunning) return;
  try {
    activeSession = await sessionRequest('/dashboard/api/chat-sessions', 'POST', {
      title: '新会话',
      model: selectedModel()?.alias || '',
      provider: selectedModel()?.provider || '',
      messages: [],
    });
    if (!Array.isArray(activeSession.messages)) activeSession.messages = [];
    await refreshSessionList();
    renderActiveSession();
    setRequestStatus(models.length ? '新会话已创建，选择模型后开始聊天。' : '新会话已创建，等待配置模型。');
  } catch (error) {
    setRequestStatus('无法创建会话：' + error.message, true);
  }
}

async function refreshSessionList() {
  const payload = await sessionRequest('/dashboard/api/chat-sessions');
  sessions = Array.isArray(payload.sessions) ? payload.sessions : [];
  renderSessions();
}

async function saveActiveSession() {
  if (!activeSession?.id) return;
  const saved = await sessionRequest('/dashboard/api/chat-sessions/' + encodeURIComponent(activeSession.id), 'PUT', {
    title: activeSession.title,
    model: activeSession.model || '',
    provider: activeSession.provider || '',
    messages: activeSession.messages,
  });
  activeSession = { ...activeSession, ...saved };
  await refreshSessionList();
  renderSessions();
}

async function renameSession() {
  if (!activeSession || isRunning) return;
  const title = window.prompt('请输入会话名称', activeSession.title || '新会话');
  if (title === null || !title.trim()) return;
  activeSession.title = title.trim();
  try {
    await saveActiveSession();
    renderActiveSession();
    setRequestStatus('会话名称已保存。');
  } catch (error) {
    setRequestStatus('无法保存会话名称：' + error.message, true);
  }
}

async function deleteSession() {
  if (!activeSession || isRunning) return;
  if (!window.confirm('确定删除会话“' + (activeSession.title || '新会话') + '”吗？')) return;
  try {
    await sessionRequest('/dashboard/api/chat-sessions/' + encodeURIComponent(activeSession.id), 'DELETE');
    activeSession = null;
    await refreshSessionList();
    if (sessions.length) await openSession(sessions[0].id);
    else await createSession();
    setRequestStatus('会话已删除。');
  } catch (error) {
    setRequestStatus('无法删除会话：' + error.message, true);
  }
}

function renderActiveSession() {
  chatTitle.textContent = activeSession?.title || '新会话';
  renameSessionButton.disabled = !activeSession || isRunning;
  deleteSessionButton.disabled = !activeSession || isRunning;
  newSessionButton.disabled = isRunning;
  renderSessions();
  renderMessages();
  updateFormState();
}

function renderMessages() {
  chatMessages.replaceChildren();
  const messages = activeSession?.messages || [];
  if (!messages.length) {
    const empty = document.createElement('div');
    empty.className = 'empty-state';
    const icon = document.createElement('span');
    icon.setAttribute('aria-hidden', 'true');
    icon.textContent = '✳';
    const text = document.createElement('p');
    text.textContent = '发送第一条消息，开始与模型对话。';
    empty.append(icon, text);
    chatMessages.append(empty);
    return;
  }
  for (const message of messages) chatMessages.append(createMessageElement(message).item);
  chatMessages.scrollTop = chatMessages.scrollHeight;
}

function createMessageElement(message, options = {}) {
  const item = document.createElement('article');
  item.className = 'message ' + (message.role === 'assistant' ? 'assistant' : 'user') + (options.pending ? ' pending' : '');
  const header = document.createElement('header');
  header.className = 'message-heading';
  const role = document.createElement('span');
  role.className = 'message-role';
  role.textContent = message.role === 'assistant' ? '助手' : '你';
  header.append(role);
  if (message.role === 'assistant' && (message.model || message.provider || message.latency_ms != null || message.usage)) {
    const meta = document.createElement('span');
    meta.className = 'message-meta';
    const details = [];
    if (message.model) details.push('实际模型 ' + message.model);
    if (message.provider) details.push('提供商 ' + message.provider);
    if (message.upstream_model && message.upstream_model !== message.model) details.push('上游模型 ' + message.upstream_model);
    if (Number.isFinite(message.latency_ms)) details.push('耗时 ' + formatDuration(message.latency_ms));
    if (message.usage) details.push(formatUsage(message.usage));
    meta.textContent = details.join(' · ');
    header.append(meta);
  }
  const content = document.createElement('div');
  content.className = 'message-content' + (options.pending && !message.content ? ' placeholder' : '');
  content.textContent = message.content || (options.pending ? '正在连接模型…' : '');
  item.append(header, content);
  if (message.role === 'assistant' && message.content && !options.pending) {
    const copy = document.createElement('button');
    copy.type = 'button';
    copy.className = 'copy-button';
    copy.textContent = '复制';
    copy.addEventListener('click', () => copyResponse(message.content, copy));
    item.append(copy);
  }
  return { item, content };
}

function updateFormState() {
  if (isRunning) return;
  const hasPrompt = promptInput.value.trim().length > 0;
  const hasModel = Boolean(selectedModel());
  sendButton.disabled = !activeSession || !hasModel || !hasPrompt;
  if (!activeSession) setRequestStatus('正在准备会话…');
  else if (!hasModel) setRequestStatus('请先配置模型');
  else if (!hasPrompt) setRequestStatus('输入消息后发送；可在每轮切换模型');
  else setRequestStatus('将通过网关向“' + selectedModel().alias + '”发送完整对话上下文');
}

function setRequestStatus(message, isError = false) {
  requestStatus.textContent = message;
  requestStatus.classList.toggle('error', isError);
}

async function sendMessage(event) {
  event.preventDefault();
  const model = selectedModel();
  const content = promptInput.value.trim();
  if (isRunning || !activeSession || !model || !content) return;

  isRunning = true;
  const userMessage = { role: 'user', content, created_at: new Date().toISOString() };
  activeSession.model = model.alias;
  activeSession.provider = model.provider || '';
  activeSession.messages.push(userMessage);
  if (!activeSession.title || activeSession.title === '新会话') {
    activeSession.title = content.replace(/\s+/g, ' ').slice(0, 36) || '新会话';
  }
  promptInput.value = '';
  setBusy(true);
  renderActiveSession();
  try {
    await saveActiveSession();
  } catch (error) {
    activeSession.messages.pop();
    renderActiveSession();
    setBusy(false);
    setRequestStatus('无法保存消息，未发送请求：' + error.message, true);
    return;
  }

  const startedAt = performance.now();
  const pending = createMessageElement({ role: 'assistant', model: model.alias, provider: model.provider }, { pending: true });
  chatMessages.append(pending.item);
  const stream = await runModel(model, activeSession.messages, pending, startedAt);
  if (stream.error) {
    pending.item.remove();
    setBusy(false);
    setRequestStatus('请求失败：' + stream.error, true);
    return;
  }

  const assistantMessage = {
    role: 'assistant',
    content: stream.content,
    model: stream.model,
    provider: stream.provider,
    upstream_model: stream.upstreamModel,
    latency_ms: Math.round(performance.now() - startedAt),
    usage: stream.usage,
    created_at: new Date().toISOString(),
  };
  activeSession.messages.push(assistantMessage);
  let status = '本轮已完成并保存；你可以切换模型继续对话。';
  let statusIsError = false;
  try {
    await saveActiveSession();
    renderMessages();
  } catch (error) {
    renderMessages();
    status = '回答已收到，但保存会话失败：' + error.message;
    statusIsError = true;
  }
  setBusy(false);
  setRequestStatus(status, statusIsError);
}

function setBusy(busy) {
  isRunning = busy;
  promptInput.disabled = busy;
  modelSelect.disabled = busy || !models.length;
  sendButton.disabled = busy;
  sendButton.innerHTML = busy ? '请求中…' : '发送 <span aria-hidden="true">↗</span>';
  refreshModelsButton.disabled = busy;
  newSessionButton.disabled = busy;
  renameSessionButton.disabled = busy || !activeSession;
  deleteSessionButton.disabled = busy || !activeSession;
  sessionList.querySelectorAll('button').forEach((button) => { button.disabled = busy; });
  if (!busy) updateFormState();
}

async function runModel(model, messages, pending, startedAt) {
  const conversation = messages.map(({ role, content }) => ({ role, content }));
  let content = '';
  let usage = null;
  let routedModel = model.alias;
  let provider = model.provider || '';
  let upstreamModel = '';
  try {
    const response = await fetch('/v1/chat/completions', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'X-Router-Provider': model.provider || '',
      },
      body: JSON.stringify({ model: model.alias, messages: conversation, stream: true, stream_options: { include_usage: true } }),
    });
    routedModel = response.headers.get('X-LLM-Router-Model') || response.headers.get('X-Router-Model') || model.alias;
    provider = response.headers.get('X-LLM-Router-Provider') || response.headers.get('X-Router-Provider') || provider;
    upstreamModel = response.headers.get('X-LLM-Router-Upstream-Model') || response.headers.get('X-Router-Upstream-Model') || '';
    if (!response.ok) {
      const detail = await response.text();
      throw new Error('网关返回 HTTP ' + response.status + (detail ? '：' + detail.slice(0, 1000) : ''));
    }
    if (!response.body) throw new Error('浏览器无法读取流式响应');

    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    let dataLines = [];
    const dispatchEvent = () => {
      if (!dataLines.length) return;
      const data = dataLines.join('\n');
      dataLines = [];
      if (data === '[DONE]') return;
      let chunk;
      try { chunk = JSON.parse(data); } catch { return; }
      if (chunk.error) throw new Error(typeof chunk.error === 'string' ? chunk.error : chunk.error.message || '模型返回错误');
      if (chunk.usage && typeof chunk.usage === 'object') usage = normalizeUsage(chunk.usage);
      const delta = chunk.choices?.[0]?.delta?.content;
      let text = '';
      if (typeof delta === 'string') text = delta;
      else if (Array.isArray(delta)) {
        text = delta.map((part) => typeof part === 'string' ? part : part && part.type === 'text' ? part.text || '' : '').join('');
      }
      if (text) {
        content += text;
        pending.content.textContent = content;
        pending.content.classList.remove('placeholder');
        const header = pending.item.querySelector('.message-heading');
        const meta = header.querySelector('.message-meta');
        if (meta) meta.textContent = '实际模型 ' + routedModel + ' · 生成中 ' + formatDuration(performance.now() - startedAt);
        chatMessages.scrollTop = chatMessages.scrollHeight;
      }
    };
    const consumeLine = (line) => {
      if (line === '') dispatchEvent();
      else if (line.startsWith('data:')) dataLines.push(line.slice(5).replace(/^ /, ''));
    };
    while (true) {
      const part = await reader.read();
      if (part.done) break;
      buffer += decoder.decode(part.value, { stream: true });
      while (true) {
        const lineEnd = buffer.search(/[\r\n]/);
        if (lineEnd < 0 || (buffer[lineEnd] === '\r' && lineEnd === buffer.length - 1)) break;
        const delimiterLength = buffer[lineEnd] === '\r' && buffer[lineEnd + 1] === '\n' ? 2 : 1;
        consumeLine(buffer.slice(0, lineEnd));
        buffer = buffer.slice(lineEnd + delimiterLength);
      }
    }
    buffer += decoder.decode();
    if (buffer) consumeLine(buffer);
    dispatchEvent();
    if (!content) throw new Error('模型服务没有返回文本内容');
    return { content, usage, model: routedModel, provider, upstreamModel };
  } catch (error) {
    return { error: error.message || '请求失败' };
  }
}

function normalizeUsage(usage) {
  const normalized = {};
  const input = usage.prompt_tokens ?? usage.input_tokens;
  const output = usage.completion_tokens ?? usage.output_tokens;
  if (Number.isFinite(input)) normalized.prompt_tokens = input;
  if (Number.isFinite(output)) normalized.completion_tokens = output;
  if (Number.isFinite(usage.total_tokens)) normalized.total_tokens = usage.total_tokens;
  if (Number.isFinite(usage.cached_tokens)) normalized.cached_tokens = usage.cached_tokens;
  return normalized;
}

function formatUsage(usage) {
  const values = [];
  if (Number.isFinite(usage.prompt_tokens)) values.push('输入 ' + usage.prompt_tokens);
  if (Number.isFinite(usage.completion_tokens)) values.push('输出 ' + usage.completion_tokens);
  if (Number.isFinite(usage.total_tokens)) values.push('合计 ' + usage.total_tokens);
  if (Number.isFinite(usage.cached_tokens)) values.push('缓存 ' + usage.cached_tokens);
  return values.length ? values.join(' · ') + ' tokens' : '用量未返回';
}

function formatDuration(milliseconds) {
  if (milliseconds < 1000) return Math.round(milliseconds) + ' 毫秒';
  return (milliseconds / 1000).toFixed(2) + ' 秒';
}

async function copyResponse(content, button) {
  if (!content) return;
  const originalText = button.textContent;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(content);
      } catch {
        copyWithTemporaryTextarea(content);
      }
    } else {
      copyWithTemporaryTextarea(content);
    }
    button.textContent = '已复制';
  } catch {
    button.textContent = '复制失败';
  }
  window.setTimeout(() => { button.textContent = originalText; }, 1600);
}

function copyWithTemporaryTextarea(content) {
  const temporaryInput = document.createElement('textarea');
  temporaryInput.value = content;
  temporaryInput.setAttribute('readonly', '');
  temporaryInput.style.position = 'fixed';
  temporaryInput.style.opacity = '0';
  document.body.append(temporaryInput);
  temporaryInput.select();
  const copied = document.execCommand('copy');
  temporaryInput.remove();
  if (!copied) throw new Error('浏览器未能复制文本');
}
