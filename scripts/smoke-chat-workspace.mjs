#!/usr/bin/env node

const baseURL = process.env.CHAT_WORKSPACE_BASE_URL || process.argv[2] || 'http://127.0.0.1:8080';

function endpoint(path) {
  return new URL(path, `${baseURL.replace(/\/$/, '')}/`).toString();
}

function blockedProvider(message) {
  const error = new Error(message);
  error.providerUnavailable = true;
  return error;
}

async function requestJSON(path, method = 'GET', value) {
  let response;
  try {
    response = await fetch(endpoint(path), {
      method,
      headers: value === undefined ? { Accept: 'application/json' } : {
        Accept: 'application/json',
        'Content-Type': 'application/json',
      },
      body: value === undefined ? undefined : JSON.stringify(value),
      signal: AbortSignal.timeout(120_000),
    });
  } catch (error) {
    throw new Error(`gateway request failed for ${method} ${path}: ${error.message}`);
  }
  if (!response.ok) {
    throw new Error(`${method} ${path} returned HTTP ${response.status}`);
  }
  if (response.status === 204) return {};
  try {
    return await response.json();
  } catch {
    throw new Error(`${method} ${path} returned invalid JSON`);
  }
}

async function streamTurn(model, messages) {
  let response;
  try {
    response = await fetch(endpoint('/v1/chat/completions'), {
      method: 'POST',
      headers: { Accept: 'text/event-stream', 'Content-Type': 'application/json' },
      body: JSON.stringify({ model, messages, stream: true }),
      signal: AbortSignal.timeout(120_000),
    });
  } catch (error) {
    throw blockedProvider(`provider request could not complete: ${error.message}`);
  }

  if (!response.ok) {
    await response.body?.cancel();
    const message = `provider returned HTTP ${response.status}`;
    if ([401, 403, 408, 429].includes(response.status) || response.status >= 500) {
      throw blockedProvider(message);
    }
    throw new Error(message);
  }
  if (!response.body) throw blockedProvider('provider returned no stream');

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = '';
  let content = '';
  let gotData = false;
  const acceptLine = (line) => {
    if (!line.startsWith('data:')) return;
    const data = line.slice(5).trim();
    if (!data || data === '[DONE]') return;
    let chunk;
    try {
      chunk = JSON.parse(data);
    } catch {
      throw new Error('provider returned an invalid streaming event');
    }
    if (chunk.error) throw blockedProvider('provider returned a streaming error');
    const delta = chunk.choices?.[0]?.delta?.content;
    if (typeof delta === 'string' && delta.length > 0) {
      gotData = true;
      content += delta;
    }
  };
  try {
    while (true) {
      const { value, done } = await reader.read();
      pending += decoder.decode(value, { stream: !done });
      const lines = pending.split('\n');
      pending = lines.pop() ?? '';
      for (const line of lines) acceptLine(line);
      if (done) break;
    }
    acceptLine(pending);
  } finally {
    reader.releaseLock();
  }
  if (!gotData || !content.trim()) throw blockedProvider('provider stream contained no assistant text');
  return content;
}

async function main() {
  const modelResponse = await requestJSON('/dashboard/api/model-presets/models');
  const models = [...new Map((modelResponse.models || []).map((model) => [model.id, model])).values()];
  if (models.length === 0 || !models[0].id) {
    process.exitCode = 2;
    console.log('BLOCKED: gateway has no configured models.');
    return;
  }

  const now = new Date().toISOString();
  let chat = await requestJSON('/dashboard/api/chats', 'POST', {
    title: `Chat workspace smoke ${now}`,
    system_instruction: 'Keep responses concise and answer the latest user message.',
    model: models[0].id,
    messages: [],
  });
  if (!chat.id) throw new Error('chat creation returned no id');
  const chatPath = `/dashboard/api/chats/${encodeURIComponent(chat.id)}`;
  let kept = false;

  try {
    const turns = [
      { model: models[0].id, prompt: 'Reply with one short sentence saying this is the first saved chat turn.' },
      {
        model: models[1]?.id || models[0].id,
        prompt: 'Continue this conversation and reply with one short sentence about the second turn.',
      },
    ];

    for (let index = 0; index < turns.length; index += 1) {
      if (index > 0) {
        chat = await requestJSON(chatPath);
        if (chat.messages.length !== 2) throw new Error('reopened chat did not contain the first saved turn');
      }
      const turn = turns[index];
      const prompt = { role: 'user', content: turn.prompt, model: turn.model, created_at: new Date().toISOString() };
      const messages = [
        { role: 'system', content: chat.system_instruction },
        ...chat.messages.map(({ role, content }) => ({ role, content })),
        { role: 'user', content: prompt.content },
      ];
      let answer;
      try {
        answer = await streamTurn(turn.model, messages);
      } catch (error) {
        if (error.providerUnavailable) {
          process.exitCode = 2;
          console.log(`BLOCKED: live provider check did not complete (${error.message}).`);
          return;
        }
        throw error;
      }
      chat.messages.push(prompt, {
        role: 'assistant', content: answer, model: turn.model, created_at: new Date().toISOString(),
      });
      chat.model = turn.model;
      chat = await requestJSON(chatPath, 'PUT', chat);
      console.log(`Turn ${index + 1} streamed through ${turn.model}.`);
    }

    chat.title = `Saved smoke conversation ${now}`;
    chat = await requestJSON(chatPath, 'PUT', chat);
    const reopened = await requestJSON(chatPath);
    if (reopened.title !== chat.title || reopened.messages.length !== 4) {
      throw new Error('saved conversation could not be renamed and reopened with both turns');
    }
    if (reopened.messages.filter((message) => message.role === 'assistant').some((message) => !message.model)) {
      throw new Error('saved assistant messages are missing model identifiers');
    }

    const exportedJSON = await requestJSON(`${chatPath}/export?format=json`);
    const markdownResponse = await fetch(endpoint(`${chatPath}/export?format=markdown`), {
      headers: { Accept: 'text/markdown' },
      signal: AbortSignal.timeout(120_000),
    });
    if (!markdownResponse.ok) throw new Error(`Markdown export returned HTTP ${markdownResponse.status}`);
    const exportedMarkdown = await markdownResponse.text();
    if (exportedJSON.messages.length !== 4 || !exportedMarkdown.includes(reopened.title)
      || !exportedMarkdown.includes('Assistant ·')) {
      throw new Error('conversation exports did not preserve the saved turns');
    }
    console.log('Reopened the saved chat and validated Markdown and JSON downloads.');

    if (models.length > 1) {
      const assistants = reopened.messages.filter((message) => message.role === 'assistant');
      if (assistants[0].model !== models[0].id || assistants[1].model !== models[1].id) {
        throw new Error('conversation did not record the configured model switch');
      }
      console.log(`Switched from ${models[0].id} to ${models[1].id} for turn two.`);
    } else {
      console.log('Model switch skipped because only one distinct configured model is available.');
    }

    kept = true;
    console.log(`Chat workspace smoke passed. Saved conversation id: ${reopened.id}`);
  } finally {
    if (!kept) {
      await requestJSON(chatPath, 'DELETE').catch(() => {});
    }
  }
}

main().catch((error) => {
  process.exitCode = 1;
  console.error(`Chat workspace smoke failed: ${error.message}`);
});
