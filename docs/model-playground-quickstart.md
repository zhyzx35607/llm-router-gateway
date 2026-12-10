# 模型试用快速开始

模型试用页使用网关当前配置的聊天模型和 `/v1/chat/completions` 请求链路。每个会话保存在网关配置文件同目录的 `chat-sessions.json`（也可在 YAML 的 `chat_sessions` 字段指定路径），刷新页面后可恢复继续。每轮请求都会携带会话中的完整消息上下文；切换模型只影响下一轮。页面会显示每条回答实际使用的路由模型、上游模型、服务商、耗时和上游返回的用量。

## 配置并启动

在网关 YAML 中配置至少一个可用的 OpenAI 兼容聊天模型及真实的上游服务商地址、模型 ID 和 API 密钥。例如，仓库的 `examples/openai.yaml` 配置了两个模型别名：

```yaml
providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: ${OPENAI_API_KEY}
    models:
      - alias: cloud
        model: gpt-4o-mini
      - alias: cloud-4.1-mini
        model: gpt-4.1-mini
```

设置你有权调用的真实密钥并启动网关：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开 [http://127.0.0.1:8080/model-playground](http://127.0.0.1:8080/model-playground)，新建会话并选择一个模型，发送第一条消息。等待回答完成后切换到另一个模型发送追问；网关会将前几轮的用户消息和回答一起提交。可以重命名、删除或从左侧列表恢复会话。刷新页面后重新打开会话，再发一条追问即可继续交流。会话默认保存在网关配置文件旁的 `chat-sessions.json`；设置 YAML 中的 `chat_sessions` 可更改保存路径。

每条回答旁会显示网关记录的实际路由模型和请求耗时，以及上游返回的输入、输出和总令牌用量。若上游没有返回用量，页面会标明用量未提供。

## 检查真实调用

完成多轮聊天后，可从仪表盘的请求记录核对每轮的状态、路由模型、耗时和用量。也可在网关运行期间，通过终端脚本对配置的模型进行真实调用检查：

```sh
bash scripts/smoke-model-playground.sh cloud cloud-4.1-mini
```

网关不在本机 `127.0.0.1:8080` 时设置其地址，例如：

```sh
BASE_URL='http://127.0.0.1:9000' bash scripts/smoke-model-playground.sh cloud cloud-4.1-mini
```

脚本经网关向真实模型发送请求并核对 `/api/requests` 调用记录。请求失败、模型凭据无效或上游不可用时，真实模型实测未完成；不能用固定回答替代真实上游验证。

一次包含模型切换、刷新恢复和继续聊天的四轮真实上游验收记录见[多轮会话验收](model-playground-live-acceptance.md)。

在同一会话中保存并复用变量模板、切换到另一真实模型完成第二轮请求的记录见[提示词模板双模型验收](model-playground-prompt-template-live-acceptance.md)。

## 费用和用量

每轮都会向所选模型发起真实上游请求，可能按服务商规则产生费用。用量仅来自上游响应；请求耗时来自网关的实际调用记录。实际费用以服务商账单为准。配置令牌单价后，可在网关账单中查看估算费用。
