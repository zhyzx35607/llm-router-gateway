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
  let templates = [];
  let selected = null;

  function notify(message, error = false) {
    status.textContent = message;
    status.classList.toggle('error', error);
  }

  function readRequest() {
    let request;
    try {
      request = JSON.parse(requestTemplateJSON.value, (key, value) => {
        const normalized = key.toLowerCase().replace(/[^\p{L}\p{Nd}]/gu, '');
        const credential = /apikey|apitoken|authorization|accesstoken|refreshtoken|clienttoken|bearertoken|idtoken|secret|password|credential|privatekey|accesskey|^(token|bearer|cookie)$/.test(normalized);
        return credential ? undefined : value;
      });
    } catch {
      return notify('请求内容必须是有效的 JSON。', true);
    }
    if (!request || typeof request !== 'object' || Array.isArray(request)) {
      return notify('请求内容必须是 JSON 对象。', true);
    }
    return request;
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
    remove.disabled = load.disabled = !template;
    invalidateRequestTemplateCurl();
    loadTemplateReplay(null);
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
    const request = readRequest();
    if (!request) return;
    if (!Array.isArray(request.messages) || !request.messages.length) return notify('请至少填写一条聊天消息。', true);
    loadTemplateReplay(request);
    notify('已载入请求重放，请核对后再发送。');
  });
  form.addEventListener('input', () => {
    load.disabled = !requestTemplateJSON.value.trim();
    notify('');
  });
  loadList();
})();
