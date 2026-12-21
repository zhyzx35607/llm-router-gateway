#!/usr/bin/env python3
"""使用真实网关和两个回环上游验收控制台试聊；所有回答均为本地演示。"""

import argparse
import base64
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse
from urllib.request import ProxyHandler, build_opener


PROVIDERS = {
    "primary": {"name": "本地演示主上游", "alias": "local-demo-primary", "model": "local-demo-primary-model"},
    "backup": {"name": "本地演示备用上游", "alias": "local-demo-backup", "model": "local-demo-backup-model"},
}
SCENARIOS = {
    "direct": {
        "prompt": "本地演示：请验证主上游正常成功，不调用备用上游。",
        "route": [("primary", 200)],
        "reply": "本地演示：主上游正常返回，未调用备用上游。",
        "status": 200,
    },
    "fallback": {
        "prompt": "本地演示：请验证主上游失败后，由备用上游成功回答。",
        "route": [("primary", 503), ("backup", 200)],
        "reply": "本地演示：主上游失败，备用上游完成回答。",
        "status": 200,
    },
    "all-fail": {
        "prompt": "本地演示：请验证全部上游失败，不应保留上一条模型回答。",
        "route": [("primary", 503), ("backup", 429)],
        "reply": "",
        "status": 429,
    },
}
DIAGNOSTIC_HEADER = "x-gateway-trial-route-details"
STREAM_PREFIX = "本地演示："
DEMO_KEYS = ("local-demo-primary-key", "local-demo-backup-key")
DEMO_TEXTS = tuple(
    text
    for scenario in SCENARIOS.values()
    for text in (scenario["prompt"], scenario["reply"])
    if text
)


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def check(state, name, condition, detail):
    state["checks"].append({"name": name, "passed": bool(condition), "detail": detail})
    if not condition:
        raise AssertionError(name)


def upstream_evidence(state):
    fields = ("sequence", "scenario", "role", "provider", "model", "stream", "status_code", "auth_matches", "duration_ms")
    return [{key: request.get(key) for key in fields} for request in received_requests(state)]


def browser_evidence(state):
    return {
        "console_types": [message["type"] for message in state["console"]],
        "page_error_count": len(state["page_errors"]),
        "browser_requests": [{"method": item["method"], "path": urlparse(item["url"]).path} for item in state["browser_requests"]],
        "browser_responses": [{"method": item["method"], "path": urlparse(item["url"]).path, "status": item["status"]} for item in state["browser_responses"]],
        "blocked_request_count": len(state["blocked_requests"]),
        "request_failure_count": len(state["request_failures"]),
    }


def validation_evidence(state, exit_code):
    scenarios = []
    for result in state["scenarios"]:
        attempts = [
            {key: attempt.get(key) for key in ("attempt", "model", "upstream", "upstream_model", "status_code", "duration_ms", "result")}
            for attempt in result["diagnostic_attempts"]
        ]
        final_attempt = attempts[-1] if attempts else {}
        scenarios.append({
            "scenario": result["scenario"],
            "http_status": result["http_status"],
            "outcome": "success" if result["http_status"] == 200 else "failed",
            "total_elapsed_ms": result["total_elapsed_ms"],
            "final_model": final_attempt.get("model"),
            "final_upstream": final_attempt.get("upstream"),
            "attempts": attempts,
        })
    return {
        "description": "仅连接本机的本地演示，不使用真实服务商或真实密钥；验收 JSON 不保存提示词或回答正文。",
        "status": "passed" if exit_code == 0 else "failed",
        "exit_code": exit_code,
        "gateway_url": state.get("gateway_url"),
        "checks": [{"name": item["name"], "passed": item["passed"]} for item in state["checks"]],
        "scenarios": scenarios,
    }


def redact_demo_text(text):
    for marker in (*DEMO_TEXTS, *DEMO_KEYS):
        text = text.replace(marker, "[本地演示内容已省略]")
    return text


def find_persisted_demo_content(state, evidence):
    serialized = json.dumps(evidence, ensure_ascii=False)
    artifact_text = "\n".join(
        path.read_text(encoding="utf-8", errors="replace")
        for pattern in ("*.json", "*.log")
        for path in state["artifacts"].glob(pattern)
    )
    return [marker for marker in (*DEMO_TEXTS, *DEMO_KEYS) if marker in serialized or marker in artifact_text]


def received_requests(state):
    with state["lock"]:
        return [dict(request) for request in state["received"]]


def make_fixture(role, state):
    provider = PROVIDERS[role]

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self):
            started = time.monotonic()
            try:
                payload = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
            except (ValueError, UnicodeDecodeError):
                payload = {}
            messages = payload.get("messages", []) if isinstance(payload, dict) else []
            prompt = messages[-1].get("content") if messages and isinstance(messages[-1], dict) else None
            scenario_id = next((name for name, item in SCENARIOS.items() if item["prompt"] == prompt), None)
            scenario = SCENARIOS.get(scenario_id, {})
            status = dict(scenario.get("route", [])).get(role, 400)
            auth_matches = self.headers.get("Authorization") == f"Bearer local-demo-{role}-key"
            model = payload.get("model") if isinstance(payload, dict) else None
            streaming = isinstance(payload, dict) and payload.get("stream") is True
            if self.path != "/v1/chat/completions":
                status = 404
            elif not auth_matches:
                status = 401
            elif model != provider["model"] or not streaming:
                status = 400
            with state["lock"]:
                entry = {
                    "sequence": len(state["received"]) + 1,
                    "scenario": scenario_id,
                    "role": role,
                    "provider": provider["name"],
                    "method": self.command,
                    "path": self.path,
                    "model": model,
                    "stream": streaming,
                    "status_code": status,
                    "auth_matches": auth_matches,
                }
                state["received"].append(entry)
                with (state["artifacts"] / "upstream.log").open("a", encoding="utf-8") as output:
                    output.write(json.dumps(entry, ensure_ascii=False) + "\n")
            try:
                if scenario_id and role == "primary":
                    state["arrived"][scenario_id].set()
                    if not state["release"][scenario_id].wait(30):
                        raise TimeoutError("本地演示等待状态验收未释放上游。")
                if status == 200:
                    self.send_response(200)
                    self.send_header("Content-Type", "text/event-stream; charset=utf-8")
                    self.send_header("Cache-Control", "no-cache")
                    self.end_headers()
                    self.send_chunk(STREAM_PREFIX)
                    if not state["finish"][scenario_id].wait(30):
                        raise TimeoutError("本地演示增量回答验收未释放上游。")
                    self.send_chunk(scenario["reply"][len(STREAM_PREFIX):])
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                else:
                    body = json.dumps({"error": {"message": f"本地演示上游返回 HTTP {status}"}}, ensure_ascii=False).encode("utf-8")
                    self.send_response(status)
                    self.send_header("Content-Type", "application/json; charset=utf-8")
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)
            except (BrokenPipeError, ConnectionResetError):
                pass
            except Exception as error:
                with state["lock"]:
                    state["fixture_errors"].append(str(error))
            finally:
                with state["lock"]:
                    entry["duration_ms"] = round((time.monotonic() - started) * 1000)

        def send_chunk(self, content):
            chunk = {
                "id": "local-demo-stream",
                "object": "chat.completion.chunk",
                "model": provider["model"],
                "choices": [{"index": 0, "delta": {"content": content}, "finish_reason": None}],
            }
            self.wfile.write(("data: " + json.dumps(chunk, ensure_ascii=False) + "\n\n").encode("utf-8"))
            self.wfile.flush()

        def log_message(self, *_args):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    server.daemon_threads = True
    return server


def start_gateway(state, runtime):
    binary = runtime / "llm-router"
    with (state["artifacts"] / "build.log").open("w", encoding="utf-8") as output:
        build = subprocess.run(
            ["go", "build", "-o", str(binary), "./cmd/llm-router"],
            cwd=Path(__file__).resolve().parents[1], stdout=output, stderr=subprocess.STDOUT, timeout=180,
        )
    check(state, "构建真实 Go 网关", build.returncode == 0, {"exit_code": build.returncode})
    providers = []
    for role, provider in PROVIDERS.items():
        server = make_fixture(role, state)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        state["servers"].append((server, thread))
        thread.start()
        model = {"alias": provider["alias"], "model": provider["model"]}
        if role == "primary":
            model["fallback_models"] = [PROVIDERS["backup"]["alias"]]
        providers.append({
            "name": provider["name"], "base_url": f"http://127.0.0.1:{server.server_port}/v1",
            "api_key": f"local-demo-{role}-key", "models": [model],
        })
    config_path = runtime / "gateway.yaml"
    write_json(config_path, {"server": {"address": "127.0.0.1:0"}, "providers": providers})
    environment = {**os.environ, "HOME": str(runtime), "TMPDIR": str(runtime),
                   "XDG_CONFIG_HOME": str(runtime), "XDG_CACHE_HOME": str(runtime)}
    log_path = state["artifacts"] / "gateway.log"
    with log_path.open("w", encoding="utf-8") as output:
        state["gateway"] = subprocess.Popen(
            [str(binary), "--config", str(config_path)], cwd=runtime, env=environment,
            stdout=output, stderr=subprocess.STDOUT,
        )
    opener = build_opener(ProxyHandler({}))
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if state["gateway"].poll() is not None:
            raise RuntimeError("真实网关提前退出，请查看 gateway.log。")
        match = re.search(r"正在监听 (127\.0\.0\.1:\d+)", log_path.read_text(encoding="utf-8"))
        if match:
            base_url = "http://" + match.group(1)
            try:
                with opener.open(base_url + "/v1/models", timeout=1) as response:
                    if response.status == 200:
                        state["gateway_url"] = base_url
                        return base_url
            except OSError:
                pass
        time.sleep(0.1)
    raise TimeoutError("真实网关未在 30 秒内就绪，请查看 gateway.log。")


def verify_attempts(state, page, response, scenario_id):
    encoded = response.headers.get(DIAGNOSTIC_HEADER, "")
    check(state, f"{scenario_id} 包含诊断响应头", bool(re.fullmatch(r"[A-Za-z0-9_-]+=*", encoded)), encoded)
    attempts = json.loads(base64.urlsafe_b64decode(encoded + "=" * (-len(encoded) % 4)))
    actual = [request for request in received_requests(state) if request["scenario"] == scenario_id]
    scenario = SCENARIOS[scenario_id]
    expected = scenario["route"]
    check(state, f"{scenario_id} 上游真实接收顺序", [(item["role"], item["status_code"]) for item in actual] == expected, actual)
    details = page.locator("#connection-check-route-details")
    check(state, f"{scenario_id} 显示本次路由详情", details.is_visible(), details.get_attribute("hidden"))
    if details.get_attribute("open") is None:
        details.locator("summary").click()
    rows = page.locator("#connection-check-route-attempts li").all_text_contents()
    check(state, f"{scenario_id} 详情与真实上游次数相等", isinstance(attempts, list) and len(attempts) == len(rows) == len(actual), {"attempts": attempts, "rows": rows})
    for index, (attempt, request, row) in enumerate(zip(attempts, actual, rows), start=1):
        provider = PROVIDERS[request["role"]]
        expected_fields = {
            "attempt": index, "model": provider["alias"], "upstream": request["provider"],
            "upstream_model": request["model"], "status_code": request["status_code"],
        }
        check(state, f"{scenario_id} 第 {index} 次诊断吻合独立接收记录", all(attempt.get(key) == value for key, value in expected_fields.items()), {"diagnostic": attempt, "received": request})
        duration = attempt.get("duration_ms")
        check(state, f"{scenario_id} 第 {index} 次耗时有效", isinstance(duration, (int, float)) and not isinstance(duration, bool) and duration >= 0, duration)
        result = str(attempt.get("result", "")).lower()
        outcomes = {"streaming", "success", "succeeded", "completed", "ok"} if request["status_code"] == 200 else {"failed", "failure", "error"}
        check(state, f"{scenario_id} 第 {index} 次结果吻合真实 HTTP 状态", result in outcomes, result)
        markers = [f"第 {index} 次", provider["alias"], request["provider"], request["model"], f"HTTP {request['status_code']}", "毫秒"]
        rendered_outcome_matches = ("失败" not in row) if request["status_code"] == 200 else ("失败" in row)
        check(state, f"{scenario_id} 第 {index} 次可见详情吻合独立接收记录", all(marker in row for marker in markers) and rendered_outcome_matches, row)
    summary = page.locator("#connection-check-route-summary").inner_text()
    check(state, f"{scenario_id} 路由摘要次数正确", f"{len(actual)} 个上游" in summary, summary)
    return {"received": actual, "diagnostic_attempts": attempts, "rendered_attempts": rows, "route_summary": summary}


def verify_no_key_leaks(state, page):
    response_content = []
    for response in state["captured_responses"]:
        response_content.append(json.dumps(response.headers, ensure_ascii=False))
        response_content.append(response.body().decode("utf-8", errors="replace"))
    dom_text = page.locator("body").inner_text()
    logs = []
    for name in ("gateway.log", "upstream.log", "build.log"):
        path = state["artifacts"] / name
        if path.exists():
            logs.append(path.read_text(encoding="utf-8", errors="replace"))
    browser_events = json.dumps(
        {key: state[key] for key in ("console", "page_errors", "browser_requests", "browser_responses")},
        ensure_ascii=False,
    )
    for role, key in zip(("主上游", "备用上游"), DEMO_KEYS):
        check(state, f"浏览器响应未泄露{role}认证密钥", all(key not in text for text in response_content), len(response_content))
        check(state, f"页面 DOM 未泄露{role}认证密钥", key not in dom_text, dom_text)
        check(state, f"日志与浏览器事件未泄露{role}认证密钥", all(key not in text for text in (*logs, browser_events)), ["gateway.log", "upstream.log", "build.log", "browser-events"])


def run_browser(state, base_url):
    try:
        from playwright.sync_api import expect, sync_playwright
    except ImportError as error:
        raise RuntimeError("请先在当前 Python 环境安装 Playwright；脚本不会下载浏览器。") from error
    state["browser_directory"] = tempfile.TemporaryDirectory(
        prefix="b", dir=state["temporary_root"],
    )
    browser_directory = Path(state["browser_directory"].name).resolve()
    check(state, "浏览器临时目录位于原 TMPDIR 内", browser_directory.is_relative_to(state["temporary_root"]), str(browser_directory))
    previous_cwd = Path.cwd()
    temp_environment = {key: os.environ.get(key) for key in ("TMPDIR", "TMP", "TEMP")}
    try:
        os.chdir(state["temporary_root"])
        browser_directory_path = "."
        for key in temp_environment:
            os.environ[key] = browser_directory_path
        state["playwright"] = sync_playwright().start()
    finally:
        os.chdir(previous_cwd)
        for key, value in temp_environment.items():
            if value is None:
                os.environ.pop(key, None)
            else:
                os.environ[key] = value
    check(state, "Playwright driver 启动后恢复 Python cwd", Path.cwd() == previous_cwd, str(Path.cwd()))
    check(state, "Playwright driver 启动后恢复 TMP 环境变量", all(os.environ.get(key) == value for key, value in temp_environment.items()), temp_environment)
    executable = Path(state["playwright"].chromium.executable_path)
    check(state, "仅复用已安装的 Chromium", executable.is_file(), str(executable))
    browser_environment = {**os.environ, "TMPDIR": browser_directory_path, "TMP": browser_directory_path, "TEMP": browser_directory_path}
    try:
        os.chdir(state["temporary_root"])
        state["browser_context"] = state["playwright"].chromium.launch_persistent_context(
            str(browser_directory), headless=True, executable_path=str(executable), env=browser_environment,
            viewport={"width": 1440, "height": 1100}, device_scale_factor=1,
        )
    finally:
        os.chdir(previous_cwd)
    context = state["browser_context"]

    def guard_request(route):
        parsed = urlparse(route.request.url)
        if parsed.scheme in {"http", "https"} and parsed.netloc == urlparse(base_url).netloc:
            route.continue_()
        else:
            state["blocked_requests"].append(route.request.url)
            route.abort()

    context.route("**/*", guard_request)
    page = context.new_page()
    state["page"] = page
    page.set_default_timeout(15000)
    page.on("pageerror", lambda error: state["page_errors"].append(str(error)))
    page.on("console", lambda message: state["console"].append({"type": message.type, "text": message.text, "location": message.location}))
    page.on("request", lambda request: state["browser_requests"].append({"method": request.method, "url": request.url}))
    page.on("requestfailed", lambda request: state["request_failures"].append({"url": request.url, "failure": request.failure}))
    page.on("response", lambda response: state["browser_responses"].append({"method": response.request.method, "url": response.url, "status": response.status}))
    page.goto(base_url + "/#connection-check", wait_until="domcontentloaded")
    expect(page.locator("#connection-check")).to_be_visible()
    with page.expect_response(lambda response: response.url == base_url + "/v1/models" and response.request.method == "GET") as models_response:
        page.locator("#connection-check-load").click()
    state["captured_responses"].append(models_response.value)
    check(state, "从真实网关读取模型列表", models_response.value.status == 200, models_response.value.status)
    expect(page.locator("#connection-check-model option")).to_have_count(2)
    page.locator("#connection-check-model").select_option(PROVIDERS["primary"]["alias"])
    old_reply = ""
    for scenario_id, scenario in SCENARIOS.items():
        page.locator("#connection-check-message").fill(scenario["prompt"])
        with page.expect_response(lambda response: response.url == base_url + "/v1/chat/completions" and response.request.method == "POST") as chat_response:
            page.locator("#connection-check-send").click()
            check(state, f"{scenario_id} 真实请求到达主上游", state["arrived"][scenario_id].wait(15), scenario_id)
            expect(page.locator("#connection-check-status")).to_contain_text("等待")
            for selector in ("model", "message", "send", "load"):
                expect(page.locator(f"#connection-check-{selector}")).to_be_disabled()
            expect(page.locator("#connection-check-response")).to_have_text("")
            expect(page.locator("#connection-check-route-attempts li")).to_have_count(0)
            expect(page.locator("#connection-check-route-details")).to_be_hidden()
            expect(page.locator("#connection-check-error")).to_be_hidden()
            expect(page.locator("#connection-check-prompt")).to_have_text(scenario["prompt"])
            waiting_status = page.locator("#connection-check-status").inner_text()
            check(state, f"{scenario_id} 等待时清除旧回答与旧路由", not page.locator("#connection-check-response").inner_text(), {"previous_reply": old_reply, "waiting_status": waiting_status})
            page.locator("#connection-check").screenshot(path=str(state["artifacts"] / f"{scenario_id}-waiting.png"))
            state["release"][scenario_id].set()
        response = chat_response.value
        state["captured_responses"].append(response)
        check(state, f"{scenario_id} 网关最终 HTTP 状态", response.status == scenario["status"], response.status)
        request = response.request
        check(state, f"{scenario_id} UI 发送真实流式试聊", request.post_data_json == {"model": PROVIDERS["primary"]["alias"], "messages": [{"role": "user", "content": scenario["prompt"]}], "stream": True} and request.headers.get(DIAGNOSTIC_HEADER.replace("-route-details", "-diagnostics")) == "1", request.post_data_json)
        if scenario["status"] == 200:
            check(state, f"{scenario_id} 返回真实 SSE", "text/event-stream" in response.headers.get("content-type", ""), response.headers.get("content-type"))
            expect(page.locator("#connection-check-response")).to_have_text(STREAM_PREFIX)
            expect(page.locator("#connection-check-send")).to_be_disabled()
            page.locator("#connection-check").screenshot(path=str(state["artifacts"] / f"{scenario_id}-streaming.png"))
            state["finish"][scenario_id].set()
        expect(page.locator("#connection-check-send")).to_be_enabled()
        expect(page.locator("#connection-check-response")).to_have_text(scenario["reply"])
        final_status = page.locator("#connection-check-status").inner_text()
        check(state, f"{scenario_id} 显示本次请求总耗时", re.search(r"本次请求总耗时：\d+ 毫秒（发送至完成或失败）", final_status) is not None, final_status)
        if scenario["status"] == 200:
            expect(page.locator("#connection-check-status")).to_contain_text("完成")
            expect(page.locator("#connection-check-error")).to_be_hidden()
            expect(page.locator("#connection-check-incomplete")).to_be_hidden()
        else:
            expect(page.locator("#connection-check-error")).to_be_visible()
            expect(page.locator("#connection-check-error")).to_contain_text("HTTP 429")
            expect(page.locator("#connection-check-incomplete")).to_be_visible()
            check(state, "全部失败后不显示上次成功回答", bool(old_reply) and page.locator("#connection-check-response").inner_text() == "", {"previous_reply": old_reply, "final_status": final_status})
        result = verify_attempts(state, page, response, scenario_id)
        total_elapsed = re.search(r"本次请求总耗时：(\d+) 毫秒（发送至完成或失败）", final_status)
        result.update({"scenario": scenario_id, "http_status": response.status,
                       "total_elapsed_ms": int(total_elapsed.group(1)) if total_elapsed else None})
        state["scenarios"].append(result)
        page.locator("#connection-check").screenshot(path=str(state["artifacts"] / f"{scenario_id}-final.png"))
        old_reply = scenario["reply"]
        print(f"本地演示验收通过：{scenario_id}", flush=True)
    journal = received_requests(state)
    expected_order = [(name, role, status) for name, scenario in SCENARIOS.items() for role, status in scenario["route"]]
    check(state, "全部上游接收记录精确为三路径五次请求", [(item["scenario"], item["role"], item["status_code"]) for item in journal] == expected_order, journal)
    check(state, "每次真实上游请求使用正确认证与 SSE", all(item["auth_matches"] and item["stream"] and item["path"] == "/v1/chat/completions" for item in journal), journal)
    check(state, "浏览器仅提交三次试聊", len([item for item in state["browser_requests"] if item["method"] == "POST" and item["url"] == base_url + "/v1/chat/completions"]) == 3, state["browser_requests"])
    errors = [item for item in state["console"] if item["type"] == "error" and not re.fullmatch(r"Failed to load resource: the server responded with a status of 429 \(Too Many Requests\)", item["text"])]
    bad_responses = [item for item in state["browser_responses"] if item["status"] >= 400 and not (item["status"] == 429 and item["method"] == "POST" and item["url"] == base_url + "/v1/chat/completions")]
    for name, entries in (("页面脚本异常", state["page_errors"]), ("非预期浏览器错误", errors), ("非预期 HTTP 错误", bad_responses), ("非网关或非回环网络请求", state["blocked_requests"]), ("浏览器网络失败", state["request_failures"]), ("本地演示上游异常", state["fixture_errors"])):
        check(state, name, not entries, entries)
    verify_no_key_leaks(state, page)


def main():
    parser = argparse.ArgumentParser(description="使用真实本机网关和浏览器验收三条本地演示试聊路径。")
    parser.add_argument("--output-dir", type=Path, help="保存日志、JSON 和截图的目录；默认在临时目录下新建。")
    arguments = parser.parse_args()
    temporary_root = Path(os.environ.get("TMPDIR", tempfile.gettempdir())).resolve()
    temporary_root.mkdir(parents=True, exist_ok=True)
    artifacts = arguments.output_dir.expanduser().resolve() if arguments.output_dir else Path(
        tempfile.mkdtemp(prefix="router-playground-artifacts-", dir=temporary_root)
    )
    artifacts.mkdir(parents=True, exist_ok=True)
    runtime_directory = tempfile.TemporaryDirectory(prefix="router-playground-runtime-", dir=temporary_root)
    runtime = Path(runtime_directory.name)
    state = {
        "artifacts": artifacts, "temporary_root": temporary_root, "checks": [], "scenarios": [], "received": [], "lock": threading.Lock(),
        "servers": [], "fixture_errors": [], "console": [], "page_errors": [], "browser_requests": [],
        "browser_responses": [], "captured_responses": [], "blocked_requests": [], "request_failures": [],
        "arrived": {name: threading.Event() for name in SCENARIOS},
        "release": {name: threading.Event() for name in SCENARIOS},
        "finish": {name: threading.Event() for name in SCENARIOS},
    }
    exit_code = 1
    cleanup_errors = []
    browser_directory_path = None
    previous_handlers = {}

    def interrupted(signum, _frame):
        raise SystemExit(128 + signum)

    print(f"本地演示验收产物：{artifacts}", flush=True)
    try:
        for signum in (signal.SIGINT, signal.SIGTERM):
            previous_handlers[signum] = signal.signal(signum, interrupted)
        run_browser(state, start_gateway(state, runtime))
        exit_code = 0
    except (Exception, KeyboardInterrupt, SystemExit) as error:
        if isinstance(error, SystemExit) and isinstance(error.code, int):
            exit_code = error.code
        elif isinstance(error, KeyboardInterrupt):
            exit_code = 130
        (artifacts / "failure.log").write_text(f"本地演示验收失败；异常类型：{type(error).__name__}\n", encoding="utf-8")
        print(f"本地演示验收失败；异常类型：{type(error).__name__}", file=sys.stderr, flush=True)
        if state.get("page"):
            try:
                state["page"].screenshot(path=str(artifacts / "failure.png"), full_page=True, timeout=5000)
            except Exception as capture_error:
                cleanup_errors.append(f"失败截图未保存：{capture_error}")
    finally:
        for events in (state["release"], state["finish"]):
            for event in events.values():
                event.set()
        for key in ("browser_context", "playwright"):
            if state.get(key):
                try:
                    state[key].close() if key == "browser_context" else state[key].stop()
                except Exception as error:
                    cleanup_errors.append(f"关闭 {key} 失败：{error}")
        if state.get("browser_directory"):
            browser_directory_path = Path(state["browser_directory"].name)
            try:
                state["browser_directory"].cleanup()
            except OSError as error:
                cleanup_errors.append(f"清除浏览器临时目录失败：{error}")
        gateway = state.get("gateway")
        if gateway and gateway.poll() is None:
            gateway.terminate()
            try:
                gateway.wait(timeout=10)
            except subprocess.TimeoutExpired:
                gateway.kill()
                gateway.wait(timeout=5)
        for server, thread in state["servers"]:
            server.shutdown()
            server.server_close()
            thread.join(timeout=5)
            if thread.is_alive():
                cleanup_errors.append("本地演示上游服务线程仍在运行。")
        try:
            runtime_directory.cleanup()
        except OSError as error:
            cleanup_errors.append(f"清除临时运行状态失败：{error}")
        if runtime.exists():
            cleanup_errors.append("临时网关运行目录仍然存在。")
        for signum, previous in previous_handlers.items():
            signal.signal(signum, previous)
        if cleanup_errors:
            exit_code = exit_code or 1
        for log_path in artifacts.glob("*.log"):
            log_path.write_text(redact_demo_text(log_path.read_text(encoding="utf-8", errors="replace")), encoding="utf-8")
        evidence = {"browser_events": browser_evidence(state), "upstream_requests": upstream_evidence(state)}
        leaked_markers = find_persisted_demo_content(state, evidence)
        state["checks"].append({"name": "持久化验收产物与文本日志不含提示词、回答或密钥", "passed": not leaked_markers})
        if leaked_markers:
            exit_code = exit_code or 1
        evidence["validation"] = validation_evidence(state, exit_code)
        write_json(artifacts / "upstream-requests.json", evidence["upstream_requests"])
        write_json(artifacts / "browser-events.json", evidence["browser_events"])
        write_json(artifacts / "validation.json", evidence["validation"])
        write_json(artifacts / "cleanup.json", {"temporary_root": str(temporary_root), "runtime_directory": str(runtime), "runtime_removed": not runtime.exists(), "browser_directory": str(browser_directory_path) if browser_directory_path else None, "browser_removed": browser_directory_path is None or not browser_directory_path.exists(), "gateway_stopped": gateway is None or gateway.poll() is not None, "fixture_threads_stopped": all(not thread.is_alive() for _server, thread in state["servers"]), "errors": cleanup_errors})
        (artifacts / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        print(f"本地演示验收退出码：{exit_code}；日志、JSON 与截图：{artifacts}", flush=True)
    return exit_code


if __name__ == "__main__":
    sys.exit(main())
