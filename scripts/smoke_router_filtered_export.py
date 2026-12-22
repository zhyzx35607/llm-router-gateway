#!/usr/bin/env python3
"""Smoke-test dashboard request filters and CSV export against a local gateway."""

import csv
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.parse import parse_qs, urlsplit
from urllib.request import ProxyHandler, Request, build_opener


DEMO_MODEL_ALIASES = {
    "filtered-export-alpha": "demo-budget-model",
    "filtered-export-beta": "demo-vision-tools-model",
}
UNAVAILABLE_MODEL_ALIASES = {
    "filtered-export-alpha-failure": "unavailable-alpha-model",
    "filtered-export-beta-failure": "unavailable-beta-model",
}
ALL_MODEL_ALIASES = {**DEMO_MODEL_ALIASES, **UNAVAILABLE_MODEL_ALIASES}
CSV_HEADER = [
    "请求 ID", "时间", "模型", "服务商", "状态", "HTTP 状态码",
    "延迟（毫秒）", "首 Token 等待（毫秒）", "首字后输出耗时（毫秒）", "错误摘要",
]
CSV_FIELDS = [
    "id", "created_at", "model", "provider", "status", "status_code",
    "latency_ms", "first_token_ms", "output_duration_ms", "error_summary",
]
ERROR_SUMMARY = "上游网络请求失败"


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def request_json(url, payload=None):
    data = None if payload is None else json.dumps(payload).encode("utf-8")
    headers = {"Content-Type": "application/json"} if data is not None else {}
    request = Request(url, data=data, headers=headers)
    opener = build_opener(ProxyHandler({}))
    try:
        response = opener.open(request, timeout=15)
    except HTTPError as error:
        response = error
    with response:
        body = response.read()
        try:
            value = json.loads(body) if body else None
        except json.JSONDecodeError:
            value = body.decode("utf-8", errors="replace")
        return response.status, response.headers, value


def available_port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def unavailable_port():
    for _ in range(20):
        port = available_port()
        with socket.socket() as probe:
            probe.settimeout(0.25)
            try:
                probe.connect(("127.0.0.1", port))
            except OSError:
                return port
    raise RuntimeError("could not find a closed local TCP port for failure coverage")


def run():
    repo_root = Path(__file__).resolve().parents[1]
    tmp_root = Path(os.environ.get("TMPDIR") or tempfile.gettempdir()).resolve()
    tmp_root.mkdir(parents=True, exist_ok=True)
    artifact_dir = os.environ.get("ROUTER_FILTERED_EXPORT_ARTIFACT_DIR")
    artifacts = Path(artifact_dir).resolve() if artifact_dir else Path(tempfile.mkdtemp(
        prefix="router-filtered-export-", dir=tmp_root,
    )).resolve()
    try:
        artifacts.relative_to(tmp_root)
    except ValueError as error:
        raise ValueError(f"artifact directory must be inside TMPDIR ({tmp_root})") from error
    artifacts.mkdir(parents=True, exist_ok=True)
    runtime = Path(tempfile.mkdtemp(prefix="runtime-", dir=tmp_root)).resolve()
    validation = {"status": "failed", "checks": [], "artifacts": str(artifacts)}
    upstream_requests = []
    gateway = None
    demo_provider = None
    browser_profile = None
    context = None
    playwright = None
    browser_errors = []
    unexpected_responses = []
    browser_downloads = []
    request_ids = {}

    def check(name, condition, detail=None):
        validation["checks"].append({"name": name, "passed": bool(condition), "detail": detail})
        if not condition:
            raise AssertionError(f"{name}: {detail!r}")

    try:
        binary = runtime / "llm-router"
        go_tmp = runtime / "go-tmp"
        go_tmp.mkdir()
        go_cache = Path(os.environ.get("GOCACHE") or tmp_root / "go-cache").resolve()
        try:
            go_cache.relative_to(tmp_root)
        except ValueError:
            go_cache = tmp_root / "go-cache"
        go_cache.mkdir(parents=True, exist_ok=True)
        runtime_env = {
            **os.environ,
            "HOME": str(runtime),
            "TMPDIR": str(tmp_root),
            "TMP": str(tmp_root),
            "TEMP": str(tmp_root),
            "XDG_CONFIG_HOME": str(runtime),
            "XDG_CACHE_HOME": str(runtime),
            "GOCACHE": str(go_cache),
            "GOTMPDIR": str(go_tmp),
        }
        with (artifacts / "build.log").open("w", encoding="utf-8") as output:
            build = subprocess.run(
                ["go", "build", "-o", str(binary), "./cmd/llm-router"],
                cwd=repo_root,
                env=runtime_env,
                stdout=output,
                stderr=subprocess.STDOUT,
                timeout=180,
                check=False,
            )
        check("build real local gateway", build.returncode == 0, {"exit_code": build.returncode})

        demo_port = available_port()
        demo_log = artifacts / "demo-provider.log"
        with demo_log.open("w", encoding="utf-8") as output:
            demo_provider = subprocess.Popen(
                [
                    sys.executable,
                    str(repo_root / "scripts" / "demo_provider.py"),
                    "--name", "Filtered export demo provider",
                    "--port", str(demo_port),
                    "--echo-prompt",
                ],
                cwd=repo_root,
                env=runtime_env,
                stdout=output,
                stderr=subprocess.STDOUT,
            )
        demo_url = f"http://127.0.0.1:{demo_port}"
        opener = build_opener(ProxyHandler({}))
        deadline = time.monotonic() + 15
        demo_ready = False
        while time.monotonic() < deadline:
            if demo_provider.poll() is not None:
                raise RuntimeError(f"demo provider exited early; see {demo_log}")
            try:
                with opener.open(demo_url + "/v1/models", timeout=1) as response:
                    models = json.loads(response.read())
                    demo_ready = response.status == 200 and {
                        model["id"] for model in models.get("data", [])
                    } >= set(DEMO_MODEL_ALIASES.values())
                    if demo_ready:
                        break
            except (OSError, URLError, json.JSONDecodeError):
                pass
            time.sleep(0.1)
        check("repository demo provider serves both configured upstream models", demo_ready, demo_url)

        closed_port = unavailable_port()
        with socket.socket() as probe:
            probe.settimeout(0.25)
            try:
                probe.connect(("127.0.0.1", closed_port))
                closed_port_refused = False
            except OSError:
                closed_port_refused = True
        check("failure provider points to a closed local port", closed_port_refused, closed_port)

        config_path = runtime / "gateway.yaml"
        write_json(config_path, {
            "server": {"address": "127.0.0.1:0"},
            "providers": [
                {
                    "name": "Filtered export demo provider",
                    "base_url": demo_url + "/v1",
                    "api_key": "",
                    "models": [
                        {"alias": alias, "model": model}
                        for alias, model in DEMO_MODEL_ALIASES.items()
                    ],
                },
                {
                    "name": "Filtered export unavailable provider",
                    "base_url": f"http://127.0.0.1:{closed_port}/v1",
                    "api_key": "",
                    "models": [
                        {"alias": alias, "model": model}
                        for alias, model in UNAVAILABLE_MODEL_ALIASES.items()
                    ],
                },
            ],
        })
        gateway_log = artifacts / "gateway.log"
        with gateway_log.open("w", encoding="utf-8") as output:
            gateway = subprocess.Popen(
                [str(binary), "--config", str(config_path)], cwd=runtime, env=runtime_env,
                stdout=output, stderr=subprocess.STDOUT,
            )
        deadline = time.monotonic() + 30
        gateway_url = None
        while time.monotonic() < deadline:
            if gateway.poll() is not None:
                raise RuntimeError(f"gateway exited early; see {gateway_log}")
            match = re.search(r"正在监听 (127\.0\.0\.1:\d+)", gateway_log.read_text(encoding="utf-8"))
            if match:
                candidate = "http://" + match.group(1)
                try:
                    with opener.open(candidate + "/v1/models", timeout=1) as response:
                        if response.status == 200:
                            gateway_url = candidate
                            break
                except OSError:
                    pass
            time.sleep(0.1)
        check("gateway serves local models endpoint", bool(gateway_url), gateway_url)

        request_cases = [
            (alias, "success", upstream_model, "demo")
            for alias, upstream_model in DEMO_MODEL_ALIASES.items()
        ] + [
            (alias, "failure", upstream_model, "unavailable")
            for alias, upstream_model in UNAVAILABLE_MODEL_ALIASES.items()
        ]
        for alias, outcome, upstream_model, provider_kind in request_cases:
            prompt = f"filtered-export-{alias}-{outcome}"
            status, headers, response = request_json(gateway_url + "/v1/chat/completions", {
                "model": alias,
                "messages": [{"role": "user", "content": prompt}],
                "stream": False,
            })
            request_id = headers.get("X-LLM-Router-Request-ID", "")
            request_ids[(alias, outcome)] = request_id
            expected_status = 200 if outcome == "success" else 502
            response_text = ""
            if isinstance(response, dict):
                choices = response.get("choices", [])
                if choices:
                    response_text = choices[0].get("message", {}).get("content", "")
            upstream_requests.append({
                "alias": alias,
                "outcome": outcome,
                "provider": provider_kind,
                "upstream_model": upstream_model,
                "prompt": prompt,
                "status": status,
                "request_id": request_id,
                "response": response,
            })
            check(
                f"gateway records {alias} {outcome} request",
                status == expected_status and bool(request_id)
                and (outcome != "success" or prompt in response_text),
                {"status": status, "request_id": request_id, "upstream_model": upstream_model},
            )
        check("two requests succeed through the repository demo provider", len([
            item for item in upstream_requests
            if item["provider"] == "demo" and item["status"] == 200
        ]) == 2, upstream_requests)
        check("two requests fail against the unavailable configured provider", len([
            item for item in upstream_requests
            if item["provider"] == "unavailable" and item["status"] == 502
        ]) == 2, upstream_requests)

        try:
            from playwright.sync_api import expect, sync_playwright
        except ImportError as error:
            raise RuntimeError("Install Python Playwright first; this script does not download browsers.") from error

        browser_profile = Path(tempfile.mkdtemp(prefix="browser-", dir=tmp_root)).resolve()
        browser_env = runtime_env
        browser_profile_arg = str(browser_profile)
        browser_working_directory = None
        if sys.platform.startswith("linux"):
            browser_env = {
                **runtime_env,
                "TMPDIR": "/proc/self/cwd",
                "TMP": "/proc/self/cwd",
                "TEMP": "/proc/self/cwd",
            }
            browser_profile_arg = f"/proc/self/cwd/{browser_profile.name}"
            browser_working_directory = Path.cwd()
            os.chdir(tmp_root)
        try:
            playwright = sync_playwright().start()
            executable = Path(playwright.chromium.executable_path)
            check("reuse an installed Chromium", executable.is_file(), str(executable))
            check("Chromium profile alias stays inside TMPDIR",
                  Path(browser_profile_arg).resolve() == browser_profile, browser_profile_arg)
            context = playwright.chromium.launch_persistent_context(
                browser_profile_arg,
                headless=True,
                executable_path=str(executable),
                env=browser_env,
                viewport={"width": 1440, "height": 1100},
            )
        finally:
            if browser_working_directory is not None:
                os.chdir(browser_working_directory)
        page = context.pages[0]
        page.set_default_timeout(15000)
        page.on("pageerror", lambda error: browser_errors.append(str(error)))
        page.on("console", lambda message: browser_errors.append(message.text) if message.type == "error" else None)
        page.on("response", lambda response: unexpected_responses.append({
            "status": response.status, "url": response.url,
        }) if response.status >= 500 else None)
        page.on("download", lambda download: browser_downloads.append(download.suggested_filename))

        today = datetime.now(timezone.utc).date()
        date_from = (today - timedelta(days=1)).isoformat()
        date_to = today.isoformat()
        with page.expect_response(lambda response: urlsplit(response.url).path == "/dashboard/api/usage-insights") as initial:
            page.goto(
                f"{gateway_url}/?from={date_from}&to={date_to}#requests",
                wait_until="domcontentloaded",
            )
        total = page.locator("#request-insights-total")
        message = page.locator("#request-insights-message")
        date_from_input = page.locator("#request-insights-from")
        date_to_input = page.locator("#request-insights-to")
        apply_button = page.locator("#request-insights-apply")
        model_select = page.locator("#request-insights-model")
        status_select = page.locator("#request-insights-status")
        keyword_input = page.locator("#request-insights-keyword")
        failure_table = page.locator("#request-insights-failures")
        csv_link = page.locator("#request-insights-csv")

        def assert_view(name, response, aliases):
            check(f"{name}: report API succeeds", response.status == 200, response.status)
            insights = response.json()
            expected_count = len(aliases)
            expected_failures = sum(alias in UNAVAILABLE_MODEL_ALIASES for alias in aliases)
            expected_ids = sorted(request_ids[(
                alias, "failure" if alias in UNAVAILABLE_MODEL_ALIASES else "success",
            )] for alias in aliases)
            expect(total).to_have_text(str(expected_count))
            expect(message).to_contain_text("查询完成")
            expect(page.locator("#request-count")).to_contain_text(f"{expected_count} 次请求")
            expect(page.locator("#request-insights-outcomes")).to_have_text(
                f"成功 {expected_count - expected_failures} · 失败 {expected_failures}",
            )
            expect(page.locator("#request-insights-failure-count")).to_have_text(f"（{expected_failures} 条）")
            check(name, insights["summary"]["requests"] == expected_count
                  and sorted(record["id"] for record in insights["requests"]) == expected_ids
                  and sorted(page.locator("#requests-body .request-model").all_text_contents()) == sorted(aliases),
                  {"request_ids": expected_ids, "summary": insights["summary"]})
            expect(failure_table.locator("tr:not(:has(.table-empty))")).to_have_count(expected_failures)
            if expected_failures:
                expect(failure_table).to_contain_text(ERROR_SUMMARY)
                check(f"{name}: failed requests include safe error summaries", all(
                    failure["error_summary"] == ERROR_SUMMARY for failure in insights["failures"]
                ), insights["failures"])
            else:
                expect(failure_table).to_contain_text("当前筛选范围内暂无失败请求。")
            if not expected_count:
                expect(page.locator("#requests-body .table-empty")).to_have_text("当前筛选范围内暂无请求。")
            return insights

        def apply_filters(name, aliases):
            with page.expect_response(lambda response: urlsplit(response.url).path == "/dashboard/api/usage-insights") as result:
                apply_button.click()
            return assert_view(name, result.value, aliases)

        assert_view("initial date range includes all four routed requests", initial.value, list(ALL_MODEL_ALIASES))
        old_date = (today - timedelta(days=30)).isoformat()
        date_from_input.fill(old_date)
        date_to_input.fill(old_date)
        apply_filters("date-only filter excludes requests outside its date range", [])
        expect(page.locator("#request-insights-model-timings")).to_contain_text("暂无请求数据")
        check("empty results disable CSV export", csv_link.get_attribute("aria-disabled") == "true"
              and csv_link.get_attribute("href") is None
              and csv_link.get_attribute("tabindex") == "-1", {
                  "aria_disabled": csv_link.get_attribute("aria-disabled"),
                  "href": csv_link.get_attribute("href"),
                  "tabindex": csv_link.get_attribute("tabindex"),
              })
        expect(message).to_have_text("查询完成 · 当前筛选无匹配请求，无法导出 CSV。")
        check("empty results show an export explanation without downloading", not browser_downloads, browser_downloads)
        date_from_input.fill(date_from)
        date_to_input.fill(date_to)
        apply_filters("restored date range includes all four routed requests", list(ALL_MODEL_ALIASES))

        expect(model_select.locator("option")).to_have_count(len(ALL_MODEL_ALIASES) + 1)
        check("dashboard discovers all configured model aliases", sorted(
            model_select.locator("option").all_text_contents()[1:]
        ) == sorted(ALL_MODEL_ALIASES), model_select.locator("option").all_text_contents())

        selected_model = next(iter(DEMO_MODEL_ALIASES))
        model_select.select_option(selected_model)
        apply_filters("model-only filter returns the selected demo-provider request", [selected_model])
        model_query = parse_qs(urlsplit(page.url).query)
        check("model filter is preserved in the dashboard URL", model_query == {
            "from": [date_from], "to": [date_to], "model": [selected_model],
        }, model_query)
        with page.expect_response(lambda response: urlsplit(response.url).path == "/dashboard/api/usage-insights") as reloaded_model:
            page.reload(wait_until="domcontentloaded")
        assert_view("reload restores the selected model filter", reloaded_model.value, [selected_model])
        check("reloaded model filter remains selected", model_select.input_value() == selected_model, {
            "selected_model": model_select.input_value(), "url": page.url,
        })

        model_select.select_option("")
        status_select.select_option("failure")
        apply_filters("status-only filter returns both failures", list(UNAVAILABLE_MODEL_ALIASES))

        status_select.select_option("all")
        selected_failure = "filtered-export-alpha-failure"
        expected_request_id = request_ids[(selected_failure, "failure")]
        keyword_input.fill(expected_request_id)
        apply_filters("keyword-only filter matches the request ID", [selected_failure])

        keyword_input.fill(ERROR_SUMMARY)
        apply_filters("keyword-only filter matches safe error summaries", list(UNAVAILABLE_MODEL_ALIASES))

        keyword_input.fill("")
        model_select.select_option(selected_failure)
        status_select.select_option("failure")
        apply_filters("combined model, status, and time filters return one failed request", [selected_failure])

        keyword_input.fill(expected_request_id)
        insights = apply_filters("combined model, status, time, and keyword filters return one row", [selected_failure])
        export_query = parse_qs(urlsplit(csv_link.get_attribute("href")).query)
        expected_filter_query = {
            "from": [date_from], "to": [date_to], "model": [selected_failure],
            "status": ["failure"], "keyword": [expected_request_id],
        }
        check("dashboard deep link and CSV export preserve every active filter", export_query == expected_filter_query
              and parse_qs(urlsplit(page.url).query) == expected_filter_query, {
                  "url_query": parse_qs(urlsplit(page.url).query), "export_query": export_query,
              })

        with page.expect_download(timeout=30000) as download_info:
            csv_link.click()
        download = download_info.value
        csv_path = artifacts / "filtered-requests.csv"
        download.save_as(csv_path)
        with csv_path.open(encoding="utf-8-sig", newline="") as source:
            rows = list(csv.reader(source))
        expected_rows = [CSV_HEADER] + [
            ["" if record.get(field) is None else str(record[field]) for field in CSV_FIELDS]
            for record in insights["requests"]
        ]
        check("CSV contains exactly the displayed filtered requests and all ten fields", rows == expected_rows, rows)
        headers = failure_table.locator("..").locator("thead th").all_text_contents()
        table_rows = failure_table.locator("tr").evaluate_all(
            "rows => rows.map(row => Array.from(row.cells, cell => cell.textContent))",
        )
        displayed_csv_rows = page.evaluate("""rows => rows.map(row => {
            const elapsed = (value, empty) => {
                if (value === '') return empty;
                const milliseconds = Math.max(0, Number(value));
                return milliseconds < 1000 ? `${Math.round(milliseconds).toLocaleString()} ms`
                    : `${(milliseconds / 1000).toFixed(2)} s`;
            };
            const statusCode = Number(row[5]) > 0 ? row[5] : '—';
            return [
                new Date(row[1]).toLocaleString(), row[0], row[2], row[3],
                `${statusCode}${row[9]}`, elapsed(row[6], '—'),
                elapsed(row[7], '—'), elapsed(row[8], '暂无数据'),
            ];
        })""", rows[1:])
        check("CSV data matches the visible eight-column failure table", headers == [
            "时间", "请求 ID", "模型", "服务商", "状态码", "总延迟", "首 Token", "后续输出耗时",
        ] and table_rows == displayed_csv_rows, {"headers": headers, "rows": table_rows})
        page.locator("#requests").screenshot(path=str(artifacts / "filtered-requests.png"))
        check("only the nonempty filtered CSV was downloaded", len(browser_downloads) == 1, browser_downloads)

        date_from_input.fill(date_from)
        date_to_input.fill(date_to)
        model_select.select_option("")
        status_select.select_option("all")
        keyword_input.fill("")
        cleared_insights = apply_filters("clearing model, status, and keyword filters restores all four requests",
                                        list(ALL_MODEL_ALIASES))
        cleared_query = parse_qs(urlsplit(page.url).query)
        check("cleared filters leave only the selected date range in the URL", cleared_query == {
            "from": [date_from], "to": [date_to],
        }, {"query": cleared_query, "request_ids": sorted(
            record["id"] for record in cleared_insights["requests"]
        )})
        page.locator("#requests").screenshot(path=str(artifacts / "cleared-filters.png"))
        check("browser reported no console or page errors", not browser_errors, browser_errors)
        check("browser received no unexpected HTTP 5xx responses", not unexpected_responses, unexpected_responses)
        validation["csv_rows"] = rows
        validation["displayed_failure_rows"] = table_rows
        validation["status"] = "passed"
    except Exception as error:
        validation["error"] = str(error)
        raise
    finally:
        if context is not None:
            context.close()
        if playwright is not None:
            playwright.stop()
        if gateway is not None:
            gateway.terminate()
            try:
                gateway.wait(timeout=5)
            except subprocess.TimeoutExpired:
                gateway.kill()
                gateway.wait(timeout=5)
        if demo_provider is not None:
            demo_provider.terminate()
            try:
                demo_provider.wait(timeout=5)
            except subprocess.TimeoutExpired:
                demo_provider.kill()
                demo_provider.wait(timeout=5)
        shutil.rmtree(runtime, ignore_errors=True)
        if browser_profile is not None:
            shutil.rmtree(browser_profile, ignore_errors=True)
        validation["request_ids"] = {
            f"{alias}-{outcome}": request_id
            for (alias, outcome), request_id in request_ids.items()
        }
        validation["upstream_requests"] = upstream_requests
        validation["browser_errors"] = browser_errors
        validation["unexpected_responses"] = unexpected_responses
        write_json(artifacts / "validation.json", validation)
        write_json(artifacts / "upstream-requests.json", upstream_requests)
        write_json(artifacts / "browser-http-errors.json", unexpected_responses)
        (artifacts / "browser-errors.log").write_text("\n".join(browser_errors), encoding="utf-8")

    print(f"Router filtered export smoke passed; evidence: {artifacts}")


if __name__ == "__main__":
    run()
