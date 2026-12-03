# LLM Router Gateway

A small Go gateway that gives OpenAI-compatible clients one endpoint for named models hosted locally or by explicitly configured OpenAI-compatible providers. Configure a model alias once, then select it with the `model` field in your existing client.

## Quickstart with Ollama

Install Ollama and pull the model used by the included configuration before starting the gateway.

```sh
ollama pull qwen2.5:7b
go run ./cmd/llm-router --config examples/ollama.yaml
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/) for the dashboard. Choose a configured model, send a prompt, and inspect recent requests with their upstream, latency, reported token usage, and response content.

The gateway exposes `GET /v1/models`, `POST /v1/chat/completions`, and `GET /api/requests` for recent request details. Use the alias `local` in the request, even though the upstream Ollama model is named `qwen2.5:7b`.

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Explain a rainbow in one sentence."}]}'
```

Streaming uses the standard OpenAI chat-completions format.

```sh
curl -N http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Explain a rainbow in one sentence."}],"stream":true}'
```

## Configure a cloud provider

`examples/openai.yaml` shows how to configure the OpenAI API as an upstream with the alias `cloud`. The `api_key` value expands `${OPENAI_API_KEY}` from the environment. Set that variable before starting the gateway and keep credentials out of source control.

```sh
OPENAI_API_KEY=your-key go run ./cmd/llm-router --config examples/openai.yaml
```

Aliases are the model names clients see through `/v1/models` and pass in chat-completion requests. Each alias points to the provider and upstream model configured in YAML.

## Build and verify

Build an installable local binary with:

```sh
go build -o llm-router ./cmd/llm-router
./llm-router --config examples/ollama.yaml
```

Run the same checks used by CI with:

```sh
go test ./...
go vet ./...
go build ./cmd/llm-router
```

## Routing profiles and request dashboard

Add `routing_profiles: profiles.json` to a gateway YAML configuration. The path is resolved relative to that YAML file. Each profile lists configured model aliases in preference order, along with budget and latency hints and optional provider exclusions. Reusing an alias across providers lets the gateway retry another provider when an upstream is unavailable.

Select a profile with `X-Router-Profile`. The optional `router_profile` JSON field works for clients that cannot set custom headers, and the header takes precedence when both are present. The selected alias replaces the request's `model` value for the upstream while the gateway preserves the OpenAI-compatible response.

Provider model entries can set `input_cost_per_1k_tokens` and `output_cost_per_1k_tokens`. When both rates are configured, the dashboard estimates request cost from the upstream's reported prompt and completion token counts. Open `/` or `/dashboard` to review recent requests, filter by time range, and inspect the selected profile, provider, routed model, latency, cost, and fallback events.

Run a local two-provider demo and an end-to-end curl smoke check with:

```sh
./scripts/smoke-routing.sh
```

The script starts two local OpenAI-compatible demo providers and the gateway, sends requests with `X-Router-Profile: cheap` and `X-Router-Profile: fast`, checks the request records and metrics returned by `/api/requests`, then stops the processes. While it is running, open `http://127.0.0.1:8080/` for the dashboard. The standalone curl requests are:

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Profile: cheap' \
  -d '{"model":"budget","messages":[{"role":"user","content":"hello"}]}'

curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Profile: fast' \
  -d '{"model":"budget","messages":[{"role":"user","content":"hello"}]}'

curl 'http://127.0.0.1:8080/api/requests?range=all'
```

The complete two-provider configuration is in `examples/demo.yaml`, with profiles in `examples/profiles.json`.
