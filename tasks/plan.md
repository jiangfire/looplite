# Implementation Plan: looplite(LoopForge 去沙箱轻量分叉)

## Overview

looplite 是 LoopForge(腾讯开源,MIT)的去沙箱轻量分叉:小团队共享的中心服务,内置需求池 + 小型 LOOP 流程(编排 Agent 驱动本机 coding CLI)+ 人工关口,web / CLI / MCP 三入口共用一套 HTTP API。v1 人工派发(网页/CLI/MCP 领活),状态机预留「待派发」态供 v2 runner 自动派发;Jira/禅道等外部工作源二期以同步适配器身份导入需求池。

## 战术:fork-and-prune,不是重写

LoopForge 已内置全部去沙箱接缝(已验证):
- `internal/runtime/sandbox_manager.go:471` — driver 为空或 `"local"` 即走 `localSandbox`(无隔离 os/exec,实现仅几十行 `sandbox_local.go`)
- `internal/runtime/conversation_process.go:728` — 会话进程同样有 local 分支
- `defaultExecutionRunner(run)==""` 即纯本地执行,是引擎主路径
- `internal/repo/opentest.go` — sqlite(glebarez 纯 Go)测试通路已存在,主体 SQL 与 sqlite 兼容
- runtime 的 headless CLI 协议层(`agent_cli*.go`/`provider_*.go`/`protocol.go`)与沙箱完全解耦,是直接可用的核心资产

裁剪规模:删约 4.5-5 万行后端 + 约 1.5 万行前端,修 6 处接线;保留后端核心约 8-10 万行(httpapi+repo 后续可再减半)。保留 MIT LICENSE 与来源标注。

## Architecture Decisions

| # | 决策 | 理由 |
|---|---|---|
| D1 | fork-and-prune,保留 LICENSE/MIT 归属 | 重写等价功能预计 2 万+行;裁剪只删不改核心 |
| D2 | module 改名 `agentflow`→`looplite`,env 前缀 `AGENTFLOW_`→`LOOPLITE_`(Phase 0 一次性机械替换) | 分叉将长期演进,早改名早干净 |
| D3 | SQLite 为主存储(glebarez),启动靠 automigrate + Go 种子,绕开 `migrations/*.sql`(MySQL 方言) | 小团队单机部署;sqlite 通路已被上游测试验证 |
| D4 | 沙箱只留 local driver;docker/seatbelt/bwrap 代码全删;workflow 默认沙箱=local | 用户核心诉求;Windows 无 seatbelt/bwrap |
| D5 | 交付通道保留 GitHub 适配器,删 TAPD/工蜂 | LOOP 交付节点需要 PR 通道;TAPD 用户明确不要(**开放问题①,待确认**) |
| D6 | `internal/managedcli` 先保留(runtime 靠它定位 CLI 二进制),二期简化为纯 PATH 查找 | 减少一次性断链面 |
| D7 | `internal/schedule`(656 行)保留 | v2 自动派发的家,依赖面小 |
| D8 | 前端保留 web 壳 + 四核心视图(issues/approvals/runs/collaboration)+ 精简 settings;chatbot 保留聊天主体,删 SopDesigner/AgentBrowser/WorkspaceIDE | 产品定位:需求池 + 流程 + 会话,砍外围 |
| D9 | 附件存储沿用上游本地盘方案 | 与需求池「全量写」对齐,不引入新存储 |

## Task List

### Phase 0: 移植与编译恢复(地基)

- [ ] **Task 1: 导入源码 + 改名**
  复制 LoopForge → looplite(排除 `.git`、构建产物、`local/`、`third_party/`、`e2e/`、`webtest/`、`deploy/`),保留 LICENSE 并在 README 标注来源;module 与 env 前缀机械改名;looplite 现有 go.mod/go.sum 重写为裁剪后的依赖集(含 creack/pty 去留评估:headless 模式不需要,暂删)。
  验收:`go build ./...` 在未裁剪状态下通过(允许编译警告)。
  依赖:无。规模:L

- [ ] **Task 2: 整体删除外围包与外围前端文件**
  删:internal/{knowledge,evolution,botinteraction,notification,preview,gongfeng,gitegress,runeval,runner,gatemcp,observability,auth(SSO)}、tracker 的 TAPD/工蜂部分(视 D5)、cmd/agentflow-runner、cmd/loopforge-account、web 外围页面 js/css、compose/Dockerfile。**此步编译必红,属预期**。
  验收:删除清单核对无误,无半删状态(每个目标包整目录消失)。
  依赖:Task 1。规模:L

- [ ] **Task 3: 断链接线修复(编译错误驱动)**
  按编译错误逐个修:`server.go` 装配(30 handler 互引)、`cmd/main.go` 装配链、`engine.Engine` 的 knowledge/preview/evolution 钩子、assistantHandlers 反向注入回调(runs/runners/schedule/notifications)、repo analytics/delivery 文件、web index.html rail 按钮 + app.js 路由分支与被删页面的引用。
  验收:`go build ./...` 绿;`go vet ./...` 干净;服务能启动(db 未接前允许启动失败)。
  依赖:Task 2。规模:XL → 按包拆成 3a(engine+repo)/3b(httpapi)/3c(前端)三个子任务

- [ ] **Task 4: SQLite 主通路 + 种子**
  `repo.Open`(repo.go:245)加 sqlite 分支(路径式 DSN,env `LOOPLITE_DB`);启动只用 automigrate;内置 LOOP/角色种子从 migrations 的 JSON 改为 Go 端常量或启动时读取;`opentest.go` 通路提升为生产路径。删 MySQL 驱动依赖(或保留编译开关,默认关)。
  验收:空目录启动 → 自动建库建表 → 注册管理员 → 登录成功;`go test ./...`(上游裁剪后的 sqlite 测试)全绿。
  依赖:Task 3。规模:M

- [ ] **Checkpoint 0**:单二进制 `looplite serve` 在 Windows 上启动,web 页面可登录,需求列表空态正常。人工检查后进 Phase 1。

### Phase 1: 去沙箱 + Windows 适配

- [ ] **Task 5: local driver 解禁**
  `domain/assets.go:289` 放开 local(`ValidateFrozenSandbox` 删除拒绝分支);`ResolveSandboxDriver`(:295)加 windows→local;新建 workflow/会话默认沙箱 profile = local;UI 上沙箱选择收敛为「本机直跑」。
  验收:能创建并保存带 local profile 的 workflow/会话,校验不再拒绝。
  依赖:Checkpoint 0。规模:S

- [ ] **Task 6: docker 专属调用点清零**
  `engine/node_execute.go` bindDockerWorkspace/dockerImageNeedsBuild、`workspace_preparation.go`、`sop_sandbox.go`、runtime `sandbox_docker*.go`/`git_isolation.go` 等删改;错误路径改为明确提示「本机直跑模式」。
  验收:`grep -r "docker" internal/` 仅剩注释或无关命中;跑一次 agent 节点走 local 全程。
  依赖:Task 5。规模:M

- [ ] **Task 7: Windows 平台适配**
  `syscall.Flock` → 跨平台文件锁(参考 procwatch 的 group_windows.go 先例);路径分隔符/换行/终端差异排查;`creack/pty` unix-only 调用点隔离(build tag)。
  验收:Phase 0 的验收流程在 Windows 真机复跑无平台报错。
  依赖:Task 6。规模:M

- [ ] **Checkpoint 1(核心里程碑)**:无 Docker 的 Windows 机器上,web 建需求 → Main Bot/LOOP 驱动本机 coding CLI 在真实仓库干活 → 人工关口确认 → 完成回写。**CLI 矩阵逐个真机验证:claude -p / codex exec / opencode / DSH / pi**(上游 provider 层已覆盖 10 种 CLI,验证而非新写)。人工验收后进 Phase 2。

### Phase 2: 产品面裁剪

- [ ] **Task 8: Main Bot 提示词与审批简化**
  `httpapi/assistant.go:1304-1330` 系统提示词裁剪(去 LOOP 模板推荐/TAPD/知识库内容);审批模式 drafts 机制简化为直接执行 + 人工关口(v1 不做草稿审批)。
  验收:会话中 Main Bot 不再提及已删功能;平台工具清单只含保留项。
  依赖:Checkpoint 1。规模:S

- [ ] **Task 9: 前端外围视图清理**
  web rail 只留 issues/approvals/runs/collaboration + 精简 settings;删对应路由分支、页面 js/css;chatbot 删 SopDesigner/AgentBrowser/WorkspaceIDE 及其入口;需求列表页去掉「导入 TAPD」等死入口。
  验收:四核心视图 + 会话全部可用,console 无错误,无死链接/死按钮;`npm --prefix chatbot test` 与构建绿。
  依赖:Checkpoint 1(可与 Task 8 并行)。规模:L

- [ ] **Task 10: httpapi 外围路由清理**
  删 evolution/knowledge/bot/skillhub/market/preview 等残留路由与 handler 文件;SSE/stream 面收敛。
  验收:`go build`/`go test` 绿;API 冒烟(登录/需求 CRUD/触发运行/会话)通过。
  依赖:Task 3b(实际随 Phase 0 已大半完成,此为收尾)。规模:S

- [ ] **Checkpoint 2**:web 界面 = 精简版 LoopForge,核心流(建需求→跑→确认→完成)顺滑。人工验收。

### Phase 3: 入口完备

- [ ] **Task 11: 认证简化**
  密码注册/登录(首账号管理员)+ PAT(CLI/MCP 用);删 SSO/网关信任头残留。
  验收:CLI 用 PAT 调 API 成功;错误口令 401。
  依赖:Checkpoint 2。规模:S

- [ ] **Task 12: MCP 网关瘦身**
  `internal/mcpserver` 平台工具清单收敛到需求/运行读写 + 会话;`cmd/looplite-mcp`(原 agentflow-mcp)stdio 薄壳保留。
  验收:Claude Code 挂上 MCP,list/claim/comment/transition 工具可用,agent 能领活并回写。
  依赖:Task 11。规模:S

- [ ] **Task 13: CLI 薄壳**
  `cmd/looplite`:login / issues list|show|create|comment|transition / runs list|show。直调 HTTP API。
  验收:不开浏览器完成一次「建需求→触发→看结果」。
  依赖:Task 11。规模:M

- [ ] **Checkpoint 3(交付)**:coding agent 挂 MCP 领活干活回写全链路 + CLI 可用。全量测试 + 构建绿,README 更新。

### Phase 4(二期,本期不实施)

- runner 守护进程自动派发(消费状态机「待派发」态)
- Jira/禅道同步适配器 → 需求池
- managedcli 简化为 PATH 查找

## Risks and Mitigations

| 风险 | 影响 | 缓解 |
|---|---|---|
| server.go 中心化装配,删包连锁断 | 高 | Task 2/3 分离:先删文件,再按编译错误修接线;不追求一次删净 |
| chatbot 深度耦合平台 MCP 工具 | 中 | 先保工具注册面,只裁工具清单;渐进删组件 |
| MySQL 方言残留(sqlite 路径) | 中 | 上游测试已全跑 sqlite;残留点(生成列/JSON_TABLE)逐个回退 |
| Windows 未知坑(Flock/pty/路径/终端) | 中 | procwatch 已有 windows 先例;Checkpoint 1 强制真机验证 |
| httpapi/repo 体量仍大(裁后 ~5 万行) | 低 | 接受;Phase 4 后按需再瘦身 |
| 分叉后无法跟进上游 | 低 | 接受;保留来源标注,必要时人工 cherry-pick |

## Open Questions

1. **交付通道**:LOOP 交付节点保留 GitHub PR 适配器(D5 建议),还是全删、靠 agent 自己的 gh CLI 提 PR?
2. **需求池「全量写」的附件**:沿用上游本地盘存储即可,还是需要进 DB?(默认:沿用本地盘)

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1          # 上游惯例 -p 1(进程组/端口类测试)
npm --prefix chatbot test
npm --prefix chatbot run build
make build                   # 前端产物嵌入后整包构建
```
