# looplite Todo(对应 tasks/plan.md)

> 每完成一项勾选并在下方追加一行验证证据(命令 + 结果)。
> 2026-12-04 定位反转:looplite = 派活方(工单台 + 资源供给中心),不调用 CLI、不驱动 agent、不装 CLI。
> 2026-12-04 二次修订:补工单模型、协同回写七件套、资源版本锁定、定时生成工单、A5 接口规格。

## 已完成(定位反转前)

- [x] Task 1: 导入源码 + module/env 改名(looplite)——commit 07bab9c
- [x] Task 2: 删除外围包——commit 07bab9c(12 包 + engine 10 文件)
- [x] Task 3: 断链接线修复 + Windows 平台拆分——commit dc35232(build/vet/tidy 三绿)
- [x] Task 5: local driver 解禁 + 4 个 Windows 执行障碍修复——commit 4a45696
  ⚠️ 新定位下 local 沙箱属越界,随 Task A1 删;该条只保留平台拆分(fslock/platform 拆分)部分
- [x] Task 3.5 部分:A/B/E 桶已清;F 桶 web 根因修复(appBundlePath 转正斜杠)
- [x] 品牌清理(另一会话)——commit 5196ee4 / cc018d9 / 7882a2c

## Phase A: 定位反转的减法

- [ ] Task A1: 删 internal/runtime 全部 + internal/engine 全部 + tasks 表/TasksRepo
  - [ ] 连带删 httpapi 依赖文件(assistant_* / run_* / runner_* / workspace_* / stream / space_lanes / executor_models / clarify_session / cli_models_probe)
  - [ ] 连带删 domain 中仅被它们使用的模型(sandbox profile / artifact blob / observability / run 的大部分)
  - 验收:`go build ./... && go vet ./...` 绿;`grep -rn "looplite/internal/runtime\|looplite/internal/engine" --include="*.go" .` 为空(非空须逐条列 文件:行号+理由)
- [ ] Task A2: 删 managedcli / gatemcp / gitwork / procwatch + schedule 执行器耦合部分 + cmd/looplite-gate-mcp
  - 保留:internal/cronexpr、定时规则 CRUD、到点生成工单的触发器
  - 删除:schedule.Service 的 Dispatcher/RunDispatcher/BaselineGuard/AssistantPrep、httpapi/schedule.go 派发端点、httpapi/assistant_cron.go
  - 验收:grep 无残留 import;`go mod tidy` 跑两次后 `git diff --exit-code go.mod go.sum` 为空;列 go.mod require 删除项清单
- [ ] Task A3: 抽 internal/workflow(流程域最小内核:模板/节点/关口/路由纯判定 + NextStatus 状态机)
  - 验收:workflow 包不 import runtime/engine/repo;NextStatus 与路由纯函数有单测
- [ ] Task A4: 工单模型 + 状态机 + CAS 认领 + 协同面七件套
  - [ ] WorkOrder 模型 + work_orders 表 + WorkOrderRepo
  - [ ] 状态机动作经 internal/workflow.NextStatus 判定
  - [ ] 认领 CAS:`UPDATE ... WHERE status='open' AND version=?`
  - [ ] 讨论串/事件时间线/验收判定/产出/交接/阻塞/关注者 七表 + repo + httpapi
  - 验收:并发认领测试(双客户端同领,只一个成功);非法迁移测试;状态变更自动落事件
- [ ] Task A5: 资源仓库三件套 + 版本锁定 + 按规格五实现接口
  - [ ] CLI 配置模板 / skills / MCP 服务定义 + resource_versions 表
  - [ ] 发布即新版本;工单领单时快照版本
  - 验收:agent 经 MCP 取到 CLI 配置与 skills;取历史版本可用;工单快照不随仓库新版本漂移
- [ ] Task A6: 定时生成工单 + cmd 改名(cmd/looplite、cmd/looplite-mcp)+ CLI 薄壳
  - 验收:cron 到点在池中生成 open 工单且资源版本已快照;CLI 能列任务并领取
- [ ] Checkpoint A:链路闭环 + 工单字段完整性 + 多流程各一条 + 定时生成一条(至少一种真实 agent)

## Phase B: 精简面

- [ ] Task B1: SQLite 主通路 + 种子(工单/需求/资源,资源带版本)
- [ ] Task B2: 前端裁剪(web 工单板/需求池/资源仓库/人工关口;chatbot 只留资源浏览)
- [ ] Task B3: 认证简化(密码 + PAT)
- [ ] Task B4: httpapi 路由收尾 + 测试套件重写

## Phase C: 打磨

- [ ] README 重写(looplite 原生文档)
- [ ] 端到端演示脚本 + 文档

## 开放问题(等用户答案)

1. 工单产出是否要支持「上传文件到 looplite」而非仅链接?(当前:仅链接 + preview)
2. 人工关口的逐条判定,是否允许 agent 只读回看人的驳回意见?(当前:可读,经评论串)
3. 定时规则是否需要限制同一模板的生成速率?(当前:不限)

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
npm --prefix chatbot test && npm --prefix chatbot run build
```
