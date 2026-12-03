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

## Chat from the terminal

Start the gateway with an existing provider configuration, then run `gateway chat --config ... --session ...` in another terminal to stream a conversation through its `/v1/chat/completions` endpoint. Blank lines submit multiline prompts. `/model` changes the requested model for the next turn, `/new` switches to another named session, and `/export` writes a Markdown transcript. See the [terminal chat walkthrough](examples/terminal_chat/README.md) for a complete session and resume example.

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

## Preview a route

Use the `route-preview` command to evaluate a representative request against the configured model aliases and routing profile without contacting a provider:

```sh
go run ./cmd/gateway route-preview \
  --config examples/demo.yaml \
  --model budget \
  --profile fast \
  --message 'Explain a rainbow in one sentence.'
```

The example selects `private / rapid` and shows `public / budget` as its fallback. The command prints the request details, matched profile, selected upstream model, and fallback path. The dashboard at `/` includes the same preview and a copyable request. Run `go run ./cmd/llm-router --config examples/demo.yaml` to open it. The sample provider and profile definitions are in `examples/demo.yaml` and `examples/profiles.json`. Run `./scripts/smoke-route-preview.sh` to check the CLI result against those sample rules.

## Model presets

Create named model presets in the dashboard to select an existing provider/model and set default generation settings without changing your app. A preset name works in the normal request `model` field; explicit request settings take precedence. See the [model presets quickstart](docs/model-presets-quickstart.md) for setup and a live-backend smoke command.

## Provider health and model availability

Run an on-demand check from the same configuration used by the gateway. The included demo provider advertises text-only and vision/tool-capable models:

```sh
python3 scripts/demo_provider.py --name public --port 9011
go run ./cmd/gateway providers check --config examples/config.json
```

The gateway probes each provider's OpenAI-compatible `GET /models` endpoint, matches configured model IDs, and prints status, response time, capabilities, and failure details. Responses over one second are marked degraded. Providers can return capability metadata on each model as `{"capabilities":{"text":true,"vision":false,"tools":false}}`; configured `capabilities` are used when the provider omits it.

Start the dashboard with the same demo configuration in another terminal:

```sh
go run ./cmd/llm-router --config examples/config.json
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/), use the Provider health link to filter by status or capability, and select **Run checks** to update the board without restarting. Each available model has a **Copy request** button with a ready-to-run OpenAI-compatible curl example using the gateway alias.
