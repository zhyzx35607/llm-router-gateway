# 视觉调试台实测记录

日期：2026-12-08

从现有入口 `/vision-playground/` 完成了真实浏览器上传和同图追问。使用网关别名 `vision`（供应商 `llm-vision`，上游模型 `gpt-6.2-sol`）；无图片能力对照项为 `text-only`（`gpt-5.6-luna`）。上游地址和凭据值均未写入本记录。

上传文件为仓库原创样例 `gateway/vision_playground/examples/color-count.png`，PNG，3,788 字节，SHA-256 `cd3c4bb18fb923af68388983cc518668a2307c2a7a0f41eb34bf4c0df632222b`。页面先在 `text-only` 下显示“此模型未配置图片能力，仅支持文字。图片问答请选择支持图片的模型。”并禁用带图发送；选择 `vision` 后显示图片能力提示并启用发送。

页面实际回答与同图追问结果：

```text
首次回答：{"circle":{"color":"red","count":3},"square":{"color":"blue","count":2},"triangle":{"color":"yellow","count":1}}
同图追问：6
首字延迟：8.53 秒；总耗时：9.05 秒；服务端用量：输入 551、输出 72、合计 623 令牌
```

追问请求包含第一轮图片消息、助手回答和追问文本；浏览器侧核对了两轮请求的图片 data URL 完全一致。页面导出的 JSON 保留了模型、图片和对话内容；页面生成的流式 curl 已在终端执行并收到完整回答，颜色与数量检查通过。

同日现有 smoke 检查结果：

```text
MODEL=vision BASE_URL=http://127.0.0.1:38137 bash scripts/smoke-vision-playground/run.sh  PASS
bash scripts/smoke-chat-playground.sh  PASS
```

脱敏检查确认导出的请求没有凭据字段或上游密钥值，生成的 curl 没有认证头；仓库示例中的密钥配置仅引用 `${OPENAI_API_KEY}` 环境变量，没有保存实际凭据。记录中未保存网关配置、上游地址、密钥值或图片 Base64 内容。
