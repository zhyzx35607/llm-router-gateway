# 上传图片并向视觉模型提问

调试台把本地图片编码为 OpenAI 兼容的 `image_url` 内容，通过网关现有聊天接口转发到配置的真实上游，并逐段显示回答。现有仪表盘和流式调试台均提供图片入口。

## 配置并启动

在已有供应商配置中为实际支持图片的模型声明 `capabilities.vision: true`。示例配置 `examples/openai.yaml` 已包含以下模型。

```yaml
providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: "${OPENAI_API_KEY}"
    models:
      - alias: cloud
        model: gpt-4o-mini
        capabilities:
          text: true
          vision: true
```

设置当前账号可用的上游密钥后启动网关。

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开 [视觉调试台](http://127.0.0.1:8080/vision-playground/)，选择支持图片的已配置模型，上传 PNG、JPEG、WebP 或 GIF 图片，输入问题并发送。单张图片最大为 5 MiB。缩略图可用于确认内容，移除按钮可清除附件。未配置视觉能力的模型会显示能力提示。

在同一对话中直接输入下一条问题，模型会再次收到此前的图片和对话历史。要开始无图会话，移除附件并点击“新建对话”，再发送文字。新对话会清空图片和历史。

## 原创图片问答

仓库提供一张原创几何图，按像素绘制成 PNG，包含三个红色圆形、两个蓝色正方形和一个黄色三角形。图片没有标注答案，适合核对颜色和数量。

![原创颜色数量验收图](../gateway/vision_playground/examples/color-count.png)

首次可问“请描述每种形状的颜色和数量”，随后追问“这些形状一共有多少个”。核对首次回答是否识别出三组形状，以及追问是否给出总数六。

## 复制请求与图片编码

在页面中点击“复制 curl”，将命令粘贴到终端执行。命令包含实际模型别名、图片内容和对话历史，使用 `curl -N` 接收流式回答。也可导出请求 JSON，使用 `--data-binary @文件名.json` 执行。上游密钥由网关配置提供，复制命令和导出 JSON 中均不包含页面输入的凭据。

图片内容放在用户消息的 `content` 数组中，文字使用 `type: text`，图片使用 `type: image_url`。`image_url.url` 的值为 `data:图片MIME类型;base64,图片字节的Base64编码`，例如 `data:image/png;base64,...`。MIME 类型应与实际文件格式一致。

以下命令使用 Python 3 编码仓库内的原创图片，生成请求文件，再用 curl 发送到本地网关。

```sh
python3 - <<'PY'
import base64
import json
from pathlib import Path

image = Path('gateway/vision_playground/examples/color-count.png').read_bytes()
request = {
    'model': 'cloud',
    'stream': True,
    'messages': [{
        'role': 'user',
        'content': [
            {'type': 'text', 'text': '请描述图片中每种形状的颜色和数量。'},
            {'type': 'image_url', 'image_url': {
                'url': 'data:image/png;base64,' + base64.b64encode(image).decode('ascii')
            }},
        ],
    }],
}
Path('vision-request.json').write_text(json.dumps(request, ensure_ascii=False), encoding='utf-8')
PY
curl -N --fail-with-body http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  --data-binary @vision-request.json
```

请求文件包含完整图片字节，分享前应确认图片适合公开。

## 真实模型验收

启动网关后执行以下脚本。`MODEL` 为网关模型别名，`BASE_URL` 默认为本地网关地址。

```sh
MODEL=cloud bash scripts/smoke-vision-playground/run.sh
```

脚本实际执行 curl 上传原创图片，核对模型回答中的颜色和数量，再携带图片历史追问总数。可用 `BASE_URL` 指向另一个网关地址。网关需要客户端鉴权时可通过 `API_KEY` 在运行时传入，脚本不生成含密钥的示例文件。

浏览器验收还需完成以下操作。

1. 上传原创图片，确认缩略图、流式回答和同图追问正常。
2. 将页面生成的 curl 复制到终端执行，核对真实响应。
3. 移除图片并新建对话，在浏览器网络面板确认后续请求只含新文字。
4. 选择未配置图片能力的模型，确认页面明确提示图片能力限制。

这些请求会调用上游并按供应商规则计费。没有可用视觉模型时，脚本返回非零状态，真实视觉验收记为未完成。

最近一轮真实界面验收记录见[视觉调试台实测记录](vision-playground-live-acceptance.md)。
