const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, '../internal/gateway/web/dashboard.js'), 'utf8');
const functions = source.match(/^function (?:readTrialRouteDetails|renderTrialRouteDetails)\([\s\S]*?^\}/gm);
assert.equal(functions?.length, 2);

function element() {
  const classes = new Set();
  return {
    hidden: false,
    textContent: 'stale',
    children: [],
    classList: {
      toggle(name, enabled) { if (enabled) classes.add(name); else classes.delete(name); },
      contains(name) { return classes.has(name); },
    },
    append(...children) { this.children.push(...children); },
    replaceChildren(...children) { this.children = children; },
  };
}

function render(encoded) {
  const context = {
    atob,
    Uint8Array,
    TextDecoder,
    document: { createElement() { return element(); } },
    connectionCheckRouteDetails: element(),
    connectionCheckRouteSummary: element(),
    connectionCheckRouteAttempts: element(),
    connectionCheckResult: element(),
  };
  vm.runInNewContext(functions.join('\n'), context);
  const shown = context.renderTrialRouteDetails({
    headers: { get(name) {
      assert.equal(name, 'X-Gateway-Trial-Route-Details');
      return encoded;
    } },
  });
  return {
    shown,
    details: context.connectionCheckRouteDetails,
    summary: context.connectionCheckRouteSummary.textContent,
    rows: context.connectionCheckRouteAttempts.children,
  };
}

function encode(attempts) {
  return Buffer.from(JSON.stringify(attempts)).toString('base64url');
}

const successfulAttempt = {
  attempt: 1, model: '模型别名', upstream: '服务商', upstream_model: 'remote-model',
  duration_ms: 27, result: 'success', status_code: 200,
};

test('renders completed non-streaming diagnostics without a streaming caveat', () => {
  const rendered = render(encode([successfulAttempt]));
  assert.equal(rendered.shown, true);
  assert.equal(rendered.details.hidden, false);
  assert.equal(rendered.summary, '本次请求仅尝试了 1 个上游，未尝试其他上游。');
  assert.deepEqual(rendered.rows[0].children.map((child) => child.textContent), [
    '第 1 次 · 模型别名',
    '上游：服务商 · 上游模型：remote-model',
    '结果：成功（HTTP 200） · 耗时：27 毫秒',
  ]);
});

test('labels a fallback stream as established at response start, not completed successfully', () => {
  const rendered = render(encode([
    { ...successfulAttempt, result: 'failure', status_code: 503, duration_ms: 11 },
    { ...successfulAttempt, attempt: 2, upstream: '备用服务商', result: 'streaming', duration_ms: 42 },
  ]));
  assert.equal(rendered.rows.length, 2);
  assert.match(rendered.summary, /按以下顺序尝试了 2 个上游/);
  assert.match(rendered.summary, /流式连接的结果与耗时记录于响应开始时，不代表回答已完成/);
  assert.equal(rendered.rows[0].children[2].textContent, '结果：失败（HTTP 503） · 耗时：11 毫秒');
  assert.equal(rendered.rows[1].children[2].textContent, '结果：流式连接已建立（HTTP 200） · 耗时：42 毫秒');
  assert.doesNotMatch(rendered.rows[1].children[2].textContent, /成功|streaming/);
});

test('explains the response-start snapshot for a single streaming attempt too', () => {
  const rendered = render(encode([{ ...successfulAttempt, result: 'streaming' }]));
  assert.match(rendered.summary, /仅尝试了 1 个上游/);
  assert.match(rendered.summary, /响应开始时，不代表回答已完成/);
  assert.match(rendered.rows[0].children[2].textContent, /流式连接已建立/);
});

for (const [name, encoded] of [
  ['missing header', null],
  ['invalid base64', '!invalid!'],
  ['invalid UTF-8', Buffer.from([0xff]).toString('base64url')],
  ['empty attempts', encode([])],
  ['invalid duration', encode([{ ...successfulAttempt, duration_ms: -1 }])],
  ['invalid HTTP status', encode([{ ...successfulAttempt, status_code: '200' }])],
]) {
  test(`hides stale route details for ${name}`, () => {
    const rendered = render(encoded);
    assert.equal(rendered.shown, false);
    assert.equal(rendered.details.hidden, true);
    assert.equal(rendered.summary, '');
    assert.equal(rendered.rows.length, 0);
  });
}

function loadFunctions(names, context) {
  const definitions = names.map((name) => {
    const definition = source.match(new RegExp(`^(?:async )?function ${name}\\([\\s\\S]*?^\\}`, 'm'));
    assert.ok(definition, `missing ${name}`);
    return definition[0];
  });
  vm.runInNewContext(definitions.join('\n'), context);
}

function connectionCheckHarness({ status = 200, failure = '', complete = true } = {}) {
  let elapsed = 100;
  let timeoutCallback;
  const requests = [];
  const context = {
    AbortController,
    TextDecoder,
    TypeError,
    Uint8Array,
    atob,
    connectionCheckBusy: false,
    connectionCheckModelsLoading: false,
    connectionCheckModels: ['模型别名'],
    connectionCheckRequest: null,
    connectionCheckRequestTimeoutMS: 65000,
    document: {
      createElement() { return element(); },
      createTextNode(textContent) { return { textContent }; },
    },
    performance: { now() { return elapsed; } },
    window: {
      setTimeout(callback, timeout) {
        assert.equal(timeout, 65000);
        timeoutCallback = callback;
        return 1;
      },
      clearTimeout(timer) { assert.equal(timer, 1); },
    },
    async fetch(url, options) {
      requests.push({ url, options });
      elapsed += failure === 'timeout' ? 65000 : 20;
      if (failure === 'timeout') {
        timeoutCallback();
        throw new Error('request aborted');
      }
      if (failure === 'network') throw new TypeError('network unavailable');
      let reads = 0;
      return {
        ok: status === 200,
        status,
        headers: { get(name) {
          if (name === 'Content-Type') return 'text/event-stream';
          assert.equal(name, 'X-Gateway-Trial-Route-Details');
          return encode([{ ...successfulAttempt, duration_ms: 20, result: status === 200 ? 'streaming' : 'failure', status_code: status }]);
        } },
        body: { getReader() { return { async read() {
          reads++;
          elapsed += reads === 1 ? 400 : 900;
          if (reads === 2 && failure === 'stream') throw new TypeError('stream interrupted');
          if (reads === 2 && !complete) return { done: true };
          const event = reads === 1 ? JSON.stringify({ choices: [{ delta: { content: '真实回答' } }] }) : '[DONE]';
          return { value: new TextEncoder().encode(`data: ${event}\n\n`), done: false };
        } }; } },
      };
    },
  };
  for (const name of [
    'Model', 'LoadButton', 'SendButton', 'Status', 'Message', 'RetryButton',
    'Result', 'CurlButton', 'CurlStatus', 'Prompt', 'Response', 'Incomplete',
    'Error', 'RouteDetails', 'RouteSummary', 'RouteAttempts',
  ]) context[`connectionCheck${name}`] = element();
  context.connectionCheckModel.value = '模型别名';
  context.connectionCheckMessage.value = '试聊问题';
  loadFunctions([
    'runConnectionCheck', 'updateConnectionCheckControls', 'setConnectionCheckStatus',
    'resetConnectionCheckResult', 'connectionCheckChatFailure', 'connectionCheckStreamFailure',
    'readTrialRouteDetails', 'renderTrialRouteDetails', 'parseSSEEvent', 'responseContent',
  ], context);
  return { context, requests };
}

test('measures the complete live streaming request separately from response-start route timings', async () => {
  const { context, requests } = connectionCheckHarness();
  await context.runConnectionCheck();
  assert.equal(requests.length, 1);
  assert.equal(requests[0].url, '/v1/chat/completions');
  assert.equal(requests[0].options.method, 'POST');
  assert.equal(requests[0].options.headers['X-Gateway-Trial-Diagnostics'], '1');
  assert.deepEqual(JSON.parse(requests[0].options.body), {
    model: '模型别名', messages: [{ role: 'user', content: '试聊问题' }], stream: true,
  });
  assert.match(context.connectionCheckStatus.textContent, /^回答完成。.*本次请求总耗时：1320 毫秒/);
  assert.equal(context.connectionCheckStatus.classList.contains('error'), false);
  assert.equal(context.connectionCheckIncomplete.hidden, true);
  assert.equal(context.connectionCheckBusy, false);
  assert.match(context.connectionCheckRouteAttempts.children[0].children[2].textContent, /耗时：20 毫秒/);
  assert.equal(context.connectionCheckResponse.children[0].textContent, '真实回答');
  await context.runConnectionCheck();
  assert.equal(context.connectionCheckStatus.textContent.match(/本次请求总耗时/g).length, 1);
});

for (const scenario of [
  { name: 'HTTP failure', status: 503, expectedElapsed: 20, message: /HTTP 503/ },
  { name: 'network failure', failure: 'network', expectedElapsed: 20, message: /无法连接到网关聊天接口/ },
  { name: 'stream interruption', failure: 'stream', expectedElapsed: 1320, message: /连接中断/ },
  { name: 'missing DONE marker', complete: false, expectedElapsed: 1320, message: /未收到 \[DONE\]/ },
  { name: 'timeout', failure: 'timeout', expectedElapsed: 65000, message: /试聊请求超时/ },
]) {
  test(`shows elapsed time when the live trial ends with ${scenario.name}`, async () => {
    const { context } = connectionCheckHarness(scenario);
    await context.runConnectionCheck();
    assert.match(context.connectionCheckStatus.textContent, scenario.message);
    assert.match(context.connectionCheckStatus.textContent, new RegExp(`本次请求总耗时：${scenario.expectedElapsed} 毫秒`));
    assert.equal(context.connectionCheckStatus.classList.contains('error'), true);
    assert.equal(context.connectionCheckIncomplete.hidden, false);
    assert.equal(context.connectionCheckRetryButton.hidden, false);
    assert.equal(context.connectionCheckBusy, false);
  });
}

test('localizes streaming cURL metadata and separates total time from response-start diagnostics', () => {
  const context = {};
  loadFunctions(['formatRequestCurlResponseMeta', 'formatUsage', 'formatElapsed'], context);
  const metadata = context.formatRequestCurlResponseMeta(null, {
    attempts: [{ ...successfulAttempt, result: 'streaming', duration_ms: 20 }],
  }, 1320, '模型别名', true);
  assert.match(metadata, /本次请求总耗时：1\.32 s/);
  assert.match(metadata, /路由尝试（响应开始时记录，不代表回答已完成）/);
  assert.match(metadata, /流式连接已建立，HTTP 200，20 毫秒/);
  assert.doesNotMatch(metadata, /streaming|成功/);
});

test('does not describe completed HTTP failures as streaming response-start snapshots', () => {
  const context = {};
  loadFunctions(['formatRequestCurlResponseMeta', 'formatUsage', 'formatElapsed'], context);
  const metadata = context.formatRequestCurlResponseMeta(null, {
    attempts: [{ ...successfulAttempt, result: 'failure', status_code: 503 }],
  }, 1320, '模型别名', true);
  assert.match(metadata, /失败，HTTP 503/);
  assert.doesNotMatch(metadata, /响应开始时记录|流式连接已建立/);
});
