#!/usr/bin/env python3
"""Verify the dashboard recovers from an upstream error into a live stream.

The local fixture provides protocol responses only; this smoke test does not
evaluate model quality.
"""

from copy import deepcopy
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


PROVIDER = "ci-recovery-fixture"
MODEL_ALIAS = "ci-recovery-chat"
UPSTREAM_MODEL = "fixture-ci-recovery-chat"
UPSTREAM_API_KEY = "local-router-streaming-ci-recovery-key"
PROMPT = "请逐步回答这个测试问题。"
UPSTREAM_ERROR = "上游暂时不可用，请稍后重试。"
PARTIAL_RESPONSE = "这是逐步生成的回答"
FINAL_RESPONSE = "，现在已经完成。"


def artifact_directory():
    temp_root = Path(os.environ.get("TMPDIR") or tempfile.gettempdir()).expanduser().resolve()
    configured = os.environ.get("ROUTER_STREAMING_CI_RECOVERY_ARTIFACT_DIR")
    if configured:
        directory = Path(configured).expanduser().resolve()
        try:
            directory.relative_to(temp_root)
        except ValueError as error:
            raise ValueError(f"Artifact directory must be under TMPDIR ({temp_root})") from error
    else:
        directory = Path(tempfile.mkdtemp(prefix="router-streaming-ci-recovery-", dir=temp_root))
    directory.mkdir(parents=True, exist_ok=True)
    return directory


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def available_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as reservation:
        reservation.bind(("127.0.0.1", 0))
        return reservation.getsockname()[1]


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": detail}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def read_json_url(url, timeout=5):
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} returned HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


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


def make_provider_server(requests, request_lock, gates):
    class ProviderHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def do_POST(self):
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                body = {}
            model = body.get("model") if isinstance(body, dict) else None
            messages = body.get("messages") if isinstance(body, dict) else None
            request = {
                "path": self.path,
                "model": model,
                "stream": body.get("stream") if isinstance(body, dict) else None,
                "prompt_matches_expected": messages == [{"role": "user", "content": PROMPT}],
                "upstream_auth_matches_expected": (
                    self.headers.get("Authorization") == f"Bearer {UPSTREAM_API_KEY}"
                ),
            }
            with request_lock:
                request["number"] = len(requests) + 1
                request["response_status"] = 503 if request["number"] == 1 else 200
                if request["number"] == 1:
                    request["error_message"] = UPSTREAM_ERROR
                requests.append(request)

            if self.path != "/v1/chat/completions":
                self.respond(404, {"error": {"message": "fixture path not found"}})
                return
            if request["number"] == 1:
                self.respond(503, {"error": {"message": UPSTREAM_ERROR}})
                return

            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            try:
                self.write_sse({"choices": [{"delta": {"content": PARTIAL_RESPONSE}}]})
                gates["partial_sent"].set()
                if not gates["finish_stream"].wait(timeout=30):
                    raise TimeoutError("Timed out waiting for the browser to observe the partial response")
                self.write_sse({"choices": [{"delta": {"content": FINAL_RESPONSE}}]})
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()
            except (BrokenPipeError, ConnectionResetError, OSError):
                pass

        def write_sse(self, value):
            frame = f"data: {json.dumps(value, ensure_ascii=False, separators=(',', ':'))}\n\n".encode("utf-8")
            self.wfile.write(frame)
            self.wfile.flush()

        def respond(self, status, value):
            payload = json.dumps(value, ensure_ascii=False).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(payload)))
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            try:
                self.wfile.write(payload)
            except (BrokenPipeError, ConnectionResetError):
                pass

        def log_message(self, *_args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", 0), ProviderHandler)
    server.daemon_threads = True
    return server


def run_browser_scenario(context, gateway_url, output_dir):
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
    page.on("console", lambda message: context["browser_events"]["console_errors"].append(message.text)
            if message.type == "error" else None)

    def record_request(request):
        path = urlparse(request.url).path
        if path not in {"/v1/models", "/v1/chat/completions"}:
            return
        raw_body = request.post_data
        try:
            body = json.loads(raw_body) if raw_body else None
        except json.JSONDecodeError:
            body = {}
        try:
            headers = request.all_headers()
        except Exception:
            headers = {}
        context["browser_events"]["requests"].append({
            "path": path,
            "method": request.method,
            "model": body.get("model") if isinstance(body, dict) else None,
            "stream": body.get("stream") if isinstance(body, dict) else None,
            "prompt_matches_expected": (
                body.get("messages") == [{"role": "user", "content": PROMPT}]
                if isinstance(body, dict) else None
            ),
            "trial_diagnostics_requested": headers.get("x-gateway-trial-diagnostics") == "1",
        })

    page.on("request", record_request)
    page.on("response", lambda response: context["browser_events"]["responses"].append({
        "path": urlparse(response.url).path,
        "status": response.status,
    }) if urlparse(response.url).path in {"/v1/models", "/v1/chat/completions"} else None)
    page.goto(gateway_url, wait_until="domcontentloaded", timeout=30000)

    model_select = page.locator('[data-testid="console-chat-model"]')
    page.locator("#connection-check-load").click()
    page.wait_for_function(
        "Array.from(document.querySelector('[data-testid=\\\"console-chat-model\\\"]').options)"
        f".some((option) => option.value === {json.dumps(MODEL_ALIAS)})",
        timeout=15000,
    )
    verify(context, "dashboard loads the configured fixture model",
           model_select.input_value() == MODEL_ALIAS, model_select.input_value())

    model_select.select_option(MODEL_ALIAS)
    prompt = page.locator('[data-testid="console-chat-input"]')
    prompt.fill(PROMPT)
    page.locator('[data-testid="console-chat-send"]').click()

    error = page.locator('[data-testid="console-chat-error"]')
    incomplete = page.locator('[data-testid="console-chat-incomplete"]')
    retry = page.locator('[data-testid="console-chat-retry"]')
    assistant = page.locator('[data-testid="console-chat-message-assistant"]')
    route_details = page.locator("#connection-check-route-details")
    page.wait_for_function(
        "(() => { const error = document.querySelector('[data-testid=\\\"console-chat-error\\\"]'); "
        "const status = document.querySelector('#connection-check-status'); "
        "return !error.hidden && error.textContent.includes('HTTP 503') "
        "&& status.classList.contains('error'); })()",
        timeout=15000,
    )
    visible_error = error.inner_text()
    verify(context, "Chinese UI explains the upstream HTTP failure",
           "网关或上游服务发生错误（HTTP 503）" in visible_error,
           visible_error)
    route_details.locator("summary").click()
    route_summary = route_details.locator("#connection-check-route-summary").inner_text()
    route_attempts = route_details.locator("#connection-check-route-attempts").text_content()
    verify(context, "failed request exposes its actual route attempt",
           route_details.is_visible()
           and route_details.locator("#connection-check-route-summary").is_visible()
           and route_summary == "本次请求仅尝试了 1 个上游，未尝试其他上游。"
           and MODEL_ALIAS in route_attempts
           and PROVIDER in route_attempts
           and "HTTP 503" in route_attempts,
           f"summary={route_summary!r}; attempts={route_attempts}")
    verify(context, "failed response retains the prompt and offers retry",
           page.locator('[data-testid="console-chat-message-user"]').inner_text() == PROMPT
           and retry.is_visible() and retry.is_enabled()
           and error.is_visible() and incomplete.is_visible(),
           f"retry={retry.is_visible()}, error={error.is_visible()}, incomplete={incomplete.is_visible()}")
    page.locator('[data-testid="console-chat-transcript"]').screenshot(
        path=str(output_dir / "upstream-error.png")
    )

    retry.click()
    if not context["gates"]["partial_sent"].wait(timeout=15):
        raise TimeoutError("Timed out waiting for the recovery stream's first chunk")
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(PARTIAL_RESPONSE)}",
        timeout=10000,
    )
    verify(context, "recovery stream renders a partial answer before completion",
           assistant.inner_text() == PARTIAL_RESPONSE
           and error.is_hidden() and incomplete.is_hidden(),
           f"answer={assistant.inner_text()}, error_hidden={error.is_hidden()}, "
           f"incomplete_hidden={incomplete.is_hidden()}")
    verify(context, "recovery retains route details for the successful attempt",
           route_details.is_visible()
           and MODEL_ALIAS in route_details.locator("#connection-check-route-attempts").text_content()
           and PROVIDER in route_details.locator("#connection-check-route-attempts").text_content(),
           route_details.locator("#connection-check-route-attempts").text_content())
    page.locator('[data-testid="console-chat-transcript"]').screenshot(
        path=str(output_dir / "recovery-partial.png")
    )

    context["gates"]["finish_stream"].set()
    expected_reply = PARTIAL_RESPONSE + FINAL_RESPONSE
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(expected_reply)}"
        " && /^回答完成。 本次请求总耗时：\\d+ 毫秒（发送至完成或失败）。$/"
        ".test(document.querySelector('#connection-check-status').textContent)",
        timeout=15000,
    )
    completed_status = page.locator("#connection-check-status").inner_text()
    verify(context, "recovered response finishes with exact text and a clean terminal state",
           assistant.inner_text() == expected_reply
           and completed_status.startswith("回答完成。 本次请求总耗时：")
           and completed_status.endswith(" 毫秒（发送至完成或失败）。")
           and error.is_hidden() and incomplete.is_hidden()
           and retry.is_hidden(),
           f"answer={assistant.inner_text()}, status={completed_status}, "
           f"error_hidden={error.is_hidden()}, incomplete_hidden={incomplete.is_hidden()}, "
           f"retry_hidden={retry.is_hidden()}")
    page.locator('[data-testid="console-chat-transcript"]').screenshot(
        path=str(output_dir / "recovery-completed.png")
    )

    browser_chat_requests = [
        event for event in context["browser_events"]["requests"]
        if event["path"] == "/v1/chat/completions"
    ]
    with context["request_lock"]:
        upstream_requests = list(context["upstream_requests"])
    verify(context, "manual retry sends exactly one fresh browser and upstream request",
           len(browser_chat_requests) == 2 and len(upstream_requests) == 2,
           f"browser={len(browser_chat_requests)}, upstream={len(upstream_requests)}")
    verify(context, "both requests preserve the selected model, prompt, and streaming mode",
           all(request["model"] == MODEL_ALIAS and request["stream"] is True
               and request["prompt_matches_expected"] for request in browser_chat_requests)
           and all(request["model"] == UPSTREAM_MODEL and request["stream"] is True
                   and request["prompt_matches_expected"] for request in upstream_requests),
           json.dumps({"browser": browser_chat_requests, "upstream": upstream_requests}, ensure_ascii=False))
    verify(context, "gateway authenticates upstream and receives Chinese rejection then recovery",
           all(request["upstream_auth_matches_expected"] for request in upstream_requests)
           and [request["response_status"] for request in upstream_requests] == [503, 200]
           and upstream_requests[0].get("error_message") == UPSTREAM_ERROR,
           json.dumps(upstream_requests, ensure_ascii=False))
    chat_statuses = [
        event["status"] for event in context["browser_events"]["responses"]
        if event["path"] == "/v1/chat/completions"
    ]
    verify(context, "browser observes the failed response followed by a successful stream",
           chat_statuses == [503, 200], json.dumps(chat_statuses))
    verify(context, "browser has no uncaught JavaScript errors",
           not context["browser_events"]["page_errors"],
           json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
    console_errors = context["browser_events"]["console_errors"]
    expected_503_errors = [
        message for message in console_errors
        if message.startswith("Failed to load resource:") and "503" in message
    ]
    verify(context, "browser console contains only the deliberate upstream 503",
           len(console_errors) == len(expected_503_errors) == 1,
           json.dumps(console_errors, ensure_ascii=False))
    context["validation"]["status"] = "passed"


def run_smoke(context, output_dir):
    repo_root = Path(__file__).resolve().parent.parent
    gateway_port = available_port()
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
    context["validation"]["build_output"] = build_output
    if build.returncode != 0:
        raise RuntimeError(f"Gateway build failed with exit code {build.returncode}:\n{build_output}")
    verify(context, "local gateway build succeeds", gateway_binary.is_file(), str(gateway_binary))

    context["provider_server"] = make_provider_server(
        context["upstream_requests"], context["request_lock"], context["gates"]
    )
    provider_port = context["provider_server"].server_address[1]
    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: {PROVIDER}
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: {UPSTREAM_API_KEY}
    models:
      - alias: {MODEL_ALIAS}
        model: {UPSTREAM_MODEL}
''',
        encoding="utf-8",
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
    run_browser_scenario(context, gateway_url, output_dir)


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
        "request_lock": threading.Lock(),
        "gates": {"partial_sent": threading.Event(), "finish_stream": threading.Event()},
        "provider_server": None,
        "provider_thread": None,
        "gateway": None,
        "playwright": None,
        "browser": None,
        "page": None,
        "config_path": None,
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
        context["gates"]["finish_stream"].set()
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
        if context["config_path"] is not None:
            try:
                context["config_path"].unlink(missing_ok=True)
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
            failure = (failure + "\n" if failure else "") + "\n".join(cleanup_errors)
            context["validation"]["failure"] = failure
            exit_code = 1

        with context["request_lock"]:
            upstream_requests = deepcopy(context["upstream_requests"])
        write_json(output_dir / "browser-events.json", context["browser_events"])
        write_json(output_dir / "upstream-requests.json", upstream_requests)
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            failure_path.write_text(failure or "Router streaming CI recovery smoke failed.\n", encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    print(f"Router streaming CI recovery smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Router streaming CI recovery smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
