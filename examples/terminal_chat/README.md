# Terminal chat walkthrough

Use the gateway's configured model aliases and presets from an interactive terminal. The chat command sends OpenAI-compatible requests to the running gateway, so provider selection and routing stay in the gateway.

## Start the gateway

In one terminal, start the gateway with the included OpenAI configuration. The `cloud` alias in that file uses `gpt-4o-mini`.

```sh
export OPENAI_API_KEY=your-key
go run ./cmd/llm-router --config examples/openai.yaml
```

## Start or resume a named conversation

In another terminal, start a session named `trip-planning`.

```sh
go run ./cmd/gateway chat --config examples/openai.yaml --model cloud --session trip-planning
```

Enter a prompt over as many lines as needed, then submit it with a blank line. The assistant's reply streams as it arrives. After the response, the command shows the requested model and token usage when the provider reports it.

```text
> I'm planning a three-day trip to Kyoto in April.
... I like gardens and quiet neighborhoods.
...
> [assistant response streams here]
Model: cloud
Usage: ...
```

Ask a follow-up in the same session. Use `/model <name>` to choose a configured model alias or a gateway model preset for the next turn. `/model` without a name displays the current choice.

```text
> Suggest a relaxed itinerary based on those preferences.
...
> [assistant response streams here]
```

Use `/export trip-planning.md` to write the current conversation as Markdown, or start the command with `--export trip-planning.md` to export when you exit. `/new weekend` switches to a new named conversation. `/exit` saves the current session and returns to the shell.

Run the same command again with `--session trip-planning` to resume the conversation. The saved transcript retains user and assistant roles, so later requests include the previous turns as conversation context.

```sh
go run ./cmd/gateway chat --config examples/openai.yaml --session trip-planning
```

Sessions are stored locally by name. Keep the exported Markdown file wherever you want to retain or share the transcript.
