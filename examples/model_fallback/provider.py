#!/usr/bin/env python3
"""本地 OpenAI 兼容演示上游，可按提示词模拟服务异常。"""

import argparse
from http.server import BaseHTTPRequestHandler, HTTPServer
import json


def make_handler(name, fail_if):
    class DemoProvider(BaseHTTPRequestHandler):
        def do_POST(self):
            if self.path != "/v1/chat/completions":
                self.send_error(404)
                return

            length = int(self.headers.get("Content-Length", "0"))
            request = json.loads(self.rfile.read(length))
            prompt = " ".join(
                message.get("content", "")
                for message in request.get("messages", [])
                if isinstance(message.get("content", ""), str)
            )
            if fail_if and fail_if in prompt:
                self._json(503, {"error": {"message": "演示上游暂时不可用"}})
                return

            model = request.get("model", "unknown")
            self._json(200, {
                "id": "demo-completion",
                "object": "chat.completion",
                "choices": [{
                    "index": 0,
                    "message": {"role": "assistant", "content": f"{name} 已处理模型 {model}"},
                    "finish_reason": "stop",
                }],
                "usage": {"prompt_tokens": 8, "completion_tokens": 6, "total_tokens": 14},
            })

        def _json(self, status, payload):
            body = json.dumps(payload, ensure_ascii=False).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *_args):
            return

    return DemoProvider


def main():
    parser = argparse.ArgumentParser(description="本地 OpenAI 兼容模型演示上游")
    parser.add_argument("--name", required=True, help="成功响应中的服务名称")
    parser.add_argument("--port", type=int, required=True, help="监听端口")
    parser.add_argument("--fail-if", default="", help="消息包含此文本时返回 HTTP 503")
    args = parser.parse_args()
    server = HTTPServer(("127.0.0.1", args.port), make_handler(args.name, args.fail_if))
    print(f"{args.name} 演示上游正在监听 http://127.0.0.1:{args.port}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
