#!/usr/bin/env python3
"""Exercise request-template persistence, variable replacement, and replay in a browser."""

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
from urllib.request import urlopen


TEMPLATE_NAME = "Browser persisted request template"
MODEL_ALIAS = "template-smoke"
UPSTREAM_MODEL = "template-smoke-upstream"
CUSTOMER_NAME = '林晓 "小雨" O\'Neil\nVIP support\n备注：确认客户原始姓名。'
ORDER_ID = "ORD-81427"
ANSWER = "request template replay reached the local upstream"
EXPECTED_MESSAGES = [
    {"role": "system", "content": "You are a local order support assistant."},
    {"role": "user", "content": f"Check order {ORDER_ID} for {CUSTOMER_NAME}."},
]
EXPECTED_REQUEST = {
    "model": MODEL_ALIAS,
    "messages": EXPECTED_MESSAGES,
    "temperature": 0.41,
    "top_p": 0.83,
    "max_tokens": 58,
    "stream": False,
}


def artifact_directory():
    configured = os.environ.get("REQUEST_TEMPLATE_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="request-template-browser-smoke-")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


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


def read_json_url(url, timeout=5):
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} returned HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


def wait_for_file(path, process, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if path.exists():
            return
        if process.poll() is not None:
            raise RuntimeError(f"Local upstream exited early with status {process.returncode}")
        time.sleep(0.05)
    raise TimeoutError("Local upstream did not become ready")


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


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": detail}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def provider_server(port, history_path, ready_path):
    history_lock = threading.Lock()
    requests = []

    def persist_history():
        temporary = history_path.with_suffix(history_path.suffix + ".tmp")
        temporary.write_text(json.dumps(requests, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        temporary.replace(history_path)

    class ProviderHandler(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path == "/health":
                body = b"ok"
                self.send_response(200)
                self.send_header("Content-Type", "text/plain")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            self.send_error(404)

        def do_POST(self):
            length = int(self.headers.get("Content-Length", "0"))
            raw_body = self.rfile.read(length)
            try:
                body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
            entry = {"method": "POST", "path": self.path, "body": body}
            with history_lock:
                requests.append(entry)
                persist_history()

            response = {
                "id": "chatcmpl-template-smoke",
                "object": "chat.completion",
                "created": int(time.time()),
                "model": UPSTREAM_MODEL,
                "choices": [{
                    "index": 0,
                    "message": {"role": "assistant", "content": ANSWER},
                    "finish_reason": "stop",
                }],
                "usage": {"prompt_tokens": 12, "completion_tokens": 9, "total_tokens": 21},
            }
            encoded = json.dumps(response).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)

        def log_message(self, format_string, *args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    ready_path.write_text("ready\n", encoding="utf-8")
    server.serve_forever()


def launch_provider(context, script_path, port, history_path, ready_path, log_path):
    history_path.write_text("[]\n", encoding="utf-8")
    ready_path.unlink(missing_ok=True)
    log_file = log_path.open("w", encoding="utf-8")
    process = subprocess.Popen(
        [sys.executable, "-u", str(script_path), "--provider-server", str(port), str(history_path), str(ready_path)],
        cwd=script_path.parent.parent,
        stdout=log_file,
        stderr=subprocess.STDOUT,
    )
    log_file.close()
    context["provider"] = process
    wait_for_file(ready_path, process)
    return process


def launch_gateway(context, binary_path, config_path, gateway_url, log_path, append=False):
    mode = "a" if append else "w"
    with log_path.open(mode, encoding="utf-8") as log_file:
        process = subprocess.Popen(
            [str(binary_path), "--config", str(config_path)],
            cwd=config_path.parent,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    context["gateway"] = process
    wait_for_gateway(process, gateway_url)
    return process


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


def launch_browser(context, gateway_url):
    from playwright.sync_api import sync_playwright

    context["playwright"] = sync_playwright().start()
    context["browser"] = context["playwright"].chromium.launch(headless=True)
    page = context["browser"].new_page(viewport={"width": 1440, "height": 1000})
    context["page"] = page
    page.on("console", lambda message: context["browser_events"]["console"].append({
        "type": message.type,
        "text": message.text,
    }) if not context["gateway_restart_in_progress"] else None)
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error))
            if not context["gateway_restart_in_progress"] else None)
    page.on("response", lambda response: context["browser_events"]["http_errors"].append({
        "method": response.request.method,
        "url": response.url,
        "status": response.status,
    }) if response.status >= 500 and not context["gateway_restart_in_progress"] else None)
    page.goto(f"{gateway_url}/#request-templates", wait_until="domcontentloaded", timeout=30000)
    page.locator("#request-template-new").wait_for(state="visible", timeout=10000)
    page.wait_for_function(
        "document.querySelector('#request-template-list-status').textContent !== '正在加载请求模板…'",
        timeout=15000,
    )
    return page


def create_request_template(context, page):
    template_request = {
        "model": "{{model_alias}}",
        "messages": [
            {"role": "system", "content": "You are a local order support assistant."},
            {"role": "user", "content": "Check order {{order_id}} for {{customer_name}}."},
        ],
        "temperature": "{{temperature}}",
        "top_p": 0.83,
        "max_tokens": "{{max_tokens}}",
        "stream": "{{stream}}",
    }
    page.locator("#request-template-new").click()
    page.locator("#request-template-name").fill(TEMPLATE_NAME)
    page.locator("#request-template-json").fill(json.dumps(template_request, ensure_ascii=False, indent=2))
    page.locator("#request-template-save").click()
    page.wait_for_function(
        "document.querySelector('#request-template-status').textContent.trim() === '模板已保存。'",
        timeout=10000,
    )
    verify(context, "template saved", True, TEMPLATE_NAME)


def reload_and_replay(context, gateway_url):
    page = context["page"]
    page.reload(wait_until="domcontentloaded", timeout=30000)
    page.locator("#request-template-new").wait_for(state="visible", timeout=10000)
    page.wait_for_function(
        "Array.from(document.querySelectorAll('#request-template-list .request-template-list-item'))"
        ".some((item) => item.textContent.includes('Browser persisted request template'))",
        timeout=15000,
    )
    template_button = page.locator("#request-template-list .request-template-list-item").filter(has_text=TEMPLATE_NAME)
    template_button.click()

    variable_inputs = page.locator("[data-template-variable]")
    customer_input = page.locator('[data-template-variable="customer_name"]')
    customer_input.wait_for(state="visible", timeout=10000)
    verify(context, "all six template variables rendered", variable_inputs.count() == 6,
           str(page.locator("[data-template-variable]").count()))
    verify(context, "template load waits for variables", page.locator("#request-template-load").is_disabled(), "disabled before variable entry")
    customer_input.fill(CUSTOMER_NAME)
    verify(context, "template load waits for all variables", page.locator("#request-template-load").is_disabled(), "disabled after one variable entry")
    for variable_name, value in (
        ("model_alias", MODEL_ALIAS),
        ("temperature", "0.41"),
        ("max_tokens", "58"),
        ("stream", "false"),
        ("order_id", ORDER_ID),
    ):
        page.locator(f'[data-template-variable="{variable_name}"]').fill(value)

    page.locator("details.request-template-preview > summary").click()
    preview = page.locator("#request-template-preview")
    preview.wait_for(state="visible", timeout=10000)
    preview_request = json.loads(preview.inner_text())
    verify(context, "complete replacement preview", preview_request == EXPECTED_REQUEST,
           json.dumps(preview_request, ensure_ascii=False))
    verify(context, "template load enabled after variables", not page.locator("#request-template-load").is_disabled(), "enabled")
    page.locator("#request-template-load").click()

    replay = page.locator("#request-template-replay .request-replay-form")
    replay.wait_for(state="visible", timeout=10000)
    verify(context, "replay model", page.locator("#replay-model-template").input_value() == MODEL_ALIAS,
           page.locator("#replay-model-template").input_value())
    replay_messages = json.loads(page.locator("#replay-messages-template").input_value())
    verify(context, "replay messages", replay_messages == EXPECTED_MESSAGES,
           json.dumps(replay_messages, ensure_ascii=False))
    for field_name, expected in (("temperature", "0.41"), ("top_p", "0.83"), ("max_tokens", "58")):
        actual = page.locator(f"#replay-{field_name}-template").input_value()
        verify(context, f"replay {field_name}", actual == expected, actual)
    stream_enabled = page.locator("#request-template-replay [data-replay-field='stream']").is_checked()
    verify(context, "replay stream boolean", stream_enabled is False, str(stream_enabled))

    with page.expect_response(
        lambda response: response.request.method == "POST" and response.url.endswith("/v1/chat/completions"),
        timeout=30000,
    ) as response_info:
        replay.locator("button[type='submit']").click()
    response = response_info.value
    verify(context, "replay HTTP response", response.status == 200, str(response.status))
    page.wait_for_function(
        "document.querySelector('#request-template-replay').textContent.includes('请求完成，新记录已写入请求历史。')",
        timeout=30000,
    )
    verify(context, "replay response displayed", ANSWER in page.locator("#request-template-replay").inner_text(), ANSWER)


def validate_upstream(context, history_path):
    deadline = time.monotonic() + 10
    history = []
    while time.monotonic() < deadline:
        if history_path.exists():
            history = json.loads(history_path.read_text(encoding="utf-8"))
        if history:
            break
        time.sleep(0.1)
    context["provider_history"] = history
    posts = [entry for entry in history if entry.get("method") == "POST"]
    verify(context, "local upstream received replay", len(posts) == 1, f"received {len(posts)} POST requests")
    entry = posts[0] if posts else {}
    verify(context, "upstream request path", entry.get("path") == "/v1/chat/completions", str(entry.get("path")))
    body = entry.get("body", {})
    expected_body = {**EXPECTED_REQUEST, "model": UPSTREAM_MODEL}
    verify(context, "upstream received exact replay JSON", body == expected_body,
           json.dumps(body, ensure_ascii=False))


def validate_gateway_history(context, gateway_url):
    history = read_json_url(f"{gateway_url}/api/requests?range=all")
    requests = history.get("requests", [])
    context["gateway_requests"] = history
    verify(context, "gateway history contains replay", len(requests) == 1,
           f"recorded {len(requests)} request(s)")
    record = requests[0] if requests else {}
    verify(context, "gateway history replay model", record.get("requested_model") == MODEL_ALIAS,
           str(record.get("requested_model")))
    verify(context, "gateway history replay response", record.get("content") == ANSWER,
           str(record.get("content")))
    attempts = record.get("attempts", [])
    verify(context, "gateway history upstream route", len(attempts) == 1 and
           attempts[0].get("upstream_model") == UPSTREAM_MODEL and attempts[0].get("outcome") == "completed",
           json.dumps(attempts, ensure_ascii=False))


def run_smoke(context, output_dir):
    script_path = Path(__file__).resolve()
    repo_root = script_path.parent.parent
    gateway_port, provider_port = available_ports(2)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    history_path = output_dir / "upstream-requests.json"
    ready_path = output_dir / ".upstream-ready"
    context["provider_history_path"] = history_path
    context["validation"]["gateway_url"] = gateway_url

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

    state_root = output_dir / "gateway-state"
    state_root.mkdir(parents=True, exist_ok=True)
    state_dir = Path(tempfile.mkdtemp(prefix="run-", dir=state_root))
    context["gateway_state_dir"] = str(state_dir)
    config_path = state_dir / "gateway.yaml"
    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: local-template-smoke
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: ""
    models:
      - alias: {MODEL_ALIAS}
        model: {UPSTREAM_MODEL}

request_templates: request-templates.json
''',
        encoding="utf-8",
    )
    context["validation"]["config_path"] = str(config_path)

    context["provider"] = launch_provider(
        context, script_path, provider_port, history_path, ready_path, output_dir / "upstream.log"
    )
    gateway_log = output_dir / "gateway.log"
    launch_gateway(context, gateway_binary, config_path, gateway_url, gateway_log)

    page = launch_browser(context, gateway_url)
    create_request_template(context, page)
    saved_templates = read_json_url(f"{gateway_url}/dashboard/api/request-templates").get("templates", [])
    verify(context, "template API saved entry", any(item.get("name") == TEMPLATE_NAME for item in saved_templates),
           json.dumps([item.get("name") for item in saved_templates], ensure_ascii=False))

    first_gateway = context["gateway"]
    context["gateway_restart_in_progress"] = True
    try:
        first_exit_code = stop_process(first_gateway)
        context["validation"].setdefault("process_exit_codes", {})["gateway_before_restart"] = first_exit_code
        context["gateway"] = None
        launch_gateway(context, gateway_binary, config_path, gateway_url, gateway_log, append=True)
        context["validation"]["gateway_restarted"] = True
    finally:
        context["gateway_restart_in_progress"] = False

    reload_and_replay(context, gateway_url)
    validate_upstream(context, history_path)
    validate_gateway_history(context, gateway_url)
    context["validation"]["status"] = "passed"


def main():
    if len(sys.argv) == 5 and sys.argv[1] == "--provider-server":
        provider_server(int(sys.argv[2]), Path(sys.argv[3]), Path(sys.argv[4]))
        return 0

    output_dir = artifact_directory()
    context = {
        "validation": {"status": "running", "checks": []},
        "browser_events": {"console": [], "page_errors": [], "http_errors": []},
        "gateway_requests": {"requests": []},
        "provider_history": [],
        "gateway": None,
        "gateway_restart_in_progress": False,
        "provider": None,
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
        cleanup_errors = []
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.screenshot(path=str(output_dir / "request-template.png"), full_page=True)
            except Exception as error:
                cleanup_errors.append(f"Could not capture browser screenshot: {error}")
        for key in ("browser", "playwright"):
            resource = context.get(key)
            if resource is not None:
                try:
                    resource.close() if key == "browser" else resource.stop()
                except Exception as error:
                    cleanup_errors.append(f"Could not close {key}: {error}")
        for key, label in (("gateway", "gateway"), ("provider", "upstream")):
            try:
                return_code = stop_process(context.get(key))
                if return_code is not None:
                    context["validation"].setdefault("process_exit_codes", {})[label] = return_code
            except Exception as error:
                cleanup_errors.append(f"Could not stop {label}: {error}")
        history_path = context.get("provider_history_path")
        if history_path is not None and history_path.exists():
            try:
                context["provider_history"] = json.loads(history_path.read_text(encoding="utf-8"))
            except Exception as error:
                cleanup_errors.append(f"Could not read upstream history: {error}")
        browser_errors = context["browser_events"]
        verify_errors = browser_errors["page_errors"] or [
            event for event in browser_errors["console"] if event["type"] == "error"
        ] or browser_errors["http_errors"]
        if verify_errors:
            context["validation"]["status"] = "failed"
            failure_detail = json.dumps(browser_errors, ensure_ascii=False, indent=2)
            context["validation"]["browser_error_details"] = browser_errors
            failure = (failure + "\n" if failure else "") + f"Browser reported errors:\n{failure_detail}"
            exit_code = 1
        if cleanup_errors:
            context["validation"]["status"] = "failed"
            failure = (failure + "\n" if failure else "") + "\n".join(cleanup_errors)
            exit_code = 1
        write_json(output_dir / "browser-events.json", context["browser_events"])
        write_json(output_dir / "upstream-requests.json", context["provider_history"])
        write_json(output_dir / "gateway-requests.json", context["gateway_requests"])
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            if failure is None:
                failure = "Smoke test failed without a captured exception.\n"
            failure_path.write_text(failure, encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()
    print(f"Request-template browser smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Request-template browser smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
