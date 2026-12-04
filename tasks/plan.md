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
| **D25** | **流程指标底座改为工单事件与节点流转,不依赖 run 表** | A1 删 run 模型后,`WorkflowMetricsFor` 无从聚合。指标口径改为:节点耗时、关口退回次数、验收不通过率、工单周期,全部由 `work_order_events` + `work_order_acceptance_results` 派生 | **新增** |
| **D26** | **工单锁定 FlowTemplateVersion** | 模板会被自优化改动(A8),不锁版本则在途工单的验收基准漂移。与 D23 资源版本锁同理 | **新增** |
| **D27** | **流程模板库六条模板:三条交付模板 + 三条研发活动模板** | 用户要求「流程开发流程、测试流程、缺陷修改流程都得有」。上游三条按交付物形态划分,用户三类按研发活动类型划分,不是同一维度,并列保留 | **新增** |
| **D28** | **自优化风险判定用规则引擎(结构化 diff),不用模型自评** | 模型自判风险等于给模型绕过人工关口的钥匙。风险等级由模板 diff 比对计算,代码实现,与模型输出无关 | **新增** |
| **D29** | **低风险自动生效 + 高风险人工确认** | 用户裁决。配套四条硬约束(样本门槛/观察期回滚/频率上限/留痕)+ 劣化判定标准,缺一则自动生效不成立 | **新增** |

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
    // ParentIssueID 指回缺陷工单所修的缺陷来源工单(缺陷修改流程用)。
    ParentIssueID string `json:"parentIssueId,omitempty"`
    // SourceWorkOrderID 指回产出本工单输入的上游工单(测试失败判定 → 缺陷修改)。
    SourceWorkOrderID string `json:"sourceWorkOrderId,omitempty"`
    // RelatedWorkOrderIDs 是关联工单(被测对象等),便于跟踪链不断。
    RelatedWorkOrderIDs []string `json:"relatedWorkOrderIds,omitempty"`
    // FlowTemplateID/FlowNodeID 是流程模板实例与当前节点。
    FlowTemplateID string `json:"flowTemplateId,omitempty"`
    // FlowTemplateVersion 锁定模板版本。模板会被自优化改动(D24/A8),
    // 不锁版本则在途工单的验收基准会随模板漂移。
    FlowTemplateVersion int `json:"flowTemplateVersion,omitempty"`
    FlowNodeID         string `json:"flowNodeId,omitempty"`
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

// NodeSnapshot 是领单时当前节点的快照:agent 靠它知道「这一步要做什么、
// 做到什么算完」。模板被自优化改动后,在途工单仍按快照执行。
type NodeSnapshot struct {
    NodeID string `json:"nodeId"`
    Name   string `json:"name"`
    Type   string `json:"type"` // agent, approval
    // RolePrompt 是绑定角色的引导文本。
    RolePrompt string `json:"rolePrompt,omitempty"`
    // NodePrompt 是节点级附加引导;TaskPrompt 是关口要人确认什么。
    NodePrompt string `json:"nodePrompt,omitempty"`
    TaskPrompt string `json:"taskPrompt,omitempty"`
    // Acceptance 是该节点的验收条件(逐条可勾选),实例化进工单 Acceptance[]。
    Acceptance []AcceptanceItem `json:"acceptance,omitempty"`
    // RequiredResources 是该节点所需资源(与工单 Resources 求交集后返回)。
    RequiredResources []ResourceRef `json:"requiredResources,omitempty"`
    // RemainingGates 是后续待过的人工关口(节点名+要人确认什么)。
    RemainingGates []RemainingGate `json:"remainingGates,omitempty"`
}

type RemainingGate struct {
    NodeID     string `json:"nodeId"`
    Name       string `json:"name"`
    TaskPrompt string `json:"taskPrompt,omitempty"`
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
| `claim_work_order` | `id, expectedVersion` | `WorkOrder` + `nodeSnapshot`(`NodeSnapshot`:节点角色引导/节点级验收条件/所需资源/剩余关口)+ 资源内容清单 |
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
GET    /api/workflow-template-proposals            列模板变更建议(A8)
GET    /api/workflow-template-proposals/:id        读一条建议(含依据指标快照、判定规则命中项)
PUT    /api/workflow-template-proposals/:id        人工裁决:采纳|否决 + 裁决意见(A8,仅高风险建议需走)
```

**A8 生效路径**:高风险建议只能经 `PUT /api/workflow-template-proposals/:id` 人工裁决后生效;低风险建议由规则引擎(`ClassifyRisk`,纯函数)判定后**自动生效**并落「自动生效」状态,LLM 客户端本身不写任何模板版本。

---

## Task List

### Phase A: 定位反转的减法(当前)

- [ ] **Task A1: 删 internal/runtime 全部 + internal/engine 全部**
  连带删除依赖它们的 httpapi 文件(assistant_* 全部、run_*、runner_*、workspace_*、stream、space_lanes、catalog 的 executor 部分、executor_models、clarify_session、cli_models_probe 等);domain 中仅被它们使用的模型随之删除(runs/run/agent 的大部分字段、sandbox profile、artifact blob、observability 等);`tasks` 表与 `TasksRepo` 一并删除(D20)。
  **验收(可判)**:
  1. `go build ./... && go vet ./...` 绿。
  2. `grep -rn "looplite/internal/runtime\|looplite/internal/engine" --include="*.go" .` 输出为空;若非空,证据包须**逐条列出 `文件:行号` + 理由**,未列入清单的残留引用即为不通过。
     证据包一律以「文件:行号」逐条列,不以汇总计数作准(避免口径争议)。
  3. 规格一至五涉及的模型与接口名(`WorkOrder`,`WorkOrderComment`,`WorkOrderEvent`,`AcceptanceResult`,`WorkOrderWatcher`,`ResourceVersion`,`ResourceRef`,`AcceptanceItem`,`WorkOrderOutput`,`WorkOrderReview`,`WorkOrderResource`,`NodeSnapshot`)在 `internal/domain` 中全部存在且无 `run`/`sandbox` 字段依赖。
  4. **硬约束一**:`internal/runtime` 整包删除后,树内**不存在任何** provider / 协议层 / 沙箱 / agent 驱动残留(以 `grep -rniE "provider|protocol|sandbox|AgentCLI"` 抽查 `internal/` 与 `cmd/` 下的非测试文件,命中项须逐条列 `文件:行号` + 理由)。自优化所需的 LLM 通道是 A8 新建(`internal/llm`),与 runtime **无复用关系**。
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
  **增补验收(R2/A7 前置)**:workflow 域须能表达**节点级验收条件**(不只是节点定义)——即 `WorkflowNode` 上可挂逐条可勾选的验收条件,并可实例化为工单的 `AcceptanceItem[]`。否则 A7 的三类模板无处安放。
  **增补验收(D27/A8 前置)**:workflow 域须能表达**模板版本**,以便工单锁定 `FlowTemplateVersion`(D26)与 A8 的发布新版本/保留旧版本。
  规模:M

- [ ] **Task A4: 工单模型 + 状态机 + CAS 认领 + 协同面七件套**
  落地规格一、规格二:`WorkOrder` 模型 + `work_orders` 表 + `WorkOrderRepo`;状态机动作经 `internal/workflow.NextStatus` 判定;认领用 `UPDATE ... WHERE id=? AND status='open' AND version=?` 保证单领;讨论串/事件时间线/验收判定/产出/交接/阻塞/关注者七件套的 repo 与 httpapi 接口。
  **验收**:并发认领测试(双客户端同时领同一工单,只一个成功,另一个收到版本冲突);状态机非法迁移测试;评论与事件随状态变更自动落时间线。
  **「七件套」的落地载体(可判,勿写成「七张表」)**:5 张表(`work_order_comments` / `work_order_events` / `work_order_acceptance_results` / `work_order_outputs` / `work_order_watchers`)+ 1 个工单字段(`WorkOrder.Outputs` 为产出快照冗余)+ 1 个状态(`blocked` 表示阻塞,承载在 `WorkOrder.Status` 而非独立表)。交接与阻塞提问复用 `work_order_events` 的 `handoff` 事件类型与评论串,不另设表。
  规模:L

- [ ] **Task A5: 资源仓库三件套 + 版本锁定 + 接口按规格五落地**
  CLI 配置模板 / skills / MCP 服务定义 三类资源 + `resource_versions` 表;发布即新版本;工单领单时快照版本(D23);MCP 工具名与 CLI 命令按规格五实现。
  **验收**:agent 能通过 MCP 取到自己的 CLI 配置与 skills 列表;取指定历史版本可用;工单认领返回的 `Resources` 与仓库当前版本不一致时(期间发过新版),工单快照不随之改变。
  规模:M

- [ ] **Task A6: 定时生成工单(D19)+ cmd 改名 + 双出口**
  定时规则 CRUD + 到点生成工单;cmd/agentflow → cmd/looplite;cmd/agentflow-mcp → cmd/looplite-mcp;CLI 薄壳按规格五。
  **验收**:配置一条 cron,到点在池中出现一条 `open` 工单且资源版本已快照;CLI 能列出并领取工单。
  规模:M

- [ ] **Task A7: 流程模板库(六条模板:三条交付 + 三条研发活动)**
  **维度关系**:上游三条种子(generic-product-delivery / generic-frontend-delivery / generic-backend-delivery)按**交付物形态**划分;本卡三类按**研发活动类型**划分。两者不是同一维度,不互相替代,并列保留,共六条。
  1. 模型沿用 `domain.WorkflowDefinition`(节点/边/条件/关口/需求声明),种子落 `generic_templates`,与三条交付模板同表。
  2. 三类模板的节点序列与关口(角色 + 节点级验收条件 + 所需资源):
     - **开发流程**:需求澄清 → 方案设计 → 实现 → 自检与单测 → 人工关口(交付确认)→ 完成
     - **测试流程**:测试计划 → 用例与脚本 → 执行 → 结果判定 → 人工关口(测试报告)→ 完成
     - **缺陷修改流程**:缺陷复现 → 定位 → 修复 → 回归验证 → 人工关口(关闭)→ 完成
  3. 每条模板声明:各节点角色与引导文本(`NodePrompt`/`TaskPrompt`)、**节点级验收条件**(逐条可勾选)、所需资源(CLI 配置/skills/MCP 定义)、前置依赖(`domain.WorkflowRequirement`)。
  4. 节点级验收条件在工单实例化时进入 `WorkOrder.Acceptance[]`,供 agent 自评与人工逐条判定;agent 回写复用 D21 已有的 `AcceptanceResult` 载体。
  5. **缺陷修改流程的输入来源**:缺陷来自测试流程的失败判定,不是凭空需求。故工单模型补关系字段(`ParentIssueID` / `SourceWorkOrderID` / `RelatedWorkOrderIDs`,见规格一),使缺陷修改工单能指回它修的缺陷与被测对象,跟踪链不断。
  6. **验收(可判)**:三类模板各建一工单 → agent 领活拿到的工单含节点引导与节点级验收条件 → 回写逐条自评 → 人工关口逐条判定 → 完成,三类各走一遍。断言:`claim_work_order` 返回的 `nodeSnapshot.acceptance` 非空且与模板节点声明一致。
  规模:L

- [ ] **Task A8: 流程自优化闭环(接入大模型;低风险自动生效 + 高风险人工确认)**
  **边界(先定死,不重蹈 runtime 旧账)**:自优化属流程域的辅助决策,产出是「模板变更建议」,**不是**替 agent 干活、**不**代替工单执行。looplite 不因此获得任何执行能力。
  **生效闸门(按用户裁决,原「必须人工确认后才发布」作废)**:低风险改动**自动生效**,高风险改动**人工确认**后生效。

  **一、风险判定必须是规则引擎,不是模型自评**
  若由大模型自判「这个改动低风险」,模型会把高风险改动标成低风险来绕过人工关口,闸门形同虚设。因此风险等级**由模板 diff 的结构化比对计算**,代码实现,与模型输出无关。判定输入:模板旧版本与新版本的结构化 diff(节点集合、节点顺序、关口、验收条件条目、资源依赖、适用范围)。

  **低风险(可自动生效)——白名单,不在白名单的一律高风险**:
  1. 节点引导文本(`NodePrompt`/`TaskPrompt`)的措辞改写:不新增删除节点、不改验收条件、不动关口。
  2. 验收条件的表述细化:条目数量不变,且每条的判定依据(判定什么算通过)不变。
  3. 节点顺序调整:调整后任一验收条件的依赖关系与关口位置不变。
  4. 节点的描述、标签、备注等非判定性元数据。

  **高风险(必须人工确认)——命中任一条即为高风险**:
  1. 关口(`VerificationGate`)的数量、位置、判定条件变化。
  2. 验收条件条目增删,或任一条目的判定依据变化。
  3. 所需资源变化:新增或移除 CLI 配置、skills、MCP 服务定义。
  4. 状态机动作集或流转规则变化。
  5. 模板适用范围变化(SOPLane 绑定、适用场景描述)。

  **二、自动生效的配套约束(缺任一条则自动生效不成立)**:
  1. **样本门槛**:观察期指标样本不足的模板一律走人工确认。门槛 = 最近 **20 个**完成工单中至少 **15 个**有完整事件序列;不足 15 个则走人工确认。理由:小团队单模板一周也就跑几个单,样本过少时退回率类指标方差极大,自动判定的误判成本高于人工确认成本。
  2. **观察期与回滚**:自动生效后进入观察期 = **10 个完成工单或 14 天,取先到者**。期内指标劣化则**自动回滚**到上一版本,回滚动作自动执行并留痕。理由:节点耗时受单复杂度影响大,10 单可把噪声压到可辨;14 天兜底防止低频模板永远观察不完。
  3. **频率上限**:单模板**每 7 天最多 1 次**自动生效(滚动窗口)。理由:模型可能反复试错,把流程改坏;7 天间隔让每次改动都有完整的观察期。
  4. **留痕**:自动生效的变更同样落 `workflow_template_proposals`,状态区分「自动生效」与「人工确认」,记提出时间、依据指标快照、**判定规则命中项**、生效版本、回滚记录。人工随时可查、可回滚。
  5. **劣化判定标准**:命中任一条即判劣化并触发回滚 —— ①节点耗时中位数上升 **≥ 30%**(且该期样本 ≥ 8);②关口退回率上升 **≥ 10 个百分点**;③验收不通过率上升 **≥ 10 个百分点**。

  **三、落地内容**:
  1. 新建 `internal/llm`:最小 LLM 客户端(HTTP 调用 + 超时 + 失败降级 + 凭据走 credcrypt,配置项 provider/baseURL/model)。仅两个用途:生成模板变更建议、生成评估说明。**禁止**从 `internal/runtime` 复活 provider/协议层/沙箱相关代码作为「以后可能用」——那属越界。A1 照原样开,不因本卡回退。
  2. 建议记录实体 `workflow_template_proposals`:模板 id、建议 diff、依据指标快照、提出时间、状态(待审/**自动生效**/已采纳/已否决)、**判定规则命中项**、裁决人、裁决意见、生效版本、回滚记录。**不可变留痕**。
  3. **风险规则引擎**:纯函数 `ClassifyRisk(old, new domain.WorkflowDefinition) RiskVerdict`,输入结构化 diff,输出 `{Level: low|high, HitRules: []string}`。与模型输出严格分离,放在 `internal/workflow`(流程域),不 import llm。
  4. 指标底座:以工单事件与节点流转为准(节点耗时、关口退回次数、验收不通过率、工单周期),**不依赖**将删除的 run 表(D25)。
  5. **评估闸门**:建议先做**离线评估**——以历史同类工单为样本,对比改动前后的预期关口数、周期、退回率并给出结论;评估通过后方可进入生效判定(低风险自动生效 / 高风险待人工确认)。
  6. **模板版本**:发布生成新的模板版本,旧版本保留可回滚;在途工单锁 `FlowTemplateVersion`(D26),不随新版本漂移。
  7. 规格五补出口:web 侧列建议与裁决建议的端点(`GET/PUT` 建议状态)。**高风险**建议只能经人工裁决生效;**低风险**建议由规则引擎判定后自动生效并落「自动生效」状态。

  **四、验收(可判,至少四条)**:
  1. 构造一条低风险改动(改节点引导措辞)→ 生成建议 → 规则判定为低风险 → 自动生效 → 生成新版本 → 新工单领到新版本。
  2. 构造一条高风险改动(改验收条件判定依据)→ 规则判定为高风险 → 进入人工确认 → **未确认时不得生效**;人工确认后才生效。
  3. 构造一次自动生效后的劣化场景 → 触发自动回滚到上一版本 → 回滚记录可查。
  4. **规则引擎与模型输出分离的证据**:`ClassifyRisk` 是纯函数,单测覆盖上述 **5 类高风险判定**与 **4 类低风险判定**(共 9 条规则),单测不依赖 llm 包。
  规模:L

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
| 自优化把流程改坏(模型建议降级把关) | 高 | 风险判定用规则引擎非模型自评(D28);白名单外的改动一律高风险;配套样本门槛/观察期回滚/频率上限/留痕四条硬约束 + 劣化判定标准(D29) |
| 规则引擎判错风险等级(漏判高风险) | 高 | 判定输入是结构化 diff 而非自由文本;五类高风险逐条列明并各有单测;不确定时一律归高风险 |
| A8 的 LLM 通道被当成执行能力复活 | 中 | `internal/llm` 仅两个用途(生成建议/生成评估说明);禁止复用 runtime 的 provider/协议层/沙箱;A1 验收第 4 条专门抽查残留 |

## Open Questions

1. 工单产出是否要支持「上传文件到 looplite」而非仅链接?(当前按仅链接 + preview 预览设计)
2. 人工关口的逐条判定,是否允许 agent 侧只读回看人的驳回意见?(当前:可读,经评论串)
3. 定时规则是否需要限制同一模板的生成速率(防刷工单)?(当前:不限)
4. A8 的 LLM 走哪个 provider 与端点?(当前:`internal/llm` 抽象 provider/baseURL/model,凭据走 credcrypt,具体 provider 待定)

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
npm --prefix chatbot test && npm --prefix chatbot run build
```
