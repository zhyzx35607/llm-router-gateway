#!/usr/bin/env python3
"""Exercise provider connection checks through the gateway API and dashboard."""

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
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen


SCENARIOS = {
    "connection-check-healthy": ("healthy", "connection-check-model-healthy"),
    "connection-check-unauthorized": ("unauthorized", "connection-check-model-unauthorized"),
    "connection-check-rate-limited": ("rate-limited", "connection-check-model-rate-limited"),
    "connection-check-timeout": ("timeout", "connection-check-model-timeout"),
}
TIMEOUT_SECONDS = 5


def artifact_directory():
    configured = os.environ.get("CONNECTION_CHECK_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="connection-check-smoke-")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def available_ports(count):
    reservations = []
    try:
        for _ in range(count):
            reservation = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            reservation.bind(("127.0.0.1", 0))
            reservations.append(reservation)
        return [reservation.getsockname()[1] for reservation in reservations]
    finally:
        for reservation in reservations:
            reservation.close()


def verify(context, name, condition, detail):
    check = {"name": name, "passed": bool(condition), "detail": str(detail)}
    context["validation"]["checks"].append(check)
    if not condition:
        context["validation"]["status"] = "failed"
        raise AssertionError(f"{name}: {detail}")


def request_json(url, method="GET", timeout=10):
    request = Request(url, method=method, headers={"Accept": "application/json"})
    try:
        with urlopen(request, timeout=timeout) as response:
            return response.status, json.loads(response.read().decode("utf-8"))
    except HTTPError as error:
        body = error.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {url} returned HTTP {error.code}: {body}") from error


def wait_for_gateway(process, base_url, timeout=30):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"Gateway exited early with status {process.returncode}")
        try:
            request_json(f"{base_url}/v1/models", timeout=1)
            return
        except (OSError, URLError, ValueError, RuntimeError) as error:
            last_error = error
            time.sleep(0.1)
    raise TimeoutError(f"Gateway did not become ready: {last_error}")


def make_provider_servers(ports, request_history, history_lock):
    servers = []

    class ProviderHandler(BaseHTTPRequestHandler):
        def do_GET(self):
            with history_lock:
                request_history.append({
                    "provider": self.server.provider_name,
                    "method": self.command,
                    "path": self.path,
                })
            if self.path != "/v1/models":
                self.respond(404, {"error": "not found"})
                return
            if self.server.scenario == "timeout":
                time.sleep(TIMEOUT_SECONDS + 1)
                try:
                    self.respond(200, {"data": [{"id": self.server.model_id}]})
                except (BrokenPipeError, ConnectionResetError):
                    pass
                return
            if self.server.scenario == "unauthorized":
                self.respond(401, {"error": "fixture unauthorized"})
                return
            if self.server.scenario == "rate-limited":
                self.respond(429, {"error": "fixture rate limited"})
                return
            self.respond(200, {"object": "list", "data": [{"id": self.server.model_id}]})

        def respond(self, status, value):
            body = json.dumps(value).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *_args):
            pass

    for name, (scenario, model_id) in SCENARIOS.items():
        server = ThreadingHTTPServer(("127.0.0.1", ports[len(servers)]), ProviderHandler)
        server.daemon_threads = True
        server.provider_name = name
        server.scenario = scenario
        server.model_id = model_id
        servers.append(server)
    return servers


def validate_report(context, report, stage):
    providers = {provider["name"]: provider for provider in report.get("providers", [])}
    verify(context, f"{stage} report contains all providers", set(providers) == set(SCENARIOS), list(providers))
    for name, (scenario, _model_id) in SCENARIOS.items():
        provider = providers[name]
        model = provider["models"][0]
        expected = "healthy" if scenario == "healthy" else "unavailable"
        verify(context, f"{stage} {name} status", provider["status"] == expected, provider["status"])
        verify(context, f"{stage} {name} model status", model["status"] == expected, model["status"])
        if scenario == "unauthorized":
            verify(context, f"{stage} HTTP 401 detail", "401" in provider.get("error", ""), provider.get("error"))
        elif scenario == "rate-limited":
            verify(context, f"{stage} HTTP 429 detail", "429" in provider.get("error", ""), provider.get("error"))
        elif scenario == "timeout":
            detail = provider.get("error", "").lower()
            verify(
                context,
                f"{stage} timeout detail",
                "timeout" in detail or "deadline exceeded" in detail,
                provider.get("error"),
            )


def run_smoke(context, output_dir):
    repo_root = Path(__file__).resolve().parents[1]
    gateway_port, *provider_ports = available_ports(len(SCENARIOS) + 1)
    base_url = f"http://127.0.0.1:{gateway_port}"
    gateway_binary = output_dir / "llm-router"
    config_path = output_dir / "gateway.yaml"
    gateway_log_path = output_dir / "gateway.log"
    context["validation"].update({"gateway_url": base_url, "config_path": str(config_path)})

    build = subprocess.run(
        ["go", "build", "-o", str(gateway_binary), "./cmd/llm-router"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        timeout=180,
    )
    build_output = (build.stdout or "") + (build.stderr or "")
    context["validation"]["build_output"] = build_output
    verify(context, "gateway build", build.returncode == 0, build_output or "go build succeeded")

    config_lines = [f'server:\n  address: "127.0.0.1:{gateway_port}"\n', "providers:"]
    for provider_port, (name, (_scenario, model_id)) in zip(provider_ports, SCENARIOS.items()):
        config_lines.extend([
            f"  - name: {name}",
            f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
            "    models:",
            f"      - alias: {name}-model",
            f"        model: {model_id}",
        ])
    config_path.write_text("\n".join(config_lines) + "\n", encoding="utf-8")

    history_lock = threading.Lock()
    context["request_history"] = []
    servers = make_provider_servers(provider_ports, context["request_history"], history_lock)
    context["providers"] = servers
    for server in servers:
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        context["provider_threads"].append(thread)

    with gateway_log_path.open("w", encoding="utf-8") as log_file:
        context["gateway"] = subprocess.Popen(
            [str(gateway_binary), "--config", str(config_path)],
            cwd=repo_root,
            stdout=log_file,
            stderr=subprocess.STDOUT,
        )
    wait_for_gateway(context["gateway"], base_url)

    status, report = request_json(f"{base_url}/dashboard/api/provider-health/check", method="POST", timeout=15)
    verify(context, "health check POST returns HTTP 200", status == 200, status)
    verify(context, "health check report has timestamp", bool(report.get("checked_at")), report.get("checked_at"))
    validate_report(context, report, "API")
    write_json(output_dir / "health-report.json", report)

    try:
        from playwright.sync_api import expect, sync_playwright
    except ImportError as error:
        raise RuntimeError("Python Playwright is required for the dashboard portion of this smoke") from error

    context["playwright"] = sync_playwright().start()
    context["browser"] = context["playwright"].chromium.launch(headless=True)
    page = context["browser"].new_page(viewport={"width": 1440, "height": 1100}, device_scale_factor=1)
    context["page"] = page
    page_errors = []
    page.on("pageerror", lambda error: page_errors.append(str(error)))
    page.goto(f"{base_url}/#provider-health", wait_until="domcontentloaded", timeout=30000)
    expect(page.locator("#provider-health-list")).to_contain_text("connection-check-healthy", timeout=15000)
    button = page.locator("#refresh-provider-health")
    with page.expect_response(
        lambda response: response.url.endswith("/dashboard/api/provider-health/check")
        and response.request.method == "POST",
        timeout=15000,
    ) as pending:
        button.click(timeout=10000)
    response = pending.value
    verify(context, "dashboard refresh returns HTTP 200", response.status == 200, response.status)
    expect(page.locator("#health-message")).to_have_text("服务商检查完成。", timeout=15000)
    expect(page.locator("#health-provider-count")).to_have_text("4")
    expect(page.locator("#health-healthy-count")).to_have_text("1")
    expect(page.locator("#health-unavailable-count")).to_have_text("3")
    validate_report(context, response.json(), "Dashboard")
    verify(context, "dashboard displays HTTP 401", page.locator("#provider-health-list").inner_text().count("401") > 0, "401 detail rendered")
    verify(context, "dashboard displays HTTP 429", page.locator("#provider-health-list").inner_text().count("429") > 0, "429 detail rendered")
    verify(context, "dashboard displays timeout", "timeout" in page.locator("#provider-health-list").inner_text().lower(), "timeout detail rendered")
    verify(context, "browser has no uncaught page errors", not page_errors, page_errors)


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
        "request_history": [],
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
        context["validation"]["status"] = "passed"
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
                    page.screenshot(path=str(output_dir / "connection-check.png"), full_page=True)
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
                cleanup_errors.append(f"Could not stop {server.provider_name}: {error}")
        for thread in context["provider_threads"]:
            thread.join(timeout=5)
        if cleanup_errors:
            context["validation"]["status"] = "failed"
            failure = (failure + "\n" if failure else "") + "\n".join(cleanup_errors)
            exit_code = 1
        write_json(output_dir / "upstream-requests.json", context["request_history"])
        write_json(output_dir / "validation.json", context["validation"])
        (output_dir / "exit-code.txt").write_text(f"{exit_code}\n", encoding="utf-8")
        failure_path = output_dir / "failure.log"
        if exit_code:
            failure_path.write_text(failure or "Connection check smoke failed.\n", encoding="utf-8")
        elif failure_path.exists():
            failure_path.unlink()

    print(f"Connection check smoke {context['validation']['status']}. Artifacts: {output_dir}")
    if exit_code:
        print(failure or "Connection check smoke failed.", file=sys.stderr)
    return exit_code


if __name__ == "__main__":
    raise SystemExit(main())
