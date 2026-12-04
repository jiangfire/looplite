# Implementation Plan: looplite —— 派活方(任务台 + 资源供给中心)

## Overview

looplite 是小团队的**派活方**:外部 code agent(claude code / codex / opencode / DSH / pi 等)主动来领活。looplite 提供需求池、资源仓库(CLI 配置 / skills / MCP 服务定义,纯存放)、工单与状态机(领取/进度/回写/人工关口),并通过 MCP + CLI 双通道对外。不调用 CLI、不驱动 agent、不装 CLI、不做沙箱执行、不做会话工作区、不做浏览器。

本文件于 2026-12-04 按用户定位裁决整体重写(原 fork-and-prune 计划的 Phase 1-3 作废);
2026-12-04 二次修订:补入工单模型规格、协同回写规格、资源版本锁定、定时生成工单、A5 接口规格。

## 架构决策

| # | 决策 | 理由 | 状态 |
|---|---|---|---|
| D1 | fork-and-prune 起步,定位反转后继续裁剪 | 已导入 3318 文件,重写不划算 | 沿用 |
| D2 | module `looplite`,env `LOOPLITE_`,cmd `looplite` / `looplite-mcp` | 对外一致 | 执行中 |
| D3 | SQLite 为主存储(glebarez),启动靠 automigrate | 单机部署;sqlite 通路上游已验证 | 待做 |
| D4 | **沙箱概念整体删除** | 沙箱是「自己执行」的概念,新定位无执行者 | 改写 |
| D5 | **交付通道全删**(MR/PR 适配器、DeliveryRepo) | 用户已定:交付靠 agent 自带工具 | 改写 |
| D6 | **managedcli 立即删除** | 用户裁决:纯存放 CLI 配置,不安装不升级 | 改写 |
| D7 | **schedule 部分保留**(见 D19) | 定时「生成工单」是派活方行为;定时「派给执行器」才是残留 | 改写 |
| D8 | 前端保留工单/需求/资源三视图,chatbot 聊天主体删除 | 会话域与新定位冲突;preview 归跟踪域保留 | 改写 |
| D9 | preview(产出预览)保留 | 用户拍板,归跟踪域 | 沿用 |
| D10 | **删除 internal/runtime 全部** | 不调用 CLI,无执行者 | 新增 |
| D11 | **删除 internal/engine 全部** | 流程只剩「模板定义 + 状态机」,迁到 `internal/workflow` | 新增 |
| D12 | **删除 internal/managedcli / internal/gatemcp / internal/gitwork / internal/procwatch** | 分别是:托管安装、门禁执行器、平台自跑 git、回收平台子进程——全属「自己干活」 | 新增 |
| D13 | **删除 internal/schedule 中与执行器耦合的部分**(见 D19) | Dispatcher/RunDispatcher/BaselineGuard/AssistantPrep 全绑 LOOP 执行 | 改写 |
| D14 | 保留 internal/mcpclient | 资源仓库要校验 MCP 服务定义可用,需以客户端身份探测 | 新增 |
| D15 | 状态机独立成 `internal/workflow` | 流程域的最小内核,不依赖执行器 | 新增 |
| D16 | 资源仓库存三类:CLI 配置模板 / skills / MCP 服务定义 | 用户明确「提供 cli、skills 和 mcp 服务」 | 新增 |
| D17 | CodeBuddy 降为普通 CLI 配置项 | 无执行者,不需要专属 auth/共享 Key | 新增 |
| D18 | 工单认领用 CAS(状态+版本号)防双领 | 派活方唯一的并发正确性要求 | 新增 |
| **D19** | **定时能力保留:到点「生成工单」,不派活** | 用户原话「也可以设置定时任务啥的」。定时产出需求/工单是派活方本分;定时唤起执行器是干活方。拆:`internal/cronexpr` + 定时规则 CRUD 保留,`Dispatcher`/`RunDispatcher`/`BaselineGuard`/`AssistantPrep` 与 httpapi 派发端点删除,`httpapi/assistant_cron.go`(Studio 定时 prompt)随会话域删除 | **新增** |
| **D20** | **工单 = 新实体 `WorkOrder`,不复用 Issue** | Issue 现有 30+ 字段多数绑干活方(交付/MR/仓库分支/LOOP 派发态);工单需要的验收条件/流程节点/资源版本快照/CAS 版本号/产出与 Issue 几乎不重叠;定时规则要能凭空生成完整工单,Issue 做不到。Issue 瘦身为「需求来源」,工单 `issue_id` 可空关联。`tasks` 表(LOOP 派发预留)删除 | **新增** |
| **D21** | **回写按协同需要设计:协同面七件套** | 用户裁决「你得考虑协同需要什么东西」。回写不是贴链接,而是多方围绕同一工单的信息同步。七件套:讨论串(含 @提及)、事件时间线、逐条验收判定、多产出、交接、阻塞提问、关注者 | **新增** |
| **D22** | **人工关口单路径:agent 提交 → 人审** | 用户裁决「agent 提交 + 人在 web 审」。不设两条路径,`submit_work_order` 置 `in_review`,web 审 | **新增** |
| **D23** | **资源仓库三类资源统一版本化,工单领单时快照版本** | 用户裁决「需要版本锁定」。锁定版本号不够,必须锁住「工单 ↔ 资源版本」的绑定,否则工单期间仓库升级会让验收不可复现 | **新增** |
| **D24** | **通知用拉取式,不做 IM 推送** | IM 推送需外部 provider(钉钉/飞书),属越界。v1 用 `list_work_orders` 返回「提及我的/指派我的」,agent 轮询 | **新增** |

## 四域归属(监督核验口径)

| 域 | 内容 |
|---|---|
| **任务域** | repo(工单/需求/仓储)、domain(模型)、httpapi(接口)、cmd/looplite-mcp + mcpserver/application(出口)、config、authsession(账号+PAT)、credcrypt(凭据)、fslock(锁)、**定时规则(cron 生成工单)** |
| **流程域** | internal/workflow(LOOP 模板定义、节点类型、关口、状态流转纯判定) |
| **跟踪域** | preview(产出预览)、工单事件时间线、验收判定、产出物、关注者 |
| **基础设施** | mcpclient(MCP 服务定义探测)、apperr、cronexpr(定时表达式解析) |
| **越界待删** | runtime、engine、managedcli、gatemcp、gitwork、procwatch、schedule 的执行器耦合部分、cmd/looplite-gate-mcp、chatbot 聊天主体 |

## 新架构

```
                    ┌──────────── MCP + CLI 双出口 ────────────┐
                    │  list_work_orders / claim / update /      │
                    │  submit / comment / list_resources / ... │
                    ▼
┌─────────────────────────────────────────────────────────┐
│ 工单域:WorkOrder + 认领 CAS + 协同面七件套                │
│ 需求域:Issue(需求来源,工单可关联)                        │
│ 流程域:internal/workflow —— LOOP 模板 + 节点 + 关口       │
│ 资源仓库存三类 + 版本号,工单领单时快照                   │
└─────────────────────────────────────────────────────────┘
                    ▲
        外部 code agent 主动领活(Claude Code / Codex / OpenCode / DSH / pi)
```

agent 侧工作流:列工单 → 领取(拿需求 + 验收条件 + 流程模板 + 锁版本的 CLI 配置/skills/MCP 定义)→ 在自己仓库干活 → 回写(进度/产出/评论/验收自评)→ 提交人工审 → 人过或打回 → 完成。

---

# 规格一:工单模型(D20)

新表 `work_orders`,新建 `internal/repo/work_orders.go` 的 `WorkOrderRepo`(遵循 repo 层规则:新实体新建领域 Repo,在 `newStore` 装配)。

```go
// internal/domain/workorder.go
type WorkOrder struct {
    ID        string `json:"id"`
    ProjectID string `json:"projectId"`
    Number    int    `json:"number"`
    Title     string `json:"title"`
    // Requirement 是需求描述(markdown)。agent 读这段干活。
    Requirement string `json:"requirement"`
    // IssueID 关联来源需求,可空(定时生成的工单无需求来源)。
    IssueID string `json:"issueId,omitempty"`
    // FlowTemplateID/FlowNodeID 是流程模板实例与当前节点。
    FlowTemplateID string `json:"flowTemplateId,omitempty"`
    FlowNodeID     string `json:"flowNodeId,omitempty"`
    // Resources 是领单时刻的资源版本快照(版本锁定,D23)。
    Resources  []WorkOrderResource `json:"resources,omitempty"`
    // Acceptance 是结构化验收条件,逐条可判定。
    Acceptance []AcceptanceItem `json:"acceptance,omitempty"`
    // Status: open, claimed, in_progress, blocked, in_review, done, cancelled
    Status string `json:"status"`
    // Version 是 CAS 版本号,认领与回写都靠它判并发。
    Version   int64     `json:"version"`
    ClaimedBy string    `json:"claimedBy,omitempty"`
    ClaimedAt time.Time `json:"claimedAt,omitempty"`
    // Outputs 是产出(可多条多类)。
    Outputs []WorkOrderOutput `json:"outputs,omitempty"`
    // Review 是人工关口结论。
    Review   *WorkOrderReview `json:"review,omitempty"`
    CreatedAt time.Time `json:"createdAt"`
    UpdatedAt time.Time `json:"updatedAt"`
}

type AcceptanceItem struct {
    ID       string `json:"id"`
    Title    string `json:"title"`
    Detail   string `json:"detail,omitempty"`
    Required bool   `json:"required"` // 是否必过
}

type WorkOrderResource struct {
    Type    string `json:"type"`    // cli_config | skill | mcp_server
    ID      string `json:"id"`
    Version int    `json:"version"` // 领单时锁定的版本
}

type WorkOrderOutput struct {
    Kind  string `json:"kind"`  // pr | commit | doc | log | file
    Title string `json:"title"`
    URL   string `json:"url"`
}

type WorkOrderReview struct {
    Decision   string    `json:"decision"` // approved | rejected
    Reviewer   string    `json:"reviewer"`
    Note       string    `json:"note,omitempty"`
    ReviewedAt time.Time `json:"reviewedAt"`
}
```

**Issue 与工单的关系(写死)**:Issue = 需求池条目(可由 TAPD 同步或人工创建),瘦身后只保留 id/project/number/title/description/status/assignee/comments;工单可由 Issue 派生(带 `issue_id`),也可独立生成(定时规则)。工单是 agent 领取的唯一对象。`tasks` 表随 A1 删除。

**状态机(流程域,纯函数)**:

```
open --claim--> claimed --start--> in_progress --submit--> in_review --approve--> done
                    |                   |  ^                    |
                    |                   v  |                    +--reject--> in_progress
                    |                 blocked                   (带 review.note)
                    +--release--> open    +--unblock--> in_progress
任意非终态 --cancel--> cancelled
```

`internal/workflow` 导出 `NextStatus(from, action) (string, error)`,非法迁移返回错误。动作集:`claim, start, progress, block, unblock, submit, approve, reject, release, cancel`。

---

# 规格二:协同回写七件套(D21)

用户裁决「回写要按协同需要设计」。小团队里 agent 干活时,人和 agent 之间的信息同步需求是:

| # | 协同需求 | 载体 | 表/模型 | 谁能写 |
|---|---|---|---|---|
| 1 | **讨论**:agent 提问、人回答;不是只贴链接 | 讨论串 + @提及 | `work_order_comments` | agent + 人 |
| 2 | **留痕**:谁在何时把工单推到了哪一步 | 事件时间线 | `work_order_events` | 系统(自动) |
| 3 | **可判定**:验收条件逐条给结论与证据 | 验收判定 | `work_order_acceptance_results` | agent 自评 + 人复核 |
| 4 | **多产出**:一次交付可能含 PR + 文档 + 日志 | 产出列表 | `work_order_outputs` | agent |
| 5 | **交接**:agent A 干一半交给 B 或交回人池 | 认领变更 + 交接事件 | `work_order_events` | agent + 人 |
| 6 | **阻塞**:agent 卡住需人介入,答复后恢复 | `blocked` 状态 + 评论 | `work_order_comments` | agent |
| 7 | **关注**:谁关心这张工单,变更要能看到 | 关注者 | `work_order_watchers` | agent + 人 |

```go
// internal/domain/workorder_collaboration.go
type WorkOrderComment struct {
    ID         string    `json:"id"`
    WorkOrderID string   `json:"workOrderId"`
    AuthorType string    `json:"authorType"` // user | agent
    AuthorID   string    `json:"authorId"`
    Body       string    `json:"body"`
    Mentions   []string  `json:"mentions,omitempty"` // 复用 repo/payload_mentions.go
    CreatedAt  time.Time `json:"createdAt"`
}

type WorkOrderEvent struct {
    ID          string         `json:"id"`
    WorkOrderID string         `json:"workOrderId"`
    Type        string         `json:"type"` // claimed|status_changed|progress|output_added|comment|review|handoff|acceptance_updated
    ActorType   string         `json:"actorType"`
    ActorID     string         `json:"actorId"`
    Body        string         `json:"body,omitempty"`
    Data        map[string]any `json:"data,omitempty"`
    CreatedAt   time.Time      `json:"createdAt"`
}

type AcceptanceResult struct {
    WorkOrderID string    `json:"workOrderId"`
    ItemID      string    `json:"itemId"`
    State       string    `json:"state"` // pass | fail | partial
    Evidence    string    `json:"evidence,omitempty"` // 证据链接或说明
    By          string    `json:"by"`     // 谁给的结论
    CreatedAt   time.Time `json:"createdAt"`
}

type WorkOrderWatcher struct {
    WorkOrderID string `json:"workOrderId"`
    WatcherType string `json:"watcherType"` // user | agent
    WatcherID   string `json:"watcherId"`
}
```

**人工关口(D22)**:单路径。agent 调 `submit_work_order` → 状态 `in_review`,同时提交逐条验收自评;人在 web 逐条勾选通过/驳回 + 写结论 → `approve` 置 `done`,`reject` 退回 `in_progress` 并把意见写进评论串(agent 下次拉取即可看到)。不设「人在 web 直接改状态」的旁路。

**通知(D24)**:v1 拉取式。`list_work_orders` 返回中带 `mentionsMe` / `assignedToMe` 标记;不做 IM 推送(IM 需外部 provider,越界)。

---

# 规格三:资源仓库与版本锁定(D23)

三类资源统一版本化模型,存 `resource_versions` 表:

```go
// internal/domain/resource.go
type ResourceRef struct {
    Type    string `json:"type"`    // cli_config | skill | mcp_server
    ID      string `json:"id"`
    Version int    `json:"version"`
}

type ResourceVersion struct {
    Type        string    `json:"type"`
    ID          string    `json:"id"`
    Version     int       `json:"version"`
    Current     bool      `json:"current"` // 是否当前版本
    PublishedAt time.Time `json:"publishedAt"`
    // Content: cli_config = 配置片段(map); skill = 文件树; mcp_server = 服务定义
    Content any `json:"content,omitempty"`
    // ProbeResult 仅 mcp_server 有:用 mcpclient 探测的可用性结论
    ProbeResult *MCPProbeResult `json:"probeResult,omitempty"`
}
```

- **发布 = 新增版本**(`version+1`),旧版本保留可取;当前版本指针用 `Current` 标记,同一 `(type,id)` 只有一条 `Current=true`。
- **工单领单时快照**:领取时把流程模板所需的资源当前版本写入 `WorkOrder.Resources`。工单存续期间仓库再发布新版本,不影响该工单 —— 这才是版本锁定的用途(验收可复现)。
- **取资源可指定版本**:`get_resource(type, id, version)`;`version` 省略则取当前版本。

---

# 规格四:定时生成工单(D19)

保留:定时规则 CRUD + cron 表达式解析(`internal/cronexpr`)+ 到点触发 → **在需求池生成一条工单**(状态 `open`,进池等领)。
删除:`schedule.Service` 的 `Dispatcher`/`RunDispatcher`/`BaselineGuard`/`AssistantPrep` 与 `httpapi/schedule.go` 中触发 LOOP 派发的端点;`httpapi/assistant_cron.go`(Studio 定时 prompt)随会话域删除。

新语义:定时规则 = 「到点从模板/需求生成工单」。规则字段:`cron` + `title/requirement/acceptance` 模板 + `flowTemplateId` + `projectId` + `enabled`。到点生成工单时同样快照资源版本(D23)。

---

# 规格五:A5 接口规格(删除前定稿)

监督要求:先定接口再删。下列签名是 A5 的实现契约,A1 删除不得破坏它们。

## MCP 工具名(agent 侧,`internal/mcpserver`)

| 工具 | 入参 | 返回 |
|---|---|---|
| `list_work_orders` | `status?, projectId?, flowTemplateId?, assignedToMe?, mentionsMe?, limit?` | `[]WorkOrder` + 计数 |
| `get_work_order` | `id` | `WorkOrder` + `comments` + `events` + `acceptanceResults` + `resources` |
| `claim_work_order` | `id, expectedVersion` | `WorkOrder`(含 `Resources` 版本快照)+ 资源内容清单 |
| `update_work_order` | `id, expectedVersion, action, body?, outputs?, acceptanceResults?, comment?, mentions?` | `WorkOrder` + 新 `version` |
| `submit_work_order` | `id, expectedVersion, acceptanceResults[]` | `WorkOrder` |
| `list_resources` | `type?, id?, version?` | `[]ResourceVersion` |
| `get_resource` | `type, id, version?` | `ResourceVersion` |

`update_work_order` 的 `action` 取值对应状态机动作:`start, progress, block, unblock, release, comment, output, acceptance`。
**并发约定**:所有写操作带 `expectedVersion`;版本不匹配返回错误 + 当前工单快照,agent 重读后重试。

## CLI(`cmd/looplite`)

```
looplite login
looplite tasks list [--status open] [--mine] [--mentions]
looplite tasks show <id>
looplite tasks claim <id> --expect-version N
looplite tasks update <id> --action progress --body "..." [--expect-version N]
looplite tasks submit <id> --expect-version N
looplite tasks comment <id> --body "..." --mention user:alice
looplite resources list [--type skill|cli_config|mcp_server]
looplite resources get <type> <id> [--version N]
```

## HTTP(web/人侧,`internal/httpapi`)

```
GET    /api/work-orders                 列表(按状态/项目/指派过滤)
POST   /api/work-orders                 建单
GET    /api/work-orders/:id             详情(含评论/事件/验收/产出)
PATCH  /api/work-orders/:id             改需求/验收条件/状态
POST   /api/work-orders/:id/claim       人代领或改派
POST   /api/work-orders/:id/comments    人在 web 评论/提问
POST   /api/work-orders/:id/outputs     追加产出
POST   /api/work-orders/:id/submit      置 in_review
POST   /api/work-orders/:id/review      人工关口:approve|reject + 逐条判定
POST   /api/work-orders/:id/watchers    关注/取关
GET    /api/resources                   资源仓库目录
POST   /api/resources                   发布新版本
```

---

## Task List

### Phase A: 定位反转的减法(当前)

- [ ] **Task A1: 删 internal/runtime 全部 + internal/engine 全部**
  连带删除依赖它们的 httpapi 文件(assistant_* 全部、run_*、runner_*、workspace_*、stream、space_lanes、catalog 的 executor 部分、executor_models、clarify_session、cli_models_probe 等);domain 中仅被它们使用的模型随之删除(runs/run/agent 的大部分字段、sandbox profile、artifact blob、observability 等);`tasks` 表与 `TasksRepo` 一并删除(D20)。
  **验收(可判)**:
  1. `go build ./... && go vet ./...` 绿。
  2. `grep -rn "looplite/internal/runtime\|looplite/internal/engine" --include="*.go" .` 输出为空;若非空,证据包须逐条列出 `文件:行号 + 理由`,未列入清单的残留引用即为不通过。
  3. 规格一至五涉及的模型与接口名(`WorkOrder`,`WorkOrderComment`,`WorkOrderEvent`,`AcceptanceResult`,`WorkOrderWatcher`,`ResourceVersion`,`ResourceRef`,`AcceptanceItem`,`WorkOrderOutput`,`WorkOrderReview`,`WorkOrderResource`)在 `internal/domain` 中全部存在且无 `run`/`sandbox` 字段依赖。
  规模:XL(文件数 >200)

- [ ] **Task A2: 删 managedcli / gatemcp / gitwork / procwatch + schedule 的执行器耦合部分 + cmd/looplite-gate-mcp**
  cmd/agentflow 的 cli 子命令(托管 CLI 升级)删除;httpapi 的 cli-install 端点、stream.go 的 managedcli 段删除;repo 的 git_http_hosts/git_ssh_credentials/ssh_host_trust 等删除。**保留**(D19):`internal/cronexpr`、定时规则 CRUD、到点生成工单的触发器;**删除**:`schedule.Service` 的 Dispatcher/RunDispatcher/BaselineGuard/AssistantPrep 与 `httpapi/schedule.go` 的派发端点、`httpapi/assistant_cron.go`。
  **验收(可判)**:
  1. 无残留 import:`grep -rn "internal/managedcli\|internal/gatemcp\|internal/gitwork\|internal/procwatch" --include="*.go" .` 为空。
  2. `go mod tidy` 执行两次,第二次 `git diff --exit-code go.mod go.sum` 为空。
  3. 证据包列出 go.mod `require` 块删除项清单(逐行)。
  4. `internal/cronexpr` 仍在树内且 `go test ./internal/cronexpr/...` 绿;`internal/schedule` 中 `Dispatcher`/`RunDispatcher` 标识符已不存在。
  规模:L

- [ ] **Task A3: 抽 internal/workflow(流程域最小内核)**
  从 domain/workflow.go + domain/verification.go 抽出:WorkflowDefinition/Node/Edge/VerificationGate、模板 CRUD、条件路由的**纯判定**函数(无执行)、关口状态。加入 `NextStatus(from, action)` 状态机纯函数。
  **验收**:workflow 包不 import runtime/engine/repo;`NextStatus` 与路由纯函数有单测,覆盖全部合法迁移与至少 3 条非法迁移。
  规模:M

- [ ] **Task A4: 工单模型 + 状态机 + CAS 认领 + 协同面七件套**
  落地规格一、规格二:`WorkOrder` 模型 + `work_orders` 表 + `WorkOrderRepo`;状态机动作经 `internal/workflow.NextStatus` 判定;认领用 `UPDATE ... WHERE id=? AND status='open' AND version=?` 保证单领;讨论串/事件时间线/验收判定/产出/交接/阻塞/关注者七张表的 repo 与 httpapi 接口。
  **验收**:并发认领测试(双客户端同时领同一工单,只一个成功,另一个收到版本冲突);状态机非法迁移测试;评论与事件随状态变更自动落时间线。
  规模:L

- [ ] **Task A5: 资源仓库三件套 + 版本锁定 + 接口按规格五落地**
  CLI 配置模板 / skills / MCP 服务定义 三类资源 + `resource_versions` 表;发布即新版本;工单领单时快照版本(D23);MCP 工具名与 CLI 命令按规格五实现。
  **验收**:agent 能通过 MCP 取到自己的 CLI 配置与 skills 列表;取指定历史版本可用;工单认领返回的 `Resources` 与仓库当前版本不一致时(期间发过新版),工单快照不随之改变。
  规模:M

- [ ] **Task A6: 定时生成工单(D19)+ cmd 改名 + 双出口**
  定时规则 CRUD + 到点生成工单;cmd/agentflow → cmd/looplite;cmd/agentflow-mcp → cmd/looplite-mcp;CLI 薄壳按规格五。
  **验收**:配置一条 cron,到点在池中出现一条 `open` 工单且资源版本已快照;CLI 能列出并领取工单。
  规模:M

- [ ] **Checkpoint A(新定位里程碑)** —— 出口标准:
  1. 外部 agent 经 MCP/CLI 领活 → 回写进度 → 提交 → 人工关口 → 完成,链路闭环(至少一种真实 agent 验证)。
  2. **工单字段完整性**:agent 领到的工单含需求描述、逐条验收条件、流程模板、所需资源(CLI 配置/skills/MCP 定义,带锁定版本号),且 agent 能回写逐条验收条件的自评结果。
  3. **多流程**:至少两个不同流程模板的工单各走一遍 领活→关口→完成。
  4. **定时**:至少一条工单由定时机制产生(非人工创建),并被 agent 领走完成。

### Phase B: 精简面

- [ ] **Task B1: SQLite 主通路 + 种子**(工单/需求/资源种子,资源种子带版本)
- [ ] **Task B2: 前端裁剪**:web 保留 工单板(看板视图)/需求池/资源仓库(含版本历史)/人工关口面板;chatbot 聊天主体删除,只留资源浏览
- [ ] **Task B3: 认证简化**:密码 + PAT
- [ ] **Task B4: httpapi 路由收尾 + 测试套件重写**

### Phase C: 打磨

- [ ] README 重写(looplite 原生文档,不得照抄上游)
- [ ] 端到端演示脚本 + 文档

## Risks and Mitigations

| 风险 | 影响 | 缓解 |
|---|---|---|
| 删 runtime/engine 触及 httpapi 60+ 文件,断链面巨大 | 高 | 按 A1→A6 顺序,每步以 build 绿为界;先删后接线,不追求一次到位 |
| 删过头:agent 侧需要的「配置/技能/MCP 定义」也被删 | 高 | 规格五接口契约已先落盘;A1/A2 不得破坏规格一至五的任何名字 |
| 状态机与上游 run 模型命名冲突 | 中 | 工单域用独立模型(WorkOrder),不沿用 run/issue 混合 |
| 原 LoopForge 的 LOOP 语义丢失过多 | 中 | A3 保留模板/节点/关口/路由纯判定,够 agent 自行执行 |
| 工单与 Issue 双池造成前端/种子两套对象 | 中 | Issue 瘦身为需求来源;工单板只显示工单,需求池只显示 Issue;D20 写死关系 |
| 定时机制被误当残留删掉 | 中 | D19 已把「生成工单」与「派给执行器」拆开;A2 验收第 4 条专门查 `internal/cronexpr` 与 `Dispatcher` 标识符 |
| 现有 186 个测试失败混淆新删除的回归 | 中 | 删除后重写受影响测试;以「能编译 + 关键路径有测试」为基线 |

## Open Questions

1. 工单产出是否要支持「上传文件到 looplite」而非仅链接?(当前按仅链接 + preview 预览设计)
2. 人工关口的逐条判定,是否允许 agent 侧只读回看人的驳回意见?(当前:可读,经评论串)
3. 定时规则是否需要限制同一模板的生成速率(防刷工单)?(当前不限)

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
npm --prefix chatbot test && npm --prefix chatbot run build
```
