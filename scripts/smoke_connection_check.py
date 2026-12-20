#!/usr/bin/env python3
"""Exercise connection checks through the gateway API and dashboard."""

import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen


SCENARIOS = {
    "connection-check-unauthorized": {"upstream_model": "fixture-unauthorized", "status": 401},
    "connection-check-rate-limited": {"upstream_model": "fixture-rate-limited", "status": 429},
    "connection-check-timeout": {"upstream_model": "fixture-timeout", "status": 200, "delay_seconds": 70},
    "connection-check-healthy": {"upstream_model": "fixture-healthy", "status": 200},
    "connection-check-fallback": {
        "upstream_model": "fixture-fallback",
        "status": 503,
        "fallback_models": ["connection-check-healthy"],
        "expected_status": 200,
    },
}
API_KEY_ENV = "CONNECTION_CHECK_FIXTURE_API_KEY"
INVALID_API_KEY_ENV = "CONNECTION_CHECK_FIXTURE_INVALID_API_KEY"
UNAUTHORIZED_MODEL = "fixture-unauthorized"
SUCCESS_CONTENT = "Local fixture connection check succeeded."
DEFAULT_PROMPT = "你好，请用三句话介绍你自己，并给我一个简单的例子。"
UI_REQUEST_TIMEOUT_SECONDS = 65


def artifact_directory(env_name="CONNECTION_CHECK_ARTIFACT_DIR", prefix="connection-check-smoke-"):
    configured = os.environ.get(env_name)
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix=prefix)
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def available_ports(count):
    reservations = []
    try:
        for _ in range(count):
            reservation = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            reservation.bind(("127.0.0.1", 0))
            reservations.append(reservation)
        return [reservation.getsockname()[1] for reservation in reservations]
    finally:
        for reservation in reservations:
            reservation.close()


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": str(detail)}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def decode_json(data):
    try:
        return json.loads(data.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError):
        return {"raw": data.decode("utf-8", errors="replace")}


def request_json(url, method="GET", payload=None, timeout=10):
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    headers = {"Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    request = Request(url, data=data, method=method, headers=headers)
    try:
        with urlopen(request, timeout=timeout) as response:
            return response.status, decode_json(response.read())
    except HTTPError as error:
        return error.code, decode_json(error.read())


def wait_for_gateway(process, base_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            status, _payload = request_json(f"{base_url}/v1/models", timeout=1)
            if status == 200:
                return
            last_error = RuntimeError(f"gateway readiness returned HTTP {status}")
        except (OSError, URLError, ValueError) as error:
            last_error = error
        time.sleep(0.1)
    raise TimeoutError(f"Gateway did not become ready: {last_error}")


def make_provider_server(port, request_history, history_lock, expected_api_key):
    scenario_by_model = {
        scenario["upstream_model"]: {"alias": alias, **scenario}
        for alias, scenario in SCENARIOS.items()
    }

    class ProviderHandler(BaseHTTPRequestHandler):
        def do_POST(self):
            body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                payload = json.loads(body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                payload = {}
            model_id = payload.get("model") if isinstance(payload, dict) else None
            messages = payload.get("messages", []) if isinstance(payload, dict) else []
            prompt = messages[0].get("content") if messages and isinstance(messages[0], dict) else None
            scenario = scenario_by_model.get(model_id)
            authorization = self.headers.get("Authorization", "")
            auth_present = bool(authorization)
            auth_matches = authorization == f"Bearer {expected_api_key}"

            if self.path != "/v1/chat/completions":
                status, response = 404, {"error": {"message": "fixture path not found"}}
            elif not auth_matches:
                status, response = 401, {"error": {"message": "fixture authorization rejected"}}
            elif scenario is None:
                status, response = 400, {"error": {"message": "fixture model not found"}}
            elif scenario["status"] == 200:
                status = 200
                response = {
                    "id": "fixture-completion",
                    "object": "chat.completion",
                    "choices": [{
                        "index": 0,
                        "message": {"role": "assistant", "content": SUCCESS_CONTENT},
                        "finish_reason": "stop",
                    }],
                    "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
                }
            else:
                status = scenario["status"]
                response = {"error": {"message": f"fixture returned HTTP {status}"}}

            with history_lock:
                request_history.append({
                    "method": self.command,
                    "path": self.path,
                    "model": model_id if isinstance(model_id, str) else None,
                    "status": status,
                    "auth_present": auth_present,
                    "auth_matches": auth_matches,
                    "default_prompt_received": prompt == DEFAULT_PROMPT,
                })
            if scenario and scenario.get("delay_seconds"):
                time.sleep(scenario["delay_seconds"])
            if status == 200 and isinstance(payload, dict) and payload.get("stream") is True:
                self.respond_stream()
            else:
                self.respond(status, response)

        def do_GET(self):
            with history_lock:
                request_history.append({
                    "method": self.command,
                    "path": self.path,
                    "model": None,
                    "status": 404,
                    "auth_present": bool(self.headers.get("Authorization")),
                    "auth_matches": self.headers.get("Authorization", "") == f"Bearer {expected_api_key}",
                })
            self.respond(404, {"error": {"message": "fixture GET routes are not used by connection checks"}})

        def respond(self, status, value):
            body = json.dumps(value).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            try:
                self.wfile.write(body)
            except (BrokenPipeError, ConnectionResetError):
                pass

        def respond_stream(self):
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Cache-Control", "no-cache")
            self.end_headers()
            chunks = ("Local fixture ", "connection check succeeded.")
            try:
                for content in chunks:
                    chunk = {
                        "id": "fixture-completion",
                        "object": "chat.completion.chunk",
                        "choices": [{"index": 0, "delta": {"content": content}, "finish_reason": None}],
                    }
                    self.wfile.write(f"data: {json.dumps(chunk)}\n\n".encode("utf-8"))
                    self.wfile.flush()
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()
            except (BrokenPipeError, ConnectionResetError):
                pass

        def log_message(self, *_args):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    return server


def model_request(alias):
    return {
        "model": alias,
        "messages": [{"role": "user", "content": "connection check"}],
        "max_tokens": 48,
        "stream": False,
    }


def model_ids(payload):
    data = payload.get("data", []) if isinstance(payload, dict) else []
    return [model.get("id") for model in data if isinstance(model, dict)]


def validate_direct_chat(context, base_url):
    results = []
    for alias, scenario in SCENARIOS.items():
        if scenario.get("delay_seconds"):
            results.append({"model": alias, "status": "tested in browser"})
            continue
        status, payload = request_json(
            f"{base_url}/v1/chat/completions",
            method="POST",
            payload=model_request(alias),
            timeout=15,
        )
        expected_status = scenario.get("expected_status", scenario["status"])
        verify(context, f"direct chat {alias} returns HTTP {expected_status}", status == expected_status, status)
        result = {"model": alias, "status": status}
        if expected_status == 200:
            choices = payload.get("choices", []) if isinstance(payload, dict) else []
            content = choices[0].get("message", {}).get("content") if choices else None
            verify(context, f"direct chat {alias} returns fixture content", content == SUCCESS_CONTENT, content)
            result["content"] = content
        else:
            error = payload.get("error", {}).get("message") if isinstance(payload, dict) else None
            expected_error = "fixture authorization rejected" if expected_status == 401 else f"fixture returned HTTP {expected_status}"
            verify(context, f"direct chat {alias} includes fixture error", error == expected_error, error)
            result["error"] = error
        results.append(result)
    write_json(context["output_dir"] / "chat-results.json", results)


def run_dashboard_smoke(context, base_url):
    try:
        from playwright.sync_api import expect, sync_playwright
    except ImportError as error:
        raise RuntimeError("Python Playwright is required for browser smoke validation") from error

    try:
        context["playwright"] = sync_playwright().start()
        context["browser"] = context["playwright"].chromium.launch(headless=True)
    except Exception as error:
        raise RuntimeError("Unable to launch Chromium for browser smoke validation") from error

    page = context["browser"].new_page(viewport={"width": 1440, "height": 1100}, device_scale_factor=1)
    context["page"] = page
    browser_requests = []
    browser_chat_requests = {}
    page_errors = []
    console_errors = []
    expected_http_console_errors = []
    server_errors = []
    def request_path(request):
        return "/" + request.url.split("/", 3)[-1].split("?", 1)[0] if "://" in request.url else request.url

    def record_browser_request(request):
        record = {"method": request.method, "path": request_path(request)}
        if request.method == "POST" and record["path"] == "/v1/chat/completions":
            try:
                payload = request.post_data_json
            except (ValueError, TypeError):
                payload = None
            messages = payload.get("messages", []) if isinstance(payload, dict) else []
            prompt = messages[0].get("content") if messages and isinstance(messages[0], dict) else None
            record.update({
                "model": payload.get("model") if isinstance(payload, dict) else None,
                "stream": payload.get("stream") if isinstance(payload, dict) else None,
                "default_prompt_received": prompt == DEFAULT_PROMPT,
                "status": None,
            })
            browser_chat_requests[id(request)] = record
        browser_requests.append(record)

    def record_browser_response(response):
        record = browser_chat_requests.get(id(response.request))
        if record is not None:
            record["status"] = response.status

    page.on("request", record_browser_request)
    page.on("response", record_browser_response)
    page.on("pageerror", lambda error: page_errors.append(str(error)))

    def record_console_message(message):
        if message.type != "error":
            return
        if message.text in {
            "Failed to load resource: the server responded with a status of 401 (Unauthorized)",
            "Failed to load resource: the server responded with a status of 429 (Too Many Requests)",
        }:
            expected_http_console_errors.append(message.text)
        else:
            console_errors.append(message.text)

    page.on("console", record_console_message)
    page.on("response", lambda response: server_errors.append({
        "method": response.request.method,
        "path": "/" + response.url.split("/", 3)[-1].split("?", 1)[0] if "://" in response.url else response.url,
        "status": response.status,
    }) if response.status >= 500 else None)
    context["browser_requests"] = browser_requests
    page.add_init_script("""
        Object.defineProperty(navigator, 'clipboard', {
            configurable: true,
            value: { writeText: async (text) => { window.__connectionCheckCopiedCurl = text; } },
        });
    """)
    page.goto(f"{base_url}/#connection-check", wait_until="domcontentloaded", timeout=30000)
    expect(page.locator("#connection-check")).to_be_visible()
    verify(
        context,
        "opening the dashboard does not send a chat completion request",
        not any(
            request["method"] == "POST" and request["path"] == "/v1/chat/completions"
            for request in browser_requests
        ),
        "no browser POST /v1/chat/completions before an explicit send",
    )
    message = page.locator("#connection-check-message")
    default_prompt = message.input_value()
    verify(
        context,
        "dashboard starts with the Chinese default prompt",
        default_prompt == DEFAULT_PROMPT,
        default_prompt,
    )

    load_button = page.locator("#connection-check-load")
    with page.expect_response(
        lambda response: response.url.endswith("/v1/models") and response.request.method == "GET",
        timeout=15000,
    ) as pending:
        load_button.click(timeout=10000)
    response = pending.value
    verify(context, "dashboard model load returns HTTP 200", response.status == 200, response.status)
    expect(page.locator("#connection-check-model option")).to_have_count(len(SCENARIOS))
    expect(page.locator("#connection-check-status")).to_contain_text("已读取")
    expect(page.locator("#connection-check-copy-curl")).to_be_hidden()

    def verify_route_details(alias, history_start):
        details = page.locator("#connection-check-route-details")
        expect(details).to_be_visible()
        is_open = details.evaluate("element => element.open")
        verify(
            context,
            f"dashboard route details {alias} are expanded",
            is_open,
            is_open,
        )
        route_note = page.locator("#connection-check-route-note").inner_text()
        verify(
            context,
            f"dashboard route details {alias} explain response-start snapshot semantics",
            "响应已开始”不代表回答已完成" in route_note,
            route_note,
        )
        rows = page.locator("#connection-check-route-attempts li")
        fixture_attempts = [
            request.copy()
            for request in context["request_history"][history_start:]
            if request["method"] == "POST"
        ]
        upstream_aliases = {
            scenario["upstream_model"]: model_alias
            for model_alias, scenario in SCENARIOS.items()
        }
        rendered = rows.evaluate_all(
            "elements => elements.map(element => ({ heading: element.querySelector('strong')?.textContent || '', "
            "outcome: element.querySelectorAll('span')[1]?.textContent || '' }))"
        )
        expected_rows = [
            {
                "heading": f"第 {index} 次 · {upstream_aliases.get(request['model'], request['model'])}",
                "outcome": f"结果：{'响应已开始（响应头快照，非最终状态）' if 200 <= request['status'] < 300 else '失败'}（HTTP {request['status']}）",
            }
            for index, request in enumerate(fixture_attempts, start=1)
        ]
        verify(
            context,
            f"dashboard route details {alias} match fixture attempt order and outcomes",
            len(rendered) == len(expected_rows)
            and all(
                actual["heading"] == expected["heading"]
                and actual["outcome"].startswith(expected["outcome"])
                for actual, expected in zip(rendered, expected_rows)
            ),
            {"rendered": rendered, "fixture_attempts": fixture_attempts},
        )
        scenario = SCENARIOS.get(alias) or SCENARIOS.get(alias.removesuffix("-final"))
        expected_first_upstream = scenario["upstream_model"]
        verify(
            context,
            f"dashboard route details {alias} start at the browser-selected model",
            bool(fixture_attempts) and fixture_attempts[0]["model"] == expected_first_upstream,
            {"expected_first_upstream": expected_first_upstream, "fixture_attempts": fixture_attempts},
        )
        return details

    def verify_browser_chat(alias, browser_start, expected_status):
        chat_requests = [
            request for request in browser_requests[browser_start:]
            if request["method"] == "POST" and request["path"] == "/v1/chat/completions"
        ]
        expected = {
            "model": alias,
            "stream": True,
            "default_prompt_received": alias == "connection-check-fallback",
            "status": expected_status,
        }
        verify(
            context,
            f"browser explicitly sends {alias} trial with the expected model and response",
            len(chat_requests) == 1
            and all(chat_requests[0].get(key) == value for key, value in expected.items()),
            {"expected": expected, "browser_requests": chat_requests},
        )

    def verify_elapsed_time(alias):
        duration = page.locator("#connection-check-duration")
        expect(duration).to_be_visible()
        duration_text = duration.inner_text()
        verify(
            context,
            f"dashboard chat {alias} shows browser-observed total elapsed time",
            duration_text.startswith("总耗时：")
            and duration_text.endswith("（浏览器观测）")
            and (" ms（浏览器观测）" in duration_text or " s（浏览器观测）" in duration_text),
            duration_text,
        )

    def save_route_screenshot(name):
        page.locator("#connection-check").screenshot(
            path=str(context["output_dir"] / f"connection-check-{name}.png")
        )

    dashboard_scenarios = [
        ("connection-check-fallback", SCENARIOS["connection-check-fallback"]),
        *((alias, scenario) for alias, scenario in SCENARIOS.items() if alias != "connection-check-fallback"),
    ]
    for alias, scenario in dashboard_scenarios:
        page.locator("#connection-check-model").select_option(alias)
        if alias != "connection-check-fallback":
            message.fill("connection check")
        if scenario.get("delay_seconds"):
            browser_start = len(browser_requests)
            history_start = len(context["request_history"])
            page.locator("#connection-check-send").click(timeout=10000)
            expect(page.locator("#connection-check-status")).to_contain_text(
                "试聊请求超时",
                timeout=(UI_REQUEST_TIMEOUT_SECONDS + 10) * 1000,
            )
            expect(page.locator("#connection-check-error")).to_be_visible()
            verify_elapsed_time(alias)
            verify_browser_chat(alias, browser_start, None)
            timeout_attempts = [
                request for request in context["request_history"][history_start:]
                if request["method"] == "POST"
            ]
            verify(
                context,
                "browser timeout trial reaches the configured local fixture",
                len(timeout_attempts) == 1
                and timeout_attempts[0]["model"] == scenario["upstream_model"]
                and timeout_attempts[0]["status"] == 200,
                timeout_attempts,
            )
            continue
        history_start = len(context["request_history"])
        browser_start = len(browser_requests)
        with page.expect_response(
            lambda chat_response: chat_response.url.endswith("/v1/chat/completions")
            and chat_response.request.method == "POST",
            timeout=15000,
        ) as pending_chat:
            page.locator("#connection-check-send").click(timeout=10000)
        chat_response = pending_chat.value
        expected_status = scenario.get("expected_status", scenario["status"])
        verify(
            context,
            f"dashboard chat {alias} returns HTTP {expected_status}",
            chat_response.status == expected_status,
            chat_response.status,
        )
        verify_browser_chat(alias, browser_start, expected_status)
        status_text = page.locator("#connection-check-status")
        if expected_status == 200:
            expect(status_text).to_have_text("回答完成。")
            expect(page.locator("#connection-check-response")).to_have_text(SUCCESS_CONTENT)
            expect(page.locator("#connection-check-copy-curl")).to_be_hidden()
        else:
            expected_error = {
                401: "试聊请求被拒绝（HTTP 401）。请检查网关访问权限和服务商配置，不要在页面中填写服务商密钥。",
                429: "试聊请求受到限流或额度限制（HTTP 429）。请检查网关或服务商额度后再试。",
            }.get(expected_status, f"HTTP {expected_status}")
            expect(status_text).to_have_text(expected_error)
            expect(page.locator("#connection-check-error")).to_be_visible()
            expect(page.locator("#connection-check-error")).to_have_text(expected_error)
            verify(
                context,
                f"dashboard chat {alias} shows the actionable HTTP {expected_status} failure reason",
                page.locator("#connection-check-error").inner_text() == expected_error,
                page.locator("#connection-check-error").inner_text(),
            )
            expect(page.locator("#connection-check-copy-curl")).to_be_visible()
        verify_elapsed_time(alias)
        verify_route_details(alias, history_start)
        if alias == "connection-check-fallback":
            fixture_attempts = [
                request
                for request in context["request_history"][history_start:]
                if request["method"] == "POST"
            ]
            verify(
                context,
                "Chinese default prompt routes through fallback in order",
                [request["model"] for request in fixture_attempts]
                == ["fixture-fallback", "fixture-healthy"]
                and [request["status"] for request in fixture_attempts] == [503, 200]
                and all(request["default_prompt_received"] for request in fixture_attempts),
                fixture_attempts,
            )
            save_route_screenshot("fallback")
        elif alias == "connection-check-healthy":
            save_route_screenshot("success")
        elif alias == "connection-check-rate-limited":
            request_count_before_copy = len(context["request_history"])
            page.locator("#connection-check-copy-curl").click(timeout=10000)
            expect(page.locator("#connection-check-copy-status")).to_contain_text("已复制")
            copied_command = page.evaluate("window.__connectionCheckCopiedCurl")
            expected_body = json.dumps({
                "model": alias,
                "messages": [{"role": "user", "content": "connection check"}],
                "stream": True,
            }, ensure_ascii=False, separators=(",", ":"))
            verify(
                context,
                "failed dashboard chat copies a curl command for the submitted request",
                isinstance(copied_command, str)
                and f"{base_url}/v1/chat/completions" in copied_command
                and "-N -sS" in copied_command
                and "-H 'Accept: text/event-stream'" in copied_command
                and "-H 'X-Gateway-Trial-Diagnostics: 1'" in copied_command
                and '-H "Authorization: Bearer ${GATEWAY_API_KEY}"' in copied_command
                and f"--data-binary '{expected_body}'" in copied_command,
                copied_command,
            )
            verify(
                context,
                "copying failed chat curl does not resend the request",
                len(context["request_history"]) == request_count_before_copy,
                len(context["request_history"]),
            )
            save_route_screenshot("failure")

    page.locator("#connection-check-model").select_option("connection-check-healthy")
    message.fill("connection check")
    history_start = len(context["request_history"])
    with page.expect_response(
        lambda chat_response: chat_response.url.endswith("/v1/chat/completions")
        and chat_response.request.method == "POST",
        timeout=15000,
    ) as pending_chat:
        page.locator("#connection-check-send").click(timeout=10000)
    verify(context, "dashboard final success response", pending_chat.value.status == 200, pending_chat.value.status)
    expect(page.locator("#connection-check-status")).to_have_text("回答完成。")
    verify_route_details("connection-check-healthy-final", history_start)
    verify(
        context,
        "browser does not call provider-health check",
        not any(request["path"].startswith("/dashboard/api/provider-health/check") for request in browser_requests),
        "no provider-health request observed",
    )
    verify(context, "browser has no uncaught page errors", not page_errors, page_errors)
    verify(context, "browser has no application console errors", not console_errors, console_errors)
    verify(context, "browser has no unexpected HTTP 5xx responses", not server_errors, server_errors)
    context["validation"]["browser"] = {
        "status": "passed",
        "expected_http_console_errors": expected_http_console_errors,
    }


def run_smoke(context, output_dir):
    repo_root = Path(__file__).resolve().parents[1]
    gateway_port, provider_port = available_ports(2)
    base_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    config_path = output_dir / "gateway.yaml"
    gateway_log_path = output_dir / "gateway.log"
    context["output_dir"] = output_dir
    context["validation"].update({"gateway_url": base_url, "config_path": str(config_path)})

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    verify(context, "gateway build", build.returncode == 0, build_output or "go build succeeded")

    fixture_secret = context["fixture_secret"]
    invalid_fixture_secret = context["invalid_fixture_secret"]
    config_lines = [
        f'server:\n  address: "127.0.0.1:{gateway_port}"\n',
        "providers:",
        "  - name: connection-check-unauthorized-fixture",
        f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
        f"    api_key: ${{{INVALID_API_KEY_ENV}}}",
        "    models:",
        f"      - alias: connection-check-unauthorized",
        f"        model: {UNAUTHORIZED_MODEL}",
        "  - name: connection-check-fixture",
        f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
        f"    api_key: ${{{API_KEY_ENV}}}",
        "    models:",
    ]
    for alias, scenario in SCENARIOS.items():
        if alias == "connection-check-unauthorized":
            continue
        config_lines.extend([
            f"      - alias: {alias}",
            f"        model: {scenario['upstream_model']}",
        ])
        if scenario.get("fallback_models"):
            config_lines.append(f"        fallback_models: {json.dumps(scenario['fallback_models'])}")
    config_path.write_text("\n".join(config_lines) + "\n", encoding="utf-8")

    context["request_history"] = []
    history_lock = threading.Lock()
    server = make_provider_server(provider_port, context["request_history"], history_lock, fixture_secret)
    context["provider"] = server
    provider_thread = threading.Thread(target=server.serve_forever, daemon=True)
    provider_thread.start()
    context["provider_thread"] = provider_thread

    gateway_env = os.environ.copy()
    gateway_env[API_KEY_ENV] = fixture_secret
    gateway_env[INVALID_API_KEY_ENV] = invalid_fixture_secret
    with gateway_log_path.open("w", encoding="utf-8") as log_file:
        context["gateway"] = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=repo_root,
            env=gateway_env,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    wait_for_gateway(context["gateway"], base_url)

    status, models = request_json(f"{base_url}/v1/models")
    expected_aliases = list(SCENARIOS)
    verify(context, "GET /v1/models returns HTTP 200", status == 200, status)
    verify(context, "GET /v1/models lists configured aliases", model_ids(models) == expected_aliases, model_ids(models))
    write_json(output_dir / "models.json", models)
    validate_direct_chat(context, base_url)
    run_dashboard_smoke(context, base_url)

    fixture_requests = context["request_history"]
    chat_requests = [request for request in fixture_requests if request["method"] == "POST"]
    browser_passed = context["validation"].get("browser", {}).get("status") == "passed"
    expected_chat_requests = sum(
        1 + len(scenario.get("fallback_models", []))
        for scenario in SCENARIOS.values()
        if not scenario.get("delay_seconds")
    )
    if browser_passed:
        expected_chat_requests += sum(
            1 + len(scenario.get("fallback_models", [])) for scenario in SCENARIOS.values()
        ) + 1
    verify(
        context,
        "fixture receives only chat completion requests",
        len(chat_requests) == expected_chat_requests,
        len(chat_requests),
    )
    verify(context, "fixture receives no model-directory probes", not any(request["path"].endswith("/models") for request in fixture_requests), fixture_requests)
    verify(
        context,
        "fixture receives valid auth except for the synthetic unauthorized model",
        all(
            request["auth_present"]
            and request["auth_matches"] == (request["model"] != UNAUTHORIZED_MODEL)
            for request in fixture_requests
        ),
        [{"model": request["model"], "auth_present": request["auth_present"], "auth_matches": request["auth_matches"]} for request in fixture_requests],
    )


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


def sanitize_artifacts(output_dir, secrets_to_check):
    leaked_paths = []
    secret_values = [secret.encode("utf-8") for secret in secrets_to_check]
    for path in output_dir.iterdir():
        if not path.is_file():
            continue
        content = path.read_bytes()
        leaked_secrets = [secret for secret in secret_values if secret in content]
        if not leaked_secrets:
            continue
        leaked_paths.append(path.name)
        if path.suffix.lower() in {".png", ".jpg", ".jpeg"}:
            path.unlink()
        else:
            for secret in leaked_secrets:
                content = content.replace(secret, b"[REDACTED]")
            path.write_bytes(content)
    return leaked_paths


def main(smoke_name="Connection check", artifact_env="CONNECTION_CHECK_ARTIFACT_DIR"):
    output_dir = artifact_directory(artifact_env, f"{smoke_name.lower().replace(' ', '-')}-smoke-")
    context = {
        "fixture_secret": secrets.token_urlsafe(32),
        "invalid_fixture_secret": secrets.token_urlsafe(32),
        "validation": {"status": "running", "checks": []},
        "request_history": [],
        "provider": None,
        "provider_thread": None,
        "gateway": None,
        "playwright": None,
        "browser": None,
        "page": None,
        "browser_requests": [],
    }
    failure = None
    exit_code = 0
    try:
        run_smoke(context, output_dir)
        context["validation"]["status"] = "passed"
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
                    page.locator("#connection-check").screenshot(
                        path=str(output_dir / "connection-check.png")
                    )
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
        server = context.get("provider")
        if server is not None:
            try:
                server.shutdown()
                server.server_close()
            except Exception as error:
                cleanup_errors.append(f"Could not stop fixture server: {error}")
        provider_thread = context.get("provider_thread")
        if provider_thread is not None:
            provider_thread.join(timeout=5)
        if cleanup_errors:
            context["validation"]["status"] = "failed"
            failure = (failure + "\n" if failure else "") + "\n".join(cleanup_errors)
            exit_code = 1
        write_json(output_dir / "upstream-requests.json", context["request_history"])
        write_json(output_dir / "browser-requests.json", context["browser_requests"])
        if failure and exit_code:
            (output_dir / "failure.log").write_text(failure, encoding="utf-8")
        elif (output_dir / "failure.log").exists():
            (output_dir / "failure.log").unlink()
        leaked_paths = sanitize_artifacts(
            output_dir,
            (context["fixture_secret"], context["invalid_fixture_secret"]),
        )
        if leaked_paths:
            context["validation"]["status"] = "failed"
            context["validation"]["credential_leak"] = {"redacted_files": leaked_paths}
            failure = (failure + "\n" if failure else "") + "Fixture API key was found and redacted in generated artifacts."
            (output_dir / "failure.log").write_text(failure, encoding="utf-8")
            sanitize_artifacts(
                output_dir,
                (context["fixture_secret"], context["invalid_fixture_secret"]),
            )
            exit_code = 1
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")

    print(f"{smoke_name} smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Connection check smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
