# Task A0 证据包:大删到骨架

> **判读对象**:A0 完成后的最终树(工作树内容),不含 git 历史。
> **上游基准 revision**:`1c48c25293147337c9d8ff9ef1fd6b923140a810`(上游本地副本 HEAD)。
> **比对方法**:两套,都随证据包提交。
> ① **按路径**:`tasks/evidence/upstream_diff.py` —— 先规范化行尾符(上游 CRLF、looplite LF),
> 再还原 `looplite`→`agentflow`、`LOOPLITE_`→`AGENTFLOW_` 两类改名,然后逐字节比对。
> ② **按内容(路径无关)**:`tasks/evidence/content_check.py` —— 取上游基准 revision 的全部
> 4077 个 blob,逐个在 looplite 全树里找字节相同项;上游文件若在 looplite 换了路径,按路径
> 比对会落进「not_in_upstream」而漏检,按内容比对能补上这个洞。
> ③ 历史对象集用同一套逻辑:`tasks/evidence/content_match.py --mode history`(供 A4 验收第 1 条)。

---

## 1. 提交与远端

| 项 | 值 |
|---|---|
| A0 代码提交 | `eaa19cf` — `refactor(A0): 大删到骨架——删上游执行面与前端,保留面逐文件重写,上游逐字代码清零` |
| 证据包提交 | `ca6d022` — `docs(A0): 补 A0 证据包与清单,记 A6 保留面落地偏差` |
| 许可声明更正提交 | `de0f147` — `fix(A0): 按 Owner 裁决删除上游 MIT 声明,补路径无关的内容比对复核` |
| 证据补记提交 | `d7dd8c5` — `docs(A0): 证据包补记推送结果与 origin tip` |
| 归属列重排提交 | `e2aca11` — `docs(A0): 归属列按脚本当前输出重排,内容不变` |
| 提交前 tip | `d8927500f60dcdedf368ee64f8e992c914aea0c0` |
| origin tip(推送前) | `ec3a0c7394310d961bf05477a4a33068604a595b` |
| 推送 | **已推送**,三次普通 push,全部快进(非强推):①`ec3a0c7..de0f147` ②`de0f147..d7dd8c5` ③`d7dd8c5..e2aca11`。A4 拥有历史重写与强推;本次只把已落地的 commit 备份到远端 |
| origin tip(实测) | `e2aca1122ffc02000055d401b30b966957cc1440`,与本地 `main` 一致。实测命令 `git ls-remote --heads git@github.com:jiangfire/looplite.git` —— 该仓库的 fetch URL 是 https、push URL 是 SSH,本机 https 通道当时连接被重置,故校验走 push URL 的 SSH 通道。本文件所在提交紧随其后,一并推送 |
| A0 diff 规模 | `eaa19cf`:2990 files changed, 7398 insertions(+), 737318 deletions(-) —— 其中 737318 行删除即本次大删;`de0f147`(许可声明更正 + 两个比对脚本):10 files changed, 512 insertions(+), 141 deletions(-) |

> **上游代码仍存在于公开历史,尚未清除。**`07bab9c` 导入 commit 仍把上游 3066 文件 /
> 775073 行推入公开历史,可用 `git show 07bab9c:<path>` 取回。历史剔除由 Task A4 负责
> (A4 验收第 1 条用 `content_match.py --mode history`,判读规则见 `tasks/plan.md`)。
> GitHub 侧旧对象与旧引用不会因强推立即物理清除(需等 GC 或联系支持),本包不宣称
> 「已彻底清除」。

---

## 2. 树净计数(实测)

测量脚本:`tasks/evidence/tree_count.py`,同一份脚本、同一口径测前后。文件清单口径为
`git ls-files`(含未跟踪且未忽略的文件),故 `.codegraph/.gitignore` 在内。

| 口径 | 之前(`d892750`) | 之后(`de0f147`) | 变化 |
|---|---|---|---|
| GO 文件数 | 1529 | 82 | -1447(-94.6%) |
| GO 行数 | 328097 | 13566 | -314531(-95.9%) |
| 前端文件数 | 680 | 7 | -673(-99.0%) |
| 前端行数 | 349994 | 663 | -349331(-99.8%) |
| 其它文件数 | 776 | 35 | -741(-95.5%) |
| 树内文件总数 | 2985 | 124 | -2861(-95.8%) |

口径定义:按文件后缀计。GO = `.go`;前端 = `.js/.jsx/.mjs/.cjs/.ts/.tsx/.css/.scss/.less/.html/.htm/.vue/.svelte/.astro`;
其余归「其它」。行数 = 字节流中 `\n` 的个数,末行无换行时补 1。

复现:

```bash
python tasks/evidence/tree_count.py --ref d892750
python tasks/evidence/tree_count.py --ref de0f147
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

命中全部落在**决策记录与本证据包**里,平台代码零命中:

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
  | `internal/cronexpr` | **0** | 见第 9 节(监督已裁决:保留) |
  | `internal/domain` | 12 | |
  | `internal/fslock` | **0** | 见第 9 节(监督已裁决:保留) |
  | `internal/httpapi` | 1(`cmd/looplite`) | |
  | `internal/mcpclient` | **0** | 见第 9 节(监督已裁决:保留,A2 须做薄复核) |
  | `internal/mcpserver` | 1(`cmd/looplite-mcp`) | |
  | `internal/preview` | 2(`cmd/looplite`、`internal/httpapi`) | |
  | `internal/repo` | 2(`cmd/looplite`、`internal/httpapi`) | |
  | `internal/testutil` | 2(仅 `internal/preview` 的测试) | |
  | `web` | 1(`internal/httpapi`) | |

  三个 0 importer 的包是**按 A.6 保留清单有意留下的**,不是空壳包(每个包都有测试与
  完整实现),裁决见第 9 节。
- **go mod tidy**:`go mod tidy` 连跑两次,两次产出完全一致;`go.mod`/`go.sum` 的改动
  已在 A0 提交里(移除了上游专用的 `creack/pty`、`disintegration/imaging`、
  `gorilla/websocket`、`zalando/go-keyring`、`godbus/dbus/v5`、`danieljoos/wincred`,
  并把 `go-sql-driver/mysql`、`pelletier/go-toml/v2`、`golang.org/x/crypto`、
  `golang.org/x/net`、`golang.org/x/text` 降为 indirect)。当前树上再跑 `go mod tidy`
  不产生任何 diff。

### 验收 5 —— 上游逐字代码清零

**按路径比对**:

```
$ python tasks/evidence/upstream_diff.py
baseline_rev=1c48c25293147337c9d8ff9ef1fd6b923140a810
checked=97
verbatim_identical=0
substantively_equivalent=0
not_in_upstream=26
```

**按内容比对(路径无关,交叉复核)**:

```
$ python tasks/evidence/content_check.py
looplite files scanned: 123
upstream blobs scanned: 4077

VERBATIM (byte-identical, any path): 0
EQUIVALENT (comment/whitespace-only, any path): 0
BINARY identical: 0
```

**通过。**两套方法都是 0。

计数口径说明:`upstream_diff.py` 的 `checked=97` 是树里能在上游基准 revision 找到同名
路径的文件数;`not_in_upstream=26` 是 looplite 自有的文件。两者与 `attribution.py` 的
97/27 差一条:内容比对按目录走、跳过整个 `.codegraph/`,`attribution.py` 走 `git ls-files`、
把 `.codegraph/.gitignore` 算进去。对「上游同构文件」的判定两套完全一致(97)。

**更正记录**:此前本包写「唯一与上游逐字相同的内容是 `licenses/LoopForge-LICENSE`,
按 D33 随件保留」。该文件已按 Owner 裁决删除(见验收 6),此句作废 —— 现在全树逐字相同
项为 **0**。删除前的内容比对实测为 `VERBATIM 2`(上游 `LICENSE` 与 `local/LICENSE` 两份
同源文本都指向 `licenses/LoopForge-LICENSE`),删除后归零;该对照已复现过,脚本原样可用。

### 验收 6 —— 许可声明(Owner 裁决:上游 MIT 声明全删)

**通过。**

| 项 | 处置 |
|---|---|
| `licenses/LoopForge-LICENSE` | **删除**;`licenses/` 目录随之消失(不留空目录) |
| 根 `LICENSE` | **保留不动**(Apache-2.0,来自 Initial commit `15a75c2`,与上游无关) |
| README License 段 | **改写**:LoopLite 自有代码按 Apache-2.0;由 LoopForge 派生且已重写;当前树无上游源码,上游 MIT 声明不再随附;派生关系指向 `THIRD_PARTY_NOTICES.md` 与 `CHANGELOG.md` |
| README.zh-CN.md 许可证段 | **同步改写**(同上,中文表述) |
| `CHANGELOG.md` | 首条记录改写:指向 LoopForge 上游仓库(MIT),并说明已重写、当前树不含上游源码 |
| `THIRD_PARTY_NOTICES.md` 派生段 | **同步改写**:删掉「MIT 声明保留在 `licenses/LoopForge-LICENSE`」的表述;改为说明派生关系、已重写、当前树无上游代码、声明不再随附;并如实标注上游导入仍在 git 历史、剔除由 A4 负责 |
| `THIRD_PARTY_NOTICES.md` Go modules 段 | **同步更正**:原文列的 WebSocket 库、TOML 解析器、平台 keyring、图像/加密/网络/文本包,在 `go mod tidy` 之后已不是直接依赖,改为按现 `go.mod` 的实际直接依赖表述 |
| 已失效的 Superpowers 条目 | 删除(`local/.codebuddy|.claude|.codex|.cursor/skills/...` 路径在导入时即被排除,树内不存在) |
| 保留的 vendored 件 | A0 末树内没有 vendored 第三方件(`web/vendor`、`web/monaco`、`web/vscode-web` 已随前端工程删除),故无随件许可需保留 |
| `.gitleaks.toml` | 重写:`useDefault = true` + 空的路径白名单(原白名单引用的 `web/monaco/`、`web/vscode-web/`、`upstream(-overrides)?.json` 在本树均不存在) |

**口径更正记录(须留档)**:监督在历史重写那条指令里写过「MIT 声明可全删是错的」,理由是
「派生物仍需随附原声明」,并据此把 D33 改成「保留」;执行方按该口径保留了
`licenses/LoopForge-LICENSE`。该推断与 Owner 已给的裁决(「MIT 声明可全删」)冲突,
经监督本人确认「Owner 裁决优先」后改回「全删」。事实依据:A0 完成后工作树内已无任何
上游逐字代码(验收 5 实测逐字 0、实质等同 0、二进制 0),上游代码清除后 MIT 声明在派生物
上无附着对象;A4 另把上游代码从 git 历史彻底剔除。`tasks/plan.md` 的 D33 一节已同步改回
并写明这段矛盾与更正。

### 验收 7 —— 证据包标注上游历史未清除

**通过。**见第 1 节与第 10 节第 2 条。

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
| D14 | 保留 internal/mcpclient | 已落地。`internal/mcpclient` 8 个文件全部重写,导出 API 与上游一致,`go test` 通过;**监督裁决:保留,A2 落地时须做一次「薄」复核**(见第 9 节) |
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
| **D33** | **上游 MIT 声明全删**(Owner 裁决) | **已落地**。`licenses/LoopForge-LICENSE` 删除、`licenses/` 目录消失;根 `LICENSE` 保留不动;README(中英)、`CHANGELOG.md`、`THIRD_PARTY_NOTICES.md` 的相关表述已改写。口径矛盾与更正见验收 6 与第 6 节偏差 7 |

---

## 6. 偏差声明

相对 `tasks/plan.md` 的 A.6 保留清单,A0 有 7 处偏差。全部列出,不含隐含处置。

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
A2 三域重建时随操作一起回来 —— A2 的第一条验收已写明「MCP 工具清单非空且 `tools/list`
与实际注册一致」。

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
过行为对拍),A0 末只有 `api` 角色在跑。这些字段不是厂商专件(D31 不涉及)。
**监督已裁决**:留到 A1/A2 重建出口时按单进程拓扑收敛,`role` 概念或删除或单值化,
worker 分支随测试一并处理 —— 已写进 `tasks/todo.md` 的 A1 卡。

**偏差 7 —— D33 的口径矛盾(执行方按「保留」处置,与 Owner 裁决冲突,已更正)。**
监督在历史重写那条指令里写「MIT 声明可全删是错的」,据此把 D33 改成「保留」;执行方照做,
保留了 `licenses/LoopForge-LICENSE` 并按「随附」写 README 与 `THIRD_PARTY_NOTICES.md`。
该推断与 Owner 在 item 4 的裁决原文「MIT 声明可全删」直接冲突。监督本人已确认「Owner
裁决优先于合规推断」,并给出事实依据(工作树内已无上游逐字代码,A4 另把上游代码从历史
彻底剔除)。处置:删除 `licenses/LoopForge-LICENSE` 与 `licenses/` 目录,改写 README(中英)、
`CHANGELOG.md`、`THIRD_PARTY_NOTICES.md` 的相关表述,`tasks/plan.md` 的 D33 一节同步改回
「全删」并写明这段矛盾与更正。**改后验收 5 的逐字相同项由 2 处变为 0 处。**

---

## 7. 归属列

`python tasks/evidence/attribution.py .`

口径:路径在上游基准 revision 存在 → `upstream-derived`(必须重写,逐字节不等);
不存在 → `looplite-native`。文件清单取自 `git ls-files`(含未跟踪且未忽略的文件),
所以 `.codegraph/.gitignore` 也算在内 —— 这就是本节的 27 与验收 5 的 26 差一条的原因。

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

**looplite-native:27**(A0 新写或位置改写)

```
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
migrations/README.md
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
| `licenses/`(上游 MIT 声明) | 不存在(Owner 裁决全删) |

其它卫生项:

- 空目录:0 个。
- 文档相对链接:`python tasks/evidence/link_check.py .` → `checked=35 broken=0`。
- `web/embed.go` 的 embed 清单与 `web/` 实际文件一一对应(7 个文件,清单 6 项 + `embed.go` 自身不入清单)。

---

## 9. 监督裁决落档(2026-12-05)

A0 裁决:**有保留通过**。以下三项由监督裁决,执行方按裁决执行,不自行决定。

**裁决 1 —— 三个 0 importer 的包:全部保留。**

| 包 | 裁决理由 | 最小保留形态 | 落点 |
|---|---|---|---|
| `internal/cronexpr` | D19 定时生成工单是派活方本分,规格四明确要用 | 1 实现 + 1 测试(cron 语义与上游对拍一致,9 个测试) | A2 定时生成工单 |
| `internal/fslock` | D3 单机部署里 SQLite 之外的跨进程状态文件锁 | 4 文件(接口 + unix/windows 实现 + 测试) | A1 骨架自洽 |
| `internal/mcpclient` | D14 资源仓库要校验 MCP 服务定义可用;`MCPProbeResult` 的 `ToolCount` 字段需要真实的 ListTools 往返 | 8 文件(2 实现 + 6 测试),导出 API 与上游一致 | A2 资源仓库,**须做一次「薄」复核** |

**裁决 2 —— `internal/mcpclient` 的薄复核要求(A2 卡)。**
1811 行里 `CallTool` / `CallToolStructuredContext` 一类「调用远端 MCP 工具执行动作」的
能力面,超出「校验定义可用」的边界。A2 落地资源仓库探测时**只保留探测所需的能力面**
(连接、握手、`ListTools`);`CallTool` 一类执行面若无明确消费方则不落地。若探测定义确实
需要调用工具做健康检查,须在 A2 证据包说明理由。已写进 `tasks/todo.md` 的 A2 卡。

**裁决 3 —— `internal/config` 的 worker 角色与控制面字段(A1/A2 卡)。**
`LoadEndpoints` 只有 `cmd/looplite` 一处调用,传入的 role 恒为 `"api"`,**worker 分支在
生产路径不可达**,仅测试覆盖;`ControlURL`/`ControlToken`/`WorkerFallbackURL`/
`AgentToolGateway`/`CollectorBase` 目前 0 消费者。它是上游双平面部署拓扑的遗留,与派活方
单进程定位不符。留到 A1/A2 重建出口时按单进程拓扑收敛:role 概念或删除或单值化,worker
分支随测试一并处理。已写进 `tasks/todo.md` 的 A1 卡。

**配套 —— A2 的第一条验收。**
`internal/application.PublicOperations()` 返回空清单,MCP 出口当前发布 0 个工具。这在 A0
末态是预期的(A2 才建工具),但 A2 的第一条验收要写明:**MCP 工具清单非空,且 `tools/list`
返回的工具与实际注册的工具逐一一致**。已写进 `tasks/todo.md` 的 A2 卡。

---

## 10. 未完成 / 已知缺口

**1. 上游代码仍存在于公开历史,尚未清除。**`07bab9c` 导入 commit 仍把上游 3066 文件 /
775073 行推入公开历史。GitHub 侧旧对象与旧引用也不会因强推立即物理清除(需等 GC 或联系
支持)。本证据包不宣称「已彻底清除」。历史剔除是 Task A4 的范围,其验收第 1 条用
`tasks/evidence/content_match.py --mode history`(路径无关),判读规则见 `tasks/plan.md`。
实测基线(当前历史里仍带上游字节的 blob 数):

```
$ python tasks/evidence/content_match.py --root D:/codes/looplite --mode history
looplite_history_blobs: 1854 file(s) with upstream bytes
```

**2. A0 末没有可用的认证层。**`internal/httpapi` 只剩 `server.go`,登录路由
(`POST /api/auth/password`)随上游 auth handler 一起删除。`web/login.js` 已按该契约写好
(POST `{"login":…,"password":…}`,401/403/429 分别映射中文文案),但当前页面上会落到通用失败
文案。认证层随 A1 重建后生效。

**3. MCP 出口发布 0 个工具。**见第 6 节偏差 4 与第 9 节配套条目。

**4. `internal/repo` 没有测试文件。**`internal/repo/opentest.go`(`OpenTest` /
`seedTestDefaults`)按 A.6.2 保留,当前没有测试调用它 —— A1 落地 SQLite 与工单表时才有
消费方。

**5. `internal/domain` 的 `resource.go` 里的 `ResourceVersion` / `ResourceRef` /
`MCPProbeResult` 暂无消费方。**见第 6 节偏差 1。

**6. `internal/config` 的 worker / 控制面 / 平台 MCP 角色字段暂无消费方。**见第 6 节
偏差 6 与第 9 节裁决 3。

**7. 三个无 importer 的保留包。**见第 9 节裁决 1。

---

## 11. 随包提交的复现脚本

| 脚本 | 用途 |
|---|---|
| `tasks/evidence/upstream_diff.py` | 验收 5 的**按路径**比对(工作树) |
| `tasks/evidence/content_check.py` | 验收 5 的**按内容**比对(路径无关,交叉复核;逐字 / 实质等同 / 二进制 三类分列) |
| `tasks/evidence/content_match.py` | 同一套内容比对,`--mode history` 用于 **A4 验收第 1 条**(历史对象集) |
| `tasks/evidence/closure_table.py` | 验收 8(保留闭包逐包直接内部依赖) |
| `tasks/evidence/attribution.py` | 第 7 节归属列 |
| `tasks/evidence/tree_count.py` | 第 2 节树净计数 |
| `tasks/evidence/deletion_check.py` | 第 8 节删除「删干净」验证 |
| `tasks/evidence/link_check.py` | 文档相对链接可解析性 |
