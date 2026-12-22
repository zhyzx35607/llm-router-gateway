#!/usr/bin/env python3
"""通过真实本地网关验证双模型对照追问历史隔离。"""

from __future__ import annotations

import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.error import URLError
from urllib.parse import urlparse
from urllib.request import urlopen


PROVIDER_A = "followup-smoke-a"
PROVIDER_B = "followup-smoke-b"
ALIAS_A = "followup-a"
ALIAS_B = "followup-b"
UPSTREAM_A = "followup-upstream-a"
UPSTREAM_B = "followup-upstream-b"
MODEL_ID_A = f"{PROVIDER_A}/{ALIAS_A}"
MODEL_ID_B = f"{PROVIDER_B}/{ALIAS_B}"
PROMPT = "请指出初始问题中的颜色并给出一个简短标记。"
FOLLOWUP_PROMPT = "基于刚才的回答，复述你自己的标记并说明原因。"
ANSWER_A = "模型 A 首轮答案：蓝色标记。"
ANSWER_B = "模型 B 首轮答案：红色标记。"
FOLLOWUP_ANSWER_A = "模型 A 追问答案：蓝色标记仍然属于我。"
FOLLOWUP_ANSWER_B = "模型 B 追问答案：红色标记仍然属于我。"
FAILURE_PROMPT = "请验证首轮失败后仍可追问。"
FAILURE_FOLLOWUP_PROMPT = "请继续回答，并说明你是否有首轮答案。"
UPSTREAM_FAILURE = "本地样例首轮请求失败。"
FAILURE_FOLLOWUP_ANSWER_A = "模型 A 在追问轮恢复并给出回答。"
RUN_PATH = "/dashboard/api/model-compare/run"
REQUEST_TIMEOUT = 10000


def repository_root() -> Path:
    return Path(__file__).resolve().parents[1]


def temp_root() -> Path:
    configured = os.environ.get("TMPDIR")
    base = Path(configured).expanduser() if configured else Path(tempfile.gettempdir())
    base.mkdir(parents=True, exist_ok=True)
    return base.resolve()


def artifact_directory(base: Path) -> Path:
    configured = os.environ.get("ROUTER_COMPARISON_FOLLOWUP_ARTIFACT_DIR")
    if not configured:
        return Path(tempfile.mkdtemp(prefix="router-comparison-followup-", dir=base)).resolve()

    requested = Path(configured).expanduser()
    if not requested.is_absolute():
        requested = repository_root() / requested
    requested.mkdir(parents=True, exist_ok=True)
    if any(requested.iterdir()):
        stamp = time.strftime("%Y%m%d-%H%M%S", time.gmtime())
        requested = requested / f"run-{stamp}-{os.getpid()}"
        requested.mkdir(parents=True, exist_ok=False)
    return requested.resolve()


def write_json(path: Path, value: object) -> None:
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def read_json_url(url: str, timeout: float = 2) -> Any:
    with urlopen(url, timeout=timeout) as response:
        return json.loads(response.read().decode("utf-8"))


def verify(context: dict[str, Any], name: str, condition: bool, detail: str) -> None:
    result = {"name": name, "passed": bool(condition), "detail": detail}
    context["checks"].append(result)
    if not condition:
        raise AssertionError(f"{name}: {detail}")


def wait_for_gateway(process: subprocess.Popen[Any], gateway_url: str, timeout: float = 30) -> None:
    deadline = time.monotonic() + timeout
    last_error: BaseException | None = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"本地网关提前退出，退出码 {process.returncode}")
        try:
            payload = read_json_url(f"{gateway_url}/dashboard/api/model-compare/models")
            if isinstance(payload, dict) and isinstance(payload.get("models"), list):
                return
            raise ValueError("模型列表响应没有 models 数组")
        except (OSError, URLError, ValueError) as error:
            last_error = error
        time.sleep(0.1)
    raise TimeoutError(f"本地网关未能就绪：{last_error}")


def make_provider(
    provider: str,
    upstream_model: str,
    expected_key: str,
    first_answer: str,
    followup_answer: str,
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
    failure_prompt: str = "",
    failure_followup_answer: str | None = None,
) -> ThreadingHTTPServer:
    class ProviderHandler(BaseHTTPRequestHandler):
        def _respond(self, status: int, payload: object) -> None:
            body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
            try:
                self.send_response(status)
                self.send_header("Content-Type", "application/json; charset=utf-8")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
            except (BrokenPipeError, ConnectionResetError, OSError):
                return

        def do_GET(self) -> None:
            if self.path == "/health":
                self.send_response(200)
                self.send_header("Content-Type", "text/plain; charset=utf-8")
                self.send_header("Content-Length", "2")
                self.end_headers()
                self.wfile.write(b"ok")
                return
            self._respond(404, {"error": "not found"})

        def do_POST(self) -> None:
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                request_body: Any = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = None

            authorization = self.headers.get("Authorization", "")
            messages = request_body.get("messages", []) if isinstance(request_body, dict) else []
            is_followup = sum(
                isinstance(message, dict) and message.get("role") == "user"
                for message in messages
            ) > 1
            should_fail = (
                bool(failure_prompt)
                and len(messages) == 1
                and isinstance(messages[0], dict)
                and messages[0].get("content") == failure_prompt
            )
            is_failure_followup = (
                bool(failure_prompt)
                and is_followup
                and isinstance(messages[0], dict)
                and messages[0].get("content") == failure_prompt
            )
            answer = (
                failure_followup_answer or followup_answer
                if is_failure_followup
                else followup_answer if is_followup else first_answer
            )
            with history_lock:
                history.append({
                    "provider": provider,
                    "method": self.command,
                    "path": self.path,
                    "authentication_matches": authorization == f"Bearer {expected_key}",
                    "request": request_body,
                    "response_content": answer if self.path == "/v1/chat/completions" and not should_fail else None,
                    "response_status": 503 if should_fail else 200,
                })

            if self.path != "/v1/chat/completions":
                self._respond(404, {"error": "not found"})
                return
            if should_fail:
                self._respond(503, {"error": UPSTREAM_FAILURE})
                return

            self._respond(200, {
                "id": f"chatcmpl-local-{provider}",
                "object": "chat.completion",
                "model": f"{upstream_model}-actual",
                "choices": [{
                    "index": 0,
                    "message": {"role": "assistant", "content": answer},
                    "finish_reason": "stop",
                }],
                "usage": {"prompt_tokens": 12, "completion_tokens": 8, "total_tokens": 20},
            })

        def log_message(self, format_string: str, *args: object) -> None:
            return

    server = ThreadingHTTPServer(("127.0.0.1", 0), ProviderHandler)
    server.daemon_threads = True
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


def wait_for_upstream_requests(
    history: list[dict[str, Any]],
    history_lock: threading.Lock,
    expected: int,
    timeout: float = 10,
) -> list[dict[str, Any]]:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        with history_lock:
            snapshot = list(history)
        if len(snapshot) == expected:
            return snapshot
        if len(snapshot) > expected:
            raise AssertionError(f"预期 {expected} 次上游请求，实际观察到 {len(snapshot)} 次")
        time.sleep(0.025)
    with history_lock:
        snapshot = list(history)
    raise TimeoutError(f"预期 {expected} 次上游请求，实际观察到 {len(snapshot)} 次")


def wait_for_completed_cards(page: Any, count: int, timeout: int = 15000) -> None:
    page.wait_for_function(
        "expected => document.querySelectorAll('#compare-turns .compare-result-card').length === expected "
        "&& document.querySelectorAll('#compare-turns .compare-result-status.complete').length === expected",
        arg=count,
        timeout=timeout,
    )


def validate_ui_rounds(context: dict[str, Any], page: Any) -> None:
    rounds = page.locator("#compare-turns .compare-turn")
    verify(context, "页面展示两轮独立对照", rounds.count() == 2, f"观察到 {rounds.count()} 个轮次")
    expected_prompts = (PROMPT, FOLLOWUP_PROMPT)
    expected_answers = (
        {ANSWER_A, ANSWER_B},
        {FOLLOWUP_ANSWER_A, FOLLOWUP_ANSWER_B},
    )
    for index, expected_prompt in enumerate(expected_prompts):
        section = rounds.nth(index)
        text = section.inner_text()
        cards = section.locator(".compare-result-card")
        statuses = section.locator(".compare-result-status.complete")
        verify(context, f"第 {index + 1} 轮保留对应问题", expected_prompt in text, text)
        verify(context, f"第 {index + 1} 轮的两个结果均完成", cards.count() == 2 and statuses.count() == 2, text)
        responses = set(cards.locator(".compare-result-response").all_text_contents())
        verify(
            context,
            f"第 {index + 1} 轮展示各自的固定回答",
            expected_answers[index].issubset(responses),
            json.dumps(sorted(responses), ensure_ascii=False),
        )


def validate_upstream_history(context: dict[str, Any], entries: list[dict[str, Any]]) -> None:
    verify(context, "真实本地上游恰收到四次请求", len(entries) == 4, f"观察到 {len(entries)} 次")
    expected = {
        PROVIDER_A: (MODEL_ID_A, UPSTREAM_A, ANSWER_A, FOLLOWUP_ANSWER_A, ANSWER_B),
        PROVIDER_B: (MODEL_ID_B, UPSTREAM_B, ANSWER_B, FOLLOWUP_ANSWER_B, ANSWER_A),
    }
    for provider, (model_id, upstream_model, first_answer, followup_answer, other_answer) in expected.items():
        calls = [entry for entry in entries if entry["provider"] == provider]
        verify(context, f"{provider} 恰有首轮和追问各一次", len(calls) == 2, json.dumps(calls, ensure_ascii=False))
        verify(context, f"{provider} 的上游认证匹配", all(call["authentication_matches"] for call in calls), "仅保存认证匹配布尔值")
        calls_by_message_count = {
            len(call.get("request", {}).get("messages", [])): call
            for call in calls
        }
        first_call = calls_by_message_count.get(1, {})
        followup_call = calls_by_message_count.get(3, {})
        first_request = first_call.get("request", {})
        followup_request = followup_call.get("request", {})
        verify(
            context,
            f"{provider} 首轮收到原始问题",
            first_request.get("model") == upstream_model
            and first_request.get("messages") == [{"role": "user", "content": PROMPT}]
            and first_call.get("response_content") == first_answer,
            json.dumps(first_call, ensure_ascii=False),
        )
        followup_messages = followup_request.get("messages", [])
        verify(
            context,
            f"{provider} 追问只携带自己的三条对话历史",
            followup_request.get("model") == upstream_model
            and followup_messages == [
                {"role": "user", "content": PROMPT},
                {"role": "assistant", "content": first_answer},
                {"role": "user", "content": FOLLOWUP_PROMPT},
            ]
            and other_answer not in json.dumps(followup_messages, ensure_ascii=False),
            json.dumps(followup_request, ensure_ascii=False),
        )
        verify(
            context,
            f"{provider} 返回预期追问回答",
            followup_request.get("model") == upstream_model
            and followup_call.get("response_content") == followup_answer,
            json.dumps(followup_call, ensure_ascii=False),
        )


def validate_failed_first_turn_ui(context: dict[str, Any], page: Any) -> None:
    rounds = page.locator("#compare-turns .compare-turn")
    verify(context, "失败场景仍展示两轮对照", rounds.count() == 2, f"观察到 {rounds.count()} 个轮次")
    first_cards = rounds.nth(0).locator(".compare-result-card")
    failed_cards = first_cards.filter(has=page.locator(".compare-result-status.failed"))
    verify(context, "失败首轮明确显示一侧失败状态", first_cards.count() == 2 and failed_cards.count() == 1, rounds.nth(0).inner_text())
    failed_card = first_cards.filter(has=page.locator(".compare-result-status.failed"))
    verify(
        context,
        "失败首轮展示错误和无回答提示而非错误回答",
        "上游返回 HTTP 503" in failed_card.locator(".compare-result-error").inner_text()
        and "该模型未返回回答。" in failed_card.locator(".compare-result-response").inner_text()
        and UPSTREAM_FAILURE not in failed_card.inner_text(),
        failed_card.inner_text(),
    )
    second_cards = rounds.nth(1).locator(".compare-result-card")
    verify(
        context,
        "失败后的追问轮两侧均完成",
        second_cards.count() == 2 and second_cards.locator(".compare-result-status.complete").count() == 2,
        rounds.nth(1).inner_text(),
    )


def validate_failed_first_turn_history(context: dict[str, Any], entries: list[dict[str, Any]]) -> None:
    verify(context, "失败场景的本地上游恰收到四次请求", len(entries) == 4, f"观察到 {len(entries)} 次")
    expected = {
        PROVIDER_A: (UPSTREAM_A, FAILURE_FOLLOWUP_ANSWER_A, None),
        PROVIDER_B: (UPSTREAM_B, FOLLOWUP_ANSWER_B, ANSWER_B),
    }
    for provider, (upstream_model, followup_answer, first_answer) in expected.items():
        calls = [entry for entry in entries if entry["provider"] == provider]
        verify(context, f"{provider} 在失败场景各收到两次请求", len(calls) == 2, json.dumps(calls, ensure_ascii=False))
        verify(context, f"{provider} 的失败场景认证匹配", all(call["authentication_matches"] for call in calls), "仅保存认证匹配布尔值")
        initial_call = next((call for call in calls if len(call.get("request", {}).get("messages", [])) == 1), {})
        followup_call = next((call for call in calls if len(call.get("request", {}).get("messages", [])) > 1), {})
        initial_messages = initial_call.get("request", {}).get("messages", [])
        followup_messages = followup_call.get("request", {}).get("messages", [])
        expected_followup_messages = [{"role": "user", "content": FAILURE_PROMPT}]
        if first_answer:
            expected_followup_messages.append({"role": "assistant", "content": first_answer})
        expected_followup_messages.append({"role": "user", "content": FAILURE_FOLLOWUP_PROMPT})
        verify(
            context,
            f"{provider} 首轮收到失败场景原始问题",
            initial_call.get("request", {}).get("model") == upstream_model
            and initial_messages == [{"role": "user", "content": FAILURE_PROMPT}],
            json.dumps(initial_call, ensure_ascii=False),
        )
        if provider == PROVIDER_A:
            verify(
                context,
                "模型 A 首轮失败且没有返回助手回答",
                initial_call.get("response_status") == 503
                and initial_call.get("response_content") is None,
                json.dumps(initial_call, ensure_ascii=False),
            )
        else:
            verify(
                context,
                "模型 B 首轮成功并返回自己的回答",
                initial_call.get("response_status") == 200
                and initial_call.get("response_content") == first_answer,
                json.dumps(initial_call, ensure_ascii=False),
            )
        verify(
            context,
            f"{provider} 追问仅携带有效的本模型历史",
            followup_call.get("request", {}).get("model") == upstream_model
            and followup_messages == expected_followup_messages
            and UPSTREAM_FAILURE not in json.dumps(followup_messages, ensure_ascii=False),
            json.dumps(followup_call.get("request", {}), ensure_ascii=False),
        )
        verify(
            context,
            f"{provider} 失败场景追问成功",
            followup_call.get("response_status") == 200
            and followup_call.get("response_content") == followup_answer,
            json.dumps(followup_call, ensure_ascii=False),
        )


def attach_browser_events(page: Any, context: dict[str, Any], scenario: str) -> None:
    def record_request(request: Any) -> None:
        parsed = urlparse(request.url)
        if parsed.path == RUN_PATH and request.method == "POST":
            try:
                body = json.loads(request.post_data or "{}")
            except json.JSONDecodeError:
                body = None
            context["browser_events"]["compare_requests"].append(body)

    def record_response(response: Any) -> None:
        if response.status >= 500:
            context["browser_events"]["http_5xx"].append({
                "path": urlparse(response.url).path,
                "status": response.status,
                "scenario": scenario,
            })

    page.on("request", record_request)
    page.on("response", record_response)
    page.on(
        "console",
        lambda message: context["browser_events"]["console_errors"].append({
            "scenario": scenario,
            "message": message.text,
        }) if message.type == "error" else None,
    )
    page.on("pageerror", lambda error: context["browser_events"]["page_errors"].append(str(error)))


def verify_artifact_redaction(context: dict[str, Any], output_dir: Path, fixture_secrets: list[str]) -> bool:
    leaked_files: list[str] = []
    for path in output_dir.rglob("*"):
        if path.is_file() and any(secret.encode("utf-8") in path.read_bytes() for secret in fixture_secrets):
            leaked_files.append(path.name)
    passed = not leaked_files
    context["checks"].append({
        "name": "验收产物不包含 fixture 认证密钥",
        "passed": passed,
        "detail": "未发现认证密钥" if passed else f"检测到需清理的产物：{', '.join(leaked_files)}",
    })
    return passed


def main() -> int:
    base = temp_root()
    output_dir = artifact_directory(base)
    secrets_for_config = [secrets.token_urlsafe(24), secrets.token_urlsafe(24)]
    context: dict[str, Any] = {
        "status": "running",
        "checks": [],
        "artifact_directory": str(output_dir),
        "browser_events": {"console_errors": [], "page_errors": [], "http_5xx": [], "compare_requests": []},
        "upstream_requests": [],
        "failure": "",
    }
    gateway: subprocess.Popen[Any] | None = None
    playwright = None
    browser = None
    browser_context = None
    page = None
    providers: list[ThreadingHTTPServer] = []
    provider_threads: list[threading.Thread] = []
    exit_code = 1
    try:
        from playwright.sync_api import sync_playwright

        repository = repository_root()
        with tempfile.TemporaryDirectory(prefix="router-comparison-followup-runtime-", dir=base) as runtime_name:
            runtime_dir = Path(runtime_name)
            gateway_binary = runtime_dir / "llm-router"
            config_path = runtime_dir / "gateway.yaml"
            gateway_port = free_port()
            history: list[dict[str, Any]] = []
            history_lock = threading.Lock()
            provider_a = make_provider(
                PROVIDER_A,
                UPSTREAM_A,
                secrets_for_config[0],
                ANSWER_A,
                FOLLOWUP_ANSWER_A,
                history,
                history_lock,
                failure_prompt=FAILURE_PROMPT,
                failure_followup_answer=FAILURE_FOLLOWUP_ANSWER_A,
            )
            provider_b = make_provider(PROVIDER_B, UPSTREAM_B, secrets_for_config[1], ANSWER_B, FOLLOWUP_ANSWER_B, history, history_lock)
            providers = [provider_a, provider_b]
            for server in providers:
                thread = threading.Thread(target=server.serve_forever, daemon=True)
                thread.start()
                provider_threads.append(thread)

            port_a = provider_a.server_address[1]
            port_b = provider_b.server_address[1]
            config_path.write_text(
                f'''server:
  address: "127.0.0.1:{gateway_port}"
  model_compare_timeout_ms: {REQUEST_TIMEOUT}

providers:
  - name: {PROVIDER_A}
    base_url: http://127.0.0.1:{port_a}/v1
    api_key: {secrets_for_config[0]}
    models:
      - alias: {ALIAS_A}
        model: {UPSTREAM_A}
  - name: {PROVIDER_B}
    base_url: http://127.0.0.1:{port_b}/v1
    api_key: {secrets_for_config[1]}
    models:
      - alias: {ALIAS_B}
        model: {UPSTREAM_B}
''',
                encoding="utf-8",
            )

            command_env = os.environ.copy()
            command_env.update({"TMPDIR": str(base), "TMP": str(base), "TEMP": str(base)})
            build = subprocess.run(
                ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
                cwd=repository,
                env=command_env,
                capture_output=True,
                text=True,
                timeout=180,
            )
            verify(context, "真实本地 Go 网关构建成功", build.returncode == 0 and gateway_binary.is_file(), f"go build exit={build.returncode}")
            if build.returncode != 0:
                raise RuntimeError("网关构建失败；构建输出未写入证据。")

            with open(os.devnull, "w", encoding="utf-8") as discard:
                gateway = subprocess.Popen(
                    [str(gateway_binary), "--config", str(config_path)],
                    cwd=repository,
                    env=command_env,
                    stdout=discard,
                    stderr=subprocess.STDOUT,
                )
                gateway_url = f"http://127.0.0.1:{gateway_port}"
                context["gateway_url"] = gateway_url
                wait_for_gateway(gateway, gateway_url)

                playwright = sync_playwright().start()
                browser = playwright.chromium.launch(headless=True, env=command_env)
                browser_context = browser.new_context(viewport={"width": 1440, "height": 1100}, reduced_motion="reduce")
                page = browser_context.new_page()
                attach_browser_events(page, context, "success")

                page.goto(gateway_url, wait_until="domcontentloaded", timeout=15000)
                model_inputs = page.locator("#compare-models input[type='checkbox']")
                model_inputs.first.wait_for(state="attached", timeout=10000)
                observed_ids = set(model_inputs.evaluate_all("items => items.map(item => item.value)"))
                verify(context, "页面只列出两个本地 fixture 模型", observed_ids == {MODEL_ID_A, MODEL_ID_B}, json.dumps(sorted(observed_ids), ensure_ascii=False))
                for index in range(model_inputs.count()):
                    checkbox = model_inputs.nth(index)
                    if checkbox.get_attribute("value") in {MODEL_ID_A, MODEL_ID_B}:
                        checkbox.check()

                page.locator("#compare-prompt").fill(PROMPT)
                page.locator("#compare-run").click()
                page.locator("#compare-confirmation").wait_for(state="visible", timeout=5000)
                page.locator("#compare-confirmation-submit").click()
                page.wait_for_function(
                    "document.querySelectorAll('#compare-results .compare-result-card').length === 2 "
                    "&& document.querySelectorAll('#compare-results .compare-result-status.complete').length === 2",
                    timeout=15000,
                )
                wait_for_upstream_requests(history, history_lock, 2)

                followup = page.locator("#compare-followup-prompt")
                followup.wait_for(state="visible", timeout=5000)
                followup.fill(FOLLOWUP_PROMPT)
                page.wait_for_timeout(300)
                with history_lock:
                    upstream_count_before_send = len(history)
                verify(
                    context,
                    "仅填写追问但未主动发送时没有新请求",
                    len(context["browser_events"]["compare_requests"]) == 2 and upstream_count_before_send == 2,
                    f"网关请求 {len(context['browser_events']['compare_requests'])} 次，上游请求 {upstream_count_before_send} 次",
                )
                page.locator("#compare-followup-run").click()
                wait_for_completed_cards(page, 4)
                upstream = wait_for_upstream_requests(history, history_lock, 4)
                validate_upstream_history(context, upstream)
                validate_ui_rounds(context, page)

                verify(context, "浏览器经网关恰发送四次比较请求", len(context["browser_events"]["compare_requests"]) == 4, json.dumps(context["browser_events"]["compare_requests"], ensure_ascii=False))
                verify(context, "浏览器未观察到 HTTP 5xx", not context["browser_events"]["http_5xx"], json.dumps(context["browser_events"]["http_5xx"], ensure_ascii=False))
                verify(context, "浏览器没有 JavaScript 错误", not context["browser_events"]["console_errors"] and not context["browser_events"]["page_errors"], json.dumps(context["browser_events"], ensure_ascii=False))

                download_button = page.locator("#compare-export-markdown")
                verify(context, "两轮结果的 Markdown 导出已启用", not download_button.is_disabled(), "追问完成后可导出")
                with page.expect_download(timeout=10000) as download_info:
                    download_button.click()
                markdown_path = output_dir / "模型对照追问.md"
                download_info.value.save_as(str(markdown_path))
                markdown = markdown_path.read_text(encoding="utf-8")
                required_markdown = (PROMPT, FOLLOWUP_PROMPT, ANSWER_A, ANSWER_B, FOLLOWUP_ANSWER_A, FOLLOWUP_ANSWER_B, "第 1 轮", "第 2 轮", "已完成")
                verify(
                    context,
                    "Markdown 导出包含两轮问题、回答和完成状态",
                    all(value in markdown for value in required_markdown) and markdown.count("已完成") >= 4,
                    markdown,
                )

                screenshot_path = output_dir / "router-comparison-followup.png"
                page.locator("#compare-turns").screenshot(
                    path=str(screenshot_path),
                    animations="disabled",
                    timeout=15000,
                )
                context["screenshot"] = str(screenshot_path)
                context["markdown_export"] = str(markdown_path)
                context["upstream_requests"] = upstream

                failure_page = browser_context.new_page()
                page = failure_page
                attach_browser_events(page, context, "failed-first-turn")
                page.goto(gateway_url, wait_until="domcontentloaded", timeout=15000)
                failure_model_inputs = page.locator("#compare-models input[type='checkbox']")
                failure_model_inputs.first.wait_for(state="attached", timeout=10000)
                for index in range(failure_model_inputs.count()):
                    checkbox = failure_model_inputs.nth(index)
                    if checkbox.get_attribute("value") in {MODEL_ID_A, MODEL_ID_B}:
                        checkbox.check()

                page.locator("#compare-prompt").fill(FAILURE_PROMPT)
                page.locator("#compare-run").click()
                page.locator("#compare-confirmation").wait_for(state="visible", timeout=5000)
                page.locator("#compare-confirmation-submit").click()
                page.wait_for_function(
                    "document.querySelectorAll('#compare-results .compare-result-card').length === 2 "
                    "&& document.querySelectorAll('#compare-results .compare-result-status.complete, "
                    "#compare-results .compare-result-status.failed').length === 2",
                    timeout=15000,
                )
                wait_for_upstream_requests(history, history_lock, 6)

                failure_followup = page.locator("#compare-followup-prompt")
                failure_followup.wait_for(state="visible", timeout=5000)
                failure_followup.fill(FAILURE_FOLLOWUP_PROMPT)
                page.locator("#compare-followup-run").click()
                page.wait_for_function(
                    "document.querySelectorAll('#compare-turns .compare-turn').length === 2 "
                    "&& document.querySelectorAll('#compare-turns .compare-turn:nth-child(2) "
                    ".compare-result-status.complete').length === 2",
                    timeout=15000,
                )
                failed_history = wait_for_upstream_requests(history, history_lock, 8)
                failure_entries = failed_history[4:]
                validate_failed_first_turn_ui(context, page)
                validate_failed_first_turn_history(context, failure_entries)
                failure_screenshot_path = output_dir / "router-comparison-followup-failure.png"
                page.locator("#compare-turns").screenshot(
                    path=str(failure_screenshot_path),
                    animations="disabled",
                    timeout=15000,
                )
                context["failure_screenshot"] = str(failure_screenshot_path)
                context["failed_first_turn_upstream_requests"] = failure_entries
                verify(
                    context,
                    "两种场景合计恰发送八次比较请求",
                    len(context["browser_events"]["compare_requests"]) == 8,
                    f"观察到 {len(context['browser_events']['compare_requests'])} 次",
                )
                verify(
                    context,
                    "成功场景没有 HTTP 5xx 或浏览器错误",
                    not [event for event in context["browser_events"]["http_5xx"] if event["scenario"] == "success"]
                    and not [event for event in context["browser_events"]["console_errors"] if event["scenario"] == "success"]
                    and not context["browser_events"]["page_errors"],
                    json.dumps({
                        "console_errors": [
                            event for event in context["browser_events"]["console_errors"]
                            if event["scenario"] == "success"
                        ],
                        "page_errors": context["browser_events"]["page_errors"],
                        "http_5xx": [
                            event for event in context["browser_events"]["http_5xx"]
                            if event["scenario"] == "success"
                        ],
                    }, ensure_ascii=False),
                )
                verify(
                    context,
                    "失败首轮仅产生预期的比较接口 HTTP 502",
                    [
                        {key: event[key] for key in ("path", "status", "scenario")}
                        for event in context["browser_events"]["http_5xx"]
                        if event["scenario"] == "failed-first-turn"
                    ] == [{"path": RUN_PATH, "status": 502, "scenario": "failed-first-turn"}],
                    json.dumps([
                        event for event in context["browser_events"]["http_5xx"]
                        if event["scenario"] == "failed-first-turn"
                    ], ensure_ascii=False),
                )
                verify(
                    context,
                    "失败场景只有预期的 HTTP 502 控制台网络提示且没有页面异常",
                    context["browser_events"]["console_errors"] == [{
                        "scenario": "failed-first-turn",
                        "message": "Failed to load resource: the server responded with a status of 502 (Bad Gateway)",
                    }]
                    and not context["browser_events"]["page_errors"],
                    json.dumps({
                        "console_errors": [
                            event for event in context["browser_events"]["console_errors"]
                            if event["scenario"] == "failed-first-turn"
                        ],
                        "page_errors": context["browser_events"]["page_errors"],
                    }, ensure_ascii=False),
                )
                context["status"] = "passed"
                exit_code = 0

    except BaseException:
        context["status"] = "failed"
        context["failure"] = traceback.format_exc()
        exit_code = 1
    finally:
        if page is not None:
            try:
                if not page.is_closed():
                    page.close()
            except Exception:
                pass
        if browser_context is not None:
            try:
                browser_context.close()
            except Exception:
                pass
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
        gateway_exit = stop_process(gateway)
        for server in providers:
            try:
                server.shutdown()
                server.server_close()
            except Exception:
                pass
        for thread in provider_threads:
            thread.join(timeout=5)

        context["gateway_exit_code"] = gateway_exit
        context["artifact_directory"] = str(output_dir)
        context["fixture_secrets_redacted"] = True
        if not verify_artifact_redaction(context, output_dir, secrets_for_config):
            context["status"] = "failed"
            context["failure"] = f"{context.get('failure', '')}fixture 认证密钥出现在验收产物中。"
            exit_code = 1
        write_json(output_dir / "validation.json", context)
        print(f"Router comparison follow-up smoke {context['status']}. Artifacts: {output_dir}")
        if context.get("screenshot"):
            print(f"Screenshot: {context['screenshot']}")
        if context.get("failure_screenshot"):
            print(f"Failure scenario screenshot: {context['failure_screenshot']}")
        if context.get("markdown_export"):
            print(f"Markdown export: {context['markdown_export']}")
        if exit_code:
            print(context.get("failure", "Smoke validation failed."), file=sys.stderr)

    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
