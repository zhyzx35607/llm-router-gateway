#!/usr/bin/env python3
"""Small deterministic OpenAI-compatible upstream for request-playground smoke runs."""

import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json


SUCCESS_MODEL_ID = "request-playground-fixture-model"
REJECTION_MODEL_ID = "request-playground-fixture-rejection-model"
INTERRUPTION_MODEL_ID = "request-playground-fixture-interruption-model"
SUCCESS_RESPONSE = "Local fixture completed the streaming request."
INTERRUPTED_RESPONSE = "Local fixture returned a partial response."


def json_response(handler, status, payload):
    body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    handler.send_response(status)
    handler.send_header("Content-Type", "application/json; charset=utf-8")
    handler.send_header("Content-Length", str(len(body)))
    handler.end_headers()
    handler.wfile.write(body)


def completion_text(request):
    messages = request.get("messages", [])
    if isinstance(messages, list):
        for message in reversed(messages):
            if isinstance(message, dict) and message.get("role") == "user":
                content = message.get("content")
                if isinstance(content, str) and content:
                    return f"本地请求调试夹具已收到：{content}"
                break
    return "本地请求调试夹具已收到请求。"


class FixtureHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_GET(self):
        if self.path == "/health":
            json_response(self, 200, {"status": "ok"})
            return
        if self.path == "/v1/models":
            json_response(self, 200, {
                "object": "list",
                "data": [
                    {"id": SUCCESS_MODEL_ID, "object": "model"},
                    {"id": REJECTION_MODEL_ID, "object": "model"},
                    {"id": INTERRUPTION_MODEL_ID, "object": "model"},
                ],
            })
            return
        self.send_error(404)

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return

        try:
            content_length = int(self.headers.get("Content-Length", "0"))
            request = json.loads(self.rfile.read(content_length).decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError, ValueError):
            json_response(self, 400, {"error": {"message": "expected a JSON request body"}})
            return
        if not isinstance(request, dict):
            json_response(self, 400, {"error": {"message": "expected a JSON object"}})
            return

        model_id = request.get("model", SUCCESS_MODEL_ID)
        if model_id == REJECTION_MODEL_ID:
            json_response(self, 503, {"error": {"message": "local fixture rejected the request"}})
            return

        if model_id == SUCCESS_MODEL_ID:
            answer = SUCCESS_RESPONSE
        elif model_id == INTERRUPTION_MODEL_ID:
            answer = INTERRUPTED_RESPONSE
        else:
            answer = completion_text(request)
        if request.get("stream") is True:
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Connection", "close")
            self.end_headers()
            chunks = [
                {
                    "id": "request-playground-fixture-completion",
                    "object": "chat.completion.chunk",
                    "model": model_id,
                    "choices": [{
                        "index": 0,
                        "delta": {"role": "assistant", "content": answer},
                        "finish_reason": None,
                    }],
                },
            ]
            if model_id != INTERRUPTION_MODEL_ID:
                chunks.append({
                    "id": "request-playground-fixture-completion",
                    "object": "chat.completion.chunk",
                    "model": model_id,
                    "choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}],
                    "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
                })
            try:
                for chunk in chunks:
                    event = f"data: {json.dumps(chunk, ensure_ascii=False)}\n\n".encode("utf-8")
                    self.wfile.write(event)
                    self.wfile.flush()
                if model_id != INTERRUPTION_MODEL_ID:
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
            except (BrokenPipeError, ConnectionResetError):
                return
            return

        json_response(self, 200, {
            "id": "request-playground-fixture-completion",
            "object": "chat.completion",
            "model": model_id,
            "choices": [{
                "index": 0,
                "message": {"role": "assistant", "content": answer},
                "finish_reason": "stop",
            }],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
        })

    def log_message(self, *_args):
        return


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, required=True)
    args = parser.parse_args()
    ThreadingHTTPServer((args.host, args.port), FixtureHandler).serve_forever()


if __name__ == "__main__":
    main()
