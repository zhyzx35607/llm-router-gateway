#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
if [[ -n "${ROUTE_JOURNEY_ARTIFACT_DIR:-}" ]]; then
  artifact_dir="$ROUTE_JOURNEY_ARTIFACT_DIR"
else
  artifact_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-journey-artifacts.XXXXXX")"
fi
mkdir -p "$artifact_dir"
export ROUTE_JOURNEY_ARTIFACT_DIR="$artifact_dir"
set +e
python3 -B - <<'PY'
import atexit
import json
import os
import re
import shlex
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
import urllib.request
from contextlib import ExitStack
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

artifacts = Path(os.getenv("ROUTE_JOURNEY_ARTIFACT_DIR") or tempfile.mkdtemp(prefix="route-journey-artifacts."))
artifacts.mkdir(parents=True, exist_ok=True)
primary, backup = "provider-a", "provider-b"
models = {
    primary: ("journey-primary", "upstream-a"),
    backup: ("journey-backup", "upstream-b"),
}
keys = {primary: "PRIVATE_KEY_A", backup: "PRIVATE_KEY_B"}
prompt_marker, reply_marker, error_marker = "PRIVATE_PROMPT", "PRIVATE_REPLY", "PRIVATE_UPSTREAM_ERROR"
calls = []
calls_lock = threading.Lock()
legacy_id = "legacy-without-attempts"
upstream_requests = []
route_results = []
curl_results = []
browser_events = []
browser_errors = []
failure_records = []
gateway_log_lines = []
gateway_log_reader = None
gateway_log_lock = threading.Lock()


class Provider(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/v1/models":
            return self.send_json(200, {"object": "list", "data": []})
        self.send_error(404)

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            return self.send_error(404)
        name = self.server.provider
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        prompt = body["messages"][-1]["content"]
        self.current_model = body["model"]
        self.current_scenario = prompt.rsplit(" ", 1)[-1]
        with calls_lock:
            calls.append((name, body["model"], prompt))
        if self.headers.get("Authorization") != f"Bearer {keys[name]}":
            return self.send_error(401)
        time.sleep(0.075)
        if name == primary and not prompt.endswith("直接成功"):
            return self.send_json(503, {"error": {"message": error_marker}})
        if prompt.endswith("全部失败"):
            return self.send_json(429, {"error": {"message": error_marker}})
        self.send_json(200, {
            "id": "chatcmpl-journey", "object": "chat.completion", "model": body["model"],
            "choices": [{"index": 0, "finish_reason": "stop",
                         "message": {"role": "assistant", "content": f"{reply_marker} {name}"}}],
            "usage": {"prompt_tokens": 2, "completion_tokens": 3, "total_tokens": 5},
        })

    def send_json(self, status, value):
        if self.command == "POST" and self.path == "/v1/chat/completions":
            with calls_lock:
                upstream_requests.append({
                    "service": self.server.provider,
                    "method": self.command,
                    "path": self.path,
                    "model": getattr(self, "current_model", ""),
                    "scenario": getattr(self, "current_scenario", ""),
                    "status_code": status,
                })
        payload = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *_):
        pass


def check_privacy(text, label):
    for marker in (prompt_marker, reply_marker, error_marker, *keys.values()):
        assert marker not in text, f"{label} 含有本不应展示或保存的私密内容"


def sanitize_evidence(text):
    text = text.replace(str(Path.cwd()), "[工作目录]")
    text = text.replace(str(Path(tempfile.gettempdir()).resolve()), "[临时目录]")
    text = re.sub(r"route-journey-smoke\.[^/\\\s]+", "[测试服务]", text)
    text = re.sub(r"(?:127\.0\.0\.1|localhost):\d+", "[本地服务]", text)
    for marker in (prompt_marker, reply_marker, error_marker, *keys.values()):
        text = text.replace(marker, "[已脱敏]")
    return text


def record_uncaught_exception(exception_type, exception, traceback_object):
    failure = sanitize_evidence("".join(traceback.format_exception(exception_type, exception, traceback_object)))
    failure_records.append(failure)
    sys.stderr.write(failure)


def write_evidence():
    artifacts = Path(os.environ["ROUTE_JOURNEY_ARTIFACT_DIR"])
    artifacts.mkdir(parents=True, exist_ok=True)
    if gateway_log_reader is not None:
        gateway_log_reader.join(timeout=1)
    with gateway_log_lock:
        service_log = "".join(gateway_log_lines)
    service_log = sanitize_evidence(service_log)
    (artifacts / "service.log").write_text(service_log, encoding="utf-8")
    (artifacts / "upstream-requests.json").write_text(
        json.dumps(upstream_requests, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    for filename, records in (("route-results.json", route_results), ("gateway-curl-results.json", curl_results)):
        evidence = json.dumps(records, ensure_ascii=False, indent=2)
        check_privacy(evidence, filename)
        (artifacts / filename).write_text(evidence + "\n", encoding="utf-8")
    browser_evidence = {
        "errors": [sanitize_evidence(error) for error in browser_errors],
        "events": [
            {**event, "error": sanitize_evidence(event["error"])}
            for event in browser_events
        ],
    }
    (artifacts / "browser-events.json").write_text(
        json.dumps(browser_evidence, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (artifacts / "failure.log").write_text("".join(failure_records), encoding="utf-8")


def send_replay(page, name, body):
    template = {**body, "messages": [{"role": "user", "content": "你好"}]}
    page.goto("/#request-templates")
    page.locator("#request-template-new").click()
    page.locator("#request-template-name").fill(name)
    page.locator("#request-template-json").fill(json.dumps(template, ensure_ascii=False))
    page.locator("#request-template-save").click()
    expect(page.locator("#request-template-list")).to_contain_text(name)
    page.locator("#request-template-load").click()
    form = page.locator("#request-template-replay .request-replay-form")
    expect(form).to_be_visible()
    expect(form.locator('[data-replay-field="model"]')).to_have_value(body["model"])
    prompt = form.locator('[data-replay-field="prompt"]')
    expect(prompt).to_have_value("你好")
    prompt.fill(body["messages"][-1]["content"])
    with page.expect_response(lambda response: response.url.endswith("/v1/chat/completions")
                              and response.request.method == "POST") as pending:
        form.locator("button[type=submit]").click()
    return pending.value


def check_record(record, route):
    attempts = record["attempts"]
    assert len(attempts) == len(route), "详情尝试次数不符"
    for attempt, (name, code) in zip(attempts, route):
        assert attempt["provider"] == name, "详情服务商顺序不符"
        assert (attempt["model"], attempt["upstream_model"]) == models[name], "模型别名或实际模型不符"
        assert attempt["status_code"] == code, "尝试状态码不符"
        assert attempt["outcome"] == ("completed" if code == 200 else "failed"), "尝试结果不符"
        assert attempt.get("reason", "") == ("" if code == 200 else f"上游返回 HTTP {code}"), "原因不符"
        assert type(attempt["latency_ms"]) is int and attempt["latency_ms"] > 0, "缺少单次尝试耗时"
    final = attempts[-1]
    assert record["status"] == final["outcome"] and record["status_code"] == final["status_code"], "最终状态不符"
    assert record["fallback"] == (len(route) > 1), "切换标记不符"
    assert record.get("fallback_reason", "") == attempts[0].get("reason", ""), "切换原因不符"
    check_privacy(json.dumps(attempts), "路由明细")
    return attempts


def check_view(container, request_id, summary, attempts, screenshot=None):
    view = container.locator(f'.route-journey[data-request-id="{request_id}"]')
    expect(view).to_be_visible(timeout=15000)
    expect(view.locator(".route-journey-summary")).to_have_text(summary)
    rows = view.locator(".route-journey-attempt")
    expect(rows).to_have_count(len(attempts))
    for row, attempt in zip(rows.all(), attempts):
        text = row.inner_text()
        outcome = "成功" if attempt["outcome"] == "completed" else "失败"
        for value in (attempt["model"], attempt["provider"], attempt["upstream_model"], outcome,
                      f'HTTP {attempt["status_code"]}', attempt.get("reason", "")):
            assert value in text, f"{summary}：路由尝试缺少 {value}"
        assert re.search(rf'(?<![\d.]){attempt["latency_ms"]}\s*(?:ms|毫秒)', text), "页面耗时与明细不符"
    final = view.locator(".route-journey-final")
    if attempts and attempts[-1]["outcome"] == "completed":
        expected_final = f'最终服务商：{attempts[-1]["provider"]} · 响应模型：{attempts[-1]["model"]}'
    elif attempts:
        expected_final = "无成功服务商。"
    else:
        expected_final = "旧记录未保存尝试明细，无法判断路由结果。"
    expect(final).to_have_text(expected_final)
    check_privacy(view.evaluate("element => element.outerHTML"), "路由经过组件")
    if screenshot:
        view.screenshot(path=artifacts / screenshot)
    return view.inner_text().strip()


def history(page, request_id):
    page.goto(f"/?request_id={request_id}#requests")
    return page.locator(f"#requests-body #request-{request_id} + .request-detail-row")


def smoke(page, usage_log):
    errors = browser_errors
    page.set_default_timeout(12000)
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.on("console", lambda msg: errors.append(msg.text) if msg.type == "error" else None)
    page.on("response", lambda res: errors.append(f"HTTP {res.status} {res.url}") if res.status >= 500 else None)
    page.on("requestfailed", lambda request: browser_events.append({
        "type": "request_failed",
        "resource": "local" if urlsplit(request.url).hostname in ("127.0.0.1", "localhost") else "external",
        "error": request.failure or "unknown",
    }))
    expected_calls = []
    details = {}
    for summary, route, screenshot in [
        ("直接成功", [(primary, 200)], "direct.png"),
        ("切换后成功", [(primary, 503), (backup, 200)], "fallback.png"),
        ("全部失败", [(primary, 503), (backup, 429)], "failed-route.png"),
    ]:
        prompt = f"{prompt_marker} {summary}"
        body = {"model": models[primary][0], "messages": [{"role": "user", "content": prompt}], "stream": False}
        provider, code = route[-1]
        upstream_start = len(upstream_requests)
        if code == 200:
            response = send_replay(page, summary, body)
            assert response.status == 200, f"{summary}：重放返回 HTTP {response.status}"
            response_body = response.json()
            assert response_body["choices"][0]["message"]["content"] == f"{reply_marker} {provider}", "回复不符"
            response_validation = "chat completion content matched; content redacted"
        else:
            response = page.request.post("/v1/chat/completions", data=body)
            response_body = response.json()
            assert response.status == code and response_body["error"]["message"] == error_marker, "上游错误不符"
            response_validation = "expected upstream error matched; message redacted"
        expected_calls.extend((name, models[name][1], prompt) for name, _ in route)
        with calls_lock:
            assert calls == expected_calls, f"{summary}：跨上游调用顺序、次数、模型或提示词不符"
        request_id = response.headers.get("x-llm-router-request-id")
        assert request_id and request_id not in details, "响应缺少独立请求 ID"
        record = page.request.get(f"/api/requests/{request_id}").json()["request"]
        assert record["id"] == request_id, "详情与发送请求 ID 不符"
        attempts = details[request_id] = check_record(record, route)
        observed_upstream = upstream_requests[upstream_start:]
        expected_upstream = [
            {"service": name, "method": "POST", "path": "/v1/chat/completions",
             "model": models[name][1], "scenario": summary, "status_code": status}
            for name, status in route
        ]
        assert observed_upstream == expected_upstream, f"{summary}：上游接收记录与实际路由尝试不符"
        route_results.append({
            "scenario": summary,
            "request_id": request_id,
            "gateway_request": "POST /v1/chat/completions",
            "gateway_status_code": response.status,
            "gateway_response_validation": response_validation,
            "gateway_response_model": response_body.get("model", "") if code == 200 else "",
            "gateway_response_redacted": json.loads(sanitize_evidence(json.dumps(response_body, ensure_ascii=False))),
            "upstream_request_indices": list(range(upstream_start, len(upstream_requests))),
            "attempts": [
                {"service": attempt["provider"], "model": attempt["model"],
                 "upstream_model": attempt["upstream_model"],
                 "status_code": attempt["status_code"], "outcome": attempt["outcome"],
                 "reason": attempt.get("reason", ""), "latency_ms": attempt["latency_ms"]}
                for attempt in attempts
            ],
        })
        if code == 200:
            replay = check_view(page.locator("#request-template-replay"), request_id, summary, attempts, screenshot)
        saved = check_view(history(page, request_id), request_id, summary, attempts, screenshot if code != 200 else None)
        if code == 200:
            assert saved == replay, f"{summary}：重放与历史的路由经过不一致"

    check_view(history(page, legacy_id), legacy_id, "未记录", [])
    templates = page.request.get("/dashboard/api/request-templates")
    assert templates.ok, "无法读取已保存模板"
    check_privacy(templates.text(), "已保存模板")
    raw = usage_log.read_text(encoding="utf-8")
    check_privacy(raw, "持久化用量记录")
    records = {item["id"]: item for item in map(json.loads, raw.splitlines())}
    assert not records[legacy_id].get("attempts"), "旧记录不应生成尝试明细"
    for request_id, attempts in details.items():
        assert records[request_id]["attempts"] == attempts, "持久化结果与请求详情不一致"
    assert not errors, f"浏览器出现错误：{errors}"


def smoke_gateway_curl(gateway_url):
    for summary, route in [
        ("直接成功", [(primary, 200)]),
        ("全部失败", [(primary, 503), (backup, 429)]),
    ]:
        body = {"model": models[primary][0], "messages": [{"role": "user", "content": summary}], "stream": False}
        command = [
            "curl", "--noproxy", "*", "--silent", "--show-error", "--max-time", "15",
            "--header", "Content-Type: application/json",
            "--data", json.dumps(body, ensure_ascii=False, separators=(",", ":")),
            "--write-out", r"\n%{http_code}", f"{gateway_url}/v1/chat/completions",
        ]
        upstream_start = len(upstream_requests)
        response = subprocess.run(command, check=True, capture_output=True, text=True)
        response_text, status = response.stdout.rsplit("\n", 1)
        response_body = json.loads(response_text)
        assert int(status) == route[-1][1], f"{summary}：cURL 网关状态码不符"
        if int(status) == 200:
            assert response_body["choices"][0]["message"]["content"] == f"{reply_marker} {primary}", "cURL 回复不符"
        else:
            assert response_body["error"]["message"] == error_marker, "cURL 上游错误不符"
        observed = [(item["service"], item["model"], item["status_code"])
                    for item in upstream_requests[upstream_start:]]
        assert observed == [(name, models[name][1], code) for name, code in route], "cURL 上游顺序、模型或状态不符"
        curl_results.append({
            "scenario": summary,
            "command": shlex.join(command).replace(f"{gateway_url}/v1/chat/completions", '"$GATEWAY_URL/v1/chat/completions"'),
            "gateway_status_code": int(status),
            "gateway_response_redacted": json.loads(sanitize_evidence(json.dumps(response_body, ensure_ascii=False))),
            "upstream_request_indices": list(range(upstream_start, len(upstream_requests))),
        })


atexit.register(write_evidence)
sys.excepthook = record_uncaught_exception
signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
with tempfile.TemporaryDirectory(prefix="route-journey-smoke.") as tmp, ExitStack() as stack:
    root = Path(tmp).resolve()
    binary = root / "llm-router"
    subprocess.run(["go", "build", "-o", binary, "./cmd/llm-router"], check=True)
    providers = []
    env = {"PATH": os.environ["PATH"], "HOME": tmp, "TMPDIR": tmp}
    for name, (alias, upstream) in models.items():
        server = stack.enter_context(HTTPServer(("127.0.0.1", 0), Provider))
        server.provider = name
        threading.Thread(target=server.serve_forever, daemon=True).start()
        stack.callback(server.shutdown)
        key_var = "ROUTE_JOURNEY_" + name.upper().replace("-", "_")
        env[key_var] = keys[name]
        model = {"alias": alias, "model": upstream}
        if name == primary:
            model["fallback_models"] = [models[backup][0]]
        providers.append({"name": name, "base_url": f"http://127.0.0.1:{server.server_port}/v1",
                          "api_key": "${" + key_var + "}", "models": [model]})
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{listener.getsockname()[1]}"
    gateway_url = f"http://{address}"
    config = root / "gateway.yaml"
    config.write_text(json.dumps({"server": {"address": address}, "providers": providers}), encoding="utf-8")
    usage_log = root / "usage-costs.jsonl"
    legacy = {"id": legacy_id, "created_at": datetime.now(timezone.utc).isoformat(), "model": models[primary][0],
              "provider": primary, "status": "completed", "status_code": 200}
    usage_log.write_text(json.dumps(legacy) + "\n", encoding="utf-8")
    gateway = stack.enter_context(subprocess.Popen(
        [binary, "--config", config], cwd=root, env=env, stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT, text=True))
    def read_gateway_log():
        for line in gateway.stdout:
            with gateway_log_lock:
                gateway_log_lines.append(line)
    gateway_log_reader = threading.Thread(target=read_gateway_log, daemon=True)
    gateway_log_reader.start()
    stack.callback(gateway.terminate)
    http = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    for _ in range(100):
        if gateway.poll() is not None:
            sys.exit("网关启动失败")
        try:
            with http.open(gateway_url + "/v1/models", timeout=1):
                break
        except (urllib.error.URLError, TimeoutError):
            time.sleep(0.05)
    else:
        sys.exit("网关未能就绪")
    with sync_playwright() as playwright, playwright.chromium.launch() as browser:
        smoke(browser.new_page(base_url=gateway_url, viewport={"width": 1440, "height": 1050}), usage_log)
    smoke_gateway_curl(gateway_url)
    gateway.terminate()
    gateway.wait(timeout=5)
    gateway_log_reader.join(timeout=1)
    write_evidence()

print("路由经过验收通过：直接成功、切换后成功、全部失败、历史详情、旧记录及持久化。")
for result in curl_results:
    print(f"本地网关 cURL（{result['scenario']}）：{result['command']}")
    print(
        f"HTTP {result['gateway_status_code']}；脱敏响应："
        f"{json.dumps(result['gateway_response_redacted'], ensure_ascii=False, separators=(',', ':'))}"
    )
print(f"脱敏截图：{artifacts / 'direct.png'}、{artifacts / 'fallback.png'}、{artifacts / 'failed-route.png'}")
print(f"脱敏验收记录、服务日志、浏览器事件和退出码：{artifacts}")
PY
status=$?
printf '%s\n' "$status" > "$ROUTE_JOURNEY_ARTIFACT_DIR/exit-code.txt"
exit "$status"
