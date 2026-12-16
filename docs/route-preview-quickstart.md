# 路由预览快速开始

网关可以在发送请求前，根据已配置的路由策略计算请求将使用的路由。示例配置使用两个本地演示服务商，以及 `examples/profiles.json` 中的 `cheap` 和 `fast` 策略。

## 使用命令行

运行路由预览命令：

```sh
go run ./cmd/llm-router route-preview \
  --config examples/demo.yaml \
  --model budget \
  --profile fast
```

`fast` 策略会选择服务商 `private`、别名 `rapid` 和上游模型 `demo-fast-model`；备用路由按顺序为服务商 `public`、别名 `budget` 和上游模型 `demo-budget-model`。结果会显示匹配规则作为选择依据，以及首选路由和有序备用路由。可用 `--provider` 固定服务商；省略 `--profile` 时则不指定路由策略。

预览只根据配置计算路由，不探测服务商是否在线或可用，不联系上游，也不发送模型请求。

## 使用仪表盘

使用示例配置启动网关：

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)，输入 `budget`，选择 `fast`，再输入一条示例消息并点击“预览路由”。预览会显示匹配规则、选中的路由和备用路由顺序。示例消息只用于生成请求命令，不会随预览发送。

点击“复制 curl”只会复制命令；在终端执行后，命令会向 `POST /v1/chat/completions` 发起真实请求并联系配置的服务商，可能产生费用或其他上游副作用：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"budget","router_profile":"fast","messages":[{"role":"user","content":"用一句话解释彩虹。"}]}'
```

示例配置位于 `examples/demo.yaml`，通过 `routing_profiles` 加载 `examples/profiles.json`。其中的服务商地址指向 `scripts/smoke-routing.sh` 使用的本地演示服务。
