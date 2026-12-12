# 模型对照 CLI 与 API 快速开始

仓库提供两个模型对照入口：主网关仪表盘读取现有 YAML 路由，并把每个模型请求写入网关调用记录；独立模型对照服务读取 JSON 配置，提供 NDJSON API 和 `model-compare` 命令行工具。两种入口的配置和 API 地址不同。

## 用本地示例运行 CLI

需要本机已安装 Go。先在一个终端启动使用内置 fixture 的独立服务：

```sh
go run ./cmd/gateway \
  -config gateway/model_compare/fixtures/config.json \
  -addr 127.0.0.1:8088
```

这个配置只用于本地演示；三个 fixture 模型会返回预设风格的示例回答，不会连接真实模型服务，也不会产生上游调用费用。另开一个终端可查询模型 ID：

```sh
curl --fail --show-error http://127.0.0.1:8088/api/models
```

CLI 对选定模型发送同一问题，并可将完整结果导出为 Markdown 或 JSON：

```sh
go run ./cmd/model-compare \
  --url http://127.0.0.1:8088 \
  --models fixture-fast,fixture-balanced \
  --prompt '用一句话解释为什么要用相同问题比较模型。' \
  --format markdown > model-compare.md

go run ./cmd/model-compare \
  --url http://127.0.0.1:8088 \
  --models fixture-fast,fixture-balanced \
  --prompt '用一句话解释为什么要用相同问题比较模型。' \
  --format json > model-compare.json
```

`--models` 接受 `/api/models` 返回的 ID，多个 ID 用逗号分隔。也可用 `--help` 查看命令参数。

## 独立服务 API

`GET /api/models` 返回配置中的 `id`、`name`、`provider` 和 `route`。向 `POST /api/model-compare` 发送同一问题和模型 ID 列表：

```sh
curl --fail --show-error --no-buffer \
  -H 'Content-Type: application/json' \
  --data '{"models":["fixture-fast","fixture-balanced"],"prompt":"用一句话解释为什么要用相同问题比较模型。"}' \
  http://127.0.0.1:8088/api/model-compare
```

响应是逐行 JSON（NDJSON），模型并发运行期间会输出 `delta` 文本片段；每个模型完成时输出含完整回答和指标的 `result`，所有模型完成后以 `done` 结束。`result` 包含模型 ID、服务商、路由、耗时（毫秒）、输入与输出令牌数、美元费用估算、回答和错误。若上游未返回用量，服务会按文本长度估算令牌数；费用是按配置单价得出的估值，不是服务商账单。

请求可用 `messages`（包含 `role`、`content` 的消息数组）代替 `prompt`。可选的 `max_output` 必须大于或等于 0；大于 0 时会作为 `max_tokens` 转发给 OpenAI 兼容上游，0 或省略时使用上游默认值。可选的 `images` 是图片对象数组，每项包含 `name`、`mime_type` 和 `data`；`mime_type` 必须以 `image/` 开头，`data` 必须是匹配该 MIME 类型的 Base64 data URI。图片会附加到最后一条 user 消息，是否能处理取决于所选上游模型。

独立服务的 `POST /api/request-preview` 可在发送实际请求前估算令牌和费用：

```sh
curl --fail --show-error \
  -H 'Content-Type: application/json' \
  --data '{"models":["fixture-fast","fixture-balanced"],"messages":[{"role":"user","content":"用一句话解释为什么要用相同问题比较模型。"}],"max_output":300}' \
  http://127.0.0.1:8088/api/request-preview
```

`messages` 至少要有一条；`models` 可省略或传空数组以估算配置中的全部模型；`max_output` 可省略（默认 `0`），但不能为负数。响应包含 `input_tokens`、`max_output_tokens`、`counting_method`、`limitations`、`currency`（`USD`）及逐模型的输入、输出和总费用字段；缺少对应价格时费用字段为 `null`，可用性由 `input_pricing_available` 和 `output_pricing_available` 标明。令牌数按约每 4 个 Unicode 字符 1 个令牌、每条消息加 4 个令牌、每段对话加 3 个令牌估算；这只是近似值，不同服务商的 tokenizer 和请求格式可能不同，图片和工具负载不计入。

## 配置字段和真实上游

独立服务默认读取仓库附带的 fixture 配置 `gateway/model_compare/fixtures/config.json`，可用 `-config` 指定其他 JSON 文件。fixture 用于本地演示；配置示例见 [`gateway/model_compare/fixtures/config.json`](../gateway/model_compare/fixtures/config.json)。顶层 `models` 是模型数组，各项字段如下：

| 字段 | 含义 |
| --- | --- |
| `id`、`name` | 必填且 `id` 唯一；分别用于 API/CLI 选择和界面显示。 |
| `provider` | `fixture` 或 `openai`。 |
| `route` | 结果中显示的路由名；省略时默认为 `<provider>/<id>`。 |
| `model`、`base_url` | `openai` 必填项；分别是上游模型名和 OpenAI 兼容 API 根地址，服务会追加 `/chat/completions`。 |
| `api_key_env` | 可选环境变量名；服务读取其值并作为 Bearer 凭据发送。不要把密钥直接写入配置文件。 |
| `style`、`delay_ms` | `fixture` 的回答风格和演示延迟。 |
| `input_cost_per_million`、`output_cost_per_million` | 每百万输入/输出令牌的美元单价，用于费用估算。 |

例如，可在 fixture 配置中增加一项 OpenAI 兼容模型（将模型名和密钥变量改成自己可用的值）：

```json
{
  "id": "my-model",
  "name": "我的模型",
  "provider": "openai",
  "route": "my-provider/my-model",
  "model": "实际的上游模型名",
  "base_url": "https://api.example.com/v1",
  "api_key_env": "MY_MODEL_API_KEY",
  "input_cost_per_million": 0.5,
  "output_cost_per_million": 1.5
}
```

在启动服务前设置配置中指定的环境变量，再按前面的命令启动。连接真实上游会产生实际请求，服务商可能据此收费；fixture 则仅用于本地功能验证。

## 主网关管理 API

主网关仪表盘继续使用现有 YAML 路由，不读取上述独立服务 JSON 配置。启动主网关后，先读取模型列表并使用返回的 `id`：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/model-compare/models
```

`POST /dashboard/api/model-compare/run` 每次调用一个已配置模型；仪表盘会并行提交多个请求并把结果并排显示。使用脚本或其他客户端时，对每个模型提交相同的问题。务必以模型列表返回的完整 `id` 为准；当不同服务商有同名别名时，ID 也包含服务商信息。请求字段为 `model_id`、`prompt`，以及可选的 `system_prompt`、`max_output_tokens`。例如 `examples/openai.yaml` 中 `openai` 服务商的两个别名 `cloud` 和 `cloud-4.1-mini`，ID 分别为 `openai/cloud` 和 `openai/cloud-4.1-mini`：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/model-compare/run \
  -H 'Content-Type: application/json' \
  -d '{"model_id":"openai/cloud","prompt":"比较两种设计方案的主要取舍。","system_prompt":"请用简体中文回答。","max_output_tokens":300}'

curl --fail --show-error http://127.0.0.1:8080/dashboard/api/model-compare/run \
  -H 'Content-Type: application/json' \
  -d '{"model_id":"openai/cloud-4.1-mini","prompt":"比较两种设计方案的主要取舍。","system_prompt":"请用简体中文回答。","max_output_tokens":300}'
```

响应包含 `response`、`first_response_ms`、`latency_ms`、`usage`、`estimated_cost_usd` 及模型和服务商信息。成功或失败的上游请求都会按网关的请求记录规则保存。该接口使用主网关当前模型路由、凭据和用量账单单价，并复用网关调用记录；费用仅在上游返回完整用量且已配置对应单价时提供。真实请求可能产生服务商费用。

## CLI 附加用法与冒烟验证

CLI 的 `--models` 接受 `/api/models` 返回的一个或多个 ID，多个 ID 用逗号分隔。除 `--prompt` 外，也可将问题作为位置参数传入；`--image` 可重复指定图片文件并发送给支持图像输入的 OpenAI 兼容模型：

```sh
go run ./cmd/model-compare \
  --url http://127.0.0.1:8088 \
  --models fixture-fast,fixture-balanced \
  --format json \
  '解释为什么要用相同问题比较模型。' > model-compare.json

go run ./cmd/model-compare \
  --url http://127.0.0.1:8088 \
  --models vision-model \
  --image 图片文件 \
  --prompt '描述图片中的主要内容。' \
  --format markdown > model-compare.md
```

本地端到端冒烟脚本可验证 API、CLI 及报告字段：

```sh
bash scripts/smoke-model-compare.sh
```
