# LLM 路由网关

这是一个轻量级 OpenAI 兼容模型网关。应用只需连接一个接口，即可调用已配置的模型；仪表盘提供请求记录、模型路由、对话工作区和按日用量账单。

## 功能

- 通过 `POST /v1/chat/completions` 调用多个上游模型，并支持路由策略与故障回退。
- 在仪表盘中把同一个问题并行发送给两到三个已配置模型，查看独立回答和耗时，复制回答或导出 Markdown。
- 在仪表盘中查看请求状态、令牌用量、延迟和估算费用。
- 按日期、服务商和模型汇总请求数及上游实际返回的令牌用量，查看已知用量覆盖率并导出 CSV。
- 为每个服务商模型维护币种及每百万令牌单价；费用按请求发生时保存的价格计算，不同币种分别汇总。
- 管理对话、提示词模板、批量提示词、模型预设、路由预览和上游健康状态。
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

## 流式调试台

调试台直接读取网关当前配置的模型，并通过同一个 `/v1/chat/completions` 接口发送流式请求。它会逐段显示回答、首字延迟、总耗时和上游实际返回的令牌用量；上游没有提供用量时显示“未提供”。可在同一会话中连续追问、停止生成、复制完整回答，或复制可直接执行的 `curl -N` 请求。

使用真实 OpenAI 兼容服务进行短冒烟验证：先在终端设置密钥并启动示例配置，再打开调试台。

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

访问 [http://127.0.0.1:8080/stream-playground/](http://127.0.0.1:8080/stream-playground/)，选择当前账号可用的模型，发送一个需要较长回答的问题，确认文字在生成过程中逐段出现；再在同一会话中追问并核对完整回答。测试停止按钮后发送新问题，确认会话仍可继续。最后复制页面提供的 `curl` 命令并在终端执行，检查请求地址仍为本地网关且模型别名与页面选择一致。该流程会调用真实上游并可能产生费用；没有可用密钥或上游服务时，真实模型冒烟未验证。

本次真实模型冒烟结果记录在[流式调试台真实模型验收](docs/stream-playground-live-acceptance.md)。

## 图片问答调试台

在模型配置中为支持图片的上游模型设置 `capabilities.vision: true`，然后打开 [视觉调试台](http://127.0.0.1:8080/vision-playground/)。调试台支持 PNG、JPEG、GIF 和 WebP 图片，可流式回答并在同一会话中追问同一张图片；未声明图片能力的模型会显示提示。

页面可复制包含图片数据和对话历史的可运行 curl，也可导出请求 JSON。请求内容不包含页面凭据，图片编码和真实模型验收步骤见[图片问答指南](docs/vision-playground-quickstart.md)。本轮真实验收记录见[视觉调试台实测记录](docs/vision-playground-live-acceptance.md)。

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

在主网关仪表盘的“用量账单”中选择日期范围，可按日、服务商和模型筛选输入令牌、输出令牌、缓存输入令牌、请求数和估算费用，也可下载当前筛选结果的 CSV。页面显示所选请求的已知用量覆盖率；费用按币种分别汇总，不会把不同币种相加。

在“模型单价”中填写币种代码（例如 `USD` 或 `CNY`）、输入和输出的每百万令牌单价；缓存输入单价可选。留空缓存输入单价时，缓存令牌按普通输入单价计算。每条用量记录的费用按以下口径估算：

```text
((输入令牌 - 缓存输入令牌) × 输入单价
 + 缓存输入令牌 × 缓存输入单价
 + 输出令牌 × 输出单价) ÷ 1,000,000
```

例如输入 100、其中缓存输入 10、输出 20，单价分别为 USD 0.4、USD 0.1、USD 1.6 / 百万令牌，则估算费用为 `(90×0.4 + 10×0.1 + 20×1.6) ÷ 1,000,000 = USD 0.000069`。

价格在请求完成时随记录保存；之后修改单价只影响后续请求，不会重算历史费用。若上游没有返回缓存令牌数，网关会将已知输入令牌按普通输入单价估算，并在缓存用量栏留空。网关不代表上游账单，实际扣费可能因供应商计费规则、折扣、上下文计费方式或缺失用量而不同。

网关会记录上游响应提供的令牌用量，并按 UTC 日期汇总。上游未返回完整输入和输出用量的请求显示“用量未知”，不会记成零令牌或零费用；历史记录中缺失的字段也不会从请求内容推算补齐。缓存令牌仅在上游提供时单独统计。账单从启用用量记录后开始累积；启用前的请求不会补录。当前价格保存在配置指定的 JSON 文件中，用量及发生时价格快照保存在同目录的 JSONL 文件中，默认分别为配置文件所在目录下的 `usage-costs.json` 与 `usage-costs.jsonl`。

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
        currency: USD
        # 以下价格仅为字段示例，请按实际合同或供应商账单填写
        input_cost_per_1m_tokens: 0.4
        output_cost_per_1m_tokens: 1.6
        # 可选；不填写时缓存输入按普通输入价格估算
        cached_input_cost_per_1m_tokens: 0.1
```

单价可在上述 YAML 中配置，也可在页面按“服务商 + 模型别名”维护；不同服务商使用同一别名时，可分别填写单价。必须同时填写输入和输出价格，费用才可计算。没有完整用量、没有请求发生时价格，或输入/输出价格未配置的请求不会被当作零费用。旧版每千令牌 USD 配置和价格文件会在读取时换算为每百万令牌，不会改变原有单价。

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

账单验收脚本会启动真实网关进程和本地 OpenAI 兼容测试上游，分别发送普通与流式请求，检查用量未知处理、单价快照、按币种汇总、筛选和 CSV 导出。它验证网关集成，不代替真实供应商联调；没有可用密钥或模型权限时，应将真实供应商联调记为未验证。其他演示脚本位于 `scripts/` 目录。

要验证真实供应商的普通与流式请求，可运行以下命令。默认配置使用 `OPENAI_API_KEY` 和 `gpt-4o-mini`，各发送一条最多生成 8 个令牌的请求，可能产生少量供应商费用。使用其他 OpenAI 兼容服务时，可设置 `USAGE_COSTS_BASE_URL`、`USAGE_COSTS_PROVIDER`、`USAGE_COSTS_MODEL`，并按需设置 `USAGE_COSTS_API_KEY`。脱敏验收结果保存在 `docs/usage-costs-live-evidence.md`，不保存密钥或回答正文。验收使用的演示单价仅用于核对计算，不代表供应商当前费率。

```sh
export OPENAI_API_KEY='你的 API 密钥'
bash scripts/smoke_usage_costs_live.sh
```
