#!/usr/bin/env python3
"""Smoke-test portable request-replay bundles through a real local gateway.

The script starts a controlled OpenAI-compatible upstream, builds and starts
the llm-router binary, then exercises the bundle export, import, and run APIs.
Evidence is written to REQUEST_REPLAY_BUNDLE_ARTIFACT_DIR (or a temporary
directory) after replacing fixture credentials and prompts.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
import urllib.error
import urllib.request


PROVIDER_NAME = "bundle-smoke-provider"
MODEL_ALIAS = "bundle-smoke-model"
UPSTREAM_MODEL = "bundle-smoke-upstream"
API_KEY_ENV = "BUNDLE_SMOKE_API_KEY"
API_KEY = "bundle-smoke-api-key"
FIXTURE_SECRET = "bundle-secret-api-key"
ORIGINAL_PROMPT = "bundle-original-marker"
RUN_MARKER = "BUNDLE_RUN_MARKER"


class SmokeFailure(RuntimeError):
    pass


def artifact_directory() -> Path:
    configured = os.environ.get("REQUEST_REPLAY_BUNDLE_ARTIFACT_DIR")
    directory = Path(configured).expanduser() if configured else Path(
        tempfile.mkdtemp(prefix="request-replay-bundle-smoke.")
    )
    directory.mkdir(parents=True, exist_ok=True)
    return directory.resolve()


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as listener:
        listener.bind(("127.0.0.1", 0))
        return int(listener.getsockname()[1])


def write_json(path: Path, value: Any) -> None:
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def sanitized_text(value: Any, repo_root: Path) -> str:
    """Render evidence while keeping fixture credentials and user input private."""

    text = value if isinstance(value, str) else json.dumps(value, ensure_ascii=False, indent=2)
    text = text.replace(str(repo_root), "[WORKSPACE]")
    text = text.replace(str(Path(tempfile.gettempdir()).resolve()), "[TEMP]")
    text = re.sub(r"(?:127\.0\.0\.1|localhost):\d+", "[LOCAL_SERVICE]", text)
    text = re.sub(r"request-replay-bundle-smoke\.[^/\\\s]+", "[SMOKE_TEMP]", text)
    for secret in (API_KEY, FIXTURE_SECRET):
        text = text.replace(secret, "[REDACTED]")
    text = text.replace(ORIGINAL_PROMPT, "[TEST_PROMPT]")
    return text


class ControlledUpstream:
    """Small in-process OpenAI-compatible server used by the gateway."""

    def __init__(self) -> None:
        self.requests: list[dict[str, Any]] = []
        self.lock = threading.Lock()
        self.ready = threading.Event()

        owner = self
        ready = self.ready

        class ReadyThreadingHTTPServer(ThreadingHTTPServer):
            def service_actions(self) -> None:
                ready.set()

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self) -> None:  # noqa: N802
                if self.path == "/v1/models":
                    self._send_json(200, {
                        "object": "list",
                        "data": [{"id": MODEL_ALIAS}],
                    })
                    return
                self._send_json(404, {"error": {"message": "not found"}})

            def do_POST(self) -> None:  # noqa: N802
                if self.path != "/v1/chat/completions":
                    self._send_json(404, {"error": {"message": "not found"}})
                    return
                try:
                    length = int(self.headers.get("Content-Length", "0"))
                    body = json.loads(self.rfile.read(length).decode("utf-8"))
                except (ValueError, UnicodeDecodeError, json.JSONDecodeError):
                    self._send_json(400, {"error": {"message": "invalid JSON"}})
                    return
                messages = body.get("messages") if isinstance(body, dict) else []
                if not isinstance(messages, list):
                    messages = []
                prompt = ""
                if messages and isinstance(messages[-1], dict):
                    prompt_value = messages[-1].get("content", "")
                    prompt = prompt_value if isinstance(prompt_value, str) else str(prompt_value)
                authorized = self.headers.get("Authorization", "") == f"Bearer {API_KEY}"
                status = 200 if authorized else 401
                entry = {
                    "provider": PROVIDER_NAME,
                    "model": body.get("model", "") if isinstance(body, dict) else "",
                    "prompt": prompt,
                    "prompt_length": len(prompt),
                    "status_code": status,
                    "authorized": authorized,
                }
                with owner.lock:
                    owner.requests.append(entry)
                if status != 200:
                    self._send_json(status, {"error": {"message": "fixture authorization failed"}})
                    return
                completion = {
                    "id": "chatcmpl-bundle-smoke",
                    "object": "chat.completion",
                    "model": UPSTREAM_MODEL,
                    "choices": [{
                        "index": 0,
                        "finish_reason": "stop",
                        "message": {"role": "assistant", "content": RUN_MARKER},
                    }],
                    "usage": {
                        "prompt_tokens": max(1, len(prompt) // 4),
                        "completion_tokens": 2,
                        "total_tokens": max(3, len(prompt) // 4 + 2),
                    },
                }
                self._send_json(200, completion)

            def _send_json(self, status: int, value: Any) -> None:
                payload = json.dumps(value, ensure_ascii=False).encode("utf-8")
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)

            def log_message(self, *_args: Any) -> None:
                return

        self.server = ReadyThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.server.daemon_threads = True
        self.thread = threading.Thread(target=self.server.serve_forever, name="bundle-smoke-upstream", daemon=True)
        self.thread_started = False

    @property
    def url(self) -> str:
        return f"http://127.0.0.1:{self.server.server_address[1]}"

    def start(self) -> None:
        self.thread.start()
        self.thread_started = True
        if not self.ready.wait(timeout=5):
            raise RuntimeError("controlled upstream did not become ready")

    def stop(self) -> None:
        try:
            if self.thread_started and self.ready.wait(timeout=3):
                self.server.shutdown()
        finally:
            self.server.server_close()
            if self.thread_started:
                self.thread.join(timeout=3)

    def summary(self) -> list[dict[str, Any]]:
        with self.lock:
            return [
                {
                    "provider": entry["provider"],
                    "model": entry["model"],
                    "prompt_length": entry["prompt_length"],
                    "status_code": entry["status_code"],
                    "authorized": entry["authorized"],
                }
                for entry in self.requests
            ]

    def snapshot(self) -> list[dict[str, Any]]:
        with self.lock:
            return [dict(entry) for entry in self.requests]


def open_json(url: str, payload: Any | None = None, timeout: float = 30) -> tuple[int, dict[str, str], Any]:
    data = None if payload is None else json.dumps(payload, ensure_ascii=False).encode("utf-8")
    headers = {"Content-Type": "application/json"} if data is not None else {}
    request = urllib.request.Request(url, data=data, headers=headers, method="POST" if data is not None else "GET")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        response = opener.open(request, timeout=timeout)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        raw = response.read()
        try:
            decoded: Any = json.loads(raw.decode("utf-8")) if raw else None
        except (UnicodeDecodeError, json.JSONDecodeError):
            decoded = raw.decode("utf-8", errors="replace")
        return int(response.status), dict(response.headers.items()), decoded


def response_header(headers: dict[str, str], name: str) -> str:
    normalized_name = name.casefold()
    return next((value for key, value in headers.items() if key.casefold() == normalized_name), "")


def assert_check(validation: dict[str, Any], name: str, condition: bool, detail: str) -> None:
    validation["checks"].append({"name": name, "passed": bool(condition), "detail": detail})
    if not condition:
        validation["status"] = "failed"
        raise SmokeFailure(f"{name}: {detail}")


def wait_for_gateway(process: subprocess.Popen[Any], url: str, timeout: float = 30) -> None:
    deadline = time.monotonic() + timeout
    last_error: Exception | None = None
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise SmokeFailure(f"gateway exited with status {process.returncode}")
        try:
            status, _headers, _body = open_json(url + "/v1/models", timeout=1)
            if status == 200:
                return
            last_error = RuntimeError(f"HTTP {status}")
        except (OSError, urllib.error.URLError, TimeoutError, RuntimeError) as error:
            last_error = error
        time.sleep(0.1)
    raise SmokeFailure(f"gateway did not become ready: {last_error}")


def stop_process(process: subprocess.Popen[Any] | None) -> int | None:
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


def completion_content(value: Any) -> list[str]:
    """Find OpenAI completion text in direct, nested, or JSON-string payloads."""

    found: list[str] = []
    if isinstance(value, dict):
        choices = value.get("choices")
        if isinstance(choices, list):
            for choice in choices:
                if not isinstance(choice, dict):
                    continue
                message = choice.get("message")
                if isinstance(message, dict) and isinstance(message.get("content"), str):
                    found.append(message["content"])
                if isinstance(choice.get("text"), str):
                    found.append(choice["text"])
        for key, child in value.items():
            if key in {"choices", "message", "content", "text"}:
                continue
            found.extend(completion_content(child))
    elif isinstance(value, list):
        for child in value:
            found.extend(completion_content(child))
    elif isinstance(value, str):
        stripped = value.strip()
        if stripped.startswith("{") or stripped.startswith("["):
            try:
                found.extend(completion_content(json.loads(stripped)))
            except json.JSONDecodeError:
                pass
    return found


def first_object(value: Any, key: str) -> Any | None:
    if isinstance(value, dict):
        if key in value:
            return value[key]
        for child in value.values():
            found = first_object(child, key)
            if found is not None:
                return found
    elif isinstance(value, list):
        for child in value:
            found = first_object(child, key)
            if found is not None:
                return found
    return None


def request_credentials_removed(value: Any) -> bool:
    request = first_object(value, "request")
    if not isinstance(request, dict):
        return False
    headers = request.get("headers")
    metadata = request.get("metadata")
    endpoint = request.get("endpoint")
    credential_request_fields = {"api_key", "API-Key", "Authorization", "authorization"}
    credential_header_fields = {
        "Authorization", "authorization", "X-Api-Key", "X-Client-Secret", "Cookie",
    }
    credential_metadata_fields = {"client_secret", "accessToken"}
    return (
        not credential_request_fields.intersection(request)
        and (not isinstance(headers, dict) or not credential_header_fields.intersection(headers))
        and (not isinstance(metadata, dict) or not credential_metadata_fields.intersection(metadata))
        and (
            not isinstance(endpoint, str)
            or all(marker not in endpoint for marker in (
                "user:pass@", "api_key=", "access_token=", "client_secret=",
            ))
        )
    )


def main() -> int:
    artifacts = artifact_directory()
    repo_root = Path(__file__).resolve().parents[1]
    validation: dict[str, Any] = {"status": "failed", "checks": []}
    failure_records: list[str] = []
    gateway_process: subprocess.Popen[Any] | None = None
    upstream = ControlledUpstream()
    raw_log_path: Path | None = None
    build_directory: Path | None = None
    gateway_url = ""
    bundle: Any = None
    imported: Any = None
    run_response: Any = None
    try:
        raw_log_fd, raw_log_name = tempfile.mkstemp(prefix="bundle-smoke-gateway.", suffix=".log")
        os.close(raw_log_fd)
        raw_log_path = Path(raw_log_name)
        build_directory = Path(tempfile.mkdtemp(prefix="bundle-smoke-build."))
        upstream.start()
        gateway_port = free_port()
        gateway_url = f"http://127.0.0.1:{gateway_port}"
        config = {
            "server": {"address": f"127.0.0.1:{gateway_port}"},
            "providers": [{
                "name": PROVIDER_NAME,
                "base_url": upstream.url + "/v1",
                "api_key": "${" + API_KEY_ENV + "}",
                "models": [{"alias": MODEL_ALIAS, "model": UPSTREAM_MODEL}],
            }],
        }
        config_path = build_directory / "gateway.json"
        write_json(config_path, config)
        binary_path = build_directory / "llm-router"
        build = subprocess.run(
            ["go", "build", "-o", str(binary_path), "./cmd/llm-router"],
            cwd=repo_root,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            timeout=120,
            check=False,
        )
        if build.returncode != 0:
            raise SmokeFailure("go build failed")
        env = os.environ.copy()
        env[API_KEY_ENV] = API_KEY
        with raw_log_path.open("w", encoding="utf-8") as log_file:
            gateway_process = subprocess.Popen(
                [str(binary_path), "--config", str(config_path)],
                cwd=repo_root,
                env=env,
                stdout=log_file,
                stderr=subprocess.STDOUT,
            )
        wait_for_gateway(gateway_process, gateway_url)
        assert_check(validation, "gateway_ready", True, "local gateway responded to /v1/models")

        chat_request = {
            "model": MODEL_ALIAS,
            "messages": [{"role": "user", "content": ORIGINAL_PROMPT}],
            "temperature": 0.2,
            "max_tokens": 20,
        }
        chat_status, chat_headers, chat_payload = open_json(
            gateway_url + "/v1/chat/completions", chat_request
        )
        assert_check(validation, "initial_chat", chat_status == 200, f"HTTP {chat_status}")
        assert_check(validation, "initial_completion", RUN_MARKER in " ".join(completion_content(chat_payload)), "completion marker returned")
        request_id = response_header(chat_headers, "X-LLM-Router-Request-ID")
        assert_check(validation, "request_id", bool(request_id), "gateway returned a request id")
        if not request_id:
            raise SmokeFailure("initial request did not return X-LLM-Router-Request-ID")

        detail_status, _detail_headers, detail_payload = open_json(gateway_url + "/api/requests/" + request_id)
        assert_check(validation, "history_detail", detail_status == 200 and isinstance(detail_payload, dict), f"HTTP {detail_status}")
        replay_request = detail_payload.get("replay_request") if isinstance(detail_payload, dict) else None
        assert_check(validation, "history_snapshot", isinstance(replay_request, dict), "history contains replay_request")
        if not isinstance(replay_request, dict):
            raise SmokeFailure("history detail did not include a replay_request object")
        assert_check(validation, "history_model", replay_request.get("model") == MODEL_ALIAS, "model alias retained")
        assert_check(validation, "history_messages", replay_request.get("messages") == chat_request["messages"], "messages retained")
        assert_check(validation, "history_generation", replay_request.get("temperature") == 0.2, "temperature retained")

        export_request = dict(replay_request)
        export_request.update({
            "api_key": FIXTURE_SECRET,
            "API-Key": FIXTURE_SECRET,
            "Authorization": "Bearer " + FIXTURE_SECRET,
            "headers": {
                "Authorization": "Bearer " + FIXTURE_SECRET,
                "X-Api-Key": FIXTURE_SECRET,
                "X-Client-Secret": FIXTURE_SECRET,
                "Cookie": "session=" + FIXTURE_SECRET,
                "Content-Type": "application/json",
                "X-Trace": "keep-this-header",
            },
            "metadata": {
                "client_secret": FIXTURE_SECRET,
                "accessToken": FIXTURE_SECRET,
                "label": "keep-this-metadata",
            },
            "endpoint": (
                "http://user:pass@example.invalid/v1?api_key=" + FIXTURE_SECRET
                + "&access_token=" + FIXTURE_SECRET
                + "&client_secret=" + FIXTURE_SECRET
                + "&keep=1"
            ),
        })
        metadata = {"model": MODEL_ALIAS, "router_provider": PROVIDER_NAME}
        export_status, _export_headers, export_payload = open_json(
            gateway_url + "/dashboard/api/request-replay/bundle/export",
            {"request": export_request, "metadata": metadata},
        )
        assert_check(validation, "bundle_export", export_status == 200, f"HTTP {export_status}")
        bundle = first_object(export_payload, "bundle")
        assert_check(validation, "bundle_shape", isinstance(bundle, dict), "export response contains a bundle object")
        if not isinstance(bundle, dict):
            raise SmokeFailure("export response did not contain a bundle object")
        serialized_bundle = json.dumps(bundle, ensure_ascii=False)
        assert_check(
            validation,
            "bundle_json_readable",
            json.loads(serialized_bundle) == bundle,
            "bundle round-trips as readable JSON",
        )
        assert_check(
            validation,
            "bundle_sanitized",
            FIXTURE_SECRET not in serialized_bundle
            and API_KEY not in serialized_bundle
            and "user:pass@" not in serialized_bundle
            and "api_key=" not in serialized_bundle,
            "bundle contains no fixture credentials or URL credentials",
        )
        assert_check(validation, "bundle_request_credentials_removed", request_credentials_removed(bundle), "request credential fields are removed")
        bundle_request = bundle.get("request")
        assert_check(validation, "bundle_request", isinstance(bundle_request, dict) and bundle_request.get("model") == MODEL_ALIAS, "bundle keeps the model and request object")
        assert_check(validation, "bundle_prompt", isinstance(bundle_request, dict) and bundle_request.get("messages") == chat_request["messages"], "bundle keeps the replay messages")
        clean_headers = bundle_request.get("headers") if isinstance(bundle_request, dict) else None
        clean_metadata = bundle_request.get("metadata") if isinstance(bundle_request, dict) else None
        clean_endpoint = bundle_request.get("endpoint") if isinstance(bundle_request, dict) else None
        assert_check(
            validation,
            "bundle_safe_fields_preserved",
            isinstance(clean_headers, dict)
            and clean_headers.get("Content-Type") == "application/json"
            and clean_headers.get("X-Trace") == "keep-this-header"
            and isinstance(clean_metadata, dict)
            and clean_metadata.get("label") == "keep-this-metadata"
            and isinstance(clean_endpoint, str)
            and "keep=1" in clean_endpoint,
            "sanitization preserves non-credential headers, metadata, and URL parameters",
        )

        import_status, _import_headers, imported = open_json(
            gateway_url + "/dashboard/api/request-replay/bundle/import", {"bundle": bundle}
        )
        assert_check(validation, "bundle_import", import_status == 200, f"HTTP {import_status}")
        imported_serialized = json.dumps(imported, ensure_ascii=False)
        assert_check(
            validation,
            "import_sanitized",
            FIXTURE_SECRET not in imported_serialized
            and API_KEY not in imported_serialized
            and "user:pass@" not in imported_serialized
            and "api_key=" not in imported_serialized,
            "import response contains no fixture credentials or URL credentials",
        )
        assert_check(validation, "import_request_credentials_removed", request_credentials_removed(imported), "imported request credential fields are removed")
        imported_request = first_object(imported, "request")
        assert_check(
            validation,
            "import_request",
            isinstance(imported_request, dict)
            and imported_request.get("model") == MODEL_ALIAS
            and imported_request.get("messages") == chat_request["messages"],
            "import retains the replay request",
        )

        # The dashboard uploads a file's JSON text rather than sending an object.
        string_import_status, _string_headers, string_import = open_json(
            gateway_url + "/dashboard/api/request-replay/bundle/import",
            {"bundle": json.dumps(bundle, ensure_ascii=False)},
        )
        string_import_request = first_object(string_import, "request")
        assert_check(
            validation,
            "bundle_import_string",
            string_import_status == 200
            and isinstance(string_import_request, dict)
            and string_import_request.get("model") == MODEL_ALIAS
            and string_import_request.get("messages") == chat_request["messages"],
            f"dashboard-style string upload returned HTTP {string_import_status} with the replay request",
        )

        before_run_count = len(upstream.snapshot())
        run_status, run_headers, run_response = open_json(
            gateway_url + "/dashboard/api/request-replay/run", {"bundle": bundle}
        )
        assert_check(validation, "bundle_run", run_status == 200, f"HTTP {run_status}")
        run_content = " ".join(completion_content(run_response))
        assert_check(validation, "bundle_run_completion", RUN_MARKER in run_content, "run response contains the upstream completion")
        after_run = upstream.snapshot()
        assert_check(validation, "bundle_run_upstream_call", len(after_run) == before_run_count + 1, "run made one upstream call")
        if after_run:
            last_upstream = after_run[-1]
            assert_check(validation, "bundle_run_route", last_upstream.get("model") == UPSTREAM_MODEL, "run selected configured upstream model")
            assert_check(validation, "bundle_run_prompt", last_upstream.get("prompt") == ORIGINAL_PROMPT, "run restored the original message")
            assert_check(validation, "bundle_run_auth", last_upstream.get("authorized") is True, "run used configured provider credentials")

        replay_request_id = response_header(run_headers, "X-LLM-Router-Request-ID")
        assert_check(validation, "bundle_run_request_id", bool(replay_request_id), "run returned a queryable request id")
        if not replay_request_id:
            raise SmokeFailure("bundle run did not return X-LLM-Router-Request-ID")
        replay_detail_status, _replay_detail_headers, replay_detail = open_json(
            gateway_url + "/api/requests/" + replay_request_id
        )
        replay_record = replay_detail.get("request") if isinstance(replay_detail, dict) else None
        replay_snapshot = replay_detail.get("replay_request") if isinstance(replay_detail, dict) else None
        assert_check(
            validation,
            "bundle_run_queryable",
            replay_detail_status == 200
            and isinstance(replay_record, dict)
            and replay_record.get("id") == replay_request_id
            and isinstance(replay_snapshot, dict)
            and replay_snapshot.get("model") == MODEL_ALIAS
            and replay_snapshot.get("messages") == chat_request["messages"],
            f"replayed request detail returned HTTP {replay_detail_status}",
        )

        reread_status, _reread_headers, reread_payload = open_json(gateway_url + "/api/requests/" + request_id)
        reread_snapshot = reread_payload.get("replay_request") if isinstance(reread_payload, dict) else None
        assert_check(validation, "history_unchanged", reread_status == 200 and reread_snapshot == replay_request, "original history snapshot remains unchanged")
        validation["status"] = "passed"
    except Exception as error:  # noqa: BLE001
        failure_records.append(sanitized_text("".join(traceback.format_exception(type(error), error, error.__traceback__)), repo_root))
        validation["status"] = "failed"
    finally:
        cleanup_errors: list[str] = []
        try:
            stop_process(gateway_process)
        except Exception as error:  # noqa: BLE001
            cleanup_errors.append(sanitized_text(f"gateway cleanup failed: {error}", repo_root))
        try:
            upstream.stop()
        except Exception as error:  # noqa: BLE001
            cleanup_errors.append(sanitized_text(f"upstream cleanup failed: {error}", repo_root))
        if cleanup_errors:
            validation["status"] = "failed"
            failure_records.extend(cleanup_errors)
        try:
            service_log = raw_log_path.read_text(encoding="utf-8", errors="replace") if raw_log_path else ""
        except OSError as error:
            service_log = str(error)
        try:
            (artifacts / "service.log").write_text(sanitized_text(service_log, repo_root), encoding="utf-8")
            write_json(artifacts / "upstream-requests.json", upstream.summary())
            if bundle is not None:
                (artifacts / "bundle.json").write_text(sanitized_text(bundle, repo_root) + "\n", encoding="utf-8")
            if imported is not None:
                (artifacts / "imported-bundle.json").write_text(sanitized_text(imported, repo_root) + "\n", encoding="utf-8")
            if run_response is not None:
                (artifacts / "run-response.json").write_text(sanitized_text(run_response, repo_root) + "\n", encoding="utf-8")
            write_json(artifacts / "validation.json", validation)
            (artifacts / "failure.log").write_text("\n".join(failure_records), encoding="utf-8")
            (artifacts / "exit-code.txt").write_text(("0" if validation["status"] == "passed" else "1") + "\n", encoding="utf-8")
        except OSError as error:
            validation["status"] = "failed"
            failure_records.append(sanitized_text(f"artifact writing failed: {error}", repo_root))
        finally:
            if raw_log_path is not None:
                try:
                    raw_log_path.unlink()
                except OSError:
                    pass
            if build_directory is not None:
                shutil.rmtree(build_directory, ignore_errors=True)

    if validation["status"] == "passed":
        print(f"request replay bundle smoke passed; artifacts: {artifacts}")
        return 0
    print(f"request replay bundle smoke failed; artifacts: {artifacts}", file=sys.stderr)
    if failure_records:
        print(failure_records[-1], file=sys.stderr, end="")
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
