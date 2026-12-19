# 控制台客户端快速接入验收材料

- `feature.patch` 是相对 `origin/main` 的完整功能补丁，包含认证语义、地址拼接、公开模型别名与原有测试断言，供逐行核对。
- `run.log` 是真实 Chromium 浏览器验收完整输出：页面生成并复制 cURL 后，脚本原样执行命令，覆盖 JSON 普通响应、分段 SSE 流和上游 503；包括请求命令、响应头/正文、分段时间线及断言结果。
- `screenshot.png` 展示控制台生成代码面板和错误场景的公开模型别名 `quickstart-error`。页面说明客户端请求网关 `/v1/chat/completions`，不应重复追加 `/v1`。
- `json/`、`stream/`、`error/` 分别保存页面复制的命令、响应头、完整响应正文和 stderr；`stream/sse-timeline.json` 保存分段到达时间。
- `upstream-requests.json` 记录三个本地上游请求的路径与映射后模型；上游合成 Bearer 凭据已替换为明确的脱敏标记。没有真实服务商请求或真实密钥。
- `browser-events.json` 记录浏览器错误与非本地请求检查结果；`gateway.log`、`models.json`、`stream-timeline.json` 是同次本地合成上游运行的辅助记录。

验收使用仓库脚本 `scripts/smoke_client_quickstart.py`，不是手工拼接请求。运行输出显示普通响应 HTTP 200、流式响应 HTTP 200 且多个数据块分别到达并以 `[DONE]` 结束、失败场景 HTTP 503 且 `curl --fail-with-body` 返回 22 并保留上游错误正文。客户端凭据使用环境变量 `GATEWAY_API_KEY` 占位符；脚本同时检查它不会被转发给上游，也不会将上游凭据泄露到响应中。
