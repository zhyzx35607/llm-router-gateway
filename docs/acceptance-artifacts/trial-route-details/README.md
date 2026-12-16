# 试发路由详情验收记录

- 执行日期：2026-12-16（UTC）
- 验证脚本：`bash scripts/smoke_trial_route_details.sh`
- 脚本退出码：`0`，实际 stdout 保存在 `smoke_trial_route_details.stdout`，退出记录保存在 `smoke_trial_route_details.exit`。
- 浏览器验收：本地真实网关进程、两个本地模拟上游及 Chromium；通过仪表盘实际发起三种试发请求。详情见 `browser-validation.json`，上游收到请求的顺序和状态见 `upstream-requests.json`。

## 场景结果

| 场景 | 网关结果 | 界面尝试顺序与耗时 |
| --- | --- | --- |
| 直连成功 | HTTP 200 | `primary-provider` / `primary-upstream-model`：HTTP 200，95 ms |
| 主上游失败后备用成功 | HTTP 200 | `primary-provider`：HTTP 503，162 ms；随后 `backup-provider`：HTTP 200，122 ms |
| 所有上游失败 | HTTP 429 | `primary-provider`：HTTP 503，78 ms；随后 `backup-provider`：HTTP 429，144 ms |

`upstream-requests.json` 中 `receive_sequence` 为 1 至 5，逐条对应上述试发场景和界面尝试顺序；三种场景的仪表盘截图分别为 `direct.png`、`fallback.png` 和 `all-fail.png`。尝试耗时是网关诊断及界面展示的耗时；上游处理耗时另列于接收记录中。

## 隐私与范围

脱敏检查结果见 `privacy-check.json`。上游使用本地模拟服务，不代表真实服务商可用性。验证使用合成凭据确认鉴权匹配，但不保存凭据值或 `Authorization` 值；失败 fixture 曾返回私有错误标记和合成凭据，原始错误正文、HAR 和原始网关日志均未保存，检查确认凭据及私有错误标记未出现在界面或已提交产物中。截图是原始仪表盘面板截图，未覆盖或替换界面内容。

仓库 `.github/workflows/ci.yml` 的 33 个 `run` 步骤亦已在本地执行并全部以退出码 0 结束。未配置真实上游凭据，因此工作流中的请求重放冒烟按脚本预期跳过真实请求。
