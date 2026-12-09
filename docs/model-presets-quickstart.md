# 模型调用预设快速上手

模型调用预设把常用的服务商、模型别名和生成参数保存为一个名字。你可以在仪表盘创建、编辑、复制或删除预设，在请求 Playground 选择预设后发送请求。应用仍可使用 OpenAI 兼容的 `model` 字段传入预设名称；网关会选择对应的上游模型，并应用温度、最大输出长度和系统提示。请求中明确给出的 `temperature`、`max_tokens` 或 `max_completion_tokens` 优先于预设默认值。

## 在仪表盘创建预设

先在网关配置中添加服务商、API 密钥和模型。仓库的 OpenAI 示例使用 `OPENAI_API_KEY` 环境变量：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)，在“模型预设”区域新建预设。例如，名称可设为 `writing-fast`，服务商选择 `openai`，模型别名选择 `cloud`，再填写温度、最大输出长度和系统提示。保存后，点击预设上的“在请求调试台使用”，页面会带着该预设打开请求调试台。页面会显示当前预设和实际选用的服务商、模型。

预设默认保存在网关 YAML 配置同目录下的 `model-presets.json`。如需指定其他位置，可在 YAML 中设置：

```yaml
model_presets: presets.json
```

仪表盘“模型预设”区域可将预设导出为易读的 JSON 文件，也可导入先前导出的文件。文件包含 `presets` 数组，例如：

```json
{
  "presets": [
    {
      "name": "writing-fast",
      "provider": "openai",
      "model": "cloud",
      "temperature": 0.7,
      "max_tokens": 1024,
      "system_prompt": "请用简洁、自然的中文回答。"
    }
  ]
}
```

其中 `provider` 必须对应已配置的服务商，`model` 必须对应该服务商下的模型别名。导入只会新增预设；如果文件中的任一名称与已有预设重复，整批导入都会被拒绝且不会覆盖已有内容。要修改现有预设，请在仪表盘中编辑。

## 通过兼容接口调用

在 Playground 发送请求，或让应用把预设名称作为普通模型值传给网关：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"writing-fast","messages":[{"role":"user","content":"帮我写一封简短的感谢信。"}]}'
```

## 本地功能验证

无需 API 密钥即可运行本地服务商冒烟验证。该命令会启动临时网关和两个本地测试服务商，创建并切换两个不同预设、发送请求、检查服务商和模型映射，并验证 JSON 导出与导入：

```sh
go run ./scripts/smoke-model-presets --local-provider
```

如需连接真实服务商验证，可设置密钥；测试会调用上游并可能产生费用：

```sh
MODEL_PRESETS_API_KEY='你的 API 密钥' go run ./scripts/smoke-model-presets --launch --live-provider
```

默认使用 `https://api.openai.com/v1`。设置 `MODEL_PRESETS_BASE_URL` 可指定其他 OpenAI 兼容接口，设置 `MODEL_PRESETS_MODEL` 可指定上游模型 ID。临时网关使用自动分配的本机端口，验证配置和预设文件会在结束后清理。
