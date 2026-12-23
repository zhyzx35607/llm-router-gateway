# 请求调试台本地上游夹具

此夹具可单独启动，用于核对 OpenAI 兼容请求。按下方命令启动时默认绑定到本机回环地址，不记录请求正文或认证头。

```sh
python3 -B examples/request_playground/upstream.py --port 9013
```

协议约定：

- `GET /health` 返回 `{"status":"ok"}`，供脚本等待服务就绪。
- `GET /v1/models` 返回成功模型 `request-playground-fixture-model`、拒绝模型 `request-playground-fixture-rejection-model` 和中断模型 `request-playground-fixture-interruption-model`。
- `POST /v1/chat/completions` 对成功模型返回固定文本 `Local fixture completed the streaming request.`；拒绝模型返回 HTTP 503。
- 成功模型的流式请求以 SSE 发送回答、结束标记和 `[DONE]`。中断模型的流式请求发送 `Local fixture returned a partial response.` 后关闭连接，不发送结束标记或 `[DONE]`。
- 中断模型的非流式请求返回正常的 OpenAI 兼容完成响应，其中包含相同的部分回答文本。
- 除上述路径外返回 HTTP 404；夹具不校验认证、不代理外网，也不依赖服务商密钥。

这是本地协议夹具，不代表真实模型的回答质量、延迟、计费、认证要求或所有 OpenAI 兼容服务商行为；仅模拟以上三种结果，不验证图像、工具调用或复杂流式分块。
