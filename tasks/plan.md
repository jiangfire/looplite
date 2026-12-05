# Implementation Plan: looplite —— 派活方(任务台 + 资源供给中心)

## Overview

looplite 是小团队的**派活方**:外部 code agent(claude code / codex / opencode / DSH / pi 等)主动来领活。looplite 提供需求池、资源仓库(CLI 配置 / skills / MCP 服务定义,纯存放)、工单与状态机(领取/进度/回写/人工关口),并通过 MCP + CLI 双通道对外。不调用 CLI、不驱动 agent、不装 CLI、不做沙箱执行、不做会话工作区、不做浏览器。

**2026-12-04 策略反转(用户裁决,优先级高于此前全部计划件口径)**:先大刀阔斧删除到骨架,再在骨架上取其精华重建。不再逐包裁剪、边删边修。
- 用户原话①「你要先大刀阔斧的删除这些代码,然后取其精华去其糟粕,而不是复制过来这么搞,一堆代码你根本处理不了」
- 用户原话②「你想沙盒、codebuddy、claude这些完全没必要」

本文件据此重写任务序列。规格一~五(工单模型/协同七件套/资源版本化/定时生成工单/接口契约)与 A7/A8 全文继续有效,已并入新的 A2/A3。

## 现状实测(2026-12-04)

| 层 | 文件数 | 行数 |
|---|---|---|
| go 全部 | 1472 | 320690 |
| internal/httpapi | 492 | — |
| internal/repo | 269 | 54268 |
| internal/runtime | 258 | 53973 |
| internal/engine | 162 | 44202 |
| internal/gitwork | 47 | — |
| internal/managedcli | 31 | — |
| internal/preview | 29 | 5491 |
| internal/domain | 128 | 17647 |
| 前端(web+chatbot) | 639 | — |

逐包删、边删边修正是「一堆代码处理不了」的成因:即便删掉 runtime/engine/managedcli/gatemcp/gitwork/procwatch,仍剩约 110 万行,其中 httpapi 与 repo 里嵌着大量上游专属语义(assistant 43 文件、bot 18、analytics 34、knowledge 6、workspace 11、runner 8、schedule 8、delivery 6、mr 6、notification 7、sop/evolution 等)。

## 架构决策

### 已作废的决策(勿再按旧号执行)

| # | 作废内容 | 为什么作废 | 被什么替代 |
|---|---|---|---|
| ~~D1~~ | fork-and-prune 起步,定位反转后继续裁剪 | 逐包裁剪在 32 万行 go + 34 万行前端规模下不可行 | **D30** 整体推倒重建 |
| ~~D4~~ | 沙箱概念整体删除(原表述) | 表述过窄,只说「删概念」没说「删全体系」 | **D31** 沙箱与厂商件一并清除 |
| ~~D10~~ | 删除 internal/runtime 全部 | 作为「逐包删」序列的一环,序列本身作废 | **D30/D31** 随骨架重建整体废弃,按规格重写 |
| ~~D11~~ | 删除 internal/engine 全部 | 同上 | **D30/D31** 同上 |
| ~~增量序列~~ | 「先删后接线、每步 build 绿」的逐包删减序列 | 逐包删的过程本身要同时维护 1500 文件的编译连通,边删边补是最慢路径 | **D30** 先一次删到位,A0 期间允许 build 红,A0 结束必须 build/vet 绿 |

D2/D3/D5/D6/D7/D8/D9/D12/D13/D14/D15/D16/D17/D18/D19-D29 的**内容**继续有效,但凡指向「在原树上裁剪」的表述,一律以 D30-D33 与新任务序列为准。

### 现行决策

| # | 决策 | 理由 | 状态 |
|---|---|---|---|
| D2 | module `looplite`,env `LOOPLITE_`,cmd `looplite` / `looplite-mcp` | 对外一致 | 执行中 |
| D3 | SQLite 为主存储(glebarez),代码只做连接 + gorm AutoMigrate 增量 DDL,基线/迁移/seed 走 `migrations/` SQL | 单机部署(目标部署形态含 Linux 单机,Windows 与 Linux 均可运行;零停机交接无消费方,A2 已删,drain 默认 30s) | A1 落地 |
| D5 | 交付通道全删(MR/PR 适配器、DeliveryRepo) | 用户已定:交付靠 agent 自带工具 | 随 A0 |
| D6 | managedcli 立即删除 | 用户裁决:纯存放 CLI 配置,不安装不升级 | 随 A0 |
| D7 | schedule 部分保留 | 见 D19 | A2 落地 |
| D8 | 前端重做:web 只留工单/需求/资源/关口视图 | 会话域与新定位冲突 | A2 落地 |
| D9 | preview(产出预览)保留 | 用户拍板,归跟踪域 | 随 A0 保留 |
| D12 | gatemcp / gitwork / procwatch 全删 | 分别是门禁执行器、平台自跑 git、回收平台子进程——全属「自己干活」 | 随 A0 |
| D13 | schedule 中与执行器耦合的部分删 | Dispatcher/RunDispatcher/BaselineGuard/AssistantPrep | 随 A0 |
| D14 | 保留 internal/mcpclient | 资源仓库要校验 MCP 服务定义可用 | 随 A0 保留(剔除厂商 CLI 绑定部分) |
| D15 | 流程域独立成 `internal/workflow` | 流程域最小内核,不依赖执行器 | A2 落地 |
| D16 | 资源仓库存三类:CLI 配置模板 / skills / MCP 服务定义 | 用户明确「提供 cli、skills 和 mcp 服务」 | A2 落地 |
| D17 | CodeBuddy 降为普通 CLI 配置项 | 无执行者,不需要专属 auth/共享 Key | **被 D31 取代**:连降级保留都不做,全删 |
| D18 | 工单认领用 CAS(状态+版本号)防双领 | 派活方唯一的并发正确性要求 | A2 落地 |
| D19 | 定时能力保留:到点「生成工单」,不派活 | 用户原话「也可以设置定时任务啥的」。定时产出需求/工单是派活方本分;定时唤起执行器是干活方。留 `internal/cronexpr` + 定时规则 CRUD + 到点触发;删 Dispatcher/RunDispatcher/BaselineGuard/AssistantPrep 与 httpapi 派发端点 | A2 落地 |
| D20 | 工单 = 新实体 `WorkOrder`,不复用 Issue | Issue 现有 30+ 字段多数绑干活方(交付/MR/仓库分支/LOOP 派发态);工单需要的验收条件/流程节点/资源版本快照/CAS 版本号与 Issue 几乎不重叠;定时规则要能凭空生成完整工单,Issue 做不到。Issue 瘦身成需求来源,工单 `issue_id` 可空关联 | A2 落地 |
| D21 | 回写按协同需要设计:协同面七件套 | 用户裁决「你得考虑协同需要什么东西」。七件套:讨论串(含 @提及)、事件时间线、逐条验收判定、多产出、交接、阻塞提问、关注者 | A2 落地 |
| D22 | 人工关口单路径:agent 提交 → 人审 | 用户裁决「agent 提交 + 人在 web 审」。不设旁路 | A2 落地 |
| D23 | 资源仓库三类统一版本化,工单领单时快照版本 | 用户裁决「需要版本锁定」。锁版本号不够,必须锁住「工单 ↔ 资源版本」绑定,否则工单期间仓库升级会让验收不可复现 | A2 落地 |
| D24 | 通知用拉取式,不做 IM 推送 | IM 推送需外部 provider,属越界 | A2 落地 |
| D25 | 流程指标底座改为工单事件与节点流转,不依赖 run 表 | run 模型随 A0 删除,`WorkflowMetricsFor` 无从聚合。口径:节点耗时、关口退回次数、验收不通过率、工单周期,全部由 `work_order_events` + `work_order_acceptance_results` 派生 | A2 落地 |
| D26 | 工单锁定 FlowTemplateVersion | 模板会被自优化改动,不锁版本则在途工单的验收基准漂移。与 D23 同理 | A2 落地 |
| D27 | 流程模板库六条模板:三条交付模板 + 三条研发活动模板 | 用户要求「流程开发流程、测试流程、缺陷修改流程都得有」。上游三条按交付物形态划分,用户三类按研发活动类型划分,不是同一维度,并列保留 | A2 落地 |
| D28 | 自优化风险判定用规则引擎(结构化 diff),不用模型自评 | 模型自判风险等于给模型绕过人工关口的钥匙 | A3 落地 |
| D29 | 低风险自动生效 + 高风险人工确认 | 用户裁决。配套四条硬约束(样本门槛/观察期回滚/频率上限/留痕)+ 劣化判定标准 | A3 落地 |
| **D30** | **整体推倒重建:先大删到骨架,再在骨架上按规格重建三域** | 用户裁决①。逐包裁剪在 32.8 万行 go + 34 万行前端规模下不可行 | **新增** |
| **D31** | **厂商专用代码零保留:沙盒、CodeBuddy、Claude、cursor、antigravity、deepseek、kimi、zcode 专有件全部清除。平台不内置厂商默认配置、不做厂商凭据自动登录、不做厂商模型探测** | 用户裁决② | **新增** |
| **D32** | **平台只存配置不认厂商:CLI 配置为用户自备的 opaque 内容,平台仅存放/版本化/分发** | D31 派生 | **新增** |
| **D33** | **上游 MIT 声明全删**:`licenses/LoopForge-LICENSE` 删除,`licenses/` 目录随之消失;根 `LICENSE`(Apache-2.0,来自本项目 Initial commit)保留不动。README License 段与 `THIRD_PARTY_NOTICES.md` 的派生段改写为准确表述(说明由 LoopForge 派生且已重写、当前树无上游代码、声明不再随附) | Owner 裁决「MIT 声明可全删」。**口径更正记录**:执行方一度按「保留」处置,理由是「派生物仍需随附原声明」;该合规推断与 Owner 已给裁决冲突,经监督确认「Owner 裁决优先」后改回「全删」,A0 证据包已落档 | **改写** |

## 四域归属(监督核验口径)

| 域 | 内容 |
|---|---|
| **任务域** | repo(工单/需求仓储)、domain(模型)、httpapi(接口)、cmd/looplite-mcp + mcpserver/application(出口)、config、authsession(账号+PAT)、credcrypt(凭据)、fslock(锁)、定时规则(cron 生成工单) |
| **流程域** | internal/workflow(LOOP 模板定义、节点类型、关口、模板版本、状态流转纯判定、ClassifyRisk 规则引擎) |
| **跟踪域** | preview(产出预览)、工单事件时间线、验收判定、产出物、关注者 |
| **基础设施** | mcpclient(MCP 服务定义探测)、apperr、cronexpr(定时表达式解析) |
| **越界清零** | runtime、engine、managedcli、gatemcp、gitwork、procwatch、schedule 的执行器耦合部分、cmd/looplite-gate-mcp、chatbot 聊天主体、全部厂商专有件 |

## 新架构

```
                    ┌──────────── MCP + CLI 双出口 ────────────┐
                    │  list_work_orders / claim / update /      │
                    │  submit / comment / list_resources / ... │
                    ▼
┌─────────────────────────────────────────────────────────┐
│ 工单域:WorkOrder + 认领 CAS + 协同面七件套                │
│ 需求域:Issue(需求来源,工单可关联)                        │
│ 流程域:internal/workflow —— LOOP 模板 + 节点 + 关口 + 版本 │
│ 资源仓库存三类 + 版本号,工单领单时快照                   │
└─────────────────────────────────────────────────────────┘
                    ▲
        外部 code agent 主动领活(Claude Code / Codex / OpenCode / DSH / pi)
```

agent 侧工作流:列工单 → 领取(拿需求 + 验收条件 + 流程模板 + 锁版本的 CLI 配置/skills/MCP 定义 + 当前节点快照)→ 在自己仓库干活 → 回写(进度/产出/评论/验收自评)→ 提交人工审 → 人过或打回 → 完成。

---

# 规格一:工单模型(D20)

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
    RolePrompt   string `json:"rolePrompt,omitempty"`
    NodePrompt   string `json:"nodePrompt,omitempty"`
    TaskPrompt   string `json:"taskPrompt,omitempty"`
    Acceptance   []AcceptanceItem `json:"acceptance,omitempty"`
    RequiredResources []ResourceRef `json:"requiredResources,omitempty"`
    RemainingGates   []RemainingGate `json:"remainingGates,omitempty"`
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

**Issue 与工单的关系(写死)**:Issue = 需求池条目(可由 TAPD 同步或人工创建),瘦身后只保留 id/project/number/title/description/status/assignee/comments;工单可由 Issue 派生(带 `issue_id`),也可独立生成(定时规则)。工单是 agent 领取的唯一对象。

**状态机(流程域,纯函数)**:

```
open --claim--> claimed --start--> in_progress --submit--> in_review --approve--> done
                    |                   |  ^                    |
                    |                   v  |                    +--reject--> in_progress
                    |                 blocked
                    +--release--> open    +--unblock--> in_progress
任意非终态 --cancel--> cancelled
```

`internal/workflow` 导出 `NextStatus(from, action) (string, error)`,非法迁移返回错误。动作集:`claim, start, progress, block, unblock, submit, approve, reject, release, cancel`。

---

# 规格二:协同回写七件套(D21)

| # | 协同需求 | 载体 | 表/模型 | 谁能写 |
|---|---|---|---|---|
| 1 | **讨论**:agent 提问、人回答 | 讨论串 + @提及 | `work_order_comments` | agent + 人 |
| 2 | **留痕**:谁在何时把工单推到哪一步 | 事件时间线 | `work_order_events` | 系统(自动) |
| 3 | **可判定**:验收条件逐条给结论与证据 | 验收判定 | `work_order_acceptance_results` | agent 自评 + 人复核 |
| 4 | **多产出**:一次交付可能含 PR + 文档 + 日志 | 产出列表 | `work_order_outputs` | agent |
| 5 | **交接**:agent A 干一半交给 B 或交回人池 | 认领变更 + 交接事件 | `work_order_events` | agent + 人 |
| 6 | **阻塞**:agent 卡住需人介入,答复后恢复 | `blocked` 状态 + 评论 | `work_order_comments` | agent |
| 7 | **关注**:谁关心这张工单 | 关注者 | `work_order_watchers` | agent + 人 |

**七件套的落地载体(可判口径)**:5 张表(`work_order_comments` / `work_order_events` / `work_order_acceptance_results` / `work_order_outputs` / `work_order_watchers`)+ 1 个工单字段(`WorkOrder.Outputs` 为产出快照冗余)+ 1 个状态(`blocked` 承载在 `WorkOrder.Status`)。交接与阻塞提问复用 `work_order_events` 的 `handoff` 事件类型与评论串,不另设表。

**人工关口(D22)**:单路径。agent 调 `submit_work_order` → 状态 `in_review`,同时提交逐条验收自评;人在 web 逐条勾选通过/驳回 + 写结论 → `approve` 置 `done`,`reject` 退回 `in_progress` 并把意见写进评论串。不设「人在 web 直接改状态」的旁路。

**通知(D24)**:v1 拉取式。`list_work_orders` 返回带 `mentionsMe` / `assignedToMe` 标记;不做 IM 推送。

---

# 规格三:资源仓库与版本锁定(D23)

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
    Current     bool      `json:"current"`
    PublishedAt time.Time `json:"publishedAt"`
    // Content: cli_config = 配置片段(map); skill = 文件树; mcp_server = 服务定义
    Content any `json:"content,omitempty"`
    // ProbeResult 仅 mcp_server 有:用 mcpclient 探测的可用性结论
    ProbeResult *MCPProbeResult `json:"probeResult,omitempty"`
}
```

- **发布 = 新增版本**(`version+1`),旧版本保留可取;同一 `(type,id)` 只有一条 `Current=true`。
- **工单领单时快照**:领取时把流程模板所需资源的当前版本写入 `WorkOrder.Resources`。工单存续期间仓库再发布新版本,不影响该工单 —— 这才是版本锁定的用途(验收可复现)。
- **取资源可指定版本**:`get_resource(type, id, version)`;省略 version 则取当前版本。

---

# 规格四:定时生成工单(D19)

保留:定时规则 CRUD + cron 表达式解析(`internal/cronexpr`)+ 到点触发 → **在需求池生成一条工单**(状态 `open`)。删除:与执行器耦合的 Dispatcher/RunDispatcher/BaselineGuard/AssistantPrep 及 httpapi 派发端点;Studio 定时 prompt 随会话域删除。

新语义:定时规则 = 「到点从模板/需求生成工单」。规则字段:`cron` + `title/requirement/acceptance` 模板 + `flowTemplateId` + `projectId` + `enabled`。到点生成工单时同样快照资源版本。

---

# 规格五:A2 接口契约(实现前定稿)

## MCP 工具名(agent 侧)

| 工具 | 入参 | 返回 |
|---|---|---|
| `list_work_orders` | `status?, projectId?, flowTemplateId?, assignedToMe?, mentionsMe?, limit?` | `[]WorkOrder` + 计数 |
| `get_work_order` | `id` | `WorkOrder` + `comments` + `events` + `acceptanceResults` + `resources` |
| `claim_work_order` | `id, expectedVersion` | `WorkOrder` + `nodeSnapshot`(`NodeSnapshot`:节点角色引导/节点级验收条件/所需资源/剩余关口)+ 资源内容清单 |
| `update_work_order` | `id, expectedVersion, action, body?, outputs?, acceptanceResults?, comment?, mentions?` | `WorkOrder` + 新 `version` |
| `submit_work_order` | `id, expectedVersion, acceptanceResults[]` | `WorkOrder` |
| `list_resources` | `type?, id?, version?` | `[]ResourceVersion` |
| `get_resource` | `type, id, version?` | `ResourceVersion` |

`update_work_order` 的 `action` 取值:`start, progress, block, unblock, release, comment, output, acceptance`。
**并发约定**:所有写操作带 `expectedVersion`;版本不匹配返回错误 + 当前工单快照,agent 重读后重试。

## CLI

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

## HTTP(web/人侧)

```
GET    /api/work-orders                 列表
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
GET    /api/flow-templates              模板目录(只读,current 版本号 + 节点概要)(规格五修正案,A3)
GET    /api/workflow-template-proposals          列模板变更建议(A3)
GET    /api/workflow-template-proposals/:id      读一条建议(含依据指标快照、判定规则命中项)
PUT    /api/workflow-template-proposals/:id      人工裁决:采纳|否决 + 裁决意见(A3,仅高风险建议需走)
POST   /api/workflow-template-proposals          创建建议:平台起草 + 评级入账(A3,规格五修正案)
POST   /api/workflow-template-proposals/:id/rollback  人工回滚到建议基线版本(A3,规格五修正案)
```

**A3 生效路径**:高风险建议只能经 `PUT /api/workflow-template-proposals/:id` 人工裁决后生效;低风险建议由规则引擎(`ClassifyRisk`,纯函数)判定后**自动生效**并落「自动生效」状态,LLM 客户端本身不写任何模板版本。

---

## 许可声明处理(D33 条件式)

> **A0 已执行(2026-12-05)**:条件成立 —— A0 完成后工作树内已无上游逐字代码(验收 5 实测
> 逐字相同 0、实质等同 0)。处置按下面的条件式执行,最终口径见下方「许可声明处置(D33)」
> 一节(Owner 裁决:MIT 声明全删)。

MIT 义务的分量取决于**最终树里还剩多少上游逐字代码**,与重构幅度无关。A0 保留清单里的骨架文件已与上游逐字节比对,均存在实质改动(模块改名之外还有逻辑差异),属重写代码而非上游副本,故**逐文件来源标注要求作废**。

**条件式处理**:
1. A0 大删完成后,若最终树中已无上游逐字代码,则:
   - `licenses/LoopForge-LICENSE` 删除;
   - README 的 License 段上游致谢表述改写为项目自有许可说明(根 `LICENSE` 保留不动,见第 3 条);
   - `THIRD_PARTY_NOTICES.md` 清理:现文件引用的 `local/.codebuddy/skills/brainstorming/`、`local/.claude/skills/brainstorming/`、`local/.codex/skills/superpowers/brainstorming/`、`local/.cursor/skills/writing-plans/` 等路径在导入时即被排除,现树内不存在,这些条目已失效,删除;文件内若还有**实际存在**的第三方条目则保留。
2. **根 `LICENSE`(Apache-2.0,来自本项目 Initial commit,与上游无关)保留不动**,这是本项目自有许可。
3. **前端第三方件单独处理**:A0 删除 `web/monaco`、`web/vscode-web`、`web/vendor` 后,其随件许可声明(`monaco/LICENSE`、`vscode-web/LICENSE.txt`、`vendor/echarts/LICENSE`)一并清理。但若最终树保留任何 vendored 第三方件(第三方库、字体、前端框架等),该件的 LICENSE 与 ThirdPartyNotices **必须随件保留** —— 这条与上游 MIT 无关,是各第三方自身的条款。

## git 历史:用户已裁决重写(见 Task A4)

事实背景:仓库 `github.com/jiangfire/looplite` 为 PUBLIC,导入 commit `07bab9c` 已把上游 3066 文件 / 775073 行代码推入公开历史,其中 101 个是 claude/codebuddy/cursor/antigravity/zcode/sandbox 专有件。仅删工作树不删历史,这些代码仍可经 `git show` 取回 —— 「厂商专用件彻底清除」在历史层尚未成立。

**用户已裁决:重写历史,彻底清除**。方法用 `git filter-repo` 剔除上游路径(不用「另起干净仓库」—— 那样会丢掉 `07bab9c` 之后的 10 个自有 commit,其中 `dc35232` Windows 平台拆分、`5196ee4` 品牌清理、`4a45696` Task 5 平台适配是本项目自己的工作记录)。

**顺序约束(机制原因)**:历史重写**必须排在大删之后**。若先重写历史再做 A0 大删,A0 的删除提交会把被删的上游文件重新写进新历史 —— 刚剔除的代码又回来了。

执行纪律(见 Task A4 详情):先在本地副本演练,报核后再动真实仓库;强推前先在远程留备份标记;演练中若发现规则会误删自有 commit 或改变最终树内容,停下报告,不放宽规则。GitHub 侧旧对象与旧引用不会因强推立即物理清除(需等 GC 或联系支持),证据包如实标注,不宣称「已彻底清除」。

## 许可声明处置(D33)

**Owner 裁决:上游 MIT 声明全删。**上游 Tencent/LoopForge 为 PUBLIC 仓库、MIT 许可。Owner 在 item 4 的裁决原文是「MIT 声明可全删」,该裁决优先于执行方与监督的合规推断。事实依据:A0 完成后工作树内已无任何上游逐字代码(验收 5 实测:上游 4077 个 blob 与全树 122 个文件逐内容比对,逐字相同 0、实质等同 0、二进制相同 0),上游代码清除后 MIT 声明在派生物上无附着对象;A4 另把上游代码从 git 历史彻底剔除,届时的分发物不含任何上游代码。

**口径更正记录(须留档)**:监督在历史重写那条指令里写过「MIT 声明可全删是错的」,理由是「派生物仍需随附原声明」,并据此把 D33 改成「保留」。执行方按该口径保留了 `licenses/LoopForge-LICENSE`。该推断与 Owner 已给裁决冲突,经监督本人确认「Owner 裁决优先」后改回「全删」,A0 证据包第 6 节已作为偏差落档。

具体处置:
1. `licenses/LoopForge-LICENSE`:**删除**(`licenses/` 目录随之消失)。根 `LICENSE`(Apache-2.0,来自本项目 Initial commit,与上游无关):**保留不动**,是本项目自有许可。
2. **README 与 README.zh-CN 的 License 段**:改写为准确表述 —— 说明 LoopLite 自有代码按 Apache-2.0、由 LoopForge 派生且已重写、当前树无上游代码、上游 MIT 声明不再随附;并指向 `THIRD_PARTY_NOTICES.md` 与 `CHANGELOG.md` 记录派生关系。措辞须准确,不夸大也不遗漏。**上游代码仍在公开历史(至 A4 完成前)这一事实记在 `THIRD_PARTY_NOTICES.md` 的派生段**,不在 README 里展开。
3. `THIRD_PARTY_NOTICES.md`:派生段同步改写 —— 删掉「MIT 声明保留在 `licenses/LoopForge-LICENSE`」的表述,改为说明派生关系、已重写、当前树无上游代码、声明不再随附;并如实标注上游导入仍在 git 历史、剔除由 A4 负责。另:删掉指向 `local/.codebuddy/skills/brainstorming/`、`local/.claude/skills/brainstorming/`、`local/.codex/skills/superpowers/brainstorming/`、`local/.cursor/skills/writing-plans/` 的 Superpowers 条目 —— 这些路径在本次导入时即被排除,树内不存在(已逐条验证为缺失),条目本身已失效。文件内若还有**实际存在**的第三方条目则保留。
4. **前端第三方件声明**:A0 删除 `web/monaco`、`web/vscode-web`、`web/vendor` 后,`web/monaco/LICENSE`、`web/vscode-web/LICENSE.txt`、`web/vendor/echarts/LICENSE` 随这些库一并清理。但最终树若保留任何 vendored 第三方件(第三方库、字体、前端框架等),该件的 LICENSE 与 ThirdPartyNotices **必须随件保留** —— 这条与上游 MIT 无关,是各第三方自身的条款。
5. **上游逐字代码清零**与**历史剔除**是两条独立验收:前者针对工作树内容,后者针对历史。两者都用**内容比对**(路径无关)复核,脚本 `tasks/evidence/content_check.py` 与 `tasks/evidence/content_match.py --mode history`。

## 上游基准 revision

- **基准** = 上游本地副本 HEAD `1c48c25293147337c9d8ff9ef1fd6b923140a810`(D:\codes\LoopForge)
- 与导入 commit `07bab9c` 的文件清单交集:**3042 文件**
- 基准未确定前不得声称「零上游逐字代码」。执行方已用 60 个抽样文件做字节比对(还原 `looplite`→`agentflow`、`LOOPLITE_`→`AGENTFLOW_` 后与上游逐字节 md5 对比):`1c48c252` 命中 60/60,`5d719072` 命中 59/60,`9c1a63ad` 与 `040ccfb7` 各命中 51/60 —— 基准确认为 `1c48c252`。

## preview 路线裁决(A0 前置,2026-12-05)

监督就 preview 提出三条路线,要求先裁决再开 A0。**结论:取甲(preview 瘦身重写)**,理由与最小保留形态如下,全部基于实测。

### A.1 监督给出的耦合前提需更正三处

| 监督表述 | 实测结果 | 证据 |
|---|---|---|
| `repo.Run` 是 internal/repo 的包级标识符 | 不是。它是 `preview.Repository` 接口的方法 `Run(id string) (domain.Run, bool)`,实现方是 `RunsRepo.Run` | internal/repo/runs.go:311 |
| `repo.Name` / `repo.WorkspaceDir` 是 internal/repo 的符号 | 不是。它们是 `internal/preview/repository_build.go` 内一个**局部变量** `repo` 的字段,该变量类型为 `domain.PreviewRepository`,与 internal/repo 无关 | internal/preview/repository_build.go |
| internal/repo 与 internal/preview 互相耦合 | **不耦合**。internal/repo **不 import** internal/preview | 见 A.2 依赖表 |

真实耦合路径是 **preview → domain**,加 repo 层两处写 `runs` 表的清理锁(`SetRunWorkspaceCleanupHold` / `ClearRunWorkspaceCleanupHold`)与 `PreviewByRun`。这三处在甲路线下一并删除。

### A.2 internal/preview 的依赖面(逐文件实测)

非测试文件 14 个:

| 类别 | 文件 | 说明 |
|---|---|---|
| 零 internal 依赖 | archive.go、config.go、hardlink_unix.go、hardlink_windows.go、path.go、store.go、store_db.go | 打包/解包/校验、blob 存储、路径消毒 —— 产出物内核,与 run 无关 |
| 只依赖 domain(不含 run 概念) | download.go、gateway.go、repository.go | 供给与下载 |
| 依赖 domain 且含 run 概念 | service.go | 781 行,其中 **607 行** run 绑定、128 行 run 无关 |
| 平台替人构建件 | repository_build.go | `InspectRepositoryBuild` 探测工作区并生成前端构建计划 |

internal/preview 的完整内部依赖:`internal/domain`(非测试)、`internal/repo`(**仅 4 个测试文件**)、`internal/testutil`(**仅 2 个测试文件**)、`web/previewui`(picker.go、repository_build.go)。

### A.3 三条路线的实测对比

| 判据 | 甲(瘦身重写) | 乙(整体删除) | 丙(原样保留) |
|---|---|---|---|
| D9「preview 保留」(用户拍板) | 符合 | **违反** | 符合 |
| 验收 3(厂商零保留) | 符合 | 符合 | **违反**(A.3.1) |
| 验收 5(上游逐字清零) | 需重写全部保留面 | 符合 | **违反**(A.3.2) |
| 保留后的 domain 闭包 | **5 文件** | 0 | **25 文件** |
| A0 末 build/vet 绿 | 可达 | 可达 | 可达,但验收 3/5 不过 |

**A.3.1 丙被验收 3 否决** —— preview 的 domain 闭包内命中「厂商名作为一等公民标识」的实测点:

| 位置 | 内容 |
|---|---|
| internal/domain/preview.go:38 | `PreviewBuildExecutor = "codebuddy"` |
| internal/domain/preview.go:36-41 | `PreviewBuildNodeID = "af-preview-build"`、`PreviewBuildAgentID = "af-preview-builder"`、`PreviewBuildEdgeID = "af-preview-build-edge"`(`af-` 品牌残留) |
| internal/domain/runner.go:186 | `RunnerVersionCodeBuddyBaseURL = "0.11.2"` |
| internal/domain/runner.go:659-661 | `copyInvocation.CodeBuddyAPIKey / CodeBuddyBaseURL / CodeBuddyInternetEnvironment` |
| internal/domain/agent.go:14 | `"codebuddy"` 厂商映射表 |
| internal/domain/agent.go:28 | `AgentCLIExecutorKinds = ["opencode","cursor","agy","kimi","pi","dsh","zcode"]` |
| internal/domain/user.go | `User.CodeBuddyAPIKey / CodeBuddyBaseURL / CodeBuddyModels / ClaudeCode* / Codex* / AgentCLICredentials` |
| internal/domain/project.go、project_credential.go | `CodeBuddy*` 字段与 13 个厂商 env 前缀(`AGY_`/`ANTHROPIC_`/`CLAUDE_`/`CODEBUDDY_`/`CODEX_`/`CURSOR_`/`DEEPSEEK_`/`GEMINI_`/`KIMI_`/`OPENAI_`/`OPENCODE_`/`ZCODE_`) |
| internal/preview/devserver.go:101 | `"af_"` 前缀 |

另有独立于 preview 的两处厂商命中,A0 一并删除:`internal/repo/codebuddy_sponsor.go`(平台共享 CodeBuddy Key)、`internal/repo/adapter.go:14-16`(`"codebuddy-hooks-v1"` / `"codebuddy-otel-v1"`)。

**A.3.2 丙被验收 5 否决** —— 验收 5 是**字节级**判据,不区分「run 绑定部分」与「run 无关部分」:文件与上游逐字节相同即计入命中。internal/preview 30 个受检文件中 **19 个逐字节相同 + 4 个忽略改名后实质等同**,共 23 个。保留即失败。

**A.3.3 乙被 D9 否决** —— D9 是用户拍板「preview(产出预览)保留」;乙会删掉人工关口(D22)所需的产出预览能力,并使开放问题 1(工单产出上传文件)只剩「仅链接」一条路。乙不是「工作量最小」,是把已拍板保留的能力删掉,属越界。

### A.4 甲的真实成本(更正监督的 40%~50% 估计)

监督估计「preview 需重写 40%~50%」。实测:**验收 5 是字节级判据**,所以甲必须重写 internal/preview 保留面上的**全部 23 个上游同构文件**(19 逐字 + 4 实质等同),而不仅是 run 绑定那部分。service.go 的 607/781 行 run 绑定只是其中一项。

### A.5 甲的收益(选它的实质理由)

甲把 preview 的 domain 闭包从 **25 文件 / 126 符号**压到 **5 文件**:

| 闭包 | 文件数 | 符号数 |
|---|---|---|
| 现状 / 丙 | 25 | 126 |
| 甲 | **5** | 见 A.6.1 |

被甲删掉的 20 个 domain 文件含全部厂商件与全部干活方模型:agent.go、artifact_blob.go、assets.go、assistant*.go、evolution.go、group_*.go、https_host.go、knowledge_ref.go、notification*.go、observability.go(`ExecutionModeRunner`)、preview_build.go、preview_detect.go、project*.go、repository_preview.go、requirement.go、run*.go、runner*.go、schedule_execution.go、shared_schedule.go、space.go、task.go、work_branch.go、workspace_*.go。

### A.6 甲的最小保留形态(A0 按此执行,供核)

**保留并重写**(internal/preview,11 个文件):archive.go、config.go、download.go、gateway.go、hardlink_unix.go、hardlink_windows.go、path.go、repository.go(接口重键)、service.go(去 run 绑定)、store.go、store_db.go。

**删除**:
- `repository_build.go` —— 平台侧「探测工作区 + 生成前端构建计划」,属平台替人干活(D30/D31 范围外);它同时是 `domain.DetectFrontendProject` 与 `domain.SafeWorkspaceRelPath` 在 preview 侧的唯一消费者,二者随之失去保留理由。
- `picker.go` —— 多站点切换器,与 repository_build.go 同源。
- `devserver.go` —— 6 个导出符号的唯一调用方是 `internal/httpapi/browser_devserver.go`(A0 全删),留即死码;该文件同时携带 `"af_"` 品牌残留。
- `web/previewui`(index.go / index_test.go / sites.css / theme.js)—— 唯一 import 方是 picker.go 与 repository_build.go;两文件删后 previewui 无消费者,属验收 4 的「空壳包」。
  > **备查(监督已核,2026-12-05)**:previewui 引用链经复核为三方 —— `internal/httpapi/run_preview.go:11`(随 httpapi 整体删除)、`internal/preview/picker.go:9`、`internal/preview/repository_build.go:15`(按最小保留形态删除)。三者皆去,previewui 成为无引用方的包,犯验收 4「无空壳包」。**确认删,不回退**。若 A2 阶段确实需要多站点产出预览,前置条件是「**站点清单由工单声明**」的新模型,属 A2 范围,届时重建 previewui 即可 —— **不构成 A0 的保留理由**。

**重键**(preview 挂到工单,不再挂 run):
- `domain.RunPreview` → `domain.WorkOrderPreview`,主键 `run_id` → `work_order_id`。
- `internal/repo/previews.go` 删 `SetRunWorkspaceCleanupHold` / `ClearRunWorkspaceCleanupHold`(写 `runs` 表)/ `PreviewByRun`;其余读写改用 `work_order_id`。
- `domain.PreviewContract` 删 `ExecutorID` / `Model`(预览件不再由平台指定执行器与模型)。

**随甲删除的 domain 符号**:Run、RunPreview、RunnerTask、RunnerTaskActionArchivePreview、RunnerTaskSuccess、RunnerPreviewArchiveSpec、RunnerWorkspaceFacts、ExecutionModeRunner、RepositoryPreviewBuild、BuiltPreviewSource、HasRepositorySites、SafeWorkspaceRelPath、DetectFrontendProject、RepositoryPreviewSitesDir、RepositoryPreviewSiteDir、PreviewRepository、AssistantDefaults、AgentCLICredential、CLIModel。

## Task List(新序列)

### Phase A0:大删到骨架

- [x] **Task A0: 大删到骨架(替代原 A1+A2)** —— commit `eaa19cf`,证据包 `tasks/evidence/A0-evidence.md`(复选框 A2 末补勾,见 A2 证据包偏差 14)
  **前置**:preview 路线已裁决为甲(见「preview 路线裁决」节)。本卡保留清单按该裁决执行,保留清单**按符号列明,不按文件名** —— 文件名清单会漏掉跨文件符号依赖,导致 A0 末 build 红。

  **删**:
  - 包:internal/runtime、internal/engine、internal/gitwork、internal/managedcli、internal/gatemcp、internal/procwatch、internal/schedule、chatbot(全删)。
  - internal/httpapi:除 `server.go`(裁到路由装配骨架:Server struct + New + 路由装配 + `GET /api/health`)外**全部文件删除**。
  - internal/domain:只留 A.6.1 的 5 个文件,其余全部文件(含同名 `_test.go`)删除。
  - internal/repo:只留 A.6.2 的文件,其余全部删除。
  - internal/preview:删 repository_build.go、picker.go、devserver.go;删 web/previewui(理由见「preview 路线裁决」A.6)。
  - internal/application:操作清单全删,只留骨架类型。**必须删掉 `sandboxes_list` / `sandboxes_save` / `sandboxes_delete` 三条操作**(internal/application/operations.go:78-80),否则验收 3 失败。
  - internal/repo 内厂商专件:`codebuddy_sponsor.go`(平台共享 CodeBuddy Key)、`adapter.go`(`"codebuddy-hooks-v1"` / `"codebuddy-otel-v1"`)。
  - web:只留最小静态壳(登录页 + 空 index)。
  - migrations:删上游专属部分;docs/scripts/skills:删上游部分。
  - cmd:删 `cmd/looplite-gate-mcp`(依赖已删的 internal/gatemcp)。**改名**:`cmd/agentflow` → `cmd/looplite`,`cmd/agentflow-mcp` → `cmd/looplite-mcp`(现树无 `cmd/looplite` 目录,原留清单的目录名与树不符;改名后按 D2 口径对外为 `looplite` / `looplite-mcp`)。

  **留 —— A.6.1 internal/domain(保留 5 个文件,按符号列明)**

  | 文件 | 保留的符号 | 必须删除的符号/字段 |
  |---|---|---|
  | `preview.go` | `PreviewID`、`PreviewContract`(去 ExecutorID/Model)、`PreviewSession`、`NormalizePreviewBackendURL`、`ErrInvalidPreviewBackendURL`、状态常量 8 个(`PreviewPending`/`PreviewArchiving`/`PreviewReady`/`PreviewSkipped`/`PreviewFailed`/`PreviewExpired`/`PreviewDeleting`/`PreviewDeleted`)、`PreviewKindStatic`、`PreviewMaxRetentionSec` | `PreviewBuildNodeID`、`PreviewBuildAgentID`、`PreviewBuildExecutor`、`PreviewDefaultModel`、`PreviewDefaultSource`、`PreviewBuildEdgeID`(`af-`/`codebuddy` 残留) |
  | `user.go` | `User`(只留 `ID`/`StaffID`/`LoginName`/`ChineseName`/`DeptID`/`DeptName` 六字段,正是 authsession `ToDomain()` 复制的字段)、`IsPlatformAdmin` | `CodeBuddy*`、`ClaudeCode*`、`Codex*`、`AgentCLICredentials`、`AssistantDefaults`、`CLIModel`/`AgentCLICredential` 及其一切厂商凭据/模型目录字段 |
  | `workflow.go` | `WorkflowDefinition`、`WorkflowNode`、`WorkflowEdge`、`WorkflowCondition`、`WorkflowRequirement`、`ArtifactContract`、`Position`、`VerificationGate`、`DefinitionRevision`、`WorkflowSharing`、`WorkflowMetrics`、`WorkflowNodeMetric`、`OrderSummary`(A0 落地时由上游 `RunSummary` 改名,字段一一对应;理由见 A.6.1 落地注) | `WorkflowDefinition` 的 `GroupSOPHandoff`/`GroupCompletion`/`GroupMembers`/`SOPCheckpoint`/`GroupHistory`/`GroupPlan`/`CollaborationMode`/`TaskTitle`/`Notifications`/`SandboxProfileID`/`AutoSelectSandbox`/`BrowserVerification`/`SandboxSnapshot`/`ExecutorDefaults`/`RoutingRoleFingerprints` 字段,以及整段 `UnmarshalJSON`(它整段做 sandbox 迁移);`WorkflowNode` 的 `KnowledgeRefs`/`Notifications` 与 node 级 `SandboxProfileID`/`RunOnWorkspaceRebuild`/`LegacyPreparation` 字段 |
  | `verification.go` | 整文件保留(`VerificationModeMR`、`ValidateVerificationGate`、`SplitVerificationGates`、`CommandNeedsRepository` 等) | — |
  | `catalog.go` | `CatalogOwned`、`CatalogSharedWith`、`CatalogVisible`、`KeepCatalogProjectID`、`AssetVisible` | `RunProjectID`(引用 `Run`) |

  **A0 新建 `internal/domain/workorder.go`**:`WorkOrder`(照「规格一」)、`WorkOrderOutput`、`WorkOrderResource`、`AcceptanceItem`、`WorkOrderPreview`(替代 `RunPreview`,主键 `work_order_id`)、工单状态常量。
  > 新增理由:preview 重键后要挂在工单上,若 A0 不建工单类型,preview 无处可挂、A0 末 build 不自洽。规格一的字段清单已在本文件「规格一」落盘,A0 只落类型与表结构;认领 CAS、验收判定、协同七件套等业务逻辑在 A2。

  **A0 落地注(2026-12-05,commit `eaa19cf`)** —— 保留面实际落地为 7 个文件(原表 5 个 + 新建 2 个),偏差逐条列在 `tasks/evidence/A0-evidence.md` 第 6 节:
  - **新增 `internal/domain/resource.go`**(清单外新增,1 文件 42 行):`ResourceTypeCLIConfig`/`ResourceTypeSkill`/`ResourceTypeMCPServer`、`ResourceRef`、`ResourceVersion`、`MCPProbeResult`。新增理由:D16 要求资源仓库存三类资源、D14 要求保留 `internal/mcpclient` 用于校验 MCP 服务定义,若没有类型落点,这两条 D 在 A0 树里没有载体、`internal/mcpclient` 会成为无来由的孤包。平台只存不解析(A2 再接仓储)。
  - **`RunSummary` → `OrderSummary`**(`WorkflowMetrics.RecentRuns` → `RecentOrders`):D20/D30 已把「run」概念从平台去掉(run 表、run repo、run 绑定全部随 A0 删除),保留原名会让指标聚合读起来像还在统计执行。字段一一对应,只有名字变。
  - **`internal/repo/repo.go` 删掉上游的 `Store.StorageInfo()`**:AGENTS.md repo 层规则 1 规定 `Store` 只做「组合领域 Repo + 连接生命周期」,本表保留符号也不含它。启动日志改由 `cmd/looplite/main.go` 自己的 `storageDriver(dsn)` 打印驱动名。

  **留 —— A.6.2 internal/repo(按符号列明)**

  | 文件 | 保留 | 删除/迁出 |
  |---|---|---|
  | `repo.go` | `deps{DB}`、`Store`、`newStore`、`Open`、`Close`、`isMySQL`、`sqlJSONText`、`sqlPayloadJSONText`、`locking` | `sqlExecutionContextJSONText`(run 概念);`Store` 的 28 个领域 repo 嵌入只留 `PreviewsRepo`/`UsersRepo`/`TokensRepo` |
  | `payload.go` | `payloadOne`、`payloadList`、`upsert`、`upsertColumns`、`insertIgnore`、`timePtr`、`jsonBytes`、`jsonUnmarshal` | — |
  | `pagination.go`(新建) | `clampPageLimit`(从 runs.go:2062 迁出) | — |
  | `models.go` | 保留表的 row 类型(`userRow`、`apiTokenRow`、`workOrderRow`、`workOrderPreviewRow`、`previewSessionRow`、`previewBlobRow` 等) | `platformCodeBuddyKeyRow`、`sandboxRow`、`runRow`、`runnerTaskRow` 及其余上游 row |
  | `automigrate.go` | `autoMigrateIncremental`、`allModels()`(裁剪到保留表) | — |
  | `opentest.go` | `OpenTest`、`seedTestDefaults`(裁剪:不再 seed sandbox/agent/executor) | `TestNativeSandboxID`、`UseSandboxVisibleTempDir`;`testCredentialKeyring` 的字面量 `"agentflow-test-credential-key-32"` **必须改写**(当前与上游逐字节相同,会命中验收 5) |
  | `previews.go` | `PreviewsRepo` 工单重键后的读写:`PutPreview`/`ClaimPreviewArchive`/`MarkPreviewReadyIfArchiving`/`FailPreviewIfOpen`/`Preview`/`PreviewsByStatus`/`ExpiredReadyPreviews`/`MarkPreviewAccessed`/`UpdatePreviewBackendURL`/`PutPreviewSession`/`PreviewSessionByTokenHash`/`RevokePreviewSession`/`TouchPreviewSession`/`DeletePreview`/`CountReadyStorageKey`/`PutPreviewBlob`/`PreviewBlob`/`DeletePreviewBlob`/`NewPreviewID`/`PreviewNotFound` | `SetRunWorkspaceCleanupHold`、`ClearRunWorkspaceCleanupHold`(写 `runs` 表)、`PreviewByRun` |
  | `users.go`(裁剪) | 身份与管理员:`User` 读、`PlatformAdmin` 增删查 | 厂商凭据与模型目录相关方法 |
  | `tokens.go` | `TokensRepo`(API token + credcrypt) | — |
  | `bot_credentials.go`(裁剪) | `SetCredentialKeyring`、`credentialKeyring`、`ErrCredentialKeyMissing`(凭据加解密仓储基元) | 其余 bot 会话/草稿/身份件 |

  **删的 internal/repo 文件**:除上表外全部 —— analytics*.go、assistant*.go、bot_*.go、catalog*.go、generic_*.go、codebuddy_sponsor.go、conversation_sandbox.go、delivery.go、engine_instances.go、evolution*.go、git_*.go、hash.go、integration_lock.go、insights.go、issue*.go、knowledge*.go、local_accounts.go、mcp_files.go、notification*.go、project_*.go、requirement.go、rooms.go、run_*.go、runner_*.go、runs*.go、sandbox_defaults.go、schedule_*.go、shared_schedule*.go、skill_files.go、spaces.go、ssh_host_trust.go、tasks.go、user_assistant_defaults.go、workspace_*.go、adapter.go;`dbtime.go` 保留时间基元(`dbNowUS`/`nowUSExpr`/`dbNowUSSQL`),删 `retryBotDeadlock`/`RetryDeadlock`/`dbClockOverrideUS`(bot 死锁重试专件)。

  **留 —— A.6.3 其余保留包**:internal/apperr、internal/config、internal/credcrypt、internal/cronexpr、internal/fslock、internal/authsession、internal/preview、internal/mcpclient、internal/mcpserver、internal/application(骨架类型)、internal/testutil、docs/api。

  **留 —— A.6.4 internal/testutil 的处置**

  现状:`internal/testutil/testutil.go` 共 22 行、1 个符号 `RequireSymlink(t *testing.T)`,无内部依赖;该文件**不是上游件**(上游无此文件),故不受验收 5 约束。
  调用方实测:runtime 25 文件、managedcli 3、gitwork 2、engine 2、preview 2(共 70 处调用点)。A0 删掉前四类后,**preview 是唯一剩余调用方**(`archive_test.go:31`、`service_cases_test.go:491`)。

  处置:
  1. **保留该 helper,保留统一跳过原因字符串**(`"symlinks unavailable on this platform/user: %v"`)。「统一 helper + 统一 skip 原因」这半是 B 桶约定中**当前唯一存在**的一半,且是 preview 两个测试的依赖,必须保留。
  2. **不引入 junction 降级**。理由三条,均实测:(a) 全仓**不存在任何 junction 代码**(grep 无命中);(b) `os.Symlink` 无法创建 junction,只能 `cmd /c mklink /J` 拉外部进程,与「测试内建符号链接」的语义相反;(c) **Windows 上 Go 1.23+ 的 `os.Lstat` 把 junction(`IO_REPARSE_TAG_MOUNT_POINT`)报为 `ModeIrregular`,只有 `IO_REPARSE_TAG_SYMLINK` 才是 `ModeSymlink`** —— 而 preview 两个测试恰恰用 RequireSymlink 来证明**拒绝**符号链接(`archive.go:209` 的 `mode&os.ModeSymlink != 0`)。若降级成 junction,该断言不再成立,测试会把「跳过」变成「假失败」。故 junction 降级在本仓是语义错误的,明确不采用。
  3. A0 后 testutil 只有 preview 一个消费方,**不合并进 preview 包**(会变成非测试文件里带 `testing` 依赖,违反生产包不引入 testing 的常规)。保留独立包,A2 若无第二个消费方再评估。

  **验收(可判)**:
  1. `go build ./...` 与 `go vet ./...` 绿(A0 期间允许红,A0 结束必须绿;骨架必须自洽可编译)。
  2. 删除后 go 文件数与行数、前端文件数与行数的**实测数字**写进证据包。
  3. **厂商零保留**(四条 grep 验收,逐条列 文件:行号 + 理由):
     - `grep -rniE "codebuddy|zcode|antigravity|cursor_models|runner_login_claude|claude_install|provider_claude|claude_endpoint" --include="*.go" --include="*.js" --include="*.sql" --include="*.md" .` 输出为空(第三方库自带的字符串字面量除外,须逐条列 文件:行号+理由)。
     - 沙箱:除 `internal/preview/gateway.go` 的 CSP 头字符串字面量外,`grep -rniE "sandbox" --include="*.go" .` 命中项须逐条列 文件:行号 + 语义说明,不得存在沙箱驱动/沙箱配置/沙箱迁移。
     - 平台代码中不得出现任何厂商名作为一等公民标识(常量名、结构体名、配置键、路由段、DB 枚举值)。厂商名只允许出现在:用户自备内容里(资源仓库内容为 opaque blob,不解析)、许可证与归属说明文档里。
     - 不得有厂商默认配置文件(`.claude/settings.json`、`.codebuddy/*` 等)随包分发。
  4. 无空壳包、无残留 import、无孤儿依赖(`go mod tidy` 两次后 `git diff --exit-code go.mod go.sum` 为空)。
  5. **上游逐字代码清零(可判)**:基准 revision = 上游本地副本 HEAD `1c48c25293147337c9d8ff9ef1fd6b923140a810`,与导入 commit 的文件清单交集 3042 文件。以此基准比对最终树,报告「与上游逐字相同的文件数」「忽略模块改名后仍实质等同的文件数」,**目标均为 0**。任何非 0 的项须逐条列出 文件:行号 + 保留理由。该验收只针对工作树当前内容,不含 git 历史。
     > **判读说明**:判读对象为 **A0 完成后的最终树**。第 5 条与 A.6.1/A.6.2 的保留清单不冲突 —— 保留清单里的文件按 A.6 逐字段重写后才纳入比对(实测:domain 保留清单的 5 个文件与上游 1c48c252 逐字节差异 0 行,而 A0 会重写它们:workflow.go 删 16 字段与整段 UnmarshalJSON、preview.go 删 PreviewBuild* 六字段、user.go 删厂商凭据、catalog.go 删 RunProjectID)。**比对方法必须先规范化行尾符**(上游 D:\codes\LoopForge 为 CRLF、looplite 为 LF,不规范化会把整个文件判为全替换 —— service.go 曾显示 1,781c1,781 的假阳性),**再还原** `looplite`→`agentflow`、`LOOPLITE_`→`AGENTFLOW_` 两类改名,然后逐字节比对。**比对脚本须随证据包提交**,以便复现。
     > **路径无关复核(必须同时做)**:按路径比对有个洞 —— 上游文件在 looplite 换了路径就会落进「not_in_upstream」而漏检。因此验收 5 另做一遍**内容比对**:取上游基准 revision 的全部 4077 个 blob,逐个在 looplite 全树里找字节相同项。脚本 `tasks/evidence/content_check.py`(逐字相同 / 注释空白等同 / 二进制相同 三类分列)与 `tasks/evidence/content_match.py --mode history`(同一套比对作用在历史对象集上,供 A4 验收第 1 条用)。A0 末实测:上游 4077 个 blob 与全树 122 个文件逐内容比对,**逐字相同 0、实质等同 0、二进制相同 0**。
  6. **许可声明按 D33 处置(Owner 裁决:全删)**:`licenses/LoopForge-LICENSE` **删除**,`licenses/` 目录随之消失;根 `LICENSE` 保留不动;README 与 README.zh-CN 的 License 段改写为准确表述(说明自有代码按 Apache-2.0、由 LoopForge 派生且已重写、当前树无上游代码、MIT 声明不再随附,并指向 THIRD_PARTY_NOTICES.md 与 CHANGELOG.md);`THIRD_PARTY_NOTICES.md` 派生段同步改写(删掉「MIT 声明保留在 licenses/LoopForge-LICENSE」,改为说明派生关系 + 已重写 + 无上游代码留存,并如实标注上游导入仍在 git 历史、剔除由 A4 负责),同时删掉指向树内不存在的 `local/.codebuddy|.claude|.codex|.cursor/skills/...` 的 Superpowers 条目,其余**实际存在**的第三方条目保留;A0 删除 `web/monaco`、`web/vscode-web`、`web/vendor` 时其随件许可声明一并清理,但最终树保留的 vendored 第三方件其 LICENSE 必须随件保留。
  7. 证据包如实标注「上游代码仍存在于公开历史,尚未清除」(历史重写见 Task A4,排在 A3 之后)。
  8. **保留闭包自洽(可判)**:对每个保留包,列出它的**直接内部依赖**,并逐个标注该依赖**是否也在保留清单内**;任何指向清单外的依赖 = 验收失败(除非该依赖在同一次 A0 中被重写或删除)。基线(A0 前实测,留作对照):
     | 保留包 | 直接内部依赖 | 是否在保留清单内 |
     |---|---|---|
     | internal/apperr | 无 | — |
     | internal/config | 无 | — |
     | internal/credcrypt | 无 | — |
     | internal/cronexpr | 无 | — |
     | internal/fslock | 无 | — |
     | internal/authsession | internal/domain | ✅ |
     | internal/preview | internal/domain(非测试)、internal/repo(仅测试)、internal/testutil(仅测试)、web/previewui | ✅/✅/✅;❌ web/previewui **本卡改为删除**,故 picker.go、repository_build.go 一并删除即闭合 |
     | internal/mcpclient | 无 | — |
     | internal/mcpserver | internal/application、docs/api | ✅/✅ |
     | internal/application | 无(只留骨架类型) | — |
     | internal/testutil | 无 | — |
     | internal/repo | internal/domain、internal/credcrypt、internal/apperr、**internal/gitwork** | ✅/✅/✅;❌ internal/gitwork **本卡删除** —— 实测 gitwork 只被 repo 内 analytics.go、git_https_hosts.go、git_ssh_credentials.go、ssh_host_trust.go 四个文件 import,这四个文件随依赖一并删除即闭合 |
     | internal/domain | internal/config | ✅(config 保留);引用 config.GongfengHost 的 domain/project.go 随项目删除即闭合 |
     | internal/httpapi(骨架) | internal/repo、internal/application、docs/api、internal/authsession | ✅ |
     | cmd/looplite | internal/httpapi、internal/config、internal/repo、internal/authsession | ✅ |
     | cmd/looplite-mcp | internal/mcpserver | ✅ |
     | docs/api | 无 | — |
  规模:XL

  > **A0 执行结果(2026-12-05,commit `eaa19cf`)**:8 条验收逐条通过,证据包 `tasks/evidence/A0-evidence.md`。
  > 上游逐字相同 **0**、忽略改名后实质等同 **0**(checked=97);`go build`/`go vet`/`go test` 全绿;
  > 树从 GO 1529 文件/328097 行 + 前端 680 文件/349994 行 缩到 GO 82 文件/13566 行 + 前端 7 文件/663 行。
  > 与本表基线相比的三处收口:`web/previewui` 已删(不再有依赖边)、`internal/gitwork` 已删、
  > `internal/httpapi` 骨架的实际依赖收敛为 `docs/api`/`internal/apperr`/`internal/preview`/`internal/repo`/`web`。
  > 保留但当前无 importer 的三个包(`internal/cronexpr`、`internal/fslock`、`internal/mcpclient`)的理由与最小保留形态见证据包第 9 节,待监督复核。
  > 尚未清除:**上游代码仍在公开历史**(`07bab9c`),A4 处理。

### Phase A1:骨架自洽

- [x] **Task A1: 骨架自洽** —— commit `9f55165`
  migrations 装配 + SQLite 落地 + config/authsession/credcrypt/fslock/apperr/cronexpr 接通,启动能起来、登录能进。
  - **migrations 装配**:`migrations/001_baseline.sql` + `migrations/migrations.go` 落成可执行且幂等的装配流程(`-migrate` 旗标);连跑两次实测:第一次 `applied [1]`,第二次 `nothing to apply`。代码只做连接 + gorm AutoMigrate 增量 DDL,不在启动路径上跑迁移。
  - **SQLite 落地**:`internal/repo` 建出 13 张表,覆盖规格一的工单模型(WorkOrder / AcceptanceItem / WorkOrderResource / WorkOrderOutput / WorkOrderReview / NodeSnapshot / RemainingGate)。
  - **config 收敛(单进程拓扑)**:role 概念删除(`LoadEndpoints` → `ListenAddr`),5 个 0 消费者字段(ControlURL/ControlToken/WorkerFallbackURL/AgentToolGateway/CollectorBase)全删,worker 分支连同其测试一并删除。
  - **auth 接通**:`POST /api/auth/password` 按 `web/login.js` 现有契约实现(200 + Set-Cookie;失败 401/403+code/429/400;同源校验;英文服务端文案)。`internal/authsession` 接通未重写。
  - **fslock 接通**:锁 SQLite 数据文件(`<db>.lock`);服务进程持锁到结束,`-migrate` 等锁空闲再跑;MySQL/内存库为 no-op。
  - **credcrypt 接通**:`SetUserCredential`/`UserCredential`/`CheckUserCredential` 落到 `local_accounts.credential_sealed`。
  - **apperr / cronexpr 接通**:apperr 加 `Unauthorized`/`TooManyRequests`,错误响应统一走 `respond.go`;cronexpr 接到 `ScheduleRulesRepo`。
  - **`internal/repo` 补测试文件**:`repo_test.go` 6 个测试(OpenTest 可用 / 表结构符合工单模型 / CAS 并发单领 / 工单集合读写 / 定时规则解析 / 凭据封装校验)。
  **验收**:单二进制在 Windows 真机启动,空态正常;`go build ./...` 与 `go vet ./...` 绿;真机走通成功登录(200 + Set-Cookie)与失败登录(401)。**证据包:`tasks/evidence/A1-evidence.md`。**
  规模:M

### Phase A2:三域重建

- [x] **Task A2: 三域重建(把原 A3/A4/A5/A6/A7 合并为一次连续实现)** —— commits `18eccd1`(工单域)/`1c07b70`(流程域)/`e36e77b`(资源仓库)/`945c4af`(出口)/`e951eb7`(D19)/`0f06fa7`(D8)/`5b94a8c`(零消费方清除),证据包 `tasks/evidence/A2-evidence.md`
  - **流程域** internal/workflow:模板/节点/边/条件/关口/模板版本/`NextStatus` 状态机/`ClassifyRisk` 规则引擎 —— 落地:`status.go` 状态机纯函数、`template.go` 模板校验(15 拒收例)/EntryNode/Route/BuildNodeSnapshot/RemainingGates/FlowAcceptance、`FlowTemplatesRepo` 发布=新增版本/单一 current/旧版本可读;**`ClassifyRisk` 按 D28 归 A3**(与 llm 同卡),A2 不含
  - **工单域** WorkOrder + 协同七件套 + CAS 认领(规格一、规格二)—— 落地:协同面 4 新表(comments/events/acceptance_results/watchers,migrations/002)+ outputs 表(A1 已有);`TransitionWorkOrder`(NextStatus 判定 + CAS + 事件同事务)、`HandoffWorkOrder`、`ClaimWorkOrder` 事务化补 claim 事件
  - **资源仓库** 三类资源 + 版本化 + 领单快照(规格三)—— 落地:`ResourcesRepo` 与模板同一套版本语义;`ResolveCurrentVersion` 即 BuildNodeSnapshot 的解析器;领单锁定资源版本;migrations/005 建表、006 种子四条
  - **模板库六条**(A7 全文:三条交付 + 开发/测试/缺陷修改三类;节点级验收条件进工单 Acceptance[];缺陷链路指回关系字段)—— 落地:migrations/004 六条全新中文模板,各终于恰好一个人工关口节点;migrations 测试断言六条全部可校验
  - **出口** MCP 工具 + CLI + HTTP 按规格五 —— 落地:操作目录 7 条经 MCP tools/list 逐一发布;httpapi 三个新 handler + requireCaller/requireHuman;CLI `looplite login/tasks/resources` 纯标准库;OpenAPI 契约 18 条路由;HTTP 端到端测试走通全环
  - **定时生成工单**(D19)—— 落地:规则补 projectId/acceptance,next_run 落库;门口校验;`FireDueScheduleRules` 到点生成 open 工单(at-most-once 条件更新),坏规则跳过该次仍推进;cmd/looplite 30s ticker
  - **前端重做**(D8):工单板/需求池/资源仓库/人工关口 —— 落地:无构建 SPA(web/app.js + app.css,按 design.md 约定全新实现,零上游字节)+ API 令牌页(令牌端点的唯一 UI 消费方);真机浏览器验证走通,console 零报错
  - **`internal/mcpclient` 薄复核(D14)**:CallTool/CallToolContext/CallToolStructuredContext 与 toolOutcome 已删(平台从不调用远端工具,调用面零消费方);连接/握手/ListTools 保留,探测 = 带 10s 超时的 ListTools 往返,仅对带 url 的 mcp_server 定义(stdio 只交付不探测);探测结果随版本落库
  - **资源类型必须有真实消费方(D16/D14)**:`ResourceVersion` 经发布/目录/钉版本读取消费;`ResourceRef` 经模板节点声明 → 领单快照解析消费;`MCPProbeResult` 经发布探测落库消费
  **验收**:规格五接口全通(HTTP 端到端测试 + 真机走单);A7 三类模板各建一工单走完(真机:generic-product-delivery/dev-flow/test-flow 各领活→逐条自评→浏览器人工逐条判定→完成,`claim_work_order` 的 `nodeSnapshot.acceptance` 非空且与模板节点声明一致);CAS 并发认领单领(HTTP 测试:第二认领 409);定时生成一条并被领走(repo 测试:到点生成→推进→领走拿快照;走完到 done 由 HTTP 全环测试覆盖)。
  **验收(第一条)**:MCP 工具清单**非空**,且 `tools/list` 返回的工具与实际注册的工具**逐一一致**——`TestToolCatalogMatchesThePublishedOperations` 断言数量相等 + 逐名在场 + inputSchema 在场 + 未注册名报错。
  规模:XL

### Phase A3:自优化闭环

- [x] **Task A3: 流程自优化闭环(接入大模型;低风险自动生效 + 高风险人工确认)**——证据包 `tasks/evidence/A3-evidence.md`(2026-12-05)
  按 A8 全文执行。核心:`internal/llm` 最小客户端(仅两用途)、`ClassifyRisk(old,new)` 纯函数规则引擎(低风险白名单 4 条 / 高风险 5 条)、`workflow_template_proposals` 留痕(状态区分「自动生效」与「人工确认」,记判定规则命中项)、配套硬约束(样本门槛 20 单中至少 15 个完整 / 观察期 10 单或 14 天取先到 + 劣化自动回滚 / 每模板每 7 天 1 次 / 留痕)、劣化判定(节点耗时中位数 +30% 且样本 ≥8 / 退回率 +10pp / 验收不通过率 +10pp)、离线评估闸门、指标底座走工单事件(D25)。
  **验收(可判,四条)**:①低风险改动 → 规则判定为低风险 → 自动生效 → 新版本 → 新工单领到新版本;②高风险改动 → 规则判定为高风险 → 未确认不得生效,人工确认后才生效;③自动生效后劣化 → 自动回滚到上一版本,回滚记录可查;④`ClassifyRisk` 纯函数单测覆盖 5 类高风险 + 4 类低风险(共 9 条规则),单测不依赖 llm 包。
  规模:L

### Task A4:剔除上游代码历史,重写 git 历史

**位置约束**:排在 A3 之后、A0/A1/A2/A3 全部完成之后执行。原因见「git 历史」节:先重写历史再做大删,A0 的删除提交会把被删的上游文件重新写进新历史。

**方法**:`git filter-repo`,不用「另起干净仓库」(会丢掉 `07bab9c` 之后的 10 个自有 commit)。filter-repo 的输入是路径规则,因此落地做法为:把 `07bab9c` 的完整文件清单作为剔除集写入规则(该清单由 `git show 07bab9c --numstat --format=""` 导出,3046 条),再对自有 commit 里修改过的 651 个文件逐条判定 —— 若该文件在最终树中仍存在且内容为重写版本,则保留其最终版本;若最终树已无此文件,则其历史版本一并剔除。

**执行内容**:
1. 安装 git-filter-repo(`pip install git-filter-repo`,确认 `git filter-repo --version` 可用;装不上则报告,不许用其他工具硬凑)。
2. **先在本地副本演练**一次(复制仓库到临时目录),演练结果报核通过后,再在真实仓库执行。不可逆操作不得在真实仓库首试。
3. 演练核对:剔除后历史中不再含上游导入文件;自有 commit 全部保留;最终树文件集合与 A3 结束时的树一致(剔除历史不应改变当前工作树内容)。
4. 演练通过后,在真实仓库执行剔除,并强推覆盖远程。
5. 强推前先在远程留一个备份标记(如创建 tag 或分支 `backup-pre-rewrite` 指向当前 tip),确认新历史可用后再删除该备份标记。

**验收(可判)**:
1. `git log --all --oneline` 的历史中不再有 `07bab9c` 的上游文件内容;用 `git rev-list --all --objects` 或逐对象检查确认上游导入文件不在任何历史 commit 中。
   > **判读说明**:历史剔除的核对若用逐字节比对,同样须**先规范化行尾符**(上游 CRLF、looplite LF)并还原 `looplite`→`agentflow`、`LOOPLITE_`→`AGENTFLOW_` 两类改名,否则会误判上游文件仍在历史中。比对脚本与 A0 验收第 5 条同一份,随证据包提交。
   > **路径无关复核(A4 同样必须做)**:A4 的判读对象是**历史对象集**,路径无关比对更可靠 —— 上游文件在 looplite 换过路径,按路径查会漏。取上游基准 revision 的全部 4077 个 blob,逐个在 `git rev-list --objects --all` 的对象集里找字节相同项。脚本 `tasks/evidence/content_match.py --mode history`(与 A0 验收第 5 条的 `content_check.py` 同一套比对逻辑,作用对象从工作树换成历史对象集)。判定:逐字相同 0、规范化后相同 0。
2. 10 个自有 commit 仍在历史中,commit message 与改动统计与剔除前一致(基线:10 个 commit,净 +5888 / −34181)。
3. `git ls-remote --heads origin` 显示强推已生效,远程 tip 与本地一致。
4. 当前工作树内容与剔除前完全一致(`git status` 干净、`git diff` 为空、文件数与行数与 A3 结束时实测相同)。
5. 证据包附:剔除规则文件、演练结果、剔除前后历史对象数对比、强推前后 origin tip。
6. 如实标注 GitHub 侧旧对象与旧引用不会因强推立即物理清除(需等 GC 或联系支持),不宣称「已彻底清除」。

**纪律**:演练中发现剔除规则会误删自有 commit 或改变最终树内容时,**停下报告**,不自行放宽规则。
规模:M

**执行结果(2026-12-05,监督核准收卡)**:两轮演练(一轮路径法、二轮 blob 定向清洗)均报核通过后动真仓。单次合并改写(路径剔除 2987 条 + 91 个 blob 墓碑清洗),改写 tip `4fb4d16`,证据提交 `3a4e29e`(恰 5 文件)。实测:三类残数 **0/0/0**;`HEAD^{tree}` = `9fb3c8321b37602bb0cc6841b7d69dbbdef84c73`(与剔除前逐文件一致);提交 40 = Initial + import + 38 自有(subject 逐条一致,唯一例外为 filter-repo 内建短哈希重映射);对象数 4810→615;强推已生效,远端 tip 与本地一致。**终版剔除规则与本卡字面清单有一处必要偏离**:卡面「3046 条 `07bab9c` 清单」不足(漏 Initial commit 自身文件与 Initial→import 间内容未变的上游路径),终版改用「全历史路径并集 3168 ∖ 最终树 181 = 2987」,理由与实测见证据包第 2 节。旧基线「10 个自有 commit,+5888/−34181」系 A0 期快照,作废,此后以 38 自有为准。备份标记 `backup-pre-rewrite` 打在旧史 `100024d` 并先推远端,**按监督裁决保留至 Checkpoint A 通过后再删(远端+本地),删后补记**。证据包 `tasks/evidence/A4-evidence.md`。

### Checkpoint A

- [x] **Checkpoint A**:①外部 agent 经 MCP/CLI 领活 → 回写 → 人工关口 → 完成,链路闭环(至少一种真实 agent 验证);②工单字段完整性(需求 + 逐条验收 + 流程模板 + 锁版本资源 + 逐条自评);③多流程各一条(至少两个不同流程模板各走一遍);④定时生成一条(非人工创建,被 agent 领走完成) —— **有保留通过(2026-12-05,监督独立复验)**:卡面四条全部成立(监督自建环境与账号从头复走一遍,不采信走查包);唯一保留项是构建回归(`tasks/evidence/a4/` 两个 helper 同目录同包致 `main redeclared`),已修(各挪独立子目录,内容零改动)并实测 `go build/vet/test ./...` 三绿,监督复跑后收官。走查同时抓到并修复一个出口级缺陷:`internal/mcpserver/schema.go` 只给 POST/PUT 挂请求体 schema,PATCH 落分支外 → `update_work_order` 在 MCP 出口被整体拒绝(代理回写环断头),修复 + 钉子测试 `fdc2c74`。证据包 `tasks/evidence/checkpoint-A-walk.md`。

### Task A-CI

- [x] **Task A-CI**:Owner 裁决「MySQL 验证放 GitHub Actions,不是降级 SQLite-only,D3 不动」;路线选**甲=脚本分方言**(已报监督,msg_c4c9b1dae945) —— 理由:两套 DDL 拼写无公共子集(MySQL 8 无 `CREATE INDEX IF NOT EXISTS`,SQLite 不能在 `CREATE TABLE` 里带命名索引),中立脚本只是把差异挪进代码生成器,且与「代码不做迁移、基线一律写 SQL 脚本」的仓库规则冲突;分方言的代价(两份脚本会漂)由机器看:`migrations/parity_test.go` 每次 `go test ./...` 比三层(方言↔方言、脚本↔服务自建 schema、种子↔种子),CI 再比两个活库。
  - 交付:`migrations/sqlite/`(7 个,原样搬迁)+ `migrations/mysql/`(7 个,新写);运行器分方言;`internal/httpapi/chain_e2e_test.go`(真 HTTP 真库全链,含 token 打人工关口 → 403 断言);`.github/ci/chain.sh`(出厂二进制 + curl 同一条链);`.github/workflows/ci.yml`(sqlite / mysql / compare 三 job,`mysql:8` service container,`go-version-file: go.mod`);`migrations/live_parity_test.go`(活库 schema 对比);`migrations/README.md` 方言说明改写。
  - 改过的既有件(已记证据包):`migrations/sqlite/001_baseline.sql` 补 `idx_schedule_rules_due`(模型声明、脚本漏写;001 从未在任何真实环境执行过,属未发布脚本的原位修订);`internal/repo/models.go` 三处复合索引补 `priority:1`(gorm 按 priority 排序,未写 priority 的列默认 10 → 生成成反序列,与脚本正序不符)。
  - 验收:**已过(2026-12-05,CI run `47507340194` 全绿**:`https://github.com/jiangfire/looplite/actions/runs/47507340194`)——sqlite / mysql / compare 三 job 全绿;MySQL 上七个脚本一次跑通且幂等复跑「nothing to apply」;全链在两库留下逐字相同的状态(done / 版本 6 / 事件 claim,start,submit,approve / 验收判定 2 / 产出 1 / 关口 approved);两个活库 schema 可比,服务自建 schema 与脚本 schema 一致;workflow 内无真实凭据。
  - 越界一处(已报备):首跑红在一个与本卡无关的既有测试抖动(`internal/preview` 上传竞态,本地 `-count=500 -cpu=1` 可复现),只放宽测试断言承认两种合法拒绝,生产代码零改动,证据包第 10 节。

## Risks and Mitigations

| 风险 | 影响 | 缓解 |
|---|---|---|
| 大删时误删骨架必需件(preview/config/credcrypt/mcpclient) | 高 | 保留清单在 A0 **按符号**明确列出;preview 路线已裁决为甲(见「preview 路线裁决」节);A0 结束 build/vet 绿是硬门槛;保留闭包不闭合按验收第 8 条判失败,不自行放宽 |
| 大删后重建工作量超出预期 | 高 | A2 三域合并为一次连续实现,减少中间态;A0 期间不追逐包绿,只在末尾保证绿 |
| 删过头:agent 侧需要的「配置/技能/MCP 定义」也被删 | 高 | 规格五接口契约已先落盘;A0 的保留清单含资源仓库三类资源与版本模型 |
| 自优化把流程改坏(模型建议降级把关) | 高 | 风险判定用规则引擎非模型自评(D28);白名单外一律高风险;配套样本门槛/观察期回滚/频率上限/留痕(D29) |
| 规则引擎漏判高风险 | 高 | 判定输入是结构化 diff 而非自由文本;五类高风险逐条列明并各有单测;不确定时一律归高风险 |
| A3 的 LLM 通道被当成执行能力复活 | 中 | `internal/llm` 仅两个用途;禁止复用 runtime 的 provider/协议层/沙箱 |
| 现有 186 个测试失败混淆回归判断 | 中 | A0 后测试套件随骨架重写;以「能编译 + 关键路径有测试」为基线 |

## Open Questions

1. 工单产出是否要支持「上传文件到 looplite」而非仅链接?(当前按仅链接 + preview 预览设计)
2. 人工关口的逐条判定,是否允许 agent 侧只读回看人的驳回意见?(当前:可读,经评论串)
3. 定时规则是否需要限制同一模板的生成速率(防刷工单)?(当前:不限)
4. A3 的 LLM 走哪个 provider 与端点?(当前:`internal/llm` 抽象 provider/baseURL/model,凭据走 credcrypt,具体 provider 待定)

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
```
