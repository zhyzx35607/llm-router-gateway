const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, '../internal/gateway/web/route-usage-summary.js'), 'utf8');

function element(tagName = 'div') {
  const classes = new Set();
  return {
    tagName,
    children: [],
    attributes: {},
    listeners: {},
    className: '',
    textContent: '',
    disabled: false,
    hidden: true,
    classList: {
      add(value) { classes.add(value); },
      remove(value) { classes.delete(value); },
      contains(value) { return classes.has(value); },
    },
    append(child) { this.children.push(child); },
    replaceChildren(...children) { this.children = children; },
    setAttribute(name, value) { this.attributes[name] = value; },
    addEventListener(name, listener) { this.listeners[name] = listener; },
  };
}

function harness(responses) {
  const elements = Object.fromEntries([
    'route-usage-summary',
    'route-usage-summary-refresh',
    'route-usage-summary-status',
    'route-usage-summary-results',
    'route-usage-summary-rows',
  ].map((id) => [id, element()]));
  const requests = [];
  const context = {
    document: {
      getElementById(id) { return elements[id]; },
      createElement(tagName) { return element(tagName); },
    },
    async fetch(url, options) {
      requests.push({ url, options });
      const response = responses.shift();
      if (response instanceof Error) throw response;
      return { ok: true, async json() { return response.data; }, ...response };
    },
  };
  vm.runInNewContext(source, context);
  return {
    elements,
    requests,
    async loaded() { await new Promise((resolve) => setImmediate(resolve)); },
  };
}

test('loads saved target rows, including explicit zero-record targets, without interpreting HTML', async () => {
  const fixture = harness([{ data: { targets: [
    { provider: '<img src=x onerror=alert(1)>', model: 'shared', upstream_model: 'remote-model', requests: 2, last_called_at: '2026-12-17T04:30:00Z', has_records: true },
    { provider: 'backup', model: 'unused', upstream_model: 'remote-unused', requests: 0, last_called_at: '', has_records: false },
  ] } }]);
  const panel = fixture.elements['route-usage-summary'];
  const refresh = fixture.elements['route-usage-summary-refresh'];
  const results = fixture.elements['route-usage-summary-results'];
  assert.equal(refresh.disabled, true);
  assert.equal(results.hidden, true);
  assert.equal(panel.attributes['aria-busy'], 'true');

  await fixture.loaded();
  assert.equal(refresh.disabled, false);
  assert.equal(results.hidden, false);
  assert.equal(panel.attributes['aria-busy'], 'false');
  assert.equal(fixture.requests.length, 1);
  assert.equal(fixture.requests[0].url, '/dashboard/api/route-usage-summary');
  assert.equal(fixture.requests[0].options.cache, 'no-store');
  assert.equal(fixture.requests[0].options.headers.Accept, 'application/json');
  const rows = fixture.elements['route-usage-summary-rows'].children;
  assert.equal(rows.length, 2);
  assert.deepEqual(rows[0].children.map((cell) => cell.textContent), ['<img src=x onerror=alert(1)>', 'shared', 'remote-model', '2', '2026-12-17T04:30:00Z', '有调用记录']);
  assert.deepEqual(rows[1].children.map((cell) => cell.textContent), ['backup', 'unused', 'remote-unused', '0', '—', '暂无调用记录']);
  assert.match(fixture.elements['route-usage-summary-status'].textContent, /2 个配置目标.*1 个有调用记录.*UTC/);
});

test('shows a distinct empty-configuration state', async () => {
  const fixture = harness([{ data: { targets: [] } }]);
  await fixture.loaded();
  const rows = fixture.elements['route-usage-summary-rows'].children;
  assert.equal(rows.length, 1);
  assert.equal(rows[0].children[0].colSpan, 6);
  assert.equal(rows[0].children[0].textContent, '当前没有配置路由目标');
  assert.equal(fixture.elements['route-usage-summary-status'].textContent, '当前没有配置路由目标。');
  assert.equal(fixture.elements['route-usage-summary-results'].hidden, false);
});

for (const failure of [
  { name: 'HTTP error', response: { ok: false, status: 503 }, message: /503/ },
  { name: 'network error', response: new Error('connection unavailable'), message: /connection unavailable/ },
  { name: 'invalid summary', response: { data: { targets: null } }, message: /响应格式错误/ },
]) {
  test(`reports ${failure.name} and allows a successful refresh`, async () => {
    const fixture = harness([failure.response, { data: { targets: [] } }]);
    await fixture.loaded();
    const status = fixture.elements['route-usage-summary-status'];
    const refresh = fixture.elements['route-usage-summary-refresh'];
    assert.equal(status.classList.contains('error'), true);
    assert.match(status.textContent, failure.message);
    assert.equal(fixture.elements['route-usage-summary-results'].hidden, true);
    assert.equal(refresh.disabled, false);

    await refresh.listeners.click();
    assert.equal(fixture.requests.length, 2);
    assert.equal(status.classList.contains('error'), false);
    assert.equal(fixture.elements['route-usage-summary-results'].hidden, false);
    assert.equal(refresh.disabled, false);
  });
}

test('does not fetch when the summary panel is absent', () => {
  let calls = 0;
  vm.runInNewContext(source, {
    document: { getElementById() { return null; } },
    fetch() { calls++; },
  });
  assert.equal(calls, 0);
});
