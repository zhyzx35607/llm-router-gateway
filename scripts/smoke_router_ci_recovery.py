#!/usr/bin/env python3
"""Exercise a real router chat request against a controlled local upstream."""

import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import URLError
from urllib.request import ProxyHandler, Request, build_opener


PROVIDER = "router-ci-recovery-provider"
MODEL_ALIAS = "router-ci-recovery-model"
UPSTREAM_MODEL = "router-ci-recovery-upstream-model"
CHAT_PATH = "/v1/chat/completions"
RESPONSE_CONTENT = "controlled upstream response"


class SmokeFailure(RuntimeError):
    pass


def require(condition, message):
    if not condition:
        raise SmokeFailure(message)


def available_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as reservation:
        reservation.bind(("127.0.0.1", 0))
        return reservation.getsockname()[1]


def make_upstream(requests, requests_lock):
    class UpstreamHandler(BaseHTTPRequestHandler):
        def do_POST(self):
            if self.path != CHAT_PATH:
                self.send_error(404)
                return
            try:
                body_length = int(self.headers.get("Content-Length", "0"))
                body = json.loads(self.rfile.read(body_length).decode("utf-8"))
            except (ValueError, UnicodeDecodeError, json.JSONDecodeError):
                self.send_error(400)
                return

            with requests_lock:
                requests.append(body)

            response_body = json.dumps(
                {
                    "id": "router-ci-recovery-response",
                    "object": "chat.completion",
                    "choices": [
                        {
                            "index": 0,
                            "message": {"role": "assistant", "content": RESPONSE_CONTENT},
                            "finish_reason": "stop",
                        }
                    ],
                }
            ).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(response_body)))
            self.end_headers()
            self.wfile.write(response_body)

        def log_message(self, format_string, *args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", 0), UpstreamHandler)
    server.daemon_threads = True
    return server


def request_json(opener, url, payload=None, timeout=2):
    data = None
    headers = {}
    if payload is not None:
        data = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"
    request = Request(url, data=data, headers=headers)
    with opener.open(request, timeout=timeout) as response:
        return response.status, json.loads(response.read().decode("utf-8"))


def wait_for_gateway(process, gateway_url, opener, timeout=20):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise SmokeFailure("router exited before becoming ready")
        try:
            status, response = request_json(opener, f"{gateway_url}/v1/models", timeout=1)
            if status == 200 and response.get("object") == "list":
                return response
        except (OSError, URLError, ValueError):
            time.sleep(0.1)
    raise SmokeFailure("router did not become ready")


def stop_process(process):
    if process is None or process.poll() is not None:
        return
    process.terminate()
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait(timeout=5)


def run_smoke():
    repo_root = Path(__file__).resolve().parents[1]
    opener = build_opener(ProxyHandler({}))
    temporary_directory = tempfile.TemporaryDirectory(prefix="router-ci-recovery-")
    temp_path = Path(temporary_directory.name)
    gateway_process = None
    upstream = None
    upstream_thread = None
    try:
        router_binary = temp_path / "llm-router"
        build = subprocess.run(
            ["go", "build", "-o", str(router_binary), "./cmd/llm-router"],
            cwd=repo_root,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        require(build.returncode == 0, "router build failed")

        upstream_requests = []
        requests_lock = threading.Lock()
        upstream = make_upstream(upstream_requests, requests_lock)
        upstream_thread = threading.Thread(target=upstream.serve_forever, daemon=True)
        upstream_thread.start()
        upstream_url = f"http://127.0.0.1:{upstream.server_port}/v1"

        gateway_port = available_port()
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        config_path = temp_path / "config.yaml"
        config_path.write_text(
            f"""server:
  address: 127.0.0.1:{gateway_port}
providers:
  - name: {PROVIDER}
    base_url: {upstream_url}
    models:
      - alias: {MODEL_ALIAS}
        model: {UPSTREAM_MODEL}
""",
            encoding="utf-8",
        )

        gateway_env = {
            "PATH": os.environ.get("PATH", os.defpath),
            "HOME": str(temp_path),
            "TMPDIR": str(temp_path),
        }
        gateway_log_path = temp_path / "router.log"
        with gateway_log_path.open("wb") as gateway_log:
            gateway_process = subprocess.Popen(
                [str(router_binary), "--config", str(config_path)],
                cwd=temp_path,
                env=gateway_env,
                stdout=gateway_log,
                stderr=subprocess.STDOUT,
            )

        models_response = wait_for_gateway(gateway_process, gateway_url, opener)
        models = models_response.get("data", [])
        require(
            len(models) == 1 and models[0].get("id") == MODEL_ALIAS,
            "router readiness returned an unexpected model list",
        )

        messages = [
            {"role": "system", "content": "Keep the response concise."},
            {"role": "user", "content": "Return the fixed smoke response."},
        ]
        chat_request = {
            "model": MODEL_ALIAS,
            "messages": messages,
            "temperature": 0.37,
            "top_p": 0.81,
            "max_tokens": 47,
            "stream": False,
        }
        status, chat_response = request_json(
            opener, f"{gateway_url}{CHAT_PATH}", payload=chat_request, timeout=10
        )
        require(status == 200, "router chat request did not return HTTP 200")
        choices = chat_response.get("choices", [])
        require(
            len(choices) == 1
            and choices[0].get("message", {}).get("content") == RESPONSE_CONTENT,
            "router did not return the controlled upstream content",
        )

        with requests_lock:
            captured_requests = list(upstream_requests)
        require(len(captured_requests) == 1, "upstream did not receive exactly one chat request")
        forwarded = captured_requests[0]
        require(forwarded.get("model") == UPSTREAM_MODEL, "router did not map the model alias")
        require(forwarded.get("messages") == messages, "router changed the chat messages")
        require(
            forwarded.get("temperature") == 0.37
            and forwarded.get("top_p") == 0.81
            and forwarded.get("max_tokens") == 47
            and forwarded.get("stream") is False,
            "router did not preserve the generation parameters",
        )

        print("Router CI recovery smoke passed: real chat request mapped and returned successfully.")
    finally:
        stop_process(gateway_process)
        if upstream is not None:
            upstream.shutdown()
            upstream.server_close()
        if upstream_thread is not None:
            upstream_thread.join(timeout=5)
        temporary_directory.cleanup()


def main():
    try:
        run_smoke()
    except Exception as error:
        print(f"Router CI recovery smoke failed ({type(error).__name__}).", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
