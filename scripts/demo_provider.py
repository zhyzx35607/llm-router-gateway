#!/usr/bin/env python3
"""Small OpenAI-compatible provider used by the local routing demo."""

import argparse
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import time


def make_handler(name, latency_ms, echo_prompt):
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
            prompt = ""
            if echo_prompt:
                messages = request.get("messages", [])
                if messages:
                    prompt = messages[-1].get("content", "")
                answer = f"{name} echo:\n{prompt}"
            else:
                answer = f"{name} served {request.get('model', 'unknown model')}"
            response = {
                "id": "demo-completion",
                "object": "chat.completion",
                "choices": [
                    {
                        "index": 0,
                        "message": {
                            "role": "assistant",
                            "content": answer,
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
            if request.get("stream"):
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Cache-Control", "no-cache")
                self.end_headers()
                content = response["choices"][0]["message"]["content"]
                chunks = [
                    {"choices": [{"delta": {"content": content}}]},
                    {"choices": [], "usage": response["usage"]},
                ]
                for chunk in chunks:
                    self.wfile.write(f"data: {json.dumps(chunk)}\n\n".encode())
                    self.wfile.flush()
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()
                return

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
    parser.add_argument("--echo-prompt", action="store_true", help="echo the last user prompt in the completion")
    args = parser.parse_args()
    HTTPServer(("127.0.0.1", args.port), make_handler(args.name, args.latency_ms, args.echo_prompt)).serve_forever()


if __name__ == "__main__":
    main()
