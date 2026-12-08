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

当前工作环境中检测到 `OPENAI_API_KEY` 和 `OPENAI_BASE_URL` 已设置，但没有读取或记录其值。仓库示例配置没有 TTS 模型；环境变量存在不代表凭据有效或上游有语音合成权限。于 2026-12-08 通过临时配置把 `speech-demo`（上游模型 `tts-1`）标记为支持语音合成，并经本地网关发起真实请求；上游返回 HTTP 404、`text/plain`，未返回音频。另一次直接上游请求返回 HTTP 403、HTML，也未返回音频。这些响应不能证明密钥有效或无效，也没有确认存在可用且支持语音合成的上游。

由于没有真实音频，页面试听、下载以及执行页面生成的 curl 并播放其输出都未完成，真实上游验收仍为**未完成**。`scripts/smoke-speech-generation.sh` 使用本地 fixture 验证网关转发和页面生成的 curl 参数；fixture 响应不是音频，不能代替真实语音验收。完成验收后填写上游名称、模型别名、执行日期和结果，不要记录密钥或密钥派生值。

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
