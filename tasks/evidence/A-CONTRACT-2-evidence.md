# A-CONTRACT-2 证据包：非 id 字符串的契约上限

> 本卡消掉 A-CONTRACT 卡 §2.6 记下的那批未修差异：调用方给的非 id 字符串落
> 在有宽度的列上，SQLite 收下、MySQL 拒（500 + 厂商原文）——**同一个请求
> 在两个库上结果不同**。骨架复用 A-CONTRACT（契约补 maxLength + 入口拒 +
> 模板关口 + 门），范围从 id 换成非 id 字符串。每步一报。
>
> 步骤一核验通过（监督 msg_87c50f2167e6 前序核验，清单采信、两处裁决）；
> 步骤二核验通过（同消息：逐行 diff、两个自做变异、跨库门在留的 MySQL 上
> 复跑 PASS 0.07s、CI run 47609860058 非 SKIP 确认）。

## 1. 清单推导（步骤一：零改码）

**方法**：不抄 A-CONTRACT §2.6 的清单，从 MySQL 脚本的全部 **45 个 varchar
列**（逐表枚举）出发，每一列反推写入路径（httpapi body 结构体 → 契约组件 →
repo 写点），按四类分。推导比原清单**多找出 5 处、改判 1 处**——这正是
「推导不抄清单」要的效果。

### 1.1 第一类：调用方直给（契约 maxLength + 入口拒）

| # | 契约字段 | 落库列（宽） | 入口 | §2.6 有没有 |
|---|---|---|---|---|
| 1 | `create_work_order.projectId` | `work_orders.project_id`(128) | create | 有 |
| 2 | `create_work_order.title` + `update_work_order.title` | `work_orders.title`(255) | create + patch 无 action 的 edit | 有 |
| 3 | `AcceptanceItem.title`（组件级，create/patch 共用） | `work_order_acceptance.title`(255) | create + edit + act acceptance | 有 |
| 4 | `WorkOrderOutput.kind`（组件级，两路共用；**自由字符串非枚举**） | `work_order_outputs.kind`(32) | act output + POST /outputs | 有 |
| 5 | `WorkOrderOutput.title`（组件级） | `work_order_outputs.title`(255) | 同上 | 有 |
| 6 | `WorkOrderOutput.url`（组件级） | `work_order_outputs.url`(1024) | 同上 | 有 |
| 7 | `mint_token.name` | `api_tokens.name`(128) | POST /auth/tokens | 有 |
| 8 | **`claim_work_order.claimant`** | `work_orders.claimed_by`(128) **+** `work_order_events.actor`(128)（claim 与 handoff 事件写同值两列） | POST /claim（含人改派） | **没有——新找出**。claim handler 只查「替别人认领须是人」（work_orders.go:191-197），不查长度；人拿任意长字符串，SQLite 收下、MySQL 写 claimed_by 时 1406→500 |

### 1.2 第二类：模板内容携带（ValidateTemplate 关口，不造契约参数）

| # | 模板字段 | 落库列（宽） | 什么时候写 |
|---|---|---|---|
| 1 | `def.ID` | `flow_template_versions.template_id`(128) | 发布（五路径共用关口） |
| 2 | `def.Name` | `flow_template_versions.name`(255) | 发布 |
| 3 | `node.Name` | `work_order_node_snapshots.name`(255)（repo/workorders.go:349） | claim 快照 |
| 4 | `node.Acceptance[].title` | `work_order_acceptance.title`(255)（与 1.1 #3 同列；经 FlowAcceptance 并入工单验收，template.go:354） | 建单（带模板时） |
| 5 | `node.RequiredResources[].id` | `work_order_resources.resource_id`(128) | claim 绑定 |
| 6 | `def.Preview` 的 kind | `work_order_previews.kind`(32) | 上传（BeginUpload） |
| 7 | `def.Preview` 的 sourcePath | `work_order_previews.source_path`(1024) | 上传 |
| 8 | `def.Preview` 的 indexFile | `work_order_previews.entry_file`(512) | 上传 |

#6/#7/#8 是监督的裁决 (a)：收进来，与前面同形状（建单、claim 都成功，到
上传那步 MySQL 炸 500）；量的是**落库访问器的返回值**（`KindOrStatic()` /
`SourceOrDefault()` / `Index()`），不是原始字段——量落库值才是消差异，量
原字段会漏 normalize 后的形变（监督步骤二核验确认这个细节）。

**顺带核过不用管的**：`node.Type` 与 `RequiredResources[].Type` 是枚举且
ValidateTemplate 已 switch 校验；`node_id`/`flow_node_id` 上张卡已收；gate
的 id/name 落 longtext（gates 列），无列宽问题。

### 1.3 第三类：调用方不可达（不设，推导产出，保留原样）

| 列组 | 不可达的证据 |
|---|---|
| `schedule_rules` 全表：name(255) cron(128) project_id(128) flow_template_id(128) title(255) | `PutScheduleRule` 在 repo 外零调用方（grep 全树）；server.go 路由无 schedule；`application.PublicOperations()` 七条无 schedule；CLI 只有 login/tasks/resources（cli.go:47-52），scheduler 只读 |
| `users` 全表：login_name(128) chinese_name(128) dept_name(128) platform_role(32) disabled_by(128) | `PutUser`/`SetUserDisabled`/`SetUserPlatformRole` 运行时零调用方（只有测试种子）；账户带外预置。login_name 的入口已有 maxLoginName=64（auth_password.go:31），64 ≤ 128 ✓ 不重复造；**POST /auth/password 不在契约里**，没有「契约写 64 还是 128」的问题——没处可写，上限只在入口行为里（监督采信这个记录方式） |
| 预览网关面：`work_order_previews.backend_url`(1024) `preview_sessions.backend_url`(1024) | 来自浏览器会话请求（preview gateway），不在操作目录与契约 |
| 平台铸：`api_tokens.prefix`(24)=plaintext[:12]；preview 的 storage_key/sha256/content_sha256/upload_token_hash | 算法定死 |

登录名承载列（author/actor/reviewer/watcher/proposed_by/decided_by/
published_by）的值都来自已过 64 上限认证的身份，全部 ≤128 ✓，不需要新校验
——`claimed_by` 例外（claimant 是自由字符串），见 1.1 #8。

**comments 的落库字段核过**：`work_order_comments` 四个 varchar——id(64
平台铸)、work_order_id(64)、author(128=登录名 bounded)、author_kind(32
枚举)；body 与 mentions 是 longtext。**没有漏网的宽列。**

### 1.4 第四类：平台铸枚举与 longtext（不在范围）

枚举列全部由代码常量或 switch 校验兜住：`status`/`type`/`author_kind`/
`judge`/`verdict`/`decision`/`events.type`/`proposals.status`/
`status_reason`(64，四个常量最长 19)。`publish_resource.type` 在 repo 门口
枚举校验——契约已有 enum，无需 maxLength。longtext 一律不碰：
requirement、body/comment、note、mentions、detail、instruction、
new_definition、payload、content、gates/remaining_gates、
related_work_order_ids。

### 1.5 改判：提案 templateId（监督裁决 (b)：认）

A-CONTRACT §2.6 列了 `workflow_template_proposals.template_id`(128)，推导
改判为**不可达差异**：createProposal 先 `FlowTemplate(templateID)`，找不到
就 404（flow_proposals.go:44-46）；提案行写的 template_id 就是刚匹配到的
那个模板的 id——它已经在 `flow_template_versions.template_id`(128) 里，
必然 ≤128。超长的 templateId 两库**都是 404**，写路径到不了。给不可达状态
写码违反纪律，不设。

本卡落地后传递封闭成为**显式**（裁决 (b) 补的这句）：提案 template_id ≤
`flow_template_versions.template_id` ≤ `def.ID` 上限，链条每一环有门
（提案创建有 404 前置、发布有 ValidateTemplate）。

## 2. 落码（步骤二，提交 15674c4）

### 2.1 契约（docs/api/openapi.yaml，总 16 处 maxLength = 旧 7 + 新 9）

| 契约字段 | maxLength | 落库的列 | 列宽 |
|---|---|---|---|
| `create_work_order.projectId` | 128 | `work_orders.project_id` | 128 |
| `create_work_order.title` | 255 | `work_orders.title` | 255 |
| `update_work_order.title` | 255 | `work_orders.title` | 255 |
| `claim_work_order.claimant` | 128 | `work_orders.claimed_by` | 128 |
| `mint_token.name` | 128 | `api_tokens.name` | 128 |
| `AcceptanceItem.title`（组件） | 255 | `work_order_acceptance.title` | 255 |
| `WorkOrderOutput.kind`（组件） | 32 | `work_order_outputs.kind` | 32 |
| `WorkOrderOutput.title`（组件） | 255 | `work_order_outputs.title` | 255 |
| `WorkOrderOutput.url`（组件） | 1024 | `work_order_outputs.url` | 1024 |

逐列宽，不统一成一个值。

### 2.2 入口拒（复用 refuseTooLongID，语义一个字未动）

| 落点 | 拒什么 |
|---|---|
| create | projectId、title（并入原拒绝链），acceptance 的 id 与 title |
| edit | title（**空 title 不量**——负例测试在门里）、acceptance 的 id 与 title |
| act output + POST /outputs | 新 helper `refuseTooLongOutputs`（kind/title/url 逐项） |
| claim | claimant（非空才量；空串落调用方登录名，认证侧已 ≤64） |
| mint token | name（TrimSpace 后量，与落库一致） |

`refuseTooLongAcceptance` 从只查 id 扩展到 id + title；新增
`refuseTooLongOutputs`。报文照旧 400 + 调用方字段名 + 上限 + 实测长度，
**不截断**。常量按监督裁决分开：`ClaimantWidth` 与 `TokenNameWidth` 各 128，
注释写明各自落哪列——收紧一个不得连带另一个。

### 2.3 ValidateTemplate（模板携带的全部八项）

def.ID(128)、def.Name(255)、node.Name(255)、节点验收 title(255)、
RequiredResources[].id(128)、预览契约三项 kind(32)/sourcePath(1024)/
indexFile(512)。五个写路径调用点共用（发布/提案裁决/自动生效/提案创建），
一处拒住全部发布路径。

### 2.4 MCP 侧（不改码，门重跑确认）

两个出口仍落回同一层 handler（上张卡已证）。本卡新增的门：
- `TestTheMCPExitRefusesTheSameWay` 扩展：claim_work_order 的 claimant
  超长，HTTP 出口与 MCP 出口 `structuredContent.data` **逐字同体**。
- `TestTheMCPToolSchemaCarriesTheLimit` 扩展：submit(64)/claim(128)/
  update(255) 三个工具 schema 各带契约上限——契约新 maxLength 自动到达
  MCP 客户端（schema 从契约派生）。

### 2.5 门

| 门 | 位置 | 判什么 |
|---|---|---|
| 契约门 | `migrations/id_limits_test.go` | 表 7→**16 行**：契约 maxLength == 代码宽度，≤ 脚本列宽，≤ 行模型 size；契约没有别的 maxLength |
| 模板携带门 | 同上（**新增** `TestTheTemplateLimitsFitTheColumns`） | 表 **7 行**：模板关口 enforcing 的宽度 ≤ 脚本列宽、≤ 行模型 size——三向（代码↔脚本↔模型），没有契约参数 |
| 行为门 | `internal/httpapi/id_limits_test.go` | **21 例**拒（10 旧 + 11 新，字段名与上限在报文里）+ 恰好上限（64/128/项目 128/标题 255/产出 32+255+1024/令牌名字 128/claimant 128）一律收下 + 空标题负例 |
| 跨库门 | `internal/httpapi/id_limits_parity_test.go` | 新增**七条请求**（见 §3），两库同请求比状态码 + 拒答报文逐字 + 落库值 |

### 2.6 变异（六个，前四个执行方自做、后两个监督自做，全部当场还原）

| 变异 | 结果 |
|---|---|
| 删掉 claimant 的入口拒 | 行为门红：`--- FAIL: TestTheIDsThatDoNotFitAreRefused/the_claimant_of_a_claim` |
| 契约 projectId 128→512 | 契约门红：`the contract limits the field "create_work_order.projectId" to 512 characters, the platform enforces 128` |
| 脚本 `work_order_outputs.kind` varchar(32)→varchar(16) | 契约门红：`the column "work_order_outputs.kind" holds 16 characters, the contract limits the field "WorkOrderOutput.kind" to 32` |
| 脚本 `work_order_previews.entry_file` varchar(512)→varchar(64) | **模板门红**：`the column "work_order_previews.entry_file" holds 64 characters, the template gate enforces 512`（契约门不红——正确，两类门各管各的） |
| 监督：删 claimant 读取（恒空串） | 行为门红：the_claimant_of_a_claim + 一个连带子例 |
| 监督：`PreviewKindWidth` 32→320 | 模板门红：`TestTheTemplateLimitsFitTheColumns`（契约门不红——正确） |

**两类门各管各的，都闭环**：契约类四向门（A-CONTRACT 已验）+ 模板类三向门
（本卡验）——没有一处限长是「只有声明没有执行」或「只有执行没有声明」
（监督确认）。

### 2.7 行为变化不是回归（错误时点前移，不影响存量）

模板携带的限长清单变长了（上张卡已有 node_id/节点验收 id，本卡加 def.ID/
def.Name/node.Name/节点验收 title/资源 id/预览契约三项）——**模板发布被拒
的口子变多**，写法照 A-CONTRACT §2.7：

| | 以前 | 现在 |
|---|---|---|
| 模板携带 65 字符的节点名字（或超长的模板名/预览 sourcePath 等） | 发布成功，链路上炸（快照写列或上传时 MySQL 500 + 厂商原文；SQLite 静默收下） | 发布即拒（400，写明哪个节点/字段、几个字符、上限多少） |

**为什么不是回归**：

1. 前一种行为本来就不是能用的行为——SQLite 收下、MySQL 炸，这正是本系列
   卡要消掉的那条差异本身。
2. 上限拒的是本来就写不进列的值；SQLite 以前收的那次，是存了一个换库就
   丢的数据。
3. 没有收紧任何本来能走通的功能：合乎上限的模板（6 条种子模板最长 id
   25 字符、节点名字形如「需求澄清」、预览契约三项全在默认值）发布路径
   一字未改。
4. 校验只在**写**路径上（ValidateTemplate 的调用点全是发布/提案路径），
   读模板不校验；已发布的存量模板照旧可读、可引用、可起工单，**无存量
   受影响**。唯一会撞上的是存量里本来就带超长字段的模板——那一个在 MySQL
   上现在跑就已经会炸，本卡把它提前到发布那一刻并给出能看懂的原因：
   把一个已经坏掉的情况说清楚，不是新增一个坏掉的情况。

调用方直给的限长同理：超长的 projectId/标题/产出/claimant/令牌名字以前
SQLite 收下、MySQL 500，现在两库同一份 400——**没有一条路径会改写调用方
给的值**。

## 3. 两库实测（跨库门的七条新请求）

**`TestTheIDLimitsAreTheSameOnBothDatabases`**（一个测试同时连两个真库，
同一条请求各打一遍，逐字比）新增：

| 请求 | 期望 | 两库结果 |
|---|---|---|
| 令牌名字 129 字符 | 400 + 那份报文 | 两库逐字相同 |
| 令牌名字恰好 128 | 201 + 落库的名字 | 两库相同 |
| 建单 projectId 128 + 标题 255（恰上限） | 201 + 落库值 | 两库相同 |
| claimant 129 字符（人改派） | 400 + 那份报文 | 两库逐字相同 |
| claimant 恰好 128 | 200 + 落库的持有者 | 两库相同 |
| 产出 kind 33 字符 | 400 + 那份报文 | 两库逐字相同 |
| 产出 kind 32 + title 255 + url 1024（恰上限） | 200 + 落库值 | 两库相同 |

（工单 id 与版本号不比——带这一跑的时刻。原四条 id 请求照旧在门里。）

**怎么验的**：
- 本机真库：MySQL 8.0.43（端口 3399，同一实例重启）+ 全新 SQLite 库，
  门通过（`--- PASS: TestTheIDLimitsAreTheSameOnBothDatabases (0.10s)`）。
- 监督独立复跑：同一个实例 + 全新 SQLite 库，**PASS 0.07s**。
- CI：mysql job 那一步 **RUN + PASS 非 SKIP**
  （`--- PASS: TestTheIDLimitsAreTheSameOnBothDatabases (0.12s)`，run 47609860058）。
- 本机 `go build ./... && go vet ./... && go test ./...` 16 包全绿。

> 版本口径：本卡的实测 MySQL 是 **8.0.43**，与 8.0.43 实证一致；CI 的
> `mysql:8` 是**浮动标签**，指向的确切版本可能更高（8.4 系）——
> `STRICT_TRANS_TABLES` 与 `varchar` 的语义两版一致，CI 镜像的版本号本包
> 不替它断言。

## 4. 收口状态

- 步骤二提交 `15674c4`（契约 + 入口拒 + 模板关口 + 两个门 + 跨库门扩展）
  的 CI run **47609860058** 三 job 全绿；跨库门 RUN + PASS 非 SKIP。
- 步骤三提交 `1589655`（证据包 + 两处指针更新）的 CI run **47610289337**
  三 job 全绿（sqlite ✓ / mysql ✓ / compare ✓）。
- 指针更新照办：A-CONTRACT 证据包 §2.6 与 `migrations/dialect-notes.md` 的
  未修清单都改为指向本卡收口状态，两处互指；「不可达不设」的三类清单
  （1.3）是推导的产出，保留原样。
