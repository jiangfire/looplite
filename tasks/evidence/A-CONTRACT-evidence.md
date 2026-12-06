# A-CONTRACT 证据包：API 契约补长度上限

> 本卡消掉一条已记录在 `migrations/dialect-notes.md` 的方言差异：调用方给的
> id 在契约里没有限长，SQLite 的列无上限、MySQL 的 `varchar(64)` 拒收更长的
> 值——**同一个请求在两个库上结果不同**。本卡分三步：①错误形态实证；②契约
> 层定上限（openapi.yaml + httpapi + MCP 出口）；③回归门（两库同结果）。
> 每步一报。

## 1. 错误形态实证（步骤一，纯观测，零改码）

**环境**：本机真 MySQL 8.0.43（免安装 zip，`sql_mode` 实测
`ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION`
——与 CI 的 `mysql:8` 默认一致），端口 3399；SQLite 用平台自己的驱动。
两个库都由 `-migrate` 装上 [1..7]，账户用 committed 工具
`tasks/evidence/a4/walkseed` 建，驱动脚本 `shape.sh` 打的是**真 HTTP**
（真二进制、真登录、真 token、真状态机链）。

**现场**（本卡自己的驱动脚本与抓下来的报文都在这里，未进仓库）：
`C:\Users\yimo\AppData\Roaming\orca\chat-scratch\9c7a656efa19b630d294acca38a9ae87\a-contract\`
——`shape.sh`（步骤一的驱动）、`shape2.sh`（步骤二的驱动）、`env.sh`
（本次运行的一次性密钥：不是任何凭据）、`answers*/`（两库各自抓下来的
原始报文，一个文件一个请求）。

**同一个请求**：65 字符的 acceptance id（比 MySQL 列宽 64 多 1）。

| 步骤 | SQLite | MySQL 8.0.43 |
|---|---|---|
| POST /api/work-orders（65 字符 acceptance id） | **201**（收下并回显） | **500** |
| POST /api/work-orders/{id}/claim | 200 | —（建单已失败） |
| PATCH /api/work-orders/{id}（start） | 200 | — |
| POST /api/work-orders/{id}/submit（65 字符 acceptanceId） | **200**（收下） | — |

MySQL 侧的报文（原文）：

```json
{"error":"Error 1406 (22001): Data too long for column 'id' at row 1"}
```

**定性结论（把推断变成实证）**：

1. 两库行为是**「一个成功一个 500」**，不是「一个成功一个静默截断」——
   MySQL 8 的 `STRICT_TRANS_TABLES` 让超长写直接报错。
2. 500 来自**未分类的 store 错误**（`failErr` 的 default 分支 →
   `c.JSON(500, gin.H{"error": err.Error()})`），报文是**数据库厂商的原文**
   （`Error 1406 (22001): Data too long for column 'id' at row 1`）——
   调用方看到的是内部错误，不是「你的 id 太长」。
3. 报错列名 `'id'` 是 MySQL 的**列名**（`work_order_acceptance.id`），
   不是调用方给的字段名，调用方无从知道是哪个字段超了。
4. 平台代码**无缺陷**：MySQL 直接执行同一条 INSERT 也报同一错误码
   （实测：`ERROR 1406 (22001) at line 2: Data too long for column 'id' at row 1`）。
   平台如实报告了数据库的拒绝。
5. 覆盖的列（MySQL 侧 `varchar(64)`）：`work_order_acceptance.id`、
   `work_order_acceptance_results.acceptance_id`、
   `work_order_node_snapshots.node_id`、`work_orders.issue_id` /
   `parent_issue_id` / `source_work_order_id` / `flow_node_id`、
   `schedule_rules.id`、`work_order_previews.id`、`preview_sessions.id`、
   `resource_versions.resource_id`（128）、`work_orders.flow_template_id`（128）。

## 2. 契约层定上限（步骤二：改码）

### 2.1 原来是什么差异

差异的根因是**契约没写上限、API 入口不查**：步骤一 grep 实测
`docs/api/openapi.yaml` 全文 `maxLength` 出现 **0 次**；httpapi 入口也没有
任何长度判断，超长值一路进 store，由数据库裁决——于是同一个请求在
SQLite 上是 201、在 MySQL 上是 500 + 厂商原文（§1）。

### 2.2 现在是什么

**拒在哪一层（明写）**：**httpapi 的入口**——handler 拿到 body 之后、落库
之前。两个出口自动同拒，因为两个出口落回同一层 handler，**没有写第二套
校验**：

- HTTP 出口：直接打 httpapi 路由。
- MCP 出口：`internal/mcpserver/server.go` 的 `LocalInvoker.Invoke` 用
  `httptest.NewRequest` + `i.Handler.ServeHTTP` 打**同一个 handler**；
  `RemoteInvoker` 走网络打平台的 HTTP API。两条路都在 httpapi 入口撞上
  同一道门。

**契约补的上限**（`docs/api/openapi.yaml`，7 处 `maxLength`，逐列写清、
不统一成一个值）：

| 契约字段 | maxLength | 落库的列 | 列宽 |
|---|---|---|---|
| `AcceptanceItem.id`（create / patch 的 `acceptance[]`） | 64 | `work_order_acceptance.id` | 64 |
| `AcceptanceResult.acceptanceId`（patch / submit / review 的 `acceptanceResults[]`） | 64 | `work_order_acceptance_results.acceptance_id` | 64 |
| `create_work_order.issueId` | 64 | `work_orders.issue_id` | 64 |
| `create_work_order.parentIssueId` | 64 | `work_orders.parent_issue_id` | 64 |
| `create_work_order.sourceWorkOrderId` | 64 | `work_orders.source_work_order_id` | 64 |
| `create_work_order.flowTemplateId` | 128 | `work_orders.flow_template_id` | 128 |
| `publish_resource.id` | 128 | `resource_versions.resource_id` | 128 |

**API 拒的样子**：400 + 调用方写的字段名 + 上限（不是 500，不是数据库原文）：

```json
{"error":"acceptance[0].id is 65 characters long, the limit is 64",
 "field":"acceptance[0].id","length":65,"limit":64}
```

**平台绝不截断**：超长值被**拒**，没有任何一条路径会改写调用方给的 id——
静默截断更坏（调用方会拿着被改写的 id 继续用）。

**改动的落点**：

| 文件 | 做什么 |
|---|---|
| `internal/domain/id_limits.go`（新） | 四个宽度的常量（64/64/128/128），附落库的列名 |
| `internal/httpapi/id_limits.go`（新） | 入口的拒绝：字段名 + 上限 + 400 |
| `internal/httpapi/work_orders.go` | create / edit / write-back / submit / review 五个入口 |
| `internal/httpapi/resources.go` | publish 入口 |
| `internal/workflow/template.go` | 模板节点 id 与节点验收 id（见 2.3 的第 8 列） |
| `docs/api/openapi.yaml` | 契约的 7 处 `maxLength` |
| `migrations/id_limits_test.go`（新） | 契约 ↔ 代码 ↔ 列宽 的门 |

### 2.3 12 列的来源分类（监督裁决 msg_b22ab21b48ed 的落地）

| 列 | 来源 | 本卡限长 | 依据 |
|---|---|---|---|
| `work_order_acceptance.id` | 调用方给 | **是（64）** | 契约入参 `acceptance[].id` |
| `work_order_acceptance_results.acceptance_id` | 调用方给 | **是（64）** | 契约入参 `acceptanceResults[].acceptanceId` |
| `work_orders.issue_id` | 调用方给 | **是（64）** | 契约入参 `issueId` |
| `work_orders.parent_issue_id` | 调用方给 | **是（64）** | 契约入参 `parentIssueId` |
| `work_orders.source_work_order_id` | 调用方给 | **是（64）** | 契约入参 `sourceWorkOrderId` |
| `work_orders.flow_template_id` | 调用方给 | **是（128）** | 契约入参 `flowTemplateId` |
| `resource_versions.resource_id` | 调用方给 | **是（128）** | 契约入参 `publish_resource.id` |
| `work_order_node_snapshots.node_id` | 调用方给（**随模板来**） | **是（64，在模板发布时拒）** | 契约里没有节点 id 这个入参（模板定义在契约中是自由对象），按裁决「不造参数」；改在模板发布的**唯一关口** `workflow.ValidateTemplate` 拒——它被 `PublishFlowTemplate` / `DecideTemplateProposal` / `AutoEffectTemplateProposal` / 提案创建四处共用，一处拒住全部发布路径 |
| `schedule_rules.id` | 平台铸 | 否 | 契约没有这个入参，限长是另一回事 |
| `work_order_previews.id` | 平台铸 | 否 | 同上 |
| `preview_sessions.id` | 平台铸 | 否 | 同上 |
| `work_orders.flow_node_id` | 平台铸 | 否 | 同上（它取自模板的入口节点 id，而节点 id 已受 64 约束，值事实上也不会超） |

`work_orders.id` 也是平台铸的，不在本卡范围。

### 2.4 MCP 侧的报错形态（核过，不是默认透传）

1. **工具 schema 从契约派生**：`internal/mcpserver/schema.go` 的
   `requestBodySchema` 逐字取契约的 body schema（并解 `$ref`），所以契约的
   `maxLength` **到了 MCP 客户端**——`submit_work_order` 的 inputSchema 里
   `acceptanceResults[].acceptanceId` 带 `"maxLength": 64`
   （实测：`TestTheMCPToolSchemaCarriesTheLimit`）。
2. **但 MCP 侧不会在 schema 层拒**：`ValidateToolInput` → `validateValue`
   （schema.go:214）只查组合、类型、枚举、多余键，**不查 maxLength**。
   所以超长请求照常落到 handler，由 httpapi 入口拒——这正是「同一层」的
   意思，不是漏洞，也不需要写第二套。
3. **实测形态**（`TestTheMCPExitRefusesTheSameWay`）：同一个超长请求，
   HTTP 出口与 MCP 出口**逐字相同**：
   - HTTP：400 + `{"error":"acceptanceResults[0].acceptanceId is 65 characters long, the limit is 64", ...}`
   - MCP：`isError = true`、`structuredContent.status = 400`、
     `structuredContent.data` 与 HTTP 的 body **逐字相同**、
     `content[0].text` 是那份 body。

### 2.5 怎么验的

**门（都是机器判的）**：

| 门 | 位置 | 判什么 |
|---|---|---|
| 行为门 | `internal/httpapi/id_limits_test.go` | 10 条入口（7 个字段的各个落点）超长一律 400，字段名与上限在报文里；恰好等于上限（64 / 128）一律收下 |
| MCP 门 | 同上 | MCP 出口与 HTTP 出口同一份 body；工具 schema 带上限 |
| 契约门 | `migrations/id_limits_test.go` | 契约的 `maxLength` == 代码执行的宽度，且 <= 脚本声明的列宽、<= 行模型声明的 size；契约里没有别的 `maxLength` |

**变异（把门打红，证明门不是空跑）**：

| 变异 | 结果 |
|---|---|
| 删掉 httpapi create 里的拒绝 | 行为门红：超长 id 变 201/404（`want 400`） |
| 契约里的 `issueId` 改成 128 | 契约门红：`the contract limits the field "create_work_order.issueId" to 128 characters, the platform enforces 64` |
| 代码里的 `ReferenceIDWidth` 改成 128 | 契约门红：`the column "work_orders.issue_id" holds 64 characters, the contract limits the field ... to 128` |
| 脚本里 `work_orders.issue_id` 改成 `varchar(16)` | 契约门红：`the column "work_orders.issue_id" holds 16 characters, the contract limits the field "create_work_order.issueId" to 64`（**列的一侧被改窄也会红**——门盯的是契约、代码、列三方一致，不只是代码对不对） |

**本机真库实测**（`shape2.sh`，真二进制、真登录、真 token；MySQL 8.0.43
端口 3399 与 SQLite 各跑一遍）：

| 请求 | SQLite | MySQL 8.0.43 |
|---|---|---|
| POST /api/work-orders，acceptance id **65** 字符 | **400** `acceptance[0].id is 65 characters long, the limit is 64` | **400** 同一份报文 |
| POST /api/work-orders，acceptance id **恰好 64** 字符 | **201** | **201** |
| POST /api/resources，resource id **129** 字符 | **400** `id is 129 characters long, the limit is 128` | **400** 同一份报文 |

两库现在**同一个请求、同一个结果、同一份报文**。

> 版本口径：本卡的实测 MySQL 是 **8.0.43**，**与 8.0.43 实证一致**；CI 的
> `mysql:8` 是**浮动标签**，指向的确切版本可能更高（8.4 系）——`STRICT_TRANS_TABLES`
> 与 `varchar` 的语义两版一致，但 CI 镜像的版本号本包不替它断言。

### 2.6 未修（同类，但超出本卡裁决的范围，写明不装作已修）

> **收口更新（2026-12-06，A-CONTRACT-2 卡）**：下面这张清单里的非 id 字符串
> **已经收口**——清单的最终状态以
> `tasks/evidence/A-CONTRACT-2-evidence.md` 为准（该卡从数据流重新推导：
> 多找出 claimant 等 5 处、把本表的提案 template_id 改判为引用型不设；调用
> 方直给的补了契约 maxLength + 入口拒，模板携带的拒在 ValidateTemplate）。
> 两处清单互指，不各改各的。本表保留的是 A-CONTRACT 卡当时的推导记录。

同一条差异还有别的形状：**调用方给的非 id 字符串**落在有宽度的列上，本卡
**没有**限长，现状照旧（MySQL 拒 → 500 + 原文；SQLite 收下）：

| 列 | 列宽 | 调用方给的东西 |
|---|---|---|
| `work_orders.title` | 255 | 工单的标题 |
| `work_orders.project_id` | 128 | `projectId` |
| `work_order_acceptance.title` | 255 | `acceptance[].title` |
| `work_order_outputs.kind` / `title` / `url` | 32 / 255 / 1024 | `outputs[]` 的三项 |
| `work_order_resources.resource_id` | 128 | 模板节点要求的资源 id（随模板来） |
| `api_tokens.name` | 128 | 令牌的名字 |
| `workflow_template_proposals.template_id` | 128 | 提案指向的模板 id |
| `users.login_name` | 128 | 账号名 |

本卡只做监督裁决的那 8 列；上面这些**在本卡时点未修**（其中非 id 字符串
那批后来由 A-CONTRACT-2 卡收口，见本节开头的更新；口径与本卡相同：上限
要么拒要么不设，不设就是现状）。

### 2.7 行为变化不是回归（错误时点前移，不影响存量）

模板节点 id 超长这件事，本卡**改了行为**：以前发布**成功**、到了链路上
才在 MySQL 上炸成 500；现在**发布时就拒**（400）。这是**把错误提前**，
不是把功能收紧了——两件事要分开看：

| | 以前 | 现在 |
|---|---|---|
| 节点 id 65 字符的模板 | 发布成功（SQLite）/ 发布成功但库里炸（MySQL，500 + 厂商原文） | 发布即拒（两库同一份 400 报文，写明是哪个节点的 id、几个字符、上限多少） |
| 错误什么时候发生 | 链路上（工单跑到那个节点才炸） | 关口上（发布那一刻） |
| 调用方拿到的信息 | 内部错误，看不出是哪个 id 超了 | 自己写的字段名 + 上限 + 实测长度 |

**为什么不是回归**：

1. **前一种行为本来就不是能用的行为**。SQLite 上发布成功、MySQL 上炸，
   两条路给出两个结果——这正是本卡要消掉的那条差异本身。留下它不叫
   「保持现状」，叫「留着一处会炸的地方」。
2. **上限拒的是本来就写不进列的值**。65 字符的节点 id 落进 `varchar(64)`
   的列，MySQL 一定拒；平台以前替 SQLite 收了、替 MySQL 没拦住，收的那次
   是**存了一个换库就丢的数据**。
3. **没有收紧任何本来能走通的功能**。合乎上限的模板（节点 id ≤ 64、节点
   验收 id ≤ 64）发布路径一字未改，行为完全一样。
4. **存量不受影响**：
   - 6 条种子模板（`generic-product-delivery`、`generic-frontend-delivery`、
     `generic-backend-delivery`、`dev-flow`、`test-flow`、`defect-fix-flow`）
     的最长 id 是 25 字符（模板 id），节点 id 形如 `pd-clarify`、节点验收 id
     形如 `pd-c1`——全部远在 64 之内（实测 `migrations/mysql/004_seed_flow_templates.sql`）。
   - 已经**发布**的存量模板不受影响：校验只在**写**路径上（`PublishFlowTemplate`、
     `DecideTemplateProposal`、`AutoEffectTemplateProposal`、提案创建，
     见 §2.3 第 8 列），读模板不校验（`ValidateTemplate` 的调用点只有上列
     五处，全是写路径）。存量模板照旧可读、可引用、可起工单。
   - 唯一会撞上的是**存量模板里本来就带超长节点 id** 的情况——那一个模板
     在 MySQL 上现在跑就已经会炸（§1 实证过），只是炸在链路上；本卡把它
     提前到发布那一刻，并给出能看懂的原因。**这是把一个已经坏掉的情况
     说清楚，不是新增一个坏掉的情况。**

## 3. 回归门（步骤三：两库同结果）

### 3.1 门是什么

**`internal/httpapi/id_limits_parity_test.go`**
（`TestTheIDLimitsAreTheSameOnBothDatabases`）：门对着**两个真库**跑**同一
个请求**，比它们说的话——不是各跑一遍看是不是 400，是把两边的状态码与
**报文逐字**比。

- 通道：现成的 `LOOPLITE_PARITY_SQLITE_DSN` / `LOOPLITE_PARITY_MYSQL_DSN`
  （与 `migrations/live_parity_test.go` 同一对变量）。
- 没有这两个变量就跳过：测试不自己造库。
- 比的东西：状态码 + 两份拒答的报文（逐字）+ 落库的那个 id 的值。工单 id
  与版本号不比——它们带着这一跑的时刻。

**CI**：在 mysql job 里加了一步（`.github/workflows/ci.yml`），紧挨着
「the schema of the two databases is the same」那一步，用同一批 DSN：

```yaml
      - name: the id limits are the same on both databases
        run: |
          LOOPLITE_DB_DSN="$RUNNER_TEMP/parity.db" "$RUNNER_TEMP/looplite" -migrate
          LOOPLITE_PARITY_SQLITE_DSN="$RUNNER_TEMP/parity.db" \
            LOOPLITE_PARITY_MYSQL_DSN="$LOOPLITE_MYSQL_DSN" \
            go test ./internal/httpapi/ -run TestTheIDLimitsAreTheSameOnBothDatabases -v
```

CI workflow 的其它部分一个字没动。

### 3.2 门跑的是什么（四条请求，两条库）

| 请求 | 期望 | SQLite | MySQL 8.0.43 |
|---|---|---|---|
| 建单，acceptance id **65** 字符 | 400 + 那份报文 | 400 | 400 逐字相同 |
| 建单，acceptance id **恰好 64** 字符 | 201 + 存下的 id | 201 | 201 逐字相同 |
| 提交，acceptanceId **65** 字符 | 400 + 那份报文 | 400 | 400 逐字相同 |
| 提交，acceptanceId **恰好 64** 字符 | 200（进人工关口） | 200 | 200 逐字相同 |

两条「恰好等于上限」是卡上点名要的：**只测超长被拒会漏掉「上限写错把合法
的 64 也拒了」**——门把这一半也钉住。

### 3.3 怎么验的

- **本机真库**：MySQL 8.0.43（端口 3399）+ SQLite，同一条命令，门通过
  （`--- PASS: TestTheIDLimitsAreTheSameOnBothDatabases`）。
- **变异**：把 httpapi create 里的拒绝删掉 → 门红：
  `an acceptance id of 65 characters = 201 ..., want 400`（SQLite 收下、
  MySQL 会 500——差异回来了，门抓住）。
- **CI**：见 §3.1 的那一步，与「两个库的 schema 一样」同一个 job。

### 3.4 收口状态

- 步骤二提交 `88eefac` 的 CI run **47597809755** 三 job 全绿
  （sqlite ✓ / mysql ✓ / compare ✓）。
- 步骤三提交 `216de2d`（回归门 + CI 那一步）的 CI run **47598291143**
  三 job 全绿；mysql job 里那一步是 **RUN + PASS**（不是 SKIP）：
  `--- PASS: TestTheIDLimitsAreTheSameOnBothDatabases (0.07s)`。
- 补两条裁决的提交 `72b1080`（dialect-notes 的指针 + 证据包 §2.7）的 CI run
  **47598716239** 三 job 全绿；同一步 **RUN + PASS**
  （`--- PASS: TestTheIDLimitsAreTheSameOnBothDatabases (0.06s)`）。

> 版本口径同上：本卡的实测 MySQL 是 **8.0.43**，**与 8.0.43 实证一致**；
> CI 的 `mysql:8` 是**浮动标签**，确切版本可能更高（8.4 系），本包不替它
> 断言版本号。

