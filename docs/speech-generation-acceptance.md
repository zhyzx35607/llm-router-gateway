# 语音生成真实上游验收

本流程用于验证语音生成功能确实调用已配置的上游。验收必须使用上游实际返回的音频，静态音频、浏览器合成语音和模拟响应均不能作为结果。

## 配置并启动

需要有效且已开通语音合成的 OpenAI 兼容上游凭据。不要把密钥写入配置文件或提交记录。仓库的 `examples/openai.yaml` 配置了聊天模型，没有配置语音模型。将以下模型项添加到对应服务商的 `models` 列表，并按该上游支持的模型 ID 修改 `model` 值：

```yaml
      - alias: speech-demo
        model: tts-1
        capabilities:
          text: true
          speech: true
```

`speech: true` 只会把模型标记为可在界面中选择。还需确认该服务商实现 `/v1/audio/speech`，且 `model` 是该服务商支持的语音模型。

在启动网关的终端设置自己的密钥并启动：

```sh
export OPENAI_API_KEY='你的真实 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开 `http://127.0.0.1:8080/` 的语音生成区域，确认 `speech-demo` 出现在模型选项中。选择上游支持的音色，例如 `alloy`，输入下面的原创中文文本：

> 清晨的风吹过窗边，街道慢慢热闹起来。今天也从一件小事开始，带着好奇，走向新的发现。

点击生成后，等待真实请求完成。使用页面播放器从头播放生成结果，并确认音频读出了输入内容；点击下载，确认下载文件可正常打开。

## 验证页面生成的 curl

保持模型、音色和试听文本不变，复制页面显示的 curl 示例并在终端执行，将响应保存为 MP3 文件。除保存路径外，不要改动请求参数。检查文件并用本机播放器打开：

```sh
file speech.mp3
mpv speech.mp3
```

也可用系统已安装的其他 MP3 播放器代替 `mpv`。确认命令实际请求本地网关的 `/v1/audio/speech`，响应为 MP3，并能听到与页面试听一致的中文文本。

## 当前状态与验收记录

于 2026-12-08 使用当前环境中的 `GOAL_PROXY_BASE_URL` 和凭据检查真实上游。`/models` 返回 HTTP 200，目录有 10 个 `gpt-*` 模型，没有名称包含 `tts`、`audio` 或 `speech` 的模型。经网关把 `speech-demo` 映射到 `tts-1` 后，真实 `POST /v1/audio/speech` 返回 HTTP 404、`text/plain`，响应为 `404 page not found`。直接向同一代理请求 `tts-1`、`tts-1-hd`、`gpt-4o-mini-tts` 也都返回 HTTP 404。网关会将配置的 `/v1` 基础路径拼成 `/v1/audio/speech`，本次实际请求使用了该路径。现有结果指向此代理未提供可用的语音路由或模型映射；通用 404 响应无法进一步区分这两种情况。另使用环境中配置的 `OPENAI_BASE_URL` 和凭据直接请求 `/v1/audio/speech`，`tts-1` 与 `gpt-4o-mini-tts` 均返回 HTTP 403、`text/html`，也未取得音频。

同日从 dashboard 当前的 curl 生成器构造了 `speech-demo`、`alloy` 和对应文本的命令。命令请求本地网关 `/v1/audio/speech`，没有 `Authorization` 头或上游密钥；执行返回 HTTP 404（curl 退出码 22），没有创建 MP3。没有取得真实音频，因此尚未在浏览器试听或下载，页面生成的 curl 也未能取得可播放的真实音频，真实上游验收仍为**未完成**。`scripts/smoke-speech-generation.sh` 使用本地 fixture 验证网关转发和页面生成的 curl 参数；fixture 响应不是音频，不能代替真实语音验收。完成验收后填写已验证的上游、模型别名、执行日期和结果，不要记录密钥或密钥派生值。

## CI 与提交前检查

仓库 `.github/workflows/ci.yml` 在 Go 1.22 上执行以下检查；当前环境为 Go 1.22.2、Node.js 22.23.1：

```sh
unformatted="$(git ls-files -z -- '*.go' ':!:vendor/**' ':!:.tmp-verification/**' | xargs -0 -r gofmt -l)"
if [ -n "$unformatted" ]; then printf '%s\n' "$unformatted"; exit 1; fi
go vet ./...
go test ./...
node --check internal/gateway/web/dashboard.js
node --check internal/gateway/web/model-compare.js
go build ./...
bash scripts/smoke-model-compare.sh
bash scripts/smoke-request-preview.sh
bash scripts/smoke_usage_costs.sh
bash scripts/smoke-speech-generation.sh
```

CI 会在 push 和 pull request 时运行。推送前还需运行任务要求的脱敏检查，并确保工作区干净。当前分支跟踪 `origin/main`，仓库的 origin 使用 `github-goal` SSH 主机别名；更新和推送命令为：

```sh
git pull --rebase origin main
git push origin HEAD
```
