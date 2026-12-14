(() => {
  'use strict';

  const api = '/dashboard/api/request-templates';
  const field = (id) => document.getElementById(`request-template-${id}`);
  const form = field('form');
  const list = field('list');
  const name = field('name');
  const description = field('description');
  const status = field('status');
  const save = field('save');
  const remove = field('delete');
  const load = field('load');
  const create = field('new');
  const variableFields = field('variables');
  const preview = field('preview');
  const previewEmpty = field('preview-empty');
  const previewEmptyText = previewEmpty.textContent;
  const variablePattern = /\{\{([^{}]+)\}\}/g;
  const numericFields = new Set(replayNumberFields.map(([key]) => key));
  let templates = [];
  let selected = null;
  const variableValues = new Map();
  let renderedVariableNames;

  function notify(message, error = false) {
    status.textContent = message;
    status.classList.toggle('error', error);
  }

  function parseRequest() {
    let request;
    try {
      request = JSON.parse(requestTemplateJSON.value, (key, value) => {
        const normalized = key.toLowerCase().replace(/[^\p{L}\p{Nd}]/gu, '');
        const credential = /apikey|apitoken|authorization|accesstoken|refreshtoken|clienttoken|bearertoken|idtoken|secret|password|credential|privatekey|accesskey|^(token|bearer|cookie)$/.test(normalized);
        return credential ? undefined : value;
      });
    } catch {
      return { error: '请求内容必须是有效的 JSON。' };
    }
    if (!request || typeof request !== 'object' || Array.isArray(request)) {
      return { error: '请求内容必须是 JSON 对象。' };
    }
    return { request };
  }

  function readRequest() {
    const result = parseRequest();
    if (result.error) {
      notify(result.error, true);
      return null;
    }
    return result.request;
  }

  function collectVariableNames(value, names = new Set()) {
    if (typeof value === 'string') {
      for (const [, rawName] of value.matchAll(variablePattern)) {
        const variableName = rawName.trim();
        if (variableName) names.add(variableName);
      }
    } else if (Array.isArray(value)) {
      value.forEach((item) => collectVariableNames(item, names));
    } else if (value && typeof value === 'object') {
      Object.values(value).forEach((item) => collectVariableNames(item, names));
    }
    return names;
  }

  function replaceVariables(value) {
    if (typeof value === 'string') {
      return value.replace(variablePattern, (placeholder, rawName) => variableValues.get(rawName.trim()) ?? placeholder);
    }
    if (Array.isArray(value)) return value.map(replaceVariables);
    if (value && typeof value === 'object') {
      return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, replaceVariables(item)]));
    }
    return value;
  }

  function resolveParameter(key, value) {
    const isStream = key === 'stream';
    if (typeof value !== 'string' || (!isStream && !numericFields.has(key))) return replaceVariables(value);

    const match = value.match(/^\{\{([^{}]+)\}\}$/);
    const variableName = match?.[1].trim();
    if (!variableName) return replaceVariables(value);

    let resolved;
    try {
      resolved = JSON.parse(variableValues.get(variableName));
    } catch {
      resolved = undefined;
    }
    if (isStream ? typeof resolved === 'boolean' : Number.isFinite(resolved)) return resolved;
    const requiredType = isStream ? '布尔值（true 或 false）' : '有效的 JSON 数字';
    throw new Error(`变量“${variableName}”用于参数 ${key} 时必须填写${requiredType}。`);
  }

  function resolveRequestVariables(request) {
    try {
      return {
        request: Object.fromEntries(Object.entries(request).map(([key, value]) => [key, resolveParameter(key, value)])),
      };
    } catch (error) {
      return { error: error.message };
    }
  }

  function hasVariableValue(variableName) {
    return variableValues.has(variableName);
  }

  function renderVariableFields(names) {
    const unchanged = names.length === renderedVariableNames?.length
      && names.every((name, index) => name === renderedVariableNames[index]);
    if (unchanged) return;
    renderedVariableNames = names;
    variableFields.hidden = !names.length;
    variableFields.replaceChildren(...names.map((variableName) => {
      const label = element('label', 'request-template-field');
      label.append(element('span', 'field-label', variableName));
      const input = document.createElement('textarea');
      input.rows = 2;
      input.autocomplete = 'off';
      input.dataset.templateVariable = variableName;
      input.value = variableValues.get(variableName) || '';
      label.append(input);
      return label;
    }));
  }

  function updateTemplatePreview() {
    const parsed = requestTemplateJSON.value.trim() ? parseRequest() : {};
    const names = parsed.request ? [...collectVariableNames(parsed.request)] : [];
    renderVariableFields(names);
    const ready = names.every(hasVariableValue);
    const resolved = ready && names.length ? resolveRequestVariables(parsed.request) : parsed;
    const showPreview = Boolean(names.length && ready && resolved.request);
    preview.hidden = !showPreview;
    previewEmpty.hidden = showPreview;
    previewEmpty.textContent = resolved.error || previewEmptyText;
    preview.textContent = showPreview ? JSON.stringify(resolved.request, null, 2) : '';
    load.disabled = !ready || !resolved.request;
    return resolved.error;
  }

  function renderList() {
    field('count').textContent = templates.length;
    field('list-status').textContent = templates.length ? '' : '暂无已保存的模板。';
    list.replaceChildren(...templates.map((template) => {
      const button = element('button', 'request-template-list-item');
      button.type = 'button';
      button.classList.toggle('active', selected === template);
      button.setAttribute('aria-pressed', String(selected === template));
      button.append(element('span', 'request-template-list-item-name', template.name));
      if (template.description) button.append(element('span', 'request-template-list-item-description', template.description));
      button.addEventListener('click', () => select(template));
      return button;
    }));
  }

  function select(template) {
    selected = template;
    name.value = template?.name || '';
    description.value = template?.description || '';
    requestTemplateJSON.value = template ? JSON.stringify(template.request, null, 2) : '';
    variableValues.clear();
    renderedVariableNames = undefined;
    remove.disabled = !template;
    invalidateRequestTemplateCurl();
    loadTemplateReplay(null);
    updateTemplatePreview();
    notify('');
    renderList();
  }

  async function loadList() {
    save.disabled = true;
    try {
      const response = await fetch(api, { cache: 'no-store' });
      if (!response.ok) throw new Error();
      templates = (await response.json()).templates;
      renderList();
    } catch {
      field('list-status').textContent = '无法加载请求模板，请刷新后重试。';
    } finally {
      save.disabled = false;
    }
  }

  async function persist(template) {
    if (save.disabled) return;
    const path = selected ? `${api}/${encodeURIComponent(selected.id)}` : api;
    const action = template ? '保存' : '删除';
    form.inert = list.inert = create.disabled = save.disabled = true;
    notify(`正在${action}模板…`);
    try {
      const response = await fetch(path, template ? {
        method: selected ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(template),
      } : { method: 'DELETE' });
      if (response.status === 413) return notify('模板大小不能超过 1 MiB。', true);
      if (response.status === 404) return notify('模板不存在，请刷新后重试。', true);
      if (!response.ok) return notify(`无法${action}模板（${response.status}）。`, true);
      const saved = template ? await response.json() : null;
      templates = templates.filter((item) => item !== selected);
      if (saved) templates.push(saved);
      templates.sort((left, right) => left.name.localeCompare(right.name, 'zh-CN'));
      select(saved);
      notify(`模板已${action}。`);
    } catch {
      notify(`无法${action}模板，请检查连接后重试。`, true);
    } finally {
      form.inert = list.inert = create.disabled = save.disabled = false;
    }
  }

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    if (!name.value.trim()) return notify('请填写模板名称。', true);
    const text = description.value.trim();
    if (text.length > 500 || /[\r\n\t]/.test(text)) return notify('说明应为单行文本，最多 500 个字符。', true);
    const request = readRequest();
    if (request) persist({ name: name.value.trim(), description: text, request });
  });
  create.addEventListener('click', () => {
    select(null);
    name.focus();
  });
  remove.addEventListener('click', () => {
    if (selected && confirm(`确定删除模板“${selected.name}”吗？`)) persist(null);
  });
  load.addEventListener('click', () => {
    const templateRequest = readRequest();
    if (!templateRequest) return;
    const names = [...collectVariableNames(templateRequest)];
    if (!names.every(hasVariableValue)) return notify('请填写所有变量后再载入。', true);
    const { request, error } = names.length ? resolveRequestVariables(templateRequest) : { request: templateRequest };
    if (error) return notify(error, true);
    if (!Array.isArray(request.messages) || !request.messages.length) return notify('请至少填写一条聊天消息。', true);
    loadTemplateReplay(request);
    notify('已载入请求重放，请核对后再发送。');
  });
  form.addEventListener('input', (event) => {
    const variableName = event.target.dataset.templateVariable;
    if (variableName) variableValues.set(variableName, event.target.value);
    const error = event.target === requestTemplateJSON || variableName ? updateTemplatePreview() : undefined;
    notify(error || '', Boolean(error));
  });
  loadList();
})();
