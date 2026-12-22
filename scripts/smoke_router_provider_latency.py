#!/usr/bin/env python3
"""Smoke-test the provider latency dashboard with local OpenAI-compatible fixtures."""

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


ROOT = Path(__file__).resolve().parents[1]
SUCCESS_ALIAS = "latency-success"
FAILURE_ALIAS = "latency-failure"
SUCCESS_MODEL = "latency-fixture-success"
FAILURE_MODEL = "latency-fixture-failure"
PROMPT = "provider-latency-smoke-prompt"
SUCCESS_REPLY = "provider-latency-smoke-reply"


class FixtureHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/v1/models":
            return self.send_json(200, {"object": "list", "data": [{"id": SUCCESS_MODEL}, {"id": FAILURE_MODEL}]})
        self.send_json(404, {"error": {"message": "not found"}})

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            return self.send_json(404, {"error": {"message": "not found"}})
        try:
            request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        except (json.JSONDecodeError, UnicodeDecodeError):
            return self.send_json(400, {"error": {"message": "invalid JSON"}})

        if request.get("model") == FAILURE_MODEL:
            return self.send_json(503, {"error": {"message": "intentional local fixture failure"}})
        if request.get("model") != SUCCESS_MODEL:
            return self.send_json(400, {"error": {"message": "unknown local fixture model"}})

        payload = (
            'data: {"choices":[{"delta":{"content":"' + SUCCESS_REPLY + '"}}]}\n\n'
            "data: [DONE]\n\n"
        ).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def send_json(self, status, value):
        payload = json.dumps(value).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *_args):
        pass


def write_config(path, fixture_port, runtime):
    path.write_text(
        "\n".join(
            [
                "server:",
                '  address: "127.0.0.1:0"',
                f"usage_costs: {json.dumps(str(runtime / 'usage-costs.json'))}",
                "providers:",
                "  - name: provider-latency-fixture",
                f'    base_url: "http://127.0.0.1:{fixture_port}/v1"',
                "    models:",
                f"      - alias: {SUCCESS_ALIAS}",
                f"        model: {SUCCESS_MODEL}",
                f"      - alias: {FAILURE_ALIAS}",
                f"        model: {FAILURE_MODEL}",
                "",
            ]
        ),
        encoding="utf-8",
    )


def wait_for_gateway(process, log_path, timeout=30):
    address_pattern = re.compile(r"模型路由网关正在监听 (127\.0\.0\.1:\d+)")
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"gateway exited early with status {process.returncode}: {log_path.read_text(encoding='utf-8')}")
        log_contents = log_path.read_text(encoding="utf-8")
        match = address_pattern.search(log_contents)
        if match:
            return "http://" + match.group(1)
        time.sleep(0.1)
    raise TimeoutError(f"gateway did not start within {timeout} seconds: {log_path.read_text(encoding='utf-8')}")


def run_smoke():
    tmp_root = Path(os.environ.get("TMPDIR") or tempfile.gettempdir()).resolve()
    tmp_root.mkdir(parents=True, exist_ok=True)
    runtime = Path(tempfile.mkdtemp(prefix="router-provider-latency-", dir=tmp_root))
    fixture = None
    fixture_thread = None
    gateway = None
    browser_profile = None
    playwright = None
    context = None
    browser_errors = []
    upstream_requests = []
    gateway_log_path = runtime / "gateway.log"
    build_log_path = runtime / "build.log"

    try:
        fixture = ThreadingHTTPServer(("127.0.0.1", 0), FixtureHandler)
        fixture.daemon_threads = True
        fixture_thread = threading.Thread(target=fixture.serve_forever, daemon=True)
        fixture_thread.start()

        binary = runtime / "llm-router"
        with build_log_path.open("w", encoding="utf-8") as build_log:
            build = subprocess.run(
                ["go", "build", "-o", str(binary), "./cmd/llm-router"],
                cwd=ROOT,
                stdout=build_log,
                stderr=subprocess.STDOUT,
                timeout=180,
                check=False,
            )
        if build.returncode != 0:
            raise RuntimeError(f"gateway build failed; see {build_log_path}")

        config_path = runtime / "gateway.yaml"
        write_config(config_path, fixture.server_port, runtime)
        gateway_env = {
            **os.environ,
            "HOME": str(runtime),
            "TMPDIR": str(tmp_root),
            "XDG_CONFIG_HOME": str(runtime),
            "XDG_CACHE_HOME": str(runtime),
        }
        with gateway_log_path.open("w", encoding="utf-8") as gateway_log:
            gateway = subprocess.Popen(
                [str(binary), "--config", str(config_path)],
                cwd=runtime,
                env=gateway_env,
                stdout=gateway_log,
                stderr=subprocess.STDOUT,
            )
        gateway_url = wait_for_gateway(gateway, gateway_log_path)

        try:
            from playwright.sync_api import expect, sync_playwright
        except ImportError as error:
            raise RuntimeError("Install Python Playwright first; this script does not download browsers.") from error

        browser_profile = Path(tempfile.mkdtemp(prefix="chromium-", dir=tmp_root))
        playwright = sync_playwright().start()
        executable = Path(playwright.chromium.executable_path)
        if not executable.is_file():
            raise RuntimeError(f"An installed Chromium executable is required: {executable}")
        browser_env = {
            **os.environ,
            "TMPDIR": str(tmp_root),
            "TMP": str(tmp_root),
            "TEMP": str(tmp_root),
            "NO_PROXY": "127.0.0.1,localhost",
            "no_proxy": "127.0.0.1,localhost",
        }
        context = playwright.chromium.launch_persistent_context(
            str(browser_profile),
            headless=True,
            executable_path=str(executable),
            env=browser_env,
            viewport={"width": 1440, "height": 1100},
        )
        page = context.pages[0]
        page.set_default_timeout(15000)
        page.on("pageerror", lambda error: browser_errors.append(str(error)))
        page.on("console", lambda message: browser_errors.append(message.text) if message.type == "error" else None)

        def capture_response(response):
            if response.url.endswith("/dashboard/api/provider-latency/run"):
                upstream_requests.append({"status": response.status, "method": response.request.method})

        page.on("response", capture_response)
        page.goto(gateway_url + "/#provider-latency", wait_until="domcontentloaded")

        options = page.locator("#provider-latency-models input[type=checkbox]")
        expect(options).to_have_count(2)
        options.nth(0).check()
        options.nth(1).check()
        page.locator("#provider-latency-prompt").fill(PROMPT)
        page.locator("#provider-latency-run").click()

        cards = page.locator("#provider-latency-results .provider-latency-card")
        expect(cards).to_have_count(2)
        success_card = page.locator(
            "#provider-latency-results .provider-latency-card"
            f":has(.provider-latency-model-title:text-is('{SUCCESS_ALIAS}'))"
        )
        failure_card = page.locator(
            "#provider-latency-results .provider-latency-card"
            f":has(.provider-latency-model-title:text-is('{FAILURE_ALIAS}'))"
        )
        expect(success_card).to_have_count(1)
        expect(failure_card).to_have_count(1)
        expect(success_card.locator(".provider-latency-result-status")).to_have_text("成功 · HTTP 200")
        expect(success_card.locator(".provider-latency-content")).to_contain_text(SUCCESS_REPLY)
        expect(failure_card).to_have_class(re.compile(r"\bfailed\b"))
        expect(failure_card.locator(".provider-latency-result-status")).to_have_text("失败 · HTTP 503")
        expect(failure_card.locator(".provider-latency-error")).to_contain_text("503")

        duration_pattern = re.compile(r"\d+(?:,\d{3})*(?:\.\d+)? 毫秒")
        for card in (success_card, failure_card):
            duration = card.locator(".provider-latency-metric").filter(
                has=page.locator(".provider-latency-metric-label", has_text="总耗时")
            ).locator(".provider-latency-metric-value")
            expect(duration).to_have_count(1)
            duration_text = duration.inner_text().strip()
            if not duration_pattern.fullmatch(duration_text):
                raise AssertionError(f"total duration is missing or invalid for {card.inner_text()}: {duration_text!r}")

        if upstream_requests != [{"status": 200, "method": "POST"}]:
            raise AssertionError(f"browser latency request did not complete successfully: {upstream_requests}")
        if browser_errors:
            raise AssertionError(f"browser reported errors: {browser_errors}")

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
        if fixture is not None:
            fixture.shutdown()
            fixture.server_close()
        if fixture_thread is not None:
            fixture_thread.join(timeout=5)
        if browser_profile is not None:
            shutil.rmtree(browser_profile, ignore_errors=True)
        shutil.rmtree(runtime, ignore_errors=True)

    print("Router provider latency smoke passed.")


if __name__ == "__main__":
    run_smoke()
