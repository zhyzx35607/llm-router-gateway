# 大语言模型路由网关

这是一个用 Go 编写的轻量级 OpenAI 兼容模型网关。应用连接网关的统一接口后，即可调用配置好的模型；仪表盘提供模型路由、请求调试与记录、对话工作区，以及按 API 客户端、日期和模型查看调用用量与估算费用。

从源码运行需要 Go 1.22 或更新版本。仓库附带 Ollama、OpenAI 和本地演示配置：可按[安装与一键启动](#安装与一键启动)连接 Ollama 或真实兼容服务，也可以先运行[无密钥双模型演示](#无密钥双模型演示)，在浏览器调试页并排查看两个本地端点的示例回答。双模型演示还需要 Python 3，不需要模型 API 密钥、外部服务或下载模型。

只想在本机比较两个固定示例模型并保存报告，可直接按[本地双模型对比与导出报告](#本地双模型对比与导出报告)操作。

要用本地需求说明比较已配置的两个模型并导出 Markdown，可参阅[需求说明模型对照](#需求说明模型对照)。

如需检查模型路由顺序，可运行[路由经过浏览器验收](#路由经过浏览器验收)，同样不需要模型 API 密钥或下载模型。准备调用真实模型时，请参阅[真实提供方配置](#真实提供方配置)。

已有 OpenAI 兼容聊天请求时，可在[主仪表盘从 cURL 导入](#主仪表盘从-curl-导入)，查看解析出的请求内容并手动发送。命令文本只用于导入，不会在网页中执行。

## 本地双模型对比与导出报告

可以用网关和两个本地演示端点并排比较模型回答，再从主仪表盘导出 Markdown。演示需要 Go 1.22 或更新版本和 Python 3，不需要服务商密钥，也不会连接真实模型或产生 API 费用。在仓库根目录打开三个终端。

在终端 1 启动第一个演示端点：

```sh
python3 scripts/demo_provider.py --name 本地演示一 --port 9011 --latency-ms 30 --echo-prompt
```

在终端 2 启动第二个演示端点：

```sh
python3 scripts/demo_provider.py --name 本地演示二 --port 9012 --latency-ms 30 --echo-prompt
```

在终端 3 启动网关：

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

打开[主仪表盘的模型对照](http://127.0.0.1:8080/#model-compare)，选择 `budget` 和 `rapid`，输入一个共同问题，然后点击“开始对照”。核对确认框中的问题和模型后点击“确认并对照”。两个回答显示后，点击“导出对比结果”即可下载 Markdown 文件 `模型对照.md`。

可以运行以下冒烟脚本，自动检查完整的 Markdown 导出流程：

```sh
python3 scripts/smoke_router_comparison_markdown.py
```

冒烟脚本需要已安装 Python Playwright，并会复用当前配置的 Chromium 浏览器；它会把脱敏截图、诊断记录和 Markdown 文件写入临时目录（遵循 `$TMPDIR`）。如需保留到指定临时目录，可运行：

```sh
artifact_dir="$(mktemp -d)"
MODEL_COMPARE_ARTIFACT_DIR="$artifact_dir" python3 scripts/smoke_router_comparison_markdown.py
printf '验收产物：%s\n' "$artifact_dir"
```

## 快速开始

### 开发者快速试聊与本地验证

本地演示需要 Go 1.22 或更新版本和 Python 3。首次运行 Go 命令时可能需要联网下载依赖。请确认本机 9011 和 8080 端口可用，在仓库根目录打开两个终端。

1. 在第一个终端启动本地 OpenAI 兼容演示服务，使用 9011 端口。

   ```sh
   python3 scripts/demo_provider.py --name 本地演示 --port 9011 --latency-ms 30 --echo-prompt
   ```

2. 在第二个终端使用演示配置启动网关，使用 8080 端口。演示配置中的服务商 API 密钥留空即可。

   ```sh
   go run ./cmd/llm-router --config examples/demo.yaml
   ```

3. 打开“连接自检”，在“真实聊天试聊”中点击“读取模型列表”，选择 `budget`，输入消息并点击“发送消息”。页面逐段显示本地演示服务的示例回答。展开“查看本次请求的路由详情”可核对实际调用的上游和 HTTP 状态。[打开连接自检](http://127.0.0.1:8080/#connection-check)
4. 试聊结束后，在两个终端分别按 `Ctrl+C` 停止进程。

此处只启动了 9011 端口的 `budget` 上游；配置中的 `rapid` 也会出现在模型列表中，但需要按[无密钥双模型演示](#无密钥双模型演示)另行启动 9012 端口的演示端点才能调用。模型列表只反映网关配置，不代表上游已经可用。页面打不开时先检查网关终端的启动日志和 8080 端口；`budget` 请求失败时再检查 9011 端口的演示服务终端，并结合页面中的实际路由详情定位失败位置。

“真实聊天试聊”会发送聊天请求；上述本地演示只返回协议示例，不调用真实模型，也不产生真实模型 API 费用。如果改用连接真实模型服务的配置，请求可能消耗令牌并由服务商收费；本地演示不需要填写服务商 API 密钥。

上游返回 HTTP 错误或流式响应中断时，页面会显示错误；流中断时会保留本轮问题和已收到的部分回答，并标记回答未完成。失败后可点击“重新发送”，按表单中当前选择的模型和消息发起一条新的完整流式请求；它不会续传上一次请求，且会清除之前的部分回答。连接真实模型服务时，每次重新发送都可能消耗令牌并产生费用。

要自动验证控制台试聊的流式回答、上游错误反馈、流中断和手动重新发送，需要 Go 1.22 或更新版本、Python 3、Bash，以及当前 `python3` 环境中的 Playwright 和可启动的 Chromium。脚本不会自动安装这些依赖；请优先复用已有虚拟环境和 `PLAYWRIGHT_BROWSERS_PATH`，缺少依赖时参照[连接自检三路径浏览器验收](#连接自检三路径浏览器验收)准备环境。在仓库根目录运行：

```sh
bash scripts/smoke_console_chat.sh
```

脚本会自行构建网关，并使用临时端口启动网关和本地测试服务，不依赖上面手动启动的进程，也不会访问真实服务商或产生真实模型费用。无论成功或失败，包装脚本都会打印保留的产物目录；默认位于 `${TMPDIR:-/tmp}` 下，也可通过 `CONSOLE_CHAT_ARTIFACT_DIR` 指定。失败时先看终端输出和 `failure.log`，再查看 `validation.json` 中的状态、检查项和 `build_output`，以及 `gateway.log`、`browser-events.json`、`upstream-requests.json` 和已生成的截图；不要将浏览器依赖或网关构建失败误判为聊天功能失败。

#### 流式失败后重试恢复冒烟

可单独运行 CI 使用的恢复冒烟，验证控制台遇到首次上游 HTTP 503 后显示错误和实际路由详情，点击“重新发送”后逐段显示回答并正常结束。需要 Go 1.22 或更新版本、Python 3、当前 Python 环境中的 Playwright，以及该环境可启动的 Chromium；脚本自行构建网关并启动本地协议夹具，不需要预先启动服务或真实 API 密钥。在仓库根目录运行：

```sh
python3 -B scripts/smoke_router_streaming_ci_recovery.py
```

成功时终端会报告 `passed` 和产物目录；默认目录位于系统临时目录。可通过 `ROUTER_STREAMING_CI_RECOVERY_ARTIFACT_DIR` 指定产物目录，但该目录必须位于 `$TMPDIR`（未设置或为空时为系统临时目录）之下。产物包括 `validation.json`（状态与逐项检查）、`browser-events.json`、`upstream-requests.json`、`gateway.log`、`exit-code.txt` 和 `upstream-error.png`、`recovery-partial.png`、`recovery-completed.png` 截图；失败时另有 `failure.log`。仅在浏览器页面已创建且仍可用时，脚本才会尝试保存 `final-page.png`，因此构建或浏览器启动失败时没有截图是正常的。

夹具固定按首次请求返回 503、重新发送后的请求返回本地 SSE 流，不覆盖其他上游错误、真实提供方行为或模型回答质量，因此这只是协议与页面恢复链路冒烟，不是模型质量或真实服务商验收。失败时先看终端输出、`exit-code.txt` 和 `failure.log`，再按失败阶段排查：

- 缺少 Playwright 时，确认运行脚本的 `python3` 来自安装了该包的环境。Chromium 无法启动时，先检查启动错误、`PLAYWRIGHT_BROWSERS_PATH`、可执行权限和系统依赖；仅在缺少匹配的浏览器时，才在同一环境运行 `python3 -m playwright install chromium`，不要默认重新下载。
- Go 构建失败时，查看 `validation.json` 中的 `build_output`；此脚本不会单独生成 `build.log`。网关未就绪或提前退出时，查看已生成的 `gateway.log`。
- 页面或流式恢复断言失败时，对照 `validation.json` 的检查项、`browser-events.json`、`upstream-requests.json` 和已有截图，确认请求是否发出、夹具是否收到请求以及响应是否逐段显示，不要用延长等待或反复重试掩盖错误。

CI 的 `router-streaming-ci-recovery-smoke` 附件中，`run.log` 由工作流 shell 重定向脚本输出生成，不是 Python 脚本自行写入；本地需要该文件时应自行保存标准输出和标准错误。CI 日志和其他验收产物只对应其所属的那次工作流运行及源码版本，不代表之后源码的结果；检查当前代码时请重新运行上述命令。

### 无密钥双模型演示

此演示使用两个本地 OpenAI 兼容测试端点和 `examples/demo.yaml` 中的 `budget`、`rapid` 模型别名。它不连接外部服务，也不需要 API 密钥或模型下载。测试端点会回显提示词并返回示例回答，不会生成真实模型回答。需要 Go 1.22 或更新版本、Python 3；首次运行 `go run` 时可能需要联网下载 Go 模块。请先确认 9011、9012 和 8080 端口可用。

在仓库根目录打开三个终端，分别运行以下命令并保持进程运行。终端 1 启动预算端点（端口 9011）：

```sh
python3 scripts/demo_provider.py --name 预算演示 --port 9011 --latency-ms 100 --echo-prompt
```

终端 2 启动快速端点（端口 9012）：

```sh
python3 scripts/demo_provider.py --name 快速演示 --port 9012 --latency-ms 30 --echo-prompt
```

终端 3 启动网关（页面端口 8080）：

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

打开 [http://127.0.0.1:8080/#playground](http://127.0.0.1:8080/#playground)，在“请求调试台”的“模型对照”区域选择 `budget` 和 `rapid`，输入一个共同问题，然后点击“多模型对照”。确认框会列出问题、系统提示词（如有）及目标模型；核对后点击“确认并对照”。页面会并排显示两个本地端点的示例回答和耗时。结束后在三个终端分别按 `Ctrl+C` 停止进程。

该操作按所选模型分别建立独立的 `POST /v1/chat/completions` 请求。选择 `budget` 和 `rapid` 时，网关会向 9011 和 9012 各发起一次请求，共两次；请求并行执行，结果和上游用量分别显示。两个端点只返回本地示例回答，演示请求留在本机，不连接外部服务商。页面会按 `examples/demo.yaml` 中的单价计算费用估算。

真实 Chromium 浏览器验收、实际请求模型与上游模型映射、回答归属、耗时以及单侧 HTTP 429/504 错误的脱敏截图和 JSON 摘要见[`双模型本地浏览器验收证据`](docs/acceptance-artifacts/two-model-playground/README.md)。可直接运行 `python3 scripts/smoke_two_model_playground.py` 重现这三条路径；该脚本会自行启动两个本地 OpenAI 兼容上游和临时网关，不需要 API 密钥。

`examples/demo.yaml` 为 `budget` 配置输入 `$0.00015 / 1K tokens`、输出 `$0.0006 / 1K tokens`，为 `rapid` 配置输入 `$0.001 / 1K tokens`、输出 `$0.002 / 1K tokens`。费用按输入和输出令牌分别计算后相加：

```text
单个模型费用 = 输入令牌数 ÷ 1000 × 输入单价
             + 输出令牌数 ÷ 1000 × 输出单价
```

例如同一次调用返回输入 1000、输出 500 个令牌时，`budget` 的估算为 `1000 ÷ 1000 × 0.00015 + 500 ÷ 1000 × 0.0006 = $0.00045`，`rapid` 的估算为 `1000 ÷ 1000 × 0.001 + 500 ÷ 1000 × 0.002 = $0.002`，两个模型合计 `$0.00245`。这是按演示配置和假设用量得到的估算，实际页面以每个上游响应返回的完整用量为准。

### 连接自检三路径浏览器验收

三路径验收会自行启动网关、Chromium 和两个本地 OpenAI 兼容协议夹具，在控制台的 `/#connection-check` 发送试聊消息。夹具使用固定的本地示例响应，验收页面状态和网关实际尝试过的上游。

- `direct` 中，主上游返回 HTTP 200，网关只尝试主上游，页面逐段显示回答。
- `fallback` 中，主上游返回 HTTP 503，备用上游返回 HTTP 200，页面显示回答和两次路由尝试。
- `all-fail` 中，主上游返回 HTTP 503，备用上游返回 HTTP 429，页面显示错误和未完成状态，并清空上一次回答。

需要 Go 1.22 或更新版本、Python 3、Python Playwright 和版本匹配的 Chromium。保留现有的 `PLAYWRIGHT_BROWSERS_PATH` 设置并复用已安装的 Chromium。预装验收环境使用 `/root/.cache/ms-playwright`。若该缓存已存在且变量尚未设置，运行 `export PLAYWRIGHT_BROWSERS_PATH=/root/.cache/ms-playwright`。

若其他环境缺少 Python Playwright，可用 `venv` 和 `pip` 在临时目录安装。

```sh
pw_dir="$(mktemp -d "${TMPDIR:-/tmp}/router-playground-playwright.XXXXXX")"
python3 -m venv "$pw_dir/venv"
. "$pw_dir/venv/bin/activate"
python3 -m pip install playwright
```

在同一终端、仓库根目录运行验收。

```sh
check_dir="$(mktemp -d "${TMPDIR:-/tmp}/router-playground-check.XXXXXX")"
python3 -B scripts/smoke_router_request_playground.py --output-dir "$check_dir/artifacts"
```

该入口调用 `scripts/smoke_router_playground.py`，与 CI 的“核验控制台试聊三条路径”运行同一套检查。`--output-dir` 指定产物目录，省略时脚本会新建临时目录并打印路径。通过时 `validation.json` 的 `status` 为 `passed`，`exit-code.txt` 为 `0`。三条路径均保存等待态和最终态截图（`*-waiting.png` 与 `*-final.png`），两条成功路径另有 `*-streaming.png`。CI 上传的 `router-playground-browser-smoke` 还包含终端输出 `smoke.log`。

失败时先查看终端输出、`failure.log` 中的异常类型，以及 `validation.json` 中的检查项和已完成路径。再按相应阶段核对产物。

1. 构建失败或超时，查看 `build.log`，核对 Go 工具链与依赖安装情况。
2. 构建通过后网关未就绪，查看 `gateway.log` 中的启动错误、监听地址和端口。
3. 网关已就绪但浏览器无法启动，在同一终端检查当前 Python 和 Playwright。脚本启动 `chromium.executable_path` 指向的 Chromium。

   ```sh
   python3 -B - <<'PY'
   import os
   import sys
   from importlib.metadata import version
   from pathlib import Path

   import playwright
   from playwright.sync_api import sync_playwright

   print("Python:", sys.executable)
   print("Playwright:", version("playwright"), playwright.__file__)
   print("PLAYWRIGHT_BROWSERS_PATH:", os.environ.get("PLAYWRIGHT_BROWSERS_PATH"))
   with sync_playwright() as pw:
       executable = Path(pw.chromium.executable_path)
       print("Chromium:", executable)
       print("Exists:", executable.is_file())
       print("Executable:", os.access(executable, os.X_OK))
   PY
   ```

   对照输出路径中的 `chromium-<revision>` 和缓存中的同名目录。若版本不匹配，切换到与预装 Chromium 匹配的 Playwright 环境。文件存在但不可执行时，核对权限。若路径和权限正常，在 Linux 上对该可执行文件运行 `ldd`，查看是否有标为 `not found` 的系统库。
4. 页面打开后试聊失败，对照 `browser-events.json` 中的请求和 HTTP 状态与 `upstream-requests.json`、`upstream.log` 中的上游接收记录。结合阶段截图和可用的 `failure.png` 查看页面状态。
5. 收尾时查看 `exit-code.txt` 和 `cleanup.json`，核对退出码、进程停止及临时运行目录清理情况。

### 真实提供方配置

`examples/openai.yaml` 已配置 OpenAI 的 `cloud` 和 `cloud-4.1-mini` 两个模型，分别映射到上游 `gpt-4o-mini` 和 `gpt-4.1-mini`。将有权限调用这两个模型的密钥放入环境变量并启动网关：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开上面的“模型对照”页面，选择 `cloud` 和 `cloud-4.1-mini` 并提交共同问题。每个模型都会产生一次真实上游请求，可能产生费用。密钥通过 `OPENAI_API_KEY` 环境变量提供，由配置中的 `${OPENAI_API_KEY}` 引用。客户端请求使用模型别名，不要把服务商密钥填入聊天请求或模型别名。

发起真实请求后，可在主仪表盘顶部选择“调用趋势”，或直接打开 [http://127.0.0.1:8080/#usage-trends](http://127.0.0.1:8080/#usage-trends)，按日期范围和模型查看调用及错误趋势。

#### 需求说明模型对照

在仓库根目录设置可调用示例中两个模型的 API 密钥并启动网关：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开[主仪表盘模型对照](http://127.0.0.1:8080/#model-compare)，可使用仓库中的虚构示例 [`examples/document_comparison/requirements-sample.md`](examples/document_comparison/requirements-sample.md)，也可选择本地 UTF-8 编码的 `.txt` 或 `.md` 需求说明。在界面中预览已选内容，并可替换或移除文件。

输入希望模型处理的问题，点击“开始对照”，先检查确认框中的问题、材料和目标模型，再点击“确认并对照”。只有确认后，所选文件内容才会随对照请求发送给两个模型。此功能不会建立文档库；使用真实模型时，请求会发送给服务商并可能产生费用。回答完成后点击“导出对比结果”，浏览器会将 Markdown 文件下载到默认下载目录。

完成的对照记录会保存在当前浏览器中，最多保留 20 条；记录包含问题、材料全文和模型回答。移除当前材料不会删除已有记录，可在模型对照页选择并删除对应记录。

使用其他 OpenAI 兼容服务商时，复制 `examples/openai.yaml`，按服务商提供的信息修改 `base_url`、`api_key` 环境变量名及每个模型的上游 `model` ID。`alias` 是客户端和仪表盘使用的网关模型名。配置可以包含一个或多个提供方，每个提供方可配置多个模型；例如跨提供方比较时，网关配置格式见[模型对照](#模型对照)。

### 上游端点检查

配置好提供方后，可先用端点检查验证上游模型目录接口是否可访问。命令行默认检查配置中的全部目标；传入 `--provider` 可只检查指定提供方：

```sh
go run ./cmd/llm-router endpoint-check --config examples/openai.yaml
go run ./cmd/llm-router endpoint-check --config examples/openai.yaml --provider openai
```

每个目标固定 5 秒超时；任一目标检查失败时，CLI 以非零状态退出。重新运行 CLI 会重新读取 YAML 配置和当前环境变量。

启动网关后，可从主仪表盘顶部的“路由目标检查”入口，或直接打开 `/#endpoint-check`，选择全部目标或单个已配置服务商，再点击“检查连通性”。页面调用 `POST /dashboard/api/endpoint-check`；省略 `provider` 时检查全部目标，指定 `provider` 时只检查对应目标。检查会向各服务商配置的 `base_url` 下的 `/models` 发送 `GET` 请求，验证端点是否可访问及其接口是否接受请求，不会运行模型推理或提交真实对话请求。

每个目标独立设置 5 秒请求超时；检查全部目标时并行探测。结果卡片显示状态、HTTP 状态码（无响应时显示“未收到响应”）、耗时和提示信息。网络故障或超时显示“暂时不可达”，无效地址、认证失败、接口不存在等配置或访问问题会显示“配置错误”，可按提示检查网络、`base_url`、API Key 和权限。若未配置可检查的服务商，面板会提示“没有发现可检查的已配置服务商”且无法开始检查。修改 YAML 或凭据环境变量后，需使用更新后的环境重启网关，再点击“重新检查”；网络恢复后也可直接重新检查。

服务商 API Key 由网关从配置中读取，并仅在需要时用于服务端的 `/models` 请求；浏览器请求只提交服务商名称，检查结果不会返回或显示密钥。该检查不等同于下方“连接自检”中的聊天测试；它不验证聊天生成权限、额度或推理服务是否可用。若要确认真实对话请求，请在“连接自检”中单独发送测试请求，该操作会调用真实模型并可能消耗令牌或产生费用。

可用本地模拟服务验证端点检查流程，需要 Go、Python 3、`curl`、Python Playwright 及其 Chromium 浏览器：

```sh
bash scripts/smoke_provider_connectivity.sh
```

该冒烟脚本不需要真实服务商凭据，也不调用真实模型。完整的命令行、网页操作及故障排查说明见[上游端点检查快速指南](docs/endpoint-check-quickstart.md)。

### 控制台模型连通性检查

启动网关并打开主仪表盘，在右侧“可用模型”区域选择已配置的模型别名，然后点击“检查连通性”。页面会通过 `POST /dashboard/api/model-health-check` 请求网关检查所选模型，结果显示目录检查状态、检查耗时和中文建议。未配置或无法唯一匹配的模型会直接提示检查模型别名和配置。未配置模型的耗时显示“未执行”。

检查只会由网关向该模型所属服务商的 `base_url` 下 `/models` 发送一次 `GET` 请求，并确认上游返回的模型列表中是否包含对应模型 ID；不会发送聊天提示词或调用模型生成。单次上游请求超时为 5 秒，模型存在且响应耗时达到 1 秒时显示“响应较慢”。服务商可能按自己的策略对模型目录请求计费。检查成功不代表聊天生成权限、额度或推理服务一定可用；需要验证完整对话流程时，请使用上方“连接自检”中的真实聊天试测。

服务商 API Key 仅由网关用于服务端上游认证，不会发送到浏览器，也不会出现在检查响应或页面提示中。上游连接失败、认证失败或模型未列出时，控制台只显示通用中文排查建议，不呈现上游原始错误内容。

可用本地模拟上游验证成功、慢响应、上游拒绝访问、断连及未配置模型的 API 和控制台页面反馈。需要 Go 1.22 或更新版本、Python 3、`curl`、Python Playwright 及已安装的 Chromium 浏览器；无需真实凭据或外网服务：

```sh
bash scripts/smoke_upstream_connectivity.sh
```

该命令会启动本地网关和可控上游服务，在真实控制台中逐项检查已配置模型，并验证成功、失败、耗时展示及凭据脱敏；原有 `scripts/smoke_model_health_check.sh` 命令继续可用。

### 首次配置与连接自检

首次接入时，先从服务商文档确认 OpenAI 兼容 API 的 `base_url`、认证方式和可用模型 ID。`base_url` 应包含服务商要求的路径前缀（例如 `https://api.openai.com/v1`）；模型配置里的 `model` 填上游实际 ID，`alias` 则是客户端和仪表盘使用的网关模型名。本仓库 OpenAI 示例的上游 ID 为 `gpt-4o-mini` 和 `gpt-4.1-mini`，Ollama 示例使用 `qwen2.5:7b`；这些只是示例配置，实际可用模型和账号权限以服务商为准。

启动网关后，打开 [http://127.0.0.1:8080/#connection-check](http://127.0.0.1:8080/#connection-check)，在“连接自检”的“真实聊天试聊”面板点击“读取模型列表”。这一步通过 `GET /v1/models` 读取网关配置中的模型别名，不会查询上游模型目录或发送上游请求。选择一个别名、输入自定义问题后，显式点击“发送消息”，面板才会向网关发送一次流式 `POST /v1/chat/completions`，并逐段显示回答。连接真实上游时，测试会调用真实模型、消耗令牌并可能产生费用；网页无需填写服务商 API 密钥，密钥应通过环境变量等安全方式提供给网关。

发送后页面显示“正在等待模型响应…”，并暂时禁用模型选择、消息输入和发送按钮；新请求会清除上一条回答和路由详情，避免把旧结果当成本次成功。收到完整结束标记后显示“回答完成”；请求失败、连接中断或响应未完整结束时显示中文错误及“回答未完成”，可按提示检查配置、凭据、服务商状态或网关日志后“重新发送”。中断时已收到的部分回答会保留；全部上游在返回正文前失败时，不会显示上一条成功回答。

展开“查看本次请求的路由详情”，可按实际尝试顺序查看模型别名、上游名称、上游模型 ID、HTTP 状态（如有）、结果和逐次耗时。这些是本次请求真正执行的上游尝试，不是配置中的候选列表；主上游成功时不会把未调用的备用上游列为已尝试。流式尝试的结果和耗时是在上游响应开始时（读取到首行响应）记录的，表示“流式连接已建立”，不等同于回答完成，也不是从点击发送到完整回答结束的端到端耗时。请求端到端总耗时会显示在状态消息中，应以回答状态和总耗时区分是否完成与完整请求用时。

“服务商状态”面板（`/#provider-health`）是另一项可选诊断，并非连接自检的后台步骤。只有手动点击“立即检查”时，它才会使用配置的上游密钥请求各个 `base_url` 下的 `/models`，比对上游目录与已配置的模型；单次探测超时为 5 秒。该目录探测不验证聊天生成权限、额度或推理服务是否可用。

### 真实服务商浏览器探针

手动验收真实上游需要 Go 1.22 或更新版本、服务商配置和有权限的 API Key。以 OpenAI 示例为例，在仓库根目录启动网关：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

在浏览器打开[服务商实时探测](http://127.0.0.1:8080/#provider-live-probe)，点击“读取服务商模型”，选择具体服务商和模型，输入测试消息并点击“发送探测”。请求只在手动点击后发送，会直接检查所选上游，不会自动探测或改变正常请求路由；它不验证路由策略或故障切换。真实调用可能消耗令牌、额度并产生费用。页面不需要也不应填写服务商密钥，密钥只由网关在服务端读取；仅在本机或受控网络中运行网关，不要将未受保护的管理页面暴露到公网。

本地浏览器冒烟需要 Go 1.22 或更新版本、Python 3、Python Playwright 和 Chromium；若尚未安装 Playwright，可在临时虚拟环境安装：

```sh
probe_dir="$(mktemp -d "${TMPDIR:-/tmp}/provider-live-probe-playwright.XXXXXX")"
python3 -m venv "$probe_dir/venv"
. "$probe_dir/venv/bin/activate"
python3 -m pip install playwright
python3 -m playwright install chromium
```

在仓库根目录直接运行以下命令即可验证浏览器探针，无需先启动网关、无需真实服务商凭据：

```sh
python3 scripts/smoke_provider_live_probe.py
```

该脚本使用本地 fixture 和临时网关，不访问真实服务商，也不会产生真实模型费用。截图、日志及验收记录默认保存在 `$TMPDIR` 下的临时产物目录（未设置时使用系统默认临时目录）；运行输出会显示实际目录路径。

普通成功、逐段流式成功和上游失败的截图、完整日志及最终提交核验方式，见[服务商实时探测验收](docs/provider-live-probe-acceptance.md)。

### 安全与故障排查

仓库示例中的 `server.address: ":8080"` 会监听所有网络接口。仅本机使用时，建议改为 `127.0.0.1:8080`；如需远程访问，应限制网络入口并放在有访问控制的反向代理后。网关的客户端 API 密钥目前仅用于区分调用方和统计用量，并不验证身份；不要把网关直接暴露到不可信网络。上游密钥应通过环境变量注入，不要提交到配置文件或代码仓库。

若无法读取模型列表，先确认网关正在运行，并确认配置中至少存在一个服务商模型。若发送测试请求失败，可按响应状态和错误信息排查：

- **400**：确认所选模型支持聊天补全。
- **401/403**：检查网关访问权限、上游密钥环境变量及服务商配置；不要在页面中填写服务商密钥。
- **404**：确认所选模型已在网关配置中启用，或改选其他模型。
- **408/504 或 5xx**：检查 `base_url`、网络连接和网关日志。可手动使用“服务商状态”面板诊断上游 `/models`，但该检查不代替聊天测试。
- **429**：检查网关或服务商的额度和速率限制，等待限流窗口恢复后重试。再次发送测试也会再次调用真实模型。

本地模拟上游冒烟脚本会启动真实网关，验证模型列表、聊天转发及仪表盘连接自检流程；它不访问真实服务商，也不会调用真实模型。需要 Go、Python 3、Python Playwright 和 Chromium：

```sh
bash scripts/smoke_connection_check.sh
```

脚本使用本地模拟上游覆盖成功、401、429 和延迟超过页面 65 秒等待上限的请求超时；不需要真实服务商凭据。浏览器超时会取消真实网关请求，脚本等待时间约为 65 秒。产物（脱敏日志、请求记录、验收结果和仪表盘截图）写入 `$TMPDIR` 下的临时目录；详细步骤见[连接自检验收](docs/connection-check-acceptance.md)。

### 查看命令行帮助

命令行帮助会列出程序用途、参数说明和默认值。启动主网关及其请求调试台的帮助：

```sh
go run ./cmd/llm-router --help
```

主网关默认读取 `examples/ollama.yaml`；可用 `--config` 指定自己的 YAML 配置。批量请求子命令有单独的帮助，其中列出 CSV 输入、模型别名、输出文件和失败行重试参数：

```sh
go run ./cmd/llm-router batch --help
```

查看已保存的上游路由尝试统计，可按服务商和上游模型查看尝试次数、成功率与平均耗时。日期按 UTC 统计并包含首尾两天；省略日期时默认最近 7 天（含今天）：

```sh
go run ./cmd/llm-router usage-report --config examples/openai.yaml
go run ./cmd/llm-router usage-report --config examples/openai.yaml --from 2025-03-01 --to 2025-03-07
```

### 按模型查看请求用量摘要

`request-usage-summary` 按网关模型别名汇总已保存请求，显示请求数、成功数、失败数、成功率、平均/最小/最大耗时及延迟样本数，以及输入、输出、总令牌和缓存输入令牌的可用合计与覆盖请求数。每条请求记录只计一次，不按故障切换中的上游尝试重复计数。状态为 `completed` 且 HTTP 状态码低于 400 时计为成功；缺少状态时以 HTTP 200–399 判断。

`--from` 和 `--to` 使用 `YYYY-MM-DD`，按 UTC 包含首尾日期；均省略时默认最近 7 个 UTC 日期（含今天），仅指定 `--to` 时从该日期前 6 天起，仅指定 `--from` 时到今天，开始日期不得晚于结束日期。`--model` 精确筛选模型别名：

```sh
go run ./cmd/llm-router request-usage-summary --config examples/openai.yaml
go run ./cmd/llm-router request-usage-summary --config examples/openai.yaml --from 2026-12-10 --to 2026-12-16 --model cloud
```

命令只读取 `usage_costs` 路径对应的 `.jsonl` 请求记录（将该路径扩展名替换为 `.jsonl`）；相对路径以配置目录为基准，未设置时默认读取配置文件同目录的 `usage-costs.jsonl`。无需价格表文件或运行中的网关，也不会请求上游服务。缺失或负值的延迟、令牌字段视为未知，各令牌字段独立累加，不互相推算；表格同时统计有效用量和用量未知的请求数。输出不含请求 ID、密钥 ID、服务商、请求或响应正文及凭据。

使用隔离的本地记录验证日期边界、按模型汇总、空范围、脱敏与只读行为（需要 Go 和 Python 3）：

```sh
bash scripts/smoke_usage_summary.sh
```

### 导出脱敏请求明细

`request-csv --config <配置文件> [--from YYYY-MM-DD] [--to YYYY-MM-DD]` 将已保存的单次请求元数据以 CSV 写到标准输出，可用 `>` 保存为文件。日期按 UTC 筛选，包含首尾两天；两个日期均省略时默认最近 7 个 UTC 日期（含今天），仅指定 `--to` 时从该日期前 6 天起，仅指定 `--from` 时到今天（UTC），`--from` 不得晚于 `--to`：

```sh
go run ./cmd/llm-router request-csv --config examples/openai.yaml
go run ./cmd/llm-router request-csv --config examples/openai.yaml --from 2026-12-10 --to 2026-12-16 > requests.csv
```

命令根据配置中的 `usage_costs` 路径查找价格表和对应的持久化请求记录；未设置时默认使用配置文件同目录的 `usage-costs.json` 价格表及 `usage-costs.jsonl` 请求记录。需已有网关保存的记录，导出时无需网关正在运行。

CSV 包含请求 ID、请求时间、模型/服务商、状态和 HTTP 状态码、延迟、输入/输出/缓存/总令牌数，以及按当前价格表估算的可用费用。缺失的令牌数、延迟和费用留空，与数值 `0` 区分。没有匹配记录时，标准输出仅包含 CSV 表头，标准错误输出提示“所选日期范围内没有匹配的请求记录；CSV 仅包含表头。”。

导出不包含提示词、请求或响应正文、API 密钥及其他凭据；命令无需交互输入或服务商凭据，也不会向上游发送请求。模型、服务商和请求 ID 等元数据仍可能识别业务，请按敏感数据保管导出文件。

使用隔离的本地请求记录验证真实 CLI、日期边界、空范围提示和敏感字段排除（需要 Go 和 Python 3）：

```sh
bash scripts/smoke_request_csv_export.sh
```

### 模型健康概览

`model-health` 从配置对应的本地历史记录中按服务商和上游模型汇总调用表现，不会向上游发送请求。表格列出服务商、上游模型、请求次数、成功率、平均延迟和中位延迟；启用故障切换时，每次上游尝试分别计数。没有可用的延迟样本时显示“未知”。日期使用 `YYYY-MM-DD`，按 UTC 统计且包含首尾两天；省略日期时默认最近 7 个 UTC 日期（含今天），`--from` 不得晚于 `--to`。

```sh
go run ./cmd/llm-router model-health --config examples/openai.yaml
go run ./cmd/llm-router model-health --config examples/openai.yaml --from 2026-12-10 --to 2026-12-16
```

所选日期范围没有匹配记录时，命令会提示“所选日期范围内没有模型健康记录”，而不列出模型行。

独立模型对照服务、其费用预估命令及模型对照 CLI 也提供帮助：

```sh
go run ./cmd/gateway --help
go run ./cmd/gateway estimate --help
go run ./cmd/model-compare --help
```

独立服务默认使用仓库附带的本地 fixture 配置；模型对照 CLI 默认连接 `http://127.0.0.1:8088`，可用 `--url`、`--models`、`--prompt` 和 `--format` 指定服务地址、模型、问题及输出格式。运行本地服务、配置真实提供方和导出结果的步骤见[模型对照 CLI 与 API 快速开始](docs/model-compare-cli-api.md)。

## 功能

- 通过 `POST /v1/chat/completions` 调用多个上游模型，支持路由策略及按模型配置的有序故障切换。
- 为常用模型设置易懂的友好名称，在仪表盘管理启用状态和现有模型映射，并在兼容请求、模型试用和请求记录中查看实际模型 ID。
- 在仪表盘收藏或取消收藏已配置模型，从常用模型列表提交真实试问，并查看回答、实际使用模型和请求耗时。
- 通过 `POST /v1/audio/transcriptions` 将录音转成文字，并沿用已配置的上游认证与模型路由。
- 在调试台选择转写模型、上传录音、试听原音、复制转写文本或下载 TXT。
- 在仪表盘中把同一个问题并行发送给二到四个已配置模型，并排比较回答、首段响应时间、总耗时、上游用量和可估算费用；可保存并重新打开浏览器本地记录，或导出 CSV、Markdown。
- 在仪表盘的“速度对比”中选择至少两个已配置模型，对同一个问题发起真实流式请求，查看 HTTP 状态、首字延迟、总耗时和返回内容，并复制完整对比结果。
- 在“提示词费用估算”中粘贴提示词，查看各已配置模型的预估令牌数与调用费用，并可从估算结果选择模型发起真实网关请求。
- 在“模型试用”页面创建并保存本地对话，可重命名、删除、恢复会话；保存包含系统提示词、用户提示词和变量的模板，载入后可在多个模型间复用同一模板并沿用会话上下文。
- 在仪表盘中查看请求状态、令牌用量、延迟和估算费用。
- 在主仪表盘的“调用趋势”中按日期范围和模型查看真实请求的调用次数、失败请求数、错误率、每日错误率、平均响应耗时和总令牌趋势，并汇总输入、输出令牌；可下载当前筛选结果的 CSV。
- 将历史调用带入调试，仅载入已留存的模型、消息和生成参数；未留存的请求正文无法恢复，也不会自动发送。点击“发送请求”后，网关使用当前配置和认证创建新调用记录，原记录不会被覆盖。
- 按日期和模型汇总输入、输出及上游提供的缓存输入令牌，修改单价后按当前价格重新估算，并导出 CSV。
- 在仪表盘的用量账单中按日期范围和模型筛选调用，查看请求次数、令牌用量及估算费用，展开单次请求详情，并将筛选结果导出为 CSV。
- 在请求记录中按日期范围、模型、状态和关键词筛选历史调用，查看请求量、成功率和平均延迟，展开失败详情，并将当前筛选结果导出为 Markdown 或 CSV。修改条件后点击“应用筛选”；要恢复该日期范围内的全部记录，请选择“全部模型”和“全部状态”、清空关键词后再次应用。没有匹配记录时 CSV 导出不可用。
- 在主仪表盘的“最近请求”区域查看近期上游调用表现：按 UTC 日期对每条实际路由尝试统计成功率和延迟，并按上游模型、服务商筛选；fallback 前失败的上游尝试也会单独计入，可从关联请求详情核对尝试经过。
- 在主仪表盘的“路由目标请求摘要”或通过 `llm-router route-usage-summary` 查看按服务商和配置模型别名汇总的已保存请求数及最近调用时间；没有记录的目标也会列出。
- 在仪表盘的请求模板管理区保存、编辑、载入和删除完整聊天请求；可从请求历史保存请求内容，载入后向真实上游发起请求。
- 在仪表盘的“代码示例”中生成并复制 cURL、Python 或 JavaScript 代码，也可直接试运行同一请求；流式回答会逐段显示，并展示实际路由、耗时和尝试结果，连接中断后保留已收到的文本并标记回答未完成。
- 在主仪表盘的“请求调试台”（`/#playground`）粘贴 cURL 请求，导入模型、文本消息和流式开关；命令不会执行，导入后需核对、编辑并手动发送。
- 在独立的“模型用量与费用”页面按 API 客户端、日期范围和模型筛选真实调用，逐日查看各模型的请求数、输入/输出令牌及可估算费用，并查看请求明细、跳转请求详情或导出 CSV。日期按 UTC 统计，费用按当前保存的每千令牌 USD 单价估算；缺少上游用量或所需单价时显示未知，不按零费用处理。
- 调用聊天接口时可通过 `X-Project` 标记项目；仪表盘“项目用量”按日期、项目和模型汇总请求数及上游实际返回的令牌数，未标记请求归入“未分类”。
- 在主仪表盘的“密钥用量”中按日期范围比较各客户端 API 密钥的请求数、令牌用量和估算费用，查看单个密钥的模型分布和每日用量，并导出带匿名密钥标签的请求明细 CSV。
- 在仪表盘“连接自检”中读取网关模型别名，选择模型后可显式发送一条真实聊天测试请求并查看响应；该测试可能消耗令牌并产生费用。
- 管理对话、提示词模板、批量提示词、模型调用预设、路由预览和上游健康状态。预设可保存服务商、模型、温度、最大输出长度和系统提示，并可在调试台切换、编辑、复制、删除、导入或导出。
- 在路由规则页面创建、排序和启用/停用规则，按请求模型名、任务标签和上下文长度将真实请求分配给已配置模型，并在发送前预览命中的目标模型。
- 提供命令行批量请求和模型对比工具。

## 按请求规则选择模型

在仪表盘点击“请求路由规则”，或打开 `/routing-playground/`，可为不同请求选择已配置的模型。每条规则包含名称、启用状态、匹配条件和目标模型。匹配条件可填写请求模型名、任务标签、上下文长度下限和上限。未填写的条件不参与匹配，填写多项时必须全部满足。模型名按完整名称匹配，任务标签不区分大小写，上下文长度上下限均包含边界值。

规则保存在网关配置文件同目录的 `routing-rules.json`。可在 YAML 顶层通过 `routing_playground` 指定其他路径。

```yaml
routing_playground: routing-rules.json
```

规则按页面中的顺序逐条检查，第一条匹配的启用规则生效，停用规则会跳过。将更具体的规则排在通用规则之前。目标模型必须是网关已配置的模型别名。没有规则匹配时，请求继续使用原有模型及默认路由。

例如，`examples/openai.yaml` 已配置 `cloud` 和 `cloud-4.1-mini` 两个模型别名。启动网关后，可创建一条将长上下文编程请求分配给 `cloud-4.1-mini` 的规则；使用其他配置时，请将目标模型替换为其中已配置的别名。

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/routing-rules \
  -H 'Content-Type: application/json' \
  -d '{"name":"长上下文编程","enabled":true,"match":{"model":"cloud","task":"coding","context_min":4096},"model":"cloud-4.1-mini"}'
```

仪表盘可调整规则顺序和启用状态。以下预览应命中“长上下文编程”，并选择 `cloud-4.1-mini`：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/routing-rules/preview \
  -H 'Content-Type: application/json' \
  -d '{"model":"cloud","task":"coding","context_length":8192}'
```

真实聊天请求可在 JSON 中提供 `task_tag` 和可选的 `context_length`，也可通过 `X-Router-Task` 请求头提供任务标签。省略 `context_length` 时，网关会根据 `messages` 估算输入令牌数。命中规则后，网关将请求路由到规则目标模型。未命中时沿用原有默认模型行为。下面的请求会命中上述规则并调用真实上游，可能产生费用。

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"cloud","task_tag":"coding","context_length":8192,"messages":[{"role":"user","content":"检查这段代码。"}]}'
```

在“请求路由规则”页面的预览区填写请求模型名，并可选填写任务标签和上下文令牌数。预览结果会显示首条匹配的启用规则及其匹配条件、顺序和目标模型；未命中时会明确说明没有规则匹配，请求将继续使用网关原有路由流程。预览只计算路由选择，不会发起聊天请求、联系上游或写入用量记录。对应接口 `POST /dashboard/api/routing-rules/preview` 接受 `model`、`task_tag` 和 `context_length`，任务标签也可通过 `X-Router-Task` 请求头提供。规则管理接口为 `GET`/`POST /dashboard/api/routing-rules`，使用 `PUT`/`DELETE /dashboard/api/routing-rules/{id}` 修改或删除规则。通过 `POST /dashboard/api/routing-rules/{id}/move` 及请求体 `{"direction":"up"}` 或 `{"direction":"down"}` 调整顺序，通过 `POST /dashboard/api/routing-rules/{id}/enabled` 及请求体 `{"enabled":true}` 或 `{"enabled":false}` 启用或停用规则。

要在本机启动网关并通过 HTTP 请求核对预览、模型名/任务/上下文匹配、规则优先级、启停及未匹配时的默认路由，可运行：

```sh
bash scripts/smoke-routing-playground.sh
```

脚本使用临时配置和本地 OpenAI 兼容测试上游，不需要真实模型密钥；成功时输出“路由规则实跑验证通过：预览、模型名/任务/上下文匹配、优先级、启停和默认路由均符合预期。”

## 提示词费用估算

启动主网关后，在仪表盘打开“提示词费用估算”，粘贴提示词并选择一个或多个已配置模型，即可查看预估输入令牌数和按模型价格计算的费用。估算用于请求前比较模型；选择结果中的模型后，可沿用该提示词进入真实网关请求流程。

估算读取网关当前模型配置和已保存的单价。单价可先在 YAML 模型配置中填写 `input_cost_per_1k_tokens` 与 `output_cost_per_1k_tokens`，网关启动后也可在仪表盘“用量账单”中修改并保存；保存价格的 JSON 文件默认位于网关配置文件同目录。字段格式和计算方法见[用量账单](#用量账单)。

令牌数是基于提示词文本的近似值，可能与供应商分词器的实际结果不同；图像、工具调用等额外请求内容可能不在估算范围内。费用仅供比较参考，真实调用仍按上游服务商的计费规则结算。

## 模型故障切换

为首选模型配置一个或多个备用模型后，网关会在首选上游网络请求或响应读取失败、返回 HTTP 408、429 或 5xx 时，依次尝试备用模型。其他 4xx 错误会直接返回，避免把请求参数错误当成上游故障。应用仍使用原来的 OpenAI 兼容接口和首选模型别名，无需更改客户端请求。

在仪表盘首页介绍标题下方的“模型故障切换”面板中选择首选模型，添加备用模型并调整顺序，然后保存。备用顺序按列表从上到下执行。YAML 中的 `fallback_models` 是初始配置；仪表盘保存的备用顺序会写入配置文件同目录下的 `model-fallbacks.json`，运行时以已保存的界面配置覆盖对应模型的 YAML 初始值。可用 `model_fallbacks` 指定该 JSON 文件路径。也可以直接在 YAML 中为模型设置 `fallback_models`，以模型别名填写备用列表：

```yaml
providers:
  - name: preferred-provider
    base_url: https://primary.example/v1
    api_key: "${PRIMARY_API_KEY}"
    models:
      - alias: preferred
        model: primary-model
        fallback_models: [backup, backup-2]
  - name: backup-provider
    base_url: https://backup.example/v1
    api_key: "${BACKUP_API_KEY}"
    models:
      - alias: backup
        model: backup-model
      - alias: backup-2
        model: backup-model-2
```

备用别名必须是网关中已配置的其他模型。若请求同时使用路由策略，模型面板中配置的备用模型会先于策略候选尝试，重复模型只尝试一次。请求记录可展开查看首选模型、最终使用的模型和是否发生切换；其中响应正文是最终成功的模型回答。你可以在请求调试台发送相同提示词，或继续用现有客户端请求：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","messages":[{"role":"user","content":"你好"}]}'
```

### 路由顺序预览

仪表盘首页的“路由预览”面板用于在发送请求前检查路由决策。输入请求模型后，可选择路由配置并点击“预览路由”；结果会显示匹配规则（选择依据）、选中的服务商、模型和上游模型，以及按尝试顺序排列的备用路由。预览只根据当前配置计算路由，不探测上游服务商状态、不联系上游，也不会发送聊天请求。面板中的示例消息仅用于生成 curl；运行复制出的 curl 命令会向聊天接口发送真实请求并联系服务商。

也可以在命令行中预览同一配置：

```sh
go run ./cmd/llm-router route-preview \
  --config examples/demo.yaml \
  --model budget \
  --profile fast
```

`--profile` 用于指定已配置的路由策略，`--provider` 可用于固定服务商；省略时按配置和请求模型计算路由。命令只输出路由选择结果，不检查服务商是否在线，也不发起模型请求。

要一次预览多条请求，可将 JSON 数组保存到文件中，每项必须包含 `model`，`profile` 和 `provider` 为可选项：

```json
[
  {"model":"budget","profile":"fast"},
  {"model":"budget","provider":"public"},
  {"model":"not-configured"}
]
```

仓库内的 `examples/route-preview.json` 提供了可直接运行的示例。使用 `--input-file` 指定本地 JSON 文件：

```sh
go run ./cmd/llm-router route-preview \
  --config examples/demo.yaml \
  --input-file examples/route-preview.json
```

命令只读取本地配置并计算候选路由，不探测服务商状态、不联系上游，也不发送模型请求。批量输出会为命中项列出匹配规则、选中路由和按尝试顺序排列的候选路由；未匹配项会显示原因码和说明。以上示例的关键输出如下：

```text
[1] 模型 "budget"：命中服务商 "private"，模型 "rapid"（上游模型 "demo-fast-model"）
路由策略：fast
匹配规则：路由策略 "fast"
选中路由：服务商 private，模型 rapid（上游模型 demo-fast-model）
候选路由（按尝试顺序）：
  1. 【选中】服务商 private，模型 rapid（上游模型 demo-fast-model）
  2. 备用：服务商 public，模型 budget（上游模型 demo-budget-model）
选择原因：路由策略 "fast" 选择了优先级第 1 位的模型 "rapid"。
...
[3] 模型 "not-configured"：未匹配（[unknown_model] 未找到模型别名 "not-configured"。）
```

命令输出为可复制的文本结果。可运行以下冒烟脚本，用临时本地配置验证 CLI 的命中、未命中结果，并确认预览不联系上游且不写入用量记录：

```sh
bash scripts/smoke_route_preview.sh
```

#### 路由策略对照

在仪表盘首页的“路由预览”面板中提交请求信息并使用策略对照，可查看同一请求在各路由策略下的预览结果。单个策略没有匹配路由时，结果会标明“未匹配”并说明原因；配置中没有可比较的路由策略时，会提示没有可比较的策略。

命令行可对输入文件中的请求启用策略对照：

```sh
llm-router route-preview \
  --config examples/demo.yaml \
  --input-file examples/route-preview.json \
  --compare-profiles
```

从源码运行时，可将 `llm-router` 替换为 `go run ./cmd/llm-router`。`--compare-profiles` 用于按配置中的路由策略比较输入请求；未匹配和没有可比较策略会分别给出提示。该预览只根据配置计算路由，不会发送聊天请求。

可运行本地冒烟脚本检查此流程：

```sh
bash scripts/smoke_route_policy_compare.sh
```

也可以直接调用管理接口（网关默认地址为 `http://127.0.0.1:8080`）：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/route-preview \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred"}'
```

命中时，响应中的 `matched` 为 `true`，`matched_rule` 表示匹配规则，`reason` 说明选择原因，`selected` 是首选路由，`fallback` 数组按尝试顺序返回。路由项包含服务商 `provider`、网关别名 `model` 和上游模型 `upstream_model`。未匹配时接口仍返回 HTTP 200，`matched` 为 `false`，并在 `unmatched_reason` 中提供原因码 `code` 和说明 `message`。需要指定路由策略时，在请求体中加入已配置的 `router_profile` 名称，例如：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/route-preview \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","router_profile":"fallback-check"}'
```

可运行端到端冒烟脚本验证命令行和仪表盘的匹配、未匹配结果及选择说明。脚本会启动真实网关、命令行和本地计数上游，并通过浏览器检查网页路由预览；所有预览均应保持上游请求数为零。运行需要 Go、Python 3、Playwright/Chromium 和 `curl`：

```sh
bash scripts/smoke_route_dry_run.sh
```

真实请求成功后，响应头 `X-LLM-Router-Requested-Model`、`X-LLM-Router-Model` 和 `X-LLM-Router-Fallback` 分别表示请求别名、最终响应模型和是否发生切换。请求详情中的“路由经过”按实际调用顺序列出模型、服务商和结果；切换后的记录以最终成功模型作为 `model`、`provider` 和 `upstream_model`，并通过 `fallback_reason` 记录切换原因。普通直接模型别名请求若带有 `X-Router-Provider`，网关会固定到指定服务商并跳过备用模型；要验证自动切换，请求中不要设置此请求头。

### 本地运行示例

需要 Go 1.22 或更新版本、Python 3 和 `curl`。本地演示只连接回环地址，无需 API 密钥、环境变量、外部服务或模型下载。在仓库根目录打开三个终端，在前两个终端分别启动本地 HTTP 上游：

```sh
python3 examples/model_fallback/provider.py --name 首选模型 --port 9011 --fail-if 触发备用
```

```sh
python3 examples/model_fallback/provider.py --name 备用模型 --port 9012 --fail-if 全部失败
```

在第三个终端用临时配置启动网关，仅监听本机。按 `Ctrl+C` 停止网关后，临时配置、模板和请求记录会一并清理，不会改动仓库里的示例：

```sh
(
  set -e
  demo_dir="$(mktemp -d)"
  trap 'rm -rf "$demo_dir"' EXIT
  sed 's/address: ":8080"/address: "127.0.0.1:8080"/' examples/model_fallback/config.yaml > "$demo_dir/config.yaml"
  go run ./cmd/llm-router --config "$demo_dir/config.yaml"
)
```

网关启动后，可在任一终端通过管理 API 设置并读取备用顺序，再预览路由。`PUT` 会将设置持久化到临时配置目录中的 `model-fallbacks.json`；路由预览只读取配置，不会调用上游：

```sh
curl --fail --show-error -X PUT http://127.0.0.1:8080/dashboard/api/model-fallbacks \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","provider":"preferred-provider","fallback_models":["backup"]}'

curl --fail --show-error http://127.0.0.1:8080/dashboard/api/model-fallbacks

curl --fail --show-error http://127.0.0.1:8080/dashboard/api/route-preview \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred"}'
```

打开仪表盘的[请求模板](http://127.0.0.1:8080/#request-templates)，点击“新建模板”，填写“模板名称”，把“请求 JSON”替换为：

```json
{"model":"preferred","messages":[{"role":"user","content":"正常请求"}]}
```

点击“保存模板”→“载入到请求重放”→“发送请求”。在重放区修改“提示词”即可再次发送。查看结果中的“路由经过”，再到[最近请求](http://127.0.0.1:8080/#requests)展开对应行的详情，按同一请求 ID 核对调用顺序：

| 提示词 | 实际调用顺序与结果 |
| --- | --- |
| `正常请求` | 直接成功：仅调用 `preferred`（`demo-preferred`）。 |
| `触发备用` | 切换后成功：`preferred` 返回 503，改由 `backup`（`demo-backup`）回答。 |
| `触发备用 全部失败` | 全部失败：`preferred`、`backup` 依次返回 503，没有成功模型。 |

未保存尝试明细的旧记录会提示无明细，不能据此判断首选模型直接成功。

也可用 cURL 验证。首选服务正常时，请求返回“首选模型 已处理模型 demo-preferred”：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","messages":[{"role":"user","content":"正常请求"}]}'
```

下面这条请求会让首选演示服务返回 HTTP 503，网关随后调用 `backup` 并返回备用服务的回答：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"preferred","messages":[{"role":"user","content":"请触发备用"}]}'
```

在“最近请求”中打开第二次请求，可查看首选模型、切换结果、实际使用的备用模型和最终响应。演示结束后在三个终端分别按 `Ctrl+C` 停止服务。示例上游仅用于本地演示；生产配置请改为你已开通的 OpenAI 兼容服务商地址与密钥。

也可以运行一键端到端冒烟验收。脚本会启动两个本地可控模型端点和真实网关进程，保存备用顺序、重启网关确认配置持久化，预览路由，并验证首选模型返回 503 后由备用模型成功响应；同时检查未配置备用模型的请求仍直达首选模型：

```sh
bash scripts/smoke-model-fallback.sh
```

### 路由经过浏览器验收

需要 Bash、Go 1.22 或更新版本、Python 3、Python Playwright 和 Chromium。已有可用的 Playwright Chromium 时，在仓库根目录直接运行，无需重新安装，也不必先启动上面的演示服务：

```sh
bash scripts/smoke_route_journey.sh
```

若缺少 Playwright，先在临时目录创建虚拟环境（需要 `venv` 和 `pip`，以下以 Linux 为例）：

```sh
pw_dir="$(mktemp -d "${TMPDIR:-/tmp}/route-journey-playwright.XXXXXX")"
python3 -m venv "$pw_dir/venv"
. "$pw_dir/venv/bin/activate"
python3 -m pip install playwright
```

仅在 Chromium 缺失或无法启动时运行 `python3 -m playwright install chromium`，然后在同一终端运行 `bash scripts/smoke_route_journey.sh`。CI 也优先复用能启动的 Chromium。

脚本用临时配置启动两个本地 HTTP 上游和真实网关，无需 API 密钥。Playwright 在 Chromium 中保存请求模板、载入到请求重放并发送，按请求 ID 对照直接成功和切换后成功的重放结果与历史详情；另检查全部失败的历史详情及旧记录的“未记录”提示。

成功时会输出 `路由经过验收通过：直接成功、切换后成功、全部失败、历史详情、旧记录及持久化。` 截图 `direct.png`（直接成功）、`fallback.png`（首个上游失败后切换成功）和 `failed-route.png`（全部失败），以及 `upstream-requests.json`、`route-results.json`、`browser-events.json`、`service.log`、`failure.log` 和 `exit-code.txt` 均保存在临时目录。`route-results.json` 中的上游请求序号可与 `upstream-requests.json` 对照；记录不包含提示词或密钥。可用 `ROUTE_JOURNEY_ARTIFACT_DIR` 指定输出目录，CI 会将完整验收目录上传为 `routing-journey-browser-smoke`。

如果命令失败，先检查 `exit-code.txt`、`failure.log` 和 `browser-events.json`，再查看 `service.log` 中的网关启动日志；请求及上游接收明细分别见 `route-results.json` 和 `upstream-requests.json`。若提示找不到 `playwright`，请在安装它的虚拟环境中重跑；若 Chromium 无法启动，确认当前 Playwright 环境有可用 Chromium 及系统依赖。若页面导航超时，检查浏览器事件和服务日志中的失败资源与网关就绪情况，不要通过延长等待时间跳过问题。

## 安装与一键启动

从源码运行需要 Git 和 Go 1.22 或更新版本；本地演示与 Python 冒烟脚本还需要 Python 3，手动发送请求时还需要 `curl`。冷机器请先安装这些工具，检查版本后获取仓库；已有工作副本可跳过 `git clone`，直接进入仓库根目录：

```sh
git --version
go version
python3 --version
curl --version
git clone https://github.com/zhyzx35607/llm-router-gateway.git
cd llm-router-gateway
```

首次获取仓库、运行 `go run` / `go build` 下载 Go 依赖，以及安装 Python 包或缺失的 Chromium 时需要联网；已有工具、依赖缓存和浏览器可以复用。连接真实上游时，在配置文件中填写上游地址、模型别名和 API 密钥；密钥可使用环境变量，例如 `api_key: "${OPENAI_API_KEY}"`。无密钥本地演示无需填写真实密钥，也不会调用真实模型服务。

### 本地 Ollama

安装 Ollama 后，在一个终端启动服务并下载 `examples/ollama.yaml` 默认配置的模型：

```sh
ollama serve
ollama pull qwen2.5:7b
```

然后在仓库根目录启动网关。该示例使用 `http://127.0.0.1:11434/v1`，不需要 API 密钥：

```sh
go run ./cmd/llm-router --config examples/ollama.yaml
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/) 使用仪表盘。网关提供 OpenAI 兼容接口，示例中的网关模型别名为 `local`：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"你好"}]}'
```

### OpenAI 或其他兼容服务商

`examples/openai.yaml` 使用 OpenAI 的 `https://api.openai.com/v1`。先设置密钥，再启动网关；真实请求可能产生费用：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

如果使用其他 OpenAI 兼容服务商，请复制该 YAML，修改 `base_url`、环境变量和模型的 `model` 字段，保留供客户端使用的网关 `alias`。启动后将下面示例中的 `local` 替换为配置中的别名。

### 无密钥一键验证

只想验证网关、真实请求记录和“近期模型健康”摘要时，无需启动 Ollama、配置 API 密钥或下载模型。在仓库根目录运行：

```sh
python3 scripts/smoke_model_health_summary.py
```

脚本会自动编译并启动临时网关和本地 OpenAI 兼容测试上游，发送成功与失败请求，检查整体/模型/服务商统计、日期和精确筛选、请求详情关联及空结果，结束后自动清理临时服务。成功时输出：`本地模型健康摘要冒烟通过：真实请求、摘要统计、筛选和历史详情一致。`

### 生成聊天请求示例

打开仪表盘的[“代码示例”](http://127.0.0.1:8080/#request-curl)，按需设置以下请求字段：

- `model`：选择网关中已配置的模型别名。
- `messages`：填写用户消息（`user`）和可选的系统提示（`system`）。页面将它们组成消息数组，每条消息包含角色（`role`）和内容（`content`）。
- `temperature`：控制回答的随机程度，较低值通常更稳定，较高值通常更多样。
- `max_tokens`：限制本次回答的最大输出令牌数。
- `stream`：启用流式响应后，回答会逐段返回。

点击“生成示例”只生成代码，不调用上游模型。生成后，点击“试运行”可在当前面板查看模型回答，也可切换到 cURL、Python 或 JavaScript 标签，点击“复制代码”在本地运行。修改模型、消息或参数后，请重新生成示例。

试运行和执行复制的代码都会向当前网关的 `/v1/chat/completions` 发送相同参数的真实请求，沿用网关的路由和上游配置，可能产生费用。启用 `stream` 后，试运行会随上游响应逐段显示回答，并显示实际服务商、上游模型、总耗时和路由尝试结果。连接中断或手动停止时，已收到的文本会保留，状态会标记回答未完成；再次点击试运行才会发起新请求。

无需真实模型服务时，可运行本地浏览器冒烟，验证首段回答会在响应结束前显示、正常回答完整显示，以及断流后保留已有文本并标记未完成。脚本还会检查浏览器请求与本地上游收到的请求次数及顺序，并保存截图和验收记录：

```sh
bash scripts/smoke_streaming_trial.sh
```

脚本启动临时网关和本地 OpenAI 兼容测试上游，不访问真实服务商，也不会产生真实模型费用；需要 Go、Python 3、Python Playwright 和 Chromium。截图、上下游请求记录及验收结果默认写入 `$TMPDIR` 下的临时目录，可通过 `STREAMING_TRIAL_ARTIFACT_DIR` 指定产物目录。

在本地运行前，先在终端设置环境变量 `GATEWAY_API_KEY`。示例通过 `Authorization: Bearer` 发送该值，网关仅用它区分客户端、统计用量。请使用不含敏感信息的标识，不要填入上游服务商密钥。

```sh
export GATEWAY_API_KEY='local-demo'
```

若“真实聊天试聊”失败，页面会保留本次问题，并在失败提示旁显示“复制请求 cURL”。点击后，页面只将命令复制到剪贴板，不会重试或再次请求模型。命令使用当前网关的 `/v1/chat/completions` 地址，并保留本次实际模型、问题和流式选项；它不包含网关客户端标识、上游服务商密钥或其他私有配置。

在终端设置网关客户端标识，然后粘贴并执行刚复制的命令：

```sh
export GATEWAY_API_KEY='local-demo'
curl -N -sS 'http://127.0.0.1:8080/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  -H 'Accept: text/event-stream' \
  -H 'X-Gateway-Trial-Diagnostics: 1' \
  -H "Authorization: Bearer ${GATEWAY_API_KEY}" \
  --data-binary '{"model":"budget","messages":[{"role":"user","content":"请用中文解释路由失败。"}],"stream":true}'
```

示例中的地址、模型和问题仅作说明；应执行剪贴板中对应本次失败请求的完整命令。`GATEWAY_API_KEY` 仅用于区分网关客户端和统计用量，不是上游服务商密钥；请勿将上游密钥粘贴到页面或命令中。执行复制的命令会再次向网关发送请求、重新访问当前配置的上游，可能消耗令牌或产生费用；若希望复现当时的故障，请尽快执行，因为路由配置和上游状态可能已变化。

cURL 示例需要安装 `curl`，Python 示例依赖 `requests`，JavaScript 示例需在支持 `fetch` 的 Node.js 中运行。启用流式响应后，cURL 会实时显示原始事件流，Python 和 JavaScript 会逐段输出回答文本。

### 按项目查看用量

给聊天请求附上 `X-Project` 请求头即可标记项目。网关会去除项目名称首尾空白后记录；省略该请求头的旧客户端仍可正常调用，其用量归入“未分类”。例如，使用配置中的 `local` 模型：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-Project: customer-support' \
  -d '{"model":"local","messages":[{"role":"user","content":"总结今天的支持请求。"}]}'
```

#### 真实网关冒烟验证

使用已配置且会在响应中返回 `usage` 的模型。以下示例采用 `examples/openai.yaml` 中的 `cloud` 别名；先设置有效密钥并启动网关。如果你使用其他服务商，请将模型名替换为该配置中的别名。每条命令会调用真实上游，可能产生费用：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

在另一个终端将下面四个请求逐条发送。保存每个响应里的 `usage.total_tokens`（若上游提供了 `prompt_tokens` 与 `completion_tokens`，也一并记录）：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' -H 'X-Project: alpha' \
  -d '{"model":"cloud","messages":[{"role":"user","content":"项目 alpha 的第一次用量核对。"}]}'

curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' -H 'X-Project: alpha' \
  -d '{"model":"cloud","messages":[{"role":"user","content":"项目 alpha 的第二次用量核对。"}]}'

curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' -H 'X-Project: beta' \
  -d '{"model":"cloud","messages":[{"role":"user","content":"项目 beta 的用量核对。"}]}'

curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"cloud","messages":[{"role":"user","content":"未标记项目的用量核对。"}]}'
```

打开仪表盘首页的“项目用量”，将日期范围设为这四次请求发生的 UTC 日期并筛选。应看到 `alpha` 两次、`beta` 一次、“未分类”一次；对每个项目，将页面的“令牌总数”与对应响应中的 `usage.total_tokens` 相加值核对。切换项目或日期筛选时，明细应相应更新。上游未返回用量的请求仍计入请求数，并显示为“未报告”；有用量字段但缺少 `total_tokens` 的请求显示为“用量不完整”，不会把未知用量当成零。只有上游明确返回 `total_tokens: 0` 时才显示零。

## 模型友好别名

模型友好别名用于给现有模型配置起一个便于记忆的名称，例如“快速写作”或“便宜翻译”。它只引用已配置的服务商和模型，不会创建新的上游连接或路由规则。先在 YAML 的 `providers` 中配置真实服务商模型，再打开仪表盘首页“模型别名”区域，在“常用模型别名”中填写易懂名称并选择对应服务商和已有模型。保存后可修改映射、停用或重新启用别名；停用的别名不能用于新请求，原有模型配置别名仍可照常调用。

别名默认保存在网关 YAML 配置同目录下的 `model-aliases.json`。可通过 YAML 中的 `model_aliases` 指定其他相对或绝对文件路径。配置条目引用服务商下已有模型的 `alias`，该模型的 `model` 字段仍是最终发送给上游的真实模型 ID。例如：

```yaml
providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: "${OPENAI_API_KEY}"
    models:
      - alias: writing-model
        model: gpt-4o-mini
model_aliases: model-aliases.json
```

```json
{
  "aliases": [
    {
      "name": "快速写作",
      "provider": "openai",
      "model_alias": "writing-model",
      "enabled": true
    }
  ]
}
```

已启用别名可直接作为现有 OpenAI 兼容接口的 `model` 值使用：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"快速写作","messages":[{"role":"user","content":"写一段简短的产品介绍。"}]}'
```

模型试用选择器会优先展示友好名称，并标出实际模型 ID；请求记录可用于核对请求别名与上游实际模型。别名管理、模型试用和兼容请求沿用同一份网关模型配置和上游凭据。

## 收藏常用模型并快速试问

启动网关并打开仪表盘后，在“可用模型”列表点击模型旁的星标即可收藏，再次点击可取消收藏。收藏项默认保存在 YAML 配置文件同目录下的 `model-favorites.json`，刷新页面或重启网关后仍可使用；也可在 YAML 顶层通过 `model_favorites` 指定其他路径，相对路径以配置文件所在目录为基准。

在“常用模型”面板选择收藏的模型，输入问题并点击“发送试问”；回答、实际使用的模型和请求耗时会显示在页面中。试问通过仪表盘的 `/dashboard/api/model-compare/run` 接口调用已配置上游，并沿用服务商凭据，真实调用可能产生上游费用。

```yaml
model_favorites: model-favorites.json
```

## 音频转写

转写入口接收 multipart 字段 `file`、`model` 和可选的 `language`，成功时返回 JSON 的 `text` 字段。`model` 使用配置中的模型别名，网关会映射到上游模型并沿用服务商的地址与认证。单个录音上限为 25 MiB。当前只支持这三个已验证的转写字段，其他音频请求字段尚未接入。

在配置的服务商中添加支持 OpenAI 兼容音频转写的模型。`base_url` 填写上游 API 根地址（例如 `http://127.0.0.1:8081/v1`），不要把 `/audio/transcriptions` 写进地址；网关会沿用该服务商的认证，并请求其 `/audio/transcriptions` 路径。`model` 使用配置中的模型别名，网关会将其映射为上游模型 ID。调试台可选择中文、英语、日语或韩语；默认自动识别。接口调用可传可选语言代码（例如 `zh`）。最小配置如下：

```yaml
providers:
  - name: whisper-cpp
    base_url: http://127.0.0.1:8081/v1
    api_key: ""
    models:
      - alias: whisper-local
        model: whisper-1
```

在首页的“语音转写”区域选择模型和语言、上传中文录音并提交，即可试听原音、复制文本或下载 TXT；语言默认自动识别。接口字段与上游配置、whisper.cpp 兼容服务启动方法和真实转写联调步骤见[音频转写快速开始](docs/audio-transcription-quickstart.md)。可直接参考 [`examples/whisper-cpp.yaml`](examples/whisper-cpp.yaml)；联调脚本会启动本地 whisper.cpp 服务与临时网关，上传仓库中的中文录音，并核对真实返回文本是否包含录音短句。

## 语音生成

在调试台的语音生成区域选择已配置的服务商、模型和音色，输入文字后即可请求真实上游生成 MP3，并在页面试听或下载。网关将请求转发到上游的 OpenAI 兼容 `/audio/speech` 接口，继续使用现有服务商地址和 API 密钥。首版支持范围由上游决定，只支持上游提供的语音合成模型、音色和 MP3 输出；不支持语音合成的服务商或模型会在界面中明确提示。

沿用现有服务商地址和密钥配置，在支持 OpenAI 兼容语音生成的服务商下添加模型。下面以 OpenAI 的 `tts-1` 和 `alloy` 音色为例；请按所用服务商实际支持的模型与音色填写。语音生成模型可以与聊天模型放在同一服务商配置中。

```yaml
providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: "${OPENAI_API_KEY}"
    models:
      - alias: speech
        model: tts-1
        capabilities:
          speech: true
```

启动网关并打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)，在语音生成区域选择服务商、模型和音色，输入中文试听文字，然后生成、试听并下载 MP3。以下原创短文可用于验收：

```text
清晨的风吹过窗边，街道慢慢热闹起来。今天也从一件小事开始，带着好奇，走向新的发现。
```

页面生成的 curl 示例与当前选择的服务商、模型别名、音色和文本一致，不包含真实密钥。`X-Router-Provider` 使用配置中的服务商名称，以便相同模型别名配置在多个上游时仍发送到页面选择的服务商。以下命令展示了同一请求的形式，可将真实上游生成的音频保存为 MP3：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/audio/speech \
  -H 'Content-Type: application/json' \
  -H 'X-Router-Provider: openai' \
  -d '{"model":"speech","input":"清晨的风吹过窗边，街道慢慢热闹起来。今天也从一件小事开始，带着好奇，走向新的发现。","voice":"alloy","response_format":"mp3"}' \
  --output speech.mp3
```

真实上游验收需要配置有效且已开通语音合成的服务商密钥。在页面生成中文语音后，实际播放并下载 MP3，确认朗读内容与输入文字一致；然后复制页面生成的 curl 命令，在终端执行并用本机播放器打开输出文件。该流程会调用真实上游并可能产生费用。没有可用上游凭据时，真实生成、播放和下载验收仍未完成，静态音频不能作为生成结果。完整步骤和当前验收状态见[语音生成真实上游验收](docs/speech-generation-acceptance.md)。

## 主调试页的流式请求

默认使用主调试页 [http://127.0.0.1:8080/](http://127.0.0.1:8080/) 中的“请求调试台”。它通过 `/v1/chat/completions` 调用网关当前配置的模型，流式输出开关默认开启；关闭“流式输出”后会改为等待完整回答再显示。开启时，回答会逐段显示，页面还会展示首段正文延迟和总耗时。计时由浏览器页面从发出网关请求开始，分别到收到首段非空正文、流结束为止；这是页面观测到的网关请求链路耗时，不是服务商提供的模型指标或上游单独耗时，网络、网关处理和代理缓冲都会影响结果。上游实际返回的令牌用量会一并显示；上游未提供时显示“未提供”。

`/stream-playground/` 是另一个独立的流式调试入口，可用于单独检查流式请求，但它不是主调试页。使用真实 OpenAI 兼容服务进行短冒烟验证：先在终端设置密钥并启动示例配置，再打开主调试页。

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开主调试页，选择当前账号可用的模型，发送一个需要较长回答的问题，确认文字在生成过程中逐段出现，并查看页面显示的首段正文延迟与总耗时；再在同一会话中追问并核对完整回答。点击“停止生成”或遇到流中断时，页面会保留已收到的部分正文，不会自动续传、补全或重试；如需继续，请编辑或重新输入问题后手动再次发送。页面可复制与当前网关请求对应的流式 cURL；复制后可核对模型、消息和参数，再手动执行重试。

页面复制的流式 cURL 与当前请求使用相同的网关接口、配置模型别名、消息和请求参数，并包含 `-N`、`Accept: text/event-stream` 与 `stream: true`。下面是一个等价的最小请求示例，使用本地网关地址和配置中的模型别名（示例为 `cloud`）；不应填入或复制真实的上游服务商 API 密钥：

```sh
curl -N -sS 'http://127.0.0.1:8080/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  -H 'Accept: text/event-stream' \
  -d '{"model":"cloud","messages":[{"role":"user","content":"请用一句话介绍流式响应。"}],"stream":true}'
```

其中 `-N` 用于关闭 cURL 输出缓冲，让 SSE 片段实时显示；`stream: true` 不能删除，否则请求将不再是流式请求。若需要按客户端统计用量，可先设置 `GATEWAY_API_KEY='local-demo'`，并在命令中追加 `-H "Authorization: Bearer ${GATEWAY_API_KEY}"`；这个值只是网关客户端标识，不是上游服务商密钥。

页面和 cURL 都会通过网关调用真实上游，可能产生费用或消耗配额。没有可用的服务商凭据或上游服务时，只能检查页面和命令生成，不能完成真实模型验证。

本地 fixture 浏览器冒烟可运行 `python3 -B scripts/smoke_stream_preview.py`。它会启动真实网关、明确标注的本地可控 OpenAI 兼容测试上游和浏览器，检查主调试页的分段显示、首段计时、停止生成、复制并执行流式 cURL，以及非流式请求；不访问真实服务商。这只是本地 UI/链路冒烟，不是商业模型实测、性能基准或真实上游验收，也不替代上述主调试页的真实上游验证。运行记录、网络计时、验证结果和页面截图保存在 `STREAM_PREVIEW_ARTIFACT_DIR` 指定目录。

### 浏览器本地最近请求

主调试页的“最近请求”是当前浏览器内的便捷记录，与网关服务端的请求历史分开保存。请求完成后会保留最近 10 次调用的摘要，包括模型、时间、消息条数、流式状态、是否带图、结果状态与耗时；点击某条记录的“重放”即可重新执行原请求，并在原结果区查看新回答，即使编辑框中的内容已更改也不会影响重放。

浏览器本地存储只写入摘要，不写入提示词、回答、图片、请求头或密钥。用于重放的原始请求只留在当前页面内存；刷新页面后保留的只是摘要，不能恢复请求内容或重放。点击“清除记录”会移除本地摘要与内存中的重放内容，不会删除服务端请求历史。重新发送或重放会再次调用当前配置的上游，可能消耗令牌、配额并产生费用。

这项浏览器本地功能不同于[将历史调用带入调试](#将历史调用带入调试)：后者从网关保存的服务端请求记录载入实际留存的输入快照，且同样需要手动发送。

可运行浏览器冒烟脚本验证最近请求摘要、刷新后的不可重放状态及清除行为。需要 Python 3、Go 1.22 或更新版本、Python Playwright 和可启动的 Chromium；脚本使用本地测试上游，不需要真实服务商凭据，也不会产生真实模型费用：

```sh
python scripts/smoke_router_request_history.py
```

### 主仪表盘从 cURL 导入

打开主仪表盘的[请求调试台](http://127.0.0.1:8080/#playground)，在“从 cURL 导入”区域粘贴聊天请求并点击“解析并导入”。页面读取模型别名、文本消息、`stream` 及支持的生成参数。单条 `user` 文本消息直接显示为可编辑的普通文本；多条消息或单条其他角色消息以可编辑的 JSON 显示，可保留角色和多轮上下文。模型请使用当前网关中已配置的别名，并在发送前确认别名可用。

当前支持范围：

- 以 `curl` 开头的单条命令，使用一个完整的 HTTP 或 HTTPS 地址（位置参数或 `--url`）；地址不能带认证信息、查询参数或片段。支持引号和反斜杠续行，不会展开环境变量。
- 仅支持 POST 请求，可用 `-X POST` / `--request POST` 显式指定；未指定方法时，由数据参数表示 POST。支持 `-H` / `--header` 和一个 `-d` / `--data` / `--data-raw` 内联 JSON 请求体；`-N`、`-s`、`-S` 等显示或缓冲选项不影响导入结果。
- 请求体仅支持 `model`、`messages`、`stream`，以及可选的 `temperature`（0 到 2）和 `max_tokens`（正整数）。`messages` 必须是非空数组，每条消息只包含 `role` 和纯文本 `content`，角色限 `system`、`user`、`assistant`；未提供 `stream` 时按非流式处理。

未知请求或消息字段、图片或工具消息、文件或标准输入（如 `@request.json`、`@-`）、多条命令、管道、重定向、变量展开、命令替换及不支持的 cURL 选项都会以中文提示拒绝，不会悄悄丢弃这些内容后继续导入。

导入不会执行粘贴的命令、连接命令中的地址或自动发送请求。原命令的所有请求头（包括 `Authorization` 等认证头）都会被丢弃，成功导入后会清空粘贴框；粘贴前仍建议删除凭据。后续发送固定使用当前站点的 `/v1/chat/completions` 接口和网关当前配置，不会沿用命令中的目标地址或认证信息。请先核对模型、消息、流式开关和生成参数，按需编辑后手动发送。

没有真实上游时，可复用项目自带的 `examples/demo.yaml` 和本地演示端点，无需 API 密钥或外部模型服务。这里的 cURL 导入流程只向 `budget` 发送单模型请求，因此只需启动 9011 端点；要并排比较 `budget` 和 `rapid`，请按[无密钥双模型演示](#无密钥双模型演示)启动两个端点。以下本地单模型示例需要 Python 3 和 Go 1.22 或更新版本，并确保本机的 9011 和 8080 端口未被占用。在仓库根目录打开两个终端，先在第一个终端启动本地上游，并保持运行：

```sh
python3 scripts/demo_provider.py --name local --port 9011
```

确认上游已监听 9011 后，再在第二个终端启动网关，并保持运行。Go 会按 `go.mod` 下载所需模块，首次构建可能需要联网：

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

`examples/demo.yaml` 中的 `budget` 别名指向 9011 端口上的 `demo-budget-model`。确认网关已监听 8080 后，打开上述请求调试台，复制下面的整段 cURL 命令，粘贴并点击“解析并导入”。确认模型为 `budget`、消息内容正确后，按需编辑并手动发送，即可看到本地演示端点的响应；此请求不会访问真实模型服务。

```sh
curl -N -sS 'http://127.0.0.1:8080/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  -H 'Accept: text/event-stream' \
  -d '{"model":"budget","messages":[{"role":"user","content":"请用一句话介绍流式响应。"}],"stream":true}'
```

演示结束后在两个终端分别按 `Ctrl+C` 停止上游和网关。

本地浏览器冒烟需要 Python Playwright 和 Chromium；已有可用环境时，在仓库根目录直接运行 `python3 scripts/smoke_curl_import.py`，无需事先启动上面的服务。脚本自行构建真实网关，并以动态端口启动本地可控上游，检查导入时不发送请求、编辑后的模型/消息/生成参数确实到达网关和上游、流式与非流式响应、复制后重新导入，以及认证信息不被沿用。它不会访问商业模型，不是模型性能测试或真实服务商验收。

若需从空缓存准备环境，以下 Linux 示例在现有 `${TMPDIR:-/tmp}` 下创建新目录，不改写 `TMPDIR`。除 Go 和 Python 3 外，需要 Python 的 `venv`、`pip`；首次下载 Go 模块、Playwright 和 Chromium 需要联网，Chromium 系统依赖安装可能需要管理员权限：

```sh
(
  set -e
  check_dir="$(mktemp -d "${TMPDIR:-/tmp}/curl-import-check.XXXXXX")"
  export GOCACHE="$check_dir/go-build"
  export GOMODCACHE="$check_dir/go-mod"
  export GOPATH="$check_dir/go-path"
  export XDG_CACHE_HOME="$check_dir/cache"
  export PIP_CACHE_DIR="$check_dir/pip-cache"
  export PLAYWRIGHT_BROWSERS_PATH="$check_dir/browsers"
  python3 -m venv "$check_dir/venv"
  . "$check_dir/venv/bin/activate"
  python3 -m pip install playwright
  python3 -m playwright install --with-deps chromium
  go mod download
  export CURL_IMPORT_ARTIFACT_DIR="$check_dir/artifacts"
  python3 scripts/smoke_curl_import.py
)
```

`CURL_IMPORT_ARTIFACT_DIR` 指定验收产物目录；未设置时，脚本在系统临时目录中自动创建 `curl-import-smoke-*` 目录。正常验收会保存截图 `curl-import.png`、`browser-events.json`、`network-timing.json`、`gateway-requests.json`、`upstream-requests.json`、`gateway.log`、`provider.log`、`validation.json` 和 `exit-code.txt`，失败时另存 `failure.log`。成功时终端输出 `cURL 导入冒烟测试通过；产物目录：<输出目录>`；失败时将“通过”替换为“失败”。`validation.json` 中的 `status` 为 `passed`，`exit-code.txt` 为 `0`；可结合截图、网络计时和上下游请求记录核对结果。

## 模型调用预设

模型调用预设可保存常用的服务商、模型别名、温度、最大输出长度和系统提示。在仪表盘打开“模型预设”管理区，可新建、编辑、复制和删除预设；在请求调试台选择预设后，页面会显示当前选择，并将预设对应的服务商、模型和生成参数用于请求。未配置模型时，页面会提示先添加服务商和模型。应用也可直接把预设名称作为兼容接口请求中的 `model` 值；请求中明确提供的温度或输出长度优先于预设默认值。

预设默认保存在网关 YAML 配置同目录下的 `model-presets.json`。可在 YAML 中通过 `model_presets` 指定其他文件路径。在仪表盘“模型预设”区域可导出及导入易读 JSON 文件，格式如下：

```json
{
  "presets": [
    {
      "name": "writing-fast",
      "provider": "openai",
      "model": "cloud",
      "temperature": 0.7,
      "max_tokens": 1024,
      "system_prompt": "请用简洁、自然的中文回答。"
    },
    {
      "name": "code-careful",
      "provider": "openai",
      "model": "cloud-4.1-mini",
      "temperature": 0.2,
      "max_tokens": 4096,
      "system_prompt": "先分析问题，再给出可验证的解决方案。"
    }
  ]
}
```

其中 `provider` 必须对应网关中已配置的服务商，`model` 必须对应该服务商下已配置的模型别名。导入仅新增预设；如果文件中的名称与已有预设重复，整批导入会被拒绝，已有预设不会被覆盖。准备好上游配置后，启动网关并打开仪表盘：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

在请求调试台选择 `writing-fast` 并发送请求，或通过 OpenAI 兼容接口直接调用该预设：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"writing-fast","messages":[{"role":"user","content":"帮我写一封简短的感谢信。"}]}'
```

`temperature` 和 `max_tokens` 会分别映射为聊天请求的 `temperature` 与 `max_tokens`；有预设系统提示时，网关会将它作为系统消息加入对话。导入的 JSON 会按同一预设格式校验，导出文件可备份或复制到其他网关实例。

详细设置步骤见[模型调用预设快速上手](docs/model-presets-quickstart.md)。无需 API 密钥即可运行本地服务商冒烟验证，检查两个预设的保存、切换、请求参数映射和 JSON 导入导出：

```sh
go run ./scripts/smoke-model-presets --local-provider
```

## 模型路由方案

模型路由方案用于保存常用的模型别名和路由参数，并将一个方案设为当前方案。在仪表盘首页导航中打开“路由方案”，即可创建、编辑、删除方案，或将方案设为当前方案。每个方案需要唯一名称和已配置的模型别名，可选填写服务商、路由配置档、温度和最大输出长度。

方案默认保存在网关 YAML 配置同目录下的 `routing-presets.json`。可在 YAML 中通过 `routing_presets` 指定其他文件路径：

```yaml
routing_presets: routing-presets.json
```

方案文件包含 `presets` 列表和可选的当前方案 `active`。例如：

```json
{
  "presets": [
    {
      "name": "writing-fast",
      "provider": "openai",
      "model": "cloud",
      "temperature": 0.2,
      "max_tokens": 1024
    }
  ],
  "active": "writing-fast"
}
```

`name` 和 `model` 为必填项；`provider`、`router_profile`、`temperature` 和 `max_tokens` 可选。模型别名和服务商需与网关中的配置对应。通常可直接在仪表盘管理方案，无需手工编辑 JSON。

选择方案后，兼容聊天请求使用 `"model":"auto"` 即会按当前方案路由；省略 `model` 时也会使用当前方案。请求正文还可以通过 `router_preset` 指定要使用的方案名称，并省略 `model`：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"auto","messages":[{"role":"user","content":"你好"}]}'
```

例如，指定使用名为 `writing-fast` 的方案：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"router_preset":"writing-fast","messages":[{"role":"user","content":"帮我写一封简短的感谢信。"}]}'
```

网关响应和仪表盘请求记录会显示实际使用模型。运行本地兼容服务冒烟脚本，可验证方案保存、切换后上游收到的模型及温度和最大输出长度：

```sh
bash scripts/smoke-routing-presets.sh
```

## 模型对照

在主仪表盘“模型对照”区域勾选两个已配置模型。可在“请求调试台”输入共同问题并选择调用预设（可选），点击“多模型对照”后，页面会把当前问题和预设中的系统提示带入确认对话框；核对问题、系统提示及将请求的模型后，点击“确认并对照”才会开始请求。也可以直接在“模型对照”区域填写共同问题和可选的系统提示，再开始对照。每个模型都会收到相同的问题和系统提示；每个选中模型各发起一次独立的上游请求，请求会并行发送。勾选两个模型就是两次调用，费用按两次调用分别估算后相加。若请求调试台附有图片，需先移除图片，多模型对照暂不支持图片。

跨服务商比较时，直接在主网关使用的 YAML 配置中添加各服务商和模型，无需创建单独的对照配置。每个服务商配置自己的 OpenAI 兼容 API 根地址、密钥和上游模型 ID；模型 `alias` 是网关中用于选择的名称。下面是两个服务商的配置示意，请把地址、密钥环境变量和模型 ID 换成服务商实际提供的值；其他启动方式见[安装与一键启动](#安装与一键启动)。

```yaml
providers:
  - name: provider-a
    base_url: https://api-a.example.com/v1
    api_key: "${PROVIDER_A_API_KEY}"
    models:
      - alias: compare-a
        model: model-a
  - name: provider-b
    base_url: https://api-b.example.com/v1
    api_key: "${PROVIDER_B_API_KEY}"
    models:
      - alias: compare-b
        model: model-b
```

配置并启动网关后打开[请求调试台](http://127.0.0.1:8080/#playground)，在“模型对照”区域勾选来自不同服务商的模型；每项会标出服务商、网关别名和上游模型，便于提交前核对。输入共同问题，可选填写系统提示；也可从请求调试台发起，使当前问题及所选预设的系统提示带入确认框。点击“多模型对照”，核对确认框中的问题、系统提示和模型，再点击“确认并对照”。每个模型都会收到相同的问题和系统提示，并在结果区单独显示。此操作会向每个所选模型各发起一次真实上游调用，可能产生费用。

结果按模型并排显示，包括模型身份、回答、首段响应时间、总耗时、上游返回的令牌用量和可用时的费用估算；单个模型失败时也会保留错误信息及其他模型结果。每个回答可单独复制。完成后记录会自动保存到当前浏览器，也可手动保存、重新打开或删除；本地记录不会写入网关配置或同步到其他浏览器和设备。问题、系统提示、模型身份、回答、耗时、用量、费用估算和失败信息可导出为 CSV 或 Markdown。

若某个结果卡片显示调用失败，查看该卡片的错误信息及标注的服务商、别名和上游模型；顶部汇总会显示成功与失败的数量，其他模型已完成的回答仍会保留。检查网关终端日志、对应服务商的 `base_url`、密钥环境变量、上游模型 ID 和服务商访问权限；修改 YAML 后重启网关，再刷新页面确认模型列表已更新，然后重新提交对照。重新提交会再次调用所有当前勾选的模型，并非只重试失败项。若页面没有模型或列表加载失败，先确认网关已启动且配置中至少有两个可用模型，再刷新页面。用量或费用显示不可用不一定表示请求失败：上游可能未返回完整用量，或尚未配置估算所需单价；费用估算缺失不代表零费用。

使用本地 Ollama 对照时，先启动 Ollama 并拉取准备比较的模型。复制 `examples/ollama.yaml`，在 `providers[0].models` 下为每个要比较的模型添加配置项：`alias` 使用互不相同的网关模型别名，`model` 填写 Ollama 中实际存在的模型标签；保留 OpenAI 兼容地址 `http://127.0.0.1:11434/v1` 和空的 `api_key`，至少配置两个模型，再用修改后的配置启动网关：

```sh
cp examples/ollama.yaml ollama-compare.yaml
go run ./cmd/llm-router --config ./ollama-compare.yaml
```

打开 [http://127.0.0.1:8080/#playground](http://127.0.0.1:8080/#playground)，在“模型对照”区域勾选准备比较的 Ollama 模型，然后在“请求调试台”填写共同问题（也可选择调用预设）。点击“多模型对照”，确认对话框会列出问题、系统提示和模型；核对无误后点击“确认并对照”，即可在回答区并排查看结果。Ollama 本地调用通常不经过收费的云端上游；其他服务商的真实调用可能产生费用。

费用仅在上游返回完整的输入、输出令牌用量，且该模型已配置输入和输出单价时估算。可在 YAML 模型项中设置 `input_cost_per_1k_tokens`、`output_cost_per_1k_tokens`，也可在仪表盘“用量账单”中维护单价，字段格式见[用量账单](#用量账单)。页面会显示估算费用及计价依据；缺少用量或任一单价时不提供估算。估算按上游返回的用量和当前配置单价计算，只用于模型间比较，不代表上游实际账单或最终扣费。

对比完成后会自动将记录保存在本机浏览器，也可手动保存、重新打开或删除已有记录。记录仅保存在当前浏览器的本地存储中，不写入网关文件，也不会自动同步到其他浏览器或设备。每个回答可单独复制；本次问题、系统提示、模型身份、回答、首段响应时间、总耗时、用量、费用估算和失败信息可导出为 CSV 或 Markdown。

主网关管理 API、独立服务配置及 CLI/API 的运行和导出示例，见[模型对照 CLI 与 API 快速开始](docs/model-compare-cli-api.md)。

`examples/openai.yaml` 提供了两个 OpenAI 兼容模型示例。设置有权限调用这两个模型的密钥后即可启动主网关：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

访问 [http://127.0.0.1:8080/#playground](http://127.0.0.1:8080/#playground)，在“模型对照”区域勾选 `cloud` 和 `cloud-4.1-mini`，再在“请求调试台”输入提示词并点击“多模型对照”。确认对话框会显示共同问题、所选预设系统提示（如有）及两个模型；核对后点击“确认并对照”，即可同时向两个模型发送请求并排查看回答。页面直接读取当前主网关已配置的模型，无需另建对照配置；每个模型都会产生一次真实上游请求，服务商可能据此计费。费用估算单价可在“用量账单”中设置；估算只在上游用量和所需单价齐全时显示，实际账单以服务商为准。

## 模型试用

主网关页面的“模型试用”入口直接读取当前 YAML 配置中的模型，并通过真实网关请求进行聊天。页面支持创建、重命名、删除和恢复本地会话；会话在刷新后仍可继续。每次发送都会把当前会话的历史消息一并提交给所选模型，因此可以在同一段对话中途切换模型，继续基于此前的提问和回答交流。回答会随上游分段到达实时显示；停止生成或流中断时，页面保留已收到的部分文本并标记本轮未完成，不会自动补全或重试。流式显示不改变请求的实际路由、耗时统计或路由尝试详情，仍沿用现有记录语义；手动再次发送仍会创建新的网关请求，沿用现有路由、请求记录和上游用量处理语义。完整回答的每轮消息会显示实际路由模型、请求耗时和上游返回的令牌用量。该功能沿用网关已配置的服务商地址、凭据和模型路由，无需额外模型配置或独立提供商客户端。

会话默认以 JSON 保存在网关配置文件同目录的 `chat-sessions.json` 中。可在 YAML 中通过 `chat_sessions` 指定其他文件路径，例如：

```yaml
chat_sessions: data/chat-sessions.json
```

相对路径以配置文件所在目录为基准；网关会在每次会话变更后保存会话内容和逐轮用量信息。

可使用已有的 OpenAI 兼容配置启动并进行真实试用。下面的示例使用两个模型别名；请先设置有权调用它们的密钥：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

打开 [http://127.0.0.1:8080/model-playground](http://127.0.0.1:8080/model-playground)，新建一个会话，选择 `cloud` 并发送第一个问题；确认回答随生成过程逐段出现，完成后检查该轮显示的实际模型、耗时和用量。再选择 `cloud-4.1-mini` 发送追问，确认仍可基于第一轮内容作答，并在两轮消息中分别看到实际模型与耗时、用量。重命名会话后刷新页面，从会话列表恢复它并继续发送一轮追问；重新载入后的请求仍会携带之前的对话上下文。最后可从仪表盘的请求记录核对各轮实际调用。

网关运行后，也可用脚本从终端向两个真实模型发送相同提示词，并检查流式回答、用量和网关请求记录：

```sh
bash scripts/smoke-model-playground.sh cloud cloud-4.1-mini
```

请求会按实际服务商规则计费。页面中的令牌用量来自上游响应；若上游没有返回用量，页面会标记未提供。实际费用以服务商账单为准。没有可用模型凭据或上游服务时，可以检查页面和配置读取，但必须将真实模型试用记为未完成，不能用固定回答演示代替。

更详细的配置和冒烟步骤见[模型试用快速开始](docs/model-playground-quickstart.md)。
真实上游多轮会话的模型切换、刷新恢复和用量验收结果见[模型试用多轮会话验收](docs/model-playground-live-acceptance.md)。

### 模型试用提示词库

模型试用页的提示词库适合保存完整的系统提示词和用户提示词。新建或编辑模板时填写名称、用途说明、系统提示词和用户提示词；在任一提示词中使用 `{{变量名}}` 声明变量，例如 `{{audience}}` 和 `{{source_text}}`。保存后载入模板，填写变量值即可将展开后的系统提示词和用户消息发送给当前选中的模型。发送内容会作为当前会话的一轮消息保存，之后可以在同一会话切换模型，继续对话或复用模板进行比较。

例如，创建一个“产品说明评审”模板，系统提示词填写“你是面向 {{受众}} 的产品文案编辑”，用户提示词填写“请评审 {{产品}} 的介绍，指出一项优点和一项可改进之处”。在模型试用页载入模板后填写“受众”和“产品”，再选择模型并发送。网关会把替换后的系统提示词和用户消息保存到当前会话并发起真实请求；切换模型后可再次用同一组变量发送，结合保留的会话上下文比较回答。模板可在页面中编辑或删除，保存后供后续会话载入。

模板保存在网关配置文件同目录的 `prompt-library.json`，也可通过 YAML 的 `prompt_library` 指定其他路径：

```yaml
prompt_library: data/prompt-library.json
```

相对路径以配置文件所在目录为基准。模板管理与模型试用使用相同网关配置和真实请求链路，不需要另外设置模型凭据。

## 提示词模板

首页原有的“提示词模板”区域用于单独试用一段提示词；要在多轮“模型试用”会话中保存系统提示词和用户提示词并复用，请使用上面的“模型试用提示词库”。

在首页“提示词模板”区域点击“新建模板”，填写名称、说明和提示词。用 `{{字段名}}` 添加变量，例如 `{{audience}}` 和 `{{source_text}}`；保存后每个变量都会生成一个填写框。选择网关中已配置的模型并填写变量，点击“生成预览”检查替换后的提示词，或点击“发送给模型”直接发起真实请求。模型回答会显示在模板区域下方，可点击“复制回答”；也可以点击“在对话中使用”，将提示词带入对话工作区继续交流。

模板列表支持编辑、复制和删除，也可以导入或导出 JSON。模板默认保存到网关配置文件同目录的 `prompt-templates.json`，可在 YAML 中通过 `prompt_templates` 指定其他路径。示例配置如下：

```yaml
prompt_templates: prompt-templates.json

providers:
  - name: local
    base_url: http://127.0.0.1:9011/v1
    api_key: ""
    models:
      - alias: local
        model: demo-budget-model
```

模板也提供简洁的 HTTP 接口，便于脚本化管理。创建并渲染一个模板：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/prompt-templates \
  -H 'Content-Type: application/json' \
  -d '{"name":"产品摘要","description":"面向指定读者整理素材","prompt":"请为 {{audience}} 总结以下内容：\n\n{{source_text}}"}'

curl --fail --show-error http://127.0.0.1:8080/dashboard/api/prompt-templates/render \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"请为 {{audience}} 总结以下内容：\n\n{{source_text}}","values":{"audience":"新用户","source_text":"第一行素材\n第二行素材"}}'
```

渲染结果可通过模板运行接口发送给已配置的模型。将创建接口返回的 `id` 放入路径，`model` 使用配置中的模型别名：

```sh
curl --fail --show-error http://127.0.0.1:8080/dashboard/api/prompt-templates/TEMPLATE_ID/run \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","values":{"audience":"新用户","source_text":"第一行素材\n第二行素材"}}'
```

响应包含 `rendered_prompt` 和 `completion`。无需外部密钥时，可用本地演示上游完成一次实跑。先启动演示上游，再启动网关：

```sh
python3 scripts/demo_provider.py --name local --port 9011
go run ./cmd/llm-router --config examples/demo.yaml
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)，在“提示词模板”中选择 `budget` 模型，创建模板、填写变量并点击“发送给模型”，确认“模型回答”显示后点击“复制回答”。运行 `bash scripts/smoke-prompt-templates-local.sh` 可自动启动本地兼容演示端点与网关，验证模板保存、变量替换、真实网关请求和响应结果；脚本会自动清理临时进程和文件。

## 模型响应速度对比

启动网关并打开仪表盘，在导航中选择“速度对比”进入模型响应速度对比区域。至少选择两个已配置模型并输入共同问题，页面会通过网关向各模型发起真实请求，显示响应状态、首字延迟、请求总耗时和返回内容。完成后可复制完整对比结果。它适用于快速查看延迟和回答；需要确认后并行比较模型回答、查看用量或保存并导出对照记录时，请使用[模型对照](#模型对照)区域，或从“请求调试台”点击“多模型对照”开始。

没有真实上游时，可复用[无密钥双模型演示](#无密钥双模型演示)启动 `examples/demo.yaml` 中的 `budget`、`rapid` 本地样例模型，再打开 [速度对比](http://127.0.0.1:8080/#provider-latency)，输入共同问题并点击“开始测速”。样例端点会回显问题作为回答；请求只在本机网关与端点之间流转，不会发送到外部服务。这里测得的是本地演示链路耗时，不代表真实模型性能。

也可以通过接口读取可用模型并发起测速。先调用模型列表接口，使用响应中每个模型的 `id` 字段；该字段由服务商名称和模型别名编码得到，请不要手动拼接：

```sh
curl --fail --show-error \
  http://127.0.0.1:8080/dashboard/api/provider-latency/models
```

将上一步返回的两个 `id` 填入 `model_ids`，再提交共同问题：

```sh
curl --fail --show-error \
  -H 'Content-Type: application/json' \
  -d '{"model_ids":["<第一个模型的 id>","<第二个模型的 id>"],"prompt":"请用一句话回答。"}' \
  http://127.0.0.1:8080/dashboard/api/provider-latency/run
```

响应的 `results` 数组按请求模型返回结果。每项包含模型信息、`status_code`、`status`、`ttft_ms`（首字延迟，毫秒）、`total_ms`（总耗时，毫秒）和 `content`；失败时还会包含 `error`。接口会向每个模型各发起一次真实流式请求，可能产生上游费用。

“首字延迟”是网关发出上游请求后，收到第一个非空文本片段所用的时间；“总耗时”是从发出请求到读到流结束标记 `[DONE]` 的时间，包含首字等待和后续生成时间。可以用 `总耗时 - 首字延迟` 估算首个文本片段到流结束的剩余耗时：首字延迟偏高而差值较小，通常说明主要等待发生在首字到达前；首字较快而差值偏大，则说明耗时更多在首字之后。该差值不是纯模型生成速度，还会受到输出长度、上游处理和网络传输影响。页面会并行请求所选模型，因此结果反映的是当前机器、网络、上游负载及并发条件下的一次测量，不是稳定的性能承诺；可在相近条件下多次运行观察差异。

默认使用当前网关 YAML 中配置的模型、服务商地址及认证信息，真实上游调用可能按服务商规则产生费用。若没有 API 密钥或可用上游，可在仓库根目录运行无密钥本地冷启动演示；它不依赖已有网关配置：

```sh
python3 examples/stream_timing_demo.py
```

演示需要 Python 3 和 Go 1.22 或更新版本，不需要额外 Python 包、API 密钥或外部模型服务。脚本会在临时目录构建并启动网关及本地 OpenAI 兼容流式上游，分别向 `quick-first-slower-stream` 和 `slow-first-fast-stream` 发送两次流式请求，并向只返回角色、心跳及空内容的模型发送一次请求。它校验历史计时、筛选后的中位数和有效样本数、上下游 SSE 内容及事件节奏，并输出脱敏计时结果；预设延迟仅用于演示指标解读，不是实际模型性能测试。默认运行结束后自动停止服务并清理临时配置和用量数据库。需要通过浏览器检查请求历史时，使用 `python3 examples/stream_timing_demo.py --serve` 保持服务运行，按 `Ctrl+C` 停止并清理。脚本不回显请求或响应正文，正文仅在进程内用于校验。首次构建若本机未缓存 Go 模块，Go 工具链可能需要下载仓库声明的依赖。

需要快速验证“速度对比”页面资源、模型列表和两模型真实测速链路时，可运行一键冒烟脚本。脚本会创建临时配置，启动本地流式上游和真实网关，不需要 API 密钥，结束后自动清理进程与临时文件：

```sh
bash scripts/smoke-provider-latency.sh
```

要用真实 Chromium 验证控制台中的双模型测速、成功与失败状态、回答和总耗时，可运行：

```sh
python scripts/smoke_router_provider_latency.py
```

该脚本只调用本地样例上游，不需要 API 密钥或外部服务；需要 Go、Python 3、Python Playwright 和当前 Playwright 可启动的 Chromium。脚本不会下载浏览器，运行产物和临时配置会在 `$TMPDIR` 下创建并自动清理。

排查时可按以下顺序检查：

- 模型列表为空或少于两个模型：确认配置至少有两个模型，重启网关后刷新页面；本地演示启动成功后会自动配置两个模型。
- 请求失败或网关无法启动：查看终端中的 Go 构建/启动错误，并确认 `127.0.0.1` 的网关端口未被其他进程占用；本地演示会自动选择端口。
- 首字延迟显示为“—”：上游必须返回带非空 `choices[].delta.content` 的流式片段；只有角色信息或空内容的片段不算首字。
- 总耗时缺失、请求失败或只收到部分回答：检查上游是否正常结束 SSE 流并发送 `data: [DONE]`，以及代理是否缓冲了流式响应；缓冲会使观测到的首字延迟偏高。

## 用量账单

启动网关后，可访问仪表盘顶部的“用量账单”或 [http://127.0.0.1:8080/#usage-costs](http://127.0.0.1:8080/#usage-costs)，维护模型单价并查看按日账单统计；也可访问 [http://127.0.0.1:8080/usage-breakdown/](http://127.0.0.1:8080/usage-breakdown/) 打开独立的“模型用量与费用”页面，或点击主仪表盘顶部的“用量与费用”直接进入。选择 API 客户端、起止日期和模型后点击“查询用量”，页面会汇总请求数、输入与输出令牌、平均延迟及估算费用，并显示模型和请求明细。汇总明细可按列排序；单次请求行可跳转到仪表盘中的对应请求详情。调用数包含已记录的成功与失败请求，平均延迟统计有耗时记录的调用。日期范围含首尾两天，按 UTC 统计；费用币种为美元（USD）。导出汇总或请求明细 CSV 时，会沿用当前客户端、日期和模型筛选条件。

仪表盘用量账单中选择日期范围和模型后点击“筛选”，可查看该范围内的请求次数、令牌用量与估算费用。在“单次请求明细”中点击“查看”可展开调用详情；也可导出当前日期和模型筛选下的请求 CSV，或导出汇总 CSV。请求记录与汇总使用同一套已保存模型单价。

也可通过 `usage-csv` 命令将本地已保存的用量按日、服务商和模型汇总为 CSV 并写入标准输出。`--from` 和 `--to` 使用 `YYYY-MM-DD` 格式，日期按 UTC 解释且包含首尾两天；省略日期时默认最近 7 个 UTC 日期（含今天）。命令只读取本地记录，不会请求上游服务；例如：

```sh
go run ./cmd/llm-router usage-csv --config examples/openai.yaml
go run ./cmd/llm-router usage-csv --config examples/openai.yaml --from 2026-12-10 --to 2026-12-16 > usage.csv
```

CSV 列依次为：`日期`、`服务商`、`模型`、`请求数`、`输入令牌`、`输出令牌`、`缓存输入令牌`、`估算费用（USD）`、`已知费用小计（USD）`、`用量未知请求`、`价格未配置请求`。请求数包含已保存的成功和失败请求；令牌只累计上游明确报告的值，缓存输入令牌包含在输入令牌中。费用按当前保存的单价估算：全部请求均可估算时填写总估算费用，已知费用小计只合计可估算的请求；缺少可用令牌或单价时，相应令牌/费用字段留空，不表示为零，未知用量和未配置价格的请求分别计数。日期范围内没有匹配记录时，命令成功输出仅含表头的 CSV。

费用趋势只汇总可估算费用；若某日存在上游未返回用量或未设置单价的调用，页面会说明缺失情况，不会将无法估算的费用画成零。仪表盘原有的“用量账单”区域用于维护模型单价和查看既有按日账单统计。

单价按每千令牌填写。`input_cost_per_1k_tokens` 和 `output_cost_per_1k_tokens` 可在网关 YAML 中配置；首次启动时会用它们初始化对应模型的账单价格，之后可直接在页面修改并保存。可选的缓存输入单价 `cached_input_cost_per_1k_tokens` 为空时，缓存令牌按普通输入单价计算。每条用量记录的费用按以下口径估算：

```text
((输入令牌 - 缓存输入令牌) × 输入单价
 + 缓存输入令牌 × 缓存输入单价
 + 输出令牌 × 输出单价) ÷ 1000
```

未单独填写缓存输入单价时，第二项使用输入单价。若上游没有返回缓存令牌数，网关会将已知输入令牌按普通输入单价估算，并在缓存用量栏留空。页面明确按当前保存的单价重新计算所选日期内的历史费用；网关不代表上游账单，实际扣费可能因供应商计费规则、折扣、上下文计费方式或缺失用量而不同。

统计来源是网关保存的真实调用记录。网关记录上游响应提供的令牌用量，并按 UTC 日期归档和汇总；页面按所选 API 客户端、日期范围和模型筛选这些记录。客户端通过请求中的 API 密钥归类，页面只使用匿名标识，不展示密钥原文；未提供密钥的请求可作为单独客户端筛选。令牌汇总只累加上游已提供的数值，缓存令牌包含在输入令牌内，不会重复计入总令牌量。估算费用使用当前保存的模型单价回算所选范围内的历史记录，因此修改单价后，过去日期的趋势和明细费用也会更新。上游未返回用量的请求显示“用量未知”，不会记成零令牌或零费用；历史记录中缺失的字段也不会从请求内容推算补齐。缓存令牌仅在上游提供时单独统计。账单从启用用量记录后开始累积；启用前的请求不会补录。价格保存在配置指定的 JSON 文件中，用量记录保存在同目录的 JSONL 文件中，默认分别为配置文件所在目录下的 `usage-costs.json` 与 `usage-costs.jsonl`。

配置示例：

```yaml
usage_costs: usage-costs.json

providers:
  - name: openai
    base_url: https://api.openai.com/v1
    api_key: "${OPENAI_API_KEY}"
    models:
      - alias: gpt
        model: gpt-4.1-mini
        input_cost_per_1k_tokens: 0.0004
        output_cost_per_1k_tokens: 0.0016
        # 可选；不填写时缓存输入按输入单价估算
        cached_input_cost_per_1k_tokens: 0.0001
```

只配置了输入或输出其中一项时，网关不会据此推定完整请求费用；在页面补齐需要的价格后，账单会按保存的价格重新计算。单价按模型别名和服务商保存；不同服务商使用同一别名时，可分别填写单价。

## 调用、错误、耗时与令牌趋势

启动网关并打开主仪表盘，在顶部导航选择“调用趋势”，或直接访问 [http://127.0.0.1:8080/#usage-trends](http://127.0.0.1:8080/#usage-trends)。页面汇总网关已记录的真实请求，可选择开始和结束日期，并按模型筛选；也可直接选择近 7 天、近 30 天或近 90 天。趋势图按日和模型展示调用次数、错误率、平均响应耗时和总令牌量；概览显示调用次数、失败请求数、整体错误率、平均响应耗时，以及输入、输出令牌合计。点击“下载 CSV”可导出当前日期范围和模型筛选对应的数据。

真实后端验收记录见 [调用趋势真实后端验收记录](docs/usage-trends-real-backend-acceptance.md)。

失败请求按记录状态为 `failed`（不区分大小写）或 HTTP 状态码不低于 400 判定；错误率为失败请求占调用次数的比例，错误率趋势按 UTC 日期和模型展示。页面使用网关持久化的请求记录；`usage_costs` 未设置时，记录默认保存在配置文件同目录的 `usage-costs.jsonl`。调用次数包含已记录的成功与失败请求。平均耗时只纳入有耗时记录的请求；令牌量来自上游响应提供的用量，没有返回用量的请求不会被当作零令牌。请求会从启用用量记录后开始累积，历史记录中没有的字段不会补算。日期统计按 UTC 归档。需要查看当前价格估算的费用及请求明细时，可从导航打开“用量与费用”；该页面与“调用趋势”共用网关请求记录，但侧重费用账单。

日期范围内没有记录时，页面提示“所选日期范围内没有已记录的请求。”；该范围有记录但模型不匹配时，提示“所选日期范围内有请求记录，但没有与所选模型匹配的请求。”，可切换到“全部模型”或调整日期重试。

本地端到端验收命令为 `bash scripts/smoke_usage_dashboard.sh`，需要 Go、Python 3、curl、Python Playwright 和可用的 Chromium。脚本在 `$TMPDIR` 下隔离配置与请求记录，启动真实网关和本地测试上游，验证日期及模型筛选、错误趋势和两种空状态，并检查浏览器错误与 HTTP 5xx；不需要外部分析服务或真实模型密钥，退出时自动清理服务与夹具。

## 按 API 客户端查看用量

调用网关的 `/v1/chat/completions` 接口时，可在 `Authorization: Bearer <客户端密钥>` 或 `X-API-Key` 请求头中携带客户端 API 密钥。为每个集成使用不同且固定的密钥，便可分别统计用量。网关不验证客户端密钥，仅用它区分调用方；它与 `providers[].api_key` 中配置的上游服务商密钥无关。

用量记录只保存密钥的 SHA-256 标识。页面和 CSV 使用“密钥 · 哈希值前 8 位”作为匿名标签，不显示密钥原文。未携带密钥的请求归入“未提供密钥”，无法关联到密钥的旧记录归入“历史记录（密钥未知）”。

例如，在调用现有 OpenAI 兼容接口时添加 `Authorization` 请求头：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Authorization: Bearer client-key-example' \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"你好"}]}'
```

为不同集成设置不同的 Bearer 值后，按相同方式调用即可分别统计，例如：

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Authorization: Bearer chatbot-integration' \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"你好"}]}'

curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Authorization: Bearer report-integration' \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"生成摘要"}]}'
```

在主仪表盘顶部点击[密钥用量](http://127.0.0.1:8080/#key-usage)，选择起止日期（按 UTC 统计，含首尾两天），然后点击“应用筛选”。

- 选择“全部密钥”，可比较所选日期范围内各密钥的请求数、令牌用量和估算费用。
- 选择一个密钥，可查看该密钥的模型和服务商分布、每日用量及单次请求明细。点击“下载此密钥 CSV”仅导出该密钥在所选日期范围内的请求明细，包含令牌用量和估算费用。

费用按[用量账单](#用量账单)中当前保存的模型单价（美元/千令牌）估算，修改单价后历史费用也会重算。上游未返回完整的输入、输出令牌数或缺少所需单价时，请求仍计数，CSV 的费用栏留空，并分别用“用量未知”或“价格未配置”标明原因。若只有部分请求可估算，汇总中的已知费用仅为这部分请求的小计，不能当作全部费用。

密钥用量与用量账单共用网关已保存的请求记录，包含成功和失败的调用，也包含流式请求。请求校验或路由阶段提前返回的请求、语音接口请求不计入。令牌只汇总上游返回的数值，不从请求内容推算，也不补录此前未记录的请求。

如需进一步按模型筛选、查看平均延迟或跳转到请求详情，可从主仪表盘顶部点击“用量与费用”，打开独立的“模型用量与费用”页面。

## 将历史调用带入调试

“请求记录”中的真实聊天调用可以作为下一次调试的起点。展开调用并点击“带入调试”，页面只会载入历史记录中已留存的模型、消息和生成参数；未留存的请求正文或字段无法恢复，页面不会根据回答补造。带入调试只填充编辑器，不会自动发送请求。

1. 启动网关并打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)，先通过调试台或兼容接口发送一次聊天请求。
2. 在“请求记录”中展开这条调用，点击“带入调试”，检查已载入的模型、消息和生成参数。
3. 按需编辑调试内容。若某些输入未被历史记录留存，则无法从该调用恢复这些内容。
4. 只有在明确点击“发送请求”后，网关才会通过正常的 `/v1/chat/completions` 路由发起调用；发送时使用当前配置及服务商认证，并作为一条新的调用记录保存。原历史记录不会被覆盖。

### 从失败请求复制 cURL 并重试

先按[快速开始](#快速开始)配置并启动网关，确保目标模型已配置；真实服务商配置见[真实提供方配置](#真实提供方配置)。在主仪表盘“请求记录”中展开一条失败的聊天请求，点击“复制脱敏 cURL”。复制前不会发起请求。

在准备执行命令的终端设置网关客户端标识，然后把复制命令 JSON 正文中的 `<REPLACE_WITH_MESSAGE>` 换成自己的消息内容，不要替换包围它的双引号。含双引号、反斜杠或换行的内容需按 JSON 字符串规则转义；单引号可直接输入。命令通过带引号的 JSON here-doc 传递正文，避免 shell 再次展开内容。展开详情会读取已留存的请求元数据；模板只提取明确记录的模型别名和 `stream` 参数，不包含历史消息、凭据、Cookie 或查询串密钥，也不会恢复其他未记录字段，因此不是完整重放。客户端标识只用于区分调用方和统计用量，不是上游服务商密钥：

```sh
export GATEWAY_API_KEY='local-demo'
```

随后粘贴并执行页面复制的命令；确认其中只有自己的消息和客户端标识。

执行后，命令仍通过网关的 `/v1/chat/completions` 入口和当前路由配置请求上游，并新增一条调用记录。重试会再次调用上游，可能消耗令牌或产生费用；分享命令前请检查并移除个人信息、业务机密及真实凭据。

也可以通过管理 API 读取历史详情，再将编辑后的聊天请求提交到正式接口。详情接口为 `GET /api/requests/{请求编号}`，响应中的 `request` 是历史记录，`replay_request` 是已保存的模型、消息和生成参数快照；请求列表不会包含输入快照。先读取详情：

```sh
REQUEST_ID='替换为请求记录编号'
curl --fail --show-error \
  "http://127.0.0.1:8080/api/requests/${REQUEST_ID}" \
  -H 'Accept: application/json'
```

使用快照作为编辑起点，将修改后的模型别名、消息和生成参数放入 JSON，再以 `POST /v1/chat/completions` 提交。下面的 `local` 必须替换为网关中已配置的模型别名；`X-Router-Provider` 是可选头，仅在要沿用原服务商时传入 `replay_request.router_provider` 的值，不要将 `router_provider` 当作 JSON 请求字段发送。网关会使用服务商配置中的凭据访问上游，并在响应头 `X-LLM-Router-Request-ID` 中返回新请求编号：

```sh
curl --fail --show-error -D replay-headers.txt \
  http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"改写后的提示词"}],"temperature":0.4}'
```

历史调用只可带入网关实际留存的请求输入；超过 1 MiB 的请求不会保存供带入调试使用的输入快照，因此无法恢复其请求正文。上游未返回令牌用量时，记录会显示“未提供”，不会把缺失值当成零。点击“发送请求”会调用当前配置的真实服务商并可能产生费用。启动方式与普通模型调用相同，例如：

```sh
export OPENAI_API_KEY='你的 API 密钥'
go run ./cmd/llm-router --config examples/openai.yaml
```

要验证完整真实链路，可设置真实 OpenAI 兼容端点后运行浏览器冒烟脚本：

```sh
export OPENAI_BASE_URL='https://api.example.com/v1'
export OPENAI_API_KEY='你的 API 密钥'
bash scripts/smoke-request-replay.sh
```

脚本会先创建真实调用，再从管理页修改提示词和模型别名并重放，核对修改后的回答、耗时、令牌统计、正式路由响应中的请求编号及其对应的新历史记录。若端点的 `/models` 未返回可识别模型，额外设置 `REPLAY_SMOKE_UPSTREAM_MODEL` 为上游模型 ID。该脚本会产生真实上游调用。

可用本地浏览器冒烟脚本验收“带入调试”流程：

```sh
bash scripts/smoke_history_to_debug.sh
```

脚本使用 Python Playwright 和 Chromium，并复用本机可用的 Playwright/Chromium；它通过可控上游验证确认发送前没有上游调用、编辑后的请求正文确实到达上游、原历史记录保持不变，以及缺失输入快照时页面如实提示无法恢复。验收证据默认写入自动创建的临时目录；设置 `HISTORY_DEBUG_ARTIFACT_DIR` 可指定证据输出目录并保留产物。

## 可移植 JSON 重放包

请求记录中的聊天调用可导出为 JSON 重放包，也可从已有重放包导入到请求编辑器。包内字段包括 `version`（版本）、`kind`（包类型）、`created_at`（创建时间）、已清理的 `request`、路由 `metadata`、供查看或复制的 `curl` 文本，以及有限的 `response_summary`。它是便于分享和继续调试的文件，不是凭据或配置备份。当前支持版本 `1`，文件大小上限为 8 MiB。

导出时，网关会移除请求中常见的密钥、令牌、密码、认证信息及敏感请求头，并清理 HTTP(S) URL 中的用户信息和敏感查询参数。清理规则无法识别所有私密内容；提示词、消息、响应摘要及其他普通字段仍可能包含个人信息或业务机密。分享文件前请检查 JSON 和 cURL 文本，并按需手动脱敏；不要因为文件经过清理就视为完全匿名。

在请求重放面板点击“导入 JSON 重放包”并选择文件后，页面只会恢复可编辑草稿，不会自动发送。检查或修改模型、消息和生成参数后，只有手动点击“运行重放包”才会发起新调用；它使用当前网关路由和服务商配置，可能产生上游费用，并保存为新的调用记录，不会覆盖原历史记录。包内的 `curl` 仅作为文本随包保存，不会在导入时执行。

导入仅支持单个有效 JSON 对象、版本 `1` 且不超过 8 MiB 的重放包。若文件格式、版本或字段校验失败，请使用当前版本重新导出；若提示包内含凭据，请先移除相关认证字段后重新导入。运行失败时可先检查模型别名是否仍配置、编辑请求后重试；重试仍会创建新的上游调用。可用本地浏览器冒烟脚本验证导出、导入和运行流程：

```sh
python scripts/smoke_request_replay_bundle.py
```

脚本使用受控的本地上游，不需要真实服务商凭据；证据默认写入临时目录，设置 `REQUEST_REPLAY_BUNDLE_ARTIFACT_DIR` 可指定证据输出目录并保留产物。

## 完整请求模板

请求模板位于实际请求调试页的“请求模板”管理区，用于保存完整聊天请求 JSON，包括模型别名、消息和生成参数。点击“新建模板”，在 JSON 字符串值中用 `{{变量名}}` 标出每次需要填写的内容，例如消息里的 `{{用户问题}}` 和模型字段里的 `{{模型}}`，然后保存模板。选中模板后，页面会为每个不同变量显示输入框；普通变量会按文本替换，数值参数（如 `temperature`、`max_tokens`）必须填写有效的 JSON 数字，`stream` 变量必须填写 `true` 或 `false`。填写全部变量后检查“替换后的完整 JSON 预览”，再点击“载入到请求重放”，核对或编辑请求，最后手动发送。变量值只用于当前页面的预览和本次载入，不会写回模板；重新选择模板或刷新页面后需要重新填写。选中已有模板后修改名称、说明或请求 JSON 并保存即可编辑，也可删除模板。模板管理 API 为 `GET`/`POST /dashboard/api/request-templates`，并通过 `GET`/`PUT`/`DELETE /dashboard/api/request-templates/{id}` 读取、更新或删除单个模板。默认模板存储在网关 YAML 配置文件同目录下的 `request-templates.json`。可在 YAML 顶层通过 `request_templates` 指定其他路径；相对路径仍以配置文件所在目录为基准：

```yaml
request_templates: data/request-templates.json
```

模板中的 `stream` 参数随请求一起载入重放，沿用现有的流式响应处理。模板区的“查看命令”会根据编辑器中的原始请求 JSON 生成 cURL；如果请求含变量占位符，命令中仍会保留占位符，不会自动带入变量输入框里的值。也可在请求调试页通过现有“从 cURL 导入”入口载入命令请求草稿；导入不会执行命令，核对后再手动发送。如需生成 cURL、Python 或 JavaScript 示例，或在仪表盘直接试运行请求，则使用主仪表盘的“代码示例”区：选择模型并填写消息，点击“生成示例”；“试运行”会发送请求，切换到 cURL 标签并点击“复制代码”则可复制命令。执行复制的命令前，先设置网关客户端标识：

```sh
export GATEWAY_API_KEY='local-demo'
```

执行 cURL 命令或在页面发送请求都会通过网关访问真实上游，可能产生费用或消耗配额。`GATEWAY_API_KEY` 仅用于识别网关客户端和统计用量，不要填入上游服务商密钥。保存前请检查请求 JSON、变量占位符和内容，移除个人信息、业务机密及其他不应长期留存或共享的内容。

可运行 [`bash scripts/smoke_copy_curl.sh`](scripts/smoke_copy_curl.sh) 使用本地测试上游验证模板 UI 生成、复制并执行 JSON 与 SSE cURL 命令，同时检查中文、换行、单双引号、反斜杠、变量、反引号及 shell 元字符，以及请求参数和响应；通过时会打印复制的命令、请求与响应，失败时会列出命令、退出码、标准输出和标准错误。该脚本依赖 Bash、Go、Python 3、Python Playwright、已安装的 Playwright Chromium 和 `curl`，不调用真实服务商；配置、浏览器用户数据和网关二进制放入自动清理的临时目录，并复用 Go 默认构建缓存以避免重复冷编译。CI 会在可用时复用 Playwright Chromium，否则安装后运行该 smoke。代码示例区的生成与执行可通过 [`bash scripts/smoke-request-curl.sh`](scripts/smoke-request-curl.sh) 验证；请求模板的保存、读取和重放 API 可通过 [`bash scripts/smoke-request-templates.sh`](scripts/smoke-request-templates.sh) 验证。

本地模板冒烟测试使用 Playwright 和 Chromium，并启动临时网关和本地兼容测试上游。

```sh
python3 scripts/smoke_request_template.py
```

脚本验证重启网关后仍可载入带占位符的模板，填齐变量后可查看完整 JSON 预览、载入重放并发送。它核对本地上游收到的非流式请求及浏览器显示的响应。

流式调试台的分段显示可运行 `python3 -B scripts/smoke_stream_preview.py` 验证。主调试页的 cURL 导入、编辑后发送，以及流式和非流式响应由 `python3 scripts/smoke_curl_import.py` 验证。

首次启动且尚无模板时会自动创建一个经过脱敏的“简短对话”示例。示例只包含首个已配置模型别名、普通对话消息和生成参数，不含服务商 API 密钥。模板不会保存 API 密钥或其他凭据；请求发送时由网关使用服务商配置中的认证信息，带有凭据字段的请求会被拒绝。请勿把密钥写进请求 JSON。

保存或读取模板本身不会调用模型；通过网关提交其中的请求才会访问真实上游，并可能产生费用或消耗配额。提交前请核对目标模型、消息内容、输出长度等参数，并确认当前路由和服务商配置符合预期。

以下为脱敏后的请求模板 JSON 结构示例：

```json
{
  "templates": [
    {
      "name": "简短对话",
      "description": "适用于单轮对话的简洁请求。",
      "request": {
        "model": "已配置的模型别名",
        "messages": [
          {"role": "user", "content": "请用一段简洁的话回答。"}
        ],
        "temperature": 0.3,
        "max_tokens": 256
      }
    }
  ]
}
```

无需外部 API 密钥即可运行本地冒烟验证。该命令会启动临时网关和本地兼容测试上游，验证从历史记录取得请求内容、模板创建/编辑/列表、重启后的持久化，以及通过网关再次提交请求并写入新历史记录；它不访问真实服务商，也不会产生真实服务商费用：

```sh
bash scripts/smoke-request-templates.sh
```

## 请求历史用量筛选与导出

可用本地双模型演示生成请求记录，无需 API 密钥或真实上游。需要 Go 1.22 或更新版本、Python 3 和 `curl`；请先确认 9011、9012 和 8080 端口可用。在仓库根目录打开三个终端并保持进程运行：

终端 1 启动预算演示上游：

```sh
python3 scripts/demo_provider.py --name 预算演示 --port 9011 --latency-ms 100 --echo-prompt
```

终端 2 启动快速演示上游：

```sh
python3 scripts/demo_provider.py --name 快速演示 --port 9012 --latency-ms 30 --echo-prompt
```

终端 3 启动网关：

```sh
go run ./cmd/llm-router --config examples/demo.yaml
```

在另一个终端向网关发送请求；`budget` 和 `rapid` 是 `examples/demo.yaml` 中配置的网关模型别名。每次成功调用都会新增一条历史记录：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"budget","messages":[{"role":"user","content":"给我一句本地演示回答"}]}'
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"rapid","messages":[{"role":"user","content":"再生成一条历史记录"}]}'
```

若要生成失败记录，在终端 2 按 `Ctrl+C` 停止 9012 端口的快速演示上游，保持网关运行，再发送一次 `rapid` 请求：

```sh
curl --fail --show-error http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"rapid","messages":[{"role":"user","content":"生成一条本地失败记录"}]}'
```

此时预期返回 HTTP 502，`curl` 以非零状态退出，网关保存失败记录。完成后可按终端 2 的原命令重启上游。原始 `examples/demo.yaml` 未给 `rapid` 配置 fallback；若已自行配置 fallback 或改用路由策略，请先暂时停用相关 fallback，或停止全部候选演示上游，否则请求可能被备选模型成功处理，不会计为最终失败。

打开[主仪表盘的请求记录](http://127.0.0.1:8080/#requests)，在“请求用量筛选”中按开始日期、结束日期、模型和状态设置条件，然后点击“应用筛选”；也可输入关键词匹配请求 ID、时间、模型、服务商、状态、HTTP 状态码或错误摘要。模型按网关别名匹配；状态可选全部、成功或失败。日期按 UTC 解释并包含首尾日期；默认范围为最近 7 个 UTC 日期（含今天）。页面会汇总筛选结果的请求量、成功率和延迟，并展示失败明细。选择 `rapid` 和“失败”，即可查看刚才生成的失败记录。

失败明细中的“错误摘要”只显示安全归类，例如“上游网络请求失败”“上游响应读取失败”或“上游返回 HTTP 503”；无法归类时显示“请求失败”。摘要不展示原始上游错误、响应正文或密钥；成功记录的错误摘要为空。可以输入“上游网络请求失败”等摘要关键词进一步筛选。

“导出 CSV”和“导出 Markdown”均沿用已应用的当前筛选。CSV 包含 10 列：请求 ID、时间、模型、服务商、状态、HTTP 状态码、总延迟、首 Token 等待时间、首字后输出耗时和错误摘要；不包含提示词、请求正文或响应正文。Markdown 还包含当前筛选结果的汇总指标。筛选结果为空时，页面显示空结果提示并禁用 CSV 导出；调整条件并重新应用筛选，有匹配记录后即可导出 CSV。

可运行本地冒烟脚本验证筛选、汇总和导出功能：

```sh
bash scripts/smoke_usage_insights.sh
python3 scripts/smoke_model_health_summary.py
```

### 路由目标请求摘要

启动网关后，在主仪表盘点击“路由目标请求摘要”，或打开 `/#route-usage-summary`。页面列出服务商、配置模型别名、上游模型、已保存请求数、最近调用时间（UTC）和记录状态；点击“刷新摘要”可重新读取本地记录。配置中没有调用记录的目标也会列出，并显示“暂无调用记录”。

每条保存的网关请求记录计为一次，包含失败请求；统计按记录顶层的服务商名称和配置模型别名精确匹配，而不是上游模型 ID，fallback 尝试不会拆分计数。页面、API 和 CLI 均只读取本地用量记录，不会请求上游服务或产生模型费用。

也可以通过 CLI 读取同一摘要：

```sh
llm-router route-usage-summary --config examples/openai.yaml
llm-router route-usage-summary --config examples/openai.yaml --provider openai --model cloud
```

`--provider` 和 `--model` 可分别筛选服务商和配置模型别名；筛选不区分大小写。

只读 JSON 接口为 `GET /dashboard/api/route-usage-summary`：

```sh
curl --fail --show-error \
  http://127.0.0.1:8080/dashboard/api/route-usage-summary
```

响应包含 `time_zone`（`UTC`）和 `targets`；每个目标包含 `provider`、`model`（配置别名）、`upstream_model`、`requests`、`last_called_at` 和 `has_records`。没有记录时，请求数为 `0`、最近调用时间为空字符串、`has_records` 为 `false`。

无需 API 密钥即可验证 CLI 的本地请求计数、最近调用时间、无记录提示和服务商/模型别名筛选；脚本不请求上游服务：

```sh
bash scripts/smoke_route_usage_summary.sh
```

### 按服务商和模型查看请求用量

`provider-usage` 命令按请求最终路由到的服务商和网关模型别名汇总已保存的聊天请求，只读取本地记录，不会请求上游服务。模型列是请求最终使用的网关别名（记录中的 `Model`），不是服务商的上游模型 ID。每个请求只计入最终目标一次；fallback 过程中的其他上游尝试不会重复计数。输出包括请求次数、成功率，以及上游明确报告的输入、输出和总令牌用量。成功率按 `completed` 状态的请求数除以该服务商与模型组合的请求总数计算。`--from` 和 `--to` 使用 `YYYY-MM-DD` 格式，日期范围按 UTC 统计并包含首尾两天；省略日期时默认最近 7 个 UTC 日期（含今天）。

```sh
go run ./cmd/llm-router provider-usage --config examples/openai.yaml
go run ./cmd/llm-router provider-usage --config examples/openai.yaml --from 2026-12-10 --to 2026-12-16
```

输入、输出和总令牌分别只累计上游明确报告的非负值；缺失、空值或负数不会推算或视为零。如果某字段完全没有可用值，会显示为“未知”；部分请求有该字段时，合计只包含已报告的值。总令牌仅采用上游报告的 `total_tokens`，不会通过输入与输出令牌相加推算。未报告 `usage` 的请求单独计数；已报告 `usage` 但缺少某个令牌字段的请求，会计入对应字段的未知请求数。若所选日期范围没有匹配记录，命令会提示“所选日期范围内没有服务商和模型用量记录”；请确认网关已保存所需日期的请求，或调整日期范围。

可通过临时本地数据验证命令，不会请求上游服务：

```sh
python3 -B scripts/smoke_provider_usage.py
```

### 近期上游调用表现

网页入口位于主仪表盘的“最近请求”区域。先启动网关并至少发送一条聊天请求，再打开该区域。“近期上游调用表现”按所属请求的创建日期（UTC）统计已保存的实际路由尝试，并按每次尝试使用的上游服务商和上游模型分别汇总。每条上游尝试计为一次；启用 fallback 时，失败的首选上游和后续备用上游都会分别统计，因此这里反映的是上游尝试表现，而不是请求最终返回给客户端的单一结果。选择开始日期、结束日期、上游模型和服务商后点击“应用筛选”，面板会显示上游尝试数、成功数、失败数、成功率、平均延迟、中位延迟、最小延迟、最大延迟和有效延迟样本数，并在表格中按上游服务商和上游模型列出相同指标。日期范围包含首尾两天，模型和服务商筛选都是精确匹配。

尝试结果为失败或 HTTP 状态码大于等于 400 时计为失败；延迟只统计有效非负样本，没有可用样本时对应延迟字段为空。旧记录若未保存逐次尝试明细，会继续按已有的请求级模型、服务商、状态和延迟字段汇总；系统不会据此补造历史 fallback 尝试，因此旧记录无法还原此前失败的上游。每行的“关联请求”链接会打开对应请求的历史详情，链接目标为 `/?request_id=<请求编号>#requests`，可核对请求时间及已保存的路由尝试顺序、上游服务商/模型、结果、状态码和耗时。

也可以直接读取 JSON 接口。日期范围包含首尾两天，日期按 UTC 解释；省略日期时默认最近 7 天（含当天），`model` 和 `provider` 是精确筛选条件：

```sh
curl --fail --show-error --get \
  --data-urlencode 'from=YYYY-MM-DD' \
  --data-urlencode 'to=YYYY-MM-DD' \
  --data-urlencode 'model=<模型别名>' \
  --data-urlencode 'provider=<服务商名称>' \
  http://127.0.0.1:8080/dashboard/api/model-health-summary
```

响应包含整体 `summary`、按上游模型和服务商拆分的 `models`，以及按时间从新到旧排列且去重的 `request_ids`。对保存了尝试明细的记录，`requests` 表示符合筛选条件的上游尝试次数；每个摘要还包含 `successes`、`failures`、`success_rate`、`average_latency_ms`、`median_latency_ms`、`min_latency_ms`、`max_latency_ms` 和 `latency_samples`。延迟字段在没有有效样本时为 `null`。`models` 中每行也包含该模型/服务商组合关联的请求编号。可用返回的请求编号读取完整历史详情：

```sh
curl --fail --show-error \
  'http://127.0.0.1:8080/api/requests/<请求编号>'
```

无需 API 密钥即可用本地临时上游验证 fallback 失败后切换、尝试统计、日期及模型/服务商筛选、请求详情中的路由记录和空结果：

```sh
bash scripts/smoke_provider_performance_view.sh
```

无需 API 密钥即可用本地临时上游验证真实网关请求、日期和模型/服务商筛选、汇总指标、请求编号跳转及空结果：

```sh
python3 scripts/smoke_model_health_summary.py
```

## 批量请求

将 CSV 中的提示词逐条发送到已配置的模型，并保存 CSV 与 JSONL 结果：

```sh
go run ./cmd/llm-router batch \
  --url http://127.0.0.1:8080 \
  --input examples/prompt_batches/prompts.csv \
  --model local \
  --prompt-column prompt \
  --csv-out answers.csv \
  --jsonl-out answers.jsonl
```

传入 `--id-column` 可保留输入文件中的行标识。要重试之前导出中失败的行，可再提供 `--rerun-unsuccessful --previous answers.csv`；也可用 `--select` 指定要重试的标识。

## 检查

当前 CI 门禁以 [`.github/workflows/ci.yml`](.github/workflows/ci.yml) 为准，包含 Go 格式、测试和构建，JavaScript 检查与测试，以及本地上游和浏览器冒烟。完整本地复跑需要 Git、Go 1.22 或更新版本、Node.js、Python 3、Bash、`curl`、Python Playwright 和 Chromium。浏览器环境按[路由经过浏览器验收](#路由经过浏览器验收)准备；若缺少 Python `requests`，下方命令会在临时虚拟环境中安装。请求重放冒烟仅在 `OPENAI_BASE_URL` 与 `OPENAI_API_KEY` 都已设置时调用真实上游，可能产生费用；任一未设置时脚本会报告跳过。

```sh
unformatted="$(git ls-files -z -- '*.go' ':!:vendor/**' ':!:.tmp-verification/**' ':!:.verify-tmp/**' ':!:.tmp-ci-modcache/**' ':!:.tmp-go-modcache/**' | xargs -0 -r gofmt -l)"
if [ -n "$unformatted" ]; then
  printf '%s\n' "$unformatted"
  exit 1
fi
go vet ./...
go test ./...
node --check internal/gateway/web/dashboard.js
node --check internal/gateway/web/curl-import.js
node --check internal/gateway/web/request-templates.js
node --check internal/gateway/web/model-compare.js
node --check internal/gateway/web/provider-latency.js
node --check internal/gateway/web/usage-trends.js
node --check internal/gateway/web/project-usage.js
node --check internal/gateway/web/route-usage-summary.js
node --check gateway/model_playground/web/app.js
node --check gateway/usage_breakdown/web/app.js
node --check gateway/usage_calendar/web/app.js
node --check gateway/request_cost_estimator/web/app.js
node --check gateway/routing_playground/web/app.js
node --check gateway/model_compare/web/app.js
node --check gateway/stream_playground/web/app.js
node --check gateway/usage_insights/web/app.js
node --check scripts/smoke-chat-workspace.mjs
node --test scripts/curl-import.test.js
node --test scripts/route-usage-summary.test.js
go build ./...
bash scripts/smoke_route_usage_summary.sh
bash scripts/smoke_usage_summary.sh
bash scripts/smoke-model-compare.sh
bash scripts/smoke_model_comparison.sh
bash scripts/smoke-model-favorites.sh
bash scripts/smoke-provider-latency.sh
bash scripts/smoke_provider_performance_view.sh
python3 -B scripts/smoke_provider_usage.py
bash scripts/smoke-request-preview.sh
bash scripts/smoke_ci_route_recovery.sh
bash scripts/smoke-request-templates.sh
bash scripts/smoke_route_matrix.sh
(
  set -e
  if ! python3 -Es -c 'import requests' 2>/dev/null; then
    requests_dir="$(mktemp -d)"
    trap 'rm -rf "$requests_dir"' EXIT
    python3 -m venv "$requests_dir/venv"
    . "$requests_dir/venv/bin/activate"
    python3 -m pip install 'requests>=2,<3'
  fi
  bash scripts/smoke-request-curl.sh
)
ci_artifacts="$(mktemp -d "${TMPDIR:-/tmp}/llm-router-ci-check.XXXXXX")"
export STREAMING_TRIAL_ARTIFACT_DIR="$ci_artifacts/streaming-trial-artifacts"
export CONNECTION_CHECK_ARTIFACT_DIR="$ci_artifacts/connection-check-artifacts"
export MODEL_COMPARE_ARTIFACT_DIR="$ci_artifacts/model-compare-artifacts"
export TWO_MODEL_PLAYGROUND_ARTIFACT_DIR="$ci_artifacts/two-model-playground-artifacts"
export REQUEST_TEMPLATE_ARTIFACT_DIR="$ci_artifacts/request-template-artifacts"
export CURL_IMPORT_ARTIFACT_DIR="$ci_artifacts/curl-import-artifacts"
export STREAM_PREVIEW_ARTIFACT_DIR="$ci_artifacts/stream-preview-artifacts"
export ROUTE_JOURNEY_ARTIFACT_DIR="$ci_artifacts/routing-journey-artifacts"
export HISTORY_DEBUG_ARTIFACT_DIR="$ci_artifacts/history-debug-artifacts"
mkdir -p "$STREAMING_TRIAL_ARTIFACT_DIR" "$CONNECTION_CHECK_ARTIFACT_DIR" "$MODEL_COMPARE_ARTIFACT_DIR" "$TWO_MODEL_PLAYGROUND_ARTIFACT_DIR" "$REQUEST_TEMPLATE_ARTIFACT_DIR" "$CURL_IMPORT_ARTIFACT_DIR" "$STREAM_PREVIEW_ARTIFACT_DIR" "$ROUTE_JOURNEY_ARTIFACT_DIR" "$HISTORY_DEBUG_ARTIFACT_DIR"
bash scripts/smoke_route_dry_run.sh
bash scripts/smoke_route_preview.sh
bash scripts/smoke_route_usage_report.sh
bash scripts/smoke_provider_connectivity.sh
bash scripts/smoke_streaming_trial.sh
test -s "$STREAMING_TRIAL_ARTIFACT_DIR/partial-stream.png"
test -s "$STREAMING_TRIAL_ARTIFACT_DIR/completed-stream.png"
test -s "$STREAMING_TRIAL_ARTIFACT_DIR/disconnected-stream.png"
test -s "$STREAMING_TRIAL_ARTIFACT_DIR/conversation-partial.png"
test -s "$STREAMING_TRIAL_ARTIFACT_DIR/conversation-completed.png"
test -s "$STREAMING_TRIAL_ARTIFACT_DIR/validation.json"
bash scripts/smoke_connection_check.sh
test -s "$CONNECTION_CHECK_ARTIFACT_DIR/connection-check.png"
test -s "$CONNECTION_CHECK_ARTIFACT_DIR/validation.json"
python3 -B scripts/smoke_model_compare_browser.py
python3 scripts/smoke_two_model_playground.py
python3 -B scripts/smoke_request_template.py
python3 scripts/smoke_curl_import.py
python3 -B scripts/smoke_stream_preview.py
bash scripts/smoke_copy_curl.sh
bash scripts/smoke_route_journey.sh
test -s "$ROUTE_JOURNEY_ARTIFACT_DIR/direct.png"
test -s "$ROUTE_JOURNEY_ARTIFACT_DIR/fallback.png"
test -s "$ROUTE_JOURNEY_ARTIFACT_DIR/failed-route.png"
bash scripts/smoke_history_to_debug.sh
test -s "$HISTORY_DEBUG_ARTIFACT_DIR/history-debug-failed-route.png"
test -s "$HISTORY_DEBUG_ARTIFACT_DIR/history-debug-editor.png"
test -s "$HISTORY_DEBUG_ARTIFACT_DIR/history-debug-new-route.png"
test -s "$HISTORY_DEBUG_ARTIFACT_DIR/history-debug-no-snapshot.png"
bash scripts/smoke-request-replay.sh
bash scripts/smoke_request_csv_export.sh
bash scripts/smoke_usage_costs.sh
bash scripts/smoke_usage_trends.sh
bash scripts/smoke_usage_insights.sh
python3 scripts/smoke_model_health_summary.py
bash scripts/smoke_model_health_view.sh
bash scripts/smoke_upstream_connectivity.sh
bash scripts/smoke-speech-generation.sh
bash scripts/smoke-model-fallback.sh
bash scripts/smoke_key_usage.sh
bash scripts/smoke-routing-presets.sh
bash scripts/smoke-routing-playground.sh
```

### 路由预览恢复冒烟

`smoke_ci_route_recovery.sh` 以临时目录中的配置文件和数据文件启动真实网关进程，再启动本地计数上游。它检查命令行批量预览的命中与未匹配结果、仪表盘接口的策略路由及备用项、固定服务商预览，并核对过程没有产生调用记录或联系上游。该检查不需要外部模型服务或凭据。最近一次本地执行通过，结果包含 `upstream_requests=0`、`usage_records=0`。

```sh
bash scripts/smoke_ci_route_recovery.sh
```

`smoke_gateway_startup.sh` 使用临时配置和隔离的数据目录启动真实 `llm-router` 网关入口，并请求 `/v1/models` 确认服务可用且返回配置的模型。此探测不访问上游，也不依赖凭据；CI 会与路由恢复冒烟一并运行。

```sh
bash scripts/smoke_gateway_startup.sh
```

`smoke_usage_breakdown.sh` 使用真实模型服务手动验收用量明细页面，不属于 CI 检查：

```sh
bash scripts/smoke_usage_breakdown.sh
```

脚本默认连接 `http://127.0.0.1:11434/v1`，读取模型目录并经临时网关发送真实聊天请求，然后检查 `/usage-breakdown/` 页面中的模型、调用次数、令牌量和费用记录。若使用其他 OpenAI 兼容端点，可设置 `USAGE_BREAKDOWN_BASE_URL`；必要时用 `USAGE_BREAKDOWN_UPSTREAM_MODEL` 指定上游模型。外部端点需设置 `OPENAI_API_KEY`，本机 Ollama 等无认证端点可不设置。真实请求可能产生上游费用；没有可用模型服务时，这项真实调用验收尚未完成，不能用本地测试上游代替。
