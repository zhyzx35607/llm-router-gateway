#!/usr/bin/env python3
"""从真实仪表盘复制 cURL，并对仅监听本机的网关执行冒烟测试。

需要 Go、curl、Python Playwright 和已安装的 Chromium；脚本不会下载浏览器。
使用 --artifact-dir 或 CLIENT_QUICKSTART_ARTIFACT_DIR 指定证据目录，
否则在 TMPDIR 下创建目录，保留完整日志、截图及验证结果。
"""

import argparse
from contextlib import ExitStack
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shlex
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from urllib.error import URLError
from urllib.request import ProxyHandler, build_opener


CLIENT_KEY = "quickstart-local-client-identifier"
PROVIDER_KEY = "quickstart-local-provider-credential"
MODELS = {"quickstart-chat": "fixture-chat-model", "quickstart-error": "fixture-error-model"}
ERROR_BODY = {"error": {"message": "Local fixture upstream failure", "type": "fixture_error", "code": "fixture_unavailable"}}
SYSTEM_PROMPT = "Return the exact local fixture echo."


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def make_provider(history, history_lock):
    class Provider(BaseHTTPRequestHandler):
        def respond(self, status, body, content_type="application/json"):
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            self.wfile.flush()

        def do_GET(self):
            with history_lock:
                history.append({"method": self.command, "path": self.path})
            self.respond(404, b'{"error":"unexpected fixture request"}')

        def do_POST(self):
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
            authorization = self.headers.get_all("Authorization", [])
            with history_lock:
                history.append({"method": self.command, "path": self.path, "authorization": authorization, "body": body})
            if self.path != "/v1/chat/completions":
                self.respond(404, b'{"error":"unexpected fixture path"}')
                return
            if authorization != [f"Bearer {PROVIDER_KEY}"]:
                self.respond(401, b'{"error":"wrong provider credential"}')
                return
            if body["model"] == MODELS["quickstart-error"]:
                self.respond(503, json.dumps(ERROR_BODY).encode("utf-8"))
                return
            answer = "Local fixture echo:\n" + body["messages"][-1]["content"]
            usage = {"prompt_tokens": 7, "completion_tokens": 5, "total_tokens": 12}
            if not body.get("stream"):
                response = {
                    "id": "chatcmpl-quickstart-local", "object": "chat.completion", "created": 0,
                    "model": body["model"], "choices": [{"index": 0, "message": {"role": "assistant", "content": answer}, "finish_reason": "stop"}],
                    "usage": usage,
                }
                self.respond(200, json.dumps(response, ensure_ascii=False).encode("utf-8"))
                return
            events = [
                {"choices": [{"index": 0, "delta": {"role": "assistant"}}]},
                {"choices": [{"index": 0, "delta": {"content": answer[:12]}}]},
                {"choices": [{"index": 0, "delta": {"content": answer[12:]}, "finish_reason": "stop"}]},
                {"choices": [], "usage": usage},
                "[DONE]",
            ]
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.end_headers()
            for event in events:
                data = event if isinstance(event, str) else json.dumps(event, ensure_ascii=False)
                self.wfile.write(("data: " + data + "\n\n").encode("utf-8"))
                self.wfile.flush()
                time.sleep(0.15)

        def log_message(self, format_string, *args):
            return

    return ThreadingHTTPServer(("127.0.0.1", 0), Provider)


def stop_gateway(process):
    if process.poll() is None:
        process.terminate()
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait(timeout=5)


def stop_provider(provider, thread):
    provider.shutdown()
    provider.server_close()
    thread.join(timeout=5)


def execute_copied_command(command, case_dir, environment):
    lines = []
    arrivals = []
    started = time.monotonic()
    with (case_dir / "stderr.txt").open("w", encoding="utf-8") as stderr:
        with subprocess.Popen(
            ["bash", "-o", "errexit", "-o", "pipefail"], cwd=case_dir, env=environment,
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=stderr,
            text=True, encoding="utf-8", start_new_session=True,
        ) as process:
            def observe_output():
                for line in process.stdout:
                    lines.append(line)
                    if line.startswith("data:"):
                        arrivals.append({"elapsed_seconds": round(time.monotonic() - started, 6), "data": line[5:].strip()})

            observer = threading.Thread(target=observe_output, daemon=True)
            observer.start()
            try:
                process.stdin.write(command)
                process.stdin.close()
                process.wait(timeout=20)
            except BaseException:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait(timeout=5)
                raise
            finally:
                observer.join(timeout=5)
                (case_dir / "stdout.txt").write_text("".join(lines), encoding="utf-8")
                write_json(case_dir / "sse-timeline.json", arrivals)
    return subprocess.CompletedProcess(
        process.args, process.returncode, "".join(lines), (case_dir / "stderr.txt").read_text(encoding="utf-8"),
    ), arrivals


def run_smoke(output_dir, validation, history, browser_events, report, verify):
    from playwright.sync_api import expect, sync_playwright

    repo_root = Path(__file__).resolve().parent.parent
    with tempfile.TemporaryDirectory(prefix="client-quickstart-runtime-") as temporary, ExitStack() as resources:
        runtime = Path(temporary)
        binary = runtime / "llm-router"
        with (output_dir / "build.log").open("w", encoding="utf-8") as build_log:
            build = subprocess.run(
                ["go", "build", "-o", str(binary), "./cmd/llm-router"], cwd=repo_root,
                env=dict(os.environ, GOPROXY="off", GOSUMDB="off", GOTOOLCHAIN="local"),
                stdout=build_log, stderr=subprocess.STDOUT, text=True, timeout=600,
            )
        report(f"go build exit: {build.returncode}\n{(output_dir / 'build.log').read_text(encoding='utf-8')}")
        verify("gateway builds without network access", build.returncode == 0, "See build.log")
        local_env = {"PATH": os.environ["PATH"], "HOME": temporary, "TMPDIR": temporary, "LANG": "C.UTF-8", "NO_PROXY": "*"}
        if os.environ.get("PLAYWRIGHT_BROWSERS_PATH"):
            local_env["PLAYWRIGHT_BROWSERS_PATH"] = os.environ["PLAYWRIGHT_BROWSERS_PATH"]
        curl_home = runtime / "curl"
        curl_home.mkdir()
        (curl_home / ".curlrc").write_text(
            'dump-header = "response.headers"\nconnect-timeout = 3\nmax-time = 15\nsilent\nshow-error\nnoproxy = "*"\n',
            encoding="utf-8",
        )
        history_lock = threading.Lock()
        provider = make_provider(history, history_lock)
        thread = threading.Thread(target=provider.serve_forever, daemon=True)
        thread.start()
        resources.callback(stop_provider, provider, thread)
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            address = f"127.0.0.1:{listener.getsockname()[1]}"
        gateway_url = "http://" + address
        validation["gateway_url"] = gateway_url
        validation["upstream_url"] = f"http://127.0.0.1:{provider.server_port}/v1"
        config = runtime / "gateway.yaml"
        config.write_text(json.dumps({
            "server": {"address": address},
            "providers": [{
                "name": "quickstart-local", "base_url": validation["upstream_url"],
                "api_key": "${QUICKSTART_PROVIDER_KEY}",
                "models": [{"alias": alias, "model": model} for alias, model in MODELS.items()],
            }],
        }), encoding="utf-8")
        gateway_log = resources.enter_context((output_dir / "gateway.log").open("w", encoding="utf-8"))
        gateway = subprocess.Popen(
            [str(binary), "--config", str(config)], cwd=runtime,
            env=dict(local_env, QUICKSTART_PROVIDER_KEY=PROVIDER_KEY), stdout=gateway_log, stderr=subprocess.STDOUT,
        )
        resources.callback(stop_gateway, gateway)
        http = build_opener(ProxyHandler({}))
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            if gateway.poll() is not None:
                raise RuntimeError(f"Gateway exited during startup: {gateway.returncode}; see gateway.log")
            try:
                with http.open(gateway_url + "/v1/models", timeout=1) as response:
                    models = json.load(response)
                break
            except (OSError, URLError):
                time.sleep(0.1)
        else:
            raise TimeoutError("Gateway did not become ready; see gateway.log")
        write_json(output_dir / "models.json", models)
        verify("clients see public model aliases", {model["id"] for model in models["data"]} == set(MODELS), models)
        playwright = resources.enter_context(sync_playwright())
        browser = resources.enter_context(playwright.chromium.launch(headless=True, env=local_env))
        context = resources.enter_context(browser.new_context(viewport={"width": 1440, "height": 1100}))
        context.grant_permissions(["clipboard-read", "clipboard-write"], origin=gateway_url)

        def local_requests_only(route):
            if route.request.url.startswith(gateway_url + "/"):
                route.continue_()
            else:
                browser_events["blocked_requests"].append(route.request.url)
                route.abort()

        context.route("**/*", local_requests_only)
        page = context.new_page()
        page.set_default_timeout(30000)
        page.set_default_navigation_timeout(30000)
        page.on("pageerror", lambda error: browser_events["page_errors"].append(str(error)))
        page.on("console", lambda message: browser_events["console_errors"].append(message.text) if message.type == "error" else None)
        page.on("response", lambda response: browser_events["http_errors"].append({"url": response.url, "status": response.status}) if response.status >= 400 else None)
        try:
            page.goto(gateway_url + "/#request-curl", wait_until="domcontentloaded")
            expect(page.locator("#request-curl-model")).to_be_enabled()
            for name, alias, stream, expected_status in (
                ("json", "quickstart-chat", False, 200),
                ("stream", "quickstart-chat", True, 200),
                ("error", "quickstart-error", False, 503),
            ):
                case_dir = output_dir / name
                case_dir.mkdir(exist_ok=True)
                prompt = f'{name}: 中文第一行\n第二行：\'单引号\' 和 "双引号"；反斜杠 \\、变量 ${{value}}、反引号 `、& 与 <tag>'
                payload = {"model": alias, "messages": [{"role": "system", "content": SYSTEM_PROMPT}, {"role": "user", "content": prompt}], "temperature": 0, "max_tokens": 48, "stream": stream}
                page.locator("#request-curl-model").select_option(alias)
                page.locator("#request-curl-temperature").fill("0")
                page.locator("#request-curl-max-tokens").fill("48")
                stream_toggle = page.locator("#request-curl-stream")
                if stream_toggle.is_checked() != stream:
                    page.locator('label[for="request-curl-stream"]').click()
                verify(f"{name}: visible stream control matches request", stream_toggle.is_checked() == stream, stream_toggle.is_checked())
                page.locator("#request-curl-system").fill(SYSTEM_PROMPT)
                page.locator("#request-curl-message").fill(prompt)
                with history_lock:
                    previous_count = len(history)
                with page.expect_response(lambda response: response.url == gateway_url + "/dashboard/api/request-curl" and response.request.method == "POST") as generated:
                    page.locator("#request-curl-generate").click()
                verify(f"{name}: UI generates examples", generated.value.status == 200, f"HTTP {generated.value.status}")
                page.locator("#request-curl-tab-curl").click()
                page.evaluate("() => navigator.clipboard.writeText('clipboard smoke sentinel')")
                page.locator("#request-curl-copy").click()
                expect(page.locator("#request-curl-status")).to_have_text("代码已复制。")
                command = page.evaluate("() => navigator.clipboard.readText()")
                verify(f"{name}: real clipboard matches displayed cURL", bool(command) and command == page.locator("#request-curl-code code").text_content() == generated.value.json()["curl"], "Read navigator.clipboard after clicking Copy; no clipboard mocks")
                (case_dir / "command.sh").write_text(command + "\n", encoding="utf-8")
                parts = shlex.split(command)
                verify(f"{name}: cURL targets gateway /v1 exactly once", parts[parts.index("--url") + 1] == gateway_url + "/v1/chat/completions", command)
                verify(f"{name}: cURL preserves public alias and request", json.loads(parts[parts.index("--data-raw") + 1]) == payload, payload)
                verify(f"{name}: cURL uses safe client identifier placeholder", "${GATEWAY_API_KEY:?" in command and "${GATEWAY_API_KEY}" in command and CLIENT_KEY not in command and PROVIDER_KEY not in command, command)
                verify(f"{name}: cURL exposes HTTP failures and streaming mode", "--fail-with-body" in parts and ("-N" in parts) == stream, command)
                with history_lock:
                    verify(f"{name}: generate and Copy do not call upstream", len(history) == previous_count, f"upstream requests: {len(history)}")
                report(f"\n{name.upper()} copied command (executed verbatim):\n{command}")
                completed, arrivals = execute_copied_command(
                    command, case_dir, dict(local_env, CURL_HOME=str(curl_home), GATEWAY_API_KEY=CLIENT_KEY),
                )
                headers = (case_dir / "response.headers").read_text(encoding="utf-8")
                status = [int(line.split()[1]) for line in headers.splitlines() if line.startswith("HTTP/")][-1]
                validation["cases"].append({"name": name, "http_status": status, "curl_exit": completed.returncode, "client_model": alias, "upstream_model": MODELS[alias], "stream": stream})
                report(f"{name.upper()} curl exit: {completed.returncode}; HTTP {status}\nResponse headers:\n{headers}Response body:\n{completed.stdout}\ncurl stderr:\n{completed.stderr}")
                verify(f"{name}: HTTP status and curl exit match", status == expected_status and completed.returncode == (22 if expected_status >= 400 else 0), validation["cases"][-1])
                with history_lock:
                    requests = list(history[previous_count:])
                expected_body = dict(payload, model=MODELS[alias])
                if stream:
                    expected_body["stream_options"] = {"include_usage": True}
                verify(f"{name}: upstream receives one mapped request with only its provider credential", requests == [{"method": "POST", "path": "/v1/chat/completions", "authorization": [f"Bearer {PROVIDER_KEY}"], "body": expected_body}], requests)
                verify(f"{name}: response does not disclose either credential", all(key not in completed.stdout + completed.stderr for key in (CLIENT_KEY, PROVIDER_KEY)), "Only synthetic local credentials are used")
                if expected_status >= 400:
                    verify("error: upstream JSON body survives --fail-with-body", json.loads(completed.stdout) == ERROR_BODY, completed.stdout)
                elif stream:
                    events = [line[5:].strip() for line in completed.stdout.splitlines() if line.startswith("data:")]
                    write_json(output_dir / "stream-timeline.json", arrivals)
                    report("SSE arrival timeline:\n" + json.dumps(arrivals, ensure_ascii=False, indent=2))
                    verify("stream: final SSE event is [DONE]", bool(events) and events[-1] == "[DONE]" and events.count("[DONE]") == 1, events)
                    content_arrivals = [event["elapsed_seconds"] for event in arrivals[:-1] if any(choice.get("delta", {}).get("content") for choice in json.loads(event["data"]).get("choices", []))]
                    verify("stream: content chunks arrive separately before [DONE]", len(content_arrivals) >= 2 and content_arrivals[1] - content_arrivals[0] >= 0.05 and arrivals[-1]["elapsed_seconds"] - content_arrivals[0] >= 0.1, arrivals)
                    answer = "".join(choice.get("delta", {}).get("content", "") for event in events[:-1] for choice in json.loads(event).get("choices", []))
                    verify("stream: exact echo survives SSE", answer == "Local fixture echo:\n" + prompt, answer)
                else:
                    response = json.loads(completed.stdout)
                    verify("json: exact echo survives forwarding", response["choices"][0]["message"]["content"] == "Local fixture echo:\n" + prompt, response)
            verify("browser has no errors or nonlocal requests", not any(browser_events.values()), browser_events)
            verify("only the three copied commands reach upstream", len(history) == 3, f"upstream requests: {len(history)}")
        finally:
            prior_failure = sys.exc_info()[0] is not None
            try:
                page.locator("#request-curl").screenshot(path=str(output_dir / "screenshot.png"), timeout=15000)
            except Exception as error:
                report(f"Screenshot failed: {error}")
                if not prior_failure:
                    raise


def main():
    parser = argparse.ArgumentParser(description="在真实仪表盘中复制并执行 cURL，验证本机网关与上游。")
    parser.add_argument("--artifact-dir", default=os.environ.get("CLIENT_QUICKSTART_ARTIFACT_DIR"), help="证据输出目录；默认读取 CLIENT_QUICKSTART_ARTIFACT_DIR，未设置时在 TMPDIR 下创建")
    args = parser.parse_args()
    if os.environ.get("TMPDIR"):
        Path(os.environ["TMPDIR"]).mkdir(parents=True, exist_ok=True)
    output_dir = Path(args.artifact_dir).expanduser() if args.artifact_dir else Path(tempfile.mkdtemp(prefix="client-quickstart-smoke-"))
    output_dir.mkdir(parents=True, exist_ok=True)
    output_dir = output_dir.resolve()
    validation = {"status": "running", "checks": [], "cases": [], "artifact_dir": str(output_dir)}
    history = []
    browser_events = {"page_errors": [], "console_errors": [], "http_errors": [], "blocked_requests": []}
    transcript = []

    def report(message):
        transcript.append(message)
        print(message, flush=True)

    def verify(name, condition, detail):
        validation["checks"].append({"name": name, "passed": bool(condition), "detail": detail})
        report(f"{'PASS' if condition else 'FAIL'} {name}")
        if not condition:
            raise AssertionError(f"{name}: {detail}")

    def interrupted(signum, frame):
        raise KeyboardInterrupt(f"Received signal {signum}")

    signal.signal(signal.SIGTERM, interrupted)
    report(f"Client quickstart smoke artifacts: {output_dir}")
    try:
        run_smoke(output_dir, validation, history, browser_events, report, verify)
        validation["status"] = "passed"
    except (Exception, KeyboardInterrupt):
        validation["status"] = "failed"
        validation["error"] = traceback.format_exc()
        report(validation["error"])
    finally:
        write_json(output_dir / "upstream-requests.json", history)
        write_json(output_dir / "browser-events.json", browser_events)
        write_json(output_dir / "validation.json", validation)
        report(f"Client quickstart smoke {validation['status']}. Artifacts: {output_dir}")
        (output_dir / "run.log").write_text("\n".join(transcript) + "\n", encoding="utf-8")
    return 0 if validation["status"] == "passed" else 1


if __name__ == "__main__":
    raise SystemExit(main())
