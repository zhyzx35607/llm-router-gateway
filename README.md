# LLM 路由网关

这是一个轻量级 OpenAI 兼容模型网关。应用只需连接一个接口，即可调用已配置的模型；仪表盘提供请求记录、模型路由、对话工作区和按日用量账单。

## 功能

- 通过 `POST /v1/chat/completions` 调用多个上游模型，并支持路由策略与故障回退。
- 通过 `POST /v1/audio/transcriptions` 将录音转成文字，并沿用已配置的上游认证与模型路由。
- 在调试台选择转写模型、上传录音、试听原音、复制转写文本或下载 TXT。
- 在仪表盘中把同一个问题并行发送给两到三个已配置模型，查看独立回答和耗时，复制回答或导出 Markdown。
- 在仪表盘中查看请求状态、令牌用量、延迟和估算费用。
- 按日期和模型汇总输入、输出及上游提供的缓存输入令牌，修改单价后按当前价格重新估算，并导出 CSV。
- 管理对话、提示词模板、批量提示词、模型调用预设、路由预览和上游健康状态。预设可保存服务商、模型、温度、最大输出长度和系统提示，并可在调试台切换、编辑、复制、删除、导入或导出。
- 提供命令行批量请求和模型对比工具。

## 安装与一键启动

需要 Go 1.22 或更新版本。先在配置文件中填写上游地址、模型别名和 API 密钥；密钥可使用环境变量，例如 `api_key: "${OPENAI_API_KEY}"`。

若本机已运行 Ollama，并已下载示例配置中的模型，可直接启动：

```sh
go run ./cmd/llm-router --config examples/ollama.yaml
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/) 使用仪表盘。网关提供 OpenAI 兼容接口：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"你好"}]}'
```

## 音频转写

在配置的服务商中添加支持 OpenAI 兼容音频转写的模型。`base_url` 填写上游 API 根地址（例如 `http://127.0.0.1:8081/v1`），不要把 `/audio/transcriptions` 写进地址；网关会沿用该服务商的认证，并请求其 `/audio/transcriptions` 路径。`model` 使用配置中的模型别名，网关会将其映射为上游模型 ID。最小配置如下：

```yaml
providers:
  - name: whisper-cpp
    base_url: http://127.0.0.1:8081/v1
    api_key: ""
    models:
      - alias: whisper-local
        model: whisper-1
```

此入口只接受一个 `file` 音频文件、一个 `model` 模型别名和可选的 `language` 语言代码。文件上限为 25 MiB，成功响应为包含 `text` 字段的 JSON。当前转写请求不接受其他 multipart 字段，也不通过此入口提供语音合成或实时音频会话。

本地 whisper.cpp 兼容服务的网关配置示例见 [`examples/whisper-cpp.yaml`](examples/whisper-cpp.yaml)。在 whisper.cpp 仓库目录启动转写服务：

```sh
git clone https://github.com/ggml-org/whisper.cpp.git
cd whisper.cpp
cmake -B build
cmake --build build --config Release -j 2
bash ./models/download-ggml-model.sh base
./build/bin/whisper-server -m models/ggml-base.bin --host 127.0.0.1 --port 8081 \
  --request-path /v1 --inference-path /audio/transcriptions
```

该服务在 `http://127.0.0.1:8081/v1/audio/transcriptions` 提供 OpenAI 兼容接口。再在另一终端启动网关：

```sh
go run ./cmd/llm-router --config examples/whisper-cpp.yaml
```

如要运行仓库提供的端到端联调脚本，不必预先启动网关或 whisper-server；脚本会启动指定的本地 whisper.cpp 服务和临时网关，上传自制中文录音并验证真实转写文本：

```sh
WHISPER_SERVER=/path/to/whisper.cpp/build/bin/whisper-server \
WHISPER_MODEL=/path/to/whisper.cpp/models/ggml-base.bin \
scripts/smoke-audio-transcription.sh
```

在仪表盘的“音频转写”区域选择 `whisper-local`，上传录音并可选填写语言代码，例如 `zh`。页面提供原录音试听、转写文本复制和 TXT 下载。命令行客户端也可直接调用网关：

```sh
curl http://127.0.0.1:8080/v1/audio/transcriptions \
  -F 'model=whisper-local' \
  -F 'language=zh' \
  -F 'file=@recording.wav'
```

网关将上游返回的转写文本以包含 `text` 字段的 JSON 返回。

## 语音生成

在调试台的语音生成区域选择已配置的服务商、模型和音色，输入文字后即可请求真实上游生成 MP3，并在页面试听或下载。网关将请求转发到上游的 OpenAI 兼容 `/audio/speech` 接口，继续使用现有服务商地址和 API 密钥。首版支持范围由上游决定，只支持上游提供的语音合成模型、音色和 MP3 输出；不支持语音合成的服务商或模型会在界面中明确提示。

沿用现有服务商地址和密钥配置，在支持 OpenAI 兼容语音生成的服务商下添加模型。下面以 OpenAI 的 `tts-1` 和 `alloy` 音色为例；请按所用服务商实际支持的模型与音色填写。语音生成模型可以与聊天模型放在同一服务商配置中。

```yaml
providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: "${OPENAI_API_KEY}"
    models:
      - alias: speech
        model: tts-1
        capabilities:
          speech: true
```

启动网关并打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)，在语音生成区域选择服务商、模型和音色，输入中文试听文字，然后生成、试听并下载 MP3。以下原创短文可用于验收：

```text
清晨的风吹过窗边，街道慢慢热闹起来。今天也从一件小事开始，带着好奇，走向新的发现。
```

页面生成的 curl 示例与当前选择的服务商、模型别名、音色和文本一致，不包含真实密钥。`X-Router-Provider` 使用配置中的服务商名称，以便相同模型别名配置在多个上游时仍发送到页面选择的服务商。以下命令展示了同一请求的形式，可将真实上游生成的音频保存为 MP3：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/audio/speech \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Provider: openai' \
  -d '{"model":"speech","input":"清晨的风吹过窗边，街道慢慢热闹起来。今天也从一件小事开始，带着好奇，走向新的发现。","voice":"alloy","response_format":"mp3"}' \
  --output speech.mp3
```

真实上游验收需要配置有效且已开通语音合成的服务商密钥。在页面生成中文语音后，实际播放并下载 MP3，确认朗读内容与输入文字一致；然后复制页面生成的 curl 命令，在终端执行并用本机播放器打开输出文件。该流程会调用真实上游并可能产生费用。没有可用上游凭据时，真实生成、播放和下载验收仍未完成，静态音频不能作为生成结果。完整步骤和当前验收状态见[语音生成真实上游验收](docs/speech-generation-acceptance.md)。

## 流式调试台

调试台直接读取网关当前配置的模型，并通过同一个 `/v1/chat/completions` 接口发送流式请求。它会逐段显示回答、首字延迟、总耗时和上游实际返回的令牌用量；上游没有提供用量时显示“未提供”。可在同一会话中连续追问、停止生成、复制完整回答，或复制可直接执行的 `curl -N` 请求。

使用真实 OpenAI 兼容服务进行短冒烟验证：先在终端设置密钥并启动示例配置，再打开调试台。

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

访问 [http://127.0.0.1:8080/stream-playground/](http://127.0.0.1:8080/stream-playground/)，选择当前账号可用的模型，发送一个需要较长回答的问题，确认文字在生成过程中逐段出现；再在同一会话中追问并核对完整回答。测试停止按钮后发送新问题，确认会话仍可继续。最后复制页面提供的 `curl` 命令并在终端执行，检查请求地址仍为本地网关且模型别名与页面选择一致。该流程会调用真实上游并可能产生费用；没有可用密钥或上游服务时，真实模型冒烟未验证。

## 模型调用预设

模型调用预设可保存常用的服务商、模型别名、温度、最大输出长度和系统提示。在仪表盘打开“模型预设”管理区，可新建、编辑、复制和删除预设；在请求调试台选择预设后，当前选择会显示在页面中，并随请求发送到网关。未配置模型时，页面会提示先添加服务商和模型。预设名称也可直接作为兼容接口请求中的 `model` 值，网关会按预设选择上游服务商和模型；请求中明确提供的温度或输出长度优先于预设默认值。

预设默认保存在网关 YAML 配置同目录下的 `model-presets.json`。可在 YAML 中通过 `model_presets` 指定其他文件路径。仪表盘支持导出及导入易读 JSON 文件，文件格式如下：

```json
{
  "presets": [
    {
      "name": "writing-fast",
      "provider": "openai",
      "model": "fast",
      "temperature": 0.7,
      "max_tokens": 1024,
      "system_prompt": "请用简洁、自然的中文回答。"
    },
    {
      "name": "code-careful",
      "provider": "openai",
      "model": "reasoning",
      "temperature": 0.2,
      "max_tokens": 4096,
      "system_prompt": "先分析问题，再给出可验证的解决方案。"
    }
  ]
}
```

其中 `provider` 必须对应网关中已配置的服务商，`model` 必须对应该服务商下已配置的模型别名。该格式与调试台导出的 JSON 一致；导入时也兼容 `model_alias` 和 `max_output_tokens` 字段。准备好上游配置后，启动网关并打开仪表盘：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

在请求调试台选择 `writing-fast` 并发送请求，或通过 OpenAI 兼容接口直接调用该预设：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"writing-fast","messages":[{"role":"user","content":"帮我写一封简短的感谢信。"}]}'
```

`temperature` 和 `max_tokens` 会分别映射为聊天请求的 `temperature` 与 `max_tokens`；有预设系统提示时，网关会将它作为系统消息加入对话。导入的 JSON 会按同一预设格式校验，导出文件可备份或复制到其他网关实例。

## 模型对照

在主仪表盘顶部选择“模型对照”，勾选两到三个已配置模型，输入共同的问题，也可填写系统提示，然后开始对照。每个模型都通过主网关当前加载的上游地址和凭据独立调用；一个调用失败时，其他模型的回答仍会显示。回答卡片展示模型和上游名称、完整回答及耗时，可单独复制，也可将整次对照保存为 Markdown 文件。

`examples/openai.yaml` 提供了两个 OpenAI 兼容模型示例。设置密钥后即可启动主网关：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

访问 [http://127.0.0.1:8080/](http://127.0.0.1:8080/) 并打开“模型对照”。也可在现有 YAML 配置的任意一个或多个服务商下添加模型；页面直接读取当前网关已配置的模型，不要求另建对照配置。调用会发送到真实上游服务并按服务商规则计费，请确认所选模型对该密钥可用。

要快速体验无需外部模型服务的对比工作区，可运行内置演示：

```sh
go run ./cmd/gateway -config gateway/model_compare/fixtures/config.json -addr 127.0.0.1:8081
```

随后在浏览器打开 [http://127.0.0.1:8081/](http://127.0.0.1:8081/)。该演示用于试用模型对比界面，不会记录真实上游用量。

## 用量账单

在主网关仪表盘的“用量账单”中选择日期范围，可按日、服务商和模型查看输入令牌、输出令牌、缓存输入令牌、请求数和估算费用，也可下载 CSV。默认费用币种为美元（USD）。

单价按每千令牌填写。`input_cost_per_1k_tokens` 和 `output_cost_per_1k_tokens` 可在网关 YAML 中配置；首次启动时会用它们初始化对应模型的账单价格，之后可直接在页面修改并保存。可选的缓存输入单价 `cached_input_cost_per_1k_tokens` 为空时，缓存令牌按普通输入单价计算。每条用量记录的费用按以下口径估算：

```text
((输入令牌 - 缓存输入令牌) × 输入单价
 + 缓存输入令牌 × 缓存输入单价
 + 输出令牌 × 输出单价) ÷ 1000
```

未单独填写缓存输入单价时，第二项使用输入单价。若上游没有返回缓存令牌数，网关会将已知输入令牌按普通输入单价估算，并在缓存用量栏留空。页面明确按当前保存的单价重新计算所选日期内的历史费用；网关不代表上游账单，实际扣费可能因供应商计费规则、折扣、上下文计费方式或缺失用量而不同。

网关会记录上游响应提供的令牌用量，并按 UTC 日期汇总。上游未返回用量的请求显示“用量未知”，不会记成零令牌或零费用；历史记录中缺失的字段也不会从请求内容推算补齐。缓存令牌仅在上游提供时单独统计。账单从启用用量记录后开始累积；启用前的请求不会补录。价格保存在配置指定的 JSON 文件中，用量记录保存在同目录的 JSONL 文件中，默认分别为配置文件所在目录下的 `usage-costs.json` 与 `usage-costs.jsonl`。

配置示例：

```yaml
usage_costs: usage-costs.json

providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: "${OPENAI_API_KEY}"
    models:
      - alias: gpt
        model: gpt-4.1-mini
        input_cost_per_1k_tokens: 0.0004
        output_cost_per_1k_tokens: 0.0016
        # 可选；不填写时缓存输入按输入单价估算
        cached_input_cost_per_1k_tokens: 0.0001
```

只配置了输入或输出其中一项时，网关不会据此推定完整请求费用；在页面补齐需要的价格后，账单会按保存的价格重新计算。单价按模型别名和服务商保存；不同服务商使用同一别名时，可分别填写单价。

## 批量请求

将 CSV 中的提示词逐条发送到已配置的模型，并保存 CSV 与 JSONL 结果：

```sh
go run ./cmd/llm-router batch \
  --url http://127.0.0.1:8080 \
  --input examples/prompt_batches/prompts.csv \
  --model local \
  --prompt-column prompt \
  --csv-out answers.csv \
  --jsonl-out answers.jsonl
```

传入 `--id-column` 可保留输入文件中的行标识。要重试之前导出中失败的行，可再提供 `--rerun-unsuccessful --previous answers.csv`；也可用 `--select` 指定要重试的标识。

## 检查

运行 Go 格式与测试检查，并执行用量账单端到端验收：

```sh
go test ./...
go vet ./...
bash scripts/smoke_usage_costs.sh
```

账单验收脚本会启动真实网关进程和本地 OpenAI 兼容测试上游，分别发送普通与流式请求，检查请求统计、按当前单价汇总结果和 CSV 导出。其他演示脚本位于 `scripts/` 目录。
