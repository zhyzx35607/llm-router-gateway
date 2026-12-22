# 双模型对照追问真实浏览器验收证据

- 验收日期：2026-12-22。
- 执行命令：`ROUTER_COMPARISON_FOLLOWUP_ARTIFACT_DIR=/tmp/router-comparison-followup-r3.29xs97 python3 -B scripts/smoke_router_comparison_followup.py`。
- 结果：`Router comparison follow-up smoke passed.`；`validation.json` 中 48 项检查全部通过，`status` 为 `passed`，`fixture_secrets_redacted` 为 `true`。
- 运行边界：真实 Chromium 通过真实 Go 网关访问两个本地 OpenAI 兼容夹具；不连接真实服务商，不证明线上模型质量、额度或权限。

## 相对 40562eb 的完整差异

`diff-from-40562eb.patch` 是相对基线 `40562eb` 的完整 Git patch，`diff-from-40562eb.stat` 和 `diff-from-40562eb.numstat` 提供汇总。当前功能差异共 7 个文件，`1125` 行新增、`59` 行删除：

- `.github/workflows/ci.yml`：`+19/-0`，加入双模型追问真实浏览器冒烟和产物断言；
- `README.md`：`+16/-2`，补充追问用法、本地演示边界和冒烟命令；
- `internal/gateway/model_compare_test.go`：`+74/-0`，核对每个模型只收到自己的完整消息历史；
- `internal/gateway/web/index.html`：`+28/-10`，加入追问表单、轮次容器和导出入口；
- `internal/gateway/web/model-compare.css`：`+18/-0`，加入追问与历史轮次样式；
- `internal/gateway/web/model-compare.js`：`+185/-47`，实现独立多轮历史、失败回答隔离、追问发送和多轮导出；
- `scripts/smoke_router_comparison_followup.py`：`+785/-0`，真实网关、真实浏览器、双夹具、失败首轮和脱敏产物验收。

本次没有删除原有测试或 CI 检查；原工作流步骤仍在，新增步骤位于原有模型对照冒烟之后。

## 实际浏览器结果

成功场景先提交首问，再只填写追问但不点击发送：浏览器和上游都保持 2 次请求；点击“发送追问”后，浏览器经网关共发 4 次比较请求，上游共收到 4 次请求，页面展示两轮且两侧回答均完成。失败场景中模型 A 首轮返回上游 HTTP 503，模型 B 首轮成功；页面只收到预期的比较接口 HTTP 502，随后追问两侧均完成。两种场景合计 8 次比较请求。成功场景无 HTTP 5xx、控制台错误或页面异常；失败场景只有预期的 `502 (Bad Gateway)` 网络提示，无页面异常。

### 成功场景上游实际消息

模型 A（`followup-upstream-a`）实际收到：

```json
[
  {"role":"user","content":"请指出初始问题中的颜色并给出一个简短标记。"},
  {"role":"assistant","content":"模型 A 首轮答案：蓝色标记。"},
  {"role":"user","content":"基于刚才的回答，复述你自己的标记并说明原因。"}
]
```

模型 B（`followup-upstream-b`）实际收到：

```json
[
  {"role":"user","content":"请指出初始问题中的颜色并给出一个简短标记。"},
  {"role":"assistant","content":"模型 B 首轮答案：红色标记。"},
  {"role":"user","content":"基于刚才的回答，复述你自己的标记并说明原因。"}
]
```

两侧的追问消息均为各自的首轮用户消息、各自的助手回答、同一条追问；另一侧回答没有进入历史。

### 失败场景上游实际消息

模型 A 首轮实际收到一条用户消息并返回 HTTP 503，`response_content` 为 `null`。因此模型 A 的追问实际只有两条用户消息，没有错误文字，也没有伪造的助手消息：

```json
[
  {"role":"user","content":"请验证首轮失败后仍可追问。"},
  {"role":"user","content":"请继续回答，并说明你是否有首轮答案。"}
]
```

模型 B 首轮成功后，追问实际携带自己的首轮助手回答：

```json
[
  {"role":"user","content":"请验证首轮失败后仍可追问。"},
  {"role":"assistant","content":"模型 B 首轮答案：红色标记。"},
  {"role":"user","content":"请继续回答，并说明你是否有首轮答案。"}
]
```

这直接核验失败侧不会将上游错误文字 `本地样例首轮请求失败。` 写入助手历史，也核验成功侧的助手历史不会串入另一模型。

## 归档产物

- `validation.json`：原始脱敏校验结果，包含 48 项检查、浏览器事件、两种场景的上游请求历史和导出路径；只保留鉴权是否匹配的布尔值，不保留密钥。
- `模型对照追问.md`：真实浏览器下载的两轮 Markdown 导出，包含第 1/2 轮问题、两侧回答和完成状态。
- `router-comparison-followup.png`：成功场景真实 Chromium 截图，包含两轮结果。
- `router-comparison-followup-failure.png`：失败首轮后追问成功的真实 Chromium 截图，包含失败状态、无回答提示和第二轮两侧完成结果。
- `diff-from-40562eb.patch`：相对基线的完整差异；`diff-from-40562eb.stat`、`diff-from-40562eb.numstat`：对应统计。

所有归档文件均已执行 fixture 密钥扫描；未发现认证密钥。截图和导出文件来自本次运行，不是手工拼接或静态模拟。
