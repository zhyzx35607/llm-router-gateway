const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');
const CurlImport = require('../internal/gateway/web/curl-import.js');

const endpoint = 'https://provider.example/v1/chat/completions';
const basicBody = { model: 'configured-model', messages: [{ role: 'user', content: '你好' }] };
const secret = 'private-credential-never-echo-this';
const quote = (value) => `'${value.replaceAll("'", "'\\''")}'`;
const doubleQuote = (value) => `"${value.replace(/[\\$`"]/g, '\\$&')}"`;
const commandFor = (body, options = '') => `curl ${options} ${quote(endpoint)} -d ${quote(JSON.stringify(body))}`;

test('exports the same parsing and validation API to browsers without network or shell access', () => {
  const source = fs.readFileSync(path.join(__dirname, '../internal/gateway/web/curl-import.js'), 'utf8');
  const context = vm.createContext({
    URL,
    fetch() { throw new Error('Unexpected network request'); },
    XMLHttpRequest() { throw new Error('Unexpected network request'); },
    eval() { throw new Error('Unexpected evaluation'); },
  });
  vm.runInContext(source, context);
  assert.equal(typeof context.CurlImport.parse, 'function');
  assert.equal(typeof context.CurlImport.validateMessages, 'function');
  assert.deepEqual(JSON.parse(JSON.stringify(context.CurlImport.parse(commandFor(basicBody)))), {
    ...basicBody, stream: false, warnings: ['已忽略原始地址，实际发送使用本页同源网关。'],
  });
});

test('round-trips copied cURL, POSIX apostrophes, Unicode and literal shell-looking message text', () => {
  const body = {
    model: 'configured-model',
    messages: [
      { role: 'system', content: '保留系统提示词。' },
      { role: 'user', content: "O'Brien has \\ paths, $HOME, $(whoami), `id`, ; & | > and 中文\n下一行" },
      { role: 'assistant', content: '上一条回答' },
      { role: 'user', content: '最后的问题' },
    ],
    stream: true,
    temperature: 0.25,
    max_tokens: 300,
  };
  const command = [
    `curl -N -sS ${quote(endpoint)}`,
    "-H 'Content-Type: application/json'",
    "-H 'Accept: text/event-stream'",
    `-d ${quote(JSON.stringify(body))}`,
  ].join(' \\\n  ');
  const parsed = CurlImport.parse(command);
  const { warnings, ...request } = parsed;
  assert.deepEqual(request, body);
  assert.ok(warnings.length);
});

test('handles double-quoted JSON and escaped literal dollars, backticks, quotes and backslashes', () => {
  const body = { ...basicBody, messages: [{ role: 'user', content: 'say "hello", \\, $HOME, `id`' }] };
  const parsed = CurlImport.parse(`curl "${endpoint}" --data-raw ${doubleQuote(JSON.stringify(body))}`);
  assert.deepEqual(parsed.messages, body.messages);
});

test('supports long, attached, clustered, equal-sign and delimiter option forms', () => {
  const serialized = JSON.stringify(basicBody);
  const commands = [
    `curl --silent --show-error --no-buffer --include --request POST --url ${endpoint} --header 'Content-Type: application/json' --data ${quote(serialized)}`,
    `curl --request=POST --url=${endpoint} --header='Content-Type: application/json' --data-raw=${quote(serialized)}`,
    `curl -sSNiXPOST -H'Content-Type: application/json' -d${quote(serialized)} ${endpoint}`,
    `curl -X POST -i -s -S -N -d ${quote(serialized)} -- ${endpoint}`,
    `\n  curl ${endpoint} \\\r\n  -d ${quote(serialized)}  \n`,
    `curl ${endpoint} --data ${quote(JSON.stringify(basicBody, null, 2))}`,
  ];
  for (const command of commands) {
    const parsed = CurlImport.parse(command);
    assert.deepEqual(parsed.messages, basicBody.messages);
    assert.equal(parsed.stream, false);
  }
});

test('body stream controls sending; the no-buffer flag never enables streaming', () => {
  assert.equal(CurlImport.parse(commandFor(basicBody, '-N')).stream, false);
  assert.equal(CurlImport.parse(commandFor({ ...basicBody, stream: true })).stream, true);
  assert.equal(CurlImport.parse(commandFor({ ...basicBody, stream: false }, '-N')).stream, false);
});

test('ignores fail flags without changing request fields or credential redaction', () => {
  const header = `-H ${quote(`Authorization: Bearer ${secret}`)}`;
  for (const stream of [false, true]) {
    const body = { ...basicBody, stream, temperature: 0.5, max_tokens: 123 };
    const expected = CurlImport.parse(commandFor(body, header));
    for (const flags of ['--fail', '-f', '-fsS', '-sSf', '--fail -f']) {
      const parsed = CurlImport.parse(commandFor(body, `${flags} ${header}`));
      assert.deepEqual(parsed, expected);
      assert.ok(!JSON.stringify(parsed).includes(secret));
      assert.ok(!JSON.stringify(parsed).includes(endpoint));
    }
  }
});

test('discards all headers and source addresses and warns about credentials without returning secrets', () => {
  for (const headerName of ['Authorization', 'Proxy-Authorization', 'X-API-Key', 'x_auth_token', 'Cookie']) {
    const parsed = CurlImport.parse(commandFor(basicBody, `-H ${quote(`${headerName}: ${secret}`)} -H 'X-Ordinary: ignored'`));
    const serialized = JSON.stringify(parsed);
    assert.ok(parsed.warnings.some((warning) => warning.includes('认证')));
    for (const excluded of [secret, endpoint, headerName, 'X-Ordinary', 'ignored']) assert.ok(!serialized.includes(excluded));
    assert.deepEqual(Object.keys(parsed).sort(), ['messages', 'model', 'stream', 'warnings']);
  }
});

test('strict message validation returns new objects and preserves text exactly', () => {
  const messages = [
    { role: 'system', content: '' },
    { role: 'user', content: '  原文\n' },
    { role: 'assistant', content: '回答' },
  ];
  const copied = CurlImport.validateMessages(messages);
  assert.deepEqual(copied, messages);
  assert.notEqual(copied, messages);
  for (const [index, message] of copied.entries()) assert.notEqual(message, messages[index]);
  copied[0].content = 'changed';
  assert.equal(messages[0].content, '');
});

const invalidCommands = [
  ['empty command', ''],
  ['non-string command', null],
  ['another executable', commandFor(basicBody).replace(/^curl/, 'wget')],
  ['executable path', commandFor(basicBody).replace(/^curl/, '/usr/bin/curl')],
  ['missing address', `curl -d ${quote(JSON.stringify(basicBody))}`],
  ['missing body', `curl ${endpoint}`],
  ['missing option argument', `curl ${endpoint} -d`],
  ['empty option argument', `curl ${endpoint} --data=`],
  ['multiple addresses', `${commandFor(basicBody)} ${endpoint}`],
  ['multiple url options', `${commandFor(basicBody)} --url ${endpoint}`],
  ['multiple bodies', `${commandFor(basicBody)} -d '{}'`],
  ['non-post method', commandFor(basicBody, '-X GET')],
  ['duplicate request method', commandFor(basicBody, '-X POST --request POST')],
  ['unknown long option', commandFor(basicBody, `--${secret}`)],
  ['unknown short option', commandFor(basicBody, '-k')],
  ['fail flag with a value', commandFor(basicBody, `--fail=${secret}`)],
  ['redirect option', commandFor(basicBody, '--location')],
  ['configuration file', commandFor(basicBody, `--config ${secret}`)],
  ['upload file', commandFor(basicBody, `-T ${secret}`)],
  ['multipart form', commandFor(basicBody, `-F ${secret}`)],
  ['file body', `curl ${endpoint} --data @${secret}`],
  ['standard input body', `curl ${endpoint} --data @-`],
  ['file header', commandFor(basicBody, `-H @${secret}`)],
  ['header missing colon', commandFor(basicBody, `-H ${secret}`)],
  ['header newline', commandFor(basicBody, `-H ${quote(`Authorization: ${secret}\r\nInjected: value`)}`)],
  ['semicolon', `${commandFor(basicBody)}; echo ${secret}`],
  ['pipe', `${commandFor(basicBody)} | echo ${secret}`],
  ['background operator', `${commandFor(basicBody)} & echo ${secret}`],
  ['redirect', `${commandFor(basicBody)} > ${secret}`],
  ['input redirect', `${commandFor(basicBody)} < ${secret}`],
  ['command substitution', commandFor(basicBody, `-H "X-Value: $(echo ${secret})"`)],
  ['backtick substitution', commandFor(basicBody, '-H "X-Value: `id`"')],
  ['environment variable', commandFor(basicBody, '-H "Authorization: $TOKEN"')],
  ['unquoted variable', commandFor(basicBody, '-H $TOKEN')],
  ['ANSI quote expansion', commandFor(basicBody, "-H $'X-Value: abc'")],
  ['comment', `${commandFor(basicBody)} # ${secret}`],
  ['multiple command lines', `${commandFor(basicBody)}\necho ${secret}`],
  ['subshell', `(${commandFor(basicBody)})`],
  ['unfinished escape', `${commandFor(basicBody)} \\`],
  ['unfinished quote', `${commandFor(basicBody)} '`],
  ['control character', `${commandFor(basicBody)}\u0000`],
  ['non-JSON body', `curl ${endpoint} -d ${quote(secret)}`],
  ['invalid JSON body', `curl ${endpoint} -d ${quote(`{"model":"${secret}"`)}`],
  ['array body', commandFor([])],
  ['null body', commandFor(null)],
  ['scalar body', commandFor(secret)],
];

for (const [name, command] of invalidCommands) {
  test(`rejects ${name} without echoing raw input`, () => {
    assert.throws(() => CurlImport.parse(command), (error) => {
      assert.ok(error instanceof Error);
      assert.match(error.message, /[\u4e00-\u9fff]/);
      assert.ok(!error.message.includes(secret));
      assert.ok(!error.message.includes(endpoint));
      return true;
    });
  });
}

for (const address of [
  `https://${secret}@provider.example/v1/chat/completions`,
  `https://user:${secret}@provider.example/v1/chat/completions`,
  `https://provider.example/v1/chat/completions?api_key=${secret}`,
  'https://provider.example/v1/chat/completions?',
  `https://provider.example/v1/chat/completions#${secret}`,
  'https://provider.example/v1/chat/completions#',
  `file:///${secret}`,
  `ftp://provider.example/${secret}`,
  '/v1/chat/completions',
  'https://provider.example/has space',
  'https:\\provider.example/v1/chat/completions',
]) {
  test('rejects authenticated, query, fragment, relative or non-HTTP addresses without disclosure', () => {
    const command = `curl ${quote(address)} -d ${quote(JSON.stringify(basicBody))}`;
    assert.throws(() => CurlImport.parse(command), (error) => !error.message.includes(secret));
  });
}

const invalidBodies = [
  ['missing model', { messages: basicBody.messages }],
  ['blank model', { ...basicBody, model: ' ' }],
  ['padded model', { ...basicBody, model: ' configured-model' }],
  ['control character in model', { ...basicBody, model: 'model\nname' }],
  ['non-string model', { ...basicBody, model: 42 }],
  ['unknown body field', { ...basicBody, tools: [] }],
  ['unknown secret field', { ...basicBody, [secret]: secret }],
  ['string stream', { ...basicBody, stream: 'true' }],
  ['null stream', { ...basicBody, stream: null }],
  ['string temperature', { ...basicBody, temperature: '0.5' }],
  ['negative temperature', { ...basicBody, temperature: -0.5 }],
  ['high temperature', { ...basicBody, temperature: 3 }],
  ['null temperature', { ...basicBody, temperature: null }],
  ['fractional max tokens', { ...basicBody, max_tokens: 1.5 }],
  ['zero max tokens', { ...basicBody, max_tokens: 0 }],
  ['string max tokens', { ...basicBody, max_tokens: '300' }],
  ['unsafe max tokens', { ...basicBody, max_tokens: Number.MAX_SAFE_INTEGER + 1 }],
];

for (const [name, body] of invalidBodies) {
  test(`rejects ${name} without silently discarding fields`, () => {
    assert.throws(() => CurlImport.parse(commandFor(body)), (error) => !error.message.includes(secret));
  });
}

for (const messages of [
  undefined, null, [], {}, [null], [[]], ['text'],
  [{ content: 'missing role' }],
  [{ role: 'tool', content: 'tool result' }],
  [{ role: 'developer', content: 'unsupported role' }],
  [{ role: 'user' }],
  [{ role: 'user', content: null }],
  [{ role: 'user', content: [{ type: 'text', text: 'multimodal' }] }],
  [{ role: 'assistant', content: '', tool_calls: [] }],
  [{ role: 'user', content: 'text', name: secret }],
]) {
  test('rejects unrepresentable or extended messages in parsing and reusable validation', () => {
    assert.throws(() => CurlImport.validateMessages(messages), (error) => !error.message.includes(secret));
    assert.throws(() => CurlImport.parse(commandFor({ ...basicBody, messages })), (error) => !error.message.includes(secret));
  });
}

test('rejects numeric overflow and prototype-shaped JSON fields', () => {
  const overflow = JSON.stringify(basicBody).slice(0, -1) + ',"temperature":1e309}';
  const prototype = JSON.stringify(basicBody).slice(0, -1) + ',"__proto__":{"polluted":true}}';
  for (const bodyText of [overflow, prototype]) {
    assert.throws(() => CurlImport.parse(`curl ${endpoint} -d ${quote(bodyText)}`));
  }
  assert.equal({}.polluted, undefined);
});

test('enforces the command length limit', () => {
  assert.throws(() => CurlImport.parse('curl ' + ' '.repeat(1024 * 1024)));
});
