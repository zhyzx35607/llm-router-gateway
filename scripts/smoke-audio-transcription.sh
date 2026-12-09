#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"
whisper_server="${WHISPER_SERVER:-${WHISPER_CPP_DIR:+$WHISPER_CPP_DIR/build/bin/whisper-server}}"
whisper_model="${WHISPER_MODEL:-}"
if [[ -z "$whisper_server" || -z "$whisper_model" ]]; then
  echo "请设置 WHISPER_SERVER 和 WHISPER_MODEL，分别指向 whisper.cpp 的 whisper-server 与 GGML 模型文件。" >&2
  exit 2
fi
if [[ ! -x "$whisper_server" ]]; then
  echo "找不到可执行的 whisper.cpp 服务：$whisper_server" >&2
  exit 2
fi
if [[ ! -f "$whisper_model" ]]; then
  echo "找不到 whisper.cpp 模型文件：$whisper_model" >&2
  exit 2
fi

scratch="$workspace_root/.audio-transcription-smoke.$$"
mkdir -p "$scratch"
whisper_pid=
gateway_pid=
cleanup() {
  for pid in "$gateway_pid" "$whisper_pid"; do
    [[ -z "$pid" ]] || kill "$pid" 2>/dev/null || true
  done
  for pid in "$gateway_pid" "$whisper_pid"; do
    [[ -z "$pid" ]] || wait "$pid" 2>/dev/null || true
  done
  rm -rf "$scratch"
}
trap cleanup EXIT

read -r gateway_port whisper_port < <(python3 - <<'PY'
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

cat >"$scratch/config.yaml" <<YAML
server:
  address: "127.0.0.1:$gateway_port"
providers:
  - name: whisper-cpp
    base_url: "http://127.0.0.1:$whisper_port/v1"
    api_key: "local-whisper"
    models:
      - alias: smoke-whisper
        model: whisper-local
YAML

"$whisper_server" -m "$whisper_model" --host 127.0.0.1 --port "$whisper_port" \
  --request-path /v1 --inference-path /audio/transcriptions >"$scratch/whisper.log" 2>&1 &
whisper_pid=$!
go build -o "$scratch/llm-router" ./cmd/llm-router
"$scratch/llm-router" --config "$scratch/config.yaml" >"$scratch/gateway.log" 2>&1 &
gateway_pid=$!

base_url="http://127.0.0.1:$gateway_port"
ready=0
for _ in $(seq 1 120); do
  whisper_status=$(curl --silent --output /dev/null --max-time 2 --write-out '%{http_code}' \
    -X POST "http://127.0.0.1:$whisper_port/v1/audio/transcriptions" || true)
  if curl --silent --fail "$base_url/v1/models" >/dev/null \
    && [[ "$whisper_status" == 400 ]]; then
    ready=1
    break
  fi
  if ! kill -0 "$whisper_pid" 2>/dev/null; then
    cat "$scratch/whisper.log" >&2
    echo "whisper.cpp 服务提前退出" >&2
    exit 1
  fi
  if ! kill -0 "$gateway_pid" 2>/dev/null; then
    cat "$scratch/gateway.log" >&2
    echo "网关提前退出" >&2
    exit 1
  fi
  sleep 0.5
done
if [[ "$ready" != 1 ]]; then
  cat "$scratch/whisper.log" >&2
  cat "$scratch/gateway.log" >&2
  echo "本地服务未能启动" >&2
  exit 1
fi

response_file="$scratch/transcription.json"
curl --silent --show-error --fail "$base_url/v1/audio/transcriptions" \
  -H 'Accept: application/json' \
  -F 'file=@scripts/audio_transcription_sample.wav;type=audio/wav' \
  -F 'model=smoke-whisper' \
  -F 'language=zh' \
  >"$response_file"

python3 - "$response_file" scripts/audio_transcription_sample.txt <<'PY'
import json
import pathlib
import sys
import unicodedata

response = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
expected = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8").strip()
transcript = response.get("text")
if not isinstance(transcript, str):
    raise SystemExit(f"转写响应缺少 text 字段：{response!r}")
def normalize(value):
    # whisper.cpp's multilingual model may render Mandarin in traditional script.
    value = value.translate(str.maketrans("請記週後點們圖書館門見", "请记周后点们图书馆门见"))
    return "".join(character for character in value if not character.isspace() and not unicodedata.category(character).startswith("P"))
if normalize(expected) not in normalize(transcript):
    raise SystemExit(f"真实转写未包含录音短句。预期：{expected}\n实际：{transcript}")
print("真实 whisper.cpp 转写结果：")
print(json.dumps(response, ensure_ascii=False))
print("通过：网关转写结果包含录音中的指定短句。")
PY
