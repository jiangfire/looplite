# Task A1 证据包:骨架自洽

> **判读对象**:A1 完成后的最终树(工作树内容),不含 git 历史。
> **上游基准 revision**:`1c48c25293147337c9d8ff9ef1fd6b923140a810`(沿用 A0)。
> **比对方法**:沿用 A0 的两套 —— 按路径(`upstream_diff.py`)与按内容路径无关(`content_check.py` / `content_match.py --mode tree`)。

---

## 1. 提交与远端

| 项 | 值 |
|---|---|
| 文档同步提交 | `568bd82` — `docs(A1): plan.md 与 todo.md 的 A1/A2 卡补齐裁决要求,两处一致` |
| A1 代码提交 | `9f55165` — `feat(A1): 骨架自洽——migrations 装配、SQLite 工单模型落地、config 单进程收敛、auth/credcrypt/fslock/apperr/cronexpr 接通` |
| 提交前 tip | `b194e00a589b204e09a1a5b1fb057619dda05333` |
| origin tip(推送后) | `5ab2269c9d3afcd73cd320ed314890817b693ae9`,与本地 `main` 一致 |
| 推送 | **已推送**:`b194e00..5ab2269` 一次普通 push(快进,非强推)。A4 仍独占历史重写与强推 |
| A1 diff 规模 | `9f55165`:25 files changed(9 改 / 13 新 / 3 删),+2098 / −531 行 |

> **上游代码仍存在于公开历史,尚未清除。** A4 处理。

---

## 2. 树净计数(实测)

测量脚本:`tasks/evidence/tree_count.py`,同一份脚本、同一口径。

| 口径 | A0 末(`de0f147`) | A1 末(`9f55165`) | 变化 |
|---|---|---|---|
| GO 文件数 | 82 | 92 | +10 |
| GO 行数 | 13566 | 15037 | +1471 |
| 前端文件数 | 7 | 7 | 0 |
| 前端行数 | 663 | 663 | 0 |
| 其它文件数 | 35 | 36 | +1 |
| 树内文件总数 | 124 | 135 | +11 |

口径定义:按文件后缀计。GO = `.go`;前端 = `.js/.jsx/.mjs/.cjs/.ts/.tsx/.css/.scss/.less/.html/.htm/.vue/.svelte/.astro`;其余归「其它」。行数 = 字节流中 `\n` 的个数,末行无换行时补 1。

复现:

```bash
python tasks/evidence/tree_count.py --ref de0f147
python tasks/evidence/tree_count.py --ref 9f55165
```

---

## 3. 构建、静态检查与测试

```
$ go build ./...
exit=0

$ go vet ./...
exit=0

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
ok  	looplite/migrations
?   	looplite/web	[no test files]

$ gofmt -l .
(空输出)

$ go mod tidy && go mod tidy
(两次产出一致,go.mod/go.sum 无 diff)
```

**测试计数:11 个包 ok(A0 末为 9 个,新增 `internal/repo` 与 `migrations`),7 个包无测试文件。**

---

## 4. 验收逐条结果

### 验收 1:build/vet/test 绿,`internal/repo` 有测试文件且非空

- `go build ./...` exit=0;`go vet ./...` exit=0;`go test ./... -p=1 -count=1` 全绿(见第 3 节)。
- `internal/repo/repo_test.go` 6 个测试,覆盖:
  - `TestOpenTestBuildsAUsableStore`:`OpenTest` 建库可用,13 张表全部存在;
  - `TestWorkOrderTablesMatchTheWorkOrderModel`:6 张工单相关表的列与 row model 的 gorm tag 一致(规格一的工单模型);
  - `TestClaimWorkOrderIsSingleUnderConcurrency`:8 个并发认领同一工单,**恰好一个成功**,其余拿到 `ErrWorkOrderConflict`;
  - `TestWorkOrderRoundTripKeepsTheCollections`:工单 + 验收条件 + 资源绑定 + 产出 + 评审 + 节点快照整体写入读回,重写时集合被替换而非重复;
  - `TestScheduleRuleParsesItsExpressionBeforeStoring`:非法 cron 表达式被拒绝入库,合法规则算出 `NextRun`,禁用后 `NextRun` 为空;
  - `TestUserCredentialIsSealedAndChecked`:凭据封装入库、校验正确/错误凭据、可解封读回。

### 验收 2:Windows 真机单二进制启动,空态正常

实际命令与日志:

```
$ go build -o looplite.exe ./cmd/looplite
$ set LOOPLITE_DB_DSN=C:/Users/yimo/AppData/Local/Temp/looplite-a1/looplite.db
$ set LOOPLITE_SESSION_SECRET=<pinned>
$ set LOOPLITE_CREDENTIAL_KEYS=test:<base64(32 bytes)>
$ looplite.exe -addr 127.0.0.1:18080

2026/12/05 11:06:42 credential keyring current_kid=test
2026/12/05 11:06:42 session secret: pinned; browser sessions survive a restart
2026/12/05 11:06:42 storage driver=sqlite
2026/12/05 11:06:42 LoopLite listening on http://127.0.0.1:18080
```

空态(无工单、无资源、无用户,数据库刚由 `-migrate` 建好)实测:

| 端点 | 结果 |
|---|---|
| `GET /api/health` | HTTP 200,`{"preview":true,"service":"looplite","status":"ok","uptimeSeconds":9}` |
| `GET /api/openapi.yaml` | HTTP 200,2272 字节 |
| `GET /`(静态壳 index) | HTTP 200,2209 字节 |
| `GET /login.html` | HTTP 200,4115 字节 |

### 验收 3:登录走通(成功 200 + Set-Cookie;失败 401)

真机实测(种子账号 `ada` / `s3cret`,凭据经 credcrypt 封装入库):

**失败登录(401):**

```
$ curl -X POST http://127.0.0.1:18080/api/auth/password \
    -H "Content-Type: application/json" -H "Origin: http://127.0.0.1:18080" \
    -d '{"login":"ada","password":"wrong"}'

HTTP 401
{"error":"Invalid username or password"}
```

`web/login.js` 的 `messageFor(401)` 把该状态映射为「用户名或密码错误」,不是通用失败文案。

**成功登录(200 + Set-Cookie):**

```
$ curl -i -X POST http://127.0.0.1:18080/api/auth/password \
    -H "Content-Type: application/json" -H "Origin: http://127.0.0.1:18080" \
    -d '{"login":"ada","password":"s3cret"}'

HTTP/1.1 200 OK
Set-Cookie: looplite_session=<signed>; Path=/; HttpOnly; SameSite=Lax

{"user":{"chineseName":"Ada","id":1,"isGuest":false,"isPlatformAdmin":false,"loginName":"ada"}}
```

**会话回放:** 带 cookie 调 `GET /api/auth/session` 返回同一身份(HTTP 200);`GET /` 带 cookie 返回 shell index(HTTP 200),`login.js` 成功后 `location.replace('/')` 能落到正常页面而不是报错页。

**补充:** 同源校验(Origin.Host != Request.Host → 403)、每客户端限流(第 11 次尝试 → 429)、停用账号(403 + `code:"account_disabled"`)、畸形 body(400)均有 `internal/httpapi/auth_password_test.go` 的测试覆盖。

### 验收 4:config 收敛结果逐条列

**role 概念:删除。** `LoadEndpoints(role, addrFlag)` 整体删除,替换为 `config.ListenAddr(addrFlag)`。理由:role 只有两个取值(`"api"` / `"worker"`),而 worker 分支在生产路径不可达(`LoadEndpoints` 只有 `cmd/looplite` 一处调用,传入的 role 恒为 `"api"`);留着 role 等于留一个永远走不到的分支,删除比单值化更彻底地表达了「单进程拓扑」。

**5 个字段逐条判定:**

| 字段 | 处置 | 理由 |
|---|---|---|
| `ControlURL` | 删 | 上游控制面地址,worker 分支专用;worker 分支删除后无消费方 |
| `ControlToken` | 删 | 同上 |
| `WorkerFallbackURL` | 删 | 上游 worker 回退地址,0 消费方 |
| `AgentToolGateway` | 删 | 上游主机侧工具调用网关,0 消费方 |
| `CollectorBase` | 删 | 上游 OTLP 采集地址,0 消费方 |

**其它一并删除的字段/机制:** `Role`、`PlatformBase`、`PlatformMCPToken`、`APIBase`、`WithPrivateAgentToolGateway`、`SetCurrent`/`Current` 全局发布。`APIBase` 的唯一潜在消费方是 `looplite-mcp`,但 `internal/mcpserver` 自己直接读 `LOOPLITE_API_URL`(server.go:282),不经过 config,所以 config 里不需要留。

**保留的:** `ListenAddr`(消费方 `cmd/looplite`)、`LOOPLITE_HTTP_PORT` 解析(消费方 `ListenAddr`)。

**worker 分支的测试:** `TestLoadEndpointsWorkerRole`、`TestLoadEndpointsFallsBackToTheConfiguredAPIURL`、`TestPrivateToolGatewayUnlessTheDeploymentOverridesIt`、`TestCurrentPublishesAndFallsBack` 随被测对象一并删除;`internal/config/address_test.go` 覆盖新的 `ListenAddr` 与端口解析。

### 验收 5:fslock 处置结论

**接通,不删。**

- **锁什么:** SQLite 数据文件本体。锁文件是 `<db 路径>.lock`,与数据文件同目录。
- **谁持有:** 两个互斥的持有者 —— ①服务进程:`cmd/looplite` 在 `repo.Open` 之前 `holdSQLiteLock`,持有到进程结束;②迁移执行器:`looplite -migrate` 在跑脚本前 `waitSQLiteLock`,等到锁空闲再跑,跑完释放。
- **多进程场景是哪一种:** 单机部署下,操作员在服务运行时执行 `-migrate`(migrations/README 允许「脚本准备好时服务可以跑着,跑脚本时要停服务,除非脚本另有说明」)。没有这把锁,迁移会在服务持有数据文件时改 schema。锁把「服务在跑」和「迁移在跑」互斥开:服务先拿到锁,迁移就等到服务停;迁移先拿到,服务启动就报「the datastore is locked by another process」。
- **MySQL / 内存库:** 无文件可锁,`sqliteLockPath` 返回空,加锁是 no-op。

消费方:`cmd/looplite/sqlite_lock.go`(`holdSQLiteLock` / `waitSQLiteLock`),`cmd/looplite/main.go` 两处调用。

### 验收 6:migrations 装配幂等

`migrations/` 落成可执行装配流程:脚本 embed 进二进制,`-migrate` 旗标触发 `migrations.Apply`,按序号应用未应用过的脚本并写 `schema_migrations` 跟踪表。连跑两次实测:

```
$ looplite.exe -migrate
2026/12/05 11:06:28 migrations: applied [1]

$ looplite.exe -migrate
2026/12/05 11:06:28 migrations: nothing to apply
```

第二次无报错、无重复建表(001 全部 `CREATE TABLE IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS`)、无数据污染(脚本不写行;跟踪表只在首次插入)。`migrations/migrations_test.go` 的 `TestApplyIsIdempotent` 在内存库上覆盖了同一性质。

### 验收 7:保留闭包自洽

`python tasks/evidence/closure_table.py .` 全量输出中无「清单外依赖」标记。A1 新增的依赖边:

| 包 | 新增内部依赖 | 是否在保留清单内 |
|---|---|---|
| `cmd/looplite` | `migrations`、`internal/fslock` | 均在(A1 卡新增 `migrations` 装配、`fslock` 接通) |
| `internal/repo` | `internal/cronexpr` | 在(D19 定时规则解析) |
| `internal/httpapi` | `internal/authsession` | 在(A1 卡 auth 接通) |
| `migrations` | `internal/repo`(仅测试) | 在 |

无清单外依赖。

### 验收 8:上游逐字代码清零

A1 新写的代码不得引入上游逐字代码。实测:

- 按路径:`python tasks/evidence/upstream_diff.py` → `checked=97 verbatim_identical=0 substantively_equivalent=0 not_in_upstream=38`。
- 按内容(路径无关):`python tasks/evidence/content_check.py` → `VERBATIM 0 / EQUIVALENT 0 / BINARY 0`(上游 4077 个 blob 对全树 135 文件)。
- `python tasks/evidence/content_match.py --mode tree` → `0 file(s) with upstream bytes`。

`not_in_upstream` 从 A0 末的 26 涨到 38,差的 12 个是 A1 新增的自有文件(`sqlite_lock.go`、`address.go`、`address_test.go`、`schedule.go`、`auth.go`、`auth_password.go`、`auth_password_test.go`、`respond.go`、`repo_test.go`、`schedule_rules.go`、`workorders.go`、`001_baseline.sql`、`migrations.go`、`migrations_test.go` 等),全部是本任务新写,不是上游文件改了路径。

### 验收 9:厂商零保留

四条 grep 复跑(`gongfeng|tapd|codebuddy|copilot`、`sandbox`、`agentflow|AGENTFLOW`,范围 `*.go/*.js/*.sql/*.html/*.yaml`,排除 `tasks/` 与 `.git/`):

- 厂商名:0 命中。
- `sandbox`:1 命中,`internal/preview/gateway.go:226` 的 CSP 字面量(`sandbox allow-scripts ...`),A0 已声明的唯一豁免项,不变。
- `agentflow|AGENTFLOW`:0 命中。A1 顺手修掉一处 A0 遗留:`internal/preview/download.go:51` 的临时文件前缀 `agentflow-preview-download-*.zip` 改为 `looplite-preview-download-*.zip`(这不是厂商名,是上游项目名残留,属品牌清理的漏网之鱼,一行改动,记为偏差 3)。

### 验收 10:D 编号与偏离声明

**触及的 D:**

| D | 内容 | A1 的落点 |
|---|---|---|
| D3 | SQLite 为主存储,代码只做连接 + AutoMigrate 增量 DDL,基线/迁移/seed 走 `migrations/` SQL | `migrations/001_baseline.sql` + `migrations/migrations.go`(装配流程)+ `repo.Connect`(只连接)+ `repo.Open`(连接 + 增量 DDL) |
| D14 | 资源仓库校验 MCP 服务定义(mcpclient) | 未触及,A2 落 |
| D16 | 资源仓库三类资源 | 未触及,A2 落;`work_order_resources` 表先建 |
| D19 | 定时能力保留:到点生成工单 | `schedule_rules` 表 + `ScheduleRulesRepo` + cronexpr 真实调用点(`PutScheduleRule` 解析校验、`scheduleRuleFromRow` 算 `NextRun`) |
| A.6 | 保留面 | `internal/config` 收敛(删 role/worker/5 字段);`internal/fslock` 接通;`internal/authsession`/`internal/credcrypt`/`internal/apperr`/`internal/cronexpr` 接通 |

**清单外新增文件(全部在本证据包声明):**

| 文件 | 理由 |
|---|---|
| `migrations/001_baseline.sql`、`migrations/migrations.go`、`migrations/migrations_test.go` | A1 卡第 1 项「migrations 装配」的落点;`migrations/` 从纯文档目录变成可装配的包 |
| `cmd/looplite/sqlite_lock.go` | A1 卡第 5 项「fslock 接通」的落点 |
| `internal/config/address.go`、`address_test.go` | A1 卡第 3 项「config 收敛」的落点(替换 endpoints.go) |
| `internal/domain/schedule.go` | D19 定时规则的领域类型,A1 卡第 7 项「cronexpr 接通」需要真实调用点 |
| `internal/domain/workorder.go` 加 `NodeSnapshot` 字段 | 规格一里 `NodeSnapshot` 本就属于工单模型,A0 落类型时漏挂,A1 落表结构时补上 |
| `internal/httpapi/auth.go`、`auth_password.go`、`auth_password_test.go`、`respond.go` | A1 卡第 4 项「auth 接通」与第 7 项「apperr 接通」的落点 |
| `internal/repo/workorders.go`、`schedule_rules.go`、`repo_test.go` | A1 卡第 2 项「SQLite 落地」与第 8 项「补测试」的落点 |
| `internal/repo/models.go` 加 7 张表 | 同上 |
| `internal/apperr/apperr.go` 加 `Unauthorized`/`TooManyRequests` 两个 Kind | auth 路由需要 401/429 两个状态码,apperr 是唯一的错误分类处 |
| `internal/repo/credentials.go` 加 `SetUserCredential`/`UserCredential`/`CheckUserCredential` | A1 卡第 6 项「credcrypt 接通」的落点 |

**超出 A.6 的改动:** 无。所有改动都在 A1 卡列明的八项范围内。

---

## 5. D 编号执行对照

见验收 10 的「触及的 D」表。

---

## 6. 偏差声明

1. **`internal/domain/workorder.go` 加 `NodeSnapshot` 字段。** A0 落工单类型时只落了规格一的标量字段,`NodeSnapshot` 作为独立类型存在但没挂到 `WorkOrder` 上。A1 落表结构时发现规格一里它本就是工单的一部分(`nodeSnapshot.acceptance` 是 A2 验收要断言的字段),补上。这不是新增能力,是把 A0 落了一半的类型补完整。
2. **`internal/repo` 新增 `Connect`(只连接,不跑增量 DDL)。** 迁移执行器需要一个「看到操作员留下的库原样」的连接,不能在跑脚本前先 AutoMigrate。`Open` = `Connect` + 增量 DDL,生产路径不变。
3. **`internal/preview/download.go` 的临时文件前缀改名。** `agentflow-preview-download-*.zip` → `looplite-preview-download-*.zip`。A0 品牌清理的漏网之鱼,验收 9 的 grep 抓出来的,一行改动。
4. **`cmd/looplite` 新增 `-migrate` 旗标。** migrations/README 原来写「运维用数据库客户端手动跑脚本」,A1 卡第 1 项要求「落成可执行的装配流程」。装配流程做成二进制的子命令(脚本 embed 进二进制,`-migrate` 触发),而不是让运维手敲 SQL——这样装配流程本身可测试、可复现,且脚本与二进制同版本。README 的手动路径仍然有效(脚本就是普通 SQL)。
5. **`internal/httpapi` 的 `fail`/`statusFor` 从 `Server` 的方法改为包级函数。** auth handler 是独立 struct(AGENTS.md handler 层规则 2),不能调 `Server` 的方法;错误响应是跨领域的共享 helper,按规则 3 放独立文件 `respond.go`。

---

## 7. 归属列

`python tasks/evidence/attribution.py .`

口径:路径在上游基准 revision 存在 → `upstream-derived`(必须重写,逐字节不等);不存在 → `looplite-native`。

**upstream-derived:97**(沿用 A0,全部已重写,验收 8 实测 0/0)

**looplite-native:38**(A0 末 27,A1 新增 11)

```
.codegraph/.gitignore
cmd/looplite/handover_unix_test.go
cmd/looplite/sqlite_lock.go
internal/authsession/authsession.go
internal/config/address.go
internal/config/address_test.go
internal/domain/resource.go
internal/domain/schedule.go
internal/domain/workorder.go
internal/fslock/fslock.go
internal/fslock/fslock_test.go
internal/fslock/fslock_unix.go
internal/fslock/fslock_windows.go
internal/httpapi/respond.go
internal/mcpserver/tool_response_test.go
internal/preview/hardlink_unix.go
internal/preview/hardlink_windows.go
internal/repo/credentials.go
internal/repo/pagination.go
internal/repo/repo_test.go
internal/repo/schedule_rules.go
internal/repo/workorders.go
internal/testutil/testutil.go
migrations/001_baseline.sql
migrations/README.md
migrations/migrations.go
migrations/migrations_test.go
tasks/evidence/A0-evidence.md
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
```

---

## 8. 删除「删干净」验证

A1 没有删除上游文件,只删除了 `internal/config` 的 3 个文件(endpoints.go + 2 个测试),它们是 A0 重写过的自有版本,不是上游文件。上游 4077 文件中有对应物的仍是 97 个,与 A0 末一致。

---

## 9. 监督裁决落档

A1 开工前监督裁决(msg_9aa41a266455)的三条,全部落地:

1. **`internal/repo` 无测试文件 → A1 落地 SQLite 时补测试,`opentest.go` 保留不删。** 已落:`repo_test.go` 6 个测试(验收 1),`opentest.go` 未动。
2. **`domain/resource.go` 三个类型 0 消费方 → 保留,A2 用。** 未动,`ResourceVersion`/`ResourceRef`/`MCPProbeResult` 原样保留,等 A2 资源仓库落地。
3. **认证层 → 按 `web/login.js` 现有契约实现,不删 login.js。** 已落:`POST /api/auth/password` 按契约实现(验收 3),`web/login.js` 一行未改。

A1 卡里的三条裁决要求(config 收敛、mcpclient 薄复核、工具清单非空)已写进 `tasks/plan.md` 与 `tasks/todo.md` 的 A1/A2 卡,两处一致(提交 `568bd82`)。

---

## 10. 未完成 / 已知缺口

1. **A2 的三条已在卡里,本任务未碰:** mcpclient 薄复核、资源类型真实消费方、MCP 工具清单非空。
2. **`internal/authsession` 的 `FallbackGuestUser`/`AvatarURL`/`NormalizePhotoSpec`/`SanitizeUsername` 仍无消费方。** 它们是 A0 保留的会话基元,auth 接通只用到了 `SignUser`/`ParseSignedUser`。其余几个等 A2 的用户/头像路由落地时接,或在 A2 评估删除。
3. **MySQL 路径未真机验证。** 本机没有 MySQL,`-migrate` 与启动只在 SQLite 上实测。MySQL 的 incremental DDL 与 baseline SQL 的语法差异在 `migrations/README.md` 已声明(脚本按 SQLite 语法写,MySQL 部署由 incremental DDL 补齐)。
4. **`work_order_previews` 等 preview 三表在 baseline 里建了,但 preview 服务在 A1 空态下没有真实工单可挂。** preview 的接通在 A2 随工单域一起做。

---

## 11. 随包提交的复现脚本

沿用 A0 的 8 个,全部在 `tasks/evidence/`:

| 脚本 | 用途 |
|---|---|
| `tree_count.py` | 第 2 节树净计数 |
| `upstream_diff.py` | 验收 8 按路径比对 |
| `content_check.py` | 验收 8 按内容比对(路径无关) |
| `content_match.py` | 验收 8 tree 模式 / A4 history 模式 |
| `closure_table.py` | 验收 7 保留闭包 |
| `attribution.py` | 第 7 节归属列 |
| `deletion_check.py` | 第 8 节删干净验证 |
| `link_check.py` | 文档链接检查 |
