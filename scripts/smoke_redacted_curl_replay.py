#!/usr/bin/env python3
"""Exercise the failed-request redacted cURL template in a real browser."""

from __future__ import annotations

import json
import os
from pathlib import Path
import secrets
import shlex
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.parse import quote
from urllib.error import HTTPError
from urllib.request import ProxyHandler, Request, build_opener


MODEL_ALIAS = "redacted-curl-replay-smoke"
UPSTREAM_MODEL = "fixture-redacted-curl-replay"
PROVIDER_KEY_ENV = "REDACTED_CURL_REPLAY_PROVIDER_KEY"
CLIENT_KEY_ENV = "GATEWAY_API_KEY"
ORIGINAL_MARKER = "REDACTED_CURL_REPLAY_ORIGINAL_MESSAGE_MARKER"
EXECUTION_MESSAGE = "redacted cURL replay's message\nreached the controlled upstream"
COOKIE_MARKER = "REDACTED_CURL_REPLAY_COOKIE_MARKER"
QUERY_MARKER = "REDACTED_CURL_REPLAY_QUERY_MARKER"
RETAINED_FILES = {"validation.json", "redacted-curl-detail.png"}


class SmokeFailure(RuntimeError):
    pass


def artifact_directory() -> Path:
    configured = os.environ.get("REDACTED_CURL_REPLAY_ARTIFACT_DIR")
    if configured:
        directory = Path(configured).expanduser()
        directory.mkdir(parents=True, exist_ok=True)
        return directory.resolve()
    return Path(tempfile.mkdtemp(prefix="redacted-curl-replay-artifacts.")).resolve()


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener:
        listener.bind(("127.0.0.1", 0))
        return int(listener.getsockname()[1])


def add_check(validation: dict[str, Any], name: str, passed: bool, detail: str) -> None:
    validation["checks"].append({"name": name, "passed": bool(passed), "detail": detail})
    if not passed:
        raise SmokeFailure(name)


def wait_for_gateway(process: subprocess.Popen[Any], url: str, timeout: float = 30) -> None:
    opener = build_opener(ProxyHandler({}))
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise SmokeFailure("gateway_exited_early")
        try:
            with opener.open(url + "/v1/models", timeout=1) as response:
                if response.status == 200:
                    return
        except OSError as error:
            last_error = type(error).__name__
            time.sleep(0.1)
    raise SmokeFailure("gateway_not_ready" + (f"_{last_error}" if last_error else ""))


class ControlledUpstream:
    def __init__(self, provider_key: str) -> None:
        self.provider_key = provider_key
        self.requests: list[dict[str, Any]] = []
        self.lock = threading.Lock()

        owner = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_POST(self) -> None:  # noqa: N802
                try:
                    length = int(self.headers.get("Content-Length", "0"))
                    payload = json.loads(self.rfile.read(length).decode("utf-8"))
                except (ValueError, UnicodeDecodeError, json.JSONDecodeError):
                    self._send_json(400, {"error": {"message": "invalid JSON"}})
                    return

                authorized = self.headers.get("Authorization") == f"Bearer {owner.provider_key}"
                with owner.lock:
                    request_number = len(owner.requests) + 1
                    owner.requests.append({
                        "path": self.path,
                        "payload": payload,
                        "authorized": authorized,
                        "status": 503 if request_number == 1 else (200 if authorized else 401),
                    })

                if self.path != "/v1/chat/completions":
                    self._send_json(404, {"error": {"message": "fixture path not found"}})
                    return
                if request_number == 1:
                    self._send_json(503, {"error": {"message": "fixture rejected the initial browser chat"}})
                    return
                if not authorized:
                    self._send_json(401, {"error": {"message": "fixture authorization failed"}})
                    return

                messages = payload.get("messages", []) if isinstance(payload, dict) else []
                message = messages[-1].get("content", "") if messages and isinstance(messages[-1], dict) else ""
                frames = [
                    "data: " + json.dumps({
                        "choices": [{"delta": {"content": message}}],
                    }, ensure_ascii=False, separators=(",", ":")) + "\n\n",
                    "data: " + json.dumps({
                        "choices": [],
                        "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
                    }, separators=(",", ":")) + "\n\n",
                    "data: [DONE]\n\n",
                ]
                self._send_bytes(200, "text/event-stream; charset=utf-8", "".join(frames).encode("utf-8"))

            def _send_json(self, status: int, payload: Any) -> None:
                body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
                self._send_bytes(status, "application/json; charset=utf-8", body)

            def _send_bytes(self, status: int, content_type: str, body: bytes) -> None:
                self.send_response(status)
                self.send_header("Content-Type", content_type)
                self.send_header("Cache-Control", "no-cache")
                self.send_header("Connection", "close")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.close_connection = True
                try:
                    self.wfile.write(body)
                    self.wfile.flush()
                except (BrokenPipeError, ConnectionResetError):
                    pass

            def log_message(self, *_args: Any) -> None:
                return

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.server.daemon_threads = True
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.started = False

    @property
    def url(self) -> str:
        return f"http://127.0.0.1:{self.server.server_address[1]}"

    def start(self) -> None:
        self.thread.start()
        self.started = True

    def stop(self) -> None:
        try:
            if self.started:
                self.server.shutdown()
        finally:
            self.server.server_close()
            if self.started:
                self.thread.join(timeout=3)

    def snapshot(self) -> list[dict[str, Any]]:
        with self.lock:
            return [dict(item) for item in self.requests]


def run_curl(command: str, environment: dict[str, str], validation: dict[str, Any]) -> tuple[str, str, str]:
    process = subprocess.Popen(
        ["bash"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        text=True, cwd=environment["HOME"], env=environment,
    )
    try:
        stdout, stderr = process.communicate(command, timeout=30)
    except subprocess.TimeoutExpired:
        process.kill()
        stdout, stderr = process.communicate()
        validation["curl_exit_code"] = process.returncode
        add_check(validation, "curl_completed", False, "cURL exceeded the 30-second timeout")
        return stdout, stderr, ""
    validation["curl_exit_code"] = process.returncode
    headers_path = Path(environment["HOME"]) / "curl-response-headers.txt"
    request_id = ""
    try:
        for line in headers_path.read_text(encoding="iso-8859-1").splitlines():
            name, separator, value = line.partition(":")
            if separator and name.lower() == "x-llm-router-request-id":
                request_id = value.strip()
    except OSError:
        pass
    return stdout, stderr, request_id


def create_failed_request(gateway_url: str, client_key: str, validation: dict[str, Any]) -> str:
    payload = {
        "model": MODEL_ALIAS,
        "messages": [{"role": "user", "content": ORIGINAL_MARKER}],
        "stream": True,
    }
    request = Request(
        gateway_url + "/v1/chat/completions",
        data=json.dumps(payload).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {client_key}",
            "Content-Type": "application/json",
        },
        method="POST",
    )
    opener = build_opener(ProxyHandler({}))
    try:
        with opener.open(request, timeout=15) as response:
            status = response.status
            request_id = response.headers.get("X-LLM-Router-Request-ID", "")
    except HTTPError as error:
        status = error.code
        request_id = error.headers.get("X-LLM-Router-Request-ID", "")
        error.close()
    except OSError as error:
        validation["initial_request_status"] = None
        add_check(validation, "formal_request_failed", False,
                  f"formal gateway request failed ({type(error).__name__})")
        return ""
    validation["initial_request_status"] = status
    validation["initial_request_id_present"] = bool(request_id)
    add_check(validation, "formal_request_failed", status == 503,
              f"formal gateway request returned HTTP {status}")
    add_check(validation, "formal_request_id_header", bool(request_id),
              "failed gateway response included X-LLM-Router-Request-ID")
    return request_id


def run_browser(
    context: dict[str, Any], gateway_url: str, browser_env: dict[str, str],
    client_key: str, request_id: str,
) -> None:
    from playwright.sync_api import expect, sync_playwright

    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=True, env=browser_env)
        context["browser"] = browser
        page_context = browser.new_context(viewport={"width": 1440, "height": 1000})
        page_context.grant_permissions(["clipboard-read", "clipboard-write"], origin=gateway_url)
        page_context.add_cookies([{"name": "session", "value": COOKIE_MARKER, "url": gateway_url}])
        page = page_context.new_page()
        context["page"] = page
        page.set_default_timeout(10000)
        chat_responses: list[dict[str, Any]] = []
        browser_requests: list[dict[str, Any]] = []
        browser_console_errors: list[str] = []
        browser_page_errors: list[str] = []
        unexpected_http_errors: list[int] = []

        def sanitized_browser_text(value: str) -> str:
            for secret in [*context["secrets"], ORIGINAL_MARKER, EXECUTION_MESSAGE, QUERY_MARKER]:
                value = value.replace(secret, "[已脱敏]")
            return value

        def record_console(message: Any) -> None:
            if message.type == "error":
                browser_console_errors.append(sanitized_browser_text(message.text))

        def record_page_error(error: Any) -> None:
            browser_page_errors.append(type(error).__name__)

        def record_http_error(response: Any) -> None:
            if response.status >= 500 and response.url != gateway_url + "/v1/chat/completions":
                unexpected_http_errors.append(response.status)

        def record_request(request: Any) -> None:
            if request.url == gateway_url + "/v1/chat/completions":
                try:
                    browser_requests.append(json.loads(request.post_data or "{}"))
                except json.JSONDecodeError:
                    browser_requests.append({})

        def record_response(response: Any) -> None:
            if response.url == gateway_url + "/v1/chat/completions":
                chat_responses.append({
                    "status": response.status,
                    "request_id": response.headers.get("x-llm-router-request-id", ""),
                })

        page.on("request", record_request)
        page.on("response", record_response)
        page.on("console", record_console)
        page.on("pageerror", record_page_error)
        page.on("response", record_http_error)
        if not request_id:
            raise SmokeFailure("missing_request_id")

        history_url = (f"{gateway_url}/?api_key={quote(QUERY_MARKER, safe='')}&"
                       f"request_id={quote(request_id, safe='')}#requests")
        page.goto(history_url, wait_until="domcontentloaded")
        request_row = page.locator(f"#request-{request_id}")
        expect(request_row).to_be_visible(timeout=15000)
        command_field = page.locator("#request-detail-redacted-curl")
        expect(command_field).to_be_visible(timeout=15000)
        command = command_field.input_value()
        add_check(context["validation"], "history_expanded", request_row.is_visible() and command_field.is_visible(),
                  "request-ID link opened the matching expanded history detail")
        add_check(context["validation"], "template_has_placeholder", command.count("<REPLACE_WITH_MESSAGE>") == 1,
                  "template contains one replaceable message placeholder")
        template_layout = command_field.evaluate(
            "element => ({rows: element.rows, lineCount: element.value.split('\\n').length, "
            "clientHeight: element.clientHeight, scrollHeight: element.scrollHeight})"
        )
        add_check(context["validation"], "template_fully_visible_in_browser",
                  template_layout["rows"] == template_layout["lineCount"]
                  and template_layout["scrollHeight"] <= template_layout["clientHeight"],
                  "browser textarea shows every generated cURL line without scrolling")
        note = page.locator(".request-detail-redacted-curl-note")
        note_layout = note.evaluate(
            "element => ({textAlign: getComputedStyle(element).textAlign, clientWidth: element.clientWidth, "
            "scrollWidth: element.scrollWidth, clientHeight: element.clientHeight, scrollHeight: element.scrollHeight})"
        )
        add_check(context["validation"], "chinese_instructions_fully_visible_in_browser",
                  note_layout["textAlign"] == "left"
                  and note_layout["clientWidth"] > 0
                  and note_layout["scrollWidth"] <= note_layout["clientWidth"]
                  and note_layout["scrollHeight"] <= note_layout["clientHeight"],
                  "Chinese redaction and replay instructions wrap visibly without clipping")
        add_check(context["validation"], "template_excludes_original_message", ORIGINAL_MARKER not in command,
                  "copied template excludes the original failed message")
        add_check(context["validation"], "template_excludes_credentials",
                  all(secret not in command for secret in context["secrets"]),
                  "template contains no synthetic credentials")
        add_check(context["validation"], "template_excludes_query_secret",
                  QUERY_MARKER not in command and "api_key=" not in command,
                  "template contains no query-string credentials")
        add_check(context["validation"], "template_excludes_cookie",
                  COOKIE_MARKER not in command,
                  "template contains no browser cookie")

        heredoc_prefix = "--data-binary @- <<'JSON'\n"
        heredoc_body = command.partition(heredoc_prefix)[2].rsplit("\nJSON", 1)[0]
        template_payload = json.loads(heredoc_body)
        expected_template_payload = {
            "model": MODEL_ALIAS,
            "messages": [{"role": "user", "content": "<REPLACE_WITH_MESSAGE>"}],
            "stream": True,
        }
        metadata_matches = template_payload == expected_template_payload
        command_is_curl = command.startswith("curl ")
        streaming_flag_matches = not template_payload.get("stream") or command.startswith("curl -N ")
        endpoint_matches = gateway_url + "/v1/chat/completions" in command
        key_placeholder_matches = (
            '-H "Authorization: Bearer ${GATEWAY_API_KEY}"' in command
            and heredoc_prefix in command
        )
        add_check(context["validation"], "template_matches_failed_request_metadata",
                  metadata_matches and command_is_curl and streaming_flag_matches
                  and endpoint_matches and key_placeholder_matches,
                  "metadata=%s curl=%s stream_flag=%s gateway=%s key_placeholder=%s" % (
                      metadata_matches, command_is_curl, streaming_flag_matches,
                      endpoint_matches, key_placeholder_matches,
                  ))

        page.locator("#request-detail-redacted-curl-copy").click()
        expect(page.locator("#request-detail-redacted-curl-status")).to_contain_text("已复制")
        copied_command = page.evaluate("() => navigator.clipboard.readText()")
        add_check(context["validation"], "clipboard_matches_template", copied_command == command,
                  "copy button places the generated template on the clipboard")
        add_check(context["validation"], "browser_has_no_console_errors", not browser_console_errors,
                  "console errors=" + " | ".join(browser_console_errors))
        add_check(context["validation"], "browser_has_no_page_errors", not browser_page_errors,
                  "browser emitted no uncaught page errors")
        add_check(context["validation"], "browser_has_no_unexpected_http_5xx", not unexpected_http_errors,
                  "browser received no unexpected HTTP 5xx responses")

        panel = page.locator(".request-detail-redacted-curl-panel")
        panel.screenshot(
            path=str(context["artifact_dir"] / "redacted-curl-detail.png"),
            animations="disabled",
            timeout=30000,
        )
        context["validation"]["browser_evidence"] = {
            "engine": "Playwright Chromium",
            "headless": True,
            "viewport": {"width": 1440, "height": 1000},
            "screenshot": "redacted-curl-detail.png",
            "screenshot_target": "expanded failed-request detail cURL panel",
        }

        execute_command = copied_command.replace("<REPLACE_WITH_MESSAGE>", json.dumps(EXECUTION_MESSAGE)[1:-1])
        add_check(context["validation"], "placeholder_replaced_for_execution",
                  "<REPLACE_WITH_MESSAGE>" not in execute_command and ORIGINAL_MARKER not in execute_command,
                  "executed command substitutes a new message and excludes original input")
        run_environment = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(context["work_dir"]),
            "TMPDIR": str(context["work_dir"]),
            "LANG": "C.UTF-8",
            CLIENT_KEY_ENV: client_key,
        }
        headers_path = Path(context["work_dir"]) / "curl-response-headers.txt"
        curl_options, heredoc_separator, heredoc_body = execute_command.partition(heredoc_prefix)
        if not heredoc_separator:
            raise SmokeFailure("missing_curl_payload_heredoc")
        instrumented_command = curl_options + (
            f"--dump-header {shlex.quote(str(headers_path))}"
            " \\\n  --write-out '\\nSMOKE_HTTP_STATUS:%{http_code}'"
            f" \\\n  {heredoc_prefix}{heredoc_body}"
        )
        stdout, _stderr, replay_request_id = run_curl(
            instrumented_command, run_environment, context["validation"]
        )
        add_check(context["validation"], "curl_succeeded", context["validation"].get("curl_exit_code") == 0,
                  f"executed cURL exited with code {context['validation'].get('curl_exit_code')}")
        status_line = next((line for line in stdout.splitlines() if line.startswith("SMOKE_HTTP_STATUS:")), "")
        replay_status = status_line.partition(":")[2]
        add_check(context["validation"], "curl_http_success", replay_status == "200",
                  f"gateway replay returned HTTP {replay_status or 'unknown'}")
        add_check(context["validation"], "curl_success_request_id_header", bool(replay_request_id),
                  "successful cURL replay returned a queryable gateway request ID")
        events = [line[6:] for line in stdout.splitlines() if line.startswith("data: ")]
        add_check(context["validation"], "curl_received_complete_stream",
                  bool(events) and events[-1] == "[DONE]", "cURL received the complete SSE response")
        streamed_message = "".join(
            choice.get("delta", {}).get("content", "")
            for event in (json.loads(item) for item in events[:-1])
            for choice in event.get("choices", [])
        )
        add_check(context["validation"], "curl_message_reached_upstream", streamed_message == EXECUTION_MESSAGE,
                  "controlled upstream echoed the replacement message")

        upstream_requests = context["upstream"].snapshot()
        expected_upstream_request = {
            "model": UPSTREAM_MODEL,
            "messages": [{"role": "user", "content": EXECUTION_MESSAGE}],
            "stream": True,
            "stream_options": {"include_usage": True},
        }
        add_check(context["validation"], "upstream_failure_then_replay",
                  len(upstream_requests) == 2
                  and upstream_requests[0]["status"] == 503
                  and upstream_requests[1]["status"] == 200
                  and upstream_requests[1]["payload"] == expected_upstream_request
                  and all(item["authorized"] for item in upstream_requests),
                  "fixture rejected the formal gateway request then served one authenticated cURL replay")
        add_check(context["validation"], "template_not_executed_by_browser",
                  not chat_responses and not browser_requests,
                  "browser only viewed and copied the template; cURL sent the replay")
        page.goto(
            f"{gateway_url}/?request_id={quote(replay_request_id, safe='')}#requests",
            wait_until="domcontentloaded",
        )
        successful_row = page.locator(f"#request-{replay_request_id}")
        expect(successful_row).to_be_visible(timeout=15000)
        successful_status = successful_row.locator(".status-pill").inner_text()
        success_template_count = page.locator(".request-detail-redacted-curl-panel").count()
        add_check(context["validation"], "successful_detail_hides_template",
                  successful_status == "已完成" and success_template_count == 0,
                  "successful request detail shows no failed-request cURL template")
        add_check(context["validation"], "success_detail_does_not_send_chat",
                  not chat_responses and not browser_requests,
                  "opening the successful request detail did not send a chat request")
        context["validation"]["evidence"] = {
            "failed_request": {
                "method": "POST",
                "path": "/v1/chat/completions",
                "status": context["validation"]["initial_request_status"],
                "model": MODEL_ALIAS,
                "stream": True,
                "message": "[消息正文已省略]",
                "cookie": "[未包含]",
                "authorization": "[未包含]",
            },
            "failed_response": {
                "status": context["validation"]["initial_request_status"],
                "body": "[响应正文已省略]",
            },
            "replay_request": {
                "method": "POST",
                "path": "/v1/chat/completions",
                "model": MODEL_ALIAS,
                "stream": True,
                "message": "[合成重试正文已省略]",
                "authorization": "[环境变量凭据已省略]",
                "cookie": "[未包含]",
            },
            "replay_response": {
                "status": int(replay_status),
                "stream_complete": events[-1] == "[DONE]",
                "body": "[流式响应正文已省略]",
            },
        }


def remove_previous_outputs(directory: Path) -> None:
    for name in RETAINED_FILES:
        path = directory / name
        if path.is_file() or path.is_symlink():
            path.unlink()


def main() -> int:
    artifacts = artifact_directory()
    remove_previous_outputs(artifacts)
    work_dir = Path(tempfile.mkdtemp(prefix="redacted-curl-replay-work."))
    provider_key = secrets.token_urlsafe(32)
    client_key = secrets.token_urlsafe(32)
    upstream = ControlledUpstream(provider_key)
    validation: dict[str, Any] = {
        "status": "running",
        "curl_exit_code": None,
        "checks": [],
    }
    gateway: subprocess.Popen[Any] | None = None
    browser = None
    page = None
    gateway_exit_code = None
    phase = "setup"
    context = {
        "artifact_dir": artifacts,
        "work_dir": work_dir,
        "secrets": [provider_key, client_key, COOKIE_MARKER, QUERY_MARKER],
        "upstream": upstream,
        "validation": validation,
    }
    try:
        gateway_port = free_port()
        upstream.start()
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        binary_path = work_dir / "llm-router"
        config_path = work_dir / "gateway.yaml"
        gateway_log = work_dir / "gateway.log"

        phase = "gateway_build"
        build = subprocess.run(
            ["go", "build", "-o", str(binary_path), "./cmd/llm-router"],
            cwd=Path(__file__).resolve().parents[1],
            capture_output=True,
            text=True,
            timeout=600,
            check=False,
        )
        validation["gateway_build_exit_code"] = build.returncode
        add_check(validation, "gateway_build", build.returncode == 0 and binary_path.is_file(),
                  "local gateway binary built successfully")

        config_path.write_text(json.dumps({
            "server": {"address": f"127.0.0.1:{gateway_port}"},
            "providers": [{
                "name": "redacted-curl-replay-fixture",
                "base_url": upstream.url + "/v1",
                "api_key": "${" + PROVIDER_KEY_ENV + "}",
                "models": [{"alias": MODEL_ALIAS, "model": UPSTREAM_MODEL}],
            }],
        }, indent=2) + "\n", encoding="utf-8")
        gateway_env = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(work_dir),
            "TMPDIR": str(work_dir),
            "LANG": "C.UTF-8",
            PROVIDER_KEY_ENV: provider_key,
        }
        phase = "gateway_start"
        with gateway_log.open("w", encoding="utf-8") as log_file:
            gateway = subprocess.Popen(
                [str(binary_path), "--config", str(config_path)],
                cwd=work_dir,
                env=gateway_env,
                stdout=log_file,
                stderr=subprocess.STDOUT,
            )
            wait_for_gateway(gateway, gateway_url)
        add_check(validation, "gateway_ready", True, "local gateway responded to /v1/models")

        phase = "formal_failed_request"
        request_id = create_failed_request(gateway_url, client_key, validation)
        if not request_id:
            raise SmokeFailure("missing_request_id")

        phase = "browser_replay"
        browser_env = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(work_dir),
            "TMPDIR": str(work_dir),
            "LANG": "C.UTF-8",
        }
        run_browser(context, gateway_url, browser_env, client_key, request_id)
        browser = context.get("browser")
        page = context.get("page")
        validation["status"] = "passed"
    except BaseException as error:
        validation["status"] = "failed"
        validation["failure"] = f"{phase} failed ({type(error).__name__})"
    finally:
        if page is not None:
            try:
                page.close()
            except Exception:
                pass
        if browser is not None:
            try:
                browser.close()
            except Exception:
                pass
        if gateway is not None:
            if gateway.poll() is None:
                gateway.terminate()
            try:
                gateway_exit_code = gateway.wait(timeout=5)
            except subprocess.TimeoutExpired:
                gateway.kill()
                gateway_exit_code = gateway.wait(timeout=5)
        validation["gateway_exit_code"] = gateway_exit_code
        try:
            upstream.stop()
        except Exception:
            validation["status"] = "failed"
            validation["failure"] = "upstream_cleanup_failed"

        leaks = []
        for path in artifacts.rglob("*"):
            if not path.is_file():
                continue
            try:
                contents = path.read_bytes()
            except OSError:
                continue
            if any(marker.encode("utf-8") in contents for marker in (ORIGINAL_MARKER, EXECUTION_MESSAGE)) or any(
                secret.encode("utf-8") in contents for secret in context["secrets"]
            ):
                leaks.append(path)
        if leaks:
            for path in leaks:
                path.unlink(missing_ok=True)
            validation["status"] = "failed"
            validation["failure"] = "sensitive_content_removed_from_retained_artifacts"

        unexpected = [path for path in artifacts.iterdir() if path.name not in RETAINED_FILES]
        if unexpected:
            validation["status"] = "failed"
            validation["failure"] = "artifact_directory_contains_unexpected_files"

        if validation["status"] == "passed":
            add_check(validation, "retained_artifacts_sanitized", True,
                      "retained artifacts contain neither original message, synthetic credentials, nor cookie")
        validation["status"] = "passed" if validation["status"] == "passed" else "failed"
        validation["script_exit_code"] = 0 if validation["status"] == "passed" else 1
        (artifacts / "validation.json").write_text(
            json.dumps(validation, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
        shutil.rmtree(work_dir, ignore_errors=True)

    if validation["status"] == "passed":
        print(f"Redacted cURL replay smoke passed; artifacts: {artifacts}; smoke_exit_code=0")
        return 0
    print(f"Redacted cURL replay smoke failed; sanitized details: {artifacts / 'validation.json'}; smoke_exit_code=1",
          file=sys.stderr)
    return 1


if __name__ == "__main__":
    import sys

    raise SystemExit(main())
