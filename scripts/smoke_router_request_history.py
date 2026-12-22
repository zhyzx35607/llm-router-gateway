#!/usr/bin/env python3
"""Smoke-test browser-local playground request summaries with a local gateway."""

import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import HTTPError
from urllib.request import ProxyHandler, Request, build_opener


MODEL_ALIAS = "request-history-local"
UPSTREAM_MODEL = "request-history-fixture-model"
UPSTREAM_KEY = "request-history-fixture-api-key"
REQUEST_MARKER = "request-history-fixture-private-request-body"
RESPONSE_MARKER = "request-history-fixture-private-response-body"


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def request_json(url, payload=None):
    data = None if payload is None else json.dumps(payload).encode("utf-8")
    headers = {"Content-Type": "application/json"} if data is not None else {}
    request = Request(url, data=data, headers=headers)
    opener = build_opener(ProxyHandler({}))
    try:
        response = opener.open(request, timeout=15)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        value = json.loads(body) if body else None
        return response.status, response.headers, value


def run():
    repo_root = Path(__file__).resolve().parents[1]
    tmp_root = Path(os.environ.get("TMPDIR") or tempfile.gettempdir()).resolve()
    tmp_root.mkdir(parents=True, exist_ok=True)
    artifacts = Path(os.environ.get("ROUTER_REQUEST_HISTORY_ARTIFACT_DIR") or tempfile.mkdtemp(
        prefix="router-request-history-", dir=tmp_root,
    )).resolve()
    artifacts.mkdir(parents=True, exist_ok=True)
    runtime = Path(tempfile.mkdtemp(prefix="runtime-", dir=tmp_root)).resolve()
    validation = {"status": "failed", "checks": [], "artifacts": str(artifacts)}
    upstream_requests = []
    upstream_lock = threading.Lock()
    gateway = None
    upstream = None
    browser_profile = None
    browser = None
    context = None
    playwright = None
    browser_errors = []
    browser_responses = []
    request_ids = []

    def check(name, condition, detail=None):
        validation["checks"].append({"name": name, "passed": bool(condition), "detail": detail})
        if not condition:
            raise AssertionError(f"{name}: {detail!r}")

    class FixtureHandler(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path == "/v1/models":
                return self.send_json(200, {"object": "list", "data": [{"id": UPSTREAM_MODEL}]})
            self.send_json(404, {"error": {"message": "not found"}})

        def do_POST(self):
            if self.path != "/v1/chat/completions":
                return self.send_json(404, {"error": {"message": "not found"}})
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
            authorized = self.headers.get("Authorization") == f"Bearer {UPSTREAM_KEY}"
            messages = body.get("messages", [])
            prompt = messages[-1].get("content", "") if messages else ""
            with upstream_lock:
                sequence = len(upstream_requests) + 1
                upstream_requests.append({
                    "sequence": sequence,
                    "authorized": authorized,
                    "model": body.get("model"),
                    "prompt_matches": prompt == REQUEST_MARKER,
                    "status": 200 if authorized and body.get("model") == UPSTREAM_MODEL else 401,
                })
            if not authorized or body.get("model") != UPSTREAM_MODEL:
                return self.send_json(401, {"error": {"message": "fixture authorization failed"}})
            return self.send_json(200, {
                "id": f"chatcmpl-request-history-{sequence}",
                "object": "chat.completion",
                "model": UPSTREAM_MODEL,
                "choices": [{
                    "index": 0,
                    "finish_reason": "stop",
                    "message": {"role": "assistant", "content": f"{RESPONSE_MARKER}-{sequence}"},
                }],
                "usage": {"prompt_tokens": 3, "completion_tokens": 4, "total_tokens": 7},
            })

        def send_json(self, status, value):
            payload = json.dumps(value).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)

        def log_message(self, *_args):
            pass

    try:
        upstream = ThreadingHTTPServer(("127.0.0.1", 0), FixtureHandler)
        upstream.daemon_threads = True
        threading.Thread(target=upstream.serve_forever, daemon=True).start()

        binary = runtime / "llm-router"
        with (artifacts / "build.log").open("w", encoding="utf-8") as output:
            build = subprocess.run(
                ["go", "build", "-o", str(binary), "./cmd/llm-router"],
                cwd=repo_root,
                stdout=output,
                stderr=subprocess.STDOUT,
                timeout=180,
                check=False,
            )
        check("build real local gateway", build.returncode == 0, {"exit_code": build.returncode})

        config_path = runtime / "gateway.yaml"
        write_json(config_path, {
            "server": {"address": "127.0.0.1:0"},
            "providers": [{
                "name": "Request history fixture",
                "base_url": f"http://127.0.0.1:{upstream.server_port}/v1",
                "api_key": UPSTREAM_KEY,
                "models": [{"alias": MODEL_ALIAS, "model": UPSTREAM_MODEL}],
            }],
        })
        gateway_log = artifacts / "gateway.log"
        gateway_env = {**os.environ, "HOME": str(runtime), "TMPDIR": str(tmp_root),
                       "XDG_CONFIG_HOME": str(runtime), "XDG_CACHE_HOME": str(runtime)}
        with gateway_log.open("w", encoding="utf-8") as output:
            gateway = subprocess.Popen(
                [str(binary), "--config", str(config_path)], cwd=runtime, env=gateway_env,
                stdout=output, stderr=subprocess.STDOUT,
            )
        opener = build_opener(ProxyHandler({}))
        deadline = time.monotonic() + 30
        gateway_url = None
        while time.monotonic() < deadline:
            if gateway.poll() is not None:
                raise RuntimeError(f"gateway exited early; see {gateway_log}")
            match = re.search(r"正在监听 (127\.0\.0\.1:\d+)", gateway_log.read_text(encoding="utf-8"))
            if match:
                candidate = "http://" + match.group(1)
                try:
                    with opener.open(candidate + "/v1/models", timeout=1) as response:
                        if response.status == 200:
                            gateway_url = candidate
                            break
                except OSError:
                    pass
            time.sleep(0.1)
        check("gateway serves local models endpoint", bool(gateway_url), gateway_url)

        try:
            from playwright.sync_api import expect, sync_playwright
        except ImportError as error:
            raise RuntimeError("Install Python Playwright first; this script does not download browsers.") from error

        browser_profile = Path(tempfile.mkdtemp(prefix="browser-", dir=tmp_root)).resolve()
        playwright = sync_playwright().start()
        executable = Path(playwright.chromium.executable_path)
        check("reuse an installed Chromium", executable.is_file(), str(executable))
        browser = playwright.chromium
        context = browser.launch_persistent_context(
            str(browser_profile),
            headless=True,
            executable_path=str(executable),
            env={**os.environ, "TMPDIR": str(tmp_root), "TMP": str(tmp_root), "TEMP": str(tmp_root)},
            viewport={"width": 1440, "height": 1100},
        )
        page = context.pages[0]
        page.set_default_timeout(15000)
        page.on("pageerror", lambda error: browser_errors.append(str(error)))
        page.on("console", lambda message: browser_errors.append(message.text) if message.type == "error" else None)

        def on_response(response):
            browser_responses.append({"status": response.status, "url": response.url})
            if response.request.method == "POST" and response.url.endswith("/v1/chat/completions"):
                request_id = response.headers.get("x-llm-router-request-id")
                if request_id:
                    request_ids.append(request_id)
            if response.status >= 500:
                browser_errors.append(f"HTTP {response.status} {response.url}")

        page.on("response", on_response)
        page.goto(gateway_url + "/#playground", wait_until="domcontentloaded")
        model_select = page.locator("#model-select")
        expect(model_select).to_be_enabled()
        expect(model_select.locator("option")).to_have_count(1)
        model_select.select_option(label=MODEL_ALIAS)
        page.locator("label.stream-toggle").click()
        expect(page.locator("#stream-mode")).not_to_be_checked()
        page.locator("#prompt").fill(REQUEST_MARKER)
        with page.expect_response(lambda response: response.url.endswith("/v1/chat/completions")
                                  and response.request.method == "POST"):
            page.locator("#send-button").click()
        expect(page.locator("#chat-status")).to_have_text("响应完成")
        expect(page.locator("#response")).to_contain_text(f"{RESPONSE_MARKER}-1")

        history_items = page.locator("#playground-history-list .playground-history-item")
        expect(history_items).to_have_count(1)
        first_summary = history_items.nth(0).inner_text()
        check("history shows a request summary", MODEL_ALIAS in first_summary and REQUEST_MARKER not in first_summary,
              first_summary)
        replay_button = history_items.nth(0).locator(".playground-history-replay")
        expect(replay_button).to_be_enabled()

        def local_storage_text():
            values = page.evaluate("""() => Object.fromEntries(
              Array.from({length: localStorage.length}, (_, index) => {
                const key = localStorage.key(index);
                return [key, localStorage.getItem(key)];
              })
            )""")
            return json.dumps(values, ensure_ascii=False)

        storage = local_storage_text()
        no_sensitive_values = all(marker not in storage for marker in (REQUEST_MARKER, RESPONSE_MARKER, UPSTREAM_KEY))
        check("localStorage excludes request body, response body, and upstream API key", no_sensitive_values)

        edited_prompt = REQUEST_MARKER + "-edited-after-send"
        page.locator("#prompt").fill(edited_prompt)
        with page.expect_response(lambda response: response.url.endswith("/v1/chat/completions")
                                  and response.request.method == "POST"):
            replay_button.click()
        expect(page.locator("#chat-status")).to_have_text("响应完成")
        expect(page.locator("#response")).to_contain_text(f"{RESPONSE_MARKER}-2")
        with upstream_lock:
            sent = [dict(item) for item in upstream_requests]
        check("replay sends a second request to the controlled local upstream",
              len(sent) == 2 and all(item["authorized"] and item["prompt_matches"] for item in sent), sent)
        expect(page.locator("#prompt")).to_have_value(edited_prompt)
        check("each browser request has a server-side history id", len(request_ids) == 2, request_ids)
        expect(history_items).to_have_count(2)
        page.locator(".playground-history").screenshot(
            path=artifacts / "request-history-replayed.png",
            animations="disabled",
            timeout=30000,
        )

        storage = local_storage_text()
        no_sensitive_values = all(marker not in storage for marker in (REQUEST_MARKER, RESPONSE_MARKER, UPSTREAM_KEY))
        check("replay still stores summaries only", no_sensitive_values)
        page.reload(wait_until="domcontentloaded")
        history_items = page.locator("#playground-history-list .playground-history-item")
        expect(history_items).to_have_count(2)
        for item in history_items.all():
            expect(item.locator(".playground-history-replay")).to_be_disabled()
            text = item.inner_text()
            check("refreshed history retains summaries without request or response bodies",
                  REQUEST_MARKER not in text and RESPONSE_MARKER not in text, text)
        storage = local_storage_text()
        check("reload persistence excludes request body, response body, and API key",
              all(marker not in storage for marker in (REQUEST_MARKER, RESPONSE_MARKER, UPSTREAM_KEY)))

        for request_id in request_ids:
            status, _, _ = request_json(gateway_url + f"/api/requests/{request_id}")
            check("server-side request history remains independently available", status == 200,
                  {"request_id": request_id, "status": status})
        page.locator("#playground-history-clear").click()
        expect(page.locator("#playground-history-list .playground-history-item")).to_have_count(0)
        expect(page.locator("#playground-history-list")).to_contain_text("本页还没有发送过请求")
        storage = local_storage_text()
        check("clear removes only browser-local summaries",
              REQUEST_MARKER not in storage and RESPONSE_MARKER not in storage and UPSTREAM_KEY not in storage)
        check("clear removes the persisted history key",
              page.evaluate("localStorage.getItem('dashboard.playgroundRequestHistory.v1')") is None)
        page.reload(wait_until="domcontentloaded")
        expect(page.locator("#playground-history-list .playground-history-item")).to_have_count(0)
        expect(page.locator("#playground-history-clear")).to_be_disabled()
        for request_id in request_ids:
            status, _, _ = request_json(gateway_url + f"/api/requests/{request_id}")
            check("clearing browser history preserves server-side request history", status == 200,
                  {"request_id": request_id, "status": status})

        page.locator(".playground-history").screenshot(
            path=artifacts / "request-history-cleared.png",
            animations="disabled",
            timeout=30000,
        )
        check("browser reported no console, page, or HTTP 5xx errors", not browser_errors, browser_errors)
        validation["browser_errors"] = browser_errors
        validation["browser_responses"] = browser_responses
        validation["upstream_requests"] = sent
        validation["request_id_count"] = len(request_ids)
        validation["status"] = "passed"
    finally:
        if context is not None:
            context.close()
        if playwright is not None:
            playwright.stop()
        if gateway is not None:
            gateway.terminate()
            try:
                gateway.wait(timeout=5)
            except subprocess.TimeoutExpired:
                gateway.kill()
                gateway.wait(timeout=5)
        if upstream is not None:
            upstream.shutdown()
            upstream.server_close()
        shutil.rmtree(runtime, ignore_errors=True)
        write_json(artifacts / "validation.json", validation)
        write_json(artifacts / "upstream-requests.json", upstream_requests)
        (artifacts / "browser-errors.log").write_text("\n".join(browser_errors), encoding="utf-8")
        if validation["status"] == "passed" and browser_profile is not None:
            shutil.rmtree(browser_profile, ignore_errors=True)

    print(f"Router request history smoke passed; evidence: {artifacts}")


if __name__ == "__main__":
    run()
