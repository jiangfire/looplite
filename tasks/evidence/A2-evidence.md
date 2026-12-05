# Task A2 证据包:三域重建

> **判读对象**:A2 完成后的最终树(工作树内容),不含 git 历史。
> **上游基准 revision**:`1c48c25293147337c9d8ff9ef1fd6b923140a810`(沿用 A0/A1)。
> **比对方法**:沿用 A0 的两套 —— 按路径(`upstream_diff.py`)与按内容路径无关(`content_check.py` / `content_match.py --mode tree`)。
> **测量基准**:除特别说明外,所有计数实测于 `5b94a8c`(A2 最后一个代码提交,本证据包提交之前)。

---

## 1. 提交与远端

| 项 | 值 |
|---|---|
| A2 工单域 | `18eccd1` — `feat(A2): 工单域——状态机 NextStatus + 协同七件套 + CAS 迁移/交接`(11 files,+1137/−12) |
| A2 流程域 | `1c07b70` — `feat(A2): 流程域——模板内核(校验/路由/节点快照) + 模板版本存储 + 六条种子模板`(14 files,+993/−17) |
| A2 资源仓库 | `e36e77b` — `feat(A2): 资源仓库——三类资源版本化 + 领单版本解析 + mcpclient 薄复核`(12 files,+476/−306) |
| A2 出口 | `945c4af` — `feat(A2): 出口——HTTP 路由 + MCP 工具目录 + CLI + OpenAPI 契约`(18 files,+3310/−132) |
| A2 定时生成 | `e951eb7` — `feat(A2): 定时生成工单(D19)——存储态 next_run + 到点触发 + 30s ticker`(12 files,+429/−55) |
| A2 前端重做 | `0f06fa7` — `feat(A2): 前端重做(D8)——工单板/需求池/资源仓库/人工关口 + API 令牌页`(9 files,+1340/−73) |
| A2 零消费方清除 | `5b94a8c` — `chore(A2): 零消费方清除——handover/sd_notify 与 authsession 四原语`(6 files,+19/−568) |
| 证据包提交 | `2a17486` — `docs(A2): 证据包 + A2 卡勾选 + plan.md D3 部署形态句 + cli.go 注释措辞` |
| 推送 | **已推送**:`18eccd1..2a17486` 一次普通 push(快进,非强推,SSH);A4 仍独占历史重写与强推 |
| origin tip(推送后) | `2a174860ee7011fac08fc9425a52595d93f4119d`,与本地 `main` 一致(经 `git ls-remote`(SSH) 实测;HTTPS fetch 路径当时被网络重置,不影响 push 结果) |
| A2 diff 规模 | `3b4bf13..5b94a8c`(7 个提交):63 files changed,+7671/−1130 |
| 自有 commit 总数 | 29(测量于 `5b94a8c`:`git rev-list --count 07bab9c..HEAD`) |
| 与导入点总 diff | `07bab9c..5b94a8c`:3114 files changed,+18338/−766872 |

> **上游代码仍存在于公开历史,尚未清除。** A4 处理。

---

## 2. 树净计数(实测)

测量脚本:`tasks/evidence/tree_count.py`,同一份脚本、同一口径。

| 口径 | A1 末(`9f55165`) | A2 末(`5b94a8c`) | 变化 |
|---|---|---|---|
| GO 文件数 | 92 | 109 | +17 |
| GO 行数 | 15037 | 19502 | +4465 |
| 前端文件数 | 7 | 9 | +2 |
| 前端行数 | 663 | 1885 | +1222 |
| 其它文件数 | 36 | 45 | +9 |
| 树内文件总数 | 135 | 163 | +28 |

口径定义:按文件后缀计。GO = `.go`;前端 = `.js/.jsx/.mjs/.cjs/.ts/.tsx/.css/.scss/.less/.html/.htm/.vue/.svelte/.astro`;其余归「其它」。行数 = 字节流中 `\n` 的个数,末行无换行时补 1。

前端 +2 文件 / +1222 行 = `web/app.css` + `web/app.js`(D8 前端重做,全新实现);`web/index.html` 重写不改文件数。其它 +9 = migrations/002~006、tasks/evidence/a2/ 三张截图等。

复现:

```bash
python tasks/evidence/tree_count.py --ref 9f55165
python tasks/evidence/tree_count.py --ref 5b94a8c
```

---

## 3. 构建、静态检查与测试

```
$ go build ./...
exit=0

$ go vet ./...
exit=0

$ gofmt -l .
(空输出)

$ go mod tidy && go mod tidy
(两次产出一致,go.mod/go.sum 无 diff)

$ go test ./... -p=1 -count=1
ok  	looplite/cmd/looplite
?   	looplite/cmd/looplite-mcp	[no test files]
ok  	looplite/docs/api
?   	looplite/internal/apperr	[no test files]
?   	looplite/internal/application	[no test files]
?   	looplite/internal/authsession	[no test files]
ok  	looplite/internal/config
ok  	looplite/internal/credcrypt
ok  	looplite/internal/cronexpr
?   	looplite/internal/domain	[no test files]
ok  	looplite/internal/fslock
ok  	looplite/internal/httpapi
ok  	looplite/internal/mcpclient
ok  	looplite/internal/mcpserver
ok  	looplite/internal/preview
ok  	looplite/internal/repo
?   	looplite/internal/testutil	[no test files]
ok  	looplite/internal/workflow
ok  	looplite/migrations
ok  	looplite/web
```

**测试计数:14 个包 ok(A1 末为 11 个,新增 `internal/workflow`、`web`,以及 `cmd/looplite` 从仅有 main 测试到含 CLI 测试),6 个包无测试文件。**

---

## 4. 验收逐条结果

### 验收 1(A2 第一条):MCP 工具清单非空,且与注册操作逐一一致

A0 末 `internal/application.PublicOperations()` 为空清单,MCP 出口发布 0 个工具。A2 末:

- 操作目录 7 条(`internal/application/operations.go`):`list_work_orders` / `get_work_order` / `claim_work_order` / `update_work_order` / `submit_work_order` / `list_resources` / `get_resource`。
- `internal/mcpserver/server_test.go:101` 的 `TestToolCatalogMatchesThePublishedOperations` 断言:`tools/list` 返回数量与目录相等、逐名在场、每个工具带 inputSchema、未注册名报错。
- 另:`TestPublishedCatalogStaysFreeOfInternalControlPlane` 断言发布面不含内部控制面路由。

### 验收 2:规格五接口全通

**HTTP 端到端**(`internal/httpapi/work_orders_test.go`):

- `TestAgentLoopOverHTTP`:建单(人)→ 列表 → 认领(agent PAT)→ **断言 `nodeSnapshot.acceptance` 非空且与模板节点声明一致** → 第二认领 409 → start/progress/comment(mentionsMe 命中)→ 缺必过项判定提交 400 → submit → agent 尝试 review 403 → 人工驳回(意见落评论串)→ 时间线 `[claim,start,progress,submit,reject]` → 4 条验收判定落库 → 产出回写 → 重新提交 → 人工通过 → done → done 上 progress 400。全环 200/4xx 逐点断言。
- `TestWorkOrderRoutesRequireAnIdentity`:无身份 401、伪造 token 401。
- `TestHumanOnlyRoutesRefuseTokens`:review/发布资源/铸令牌等人工端点对 Bearer token 一律 403。
- `TestResourcesOverHTTP`:发布两版本(current=2)、钉版本读 v1、对 httptest 假 MCP server 真实探测(toolCount=2)。
- `TestTokenMintUseRevoke`:铸令牌(明文只回一次)→ 用 → 吊销 → 再用 401。
- `TestOperationCatalogRoutesAreMounted`:操作目录每条 `{name}` 转换后与 gin 路由表逐一对上。

**契约**:`docs/api/openapi.yaml` 14 条路径 / 18 个端点(测量:`docs/api/openapi_test.go` 的 `serviceEndpoints` 清单,`TestContractParsesAndDescribesTheServiceEndpoints` 逐条断言契约描述与之一致)。

**CLI**(`cmd/looplite/cli.go`,纯标准库):`login`(--token 或 --user/--password)、`tasks list/show/claim/update/submit/comment`、`resources list/get`;`cli_test.go` 9 个测试(httptest 假平台,覆盖凭据优先级、expect-version 先读后写、--acceptance 解析、错误面)。

**MCP**:见验收 1。

### 验收 3:A7 三类模板各建一工单走完(真机)

真机环境:Windows 11,单二进制(构建到临时目录,验证后已删),`-migrate` 应用脚本 1~6,账号 `lead`(凭据 credcrypt 封装入库),`LOOPLITE_HTTP_PORT=18080`,pinned `LOOPLITE_SESSION_SECRET`。

走完的三条模板(六条种子中的三条,各代表一类):`generic-product-delivery`(交付类)、`dev-flow`(开发类)、`test-flow`(测试类)。每条:agent 经 HTTP 认领(断言 `nodeSnapshot.acceptance` 非空且与模板节点声明一致)→ 逐条自评提交 → 浏览器人工关口逐条判定 → 完成。三条均到 `done`。

其余三条(`generic-frontend-delivery` / `generic-backend-delivery` / `defect-fix-flow`)未走真机单,由 `migrations/migrations_test.go` 断言覆盖:六条全部通过模板校验、入口快照验收非空、节点声明资源全部可解析、各终于恰好一个人工关口节点。

截图(随包提交,`tasks/evidence/a2/`):`order-detail-gate.png`(工单详情 + 人工关口)、`resources.png`(资源仓库)、`board-dark.png`(暗色工单板)。

### 验收 4:CAS 并发认领单领

- HTTP 层:`TestAgentLoopOverHTTP` 内第二认领(不同 agent)返回 409 `ErrWorkOrderConflict`。
- repo 层(A1 落地,A2 复跑仍绿):`TestClaimWorkOrderIsSingleUnderConcurrency`,8 个并发认领同一工单恰好一个成功。

### 验收 5:定时生成一条并被领走

- `internal/repo/schedule_rules_test.go` 的 `TestScheduleRuleFiresOneOrderAndAdvances`:未到点不触发;到点生成一条 open 工单(带规则验收条件);同刻不重复触发(at-most-once 条件更新);next_run 推进;第二个周期再生成(number=2)。
- `TestScheduleRuleWithTemplateLocksTheFlow`:生成的工单锁模板版本(`FlowTemplateID`+`FlowTemplateVersion`)、入口节点非空、验收条件为模板全节点并集;随后经 `ClaimWorkOrderWithSnapshot` 领走,状态 claimed、`nodeSnapshot.acceptance` 非空。
- `TestScheduleRuleWithABrokenTemplateSkipsTheOccurrence`:规则指向幽灵模板时该次跳过(报错列出)、next_run 仍推进、不生成工单。
- 走完到 done 的全环由验收 2 的 HTTP 端到端测试覆盖(状态机对生成单与手工单同一套)。
- 门口校验:`TestScheduleRuleIsCheckedAtTheDoor` 拒存坏 cron / 缺 projectId / 缺标题 / 幽灵模板。
- 触发器:`cmd/looplite/scheduler.go`,30s ticker,随服务启停。

### 验收 6(authsession 四原语裁决,A2 末追加项)

A1 末遗留:`FallbackGuestUser` / `AvatarURL` / `NormalizePhotoSpec` / `SanitizeUsername` 四原语 0 消费方,A2 须逐个给出接通或删除裁决。裁决结果:**四个全部删除**(`5b94a8c`)。

| 原语 | 裁决 | 理由 |
|---|---|---|
| `FallbackGuestUser` | 删 | 0 消费方;访客兜底是上游 SSO 移除期的过渡,A2 真实用户体系下无场景 |
| `AvatarURL` | 删 | 0 消费方;`/api/auth/photo` 路由不存在,`User.AvatarURL` 字段一并删 |
| `NormalizePhotoSpec` | 删 | 0 消费方;同上,头像规格归一化无入口 |
| `SanitizeUsername` | 删 | 0 消费方;`ErrInvalidUsername` 一并删;登录名由建账号路径自己校验 |
| `IsGuest` | **留** | 有真实消费方:HTTP 身份判定拒绝 guest(`requireCaller`) |

删除后 `go build/vet/test` 全绿(第 3 节),`authsession` 包剩 `User`/`ToDomain`/`Client`/`SignUser`/`ParseSignedUser`/`SessionSecret*`/`IsGuest`。

### 验收 7:login.js 会话回归(A2 真实用户体系下)

真机实测:pinned `LOOPLITE_SESSION_SECRET` 下浏览器登录 `lead` → 拿到 `looplite_session` cookie → **重启服务进程** → 带原 cookie 访问,会话仍有效(200,身份不变)。A1 的登录契约(200 + Set-Cookie / 401 / 403+code / 429 / 400 / 同源校验)在 A2 路由装配下不变,`internal/httpapi/auth_password_test.go` 复跑仍绿。

浏览器走查(Orca 内嵌浏览器,真机):登录 → 需求池建单 → 工单板 → 领单 → 工单详情(快照/验收/产出/评论/时间线)→ 人工关口逐条判定 → 资源仓库(发布/探测徽标/版本列表)→ API 令牌页(铸/吊销)→ 明暗主题切换。期间抓到一个真 bug:`loadMe()` 在 `renderRail` 建出 `#railUser` 之前写 DOM,console 报 `Cannot set properties of null`;拆成纯 `loadMe` + `renderRail` 末尾调 `showMe` 修复,修复后 console 零报错。原生 `prompt/confirm` 按 design.md 禁令替换为内联 askInline 条与两步吊销按钮。

### 验收 8(A2 纪律):上游逐字清零与厂商零保留两条 grep 复跑

- 按路径:`python tasks/evidence/upstream_diff.py` → `checked=97 verbatim_identical=0 substantively_equivalent=0 not_in_upstream=66`。
- 按内容(路径无关):`python tasks/evidence/content_check.py` → `VERBATIM 0 / EQUIVALENT 0 / BINARY 0`(上游 4077 个 blob 对全树);`python tasks/evidence/content_match.py --mode tree` → `0 file(s) with upstream bytes`。
- 厂商名 grep(`gongfeng|tapd|codebuddy|copilot`,范围 `*.go/*.js/*.sql/*.html/*.yaml/*.css`,排除 `tasks/` 与 `.git/`):**0 命中**。
- `agentflow|AGENTFLOW`:**0 命中**。
- `sandbox`:**1 命中**,`internal/preview/gateway.go:226` 的 CSP 字面量(`sandbox allow-scripts ...`),A0 已声明的唯一豁免项。A2 期间一度新增第 2 命中(我写的 cli.go 注释 "agent sandboxes"),已改写为 "agent workspaces" 回到 1。

---

## 5. D 编号执行对照

| D | 内容 | A2 的落点 |
|---|---|---|
| D3 | SQLite 主存储,单机部署 | plan.md D3 行补部署形态句(含 Linux 单机,Windows/Linux 均可运行;零停机交接已删,drain 默认 30s);`FireDueScheduleRules` 的条件更新在 SQLite 与 MySQL 上语义一致 |
| D8 | 前端重做:工单板/需求池/资源仓库/人工关口 | `web/app.js` + `web/app.css` 全新实现(零上游字节),另加 API 令牌页;验收 3/7 真机走查 |
| D14 | mcpclient 薄复核 | `CallTool`/`CallToolContext`/`CallToolStructuredContext`/`toolOutcome` 已删(平台从不调用远端工具,调用面零消费方);连接/握手/`ListTools` 保留;探测 = 带 10s 超时的 `ListToolsContext` 往返,仅对带 url 的 mcp_server 定义(stdio 只交付不探测);探测结果随版本落库 |
| D16 | 资源类型必须有真实消费方 | `ResourceVersion` 经发布/目录/钉版本读取消费;`ResourceRef` 经模板节点声明 → 领单快照解析消费;`MCPProbeResult` 经发布探测落库消费 |
| D19 | 定时生成工单 | 验收 5;`schedule_rules` 补 `project_id`/`acceptance`/`next_run`,存储态 next_run,30s ticker |
| D23 | 领单锁资源版本 | `ClaimWorkOrderWithSnapshot` 把 `ResolveCurrentVersion` 解析出的资源版本写进节点快照;发新版不动已领快照(`internal/repo/resources_test.go` 断言) |
| D26 | 建单锁模板版本 | 建单写入 `FlowTemplateID`+`FlowTemplateVersion`(current);发布新版不影响已建工单;定时生成单同样锁生成时的 current |
| D28 | ClassifyRisk 归 A3 | A2 不含,`internal/workflow` 无风险分类代码;plan.md/todo.md 的 A2 卡已标注 |

---

## 6. 偏差声明

1. **验收条件取全节点并集(单周期解读)。** 规格一的 `Acceptance[]` 在工单创建时落库,落的是模板**所有节点**验收条件的并集(`FlowAcceptance`),不是只落入口节点。理由:工单在创建时还没有「会走到哪些节点」的答案(路由依赖执行期条件),只落入口节点会让后续节点的必过项在提交时无判定可挂。`BuildNodeSnapshot` 的 `acceptance` 字段同样按并集给。
2. **`NodeSnapshot` 增加 `Gates`/`RemainingGates` 字段。** 规格一的 NodeSnapshot 只列了 acceptance/resources;A2 落地时人工关口需要随快照下发(领单人要知道这单 finally 卡在谁手里),属 additive 扩展,不改动既有字段语义。
3. **`AgentID`/`DefinitionRevision` 从工单模型删除。** A0 落类型时从上游带出的两个字段,A2 重建时发现: claimant 就是 token 属主(不需要单独 AgentID),模板版本由 `FlowTemplateVersion` 表达(不需要 DefinitionRevision)。随工单域重建删除。
4. **`migrations/001_baseline.sql` 原地编辑。** D19 给 `schedule_rules` 加 `project_id`/`acceptance`/`next_run` 三列,直接改进 001 的建表语句而不是新增 007。理由:001 尚未在任何真实部署执行过(预发布),baseline 保持「一张表的最终形态在一个脚本里」的可读性;`migrations/README.md` 的约定是已发布脚本不改,001 不在此列。若监督认为应一律新增脚本,改动可机械拆开。
5. **规格五字面清单之外的 HTTP 端点。** 规格五的 HTTP 段是缩写式列举,A2 实际落了 18 个端点,超出字面清单的有:`POST /api/work-orders`(建单,需求池表单的落点)、`PATCH /api/work-orders/{id}`(update 的 HTTP 形)、`POST .../review`(人工关口判定的落点)、`POST .../comments`、`POST .../outputs`(回写)、`POST .../watchers`(关注)、`POST/GET /api/auth/tokens` + `DELETE /api/auth/tokens/{id}`(PAT 管理,CLI `--token` 的来源)、`GET /api/resources/{type}/{id}`(钉版本读取)。每一个都是已声明操作的必要 HTTP 面,无规格外能力。
6. **D14 探测为「仅 url、结果仅供参考」。** 探测只对带 url 的 mcp_server 定义做(stdio 定义平台从不运行,无从探测);探测失败**不拒发布**,结果(成功/工具数/错误)随版本落库供人参考。理由:资源仓库的职责是存与发,不是替消费方验收远端可用性。
7. **规格四「到点生成工单时同样快照资源版本」按「与其他工单同一快照点」解读。** 生成的工单不在生成时快照资源,而是与所有工单一样在**领单时**快照(一个快照点,语义唯一)。若按字面在生成时快照,定时单会拿到生成时刻的资源版本而非领单时刻的,与 D23「领单锁版本」冲突。
8. **前端未随件引入上游素材。** AGENTS.md 前端节要求「引用的上游素材连同 MIT 许可随件引入」;D8 按 design.md 记录的 token 值**全新实现**(app.css/app.js 零上游字节,验收 8 实测),没有引用 Grasp/Harness UI 的任何文件,故无许可随件义务。design.md 的「设计参考」节仍指向 A0 前的记录,A2 未更新该节(它描述的是参考来源,不是随件清单)。
9. **需求池表单用模板 ID 文本输入,不做模板下拉。** `GET /api/flow-templates` 不在规格五的 HTTP 清单内,按「清单外接口停下报」纪律未加。建议后续补该端点换下拉(见第 10 节)。
10. **API 令牌页超出 D8 点名的四个视图。** D8 点名工单板/需求池/资源仓库/人工关口;令牌页是令牌端点(偏差 5)的唯一 UI 消费方,没有它 PAT 只能经 curl 铸。四个点名视图全部落地,令牌页为第五个。
11. **handover 删除 + drain 120min→30s。** 零停机交接(listenMain/inherited/sd_notify/signalReady)实测 0 消费方,随 `5b94a8c` 删除;drain 默认从 120 分钟改为 30 秒(平台请求都是短请求:认领/回写/列表),`LOOPLITE_DRAIN_TIMEOUT` 覆盖保留。对应监督裁决 msg_d734f2858cf7,见第 9 节。
12. **CLI 的 `--acceptance` 可重复旗标超出规格五的缩写行。** 规格五写 `tasks submit <id>`,逐条自评需要逐条传入,落地为可重复旗标 `--acceptance id=pass|fail:note`。
13. **AGENTS.md repo 表登记四个新领域 Repo。** `WorkOrdersRepo`/`ScheduleRulesRepo`/`FlowTemplatesRepo`/`ResourcesRepo` 按 repo 层规则 2 登记入表(handler 层三个新 struct 同理)。属规则要求的登记,不是规则变更。
14. **plan.md 的 A0 卡复选框补勾。** A0 卡在 plan.md 里一直是 `- [ ]`(todo.md 与证据包均已完成),A1 卡已勾。本次顺手勾上,与 A1/A2 卡的勾选惯例一致。
15. **`web/index.html` 摘掉 `boot.js`。** boot.js 的唯一产出是 `dataset.lang`,A2 的 app.js 不消费它;embed 清单同步更新,`web/embed_test.go` 的 `TestEmbedListMatchesTheTree` 断言 embed 清单与树内文件一一对应。

---

## 7. 归属列

`python tasks/evidence/attribution.py .`(测量于 `5b94a8c` + 本证据包的工作树)

口径:路径在上游基准 revision 存在(含 looplite→agentflow 改名映射)→ `upstream-derived`(必须重写,验收 8 实测逐字 0);不存在 → `looplite-native`。

**upstream-derived:97**(沿用 A0/A1,全部已重写)

**looplite-native:66**(A1 末 38,A2 净增 28)

```
.codegraph/.gitignore
cmd/looplite/cli_test.go
cmd/looplite/scheduler.go
cmd/looplite/sqlite_lock.go
internal/authsession/authsession.go
internal/config/address.go
internal/config/address_test.go
internal/domain/resource.go
internal/domain/schedule.go
internal/domain/workorder.go
internal/domain/workorder_collab.go
internal/fslock/fslock.go
internal/fslock/fslock_test.go
internal/fslock/fslock_unix.go
internal/fslock/fslock_windows.go
internal/httpapi/caller.go
internal/httpapi/resources.go
internal/httpapi/respond.go
internal/httpapi/work_orders.go
internal/httpapi/work_orders_test.go
internal/mcpserver/tool_response_test.go
internal/preview/hardlink_unix.go
internal/preview/hardlink_windows.go
internal/repo/credentials.go
internal/repo/flow_templates.go
internal/repo/flow_templates_test.go
internal/repo/pagination.go
internal/repo/repo_test.go
internal/repo/resources.go
internal/repo/resources_test.go
internal/repo/schedule_rules.go
internal/repo/schedule_rules_test.go
internal/repo/workorder_collab.go
internal/repo/workorder_collab_test.go
internal/repo/workorders.go
internal/testutil/testutil.go
internal/workflow/status.go
internal/workflow/status_test.go
internal/workflow/template.go
internal/workflow/template_test.go
migrations/001_baseline.sql
migrations/002_workorder_collab.sql
migrations/003_flow_templates.sql
migrations/004_seed_flow_templates.sql
migrations/005_resources.sql
migrations/006_seed_resources.sql
migrations/README.md
migrations/migrations.go
migrations/migrations_test.go
tasks/evidence/A0-evidence.md
tasks/evidence/A1-evidence.md
tasks/evidence/a2/board-dark.png
tasks/evidence/a2/order-detail-gate.png
tasks/evidence/a2/resources.png
tasks/evidence/attribution.py
tasks/evidence/closure_table.py
tasks/evidence/content_check.py
tasks/evidence/content_match.py
tasks/evidence/deletion_check.py
tasks/evidence/link_check.py
tasks/evidence/tree_count.py
tasks/evidence/upstream_diff.py
tasks/plan.md
tasks/todo.md
web/app.css
web/embed_test.go
```

注:`cmd/looplite/cli.go` 归 upstream-derived 是路径口径所致(上游 `cmd/agentflow/cli.go` 存在),内容为 A2 全新写(验收 8 按内容比对为 0);`web/app.js`/`web/index.html` 同理。

---

## 8. 删除「删干净」验证

`python tasks/evidence/deletion_check.py .`:`survived_from_upstream=97`,与 A0/A1 末一致;A2 没有删除任何上游文件,删除的都是自有文件:

- `cmd/looplite/handover.go` / `handover_test.go` / `handover_unix_test.go`(零停机交接,0 消费方);
- `internal/authsession` 四原语(验收 6);
- `internal/mcpclient` 的 `CallTool`/`CallToolContext`/`CallToolStructuredContext`/`toolOutcome`(D14 薄复核)。

上游 4077 文件中整树删除的顶层树仍为 14 个(`.github`/`Dockerfile`/`chatbot`/`compose.dev.yaml`/`compose.yaml`/`deploy`/`e2e`/`local`/`migrations`/`scripts`/`skills`/`start.sh`/`third_party`/`webtest`),与 A1 末一致。

`python tasks/evidence/link_check.py .` → `checked=35 broken=0`。

---

## 9. 监督裁决落档

1. **msg_d734f2858cf7(handover 裁决)**:已答已落。部署形态 = 单机(D3),Windows 与 Linux 均可运行;零停机交接 0 消费方,已删(drain 120min→30s,`LOOPLITE_DRAIN_TIMEOUT` 覆盖保留);plan.md D3 行已补部署形态句(本证据包提交内)。
2. **msg_362421e9dcf0(两条)**:①handoff 与 release 在 API 层是两个动作 —— 已落:`HandoffWorkOrder`(交接,holder 变更 + 事件)与 `ReleaseWorkOrder`(释放回 open、清 holder)是 `WorkOrdersRepo` 上两个方法、两条事件;②模板版本化与资源版本化同一套语义 —— 已落:`FlowTemplatesRepo` 与 `ResourcesRepo` 同为「发布 = 新增版本、同一 id 只有一条 current、旧版本保留可读」。
3. **A1 末裁决的 A2 部分**(A1 证据包第 9 节):①`domain/resource.go` 三类型 A2 接消费方 —— 已落(D16,第 5 节);②authsession 四原语逐个裁决 —— 已落(验收 6,全删);③MCP 工具清单非空 —— 已落(验收 1)。
4. **「清单外新增停下报」纪律**:A2 全程无新增表/接口/依赖/包未报。清单外端点(偏差 5)与清单外文件(偏差 9/10/13)均在本证据包列明;`go.mod`/`go.sum` 零改动(无新依赖)。

---

## 10. 未完成 / 已知缺口

1. **ClassifyRisk 未做**,按 D28 归 A3(与 llm 同卡),plan.md/todo.md 的 A2 卡已标注。
2. **MySQL 路径仍未真机验证**(沿用 A1 缺口):`-migrate` 与启动只在 SQLite 上实测;`FireDueScheduleRules` 的条件更新写法对两种库一致,但未在 MySQL 上跑过。结转到 Checkpoint A:真机补验,或 Owner 把 D3 降级为 SQLite-only。
3. **`GET /api/flow-templates` 未加**(清单外接口,偏差 9):需求池表单暂用模板 ID 文本输入。建议 A3 或 Checkpoint A 前补该端点换下拉。
4. **定时规则无 CRUD 路由**(规格五未列):规则经 repo 层/运维 SQL 管理;门口校验与触发逻辑有测试覆盖。
5. **preview 未接 HTTP 路由**:preview 服务已重键到工单(A0),`PreviewsRepo` 在,但规格五未列 preview 端点,A2 未接;`internal/preview` 的测试仍绿。
6. **curl 建单的中文标题乱码是测试数据 artifact**:Git Bash(GBK 控制台)`curl -d` 内联中文导致,浏览器建单(验收 3/7)中文渲染正常,种子模板内容正常。非产品 bug,不留修复项。

---

## 11. 随包提交的复现脚本

沿用 A0 的 8 个,全部在 `tasks/evidence/`;真机走查截图为 `tasks/evidence/a2/` 三张。

| 脚本 | 用途 |
|---|---|
| `tree_count.py` | 第 2 节树净计数 |
| `upstream_diff.py` | 验收 8 按路径比对 |
| `content_check.py` | 验收 8 按内容比对(路径无关) |
| `content_match.py` | 验收 8 tree 模式 / A4 history 模式 |
| `closure_table.py` | 保留闭包(A2 新增 `internal/workflow` 一个包,A2 卡流程域的落点;实测全部依赖边指向树内包) |
| `attribution.py` | 第 7 节归属列 |
| `deletion_check.py` | 第 8 节删干净验证 |
| `link_check.py` | 文档链接检查 |
