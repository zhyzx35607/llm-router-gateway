# 网关音频转写快速开始

网关可将录音请求转发给已配置的 OpenAI 兼容转写上游。请求使用 `POST /v1/audio/transcriptions`，multipart 表单仅支持 `file`、`model` 和可选的 `language`；`model` 填网关配置中的别名，网关会映射为上游模型 ID。单个音频文件上限为 25 MiB，成功响应为 `{"text":"..."}`。调试台上传、试听和导出说明见 [README 的音频转写章节](../README.md#音频转写)。

## 配置并启动 whisper.cpp

在 whisper.cpp 仓库中构建服务并下载多语言 `base` 模型：

```sh
git clone https://github.com/ggml-org/whisper.cpp.git
cd whisper.cpp
cmake -B build
cmake --build build --config Release -j 2
bash ./models/download-ggml-model.sh base
./build/bin/whisper-server -m models/ggml-base.bin --host 127.0.0.1 --port 8081 \
  --request-path /v1 --inference-path /audio/transcriptions
```

在另一终端使用仓库示例配置启动网关：

```sh
go run ./cmd/llm-router --config examples/whisper-cpp.yaml
```

示例将 `whisper-local` 映射到 whisper.cpp 的 `whisper-1` 上游模型名。`base_url` 指向 API 根路径 `http://127.0.0.1:8081/v1`，网关会在其后追加 `/audio/transcriptions`。本地示例不要求上游 API 密钥；使用需要认证的远端服务时，可按其他服务商配置方式填写 `api_key`，网关会发送 Bearer 认证。

## 调用转写接口

用自己的录音文件替换 `recording.wav`。`language` 可省略；`zh` 表示中文：

```sh
curl http://127.0.0.1:8080/v1/audio/transcriptions \
  -F 'model=whisper-local' \
  -F 'language=zh' \
  -F 'file=@recording.wav'
```

网关将上游转写文本作为 JSON 的 `text` 返回。当前不会将 OpenAI 音频接口的其他字段透传给上游。

也可打开网关首页，在“语音转写”区域选择已配置的模型、上传录音，并选择语言；默认使用“自动识别”。提交后可以试听原录音、复制转写文本或下载 TXT。

## 运行真实服务冒烟验证

冒烟脚本会启动指定的 whisper.cpp 服务和临时网关，上传仓库自制的中文 WAV 录音，并检查真实服务返回的文本是否包含录音中的指定短句。准备好 `whisper-server` 可执行文件及 GGML 模型后运行：

```sh
WHISPER_SERVER=/path/to/whisper.cpp/build/bin/whisper-server \
WHISPER_MODEL=/path/to/whisper.cpp/models/ggml-base.bin \
scripts/smoke-audio-transcription.sh
```

通过脚本输出可查看本次真实转写结果。识别措辞可能随模型版本略有差异，检查会忽略空格、标点和常见繁简字形差异。
