# 服务商实时探测验收

## 范围与安全边界

控制台 `/#provider-live-probe` 只有在用户选择服务商、模型及模式并点击“发送探测”时，才调用 `POST /dashboard/api/provider-live-probe`。读取模型只读取网关已有配置，不访问上游；切换选项也不自动试发。探测直接请求所选服务商，不改变已有路由，不验证路由策略或故障切换。

页面始终提示真实上游调用可能产生费用，且不会要求或传输服务商密钥；网关在服务端读取配置中的密钥。实际服务商的试发会消耗令牌、额度并可能收费。请仅在本机或受控网络使用管理页面。

下述自动验收构建并启动真实网关进程，由 Chromium 操作实际仪表盘，经网关 HTTP 转发到本地受控 fixture。没有拦截浏览器请求或伪造页面响应，不使用外部服务商凭据，也不产生真实模型费用。此结果不能证明商业服务商的凭据、额度、模型权限或推理服务可用；真实服务商配置和手动试发方式见 README。

## 最终提交复跑

需要 Go 1.22 或更新版本、Python 3、Python Playwright 和 Chromium；脚本不自动安装依赖，浏览器不可用会明确失败。先提交所有改动并确认工作区干净，再在仓库根目录执行：

```sh
git status --porcelain
git rev-parse HEAD
PROVIDER_LIVE_PROBE_ARTIFACT_DIR=.tmp-verification/provider-live-probe-final \
  python3 scripts/smoke_provider_live_probe.py
(cd .tmp-verification/provider-live-probe-final && sha256sum -c sha256sums.txt)
```

请使用新的或空的产物目录，避免混入旧截图或日志。脚本在 `validation.json` 和 `smoke.log` 中记录完整 `head_sha`、工作区是否干净；还记录脚本和本次构建网关二进制的 SHA-256。最终验收应同时满足退出码为 0、`status` 为 `passed`、`working_tree_clean` 为 `true`，且 `head_sha` 与交付提交一致。

## 三种浏览器场景

| 场景 | 截图 | 核验内容 |
| --- | --- | --- |
| 普通成功 | `regular-success.png` | 成功状态、完整回复、普通模式、耗时和上游 HTTP 200 |
| 逐段流式成功 | `streaming-partial.png`、`streaming-complete.png` | 首段先显示且仍在请求中；完成后追加末段，并显示耗时与上游 HTTP 200 |
| 上游失败 | `upstream-failure.png` | 可见的 HTTP 503 错误、普通模式、耗时及上游状态；错误中的合成密钥替换为 `[redacted]` |

fixture 发送流式首段后等待门闩。浏览器必须在门闩关闭、请求尚未完成时显示首段并截图，脚本才允许 fixture 发送末段。因此 `streaming-partial.png` 不是请求结束后伪造的中间状态。`stream-timeline.json` 同时记录 UTC 时间和单调时钟，并断言以下严格顺序：

```text
first_chunk_sent < first_chunk_visible < fixture_gate_released
  < final_chunk_sent < browser_request_finished
```

三次手动发送必须恰好对应三次 fixture `/v1/chat/completions` 请求。脚本检查模型映射、消息、流式标志、上游状态及服务端鉴权是否匹配，并确认没有额外自动探测。

## 完整证据

| 文件 | 用途 |
| --- | --- |
| `smoke.log` | 完整逐项断言、各场景页面内容及执行结论 |
| `gateway.log` | 本次真实网关进程的完整脱敏日志 |
| `browser-events.json` | 浏览器请求、响应和完成事件，以及普通 JSON、SSE 原始响应正文 |
| `upstream-requests.json` | fixture 实收请求、模型、内容、模式、状态和鉴权匹配布尔值，不保存密钥或鉴权头 |
| `scenario-results.json` | 三种场景及流式中间态的 DOM 回复、状态、耗时和可见错误 |
| `stream-timeline.json` | 首段、门闩、末段、请求完成时间及时间差 |
| `routing-snapshot.json` | 探测前后已有路由 API 内容及路由文件 SHA-256，二者必须保持不变 |
| `validation.json`、`exit-code.txt` | 完整提交 SHA、工作区状态、全部检查结果、退出码 |
| `sha256sums.txt` | 本次日志、JSON 和截图的 SHA-256 清单 |

CI 的 `provider-live-probe-browser-smoke` artifact 会归档上述完整日志、JSON 证据、SHA-256 清单和四张截图；关联提交的成功 CI 可用来核对该次提交 SHA 与脚本实测结果。CI 步骤会在上传前逐项确认要求的日志、证据和截图均非空。

脚本检查费用、手动触发、不改路由及密钥保管提示，检查页面加载、读取模型和选择选项均不调用上游，并检查没有路由写请求。fixture 故意在 503 错误中回显合成密钥，以验证网关在响应进入浏览器前已脱敏。页面文本、DOM、浏览器请求和响应、原始网关日志及输出产物均检查该合成密钥；日志仅记录鉴权是否匹配，不记录鉴权值。

分享证据前仍须人工查看四张截图，确认中文、回复、耗时及错误可读，且没有真实凭据、完整鉴权头、个人信息或敏感模型内容。字节扫描不能替代截图目视检查。既有测试与工作流应原样保留，另外执行本脚本并单独报告结果；本地 fixture 验收不得表述为商业服务商成功试发。
