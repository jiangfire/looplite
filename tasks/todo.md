# looplite Todo(对应 tasks/plan.md)

> 每完成一项勾选并在下方追加一行验证证据(命令 + 结果)。
> 2026-12-04 定位反转:looplite = 派活方(任务台 + 资源供给中心),不调用 CLI、不驱动 agent、不装 CLI。

## 已完成(定位反转前)

- [x] Task 1: 导入源码 + module/env 改名(looplite)——commit 07bab9c
- [x] Task 2: 删除外围包——commit 07bab9c(12 包 + engine 10 文件)
- [x] Task 3: 断链接线修复 + Windows 平台拆分——commit dc35232(build/vet/tidy 三绿)
- [x] Task 5: local driver 解禁 + 4 个 Windows 执行障碍修复——commit 4a45696
  ⚠️ 新定位下 local 沙箱属越界,随 Task A1 删;该条只保留平台拆分(fslock/platform 拆分)部分
- [x] Task 3.5 部分:A/B/E 桶已清;F 桶 web 根因修复(appBundlePath 转正斜杠)
- [x] 品牌清理(另一会话)——commit 5196ee4 / cc018d9 / 7882a2c

## Phase A: 定位反转的减法

- [ ] Task A1: 删 internal/runtime 全部 + internal/engine 全部
  - [ ] 连带删 httpapi 依赖文件(assistant_* / run_* / runner_* / workspace_* / stream / space_lanes / executor_models / clarify_session / cli_models_probe)
  - [ ] 连带删 domain 中仅被它们使用的模型(sandbox profile / artifact blob / observability / run 的大部分)
  - 验收:build 绿;无残留 import
- [ ] Task A2: 删 managedcli / gatemcp / gitwork / procwatch / schedule + cmd/looplite-gate-mcp
  - 验收:无残留 import;go mod tidy 后无孤儿依赖
- [ ] Task A3: 抽 internal/workflow(流程域最小内核:模板/节点/关口/路由纯判定)
  - 验收:workflow 包不 import runtime/engine/repo;路由纯函数有单测
- [ ] Task A4: 状态机 + 任务认领 CAS(待领取→已领取→进行中→待确认→完成)
  - 验收:并发认领测试(双客户端同领,只一个成功)
- [ ] Task A5: 资源仓库三件套(CLI 配置模板 / skills / MCP 服务定义+探测)
  - 验收:agent 能经 MCP 取到 CLI 配置与 skills 列表
- [ ] Task A6: cmd 改名(cmd/looplite、cmd/looplite-mcp)+ CLI 薄壳
  - 验收:agent 挂 MCP 能领活回写;CLI 能列任务并领取
- [ ] Checkpoint A:外部 agent 经 MCP 领活→回写进度→人工关口→完成,链路闭环(至少一种真实 agent)

## Phase B: 精简面

- [ ] Task B1: SQLite 主通路 + 种子
- [ ] Task B2: 前端裁剪(web 保留 issues/tasks/状态跟踪/settings;chatbot 只留资源浏览)
- [ ] Task B3: 认证简化(密码 + PAT)
- [ ] Task B4: httpapi 路由收尾 + 测试套件重写

## Phase C: 打磨

- [ ] README 重写(looplite 原生文档)
- [ ] 端到端演示脚本 + 文档

## 待用户确认的开放问题

1. 人工关口形态:agent POST「请审」→ 平台置待确认 → 人在 web 通过?还是 MCP 工具触发?
2. 产出预览:agent 上传文件到 looplite,还是只贴 URL/摘要?
3. 资源仓库是否需要版本概念(skills 升级、MCP 定义变更)?

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
npm --prefix chatbot test && npm --prefix chatbot run build
```
