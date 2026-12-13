#!/usr/bin/env python3

import json
import shutil
import socket
import subprocess
import tempfile
import threading
import time
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.error import URLError
from urllib.request import Request, urlopen


REPO_ROOT = Path(__file__).resolve().parents[1]
SCENARIOS = {
    "quick-first-slower-stream": {
        "first_delay": 0.15,
        "next_delay": 0.55,
        "chunks": ["首字很快到达，", "但后续生成会", "稍慢一些。"],
    },
    "slow-first-fast-stream": {
        "first_delay": 0.80,
        "next_delay": 0.08,
        "chunks": ["首字稍晚到达，", "但后续生成很快", "完成。"],
    },
}


class LocalUpstreamHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/v1/models":
            self.send_error(404)
            return
        self._write_json({"object": "list", "data": [{"id": model} for model in SCENARIOS]})

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        try:
            request = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        except (ValueError, json.JSONDecodeError):
            self.send_error(400, "invalid JSON")
            return
        model = request.get("model")
        scenario = SCENARIOS.get(model)
        if scenario is None:
            self.send_error(404, "unknown model")
            return
        if request.get("stream") is not True:
            self.send_error(400, "stream must be true")
            return

        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream; charset=utf-8")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Connection", "close")
        self.end_headers()

        stream_body = bytearray()

        def write_event(event):
            self.wfile.write(event)
            self.wfile.flush()
            stream_body.extend(event)

        write_event(b": keep-alive\n\n")
        for delta in ({"role": "assistant"}, {"content": ""}):
            heartbeat = {"choices": [{"index": 0, "delta": delta, "finish_reason": None}]}
            write_event(encode_sse_event(heartbeat))
        for index, content in enumerate(scenario["chunks"]):
            time.sleep(scenario["first_delay"] if index == 0 else scenario["next_delay"])
            chunk = {
                "choices": [{"index": 0, "delta": {"content": content}, "finish_reason": None}]
            }
            write_event(encode_sse_event(chunk))
        write_event(b"data: [DONE]\n\n")
        with self.server.stream_lock:
            self.server.stream_bodies[model] = bytes(stream_body)

    def _write_json(self, payload):
        body = json.dumps(payload).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        return


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def encode_sse_event(payload):
    return ("data: " + json.dumps(payload, ensure_ascii=False, separators=(",", ":")) + "\n\n").encode()


def write_config(config_path, gateway_port, upstream_port):
    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"
usage_costs: {json.dumps(str(config_path.with_name("usage-costs.json")))}
providers:
  - name: local-stream-demo
    base_url: "http://127.0.0.1:{upstream_port}/v1"
    api_key: ""
    models:
      - alias: quick-first-slower-stream
        model: quick-first-slower-stream
      - alias: slow-first-fast-stream
        model: slow-first-fast-stream
''',
        encoding="utf-8",
    )


def wait_for_gateway(base_url, process):
    health_url = base_url + "/api/requests?range=all"
    for _ in range(100):
        if process.poll() is not None:
            raise RuntimeError("网关进程已退出，请检查 Go 构建和启动输出。")
        try:
            with urlopen(health_url, timeout=0.5) as response:
                if response.status == 200:
                    return
        except (OSError, URLError):
            time.sleep(0.1)
    raise RuntimeError("等待网关启动超时；请检查端口是否被占用。")


def parse_sse_content(body, model_id):
    try:
        lines = body.decode("utf-8").splitlines()
    except UnicodeDecodeError as error:
        raise RuntimeError(f"{model_id} 的流式响应不是有效 UTF-8。") from error

    content = []
    done = False
    for line in lines:
        if not line.startswith("data:"):
            continue
        data = line[len("data:"):].strip()
        if data == "[DONE]":
            done = True
            continue
        try:
            chunk = json.loads(data)
        except json.JSONDecodeError as error:
            raise RuntimeError(f"{model_id} 的流式响应包含无效 SSE JSON。") from error
        for choice in chunk.get("choices", []):
            text = choice.get("delta", {}).get("content")
            if isinstance(text, str):
                content.append(text)
    if not done:
        raise RuntimeError(f"{model_id} 的流式响应缺少 [DONE] 结束标记。")
    return "".join(content)


def read_json(url):
    with urlopen(url, timeout=10) as response:
        if response.status != 200:
            raise RuntimeError(f"请求 {url} 返回 HTTP {response.status}。")
        return json.loads(response.read())


def run_demo_comparison(base_url, upstream):
    request_date = datetime.now(timezone.utc).date().isoformat()
    prelude = b": keep-alive\n\n" + encode_sse_event({
        "choices": [{"index": 0, "delta": {"role": "assistant"}, "finish_reason": None}]
    }) + encode_sse_event({
        "choices": [{"index": 0, "delta": {"content": ""}, "finish_reason": None}]
    })

    for model_id, scenario in SCENARIOS.items():
        request_body = json.dumps({
            "model": model_id,
            "messages": [{"role": "user", "content": "请简短回复，演示流式首字和总耗时。"}],
            "stream": True,
        }, ensure_ascii=False).encode()
        request = Request(
            base_url + "/v1/chat/completions",
            data=request_body,
            headers={"Content-Type": "application/json", "Accept": "text/event-stream"},
        )
        with urlopen(request, timeout=30) as response:
            if response.status != 200:
                raise RuntimeError(f"{model_id} 的网关请求返回 HTTP {response.status}。")
            client_body = response.read()

        with upstream.stream_lock:
            upstream_body = upstream.stream_bodies.get(model_id)
        if upstream_body is None:
            raise RuntimeError(f"{model_id} 的本地上游未记录流式响应。")
        if client_body != upstream_body:
            raise RuntimeError(f"{model_id} 的下游 SSE 正文与上游正文不完全一致。")
        if not client_body.startswith(prelude):
            raise RuntimeError(f"{model_id} 的下游未原样转发注释、角色和空内容前导事件。")

        expected_content = "".join(scenario["chunks"])
        upstream_content = parse_sse_content(upstream_body, model_id)
        client_content = parse_sse_content(client_body, model_id)
        if upstream_content != expected_content or client_content != upstream_content:
            raise RuntimeError(f"{model_id} 的上游与客户端正文不一致。")

    history_payload = read_json(base_url + "/api/requests?range=all")
    history = history_payload.get("requests")
    if not isinstance(history, list) or len(history) != len(SCENARIOS):
        raise RuntimeError("请求历史未恰好记录两次演示请求。")
    history_by_model = {record.get("model"): record for record in history}
    if set(history_by_model) != set(SCENARIOS):
        raise RuntimeError("请求历史中的演示模型与预期不一致。")

    timings = {}
    for model_id, scenario in SCENARIOS.items():
        record = history_by_model[model_id]
        expected_content = "".join(scenario["chunks"])
        if record.get("status") != "completed" or record.get("status_code") != 200:
            raise RuntimeError(f"{model_id} 的请求历史未记录为成功。")
        if record.get("content") != expected_content:
            raise RuntimeError(f"{model_id} 的请求历史正文与客户端正文不一致。")
        first_token_ms = record.get("first_token_ms")
        latency_ms = record.get("latency_ms")
        if not isinstance(first_token_ms, int) or isinstance(first_token_ms, bool):
            raise RuntimeError(f"{model_id} 的请求历史缺少首字延迟。")
        if not isinstance(latency_ms, int) or isinstance(latency_ms, bool):
            raise RuntimeError(f"{model_id} 的请求历史缺少总耗时。")
        if latency_ms < first_token_ms:
            raise RuntimeError(f"{model_id} 的总耗时小于首字延迟。")
        if first_token_ms < scenario["first_delay"] * 1000 - 50:
            raise RuntimeError(f"{model_id} 的角色信息或空内容心跳被误计为首字。")
        timings[model_id] = (first_token_ms, latency_ms, len(expected_content))

    insights_url = (
        base_url + "/dashboard/api/usage-insights"
        f"?from={request_date}&to={request_date}"
    )
    insights = read_json(insights_url)
    summary = insights.get("summary", {})
    if summary.get("requests") != len(SCENARIOS) or summary.get("successes") != len(SCENARIOS) or summary.get("failures") != 0:
        raise RuntimeError("用量洞察汇总未准确包含两次成功请求。")
    insight_requests = insights.get("requests")
    if not isinstance(insight_requests, list) or len(insight_requests) != len(SCENARIOS):
        raise RuntimeError("用量洞察未按 UTC 今日日期筛选出两次演示请求。")
    insight_requests_by_model = {record.get("model"): record for record in insight_requests}
    if set(insight_requests_by_model) != set(SCENARIOS):
        raise RuntimeError("用量洞察中的演示模型与预期不一致。")

    first_token_summaries = {
        result.get("model"): result for result in insights.get("first_token_by_model", [])
    }
    latency_summaries = {
        result.get("model"): result for result in insights.get("latency_by_model", [])
    }
    for model_id in SCENARIOS:
        record = history_by_model[model_id]
        insight_record = insight_requests_by_model[model_id]
        if insight_record.get("status") != "success":
            raise RuntimeError(f"{model_id} 的用量洞察请求未记录为成功。")
        for metric in ("latency_ms", "first_token_ms"):
            if insight_record.get(metric) != record.get(metric):
                raise RuntimeError(f"{model_id} 的用量洞察 {metric} 与请求历史不一致。")
        first_summary = first_token_summaries.get(model_id)
        latency_summary = latency_summaries.get(model_id)
        if (
            first_summary is None
            or first_summary.get("first_token_samples") != 1
            or first_summary.get("median_first_token_ms") != record["first_token_ms"]
        ):
            raise RuntimeError(f"{model_id} 的首字延迟中位数或样本数与请求历史不一致。")
        if (
            latency_summary is None
            or latency_summary.get("latency_samples") != 1
            or latency_summary.get("median_latency_ms") != record["latency_ms"]
        ):
            raise RuntimeError(f"{model_id} 的总耗时中位数或样本数与请求历史不一致。")

    quick_ttft, quick_total = timings["quick-first-slower-stream"][:2]
    delayed_ttft, delayed_total = timings["slow-first-fast-stream"][:2]
    if quick_ttft >= delayed_ttft or quick_total <= delayed_total:
        raise RuntimeError("测速结果未呈现预期的首字延迟与总耗时差异。")

    print("网关真实流式转发：两种场景均通过 SSE、上下游正文、请求历史和用量洞察核对。")
    for model_id, (ttft_ms, total_ms, content_length) in timings.items():
        print(
            f"脱敏结果 {model_id}：首字 {ttft_ms} 毫秒，首字后至结束 "
            f"{total_ms - ttft_ms} 毫秒，总耗时 {total_ms} 毫秒，"
            f"正文核对通过（{content_length} 字符，未回显）。"
        )


def main():
    if shutil.which("go") is None:
        raise SystemExit("未找到 Go。请安装 Go 1.22 或更新版本后重试。")

    gateway_port = free_port()
    upstream = ThreadingHTTPServer(("127.0.0.1", 0), LocalUpstreamHandler)
    upstream.daemon_threads = True
    upstream.stream_lock = threading.Lock()
    upstream.stream_bodies = {}
    upstream_port = upstream.server_address[1]
    upstream_thread = threading.Thread(target=upstream.serve_forever, daemon=True)
    gateway_process = None

    with tempfile.TemporaryDirectory(prefix="llm-router-stream-demo-") as temp_dir:
        temp_path = Path(temp_dir)
        config_path = temp_path / "config.yaml"
        binary_path = temp_path / "llm-router"
        write_config(config_path, gateway_port, upstream_port)
        upstream_thread.start()
        try:
            subprocess.run(
                ["go", "build", "-o", str(binary_path), "./cmd/llm-router"],
                cwd=REPO_ROOT,
                check=True,
            )
            gateway_process = subprocess.Popen(
                [str(binary_path), "--config", str(config_path)],
                cwd=REPO_ROOT,
            )
            base_url = f"http://127.0.0.1:{gateway_port}"
            wait_for_gateway(base_url, gateway_process)
            print("本地网关和无密钥流式上游已启动。")
            print("本地演示使用预设分段延迟，不代表真实模型性能；响应正文只用于进程内校验。")
            print(f"管理页：{base_url}/")
            print(f"流式聊天接口：{base_url}/v1/chat/completions")
            print(f"流式调试台：{base_url}/stream-playground/")
            print(f"截图建议路径：{REPO_ROOT / 'examples' / 'stream_timing_demo.png'}（脚本不自动生成截图）")
            run_demo_comparison(base_url, upstream)
            print("请选择两个模型进行对比；按 Ctrl+C 停止并清理临时文件。", flush=True)
            while gateway_process.poll() is None:
                time.sleep(0.5)
            raise RuntimeError("网关进程已停止。")
        except KeyboardInterrupt:
            print("正在停止本地演示…")
        finally:
            if gateway_process is not None and gateway_process.poll() is None:
                gateway_process.terminate()
                try:
                    gateway_process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    gateway_process.kill()
                    gateway_process.wait()
            upstream.shutdown()
            upstream.server_close()
            if upstream_thread.is_alive():
                upstream_thread.join(timeout=2)


if __name__ == "__main__":
    main()
