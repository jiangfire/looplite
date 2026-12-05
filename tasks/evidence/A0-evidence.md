# Task A0 证据包:大删到骨架

> **判读对象**:A0 完成后的最终树(工作树内容),不含 git 历史。
> **上游基准 revision**:`1c48c25293147337c9d8ff9ef1fd6b923140a810`(上游本地副本 HEAD)。
> **比对方法**:先规范化行尾符(上游 CRLF、looplite LF),再还原 `looplite`→`agentflow`、
> `LOOPLITE_`→`AGENTFLOW_` 两类改名,然后逐字节比对。比对脚本随证据包提交:
> `tasks/evidence/upstream_diff.py`(与 A4 验收第 1 条同一份)。

---

## 1. 提交与远端

| 项 | 值 |
|---|---|
| A0 代码提交 | `eaa19cf0dbb2926c6e096fb320aa3be2e3abdd43` |
| 提交信息 | `refactor(A0): 大删到骨架——删上游执行面与前端,保留面逐文件重写,上游逐字代码清零` |
| 提交前 tip | `d8927500f60dcdedf368ee64f8e992c914aea0c0` —— tasks: 裁决 preview 路线为甲,按符号重列 domain/repo 保留清单,补 A0 验收第 8 条 |
| origin tip | `ec3a0c7394310d961bf05477a4a33068604a595b` —— tasks: rewrite plan for reversed positioning (task board + resource hub, no CLI invocation) |
| 推送 | **未推送**。A4 拥有历史重写与强推;A0 只在本地提交。本地比 origin 领先 4 个 commit(`git log --oneline origin/main..HEAD`) |
| A0 diff 规模 | 2990 files changed, 7398 insertions(+), 737318 deletions(-) |

**证据包提交**紧随 A0 代码提交之后(`git log --oneline -2` 可查),只含本证据包、
`tasks/todo.md` 的清单行、`tasks/plan.md` 的 A.6.1 落地偏差记录与两个新增复现脚本,
不改动 A0 树的任何代码或配置。

> **上游代码仍存在于公开历史,尚未清除。**本提交之前的 `07bab9c` 导入 commit 仍把上游
> 3066 文件 / 775073 行推入公开历史,可用 `git show 07bab9c:<path>` 取回。历史剔除由
> Task A4 负责(A4 验收第 1 条用与本包同一份比对脚本,判读规则见 `tasks/plan.md`
> A4 验收第 1 条的判读说明)。

---

## 2. 树净计数(实测)

测量脚本:`tasks/evidence/tree_count.py`,同一份脚本、同一口径测前后。

| 口径 | 之前(`d892750`) | 之后(`eaa19cf`) | 变化 |
|---|---|---|---|
| GO 文件数 | 1529 | 82 | −1447(−94.6%) |
| GO 行数 | 328097 | 13566 | −314531(−95.9%) |
| 前端文件数 | 680 | 7 | −673(−99.0%) |
| 前端行数 | 349994 | 663 | −349331(−99.8%) |
| 其它文件数 | 776 | 33 | −743(−95.8%) |
| 树内文件总数 | 2985 | 122 | −2863(−95.9%) |

口径定义:按文件后缀计。GO = `.go`;前端 = `.js/.jsx/.mjs/.cjs/.ts/.tsx/.css/.scss/.less/.html/.htm/.vue/.svelte/.astro`;
其余归「其它」。行数 = 字节流中 `\n` 的个数,末行无换行时补 1。

复现:

```bash
python tasks/evidence/tree_count.py --ref d892750
python tasks/evidence/tree_count.py --ref eaa19cf
```

---

## 3. 构建、静态检查与测试

```
$ go build ./...
exit=0

$ go vet ./...
exit=0

$ go test ./... -p=1 -count=1
ok  	looplite/cmd/looplite	0.379s
?   	looplite/cmd/looplite-mcp	[no test files]
ok  	looplite/docs/api	0.309s
?   	looplite/internal/apperr	[no test files]
?   	looplite/internal/application	[no test files]
?   	looplite/internal/authsession	[no test files]
ok  	looplite/internal/config	0.263s
ok  	looplite/internal/credcrypt	0.275s
ok  	looplite/internal/cronexpr	0.279s
?   	looplite/internal/domain	[no test files]
ok  	looplite/internal/fslock	0.284s
?   	looplite/internal/httpapi	[no test files]
ok  	looplite/internal/mcpclient	0.674s
ok  	looplite/internal/mcpserver	0.639s
ok  	looplite/internal/preview	0.780s
?   	looplite/internal/repo	[no test files]
?   	looplite/internal/testutil	[no test files]
?   	looplite/web	[no test files]
exit=0

$ gofmt -l .
exit=0   (空列表 = 全部已格式化)
```

---

## 4. 验收 1–8 逐条结果

### 验收 1 —— build / vet 绿

**通过。**`go build ./...` 与 `go vet ./...` 均 exit=0(第 3 节)。骨架自洽可编译。

### 验收 2 —— 文件数与行数实测

**通过。**见第 2 节,前后两栏都是同一脚本的实测数字。

### 验收 3 —— 厂商零保留(四条 grep)

**grep 1(厂商名)**
命令:`grep -rniE "codebuddy|zcode|antigravity|cursor_models|runner_login_claude|claude_install|provider_claude|claude_endpoint" --include="*.go" --include="*.js" --include="*.sql" --include="*.md" .`

命中 24 处,全部落在**决策记录与本证据包**里,平台代码零命中:

| 文件 | 命中数 | 理由 |
|---|---|---|
| `tasks/plan.md` | 22 | 决策记录:D31/D17 的裁决原文、验收 3 的 grep 定义本身、以及「上游曾有哪些厂商专件」的清单。属于许可与归属说明文档,按验收 3 第三条的例外保留 |
| `tasks/todo.md` | 1 | 决策记录:「删 internal/repo/codebuddy_sponsor.go 与 internal/repo/adapter.go」这条待办 |
| `tasks/evidence/A0-evidence.md` | 1 | 本证据包自身的说明文字 |

`*.go` / `*.js` / `*.sql` 下 **0 命中**。

**grep 2(沙箱)**
命令:`grep -rniE "sandbox" --include="*.go" .`

命中 1 处,就是验收 3 明文豁免的那一条:

| 文件:行号 | 内容 | 理由 |
|---|---|---|
| `internal/preview/gateway.go:226` | `"sandbox allow-scripts allow-forms allow-modals allow-downloads allow-same-origin; ..."` | Content-Security-Policy 指令名,写在 CSP 头字符串里。它不是沙箱驱动、沙箱配置或沙箱迁移;浏览器按该指令执行页面隔离 |

**grep 3(厂商名不得作为一等公民标识)**
平台代码里没有厂商名充当常量名、结构体名、配置键、路由段或 DB 枚举值。实测:在
`*.go` / `*.js` / `*.sql` 全树搜 `codebuddy|zcode|antigravity|deepseek|kimi|claude|cursor`,
唯一命中是 `internal/cronexpr/cron.go:190-192` 的局部变量 `cursor`(游标),与厂商无关。

**grep 4(不得随包分发厂商默认配置文件)**
实测:`find . \( -name ".claude" -o -name ".codebuddy" -o -name ".cursor" -o -name ".codex" -o -name ".antigravity" -o -name ".zcode" -o -name "settings.json" \)` → **0 命中**。

### 验收 4 —— 无空壳包、无残留 import、无孤儿依赖

- **空目录**:`find . -type d -empty`(排除 `.git`)→ 0 个。
- **空壳包**:`go list ./...` 列出 17 个包。逐包的 importer 计数(`grep -rl "looplite/internal/<pkg>"`):

  | 包 | importer 数 | 说明 |
  |---|---|---|
  | `cmd/looplite` | — | 入口包 |
  | `cmd/looplite-mcp` | — | 入口包 |
  | `docs/api` | 1(`internal/httpapi`) | |
  | `internal/apperr` | 1(`internal/httpapi`) | |
  | `internal/application` | 5 | |
  | `internal/authsession` | 1(`cmd/looplite`) | |
  | `internal/config` | 1(`cmd/looplite`) | |
  | `internal/credcrypt` | 5 | |
  | `internal/cronexpr` | **0** | 见第 9 节「已知缺口」 |
  | `internal/domain` | 12 | |
  | `internal/fslock` | **0** | 见第 9 节 |
  | `internal/httpapi` | 1(`cmd/looplite`) | |
  | `internal/mcpclient` | **0** | 见第 9 节 |
  | `internal/mcpserver` | 1(`cmd/looplite-mcp`) | |
  | `internal/preview` | 2(`cmd/looplite`、`internal/httpapi`) | |
  | `internal/repo` | 2(`cmd/looplite`、`internal/httpapi`) | |
  | `internal/testutil` | 2(仅 `internal/preview` 的测试) | |
  | `web` | 1(`internal/httpapi`) | |

  三个 0 importer 的包是**按 A.6 保留清单有意留下的**,不是空壳包(每个包都有测试与
  完整实现),理由与最小保留形态见第 9 节,请监督复核。
- **go mod tidy**:`go mod tidy` 连跑两次,两次产出完全一致;`go.mod`/`go.sum` 的改动
  已在 A0 提交里(移除了上游专用的 `creack/pty`、`disintegration/imaging`、
  `gorilla/websocket`、`zalando/go-keyring`、`godbus/dbus/v5`、`danieljoos/wincred`,
  并把 `go-sql-driver/mysql`、`pelletier/go-toml/v2`、`golang.org/x/crypto`、
  `golang.org/x/net`、`golang.org/x/text` 降为 indirect)。当前树上再跑 `go mod tidy`
  不产生任何 diff。

### 验收 5 —— 上游逐字代码清零

```
$ python tasks/evidence/upstream_diff.py
baseline_rev=1c48c25293147337c9d8ff9ef1fd6b923140a810
checked=97
verbatim_identical=0
substantively_equivalent=0
not_in_upstream=25
```

**通过。**97 个上游同构文件逐字相同 0 个、忽略模块改名后仍实质等同 0 个。

说明:`checked=97` 是树里能在上游基准 revision 找到同名路径的文件数;`not_in_upstream=25`
是 looplite 自有的文件(原生新写或位置改写)。两个计数口径的差一条:`upstream_diff.py`
按目录走,跳过整个 `.codegraph/`(本地索引目录);`attribution.py` 走 `git ls-files`,把
`.codegraph/.gitignore` 算进去,所以第 7 节的原生文件数是 26。两者对「上游同构文件」的
判定完全一致(97)。

唯一与上游逐字相同的内容是 `licenses/LoopForge-LICENSE` —— 它是上游 `LICENSE`(MIT 原文)
的逐字副本(3517 字节,规范化行尾后与上游 `LICENSE` 完全一致),按 D33 随件保留。它不在本
计数里,原因是它在 looplite 树里的路径 `licenses/LoopForge-LICENSE` 在上游不存在(按路径
比对),而且它是许可声明文本而不是代码。

### 验收 6 —— 许可声明

**通过。**

| 项 | 处置 |
|---|---|
| `licenses/LoopForge-LICENSE` | **保留**,内容是上游 MIT 原文的逐字副本(3517 字节,规范化行尾后与上游 `LICENSE` 完全一致) |
| 根 `LICENSE` | **保留不动**(Apache-2.0,来自 Initial commit) |
| README License 段 | **改写**:「LoopLite is licensed under Apache-2.0. It is derived from the LoopForge project, whose portions remain under the MIT license — see licenses/LoopForge-LICENSE and THIRD_PARTY_NOTICES.md.」 |
| `THIRD_PARTY_NOTICES.md` | **重写**:删掉指向树内不存在的 `local/.codebuddy|.claude|.codex|.cursor/skills/...` 的 Superpowers 条目;删掉 `web/monaco`、`web/vscode-web`、`web/vendor` 的条目(随件一并删除);只保留树内实际存在的第三方依赖声明与自研 web 壳说明;末段写明派生自 Tencent LoopForge(MIT)、派生关系记于 `licenses/LoopForge-LICENSE`、根 `LICENSE` 覆盖 looplite 自有代码 |
| 保留的 vendored 件 | A0 末树内没有 vendored 第三方件(`web/vendor`、`web/monaco`、`web/vscode-web` 已随前端工程删除),故无随件许可需保留 |
| `.gitleaks.toml` | 重写:`useDefault = true` + 空的路径白名单(原白名单引用的 `web/monaco/`、`web/vscode-web/`、`upstream(-overrides)?.json` 在本树均不存在) |

### 验收 7 —— 证据包标注上游历史未清除

**通过。**见第 1 节与第 9 节第 2 条。

### 验收 8 —— 保留闭包自洽

`python tasks/evidence/closure_table.py .`

```
cmd/looplite          -> internal/authsession, internal/config, internal/credcrypt,
                         internal/httpapi, internal/preview, internal/repo
cmd/looplite-mcp      -> internal/mcpserver
docs/api              -> (无)
internal/apperr       -> (无)
internal/application  -> (无)
internal/authsession  -> internal/domain
internal/config       -> (无)
internal/credcrypt    -> (无)
internal/cronexpr     -> (无)
internal/domain       -> (无)
internal/fslock       -> (无)
internal/httpapi      -> docs/api, internal/apperr, internal/preview, internal/repo, web
internal/mcpclient    -> (无)
internal/mcpserver    -> docs/api, internal/application
internal/preview      -> internal/domain, internal/repo(仅测试), internal/testutil(仅测试)
internal/repo         -> internal/credcrypt, internal/domain
internal/testutil     -> (无)
web                   -> (无)
```

**通过。**每一行的直接内部依赖都落在 A.6 保留清单内,无清单外依赖。

---

## 5. D 编号执行对照

| D | 内容 | A0 落地 |
|---|---|---|
| D2 | module `looplite`、env `LOOPLITE_`、cmd `looplite` / `looplite-mcp` | 已落地。`cmd/agentflow` → `cmd/looplite`,`cmd/agentflow-mcp` → `cmd/looplite-mcp`;全树无 `AGENTFLOW_` 残留 |
| D3 | SQLite 为主存储;代码只做连接 + AutoMigrate 增量 DDL,基线/迁移/seed 走 `migrations/` SQL | 已落地。`repo.Open()` 只连接 + AutoMigrate;`migrations/` 只剩 `README.md`(手动 SQL 脚本约定),上游迁移脚本全删;代码内无 seed/ensureXxx |
| D5 | 交付通道全删(MR/PR 适配器、DeliveryRepo) | 已落地。`internal/repo` 只留 users/tokens/previews,无 delivery |
| D6 | managedcli 立即删除 | 已落地。`internal/managedcli` 整个删除;`cmd/looplite/cli.go` 删除 |
| D7 | schedule 部分保留 | 部分落地(按 D13/D19 裁剪)。`internal/schedule` 删除,`internal/cronexpr` 保留给 A2 的定时生成工单 |
| D8 | 前端重做,web 只留工单/需求/资源/关口视图 | A0 阶段:`web/` 只剩最小静态壳(登录页 + 空 index + boot 脚本 + favicon.svg);A2 重做 |
| D9 | preview(产出预览)保留 | 已落地。`internal/preview` 按路线甲瘦身重写,preview 改挂工单(`WorkOrderPreview`) |
| D12 | gatemcp / gitwork / procwatch 全删 | 已落地。三个包整目录删除 |
| D13 | schedule 中与执行器耦合的部分删 | 已落地。`internal/schedule` 整包删除 |
| D14 | 保留 internal/mcpclient | 已落地。`internal/mcpclient` 8 个文件全部重写,导出 API 与上游一致,`go test` 通过;当前无 importer,消费者在 A2(资源仓库校验 MCP 定义) |
| D15 | 流程域独立成 internal/workflow | A2 范围。`internal/domain/workflow.go` 按 A.6.1 裁剪保留 |
| D16 | 资源仓库存三类:CLI 配置模板 / skills / MCP 服务定义 | 类型已落地(`internal/domain/resource.go`:三类常量 + `ResourceVersion` + `MCPProbeResult`),仓库本身在 A2 |
| D17 | ~~CodeBuddy 降为普通 CLI 配置项~~ | **被 D31 取代**,连降级保留都不做,全删 |
| D18 | 工单认领用 CAS | A2 范围。`WorkOrder` 类型已落地(`internal/domain/workorder.go`),认领逻辑在 A2 |
| D19 | 定时能力保留:到点「生成工单」,不派活 | 部分落地。`internal/cronexpr` 保留并重写(与上游行为对拍一致);定时规则 CRUD 与触发在 A2 |
| D20 | 工单 = 新实体 `WorkOrder`,不复用 Issue | 已落地类型层。`internal/domain/workorder.go`;Issue 相关代码随上游删除 |
| D21 | 回写按协同需要设计:协同面七件套 | A2 范围(类型已预留,见 workorder.go) |
| D22 | 人工关口单路径 | A2 范围。`domain.VerificationGate` 保留 |
| D23 | 资源仓库三类统一版本化,领单时快照版本 | 类型层已落地(`ResourceVersion.Current` / `ResourceRef`) |
| D24 | 通知用拉取式,不做 IM 推送 | A2 范围(上游通知代码随删除) |
| D25 | 流程指标底座改为工单事件与节点流转 | 部分落地。`WorkflowMetrics` / `WorkflowNodeMetric` 保留并改按工单口径;事件表在 A2 |
| D26 | 工单锁定 FlowTemplateVersion | 类型层已落地(`WorkflowDefinition.SourceTemplateVersion` / `DefinitionRevision`) |
| D27 | 流程模板库六条模板 | A2 范围 |
| D28 | 自优化风险判定用规则引擎 | A3 范围 |
| D29 | 低风险自动生效 + 高风险人工确认 | A3 范围 |
| **D30** | **整体推倒重建:先大删到骨架,再在骨架上按规格重建三域** | **A0 执行本决策**。见第 2 节净计数 |
| **D31** | **厂商专用代码零保留** | **已落地**,见验收 3 四条 grep |
| **D32** | **平台只存配置不认厂商:CLI 配置为用户自备的 opaque 内容** | **已落地**。`internal/domain/resource.go` 的 `ResourceVersion.Content` 是 `any` —— 平台不解析内容;`internal/preview` 不再做任何 CLI/厂商探测 |
| **D33** | **上游 MIT 声明保留(不作废)** | **已落地**,见验收 6 |

---

## 6. 偏差声明

相对 `tasks/plan.md` 的 A.6 保留清单,A0 有 6 处偏差。全部列出,不含隐含处置。

**偏差 1 —— `internal/domain` 多出 `resource.go`(清单外新增文件)。**
理由:D16 要求资源仓库存三类资源(CLI 配置模板 / skills / MCP 服务定义),D14 要求保留
`internal/mcpclient` 用于校验 MCP 服务定义。若没有类型落点,这两条 D 在 A0 树里没有任何
载体,`internal/mcpclient` 会变成无来由的孤包。最小保留形态:1 个文件、42 行,只含三个
类型常量(`cli_config` / `skill` / `mcp_server`)、`ResourceRef`、`ResourceVersion`、
`MCPProbeResult`。内容不解析、不安装、不运行(A2 再接仓储)。

**偏差 2 —— `internal/domain/workflow.go` 把上游 `RunSummary` 改名为 `OrderSummary`,
`RecentRuns` 改名 `RecentOrders`。**
理由:A.6.1 的保留符号表逐字列了 `RunSummary`,但 D20/D30 已把「run」这个概念从平台里
去掉(run 表、run repo、run 绑定全部随 A0 删除),留着 `RunSummary` 会让指标聚合读起来像
还在统计执行。字段一一对应,只有名字变。保留形态:`OrderSummary` 7 字段。

**偏差 3 —— `internal/repo/repo.go` 删掉上游的 `Store.StorageInfo()`。**
理由:`AGENTS.md` 的 repo 层规则 1 明文规定「`Store` 只做两件事:组合各领域 Repo 与
连接生命周期(`Open`/`Close`)」,A.6.2 的 `repo.go` 保留符号表也不含 `StorageInfo`。
替代:启动日志改由 `cmd/looplite/main.go` 自己的 `storageDriver(dsn)` 打印驱动名,不新增
`Store` 方法。

**偏差 4 —— `internal/application.PublicOperations()` 返回空清单。**
理由:`tasks/plan.md` A0 验收的删除清单写的是「删 internal/application 操作清单(只留骨架
类型)」,只留骨架类型即操作清单为空。后果:MCP 出口在 A0 末发布 **0 个工具**,
`tools/list` 返回空数组而不报错,`tools/call` 报未知工具。这是骨架期的已知状态,不是缺陷;
A2 三域重建时随操作一起回来。

**偏差 5 —— 计划未逐项列举、但按 D30 整体清除的上游部署面。**
`start.sh`、`compose.yaml`、`compose.dev.yaml`、`Dockerfile`、`deploy/`、`e2e/`、
`scripts/`、`skills/`、`local/`、`third_party/`、`webtest/`、`.github/`、
`cmd/looplite-gate-mcp`、`migrations/` 下的上游 SQL 脚本、`web/monaco`、
`web/vscode-web`、`web/vendor`、`web/previewui`、`chatbot/` 全部删除。理由:D30 的
「大删到骨架」覆盖整个上游部署与运行面;这些路径在删完后没有任何 looplite 侧消费者,
留着即空壳目录或失效脚本。

**偏差 6 —— `internal/config` 保留上游的角色字段,当前没有消费者。**
`Endpoints` 结构体里仍有 `Role`、`ControlURL`、`ControlToken`、`WorkerFallbackURL`、
`AgentToolGateway`、`CollectorBase` 与对应的 `LOOPLITE_CONTROL_URL`、
`LOOPLITE_CONTROL_TOKEN`、`LOOPLITE_WORKER_URL`、`LOOPLITE_PLATFORM_MCP_URL`、
`LOOPLITE_PLATFORM_MCP_TOKEN`、`LOOPLITE_AGENT_TOOL_GATEWAY_URL`。理由:`internal/config`
在 A.6 保留清单里整体保留并已按「Endpoints 字段与函数签名不变」的契约重写(与上游做
过行为对拍),A0 末只有 `api` 角色在跑,`worker` / 控制面 / 平台 MCP 角色随 A1 的进程
角色拆分复用或再裁。这些字段不是厂商专件(D31 不涉及)。

---

## 7. 归属列

`python tasks/evidence/attribution.py .`

口径:路径在上游基准 revision 存在 → `upstream-derived`(必须重写,逐字节不等);
不存在 → `looplite-native`。文件清单取自 `git ls-files`(含未跟踪且未忽略的文件),
所以 `.codegraph/.gitignore` 也算在内 —— 这就是本节的 26 与验收 5 的 25 差一条的原因。

**upstream-derived:97**(全部已在 A0 逐文件重写,验收 5 实测逐字相同 0、实质等同 0)

```
.dockerignore  <-  .dockerignore
.env.example  <-  .env.example
.gitattributes  <-  .gitattributes
.gitignore  <-  .gitignore
.gitleaks.toml  <-  .gitleaks.toml
AGENTS.md  <-  AGENTS.md
CHANGELOG.md  <-  CHANGELOG.md
CODE_OF_CONDUCT.md  <-  CODE_OF_CONDUCT.md
CONTRIBUTING.md  <-  CONTRIBUTING.md
CONTRIBUTING.zh-CN.md  <-  CONTRIBUTING.zh-CN.md
LICENSE  <-  LICENSE
Makefile  <-  Makefile
README.md  <-  README.md
README.zh-CN.md  <-  README.zh-CN.md
SECURITY.md  <-  SECURITY.md
SECURITY.zh-CN.md  <-  SECURITY.zh-CN.md
THIRD_PARTY_NOTICES.md  <-  THIRD_PARTY_NOTICES.md
cmd/looplite-mcp/main.go  <-  cmd/agentflow-mcp/main.go
cmd/looplite/handover.go  <-  cmd/agentflow/handover.go
cmd/looplite/handover_test.go  <-  cmd/agentflow/handover_test.go
cmd/looplite/main.go  <-  cmd/agentflow/main.go
cmd/looplite/main_test.go  <-  cmd/agentflow/main_test.go
design.md  <-  design.md
docs/api/embed.go  <-  docs/api/embed.go
docs/api/openapi.yaml  <-  docs/api/openapi.yaml
docs/api/openapi_test.go  <-  docs/api/openapi_test.go
go.mod  <-  go.mod
go.sum  <-  go.sum
internal/apperr/apperr.go  <-  internal/apperr/apperr.go
internal/application/operations.go  <-  internal/application/operations.go
internal/config/endpoints.go  <-  internal/config/endpoints.go
internal/config/endpoints_env_test.go  <-  internal/config/endpoints_env_test.go
internal/config/endpoints_test.go  <-  internal/config/endpoints_test.go
internal/credcrypt/keyring.go  <-  internal/credcrypt/keyring.go
internal/credcrypt/keyring_test.go  <-  internal/credcrypt/keyring_test.go
internal/cronexpr/cron.go  <-  internal/cronexpr/cron.go
internal/cronexpr/cron_test.go  <-  internal/cronexpr/cron_test.go
internal/domain/catalog.go  <-  internal/domain/catalog.go
internal/domain/preview.go  <-  internal/domain/preview.go
internal/domain/user.go  <-  internal/domain/user.go
internal/domain/verification.go  <-  internal/domain/verification.go
internal/domain/workflow.go  <-  internal/domain/workflow.go
internal/httpapi/server.go  <-  internal/httpapi/server.go
internal/mcpclient/call_test.go  <-  internal/mcpclient/call_test.go
internal/mcpclient/client.go  <-  internal/mcpclient/client.go
internal/mcpclient/client_test.go  <-  internal/mcpclient/client_test.go
internal/mcpclient/mcpclient_cases_test.go  <-  internal/mcpclient/mcpclient_cases_test.go
internal/mcpclient/protocol_upgrade_test.go  <-  internal/mcpclient/protocol_upgrade_test.go
internal/mcpclient/session_generation_test.go  <-  internal/mcpclient/session_generation_test.go
internal/mcpclient/transport.go  <-  internal/mcpclient/transport.go
internal/mcpclient/transport_test.go  <-  internal/mcpclient/transport_test.go
internal/mcpserver/mcpserver_cases_test.go  <-  internal/mcpserver/mcpserver_cases_test.go
internal/mcpserver/schema.go  <-  internal/mcpserver/schema.go
internal/mcpserver/schema_helpers_test.go  <-  internal/mcpserver/schema_helpers_test.go
internal/mcpserver/schema_test.go  <-  internal/mcpserver/schema_test.go
internal/mcpserver/server.go  <-  internal/mcpserver/server.go
internal/mcpserver/server_test.go  <-  internal/mcpserver/server_test.go
internal/mcpserver/tool_response.go  <-  internal/mcpserver/tool_response.go
internal/preview/archive.go  <-  internal/preview/archive.go
internal/preview/archive_cas_test.go  <-  internal/preview/archive_cas_test.go
internal/preview/archive_tarzst_test.go  <-  internal/preview/archive_tarzst_test.go
internal/preview/archive_test.go  <-  internal/preview/archive_test.go
internal/preview/backend_intercept.js  <-  internal/preview/backend_intercept.js
internal/preview/config.go  <-  internal/preview/config.go
internal/preview/config_env_int_test.go  <-  internal/preview/config_env_int_test.go
internal/preview/contains_index_test.go  <-  internal/preview/contains_index_test.go
internal/preview/download.go  <-  internal/preview/download.go
internal/preview/download_member_test.go  <-  internal/preview/download_member_test.go
internal/preview/download_test.go  <-  internal/preview/download_test.go
internal/preview/extract_member_test.go  <-  internal/preview/extract_member_test.go
internal/preview/gateway.go  <-  internal/preview/gateway.go
internal/preview/gateway_test.go  <-  internal/preview/gateway_test.go
internal/preview/head_insert_test.go  <-  internal/preview/head_insert_test.go
internal/preview/history_shim.js  <-  internal/preview/history_shim.js
internal/preview/path.go  <-  internal/preview/path.go
internal/preview/preview_cases_test.go  <-  internal/preview/preview_cases_test.go
internal/preview/repository.go  <-  internal/preview/repository.go
internal/preview/service.go  <-  internal/preview/service.go
internal/preview/service_cases_test.go  <-  internal/preview/service_cases_test.go
internal/preview/store.go  <-  internal/preview/store.go
internal/preview/store_db.go  <-  internal/preview/store_db.go
internal/preview/tar_member_test.go  <-  internal/preview/tar_member_test.go
internal/repo/automigrate.go  <-  internal/repo/automigrate.go
internal/repo/models.go  <-  internal/repo/models.go
internal/repo/opentest.go  <-  internal/repo/opentest.go
internal/repo/payload.go  <-  internal/repo/payload.go
internal/repo/previews.go  <-  internal/repo/previews.go
internal/repo/repo.go  <-  internal/repo/repo.go
internal/repo/tokens.go  <-  internal/repo/tokens.go
internal/repo/users.go  <-  internal/repo/users.go
web/boot-theme.js  <-  web/boot-theme.js
web/boot.js  <-  web/boot.js
web/embed.go  <-  web/embed.go
web/favicon.svg  <-  web/favicon.svg
web/index.html  <-  web/index.html
web/login.html  <-  web/login.html
web/login.js  <-  web/login.js
```

**looplite-native:26**(A0 新写或位置改写)

```
tasks/evidence/A0-evidence.md
.codegraph/.gitignore
cmd/looplite/handover_unix_test.go
internal/authsession/authsession.go
internal/domain/resource.go
internal/domain/workorder.go
internal/fslock/fslock.go
internal/fslock/fslock_test.go
internal/fslock/fslock_unix.go
internal/fslock/fslock_windows.go
internal/mcpserver/tool_response_test.go
internal/preview/hardlink_unix.go
internal/preview/hardlink_windows.go
internal/repo/credentials.go
internal/repo/pagination.go
internal/testutil/testutil.go
licenses/LoopForge-LICENSE
migrations/README.md
tasks/evidence/attribution.py
tasks/evidence/closure_table.py
tasks/evidence/deletion_check.py
tasks/evidence/link_check.py
tasks/evidence/tree_count.py
tasks/evidence/upstream_diff.py
tasks/plan.md
tasks/todo.md
```

---

## 8. 删除「删干净」验证

`python tasks/evidence/deletion_check.py .`

上游基准 revision 的树里共 4077 个文件;looplite 树里还找得到上游对应物的只有 97 个
(即第 7 节的 upstream-derived 清单),其余 3980 个上游文件在树内**没有任何对应物**。

上游顶层树里**完全没有幸存者**(整树删除)的有 14 个:

```
.github          deploy         skills         third_party
Dockerfile       e2e            start.sh       webtest
chatbot          local          scripts
compose.dev.yaml migrations
compose.yaml
```

逐项对照「计划声称要删的东西」:

| 计划项 | 树内状态 |
|---|---|
| `internal/runtime` / `internal/engine` / `internal/gitwork` / `internal/managedcli` / `internal/gatemcp` / `internal/procwatch` / `internal/schedule` | 目录不存在 |
| `internal/httpapi` 除 `server.go` 外的全部文件 | 不存在 |
| `internal/domain` 除 5 个保留文件外的全部(含 `_test.go`) | 不存在 |
| `internal/repo` 除 A.6.2 表内文件外的全部 | 不存在 |
| `internal/application` 操作清单 | 已清空(只留 `Operation` 类型) |
| `internal/preview` 的 `repository_build.go` / `picker.go` / `devserver.go` | 不存在 |
| `web/previewui` | 不存在 |
| `web/` 除最小静态壳外 | 不存在(`web/` 现存 7 个文件) |
| `chatbot/` | 不存在 |
| `migrations/` 上游 SQL | 不存在(只剩 `README.md`) |
| `docs/scripts/skills` 上游部分 | `docs/` 只剩 `docs/api/`;`scripts/`、`skills/` 整树不存在 |
| `cmd/looplite-gate-mcp` | 不存在 |
| `cmd/agentflow` → `cmd/looplite`、`cmd/agentflow-mcp` → `cmd/looplite-mcp` | 已改名 |
| `internal/repo/codebuddy_sponsor.go` / `internal/repo/adapter.go` | 不存在 |
| `web/monaco` / `web/vscode-web` / `web/vendor` | 不存在(许可条目同批清理) |

其它卫生项:

- 空目录:0 个。
- 文档相对链接:`python tasks/evidence/link_check.py .` → `checked=35 broken=0`。
- `web/embed.go` 的 embed 清单与 `web/` 实际文件一一对应(7 个文件,清单 6 项 + `embed.go` 自身不入清单)。

---

## 9. 未完成 / 已知缺口

**1. 三个保留但当前没有 importer 的包。**按监督要求在此列出理由与最小保留形态,请复核;
**执行方不自行决定删除**。

| 包 | 保留理由 | 最小保留形态 | 计划中的消费者 |
|---|---|---|---|
| `internal/cronexpr` | D19:定时能力保留,到点「生成工单」,不派活 | 1 个实现文件 + 1 个测试文件,cron 表达式解析与 `Matches`/`Next` 语义与上游一致(已做对拍) | A2 的定时生成工单 |
| `internal/fslock` | D3/A1:跨进程状态文件锁(单节点部署里 SQLite 之外的协调点) | 4 个文件:`fslock.go`(接口)+ `fslock_unix.go` / `fslock_windows.go`(平台实现)+ `fslock_test.go` | A1 骨架自洽 |
| `internal/mcpclient` | D14:资源仓库要校验 MCP 服务定义可用 | 8 个文件(2 个实现 + 6 个测试),导出 API 与上游一致,`go test` 通过 | A2 资源仓库 |

**2. 上游代码仍存在于公开历史,尚未清除。**`07bab9c` 导入 commit 仍把上游 3066 文件 /
775073 行推入公开历史。GitHub 侧旧对象与旧引用也不会因强推立即物理清除(需等 GC 或联系
支持)。本证据包不宣称「已彻底清除」。历史剔除是 Task A4 的范围,其验收第 1 条用与本包
同一份 `tasks/evidence/upstream_diff.py`,判读规则见 `tasks/plan.md`。

**3. A0 末没有可用的认证层。**`internal/httpapi` 只剩 `server.go`,登录路由
(`POST /api/auth/password`)随上游 auth handler 一起删除。`web/login.js` 已按该契约写好
(POST `{"login":…,"password":…}`,401/403/429 分别映射中文文案),但当前页面上会落到通用失败
文案。认证层随 A1 重建后生效。

**4. MCP 出口发布 0 个工具。**见第 6 节偏差 4。

**5. `internal/repo` 没有测试文件。**`internal/repo/opentest.go`(`OpenTest` /
`seedTestDefaults`)按 A.6.2 保留,当前没有测试调用它 —— A1 落地 SQLite 与工单表时才有
消费方。

**6. `internal/domain` 的 `resource.go` 里的 `ResourceVersion` / `ResourceRef` /
`MCPProbeResult` 暂无消费方。**见第 6 节偏差 1。

**7. `internal/config` 的 worker / 控制面 / 平台 MCP 角色字段暂无消费方。**见第 6 节偏差 6。

---

## 10. 随包提交的复现脚本

| 脚本 | 用途 |
|---|---|
| `tasks/evidence/upstream_diff.py` | 验收 5(工作树逐字清零)与 A4 验收 1(历史剔除)同一份比对脚本 |
| `tasks/evidence/closure_table.py` | 验收 8(保留闭包逐包直接内部依赖) |
| `tasks/evidence/attribution.py` | 第 7 节归属列 |
| `tasks/evidence/tree_count.py` | 第 2 节树净计数 |
| `tasks/evidence/deletion_check.py` | 第 8 节删除「删干净」验证 |
| `tasks/evidence/link_check.py` | 文档相对链接可解析性 |
