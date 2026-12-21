#!/usr/bin/env python3
"""Run the model-comparison Markdown export flow against a real local gateway.

The smoke test starts a pair of OpenAI-compatible HTTP fixtures for each scenario,
starts ``llm-router`` with those fixtures, drives the real dashboard with
Playwright, and records the browser/upstream traffic and exported Markdown.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.error import URLError
from urllib.parse import urlparse
from urllib.request import urlopen


PROMPT = (
    "请比较这段 Markdown，并保留原样代码：\n"
    "```text\n"
    "alpha `beta`\n"
    "```"
)
SYSTEM_PROMPT = (
    "系统提示包含反引号：\n"
    "````json\n"
    '{"fixture":true}\n'
    "````"
)

SUCCESS_ANSWER_A = "成功回答 A：保留 `tick-a`。"
SUCCESS_ANSWER_B = "成功回答 B：保留 `tick-b`。"
FENCED_ANSWER_A = (
    "成功回答 A：\n"
    "```python\n"
    'print("fixture-a")\n'
    "```\n"
    "代码中的 `tick-a` 仍然保留。"
)
FENCED_ANSWER_B = (
    "成功回答 B：\n"
    "```javascript\n"
    'console.log("fixture-b");\n'
    "```\n"
    "代码中的 `tick-b` 仍然保留。"
)
FAILURE_ERROR = "上游返回 HTTP 503"

SCENARIOS: dict[str, dict[str, Any]] = {
    "success": {
        "prompt": PROMPT,
        "system_prompt": SYSTEM_PROMPT,
        "export_while_generating": True,
        "providers": [
            {
                "provider": "markdown-success-provider-a",
                "alias": "markdown-success-a",
                "model": "markdown-success-upstream-a",
                "key": "router-markdown-success-a-key",
                "answer": SUCCESS_ANSWER_A,
                "failing": False,
                "response_delay_ms": 2000,
            },
            {
                "provider": "markdown-success-provider-b",
                "alias": "markdown-success-b",
                "model": "markdown-success-upstream-b",
                "key": "router-markdown-success-b-key",
                "answer": SUCCESS_ANSWER_B,
                "failing": False,
                "response_delay_ms": 2000,
            },
        ],
        "expected_statuses": {"complete": 2, "failed": 0},
    },
    "partial": {
        "prompt": PROMPT,
        "system_prompt": SYSTEM_PROMPT,
        "providers": [
            {
                "provider": "markdown-partial-provider-ok",
                "alias": "markdown-partial-ok",
                "model": "markdown-partial-upstream-ok",
                "key": "router-markdown-partial-ok-key",
                "answer": SUCCESS_ANSWER_A,
                "failing": False,
            },
            {
                "provider": "markdown-partial-provider-fail",
                "alias": "markdown-partial-fail",
                "model": "markdown-partial-upstream-fail",
                "key": "router-markdown-partial-fail-key",
                "answer": "",
                "failing": True,
            },
        ],
        "expected_statuses": {"complete": 1, "failed": 1},
    },
    "fenced_code": {
        "prompt": PROMPT,
        "system_prompt": SYSTEM_PROMPT,
        "providers": [
            {
                "provider": "markdown-fenced-provider-a",
                "alias": "markdown-fenced-a",
                "model": "markdown-fenced-upstream-a",
                "key": "router-markdown-fenced-a-key",
                "answer": FENCED_ANSWER_A,
                "failing": False,
            },
            {
                "provider": "markdown-fenced-provider-b",
                "alias": "markdown-fenced-b",
                "model": "markdown-fenced-upstream-b",
                "key": "router-markdown-fenced-b-key",
                "answer": FENCED_ANSWER_B,
                "failing": False,
            },
        ],
        "expected_statuses": {"complete": 2, "failed": 0},
    },
}


class ReusableThreadingHTTPServer(ThreadingHTTPServer):
    allow_reuse_address = True


def artifact_directory() -> Path:
    configured = os.environ.get("MODEL_COMPARE_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="router-comparison-markdown-")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def utc_now() -> str:
    return datetime.now(timezone.utc).isoformat()


def write_json(path: Path, value: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def available_ports(count: int) -> list[int]:
    reservations: list[socket.socket] = []
    try:
        ports: list[int] = []
        for _ in range(count):
            reservation = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            reservation.bind(("127.0.0.1", 0))
            reservations.append(reservation)
            ports.append(reservation.getsockname()[1])
        return ports
    finally:
        for reservation in reservations:
            reservation.close()


def read_json_url(url: str, timeout: float = 5) -> Any:
    with urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise RuntimeError(f"GET {url} returned HTTP {response.status}")
        return json.loads(response.read().decode("utf-8"))


def verify(context: dict[str, Any], name: str, condition: bool, detail: str) -> None:
    check = {"name": name, "passed": bool(condition), "detail": detail}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def verify_provider_health(context: dict[str, Any], port: int, provider: str) -> None:
    try:
        with urlopen(f"http://127.0.0.1:{port}/health", timeout=2) as response:
            status = response.status
            body = response.read().decode("utf-8")
    except (OSError, URLError) as error:
        status = None
        body = str(error)
    verify(
        context,
        f"{provider} local OpenAI-compatible fixture is healthy",
        status == 200 and body == "ok",
        f"HTTP {status}: {body}",
    )


def wait_for_upstream_request_count(
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
    expected_count: int,
    timeout: float = 5,
) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        with history_lock:
            if len(history) == expected_count:
                return
        time.sleep(0.01)
    with history_lock:
        actual_count = len(history)
    raise TimeoutError(f"Expected {expected_count} fixture requests before export, received {actual_count}")


def wait_for_gateway(process: subprocess.Popen[Any] | None, gateway_url: str, timeout: float = 30) -> None:
    deadline = time.monotonic() + timeout
    last_error: BaseException | None = None
    while time.monotonic() < deadline:
        if process is not None and process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            payload = read_json_url(f"{gateway_url}/dashboard/api/model-compare/models", timeout=1)
            if isinstance(payload, dict) and isinstance(payload.get("models"), list):
                return
            raise ValueError("model list response did not contain a models array")
        except (OSError, URLError, ValueError, RuntimeError) as error:
            last_error = error
            time.sleep(0.1)
    raise TimeoutError(f"Gateway did not become ready: {last_error}")


def make_provider(
    port: int,
    provider_spec: dict[str, Any],
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
) -> ReusableThreadingHTTPServer:
    class ProviderHandler(BaseHTTPRequestHandler):
        def _respond(self, status: int, body: bytes, content_type: str = "application/json; charset=utf-8") -> None:
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self) -> None:  # noqa: N802 - BaseHTTPRequestHandler API
            if self.path == "/health":
                self._respond(200, b"ok", "text/plain; charset=utf-8")
                return
            self._respond(404, b'{"error":"not found"}')

        def do_POST(self) -> None:  # noqa: N802 - BaseHTTPRequestHandler API
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                request_body: Any = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
            entry = {
                "provider": provider_spec["provider"],
                "method": self.command,
                "path": self.path,
                # This private value is checked in memory and removed before persistence.
                "_authorization": self.headers.get("Authorization", ""),
                "body": request_body,
            }
            with history_lock:
                history.append(entry)

            if self.path != "/v1/chat/completions":
                self._respond(404, b'{"error":"not found"}')
                return
            time.sleep(provider_spec.get("response_delay_ms", 0) / 1000)
            if provider_spec["failing"]:
                self._respond(503, b'{"error":"fixture upstream failure"}')
                return

            events: list[Any] = [
                {"choices": [{"delta": {"content": provider_spec["answer"]}}]},
                {"choices": [], "usage": {"prompt_tokens": 7, "completion_tokens": 5, "total_tokens": 12}},
                "[DONE]",
            ]
            body = b"".join(
                ("data: " + (event if isinstance(event, str) else json.dumps(event, ensure_ascii=False)) + "\n\n").encode("utf-8")
                for event in events
            )
            self._respond(200, body, "text/event-stream; charset=utf-8")

        def log_message(self, format_string: str, *args: Any) -> None:
            return

    server = ReusableThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    server.fixture_name = provider_spec["provider"]
    return server


def stop_process(process: subprocess.Popen[Any] | None) -> int | None:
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


def parse_post_data(raw: str | None) -> Any:
    if not raw:
        return None
    try:
        return json.loads(raw)
    except json.JSONDecodeError:
        return {"raw_body": raw}


def install_browser_event_handlers(page: Any, context: dict[str, Any]) -> None:
    events = context["browser_events"]

    def record_request(request: Any) -> None:
        parsed = urlparse(request.url)
        post_data = request.post_data
        entry: dict[str, Any] = {
            "type": "request",
            "method": request.method,
            "url": request.url,
            "path": parsed.path,
        }
        if post_data is not None:
            entry["post_data"] = parse_post_data(post_data)
        events["network"].append(entry)
        if parsed.path == "/dashboard/api/model-compare/run" and request.method == "POST":
            events["compare_requests"].append({
                "method": request.method,
                "url": request.url,
                "request_body": parse_post_data(post_data),
            })

    def record_response(response: Any) -> None:
        parsed = urlparse(response.url)
        entry = {
            "type": "response",
            "method": response.request.method,
            "url": response.url,
            "path": parsed.path,
            "status": response.status,
        }
        events["network"].append(entry)
        if response.status >= 400:
            events["http_errors"].append({
                "method": response.request.method,
                "url": response.url,
                "status": response.status,
            })
        if parsed.path == "/dashboard/api/model-compare/run" and response.request.method == "POST":
            events["compare_responses"].append({
                "status": response.status,
                "request_body": parse_post_data(response.request.post_data),
            })

    page.on("request", record_request)
    page.on("response", record_response)
    page.on("console", lambda message: events["console"].append({"type": message.type, "text": message.text}))
    page.on("pageerror", lambda error: events["page_errors"].append(str(error)))


def markdown_fence(value: str) -> str:
    runs = re.findall(r"`+", value or "")
    longest = max((len(run) for run in runs), default=0)
    return "`" * max(3, longest + 1)


def longest_markdown_fence(value: str) -> int:
    return max((len(run) for run in re.findall(r"`+", value or "")), default=0)


def expected_request(provider_spec: dict[str, Any], scenario: dict[str, Any]) -> dict[str, Any]:
    return {
        "model": provider_spec["model"],
        "messages": [
            {"role": "system", "content": scenario["system_prompt"]},
            {"role": "user", "content": scenario["prompt"]},
        ],
        "stream": True,
        "stream_options": {"include_usage": True},
    }


def submit_comparison(
    context: dict[str, Any],
    page: Any,
    scenario: dict[str, Any],
    scenario_dir: Path,
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
) -> None:
    providers = scenario["providers"]
    expected_ids = {f"{item['provider']}/{item['alias']}" for item in providers}
    inputs = page.locator("#compare-models input")
    actual_ids = {inputs.nth(index).get_attribute("value") for index in range(inputs.count())}
    verify(
        context,
        "dashboard lists exactly the two configured models",
        actual_ids == expected_ids,
        json.dumps(sorted(actual_ids), ensure_ascii=False),
    )

    for index in range(inputs.count()):
        if inputs.nth(index).get_attribute("value") in expected_ids:
            inputs.nth(index).check()
    page.locator("#compare-system-prompt").fill(scenario["system_prompt"])
    page.locator("#compare-prompt").fill(scenario["prompt"])
    verify(
        context,
        "comparison submit is enabled after selecting two models",
        not page.locator("#compare-run").is_disabled(),
        "two models and a prompt are selected",
    )
    page.locator("#compare-run").click()

    confirmation = page.locator("#compare-confirmation")
    confirmation.wait_for(state="visible", timeout=5000)
    confirmation_prompt = page.locator("#compare-confirmation-prompt").inner_text()
    confirmation_system = page.locator("#compare-confirmation-system").inner_text()
    verify(context, "confirmation preserves the Markdown prompt", confirmation_prompt == scenario["prompt"], confirmation_prompt)
    verify(context, "confirmation preserves the Markdown system prompt", confirmation_system == scenario["system_prompt"], confirmation_system)
    expected_details = {
        f"{item['provider']} · {item['alias']} · {item['model']}" for item in providers
    }
    actual_details = set(confirmation.locator(".compare-confirmation-model-details").all_text_contents())
    verify(
        context,
        "confirmation shows both configured model mappings",
        actual_details == expected_details,
        json.dumps(sorted(actual_details), ensure_ascii=False),
    )
    page.locator("#compare-confirmation-submit").click()

    if scenario.get("export_while_generating"):
        page.wait_for_function(
            "document.querySelectorAll('#compare-results .compare-result-status.running').length === 2",
            timeout=5000,
        )
        verify(
            context,
            "both model requests are pending when the early export begins",
            len(context["browser_events"]["compare_requests"]) == 2,
            json.dumps(context["browser_events"]["compare_requests"], ensure_ascii=False),
        )
        wait_for_upstream_request_count(history, history_lock, len(scenario["providers"]))
        verify(
            context,
            "both model requests remain pending until the early export",
            page.locator("#compare-results .compare-result-status.running").count() == 2,
            json.dumps(page.locator("#compare-results .compare-result-status").all_text_contents(), ensure_ascii=False),
        )
        export_while_generating(context, page, scenario, scenario_dir, history, history_lock)

    expected_complete = scenario["expected_statuses"]["complete"]
    expected_failed = scenario["expected_statuses"]["failed"]
    page.wait_for_function(
        "([complete, failed]) => "
        "document.querySelectorAll('#compare-results .compare-result-status.complete').length === complete "
        "&& document.querySelectorAll('#compare-results .compare-result-status.failed').length === failed",
        arg=[expected_complete, expected_failed],
        timeout=30000,
    )
    cards = page.locator("#compare-results .compare-result-card").evaluate_all(
        "cards => cards.map(card => ({"
        "model_id: card.dataset.modelId,"
        "model_details: card.querySelector('.compare-result-model').textContent.trim(),"
        "status: card.querySelector('.compare-result-status').textContent.trim(),"
        "status_class: card.querySelector('.compare-result-status').className,"
        "response: card.querySelector('.compare-result-response').textContent,"
        "error: card.querySelector('.compare-result-error').textContent.trim(),"
        "latency: card.querySelector('.compare-result-latency').textContent.trim(),"
        "first_response: card.querySelector('.compare-result-first-response').textContent.trim()"
        "}))"
    )
    context["validation"]["result_cards"] = cards
    by_id = {card["model_id"]: card for card in cards}
    verify(context, "two independent result cards are rendered", len(cards) == 2 and set(by_id) == expected_ids, json.dumps(cards, ensure_ascii=False))
    complete_cards = [card for card in cards if "complete" in card.get("status_class", "")]
    failed_cards = [card for card in cards if "failed" in card.get("status_class", "")]
    verify(context, "result card completion counts match the scenario", len(complete_cards) == expected_complete and len(failed_cards) == expected_failed, json.dumps(cards, ensure_ascii=False))
    for provider in providers:
        model_id = f"{provider['provider']}/{provider['alias']}"
        card = by_id.get(model_id, {})
        if provider["failing"]:
            verify(context, f"{model_id} shows the gateway failure", card.get("status") == "调用失败" and card.get("error") == FAILURE_ERROR, json.dumps(card, ensure_ascii=False))
            verify(context, f"{model_id} failed card has no successful answer", card.get("response") == "该模型未返回回答。", json.dumps(card, ensure_ascii=False))
        else:
            verify(context, f"{model_id} shows its own answer", provider["answer"] in card.get("response", ""), json.dumps(card, ensure_ascii=False))
            if longest_markdown_fence(provider["answer"]):
                verify(context, f"{model_id} preserves its fenced-code answer", provider["answer"] in card.get("response", ""), json.dumps(card, ensure_ascii=False))
            verify(context, f"{model_id} displays latency", "毫秒" in card.get("latency", "") and "—" not in card.get("latency", ""), card.get("latency", ""))
    expected_summary = f"{expected_complete} 个回答已完成，{expected_failed} 个调用失败。" if expected_failed else f"{expected_complete} 个回答已完成。"
    page.wait_for_function(
        "expected => document.querySelector('#compare-results-summary').textContent.trim() === expected",
        arg=expected_summary,
        timeout=5000,
    )
    summary = page.locator("#compare-results-summary").inner_text()
    verify(context, "result summary matches independent model outcomes", summary == expected_summary, summary)


def validate_network(context: dict[str, Any], scenario: dict[str, Any]) -> None:
    providers = scenario["providers"]
    expected_ids = {f"{item['provider']}/{item['alias']}" for item in providers}
    requests = context["browser_events"]["compare_requests"]
    responses = context["browser_events"]["compare_responses"]
    verify(context, "browser sends exactly two comparison requests", len(requests) == 2, json.dumps(requests, ensure_ascii=False))
    request_models = [item.get("request_body", {}).get("model_id") for item in requests]
    verify(context, "browser requests contain each selected model once", set(request_models) == expected_ids and len(set(request_models)) == 2, json.dumps(request_models, ensure_ascii=False))
    for item in requests:
        body = item.get("request_body") or {}
        verify(context, "comparison request contains the shared prompt", body.get("prompt") == scenario["prompt"], json.dumps(body, ensure_ascii=False))
        verify(context, "comparison request contains the shared system prompt", body.get("system_prompt") == scenario["system_prompt"], json.dumps(body, ensure_ascii=False))
    response_by_model = {item.get("request_body", {}).get("model_id"): item.get("status") for item in responses}
    expected_response_statuses = {f"{item['provider']}/{item['alias']}": (502 if item["failing"] else 200) for item in providers}
    verify(context, "gateway reports the expected independent HTTP outcomes", response_by_model == expected_response_statuses and len(responses) == 2, json.dumps(responses, ensure_ascii=False))
    expected_http_errors = [item for item in context["browser_events"]["http_errors"] if item["method"] == "POST" and urlparse(item["url"]).path == "/dashboard/api/model-compare/run" and item["status"] == 502]
    unexpected_http_errors = [item for item in context["browser_events"]["http_errors"] if item not in expected_http_errors]
    expected_failure_count = sum(1 for item in providers if item["failing"])
    verify(context, "browser has only expected comparison HTTP failures", len(expected_http_errors) == expected_failure_count and not unexpected_http_errors, json.dumps(context["browser_events"]["http_errors"], ensure_ascii=False))
    verify(context, "browser has no uncaught JavaScript errors", not context["browser_events"]["page_errors"], json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))


def validate_upstream(context: dict[str, Any], scenario: dict[str, Any], history: list[dict[str, Any]]) -> None:
    providers = scenario["providers"]
    verify(context, "local fixtures receive exactly two model calls", len(history) == 2, f"received {len(history)} request(s)")
    common_fields: dict[str, Any] | None = None
    for provider in providers:
        entries = [entry for entry in history if entry.get("provider") == provider["provider"]]
        verify(context, f"{provider['provider']} receives one request", len(entries) == 1, f"received {len(entries)} request(s)")
        entry = entries[0] if entries else {}
        verify(context, f"{provider['provider']} receives the chat completions endpoint", entry.get("path") == "/v1/chat/completions", str(entry.get("path")))
        auth_matches = entry.get("_authorization") == f"Bearer {provider['key']}"
        verify(context, f"{provider['provider']} receives its configured API key", auth_matches, "Authorization header matched" if auth_matches else "Authorization header did not match")
        body = entry.get("body", {})
        expected = expected_request(provider, scenario)
        verify(context, f"{provider['provider']} receives the expected request body", body == expected, json.dumps(body, ensure_ascii=False))
        shared_fields = {key: value for key, value in body.items() if key != "model"}
        if common_fields is None:
            common_fields = shared_fields
        else:
            verify(context, "fixtures receive identical request fields apart from model mapping", shared_fields == common_fields, json.dumps(shared_fields, ensure_ascii=False))


def redact_history(history: list[dict[str, Any]]) -> list[dict[str, Any]]:
    redacted: list[dict[str, Any]] = []
    for entry in history:
        copy = {key: value for key, value in entry.items() if key != "_authorization"}
        copy["authorization"] = "[REDACTED]" if entry.get("_authorization") else ""
        redacted.append(copy)
    return redacted


def launch_page(browser: Any, gateway_url: str, context: dict[str, Any]) -> tuple[Any, Any]:
    browser_context = browser.new_context(viewport={"width": 1440, "height": 1000}, accept_downloads=True)
    page = browser_context.new_page()
    install_browser_event_handlers(page, context)
    page.goto(f"{gateway_url}/#model-compare", wait_until="domcontentloaded", timeout=30000)
    page.locator("#compare-models input").first.wait_for(state="attached", timeout=15000)
    page.wait_for_function(
        "document.querySelectorAll('#compare-models input').length === 2 "
        "&& Array.from(document.querySelectorAll('#compare-models input')).every((input) => !input.disabled)",
        timeout=15000,
    )
    return browser_context, page


def download_markdown(
    context: dict[str, Any],
    page: Any,
    scenario_dir: Path,
    download_label: str,
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
) -> tuple[Path, str]:
    button = page.locator("#compare-export-markdown")
    verify(context, f"Markdown export button is enabled for {download_label}", not button.is_disabled(), "comparison state is available for export")
    with history_lock:
        upstream_before = len(history)
    before = {
        "browser_comparison_requests": len(context["browser_events"]["compare_requests"]),
        "fixture_requests": upstream_before,
    }
    with page.expect_download(timeout=10000) as download_info:
        button.click()
    download = download_info.value
    path = scenario_dir / f"comparison-{context['scenario_name']}-{download_label}.md"
    download.save_as(str(path))
    with history_lock:
        upstream_after = len(history)
    after = {
        "browser_comparison_requests": len(context["browser_events"]["compare_requests"]),
        "fixture_requests": upstream_after,
    }
    context["validation"].setdefault("markdown_download_request_counts", {})[download_label] = {
        "before": before,
        "after": after,
    }
    verify(context, f"Markdown export triggers no extra model request ({download_label})", before == after, json.dumps({"before": before, "after": after}, ensure_ascii=False))
    verify(context, f"Markdown export uses the expected filename ({download_label})", download.suggested_filename == "模型对照.md", download.suggested_filename)
    markdown = path.read_text(encoding="utf-8")
    context["validation"]["markdown_path"] = str(path)
    context["validation"]["markdown_bytes"] = len(markdown.encode("utf-8"))
    return path, markdown


def export_while_generating(
    context: dict[str, Any],
    page: Any,
    scenario: dict[str, Any],
    scenario_dir: Path,
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
) -> None:
    path, markdown = download_markdown(context, page, scenario_dir, "running", history, history_lock)
    verify(context, "in-progress Markdown export has the expected title", markdown.startswith("# 模型对照结果\n"), markdown[:80])
    verify(context, "in-progress Markdown export includes the original prompt", scenario["prompt"] in markdown, "prompt present")
    verify(context, "in-progress Markdown export records both models as generating", markdown.count("- 状态：正在生成") == 2, markdown)
    verify(context, "in-progress Markdown export explains pending answers", markdown.count("模型仍在生成回答。") == 2, markdown)
    context["validation"].setdefault("markdown_paths", {})["running"] = str(path)


def export_markdown(
    context: dict[str, Any],
    page: Any,
    scenario: dict[str, Any],
    scenario_dir: Path,
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
) -> Path:
    path, markdown = download_markdown(context, page, scenario_dir, "completed", history, history_lock)
    verify(context, "Markdown export has the expected title", markdown.startswith("# 模型对照结果\n"), markdown[:80])
    ui_prompt = page.locator("#compare-prompt").input_value()
    ui_system_prompt = page.locator("#compare-system-prompt").input_value()
    verify(context, "Markdown export preserves the prompt from the UI", ui_prompt == scenario["prompt"] and ui_prompt in markdown, ui_prompt)
    verify(context, "Markdown export preserves the system prompt from the UI", ui_system_prompt == scenario["system_prompt"] and ui_system_prompt in markdown, ui_system_prompt)
    prompt_block = f"{markdown_fence(scenario['prompt'])}\n{scenario['prompt']}\n{markdown_fence(scenario['prompt'])}"
    system_block = f"{markdown_fence(scenario['system_prompt'])}\n{scenario['system_prompt']}\n{markdown_fence(scenario['system_prompt'])}"
    verify(context, "prompt code fences are longer than embedded fences", len(markdown_fence(scenario["prompt"])) > longest_markdown_fence(scenario["prompt"]), markdown_fence(scenario["prompt"]))
    verify(context, "system prompt code fences are longer than embedded fences", len(markdown_fence(scenario["system_prompt"])) > longest_markdown_fence(scenario["system_prompt"]), markdown_fence(scenario["system_prompt"]))
    verify(context, "Markdown keeps the prompt inside a complete dynamic fence", prompt_block in markdown, prompt_block)
    verify(context, "Markdown keeps the system prompt inside a complete dynamic fence", system_block in markdown, system_block)
    ui_cards = {card["model_id"]: card for card in context["validation"].get("result_cards", [])}
    for provider in scenario["providers"]:
        model_id = f"{provider['provider']}/{provider['alias']}"
        card = ui_cards.get(model_id, {})
        details = f"{provider['provider']} · {provider['alias']} · {provider['model']}"
        section_start = markdown.rfind("\n## ", 0, markdown.find(f"- 模型：{details}")) + 1
        next_section_start = markdown.find("\n## ", section_start + 1)
        section = markdown[section_start:next_section_start if next_section_start >= 0 else len(markdown)]
        verify(context, f"Markdown matches {provider['alias']} model details from the UI", card.get("model_details") == details and f"- 模型：{card.get('model_details')}" in section, details)
        verify(context, f"Markdown matches {provider['alias']} status from the UI", f"- 状态：{card.get('status')}" in section, card.get("status", ""))
        verify(context, f"Markdown includes {provider['alias']} latency fields", "- 首段响应：" in section and "- 总耗时：" in section, details)
        if provider["failing"]:
            failure_block = f"{markdown_fence(FAILURE_ERROR)}\n{FAILURE_ERROR}\n{markdown_fence(FAILURE_ERROR)}"
            verify(context, f"Markdown matches {provider['alias']} error from the UI", card.get("error") == FAILURE_ERROR and failure_block in section, failure_block)
            verify(context, f"{provider['alias']} failed card retains the exact UI fallback answer", card.get("response") == "该模型未返回回答。", card.get("response", ""))
        else:
            answer = card.get("response", "")
            answer_block = f"{markdown_fence(answer)}\n{answer}\n{markdown_fence(answer)}"
            verify(context, f"UI shows the expected {provider['alias']} answer", answer == provider["answer"], answer)
            code_block = re.search(r"(`{3,}[^\n]*\n.*?\n`{3,})", answer, flags=re.DOTALL)
            if code_block is not None:
                verify(context, f"UI preserves fenced code in the {provider['alias']} answer", code_block.group(0) in answer, code_block.group(0))
            verify(context, f"Markdown matches the {provider['alias']} answer from the UI", answer and answer in section, answer)
            verify(
                context,
                f"Markdown fences the {provider['alias']} answer without early closure",
                len(markdown_fence(answer)) > longest_markdown_fence(answer) and answer_block in section,
                answer_block,
            )
    verify(context, "Markdown includes token usage fields", "- 用量：" in markdown and "令牌" in markdown, markdown)
    context["validation"]["markdown_path"] = str(path)
    return path


def sanitize_file(path: Path, secrets: list[str]) -> list[str]:
    try:
        data = path.read_bytes()
    except OSError:
        return []
    redacted: list[str] = []
    for secret in secrets:
        secret_bytes = secret.encode("utf-8")
        if secret_bytes in data:
            data = data.replace(secret_bytes, b"[REDACTED]")
            redacted.append(secret)
    if redacted:
        path.write_bytes(data)
    return redacted


def scan_artifacts(output_dir: Path, secrets: list[str]) -> list[str]:
    found: list[str] = []
    for path in output_dir.rglob("*"):
        if not path.is_file():
            continue
        try:
            data = path.read_bytes()
        except OSError:
            continue
        for secret in secrets:
            if secret.encode("utf-8") in data:
                found.append(str(path))
                break
    return found


def build_gateway(repo_root: Path) -> tuple[Path, str, Path]:
    temporary_dir = Path(tempfile.mkdtemp(prefix="router-comparison-build-"))
    binary = temporary_dir / "llm-router"
    build = subprocess.run(
        ["go", "build", "-o", str(binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    output = (build.stdout or "") + (build.stderr or "")
    if build.returncode != 0:
        shutil.rmtree(temporary_dir, ignore_errors=True)
        raise RuntimeError(f"Gateway build failed with exit code {build.returncode}:\n{output}")
    if not binary.is_file():
        shutil.rmtree(temporary_dir, ignore_errors=True)
        raise RuntimeError("Gateway build succeeded without producing a binary")
    return binary, output, temporary_dir


def run_scenario(
    name: str,
    scenario: dict[str, Any],
    binary: Path,
    browser: Any,
    output_dir: Path,
    repo_root: Path,
) -> dict[str, Any]:
    scenario_dir = output_dir / name
    scenario_dir.mkdir(parents=True, exist_ok=True)
    context: dict[str, Any] = {
        "scenario_name": name,
        "validation": {"status": "running", "checks": [], "started_at": utc_now()},
        "browser_events": {
            "network": [],
            "compare_requests": [],
            "compare_responses": [],
            "console": [],
            "page_errors": [],
            "http_errors": [],
        },
        "upstream_requests": [],
        "providers": [],
        "provider_threads": [],
        "gateway": None,
        "page": None,
        "browser_context": None,
        "gateway_log": scenario_dir / "gateway.log",
    }
    gateway_log = context["gateway_log"]
    config_dir: Path | None = None
    config_path: Path | None = None
    history: list[dict[str, Any]] = []
    history_lock = threading.Lock()
    started = time.monotonic()
    try:
        gateway_port, first_port, second_port = available_ports(3)
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        context["validation"]["gateway_url"] = gateway_url
        config_dir = Path(tempfile.mkdtemp(prefix="router-comparison-config-"))
        config_path = config_dir / "config.yaml"
        lines = [
            f'server:\n  address: "127.0.0.1:{gateway_port}"\n',
            "usage_costs: usage-costs.json\n",
            "providers:\n",
        ]
        for provider, port in zip(scenario["providers"], (first_port, second_port)):
            lines.append(
                f"  - name: {provider['provider']}\n"
                f"    base_url: http://127.0.0.1:{port}/v1\n"
                f"    api_key: {provider['key']}\n"
                "    models:\n"
                f"      - alias: {provider['alias']}\n"
                f"        model: {provider['model']}\n"
            )
        config_path.write_text("".join(lines), encoding="utf-8")
        context["validation"]["config_created_outside_artifacts"] = True

        for provider, port in zip(scenario["providers"], (first_port, second_port)):
            server = make_provider(port, provider, history, history_lock)
            context["providers"].append(server)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            context["provider_threads"].append(thread)
        for provider, port in zip(scenario["providers"], (first_port, second_port)):
            verify_provider_health(context, port, provider["provider"])

        with gateway_log.open("w", encoding="utf-8") as log_file:
            context["gateway"] = subprocess.Popen(
                [str(binary), "--config", str(config_path)],
                cwd=repo_root,
                stdout=log_file,
                stderr=subprocess.STDOUT,
            )
        wait_for_gateway(context["gateway"], gateway_url)
        browser_context, page = launch_page(browser, gateway_url, context)
        context["browser_context"] = browser_context
        context["page"] = page
        submit_comparison(context, page, scenario, scenario_dir, history, history_lock)
        export_markdown(context, page, scenario, scenario_dir, history, history_lock)
        validate_network(context, scenario)
        validate_upstream(context, scenario, history)
    finally:
        page = context.get("page")
        if page is not None:
            try:
                page.screenshot(path=str(scenario_dir / "model-comparison.png"), full_page=True)
            except Exception:
                if context["validation"].get("status") != "failed":
                    context["validation"]["status"] = "failed"
                context["validation"]["failure"] = traceback.format_exc()
            try:
                if not page.is_closed():
                    page.close()
            except Exception:
                pass
        browser_context = context.get("browser_context")
        if browser_context is not None:
            try:
                browser_context.close()
            except Exception:
                pass
        return_code = stop_process(context.get("gateway"))
        if return_code is not None:
            context["validation"].setdefault("process_exit_codes", {})["gateway"] = return_code
        for server in context["providers"]:
            try:
                server.shutdown()
                server.server_close()
            except Exception as error:
                context["validation"].setdefault("cleanup_errors", []).append(str(error))
        for thread in context["provider_threads"]:
            thread.join(timeout=5)
        if config_path is not None:
            try:
                config_path.unlink(missing_ok=True)
            except OSError:
                pass
        if config_dir is not None:
            shutil.rmtree(config_dir, ignore_errors=True)
        context["upstream_requests"] = redact_history(history)
        context["validation"]["upstream_request_count"] = len(history)
        context["validation"]["duration_seconds"] = round(time.monotonic() - started, 3)
        context["validation"]["finished_at"] = utc_now()
        if context["validation"]["status"] == "running":
            context["validation"]["status"] = "passed"
        sanitize_file(gateway_log, [provider["key"] for provider in scenario["providers"]])
        write_json(scenario_dir / "browser-events.json", context["browser_events"])
        write_json(scenario_dir / "upstream-requests.json", context["upstream_requests"])
        write_json(scenario_dir / "validation.json", context["validation"])
        failure = context["validation"].get("failure")
        failure_path = scenario_dir / "failure.log"
        if failure:
            failure_path.write_text(str(failure), encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    return {
        "validation": context["validation"],
        "browser_events": context["browser_events"],
        "upstream_requests": context["upstream_requests"],
    }


def main() -> int:
    output_dir = artifact_directory()
    script_path = Path(__file__).resolve()
    repo_root = script_path.parent.parent
    started_at = utc_now()
    execution: dict[str, Any] = {
        "started_at": started_at,
        "artifact_directory": str(output_dir),
        "scenarios": {},
    }
    root_validation: dict[str, Any] = {"status": "running", "checks": [], "scenarios": {}}
    aggregate_events: dict[str, Any] = {}
    aggregate_upstream: dict[str, Any] = {}
    exit_code = 0
    build_dir: Path | None = None
    browser = None
    playwright = None
    try:
        binary, build_output, build_dir = build_gateway(repo_root)
        root_validation["checks"].append({"name": "gateway build", "passed": True, "detail": "llm-router built successfully"})
        root_validation["build_output"] = build_output
        from playwright.sync_api import sync_playwright

        playwright = sync_playwright().start()
        browser = playwright.chromium.launch(headless=True)
        for name, scenario in SCENARIOS.items():
            try:
                result = run_scenario(name, scenario, binary, browser, output_dir, repo_root)
            except BaseException:
                result = {
                    "validation": {
                        "status": "failed",
                        "checks": [],
                        "failure": traceback.format_exc(),
                    },
                    "browser_events": {},
                    "upstream_requests": [],
                }
                scenario_dir = output_dir / name
                scenario_dir.mkdir(parents=True, exist_ok=True)
                write_json(scenario_dir / "validation.json", result["validation"])
                (scenario_dir / "failure.log").write_text(result["validation"]["failure"], encoding="utf-8")
            root_validation["scenarios"][name] = result["validation"]
            aggregate_events[name] = result["browser_events"]
            aggregate_upstream[name] = result["upstream_requests"]
            execution["scenarios"][name] = {
                "status": result["validation"].get("status"),
                "started_at": result["validation"].get("started_at"),
                "finished_at": result["validation"].get("finished_at"),
                "duration_seconds": result["validation"].get("duration_seconds"),
                "artifact_directory": str(output_dir / name),
            }
            if result["validation"].get("status") != "passed":
                exit_code = 1
    except BaseException:
        exit_code = 1
        root_validation["status"] = "failed"
        root_validation["failure"] = traceback.format_exc()
    finally:
        if browser is not None:
            try:
                browser.close()
            except Exception:
                pass
        if playwright is not None:
            try:
                playwright.stop()
            except Exception:
                pass
        if build_dir is not None:
            shutil.rmtree(build_dir, ignore_errors=True)

        if root_validation.get("scenarios") and all(
            item.get("status") == "passed" for item in root_validation["scenarios"].values()
        ) and not root_validation.get("failure"):
            root_validation["status"] = "passed"
        elif root_validation.get("status") == "running":
            root_validation["status"] = "failed"
        root_validation["finished_at"] = utc_now()
        root_validation["exit_code"] = exit_code
        execution["finished_at"] = root_validation["finished_at"]
        execution["status"] = root_validation["status"]
        execution["exit_code"] = exit_code
        write_json(output_dir / "browser-events.json", aggregate_events)
        write_json(output_dir / "upstream-requests.json", aggregate_upstream)
        write_json(output_dir / "validation.json", root_validation)
        write_json(output_dir / "execution.json", execution)
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")

        secrets = [provider["key"] for scenario in SCENARIOS.values() for provider in scenario["providers"]]
        redacted_paths: list[str] = []
        for path in output_dir.rglob("*"):
            if path.is_file():
                redacted = sanitize_file(path, secrets)
                if redacted:
                    redacted_paths.append(str(path))
        secret_paths = scan_artifacts(output_dir, secrets)
        root_validation["artifact_secret_scan"] = {
            "passed": not secret_paths,
            "redacted_paths": redacted_paths,
            "remaining_paths": secret_paths,
        }
        if secret_paths:
            exit_code = 1
            root_validation["status"] = "failed"
            root_validation["exit_code"] = exit_code
            (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        write_json(output_dir / "validation.json", root_validation)
        execution["status"] = root_validation["status"]
        execution["exit_code"] = exit_code
        write_json(output_dir / "execution.json", execution)

    print(f"Router comparison Markdown smoke {root_validation['status']}. Artifacts: {output_dir}")
    if exit_code:
        failure = root_validation.get("failure") or "One or more model comparison scenarios failed."
        print(failure, file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
