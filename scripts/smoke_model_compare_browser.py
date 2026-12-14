#!/usr/bin/env python3
"""Exercise the dashboard model comparison flow against local providers."""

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
from urllib.parse import urlparse
from urllib.request import urlopen


PROMPT = "Compare these local fixtures and keep the answer short."
SYSTEM_PROMPT = "Answer with the exact fixture response."
SUCCESS_PROVIDER = "compare-success-provider"
FAILURE_PROVIDER = "compare-failure-provider"
SUCCESS_ALIAS = "compare-success"
FAILURE_ALIAS = "compare-failure"
SUCCESS_MODEL = "compare-success-upstream"
FAILURE_MODEL = "compare-failure-upstream"
SUCCESS_KEY = "local-compare-success-key"
FAILURE_KEY = "local-compare-failure-key"
SUCCESS_ANSWER = "local success fixture answer"
FAILURE_ERROR = "上游返回 HTTP 503"


def artifact_directory():
    configured = os.environ.get("MODEL_COMPARE_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="model-compare-browser-smoke-")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def available_ports(count):
    reservations = []
    try:
        ports = []
        for _ in range(count):
            reservation = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            reservation.bind(("127.0.0.1", 0))
            reservations.append(reservation)
            ports.append(reservation.getsockname()[1])
        return ports
    finally:
        for reservation in reservations:
            reservation.close()


def read_json_url(url, timeout=5):
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} returned HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


def verify_provider_health(context, port, provider_name):
    url = f"http://127.0.0.1:{port}/health"
    try:
        with urlopen(url, timeout=2) as response:
            status = response.status
            body = response.read().decode("utf-8")
    except (OSError, URLError) as error:
        status = None
        body = str(error)
    verify(context, f"{provider_name} local fixture is healthy", status == 200 and body == "ok", f"HTTP {status}: {body}")


def wait_for_gateway(process, gateway_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process is not None and process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            read_json_url(f"{gateway_url}/dashboard/api/model-compare/models", timeout=1)
            return
        except (OSError, URLError, ValueError, RuntimeError) as error:
            last_error = error
            time.sleep(0.1)
    raise TimeoutError(f"Gateway did not become ready: {last_error}")


def read_external_requests(path, timeout=5):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        try:
            requests = json.loads(path.read_text(encoding="utf-8"))
            if not isinstance(requests, list):
                raise ValueError("request log must contain a JSON array")
            if len(requests) >= 2:
                return requests
            last_error = ValueError(f"request log contains only {len(requests)} request(s)")
        except (OSError, json.JSONDecodeError, ValueError) as error:
            last_error = error
        time.sleep(0.1)
    raise TimeoutError(f"External upstream request log was not ready: {last_error}")


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": detail}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def make_provider(port, provider_name, model_name, answer, history, history_lock, failing=False):
    class ProviderHandler(BaseHTTPRequestHandler):
        def _respond(self, status, body, content_type="application/json; charset=utf-8"):
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            if self.path == "/health":
                self._respond(200, b"ok", "text/plain; charset=utf-8")
                return
            self._respond(404, b'{"error":"not found"}')

        def do_POST(self):
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                request_body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
            entry = {
                "provider": provider_name,
                "method": self.command,
                "path": self.path,
                "authorization": self.headers.get("Authorization", ""),
                "body": request_body,
            }
            with history_lock:
                history.append(entry)

            if self.path != "/v1/chat/completions":
                self._respond(404, b'{"error":"not found"}')
                return
            if failing:
                self._respond(503, b'{"error":"fixture upstream failure"}')
                return

            events = [
                {"choices": [{"delta": {"content": answer}}]},
                {"choices": [], "usage": {"prompt_tokens": 7, "completion_tokens": 5, "total_tokens": 12}},
                "[DONE]",
            ]
            body = b"".join(
                ("data: " + (event if isinstance(event, str) else json.dumps(event)) + "\n\n").encode("utf-8")
                for event in events
            )
            self._respond(200, body, "text/event-stream; charset=utf-8")

        def log_message(self, format_string, *args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    server.fixture_name = provider_name
    return server


def launch_browser(context, gateway_url):
    from playwright.sync_api import sync_playwright

    context["playwright"] = sync_playwright().start()
    context["browser"] = context["playwright"].chromium.launch(headless=True)
    page = context["browser"].new_page(viewport={"width": 1440, "height": 1000})
    context["page"] = page
    page.on("console", lambda message: context["browser_events"]["console"].append({
        "type": message.type,
        "text": message.text,
    }))
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))

    def record_response(response):
        path = urlparse(response.url).path
        if path == "/dashboard/api/model-compare/run":
            raw_body = response.request.post_data or "{}"
            try:
                request_body = json.loads(raw_body)
            except json.JSONDecodeError:
                request_body = {"raw_body": raw_body}
            context["browser_events"]["compare_responses"].append({
                "status": response.status,
                "request_body": request_body,
            })
        if response.status >= 400:
            context["browser_events"]["http_errors"].append({
                "method": response.request.method,
                "url": response.url,
                "status": response.status,
            })

    page.on("response", record_response)
    page.goto(f"{gateway_url}/#model-compare", wait_until="domcontentloaded", timeout=30000)
    page.locator("#compare-models input").first.wait_for(state="attached", timeout=15000)
    page.wait_for_function(
        "document.querySelectorAll('#compare-models input').length === 2 "
        "&& Array.from(document.querySelectorAll('#compare-models input')).every((input) => !input.disabled)",
        timeout=15000,
    )
    return page


def submit_comparison(context, page):
    expected_ids = {
        f"{SUCCESS_PROVIDER}/{SUCCESS_ALIAS}",
        f"{FAILURE_PROVIDER}/{FAILURE_ALIAS}",
    }
    inputs = page.locator("#compare-models input")
    actual_ids = {inputs.nth(index).get_attribute("value") for index in range(inputs.count())}
    verify(context, "dashboard lists both configured models", actual_ids == expected_ids, json.dumps(sorted(actual_ids)))

    for index in range(inputs.count()):
        if inputs.nth(index).get_attribute("value") in expected_ids:
            inputs.nth(index).check()
    page.locator("#compare-system-prompt").fill(SYSTEM_PROMPT)
    page.locator("#compare-prompt").fill(PROMPT)
    verify(context, "comparison submit enabled", not page.locator("#compare-run").is_disabled(), "two models and prompt are selected")
    page.locator("#compare-run").click()

    confirmation = page.locator("#compare-confirmation")
    confirmation.wait_for(state="visible", timeout=5000)
    verify(context, "confirmation shows shared question", page.locator("#compare-confirmation-prompt").inner_text() == PROMPT, page.locator("#compare-confirmation-prompt").inner_text())
    verify(context, "confirmation shows shared system prompt", page.locator("#compare-confirmation-system").inner_text() == SYSTEM_PROMPT, page.locator("#compare-confirmation-system").inner_text())
    expected_details = {
        f"{SUCCESS_PROVIDER} · {SUCCESS_ALIAS} · {SUCCESS_MODEL}",
        f"{FAILURE_PROVIDER} · {FAILURE_ALIAS} · {FAILURE_MODEL}",
    }
    actual_details = set(confirmation.locator(".compare-confirmation-model-details").all_text_contents())
    verify(context, "confirmation shows both configured model mappings", actual_details == expected_details, json.dumps(sorted(actual_details), ensure_ascii=False))
    page.locator("#compare-confirmation-submit").click()

    page.wait_for_function(
        "document.querySelectorAll('#compare-results .compare-result-status.complete').length === 1 "
        "&& document.querySelectorAll('#compare-results .compare-result-status.failed').length === 1",
        timeout=30000,
    )
    cards = page.locator("#compare-results .compare-result-card").evaluate_all("cards => cards.map(card => ({"
        "model_id: card.dataset.modelId,"
        "status: card.querySelector('.compare-result-status').textContent.trim(),"
        "status_class: card.querySelector('.compare-result-status').className,"
        "response: card.querySelector('.compare-result-response').textContent.trim(),"
        "error: card.querySelector('.compare-result-error').textContent.trim(),"
        "latency: card.querySelector('.compare-result-latency').textContent.trim()"
        "}))")
    context["validation"]["result_cards"] = cards
    by_id = {card["model_id"]: card for card in cards}
    success_id = f"{SUCCESS_PROVIDER}/{SUCCESS_ALIAS}"
    failure_id = f"{FAILURE_PROVIDER}/{FAILURE_ALIAS}"
    success = by_id.get(success_id, {})
    failure = by_id.get(failure_id, {})
    verify(context, "successful model has its own completed card", success.get("status") == "已完成" and "complete" in success.get("status_class", ""), json.dumps(success, ensure_ascii=False))
    verify(context, "successful answer is displayed", SUCCESS_ANSWER in success.get("response", ""), success.get("response", ""))
    verify(context, "successful model latency is displayed", "毫秒" in success.get("latency", "") and "—" not in success.get("latency", ""), success.get("latency", ""))
    verify(context, "failed model has its own failed card", failure.get("status") == "调用失败" and "failed" in failure.get("status_class", ""), json.dumps(failure, ensure_ascii=False))
    verify(context, "failed model error is displayed separately", failure.get("error") == FAILURE_ERROR, failure.get("error", ""))
    verify(context, "failed card does not replace successful answer", SUCCESS_ANSWER in success.get("response", "") and FAILURE_ERROR not in success.get("response", ""), json.dumps({"success": success, "failure": failure}, ensure_ascii=False))
    verify(context, "partial completion summary is displayed", page.locator("#compare-results-summary").inner_text() == "1 个回答已完成，1 个调用失败。", page.locator("#compare-results-summary").inner_text())


def expected_request(model_name):
    return {
        "model": model_name,
        "messages": [
            {"role": "system", "content": SYSTEM_PROMPT},
            {"role": "user", "content": PROMPT},
        ],
        "stream": True,
        "stream_options": {"include_usage": True},
    }


def validate_requests(context, histories):
    expected = {
        SUCCESS_PROVIDER: (SUCCESS_KEY, SUCCESS_MODEL),
        FAILURE_PROVIDER: (FAILURE_KEY, FAILURE_MODEL),
    }
    common_fields = None
    for provider_name, (api_key, model_name) in expected.items():
        entries = [entry for entry in histories if entry.get("provider") == provider_name]
        verify(context, f"{provider_name} receives one request", len(entries) == 1, f"received {len(entries)} POST request(s)")
        entry = entries[0] if entries else {}
        verify(context, f"{provider_name} receives the comparison endpoint", entry.get("path") == "/v1/chat/completions", str(entry.get("path")))
        verify(context, f"{provider_name} receives its configured API key", entry.get("authorization") == f"Bearer {api_key}", entry.get("authorization", ""))
        body = entry.get("body", {})
        verify(context, f"{provider_name} receives its configured upstream model", body.get("model") == model_name, str(body.get("model")))
        verify(context, f"{provider_name} receives the expected shared request", body == expected_request(model_name), json.dumps(body, ensure_ascii=False))
        shared_fields = {key: value for key, value in body.items() if key != "model"}
        if common_fields is None:
            common_fields = shared_fields
        else:
            verify(context, "providers receive identical request fields apart from model mapping", shared_fields == common_fields, json.dumps(shared_fields, ensure_ascii=False))

    responses = context["browser_events"]["compare_responses"]
    verify(context, "browser submits both model requests through the dashboard", len(responses) == 2, json.dumps(responses, ensure_ascii=False))
    response_by_model = {item.get("request_body", {}).get("model_id"): item.get("status") for item in responses}
    verify(context, "gateway reports independent 200 and 502 outcomes", response_by_model == {
        f"{SUCCESS_PROVIDER}/{SUCCESS_ALIAS}": 200,
        f"{FAILURE_PROVIDER}/{FAILURE_ALIAS}": 502,
    }, json.dumps(responses, ensure_ascii=False))
    unexpected_http_errors = [
        error for error in context["browser_events"]["http_errors"]
        if not (error["method"] == "POST" and urlparse(error["url"]).path == "/dashboard/api/model-compare/run" and error["status"] == 502)
    ]
    verify(context, "browser has no unexpected HTTP errors", not unexpected_http_errors, json.dumps(unexpected_http_errors, ensure_ascii=False))
    verify(context, "browser has no uncaught JavaScript errors", not context["browser_events"]["page_errors"], json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
    expected_console_error = "Failed to load resource: the server responded with a status of 502 (Bad Gateway)"
    console_errors = [
        event for event in context["browser_events"]["console"]
        if event["type"] == "error" and event["text"] != expected_console_error
    ]
    verify(context, "browser has no unexpected console errors", not console_errors, json.dumps(console_errors, ensure_ascii=False))


def run_smoke(context, output_dir):
    script_path = Path(__file__).resolve()
    repo_root = script_path.parent.parent
    external_gateway_url = os.environ.get("MODEL_COMPARE_GATEWAY_URL")
    external_requests_path = os.environ.get("MODEL_COMPARE_UPSTREAM_REQUESTS_FILE")
    if external_gateway_url:
        gateway_url = external_gateway_url.rstrip("/")
        context["validation"]["gateway_mode"] = "external"
        if not external_requests_path:
            raise RuntimeError("MODEL_COMPARE_UPSTREAM_REQUESTS_FILE is required with MODEL_COMPARE_GATEWAY_URL")
        request_log_path = Path(external_requests_path).expanduser()
        context["validation"]["upstream_requests_path"] = str(request_log_path)
        wait_for_gateway(None, gateway_url)
        page = launch_browser(context, gateway_url)
        submit_comparison(context, page)
        histories = read_external_requests(request_log_path)
        context["upstream_requests"] = histories
        validate_requests(context, histories)
        context["validation"]["status"] = "passed"
        return

    gateway_port, success_port, failure_port = available_ports(3)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    config_path = output_dir / "gateway.yaml"
    gateway_log = output_dir / "gateway.log"
    context["validation"]["gateway_url"] = gateway_url
    context["validation"]["config_path"] = str(config_path)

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

    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: {SUCCESS_PROVIDER}
    base_url: http://127.0.0.1:{success_port}/v1
    api_key: {SUCCESS_KEY}
    models:
      - alias: {SUCCESS_ALIAS}
        model: {SUCCESS_MODEL}
  - name: {FAILURE_PROVIDER}
    base_url: http://127.0.0.1:{failure_port}/v1
    api_key: {FAILURE_KEY}
    models:
      - alias: {FAILURE_ALIAS}
        model: {FAILURE_MODEL}
''',
        encoding="utf-8",
    )

    history = []
    history_lock = threading.Lock()
    success_server = make_provider(success_port, SUCCESS_PROVIDER, SUCCESS_MODEL, SUCCESS_ANSWER, history, history_lock)
    failure_server = make_provider(failure_port, FAILURE_PROVIDER, FAILURE_MODEL, "", history, history_lock, failing=True)
    context["providers"] = [success_server, failure_server]
    for server in context["providers"]:
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        context["provider_threads"].append(thread)

    verify_provider_health(context, success_port, SUCCESS_PROVIDER)
    verify_provider_health(context, failure_port, FAILURE_PROVIDER)

    with gateway_log.open("w", encoding="utf-8") as log_file:
        context["gateway"] = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=repo_root,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    wait_for_gateway(context["gateway"], gateway_url)
    page = launch_browser(context, gateway_url)
    submit_comparison(context, page)
    with history_lock:
        histories = list(history)
    context["upstream_requests"] = histories
    validate_requests(context, histories)
    context["validation"]["status"] = "passed"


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


def main():
    output_dir = artifact_directory()
    context = {
        "validation": {"status": "running", "checks": []},
        "browser_events": {"console": [], "page_errors": [], "http_errors": [], "compare_responses": []},
        "upstream_requests": [],
        "providers": [],
        "provider_threads": [],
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
        cleanup_errors = []
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.screenshot(path=str(output_dir / "model-comparison.png"), full_page=True)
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
        for server in context["providers"]:
            try:
                server.shutdown()
                server.server_close()
            except Exception as error:
                cleanup_errors.append(f"Could not stop {server.fixture_name}: {error}")
        for thread in context["provider_threads"]:
            thread.join(timeout=5)
        if cleanup_errors:
            context["validation"]["status"] = "failed"
            failure = (failure + "\n" if failure else "") + "\n".join(cleanup_errors)
            exit_code = 1
        write_json(output_dir / "browser-events.json", context["browser_events"])
        write_json(output_dir / "upstream-requests.json", context["upstream_requests"])
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            failure_path.write_text(failure or "Model comparison browser smoke failed.\n", encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    print(f"Model comparison browser smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Model comparison browser smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
