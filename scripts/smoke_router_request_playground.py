#!/usr/bin/env python3
"""Smoke-test the live request panel and copied cURL against local fixtures."""

from __future__ import annotations

import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from typing import Any
from urllib.error import URLError
from urllib.parse import urlsplit
from urllib.request import ProxyHandler, build_opener


ROOT = Path(__file__).resolve().parents[1]
FIXTURE_SCRIPT = ROOT / "examples" / "request_playground" / "upstream.py"
SUCCESS_ALIAS = "request-playground-fixture-success"
REJECTION_ALIAS = "request-playground-fixture-rejection"
INTERRUPTION_ALIAS = "request-playground-fixture-interruption"
SUCCESS_MODEL = "request-playground-fixture-model"
REJECTION_MODEL = "request-playground-fixture-rejection-model"
INTERRUPTION_MODEL = "request-playground-fixture-interruption-model"
SUCCESS_RESPONSE = "Local fixture completed the streaming request."
INTERRUPTED_RESPONSE = "Local fixture returned a partial response."
PROMPTS = {
    "success": "request playground smoke success " + secrets.token_hex(8),
    "rejection": "request playground smoke rejection " + secrets.token_hex(8),
    "interruption": "request playground smoke interruption " + secrets.token_hex(8),
}
CLIENT_KEY = "router-request-playground-client-" + secrets.token_hex(16)
ARTIFACT_PREFIX = "router-request-playground-smoke-"


class SmokeFailure(RuntimeError):
    pass


def temp_root() -> Path:
    configured = os.environ.get("TMPDIR")
    root = Path(configured).expanduser() if configured else Path(tempfile.gettempdir())
    root.mkdir(parents=True, exist_ok=True)
    return root.resolve()


def artifact_directory() -> Path:
    return Path(tempfile.mkdtemp(prefix=ARTIFACT_PREFIX, dir=temp_root())).resolve()


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def check(validation: dict[str, Any], name: str, passed: bool, detail: str) -> None:
    validation["checks"].append({"name": name, "passed": bool(passed), "detail": detail})
    if not passed:
        raise SmokeFailure(name)


def wait_for_http(process: subprocess.Popen[Any], url: str, failure_name: str) -> None:
    opener = build_opener(ProxyHandler({}))
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise SmokeFailure(f"{failure_name}_exited_early")
        try:
            with opener.open(url, timeout=1) as response:
                if response.status == 200:
                    return
        except (OSError, URLError):
            time.sleep(0.1)
    raise SmokeFailure(f"{failure_name}_not_ready")


def request_summary(request: Any) -> dict[str, Any] | None:
    path = urlsplit(request.url).path
    if path not in ("/v1/models", "/v1/chat/completions"):
        return None
    try:
        headers = request.all_headers()
    except Exception:
        headers = {}
    model = None
    stream = None
    if path == "/v1/chat/completions":
        try:
            body = json.loads(request.post_data or "{}")
        except (json.JSONDecodeError, TypeError):
            body = {}
        if isinstance(body, dict):
            if isinstance(body.get("model"), str):
                model = body["model"]
            if isinstance(body.get("stream"), bool):
                stream = body["stream"]
    return {
        "method": request.method,
        "path": path,
        "model": model,
        "stream": stream,
        "authorization_header_present": "authorization" in headers,
        "diagnostics_header_present": "x-gateway-trial-diagnostics" in headers,
    }


def run_browser_scenarios(context: dict[str, Any], gateway_url: str, artifacts: Path) -> str:
    try:
        from playwright.sync_api import sync_playwright
    except ImportError as error:
        raise SmokeFailure("playwright_unavailable") from error

    playwright = sync_playwright().start()
    context["playwright"] = playwright
    browser = playwright.chromium.launch(headless=True)
    context["browser"] = browser
    browser_context = browser.new_context(
        viewport={"width": 1440, "height": 1000},
        permissions=["clipboard-read", "clipboard-write"],
    )
    page = browser_context.new_page()
    context["page"] = page

    def record_request(request: Any) -> None:
        summary = request_summary(request)
        if summary is not None:
            context["browser_requests"].append(summary)

    def record_response(response: Any) -> None:
        summary = request_summary(response.request)
        if summary is not None:
            summary["status"] = response.status
            context["browser_responses"].append(summary)

    page.on("request", record_request)
    page.on("response", record_response)
    page.on("console", lambda message: context["console_events"].append({"type": message.type}))
    page.on("pageerror", lambda error: context["page_errors"].append({"type": type(error).__name__}))
    page.on("requestfailed", lambda request: context["request_failures"].append({
        "method": request.method,
        "path": urlsplit(request.url).path,
    }))

    page.goto(gateway_url, wait_until="domcontentloaded", timeout=30000)
    page.locator("#connection-check-load").click()
    model_select = page.locator('[data-testid="console-chat-model"]')
    expected_models = (SUCCESS_ALIAS, REJECTION_ALIAS, INTERRUPTION_ALIAS)
    for model in expected_models:
        page.wait_for_function(
            "Array.from(document.querySelector('[data-testid=\\\"console-chat-model\\\"]').options)"
            f".some((option) => option.value === {json.dumps(model)})",
            timeout=15000,
        )
    check(context["validation"], "fixture_models_loaded", True,
          "the gateway exposed success, rejection, and interruption fixture aliases")
    page.screenshot(path=str(artifacts / "request-panel.png"), full_page=True)

    prompt = page.locator('[data-testid="console-chat-input"]')
    send = page.locator('[data-testid="console-chat-send"]')
    assistant_message = page.locator('[data-testid="console-chat-message-assistant"]')
    error_message = page.locator('[data-testid="console-chat-error"]')
    incomplete = page.locator('[data-testid="console-chat-incomplete"]')

    model_select.select_option(SUCCESS_ALIAS)
    prompt.fill(PROMPTS["success"])
    send.click()
    page.wait_for_function(
        "document.querySelector('[data-testid=\\\"console-chat-message-assistant\\\"]').textContent"
        f" === {json.dumps(SUCCESS_RESPONSE)}",
        timeout=15000,
    )
    check(context["validation"], "live_stream_completed", assistant_message.inner_text() == SUCCESS_RESPONSE
          and error_message.is_hidden(), "the panel displayed a complete streamed fixture response")

    copy_button = page.locator('[data-testid="console-chat-copy-curl"]')
    copy_button.click()
    page.wait_for_function(
        "document.querySelector('#connection-check-copy-status').textContent.includes('已复制')",
        timeout=5000,
    )
    copied_curl = page.evaluate("navigator.clipboard.readText()")
    check(context["validation"], "copy_curl_available", bool(copied_curl),
          "the panel copied a non-empty cURL command")
    check(context["validation"], "copied_curl_uses_client_key_variable",
          'Authorization: Bearer ${GATEWAY_API_KEY}' in copied_curl,
          "the copied command references the gateway client-key environment variable")
    check(context["validation"], "copied_curl_omits_trial_diagnostics",
          "x-gateway-trial-diagnostics" not in copied_curl.lower(),
          "the copied command omits the trial-diagnostics header")

    model_select.select_option(REJECTION_ALIAS)
    prompt.fill(PROMPTS["rejection"])
    send.click()
    page.wait_for_function(
        "!document.querySelector('[data-testid=\\\"console-chat-error\\\"]').hidden",
        timeout=15000,
    )
    check(context["validation"], "upstream_rejection_shown", error_message.is_visible(),
          "the panel surfaced the fixture's HTTP 503 rejection")
    rejection_responses = [
        response for response in context["browser_responses"]
        if response.get("path") == "/v1/chat/completions" and response.get("model") == REJECTION_ALIAS
    ]
    check(context["validation"], "upstream_rejection_is_5xx",
          bool(rejection_responses) and rejection_responses[-1].get("status", 0) >= 500,
          "the rejected live request returned an HTTP 5xx response")

    model_select.select_option(INTERRUPTION_ALIAS)
    prompt.fill(PROMPTS["interruption"])
    send.click()
    page.wait_for_function(
        "!document.querySelector('[data-testid=\\\"console-chat-error\\\"]').hidden"
        " && !document.querySelector('[data-testid=\\\"console-chat-incomplete\\\"]').hidden",
        timeout=15000,
    )
    check(context["validation"], "interrupted_stream_marked_incomplete",
          incomplete.is_visible() and assistant_message.inner_text() == INTERRUPTED_RESPONSE,
          "the panel retained partial text and marked the response incomplete")

    chat_requests = [entry for entry in context["browser_requests"] if entry["path"] == "/v1/chat/completions"]
    check(context["validation"], "panel_omits_auth_and_trial_diagnostics",
          bool(chat_requests) and all(not entry["authorization_header_present"]
                                      and not entry["diagnostics_header_present"] for entry in chat_requests),
          "live panel requests contain neither client authorization nor trial diagnostics")
    return copied_curl


def replay_curl(context: dict[str, Any], copied_curl: str, work_dir: Path) -> None:
    environment = os.environ.copy()
    environment["TMPDIR"] = str(work_dir)
    environment["GATEWAY_API_KEY"] = CLIENT_KEY
    result = subprocess.run(
        ["bash", "-o", "pipefail", "-c", copied_curl],
        cwd=work_dir,
        env=environment,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    check(context["validation"], "copied_curl_replay_succeeds", result.returncode == 0,
          "the copied command completed successfully against the local gateway")
    check(context["validation"], "copied_curl_replay_stream_completes",
          "data: [DONE]" in result.stdout and SUCCESS_RESPONSE in result.stdout,
          "the copied command received the complete fixture SSE response")


def stop_process(process: subprocess.Popen[Any] | None) -> int | None:
    if process is None:
        return None
    if process.poll() is None:
        process.terminate()
    try:
        return process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        return process.wait(timeout=5)


def main() -> int:
    artifacts = artifact_directory()
    work_dir = Path(tempfile.mkdtemp(prefix="router-request-playground-work-", dir=temp_root()))
    validation: dict[str, Any] = {"status": "running", "checks": []}
    provider_key = "router-request-playground-upstream-" + secrets.token_hex(16)
    context: dict[str, Any] = {
        "validation": validation,
        "browser_requests": [],
        "browser_responses": [],
        "console_events": [],
        "page_errors": [],
        "request_failures": [],
        "gateway": None,
        "fixture": None,
        "playwright": None,
        "browser": None,
        "page": None,
    }
    phase = "setup"
    try:
        gateway_port = free_port()
        fixture_port = free_port()
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        fixture_url = f"http://127.0.0.1:{fixture_port}"
        binary_path = work_dir / "llm-router"
        config_path = work_dir / "gateway.yaml"
        config_path.write_text(
            f'''server:\n  address: "127.0.0.1:{gateway_port}"\n\nproviders:\n  - name: router-request-playground-smoke\n    base_url: {fixture_url}/v1\n    api_key: {provider_key}\n    models:\n      - alias: {SUCCESS_ALIAS}\n        model: {SUCCESS_MODEL}\n      - alias: {REJECTION_ALIAS}\n        model: {REJECTION_MODEL}\n      - alias: {INTERRUPTION_ALIAS}\n        model: {INTERRUPTION_MODEL}\n''',
            encoding="utf-8",
        )
        environment = os.environ.copy()
        environment["TMPDIR"] = str(work_dir)

        phase = "gateway_build"
        build = subprocess.run(
            ["go", "build", "-o", str(binary_path), "./cmd/llm-router"],
            cwd=ROOT,
            env=environment,
            capture_output=True,
            text=True,
            timeout=600,
            check=False,
        )
        check(validation, "gateway_build_succeeds", build.returncode == 0 and binary_path.is_file(),
              "the local gateway binary built successfully")

        phase = "fixture_start"
        context["fixture"] = subprocess.Popen(
            [sys.executable, "-B", str(FIXTURE_SCRIPT), "--port", str(fixture_port)],
            cwd=ROOT,
            env=environment,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        wait_for_http(context["fixture"], fixture_url + "/health", "fixture")

        phase = "gateway_start"
        with (work_dir / "gateway.log").open("w", encoding="utf-8") as log_file:
            context["gateway"] = subprocess.Popen(
                [str(binary_path), "--config", str(config_path)],
                cwd=work_dir,
                env=environment,
                stdout=log_file,
                stderr=subprocess.STDOUT,
            )
            wait_for_http(context["gateway"], gateway_url + "/v1/models", "gateway")

        phase = "browser_scenarios"
        copied_curl = run_browser_scenarios(context, gateway_url, artifacts)
        phase = "curl_replay"
        replay_curl(context, copied_curl, work_dir)
        validation["status"] = "passed"
    except BaseException as error:
        validation["status"] = "failed"
        validation["failure"] = f"{phase}:{type(error).__name__}"
    finally:
        page = context.get("page")
        if page is not None:
            try:
                page.close()
            except Exception:
                pass
        browser = context.get("browser")
        if browser is not None:
            try:
                browser.close()
            except Exception:
                pass
        playwright = context.get("playwright")
        if playwright is not None:
            try:
                playwright.stop()
            except Exception:
                pass
        validation["gateway_exit_code"] = stop_process(context.get("gateway"))
        validation["fixture_exit_code"] = stop_process(context.get("fixture"))
        shutil.rmtree(work_dir, ignore_errors=True)

        validation["browser_summary"] = {
            "requests": context["browser_requests"],
            "responses": context["browser_responses"],
            "console_event_types": [event["type"] for event in context["console_events"]],
            "page_errors": context["page_errors"],
            "request_failures": context["request_failures"],
        }
        markers = [provider_key, CLIENT_KEY, *PROMPTS.values(), SUCCESS_RESPONSE, INTERRUPTED_RESPONSE]
        leaks = []
        for path in artifacts.rglob("*"):
            if path.is_file():
                try:
                    contents = path.read_bytes()
                except OSError:
                    continue
                if any(marker.encode("utf-8") in contents for marker in markers):
                    leaks.append(path)
        for path in leaks:
            path.unlink(missing_ok=True)
        if leaks:
            validation["status"] = "failed"
            validation["failure"] = "artifact_redaction_check_failed"
        validation["status"] = "passed" if validation["status"] == "passed" else "failed"
        validation["script_exit_code"] = 0 if validation["status"] == "passed" else 1
        (artifacts / "validation.json").write_text(
            json.dumps(validation, ensure_ascii=False, indent=2) + "\n",
            encoding="utf-8",
        )

    if validation["status"] == "passed":
        print(f"Router request playground smoke passed; artifacts: {artifacts}; smoke_exit_code=0")
        return 0
    print(f"Router request playground smoke failed; sanitized details: {artifacts / 'validation.json'}; smoke_exit_code=1",
          file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
