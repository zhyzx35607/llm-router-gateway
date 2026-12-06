# Chat playground

Start the gateway with a provider and at least one configured model alias. The included OpenAI-compatible example uses `OPENAI_API_KEY` from the environment:

```sh
export OPENAI_API_KEY=your-key
go run ./cmd/llm-router --config examples/openai.yaml
```

Open `http://127.0.0.1:8080/#playground`, choose a configured model alias, enter a message, and send it. The result panel shows the selected model, elapsed time, and response or request error. Use **Copy curl** to copy a command for the same chat-completions request.

Provider configuration lives under `providers` in the gateway YAML. `base_url` is the provider's OpenAI-compatible API base, `api_key` can expand an environment variable, `alias` is the model name callers select through the gateway, and `model` is the upstream provider's model ID:

```yaml
server:
  address: ":8080"

providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: ${OPENAI_API_KEY}
    models:
      - alias: chat
        model: gpt-4o-mini
```

For an end-to-end local check with no external credentials, run:

```sh
bash scripts/smoke-chat-playground.sh
```

The smoke flow starts the dashboard gateway and a local OpenAI-compatible test provider, sends a non-streaming chat-completions request using the playground's curl form, and verifies the response and recorded model, provider, and latency.
