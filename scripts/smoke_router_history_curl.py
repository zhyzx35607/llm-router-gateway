#!/usr/bin/env python3
"""Exercise failed-request history cURL export and replay against local fixtures."""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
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
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import ProxyHandler, Request, build_opener


MODEL_ALIAS = "router-history-curl-smoke"
DECOY_PROVIDER = "history-curl-decoy-provider"
SELECTED_PROVIDER = "history-curl-selected-provider"
DECOY_MODEL = "fixture-decoy-upstream-model"
SELECTED_MODEL = "fixture-selected-upstream-model"
CLIENT_KEY_ENV = "GATEWAY_API_KEY"
ORIGINAL_MARKER = "ROUTER_HISTORY_CURL_ORIGINAL_PRIVATE_MESSAGE"
REPLAY_MESSAGE = "router history cURL replay replacement message"
REDACTED_MESSAGE = "<REPLACE_WITH_MESSAGE>"
COOKIE_MARKER = "ROUTER_HISTORY_CURL_COOKIE_SECRET"
QUERY_MARKER = "ROUTER_HISTORY_CURL_QUERY_SECRET"
RETAINED_FILES = {"validation.json"}
LARGE_INTEGER = 9007199254740993


class SmokeFailure(RuntimeError):
    pass


def add_check(validation: dict[str, Any], name: str, passed: bool, detail: str) -> None:
    validation["checks"].append({"name": name, "passed": bool(passed), "detail": detail})
    if not passed:
        raise SmokeFailure(name)


def artifact_directory(tmp_root: Path) -> Path:
    configured = os.environ.get("ROUTER_HISTORY_CURL_ARTIFACT_DIR")
    if configured:
        directory = Path(configured).expanduser().resolve()
        try:
            directory.relative_to(tmp_root)
        except ValueError as error:
            raise ValueError(f"artifact directory must be inside TMPDIR ({tmp_root})") from error
    else:
        directory = Path(tempfile.mkdtemp(prefix="router-history-curl-artifacts.", dir=tmp_root)).resolve()
    directory.mkdir(parents=True, exist_ok=True)
    return directory


def free_port() -> int:
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return int(listener.getsockname()[1])


def request_json(url: str, payload: dict[str, Any] | None = None, headers: dict[str, str] | None = None) -> tuple[int, Any, Any]:
    data = None if payload is None else json.dumps(payload, ensure_ascii=False).encode("utf-8")
    request_headers = {"Accept": "application/json"}
    if data is not None:
        request_headers["Content-Type"] = "application/json"
    if headers:
        request_headers.update(headers)
    request = Request(url, data=data, headers=request_headers)
    opener = build_opener(ProxyHandler({}))
    try:
        response = opener.open(request, timeout=15)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        value = json.loads(body) if body else None
        return response.status, response.headers, value


def wait_for_gateway(process: subprocess.Popen[Any], url: str) -> None:
    opener = build_opener(ProxyHandler({}))
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise SmokeFailure("gateway_exited_early")
        try:
            with opener.open(url + "/v1/models", timeout=1) as response:
                if response.status == 200:
                    return
        except OSError:
            time.sleep(0.1)
    raise SmokeFailure("gateway_not_ready")


class ControlledUpstream:
    def __init__(self, decoy_key: str, selected_key: str) -> None:
        self.decoy_key = decoy_key
        self.selected_key = selected_key
        self.requests: list[dict[str, Any]] = []
        self.lock = threading.Lock()
        owner = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_GET(self) -> None:  # noqa: N802
                if self.path == "/v1/models":
                    return self._send_json(200, {"object": "list", "data": [
                        {"id": DECOY_MODEL}, {"id": SELECTED_MODEL},
                    ]})
                self._send_json(404, {"error": {"message": "fixture path not found"}})

            def do_POST(self) -> None:  # noqa: N802
                try:
                    raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
                    payload = json.loads(raw_body.decode("utf-8"))
                except (ValueError, UnicodeDecodeError, json.JSONDecodeError):
                    return self._send_json(400, {"error": {"message": "invalid JSON"}})

                authorization = self.headers.get("Authorization", "")
                selected_authorized = authorization == f"Bearer {owner.selected_key}"
                decoy_authorized = authorization == f"Bearer {owner.decoy_key}"
                with owner.lock:
                    sequence = len(owner.requests) + 1
                    status = 503 if sequence == 1 else (200 if selected_authorized else 401)
                    owner.requests.append({
                        "path": self.path,
                        "payload": payload,
                        "selected_authorized": selected_authorized,
                        "decoy_authorized": decoy_authorized,
                        "status": status,
                    })

                if self.path != "/v1/chat/completions":
                    return self._send_json(404, {"error": {"message": "fixture path not found"}})
                if sequence == 1:
                    return self._send_json(503, {"error": {"message": "fixture rejected initial request"}})
                if not selected_authorized:
                    return self._send_json(401, {"error": {"message": "fixture selected-provider authorization failed"}})
                self._send_json(200, {
                    "id": "chatcmpl-router-history-curl",
                    "object": "chat.completion",
                    "model": SELECTED_MODEL,
                    "choices": [{
                        "index": 0,
                        "finish_reason": "stop",
                        "message": {"role": "assistant", "content": "controlled replay succeeded"},
                    }],
                    "usage": {"prompt_tokens": 2, "completion_tokens": 3, "total_tokens": 5},
                })

            def _send_json(self, status: int, payload: Any) -> None:
                body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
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

            def log_message(self, *_args: Any) -> None:
                return

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.server.daemon_threads = True
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.started = False

    @property
    def url(self) -> str:
        return f"http://127.0.0.1:{self.server.server_port}"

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


def initial_request_payload() -> dict[str, Any]:
    return {
        "model": MODEL_ALIAS,
        "user": "router-history-curl-fixture-user",
        "messages": [
            {"role": "system", "content": "Keep this synthetic fixture request intact."},
            {"role": "user", "content": ORIGINAL_MARKER},
        ],
        "temperature": 0.2,
        "top_p": 0.7,
        "max_tokens": 120,
        "seed": LARGE_INTEGER,
        "presence_penalty": 0.3,
        "logit_bias": {"50256": -100},
        "functions": [{"name": "lookup", "parameters": {"type": "object"}}],
        "function_call": {"name": "lookup"},
        "modalities": ["text", "audio"],
        "audio": {"voice": "alloy", "format": "wav"},
        "stream": False,
    }


def create_failed_request(gateway_url: str, client_key: str, validation: dict[str, Any]) -> str:
    request = Request(
        gateway_url + "/v1/chat/completions",
        data=json.dumps(initial_request_payload(), ensure_ascii=False).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {client_key}",
            "Content-Type": "application/json",
            "X-Router-Provider": SELECTED_PROVIDER,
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
        validation["initial_request_error"] = type(error).__name__
        add_check(validation, "initial_request_failed", False, "initial gateway request could not complete")
        return ""

    validation["initial_request_status"] = status
    add_check(validation, "initial_request_failed", status == 503,
              f"selected-provider request returned HTTP {status}")
    add_check(validation, "failed_request_id_present", bool(request_id),
              "gateway returned a history request ID on the failed response")
    return request_id


def extract_command_body(command: str) -> tuple[str, dict[str, Any]]:
    prefix = "--data-binary @- <<'JSON'\n"
    before, separator, rest = command.partition(prefix)
    if not separator:
        raise SmokeFailure("command_payload_heredoc_missing")
    raw_body, end_separator, _tail = rest.partition("\nJSON")
    if not end_separator:
        raise SmokeFailure("command_payload_heredoc_unclosed")
    return before, json.loads(raw_body)


def execute_command(command: str, work_dir: Path, client_key: str) -> tuple[int, str, str]:
    headers_path = work_dir / "replay-response-headers.txt"
    curl_wrapper_path = work_dir / "curl-wrapper.sh"
    curl_wrapper_path.write_text(
        "curl() {\n"
        f"  command curl --dump-header {shlex.quote(str(headers_path))} "
        "--write-out '\\nSMOKE_HTTP_STATUS:%{http_code}' \"$@\"\n"
        "}\n",
        encoding="utf-8",
    )
    environment = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "HOME": str(work_dir),
        "TMPDIR": str(work_dir),
        "TMP": str(work_dir),
        "TEMP": str(work_dir),
        "LANG": "C.UTF-8",
        CLIENT_KEY_ENV: client_key,
        "BASH_ENV": str(curl_wrapper_path),
    }
    process = subprocess.Popen(
        ["bash"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        text=True, cwd=work_dir, env=environment,
    )
    try:
        stdout, _stderr = process.communicate(command, timeout=30)
    except subprocess.TimeoutExpired:
        process.kill()
        stdout, _stderr = process.communicate()
        return process.returncode or 124, stdout, ""
    return process.returncode, stdout, headers_path.read_text(encoding="iso-8859-1") if headers_path.exists() else ""


def request_id_from_headers(headers: str) -> str:
    for line in headers.splitlines():
        name, separator, value = line.partition(":")
        if separator and name.lower() == "x-llm-router-request-id":
            return value.strip()
    return ""


def run_browser(
    gateway_url: str, work_dir: Path, request_id: str, provider_key: str,
    decoy_key: str, client_key: str, upstream: ControlledUpstream, validation: dict[str, Any],
) -> str:
    try:
        from playwright.sync_api import expect, sync_playwright
    except ImportError as error:
        raise SmokeFailure("python_playwright_not_installed") from error

    browser_env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "HOME": str(work_dir),
        "TMPDIR": str(work_dir),
        "TMP": str(work_dir),
        "TEMP": str(work_dir),
        "LANG": "C.UTF-8",
    }
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=True, env=browser_env)
        try:
            add_check(validation, "installed_chromium_available", True,
                      "Playwright launched its already installed default headless Chromium without downloads")
            validation["browser_version"] = browser.version
            page_context = browser.new_context(viewport={"width": 1440, "height": 1000})
            page_context.grant_permissions(["clipboard-read", "clipboard-write"], origin=gateway_url)
            page_context.add_cookies([{"name": "session", "value": COOKIE_MARKER, "url": gateway_url}])
            page = page_context.new_page()
            page.set_default_timeout(15000)
            browser_chat_posts: list[str] = []

            def capture_request(request: Any) -> None:
                if request.method == "POST" and request.url == gateway_url + "/v1/chat/completions":
                    browser_chat_posts.append(request.url)

            page.on("request", capture_request)
            page.goto(
                f"{gateway_url}/?api_key={quote(QUERY_MARKER, safe='')}&"
                f"request_id={quote(request_id, safe='')}#requests",
                wait_until="domcontentloaded",
            )
            request_row = page.locator(f"#request-{request_id}")
            expect(request_row).to_be_visible()
            command_field = page.locator("#request-detail-redacted-curl")
            expect(command_field).to_be_visible()
            command = command_field.input_value()
            add_check(validation, "failed_request_detail_loaded", request_row.is_visible() and bool(command),
                      "history opened the matching failed request detail and generated its cURL command")

            command_before_body, exported_body = extract_command_body(command)
            expected_snapshot = initial_request_payload() | {"router_provider": SELECTED_PROVIDER}
            response_status, _response_headers, detail = request_json(
                gateway_url + "/api/requests/" + quote(request_id, safe=""),
            )
            detail_snapshot = detail.get("replay_request") if isinstance(detail, dict) else None
            add_check(validation, "stored_replay_snapshot_is_complete",
                      response_status == 200 and detail_snapshot == expected_snapshot,
                      "history replay snapshot retains every original generation field")

            expected_export = dict(expected_snapshot)
            del expected_export["router_provider"]
            expected_export["messages"] = [
                message | {"content": REDACTED_MESSAGE} if "content" in message else message
                for message in expected_export["messages"]
            ]
            exported_body_matches = exported_body == expected_export
            redacted_messages_match = command.count(REDACTED_MESSAGE) == sum(
                "content" in message for message in expected_snapshot["messages"]
            )
            large_integer_is_exact = re.search(
                rf'"seed"\s*:\s*{LARGE_INTEGER}(?!\d)', command,
            ) is not None
            add_check(validation, "export_replays_exact_full_body",
                      exported_body_matches and redacted_messages_match and large_integer_is_exact,
                      "export body preserves every field except redacted message content and keeps the exact >2^53 integer")

            no_actual_credentials = all(
                secret not in command for secret in (provider_key, decoy_key, client_key)
            )
            auth_placeholder = '-H "Authorization: Bearer ${GATEWAY_API_KEY}"' in command
            provider_header = f"X-Router-Provider: {SELECTED_PROVIDER}" in command_before_body
            provider_removed_from_body = "router_provider" not in exported_body
            no_url_query_secret = QUERY_MARKER not in command and "api_key=" not in command.lower()
            no_cookie = COOKIE_MARKER not in command
            add_check(validation, "export_redacts_credentials_and_routes_by_header",
                      no_actual_credentials and auth_placeholder and provider_header and provider_removed_from_body,
                      "client auth uses only GATEWAY_API_KEY and provider selection is an HTTP header")
            add_check(validation, "export_excludes_cookie_and_query_secrets",
                      no_url_query_secret and no_cookie,
                      "the command contains neither the browser cookie nor URL query-string credentials")

            page.locator("#request-detail-redacted-curl-copy").click()
            expect(page.locator("#request-detail-redacted-curl-status")).to_contain_text("已复制")
            copied_command = page.evaluate("() => navigator.clipboard.readText()")
            add_check(validation, "clipboard_matches_displayed_command", copied_command == command,
                      "copy button writes the generated command without modifying it")
            requests_after_browsing = upstream.snapshot()
            add_check(validation, "browsing_and_copying_do_not_retry",
                      len(requests_after_browsing) == 1 and not browser_chat_posts,
                      "opening history and copying the command caused no chat request or upstream retry")
            return copied_command
        finally:
            browser.close()


def write_validation(path: Path, validation: dict[str, Any]) -> None:
    path.write_text(json.dumps(validation, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def main() -> int:
    tmp_root = Path(os.environ.get("TMPDIR") or tempfile.gettempdir()).expanduser().resolve()
    tmp_root.mkdir(parents=True, exist_ok=True)
    artifacts = artifact_directory(tmp_root)
    for name in RETAINED_FILES:
        (artifacts / name).unlink(missing_ok=True)

    work_dir = Path(tempfile.mkdtemp(prefix="router-history-curl-work.", dir=tmp_root)).resolve()
    validation: dict[str, Any] = {"status": "running", "checks": [], "artifacts": str(artifacts)}
    client_key = secrets.token_urlsafe(32)
    decoy_key = secrets.token_urlsafe(32)
    provider_key = secrets.token_urlsafe(32)
    sensitive_values = [
        ORIGINAL_MARKER, COOKIE_MARKER, QUERY_MARKER, client_key, decoy_key, provider_key,
        *(message["content"] for message in initial_request_payload()["messages"]),
    ]
    upstream = ControlledUpstream(decoy_key, provider_key)
    gateway: subprocess.Popen[Any] | None = None
    phase = "setup"

    try:
        repo_root = Path(__file__).resolve().parents[1]
        gateway_port = free_port()
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        binary_path = work_dir / "llm-router"
        config_path = work_dir / "gateway.yaml"
        go_tmp = work_dir / "go-tmp"
        go_tmp.mkdir()
        go_cache = tmp_root / "go-cache"
        go_cache.mkdir(parents=True, exist_ok=True)
        runtime_env = {
            **os.environ,
            "HOME": str(work_dir),
            "TMPDIR": str(tmp_root),
            "TMP": str(tmp_root),
            "TEMP": str(tmp_root),
            "XDG_CONFIG_HOME": str(work_dir),
            "XDG_CACHE_HOME": str(work_dir),
            "GOCACHE": str(go_cache),
            "GOTMPDIR": str(go_tmp),
        }
        with (work_dir / "build.log").open("w", encoding="utf-8") as output:
            build = subprocess.run(
                ["go", "build", "-o", str(binary_path), "./cmd/llm-router"],
                cwd=repo_root, env=runtime_env, stdout=output, stderr=subprocess.STDOUT,
                timeout=600, check=False,
            )
        add_check(validation, "gateway_build", build.returncode == 0 and binary_path.is_file(),
                  "built a real local gateway binary")

        upstream.start()
        config_path.write_text(json.dumps({
            "server": {"address": f"127.0.0.1:{gateway_port}"},
            "providers": [
                {
                    "name": DECOY_PROVIDER,
                    "base_url": upstream.url + "/v1",
                    "api_key": decoy_key,
                    "models": [{"alias": MODEL_ALIAS, "model": DECOY_MODEL}],
                },
                {
                    "name": SELECTED_PROVIDER,
                    "base_url": upstream.url + "/v1",
                    "api_key": provider_key,
                    "models": [{"alias": MODEL_ALIAS, "model": SELECTED_MODEL}],
                },
            ],
        }, ensure_ascii=False), encoding="utf-8")
        with (work_dir / "gateway.log").open("w", encoding="utf-8") as output:
            gateway = subprocess.Popen(
                [str(binary_path), "--config", str(config_path)], cwd=work_dir, env=runtime_env,
                stdout=output, stderr=subprocess.STDOUT,
            )
        phase = "gateway_ready"
        wait_for_gateway(gateway, gateway_url)
        add_check(validation, "gateway_ready", True, "local gateway responds to /v1/models")

        phase = "initial_failure"
        request_id = create_failed_request(gateway_url, client_key, validation)
        if not request_id:
            raise SmokeFailure("failed_request_id_missing")
        initial_requests = upstream.snapshot()
        add_check(validation, "first_request_uses_selected_provider",
                  len(initial_requests) == 1
                  and initial_requests[0]["path"] == "/v1/chat/completions"
                  and initial_requests[0]["selected_authorized"]
                  and not initial_requests[0]["decoy_authorized"]
                  and initial_requests[0]["payload"].get("model") == SELECTED_MODEL,
                  "initial failed request reached the explicitly selected same-alias provider")

        phase = "browser_history_export"
        command = run_browser(
            gateway_url, work_dir, request_id, provider_key, decoy_key, client_key, upstream, validation,
        )

        phase = "curl_replay"
        replay_command = command.replace(
            REDACTED_MESSAGE, json.dumps(REPLAY_MESSAGE, ensure_ascii=False)[1:-1],
        )
        add_check(validation, "redacted_message_replaced_for_replay",
                  REDACTED_MESSAGE not in replay_command and ORIGINAL_MARKER not in replay_command,
                  "replay substitutes synthetic message text without restoring the original private request")
        exit_code, stdout, response_headers = execute_command(replay_command, work_dir, client_key)
        status_line = next((line for line in stdout.splitlines() if line.startswith("SMOKE_HTTP_STATUS:")), "")
        replay_status = status_line.partition(":")[2]
        add_check(validation, "curl_replay_succeeded", exit_code == 0 and replay_status == "200",
                  f"copied cURL returned HTTP {replay_status or 'unknown'} with exit code {exit_code}")
        replay_request_id = request_id_from_headers(response_headers)
        add_check(validation, "curl_replay_request_id_present", bool(replay_request_id),
                  "replayed request returned a new gateway history ID")
        add_check(validation, "curl_received_controlled_success", "controlled replay succeeded" in stdout,
                  "replay returned the controlled local fixture response")

        upstream_requests = upstream.snapshot()
        expected_upstream = dict(initial_request_payload())
        expected_upstream["model"] = SELECTED_MODEL
        expected_upstream["messages"] = [
            message | {"content": REPLAY_MESSAGE} if "content" in message else message
            for message in expected_upstream["messages"]
        ]
        add_check(validation, "only_selected_upstream_served_replay",
                  len(upstream_requests) == 2
                  and upstream_requests[1]["path"] == "/v1/chat/completions"
                  and upstream_requests[1]["selected_authorized"]
                  and not upstream_requests[1]["decoy_authorized"]
                  and upstream_requests[1]["payload"] == expected_upstream
                  and upstream_requests[1]["status"] == 200,
                  "replay uses the selected provider key and preserves all original upstream parameters")

        phase = "retained_artifact_audit"
        leaks = []
        for path in artifacts.rglob("*"):
            if not path.is_file():
                continue
            data = path.read_bytes()
            if any(value.encode("utf-8") in data for value in sensitive_values):
                leaks.append(path)
        if leaks:
            for path in leaks:
                path.unlink(missing_ok=True)
            raise SmokeFailure("sensitive_content_found_in_retained_artifact")
        add_check(validation, "retained_artifacts_are_sanitized", True,
                  "retained evidence contains no fixture message, credentials, cookie, or query secret")
        validation["status"] = "passed"
    except BaseException as error:
        validation["status"] = "failed"
        validation["failure"] = f"{phase} failed ({type(error).__name__})"
        failure_detail = str(error)
        for value in sensitive_values:
            failure_detail = failure_detail.replace(value, "[REDACTED]")
        validation["failure_detail"] = failure_detail[-12000:]
    finally:
        if gateway is not None:
            if gateway.poll() is None:
                gateway.terminate()
            try:
                gateway.wait(timeout=5)
            except subprocess.TimeoutExpired:
                gateway.kill()
                gateway.wait(timeout=5)
        try:
            upstream.stop()
        except Exception:
            validation["status"] = "failed"
            validation["failure"] = "upstream_cleanup_failed"
        shutil.rmtree(work_dir, ignore_errors=True)
        validation["script_exit_code"] = 0 if validation["status"] == "passed" else 1
        write_validation(artifacts / "validation.json", validation)

    if validation["status"] == "passed":
        print(f"Router history cURL smoke passed; artifacts: {artifacts}; smoke_exit_code=0")
        return 0
    print(f"Router history cURL smoke failed; sanitized details: {artifacts / 'validation.json'}; smoke_exit_code=1",
          file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
