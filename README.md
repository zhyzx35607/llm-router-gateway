# LLM Router Gateway

A small gateway and model comparison workspace. Send one prompt to several configured models, then compare their answers, route, provider, latency, token usage, and estimated cost in the dashboard or terminal.

## Try it locally

Requires Go 1.22 or newer. Start the credential-free fixture gateway:

```sh
go run ./cmd/gateway -config gateway/model_compare/fixtures/config.json -addr 127.0.0.1:8080
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/) for the comparison dashboard. Select models, enter a prompt, and optionally attach images.

Run the same comparison from another terminal:

```sh
go run ./cmd/model-compare --url http://127.0.0.1:8080 --models fixture-fast,fixture-balanced,fixture-reasoning --prompt 'Explain caching in one paragraph' --format markdown
```

Use `--format json` for machine-readable results. Repeat `--image path/to/file.png` to attach images from the CLI. The included fixture models need no API keys and provide deterministic local responses for trying the workflow.

Preview prompt size and configured cost before sending a request with [`gateway estimate`](docs/request-preview-quickstart.md). It reads a JSON conversation and local pricing metadata without contacting a model.

## Development checks

```sh
go test ./...
go vet ./...
bash scripts/smoke-model-compare.sh
bash scripts/smoke-request-preview.sh
```
