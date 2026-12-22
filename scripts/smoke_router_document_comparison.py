#!/usr/bin/env python3
"""Exercise document materials in the dashboard model-comparison flow."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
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


PROVIDERS = [
    {
        "provider": "document-compare-provider-a",
        "alias": "document-compare-a",
        "model": "document-compare-upstream-a",
        "key": "local-document-compare-a-key",
        "answers": ["模型 A：首轮分析了报名需求。", "模型 A：修订材料已将状态改为已确认。"],
        "fails_on_request": None,
    },
    {
        "provider": "document-compare-provider-b",
        "alias": "document-compare-b",
        "model": "document-compare-upstream-b",
        "key": "local-document-compare-b-key",
        "answers": ["模型 B：首轮识别了待确认状态。", "模型 B：第二轮上游故意失败。"],
        "fails_on_request": 2,
    },
]

QUESTION = "请依据以下材料，简要指出关键变化。"
SYSTEM_PROMPT = "只根据收到的原文回答。"
ORIGINAL_NAME = "requirements-sample.md"
EMPTY_NAME = "空白备注.txt"
REPLACED_NAME = "修订记录.md"
REPLACED_CONTENT = "日期：2026-12-21\n状态：已确认\n修订标记：DOC-B2"
FIRST_ANSWER_A = PROVIDERS[0]["answers"][0]
SECOND_ANSWER_A = PROVIDERS[0]["answers"][1]
FIRST_ANSWER_B = PROVIDERS[1]["answers"][0]
FAILURE_ERROR = "上游返回 HTTP 503"


class ReusableThreadingHTTPServer(ThreadingHTTPServer):
    allow_reuse_address = True


def utc_now() -> str:
    return datetime.now(timezone.utc).isoformat()


def artifact_directory() -> Path:
    configured = os.environ.get("MODEL_ROUTER_DOCUMENT_COMPARISON_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="router-document-comparison-")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path: Path, value: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def available_ports(count: int) -> list[int]:
    reservations: list[socket.socket] = []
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


def make_provider(
    port: int,
    provider_spec: dict[str, Any],
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
) -> ReusableThreadingHTTPServer:
    class ProviderHandler(BaseHTTPRequestHandler):
        request_count = 0

        def _respond(self, status: int, body: bytes, content_type: str = "application/json; charset=utf-8") -> None:
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self) -> None:
            if self.path == "/health":
                self._respond(200, b"ok", "text/plain; charset=utf-8")
                return
            self._respond(404, b'{"error":"not found"}')

        def do_POST(self) -> None:
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                request_body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = {"raw_body": raw_body.decode("utf-8", errors="replace")}
            with history_lock:
                ProviderHandler.request_count += 1
                request_number = ProviderHandler.request_count
                history.append({
                    "provider": provider_spec["provider"],
                    "request_number": request_number,
                    "method": self.command,
                    "path": self.path,
                    "body": request_body,
                })

            if self.path != "/v1/chat/completions":
                self._respond(404, b'{"error":"not found"}')
                return
            if provider_spec["fails_on_request"] == request_number:
                self._respond(503, b'{"error":"fixture upstream failure"}')
                return

            answer = provider_spec["answers"][request_number - 1]
            events = [
                {"choices": [{"delta": {"content": answer}}]},
                {"choices": [], "usage": {"prompt_tokens": 9, "completion_tokens": 7, "total_tokens": 16}},
                "[DONE]",
            ]
            response_body = b"".join(
                ("data: " + (event if isinstance(event, str) else json.dumps(event, ensure_ascii=False)) + "\n\n").encode("utf-8")
                for event in events
            )
            self._respond(200, response_body, "text/event-stream; charset=utf-8")

        def log_message(self, format_string: str, *args: Any) -> None:
            return

    server = ReusableThreadingHTTPServer(("127.0.0.1", port), ProviderHandler)
    server.daemon_threads = True
    return server


def wait_for_gateway(process: subprocess.Popen[Any], gateway_url: str, timeout: float = 30) -> None:
    deadline = time.monotonic() + timeout
    last_error: BaseException | None = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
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


def wait_for_history(history: list[dict[str, Any]], history_lock: threading.Lock, count: int) -> list[dict[str, Any]]:
    deadline = time.monotonic() + 10
    while time.monotonic() < deadline:
        with history_lock:
            if len(history) >= count:
                return list(history)
        time.sleep(0.01)
    with history_lock:
        actual_count = len(history)
    raise TimeoutError(f"Expected {count} upstream requests, received {actual_count}")


def expected_prompt(materials: list[tuple[str, str, bool]]) -> str:
    prompt = QUESTION
    for index, (name, content, is_empty) in enumerate(materials, start=1):
        label = "空文件" if is_empty else "UTF-8 原文"
        prompt += f"\n\n[对照材料 {index}：{name}（{label}）]\n{content}"
    return prompt


def expected_upstream_body(model: str, prompt: str) -> dict[str, Any]:
    return {
        "model": model,
        "messages": [
            {"role": "system", "content": SYSTEM_PROMPT},
            {"role": "user", "content": prompt},
        ],
        "stream": True,
        "stream_options": {"include_usage": True},
    }


def validate_round_requests(
    context: dict[str, Any],
    histories: list[dict[str, Any]],
    round_number: int,
    expected_materials: list[tuple[str, str, bool]],
) -> None:
    expected_user_prompt = expected_prompt(expected_materials)
    first_request_number = round_number
    for provider in PROVIDERS:
        entries = [
            entry for entry in histories
            if entry.get("provider") == provider["provider"] and entry.get("request_number") == first_request_number
        ]
        entry = entries[0] if entries else {}
        expected_body = expected_upstream_body(provider["model"], expected_user_prompt)
        verify(context, f"round {round_number}: {provider['provider']} receives one request", len(entries) == 1, f"received {len(entries)} matching request(s)")
        verify(context, f"round {round_number}: {provider['provider']} receives the shared full material prompt", entry.get("body") == expected_body, json.dumps(entry.get("body", {}), ensure_ascii=False))

    round_requests = [entry for entry in histories if entry.get("request_number") == first_request_number]
    shared_bodies = [
        {key: value for key, value in entry.get("body", {}).items() if key != "model"}
        for entry in round_requests
    ]
    verify(context, f"round {round_number}: providers receive identical request content", len(shared_bodies) == 2 and shared_bodies[0] == shared_bodies[1], json.dumps(shared_bodies, ensure_ascii=False))


def setup_browser(context: dict[str, Any], browser: Any, gateway_url: str) -> Any:
    page = browser.new_page(viewport={"width": 1440, "height": 1000}, accept_downloads=True)
    context["page"] = page
    page.on("console", lambda message: context["browser_events"]["console"].append({"type": message.type, "text": message.text, "location": message.location}))
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))

    def record_response(response: Any) -> None:
        path = urlparse(response.url).path
        if path == "/dashboard/api/model-compare/run":
            raw_body = response.request.post_data or "{}"
            try:
                request_body = json.loads(raw_body)
            except json.JSONDecodeError:
                request_body = {"raw_body": raw_body}
            context["browser_events"]["compare_responses"].append({"status": response.status, "request_body": request_body})
        if response.status >= 400:
            context["browser_events"]["http_errors"].append({"method": response.request.method, "url": response.url, "status": response.status})

    page.on("response", record_response)
    page.goto(f"{gateway_url}/#model-compare", wait_until="domcontentloaded", timeout=30000)
    page.locator("#compare-models input").first.wait_for(state="attached", timeout=15000)
    page.wait_for_function(
        "document.querySelectorAll('#compare-models input').length === 2 "
        "&& Array.from(document.querySelectorAll('#compare-models input')).every((input) => !input.disabled)",
        timeout=15000,
    )
    return page


def select_models_and_prompt(context: dict[str, Any], page: Any) -> None:
    expected_ids = {f"{provider['provider']}/{provider['alias']}" for provider in PROVIDERS}
    inputs = page.locator("#compare-models input")
    actual_ids = {inputs.nth(index).get_attribute("value") for index in range(inputs.count())}
    verify(context, "dashboard lists both configured local models", actual_ids == expected_ids, json.dumps(sorted(actual_ids)))
    for index in range(inputs.count()):
        if inputs.nth(index).get_attribute("value") in expected_ids:
            inputs.nth(index).check()
    page.locator("#compare-system-prompt").fill(SYSTEM_PROMPT)
    page.locator("#compare-prompt").fill(QUESTION)


def verify_confirmation(context: dict[str, Any], page: Any, expected_materials: list[tuple[str, str, bool]], round_number: int) -> None:
    confirmation = page.locator("#compare-confirmation")
    confirmation.wait_for(state="visible", timeout=5000)
    verify(context, f"round {round_number}: confirmation preserves the common question", page.locator("#compare-confirmation-prompt").inner_text() == QUESTION, page.locator("#compare-confirmation-prompt").inner_text())
    actual = confirmation.locator("#compare-confirmation-materials .compare-material-card").evaluate_all(
        "cards => cards.map(card => ({name: card.querySelector('.compare-material-name').textContent, "
        "status: card.querySelector('.compare-material-state').textContent, "
        "content: card.querySelector('.compare-material-preview pre').textContent}))"
    )
    expected = [
        {"name": f"{index}. {name}", "status": "空文件" if empty else "UTF-8 原文", "content": content or "（空文件）"}
        for index, (name, content, empty) in enumerate(expected_materials, start=1)
    ]
    verify(context, f"round {round_number}: confirmation shows exact material names and contents", actual == expected, json.dumps(actual, ensure_ascii=False))


def submit_round(
    context: dict[str, Any],
    page: Any,
    output_dir: Path,
    round_number: int,
    expected_materials: list[tuple[str, str, bool]],
    expected_statuses: dict[str, int],
    expected_banner: str,
    stale_values: tuple[str, ...] = (),
) -> None:
    page.locator("#compare-run").click()
    verify_confirmation(context, page, expected_materials, round_number)
    page.locator("#compare-confirmation-submit").click()
    complete_count = 2 if expected_statuses["complete"] == 2 else 1
    failed_count = expected_statuses["failed"]
    page.wait_for_function(
        "counts => document.querySelectorAll('#compare-results .compare-result-status.complete').length === counts.complete "
        "&& document.querySelectorAll('#compare-results .compare-result-status.failed').length === counts.failed",
        arg={"complete": complete_count, "failed": failed_count},
        timeout=30000,
    )
    cards = page.locator("#compare-results .compare-result-card").evaluate_all(
        "cards => cards.map(card => ({model_id: card.dataset.modelId, "
        "status: card.querySelector('.compare-result-status').textContent.trim(), "
        "status_class: card.querySelector('.compare-result-status').className, "
        "response: card.querySelector('.compare-result-response').textContent.trim(), "
        "error: card.querySelector('.compare-result-error').textContent.trim()}))"
    )
    context["validation"]["rounds"][str(round_number)]["result_cards"] = cards
    by_id = {card["model_id"]: card for card in cards}
    for provider in PROVIDERS:
        model_id = f"{provider['provider']}/{provider['alias']}"
        card = by_id.get(model_id, {})
        failing = provider["provider"] == PROVIDERS[1]["provider"] and round_number == 2
        verify(context, f"round {round_number}: {model_id} has expected independent status", ("failed" in card.get("status_class", "")) if failing else ("complete" in card.get("status_class", "")), json.dumps(card, ensure_ascii=False))
        if failing:
            verify(context, f"round {round_number}: failed model displays upstream error", card.get("error") == FAILURE_ERROR, card.get("error", ""))
        else:
            answer = provider["answers"][round_number - 1]
            verify(context, f"round {round_number}: successful answer is displayed", answer in card.get("response", ""), card.get("response", ""))

    summary = page.locator("#compare-results-summary").inner_text()
    expected_summary = "2 个回答已完成。" if failed_count == 0 else "1 个回答已完成，1 个调用失败。"
    verify(context, f"round {round_number}: result summary matches independent outcomes", summary == expected_summary, summary)
    banner = page.locator("#compare-run-status").inner_text()
    verify(context, f"round {round_number}: final completion banner is preserved", banner == expected_banner, banner)

    screenshot_path = output_dir / f"round-{round_number}.png"
    page.screenshot(path=str(screenshot_path), full_page=True)
    context["validation"]["rounds"][str(round_number)]["screenshot_path"] = str(screenshot_path)

    with page.expect_download(timeout=10000) as download_info:
        page.locator("#compare-export-markdown").click()
    download = download_info.value
    markdown_path = output_dir / f"round-{round_number}-comparison.md"
    download.save_as(str(markdown_path))
    markdown = markdown_path.read_text(encoding="utf-8")
    verify(context, f"round {round_number}: Markdown export contains the common question", QUESTION in markdown, str(markdown_path))
    verify(context, f"round {round_number}: Markdown export contains the system prompt", SYSTEM_PROMPT in markdown, str(markdown_path))
    for name, content, is_empty in expected_materials:
        verify(context, f"round {round_number}: Markdown export contains material {name}", name in markdown and (content in markdown if content else "（空文件）" in markdown), str(markdown_path))
    for provider in PROVIDERS:
        model_id = f"{provider['provider']}/{provider['alias']}"
        verify(context, f"round {round_number}: Markdown export identifies {model_id}", all(value in markdown for value in (provider["provider"], provider["alias"], provider["model"])), str(markdown_path))
        failing = provider["provider"] == PROVIDERS[1]["provider"] and round_number == 2
        expected_status = "调用失败" if failing else "已完成"
        verify(context, f"round {round_number}: Markdown export preserves {model_id} status", f"- 状态：{expected_status}" in markdown, str(markdown_path))
        if failing:
            verify(context, f"round {round_number}: Markdown export preserves {model_id} failure details", FAILURE_ERROR in markdown, str(markdown_path))
        else:
            answer = provider["answers"][round_number - 1]
            verify(context, f"round {round_number}: Markdown export preserves {model_id} answer", answer in markdown, str(markdown_path))
    if round_number == 2:
        verify(context, "round 2: Markdown export excludes replaced materials and prior answers", not any(value and value in markdown for value in stale_values), str(markdown_path))
    context["validation"]["rounds"][str(round_number)]["markdown_path"] = str(markdown_path)
    context["validation"]["rounds"][str(round_number)]["download_suggested_filename"] = download.suggested_filename


def validate_browser_requests(context: dict[str, Any]) -> None:
    responses = context["browser_events"]["compare_responses"]
    expected_failed_model = f"{PROVIDERS[1]['provider']}/{PROVIDERS[1]['alias']}"
    expected = {
        f"{PROVIDERS[0]['provider']}/{PROVIDERS[0]['alias']}": [200, 200],
        expected_failed_model: [200, 502],
    }
    actual: dict[str, list[int]] = {}
    for response in responses:
        model_id = response.get("request_body", {}).get("model_id", "")
        actual.setdefault(model_id, []).append(response.get("status"))
    verify(context, "dashboard submits both models in both rounds", len(responses) == 4 and {key: sorted(value) for key, value in actual.items()} == {key: sorted(value) for key, value in expected.items()}, json.dumps(actual, ensure_ascii=False))
    failed_responses = [
        response for response in responses
        if response.get("request_body", {}).get("model_id") == expected_failed_model and response.get("status") == 502
    ]
    verify(context, "round 2: the intentionally failed model request returns one expected HTTP 502", len(failed_responses) == 1, json.dumps(failed_responses, ensure_ascii=False))
    verify(context, "browser has no uncaught JavaScript errors", not context["browser_events"]["page_errors"], json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
    console_errors = [event for event in context["browser_events"]["console"] if event["type"] == "error"]
    expected_console_error = "Failed to load resource: the server responded with a status of 502 (Bad Gateway)"
    expected_console_errors = [event for event in console_errors if event["text"] == expected_console_error]
    verify(
        context,
        "browser reports only the expected console error for the intentional HTTP 502",
        len(console_errors) == 1 and len(expected_console_errors) == len(failed_responses),
        json.dumps(console_errors, ensure_ascii=False),
    )
    expected_http_errors = [
        error for error in context["browser_events"]["http_errors"]
        if not (error["method"] == "POST" and urlparse(error["url"]).path == "/dashboard/api/model-compare/run" and error["status"] == 502)
    ]
    expected_http_502s = [
        error for error in context["browser_events"]["http_errors"]
        if error["method"] == "POST" and urlparse(error["url"]).path == "/dashboard/api/model-compare/run" and error["status"] == 502
    ]
    verify(context, "dashboard records one expected HTTP 502 and no other HTTP errors", len(expected_http_502s) == len(failed_responses) and not expected_http_errors, json.dumps(context["browser_events"]["http_errors"], ensure_ascii=False))


def verify_results_invalidated(context: dict[str, Any], page: Any, action: str) -> None:
    state = page.evaluate(
        """() => ({
          result_cards: document.querySelectorAll('#compare-results .compare-result-card').length,
          snapshot_hidden: document.querySelector('#compare-snapshot').hidden,
          snapshot_text: document.querySelector('#compare-snapshot').textContent,
          markdown_export_disabled: document.querySelector('#compare-export-markdown').disabled,
          csv_export_disabled: document.querySelector('#compare-export-csv').disabled,
        })"""
    )
    expected = {
        "result_cards": 0,
        "snapshot_hidden": True,
        "snapshot_text": "",
        "markdown_export_disabled": True,
        "csv_export_disabled": True,
    }
    verify(context, f"{action}: prior cards and snapshot are cleared and both exports are disabled", state == expected, json.dumps(state, ensure_ascii=False))


def run_smoke(context: dict[str, Any], output_dir: Path, browser: Any, repo_root: Path) -> None:
    original_content = (repo_root / "examples/document_comparison/requirements-sample.md").read_text(encoding="utf-8")
    context["validation"]["round_one_material_path"] = str(repo_root / "examples/document_comparison/requirements-sample.md")
    fixture_dir = Path(tempfile.mkdtemp(prefix="router-document-comparison-files-", dir=tempfile.gettempdir()))
    empty_path = fixture_dir / EMPTY_NAME
    replacement_path = fixture_dir / REPLACED_NAME
    empty_path.write_text("", encoding="utf-8")
    replacement_path.write_text(REPLACED_CONTENT, encoding="utf-8")
    context["validation"]["temporary_material_paths"] = [str(empty_path), str(replacement_path)]
    gateway_port, provider_a_port, provider_b_port = available_ports(3)
    gateway_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    gateway_log = output_dir / "gateway.log"
    context["validation"]["gateway_url"] = gateway_url
    context["validation"]["gateway_log_path"] = str(gateway_log)

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    context["validation"]["build_output"] = build_output
    verify(context, "gateway build succeeds", build.returncode == 0 and gateway_binary.is_file(), build_output[-3000:])

    history: list[dict[str, Any]] = []
    history_lock = threading.Lock()
    provider_servers = [
        make_provider(provider_a_port, PROVIDERS[0], history, history_lock),
        make_provider(provider_b_port, PROVIDERS[1], history, history_lock),
    ]
    provider_threads: list[threading.Thread] = []
    gateway: subprocess.Popen[Any] | None = None
    config_dir = Path(tempfile.mkdtemp(prefix="router-document-comparison-runtime-", dir=tempfile.gettempdir()))
    config_path = config_dir / "gateway.yaml"
    log_file = gateway_log.open("w", encoding="utf-8")
    try:
        config_path.write_text(
            f'''server:
  address: "127.0.0.1:{gateway_port}"

providers:
  - name: {PROVIDERS[0]["provider"]}
    base_url: http://127.0.0.1:{provider_a_port}/v1
    api_key: {PROVIDERS[0]["key"]}
    models:
      - alias: {PROVIDERS[0]["alias"]}
        model: {PROVIDERS[0]["model"]}
  - name: {PROVIDERS[1]["provider"]}
    base_url: http://127.0.0.1:{provider_b_port}/v1
    api_key: {PROVIDERS[1]["key"]}
    models:
      - alias: {PROVIDERS[1]["alias"]}
        model: {PROVIDERS[1]["model"]}
''',
            encoding="utf-8",
        )
        for server in provider_servers:
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            provider_threads.append(thread)
        for provider, port in zip(PROVIDERS, (provider_a_port, provider_b_port)):
            with urlopen(f"http://127.0.0.1:{port}/health", timeout=2) as response:
                verify(context, f"{provider['provider']} fixture is healthy", response.status == 200 and response.read() == b"ok", f"HTTP {response.status}")

        gateway = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=repo_root,
            stdout=log_file,
            stderr=subprocess.STDOUT,
            text=True,
        )
        wait_for_gateway(gateway, gateway_url)
        page = setup_browser(context, browser, gateway_url)
        select_models_and_prompt(context, page)

        initial_status = page.locator("#compare-material-status").inner_text()
        verify(context, "page starts with an explicit no-material prompt", initial_status == "尚未添加材料；本次可只比较共同问题。", initial_status)
        verify(context, "page starts without material cards", page.locator("#compare-material-list .compare-material-card").count() == 0, page.locator("#compare-material-list").inner_text())
        with history_lock:
            initial_request_count = len(history)
        verify(context, "opening the comparison page sends no upstream request", initial_request_count == 0, str(initial_request_count))

        page.locator("#compare-material-files").set_input_files([
            str(repo_root / "examples/document_comparison/requirements-sample.md"),
            str(empty_path),
        ])
        page.wait_for_function("document.querySelectorAll('#compare-material-list .compare-material-card').length === 2", timeout=10000)
        first_material_state = page.locator("#compare-material-list .compare-material-state").all_text_contents()
        verify(context, "first upload retains non-empty and empty material states", first_material_state == ["UTF-8 原文", "空文件"], json.dumps(first_material_state, ensure_ascii=False))
        first_material_cards = page.locator("#compare-material-list .compare-material-card").evaluate_all(
            "cards => cards.map(card => ({name: card.querySelector('.compare-material-name').textContent, "
            "state: card.querySelector('.compare-material-state').textContent, "
            "content: card.querySelector('.compare-material-preview pre').textContent}))"
        )
        verify(
            context,
            "file selection previews the exact sample and empty file contents",
            first_material_cards == [
                {"name": f"1. {ORIGINAL_NAME}", "state": "UTF-8 原文", "content": original_content},
                {"name": f"2. {EMPTY_NAME}", "state": "空文件", "content": "（空文件）"},
            ],
            json.dumps(first_material_cards, ensure_ascii=False),
        )
        material_status = page.locator("#compare-material-status").inner_text()
        verify(context, "empty file shows an explicit material status", "其中 1 份为空文件" in material_status, material_status)
        with history_lock:
            requests_before_submit = len(history)
        verify(context, "selecting and previewing files sends no upstream request", requests_before_submit == 0, str(requests_before_submit))

        context["validation"]["rounds"]["1"] = {}
        submit_round(
            context,
            page,
            output_dir,
            1,
            [(ORIGINAL_NAME, original_content, False), (EMPTY_NAME, "", True)],
            {"complete": 2, "failed": 0},
            "所有模型均已完成回答。",
        )
        first_history = wait_for_history(history, history_lock, 2)
        validate_round_requests(context, first_history, 1, [(ORIGINAL_NAME, original_content, False), (EMPTY_NAME, "", True)])

        page.get_by_role("button", name=f"替换材料 {ORIGINAL_NAME}").click()
        page.locator("#compare-material-replace-file").set_input_files(str(replacement_path))
        page.wait_for_function(
            "document.querySelectorAll('#compare-material-list .compare-material-card').length === 2 "
            "&& document.querySelector('#compare-material-list').textContent.includes('修订记录.md')",
            timeout=10000,
        )
        verify_results_invalidated(context, page, "replacement")
        page.get_by_role("button", name=f"移除材料 {EMPTY_NAME}").click()
        page.wait_for_function("document.querySelectorAll('#compare-material-list .compare-material-card').length === 1", timeout=5000)
        verify_results_invalidated(context, page, "removal")
        remaining_material = page.locator("#compare-material-list .compare-material-name").inner_text()
        verify(context, "replacement and removal leave only the new material", REPLACED_NAME in remaining_material and ORIGINAL_NAME not in page.locator("#compare-material-list").inner_text() and EMPTY_NAME not in page.locator("#compare-material-list").inner_text(), page.locator("#compare-material-list").inner_text())
        with history_lock:
            requests_after_edit = len(history)
        verify(context, "replacing and removing files sends no upstream request", requests_after_edit == 2, str(requests_after_edit))

        context["validation"]["rounds"]["2"] = {}
        submit_round(
            context,
            page,
            output_dir,
            2,
            [(REPLACED_NAME, REPLACED_CONTENT, False)],
            {"complete": 1, "failed": 1},
            "对照已完成，部分模型调用失败。",
            (ORIGINAL_NAME, EMPTY_NAME, original_content, FIRST_ANSWER_A, FIRST_ANSWER_B),
        )
        histories = wait_for_history(history, history_lock, 4)
        validate_round_requests(context, histories, 2, [(REPLACED_NAME, REPLACED_CONTENT, False)])
        validate_browser_requests(context)
        context["upstream_requests"] = histories
        context["validation"]["upstream_request_count"] = len(histories)
        verify(context, "all four upstream requests are captured", len(histories) == 4, str(len(histories)))
        context["validation"]["status"] = "passed"
    finally:
        page = context.get("page")
        if page is not None:
            try:
                if not page.is_closed():
                    page.close()
            except Exception as error:
                context["validation"].setdefault("cleanup_errors", []).append(f"Could not close browser page: {error}")
        if gateway is not None:
            if gateway.poll() is None:
                gateway.terminate()
                try:
                    gateway.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    gateway.kill()
                    gateway.wait(timeout=5)
            context["validation"]["gateway_exit_code"] = gateway.returncode
        log_file.close()
        for server in provider_servers:
            server.shutdown()
            server.server_close()
        for thread in provider_threads:
            thread.join(timeout=5)
        config_path.unlink(missing_ok=True)
        shutil.rmtree(config_dir, ignore_errors=True)
        shutil.rmtree(fixture_dir, ignore_errors=True)
        if gateway_log.exists():
            log_text = gateway_log.read_text(encoding="utf-8", errors="replace")
            for provider in PROVIDERS:
                log_text = log_text.replace(provider["key"], "[redacted]")
            gateway_log.write_text(log_text, encoding="utf-8")
        context["upstream_requests"] = history


def main() -> int:
    parser = argparse.ArgumentParser(description="使用本地兼容服务验证文档材料对照流程。", add_help=False)
    parser.add_argument("-h", "--help", action="help", help="显示此帮助信息并退出")
    parser.add_argument("--launch", action="store_true", help="构建并启动带模拟服务的本地网关")
    args = parser.parse_args()
    if not args.launch:
        parser.error("必须指定 --launch")

    output_dir = artifact_directory()
    started_at = utc_now()
    context: dict[str, Any] = {
        "validation": {
            "status": "running",
            "started_at": started_at,
            "artifact_directory": str(output_dir),
            "checks": [],
            "rounds": {},
        },
        "browser_events": {"compare_responses": [], "http_errors": [], "console": [], "page_errors": []},
        "upstream_requests": [],
        "page": None,
    }
    browser = None
    playwright = None
    failure = None
    exit_code = 0
    try:
        from playwright.sync_api import sync_playwright

        repo_root = Path(__file__).resolve().parent.parent
        playwright = sync_playwright().start()
        browser = playwright.chromium.launch(headless=True)
        run_smoke(context, output_dir, browser, repo_root)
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
                    screenshot = output_dir / "final-browser.png"
                    page.screenshot(path=str(screenshot), full_page=True)
                    context["validation"]["final_screenshot_path"] = str(screenshot)
            except Exception as error:
                context["validation"].setdefault("cleanup_errors", []).append(f"Could not capture browser screenshot: {error}")
        if browser is not None:
            try:
                browser.close()
            except Exception as error:
                context["validation"].setdefault("cleanup_errors", []).append(f"Could not close browser: {error}")
        if playwright is not None:
            try:
                playwright.stop()
            except Exception as error:
                context["validation"].setdefault("cleanup_errors", []).append(f"Could not stop Playwright: {error}")
        context["validation"]["finished_at"] = utc_now()
        context["validation"]["duration_seconds"] = round(
            (datetime.fromisoformat(context["validation"]["finished_at"]) - datetime.fromisoformat(started_at)).total_seconds(), 3
        )
        if context["validation"].get("cleanup_errors"):
            context["validation"]["status"] = "failed"
            exit_code = 1
        context["validation"]["exit_code"] = exit_code
        write_json(output_dir / "browser-events.json", context["browser_events"])
        write_json(output_dir / "upstream-requests.json", context["upstream_requests"])
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            failure_path.write_text(failure or context["validation"].get("failure", "Smoke failed."), encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    status = "通过" if exit_code == 0 else "失败"
    print(f"路由器文档对照冒烟测试{status}。产物目录：{output_dir}")
    if exit_code:
        print(failure or "路由器文档对照冒烟测试失败。", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
