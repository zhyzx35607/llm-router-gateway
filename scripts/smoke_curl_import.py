#!/usr/bin/env python3
"""验证主仪表盘的 cURL 导入、编辑、复制回导及实际请求。"""

import json
import os
from pathlib import Path
import re
import shlex
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import URLError
from urllib.parse import urlsplit
from urllib.request import urlopen


IMPORT_MODEL = "curl-import-source"
IMPORT_UPSTREAM_MODEL = "curl-import-source-upstream"
SEND_MODEL = "curl-import-selected"
SEND_UPSTREAM_MODEL = "curl-import-selected-upstream"
IMPORTED_PROMPT = "Imported prompt must not be sent."
EDITED_PROMPT = "Edited prompt must reach the selected upstream model."
FIRST_CHUNK = "curl import "
ANSWER = FIRST_CHUNK + "smoke passed"
NONSTREAM_ANSWER = "curl import non-stream smoke passed"
IMPORTED_MESSAGES = [
    {"role": "system", "content": "Imported system message."},
    {"role": "user", "content": "Imported user's first question."},
    {"role": "assistant", "content": "Imported assistant answer."},
    {"role": "user", "content": IMPORTED_PROMPT},
]
STREAM_MESSAGES = [
    *IMPORTED_MESSAGES[:-1],
    {"role": "user", "content": EDITED_PROMPT},
]
EDITED_MESSAGES = [
    {"role": "system", "content": "Edited system message must reach upstream."},
    {"role": "user", "content": "Earlier user's question."},
    {"role": "assistant", "content": "Earlier assistant answer."},
    {"role": "user", "content": "Edited non-stream prompt\n保留中文与单引号 '。"},
]
IMPORT_TEMPERATURE = 0.35
IMPORT_MAX_TOKENS = 37
EDITED_TEMPERATURE = 0.65
EDITED_MAX_TOKENS = 83
SECRET = "curl-import-smoke-secret-do-not-log"
USAGE = {"prompt_tokens": 9, "completion_tokens": 5, "total_tokens": 14}
AUTHORIZATION_PATTERN = re.compile(
    r"(?i)(\b(?:proxy-)?authorization\s*[:=]\s*)(?:bearer\s+)?([^\s,;\"']+)"
)


def artifact_directory():
    configured = os.environ.get("CURL_IMPORT_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(tempfile.mkdtemp(prefix="curl-import-smoke-"))
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def available_ports(count):
    sockets = []
    try:
        ports = []
        for _ in range(count):
            listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            listener.bind(("127.0.0.1", 0))
            sockets.append(listener)
            ports.append(listener.getsockname()[1])
        return ports
    finally:
        for listener in sockets:
            listener.close()


def redact(value):
    if isinstance(value, dict):
        return {
            key: "[redacted]" if key.lower() in {"authorization", "proxy-authorization"} else redact(item)
            for key, item in value.items()
        }
    if isinstance(value, list):
        return [redact(item) for item in value]
    if isinstance(value, tuple):
        return [redact(item) for item in value]
    if isinstance(value, str):
        scrubbed = value.replace(SECRET, "[redacted]")
        return AUTHORIZATION_PATTERN.sub(r"\1[redacted]", scrubbed)
    return value


def write_json(path, value):
    path.write_text(json.dumps(redact(value), ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def read_json_url(url, timeout=5):
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} 返回 HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


def wait_for_gateway(process, gateway_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"网关提前退出，退出码：{process.returncode}")
        try:
            read_json_url(f"{gateway_url}/v1/models", timeout=1)
            return
        except (OSError, URLError, ValueError, RuntimeError) as error:
            last_error = error
            time.sleep(0.1)
    raise TimeoutError(f"网关未能就绪：{last_error}")


def wait_for_file(path, process, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if path.exists():
            return
        if process.poll() is not None:
            raise RuntimeError(f"本地上游提前退出，退出码：{process.returncode}")
        time.sleep(0.05)
    raise TimeoutError("本地上游未能就绪")


def read_provider_history(context):
    path = context.get("provider_history_path")
    if path is None or not path.is_file():
        return []
    history = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(history, list):
        raise ValueError("本地上游历史记录必须为 JSON 数组")
    return history


def wait_for_completed_requests(gateway_url, expected_answers=(ANSWER, NONSTREAM_ANSWER), timeout=10):
    deadline = time.monotonic() + timeout
    last_requests = []
    while time.monotonic() < deadline:
        payload = read_json_url(f"{gateway_url}/api/requests?range=all")
        last_requests = payload.get("requests", [])
        matching = [
            record for record in last_requests
            if record.get("model") == SEND_MODEL and record.get("content") in expected_answers
        ]
        if {record.get("content") for record in matching} == set(expected_answers):
            return payload, matching
        time.sleep(0.1)
    raise TimeoutError(f"网关历史未记录预期回答：{last_requests}")


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": redact(str(detail))}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {redact(str(detail))}")


def set_stream_mode(page, enabled):
    stream_mode = page.locator("#stream-mode")
    if stream_mode.is_checked() != enabled:
        page.locator('label[for="stream-mode"]').click()


def provider_server(port, history_path, ready_path, release_path):
    history_lock = threading.Lock()
    requests = []

    def persist_history():
        temporary = history_path.with_suffix(history_path.suffix + ".tmp")
        temporary.write_text(json.dumps(redact(requests), ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        temporary.replace(history_path)

    class ProviderHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def capture_request(self):
            content_length = int(self.headers.get("Content-Length", "0"))
            raw_body = self.rfile.read(content_length)
            try:
                request_body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
            headers = {key: value for key, value in self.headers.items()}
            entry = {
                "method": self.command,
                "path": self.path,
                "headers": redact(headers),
                "pasted_authentication_received": any(SECRET in value for value in headers.values()),
                "body": redact(request_body),
                "received_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            }
            with history_lock:
                requests.append(entry)
                persist_history()
            return request_body

        def do_GET(self):
            self.capture_request()
            self.send_error(404)

        def do_POST(self):
            request_body = self.capture_request()
            if self.path != "/v1/chat/completions":
                self.send_error(404)
                return
            if not isinstance(request_body, dict):
                self.send_error(400)
                return
            if request_body.get("stream") is not True:
                payload = {
                    "id": "curl-import-smoke-nonstream",
                    "object": "chat.completion",
                    "model": request_body.get("model"),
                    "choices": [{"index": 0, "message": {"role": "assistant", "content": NONSTREAM_ANSWER}, "finish_reason": "stop"}],
                    "usage": USAGE,
                }
                body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                self.wfile.flush()
                return

            chunks = [
                {"choices": [{"index": 0, "delta": {"role": "assistant", "content": FIRST_CHUNK}, "finish_reason": None}]},
                {"choices": [{"index": 0, "delta": {"content": "smoke passed"}, "finish_reason": None}]},
                {"choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}]},
                {"choices": [], "usage": USAGE},
            ]
            frames = [
                "data: " + json.dumps(chunk, ensure_ascii=False, separators=(",", ":")) + "\n\n"
                for chunk in chunks
            ]
            frames.append("data: [DONE]\n\n")
            encoded_frames = [frame.encode("utf-8") for frame in frames]
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Content-Length", str(sum(map(len, encoded_frames))))
            self.end_headers()
            for index, frame in enumerate(encoded_frames):
                self.wfile.write(frame)
                self.wfile.flush()
                if index == 0:
                    deadline = time.monotonic() + 20
                    while not release_path.exists():
                        if time.monotonic() >= deadline:
                            self.close_connection = True
                            print("等待浏览器确认首段流式正文超时", flush=True)
                            return
                        time.sleep(0.02)

        def log_message(self, format_string, *args):
            print(f"本地上游收到请求：{format_string % args}", flush=True)

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    ready_path.write_text("ready\n", encoding="utf-8")
    print(f"本地可控上游已监听 127.0.0.1:{port}", flush=True)
    server.serve_forever()


def launch_child_provider(script_path, port, history_path, ready_path, release_path, log_path):
    history_path.write_text("[]\n", encoding="utf-8")
    ready_path.unlink(missing_ok=True)
    release_path.unlink(missing_ok=True)
    with log_path.open("w", encoding="utf-8") as log_file:
        process = subprocess.Popen(
            [sys.executable, "-u", str(script_path), "--provider-server", str(port), str(history_path), str(ready_path), str(release_path)],
            cwd=script_path.parent.parent,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    return process


def browser_chat_requests(context):
    return [
        entry for entry in context["network_timings"]
        if entry["method"] == "POST" and urlsplit(entry["url"]).path == "/v1/chat/completions"
    ]


def provider_chat_requests(history):
    return [
        entry for entry in history
        if entry.get("method") == "POST" and entry.get("path") == "/v1/chat/completions"
    ]


def launch_browser(context, gateway_url, provider_url):
    from playwright.sync_api import sync_playwright

    context["playwright"] = sync_playwright().start()
    context["browser"] = context["playwright"].chromium.launch(headless=True)
    page = context["browser"].new_page(viewport={"width": 1440, "height": 1100})
    page.set_default_timeout(15000)
    page.context.grant_permissions(["clipboard-read", "clipboard-write"], origin=gateway_url)
    context["page"] = page
    started = {}

    def record_request(request):
        entry = {
            "method": request.method,
            "url": request.url,
            "resource_type": request.resource_type,
            "started_at_epoch_ms": round(time.time() * 1000, 3),
            "started_monotonic": time.perf_counter(),
        }
        if request.method == "POST" and request.url.endswith("/v1/chat/completions"):
            entry["pasted_authentication_received"] = any(SECRET in value for value in request.headers.values())
            try:
                entry["post_data"] = json.loads(request.post_data or "null")
            except json.JSONDecodeError:
                entry["post_data"] = request.post_data
        context["network_timings"].append(entry)
        started[id(request)] = entry

    def record_response(response):
        request = response.request
        entry = started.get(id(request))
        if entry is None:
            return
        entry["status"] = response.status
        entry["response_at_epoch_ms"] = round(time.time() * 1000, 3)

    def record_finished_request(request):
        entry = started.get(id(request))
        if entry is None:
            return
        entry["ended_at_epoch_ms"] = round(time.time() * 1000, 3)
        started_monotonic = entry.pop("started_monotonic", None)
        if started_monotonic is not None:
            entry["duration_ms"] = round((time.perf_counter() - started_monotonic) * 1000, 3)
        try:
            timing = request.timing
            if isinstance(timing, dict):
                entry["playwright_timing"] = timing
        except Exception:
            pass

    def record_failed_request(request):
        entry = started.get(id(request))
        context["browser_events"]["failed_requests"].append({
            "method": request.method,
            "url": request.url,
            "failure": request.failure,
        })
        if entry is not None:
            entry["failed"] = request.failure
            entry["ended_at_epoch_ms"] = round(time.time() * 1000, 3)
            started_monotonic = entry.pop("started_monotonic", None)
            if started_monotonic is not None:
                entry["duration_ms"] = round((time.perf_counter() - started_monotonic) * 1000, 3)

    page.on("request", record_request)
    page.on("response", record_response)
    page.on("requestfinished", record_finished_request)
    page.on("requestfailed", record_failed_request)
    page.on("console", lambda message: context["browser_events"]["console"].append({
        "type": message.type,
        "text": message.text,
        "location": message.location,
    }))
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))

    page.goto(f"{gateway_url}/#playground", wait_until="networkidle", timeout=30000)
    model_select = page.locator("#model-select")
    page.wait_for_function(
        "models => models.every((model) => Array.from(document.querySelector('#model-select').options).some((option) => option.value === model))",
        arg=[IMPORT_MODEL, SEND_MODEL],
        timeout=15000,
    )
    page.wait_for_function(
        "document.querySelector('#health-last-checked').textContent !== '上次检查：从未'",
        timeout=15000,
    )
    startup_upstream = read_provider_history(context)
    context["provider_history_baseline"] = startup_upstream
    verify(
        context,
        "浏览器初始化仅触发一次上游模型探测",
        len(startup_upstream) == 1
        and startup_upstream[0].get("method") == "GET"
        and startup_upstream[0].get("path") == "/v1/models",
        json.dumps(startup_upstream, ensure_ascii=False),
    )
    gateway_target = page.locator("#gateway-target").inner_text().strip()
    context["validation"]["browser"]["gateway_target"] = gateway_target
    verify(
        context,
        "网关请求目标保持本地地址",
        f"{gateway_url}/v1/chat/completions" in gateway_target,
        gateway_target,
    )

    set_stream_mode(page, False)
    curl_payload = {
        "model": IMPORT_MODEL,
        "messages": IMPORTED_MESSAGES,
        "stream": True,
        "temperature": IMPORT_TEMPERATURE,
        "max_tokens": IMPORT_MAX_TOKENS,
    }
    curl_command = (" " + chr(92) + "\n  ").join([
        f"curl -N -sS {shlex.quote(f'{provider_url}/v1/chat/completions')}",
        f"-H {shlex.quote('Content-Type: application/json')}",
        f"-H {shlex.quote(f'Authorization: Bearer {SECRET}')}",
        f"-d {shlex.quote(json.dumps(curl_payload, ensure_ascii=False, separators=(',', ':')))}",
    ])
    page.locator("#curl-import-input").fill(curl_command)
    page.locator("#curl-import-button").click()
    page.wait_for_function("document.querySelector('#curl-import-input').value === ''")

    import_status = page.locator("#curl-import-status").inner_text().strip()
    messages_input = page.locator("#chat-messages")
    stream_mode = page.locator("#stream-mode")
    temperature_input = page.locator("#chat-temperature")
    max_tokens_input = page.locator("#chat-max-tokens")
    imported_messages = json.loads(messages_input.input_value())
    context["validation"]["browser"]["curl_import_status"] = import_status
    verify(context, "cURL 导入状态正常", bool(import_status) and not page.locator("#curl-import-status").evaluate("element => element.classList.contains('error')"), import_status)
    verify(context, "cURL 导入模型正确", model_select.input_value() == IMPORT_MODEL, model_select.input_value())
    verify(context, "cURL 按顺序导入多条消息", imported_messages == IMPORTED_MESSAGES, json.dumps(imported_messages, ensure_ascii=False))
    verify(context, "多消息编辑器已启用", messages_input.is_visible() and not page.locator("#prompt").evaluate("element => element.required"), "JSON 编辑器可见，隐藏的单条提示框不是必填项")
    verify(context, "cURL 导入流式模式", stream_mode.is_checked(), str(stream_mode.is_checked()))
    verify(context, "cURL 导入 temperature 参数", float(temperature_input.input_value()) == IMPORT_TEMPERATURE, temperature_input.input_value())
    verify(context, "cURL 导入 max_tokens 参数", int(max_tokens_input.input_value()) == IMPORT_MAX_TOKENS, max_tokens_input.input_value())
    verify(context, "已清空粘贴的 cURL", page.locator("#curl-import-input").input_value() == "", "cURL 输入框已清空")

    page.wait_for_timeout(200)
    pre_send_requests = browser_chat_requests(context)
    pre_send_upstream = read_provider_history(context)
    startup_upstream = context["provider_history_baseline"]
    verify(context, "导入时未向浏览器聊天接口发送请求", not pre_send_requests, f"发现 {len(pre_send_requests)} 个聊天 POST 请求")
    verify(context, "导入时未执行粘贴的 cURL", pre_send_upstream == startup_upstream, f"上游历史从启动基线 {len(startup_upstream)} 条变为 {len(pre_send_upstream)} 条")

    model_select.select_option(value=SEND_MODEL)
    messages_input.fill(json.dumps(STREAM_MESSAGES, ensure_ascii=False, indent=2))
    verify(context, "已切换到目标模型", model_select.input_value() == SEND_MODEL, model_select.input_value())
    verify(context, "首次发送的多条流式消息已编辑", json.loads(messages_input.input_value()) == STREAM_MESSAGES, messages_input.input_value())
    upstream_before_send = read_provider_history(context)
    verify(context, "显式发送前没有聊天请求", not browser_chat_requests(context) and upstream_before_send == startup_upstream, "浏览器聊天请求为空，上游历史仍与启动基线一致")
    page.locator("#send-button").click()
    page.wait_for_function("expected => document.querySelector('#response').textContent === expected", arg=FIRST_CHUNK)
    first_chunk = page.locator("#response").text_content()
    partial_timing = page.locator("#response-time").inner_text()
    release_path = context["stream_release_path"]
    verify(context, "上游完成前已增量显示首段正文", first_chunk == FIRST_CHUNK and not release_path.exists() and page.locator("#send-button").is_disabled(), repr(first_chunk))
    verify(context, "流式响应仍在生成", page.locator("#chat-status").inner_text().strip() != "响应完成" and "首段正文" in partial_timing and "正在生成" in partial_timing, partial_timing)
    first_chunk_path = Path(context["validation"]["artifact_directory"]) / "curl-import-first-chunk.png"
    page.screenshot(path=str(first_chunk_path), full_page=True)
    release_path.touch()
    page.wait_for_function("document.querySelector('#chat-status').textContent.trim() === '响应完成' && !document.querySelector('#send-button').disabled", timeout=30000)

    stream_answer = page.locator("#response").text_content()
    stream_timing = page.locator("#response-time").inner_text()
    stream_usage = page.locator("#response-meta").inner_text()
    context["validation"]["browser"].update({
        "stream_first_chunk": first_chunk,
        "stream_answer": stream_answer,
        "stream_timing": stream_timing,
        "stream_usage": stream_usage,
        "first_chunk_screenshot": str(first_chunk_path),
    })
    verify(context, "流式助手回答正确", stream_answer == ANSWER, repr(stream_answer))
    verify(context, "流式耗时信息正确", "首段正文" in stream_timing and "总耗时" in stream_timing and "未收到" not in stream_timing and "正在生成" not in stream_timing, stream_timing)
    verify(context, "流式令牌用量显示正确", all(value in stream_usage for value in ("输入 9", "输出 5", "合计 14", "令牌")), stream_usage)
    gateway_payload, _ = wait_for_completed_requests(gateway_url, expected_answers=(ANSWER,))
    context["gateway_requests"] = gateway_payload

    messages_input.fill(json.dumps(EDITED_MESSAGES, ensure_ascii=False, indent=2))
    set_stream_mode(page, False)
    temperature_input.fill(str(EDITED_TEMPERATURE))
    max_tokens_input.fill(str(EDITED_MAX_TOKENS))
    page.locator("#copy-request").click()
    page.wait_for_function("document.querySelector('#chat-status').textContent.includes('已复制')")
    copied_command = page.evaluate("navigator.clipboard.readText()")
    verify(context, "复制的 cURL 指向当前网关", copied_command.startswith("curl ") and f"{gateway_url}/v1/chat/completions" in copied_command and provider_url not in copied_command, "复制命令使用当前同源网关地址")
    verify(context, "复制的 cURL 不含粘贴的认证信息", SECRET not in copied_command and "authorization" not in copied_command.lower(), "命令中没有粘贴的密钥或认证头")
    verify(context, "复制操作未发送请求", len(browser_chat_requests(context)) == 1 and len(provider_chat_requests(read_provider_history(context))) == 1, "目前仅有一条已完成的流式聊天请求")

    model_select.select_option(value=IMPORT_MODEL)
    messages_input.fill(json.dumps(IMPORTED_MESSAGES, ensure_ascii=False))
    set_stream_mode(page, True)
    temperature_input.fill(str(IMPORT_TEMPERATURE))
    max_tokens_input.fill(str(IMPORT_MAX_TOKENS))
    page.locator("#curl-import-input").fill(copied_command)
    page.locator("#curl-import-button").click()
    page.wait_for_function("document.querySelector('#curl-import-input').value === ''")
    roundtrip_status = page.locator("#curl-import-status").inner_text().strip()
    verify(context, "复制的 cURL 可重新导入", not page.locator("#curl-import-status").evaluate("element => element.classList.contains('error')"), roundtrip_status)
    verify(context, "复制的 cURL 恢复了所选模型", model_select.input_value() == SEND_MODEL, model_select.input_value())
    verify(context, "复制的 cURL 保留编辑后的多条有序消息", json.loads(messages_input.input_value()) == EDITED_MESSAGES, messages_input.input_value())
    verify(context, "复制的 cURL 保留非流式参数", not stream_mode.is_checked(), str(stream_mode.is_checked()))
    verify(context, "复制的 cURL 保留编辑后的 temperature", float(temperature_input.input_value()) == EDITED_TEMPERATURE, temperature_input.input_value())
    verify(context, "复制的 cURL 保留编辑后的 max_tokens", int(max_tokens_input.input_value()) == EDITED_MAX_TOKENS, max_tokens_input.input_value())
    page.wait_for_timeout(200)
    verify(context, "回导复制的 cURL 时未发送请求", len(browser_chat_requests(context)) == 1 and len(provider_chat_requests(read_provider_history(context))) == 1, "目前仍只有一条已完成的流式聊天请求")
    page.locator("#send-button").click()
    page.wait_for_function("document.querySelector('#chat-status').textContent.trim() === '响应完成' && !document.querySelector('#send-button').disabled", timeout=30000)

    nonstream_answer = page.locator("#response").text_content()
    nonstream_timing = page.locator("#response-time").inner_text()
    nonstream_usage = page.locator("#response-meta").inner_text()
    context["validation"]["browser"].update({
        "roundtrip_import_status": roundtrip_status,
        "nonstream_answer": nonstream_answer,
        "nonstream_timing": nonstream_timing,
        "nonstream_usage": nonstream_usage,
        "status": page.locator("#chat-status").inner_text().strip(),
    })
    verify(context, "非流式助手回答正确", nonstream_answer == NONSTREAM_ANSWER, repr(nonstream_answer))
    verify(context, "非流式耗时信息正确", "耗时" in nonstream_timing and "首段正文" not in nonstream_timing, nonstream_timing)
    verify(context, "非流式令牌用量显示正确", all(value in nonstream_usage for value in ("输入 9", "输出 5", "合计 14", "令牌")), nonstream_usage)

    chat_requests = browser_chat_requests(context)
    expected_requests = [
        {"messages": STREAM_MESSAGES, "stream": True, "temperature": IMPORT_TEMPERATURE, "max_tokens": IMPORT_MAX_TOKENS},
        {"messages": EDITED_MESSAGES, "stream": False, "temperature": EDITED_TEMPERATURE, "max_tokens": EDITED_MAX_TOKENS},
    ]
    verify(context, "浏览器恰好发送两条明确的聊天请求", len(chat_requests) == 2, f"发现 {len(chat_requests)} 个聊天 POST 请求")
    for index, (request, expected) in enumerate(zip(chat_requests, expected_requests), start=1):
        body = request.get("post_data") or {}
        verify(context, f"浏览器请求 {index} 命中本地网关", request.get("url") == f"{gateway_url}/v1/chat/completions" and request.get("status") == 200, json.dumps({"url": request.get("url"), "status": request.get("status")}))
        verify(context, f"浏览器请求 {index} 使用所选模型别名", body.get("model") == SEND_MODEL, str(body.get("model")))
        verify(context, f"浏览器请求 {index} 保留编辑后消息及顺序", body.get("messages") == expected["messages"], json.dumps(body.get("messages"), ensure_ascii=False))
        verify(context, f"浏览器请求 {index} 保留流式模式和生成参数", body.get("stream") is expected["stream"] and body.get("temperature") == expected["temperature"] and body.get("max_tokens") == expected["max_tokens"], json.dumps(body, ensure_ascii=False))
        verify(context, f"浏览器请求 {index} 不包含粘贴的认证信息", request.get("pasted_authentication_received") is False, "浏览器请求头中未包含粘贴的密钥")

    direct_provider_requests = [entry for entry in context["network_timings"] if entry["url"].startswith(provider_url + "/")]
    verify(context, "浏览器不会直连粘贴的上游地址", not direct_provider_requests, f"发现 {len(direct_provider_requests)} 个浏览器直连上游请求")
    console_errors = [event for event in context["browser_events"]["console"] if event["type"] == "error"]
    verify(context, "浏览器无页面或控制台错误", not context["browser_events"]["page_errors"] and not console_errors, json.dumps({"page_errors": context["browser_events"]["page_errors"], "console_errors": console_errors}, ensure_ascii=False))
    verify(context, "浏览器请求均成功完成", not context["browser_events"]["failed_requests"], json.dumps(context["browser_events"]["failed_requests"], ensure_ascii=False))
    server_errors = [entry for entry in context["network_timings"] if entry.get("status", 0) >= 500]
    verify(context, "浏览器未收到 HTTP 5xx 响应", not server_errors, json.dumps(server_errors, ensure_ascii=False))

    gateway_payload, records = wait_for_completed_requests(gateway_url)
    context["gateway_requests"] = gateway_payload
    context["validation"]["request_history"] = records
    verify(context, "网关历史恰好记录两条请求", len(gateway_payload.get("requests", [])) == 2 and len(records) == 2, f"发现 {len(gateway_payload.get('requests', []))} 条记录")
    for record in records:
        answer = record.get("content")
        verify(context, f"网关历史路由信息正确：{answer}", record.get("model") == SEND_MODEL and record.get("provider") == "local-curl-import" and record.get("upstream_model") == SEND_UPSTREAM_MODEL, json.dumps(record, ensure_ascii=False))
        verify(context, f"网关历史状态码和耗时正确：{answer}", record.get("status_code") == 200 and record.get("latency_ms", -1) >= 0, json.dumps({"status_code": record.get("status_code"), "latency_ms": record.get("latency_ms")}))
        verify(context, f"网关历史令牌用量正确：{answer}", record.get("usage") == USAGE, json.dumps(record.get("usage")))
        if answer == ANSWER:
            first_token_ms = record.get("first_token_ms")
            verify(context, "网关首令牌耗时有效", isinstance(first_token_ms, (int, float)) and first_token_ms >= 0, str(first_token_ms))

    upstream = read_provider_history(context)
    context["provider_history"] = upstream
    upstream_chat = provider_chat_requests(upstream)
    verify(context, "明确发送后上游恰好收到两条聊天请求", len(upstream_chat) == 2, f"发现 {len(upstream_chat)} 条上游聊天请求")
    verify(context, "上游历史仅包含启动探测和明确发送的聊天请求", upstream[:len(startup_upstream)] == startup_upstream and len(upstream) == len(startup_upstream) + 2, f"启动基线 {len(startup_upstream)} 条，最终上游历史 {len(upstream)} 条")
    for index, (entry, expected) in enumerate(zip(upstream_chat, expected_requests), start=1):
        body = entry.get("body", {})
        verify(context, f"上游请求 {index} 使用聊天接口", entry.get("method") == "POST" and entry.get("path") == "/v1/chat/completions", f"{entry.get('method')} {entry.get('path')}")
        verify(context, f"上游请求 {index} 使用所选映射模型", body.get("model") == SEND_UPSTREAM_MODEL, str(body.get("model")))
        verify(context, f"上游请求 {index} 保留编辑后消息及顺序", body.get("messages") == expected["messages"], json.dumps(body.get("messages"), ensure_ascii=False))
        verify(context, f"上游请求 {index} 保留流式模式和生成参数", body.get("stream") is expected["stream"] and body.get("temperature") == expected["temperature"] and body.get("max_tokens") == expected["max_tokens"], json.dumps(body, ensure_ascii=False))
        verify(context, f"上游请求 {index} 不包含粘贴的认证信息", entry.get("pasted_authentication_received") is False, "上游请求头中未包含粘贴的密钥")

    context["validation"]["browser"]["chat_request_count"] = len(chat_requests)
    context["validation"]["status"] = "passed"


def run_smoke(context, output_dir):
    script_path = Path(__file__).resolve()
    repo_root = script_path.parent.parent
    gateway_port, provider_port = available_ports(2)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    provider_url = f"http://127.0.0.1:{provider_port}"
    gateway_binary = output_dir / "llm-router"
    provider_history_path = output_dir / "upstream-requests.json"
    ready_path = output_dir / ".provider-ready"
    release_path = output_dir / ".release-stream"
    context["provider_history_path"] = provider_history_path
    context["stream_release_path"] = release_path

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    context["validation"]["build_output"] = redact(build_output)
    if build.returncode != 0:
        raise RuntimeError(f"网关构建失败，退出码 {build.returncode}：\n{redact(build_output)}")
    verify(context, "网关构建成功", gateway_binary.is_file(), str(gateway_binary))

    config_path = output_dir / "gateway.yaml"
    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: local-curl-import
    base_url: {provider_url}/v1
    api_key: ""
    models:
      - alias: {IMPORT_MODEL}
        model: {IMPORT_UPSTREAM_MODEL}
      - alias: {SEND_MODEL}
        model: {SEND_UPSTREAM_MODEL}
''',
        encoding="utf-8",
    )
    context["validation"]["config_path"] = str(config_path)
    context["validation"]["gateway_url"] = gateway_url

    context["provider"] = launch_child_provider(
        script_path,
        provider_port,
        provider_history_path,
        ready_path,
        release_path,
        output_dir / "provider.log",
    )
    wait_for_file(ready_path, context["provider"])
    with (output_dir / "gateway.log").open("w", encoding="utf-8") as gateway_log:
        context["gateway"] = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=output_dir,
            stdout=gateway_log,
            stderr=subprocess.STDOUT,
        )
    wait_for_gateway(context["gateway"], gateway_url)
    launch_browser(context, gateway_url, provider_url)


def stop_process(process):
    if process is None:
        return None
    if process.poll() is None:
        process.terminate()
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait(timeout=5)
    return process.returncode


def scrub_page(page):
    if page is None:
        return
    try:
        if page.is_closed():
            return
        page.evaluate(
            "secret => {"
            "for (const element of document.querySelectorAll('input, textarea')) {"
            "element.value = element.value.split(secret).join('[redacted]');"
            "}"
            "const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);"
            "while (walker.nextNode()) walker.currentNode.nodeValue = walker.currentNode.nodeValue.split(secret).join('[redacted]');"
            "}",
            SECRET,
        )
        page.locator("#curl-import-input").fill("")
    except Exception:
        try:
            page.locator("#curl-import-input").fill("")
        except Exception:
            pass


def main():
    output_dir = artifact_directory()
    context = {
        "validation": {"status": "running", "checks": [], "artifact_directory": str(output_dir), "browser": {}},
        "browser": None,
        "playwright": None,
        "page": None,
        "browser_events": {"console": [], "page_errors": [], "failed_requests": []},
        "network_timings": [],
        "gateway_requests": {"requests": []},
        "provider_history": [],
        "provider_history_baseline": [],
        "provider": None,
        "gateway": None,
        "provider_history_path": None,
        "stream_release_path": None,
    }
    failure = None
    exit_code = 0
    try:
        run_smoke(context, output_dir)
    except BaseException:
        failure = redact(traceback.format_exc())
        context["validation"]["status"] = "failed"
        context["validation"]["failure"] = failure
        exit_code = 1
    finally:
        page = context.get("page")
        scrub_page(page)
        if page is not None:
            try:
                if not page.is_closed():
                    page.screenshot(path=str(output_dir / "curl-import.png"), full_page=True)
            except Exception:
                pass
        for key in ("browser", "playwright"):
            resource = context.get(key)
            if resource is not None:
                try:
                    resource.close() if key == "browser" else resource.stop()
                except Exception:
                    pass

        cleanup_errors = []
        for key in ("gateway", "provider"):
            try:
                return_code = stop_process(context.get(key))
                if return_code is not None:
                    context["validation"].setdefault("process_exit_codes", {})[key] = return_code
            except Exception as error:
                cleanup_errors.append(f"无法停止 {key}：{redact(str(error))}")

        context["provider_history"] = read_provider_history(context)
        if cleanup_errors:
            cleanup_text = "\n".join(cleanup_errors)
            failure = (failure + "\n" if failure else "") + cleanup_text
            context["validation"]["status"] = "failed"
            context["validation"]["failure"] = redact(failure)
            exit_code = 1

        for log_name in ("gateway.log", "provider.log"):
            log_path = output_dir / log_name
            if log_path.exists():
                log_path.write_text(redact(log_path.read_text(encoding="utf-8", errors="replace")), encoding="utf-8")
        for entry in context["network_timings"]:
            entry.pop("started_monotonic", None)
        write_json(output_dir / "browser-events.json", context["browser_events"])
        write_json(output_dir / "network-timing.json", context["network_timings"])
        write_json(output_dir / "upstream-requests.json", context["provider_history"])
        write_json(output_dir / "gateway-requests.json", context["gateway_requests"])
        context["validation"]["status"] = "passed" if exit_code == 0 else "failed"
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            if failure is None:
                failure = "冒烟测试失败，但未捕获到异常信息。\n"
            failure_path.write_text(redact(failure), encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    print(f"cURL 导入冒烟测试{'通过' if exit_code == 0 else '失败'}；产物目录：{output_dir}")
    return exit_code


if __name__ == "__main__":
    if len(sys.argv) == 6 and sys.argv[1] == "--provider-server":
        provider_server(int(sys.argv[2]), Path(sys.argv[3]), Path(sys.argv[4]), Path(sys.argv[5]))
        raise SystemExit(0)
    raise SystemExit(main())
