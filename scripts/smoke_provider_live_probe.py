#!/usr/bin/env python3
"""Exercise the provider live-probe dashboard against a local fixture."""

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
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import URLError
from urllib.parse import urlparse
from urllib.request import urlopen


ROOT = Path(__file__).resolve().parents[1]
PROVIDER = "provider-live-probe-smoke"
REGULAR_ALIAS = "live-probe-regular"
STREAM_ALIAS = "live-probe-stream"
FAILURE_ALIAS = "live-probe-failure"
REGULAR_MODEL = "fixture-live-probe-regular"
STREAM_MODEL = "fixture-live-probe-stream"
FAILURE_MODEL = "fixture-live-probe-failure"
API_KEY = "local-provider-live-probe-smoke-key"
REGULAR_MESSAGE = "Regular provider probe smoke request."
STREAM_MESSAGE = "Streaming provider probe smoke request."
FAILURE_MESSAGE = "Failed provider probe smoke request."
REGULAR_ANSWER = "Local regular probe succeeded."
STREAM_FIRST_CHUNK = "The stream is arriving"
STREAM_FINAL_CHUNK = ". The local response is complete."
FAILURE_DETAIL = f"fixture rejected request with credential {API_KEY}"
FAILURE_ERROR = "upstream returned HTTP 503: fixture rejected request with credential [redacted]"
FAILURE_VISIBLE_ERROR = f"探测失败：{FAILURE_ERROR}"


def artifact_directory():
    configured = os.environ.get("PROVIDER_LIVE_PROBE_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(
            prefix="provider-live-probe-smoke-",
            dir=os.environ.get("TMPDIR") or None,
        )
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def redact_sensitive(value):
    if isinstance(value, str):
        return value.replace(API_KEY, "[redacted]")
    if isinstance(value, list):
        return [redact_sensitive(item) for item in value]
    if isinstance(value, tuple):
        return [redact_sensitive(item) for item in value]
    if isinstance(value, dict):
        return {redact_sensitive(key): redact_sensitive(item) for key, item in value.items()}
    return value


def contains_secret(value):
    if isinstance(value, str):
        return API_KEY in value
    if isinstance(value, dict):
        return any(contains_secret(key) or contains_secret(item) for key, item in value.items())
    if isinstance(value, (list, tuple)):
        return any(contains_secret(item) for item in value)
    return False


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
    check = {"name": name, "passed": bool(condition), "detail": str(detail)}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def add_final_check(context, name, condition, detail):
    context["validation"]["checks"].append({
        "name": name,
        "passed": bool(condition),
        "detail": str(detail),
    })
    if not condition:
        context["validation"]["status"] = "failed"
        context["validation"].setdefault("failure", f"{name}: {detail}")


def wait_for_gateway(process, gateway_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            read_json_url(f"{gateway_url}/dashboard/api/provider-live-probe/models", timeout=1)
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
                self.respond(200, b"ok", "text/plain; charset=utf-8")
                return
            self.respond(404, b'{"error":{"message":"fixture path not found"}}')

        def do_POST(self):
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                body = {}

            model = body.get("model") if isinstance(body, dict) else None
            messages = body.get("messages", []) if isinstance(body, dict) else []
            message = ""
            if isinstance(messages, list) and messages and isinstance(messages[0], dict):
                message = messages[0].get("content", "")
            request = {
                "method": self.command,
                "path": self.path,
                "received_at": datetime.now(timezone.utc).isoformat(timespec="milliseconds"),
                "model": model,
                "message": message,
                "stream": body.get("stream") if isinstance(body, dict) else None,
                "authorization_present": bool(self.headers.get("Authorization")),
                "authorization_matches_expected": (
                    self.headers.get("Authorization") == f"Bearer {API_KEY}"
                ),
            }
            with history_lock:
                request["number"] = len(history) + 1
                history.append(request)

            if self.path != "/v1/chat/completions":
                request["response_status"] = 404
                self.respond(404, b'{"error":{"message":"fixture path not found"}}')
                return
            if model == REGULAR_MODEL:
                response = {
                    "id": "fixture-completion",
                    "object": "chat.completion",
                    "choices": [{
                        "index": 0,
                        "message": {"role": "assistant", "content": REGULAR_ANSWER},
                        "finish_reason": "stop",
                    }],
                }
                request["response_status"] = 200
                self.respond(200, json.dumps(response).encode("utf-8"))
                return
            if model == STREAM_MODEL:
                request["response_status"] = 200
                self.stream_response()
                return
            if model == FAILURE_MODEL:
                response = {"error": {"message": FAILURE_DETAIL}}
                request["response_status"] = 503
                self.respond(503, json.dumps(response).encode("utf-8"))
                return
            request["response_status"] = 400
            self.respond(400, b'{"error":{"message":"unknown fixture model"}}')

        def stream_response(self):
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            try:
                self.write_chunk(STREAM_FIRST_CHUNK)
                gates["first_stream_chunk_sent"].set()
                if not gates["finish_stream"].wait(timeout=30):
                    return
                self.write_chunk(STREAM_FINAL_CHUNK)
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()
            except (BrokenPipeError, ConnectionResetError, OSError):
                return

        def write_chunk(self, content):
            chunk = {
                "id": "fixture-completion",
                "object": "chat.completion.chunk",
                "choices": [{"index": 0, "delta": {"content": content}, "finish_reason": None}],
            }
            frame = f"data: {json.dumps(chunk, ensure_ascii=False, separators=(',', ':'))}\n\n"
            self.wfile.write(frame.encode("utf-8"))
            self.wfile.flush()

        def respond(self, status, body, content_type="application/json; charset=utf-8"):
            self.send_response(status)
            self.send_header("Content-Type", content_type)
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


def browser_request_has_secret(request):
    try:
        headers = request.all_headers()
    except Exception:
        headers = {}
    parts = [request.url, request.post_data or "", json.dumps(headers, ensure_ascii=False)]
    return any(API_KEY in part for part in parts)


def launch_browser(context, gateway_url):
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

    tracked_paths = {
        "/dashboard/api/provider-live-probe/models",
        "/dashboard/api/provider-live-probe",
    }

    def record_request(request):
        path = urlparse(request.url).path
        if path not in tracked_paths:
            return
        body = None
        raw_body = request.post_data
        if raw_body:
            try:
                body = json.loads(raw_body)
            except json.JSONDecodeError:
                body = {"unparseable_body": True}
        context["browser_events"]["requests"].append({
            "method": request.method,
            "path": path,
            "body": body,
            "fixture_secret_present": browser_request_has_secret(request),
        })

    def record_response(response):
        path = urlparse(response.url).path
        if path in tracked_paths:
            context["browser_events"]["responses"].append({"path": path, "status": response.status})

    def record_failed_request(request):
        path = urlparse(request.url).path
        if path in tracked_paths:
            context["browser_events"]["failed_requests"].append({
                "method": request.method,
                "path": path,
                "failure": request.failure,
            })

    page.on("request", record_request)
    page.on("response", record_response)
    page.on("requestfailed", record_failed_request)
    page.goto(f"{gateway_url}/#provider-live-probe", wait_until="domcontentloaded", timeout=15000)
    return page


def assert_page_excludes_secret(context, page, stage):
    body_text = page.locator("body").inner_text()
    verify(
        context,
        f"{stage} does not expose the provider API key in the page",
        API_KEY not in body_text,
        "provider API key is absent from visible page text",
    )


def save_screenshot(context, page, output_dir, name, stage):
    assert_page_excludes_secret(context, page, stage)
    page.screenshot(path=str(output_dir / name), full_page=True)


def load_models(context, page):
    page.locator("#provider-live-probe-load").click()
    page.wait_for_function(
        "document.querySelector('#provider-live-probe-provider').options.length > 1",
        timeout=10000,
    )
    provider_options = page.locator("#provider-live-probe-provider option").evaluate_all(
        "options => options.map(option => option.value).filter(Boolean)"
    )
    verify(context, "model loader lists the configured provider", provider_options == [PROVIDER], str(provider_options))

    page.locator("#provider-live-probe-provider").select_option(PROVIDER)
    model_options = page.locator("#provider-live-probe-model option").evaluate_all(
        "options => options.map(option => option.value).filter(Boolean)"
    )
    expected_aliases = [REGULAR_ALIAS, STREAM_ALIAS, FAILURE_ALIAS]
    verify(
        context,
        "model loader lists all configured provider aliases",
        model_options == expected_aliases,
        str(model_options),
    )


def select_probe(page, alias, mode, message):
    page.locator("#provider-live-probe-model").select_option(alias)
    page.locator("#provider-live-probe-mode").select_option(mode)
    page.locator("#provider-live-probe-message").fill(message)
    if page.locator("#provider-live-probe-send").is_disabled():
        raise AssertionError(f"probe submit should be enabled for {alias} in {mode} mode")


def run_regular_success(context, page, output_dir):
    select_probe(page, REGULAR_ALIAS, "regular", REGULAR_MESSAGE)
    page.locator("#provider-live-probe-send").click()
    page.wait_for_function(
        "document.querySelector('#provider-live-probe-response').textContent === "
        f"{json.dumps(REGULAR_ANSWER)} "
        "&& document.querySelector('#provider-live-probe-status').textContent === '探测完成。'",
        timeout=15000,
    )
    meta = page.locator("#provider-live-probe-meta").inner_text()
    verify(context, "regular probe displays the fixture answer", page.locator("#provider-live-probe-response").inner_text() == REGULAR_ANSWER, REGULAR_ANSWER)
    verify(context, "regular probe displays upstream status and elapsed time", "普通" in meta and "上游状态 200" in meta and "耗时" in meta, meta)
    verify(context, "regular probe has no visible error", page.locator("#provider-live-probe-error").is_hidden(), "error panel is hidden")
    save_screenshot(context, page, output_dir, "regular-success.png", "regular success")


def run_streaming_probe(context, page, output_dir):
    select_probe(page, STREAM_ALIAS, "stream", STREAM_MESSAGE)
    page.locator("#provider-live-probe-send").click()
    if not context["gates"]["first_stream_chunk_sent"].wait(timeout=15):
        raise TimeoutError("fixture did not send the first streaming chunk")
    page.wait_for_function(
        "document.querySelector('#provider-live-probe-response').textContent === "
        f"{json.dumps(STREAM_FIRST_CHUNK)}",
        timeout=10000,
    )
    verify(
        context,
        "first stream chunk is visible before the upstream releases the rest",
        page.locator("#provider-live-probe-response").inner_text() == STREAM_FIRST_CHUNK
        and not context["gates"]["finish_stream"].is_set(),
        "the first chunk is displayed while the fixture gate remains closed",
    )
    verify(
        context,
        "stream remains in progress while the fixture gate is closed",
        page.locator("#provider-live-probe-status").inner_text() == "正在调用真实上游，请稍候…",
        page.locator("#provider-live-probe-status").inner_text(),
    )
    save_screenshot(context, page, output_dir, "streaming-partial.png", "partial streaming response")

    context["gates"]["finish_stream"].set()
    expected = STREAM_FIRST_CHUNK + STREAM_FINAL_CHUNK
    page.wait_for_function(
        "document.querySelector('#provider-live-probe-response').textContent === "
        f"{json.dumps(expected)} "
        "&& document.querySelector('#provider-live-probe-status').textContent === '探测完成。'",
        timeout=15000,
    )
    meta = page.locator("#provider-live-probe-meta").inner_text()
    verify(context, "streaming probe appends the final chunk", page.locator("#provider-live-probe-response").inner_text() == expected, expected)
    verify(context, "streaming probe displays upstream status and elapsed time", "流式" in meta and "上游状态 200" in meta and "耗时" in meta, meta)
    verify(context, "streaming probe has no visible error", page.locator("#provider-live-probe-error").is_hidden(), "error panel is hidden")
    save_screenshot(context, page, output_dir, "streaming-complete.png", "completed streaming response")


def run_upstream_failure(context, page, output_dir):
    select_probe(page, FAILURE_ALIAS, "regular", FAILURE_MESSAGE)
    page.locator("#provider-live-probe-send").click()
    page.wait_for_function(
        "!document.querySelector('#provider-live-probe-error').hidden "
        "&& document.querySelector('#provider-live-probe-error').textContent.length > 0",
        timeout=15000,
    )
    visible_error = page.locator("#provider-live-probe-error").inner_text()
    visible_status = page.locator("#provider-live-probe-status").inner_text()
    verify(context, "upstream failure is displayed to the user", visible_error == FAILURE_VISIBLE_ERROR, visible_error)
    verify(context, "upstream failure status reflects the visible error", visible_status == FAILURE_VISIBLE_ERROR, visible_status)
    verify(context, "upstream failure response does not reveal the provider API key", API_KEY not in visible_error and API_KEY not in visible_status, "provider API key is redacted from the failure")
    verify(context, "upstream failure does not replace the successful response with content", page.locator("#provider-live-probe-response").inner_text() == "", "response body is empty for failed upstream call")
    save_screenshot(context, page, output_dir, "upstream-failure.png", "upstream failure")


def browser_probe_requests(context):
    return [
        request for request in context["browser_events"]["requests"]
        if request["path"] == "/dashboard/api/provider-live-probe"
    ]


def validate_fixture_history(context):
    history = context["upstream_requests"]
    expected = [
        (REGULAR_MODEL, REGULAR_MESSAGE, False, 200),
        (STREAM_MODEL, STREAM_MESSAGE, True, 200),
        (FAILURE_MODEL, FAILURE_MESSAGE, False, 503),
    ]
    verify(context, "fixture receives exactly three manually submitted probe requests", len(history) == len(expected), f"received {len(history)} request(s)")
    for index, (model, message, stream, status) in enumerate(expected):
        entry = history[index] if index < len(history) else {}
        verify(context, f"fixture request {index + 1} uses the chat completion endpoint", entry.get("path") == "/v1/chat/completions", str(entry.get("path")))
        verify(context, f"fixture request {index + 1} maps to the configured upstream model", entry.get("model") == model, str(entry.get("model")))
        verify(context, f"fixture request {index + 1} preserves the message and stream mode", entry.get("message") == message and entry.get("stream") is stream, json.dumps({"message": entry.get("message"), "stream": entry.get("stream")}, ensure_ascii=False))
        verify(context, f"fixture request {index + 1} uses the server-side provider credential", entry.get("authorization_matches_expected") is True, "Authorization matches configured fixture credential")
        verify(context, f"fixture request {index + 1} returns the expected upstream status", entry.get("response_status") == status, str(entry.get("response_status")))


def validate_browser_events(context):
    requests = context["browser_events"]["requests"]
    post_requests = browser_probe_requests(context)
    expected = [
        (REGULAR_ALIAS, REGULAR_MESSAGE, False),
        (STREAM_ALIAS, STREAM_MESSAGE, True),
        (FAILURE_ALIAS, FAILURE_MESSAGE, False),
    ]
    verify(context, "browser loads models through the provider live-probe page", any(
        item["method"] == "GET" and item["path"] == "/dashboard/api/provider-live-probe/models"
        for item in requests
    ), json.dumps(requests, ensure_ascii=False))
    verify(context, "browser submits exactly three probe requests", len(post_requests) == 3, f"browser submitted {len(post_requests)} probe request(s)")
    for index, (alias, message, stream) in enumerate(expected):
        entry = post_requests[index] if index < len(post_requests) else {}
        body = entry.get("body") if isinstance(entry.get("body"), dict) else {}
        verify(context, f"browser request {index + 1} selects the expected provider and alias", body.get("provider") == PROVIDER and body.get("model") == alias, json.dumps({"provider": body.get("provider"), "model": body.get("model")}, ensure_ascii=False))
        verify(context, f"browser request {index + 1} sends the expected message and mode", body.get("message") == message and body.get("stream") is stream, json.dumps({"message": body.get("message"), "stream": body.get("stream")}, ensure_ascii=False))
        verify(context, f"browser request {index + 1} does not include the provider credential", entry.get("fixture_secret_present") is False, "credential absent from browser URL, headers, and request body")
    verify(context, "browser receives successful dashboard HTTP responses", all(
        response["status"] == 200 for response in context["browser_events"]["responses"]
    ), json.dumps(context["browser_events"]["responses"], ensure_ascii=False))
    verify(context, "browser has no failed dashboard requests", not context["browser_events"]["failed_requests"], json.dumps(context["browser_events"]["failed_requests"], ensure_ascii=False))
    verify(context, "browser has no uncaught JavaScript errors", not context["browser_events"]["page_errors"], json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
    verify(context, "browser has no console errors", not context["browser_events"]["console_errors"], json.dumps(context["browser_events"]["console_errors"], ensure_ascii=False))


def run_smoke(context, output_dir, runtime_dir):
    gateway_port, provider_port = available_ports(2)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = runtime_dir / "llm-router"
    config_path = runtime_dir / "gateway.yaml"
    gateway_log_path = runtime_dir / "gateway.log"
    context["gateway_log_path"] = gateway_log_path
    context["validation"]["gateway_url"] = gateway_url

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    context["validation"]["build_output"] = build_output
    if build.returncode != 0:
        raise RuntimeError(f"Gateway build failed with exit code {build.returncode}:\n{build_output}")
    verify(context, "gateway build", gateway_binary.is_file(), "temporary gateway binary was created")

    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: {PROVIDER}
    base_url: "http://127.0.0.1:{provider_port}/v1"
    api_key: "{API_KEY}"
    models:
      - alias: {REGULAR_ALIAS}
        model: {REGULAR_MODEL}
      - alias: {STREAM_ALIAS}
        model: {STREAM_MODEL}
      - alias: {FAILURE_ALIAS}
        model: {FAILURE_MODEL}
''',
        encoding="utf-8",
    )

    context["gates"] = {
        "first_stream_chunk_sent": threading.Event(),
        "finish_stream": threading.Event(),
    }
    provider = make_provider_server(provider_port, context["upstream_requests"], context["history_lock"], context["gates"])
    context["providers"].append(provider)
    provider_thread = threading.Thread(target=provider.serve_forever, daemon=True)
    provider_thread.start()
    context["provider_threads"].append(provider_thread)

    with gateway_log_path.open("w", encoding="utf-8") as log_file:
        context["gateway"] = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=ROOT,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    wait_for_gateway(context["gateway"], gateway_url)
    page = launch_browser(context, gateway_url)
    load_models(context, page)
    run_regular_success(context, page, output_dir)
    run_streaming_probe(context, page, output_dir)
    run_upstream_failure(context, page, output_dir)

    with context["history_lock"]:
        context["upstream_requests"] = list(context["upstream_requests"])
    validate_fixture_history(context)
    validate_browser_events(context)
    context["validation"]["status"] = "passed"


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


def finish_context(context, output_dir):
    cleanup_errors = []
    gates = context.get("gates") or {}
    if "finish_stream" in gates:
        gates["finish_stream"].set()
    page = context.get("page")
    if page is not None:
        try:
            if not page.is_closed() and not any(output_dir.glob("*.png")):
                save_screenshot(context, page, output_dir, "provider-live-probe-final.png", "final page")
        except Exception as error:
            cleanup_errors.append(f"Could not capture browser screenshot: {error}")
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
    for server in context["providers"]:
        try:
            server.shutdown()
            server.server_close()
        except Exception as error:
            cleanup_errors.append(f"Could not stop fixture provider: {error}")
    for thread in context["provider_threads"]:
        thread.join(timeout=5)

    gateway_log_path = context.get("gateway_log_path")
    if gateway_log_path and gateway_log_path.exists():
        raw_log = gateway_log_path.read_text(encoding="utf-8", errors="replace")
        add_final_check(context, "saved gateway log is free of provider credentials", not contains_secret(raw_log), "credential does not appear in the raw gateway log")
        (output_dir / "gateway.log").write_text(redact_sensitive(raw_log), encoding="utf-8")
    else:
        (output_dir / "gateway.log").write_text("<gateway log unavailable>\n", encoding="utf-8")

    with context["history_lock"]:
        if not context["upstream_requests"]:
            context["upstream_requests"] = list(context["upstream_requests"])
    add_final_check(
        context,
        "saved browser events are free of provider credentials",
        not contains_secret(context["browser_events"]),
        "credential does not appear in captured browser events",
    )
    add_final_check(
        context,
        "saved upstream history is free of provider credentials",
        not contains_secret(context["upstream_requests"]),
        "history records credential matching without storing its value",
    )

    if cleanup_errors:
        context["validation"]["status"] = "failed"
        prior_failure = context["validation"].get("failure", "")
        context["validation"]["failure"] = "\n".join(part for part in [prior_failure, *cleanup_errors] if part)
    if context["validation"]["status"] == "passed" and any(
        not check["passed"] for check in context["validation"]["checks"]
    ):
        context["validation"]["status"] = "failed"
    exit_code = 0 if context["validation"]["status"] == "passed" else 1
    safe_events = redact_sensitive(context["browser_events"])
    safe_history = redact_sensitive(context["upstream_requests"])
    write_json(output_dir / "browser-events.json", safe_events)
    write_json(output_dir / "upstream-requests.json", safe_history)
    write_json(output_dir / "validation.json", redact_sensitive(context["validation"]))
    (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
    if exit_code:
        failure = context["validation"].get("failure") or "Provider live-probe browser smoke failed."
        (output_dir / "failure.log").write_text(redact_sensitive(failure) + "\n", encoding="utf-8")
    else:
        failure_path = output_dir / "failure.log"
        if failure_path.exists():
            failure_path.unlink()
    return exit_code


def main():
    output_dir = artifact_directory()
    runtime = tempfile.TemporaryDirectory(prefix="provider-live-probe-runtime-")
    context = {
        "validation": {"status": "running", "checks": []},
        "browser_events": {
            "requests": [],
            "responses": [],
            "failed_requests": [],
            "console_errors": [],
            "page_errors": [],
        },
        "upstream_requests": [],
        "history_lock": threading.Lock(),
        "providers": [],
        "provider_threads": [],
        "gateway": None,
        "gateway_log_path": None,
        "playwright": None,
        "browser": None,
        "page": None,
        "gates": {},
    }
    try:
        run_smoke(context, output_dir, Path(runtime.name))
    except BaseException:
        context["validation"]["status"] = "failed"
        context["validation"]["failure"] = traceback.format_exc()
    exit_code = finish_context(context, output_dir)
    runtime.cleanup()
    print(f"Provider live-probe browser smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(redact_sensitive(context["validation"].get("failure", "Provider live-probe browser smoke failed.")), file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
