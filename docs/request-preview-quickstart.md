# Request preview quickstart

Estimate a conversation before sending a paid request:

```sh
go run ./cmd/gateway estimate \
  --messages examples/request_preview/conversation.json \
  --max-output 500
```

The CLI uses `gateway/model_compare/fixtures/config.json` by default, so this example uses the configured fixture pricing. Pass `--config path/to/config.json` to preview the models and prices in another model configuration. The output lists the estimated input charge and the possible output charge from zero through the requested maximum, in USD. A model with no configured rate is labeled unavailable.

The included conversation estimates to 11 input tokens. For `fixture-fast`, whose configured rates are $0.10 per million input tokens and $0.20 per million output tokens, the input cost is $0.0000011 and the output cost range at 500 requested tokens is $0 to $0.0001. The combined request estimate is therefore $0.0000011 to $0.0001011.

To use the estimator in the dashboard, start its configured model comparison server:

```sh
go run ./cmd/gateway -config gateway/model_compare/fixtures/config.json -addr 127.0.0.1:8080
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/), paste an OpenAI-style conversation into the preview area, choose models, and set the maximum output tokens. The side-by-side table shows input and possible output costs. Use the copy action to put the selected model and request parameters into the existing request workflow.

Input size is an approximation: it counts Unicode characters in message roles and text, estimates one token per four characters, and adds a small per-message and per-conversation allowance. It is not a provider tokenizer and can differ from the provider's actual count. Image and tool payloads, and provider-specific request formatting, are not counted. Preview only reads the conversation and local model configuration; it does not send the prompt to any provider.
