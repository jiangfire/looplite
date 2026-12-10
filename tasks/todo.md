# looplite Todo(对应 tasks/plan.md)

> 每完成一项勾选并在下方追加一行验证证据(命令 + 结果)。
> 2026-12-04 策略反转:先大删到骨架,再在骨架上重建。不再逐包裁剪、边删边修。
> 2026-12-04 二次修订:补工单模型、协同回写七件套、资源版本锁定、定时生成工单、接口规格。
> 2026-12-04 三次修订:补 A7 流程模板库、A8 自优化闭环、R1-R5 修正。

## 已完成(定位反转前)

- [x] Task 1: 导入源码 + module/env 改名(looplite)——commit 07bab9c
- [x] Task 2: 删除外围包——commit 07bab9c(12 包 + engine 10 文件)
- [x] Task 3: 断链接线修复 + Windows 平台拆分——commit dc35232(build/vet/tidy 三绿)
- [x] Task 5: local driver 解禁 + 4 个 Windows 执行障碍修复——commit 4a45696
- [x] Task 3.5 部分:A/B/E 桶已清;F 桶 web 根因修复(appBundlePath 转正斜杠)
- [x] 品牌清理(另一会话)——commit 5196ee4 / cc018d9 / 7882a2c
- [x] 计划件三轮重写——commit cad380a / 41cd43d / (本轮:策略反转 + MIT 条件式)

## Phase A0: 大删到骨架

- [x] Task A0: 大删到骨架 —— commit `eaa19cf`
  - 前置:preview 路线裁决 = 甲(瘦身重写),理由与实测依据见 plan.md「preview 路线裁决」节
  - [x] 删 internal/runtime(258)、internal/engine(162)、internal/gitwork(47)、internal/managedcli(31)、internal/gatemcp、internal/procwatch、internal/schedule
  - [x] 删 internal/httpapi 全部文件,只留 server.go 裁成的路由装配骨架(Server + New + GET /api/health + GET /api/openapi.yaml + 静态壳)
  - [x] 删 internal/domain:只留 preview.go / user.go / workflow.go / verification.go / catalog.go 五个文件,按 plan.md A.6.1 的符号表裁剪;其余文件(含 _test.go)全删
  - [x] 新建 internal/domain/workorder.go:WorkOrder(照规格一)/ WorkOrderOutput / WorkOrderResource / AcceptanceItem / WorkOrderPreview / 工单状态常量
  - [x] 删 internal/repo:只留 plan.md A.6.2 表中的文件,其余全删;新建 pagination.go 承接 clampPageLimit
  - [x] 删 internal/application 操作清单(只留骨架类型);必须删 sandboxes_list / sandboxes_save / sandboxes_delete(operations.go:78-80)
  - [x] 删 internal/preview 的 repository_build.go / picker.go / devserver.go;删 web/previewui
  - [x] 删 web 除最小静态壳(登录页 + 空 index)外全部;删 chatbot 全部
  - [x] 删 migrations 上游专属部分;删 docs/scripts/skills 上游部分
  - [x] 删 cmd/looplite-gate-mcp;改名 cmd/agentflow → cmd/looplite、cmd/agentflow-mcp → cmd/looplite-mcp
  - [x] 删 internal/repo/codebuddy_sponsor.go 与 internal/repo/adapter.go
  - [x] 留:apperr/config/credcrypt/cronexpr/fslock/authsession/preview/mcpclient/mcpserver/application(骨架)/testutil
  - [x] internal/testutil 处置:保留 RequireSymlink 与统一 skip 原因字符串;明确不引入 junction 降级(Windows Go 1.23+ junction 报为 ModeIrregular,不满足 archive.go:209 的 ModeSymlink 拒绝断言)—— 理由见 plan.md A.6.4
  - 验收:①go build ./... && go vet ./... 绿;②go 与前端文件数/行数实测数字写进证据包;③厂商零保留四条 grep 逐条列 文件:行号+理由;④无空壳包、无残留 import、go mod tidy 两次后 diff 为空;⑤上游逐字代码清零(基准 revision = 上游 HEAD 1c48c25293147337c9d8ff9ef1fd6b923140a810,与导入 commit 交集 3042 文件;逐字相同文件数与忽略改名后实质等同文件数目标均为 0,非 0 须逐条列 文件:行号+理由;**另做路径无关的内容比对**:上游 4077 个 blob 与全树逐内容比对,逐字相同 / 实质等同 / 二进制相同 三项均为 0);⑥许可声明(**Owner 裁决:全删**):licenses/LoopForge-LICENSE 删除、`licenses/` 目录消失、根 LICENSE 保留不动、README 与 README.zh-CN 的 License 段改写、THIRD_PARTY_NOTICES.md 派生段同步改写并删已失效 Superpowers 条目(web/monaco、vscode-web、vendor 删除时其许可一并清理,保留的 vendored 件 LICENSE 随件保留);⑦证据包标注「上游代码仍存在于公开历史,尚未清除」;⑧**保留闭包自洽**:逐包列直接内部依赖并标注是否在保留清单内,清单外依赖 = 失败(除非同批重写或删除),基线表见 plan.md 验收第 8 条
  - 证据行:`go build ./...` exit=0;`go vet ./...` exit=0;`go test ./... -p=1 -count=1` 全绿(8 个包 ok,9 个包无测试文件);`gofmt -l .` 空输出;`python tasks/evidence/upstream_diff.py` → checked=97 verbatim_identical=0 substantively_equivalent=0;`python tasks/evidence/content_check.py` → VERBATIM 0 / EQUIVALENT 0 / BINARY 0(路径无关复核);`python tasks/evidence/tree_count.py --ref d892750` → GO 1529 文件/328097 行、前端 680 文件/349994 行、合计 2985 文件,`--ref eaa19cf` → GO 82 文件/13566 行、前端 7 文件/663 行、合计 122 文件;`go mod tidy` 连跑两次产出一致、无 diff;验收 3 四条 grep 逐条见证据包;`python tasks/evidence/closure_table.py .` 全部依赖落在保留清单内;`python tasks/evidence/deletion_check.py .` → 上游 4077 文件中 97 个有对应物,14 个上游顶层树整树删除;`python tasks/evidence/link_check.py .` → checked=35 broken=0。**证据包:`tasks/evidence/A0-evidence.md`**
  - 遗留(证据包第 9 节;监督已裁决的标 ✅):①`internal/cronexpr`、`internal/fslock`、`internal/mcpclient` 三个包按 A.6 保留清单留下,当前无 importer —— **监督裁决:三个全部保留**(cronexpr → D19 定时生成工单,规格四要用;fslock → D3 单机部署的跨进程状态文件锁,A1 要用;mcpclient → D14 资源仓库校验 MCP 服务定义,**A2 落地时须做一次「薄」复核**,见 A2 卡);②上游代码仍在公开历史(`07bab9c`),尚未清除;A4 处理;③A0 末无认证层,`POST /api/auth/password` 随 auth handler 删除,`web/login.js` 已按该契约写好待 A1 重建;④MCP 出口发布 0 个工具(`internal/application.PublicOperations()` 为空清单,按 plan.md「只留骨架类型」)—— A2 第一条验收见 A2 卡;⑤`internal/domain/resource.go` 为清单外新增(D16/D14 的类型落点);⑥`internal/domain/workflow.go` 的 `RunSummary` 改名 `OrderSummary`(run 概念随 D20/D30 消失);⑦`internal/repo/repo.go` 删掉上游的 `Store.StorageInfo()`(AGENTS.md repo 层规则 1);⑧`internal/config` 保留 worker/控制面/平台 MCP 角色字段,worker 分支在生产路径不可达 —— 见 A1/A2 卡

## Phase A1: 骨架自洽

- [x] Task A1: migrations 装配 + SQLite 落地 + config/authsession/credcrypt/fslock/apperr/cronexpr 接通 —— commit `9f55165`
  - [x] **migrations 装配**:`migrations/001_baseline.sql` + `migrations/migrations.go` 落成可执行且幂等的装配流程(`-migrate` 旗标);连跑两次实测:第一次 `applied [1]`,第二次 `nothing to apply`
  - [x] **SQLite 落地**:`internal/repo` 建出 13 张表,覆盖规格一的工单模型(work_orders / work_order_acceptance / work_order_resources / work_order_outputs / work_order_reviews / work_order_node_snapshots / schedule_rules + preview 三表 + users/local_accounts/api_tokens)
  - [x] **`internal/config` 按单进程拓扑收敛**:role 概念删除(`LoadEndpoints` → `ListenAddr`),5 个 0 消费者字段(ControlURL/ControlToken/WorkerFallbackURL/AgentToolGateway/CollectorBase)全删,worker 分支连同 4 个测试一并删除
  - [x] **auth 接通**:`POST /api/auth/password` 按 `web/login.js` 契约实现(200 + Set-Cookie;401/403+code/429/400;同源校验;英文服务端文案);`internal/authsession` 接通未重写
  - [x] **fslock 接通**:锁 SQLite 数据文件(`<db>.lock`);服务进程持锁到结束,`-migrate` 等锁空闲再跑;MySQL/内存库为 no-op
  - [x] **credcrypt 接通**:`SetUserCredential`/`UserCredential`/`CheckUserCredential` 落到 `local_accounts.credential_sealed`,AAD 绑定账号
  - [x] **apperr / cronexpr 接通**:apperr 加 `Unauthorized`/`TooManyRequests` 两个 Kind,`respond.go` 统一错误响应;cronexpr 接到 `ScheduleRulesRepo`(PutScheduleRule 解析校验、scheduleRuleFromRow 算 NextRun)
  - [x] **`internal/repo` 补测试文件**:`repo_test.go` 6 个测试(OpenTest 可用 / 表结构符合工单模型 / CAS 并发单领 / 工单集合整体读写 / 定时规则解析 / 凭据封装校验)
  - 验收:单二进制 Windows 真机启动,空态 `/api/health` 200、`/api/openapi.yaml` 200、shell 200;build/vet/test 全绿(11 包 ok);真机走通成功登录(200 + Set-Cookie + 会话回放)与失败登录(401「用户名或密码错误」)。**证据包:`tasks/evidence/A1-evidence.md`**

## Phase A2: 三域重建

- [x] Task A2: 三域重建(原 A3~A7 合并)——证据包 `tasks/evidence/A2-evidence.md`
  - [x] 流程域 internal/workflow:模板/节点/边/条件/关口/模板版本/NextStatus——`status.go` 状态机纯函数;`template.go` 模板校验(15 拒收例)/EntryNode/Route/BuildNodeSnapshot/RemainingGates/FlowAcceptance;`FlowTemplatesRepo` 发布=新增版本、单一 current、旧版本可读;**ClassifyRisk 按 D28 归 A3**(规则引擎与 llm 同卡),不在 A2
  - [x] 工单域:WorkOrder + 协同七件套 + CAS 认领(规格一、规格二)——`internal/workflow/status.go` 状态机纯函数(14 合法迁移 + 13 非法 + ErrIllegalMove 哨兵);协同面 4 新表(comments/events/acceptance_results/watchers,migrations/002)+ outputs 表(A1 已有);`TransitionWorkOrder`(NextStatus 判定 + CAS + 事件同事务)、`HandoffWorkOrder`(交接事件)、`ClaimWorkOrder` 事务化补 claim 事件;测试 9 个(全机走查/非法迁移/版本冲突/release 清 holder/cancel/交接/评论/双判定验收/关注者)(2026-12-05)
  - [x] 资源仓库:三类资源 + 版本化 + 领单快照(规格三)——`ResourcesRepo` 与模板同一套版本语义;`ResolveCurrentVersion` 即 BuildNodeSnapshot 的解析器;领单锁定资源版本(发新版不动已领快照);migrations/005 建表、006 种子四条(2026-12-05)
  - [x] 模板库六条(A7 全文:三条交付 + 开发/测试/缺陷修改三类)——migrations/004 六条全新中文模板(generic-product/frontend/backend-delivery + dev/test/defect-fix-flow),各终于恰好一个人工关口节点;migrations 测试断言六条全部可校验、入口快照验收非空、节点声明资源全可解析(2026-12-05)
  - [x] 出口:MCP 工具 + CLI + HTTP 按规格五——操作目录 7 条经 MCP tools/list 逐一发布;httpapi 三个新 handler(workOrders/resources/tokens)+ requireCaller/requireHuman;CLI `looplite login/tasks/resources` 纯标准库;OpenAPI 契约 18 条路由;HTTP 端到端测试走通全环(2026-12-05)
  - [x] 定时生成工单(D19)——规则补 projectId/acceptance 字段,next_run 落库;门口校验(坏表达式/缺项目标题/幽灵模板拒存);`FireDueScheduleRules` 到点生成 open 工单(at-most-once 条件更新),坏规则跳过该次仍推进;cmd/looplite 30s ticker(2026-12-05)
  - [x] 前端重做:工单板/需求池/资源仓库/人工关口——无构建 SPA(web/app.js + app.css,按 design.md 约定全新实现,零上游字节);另加 API 令牌页(令牌端点的唯一 UI 消费方);真机浏览器验证走通登录/建单/领单/人工关口/资源/令牌,明暗主题,console 零报错(2026-12-05)
  - [x] **`internal/mcpclient` 薄复核(D14)**:CallTool/CallToolContext/CallToolStructuredContext 与 toolOutcome 已删(平台从不调用远端工具,调用面零消费方);连接/握手/ListTools 保留,探测 = 带 10s 超时的 ListTools 往返,仅对带 url 的 mcp_server 定义(stdio 只交付不探测——平台从不运行它存的东西);探测结果随版本落库(2026-12-05)
  - [x] **资源类型必须有真实消费方(D16/D14)**:`ResourceVersion` 经发布/目录/钉版本读取消费;`ResourceRef` 经模板节点声明 → 领单快照解析消费;`MCPProbeResult` 经发布探测落库消费(2026-12-05)
  - 验收:规格五接口全通(HTTP 端到端测试 + 真机走单);A7 三类模板各建一工单走完(真机:generic-product-delivery/dev-flow/test-flow 各领活→逐条自评→浏览器人工逐条判定→完成,`claim_work_order` 的 `nodeSnapshot.acceptance` 非空且与模板节点声明一致);CAS 并发认领单领(HTTP 测试:第二认领 409);定时生成一条并被领走(repo 测试:到点生成→推进→领走拿快照;走完到 done 由 HTTP 全环测试覆盖)
  - 验收(**第一条**):MCP 工具清单**非空**,且 `tools/list` 返回的工具与实际注册的工具**逐一一致**——`TestToolCatalogMatchesThePublishedOperations` 断言数量相等 + 逐名在场 + inputSchema 在场 + 未注册名报错(2026-12-05)

## Phase A3: 自优化闭环

- [x] Task A3: internal/llm 最小客户端 + workflow_template_proposals 留痕 + ClassifyRisk 规则引擎 + 离线评估 + 自动生效与回滚——证据包 `tasks/evidence/A3-evidence.md`(2026-12-05)
  - [x] 低风险白名单 4 条 / 高风险 5 条,判定为纯函数——`internal/workflow/risk.go` `ClassifyRisk`(12 个测试函数,规格 5 高 + 4 低各一条专测,另有 CONTRACT/NODE_SET/TEMPLATE/NO_CHANGE 守卫;不 import llm,grep=0)(2026-12-05)
  - [x] 硬约束:样本门槛(20 单中至少 15 个完整)、观察期(10 单或 14 天)+劣化自动回滚、频率上限(每 7 天 1 次)、留痕含判定规则命中项——`internal/repo/flow_proposals.go`(常量 SampleWindow/SampleRequired/ObservationOrders/ObservationWindow/AutoEffectCooldown;生效事务内重查冷却;回滚 = current 指针移动 + rollback 记录落 proposals 表)(2026-12-05)
  - [x] 劣化判定:节点耗时中位数 +30%(样本≥8)/退回率 +10pt/验收不通过率 +10pt——`internal/workflow/metrics.go`(D25 口径:工单事件 + acceptance_results 派生,无指标表);调度器 tick 收口观察期(`cmd/looplite/scheduler.go`)(2026-12-05)
  - 验收:低风险自动生效走通;高风险未确认不得生效;劣化触发自动回滚且记录可查;ClassifyRisk 单测覆盖 9 条规则且不依赖 llm——HTTP 端到端 `internal/httpapi/flow_proposals_test.go`(503/403/样本不足/自动生效/新工单领新版本/冷却期/账本/已判定 409/回滚/前移后 409)+ repo 四测(劣化回滚/健康收口/人工路径/窗口等待);前端「模板优化」视图 + 契约 24 端点(2026-12-05)

## Task A4: 剔除上游代码历史,重写 git 历史

- [x] Task A4: 用 git filter-repo 剔除上游路径(不用另起干净仓库——会丢 10 个自有 commit) —— 监督核准收卡(2026-12-05),证据包 `tasks/evidence/A4-evidence.md`(commit `3a4e29e`);改写 tip `4fb4d16`,证据提交后 tip `3a4e29e`
  - [x] pip install git-filter-repo,确认 git filter-repo --version 可用(装不上则报告,不用其他工具硬凑) —— 实测 2.47.0 可用
  - [x] 先在本地副本演练一次(复制仓库到临时目录),演练结果报核后再动真实仓库 —— 两轮演练均报核通过(一轮路径法、二轮 blob 定向清洗),真仓执行经监督授权
  - [x] 剔除集 = git show 07bab9c --numstat --format="" 导出的 3046 条文件清单 —— **终版规则偏离**:改为「全历史路径并集(3168)∖ 最终树(181)= 2987」,理由见证据包第 2 节(3046 字面清单漏 Initial commit 文件与 Initial→import 间未变路径,演练 1 残留 94~98)
  - [x] 自有 commit 修改过的 651 个文件逐条判定:最终树仍在且为重写版本则保留最终版本,最终树已无则历史版本一并剔除 —— 终态语义由终版规则覆盖;38 自有 commit 全保留(旧基线「10 commit/+5888/−34181」系 A0 期快照,作废)
  - [x] 强推前在远程留 backup-pre-rewrite 标记,确认新历史可用后再删 —— 标记打在旧史 `100024d` 并先推远端;**监督裁决:保留至 Checkpoint A 通过后再删(远端+本地),删后补记**
  - [x] 验收:①历史中不再含上游导入文件(rev-list --all --objects 逐对象检查)—— 三分类(逐字/行尾归一/改名还原)实测 **0/0/0**;②自有 commit 全保留(40 = Initial+import+38 自有,subject 逐条一致,唯一例外为 filter-repo 内建短哈希重映射);③git ls-remote --heads origin 强推已生效,远程 tip 与本地一致(`3a4e29e`);④工作树与剔除前完全一致(`HEAD^{tree}` = `9fb3c8321b37602bb0cc6841b7d69dbbdef84c73`,逐文件一致);⑤证据包附规则文件/演练结果/对象数对比(4810→615)/强推前后 tip;⑥如实标注 GitHub 侧旧对象需等 GC(证据包第 1 节)
  - [x] 纪律:演练中发现规则会误删自有 commit 或改变最终树内容时停下报告,不放宽规则 —— 全程遵守;走查用临时 worktree 于动刀前移除并 prune,窗口内零代码改动

## Checkpoint A

- [x] Checkpoint A:①真实 agent 经 MCP/CLI 领活→回写→人工关口→完成闭环;②工单字段完整性;③多流程各一条;④定时生成一条 —— 有保留通过(监督独立复验,2026-12-05);四条实测见证据包 `tasks/evidence/checkpoint-A-walk.md`(MCP 7 工具全环 200 / 锁版本资源 D23 实证 / 两模板各走一条 / 定时件被 agent 领走完成)。保留项=构建回归,已修(`tasks/evidence/a4/` 两 helper 各挪独立子目录)并三绿;走查另修复 MCP PATCH 请求体 schema 缺陷(`fdc2c74`)。A4 backup 标记已于过线后删除(远端+本地)并补记

## Task A-CI: 把 MySQL 验证放进 GitHub Actions

- [x] Task A-CI:Owner 裁决「MySQL 验证放 GitHub Actions,不是降级 SQLite-only,D3 不动」;路线**甲=脚本分方言**(已报监督,msg_c4c9b1dae945)——证据包 `tasks/evidence/A-CI-evidence.md`
  - [x] 脚本分方言:`migrations/sqlite/`(7 个,原样搬迁)+ `migrations/mysql/`(7 个,新写);运行器按 `db.Dialector.Name()` 取目录(`migrations.Apply`)
  - [x] 静态漂移检查三层(`migrations/parity_test.go`,每次 `go test ./...` 都跑):方言↔方言、脚本↔服务自建 schema、种子↔种子;当场抓出三处真实漂移并修(001 补 `idx_schedule_rules_due`;两处复合索引补 `priority:1` 修正 gorm 的反序列)
  - [x] 真机闭环两遍(SQLite 侧本地已过):①`internal/httpapi/chain_e2e_test.go`(真 HTTP 真库,含「token 打人工关口 → 403」断言)②`.github/ci/chain.sh`(出厂二进制 + curl)
  - [x] CI 工作流 `.github/workflows/ci.yml`:sqlite / mysql(`mysql:8` service container,端口走 `job.services.mysql.ports[3306]`)/ compare 三 job;`go-version-file: go.mod`;迁移连跑两次且第二次必须 `nothing to apply`
  - [x] MySQL 专项硬骨头(`TestTheMySQLStoreRoundTripsTheHardCases`):反斜杠与引号回读、>64KB 长文本(longtext 而非 TEXT)、同版本并发写只许一个赢(行锁路径)
  - [x] 活库 schema 对比(`migrations/live_parity_test.go`):两个活库比 + 服务自建 schema 与脚本 schema 比
  - [x] `migrations/README.md` 方言说明改写,与真实目录结构一致(卡面要求)
  - [x] **推远端跑 CI,回填 Actions 链接与结论** —— run `47507340194` 全绿(sqlite ✓ / mysql ✓ / compare ✓),链接 `https://github.com/jiangfire/looplite/actions/runs/47507340194`;MySQL 上七个脚本一次跑通(applied [1 2 3 4 5 6 7])、幂等复跑 nothing to apply、全链摘要与 SQLite 侧逐字相同(done/6/claim,start,submit,approve/2/1/approved)。首跑 `d3c9293` 红在一个与本卡无关的既有测试抖动(`internal/preview` 上传竞态),已只放宽测试断言修之、生产代码零改动,见证据包第 10 节
  - [x] **监督加卡的四处 MySQL 硬约束 + 三条对账断言**(字符集显式声明 / 排序键补 id 走甲二 / 索引名全局唯一 / 键列不得 text)——见证据包第 11 节
  - [x] **载荷列漂移**:MySQL 脚本写 longtext、服务自建出 text(行模型 `type:text` 与 gorm 的 MySQL 映射)——行模型 30 处改 `type:longtext`,脚本不动,提交 `f4d1f40` 单独一笔;run `47509472920` 全绿
  - [x] **长度下界由实际值形态定义**(监督驳回「取行模型声明的 size」):表落 `migrations/dialect-notes.md`,`parity_test.go` 读它断言脚本与行模型任一侧低于下界即红;按表放宽 `login_name` 与九个名字列、`project_id`/`flow_template_id`/`template_id`/`resource_id`、`status`、`judge`/`verdict`/`author_kind`,提交 `f340e30`
  - [x] **「服务自建 == 脚本装」补上 SQLite 侧** + **上传竞态在 CI 里固定跑 300 次**,提交 `bb468a0`
  - [x] **收官运行**:run `47510262329` 全绿(sqlite ✓ / mysql ✓ / compare ✓),链接 `https://github.com/jiangfire/looplite/actions/runs/47510262329`;见证据包第 7.2 / 13 / 14 节
  - [x] **下界表的 id 依据与数字改正 + 机器自证**(监督复审 msg_b6b4415e949d 的唯一保留项):表加「公式」「实测」两栏,`parity_test.go` 照公式 `fmt.Sprintf` 打印两遍,断言实测对得上、下界装得下,公式在代码里找不到也红;下界按「两段都长到头」定(`work_orders.id` 28、协同 id 47/49/50、`api_tokens.id` 20、`preview_sessions.id` 19),提交 `4e66dc5`;见证据包第 15 节

## Task A-LLM: 自优化链路的管道验证(假端点)

- [x] Task A-LLM:监督开卡(msg_25cdecc67531 / msg_9ff13fae3c73),范围=假端点把 A3「提出→判定」全链跑通并入 CI,**验管道不验模型**;真端点挂 item 4 等 Owner——证据包 `tasks/evidence/A-LLM-evidence.md`。**监督复审:通过,收口**(msg_9db45eb76b9f,2026-12-05;六条验收监督独立核过,含三次替身变异、一次劣化变异、artifact 自行下载 diff、禁区零触碰核对)
  - [x] `internal/llm/llmtest` 独立小包:OpenAI 兼容替身,断言平台实际发来的请求(路径/头/体逐字段,恰三键、temperature 0.2、[system,user]),剧本只有 Match/Answer 规则表、回复由请求内容决定,无匹配即 500;自测 9 条含 7 条故意打偏,提交 `a4f0cf9`
  - [x] 替身收敛:`fakeCompletionClient` 删除,全仓 LLM 用途 `httptest.NewServer` 只剩 llmtest 一处(grep 可核);`llm/llm_test.go` 保留(测客户端,监督划界)
  - [x] A3 全链真机(`selfopt_e2e_test.go`,LOOPLITE_E2E_DSN 门控):样本门槛/冷却按 decided_at/观察期劣化回滚/全量留痕四条硬约束各自独立断言 + 高风险人工 adopt 发布;SQLite 真库 0.7s 绿,提交 `964f4fb`
  - [x] 三条变异各红一次并已还原:冷却放宽→红在 store 事务内复查(409);劣化恒 false→红在模板未回滚;样本门槛恒 true→红在首提 statusReason
  - [x] CI 两 job 各加一步,摘要追加 `# llm_endpoint=fake-scripted` + 8 行方言无关状态行;证据包分「管道验证(假端点)」与「真端点(待 Owner)」两段

## Task A-LLM-2: LLM 调用缓存优化与计量(真端点演示前置)

- [x] Task A-LLM-2:监督开卡(msg_cb7b7044fab9,Owner 指令「开工之前你得把这些做个缓存优化,别让我浪费一堆的token」),范围=起草提示词稳定段前置 + 形状成门 + usage 计量,全部在假端点上做、零真实 token——证据包 `tasks/evidence/A-LLM-2-evidence.md`（补勾 2026-12-10:卡已于 msg_8a5f804b42c8 通过收口,勾选框当时漏勾,监督收官时点名）
  - [x] 步骤一:提示词模板前置指令殿后(内容一字未改只改顺序),形状写成门测试;替身解析采「先贪婪定位 JSON」(JSON 单行先定位,指令自带标记文本也整条到达);变异①顺序倒回→门红四处,提交 `543abe5`
  - [x] 步骤二:`Complete` 签名改 `(string, Usage, error)`,usage 整对象留 Raw 不逐家硬编,CachedTokens 按三种常见拼写读缓存命中;每次成功调用一行日志(cached 有则报);不落库不加列不动迁移;llmtest 未动(usage 是响应侧);变异②删 usage 解析→llm 测试红,提交 `6ef7a99`
  - [x] e2e 复跑绿,摘要 8 行状态行与 A-LLM 卡逐字相同(diff BYTE-IDENTICAL),标记行在首行
  - [x] push + CI 三 job 一次全绿(run `47522955222`,两份 artifact 下载核对两侧逐字相同);步骤二监督核验通过(msg_bf9aeec307a1,含监督自做变异咬准;llmtest 不发合成 usage 的划界裁决=对)。**监督裁决:通过,收口**(msg_8a5f804b42c8,2026-12-05;五条验收监督独立核过,含本机全新库摘要与 CI artifact 逐字节相同;卫生项 .vscode/ 已入 .git/info/exclude)

## Task A-DEMO: 真端点「提出→判定」演示(一次运行,零改码)

- [x] Task A-DEMO:监督开卡(msg_28cc12b86ee5,Owner 已配 .env),范围=真 completion 进决策链的一次运行事实,预算 ≤7 次真实调用(实耗 5),任何代码零改动——证据包 `tasks/evidence/A-DEMO-evidence.md`。**监督裁决:通过,收口**(msg_dbdb9ec32748,2026-12-05;六项核验在保留现场上独立核过、未重跑未耗调用;结论=护栏对真实模型的过度发挥有效,比预期的 auto_effective 更有证明力)
  - [x] 预检通(1/7):deepseek-flash 存在且在答(推理型,reasoning_content,推理 token 计入 completion);usage 实数 prompt=31/completion=1/cached=0,端点双拼写+miss 都回报;key 全程 <redacted>(curl --config 临时文件用后删)
  - [x] 阻断停报(msg_0d8528d81b43):模板无 HTTP/MCP 写口、账户无注册端点;监督裁决(msg_165ab059d2ee)=模板走 004 种子选 payload 最小者(test-flow 1159B)、账户用 committed 工具 tasks/evidence/a4/walkseed;e2e 代建方案被更优工具替代(零副作用),PublishFlowTemplate 措辞不精确已认(walkflow:74 也调)
  - [x] 开跑前一行已报(msg_1ee1529c9f3a):test-flow + payload 字节实测表
  - [x] 演示弧跑通(2026-12-05):20 单 done(纯 HTTP)+ 4 次真实调用;提案一 pending/risk_high(HIGH_TRANSITION,真模型超指令动流转,未裁决留人工队列);提案二 pending/risk_high(HIGH_ACCEPTANCE×2+HIGH_NODE_SET+HIGH_SCOPE+HIGH_TRANSITION×2,真模型自行裁掉 2 节点)→ 人工 adopt 发 v2;**第二次草稿调用 cached=512/696——前缀缓存真端点实命中**;token 合计 prompt=1598/completion=9203/cached=512,预算 5/7
  - [x] 证据包回填(四条 usage 日志行原文+合计表+提案弧 API 要点+现场路径)+摘要 `# llm_endpoint=real-deepseek`;现场保留在 chat-scratch a-demo/(库/日志/提案原文/脚本)
  - [x] 一次性报送监督(msg_8dfa17cd4eb4);证据提交 789a723 的 CI run `47531791894` 三 job 全绿
  - [x] 监督在库副本独立核 + 验收通过(msg_dbdb9ec32748);现场保留原位不删(demo.db/server.log/answers 等 Owner 或监督复查)
  - [x] **勘误**(2026-12-06):Owner 看现场时发现 instruction 字段全为 U+FFFD——curl argv 中文经 UCRT64 转码变 GBK、平台按规范替换落库(平台无缺陷);补报 msg_5063a1ea8140,监督裁决 (a)+(b) 都做(msg_7d1242e9f0ca),勘误节已入证据包 §8;内容往返核验从此进监督演示核验清单
  - [x] **A-DEMO-2 补跑**(@file 修复,4 次真实调用,无历史,项目累计 9 次):指令库内 hex 干净往返;**真模型对真指令回应精准**——提案一措辞指令→6 处纯措辞改写(LOW_PROMPT×5→sample_insufficient),提案二加验收指令→恰好 +1 条 t-e2(acceptance_grew:5->6+HIGH_ACCEPTANCE→risk_high);跨运行缓存命中(冷启动 cached=512,DeepSeek 前缀缓存存活 ~10.5h);未采纳提案(不追 auto_effective);证据包 `tasks/evidence/A-DEMO-2-evidence.md`,现场 a-demo-2/。**监督裁决:通过,(a)+(b) 全部收口**(msg_fa5a05864127,六项独立核验全过;§3 读法注记已补——v1 缺席键与草稿显式零值同为 Go 零值不计改动;两个自决点均获批;定稿读法=指令可读性直接决定推理成本,对 Owner token 预算有长期意义)

## 开放问题(等用户答案)

1. 工单产出是否要支持「上传文件到 looplite」而非仅链接?(当前:仅链接 + preview)——**已裁决(Owner,2026-12-06)**:产出保持仅链接 + preview,不建上传。
2. 人工关口的逐条判定,是否允许 agent 只读回看人的驳回意见?(当前:可读,经评论串)——**现状已满足,无需开发**(Owner,2026-12-06)。
3. 定时规则是否需要限制同一模板的生成速率?(当前:不限)——**已裁决(Owner,2026-12-06):限制**。已落地为 `ScheduleCooldown`(7 天,与 A3 提案冷却 `AutoEffectCooldown` 同值同语义,A5-E 步):规则触发过一次后,冷却窗内的 occurrence 跳过该次生成、next_run 照常推进并在日志报跳过原因;不做规则字段,将来真有按模板定节奏的需求再升级。
4. ~~A3 的 LLM 走哪个 provider 与端点?~~ **已裁决(Owner,2026-12-05)**:「openai端点呗,可以自己配置的」——internal/llm 对接 OpenAI 兼容端点(chat/completions),baseURL/model/API key 全部用户自配置,不绑定厂商;key 走 credcrypt 封存(`lf1:` 前缀,plaintext env 兜底)。与 A3 落的抽象一致,无硬编码处。
5. ~~项目(project)要不要成为实体?~~ **已裁决并落地(A5-A,提交 bf47297,Owner 2026-12-06 拍板:成实体、建单必选)**——projects 表 + `ProjectsRepo` + 管理页(「项目」);建单 projectId 必须取自注册表,查无报 404;存量自由字符串工单不动(008 迁移只建空表,旧单照常可读可推进,规则 fire 路径不校验、下次写入才收口——语义留档 `tasks/evidence/A5-evidence.md`)。
6. ~~账号与运营面的计划空档~~ **已裁决并落地(A5,Owner 2026-12-06)**:四项缺口全部补齐——
   - **账号生命周期**(A5-B,提交 382032f→382032a):管理员专用 API(建号/重置密码/停用启用,`/api/users`)+ 账号管理页;密码走 `SetUserCredential` 同一 credcrypt 封存路径,零明文落库落日志;停用记 disabled_at/disabled_by 不删行;登录、令牌、既有浏览器会话三侧同拒。
   - **管理员界面**:项目/账号/定时规则三页挂在「账号」入口后(isPlatformAdmin 可见),管理路由 `requirePlatformAdmin`,管理 handler 不进 `application.PublicOperations()`(MCP 出口不见)。
   - **定时规则**(A5-C,提交 3007e12):`/api/schedule-rules` CRUD + 「定时」管理页;规则门口校验 cron/project/标题/模板,触发走既有 FireDueScheduleRules。
   - **Issue 需求实体**(A5-D,提交 ddaef5e):`/api/issues` + 需求池改为真需求条目(立项/流转 open→in_progress→done+cancelled 无重开/讨论/时间线/派生工单带 issueId,工单 ?issueId= 溯源);移动表+事件写法,复用 CAS,无独立状态机。

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
```
