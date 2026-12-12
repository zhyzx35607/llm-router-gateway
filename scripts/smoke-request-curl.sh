#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
exec python3 -E - <<'PY'
import json
import os
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

import requests

alias = "request-curl-smoke"
stream_alias = f"{alias}-stream"
upstream = "fixture-upstream-model"
client_key = "request-curl-smoke-client"
provider_key = "request-curl-smoke-provider"
usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
completion = {
    "id": "request-curl-smoke-response",
    "object": "chat.completion",
    "choices": [{"index": 0, "finish_reason": "stop",
                 "message": {"role": "assistant", "content": "request-curl-smoke-ok"}}],
    "usage": usage,
}
parts = ["你好，", "流式响应！"]
chunks = [{"choices": [{"delta": {"content": part}}]} for part in parts]
chunks.append({"choices": [], "usage": usage})
events = [f"data: {json.dumps(chunk, ensure_ascii=False)}\n\n" for chunk in chunks]
events.append("data: [DONE]\n\n")
forwarded = []


class EchoProvider(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/chat/completions":
            return self.send_error(404)
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        expected_auth = [f"Bearer {provider_key}"] if body["stream"] else []
        if self.headers.get_all("Authorization", []) != expected_auth or client_key in str(self.headers):
            return self.send_error(401)
        forwarded.append(body)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream" if body["stream"] else "application/json")
        self.end_headers()
        for item in events if body["stream"] else [json.dumps(completion)]:
            self.wfile.write(item.encode())

    def log_message(self, *_args):
        pass


def check_examples(stream):
    request = {
        "model": stream_alias if stream else alias,
        "messages": [
            {"role": "system", "content": "Return the exact local smoke response."},
            {"role": "user", "content": "curl smoke's \"quoted\" message.\n中文：\\路径、${value}、`示例` & <tag>"},
        ],
        "temperature": 0 if stream else 0.25,
        "max_tokens": 23,
        "stream": stream,
    }
    response = session.post(f"{gateway_url}/dashboard/api/request-curl", json=request, timeout=5,
                            headers={"Authorization": f"Bearer {client_key}"} if stream else {})
    response.raise_for_status()
    examples = response.json()
    runners = {"curl": "bash", "javascript": "node", "python": sys.executable}
    assert examples.keys() == runners.keys(), examples.keys()
    assert not forwarded, "Generating examples should not call the provider"
    compile(examples["python"], "generated_example.py", "exec")
    expected = dict(request, model=upstream)
    if stream:
        expected["stream_options"] = {"include_usage": True}

    for language, runner in runners.items():
        case = f"{language} stream={stream}"
        code = examples[language]
        assert code and f"{gateway_url}/v1/chat/completions" in code, case
        assert "GATEWAY_API_KEY" in code and "Authorization" in code and "curl smoke" in code, case
        assert all(marker not in code for marker in (upstream, client_key, provider_key)), case
        result = subprocess.run([runner], input=code, env=client_env, cwd=root, text=True,
                                capture_output=True, timeout=15)
        assert result.returncode == 0, (case, result.stderr)
        assert forwarded == [expected], (case, expected, forwarded)
        forwarded.clear()
        output = result.stdout
        assert client_key not in output and provider_key not in output, case
        if stream:
            wanted = "".join(events) if language == "curl" else "".join(parts) + "\n"
            assert output == wanted, (case, output)
        elif language == "curl":
            assert json.loads(output) == completion, (case, output)
        else:
            assert completion["id"] in output and "choices" in output, (case, output)


signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
with tempfile.TemporaryDirectory() as tmp, HTTPServer(("127.0.0.1", 0), EchoProvider) as provider:
    root = Path(tmp).resolve()
    binary = root / "llm-router"
    subprocess.run(["go", "build", "-o", binary, "./cmd/llm-router"], check=True)
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{sock.getsockname()[1]}"
    gateway_url = f"http://{address}"
    config = root / "config.yaml"
    config.write_text(json.dumps({
        "server": {"address": address},
        "providers": [
            {"name": name, "base_url": f"http://127.0.0.1:{provider.server_port}/v1",
             "api_key": key, "models": [{"alias": name, "model": upstream}]}
            for name, key in [(alias, ""), (stream_alias, provider_key)]
        ],
    }))
    env = {"PATH": os.environ["PATH"], "HOME": tmp, "LANG": "C.UTF-8"}
    client_env = dict(env, GATEWAY_API_KEY=client_key)
    threading.Thread(target=provider.serve_forever, daemon=True).start()
    with requests.Session() as session, subprocess.Popen([binary, "--config", config], env=env, cwd=root) as gateway:
        session.trust_env = False
        try:
            for attempt in range(100):
                if gateway.poll() is not None:
                    sys.exit("Request-curl smoke gateway exited during startup")
                try:
                    session.get(gateway_url, timeout=1).raise_for_status()
                    break
                except requests.ConnectionError:
                    time.sleep(0.05)
            else:
                sys.exit(f"Request-curl smoke gateway did not start at {gateway_url}")
            check_examples(False)
            check_examples(True)
        finally:
            gateway.terminate()
            provider.shutdown()

print("Request-curl offline protocol smoke passed: cURL, Node.js and Python, JSON and SSE.")
PY
