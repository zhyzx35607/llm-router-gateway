#!/usr/bin/env python3
"""Small OpenAI-compatible provider used by the local routing demo."""

import argparse
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import time


def make_handler(name, latency_ms):
    class DemoProvider(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path == "/health":
                body = b"ok"
                self.send_response(200)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if self.path == "/v1/models":
                time.sleep(latency_ms / 1000)
                body = json.dumps({
                    "object": "list",
                    "data": [
                        {"id": "demo-budget-model", "object": "model", "capabilities": {"text": True, "vision": False, "tools": False}},
                        {"id": "demo-vision-tools-model", "object": "model", "capabilities": {"text": True, "vision": True, "tools": True}},
                    ],
                }).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            else:
                self.send_error(404)
                return

        def do_POST(self):
            if self.path != "/v1/chat/completions":
                self.send_error(404)
                return

            length = int(self.headers.get("Content-Length", "0"))
            request = json.loads(self.rfile.read(length))
            time.sleep(latency_ms / 1000)
            response = {
                "id": "demo-completion",
                "object": "chat.completion",
                "choices": [
                    {
                        "index": 0,
                        "message": {
                            "role": "assistant",
                            "content": f"{name} served {request.get('model', 'unknown model')}",
                        },
                        "finish_reason": "stop",
                    }
                ],
                "usage": {
                    "prompt_tokens": 18,
                    "completion_tokens": 7,
                    "total_tokens": 25,
                },
            }
            body = json.dumps(response).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *_args):
            return

    return DemoProvider


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--name", required=True)
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--latency-ms", type=int, default=0)
    args = parser.parse_args()
    HTTPServer(("127.0.0.1", args.port), make_handler(args.name, args.latency_ms)).serve_forever()


if __name__ == "__main__":
    main()
