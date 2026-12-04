# Chat workspace quickstart

The gateway dashboard includes a saved conversation workspace. Select a configured model for each turn, edit the system instruction, stop an active response, and reopen or rename saved conversations. Each assistant response records the configured model that generated it. Use the conversation actions to download Markdown or JSON.

## Run with Ollama

Install and start Ollama, then download the model configured in `examples/ollama.yaml`. [Ollama](https://ollama.com)

```sh
ollama serve
ollama pull qwen2.5:7b
```

In a second terminal, start the gateway:

```sh
go run ./cmd/llm-router --config examples/ollama.yaml
```

Visit `http://127.0.0.1:8080/` and choose **Chat**. Chats are stored in `examples/chat-workspace.json` beside the gateway configuration and are available when you reopen the dashboard. Set `chat_workspace` in the YAML file to choose another path.

Run the live smoke check against that running gateway:

```sh
node scripts/smoke-chat-workspace.mjs
```

The script streams two turns, reloads the saved chat between turns, renames and reopens it, and validates Markdown and JSON exports. It retains the completed smoke conversation in the workspace so it can be opened in the dashboard. If the configured provider is unavailable, the script reports `BLOCKED` and exits with status 2 instead of claiming the live check passed. It switches to a second configured model when one is available. To try that path, pull another Ollama model and add a second model entry to the provider in your gateway YAML.

Set `CHAT_WORKSPACE_BASE_URL` or pass a gateway URL as the first argument to test a gateway listening somewhere else:

```sh
CHAT_WORKSPACE_BASE_URL=http://127.0.0.1:8081 node scripts/smoke-chat-workspace.mjs
```
