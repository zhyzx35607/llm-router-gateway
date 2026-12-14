(() => {
  'use strict';

  const maximumCommandLength = 1024 * 1024;
  const requestFields = new Set(['model', 'messages', 'stream', 'temperature', 'max_tokens']);
  const messageFields = new Set(['role', 'content']);
  const messageRoles = new Set(['system', 'user', 'assistant']);
  const ignoredShortOptions = new Set(['s', 'S', 'N', 'i', 'f']);
  const ignoredLongOptions = new Set(['--silent', '--show-error', '--no-buffer', '--include', '--fail']);

  function tokenize(command) {
    if (typeof command !== 'string' || !command.trim()) {
      throw new Error('请先粘贴一条命令。');
    }
    if (command.length > maximumCommandLength) {
      throw new Error('命令过长，请缩小请求内容后重试。');
    }
    if (/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/.test(command)) {
      throw new Error('命令包含不支持的控制字符。');
    }

    const source = command.trim();
    const tokens = [];
    let token = '';
    let started = false;
    let quote = '';

    for (let position = 0; position < source.length; position++) {
      const character = source[position];
      if (quote === "'") {
        if (character === "'") quote = '';
        else token += character;
        continue;
      }

      if (character === '\\') {
        const nextCharacter = source[position + 1];
        if (nextCharacter === undefined) {
          throw new Error('命令末尾存在未完成的转义。');
        }
        if (nextCharacter === '\n') {
          position++;
          continue;
        }
        if (nextCharacter === '\r' && source[position + 2] === '\n') {
          position += 2;
          continue;
        }
        if (quote === '"' && !['"', '\\', '$', '`'].includes(nextCharacter)) {
          token += '\\';
          started = true;
          continue;
        }
        token += nextCharacter;
        started = true;
        position++;
        continue;
      }

      if (character === '$' || character === '`') {
        throw new Error('不支持变量展开或命令替换，请使用字面量参数。');
      }
      if (quote === '"') {
        if (character === '"') quote = '';
        else token += character;
        continue;
      }
      if (character === "'" || character === '"') {
        quote = character;
        started = true;
        continue;
      }
      if ('|&;<>()'.includes(character) || (character === '#' && !started)) {
        throw new Error('不支持管道、重定向、注释或多条命令。');
      }
      if (character === '\n' || character === '\r') {
        throw new Error('仅支持单条命令，换行请使用反斜杠续行。');
      }
      if (/\s/.test(character)) {
        if (started) tokens.push(token);
        token = '';
        started = false;
        continue;
      }
      token += character;
      started = true;
    }

    if (quote) throw new Error('命令中的引号未闭合。');
    if (started) tokens.push(token);
    if (tokens[0] !== 'curl') throw new Error('仅支持以 curl 开头的单条命令。');
    return tokens;
  }

  function validateURL(value) {
    let parsed;
    try {
      parsed = new URL(value);
    } catch (_) {
      throw new Error('请求地址必须是完整的网页地址。');
    }
    if (!['http:', 'https:'].includes(parsed.protocol) || !parsed.hostname || /[\s\\]/.test(value)) {
      throw new Error('请求地址仅支持普通的网页协议。');
    }
    if (parsed.username || parsed.password || value.includes('@') || value.includes('?') || value.includes('#')) {
      throw new Error('请求地址不能包含认证信息、查询参数或片段；请移除后重试。');
    }
  }

  function validateHeader(value) {
    if (value.startsWith('@')) throw new Error('不支持从文件读取请求头。');
    if (/[\r\n]/.test(value)) throw new Error('请求头不能包含换行。');
    const separator = value.indexOf(':');
    if (separator <= 0 || !/^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/.test(value.slice(0, separator))) {
      throw new Error('请求头格式无效，请使用名称与冒号分隔的字面量请求头。');
    }
    return /auth|api[-_]?key|token|secret|cookie|credential/i.test(value.slice(0, separator));
  }

  function validateMessages(value) {
    if (!Array.isArray(value) || !value.length) {
      throw new Error('消息必须是非空的消息数组。');
    }
    return value.map((message) => {
      if (!message || typeof message !== 'object' || Array.isArray(message)) {
        throw new Error('每条消息都必须是包含角色与文本的对象。');
      }
      if (Object.keys(message).some((field) => !messageFields.has(field))) {
        throw new Error('消息包含不支持的字段，仅支持角色与文本内容。');
      }
      if (!Object.prototype.hasOwnProperty.call(message, 'role') || !messageRoles.has(message.role)) {
        throw new Error('仅支持系统、用户和助手角色的文本消息。');
      }
      if (!Object.prototype.hasOwnProperty.call(message, 'content') || typeof message.content !== 'string') {
        throw new Error('消息内容必须是纯文本，不支持图片、工具或多模态内容。');
      }
      return { role: message.role, content: message.content };
    });
  }

  function validateBody(body) {
    if (!body || typeof body !== 'object' || Array.isArray(body)) {
      throw new Error('请求体必须是有效的对象。');
    }
    if (Object.keys(body).some((field) => !requestFields.has(field))) {
      throw new Error('请求体包含不支持的字段，请移除后再导入，以免丢失请求含义。');
    }
    if (typeof body.model !== 'string' || !body.model.trim() || body.model.trim() !== body.model || /[\u0000-\u001f\u007f]/.test(body.model)) {
      throw new Error('请求体必须包含非空的模型名称。');
    }
    if (body.stream !== undefined && typeof body.stream !== 'boolean') {
      throw new Error('流式选项必须为布尔值。');
    }
    const request = {
      model: body.model,
      messages: validateMessages(body.messages),
      stream: body.stream === undefined ? false : body.stream,
    };
    if (Object.prototype.hasOwnProperty.call(body, 'temperature')) {
      if (typeof body.temperature !== 'number' || !Number.isFinite(body.temperature) || body.temperature < 0 || body.temperature > 2) {
        throw new Error('温度必须是零到二之间的有限数字。');
      }
      request.temperature = body.temperature;
    }
    if (Object.prototype.hasOwnProperty.call(body, 'max_tokens')) {
      if (!Number.isSafeInteger(body.max_tokens) || body.max_tokens <= 0) {
        throw new Error('最大输出长度必须是正整数。');
      }
      request.max_tokens = body.max_tokens;
    }
    return request;
  }

  function parse(command) {
    const tokens = tokenize(command);
    let address;
    let bodyText;
    let method;
    let hasAuthentication = false;
    let optionsEnded = false;

    function consumeOption(option, value) {
      if (value === undefined || value === '') throw new Error('命令选项缺少参数。');
      if (option === '--url') {
        if (address !== undefined) throw new Error('仅支持一个请求地址。');
        address = value;
      } else if (option === '-X' || option === '--request') {
        if (method !== undefined) throw new Error('不支持重复指定请求方法。');
        if (value !== 'POST') throw new Error('仅支持提交聊天请求的方法。');
        method = value;
      } else if (option === '-H' || option === '--header') {
        hasAuthentication = validateHeader(value) || hasAuthentication;
      } else {
        if (bodyText !== undefined) throw new Error('仅支持一个内联请求体，不支持合并多个数据参数。');
        if (value.startsWith('@')) throw new Error('不支持从文件或标准输入读取请求体。');
        bodyText = value;
      }
    }

    for (let index = 1; index < tokens.length; index++) {
      const token = tokens[index];
      if (!optionsEnded && token === '--') {
        optionsEnded = true;
      } else if (!optionsEnded && token.startsWith('--')) {
        const separator = token.indexOf('=');
        const option = separator < 0 ? token : token.slice(0, separator);
        if (ignoredLongOptions.has(option) && separator < 0) continue;
        if (!['--url', '--request', '--header', '--data', '--data-raw'].includes(option)) {
          throw new Error('命令包含不支持的选项，请移除后再导入。');
        }
        const value = separator < 0 ? tokens[++index] : token.slice(separator + 1);
        consumeOption(option, value);
      } else if (!optionsEnded && token.startsWith('-')) {
        if (token === '-') throw new Error('不支持从标准输入读取命令参数。');
        for (let offset = 1; offset < token.length; offset++) {
          const option = token[offset];
          if (ignoredShortOptions.has(option)) continue;
          if (!['X', 'H', 'd'].includes(option)) {
            throw new Error('命令包含不支持的选项，请移除后再导入。');
          }
          const value = offset + 1 < token.length ? token.slice(offset + 1) : tokens[++index];
          consumeOption(`-${option}`, value);
          break;
        }
      } else {
        if (address !== undefined) throw new Error('仅支持一个请求地址。');
        address = token;
      }
    }

    if (address === undefined) throw new Error('命令缺少请求地址。');
    validateURL(address);
    if (bodyText === undefined) throw new Error('命令缺少内联请求体。');
    let body;
    try {
      body = JSON.parse(bodyText);
    } catch (_) {
      throw new Error('请求体不是有效的对象格式，请检查引号和内容。');
    }
    const request = validateBody(body);
    request.warnings = ['已忽略原始地址，实际发送使用本页同源网关。'];
    if (hasAuthentication) request.warnings.push('已丢弃认证请求头，实际认证沿用网关配置。');
    return request;
  }

  const api = Object.freeze({ parse, validateMessages });
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  else globalThis.CurlImport = api;
})();
