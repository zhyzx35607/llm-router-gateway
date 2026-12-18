#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_root="${TMPDIR:-/tmp}"
mkdir -p "$tmp_root"
if [[ -n "${CONSOLE_CHAT_CURL_ARTIFACT_DIR:-}" ]]; then
  artifact_dir="$CONSOLE_CHAT_CURL_ARTIFACT_DIR"
  mkdir -p "$artifact_dir"
else
  artifact_dir="$(mktemp -d "$tmp_root/console-chat-curl-smoke.XXXXXX")"
fi

printf 'Failed-chat cURL smoke artifacts: %s\n' "$artifact_dir"
exec python3 -B - "$repo_root" "$artifact_dir" "$tmp_root" <<'PY'
import json
import os
from pathlib import Path
import re
import secrets
import shlex
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import URLError
from urllib.request import ProxyHandler, build_opener


ALIAS = "console-chat-curl-smoke"
UPSTREAM_MODEL = "fixture-console-chat-curl"
PROMPT = '请原样回显：中文；单引号 \'；双引号 "；反斜杠 \\；${value}；反引号 `；& 与 <标签>。\n下一行继续复现。'
PROVIDER_ENV = "CONSOLE_CHAT_CURL_SMOKE_PROVIDER_KEY"
CLIENT_KEY_ENV = "GATEWAY_API_KEY"


def available_port():
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        return reservation.getsockname()[1]


def verify(context, name, condition, detail):
    context["checks"].append({"name": name, "passed": bool(condition), "detail": detail})
    if not condition:
        raise AssertionError(f"{name}: {detail}")


def wait_for_gateway(process, gateway_url, timeout=30):
    opener = build_opener(ProxyHandler({}))
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            with opener.open(gateway_url + "/v1/models", timeout=1) as response:
                if response.status == 200:
                    return
        except (OSError, URLError) as error:
            last_error = error
            time.sleep(0.1)
    raise TimeoutError(f"Gateway did not become ready: {last_error}")


def start_provider(context, provider_key):
    class ProviderHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def do_POST(self):
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                request = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                self.respond(400, {"error": {"message": "invalid JSON"}})
                return

            with context["upstream_lock"]:
                status = 503 if not context["upstream_requests"] else 200
                captured = {
                    "path": self.path,
                    "request": request,
                    "auth_matches_expected": self.headers.get("Authorization") == f"Bearer {provider_key}",
                    "status": status,
                }
                context["upstream_requests"].append(captured)
                request_number = len(context["upstream_requests"])
            context["upstream_events"].set()

            if self.path != "/v1/chat/completions":
                self.respond(404, {"error": {"message": "fixture path not found"}})
                return
            if request_number == 1:
                self.respond(503, {"error": {"message": "fixture deliberately rejected the first request"}})
                return

            payload = request.get("messages", [{}])[-1].get("content", "")
            frames = [
                f"data: {json.dumps({'choices': [{'delta': {'content': payload}}]}, ensure_ascii=False, separators=(',', ':'))}\n\n",
                f"data: {json.dumps({'choices': [], 'usage': {'prompt_tokens': 1, 'completion_tokens': 1, 'total_tokens': 2}}, separators=(',', ':'))}\n\n",
                "data: [DONE]\n\n",
            ]
            body = "".join(frames).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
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

    server = ThreadingHTTPServer(("127.0.0.1", 0), ProviderHandler)
    server.daemon_threads = True
    context["provider"] = server
    context["provider_thread"] = threading.Thread(target=server.serve_forever, daemon=True)
    context["provider_thread"].start()
    return server.server_port


def run_browser(context, gateway_url, browser_env, client_key):
    from playwright.sync_api import expect, sync_playwright

    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=True, env=browser_env)
        context["browser"] = browser
        page_context = browser.new_context(viewport={"width": 1440, "height": 1000})
        page_context.grant_permissions(["clipboard-read", "clipboard-write"], origin=gateway_url)
        page = page_context.new_page()
        context["page"] = page
        page.set_default_timeout(10000)

        browser_requests = []
        chat_responses = []
        browser_errors = []

        def record_request(request):
            if request.url == gateway_url + "/v1/chat/completions":
                body = json.loads(request.post_data or "{}")
                browser_requests.append(body)

        def record_response(response):
            if response.url == gateway_url + "/v1/chat/completions":
                chat_responses.append(response.status)

        page.on("request", record_request)
        page.on("response", record_response)
        page.on("console", lambda message: browser_errors.append(message.text) if message.type == "error" else None)
        page.on("pageerror", lambda error: browser_errors.append(str(error)))
        page.goto(gateway_url, wait_until="commit")
        expect(page.locator("#connection-check-load")).to_be_visible()

        page.locator("#connection-check-load").click()
        model = page.locator('[data-testid="console-chat-model"]')
        expect(model.locator(f'option[value="{ALIAS}"]')).to_have_count(1)
        model.select_option(ALIAS)
        prompt = page.locator('[data-testid="console-chat-input"]')
        prompt.fill(PROMPT)
        page.locator('[data-testid="console-chat-send"]').click()

        error = page.locator('[data-testid="console-chat-error"]')
        expect(error).to_be_visible(timeout=15000)
        expect(error).to_contain_text("503")
        expect(page.locator('[data-testid="console-chat-retry"]')).to_be_visible()
        expect(page.locator('[data-testid="console-chat-message-user"]')).to_have_text(PROMPT)
        page.locator("#connection-check").screenshot(
            path=str(context["artifact_dir"] / "failed-chat.png"),
            animations="disabled",
            timeout=30000,
        )

        with context["upstream_lock"]:
            upstream_after_failure = list(context["upstream_requests"])
        expected_browser_request = {
            "model": ALIAS,
            "messages": [{"role": "user", "content": PROMPT}],
            "stream": True,
        }
        verify(context, "browser sends one exact streaming request", browser_requests == [expected_browser_request],
               json.dumps(browser_requests, ensure_ascii=False))
        verify(context, "fixture rejects the browser request with HTTP 503",
               len(upstream_after_failure) == 1 and upstream_after_failure[0]["status"] == 503,
               json.dumps(upstream_after_failure, ensure_ascii=False))
        verify(context, "gateway authenticates the fixture request without exposing its key",
               upstream_after_failure[0]["auth_matches_expected"] is True,
               str(upstream_after_failure[0]["auth_matches_expected"]))
        verify(context, "browser observes the failed chat response", chat_responses == [503], str(chat_responses))

        copy_curl = page.locator('[data-testid="console-chat-copy-curl"]')
        expect(copy_curl).to_be_visible()
        copy_curl.click()
        expect(page.locator("#connection-check-copy-status")).to_contain_text("已复制")
        command = page.evaluate("() => navigator.clipboard.readText()")
        verify(context, "failed-state cURL command is copied to the browser clipboard",
               isinstance(command, str) and command.startswith("curl -N ")
               and "/v1/chat/completions" in command,
               "clipboard contains a cURL command for the gateway chat endpoint")
        verify(context, "opening cURL does not retry the failed chat", chat_responses == [503],
               str(chat_responses))
        with context["upstream_lock"]:
            upstream_after_generation = list(context["upstream_requests"])
        verify(context, "cURL generation does not call the provider",
               len(upstream_after_generation) == 1,
               f"provider requests: {len(upstream_after_generation)}")
        verify(context, "cURL command targets only this gateway chat endpoint",
               re.findall(r"https?://[^\s'\"\\]+", command) == [gateway_url + "/v1/chat/completions"],
               "command URL validated")
        verify(context, "cURL command keeps streaming enabled and uses a client-key placeholder",
               "curl -N " in command and '"Authorization: Bearer ${GATEWAY_API_KEY}"' in command,
               "stream flag and environment placeholder validated")
        verify(context, "generated command does not embed synthetic credentials",
               all(key not in command for key in context["secrets"]),
               "no synthetic credentials in cURL text")
        command_arguments = shlex.split(command)
        body_argument_index = command_arguments.index("--data-binary") + 1
        copied_request = json.loads(command_arguments[body_argument_index])
        verify(context, "copied command preserves the original Unicode and shell-special message",
               copied_request == expected_browser_request,
               json.dumps(copied_request, ensure_ascii=False))

        context["command"] = command
        context["artifact_dir"].joinpath("failed-chat-curl.sh").write_text(command + "\n", encoding="utf-8")
        run_env = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(context["artifact_dir"]),
            "TMPDIR": str(context["artifact_dir"]),
            "LANG": "C.UTF-8",
            CLIENT_KEY_ENV: client_key,
        }
        result = subprocess.run(
            ["bash"], input=command, text=True, cwd=context["artifact_dir"], env=run_env,
            capture_output=True, timeout=20,
        )
        output = result.stdout + result.stderr
        verify(context, "copied cURL executes successfully", result.returncode == 0,
               f"exit {result.returncode}; stderr={result.stderr[-1000:]}")
        verify(context, "cURL output does not expose synthetic credentials",
               all(key not in output for key in context["secrets"]),
               "no synthetic credentials in cURL output")

        with context["upstream_lock"]:
            final_upstream_requests = list(context["upstream_requests"])
        expected_upstream_request = {
            "model": UPSTREAM_MODEL,
            "messages": [{"role": "user", "content": PROMPT}],
            "stream": True,
            "stream_options": {"include_usage": True},
        }
        verify(context, "cURL execution sends exactly one matching upstream request",
               len(final_upstream_requests) == 2
               and final_upstream_requests[1]["request"] == expected_upstream_request
               and final_upstream_requests[1]["status"] == 200,
               json.dumps(final_upstream_requests, ensure_ascii=False))
        verify(context, "both upstream requests preserve the exact message and authentication boundary",
               all(event["request"].get("messages") == expected_upstream_request["messages"]
                   and event["auth_matches_expected"] for event in final_upstream_requests),
               "message and upstream auth validated")

        data = [line[6:] for line in result.stdout.splitlines() if line.startswith("data: ")]
        verify(context, "cURL output contains a complete SSE response",
               bool(data) and data[-1] == "[DONE]", "final SSE event is [DONE]")
        answer = "".join(
            choice.get("delta", {}).get("content", "")
            for event in (json.loads(item) for item in data[:-1])
            for choice in event.get("choices", [])
        )
        verify(context, "cURL response echoes the exact Unicode and quoted message", answer == PROMPT,
               "response message matches the original prompt" if answer == PROMPT else "response differs")
        verify(context, "browser and executed cURL produce only the expected chat calls",
               chat_responses == [503], f"browser chat responses={chat_responses}")
        expected_failure_message = "Failed to load resource: the server responded with a status of 503 (Service Unavailable)"
        unexpected_browser_errors = [error for error in browser_errors if error != expected_failure_message]
        verify(context, "browser reports no unexpected runtime errors", not unexpected_browser_errors,
               json.dumps(unexpected_browser_errors, ensure_ascii=False))

        page.locator("#connection-check").screenshot(
            path=str(context["artifact_dir"] / "failed-chat-curl.png"),
            animations="disabled",
            timeout=30000,
        )
        context["status"] = "passed"


def redact(value, secrets_to_redact):
    for secret in secrets_to_redact:
        value = value.replace(secret, "[redacted]")
    return value


def clean_artifacts(artifact_dir, secrets_to_redact):
    leaked_files = []
    for path in artifact_dir.rglob("*"):
        if not path.is_file():
            continue
        try:
            contents = path.read_bytes()
        except OSError:
            continue
        if any(secret.encode("utf-8") in contents for secret in secrets_to_redact):
            leaked_files.append(str(path.name))
            path.unlink(missing_ok=True)
    return leaked_files


def stop_process(process):
    if process is None or process.poll() is not None:
        return
    process.terminate()
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait(timeout=5)


def main():
    repo_root = Path(sys.argv[1]).resolve()
    artifact_dir = Path(sys.argv[2]).expanduser().resolve()
    tmp_root = Path(sys.argv[3]).expanduser().resolve()
    artifact_dir.mkdir(parents=True, exist_ok=True)
    work_dir = Path(tempfile.mkdtemp(prefix="console-chat-curl-work.", dir=tmp_root))
    provider_key = secrets.token_urlsafe(32)
    client_key = secrets.token_urlsafe(32)
    context = {
        "artifact_dir": artifact_dir,
        "checks": [],
        "secrets": [provider_key, client_key],
        "upstream_requests": [],
        "upstream_lock": threading.Lock(),
        "upstream_events": threading.Event(),
        "provider": None,
        "provider_thread": None,
        "gateway": None,
        "browser": None,
        "page": None,
        "status": "running",
    }
    failure = None
    gateway_log = work_dir / "gateway.log"
    try:
        gateway_port = available_port()
        provider_port = start_provider(context, provider_key)
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        gateway_binary = work_dir / "llm-router"
        config_path = work_dir / "gateway.yaml"
        context["gateway_url"] = gateway_url
        context["config_path"] = str(config_path)

        build = subprocess.run(
            ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
            cwd=repo_root, capture_output=True, text=True, timeout=600,
        )
        verify(context, "local gateway build succeeds", build.returncode == 0,
               redact((build.stdout + build.stderr)[-2000:], context["secrets"]))

        config_path.write_text(json.dumps({
            "server": {"address": f"127.0.0.1:{gateway_port}"},
            "providers": [{
                "name": "console-chat-curl-fixture",
                "base_url": f"http://127.0.0.1:{provider_port}/v1",
                "api_key": f"${{{PROVIDER_ENV}}}",
                "models": [{"alias": ALIAS, "model": UPSTREAM_MODEL}],
            }],
        }, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

        gateway_env = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(work_dir),
            "TMPDIR": str(work_dir),
            "LANG": "C.UTF-8",
            PROVIDER_ENV: provider_key,
        }
        with gateway_log.open("w", encoding="utf-8") as log_file:
            context["gateway"] = subprocess.Popen(
                [str(gateway_binary), "--config", str(config_path)], cwd=repo_root,
                env=gateway_env, stdout=log_file, stderr=subprocess.STDOUT,
            )
            wait_for_gateway(context["gateway"], gateway_url)

        browser_env = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(work_dir),
            "TMPDIR": str(work_dir),
            "LANG": "C.UTF-8",
        }
        run_browser(context, gateway_url, browser_env, client_key)
    except BaseException:
        failure = redact(traceback.format_exc(), context["secrets"])
        context["status"] = "failed"
    finally:
        stop_process(context.get("gateway"))
        browser = context.get("browser")
        if browser is not None:
            try:
                browser.close()
            except Exception:
                pass
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.locator("#connection-check").screenshot(
                        path=str(artifact_dir / "final-page.png"),
                        animations="disabled",
                        timeout=30000,
                    )
            except Exception:
                pass
        provider = context.get("provider")
        if provider is not None:
            provider.shutdown()
            provider.server_close()
        gateway_log.unlink(missing_ok=True)
        leaked_files = clean_artifacts(artifact_dir, context["secrets"])
        if leaked_files:
            failure = (failure + "\n" if failure else "") + (
                "Synthetic credential found in retained artifact(s); removed: " + ", ".join(leaked_files)
            )
            context["status"] = "failed"
        if failure:
            context["failure"] = failure
        result = {
            "status": context["status"],
            "gateway_url": context.get("gateway_url"),
            "checks": context["checks"],
        }
        if failure:
            result["failure"] = failure
        (artifact_dir / "validation.json").write_text(
            json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
        remaining_leaks = clean_artifacts(artifact_dir, context["secrets"])
        if remaining_leaks:
            (artifact_dir / "validation.json").write_text(json.dumps({
                "status": "failed",
                "failure": "Synthetic credential detected and removed from retained artifacts.",
                "removed_files": remaining_leaks,
                "checks": context["checks"],
            }, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        shutil.rmtree(work_dir, ignore_errors=True)

    if context["status"] == "passed":
        print(f"Failed-chat cURL smoke passed; artifacts retained at: {artifact_dir}")
        return 0
    print(f"Failed-chat cURL smoke failed; sanitized details: {artifact_dir / 'validation.json'}", file=sys.stderr)
    return 1


def exit_on_termination(*_args):
    raise SystemExit(1)


signal.signal(signal.SIGTERM, exit_on_termination)
sys.exit(main())
PY
