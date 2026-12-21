# 双模型试用本地浏览器验收证据

本目录保存一次真实 Chromium 浏览器验收的脱敏截图和校验摘要。验收连接两个返回不同固定内容的本地 OpenAI 兼容上游，提交同一个问题，并分别核对实际模型、回答归属、耗时及单侧错误状态；不需要真实 API 密钥或外部服务。

## 手动演示

在仓库根目录打开三个终端，先启动两个本地兼容上游：

```sh
python3 scripts/demo_provider.py --name 预算演示 --port 9011 --latency-ms 100 --echo-prompt
```

```sh
python3 scripts/demo_provider.py --name 快速演示 --port 9012 --latency-ms 30 --echo-prompt
```

然后启动网关：

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

浏览器打开 `http://127.0.0.1:8080/#playground`，在“模型对照”区域选择 `budget` 和 `rapid`，输入同一个问题，点击“多模型对照”，核对确认框后点击“确认并对照”。页面会并排显示两个本地上游的回答、实际模型和耗时；完成后在三个终端按 `Ctrl+C` 停止进程。

## 自动浏览器验收

下面的命令会自行构建本地网关、启动两个临时的 OpenAI 兼容上游，并使用真实 Chromium 从 `/#playground` 提交共同问题：

```sh
python3 scripts/smoke_two_model_playground.py
```

脚本通过真实 `POST /v1/chat/completions` 验证三种场景：

- `success`：两个上游返回不同回答，结果卡片显示实际模型和独立耗时；
- `rate_limit`：A 侧成功，B 侧保留单侧 HTTP 429 错误；
- `timeout`：A 侧成功，B 侧在真实网关 deadline 后显示 HTTP 504 错误。

每个场景都核对浏览器选择的 `model_id`、浏览器发送的请求模型、网关到达的上游、上游实际收到的模型映射、回答归属、状态码、耗时以及认证是否匹配。命令成功时会输出 `passed` 和临时产物目录；本目录中的 `validation.json` 是该次验收的脱敏摘要，六张 PNG 是真实浏览器等待态和结果态截图。

## 产物

- `success-waiting.png`、`success-result.png`：双成功场景；
- `rate-limit-waiting.png`、`rate-limit-result.png`：A 成功、B 返回 HTTP 429；
- `timeout-waiting.png`、`timeout-result.png`：A 成功、B 返回 HTTP 504；
- `validation.json`：86 项检查全部通过的摘要，以及浏览器请求、上游请求、模型映射、回答归属和耗时。

截图和 JSON 已移除临时端口、绝对路径、授权值、随机密钥和其他运行时敏感信息；只保留用于复核路由与状态的模型名称、相对接口路径和布尔认证结果。
