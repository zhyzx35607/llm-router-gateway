# 当前提交历史调试 CI 恢复记录

## 故障与复现

- 工作流：`CI`。
- 失败运行：[`49197781508`](https://github.com/zhyzx35607/llm-router-gateway/actions/runs/49197781508)，对应提交：`e479a2452e2b4a8359e556f0c0865193fb085d5f`。
- 失败步骤：`Smoke test browser history to debug`。
- 在失败提交上的本地复现命令：`bash scripts/smoke_history_to_debug.sh`。
- 隔离重放结果：在临时 worktree 对失败提交运行旧脚本，主上游请求记录为 `401`，脚本因“原始测试请求应以全部路由失败结束”断言以退出码 `1` 结束。这复现了代码级故障，但不是对原始远端日志的直接读取。

GitHub Actions 运行与 jobs 元数据确认了上述 SHA、失败步骤，以及该步骤之前检查成功、之后的步骤因失败而跳过。当前环境的 `gh auth status` 显示未登录；`gh run view 49197781508 --log-failed` 和必需的 `gh run list --commit "$(git rev-parse HEAD)" --json workflowName,headSha,status,conclusion,url` 均无法通过 CLI 完成，未认证的原始日志下载请求也返回 HTTP 403。因此，本记录不声称已审阅失败步骤的完整原始日志。旧提交对象仍可在本地仓库中检查；使用下述命令可以直接重放当时的脚本并观察其退出结果：

```sh
git switch --detach e479a2452e2b4a8359e556f0c0865193fb085d5f
bash scripts/smoke_history_to_debug.sh
```

如果在同一工作副本中切换提交，复现后应切回目标分支。更安全的做法是在 `$TMPDIR` 下创建临时克隆，并在其中切换到该 SHA。

## 根因与修复

冒烟脚本把 `HISTORY_DEBUG_PRIMARY_KEY`、`HISTORY_DEBUG_BACKUP_KEY` 这样的环境变量名同时当成预期 Bearer token。网关从配置引用变量并使用变量对应的密钥发送请求，但 fixture 校验的却是变量名字符串，所以它提前返回 `401`，没有进入用例需要的 `503` / `429` 故障切换场景。

提交 `b99b73511bc5ebcb75b06b49e6504cf76af3914d` 将环境变量名与测试密钥值分开，并让 fixture 按真实配置的密钥值鉴权。该提交还修复了另一项直接相关的历史恢复问题：路由切换后，历史快照保留最初请求的模型及未固定到备用服务商的选择；`TestConfiguredModelFallbackRetriesTransportFailure` 覆盖并断言了这项行为。没有删除、跳过或放宽既有路由断言。

当前提交的一键本地复现/验收命令为：

```sh
bash scripts/smoke_current_head_recovery.sh
```

它调用现有 `smoke_history_to_debug.sh`，以真实网关、两个本地 OpenAI 兼容测试上游和真实 Chromium 浏览器验证请求到达上游、请求历史与响应关联、路由详情、带入调试、显式发送、原记录保持不变及缺失快照提示。不会访问真实服务商。需预先安装仓库所用 Go、Python Playwright 和与该 Playwright 驱动匹配且可启动的 Chromium；脚本本身不会下载浏览器。

## CI 与可复核产物

CI 工作流保留原构建、静态检查、测试和 smoke 命令，并运行 `scripts/smoke_current_head_recovery.sh`。成功完成时，`history-to-debug-browser-smoke` artifact 应包含 `revision.json`、`validation.json`、`upstream-requests.json`、`browser-events.json`、服务/失败日志、`exit-code.txt` 和四张路由状态截图；失败运行可能只有部分产物。工作流摘要记录此次运行链接、检出的提交 SHA，以及 Pull Request 的源提交 SHA；上传目录中的 `revision.json` 记录对应的运行与提交信息，便于将产物绑定到实际检查的版本。

GitHub Actions 运行 [`49209329964`](https://github.com/zhyzx35607/llm-router-gateway/actions/runs/49209329964) 对应当前基线提交 `1ac9861ba5c3c14ecd9e4862d528bfda85ae9116`，截至 2026-12-14 04:01:18 UTC 已完成并成功；Jobs 元数据显示该工作流中的构建、静态检查、测试及全部 smoke 步骤成功。它不包含本工作区尚未提交的 CI 证据记录改动，因此这些改动提交后仍须等待新提交的必需检查完成。当前环境可读取运行与步骤元数据，但不能下载 GitHub artifact；本地真实浏览器验收的脱敏证据、四张截图和退出状态保存在 `$TMPDIR/current-head-recovery/browser-artifacts`。最终交付前仍须按完整 head SHA 检查所有必需工作流；缺失、等待、跳过、取消或失败均不能视为通过。
