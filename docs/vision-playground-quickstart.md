# Ask a vision model about an image

The dashboard playground accepts an image and a question, streams the answer, and shows the request payload used by the gateway. The copied curl command reads that exported payload from a file and contains no provider credentials.

## Start a configured provider

Use a provider configuration with a vision-capable model. For the included OpenAI example, set `OPENAI_API_KEY` in your shell and use an image-capable model ID in `examples/openai.yaml`. Mark the model's capability as vision so it appears in the playground's vision model list:

```yaml
models:
  - alias: cloud
    model: gpt-4o-mini
    capabilities:
      text: true
      vision: true
```

Start the gateway:

```sh
go run ./cmd/llm-router --config examples/openai.yaml
```

Open `http://127.0.0.1:8080/`, choose a vision-capable configured model, attach an image, ask a question, and send it. The response streams into the playground. The submitted image remains visible beside the conversation. Use **Copy curl** to export the request JSON and copy a curl command that references that file.

## Run the smoke check

With the gateway running, set `MODEL` to its configured model alias and run:

```sh
MODEL=cloud bash scripts/smoke-vision-playground/run.sh
```

The check submits the generated sample image as a streamed chat completion and verifies the response names the cat and red bowl and reads the sample sign. The bundled sample contains an orange cat, a red bowl, and a yellow sign reading “VISION TEST”. Set `BASE_URL` when the gateway is not at `http://127.0.0.1:8080`, set `API_KEY` only if your gateway requires bearer authentication, and set `EXPECTED_TERMS` to comma-separated expected words when using another sample image.
