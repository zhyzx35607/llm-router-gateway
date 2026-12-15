#!/usr/bin/env python3
"""通过真实本地网关与 HTTP 服务商验证双模型调试台。"""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import secrets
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


PROMPT = "请原样回答：本地双模型冒烟测试成功。"
ANSWER_A = "本地模型 A 的固定回答。"
ANSWER_B = "本地模型 B 的固定回答。"
PROVIDER_A = "playground-smoke-a"
PROVIDER_B = "playground-smoke-b"
ALIAS_A = "smoke-a"
ALIAS_B = "smoke-b"
UPSTREAM_A = "smoke-a-upstream"
UPSTREAM_B = "smoke-b-upstream"
MODEL_ID_A = f"{PROVIDER_A}/{ALIAS_A}"
MODEL_ID_B = f"{PROVIDER_B}/{ALIAS_B}"
RUN_PATH = "/dashboard/api/model-compare/run"
# Leave enough time to observe the independent pending card after model A finishes,
# while keeping the deliberate timeout fixture comfortably beyond this deadline.
TIMEOUT_MS = 3000


def repository_root() -> Path:
    return Path(__file__).resolve().parents[1]


def temp_root() -> Path:
    configured = os.environ.get("TMPDIR")
    base = Path(configured).expanduser() if configured else repository_root() / ".tmp-two-model-playground"
    base.mkdir(parents=True, exist_ok=True)
    return base.resolve()


def artifact_directory(base: Path) -> Path:
    configured = os.environ.get("TWO_MODEL_PLAYGROUND_ARTIFACT_DIR")
    if not configured:
        return Path(tempfile.mkdtemp(prefix="two-model-playground-smoke-", dir=base)).resolve()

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


def verify(context: dict, name: str, condition: bool, detail: str) -> None:
    result = {"name": name, "passed": bool(condition), "detail": sanitize_text(detail, context)}
    context["validation"]["checks"].append(result)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def sanitize_text(value: str, context: dict | None = None) -> str:
    result = str(value)
    if context:
        for secret in context.get("secrets", []):
            if secret:
                result = result.replace(secret, "[REDACTED]")
    result = result.replace("Bearer ", "Bearer [REDACTED]")
    return result


def safe_request_summary(request: object) -> dict:
    if not isinstance(request, dict):
        return {"valid_json_object": False}
    allowed = ("model", "messages", "stream", "stream_options", "temperature", "max_tokens", "max_completion_tokens")
    return {key: request[key] for key in allowed if key in request}


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def read_json_url(url: str, timeout: float = 2) -> dict:
    with urlopen(url, timeout=timeout) as response:
        return json.loads(response.read().decode("utf-8"))


def wait_for_gateway(process: subprocess.Popen, url: str, timeout: float = 30) -> None:
    deadline = time.monotonic() + timeout
    last_error: Exception | None = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"本地网关提前退出，退出码 {process.returncode}")
        try:
            payload = read_json_url(f"{url}/dashboard/api/model-compare/models")
            if isinstance(payload.get("models"), list):
                return
        except (OSError, URLError, ValueError) as error:
            last_error = error
        time.sleep(0.1)
    raise TimeoutError(f"本地网关未能就绪：{last_error}")


def make_provider(
    provider_name: str,
    upstream_model: str,
    expected_key: str,
    answer: str,
    history: list[dict],
    history_lock: threading.Lock,
    mode: dict,
    mode_lock: threading.Lock,
):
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
                # The timeout case deliberately writes only after the gateway has cancelled the request.
                return

        def do_GET(self) -> None:
            if self.path == "/health":
                body = b"ok"
                self.send_response(200)
                self.send_header("Content-Type", "text/plain; charset=utf-8")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            self._respond(404, {"error": "not found"})

        def do_POST(self) -> None:
            raw_body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            try:
                request_body = json.loads(raw_body.decode("utf-8"))
            except (UnicodeDecodeError, json.JSONDecodeError):
                request_body = None

            authorization = self.headers.get("Authorization", "")
            entry = {
                "provider": provider_name,
                "method": self.command,
                "path": self.path,
                "authorization_present": bool(authorization),
                "authentication_matches": authorization == f"Bearer {expected_key}",
                "request": safe_request_summary(request_body),
            }
            with history_lock:
                history.append(entry)
            with mode_lock:
                current_mode = mode.get("value", "success") if provider_name == PROVIDER_B else "success"

            if self.path != "/v1/chat/completions":
                self._respond(404, {"error": "not found"})
                return

            if provider_name == PROVIDER_B and current_mode == "rate_limit":
                time.sleep(2.2)
                self._respond(429, {"error": {"message": "本地限流夹具返回 HTTP 429", "type": "rate_limit_error"}})
                return

            if provider_name == PROVIDER_B and current_mode == "timeout":
                # This is a real stalled upstream request. The gateway deadline
                # expires before this fixture tries to send an otherwise valid success.
                time.sleep(4.5)

            delay = 2.2 if provider_name == PROVIDER_B else 0.18
            if provider_name == PROVIDER_B and current_mode == "timeout":
                delay = 0
            if delay:
                time.sleep(delay)

            actual_model = f"{upstream_model}-actual"
            self._respond(200, {
                "id": f"chatcmpl-local-{provider_name}",
                "object": "chat.completion",
                "model": actual_model,
                "choices": [{
                    "index": 0,
                    "message": {"role": "assistant", "content": answer},
                    "finish_reason": "stop",
                }],
                "usage": {"prompt_tokens": 8, "completion_tokens": 6, "total_tokens": 14},
            })

        def log_message(self, format_string: str, *args: object) -> None:
            return

    server = ThreadingHTTPServer(("127.0.0.1", 0), ProviderHandler)
    server.daemon_threads = True
    return server


def inventory(root: Path, excluded: set[str]) -> dict[str, tuple[int, str]]:
    result = {}
    for path in root.rglob("*"):
        if not path.is_file() or path.name in excluded:
            continue
        content = path.read_bytes()
        result[str(path.relative_to(root))] = (len(content), hashlib.sha256(content).hexdigest())
    return result


def read_storage(page) -> dict:
    return page.evaluate("""() => ({
      local: Object.fromEntries(Array.from({length: localStorage.length}, (_, i) => {
        const key = localStorage.key(i); return [key, localStorage.getItem(key)];
      })),
      session: Object.fromEntries(Array.from({length: sessionStorage.length}, (_, i) => {
        const key = sessionStorage.key(i); return [key, sessionStorage.getItem(key)];
      })),
    })""")


def card(page, model_id: str):
    return page.locator(f'.compare-result-card[data-model-id="{model_id}"]')


def card_response(page, model_id: str) -> str:
    return card(page, model_id).locator(".compare-result-response").inner_text().strip()


def safe_screenshot(page, path: Path, context: dict) -> None:
    wrapper = page.locator("#provider-comparison-results-wrap")
    wrapper.wait_for(state="visible", timeout=5000)
    text = wrapper.inner_text()
    verify(context, "结果卡片截图不包含认证信息", not any(secret in text for secret in context["secrets"]) and "Bearer " not in text, "截图只包含结果卡片及状态")
    wrapper.screenshot(path=str(path), animations="disabled", timeout=10000)


def card_actual_model(page, model_id: str) -> str:
    value = card(page, model_id).locator(".compare-result-actual-model").inner_text().strip()
    return value.split("：", 1)[-1].strip()


def card_latency_ms(page, model_id: str) -> int:
    value = card(page, model_id).locator(".compare-result-latency").inner_text().strip()
    match = re.search(r"耗时：([0-9]+)\s*毫秒", value)
    if not match:
        raise AssertionError(f"模型 {model_id} 结果卡片未显示有效耗时：{value}")
    return int(match.group(1))


def wait_for_request_count(page, requests: list[dict], start: int, expected: int, timeout: float = 8) -> None:
    deadline = time.monotonic() + timeout
    while len(requests) - start < expected and time.monotonic() < deadline:
        page.wait_for_timeout(25)
    observed = len(requests) - start
    if observed != expected:
        raise AssertionError(f"预期本场景比较 API 请求 {expected} 次，实际观察到 {observed} 次")


def wait_for_provider_count(history: list[dict], lock: threading.Lock, expected: int, timeout: float = 8) -> list[dict]:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        with lock:
            snapshot = list(history)
        if len(snapshot) >= expected:
            return snapshot
        time.sleep(0.025)
    with lock:
        snapshot = list(history)
    raise AssertionError(f"预期上游请求 {expected} 次，实际观察到 {len(snapshot)} 次")


def wait_for_cards(page, model_ids: tuple[str, str], timeout: float = 8) -> None:
    deadline = time.monotonic() + timeout
    for model_id in model_ids:
        card(page, model_id).wait_for(state="attached", timeout=max(1, int((deadline - time.monotonic()) * 1000)))


def wait_for_card_text(page, model_id: str, expected: str, timeout: float = 5) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        item = card(page, model_id)
        if item.count() and expected in item.inner_text():
            return
        page.wait_for_timeout(30)
    raise AssertionError(f"模型 {model_id} 结果卡片未在期限内显示预期内容：{expected}")


def validate_upstream_calls(
    context: dict,
    entries: list[dict],
    browser_calls: list[dict],
    start: int,
    scenario: str,
) -> list[dict]:
    current = entries[start:]
    verify(context, f"{scenario} 场景恰有两次上游请求", len(current) == 2, f"观察到 {len(current)} 次")
    provider_counts = {name: sum(1 for entry in current if entry["provider"] == name) for name in (PROVIDER_A, PROVIDER_B)}
    verify(context, f"{scenario} 无重试或换模型", provider_counts == {PROVIDER_A: 1, PROVIDER_B: 1}, json.dumps(provider_counts, ensure_ascii=False))
    verify(context, f"{scenario} 两个上游认证均匹配", all(entry["authentication_matches"] for entry in current), "只保存认证匹配布尔值")
    by_provider = {entry["provider"]: entry for entry in current}
    request_a = by_provider[PROVIDER_A]["request"]
    request_b = by_provider[PROVIDER_B]["request"]
    verify(context, f"{scenario} 两侧收到相同提示和请求参数", {key: value for key, value in request_a.items() if key != "model"} == {key: value for key, value in request_b.items() if key != "model"}, json.dumps({"a": request_a, "b": request_b}, ensure_ascii=False))
    verify(context, f"{scenario} 两侧提示内容正确", request_a.get("messages") == [{"role": "user", "content": PROMPT}] and request_b.get("messages") == [{"role": "user", "content": PROMPT}], json.dumps({"a": request_a.get("messages"), "b": request_b.get("messages")}, ensure_ascii=False))
    verify(context, f"{scenario} 上游模型映射正确", request_a.get("model") == UPSTREAM_A and request_b.get("model") == UPSTREAM_B, json.dumps({"a": request_a.get("model"), "b": request_b.get("model")}, ensure_ascii=False))
    verify(context, f"{scenario} 浏览器只向网关发两次比较请求", len(browser_calls) == 2, json.dumps(browser_calls, ensure_ascii=False))
    browser_models = sorted(item.get("model_id", "") for item in browser_calls)
    verify(context, f"{scenario} 浏览器请求恰好选择两个模型", browser_models == sorted((MODEL_ID_A, MODEL_ID_B)), json.dumps(browser_models, ensure_ascii=False))
    browser_requests = [item.get("request", {}) for item in browser_calls]
    verify(context, f"{scenario} 网关收到相同的完整请求", len(browser_requests) == 2 and browser_requests[0] == browser_requests[1] and browser_requests[0].get("messages") == [{"role": "user", "content": PROMPT}] and browser_requests[0].get("stream") is False, json.dumps(browser_requests, ensure_ascii=False))
    return current


def run_scenario(
    context: dict,
    page,
    scenario: str,
    mode: dict,
    mode_lock: threading.Lock,
    provider_history: list[dict],
    provider_lock: threading.Lock,
    api_calls: list[dict],
    scenario_index: int,
) -> None:
    with mode_lock:
        mode["value"] = scenario
    with provider_lock:
        provider_start = len(provider_history)
    api_start = len(api_calls)

    page.locator("#provider-comparison-results-wrap").evaluate("element => { element.hidden = true; }")
    page.locator("#provider-comparison-status").wait_for(state="visible")
    checkboxes = page.locator('#provider-comparison-models input[type="checkbox"]')
    checkboxes.first.wait_for(state="attached", timeout=10000)
    selected_ids = page.locator('#provider-comparison-models input[type="checkbox"]:checked').evaluate_all("items => items.map(item => item.value)")
    for checkbox in checkboxes.all():
        value = checkbox.get_attribute("value")
        if value in (MODEL_ID_A, MODEL_ID_B) and not checkbox.is_checked():
            checkbox.check()
        elif value not in (MODEL_ID_A, MODEL_ID_B) and checkbox.is_checked():
            checkbox.uncheck()
    verify(context, f"{scenario} 已在真实 #playground 入口选择两个模型", sorted(page.locator('#provider-comparison-models input[type="checkbox"]:checked').evaluate_all("items => items.map(item => item.value)")) == sorted((MODEL_ID_A, MODEL_ID_B)), json.dumps(selected_ids, ensure_ascii=False))

    dialog = page.locator("#provider-comparison-confirmation")
    if scenario_index == 1:
        page.locator("#playground-compare").click()
    else:
        page.locator("#provider-comparison-run").click()
    dialog.wait_for(state="visible", timeout=5000)
    preview = json.loads(page.locator("#provider-comparison-confirmation-request").inner_text())
    verify(context, f"{scenario} 确认框显示完整共享请求", preview.get("messages") == [{"role": "user", "content": PROMPT}] and preview.get("stream") is False, json.dumps(preview, ensure_ascii=False))
    verify(context, f"{scenario} 确认前浏览器比较 API 请求为零", len(api_calls) == api_start, f"场景累计请求 {len(api_calls) - api_start} 次")
    verify(context, f"{scenario} 用户确认前上游请求为零", len(provider_history) == provider_start, f"累计请求 {len(provider_history)}，场景起始 {provider_start}")
    page.locator("#provider-comparison-confirmation-submit").click()

    wait_for_request_count(page, api_calls, api_start, 2)
    wait_for_provider_count(provider_history, provider_lock, provider_start + 2)
    wait_for_cards(page, (MODEL_ID_A, MODEL_ID_B))
    wait_for_card_text(page, MODEL_ID_A, ANSWER_A, timeout=5)
    card_a = card(page, MODEL_ID_A)
    card_b = card(page, MODEL_ID_B)
    verify(context, f"{scenario} 慢侧结束前成功侧回答可阅读", card_a.locator(".compare-result-status").inner_text().strip() == "成功" and card_response(page, MODEL_ID_A) == ANSWER_A, card_a.inner_text())
    verify(context, f"{scenario} 成功侧回答与上游固定响应一致", card_response(page, MODEL_ID_A) == ANSWER_A, card_response(page, MODEL_ID_A))
    verify(context, f"{scenario} 慢侧仍显示独立等待状态", "请求中" in card_b.locator(".compare-result-status").inner_text(), card_b.inner_text())
    safe_screenshot(page, context["artifact_dir"] / f"{scenario}-等待中.png", context)

    if scenario == "success":
        wait_for_card_text(page, MODEL_ID_B, ANSWER_B, timeout=6)
        verify(context, "双成功场景第二侧回答与上游响应一致", card_response(page, MODEL_ID_B) == ANSWER_B, card_response(page, MODEL_ID_B))
        verify(context, "双成功场景两侧均成功", [card(page, mid).locator(".compare-result-status").inner_text().strip() for mid in (MODEL_ID_A, MODEL_ID_B)] == ["成功", "成功"], "A、B 两侧均显示成功")
    elif scenario == "rate_limit":
        wait_for_card_text(page, MODEL_ID_B, "服务商限流（HTTP 429）", timeout=6)
        verify(context, "429 场景失败卡片明确标注限流", "限流" in card_b.locator(".compare-result-status").inner_text(), card_b.inner_text())
        verify(context, "429 场景保留成功侧回答", card_response(page, MODEL_ID_A) == ANSWER_A, card_response(page, MODEL_ID_A))
        verify(context, "429 场景不伪装成回答", card_response(page, MODEL_ID_B) != ANSWER_B, card_response(page, MODEL_ID_B))
    elif scenario == "timeout":
        wait_for_card_text(page, MODEL_ID_B, "请求超时（HTTP 504）", timeout=6)
        verify(context, "真实超时场景失败卡片明确标注超时", "超时" in card_b.locator(".compare-result-status").inner_text(), card_b.inner_text())
        verify(context, "超时场景保留成功侧回答", card_response(page, MODEL_ID_A) == ANSWER_A, card_response(page, MODEL_ID_A))
    else:
        raise AssertionError(f"未知场景：{scenario}")

    calls = validate_upstream_calls(context, provider_history, api_calls[api_start:], provider_start, scenario)
    api_responses = context["browser_events"]["compare_results"][api_start:]
    verify(context, f"{scenario} 恰好收到两份 HTTP 200 比较结果", len(api_responses) == 2 and all(item.get("http_status") == 200 for item in api_responses), json.dumps(api_responses, ensure_ascii=False))
    browser_timings = page.evaluate("""() => {
      const timings = window.__twoModelPlaygroundTimings || [];
      window.__twoModelPlaygroundTimings = [];
      return timings;
    }""")
    timings_by_model = {item["model_id"]: item["elapsed_ms"] for item in browser_timings if isinstance(item, dict) and item.get("model_id")}
    for item in api_responses:
        item["elapsed_ms"] = timings_by_model.get(item.get("model_id"))
    results_by_model = {item["model_id"]: item for item in api_responses if "model_id" in item}
    verify(context, f"{scenario} 每侧真实耗时与浏览器往返时间相符", len(results_by_model) == 2 and all(isinstance(item.get("latency_ms"), (int, float)) and item["latency_ms"] > 0 and item["latency_ms"] <= item["elapsed_ms"] + 100 and item["elapsed_ms"] - item["latency_ms"] < 1500 for item in api_responses), json.dumps(api_responses, ensure_ascii=False))
    expected_model_b = f"{UPSTREAM_B}-actual" if scenario == "success" else UPSTREAM_B
    verify(context, f"{scenario} 结果卡片显示与响应一致的模型名和耗时", card_actual_model(page, MODEL_ID_A) == f"{UPSTREAM_A}-actual" and card_actual_model(page, MODEL_ID_B) == expected_model_b and card_latency_ms(page, MODEL_ID_A) == results_by_model[MODEL_ID_A]["latency_ms"] and card_latency_ms(page, MODEL_ID_B) == results_by_model[MODEL_ID_B]["latency_ms"], json.dumps({"a_model": card_actual_model(page, MODEL_ID_A), "a_latency_ms": card_latency_ms(page, MODEL_ID_A), "b_model": card_actual_model(page, MODEL_ID_B), "b_latency_ms": card_latency_ms(page, MODEL_ID_B), "expected_b_model": expected_model_b, "api": api_responses}, ensure_ascii=False))
    if scenario == "success":
        verify(context, "双成功场景响应模型名与固定上游响应一致", results_by_model[MODEL_ID_A]["actual_model"] == f"{UPSTREAM_A}-actual" and results_by_model[MODEL_ID_B]["actual_model"] == f"{UPSTREAM_B}-actual" and results_by_model[MODEL_ID_B]["response"] == ANSWER_B, json.dumps(results_by_model, ensure_ascii=False))
    elif scenario == "rate_limit":
        verify(context, "429 场景保留正确错误码与失败说明", results_by_model[MODEL_ID_B]["status_code"] == 429 and "服务商限流（HTTP 429）" in card_b.locator(".compare-result-error").inner_text() and "429" in card_b.inner_text(), card_b.inner_text())
    else:
        timeout_calls = [entry for entry in calls if entry["provider"] == PROVIDER_B]
        verify(context, "超时场景保留正确错误码与失败说明", results_by_model[MODEL_ID_B]["status_code"] == 504 and "请求超时（HTTP 504）" in card_b.locator(".compare-result-error").inner_text() and "504" in card_b.inner_text(), card_b.inner_text())
        verify(context, "超时确由真实上游等待触发网关 deadline", len(timeout_calls) == 1 and results_by_model[MODEL_ID_B]["status_code"] == 504 and results_by_model[MODEL_ID_B]["latency_ms"] >= TIMEOUT_MS - 150 and timeout_calls[0]["request"].get("model") == UPSTREAM_B, json.dumps({"upstream_wait_seconds": 2.2, "gateway_deadline_ms": TIMEOUT_MS, "result": results_by_model.get(MODEL_ID_B), "upstream": timeout_calls}, ensure_ascii=False))

    safe_screenshot(page, context["artifact_dir"] / f"{scenario}-结果.png", context)
    context["scenarios"].append({
        "name": scenario,
        "result": "passed",
        "upstream_request_count": len(calls),
        "provider_a_response": ANSWER_A,
        "provider_b_status": "success" if scenario == "success" else "HTTP 429" if scenario == "rate_limit" else "HTTP 504 after real deadline",
    })


def main() -> int:
    base = temp_root()
    output_dir = artifact_directory(base)
    context = {
        "artifact_dir": output_dir,
        "secrets": [secrets.token_urlsafe(24), secrets.token_urlsafe(24)],
        "validation": {"status": "running", "checks": []},
        "scenarios": [],
        "browser_events": {"console_errors": [], "page_errors": [], "responses": [], "http_5xx": [], "compare_results": []},
        "browser_calls": [],
        "upstream_requests": [],
    }
    gateway = None
    gateway_temp = None
    browser = None
    playwright = None
    providers = []
    provider_threads = []
    page = None
    failure = ""
    exit_code = 1
    try:
        from playwright.sync_api import sync_playwright

        repository = repository_root()
        gateway_temp = tempfile.TemporaryDirectory(prefix="two-model-playground-runtime-", dir=base)
        runtime_dir = Path(gateway_temp.name)
        gateway_binary = runtime_dir / "llm-router"
        config_path = runtime_dir / "gateway.yaml"
        gateway_port = free_port()
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        context["validation"]["gateway_url"] = gateway_url

        key_a, key_b = context["secrets"]
        provider_history: list[dict] = []
        provider_lock = threading.Lock()
        mode = {"value": "success"}
        mode_lock = threading.Lock()
        provider_a = make_provider(PROVIDER_A, UPSTREAM_A, key_a, ANSWER_A, provider_history, provider_lock, mode, mode_lock)
        provider_b = make_provider(PROVIDER_B, UPSTREAM_B, key_b, ANSWER_B, provider_history, provider_lock, mode, mode_lock)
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
  model_compare_timeout_ms: {TIMEOUT_MS}

providers:
  - name: {PROVIDER_A}
    base_url: http://127.0.0.1:{port_a}/v1
    api_key: {key_a}
    models:
      - alias: {ALIAS_A}
        model: {UPSTREAM_A}
  - name: {PROVIDER_B}
    base_url: http://127.0.0.1:{port_b}/v1
    api_key: {key_b}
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
        verify(context, "本地真实网关构建成功", build.returncode == 0 and gateway_binary.is_file(), f"go build exit={build.returncode}")
        if build.returncode != 0:
            raise RuntimeError("本地网关构建失败；为避免保存构建输出，详细内容未写入证据。")

        with open(os.devnull, "w", encoding="utf-8") as discard:
            gateway = subprocess.Popen(
                [str(gateway_binary), "--config", str(config_path)],
                cwd=repository,
                env=command_env,
                stdout=discard,
                stderr=subprocess.STDOUT,
            )
            # Keep the descriptor open for the lifetime of the child process.
            context["gateway_discard"] = discard
            wait_for_gateway(gateway, gateway_url)

        runtime_before = inventory(runtime_dir, {"gateway.yaml", "llm-router"})
        playwright = sync_playwright().start()
        browsers_path = os.environ.get("PLAYWRIGHT_BROWSERS_PATH")
        if browsers_path:
            command_env["PLAYWRIGHT_BROWSERS_PATH"] = browsers_path
        browser = playwright.chromium.launch(headless=True, env=command_env)
        browser_context = browser.new_context(viewport={"width": 1440, "height": 1050}, reduced_motion="reduce")
        page = browser_context.new_page()
        context["page"] = page
        pending_compare_requests: dict[str, list[float]] = {}

        page.add_init_script("""(() => {
          window.__twoModelPlaygroundTimings = [];
          const nativeFetch = window.fetch.bind(window);
          window.fetch = async (...args) => {
            const input = args[0];
            const init = args[1] || {};
            const url = typeof input === 'string' ? input : input?.url || String(input);
            if (new URL(url, window.location.href).pathname !== '/dashboard/api/model-compare/run') {
              return nativeFetch(...args);
            }
            let modelId = '';
            try { modelId = JSON.parse(init.body || '{}').model_id || ''; } catch { /* The request itself remains untouched. */ }
            const started = performance.now();
            try {
              const response = await nativeFetch(...args);
              window.__twoModelPlaygroundTimings.push({ model_id: modelId, elapsed_ms: performance.now() - started });
              return response;
            } catch (error) {
              window.__twoModelPlaygroundTimings.push({ model_id: modelId, elapsed_ms: performance.now() - started });
              throw error;
            }
          };
        })();""")

        def console_event(message) -> None:
            if message.type == "error":
                context["browser_events"]["console_errors"].append(sanitize_text(message.text, context))

        def page_error(error) -> None:
            context["browser_events"]["page_errors"].append(sanitize_text(str(error), context))

        def request_event(request) -> None:
            if urlparse(request.url).path != RUN_PATH or request.method != "POST":
                return
            try:
                body = json.loads(request.post_data or "{}")
            except json.JSONDecodeError:
                body = {}
            context["browser_calls"].append({
                "path": RUN_PATH,
                "method": "POST",
                "model_id": body.get("model_id", "") if isinstance(body, dict) else "",
                "request": safe_request_summary(body.get("request", {}) if isinstance(body, dict) else {}),
            })
            model_id = body.get("model_id", "") if isinstance(body, dict) else ""
            pending_compare_requests.setdefault(model_id, []).append(time.monotonic())

        def response_event(response) -> None:
            path = urlparse(response.url).path
            if response.status >= 500:
                context["browser_events"]["http_5xx"].append({"path": path, "status": response.status})
            if path == RUN_PATH:
                context["browser_events"]["responses"].append({"path": path, "status": response.status})
                request = response.request
                try:
                    body = json.loads(request.post_data or "{}")
                except json.JSONDecodeError:
                    body = {}
                model_id = body.get("model_id", "") if isinstance(body, dict) else ""
                starts = pending_compare_requests.get(model_id, [])
                started = starts.pop(0) if starts else time.monotonic()
                try:
                    payload = response.json()
                except Exception as error:
                    payload = {"response_parse_error": sanitize_text(str(error), context)}
                result = {
                    "path": path,
                    "model_id": model_id,
                    "http_status": response.status,
                    "elapsed_ms": max(0, round((time.monotonic() - started) * 1000)),
                }
                if isinstance(payload, dict):
                    for key in ("status_code", "actual_model", "latency_ms", "response", "error"):
                        if key in payload:
                            result[key] = sanitize_text(str(payload[key]), context) if isinstance(payload[key], str) else payload[key]
                context["browser_events"]["compare_results"].append(result)

        page.on("console", console_event)
        page.on("pageerror", page_error)
        page.on("request", request_event)
        page.on("response", response_event)

        page.goto(f"{gateway_url}/#playground", wait_until="domcontentloaded", timeout=30000)
        page.locator("#playground").wait_for(state="visible", timeout=10000)
        page.locator("#prompt").fill(PROMPT)
        # The checkbox is visually hidden behind a custom toggle, so activate
        # its visible label text just as a user would.
        page.locator(".stream-toggle > span:last-child").click()
        page.wait_for_function("() => !document.querySelector('#stream-mode')?.checked", timeout=5000)
        page.locator("#model-select option").first.wait_for(state="attached", timeout=10000)
        first_model = page.locator("#model-select option").first.get_attribute("value")
        if first_model:
            page.locator("#model-select").select_option(value=first_model)
        page.wait_for_function("""() => {
          const button = document.querySelector('#playground-compare');
          return button && !button.disabled;
        }""", timeout=10000)
        page.locator('#provider-comparison-models input[type="checkbox"]').first.wait_for(state="attached", timeout=10000)
        page.wait_for_function("""() => {
          const list = document.querySelector('#provider-comparison-models');
          return list && list.querySelectorAll('input[type="checkbox"]').length >= 2;
        }""", timeout=10000)
        verify(context, "尚未选择模型时比较按钮保持禁用", page.locator("#provider-comparison-run").is_disabled(), "必须先选择两个模型")
        verify(context, "比较入口已准备好接收当前请求", page.locator("#playground-compare").is_enabled(), "填写提示并选择调试台模型后才能对照")
        verify(context, "双模型比较使用非流式请求", not page.locator("#stream-mode").is_checked(), "比较请求必须使用 stream=false")
        with provider_lock:
            verify(context, "打开页面及确认前没有上游请求", len(provider_history) == 0, f"观察到 {len(provider_history)} 次")
        verify(context, "从 #playground 用户入口进入", urlparse(page.url).fragment == "playground", page.url)
        storage_before = read_storage(page)
        context["storage_before"] = storage_before

        for index, scenario in enumerate(("success", "rate_limit", "timeout"), start=1):
            run_scenario(context, page, scenario, mode, mode_lock, provider_history, provider_lock, context["browser_calls"], index)

        with provider_lock:
            final_history = list(provider_history)
        context["upstream_requests"] = final_history
        verify(context, "完整三场景只有六次上游调用", len(final_history) == 6, f"观察到 {len(final_history)} 次")
        storage_after = read_storage(page)
        context["storage_after"] = storage_after
        verify(context, "比较过程没有新增浏览器持久化状态", storage_after == storage_before, json.dumps({"before": storage_before, "after": storage_after}, ensure_ascii=False))
        runtime_after = inventory(runtime_dir, {"gateway.yaml", "llm-router"})
        runtime_changed = sorted(path for path in runtime_before.keys() & runtime_after.keys() if runtime_before[path] != runtime_after[path])
        verify(
            context,
            "比较过程没有创建意外运行时文件",
            runtime_before.keys() == runtime_after.keys() and set(runtime_changed) <= {"usage-costs.jsonl"},
            json.dumps({"before": sorted(runtime_before), "after": sorted(runtime_after), "changed": runtime_changed}, ensure_ascii=False),
        )
        verify(context, "浏览器没有脚本异常", not context["browser_events"]["page_errors"], json.dumps(context["browser_events"]["page_errors"], ensure_ascii=False))
        verify(context, "浏览器控制台没有错误", not context["browser_events"]["console_errors"], json.dumps(context["browser_events"]["console_errors"], ensure_ascii=False))
        verify(context, "浏览器没有收到 HTTP 5xx", not context["browser_events"]["http_5xx"], json.dumps(context["browser_events"]["http_5xx"], ensure_ascii=False))
        exit_code = 0
        context["validation"]["status"] = "passed"
    except Exception:
        failure = sanitize_text(traceback.format_exc(), context)
        context["validation"]["status"] = "failed"
        context["failure"] = failure
        if page is not None:
            try:
                if page.locator("#provider-comparison-results-wrap").is_visible():
                    safe_screenshot(page, output_dir / "failure.png", context)
            except Exception:
                pass
    finally:
        if page is not None:
            try:
                context["storage_final"] = read_storage(page)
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
        for server in providers:
            try:
                server.shutdown()
                server.server_close()
            except Exception:
                pass
        for thread in provider_threads:
            thread.join(timeout=0.2)
        if gateway is not None:
            if gateway.poll() is None:
                gateway.terminate()
            try:
                gateway.wait(timeout=5)
            except subprocess.TimeoutExpired:
                gateway.kill()
                gateway.wait(timeout=5)
            context["gateway_exit_code"] = gateway.returncode
        if gateway_temp is not None:
            gateway_temp.cleanup()

        context.pop("artifact_dir", None)
        context.pop("secrets", None)
        context.pop("page", None)
        context.pop("gateway_discard", None)
        write_json(output_dir / "validation.json", context)
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        if failure:
            (output_dir / "failure.log").write_text(failure + "\n", encoding="utf-8")

    summary = "双模型调试台 smoke 通过" if exit_code == 0 else "双模型调试台 smoke 失败"
    print(f"{summary}；证据目录：{output_dir}")
    if failure:
        print(failure, file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
