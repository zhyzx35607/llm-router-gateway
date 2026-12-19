# 网关客户端快速入门

本指南演示如何在本机启动网关，并让 OpenAI 兼容客户端通过网关访问上游模型。客户端连接的是网关地址；网关再使用配置中的上游地址和服务商密钥转发请求。

## 1. 配置并启动网关

示例配置 `examples/openai.yaml` 将客户端可选的模型别名 `cloud` 映射到上游模型 `gpt-4o-mini`。先在启动网关的终端中设置上游服务商密钥：

```sh
export OPENAI_API_KEY='your-provider-key'
```

为避免未认证的网关暴露到网络，将 `examples/openai.yaml` 中的监听地址设为仅本机可访问：

```yaml
server:
  address: "127.0.0.1:8080"
```

然后在仓库根目录启动网关：

```sh
go run ./cmd/llm-router --config examples/openai.yaml
```

`OPENAI_API_KEY` 是网关访问上游服务商的凭据，只需提供给运行网关的环境，绝不要发送给客户端。示例默认不验证客户端密钥；如需从其他设备访问，请先通过网络访问控制和具备认证的代理保护网关。

## 2. 连接客户端

将 OpenAI 兼容客户端的 Base URL 设为 `http://127.0.0.1:8080/v1`。`127.0.0.1:8080` 是网关的本机监听地址，`/v1` 是 API 路径前缀；聊天接口会在其后追加 `/chat/completions`，完整地址为 `http://127.0.0.1:8080/v1/chat/completions`。Base URL 中保留一次 `/v1`，不要重复添加，也不要把上游地址填在这里。

示例配置中的 `providers[].base_url`（本例为 `https://api.openai.com/v1`）是网关访问服务商时使用的上游 API 前缀，与客户端 Base URL 不同。网关会在该前缀后追加 `/chat/completions`，再把客户端请求转发给上游。

客户端请求的 `model` 使用网关公开的模型别名，而不是上游模型 ID。本例中填 `cloud`；网关会将它映射到上游的 `gpt-4o-mini`。可通过以下命令查看已配置的别名：

```sh
curl --fail-with-body http://127.0.0.1:8080/v1/models
```

`GATEWAY_API_KEY` 可选，仅作为统计用的客户端标识，不是认证凭据；网关不会验证传入的 `Authorization` 或 `X-API-Key`。如需区分不同集成，可设置不同的非敏感值并放入 Bearer 请求头：

```sh
export GATEWAY_API_KEY='local-chat-client'
curl --fail-with-body http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer ${GATEWAY_API_KEY}" \
  -d '{"model":"cloud","messages":[{"role":"user","content":"Reply with OK"}]}'
```

不要将上游 `OPENAI_API_KEY` 放进客户端配置或请求头。若不需要区分客户端，可省略 `GATEWAY_API_KEY` 和 `Authorization` 请求头。

## 3. 在控制台生成并复制 cURL

1. 打开 `http://127.0.0.1:8080/#request-curl`，在“生成调用代码”中选择模型别名 `cloud`，填写用户消息。
2. 不勾选“启用流式响应”，点击“生成示例”，选择“cURL”页签，再点击“复制代码”，即可取得普通请求命令。
3. 勾选“启用流式响应”后重新点击“生成示例”，再复制 cURL，即可取得流式请求命令；生成的命令包含 `-N` 和 `"stream":true`。
4. 执行复制的命令前，在终端设置 `export GATEWAY_API_KEY='local-chat-client'`。此变量仍只是客户端统计标识；生成示例要求设置它，不代表网关要求认证。

生成和复制代码不会调用上游；点击“试运行”或执行复制的命令才会发送真实请求，并可能产生服务商费用。示例使用当前控制台的网关地址，不会让客户端直接连接 `providers[].base_url`。

## 可选：配置便于记忆的模型名

在网关 YAML 配置所在目录创建 `model-aliases.json`，也可通过 YAML 的 `model_aliases` 显式指定文件路径：

```json
{
  "aliases": [
    {
      "name": "assistant",
      "provider": "openai",
      "model_alias": "cloud",
      "enabled": true
    }
  ]
}
```

`provider` 和 `model_alias` 必须引用配置中已有的服务商及其模型别名，`name` 不能与已有的模型别名冲突。只有启用的名称才能用于聊天请求；上例可将请求的 `model` 设为 `assistant`。注意，`/v1/models` 列出的是配置中的模型别名，而不是这些便于记忆的名称。

## 本地验证

如需使用合成本地上游而非真实服务商密钥进行检查，在仓库根目录运行：

```sh
python3 scripts/smoke_client_quickstart.py
```

该验证只覆盖本地网关与合成上游，不连接真实服务商，不代表外部服务商或真实模型调用已验收。
