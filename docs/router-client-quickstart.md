# Router client quickstart

The gateway exposes an OpenAI-compatible chat API. Point an existing client at the gateway's `/v1` base URL and use a model alias from the gateway configuration; the gateway supplies the upstream provider credentials.

## Start the gateway

The included OpenAI configuration maps the gateway model alias `cloud` to the upstream model `gpt-4o-mini`. Set a provider key in the environment:

```sh
export OPENAI_API_KEY='your-provider-key'
```

The example listens on all network interfaces by default. Since the gateway does not authenticate inbound client keys, change `server.address` in `examples/openai.yaml` to `127.0.0.1:8080` for local-only use before starting it:

```yaml
server:
  address: "127.0.0.1:8080"
```

Then start the gateway from the repository root:

```sh
go run ./cmd/llm-router --config examples/openai.yaml
```

Keep this unauthenticated gateway on loopback or behind network-level access controls and an authenticated proxy. The `OPENAI_API_KEY` is the upstream provider credential; do not send it from a client.

## Connect a client

Set the OpenAI-compatible client's base URL to `http://127.0.0.1:8080/v1`. The chat endpoint is `POST /chat/completions` under that base URL. Use `cloud` as the request's `model`:

```sh
curl --fail-with-body http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer local-chat-client' \
  -d '{"model":"cloud","messages":[{"role":"user","content":"Reply with OK"}]}'
```

The Bearer value above is an optional client identifier for usage statistics, not an access credential. The gateway does not validate `Authorization` or `X-API-Key` on inbound requests. Use a different non-sensitive identifier per integration if you want to separate usage; never put the upstream provider key in that header.

To list configured model aliases, request `GET http://127.0.0.1:8080/v1/models`. Its `data` array contains IDs such as `cloud` and `cloud-4.1-mini`; send one of these IDs in the chat request's `model` field. The gateway maps it to the upstream model ID. The `base_url` in provider configuration is different: it is the upstream API prefix, such as `https://api.openai.com/v1`.

## Optional friendly model names

You can assign a client-facing name in `model-aliases.json` beside the gateway YAML (or set the YAML `model_aliases` path explicitly):

```json
{
  "aliases": [
    {
      "name": "assistant",
      "provider": "openai",
      "model_alias": "cloud",
      "enabled": true
    }
  ]
}
```

The provider and `model_alias` must reference an existing configured model, and the friendly name must not conflict with a configured model alias. Only enabled friendly names can be used in chat requests. Use `assistant` as the request's `model`; note that `/v1/models` lists configured model aliases, not these friendly names.

For a local end-to-end check that uses a test provider instead of a real provider key, see `bash scripts/smoke-chat-playground.sh`.
