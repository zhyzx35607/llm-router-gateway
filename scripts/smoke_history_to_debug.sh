#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
if [[ -n "${HISTORY_DEBUG_ARTIFACT_DIR:-}" ]]; then
  artifact_dir="$HISTORY_DEBUG_ARTIFACT_DIR"
else
  artifact_dir="$(mktemp -d "${TMPDIR:-/tmp}/history-debug-artifacts.XXXXXX")"
fi
mkdir -p "$artifact_dir"
export HISTORY_DEBUG_ARTIFACT_DIR="$artifact_dir"
set +e
python3 -B - <<'PY'
import atexit
import json
import os
import re
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
import urllib.error
import urllib.request
from contextlib import ExitStack
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

artifacts = Path(os.environ["HISTORY_DEBUG_ARTIFACT_DIR"])
artifacts.mkdir(parents=True, exist_ok=True)
repo_root = Path.cwd()
original_prompt = "history-debug-original-input"
edited_prompt = "history-debug-edited-input"
large_prompt = "x" * 1_100_000
primary_provider = "history-debug-primary"
backup_provider = "history-debug-backup"
primary_model = ("debug-fixture-model", "debug-fixture-primary-upstream")
backup_model = ("debug-fixture-backup", "debug-fixture-backup-upstream")
provider_key_env_vars = {primary_provider: "HISTORY_DEBUG_PRIMARY_KEY", backup_provider: "HISTORY_DEBUG_BACKUP_KEY"}
provider_keys = {primary_provider: "history-debug-primary-key", backup_provider: "history-debug-backup-key"}
upstream_requests = []
upstream_lock = threading.Lock()
browser_events = []
browser_errors = []
failure_records = []
gateway_log_lines = []
gateway_log_lock = threading.Lock()
gateway_log_reader = None
validation = {}


class ControlledUpstream(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/v1/models":
            return self.send_json(200, {"object": "list", "data": [{"id": "debug-fixture-model"}]})
        self.send_error(404)

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            return self.send_error(404)
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        messages = body.get("messages", [])
        prompt = messages[-1].get("content", "") if messages else ""
        provider = self.server.provider
        authorized = self.headers.get("Authorization") == f"Bearer {provider_keys[provider]}"
        if not authorized:
            status = 401
        elif len(prompt) > 1_000_000:
            status = 200
        elif provider == primary_provider:
            status = 503
        elif prompt == original_prompt:
            status = 429
        else:
            status = 200
        with upstream_lock:
            upstream_requests.append({
                "provider": provider,
                "model": body.get("model", ""),
                "prompt": prompt,
                "prompt_length": len(prompt),
                "status_code": status,
            })
        if status != 200:
            message = "fixture authorization failed" if status == 401 else "fixture route failed"
            return self.send_json(status, {"error": {"message": message}})
        return self.send_json(200, {
            "id": "chatcmpl-history-debug-fixture",
            "object": "chat.completion",
            "model": body.get("model", "debug-fixture-model"),
            "choices": [{
                "index": 0,
                "finish_reason": "stop",
                "message": {"role": "assistant", "content": f"controlled fixture response from {provider}"},
            }],
            "usage": {"prompt_tokens": max(1, len(prompt) // 4), "completion_tokens": 2, "total_tokens": max(3, len(prompt) // 4 + 2)},
        })

    def send_json(self, status, value):
        payload = json.dumps(value).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *_):
        pass


def sanitize_evidence(text):
    text = text.replace(str(repo_root), "[工作目录]")
    text = text.replace(str(Path(tempfile.gettempdir()).resolve()), "[临时目录]")
    text = re.sub(r"history-debug-smoke\.[^/\\\s]+", "[测试服务]", text)
    text = re.sub(r"(?:127\.0\.0\.1|localhost):\d+", "[本地服务]", text)
    for api_key in provider_keys.values():
        text = text.replace(api_key, "[已脱敏]")
    text = text.replace(original_prompt, "[测试输入]").replace(edited_prompt, "[测试输入]")
    text = re.sub(r"x{1024,}", "[长测试输入]", text)
    return text


def record_uncaught_exception(exception_type, exception, traceback_object):
    failure = sanitize_evidence("".join(traceback.format_exception(exception_type, exception, traceback_object)))
    failure_records.append(failure)
    sys.stderr.write(failure)


def write_evidence():
    if gateway_log_reader is not None:
        gateway_log_reader.join(timeout=1)
    with gateway_log_lock:
        service_log = "".join(gateway_log_lines)
    (artifacts / "service.log").write_text(sanitize_evidence(service_log), encoding="utf-8")
    with upstream_lock:
        upstream_summary = [
            {key: value for key, value in request.items() if key != "prompt"}
            for request in upstream_requests
        ]
    (artifacts / "upstream-requests.json").write_text(
        json.dumps(upstream_summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (artifacts / "browser-events.json").write_text(json.dumps({
        "errors": [sanitize_evidence(error) for error in browser_errors],
        "events": [{**event, "error": sanitize_evidence(event["error"])} for event in browser_events],
    }, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (artifacts / "validation.json").write_text(
        json.dumps(validation, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (artifacts / "failure.log").write_text("".join(failure_records), encoding="utf-8")


def request_json(url, payload=None):
    data = None if payload is None else json.dumps(payload).encode("utf-8")
    request = urllib.request.Request(url, data=data, headers={"Content-Type": "application/json"} if data else {})
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        response = opener.open(request, timeout=30)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        return response.status, response.headers, json.loads(response.read())


def assert_attempts(record, expected):
    attempts = record["attempts"]
    assert len(attempts) == len(expected), "请求详情中的路由尝试次数不符"
    for attempt, (provider, model, upstream_model, status_code) in zip(attempts, expected):
        assert attempt["provider"] == provider, "请求详情中的服务商路由不符"
        assert attempt["model"] == model, "请求详情中的路由模型别名不符"
        assert attempt["upstream_model"] == upstream_model, "请求详情中的上游模型不符"
        assert attempt["status_code"] == status_code, "请求详情中的上游状态码不符"
        assert attempt["outcome"] == ("completed" if status_code == 200 else "failed"), "请求详情中的路由结果不符"
        assert attempt.get("reason", "") == ("" if status_code == 200 else f"上游返回 HTTP {status_code}"), "请求详情中的失败原因不符"
        assert type(attempt["latency_ms"]) is int and attempt["latency_ms"] >= 0, "请求详情缺少单次路由耗时"
    assert record["status"] == ("completed" if expected[-1][3] == 200 else "failed"), "请求最终状态不符"


def linked_request_row(page, request_id):
    expect(page.locator("#request-insights-message")).to_contain_text("查询完成", timeout=15000)
    row = page.locator(f"#requests-body #request-{request_id} + .request-detail-row")
    expect(row).to_be_visible()
    return row


def smoke(browser, gateway_url):
    page = browser.new_page(viewport={"width": 1440, "height": 1050})
    page.set_default_timeout(15000)
    page.on("pageerror", lambda error: browser_errors.append(str(error)))
    page.on("console", lambda message: browser_errors.append(message.text) if message.type == "error" else None)
    page.on("response", lambda response: browser_errors.append(
        f"HTTP {response.status} {response.url}") if response.status >= 500 else None)
    page.on("requestfailed", lambda request: browser_events.append({
        "type": "request_failed",
        "resource": "local" if urlsplit(request.url).hostname in ("127.0.0.1", "localhost") else "external",
        "error": request.failure or "unknown",
    }))

    status, headers, initial_response = request_json(gateway_url + "/v1/chat/completions", {
        "model": "debug-fixture-model",
        "messages": [{"role": "user", "content": original_prompt}],
        "temperature": 0.2,
        "max_tokens": 12,
        "stream": False,
    })
    assert status == 429, "原始测试请求应以全部路由失败结束"
    original_id = headers.get("x-llm-router-request-id")
    assert original_id, "原始请求缺少历史记录编号"
    with upstream_lock:
        assert len(upstream_requests) == 2, "原始失败路由应依次尝试两个上游"
        assert [(item["provider"], item["model"], item["prompt"], item["status_code"])
                for item in upstream_requests] == [
                    (primary_provider, primary_model[1], original_prompt, 503),
                    (backup_provider, backup_model[1], original_prompt, 429),
                ], "原始失败路由的上游调用顺序或结果不符"

    original_detail_status, _, original_detail = request_json(gateway_url + f"/api/requests/{original_id}")
    assert original_detail_status == 200, "无法读取原始历史详情"
    original_snapshot = original_detail.get("replay_request")
    assert original_snapshot and original_snapshot["messages"][-1]["content"] == original_prompt, "原始输入快照不符"
    assert original_snapshot["temperature"] == 0.2, "原始生成参数未留存"
    original_route = original_detail["request"]
    original_attempts = [
        (primary_provider, primary_model[0], primary_model[1], 503),
        (backup_provider, backup_model[0], backup_model[1], 429),
    ]
    assert_attempts(original_route, original_attempts)

    page.goto(f"{gateway_url}/?request_id={original_id}#requests", wait_until="domcontentloaded")
    original_row = linked_request_row(page, original_id)
    original_journey = original_row.locator(".route-journey")
    expect(original_journey.locator(".route-journey-summary")).to_have_text("全部失败")
    expect(original_journey.locator(".route-journey-attempt")).to_have_count(2)
    expect(original_journey.locator(".route-journey-final")).to_have_text("无成功服务商。")
    for attempt in original_journey.locator(".route-journey-attempt").all():
        text = attempt.inner_text()
        assert "失败" in text and "HTTP " in text, "历史详情未显示失败路由状态"
    page.screenshot(path=artifacts / "history-debug-failed-route.png", full_page=True)
    original_row.get_by_role("button", name="带入调试").click()
    editor = original_row.locator(".request-replay-form")
    expect(editor).to_be_visible(timeout=15000)
    prompt_input = editor.locator('[data-replay-field="prompt"]')
    expect(prompt_input).to_have_value(original_prompt)
    expect(editor.locator('[data-replay-field="temperature"]')).to_have_value("0.2")
    replay_status = editor.locator(".request-replay-actions [role='status']")
    expect(replay_status).to_contain_text("不会自动发送")
    page.screenshot(path=artifacts / "history-debug-editor.png", full_page=True)
    with upstream_lock:
        calls_after_import = len(upstream_requests)
    assert calls_after_import == 2, "带入调试时不应调用上游"

    prompt_input.fill(edited_prompt)
    with page.expect_response(lambda response: response.url.endswith("/v1/chat/completions")
                              and response.request.method == "POST") as pending:
        editor.locator("button[type=submit]").click()
    send_response = pending.value
    assert send_response.status == 200, f"编辑后的请求返回 HTTP {send_response.status}"
    edited_id = send_response.headers.get("x-llm-router-request-id")
    assert edited_id and edited_id != original_id, "编辑后的请求未生成独立历史编号"
    with upstream_lock:
        assert len(upstream_requests) == 4, "明确发送后应恰有一次完整的回退路由"
        received_edits = upstream_requests[2:]
        assert [(item["provider"], item["model"], item["prompt"], item["status_code"])
                for item in received_edits] == [
                    (primary_provider, primary_model[1], edited_prompt, 503),
                    (backup_provider, backup_model[1], edited_prompt, 200),
                ], "编辑后的提示词未按预期路由至备用服务商"
    expect(replay_status).to_contain_text("新记录已写入请求历史")

    history_status, _, history_payload = request_json(gateway_url + "/api/requests?range=all")
    assert history_status == 200, "无法读取请求历史列表"
    history_ids = {item["id"] for item in history_payload.get("requests", [])}
    assert original_id in history_ids and edited_id in history_ids, "原记录或新记录未保留在历史列表"
    original_after_status, _, original_after = request_json(gateway_url + f"/api/requests/{original_id}")
    edited_after_status, _, edited_after = request_json(gateway_url + f"/api/requests/{edited_id}")
    assert original_after_status == edited_after_status == 200, "发送后无法读取新旧历史详情"
    assert original_after["replay_request"]["messages"][-1]["content"] == original_prompt, "原历史记录被修改"
    assert edited_after["replay_request"]["messages"][-1]["content"] == edited_prompt, "新历史记录未保存编辑后的提示词"
    edited_attempts = [
        (primary_provider, primary_model[0], primary_model[1], 503),
        (backup_provider, backup_model[0], backup_model[1], 200),
    ]
    assert_attempts(edited_after["request"], edited_attempts)

    page.goto(f"{gateway_url}/?request_id={edited_id}#requests", wait_until="domcontentloaded")
    edited_row = linked_request_row(page, edited_id)
    edited_journey = edited_row.locator(".route-journey")
    expect(edited_journey.locator(".route-journey-summary")).to_have_text("切换后成功")
    expect(edited_journey.locator(".route-journey-attempt")).to_have_count(2)
    expect(edited_journey.locator(".route-journey-final")).to_contain_text(backup_provider)
    edited_route_text = edited_journey.inner_text()
    for expected_value in (primary_provider, primary_model[0], primary_model[1], "HTTP 503",
                           backup_provider, backup_model[0], backup_model[1], "HTTP 200"):
        assert expected_value in edited_route_text, f"新历史详情未显示路由信息：{expected_value}"
    page.screenshot(path=artifacts / "history-debug-new-route.png", full_page=True)

    large_status, large_headers, _ = request_json(gateway_url + "/v1/chat/completions", {
        "model": "debug-fixture-model",
        "messages": [{"role": "user", "content": large_prompt}],
        "stream": False,
    })
    assert large_status == 200, "超过快照上限的测试请求未成功"
    large_id = large_headers.get("x-llm-router-request-id")
    assert large_id, "大请求缺少历史记录编号"
    large_detail_status, _, large_detail = request_json(gateway_url + f"/api/requests/{large_id}")
    assert large_detail_status == 200 and not large_detail.get("replay_request"), "超限请求不应保存输入快照"
    with upstream_lock:
        calls_after_large_seed = len(upstream_requests)
        assert calls_after_large_seed == 5, "大请求的上游调用次数不符"

    page.goto(f"{gateway_url}/?request_id={large_id}#requests", wait_until="domcontentloaded")
    large_row = linked_request_row(page, large_id)
    large_row.get_by_role("button", name="带入调试").click()
    expect(large_row.locator(".request-replay-status.error")).to_contain_text("没有可恢复的输入快照")
    expect(large_row.locator(".request-replay-form")).to_have_count(0)
    page.screenshot(path=artifacts / "history-debug-no-snapshot.png", full_page=True)
    with upstream_lock:
        calls_after_large_import = len(upstream_requests)
    assert calls_after_large_import == calls_after_large_seed, "无快照的历史记录不应触发上游调用"
    assert not browser_errors, f"浏览器出现错误：{browser_errors}"

    validation.update({
        "original_request_id": original_id,
        "edited_request_id": edited_id,
        "oversize_request_id": large_id,
        "original_route_attempts": original_attempts,
        "original_route_summary": "all failed",
        "import_upstream_calls_before_and_after": [2, calls_after_import],
        "edited_route_attempts": edited_attempts,
        "edited_route_summary": "fallback succeeded",
        "explicit_send_upstream_calls": calls_after_import + 2,
        "edited_prompt_reached_upstream": True,
        "original_history_unchanged": True,
        "new_history_record_created": True,
        "oversize_prompt_characters": len(large_prompt),
        "oversize_snapshot_omitted": True,
        "oversize_import_upstream_calls_before_and_after": [calls_after_large_seed, calls_after_large_import],
        "browser_errors": 0,
    })


atexit.register(write_evidence)
sys.excepthook = record_uncaught_exception
signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
with tempfile.TemporaryDirectory(prefix="history-debug-smoke.") as tmp, ExitStack() as stack:
    root = Path(tmp).resolve()
    binary = root / "llm-router"
    subprocess.run(["go", "build", "-o", binary, "./cmd/llm-router"], cwd=repo_root, check=True)
    providers = []
    env = os.environ.copy()
    env.update({"HOME": tmp, "TMPDIR": tmp})
    for provider, (alias, upstream_model) in (
            (primary_provider, primary_model), (backup_provider, backup_model)):
        upstream = stack.enter_context(ThreadingHTTPServer(("127.0.0.1", 0), ControlledUpstream))
        upstream.provider = provider
        threading.Thread(target=upstream.serve_forever, daemon=True).start()
        stack.callback(upstream.shutdown)
        key_var = provider_key_env_vars[provider]
        env[key_var] = provider_keys[provider]
        model = {"alias": alias, "model": upstream_model}
        if provider == primary_provider:
            model["fallback_models"] = [backup_model[0]]
        providers.append({
            "name": provider,
            "base_url": f"http://127.0.0.1:{upstream.server_port}/v1",
            "api_key": "${" + key_var + "}",
            "models": [model],
        })
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{listener.getsockname()[1]}"
    gateway_url = f"http://{address}"
    config_path = root / "gateway.yaml"
    config_path.write_text(json.dumps({
        "server": {"address": address},
        "providers": providers,
    }), encoding="utf-8")
    gateway = stack.enter_context(subprocess.Popen(
        [binary, "--config", config_path], cwd=root, env=env,
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True))

    def read_gateway_log():
        for line in gateway.stdout:
            with gateway_log_lock:
                gateway_log_lines.append(line)

    gateway_log_reader = threading.Thread(target=read_gateway_log, daemon=True)
    gateway_log_reader.start()
    stack.callback(gateway.terminate)
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    for _ in range(100):
        if gateway.poll() is not None:
            sys.exit("网关启动失败")
        try:
            with opener.open(gateway_url + "/v1/models", timeout=1):
                break
        except (urllib.error.URLError, TimeoutError):
            time.sleep(0.05)
    else:
        sys.exit("网关未能就绪")
    with sync_playwright() as playwright, playwright.chromium.launch() as browser:
        smoke(browser, gateway_url)
    gateway.terminate()
    gateway.wait(timeout=5)
    gateway_log_reader.join(timeout=1)
    write_evidence()

print("历史带入调试验收通过：失败路由、明确发送与新路由、原记录不变、超限快照提示。")
print(f"脱敏浏览器截图及验收证据：{artifacts}")
PY
status=$?
printf '%s\n' "$status" > "$HISTORY_DEBUG_ARTIFACT_DIR/exit-code.txt"
exit "$status"
