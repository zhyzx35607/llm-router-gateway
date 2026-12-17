#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/usage-csv-smoke.XXXXXX")"
trap 'rm -rf "$tmp_dir"' EXIT

cd "$repo_root"
python3 - "$tmp_dir" <<'PY'
import csv
import datetime
import http.server
import io
import json
import math
import os
import pathlib
import signal
import socket
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request


temp_dir = pathlib.Path(sys.argv[1])


class FixtureProvider(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        if request.get("model") != "fixture-model":
            self.send_error(400, "unexpected fixture model")
            return
        response = {
            "choices": [{"message": {"role": "assistant", "content": "USAGE_CSV_SMOKE_REPLY"}, "finish_reason": "stop"}],
            "usage": {
                "prompt_tokens": 100,
                "completion_tokens": 20,
                "total_tokens": 120,
                "prompt_tokens_details": {"cached_tokens": 10},
            },
        }
        encoded = json.dumps(response).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def log_message(self, *_args):
        pass


def unused_port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def http_request(base_url, path, body=None, method="GET"):
    encoded = None if body is None else json.dumps(body).encode()
    headers = {"Accept": "application/json"}
    if encoded is not None:
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(base_url + path, data=encoded, method=method, headers=headers)
    try:
        response = urllib.request.urlopen(request, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        return response.status, response.headers, response.read()


def wait_for_gateway(process, base_url, log_path, timeout=60):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            break
        try:
            status, _headers, _body = http_request(base_url, "/v1/models")
            if status == 200:
                return True, None
            last_error = f"HTTP {status}"
        except (OSError, urllib.error.URLError) as error:
            last_error = str(error)
        time.sleep(0.1)
    log = log_path.read_text(encoding="utf-8") if log_path.exists() else ""
    return False, f"gateway did not become ready: {last_error}; log={log.strip() or '<empty>'}"


def stop_gateway(process):
    if process is None or process.poll() is not None:
        return
    try:
        os.killpg(process.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        process.wait(timeout=5)


provider = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FixtureProvider)
provider_port = provider.server_address[1]
provider_thread = threading.Thread(target=provider.serve_forever, daemon=True)
provider_thread.start()

gateway = None
try:
    config_path = temp_dir / "config.yaml"
    usage_path = temp_dir / "usage-costs.json"
    gateway_log_path = temp_dir / "gateway.log"
    gateway_ready = False
    for attempt_number in range(5):
        gateway_port = unused_port()
        config_path.write_text(
            "\n".join(
                [
                    "server:",
                    f'  address: "127.0.0.1:{gateway_port}"',
                    f"usage_costs: {json.dumps(str(usage_path))}",
                    "providers:",
                    "  - name: usage-csv-fixture-provider",
                    f'    base_url: "http://127.0.0.1:{provider_port}/v1"',
                    "    models:",
                    "      - alias: usage-csv-model",
                    "        model: fixture-model",
                    "        input_cost_per_1k_tokens: 0.001",
                    "        output_cost_per_1k_tokens: 0.002",
                    "        cached_input_cost_per_1k_tokens: 0.0002",
                    "",
                ]
            ),
            encoding="utf-8",
        )
        with gateway_log_path.open("w", encoding="utf-8") as gateway_log:
            gateway = subprocess.Popen(
                ["go", "run", "./cmd/llm-router", "--config", str(config_path)],
                stdout=gateway_log,
                stderr=subprocess.STDOUT,
                start_new_session=True,
            )
        base_url = f"http://127.0.0.1:{gateway_port}"
        gateway_ready, readiness_error = wait_for_gateway(gateway, base_url, gateway_log_path)
        if gateway_ready:
            break
        log_contents = gateway_log_path.read_text(encoding="utf-8").lower()
        stop_gateway(gateway)
        gateway = None
        if "address already in use" in log_contents and attempt_number < 4:
            continue
        raise AssertionError(readiness_error)
    assert gateway_ready, "local gateway did not become ready"

    for marker in ("USAGE_CSV_SMOKE_FIRST", "USAGE_CSV_SMOKE_SECOND"):
        status, _headers, body = http_request(
            base_url,
            "/v1/chat/completions",
            {"model": "usage-csv-model", "messages": [{"role": "user", "content": marker}]},
            "POST",
        )
        assert status == 200, (marker, status, body.decode(errors="replace"))
        response = json.loads(body)
        assert response["choices"][0]["message"]["content"] == "USAGE_CSV_SMOKE_REPLY", response
        assert response["usage"]["total_tokens"] == 120, response

    today = datetime.datetime.now(datetime.timezone.utc).date()
    start_date = today - datetime.timedelta(days=1)
    end_date = today + datetime.timedelta(days=1)
    command = [
        "go",
        "run",
        "./cmd/llm-router",
        "usage-csv",
        "--config",
        str(config_path),
        "--from",
        start_date.isoformat(),
        "--to",
        end_date.isoformat(),
    ]
    export = subprocess.run(command, check=True, capture_output=True, text=True)
    rows = list(csv.DictReader(io.StringIO(export.stdout, newline="")))
    expected_header = ["日期", "服务商", "模型", "请求数", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用（USD）", "已知费用小计（USD）", "用量未知请求", "价格未配置请求"]
    reader = csv.reader(io.StringIO(export.stdout, newline=""))
    header = next(reader)
    assert header == expected_header, header
    assert rows, f"usage CSV contains no data rows: {export.stdout!r}"
    assert all(row["服务商"] == "usage-csv-fixture-provider" and row["模型"] == "usage-csv-model" for row in rows), rows
    assert all(start_date.isoformat() <= row["日期"] <= end_date.isoformat() for row in rows), rows
    assert sum(int(row["请求数"]) for row in rows) == 2, rows
    assert sum(int(row["输入令牌"]) for row in rows) == 200, rows
    assert sum(int(row["输出令牌"]) for row in rows) == 40, rows
    assert sum(int(row["缓存输入令牌"]) for row in rows) == 20, rows
    assert math.isclose(sum(float(row["估算费用（USD）"]) for row in rows), 0.000264, abs_tol=1e-12), rows
    assert math.isclose(sum(float(row["已知费用小计（USD）"]) for row in rows), 0.000264, abs_tol=1e-12), rows
    assert sum(int(row["用量未知请求"]) for row in rows) == 0, rows
    assert sum(int(row["价格未配置请求"]) for row in rows) == 0, rows

    empty = subprocess.run(
        [
            "go",
            "run",
            "./cmd/llm-router",
            "usage-csv",
            "--config",
            str(config_path),
            "--from",
            "2000-01-01",
            "--to",
            "2000-01-01",
        ],
        check=True,
        capture_output=True,
        text=True,
    )
    empty_rows = list(csv.reader(io.StringIO(empty.stdout, newline="")))
    assert empty_rows == [expected_header], empty_rows
    assert "所选日期范围内没有匹配的用量记录" in empty.stderr, empty.stderr
    print("usage-csv smoke passed: 2 real chats exported with correct daily totals and date filtering")
finally:
    stop_gateway(gateway)
    provider.shutdown()
    provider.server_close()
    provider_thread.join(timeout=5)
PY
