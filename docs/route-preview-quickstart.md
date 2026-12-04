# Route preview quickstart

The gateway can evaluate a request against its configured routing profiles before sending traffic to a provider. The sample setup uses two local demo providers and the `cheap` and `fast` profiles in `examples/profiles.json`.

Run the CLI preview:

```sh
go run ./cmd/gateway route-preview \
  --config examples/demo.yaml \
  --model budget \
  --profile fast \
  --message 'Explain a rainbow in one sentence.'
```

The `fast` profile selects provider `private`, alias `rapid`, and upstream model `demo-fast-model`. Its fallback path is provider `public`, alias `budget`, upstream model `demo-budget-model`.

To inspect the same decision in the dashboard, start the gateway with the sample configuration:

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/), enter `budget`, choose `fast`, and enter a representative message. The preview shows the matched profile and ordered fallback path. **Copy request** copies a curl request in the format accepted by `POST /v1/chat/completions`:

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"budget","router_profile":"fast","messages":[{"role":"user","content":"Explain a rainbow in one sentence."}]}'
```

The sample configuration is in `examples/demo.yaml`, which loads `examples/profiles.json` through its `routing_profiles` setting. The provider URLs point to the local demo services used by `scripts/smoke-routing.sh`.
