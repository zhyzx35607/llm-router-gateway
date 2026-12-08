#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "$workspace_root/.speech-generation-smoke.XXXXXX")"
gateway_pid=
provider_pid=

cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    [[ -z "$process_id" ]] || kill "$process_id" 2>/dev/null || true
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    [[ -z "$process_id" ]] || wait "$process_id" 2>/dev/null || true
  done
  rm -rf "$tmp_dir"
}
trap cleanup EXIT INT TERM

cd "$workspace_root"
read -r gateway_port provider_port < <(python3 - <<'PY'
import socket

ports = []
sockets = []
for _ in range(2):
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    sockets.append(sock)
    ports.append(sock.getsockname()[1])
print(*ports)
for sock in sockets:
    sock.close()
PY
)
gateway_url="http://127.0.0.1:$gateway_port"

cat >"$tmp_dir/provider.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import sys

class Provider(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/audio/speech":
            self.send_error(404)
            return
        if self.headers.get("Authorization") != "Bearer fixture-only-key":
            self.send_error(401)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        if set(request) != {"model", "input", "voice", "response_format"} or request["response_format"] != "mp3":
            self.send_error(400)
            return

        # This payload proves request forwarding and parameter selection only.
        # It is deliberately not audio and must never count as speech acceptance.
        body = json.dumps(request, ensure_ascii=False, sort_keys=True).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass

HTTPServer(("127.0.0.1", int(sys.argv[1])), Provider).serve_forever()
PY

cat >"$tmp_dir/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: speech-fixture
    base_url: "http://127.0.0.1:$provider_port/v1"
    api_key: "fixture-only-key"
    models:
      - alias: speech-smoke
        model: fixture-tts-model
        capabilities:
          text: true
          speech: true
      - alias: chat-only
        model: fixture-chat-model
        capabilities:
          text: true
YAML

go build -o "$tmp_dir/llm-router" ./cmd/llm-router
python3 "$tmp_dir/provider.py" "$provider_port" >"$tmp_dir/provider.log" 2>&1 &
provider_pid=$!
provider_ready=0
for _ in $(seq 1 100); do
  if python3 - "$provider_port" <<'PY'
import socket
import sys

with socket.socket() as connection:
    connection.settimeout(0.2)
    try:
        connection.connect(("127.0.0.1", int(sys.argv[1])))
    except OSError:
        raise SystemExit(1)
PY
  then
    provider_ready=1
    break
  fi
  if ! kill -0 "$provider_pid" 2>/dev/null; then
    cat "$tmp_dir/provider.log" >&2
    echo "语音冒烟测试中的上游 fixture 未能启动" >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$provider_ready" != 1 ]]; then
  cat "$tmp_dir/provider.log" >&2
  echo "语音冒烟测试中的上游 fixture 未能启动" >&2
  exit 1
fi
"$tmp_dir/llm-router" --config "$tmp_dir/config.yaml" >"$tmp_dir/gateway.log" 2>&1 &
gateway_pid=$!

ready=0
for _ in $(seq 1 100); do
  if curl --silent --fail "$gateway_url/dashboard/api/model-presets/models" >"$tmp_dir/models.json"; then
    ready=1
    break
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$tmp_dir/gateway.log" >&2
    exit 1
  fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then
  cat "$tmp_dir/gateway.log" >&2
  echo "语音冒烟测试中的网关未能启动" >&2
  exit 1
fi

curl --silent --show-error --fail "$gateway_url/" >"$tmp_dir/dashboard.html"
curl --silent --show-error --fail "$gateway_url/dashboard.js" >"$tmp_dir/dashboard.js"
python3 - "$tmp_dir/models.json" "$tmp_dir/dashboard.html" "$tmp_dir/dashboard.js" <<'PY'
import json
import pathlib
import sys

models = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))["models"]
speech, chat = models
assert speech["id"] == "speech-smoke" and speech["provider"] == "speech-fixture", speech
assert speech["upstream_model"] == "fixture-tts-model" and speech["capabilities"]["speech"], speech
assert chat["id"] == "chat-only" and not chat["capabilities"]["speech"], chat
html = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8")
script = pathlib.Path(sys.argv[3]).read_text(encoding="utf-8")
for field in ("audio-speech-model", "audio-speech-voice", "audio-speech-input", "audio-speech-player", "audio-speech-download"):
    assert f'id="{field}"' in html, f"语音生成界面缺少 {field}"
assert "当前已配置模型均不支持语音合成" in script, "界面没有提示不支持语音合成的模型"
assert "function audioSpeechCurlCommand()" in script, "界面没有生成对应的 curl 命令"
PY

# Invoke the curl builder shipped by the live dashboard JavaScript, then run
# that exact command against the started gateway.
node - "$tmp_dir/dashboard.js" "$tmp_dir/curl-request.sh" "$gateway_url" <<'JS'
const fs = require('node:fs');
const vm = require('node:vm');

const [dashboardPath, outputPath, gatewayURL] = process.argv.slice(2);
const dashboard = fs.readFileSync(dashboardPath, 'utf8');
const start = dashboard.indexOf('function audioSpeechCurlCommand()');
const end = dashboard.indexOf('\nfunction renderAudioSpeechCurl()', start);
if (start === -1 || end === -1) throw new Error('Could not find the dashboard speech curl builder');

const model = { id: 'speech-smoke', provider: 'speech-fixture' };
const input = '清晨的风吹过窗边，今天从一件小事开始。O’Brien说：“你好。”她又补充：\'现在出发吧。\'';
const voice = 'coral';
const command = vm.runInNewContext(
  `${dashboard.slice(start, end)}\naudioSpeechCurlCommand()`,
  {
    selectedSpeechModel: () => model,
    audioSpeechInput: { value: input },
    audioSpeechVoice: { value: voice },
    window: { location: { origin: gatewayURL } },
  },
);
if (!command.includes(`${gatewayURL}/v1/audio/speech`) || !command.includes('X-Router-Provider: speech-fixture')) {
  throw new Error(`Generated curl does not match the selected local gateway/provider: ${command}`);
}
if (command.includes('fixture-only-key') || command.includes('Authorization:')) {
  throw new Error('Generated curl exposed an upstream credential');
}
fs.writeFileSync(outputPath, `${command}\n`);
fs.writeFileSync(outputPath + '.expected.json', JSON.stringify({ model: 'fixture-tts-model', input, voice, response_format: 'mp3' }));
JS

(cd "$tmp_dir" && bash ./curl-request.sh)
python3 - "$tmp_dir/speech.mp3" "$tmp_dir/curl-request.sh.expected.json" <<'PY'
import json
import pathlib
import sys

actual = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
expected = json.loads(pathlib.Path(sys.argv[2]).read_text(encoding="utf-8"))
assert actual == expected, {"expected": expected, "actual": actual}
PY

python3 - "$gateway_url" <<'PY'
import json
import sys
import urllib.error
import urllib.request

request = urllib.request.Request(
    sys.argv[1] + "/v1/audio/speech",
    data=json.dumps({"model": "chat-only", "input": "不应转发", "voice": "coral"}).encode(),
    headers={"Content-Type": "application/json", "X-Router-Provider": "speech-fixture"},
    method="POST",
)
try:
    urllib.request.urlopen(request)
except urllib.error.HTTPError as error:
    assert error.code == 400, error.code
    assert "does not support speech generation" in error.read().decode(), "未明确拒绝不支持语音合成的模型"
else:
    raise AssertionError("不支持语音合成的模型没有被拒绝")
PY

echo "通过：真实网关转发了页面生成的 curl 参数并拒绝不支持语音的模型。上游为本地 fixture，响应不是音频，未完成真实语音生成验收。"
