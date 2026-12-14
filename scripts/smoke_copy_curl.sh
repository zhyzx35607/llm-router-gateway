#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
if [[ -n "${TMPDIR:-}" ]]; then
  mkdir -p "$TMPDIR"
fi
exec python3 -B - <<'PY'
import io
import json
import os
import re
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request
from http.server import HTTPServer
from pathlib import Path

from playwright.sync_api import expect, sync_playwright
from scripts.demo_provider import make_handler

client_key = "template-curl-local-client"
provider_key = "template-curl-local-provider"
upstream_model = "template-curl-demo-model"
forwarded = []


class CapturingProvider(make_handler("template-curl-local", 0, True)):
    def do_POST(self):
        if self.headers.get_all("Authorization") != [f"Bearer {provider_key}"]:
            return self.send_error(401)
        body = self.rfile.read(int(self.headers["Content-Length"]))
        forwarded.append(json.loads(body))
        self.rfile = io.BytesIO(body)
        super().do_POST()


def copy_curl(page, request):
    page.locator("#request-template-json").fill(json.dumps(request, ensure_ascii=False))
    with page.expect_response(lambda response: response.url == gateway_url + "/dashboard/api/request-curl"
                              and response.request.method == "POST") as generated:
        page.locator("#request-template-view-curl").click()
    assert generated.value.ok, f"Generating cURL failed: HTTP {generated.value.status}"
    page.locator("#request-template-copy-curl").click()
    expect(page.locator("#request-template-curl-status")).to_have_text("已复制 cURL 命令。")
    command = page.evaluate("() => navigator.clipboard.readText()")
    assert command and command == page.locator("#request-template-curl-text").input_value(), "Clipboard mismatch"
    assert re.findall(r"https?://[^\s'\"\\]+", command) == [gateway_url + "/v1/chat/completions"], "Unexpected cURL URL"
    assert "${GATEWAY_API_KEY:?" in command and "${GATEWAY_API_KEY}" in command, "Missing client key placeholder"
    assert client_key not in command and provider_key not in command, "Embedded credential in cURL"
    assert ("curl -N " in command) == request["stream"], "Unexpected cURL buffering mode"
    return command


def check_request(page, stream):
    mode = "SSE" if stream else "JSON"
    prompt = f'{mode} 中文第一行\n第二行：\'单引号\' 和 "双引号"；反斜杠 \\、变量 ${{value}}、反引号 `、& 与 <tag>'
    request = {
        "model": "template-stream" if stream else "template-json",
        "messages": [{"role": "user", "content": prompt}],
        "temperature": 0 if stream else 0.25,
        "max_tokens": 32 if stream else 48,
        "stream": stream,
    }
    command = copy_curl(page, request)
    assert not forwarded, "Generating and copying must not send a request to the provider"
    try:
        result = subprocess.run(["bash"], input=command, text=True, cwd=root, capture_output=True,
                                env=dict(local_env, GATEWAY_API_KEY=client_key), timeout=20)
    except subprocess.TimeoutExpired as error:
        stdout = error.stdout.decode(errors="replace") if isinstance(error.stdout, bytes) else error.stdout or ""
        stderr = error.stderr.decode(errors="replace") if isinstance(error.stderr, bytes) else error.stderr or ""
        raise AssertionError(
            f"{mode} copied cURL timed out after {error.timeout}s.\n"
            f"命令：\n{command}\n标准输出：\n{stdout}\n标准错误：\n{stderr}"
        ) from error
    if result.returncode != 0:
        raise AssertionError(
            f"{mode} copied cURL failed with exit {result.returncode}.\n"
            f"命令：\n{command}\n标准输出：\n{result.stdout}\n标准错误：\n{result.stderr}"
        )
    assert all(key not in result.stdout + result.stderr for key in (client_key, provider_key)), "Credential in output"
    expected = dict(request, model=upstream_model)
    if stream:
        expected["stream_options"] = {"include_usage": True}
    assert forwarded == [expected], (
        f"{mode} request count, model, prompt or parameters changed.\n"
        f"Expected upstream request: {json.dumps(expected, ensure_ascii=False)}\n"
        f"Actual upstream requests: {json.dumps(forwarded, ensure_ascii=False)}\n"
        f"Copied command:\n{command}\nResponse:\n{result.stdout}\n"
        f"cURL stderr:\n{result.stderr}"
    )
    forwarded.clear()

    if stream:
        events = [line[6:] for line in result.stdout.splitlines() if line.startswith("data: ")]
        assert events and events[-1] == "[DONE]", (
            f"Missing final SSE [DONE] event.\nCopied command:\n{command}\n"
            f"Response:\n{result.stdout}\ncURL stderr:\n{result.stderr}"
        )
        answer = "".join(choice["delta"].get("content", "")
                         for event in events[:-1] for choice in json.loads(event)["choices"])
    else:
        answer = json.loads(result.stdout)["choices"][0]["message"]["content"]
    assert answer == f"template-curl-local echo:\n{prompt}", (
        f"{mode} response did not echo the exact prompt.\nCopied command:\n{command}\n"
        f"Response:\n{result.stdout}\ncURL stderr:\n{result.stderr}"
    )
    request_mode = "流式请求" if stream else "普通请求"
    print(f"{request_mode} cURL 命令：\n{command}")
    print(f"{request_mode}请求：\n{json.dumps(request, ensure_ascii=False)}")
    print(f"{request_mode}响应：\n{result.stdout.rstrip()}")
    print(f"{request_mode}通过：剪贴板 → 本地网关 → 兼容上游；请求参数和响应一致。")


signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
with tempfile.TemporaryDirectory(prefix="template-curl-smoke.") as tmp, HTTPServer(("127.0.0.1", 0), CapturingProvider) as provider:
    root = Path(tmp).resolve()
    binary = root / "llm-router"
    os.environ["TMPDIR"] = tmp
    subprocess.run(["go", "build", "-o", binary, "./cmd/llm-router"], env=os.environ.copy(), check=True)
    local_env = {"PATH": os.environ["PATH"], "HOME": tmp, "TMPDIR": tmp, "LANG": "C.UTF-8"}
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{listener.getsockname()[1]}"
    gateway_url = f"http://{address}"
    config = root / "gateway.yaml"
    config.write_text(json.dumps({
        "server": {"address": address},
        "providers": [{
            "name": "template-curl-local",
            "base_url": f"http://127.0.0.1:{provider.server_port}/v1",
            "api_key": "${TEMPLATE_CURL_PROVIDER_KEY}",
            "models": [{"alias": alias, "model": upstream_model} for alias in ("template-json", "template-stream")],
        }],
    }), encoding="utf-8")
    threading.Thread(target=provider.serve_forever, daemon=True).start()
    with subprocess.Popen([binary, "--config", config], cwd=root, env=dict(local_env, TEMPLATE_CURL_PROVIDER_KEY=provider_key),
                          stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT) as gateway:
        try:
            http = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            for _ in range(100):
                if gateway.poll() is not None:
                    sys.exit("Template cURL gateway exited during startup")
                try:
                    with http.open(gateway_url + "/v1/models", timeout=1):
                        break
                except (urllib.error.URLError, TimeoutError):
                    time.sleep(0.05)
            else:
                sys.exit("Template cURL gateway did not become ready")
            with sync_playwright() as playwright, playwright.chromium.launch(env=local_env) as browser:
                context = browser.new_context()
                context.grant_permissions(["clipboard-read", "clipboard-write"], origin=gateway_url)
                page = context.new_page()
                page.set_default_timeout(10000)
                browser_errors = []
                page.on("console", lambda message: browser_errors.append(f"console.error: {message.text}")
                        if message.type == "error" else None)
                page.on("pageerror", lambda error: browser_errors.append(f"pageerror: {error}"))
                page.on("response", lambda response: browser_errors.append(
                    f"HTTP {response.status}: {response.url}") if response.status >= 500 else None)
                page.goto(gateway_url + "/#request-templates", wait_until="domcontentloaded")
                check_request(page, False)
                check_request(page, True)
                assert not browser_errors, "Browser errors or HTTP 5xx: " + "; ".join(browser_errors)
        finally:
            gateway.terminate()
            provider.shutdown()
PY
