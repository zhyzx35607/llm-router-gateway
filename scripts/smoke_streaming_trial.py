#!/usr/bin/env python3
"""Exercise complete and disconnected request-example trial streams."""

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


PROVIDER = "streaming-trial"
ALIAS = "stream-smoke"
UPSTREAM_MODEL = "stream-smoke-upstream"
MODEL_ID = ALIAS
PROMPTS = ["complete stream", "upstream disconnect", "conversation CRLF stream"]
PARTIALS = ["held partial ", "disconnect partial ", "conversation partial "]
COMPLETION = "then completed."


def artifact_directory():
    configured = os.environ.get("STREAMING_TRIAL_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="streaming-trial-smoke-")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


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

        def _write_frame(self, value, line_ending="\n"):
            frame = f"data: {json.dumps(value, ensure_ascii=False, separators=(',', ':'))}{line_ending}{line_ending}".encode("utf-8")
            self.wfile.write(frame)
            self.wfile.flush()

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
            with history_lock:
                request_number = len(history) + 1
                history.append({
                    "number": request_number,
                    "method": self.command,
                    "path": self.path,
                    "model": body.get("model"),
                    "stream": body.get("stream"),
                    "messages": body.get("messages", []),
                })
            if self.path != "/v1/chat/completions":
                self.send_error(404)
                return

            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            try:
                if request_number != 3:
                    self._write_frame({"choices": [{"delta": {"content": PARTIALS[request_number - 1]}}]})
                if request_number == 1:
                    gates["first_chunk"].set()
                    if not gates["finish_first"].wait(timeout=30):
                        raise TimeoutError("Timed out waiting to finish the first fixture stream")
                    self._write_frame({"choices": [{"delta": {"content": COMPLETION}}]})
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                elif request_number == 2:
                    gates["disconnected"].set()
                    try:
                        self.connection.shutdown(socket.SHUT_RDWR)
                    except OSError:
                        pass
                elif request_number == 3:
                    self._write_frame(
                        {"choices": [{"delta": {"content": PARTIALS[2]}}]},
                        line_ending="\r\n",
                    )
                    gates["conversation_first_chunk"].set()
                    if not gates["finish_conversation"].wait(timeout=30):
                        raise TimeoutError("Timed out waiting to finish the conversation fixture stream")
                    self._write_frame(
                        {"choices": [{"delta": {"content": COMPLETION}}]},
                        line_ending="\r\n",
                    )
                    self.wfile.write(b"data: [DONE]\r\n\r\n")
                    self.wfile.flush()
                else:
                    raise AssertionError(f"Unexpected upstream request number {request_number}")
            except (BrokenPipeError, ConnectionResetError, OSError):
                pass

        def log_message(self, format_string, *args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    return server


def wait_for_event(event, name, timeout=15):
    if not event.wait(timeout):
        raise TimeoutError(f"Timed out waiting for {name}")


def wait_for_request_count(context, expected, timeout=10):
    deadline = time.monotonic() + timeout
    latest = []
    while time.monotonic() < deadline:
        with context["history_lock"]:
            latest = list(context["upstream_requests"])
        if len(latest) >= expected:
            return latest
        time.sleep(0.05)
    raise TimeoutError(f"Expected {expected} upstream chat requests; found {len(latest)}")


def assert_request_count(context, expected, phase):
    with context["history_lock"]:
        requests = list(context["upstream_requests"])
    verify(context, f"upstream request count after {phase}", len(requests) == expected,
           f"expected {expected}, found {len(requests)}")


def run_browser_scenarios(context, gateway_url, output_dir):
    try:
        from playwright.sync_api import sync_playwright
    except ImportError as error:
        raise RuntimeError("Playwright is required; install it in the active Python environment (browser install is not performed here).") from error

    context["playwright"] = sync_playwright().start()
    context["browser"] = context["playwright"].chromium.launch(headless=True)
    page = context["browser"].new_page(viewport={"width": 1440, "height": 1000})
    context["page"] = page
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))
    page.on(
        "console",
        lambda message: context["browser_events"]["console_errors"].append(message.text)
        if message.type == "error" else None,
    )
    page.on(
        "response",
        lambda response: context["browser_events"]["http_5xx"].append({
            "status": response.status,
            "url": response.url,
        }) if response.status >= 500 else None,
    )

    def record_browser_request(request):
        if request.method != "POST":
            return
        path = urlparse(request.url).path
        if path not in ("/dashboard/api/request-curl", "/v1/chat/completions"):
            return
        raw = request.post_data or "{}"
        try:
            body = json.loads(raw)
        except json.JSONDecodeError:
            body = {"raw_body": raw}
        event = {"path": path, "body": body}
        context["browser_events"]["request_order"].append(event)
        if path == "/dashboard/api/request-curl":
            context["browser_events"]["example_requests"].append(body)
        else:
            context["browser_events"]["chat_requests"].append(body)

    page.on("request", record_browser_request)
    page.add_init_script(
        r"""
        (() => {
          const conversationPrompt = __CONVERSATION_PROMPT__;
          const originalFetch = window.fetch.bind(window);
          window.__streamingTrialCrlfSplit = { observed: false };
          window.fetch = async (input, init) => {
            const url = new URL(typeof input === 'string' ? input : input.url, location.href);
            let body;
            try {
              body = typeof init?.body === 'string' ? JSON.parse(init.body) : null;
            } catch {
              body = null;
            }
            const isConversationTrial = url.pathname === '/v1/chat/completions'
              && body?.messages?.some((message) => message.role === 'user' && message.content === conversationPrompt);
            const response = await originalFetch(input, init);
            if (!isConversationTrial || !response.body) return response;

            const reader = response.body.getReader();
            const delimiter = [13, 10, 13, 10];
            const stream = new ReadableStream({
              async start(controller) {
                let chunks = [];
                let size = 0;
                let boundary = -1;
                try {
                  while (boundary < 0) {
                    const result = await reader.read();
                    if (result.done) {
                      for (const chunk of chunks) controller.enqueue(chunk);
                      controller.close();
                      return;
                    }
                    chunks.push(result.value);
                    size += result.value.length;
                    const bytes = new Uint8Array(size);
                    let offset = 0;
                    for (const chunk of chunks) {
                      bytes.set(chunk, offset);
                      offset += chunk.length;
                    }
                    for (let index = 0; index <= bytes.length - delimiter.length; index++) {
                      if (delimiter.every((byte, part) => bytes[index + part] === byte)) {
                        boundary = index;
                        break;
                      }
                    }
                    if (boundary >= 0) {
                      controller.enqueue(bytes.slice(0, boundary + 1));
                      controller.enqueue(bytes.slice(boundary + 1, boundary + 3));
                      controller.enqueue(bytes.slice(boundary + 3));
                      window.__streamingTrialCrlfSplit.observed = true;
                      chunks = [];
                    }
                  }
                  while (true) {
                    const result = await reader.read();
                    if (result.done) break;
                    controller.enqueue(result.value);
                  }
                  controller.close();
                } catch (error) {
                  controller.error(error);
                } finally {
                  reader.releaseLock();
                }
              },
            });
            return new Response(stream, {
              status: response.status,
              statusText: response.statusText,
              headers: response.headers,
            });
          };
        })();
        """.replace("__CONVERSATION_PROMPT__", json.dumps(PROMPTS[2]))
    )
    page.goto(gateway_url, wait_until="domcontentloaded", timeout=30000)
    model_select = page.locator("#request-curl-model")
    page.wait_for_function(
        "Array.from(document.querySelector('#request-curl-model').options)"
        f".some((option) => option.value === {json.dumps(MODEL_ID)})",
        timeout=15000,
    )
    model_select.select_option(MODEL_ID)
    stream_toggle = page.locator("#request-curl-stream")
    if not stream_toggle.is_checked():
        stream_toggle.check()
    verify(context, "dashboard model ID", model_select.input_value() == MODEL_ID,
           f"expected {MODEL_ID}, got {model_select.input_value()}")

    def generate_example(prompt, scenario_number):
        page.locator("#request-curl-message").fill(prompt)
        page.locator("#request-curl-generate").click()
        page.wait_for_function(
            "() => !document.querySelector('#request-curl-result').hidden "
            "&& document.querySelector('#request-curl-run').disabled === false",
            timeout=15000,
        )
        verify(context, f"scenario {scenario_number} example generated",
               page.locator("#request-curl-result").is_visible(),
               page.locator("#request-curl-status").inner_text())
        assert_request_count(context, scenario_number - 1, f"scenario {scenario_number} example generation")
        verify(context, f"no browser chat request after scenario {scenario_number} example generation",
               len(context["browser_events"]["chat_requests"]) == scenario_number - 1,
               f"found {len(context['browser_events']['chat_requests'])}")

    generate_example(PROMPTS[0], 1)
    page.locator("#request-curl-run").click()
    wait_for_event(context["gates"]["first_chunk"], "first partial SSE chunk")
    wait_for_request_count(context, 1)
    page.wait_for_function(
        "() => document.querySelector('#request-curl-response-code code')?.textContent === 'held partial '",
        timeout=10000,
    )
    first_response_status = page.locator("#request-curl-response-status").inner_text()
    verify(context, "first stream is visibly pending",
           first_response_status == "正在向当前网关发送真实请求…",
           first_response_status)
    page.screenshot(path=str(output_dir / "partial-stream.png"))
    assert_request_count(context, 1, "first streaming response")
    context["gates"]["finish_first"].set()
    page.wait_for_function(
        "() => document.querySelector('#request-curl-response-code code')?.textContent === 'held partial then completed.' "
        "&& document.querySelector('#request-curl-response-status')?.textContent === '请求成功。'",
        timeout=15000,
    )
    verify(context, "first stream completes after release",
           page.locator("#request-curl-response-code code").inner_text() == PARTIALS[0] + COMPLETION,
           page.locator("#request-curl-response-code code").inner_text())
    page.screenshot(path=str(output_dir / "completed-stream.png"))

    generate_example(PROMPTS[1], 2)
    page.locator("#request-curl-run").click()
    wait_for_event(context["gates"]["disconnected"], "second upstream disconnect")
    wait_for_request_count(context, 2)
    page.wait_for_function(
        "() => { const content = document.querySelector('#request-curl-response-code code')?.textContent || ''; "
        "const status = document.querySelector('#request-curl-response-status')?.textContent || ''; "
        "return content === 'disconnect partial ' "
        "&& (status.includes('流式响应中断') || status.includes('未收到 [DONE]')); }",
        timeout=15000,
    )
    second_response_status = page.locator("#request-curl-response-status").inner_text()
    verify(context, "disconnected stream retains partial answer",
           page.locator("#request-curl-response-code code").inner_text() == PARTIALS[1],
           page.locator("#request-curl-response-code code").inner_text())
    verify(context, "disconnected stream is marked incomplete",
           "流式响应中断" in second_response_status or "未收到 [DONE]" in second_response_status,
           second_response_status)
    page.screenshot(path=str(output_dir / "disconnected-stream.png"))
    assert_request_count(context, 2, "disconnected response")

    conversation_model = page.locator("#conversation-model")
    page.wait_for_function(
        "Array.from(document.querySelector('#conversation-model').options)"
        f".some((option) => option.value === {json.dumps(MODEL_ID)})",
        timeout=15000,
    )
    conversation_model.select_option(MODEL_ID)
    page.locator("#conversation-prompt").fill(PROMPTS[2])
    page.locator("#send-conversation").click()
    wait_for_event(context["gates"]["conversation_first_chunk"], "conversation CRLF SSE chunk")
    wait_for_request_count(context, 3)
    page.wait_for_function(
        "() => { const message = document.querySelector('#conversation-messages .conversation-message.assistant:last-of-type'); "
        "return message?.querySelector('.conversation-message-text')?.textContent === 'conversation partial ' "
        "&& message.querySelector('.conversation-message-status')?.textContent === '正在生成…'; }",
        timeout=15000,
    )
    split_observed = page.evaluate("window.__streamingTrialCrlfSplit?.observed === true")
    verify(context, "conversation stream splits the CRLF delimiter across browser reads",
           split_observed, f"split observed: {split_observed}")
    verify(context, "conversation answer appears while the upstream is still open",
           context["gates"]["conversation_first_chunk"].is_set()
           and not context["gates"]["finish_conversation"].is_set(),
           "the first answer segment is visible before the fixture releases the response")
    page.screenshot(path=str(output_dir / "conversation-partial.png"))
    assert_request_count(context, 3, "conversation partial response")
    context["gates"]["finish_conversation"].set()
    page.wait_for_function(
        "() => { const message = document.querySelector('#conversation-messages .conversation-message.assistant:last-of-type'); "
        "return message?.querySelector('.conversation-message-text')?.textContent === 'conversation partial then completed.' "
        "&& message.querySelector('.conversation-message-status')?.textContent === '已完成'; }",
        timeout=15000,
    )
    page.screenshot(path=str(output_dir / "conversation-completed.png"))

    page.wait_for_timeout(150)
    assert_request_count(context, 3, "all scenarios")
    verify(context, "browser generates exactly two examples",
           len(context["browser_events"]["example_requests"]) == 2,
           f"found {len(context['browser_events']['example_requests'])}")
    browser_requests = context["browser_events"]["chat_requests"]
    verify(context, "browser sends exactly three chat requests", len(browser_requests) == 3,
           f"found {len(browser_requests)}")
    expected_order = [
        ("/dashboard/api/request-curl", PROMPTS[0]),
        ("/v1/chat/completions", PROMPTS[0]),
        ("/dashboard/api/request-curl", PROMPTS[1]),
        ("/v1/chat/completions", PROMPTS[1]),
        ("/v1/chat/completions", PROMPTS[2]),
    ]
    observed_order = []
    for event in context["browser_events"]["request_order"]:
        user_messages = [message.get("content") for message in event["body"].get("messages", []) if message.get("role") == "user"]
        observed_order.append((event["path"], user_messages[-1] if user_messages else None))
    verify(context, "browser request order matches generate/run scenarios",
           observed_order == expected_order, json.dumps(observed_order, ensure_ascii=False))
    for index, body in enumerate(browser_requests):
        verify(context, f"browser request {index + 1} uses trial model",
               body.get("model") == MODEL_ID, json.dumps(body, ensure_ascii=False))
        verify(context, f"browser request {index + 1} is streaming",
               body.get("stream") is True, json.dumps(body, ensure_ascii=False))
        user_messages = [message.get("content") for message in body.get("messages", []) if message.get("role") == "user"]
        verify(context, f"browser request {index + 1} matches scenario order",
               bool(user_messages) and user_messages[-1] == PROMPTS[index], json.dumps(user_messages, ensure_ascii=False))
    with context["history_lock"]:
        requests = list(context["upstream_requests"])
    verify(context, "upstream receives exactly three chat requests", len(requests) == 3,
           f"found {len(requests)}")
    for index, request in enumerate(requests):
        verify(context, f"upstream request {index + 1} is the expected model and stream",
               request.get("path") == "/v1/chat/completions"
               and request.get("model") == UPSTREAM_MODEL and request.get("stream") is True,
               json.dumps(request, ensure_ascii=False))
        user_messages = [message.get("content") for message in request.get("messages", []) if message.get("role") == "user"]
        verify(context, f"upstream request {index + 1} matches scenario order",
               bool(user_messages) and user_messages[-1] == PROMPTS[index], json.dumps(user_messages, ensure_ascii=False))
    verify(context, "browser has no uncaught JavaScript errors",
           not context["browser_events"]["page_errors"], json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
    verify(context, "browser has no console errors",
           not context["browser_events"]["console_errors"], json.dumps(context["browser_events"]["console_errors"], ensure_ascii=False))
    verify(context, "browser has no HTTP 5xx responses",
           not context["browser_events"]["http_5xx"], json.dumps(context["browser_events"]["http_5xx"], ensure_ascii=False))
    context["validation"]["status"] = "passed"


def run_smoke(context, output_dir):
    script_path = Path(__file__).resolve()
    repo_root = script_path.parent.parent
    gateway_port, provider_port = available_ports(2)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    config_path = output_dir / "gateway.yaml"
    context["validation"].update({"gateway_url": gateway_url, "config_path": str(config_path)})

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    context["validation"]["build_output"] = build_output
    if build.returncode != 0:
        raise RuntimeError(f"Gateway build failed with exit code {build.returncode}:\n{build_output}")
    verify(context, "gateway build", gateway_binary.is_file(), str(gateway_binary))

    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: {PROVIDER}
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: local-streaming-trial-key
    models:
      - alias: {ALIAS}
        model: {UPSTREAM_MODEL}
''',
        encoding="utf-8",
    )
    context["provider_server"] = make_provider_server(
        provider_port, context["upstream_requests"], context["history_lock"], context["gates"]
    )
    provider_thread = threading.Thread(target=context["provider_server"].serve_forever, daemon=True)
    provider_thread.start()
    context["provider_thread"] = provider_thread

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
        "browser_events": {
            "request_order": [],
            "example_requests": [],
            "chat_requests": [],
            "page_errors": [],
            "console_errors": [],
            "http_5xx": [],
        },
        "upstream_requests": [],
        "history_lock": threading.Lock(),
        "gates": {
            "first_chunk": threading.Event(),
            "finish_first": threading.Event(),
            "disconnected": threading.Event(),
            "conversation_first_chunk": threading.Event(),
            "finish_conversation": threading.Event(),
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
        failure = traceback.format_exc()
        context["validation"]["status"] = "failed"
        context["validation"]["failure"] = failure
        exit_code = 1
    finally:
        for gate_name in ("finish_first", "finish_conversation"):
            context["gates"][gate_name].set()
        cleanup_errors = []
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.screenshot(path=str(output_dir / "streaming-trial-final.png"))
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
            failure = (failure + "\n" if failure else "") + "\n".join(cleanup_errors)
            exit_code = 1

        with context["history_lock"]:
            upstream_requests = list(context["upstream_requests"])
        write_json(output_dir / "browser-events.json", context["browser_events"])
        write_json(output_dir / "upstream-requests.json", upstream_requests)
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            failure_path.write_text(failure or "Streaming trial browser smoke failed.\n", encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    print(f"Streaming trial browser smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Streaming trial browser smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
