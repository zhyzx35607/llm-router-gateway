#!/usr/bin/env python3
"""Exercise streaming, upstream rejection, and interrupted console chat."""

from copy import deepcopy
import argparse
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import URLError
from urllib.parse import urlparse
from urllib.request import urlopen


PROVIDER = "console-chat-smoke"
SUCCESS_ALIAS = "console-chat-success"
REJECTION_ALIAS = "console-chat-rejection"
DISCONNECT_ALIAS = "console-chat-disconnect"
SUCCESS_UPSTREAM_MODEL = "fixture-chat-streaming"
REJECTION_UPSTREAM_MODEL = "fixture-chat-rejected"
DISCONNECT_UPSTREAM_MODEL = "fixture-chat-disconnect"
SUCCESS_PROMPT = "Show me the answer a little at a time."
REJECTION_PROMPT = "This request should be rejected upstream."
DISCONNECT_PROMPT = "Show the partial answer if the connection drops."
PARTIAL_RESPONSE = "The answer is still arriving"
FINAL_RESPONSE = ". It is now complete."
INTERRUPTED_RESPONSE = "This reply is only partial"
RETRY_PARTIAL_RESPONSE = "The retry is responding"
RETRY_FINAL_RESPONSE = ". The manual retry completed."
DISCONNECT_RETRY_PARTIAL_RESPONSE = "The clean retry answer"
DISCONNECT_RETRY_FINAL_RESPONSE = " is complete."
UPSTREAM_API_KEY = "local-console-chat-smoke-key"


def artifact_directory():
    configured = os.environ.get("CONSOLE_CHAT_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="console-chat-smoke-", dir=os.environ.get("TMPDIR"))
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def redact_sensitive_text(value):
    return value.replace(UPSTREAM_API_KEY, "[redacted]")


def redact_message_content(request):
    if not isinstance(request, dict):
        return
    messages = request.get("messages")
    if not isinstance(messages, list):
        return
    for message in messages:
        if isinstance(message, dict) and "content" in message:
            message["content"] = "[redacted]"


def available_ports(count):
    reservations = []
    try:
        ports = []
        for _ in range(count):
            reservation = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            reservation.bind(("127.0.0.1", 0))
            reservations.append(reservation)
            ports.append(reservation.getsockname()[1])
        return ports
    finally:
        for reservation in reservations:
            reservation.close()


def read_json_url(url, timeout=5):
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} returned HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": detail}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def wait_for_gateway(process, gateway_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            read_json_url(f"{gateway_url}/v1/models", timeout=1)
            return
        except (OSError, URLError, ValueError, RuntimeError) as error:
            last_error = error
            time.sleep(0.1)
    raise TimeoutError(f"Gateway did not become ready: {last_error}")


def make_provider_server(port, history, history_lock, gates):
    class ProviderHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def do_GET(self):
            if self.path == "/health":
                self.send_response(200)
                self.send_header("Content-Type", "text/plain; charset=utf-8")
                self.send_header("Content-Length", "2")
                self.end_headers()
                self.wfile.write(b"ok")
                return
            self.send_error(404)

        def do_POST(self):
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                body = {"raw_body": raw_body.decode("utf-8", errors="replace")}

            model = body.get("model") if isinstance(body, dict) else None
            request = {
                "method": self.command,
                "path": self.path,
                "model": model,
                "messages": body.get("messages", []) if isinstance(body, dict) else [],
                "stream": body.get("stream") if isinstance(body, dict) else None,
                "upstream_auth_matches_expected": (
                    self.headers.get("Authorization") == f"Bearer {UPSTREAM_API_KEY}"
                ),
            }
            with history_lock:
                request["number"] = len(history) + 1
                request["model_attempt"] = 1 + sum(
                    item.get("model") == model for item in history
                )
                status = 503 if model == REJECTION_UPSTREAM_MODEL and request["model_attempt"] == 1 else 200
                request["response_status"] = status
                history.append(request)

            if self.path != "/v1/chat/completions":
                self.respond(404, {"error": {"message": "fixture path not found"}})
                return

            if model in (SUCCESS_UPSTREAM_MODEL, DISCONNECT_UPSTREAM_MODEL) or (
                model == REJECTION_UPSTREAM_MODEL and request["model_attempt"] > 1
            ):
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream; charset=utf-8")
                self.send_header("Cache-Control", "no-cache")
                self.send_header("Connection", "close")
                self.end_headers()
                self.close_connection = True
                try:
                    if model == SUCCESS_UPSTREAM_MODEL:
                        partial_text = PARTIAL_RESPONSE
                    elif model == REJECTION_UPSTREAM_MODEL:
                        partial_text = RETRY_PARTIAL_RESPONSE
                    elif request["model_attempt"] == 1:
                        partial_text = INTERRUPTED_RESPONSE
                    else:
                        partial_text = DISCONNECT_RETRY_PARTIAL_RESPONSE
                    self.write_sse({"choices": [{"delta": {"content": partial_text}}]})
                    if model == SUCCESS_UPSTREAM_MODEL:
                        gates["first_chunk_sent"].set()
                        if not gates["finish_success"].wait(timeout=30):
                            raise TimeoutError("Timed out waiting for the browser to observe the partial reply")
                        self.write_sse({"choices": [{"delta": {"content": FINAL_RESPONSE}}]})
                        self.wfile.write(b"data: [DONE]\n\n")
                        self.wfile.flush()
                    elif model == REJECTION_UPSTREAM_MODEL:
                        gates["retry_chunk_sent"].set()
                        if not gates["finish_retry"].wait(timeout=30):
                            raise TimeoutError("Timed out waiting for the browser to observe the retry reply")
                        self.write_sse({"choices": [{"delta": {"content": RETRY_FINAL_RESPONSE}}]})
                        self.wfile.write(b"data: [DONE]\n\n")
                        self.wfile.flush()
                    elif request["model_attempt"] > 1:
                        gates["disconnect_retry_chunk_sent"].set()
                        if not gates["finish_disconnect_retry"].wait(timeout=30):
                            raise TimeoutError("Timed out waiting for the browser to observe the interrupted-stream retry")
                        self.write_sse({"choices": [{"delta": {"content": DISCONNECT_RETRY_FINAL_RESPONSE}}]})
                        self.wfile.write(b"data: [DONE]\n\n")
                        self.wfile.flush()
                except (BrokenPipeError, ConnectionResetError, OSError):
                    pass
                return

            self.respond(503, {"error": {"message": "fixture upstream deliberately rejected this request"}})

        def write_sse(self, value):
            frame = f"data: {json.dumps(value, ensure_ascii=False, separators=(',', ':'))}\n\n".encode("utf-8")
            self.wfile.write(frame)
            self.wfile.flush()

        def respond(self, status, value):
            body = json.dumps(value, ensure_ascii=False).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            try:
                self.wfile.write(body)
            except (BrokenPipeError, ConnectionResetError):
                pass

        def log_message(self, *_args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    return server


def wait_for_event(event, name, timeout=15):
    if not event.wait(timeout):
        raise TimeoutError(f"Timed out waiting for {name}")


def chat_request_count(context):
    return sum(
        event["path"] == "/v1/chat/completions"
        for event in context["browser_events"]["requests"]
    )


def run_interrupted_stream_retry(context, page, output_dir, model_select, prompt, send,
                                 transcript, user_message, assistant_message,
                                 error_message, retry, incomplete_message):
    model_select.select_option(DISCONNECT_ALIAS)
    prompt.fill(DISCONNECT_PROMPT)
    browser_requests_before = chat_request_count(context)
    with context["history_lock"]:
        upstream_requests_before = len(context["upstream_requests"])

    send.click()
    page.wait_for_function(
        "(() => { const error = document.querySelector('[data-testid=\"console-chat-error\"]'); "
        "const incomplete = document.querySelector('[data-testid=\"console-chat-incomplete\"]'); "
        "const status = document.querySelector('#connection-check-status'); "
        "const reply = document.querySelector('[data-testid=\"console-chat-message-assistant\"]'); "
        "return !error.hidden && !incomplete.hidden && status.classList.contains('error') "
        "&& status.textContent.includes('流式响应结束但未收到 [DONE]') "
        f"&& reply.textContent === {json.dumps(INTERRUPTED_RESPONSE)}; }})()",
        timeout=15000,
    )
    verify(context, "interrupted stream retains its partial assistant reply",
           assistant_message.inner_text() == INTERRUPTED_RESPONSE,
           assistant_message.inner_text())
    verify(context, "interrupted stream visibly marks the response incomplete",
           incomplete_message.is_visible()
           and error_message.is_visible()
           and "流式响应结束但未收到 [DONE]" in page.locator("#connection-check-status").inner_text(),
           f"incomplete_visible={incomplete_message.is_visible()}, "
           f"error={page.locator('#connection-check-status').inner_text()}")
    verify(context, "interrupted prompt remains visible and retry is available",
           user_message.inner_text() == DISCONNECT_PROMPT
           and retry.is_visible() and retry.is_enabled(),
           f"prompt_preserved={user_message.inner_text() == DISCONNECT_PROMPT}, "
           f"retry_visible={retry.is_visible()}, retry_enabled={retry.is_enabled()}")
    transcript.screenshot(path=str(output_dir / "interrupted-stream.png"))

    browser_requests_before_retry = chat_request_count(context)
    with context["history_lock"]:
        upstream_requests_before_retry = len(context["upstream_requests"])
    verify(context, "interrupted request reaches browser and upstream exactly once",
           browser_requests_before_retry == browser_requests_before + 1
           and upstream_requests_before_retry == upstream_requests_before + 1,
           f"browser={browser_requests_before_retry - browser_requests_before}, "
           f"upstream={upstream_requests_before_retry - upstream_requests_before}")

    retry.click()
    wait_for_event(context["gates"]["disconnect_retry_chunk_sent"],
                   "the clean interrupted-stream retry response chunk")
    page.wait_for_function(
        "document.querySelector('[data-testid=\"console-chat-message-assistant\"]').textContent"
        f" === {json.dumps(DISCONNECT_RETRY_PARTIAL_RESPONSE)}",
        timeout=10000,
    )
    verify(context, "interrupted retry clears the old partial text instead of concatenating",
           assistant_message.inner_text() == DISCONNECT_RETRY_PARTIAL_RESPONSE
           and incomplete_message.is_hidden()
           and error_message.is_hidden(),
           f"fresh_reply={assistant_message.inner_text() == DISCONNECT_RETRY_PARTIAL_RESPONSE}, "
           f"incomplete_hidden={incomplete_message.is_hidden()}, error_hidden={error_message.is_hidden()}")
    verify(context, "interrupted retry preserves the original prompt and selected model",
           user_message.inner_text() == DISCONNECT_PROMPT
           and model_select.input_value() == DISCONNECT_ALIAS,
           f"prompt_preserved={user_message.inner_text() == DISCONNECT_PROMPT}, "
           f"model={model_select.input_value()}")
    verify(context, "retry and send controls are disabled during interrupted retry",
           retry.is_disabled() and send.is_disabled(),
           f"retry_disabled={retry.is_disabled()}, send_disabled={send.is_disabled()}")

    retry.evaluate("button => button.dispatchEvent(new MouseEvent('click', { bubbles: true }))")
    page.wait_for_timeout(100)
    browser_requests_during_retry = chat_request_count(context)
    with context["history_lock"]:
        upstream_requests_during_retry = len(context["upstream_requests"])
    verify(context, "manual interrupted retry adds exactly one browser and upstream request",
           browser_requests_during_retry == browser_requests_before_retry + 1
           and upstream_requests_during_retry == upstream_requests_before_retry + 1,
           f"browser_added={browser_requests_during_retry - browser_requests_before_retry}, "
           f"upstream_added={upstream_requests_during_retry - upstream_requests_before_retry}")
    transcript.screenshot(path=str(output_dir / "interrupted-retry-in-progress.png"))

    context["gates"]["finish_disconnect_retry"].set()
    expected_reply = DISCONNECT_RETRY_PARTIAL_RESPONSE + DISCONNECT_RETRY_FINAL_RESPONSE
    page.wait_for_function(
        "document.querySelector('[data-testid=\"console-chat-message-assistant\"]').textContent"
        f" === {json.dumps(expected_reply)}"
        " && /^回答完成。 本次请求总耗时：\\d+ 毫秒（发送至完成或失败）。$/.test(document.querySelector('#connection-check-status').textContent)",
        timeout=15000,
    )
    verify(context, "interrupted manual retry completes with only the clean new answer",
           assistant_message.inner_text() == expected_reply
           and user_message.inner_text() == DISCONNECT_PROMPT
           and incomplete_message.is_hidden()
           and error_message.is_hidden(),
           f"answer_exact={assistant_message.inner_text() == expected_reply}, "
           f"prompt_preserved={user_message.inner_text() == DISCONNECT_PROMPT}, "
           f"incomplete_hidden={incomplete_message.is_hidden()}, error_hidden={error_message.is_hidden()}")
    transcript.screenshot(path=str(output_dir / "interrupted-retry-completed.png"))


def run_browser_scenarios(context, gateway_url, output_dir, retry_only=False):
    try:
        from playwright.sync_api import sync_playwright
    except ImportError as error:
        raise RuntimeError(
            "Playwright is required in the active Python environment; this smoke test does not install a browser."
        ) from error

    context["playwright"] = sync_playwright().start()
    context["browser"] = context["playwright"].chromium.launch(headless=True)
    page = context["browser"].new_page(viewport={"width": 1440, "height": 1000}, device_scale_factor=1)
    context["page"] = page
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))
    page.on(
        "console",
        lambda message: context["browser_events"]["console_errors"].append(message.text)
        if message.type == "error" else None,
    )

    tracked_paths = {"/v1/models", "/v1/chat/completions"}

    def record_browser_request(request):
        if urlparse(request.url).path not in tracked_paths:
            return
        try:
            headers = request.all_headers()
        except Exception:
            headers = {}
        raw = request.post_data
        try:
            body = json.loads(raw) if raw else None
        except json.JSONDecodeError:
            body = {"raw_body": raw}
        context["browser_events"]["requests"].append({
            "method": request.method,
            "path": urlparse(request.url).path,
            "trial_diagnostics_header_matches_expected": (
                headers.get("x-gateway-trial-diagnostics") == "1"
            ),
            "body": body,
        })

    def record_browser_response(response):
        if urlparse(response.url).path not in tracked_paths:
            return
        context["browser_events"]["responses"].append({
            "status": response.status,
            "path": urlparse(response.url).path,
        })

    page.on("request", record_browser_request)
    page.on("response", record_browser_response)
    page.goto(gateway_url, wait_until="domcontentloaded", timeout=30000)

    model_select = page.locator('[data-testid="console-chat-model"]')
    page.locator("#connection-check-load").click()
    page.wait_for_function(
        "Array.from(document.querySelector('[data-testid=\\\"console-chat-model\\\"]').options)"
        f".some((option) => option.value === {json.dumps(SUCCESS_ALIAS)})"
        f" && Array.from(document.querySelector('[data-testid=\\\"console-chat-model\\\"]').options)"
        f".some((option) => option.value === {json.dumps(REJECTION_ALIAS)})"
        f" && Array.from(document.querySelector('[data-testid=\\\"console-chat-model\\\"]').options)"
        f".some((option) => option.value === {json.dumps(DISCONNECT_ALIAS)})",
        timeout=15000,
    )
    verify(context, "console chat loads all fixture model aliases",
           set(model_select.locator("option").all_text_contents())
           >= {SUCCESS_ALIAS, REJECTION_ALIAS, DISCONNECT_ALIAS},
           json.dumps(model_select.locator("option").all_text_contents(), ensure_ascii=False))

    prompt = page.locator('[data-testid="console-chat-input"]')
    send = page.locator('[data-testid="console-chat-send"]')
    transcript = page.locator('[data-testid="console-chat-transcript"]')
    user_message = page.locator('[data-testid="console-chat-message-user"]')
    assistant_message = page.locator('[data-testid="console-chat-message-assistant"]')
    error_message = page.locator('[data-testid="console-chat-error"]')
    retry = page.locator('[data-testid="console-chat-retry"]')
    incomplete_message = page.locator('[data-testid="console-chat-incomplete"]')

    if retry_only:
        run_interrupted_stream_retry(
            context, page, output_dir, model_select, prompt, send, transcript,
            user_message, assistant_message, error_message, retry, incomplete_message,
        )
        verify_recorded_requests(context, retry_only=True)
        return

    model_select.select_option(SUCCESS_ALIAS)
    prompt.fill(SUCCESS_PROMPT)
    send.click()
    wait_for_event(context["gates"]["first_chunk_sent"], "the first upstream SSE chunk")
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(PARTIAL_RESPONSE)}",
        timeout=10000,
    )
    verify(context, "partial assistant reply is visible before stream completion",
           assistant_message.inner_text() == PARTIAL_RESPONSE,
           assistant_message.inner_text())
    verify(context, "partial reply has no error state", error_message.is_hidden(), error_message.inner_text())
    verify(context, "success prompt appears in the transcript",
           user_message.inner_text() == SUCCESS_PROMPT,
           str(user_message.inner_text() == SUCCESS_PROMPT))
    transcript.screenshot(path=str(output_dir / "partial-stream.png"))

    context["gates"]["finish_success"].set()
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(PARTIAL_RESPONSE + FINAL_RESPONSE)}"
        " && /^回答完成。 本次请求总耗时：\\d+ 毫秒（发送至完成或失败）。$/.test(document.querySelector('#connection-check-status').textContent)",
        timeout=15000,
    )
    verify(context, "assistant reply completes after the fixture releases the stream",
           assistant_message.inner_text() == PARTIAL_RESPONSE + FINAL_RESPONSE,
           assistant_message.inner_text())
    transcript.screenshot(path=str(output_dir / "completed-stream.png"))

    model_select.select_option(REJECTION_ALIAS)
    prompt.fill(REJECTION_PROMPT)
    send.click()
    page.wait_for_function(
        "(() => { const error = document.querySelector('[data-testid=\\\"console-chat-error\\\"]'); "
        "return !error.hidden && error.textContent.includes('HTTP 503'); })()",
        timeout=15000,
    )
    verify(context, "upstream HTTP 503 rejection is shown in the console chat",
           error_message.is_visible() and "HTTP 503" in error_message.inner_text(), error_message.inner_text())
    verify(context, "manual retry is available after an upstream rejection",
           retry.is_visible() and retry.is_enabled(),
           f"visible={retry.is_visible()}, enabled={retry.is_enabled()}")
    verify(context, "rejected prompt remains visible in the transcript",
           user_message.inner_text() == REJECTION_PROMPT,
           str(user_message.inner_text() == REJECTION_PROMPT))
    transcript.screenshot(path=str(output_dir / "upstream-rejection.png"))

    retry.click()
    wait_for_event(context["gates"]["retry_chunk_sent"], "the manual retry response chunk")
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(RETRY_PARTIAL_RESPONSE)}",
        timeout=10000,
    )
    verify(context, "manual retry clears the previous error and starts a fresh reply",
           assistant_message.inner_text() == RETRY_PARTIAL_RESPONSE and error_message.is_hidden(),
           f"partial_reply={assistant_message.inner_text() == RETRY_PARTIAL_RESPONSE}, error_hidden={error_message.is_hidden()}")
    verify(context, "retry and send controls are disabled while the retry is in flight",
           retry.is_disabled() and send.is_disabled(),
           f"retry_disabled={retry.is_disabled()}, send_disabled={send.is_disabled()}")
    retry.evaluate("button => button.dispatchEvent(new MouseEvent('click', { bubbles: true }))")
    browser_retry_requests = [
        event for event in context["browser_events"]["requests"]
        if event["path"] == "/v1/chat/completions"
    ]
    with context["history_lock"]:
        upstream_retry_requests = list(context["upstream_requests"])
    verify(context, "an in-flight retry cannot be triggered a second time",
           len(browser_retry_requests) == 3 and len(upstream_retry_requests) == 3,
           f"browser={len(browser_retry_requests)}, upstream={len(upstream_retry_requests)}")
    transcript.screenshot(path=str(output_dir / "manual-retry-in-progress.png"))

    context["gates"]["finish_retry"].set()
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(RETRY_PARTIAL_RESPONSE + RETRY_FINAL_RESPONSE)}"
        " && /^回答完成。 本次请求总耗时：\\d+ 毫秒（发送至完成或失败）。$/.test(document.querySelector('#connection-check-status').textContent)",
        timeout=15000,
    )
    verify(context, "manual retry completes successfully with the original prompt",
           assistant_message.inner_text() == RETRY_PARTIAL_RESPONSE + RETRY_FINAL_RESPONSE
           and user_message.inner_text() == REJECTION_PROMPT
           and error_message.is_hidden(),
           f"reply_complete={assistant_message.inner_text() == RETRY_PARTIAL_RESPONSE + RETRY_FINAL_RESPONSE}, "
           f"prompt_preserved={user_message.inner_text() == REJECTION_PROMPT}, error_hidden={error_message.is_hidden()}")
    transcript.screenshot(path=str(output_dir / "manual-retry-completed.png"))

    model_select.select_option(DISCONNECT_ALIAS)
    prompt.fill(DISCONNECT_PROMPT)
    send.click()
    page.wait_for_function(
        "(() => { const error = document.querySelector('[data-testid=\\\"console-chat-error\\\"]'); "
        "const status = document.querySelector('#connection-check-status'); "
        "const reply = document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]'); "
        "return !error.hidden && status.classList.contains('error') "
        "&& status.textContent.includes('流式响应结束但未收到 [DONE]') "
        f"&& reply.textContent === {json.dumps(INTERRUPTED_RESPONSE)}; }})()",
        timeout=15000,
    )
    verify(context, "interrupted stream retains partial assistant reply",
           assistant_message.inner_text() == INTERRUPTED_RESPONSE,
           assistant_message.inner_text())
    verify(context, "interrupted stream shows an incomplete-response error",
           error_message.is_visible()
           and "流式响应结束但未收到 [DONE]" in page.locator("#connection-check-status").inner_text(),
           page.locator("#connection-check-status").inner_text())
    verify(context, "interrupted prompt remains visible in the transcript",
           user_message.inner_text() == DISCONNECT_PROMPT,
           str(user_message.inner_text() == DISCONNECT_PROMPT))
    transcript.screenshot(path=str(output_dir / "interrupted-stream.png"))

    browser_requests = [
        event for event in context["browser_events"]["requests"] if event["path"] == "/v1/chat/completions"
    ]
    expected_browser_scenarios = (
        (SUCCESS_ALIAS, SUCCESS_PROMPT),
        (REJECTION_ALIAS, REJECTION_PROMPT),
        (REJECTION_ALIAS, REJECTION_PROMPT),
        (DISCONNECT_ALIAS, DISCONNECT_PROMPT),
    )
    verify(context, "browser sends exactly one streaming request per console chat scenario",
           len(browser_requests) == len(expected_browser_scenarios),
           f"found {len(browser_requests)} for {len(expected_browser_scenarios)} scenarios")
    for request, alias, message in zip(
        browser_requests,
        (scenario[0] for scenario in expected_browser_scenarios),
        (scenario[1] for scenario in expected_browser_scenarios),
    ):
        body = request["body"] or {}
        verify(context, f"browser request for {alias} uses the selected model and stream",
               body.get("model") == alias and body.get("stream") is True,
               f"model={body.get('model')}, stream={body.get('stream')}")
        verify(context, f"browser request for {alias} contains the expected user message",
               body.get("messages") == [{"role": "user", "content": message}],
               str(body.get("messages") == [{"role": "user", "content": message}]))
        verify(context, f"browser request for {alias} includes trial diagnostics",
               request.get("trial_diagnostics_header_matches_expected") is True,
               str(request.get("trial_diagnostics_header_matches_expected")))

    with context["history_lock"]:
        upstream_requests = list(context["upstream_requests"])
    verify(context, "upstream receives exactly one request per console chat scenario",
           len(upstream_requests) == len(expected_browser_scenarios),
           f"found {len(upstream_requests)} for {len(expected_browser_scenarios)} scenarios")
    expected_upstream = (
        (SUCCESS_UPSTREAM_MODEL, SUCCESS_PROMPT, 200),
        (REJECTION_UPSTREAM_MODEL, REJECTION_PROMPT, 503),
        (REJECTION_UPSTREAM_MODEL, REJECTION_PROMPT, 200),
        (DISCONNECT_UPSTREAM_MODEL, DISCONNECT_PROMPT, 200),
    )
    for request, (model, message, status) in zip(upstream_requests, expected_upstream):
        verify(context, f"upstream receives the mapped model {model}",
               request.get("model") == model,
               str(request.get("model")))
        verify(context, f"upstream receives the expected message for {model}",
               request.get("messages") == [{"role": "user", "content": message}],
               str(request.get("messages") == [{"role": "user", "content": message}]))
        verify(context, f"upstream request for {model} is streaming and receives expected status",
               request.get("stream") is True and request.get("response_status") == status,
               json.dumps({
                   "stream": request.get("stream"),
                   "response_status": request.get("response_status"),
               }))
        verify(context, f"gateway authenticates upstream request for {model}",
               request.get("upstream_auth_matches_expected") is True,
               str(request.get("upstream_auth_matches_expected")))

    chat_responses = [
        event for event in context["browser_events"]["responses"] if event["path"] == "/v1/chat/completions"
    ]
    verify(context, "browser observes the successful stream and upstream rejection statuses",
           [event["status"] for event in chat_responses] == [200, 503, 200, 200],
           json.dumps([event["status"] for event in chat_responses]))
    expected_console_errors = [
        message for message in context["browser_events"]["console_errors"]
        if "503" in message and "Service Unavailable" in message
    ]
    verify(context, "browser console reports the expected upstream HTTP 503",
           len(expected_console_errors) == 1,
           json.dumps(expected_console_errors, ensure_ascii=False))
    unexpected_console_errors = [
        message for message in context["browser_events"]["console_errors"]
        if message not in expected_console_errors
    ]
    verify(context, "browser has no unexpected console errors",
           not unexpected_console_errors,
           json.dumps(unexpected_console_errors, ensure_ascii=False))
    verify(context, "browser has no uncaught JavaScript errors",
           not context["browser_events"]["page_errors"],
           json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
    context["validation"]["status"] = "passed"


def run_smoke(context, output_dir):
    repo_root = Path(__file__).resolve().parent.parent
    gateway_port, provider_port = available_ports(2)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    config_path = output_dir / "gateway.yaml"
    context["config_path"] = config_path
    context["validation"].update({"gateway_url": gateway_url, "config_path": str(config_path)})

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    context["validation"]["build_output"] = redact_sensitive_text(build_output)
    if build.returncode != 0:
        raise RuntimeError(f"Gateway build failed with exit code {build.returncode}:\n{build_output}")
    verify(context, "local gateway build succeeds", gateway_binary.is_file(), str(gateway_binary))

    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: {PROVIDER}
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: {UPSTREAM_API_KEY}
    models:
      - alias: {SUCCESS_ALIAS}
        model: {SUCCESS_UPSTREAM_MODEL}
      - alias: {REJECTION_ALIAS}
        model: {REJECTION_UPSTREAM_MODEL}
      - alias: {DISCONNECT_ALIAS}
        model: {DISCONNECT_UPSTREAM_MODEL}
''',
        encoding="utf-8",
    )
    context["provider_server"] = make_provider_server(
        provider_port, context["upstream_requests"], context["history_lock"], context["gates"]
    )
    context["provider_thread"] = threading.Thread(
        target=context["provider_server"].serve_forever, daemon=True
    )
    context["provider_thread"].start()

    with (output_dir / "gateway.log").open("w", encoding="utf-8") as log_file:
        context["gateway"] = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=repo_root,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    wait_for_gateway(context["gateway"], gateway_url)
    run_browser_scenarios(context, gateway_url, output_dir)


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


def main():
    output_dir = artifact_directory()
    context = {
        "validation": {"status": "running", "checks": []},
        "browser_events": {"requests": [], "responses": [], "page_errors": [], "console_errors": []},
        "upstream_requests": [],
        "history_lock": threading.Lock(),
        "gates": {
            "first_chunk_sent": threading.Event(),
            "finish_success": threading.Event(),
            "retry_chunk_sent": threading.Event(),
            "finish_retry": threading.Event(),
        },
        "provider_server": None,
        "provider_thread": None,
        "gateway": None,
        "playwright": None,
        "browser": None,
        "page": None,
    }
    failure = None
    exit_code = 0
    try:
        run_smoke(context, output_dir)
    except BaseException:
        failure = redact_sensitive_text(traceback.format_exc())
        context["validation"]["status"] = "failed"
        context["validation"]["failure"] = failure
        exit_code = 1
    finally:
        context["gates"]["finish_success"].set()
        context["gates"]["finish_retry"].set()
        cleanup_errors = []
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.screenshot(path=str(output_dir / "final-page.png"), full_page=False)
            except Exception as error:
                cleanup_errors.append(f"Could not capture final browser screenshot: {error}")
        for key in ("browser", "playwright"):
            resource = context.get(key)
            if resource is not None:
                try:
                    resource.close() if key == "browser" else resource.stop()
                except Exception as error:
                    cleanup_errors.append(f"Could not close {key}: {error}")
        try:
            return_code = stop_process(context.get("gateway"))
            if return_code is not None:
                context["validation"].setdefault("process_exit_codes", {})["gateway"] = return_code
        except Exception as error:
            cleanup_errors.append(f"Could not stop gateway: {error}")
        config_path = context.get("config_path")
        if config_path is not None:
            try:
                config_path.unlink(missing_ok=True)
            except OSError as error:
                cleanup_errors.append(f"Could not remove temporary gateway config: {error}")
        server = context.get("provider_server")
        if server is not None:
            try:
                server.shutdown()
                server.server_close()
            except Exception as error:
                cleanup_errors.append(f"Could not stop local provider: {error}")
        provider_thread = context.get("provider_thread")
        if provider_thread is not None:
            provider_thread.join(timeout=5)
        if cleanup_errors:
            context["validation"]["status"] = "failed"
            cleanup_details = redact_sensitive_text("\n".join(cleanup_errors))
            failure = (failure + "\n" if failure else "") + cleanup_details
            context["validation"]["failure"] = failure
            exit_code = 1

        with context["history_lock"]:
            upstream_requests = list(context["upstream_requests"])
        browser_events = deepcopy(context["browser_events"])
        for event in browser_events["requests"]:
            redact_message_content(event.get("body"))
        safe_upstream_requests = deepcopy(upstream_requests)
        for request in safe_upstream_requests:
            redact_message_content(request)
        write_json(output_dir / "browser-events.json", browser_events)
        write_json(output_dir / "upstream-requests.json", safe_upstream_requests)
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            failure_path.write_text(failure or "Console chat browser smoke failed.\n", encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    print(f"Console chat browser smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Console chat browser smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
