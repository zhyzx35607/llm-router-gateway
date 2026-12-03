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
