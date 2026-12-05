# LLM Router Gateway

A small gateway and model comparison workspace. Send one prompt to several configured models, then compare their answers, route, provider, latency, token usage, and estimated cost in the dashboard or terminal.

## Try it locally

Requires Go 1.22 or newer. Start the credential-free fixture gateway:

```sh
go run ./cmd/gateway -config gateway/model_compare/fixtures/config.json -addr 127.0.0.1:8080
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/) for the comparison dashboard. Select models, enter a prompt, and optionally attach images.

To send one chat-completions request and copy a runnable curl command from the dashboard, see the [chat playground quickstart](docs/chat-playground-quickstart.md). Run `bash scripts/smoke-chat-playground.sh` for an end-to-end check against a local test provider.

Run the same comparison from another terminal:

```sh
go run ./cmd/model-compare --url http://127.0.0.1:8080 --models fixture-fast,fixture-balanced,fixture-reasoning --prompt 'Explain caching in one paragraph' --format markdown
```

Use `--format json` for machine-readable results. Repeat `--image path/to/file.png` to attach images from the CLI. The included fixture models need no API keys and provide deterministic local responses for trying the workflow.

## Run a prompt batch

With a running `llm-router` configured with a provider, map the CSV columns and save both export formats:

```sh
go run ./cmd/llm-router batch \
  --url http://127.0.0.1:8080 \
  --input examples/prompt_batches/prompts.csv \
  --model your-configured-alias \
  --prompt-column prompt \
  --id-column case_id \
  --csv-out answers.csv \
  --jsonl-out answers.jsonl
```

The batch command verifies the model through `/v1/models` and sends each prompt through `/v1/chat/completions`. To retry only selected failed rows, pass the original input again with a previous CSV export and a comma-separated list of row IDs: `--rerun-unsuccessful --previous answers.csv --select alpha-74,beta-31`. Successful and unselected rows remain in the new exports.

Preview prompt size and configured cost before sending a request with [`gateway estimate`](docs/request-preview-quickstart.md). It reads a JSON conversation and local pricing metadata without contacting a model.

## Development checks

```sh
go test ./...
go vet ./...
bash scripts/smoke-model-compare.sh
bash scripts/smoke-request-preview.sh
```

To verify batch answers against a real configured provider, set `PROMPT_BATCH_URL` and `PROMPT_BATCH_MODEL` to a running gateway and run `bash scripts/smoke-prompt-batches.sh`. The batch smoke deliberately requires that live gateway; fixture and demo providers are not end-to-end provider verification.
