const rulesEndpoint = '/dashboard/api/routing-rules';
const modelsEndpoint = `${rulesEndpoint}/models`;

const ruleList = document.querySelector('#rule-list');
const rulesStatus = document.querySelector('#rules-status');
const newRuleButton = document.querySelector('#new-rule');
const ruleForm = document.querySelector('#rule-form');
const ruleIDInput = document.querySelector('#rule-id');
const ruleNameInput = document.querySelector('#rule-name');
const matchModelInput = document.querySelector('#match-model');
const matchTaskInput = document.querySelector('#match-task');
const contextMinInput = document.querySelector('#context-min');
const contextMaxInput = document.querySelector('#context-max');
const targetModelSelect = document.querySelector('#target-model');
const saveRuleButton = document.querySelector('#save-rule');
const cancelEditButton = document.querySelector('#cancel-edit');
const editorHeading = document.querySelector('#editor-heading');
const formStatus = document.querySelector('#form-status');
const previewForm = document.querySelector('#preview-form');
const previewModelInput = document.querySelector('#preview-model');
const previewTaskInput = document.querySelector('#preview-task');
const previewContextInput = document.querySelector('#preview-context');
const previewButton = document.querySelector('#preview-button');
const previewResult = document.querySelector('#preview-result');

let rules = [];
let models = [];

async function requestJSON(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { 'Content-Type': 'application/json', ...options.headers },
  });
  const text = await response.text();
  let payload = {};
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = { error: text };
    }
  }
  if (!response.ok) {
    throw new Error(payload.error || payload.message || `请求失败（${response.status}）`);
  }
  return payload;
}

function setStatus(element, message, kind = '') {
  element.textContent = message;
  element.className = `status${kind ? ` ${kind}` : ''}`;
}

function makeElement(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text !== undefined) element.textContent = text;
  return element;
}

function conditionLabels(rule) {
  const conditions = [];
  const match = rule.match || {};
  if (match.model) conditions.push(`请求模型：${match.model}`);
  if (match.task) conditions.push(`任务：${match.task}`);
  if (match.context_min !== undefined && match.context_min !== null) conditions.push(`上下文令牌数 ≥ ${match.context_min}`);
  if (match.context_max !== undefined && match.context_max !== null) conditions.push(`上下文令牌数 ≤ ${match.context_max}`);
  if (conditions.length === 0) conditions.push('匹配所有请求');
  return conditions;
}

function renderRules() {
  ruleList.replaceChildren();
  if (rules.length === 0) {
    const empty = makeElement('li', 'empty-state');
    empty.append(makeElement('strong', '', '还没有路由规则'));
    empty.append(makeElement('span', '', '新建规则后，符合条件的请求会按列表顺序选择目标模型。'));
    ruleList.append(empty);
    return;
  }

  rules.forEach((rule, index) => {
    const item = makeElement('li', `rule-card${rule.enabled ? '' : ' disabled'}`);
    const copy = makeElement('div', 'rule-copy');
    const titleRow = makeElement('div', 'rule-title-row');
    titleRow.append(makeElement('h3', 'rule-name', rule.name));
    titleRow.append(makeElement('span', `state-pill${rule.enabled ? '' : ' off'}`, rule.enabled ? '已启用' : '已停用'));
    copy.append(titleRow);

    const target = makeElement('p', 'rule-target');
    target.append(document.createTextNode('目标模型 '));
    target.append(makeElement('strong', '', rule.model));
    copy.append(target);

    const conditionList = makeElement('div', 'rule-conditions');
    conditionLabels(rule).forEach((condition) => conditionList.append(makeElement('span', 'condition', condition)));
    copy.append(conditionList);
    item.append(copy);

    const actions = makeElement('div', 'rule-actions');
    const upButton = makeElement('button', 'icon-button', '↑');
    upButton.type = 'button';
    upButton.title = '上移规则';
    upButton.setAttribute('aria-label', `上移规则 ${rule.name}`);
    upButton.disabled = index === 0;
    upButton.addEventListener('click', () => moveRule(rule.id, 'up'));
    actions.append(upButton);

    const downButton = makeElement('button', 'icon-button', '↓');
    downButton.type = 'button';
    downButton.title = '下移规则';
    downButton.setAttribute('aria-label', `下移规则 ${rule.name}`);
    downButton.disabled = index === rules.length - 1;
    downButton.addEventListener('click', () => moveRule(rule.id, 'down'));
    actions.append(downButton);

    const enabledButton = makeElement('button', 'icon-button toggle', rule.enabled ? '停用' : '启用');
    enabledButton.type = 'button';
    enabledButton.addEventListener('click', () => setRuleEnabled(rule, !rule.enabled));
    actions.append(enabledButton);

    const editButton = makeElement('button', 'icon-button', '编辑');
    editButton.type = 'button';
    editButton.addEventListener('click', () => editRule(rule));
    actions.append(editButton);

    const deleteButton = makeElement('button', 'icon-button danger', '删除');
    deleteButton.type = 'button';
    deleteButton.addEventListener('click', () => deleteRule(rule));
    actions.append(deleteButton);

    item.append(actions);
    ruleList.append(item);
  });
}

function populateModels(selected = '') {
  targetModelSelect.replaceChildren();
  targetModelSelect.append(new Option(models.length ? '选择已配置模型' : '尚无已配置模型', ''));
  models.forEach((model) => {
    const option = new Option(`${model.alias} · ${model.provider}`, model.alias);
    if (model.alias === selected) option.selected = true;
    targetModelSelect.append(option);
  });
  targetModelSelect.disabled = models.length === 0;
  saveRuleButton.disabled = models.length === 0;
}

function resetForm() {
  ruleForm.reset();
  ruleIDInput.value = '';
  editorHeading.textContent = '新建规则';
  saveRuleButton.textContent = '保存规则';
  cancelEditButton.hidden = true;
  populateModels();
  setStatus(formStatus, '');
}

function editRule(rule) {
  ruleIDInput.value = rule.id;
  ruleNameInput.value = rule.name;
  matchModelInput.value = rule.match?.model || '';
  matchTaskInput.value = rule.match?.task || '';
  contextMinInput.value = rule.match?.context_min ?? '';
  contextMaxInput.value = rule.match?.context_max ?? '';
  populateModels(rule.model);
  editorHeading.textContent = '编辑规则';
  saveRuleButton.textContent = '保存修改';
  cancelEditButton.hidden = false;
  setStatus(formStatus, '');
  ruleNameInput.focus();
}

function optionalInteger(input) {
  if (input.value.trim() === '') return undefined;
  const value = Number(input.value);
  if (!Number.isSafeInteger(value) || value < 0) throw new Error('上下文令牌数须为不小于 0 的整数');
  return value;
}

function rulePayload() {
  const match = {};
  const model = matchModelInput.value.trim();
  const task = matchTaskInput.value.trim();
  const contextMin = optionalInteger(contextMinInput);
  const contextMax = optionalInteger(contextMaxInput);
  if (model) match.model = model;
  if (task) match.task = task;
  if (contextMin !== undefined) match.context_min = contextMin;
  if (contextMax !== undefined) match.context_max = contextMax;
  if (contextMin !== undefined && contextMax !== undefined && contextMin > contextMax) {
    throw new Error('上下文令牌数下限不能大于上限');
  }
  return {
    name: ruleNameInput.value.trim(),
    enabled: ruleIDInput.value ? rules.find((rule) => rule.id === ruleIDInput.value)?.enabled ?? true : true,
    match,
    model: targetModelSelect.value,
  };
}

async function loadRules() {
  setStatus(rulesStatus, '正在读取路由规则…');
  try {
    const payload = await requestJSON(rulesEndpoint);
    rules = payload.rules || [];
    renderRules();
    setStatus(rulesStatus, `${rules.length} 条规则，按列表顺序匹配。`);
  } catch (error) {
    setStatus(rulesStatus, `读取规则失败：${error.message}`, 'error');
  }
}

async function loadModels() {
  try {
    const payload = await requestJSON(modelsEndpoint);
    models = payload.models || [];
    populateModels();
    if (models.length === 0) {
      setStatus(formStatus, '请先在网关中配置模型。', 'error');
    }
  } catch (error) {
    targetModelSelect.replaceChildren(new Option('读取模型失败', ''));
    setStatus(formStatus, `读取已配置模型失败：${error.message}`, 'error');
  }
}

async function saveRule(event) {
  event.preventDefault();
  setStatus(formStatus, '正在保存…');
  saveRuleButton.disabled = true;
  try {
    const payload = rulePayload();
    const id = ruleIDInput.value;
    await requestJSON(id ? `${rulesEndpoint}/${encodeURIComponent(id)}` : rulesEndpoint, {
      method: id ? 'PUT' : 'POST',
      body: JSON.stringify(payload),
    });
    resetForm();
    await loadRules();
    setStatus(rulesStatus, '规则已保存。', 'success');
  } catch (error) {
    setStatus(formStatus, error.message, 'error');
  } finally {
    saveRuleButton.disabled = models.length === 0;
  }
}

async function moveRule(id, direction) {
  try {
    await requestJSON(`${rulesEndpoint}/${encodeURIComponent(id)}/move`, {
      method: 'POST',
      body: JSON.stringify({ direction }),
    });
    await loadRules();
  } catch (error) {
    setStatus(rulesStatus, `调整顺序失败：${error.message}`, 'error');
  }
}

async function setRuleEnabled(rule, enabled) {
  try {
    await requestJSON(`${rulesEndpoint}/${encodeURIComponent(rule.id)}/enabled`, {
      method: 'POST',
      body: JSON.stringify({ enabled }),
    });
    await loadRules();
  } catch (error) {
    setStatus(rulesStatus, `更新规则状态失败：${error.message}`, 'error');
  }
}

async function deleteRule(rule) {
  try {
    await requestJSON(`${rulesEndpoint}/${encodeURIComponent(rule.id)}`, { method: 'DELETE' });
    await loadRules();
    if (ruleIDInput.value === rule.id) resetForm();
  } catch (error) {
    setStatus(rulesStatus, `删除规则失败：${error.message}`, 'error');
  }
}

function addPreviewResult(payload) {
  previewResult.replaceChildren();
  previewResult.classList.toggle('no-match', !payload.matched);
  const heading = payload.matched ? '命中路由规则' : '未命中路由规则';
  previewResult.append(makeElement('span', '', heading));
  if (!payload.matched) {
    previewResult.append(makeElement('strong', '', '未选择路由规则'));
    previewResult.append(makeElement('span', 'preview-rule', '后续模型选择仍由请求模型、路由方案及网关配置决定。'));
    previewResult.hidden = false;
    return;
  }

  const matchedRule = payload.rule || {};
  const ruleIndex = rules.findIndex((rule) => matchedRule.id ? rule.id === matchedRule.id : rule.name === matchedRule.name);
  const configuredRule = ruleIndex >= 0 ? rules[ruleIndex] : null;
  const ruleName = matchedRule.name || matchedRule.rule_name || matchedRule.id || matchedRule.rule_id || '已命中规则';
  const targetModel = payload.selected_model || matchedRule.model || configuredRule?.model || '未返回目标模型';
  const match = matchedRule.match || configuredRule?.match;

  previewResult.append(makeElement('strong', '', `目标模型：${targetModel}`));
  previewResult.append(makeElement('span', 'preview-rule', `命中规则：${ruleName}`));
  if (match) {
    previewResult.append(makeElement('span', 'preview-rule', `匹配条件：${conditionLabels({ match }).join('；')}`));
  } else {
    previewResult.append(makeElement('span', 'preview-rule', '匹配条件：未返回规则条件。'));
  }
  if (ruleIndex >= 0) {
    previewResult.append(makeElement('span', 'preview-rule', `规则优先顺序：第 ${ruleIndex + 1} 条（按列表从上到下匹配，越靠前越优先）。`));
  } else {
    previewResult.append(makeElement('span', 'preview-rule', '规则优先顺序：按列表从上到下匹配，越靠前越优先。'));
  }
  previewResult.hidden = false;
}

async function previewRoute(event) {
  event.preventDefault();
  const model = previewModelInput.value.trim();
  if (!model) {
    previewModelInput.focus();
    previewResult.hidden = false;
    previewResult.textContent = '请输入请求模型名。';
    return;
  }
  const body = { model, task_tag: previewTaskInput.value.trim() };
  try {
    const contextLength = optionalInteger(previewContextInput);
    if (contextLength !== undefined) body.context_length = contextLength;
  } catch (error) {
    previewResult.hidden = false;
    previewResult.textContent = error.message;
    return;
  }

  previewButton.disabled = true;
  previewButton.textContent = '正在预览…';
  try {
    addPreviewResult(await requestJSON(`${rulesEndpoint}/preview`, {
      method: 'POST',
      body: JSON.stringify(body),
    }));
  } catch (error) {
    previewResult.replaceChildren(makeElement('span', '', `预览失败：${error.message}`));
    previewResult.hidden = false;
    previewResult.classList.remove('no-match');
  } finally {
    previewButton.disabled = false;
    previewButton.textContent = '预览匹配模型';
  }
}

newRuleButton.addEventListener('click', () => {
  resetForm();
  ruleNameInput.focus();
});
cancelEditButton.addEventListener('click', resetForm);
ruleForm.addEventListener('submit', saveRule);
previewForm.addEventListener('submit', previewRoute);

populateModels();
Promise.all([loadRules(), loadModels()]);
