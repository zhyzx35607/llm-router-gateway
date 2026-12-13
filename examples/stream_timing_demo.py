#!/usr/bin/env python3

import argparse
import json
import shutil
import socket
import subprocess
import tempfile
import threading
import time
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[1]
NO_DATA_MODEL = "role-heartbeat-only"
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
MODEL_IDS = (*SCENARIOS, NO_DATA_MODEL)


class LocalUpstreamHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/v1/models":
            self.send_error(404)
            return
        self._write_json({"object": "list", "data": [{"id": model} for model in MODEL_IDS]})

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
        if model not in MODEL_IDS:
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

        events = []

        def write_event(event):
            self.wfile.write(event)
            self.wfile.flush()
            events.append((event, time.monotonic_ns()))

        write_event(b": keep-alive\n\n")
        for delta in ({"role": "assistant"}, {"content": ""}):
            write_event(encode_sse_event({
                "choices": [{"index": 0, "delta": delta, "finish_reason": None}]
            }))
        scenario = SCENARIOS.get(model)
        if scenario:
            for index, content in enumerate(scenario["chunks"]):
                delay = scenario["first_delay"] if index == 0 else scenario["next_delay"]
                time.sleep(delay)
                write_event(encode_sse_event({
                    "choices": [{"index": 0, "delta": {"content": content}, "finish_reason": None}]
                }))
        write_event(b"data: [DONE]\n\n")
        with self.server.stream_lock:
            self.server.streams.setdefault(model, []).append(events)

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
    models_config = "\n".join(
        f"      - alias: {model}\n        model: {model}" for model in MODEL_IDS
    )
    config_path.write_text(
        f'''server:
  address: "127.0.0.1:{gateway_port}"
usage_costs: {json.dumps(str(config_path.with_name("usage-costs.json")))}
providers:
  - name: local-stream-demo
    base_url: "http://127.0.0.1:{upstream_port}/v1"
    api_key: ""
    models:
{models_config}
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


def event_has_text(event):
    for line in event.decode("utf-8").splitlines():
        if not line.startswith("data:"):
            continue
        data = line[len("data:"):].strip()
        if data == "[DONE]":
            continue
        chunk = json.loads(data)
        if any(
            isinstance(choice.get("delta", {}).get("content"), str)
            and choice["delta"]["content"]
            for choice in chunk.get("choices", [])
        ):
            return True
    return False


def read_sse_events(response):
    events = []
    pending = bytearray()
    while True:
        line = response.readline()
        if not line:
            break
        pending.extend(line)
        if line in (b"\n", b"\r\n"):
            events.append((bytes(pending), time.monotonic_ns()))
            pending.clear()
    if pending:
        raise RuntimeError("SSE 流结束时存在未完成事件。")
    return events


def event_gaps_ms(events):
    text_times = [at for body, at in events if event_has_text(body)]
    return [round((later - earlier) / 1_000_000) for earlier, later in zip(text_times, text_times[1:])]


def read_json(url):
    with urlopen(url, timeout=10) as response:
        if response.status != 200:
            raise RuntimeError(f"请求 {url} 返回 HTTP {response.status}。")
        return json.loads(response.read())


def request_stream(base_url, model_id):
    request_body = json.dumps({
        "model": model_id,
        "messages": [{"role": "user", "content": "演示流式首字和总耗时。"}],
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
        return read_sse_events(response)


def verify_stream_pair(model_id, expected_content, client_events, upstream_events):
    client_body = b"".join(body for body, _ in client_events)
    upstream_body = b"".join(body for body, _ in upstream_events)
    if client_body != upstream_body:
        raise RuntimeError(f"{model_id} 的下游 SSE 与上游逐字节不一致。")
    if parse_sse_content(client_body, model_id) != expected_content:
        raise RuntimeError(f"{model_id} 的客户端流式正文与预期不一致。")
    if parse_sse_content(upstream_body, model_id) != expected_content:
        raise RuntimeError(f"{model_id} 的上游流式正文与预期不一致。")
    upstream_gaps = event_gaps_ms(upstream_events)
    client_gaps = event_gaps_ms(client_events)
    if len(upstream_gaps) != len(client_gaps):
        raise RuntimeError(f"{model_id} 的上游与下游文本事件数量不一致。")
    for expected, actual in zip(upstream_gaps, client_gaps):
        if abs(expected - actual) > 120:
            raise RuntimeError(f"{model_id} 的上下游事件节奏差异超过 120 毫秒。")
    return upstream_gaps, client_gaps


def filtered_insights(base_url, request_date, model_id):
    query = urlencode({"from": request_date, "to": request_date, "model": model_id})
    return read_json(base_url + "/dashboard/api/usage-insights?" + query)


def median(values):
    values = sorted(values)
    middle = len(values) // 2
    if len(values) % 2:
        return float(values[middle])
    return values[middle - 1] / 2 + values[middle] / 2


def check_model_summary(insights, model_id, records, expected_samples):
    if insights.get("summary", {}).get("requests") != expected_samples:
        raise RuntimeError(f"{model_id} 的模型筛选请求数不正确。")
    first = next((item for item in insights.get("first_token_by_model", []) if item.get("model") == model_id), None)
    total = next((item for item in insights.get("latency_by_model", []) if item.get("model") == model_id), None)
    if first is None or total is None:
        raise RuntimeError(f"{model_id} 的模型筛选缺少计时摘要。")
    valid_first = [record["first_token_ms"] for record in records if isinstance(record.get("first_token_ms"), int)]
    valid_total = [record["latency_ms"] for record in records if isinstance(record.get("latency_ms"), int)]
    if first.get("first_token_samples") != len(valid_first) or first.get("median_first_token_ms") != (median(valid_first) if valid_first else None):
        raise RuntimeError(f"{model_id} 的筛选首字中位数或有效样本数不正确。")
    if total.get("latency_samples") != len(valid_total) or total.get("median_latency_ms") != (median(valid_total) if valid_total else None):
        raise RuntimeError(f"{model_id} 的筛选总耗时中位数或有效样本数不正确。")


def run_demo_comparison(base_url, upstream):
    request_date = datetime.now(timezone.utc).date().isoformat()
    sanitized_timing = {}
    upstream_indexes = {model_id: 0 for model_id in MODEL_IDS}

    for model_id in (*SCENARIOS, NO_DATA_MODEL):
        sample_count = 2 if model_id in SCENARIOS else 1
        for sample_index in range(sample_count):
            client_events = request_stream(base_url, model_id)
            with upstream.stream_lock:
                streams = upstream.streams.get(model_id, [])
                upstream_index = upstream_indexes[model_id]
                if upstream_index >= len(streams):
                    raise RuntimeError(f"{model_id} 的本地上游未记录流式响应。")
                upstream_events = streams[upstream_index]
            upstream_indexes[model_id] += 1

            expected_content = "".join(SCENARIOS.get(model_id, {}).get("chunks", []))
            upstream_gaps, client_gaps = verify_stream_pair(
                model_id, expected_content, client_events, upstream_events
            )
            if model_id in SCENARIOS:
                scenario = SCENARIOS[model_id]
                if len(upstream_gaps) != 2 or len(client_gaps) != 2:
                    raise RuntimeError(f"{model_id} 未产生预期的三个文本事件。")
                first_text_times = [at for body, at in client_events if event_has_text(body)]
                first_client_delay = (first_text_times[0] - client_events[0][1]) / 1_000_000
                if first_client_delay < scenario["first_delay"] * 1000 - 100:
                    raise RuntimeError(f"{model_id} 的注释、角色或空内容事件被误计为首字。")
                for actual in (*upstream_gaps, *client_gaps):
                    if abs(actual - scenario["next_delay"] * 1000) > 180:
                        raise RuntimeError(f"{model_id} 的流式输出节奏未匹配预设延迟。")
                sanitized_timing.setdefault(model_id, []).append({
                    "first_delay": first_client_delay,
                    "upstream_gaps": upstream_gaps,
                    "client_gaps": client_gaps,
                })
            elif event_gaps_ms(client_events) or expected_content:
                raise RuntimeError("仅角色、心跳和空内容的流未保持空正文。")

    history_payload = read_json(base_url + "/api/requests?range=all")
    history = history_payload.get("requests")
    if not isinstance(history, list) or len(history) != 5:
        raise RuntimeError("请求历史未恰好记录四个有效样本和一个无首字样本。")
    history_by_model = {}
    for record in history:
        history_by_model.setdefault(record.get("model"), []).append(record)
    if set(history_by_model) != set(MODEL_IDS):
        raise RuntimeError("请求历史中的演示模型与预期不一致。")

    for model_id, scenario in SCENARIOS.items():
        records = history_by_model[model_id]
        if len(records) != 2:
            raise RuntimeError(f"{model_id} 的请求历史样本数不正确。")
        expected_content = "".join(scenario["chunks"])
        for record in records:
            first_token_ms = record.get("first_token_ms")
            latency_ms = record.get("latency_ms")
            output_duration_ms = record.get("output_duration_ms")
            if record.get("status") != "completed" or record.get("status_code") != 200:
                raise RuntimeError(f"{model_id} 的请求历史未记录为成功。")
            if record.get("content") != expected_content:
                raise RuntimeError(f"{model_id} 的请求历史正文未完整记录。")
            if not isinstance(first_token_ms, int) or isinstance(first_token_ms, bool):
                raise RuntimeError(f"{model_id} 的请求历史缺少首字延迟。")
            if not isinstance(latency_ms, int) or isinstance(latency_ms, bool) or latency_ms < first_token_ms:
                raise RuntimeError(f"{model_id} 的请求历史总耗时无效。")
            if not isinstance(output_duration_ms, int) or isinstance(output_duration_ms, bool) or output_duration_ms < 0:
                raise RuntimeError(f"{model_id} 的请求历史缺少首字后输出耗时。")
            if first_token_ms < scenario["first_delay"] * 1000 - 100:
                raise RuntimeError(f"{model_id} 的角色信息或空内容心跳被误计为首字。")

        filtered = filtered_insights(base_url, request_date, model_id)
        check_model_summary(filtered, model_id, records, 2)
        first = next(item for item in filtered["first_token_by_model"] if item["model"] == model_id)
        total = next(item for item in filtered["latency_by_model"] if item["model"] == model_id)
        print(
            f"脱敏计时 {model_id}：首字中位数 {first['median_first_token_ms']:g} ms "
            f"（{first['first_token_samples']} 个有效样本），总耗时中位数 "
            f"{total['median_latency_ms']:g} ms（{total['latency_samples']} 个有效样本）。"
        )
        for index, timing in enumerate(sanitized_timing[model_id], 1):
            print(
                f"  第{index}次：首字 {timing['first_delay']:.0f} ms；文本事件间隔上游/下游 "
                f"{','.join(map(str, timing['upstream_gaps']))}/{','.join(map(str, timing['client_gaps']))} ms。"
            )
        for index, record in enumerate(records, 1):
            print(
                f"  历史样本 {index}：首字 {record['first_token_ms']} ms，"
                f"首字后输出 {record['output_duration_ms']} ms，总耗时 {record['latency_ms']} ms。"
            )

    empty_records = history_by_model[NO_DATA_MODEL]
    if len(empty_records) != 1:
        raise RuntimeError("无有效首字数据模型的样本数不正确。")
    empty_record = empty_records[0]
    if empty_record.get("status") != "completed" or empty_record.get("content") != "":
        raise RuntimeError("角色、心跳和空内容样本的请求历史不正确。")
    if empty_record.get("first_token_ms") is not None or empty_record.get("output_duration_ms") is not None:
        raise RuntimeError("无文本流错误地产生了首字或后续输出耗时。")
    empty_insights = filtered_insights(base_url, request_date, NO_DATA_MODEL)
    check_model_summary(empty_insights, NO_DATA_MODEL, empty_records, 1)
    empty_first = next(item for item in empty_insights["first_token_by_model"] if item["model"] == NO_DATA_MODEL)
    print(
        f"脱敏计时 {NO_DATA_MODEL}：首字中位数暂无有效数据 "
        f"（{empty_first['first_token_samples']} 个有效样本）；空正文通过。"
    )
    print("已核验：角色/心跳/空内容不算首字；上下游 SSE 字节完全一致；文本事件节奏未改变。")


def main():
    parser = argparse.ArgumentParser(description="冷启动演示请求历史中的流式首字和输出耗时。")
    parser.add_argument("--serve", action="store_true", help="验证后保持本地服务，供 Playwright 截图。")
    args = parser.parse_args()
    if shutil.which("go") is None:
        raise SystemExit("未找到 Go。请安装 Go 1.22 或更新版本后重试。")

    gateway_port = free_port()
    upstream = ThreadingHTTPServer(("127.0.0.1", 0), LocalUpstreamHandler)
    upstream.daemon_threads = True
    upstream.stream_lock = threading.Lock()
    upstream.streams = {}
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
            gateway_process = subprocess.Popen([str(binary_path), "--config", str(config_path)], cwd=REPO_ROOT)
            base_url = f"http://127.0.0.1:{gateway_port}"
            wait_for_gateway(base_url, gateway_process)
            print("冷启动通过：临时目录构建网关并启动本地无密钥 SSE 上游。")
            print(f"管理页：{base_url}/")
            print(f"请求历史：{base_url}/#requests")
            run_demo_comparison(base_url, upstream)
            if args.serve:
                print("Playwright 验收服务保持运行；按 Ctrl+C 停止并清理临时配置与数据库。", flush=True)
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
