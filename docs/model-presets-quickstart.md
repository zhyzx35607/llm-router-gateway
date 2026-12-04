# Model presets quickstart

Model presets let an application keep using the normal OpenAI-compatible `model` field while the gateway selects a configured provider model and applies generation defaults. Create or edit presets in the dashboard's **Model presets** panel. The panel displays the resolved upstream model and provides a copyable request example.

For example, a preset named `writing-fast` can select provider `openai`, configured model alias `cloud`, temperature `0.7`, and 1024 output tokens. Applications then send `"model": "writing-fast"`; the gateway forwards the configured upstream model. A request's explicit `temperature`, `max_tokens`, or `max_completion_tokens` overrides the preset default.

```sh
OPENAI_API_KEY=your-key go run ./cmd/llm-router --config examples/openai.yaml
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/) and add the preset in the dashboard. The preset file defaults to `model-presets.json` beside the gateway YAML configuration. Set `model_presets: presets.json` in that YAML file to choose another path. The gateway writes preset changes to that file.

Call the gateway with the preset name as usual:

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"writing-fast","messages":[{"role":"user","content":"Draft a short thank-you note."}]}'
```

Run a smoke check that starts an isolated gateway, creates a preset through the dashboard API, sends a live completion, and checks the gateway's recorded provider and model selection:

```sh
OPENAI_API_KEY=your-key go run ./scripts/smoke-model-presets --launch --live-provider
```

The smoke command uses `OPENAI_API_KEY` and `OPENAI_BASE_URL` (or `https://api.openai.com/v1`). It uses `gpt-4o-mini` when the provider doesn't expose a model list; otherwise it selects `gpt-4o-mini` if listed or the first listed model. Set `MODEL_PRESETS_API_KEY`, `MODEL_PRESETS_BASE_URL`, and `MODEL_PRESETS_MODEL` to select another provider and model. The local gateway listens on an automatically selected loopback port and stores its preset file in a temporary directory.
