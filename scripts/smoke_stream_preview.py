#!/usr/bin/env python3
"""Run a browser-level smoke test for the streaming playground."""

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


ANSWER = "stream preview works"
USAGE = {"prompt_tokens": 4, "completion_tokens": 3, "total_tokens": 7}


def artifact_directory():
    configured = os.environ.get("STREAM_PREVIEW_ARTIFACT_DIR")
    if configured:
        directory = Path(configured).expanduser()
    else:
        directory = Path(tempfile.mkdtemp(prefix="stream-preview-smoke-"))
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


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


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def read_json_url(url, timeout=5):
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} returned HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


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


def wait_for_file(path, process, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if path.exists():
            return
        if process.poll() is not None:
            raise RuntimeError(f"Provider exited early with status {process.returncode}")
        time.sleep(0.05)
    raise TimeoutError("Local provider did not become ready")


def wait_for_request_history(gateway_url, timeout=10):
    deadline = time.monotonic() + timeout
    last_requests = []
    while time.monotonic() < deadline:
        payload = read_json_url(f"{gateway_url}/api/requests?range=all")
        last_requests = payload.get("requests", [])
        matching = [
            record for record in last_requests
            if record.get("model") == "stream-smoke" and record.get("content") == ANSWER
        ]
        if matching:
            return payload, matching[0]
        time.sleep(0.1)
    raise TimeoutError(f"Gateway request history did not contain the streamed answer: {last_requests}")


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": detail}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def validate_standalone_assets(context, gateway_url):
    assets = [
        ("/stream-playground", "text/html; charset=utf-8", "流式调试台"),
        ("/stream-playground/app.css", "text/css; charset=utf-8", ".conversation"),
        ("/stream-playground/app.js", "text/javascript; charset=utf-8", "stream: true"),
    ]
    for path, expected_content_type, expected_body in assets:
        url = f"{gateway_url}{path}"
        with urlopen(url, timeout=5) as response:
            body = response.read().decode("utf-8")
            content_type = response.headers.get("Content-Type", "")
            cache_control = response.headers.get("Cache-Control", "")
            verify(context, f"standalone asset status {path}", response.status == 200, str(response.status))
            verify(context, f"standalone asset content type {path}", content_type == expected_content_type, content_type)
            verify(context, f"standalone asset cache control {path}", cache_control == "no-cache", cache_control)
            verify(context, f"standalone asset content {path}", expected_body in body, f"expected {expected_body!r}")


def provider_server(port, history_path, ready_path):
    history_lock = threading.Lock()
    requests = []

    def persist_history():
        temporary = history_path.with_suffix(history_path.suffix + ".tmp")
        temporary.write_text(json.dumps(requests, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        temporary.replace(history_path)

    class ProviderHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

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
            content_length = int(self.headers.get("Content-Length", "0"))
            raw_body = self.rfile.read(content_length)
            try:
                request_body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
            headers = {key: value for key, value in self.headers.items()}
            if "Authorization" in headers:
                headers["Authorization"] = "[redacted]"
            entry = {
                "method": "POST",
                "path": self.path,
                "headers": headers,
                "body": request_body,
                "received_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            }
            with history_lock:
                requests.append(entry)
                persist_history()

            chunks = [
                {"choices": [{"index": 0, "delta": {"role": "assistant", "content": "stream "}, "finish_reason": None}]},
                {"choices": [{"index": 0, "delta": {"content": "preview "}, "finish_reason": None}]},
                {"choices": [{"index": 0, "delta": {"content": "works"}, "finish_reason": None}]},
                {"choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}]},
                {"choices": [], "usage": USAGE},
            ]
            frames = [
                "data: " + json.dumps(chunk, ensure_ascii=False, separators=(",", ":")) + "\n\n"
                for chunk in chunks
            ]
            frames.append("data: [DONE]\n\n")
            encoded_frames = [frame.encode("utf-8") for frame in frames]
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Content-Length", str(sum(map(len, encoded_frames))))
            self.end_headers()
            for frame in encoded_frames:
                self.wfile.write(frame)
                self.wfile.flush()
                time.sleep(0.04)

        def log_message(self, format_string, *args):
            print(format_string % args, flush=True)

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    ready_path.write_text("ready\n", encoding="utf-8")
    print(f"Local provider listening on 127.0.0.1:{port}", flush=True)
    server.serve_forever()


def launch_provider_process(script_path, port, history_path, ready_path, log_path):
    history_path.write_text("[]\n", encoding="utf-8")
    log_file = log_path.open("w", encoding="utf-8")
    process = subprocess.Popen(
        [sys.executable, "-u", str(script_path), "--provider-server", str(port), str(history_path), str(ready_path)],
        cwd=script_path.parent.parent,
        stdout=log_file,
        stderr=subprocess.STDOUT,
    )
    log_file.close()
    wait_for_file(ready_path, process)
    return process


def launch_browser(context, gateway_url):
    from playwright.sync_api import sync_playwright

    context["playwright"] = sync_playwright().start()
    browser = context["playwright"].chromium.launch(headless=True)
    context["browser"] = browser
    page = browser.new_page(viewport={"width": 1440, "height": 1000})
    context["page"] = page

    started = {}

    def record_request(request):
        entry = {
            "method": request.method,
            "url": request.url,
            "resource_type": request.resource_type,
            "started_at_epoch_ms": round(time.time() * 1000, 3),
            "started_monotonic": time.perf_counter(),
        }
        context["network_timings"].append(entry)
        started[id(request)] = entry

    def record_response(response):
        request = response.request
        entry = started.get(id(request))
        if entry is None:
            return
        entry["status"] = response.status
        entry["ended_at_epoch_ms"] = round(time.time() * 1000, 3)
        entry["duration_ms"] = round((time.perf_counter() - entry["started_monotonic"]) * 1000, 3)
        entry.pop("started_monotonic", None)
        try:
            timing = request.timing
            if isinstance(timing, dict):
                entry["playwright_timing"] = timing
        except Exception:
            pass

    def record_failed_request(request):
        entry = started.get(id(request))
        failure = {
            "method": request.method,
            "url": request.url,
            "failure": request.failure,
        }
        context["browser_events"]["failed_requests"].append(failure)
        if entry is not None:
            entry["failed"] = request.failure
            entry["ended_at_epoch_ms"] = round(time.time() * 1000, 3)
            entry["duration_ms"] = round((time.perf_counter() - entry.pop("started_monotonic")) * 1000, 3)

    page.on("request", record_request)
    page.on("response", record_response)
    page.on("requestfailed", record_failed_request)
    page.on("console", lambda message: context["browser_events"]["console"].append({
        "type": message.type,
        "text": message.text,
        "location": message.location,
    }))
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))

    page.goto(f"{gateway_url}/stream-playground/", wait_until="networkidle", timeout=30000)
    model_select = page.locator("#model-select")
    model_select.wait_for(state="visible", timeout=10000)
    page.wait_for_function(
        "Array.from(document.querySelector('#model-select').options).some((option) => option.value === 'stream-smoke')",
        timeout=15000,
    )
    model_select.select_option(value="stream-smoke")
    page.locator("#prompt").fill("Please return the local streaming preview response.")
    page.locator("#send-message").click()
    page.wait_for_function(
        "document.querySelector('#request-status').textContent.trim() === '回答完成'",
        timeout=30000,
    )

    answer = page.locator(".message.assistant .message-body").inner_text()
    metrics = page.locator(".message.assistant .metrics").inner_text()
    status = page.locator("#request-status").inner_text().strip()
    context["validation"]["browser"] = {"answer": answer, "status": status, "metrics": metrics}
    verify(context, "assistant answer", answer == ANSWER, f"expected {ANSWER!r}, got {answer!r}")
    verify(context, "request status", status == "回答完成", f"expected '回答完成', got {status!r}")
    verify(context, "stream timing metrics", "首字延迟" in metrics and "总耗时" in metrics, metrics)
    usage_visible = all(value in metrics for value in ("输入 4", "输出 3", "合计 7", "令牌"))
    verify(context, "token usage display", usage_visible, metrics)

    verify(
        context,
        "browser errors",
        not context["browser_events"]["page_errors"] and not [
            event for event in context["browser_events"]["console"] if event["type"] == "error"
        ],
        "no page errors or console errors",
    )
    verify(
        context,
        "failed browser requests",
        not context["browser_events"]["failed_requests"],
        json.dumps(context["browser_events"]["failed_requests"], ensure_ascii=False),
    )
    chat_requests = [
        entry for entry in context["network_timings"]
        if entry["url"].endswith("/v1/chat/completions") and entry["method"] == "POST"
    ]
    verify(context, "browser streamed request", len(chat_requests) == 1, f"found {len(chat_requests)} chat requests")


def validate_request_history(context, gateway_url):
    payload, record = wait_for_request_history(gateway_url)
    context["gateway_requests"] = payload
    context["validation"]["request_history"] = record
    verify(context, "history model", record.get("model") == "stream-smoke", str(record.get("model")))
    verify(context, "history provider", record.get("provider") == "local-stream", str(record.get("provider")))
    verify(context, "history upstream model", record.get("upstream_model") == "stream-smoke-upstream", str(record.get("upstream_model")))
    verify(context, "history status and latency", record.get("status_code") == 200 and record.get("latency_ms", -1) >= 0, json.dumps({
        "status_code": record.get("status_code"), "latency_ms": record.get("latency_ms")
    }))
    first_token_ms = record.get("first_token_ms")
    verify(context, "history first token timing", isinstance(first_token_ms, (int, float)) and first_token_ms >= 0, str(first_token_ms))
    usage = record.get("usage") or {}
    expected_usage = all(isinstance(usage.get(key), (int, float)) and usage[key] > 0 for key in USAGE)
    verify(context, "history token usage", expected_usage, json.dumps(usage, ensure_ascii=False))
    verify(context, "history assistant content", record.get("content") == ANSWER, str(record.get("content")))

    upstream = json.loads(context["provider_history_path"].read_text(encoding="utf-8"))
    context["provider_history"] = upstream
    chat_entries = [entry for entry in upstream if entry.get("method") == "POST"]
    verify(context, "upstream request received", len(chat_entries) == 1, f"found {len(chat_entries)} POST requests")
    if chat_entries:
        body = chat_entries[0].get("body", {})
        verify(context, "upstream model mapping", body.get("model") == "stream-smoke-upstream", str(body.get("model")))
        verify(context, "upstream stream usage option", body.get("stream_options", {}).get("include_usage") is True, json.dumps(
            body.get("stream_options"), ensure_ascii=False
        ))


def run_smoke(context, output_dir):
    script_path = Path(__file__).resolve()
    repo_root = script_path.parent.parent
    gateway_port, provider_port = available_ports(2)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    provider_history_path = output_dir / "upstream-requests.json"
    ready_path = output_dir / ".provider-ready"
    context["provider_history_path"] = provider_history_path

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

    config_path = output_dir / "gateway.yaml"
    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: local-stream
    base_url: http://127.0.0.1:{provider_port}/v1
    api_key: ""
    models:
      - alias: stream-smoke
        model: stream-smoke-upstream
''',
        encoding="utf-8",
    )
    context["validation"]["config_path"] = str(config_path)

    provider_log = (output_dir / "provider.log").open("w", encoding="utf-8")
    context["provider"] = subprocess.Popen(
        [sys.executable, "-u", str(script_path), "--provider-server", str(provider_port), str(provider_history_path), str(ready_path)],
        cwd=repo_root,
        stdout=provider_log,
        stderr=subprocess.STDOUT,
    )
    provider_log.close()
    wait_for_file(ready_path, context["provider"])

    gateway_log = (output_dir / "gateway.log").open("w", encoding="utf-8")
    context["gateway"] = subprocess.Popen(
        [str(gateway_binary), "--config", str(config_path)],
        cwd=output_dir,
        stdout=gateway_log,
        stderr=subprocess.STDOUT,
    )
    gateway_log.close()
    wait_for_gateway(context["gateway"], gateway_url)
    context["validation"]["gateway_url"] = gateway_url

    validate_standalone_assets(context, gateway_url)
    launch_browser(context, gateway_url)
    payload, record = wait_for_request_history(gateway_url)
    context["gateway_requests"] = payload
    context["validation"]["request_history"] = record
    validate_request_history(context, gateway_url)
    context["validation"]["status"] = "passed"


def stop_process(process, name):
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


def main():
    output_dir = artifact_directory()
    context = {
        "validation": {"status": "running", "checks": []},
        "browser_events": {"console": [], "page_errors": [], "failed_requests": []},
        "network_timings": [],
        "gateway_requests": {"requests": []},
        "provider_history": [],
        "provider": None,
        "gateway": None,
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
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.screenshot(path=str(output_dir / "stream-preview.png"), full_page=True)
            except Exception:
                pass
        for key in ("browser", "playwright"):
            resource = context.get(key)
            if resource is not None:
                try:
                    resource.close() if key == "browser" else resource.stop()
                except Exception:
                    pass
        cleanup_errors = []
        for key, name in (("gateway", "gateway"), ("provider", "provider")):
            try:
                return_code = stop_process(context.get(key), name)
                if return_code is not None:
                    context["validation"].setdefault("process_exit_codes", {})[name] = return_code
            except Exception as error:
                cleanup_errors.append(f"Could not stop {name}: {error}")
        history_path = context.get("provider_history_path")
        if history_path is not None and history_path.exists():
            try:
                context["provider_history"] = json.loads(history_path.read_text(encoding="utf-8"))
            except Exception as error:
                cleanup_errors.append(f"Could not read provider history: {error}")
        if cleanup_errors:
            cleanup_text = "\n".join(cleanup_errors)
            failure = (failure + "\n" if failure else "") + cleanup_text
            context["validation"]["status"] = "failed"
            context["validation"]["failure"] = failure
            exit_code = 1
        write_json(output_dir / "browser-events.json", context["browser_events"])
        for entry in context["network_timings"]:
            entry.pop("started_monotonic", None)
        write_json(output_dir / "network-timing.json", context["network_timings"])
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

    print(f"Stream preview smoke {'passed' if exit_code == 0 else 'failed'}; artifacts: {output_dir}")
    return exit_code


if __name__ == "__main__":
    if len(sys.argv) == 5 and sys.argv[1] == "--provider-server":
        provider_server(int(sys.argv[2]), Path(sys.argv[3]), Path(sys.argv[4]))
        raise SystemExit(0)
    raise SystemExit(main())
