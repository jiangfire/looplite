# LoopLite platform

Preserve the platform architecture; keep deployment-specific adapters isolated. Detailed source synchronization records are maintained locally and are not required for community changes. The original local workflow runtime lives in `local/`; follow `local/AGENTS.md` there. Never copy private deployment files, credentials, staff data, or internal infrastructure into this repository.

LoopLite is a **派活方 / task dispatcher**. It keeps a requirement pool, a resource repository (CLI configurations, skills and MCP server definitions — stored, versioned and handed out, never installed or run), and a work-order state machine (claim / progress / write-back / manual gate). It does not run CLIs, drive agents, execute sandboxes or manage conversation workspaces. Two exits leave the platform: MCP and CLI. Both read one operation catalog and one OpenAPI contract.

The current tree is the skeleton after Task A0 (大删到骨架). The domain repos and handlers come back with the workflow, work-order and resource-hub rebuild; the plan is `tasks/plan.md`, the running checklist `tasks/todo.md`.

# AGENTS.md

本文件面向所有在仓库内工作的 AI agent 与人类贡献者，约定 repo 层与 handler 层的结构规则。
新增代码必须遵守；发现历史偏差时先归位再继续。

## repo 层（internal/repo）

每个领域一个 Repo，文件与方法一一归属。当前树里的领域 Repo：

| 领域 Repo | 拥有 |
|---|---|
| `UsersRepo` | users、platform admins（凭据密钥环挂在 `UsersRepo` 上） |
| `TokensRepo` | API tokens |
| `WorkOrdersRepo` | work orders 及其从属集合（验收条件、资源绑定、产出、人工关口结论、节点快照）与协同面（评论、事件、验收判定、关注者）；CAS 认领与状态机迁移 |
| `ScheduleRulesRepo` | 定时生成工单的规则（cron 表达式入库前解析校验） |
| `FlowTemplatesRepo` | flow template 版本（发布即新增版本、同一模板只有一条 current、旧版本保留可读）与 `workflow_template_proposals` 留痕（自优化建议：不可变记录、生效/裁决/回滚/观察期窗口） |
| `ResourcesRepo` | resource 版本（三类资源 opaque 存储，发布即新增版本、单一 current；MCP 探测结果随版本落库） |
| `PreviewsRepo` | work order previews、preview sessions、preview blobs |

域重建时新增的领域 Repo（catalog 资产、projects、issues、workflows、work orders、resources）按同一规则加入本表。

规则：

1. **禁止在 `Store` 上新增领域方法。** `Store`（repo.go）只做两件事：
   - 组合各领域 Repo（匿名嵌入）与连接生命周期（`Open`/`Close`）；
   - 必须跨领域合并的视图（合并视图一律降级进领域 Repo，如
     `CatalogRepo.Workflow`/`Workflows` 合并 generic_templates）。
   - 合并视图的行为契约：`CatalogRepo.Workflows` 先按 `UpdatedAt` 排序
     workflows 表行，generic 模板恒追加在尾部（不得混入排序）；
     `Workflow(id)` generic 模板优先于同 ID 物理行；写路径
     （`PutWorkflow`/`DeleteWorkflow`）经 `storedWorkflow` 只看物理表。
2. 新实体先找所属领域 Repo；确实没有就新建一个 `XxxRepo`，并在 `newStore`
   中装配。领域间协作用 `newStore` 里的显式指针注入（如 `RunsRepo` 持有
   `issues`/`catalog`），不允许循环依赖。
3. 领域 Repo 的共享依赖只有 gorm 句柄（`deps`），不要往 `deps` 加别的。
4. 写一个文件挂多个领域 receiver 是坏味道；同一领域的方法可分布在多个文件
   （如 `runs.go`/`run_evals.go` 都属 `RunsRepo`），但文件不得为其他领域定义方法。

## 迁移与 seed（migrations/）

1. **代码不做迁移、不做 seed。** `repo.Open()` 只负责连接和 gorm
   AutoMigrate 的增量 DDL（补缺失的表/列/索引）。基线 schema、数据迁移
   （改数据、删行、删列）和 seed 数据一律写成 `migrations/` 下的 SQL
   脚本，由运维手动执行（脚本约定见 `migrations/README.md`）。
2. 每个分支自带自己的迁移脚本，不做任何自动化生成（没有 seedgen 之类的
   工具）。脚本命名 `NNN_描述.sql`，按序号递增。
3. 禁止新增 `ensureXxx`/`migrateXxx`/`seedXxx` 之类的启动自愈逻辑写入
   生产路径。测试专用的默认数据只存在于 `internal/repo/opentest.go`
   （`OpenTest`，仅测试调用，生产代码不得引用）。

## handler 层（internal/httpapi）

1. 每个领域一个 handler struct（`authHandlers`、`usersHandlers`、
   `catalogHandlers`、`issuesHandlers`、`tasksHandlers`、`runsHandlers`、
   `previewsHandlers`、`streamHandlers`、`runnersHandlers`、
   `scheduleHandlers`、`tokenHandlers`、`syncHandlers`、
   `assistantHandlers`、`mcpHandlers`、
   `marketHandlers`、`evolutionHandlers`…），在 `server.go` 的 `Server` 中以指针装配。
2. **新领域必须新建自己的 handler struct**，不要把方法挂到现有领域 handler
   或 `Server` 上。
3. 同一领域的多个文件允许（`run_eval.go`/`run_workspace.go` 属
   `runsHandlers`），但一个文件不得为别的领域 handler 定义方法。
   纯共享的包级 helper（无 receiver）可以放独立 helper 文件。
4. `Server` 只保留服务级端点与入口装配（`health`、`capabilities`、
   `openAPI`、`bootstrap`、`observabilitySpec`、`otel` 等）。A0 末只有
   `health` 与 `openAPI` 两个服务级端点和 web 静态壳。
5. 跨领域协作走显式注入（如 `issuesHandlers` 持有 `tasks`/`stream`），
   与 repo 层同构。

## 前端设计参考（web/）

1. 前端改动先读根目录 `design.md`，沿用其中的布局、图标、动效与交付约定。
   `design.md` 记录的是 A0 之前那套工作台；A2 重做前端时按它重建。
2. 视觉结构与布局参考 Grasp（MIT），图标、动效与组件设计语言参考
   Harness UI（MIT）。A0 已把两者的随件素材与许可文件移出本树；重建
   前端时必须把引用的上游素材连同 MIT 许可与来源说明一并随件引入，
   许可文件位置按 `design.md`「设计参考」记录。
3. A0 末 `web/` 只留最小静态壳：登录页、空 index 与它们需要的脚本和图标。
   `web/embed.go` 的 embed 清单必须与树内文件一一对应。

## 历史整改记录

- 2026-09：`platform_admin.go` 全部并入 `UsersRepo`；`generic_store.go`
  模板 CRUD 并入 `CatalogRepo`；`run_preview.go` 拆出 `previewsHandlers`
  （runner 侧上传端点归还 `runners.go`）；`agent_tool_native.go` 的领域
  方法归还 `assistant.go`/`clarify_mcp.go`，只留包级 helper；
  `Workflow`/`Workflows` 合并视图降级进 `CatalogRepo`（写路径经
  `storedWorkflow` 只看物理表）；删除全部代码内 seed/数据迁移
  （`seed`/`ensureGenericDockerDefaults`/`ensurePlatformAdmins`/
  `migrateLegacyProjectTapd`），`Open` 只留连接 + gorm AutoMigrate，
  `migrations/` 清空为手动 SQL 脚本目录，测试默认数据移入
  `internal/repo/opentest.go`。
- 2026-12（A0 大删到骨架）：删除 runtime、engine、gitwork、managedcli、
  gatemcp、procwatch、schedule 与 chatbot；`internal/httpapi` 只留
  `server.go`；`internal/domain` 只留预览、用户、流程、验收、目录五个文件
  并新增 `workorder.go`；`internal/repo` 只留 users、tokens、previews、
  models、payload、pagination、automigrate、opentest、credentials；
  `internal/preview` 瘦身并从 run 改挂 work order；`internal/application`
  只留 `Operation` 契约与空清单；`cmd/agentflow` 改名为 `cmd/looplite`；
  厂商专件（平台共享 Key、厂商 hooks/otel 适配器）一并删除。
