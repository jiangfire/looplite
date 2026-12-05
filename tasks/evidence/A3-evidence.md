# Task A3 证据包:自优化闭环

> **判读对象**:A3 完成后的最终树(工作树内容),不含 git 历史。
> **上游基准 revision**:`1c48c25293147337c9d8ff9ef1fd6b923140a810`(沿用 A0~A2)。
> **测量基准**:除特别说明外,所有计数实测于 `0947124`(A3 最后一个代码提交,本证据包提交之前)。
> **A8 全文基准**:`git show 41cd43d:tasks/plan.md` 的 Task A8 节(当前 plan.md 只保留压缩卡)。

---

## 1. 提交与远端

| 项 | 值 |
|---|---|
| A3 结转 | `3c77f7a` — `feat(A3): 结转——flow-templates 只读目录 + 需求池模板下拉 + migrations 冻结边界`(8 files,+203/−3) |
| A3 纯函数层 | `bfe0622` — `feat(A3): 纯函数层——ClassifyRisk 规则引擎 + 指标底座 + 离线评估 + llm 最小客户端`(9 files,+1640) |
| A3 proposals 账本 | `d102897` — `feat(A3): proposals 账本——不可变留痕 + 生效/裁决事务 + 观察期窗口 + 双回滚路径`(8 files,+806/−24) |
| A3 HTTP 管线 | `0947124` — `feat(A3): HTTP 管线——提案创建/判定/回滚端点 + 调度器观察期收口 + 契约与优化视图`(13 files,+910/−12) |
| A3 diff 规模 | `67ff298..0947124`(4 个提交):31 files changed,+3553/−33 |
| 自有 commit 总数 | 35(测量于 `0947124`:`git rev-list --count 07bab9c..HEAD`;A2 末为 31) |
| 与导入点总 diff | `07bab9c..0947124`(实测见下方复现命令) |
| 推送 | **已推送**:`67ff298..b3d506e` 一次普通 push(快进,非强推,SSH);A4 仍独占历史重写与强推 |
| origin tip(推送后) | `b3d506ec341b2643b67c171fa9e3182a60c9e37b`(证据包提交 `b3d506e`),与本地 `main` 一致(经 `git ls-remote`(SSH) 实测;HTTPS fetch 路径受网络重置影响,不影响 push 结果;本补记落档后另起一次 push,方法与结果同上) |

> **上游代码仍存在于公开历史,尚未清除。** A4 处理。

复现:`git rev-list --count 07bab9c..0947124`;`git diff --stat 67ff298..0947124`。

---

## 2. 树净计数(实测)

测量脚本:`tasks/evidence/tree_count.py`,同一份脚本、同一口径(A2 末数字沿用 A2 证据包同一脚本实测值)。

| 口径 | A2 末(`5b94a8c`) | A3 末(`0947124`) | 变化 |
|---|---|---|---|
| GO 文件数 | 109 | 124 | +15 |
| GO 行数 | 19502 | 22617 | +3115 |
| 前端文件数 | 9 | 9 | 0 |
| 前端行数 | 1885 | 2032 | +147 |
| 其它文件数 | 45 | 47 | +2 |
| 树内文件总数 | 163 | 180 | +17 |

口径定义与 A2 相同(按后缀计;行数 = `\n` 个数,末行无换行补 1)。

GO +15 文件 = `internal/llm` 包 2 文件(客户端 + 测试,A8 落地内容 1 预授权)+ `internal/workflow` 4 文件(risk/metrics/evaluate + 各自测试)+ `internal/domain/proposal.go` + `internal/repo` 3 文件(flow_proposals.go + 测试 + models/装配的行数增量计入现有文件)+ `internal/httpapi` 2 文件(flow_proposals.go + 测试)。前端行数 +147 = `web/app.js` 模板优化视图(文件数不变)。其它 +2 = `migrations/007_workflow_template_proposals.sql`(A8 落地内容 2 预授权)+ `tasks/evidence/A3-evidence.md` 本身。

复现:

```bash
python tasks/evidence/tree_count.py --ref 5b94a8c
python tasks/evidence/tree_count.py --ref 0947124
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
(两次产出一致;且 A3 全程 go.mod/go.sum 零改动:`git diff --name-only 67ff298..0947124 -- go.mod go.sum` 输出为空)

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
ok  	looplite/internal/llm
ok  	looplite/internal/mcpclient
ok  	looplite/internal/mcpserver
ok  	looplite/internal/preview
ok  	looplite/internal/repo
?   	looplite/internal/testutil	[no test files]
ok  	looplite/internal/workflow
ok  	looplite/migrations
ok  	looplite/web
```

**测试计数:15 个包 ok(A2 末为 14 个,新增 `internal/llm`),6 个包无测试文件(与 A2 相同)。**

`node --check web/app.js`(前端改动语法检查)通过。

---

## 4. 验收逐条结果

### 验收 ①:低风险改动 → 规则判定低 → 自动生效 → 新版本 → 新工单领到新版本

`internal/httpapi/flow_proposals_test.go` 的 `TestProposalPipelineOverHTTP`(HTTP 端到端,假 LLM 端点返回措辞改写稿):

1. 未配置 LLM 时创建提案 → **503** 与明确指引(设 `LOOPLITE_LLM_BASE_URL`/`LOOPLITE_LLM_MODEL`);
2. token 身份创建提案 → **403**(proposals 全组 `requireHuman`,模型不是自优化环的决策者);
3. 新模板无历史 → 提案落 **pending / sample_insufficient**,不发布;
4. 走满 20 个完成单(`walkTwentyDone`:建单 → `ClaimWorkOrder` → start → submit → approve)→ 同一改动重新提案 → **auto_effective**,`proposedVersion = 2`,`store.FlowTemplate` current = v2;
5. **新工单领到新版本**:建单绑定模板 → claim 响应里 `flowTemplateVersion = 2`(D26 在环上成立);
6. 账本 list(3 条,最新在前)与单条 GET 逐一可读;
7. 对已 auto_effective 的提案再 PUT 裁决 → **409**;
8. 人工回滚该提案 → **200**,current 回到 v1,提案记录带 `rollback`(toVersion/reason/at)。

repo 层对应:`internal/repo/flow_proposals_test.go` 的 `TestTemplateProposalAutoEffectsAndRollsBackOnDegradation`(自动生效事务 + 冷却期内 tx 重查)。

### 验收 ②:高风险 → 未确认不得生效,人工确认后才生效

`TestHighRiskProposalWaitsForTheHuman`:假 LLM 返回「入口节点新增一条必过验收条件」的稿子 → 提案落 **pending / risk_high**,`risk.level = high`;**current 保持 v1(不发布)**;人工 `PUT decision=adopt` → **adopted**,`decidedBy`/`decisionNote` 落库,current = v2。`ClassifyRisk` 命中 `HIGH_ACCEPTANCE`,留痕在 `risk.hitRules`。

### 验收 ③:自动生效后劣化 → 自动回滚到上一版本,回滚记录可查

`internal/repo/flow_proposals_test.go` 的 `TestTemplateProposalAutoEffectsAndRollsBackOnDegradation`:观察期内 10 个完成单中 3 个被关口驳回(退回率 +30pp,超过 +10pp 阈值)→ `CloseTemplateProposalObservations` 判劣化 → **自动回滚到 BaseVersion**;提案记录落 `rollback` 字段(toVersion/reason=auto:degradation:…/at/metrics),经 `TemplateProposal`/`TemplateProposals` 可查;cmd 侧 `closeProposalObservations` 每个调度 tick 调用并打日志(`cmd/looplite/scheduler.go`)。健康路径见 `TestTemplateProposalObservationClosesHealthy`(落 `observedUntil`,无回滚)。

### 验收 ④:ClassifyRisk 纯函数单测覆盖 5 高 + 4 低(9 条),不依赖 llm 包

`internal/workflow/risk_test.go` 12 个测试函数,覆盖:

| A8 规格 5 条高风险 | 测试 |
|---|---|
| 1 关口数量/位置/判定条件 | `TestGateChangeIsHighRisk`(含关口滑动:4 节点 junction 重排,关口拓扑秩不变 → 仍 LOW_REORDER;关口换位 → HIGH_GATES) |
| 2 验收条目增删 / 判定依据变化 | `TestAcceptanceRejudgedIsHighRisk`(判定依据 = (id, required);仅措辞 = LOW_ACCEPTANCE_WORDING) |
| 3 所需资源变化 | `TestResourceChangeIsHighRisk` |
| 4 状态机动作集/流转规则 | `TestTransitionChangeIsHighRisk` |
| 5 适用范围变化 | `TestScopeChangeIsHighRisk` |

| A8 规格 4 条低风险白名单 | 测试 |
|---|---|
| 1 节点引导措辞改写 | `TestPromptRewordingIsLowRisk` |
| 2 验收表述细化(依据不变) | `TestAcceptanceWordingRefinementIsLowRisk` |
| 3 节点顺序调整(关口位置不变) | `TestSafeReorderIsLowRisk` |
| 4 非判定性元数据 | `TestMetadataChangeIsLowRisk` |

另有精化守卫:`TestContractChangeIsHighRisk`(交付契约/返工策略)、`TestNodeSetAndTemplateGuards`(节点增删/换模板 id)、`TestIdenticalDefinitionsReportNoChange`(NO_CHANGE)。

**与 llm 包分离的证据**:`grep -rn 'looplite/internal/llm' internal/workflow/` → **0 命中**;`ClassifyRisk` 无时钟、无 store,同输入恒同输出。

**规则 ID 与规格的映射**:规格五条高风险各占一个具名常量(`HIGH_GATES`/`HIGH_ACCEPTANCE`/`HIGH_RESOURCES`/`HIGH_TRANSITION`/`HIGH_SCOPE`);「不在白名单的一律高风险」精化为四个具名通道(`HIGH_TEMPLATE`/`HIGH_NODE_SET`/`HIGH_CONTRACT`/`HIGH_UNCLASSIFIED`),留痕能说出改的是什么。语义不变:白名单外一律高风险。

### 验收 5:硬约束逐条可判

| 硬约束 | 落点与证据 |
|---|---|
| 不满样本门槛不自动生效 | 验收 ① 第 3 步(fresh → pending/sample_insufficient);`workflow.SampleSufficient`(20 单中 ≥15 完整,`SampleWindow=20`/`SampleRequired=15`);repo 测试 `TestTemplateProposalWindowWaitsForSamples`(3 单 < 10 不收口) |
| 观察期劣化自动回滚,记录可查 | 验收 ③;窗口 = 10 个完成单(在 ProposedVersion 上、created_at ≥ 提案时刻)**或 14 天**,取先到(`ObservationOrders=10`/`ObservationWindow=14*24h`) |
| 单模板 7 天内第二次提案被拒(自动路径) | 验收 ① 新增段:自动生效后立即再提案 → **pending / frequency_limit**;`AutoEffectCooldownActive` 预查 + `AutoEffectTemplateProposal` 事务内**重查**(并发竞态防护);人工仍可拒绝该 parked 提案(测试里 reject → rejected)。语义:拦截的是自动生效路径,人工确认通道保留(评估闸门同读:eval-fail 只拦自动,不拦采纳——新模板无历史必然 eval-fail,若拦采纳则新模板永久冻结) |
| 每次判定留痕含规则命中项 | `risk.hitRules` 随提案落库;账本 list/GET 返回;验收 ①② 的 HTTP 测试断言了 hitRules/level 在响应里 |
| 留痕不可变 | `workflow_template_proposals` 只有插入与状态流转更新,无删除路径;回滚只动模板 current 指针,不重写版本内容(与 A2「发布 = 新增版本」同一语义) |

### 验收 6:两条 grep 阶段末复跑

见第 8 节(0/0/1 命中,唯一命中为 A0 已声明的 CSP 字面量豁免)。

### 验收 7:两条顺带项随证据包报

1. **`GET /api/flow-templates`**(A2 结卡批准的规格五修正案):`3c77f7a` 落地——端点 + 只读测试(`TestFlowTemplatesListedOverHTTP`:catalog 200、agent token 200、匿名 401)+ 需求池模板下拉换掉文本框 + plan.md 规格五清单同步。
2. **migrations/README.md 冻结边界**(001 一旦在真实环境执行过即视为已发布,此后只增不改):`3c77f7a` 落地。

### D 编号对照

| D | 内容 | A3 的落点 |
|---|---|---|
| D25 | 指标底座走工单事件与 acceptance_results | `workflow/metrics.go`:节点 span = 同工单同 node_id 事件首尾差;样本完整 = claim+submit+approve 事件齐;退回率/验收不通过率从事件与双判定表派生,**未另起指标表** |
| D26 | 工单锁模板版本 | 验收 ① 第 5 步:自动生效发布 v2 后,新工单 claim 锁 v2;在途单不漂移(A2 已测) |
| D28 | 规则引擎,不用模型自评 | 验收 ④;LLM 只起草(输出还要过 ValidateTemplate + 规则引擎),`risk.hitRules` 全部由代码算出 |
| D29 | 低风险自动生效 + 高风险人工确认 | 验收 ①②;四条硬约束 + 劣化判定齐全,缺一自动生效不成立(见验收 5) |

---

## 5. HTTP 面与契约

- 端点 5 条:`POST /api/workflow-template-proposals`(创建,LLM 未配置 503)、`GET …proposals`、`GET …proposals/:id`、`PUT …proposals/:id`(裁决 adopt/reject)、`POST …proposals/:id/rollback`。前 GET/GET:id/PUT 三条是 A8 三.7 预写清单;**POST 与 rollback 是清单外新增,见偏差 1/2**。
- 全组挂 `requireHuman`:agent token 403(测试断言)。
- 错误映射(`respond.go`):`ErrProposalConflict`/`ErrFrequencyLimit` → 409,`ErrProposalNotFound` → 404。
- OpenAPI 契约:`docs/api/openapi.yaml` 增 5 条路径 + `TemplateProposal` schema + Unavailable 响应;`openapi_test.go` 契约计数 **24 端点**(A2 末 19),operationId/summary/response 齐全,不含内部控制面。
- 前端:`web/app.js` 模板优化视图(导航第六项)——提案列表(状态徽标/原因/风险命中/离线评估/样本/回滚记录,行头点击展开)+ 提出优化表单(模板下拉 + 指令)+ 待判定提案的采纳/驳回(askInline 填裁决意见)+ 自动生效提案的回滚按钮。原生 prompt/confirm 禁令沿用 askInline。
- 调度器:`cmd/looplite/scheduler.go` 每 tick(30s)调 `CloseTemplateProposalObservations`,劣化回滚与健康收口各打一行日志。

---

## 6. 偏差声明

1. **`POST /api/workflow-template-proposals`(清单外端点)。** 规格五/A8 三.7 预写的是 GET 列表、GET 单条、PUT 裁决;提案必须有创建入口环才闭合。创建是平台动作(LLM 起草后经校验/评级入库),模型从不直接写模板版本。按 flow-templates 修正案同一模式:plan.md 规格五清单已同步,结卡报核。
2. **`POST …/:id/rollback`(清单外端点)。** A8 硬约束 4「人工随时可查、可回滚」——调度器只覆盖自动观察期的回滚,人工回滚需要入口。plan.md 规格五清单已同步,结卡报核。
3. **分诊顺序:风险 → 样本 → 离线评估 → 频率。** A8 说「评估通过后方可进入生效判定」;本实现把评估闸门作为生效路径的前置(满足才自动生效),但**报告原因时**风险最先(高风险是头条,也是 D28 的关口),样本次之(对无历史的新模板,「样本不足」比「no_baseline_history」更可行动)。语义不受顺序影响:任一不满足都不自动生效。
4. **eval-fail 只拦自动生效,不拦人工采纳。** 新模板无历史必然 `no_baseline_history`,若连人工采纳也拦则新模板永久冻结。文档化读法,记录于此。
5. **频率上限只拦自动路径。** 「7 天内第二次提案被拒」的读法:第二次提案被**拒绝自动生效**(parked 为 frequency_limit),人工确认通道保留(验收 5 表内已测)。自动生效 tx 内重查冷却,防并发竞态。
6. **高风险 5 条精化为 9 个 HIGH_\* ID。** 规格五条各占具名常量;白名单外一律高风险的兜底条款精化为 4 个具名通道,留痕可读。语义不变(见验收 ④)。
7. **观察期窗口计数口径**:完成单 = 状态 done、`FlowTemplateVersion == ProposedVersion`、`created_at ≥ 提案 CreatedAt`(该版本自身的历史,不受后续版本混入)。节点 span 允许多事件节点计入样本(工单未走完也有节点耗时);样本完整以事件三件套判。
8. **验收不通过率的两个人工判定口径**:两窗同人群(提交流与关口流的判定都计入),口径在基线窗与观察窗一致,可比。
9. **llm 叙事调用失败只损 note 不损判定**(A8「失败降级」的落点);起草调用失败 = 创建拒绝(503),不落半截提案。
10. **proposals 全路由 requireHuman。** A8 三.7 说 web 侧列建议与裁决;裁决人是人,模型/token 不是自优化环的决策者(D28 的延伸)。agent token 403 有测试。
11. **前端「模板优化」视图超出 D8 点名的四个视图。** A8 三.7「web 侧列建议与裁决建议」需要 UI 消费方;实现为第六个导航项,复用既有组件语言。

---

## 7. 归属列

`python tasks/evidence/attribution.py .`:**upstream-derived 97**(与 A1/A2 末一致,A3 没有改动任何上游派生文件的归属),自撰文件 **83**(A2 末 66,+17 = 本证据包 + migrations/007 + 新增源码与测试文件,全部 `not_in_upstream`)。树内文件总数 180 = 97 + 83。

---

## 8. 删除「删干净」验证与阶段末 grep

```
$ python tasks/evidence/upstream_diff.py
checked=97 verbatim_identical=0 substantively_equivalent=0 not_in_upstream=83

$ python tasks/evidence/content_check.py
VERBATIM (byte-identical, any path): 0
EQUIVALENT (comment/whitespace-only, any path): 0
BINARY identical: 0

$ python tasks/evidence/content_match.py --mode tree
looplite_tree_files: 0 file(s) with upstream bytes
verbatim_identical=0
equal_after_normalization=0

$ python tasks/evidence/deletion_check.py .
survived_from_upstream=97   (与 A0/A1/A2 末一致;A3 零删除上游文件)

$ python tasks/evidence/link_check.py .
checked=35 broken=0
```

阶段末 grep(范围 `*.go/*.js/*.sql/*.html/*.yaml/*.css`,排除 `tasks/` 与 `.git/`):

- 厂商名 `gongfeng|tapd|codebuddy|copilot`:**0 命中**。
- `agentflow|AGENTFLOW`:**0 命中**。
- `sandbox`:**1 命中**,`internal/preview/gateway.go:226` 的 CSP 字面量,A0 已声明的唯一豁免项。A3 未新增命中。

---

## 9. 监督裁决落档

1. **msg_fc85591ec957(A2 结卡裁决)**:①`GET /api/flow-templates` 规格五修正案 → `3c77f7a` 落地(验收 7);②migrations/README.md 冻结边界 → 同提交落地;③两条偏差(001 原地编辑、handoff 语义)被接受,无遗留动作;④defect-fix-flow 真机与 MySQL 真机两项结转 Checkpoint A(本证据包第 10 节沿用)。
2. **A8 全文(41cd43d)条款对照**:边界句(不替 agent 干活/不代替工单执行/平台无执行能力)落在 `internal/llm` 包文档与 flow_proposals.go 文件头;两用途纪律由 grep 佐证——`\.Complete(` 全树仅 2 处调用(`internal/httpapi/flow_proposals.go:67` 叙事、`:115` 起草);建议实体 12 个字段全部落库(migrations/007:diff/指标快照/提出时间/状态/命中项/裁决人/裁决意见/生效版本/回滚记录);指标底座不依赖 run 表(D25,表已不存在)。
3. **「清单外新增停下报」纪律**:A3 新增包 `internal/llm`(A8 落地内容 1 预授权)、新增表 `workflow_template_proposals`(migrations/007,A8 落地内容 2 预授权)、新增端点 POST 与 rollback(偏差 1/2,清单已同步,结卡报核);`go.mod`/`go.sum` **零改动**(无新依赖,LLM 客户端纯标准库 net/http)。
4. **强推纪律**:A3 全程未强推(本证据包 push 为普通快进);force push 仍归 A4 独占。

---

## 10. 未完成 / 已知缺口

1. **LLM 真机走查未做(有意的)**:管线 HTTP 测试用假 completion 端点走通全链;真机需要配置 `LOOPLITE_LLM_BASE_URL`/`LOOPLITE_LLM_MODEL`(开放问题 4 仍待 Owner 定 provider)。配置缺失时创建提案 503,平台其余功能不受影响(启动日志明示)。结转 Checkpoint A:Owner 定端点后真机走一条「提出 → 判定 → (自动生效或人工)」。
2. **defect-fix-flow 真机未走**(A2 结卡结转,Checkpoint A 前置,可与 A4 并行):dev-flow/test-flow 已走,三类缺一。
3. **MySQL 真机验证或 D3 降级 SQLite-only**(A2 结卡结转,Checkpoint A 前置;届时监督升级为拍板项)。
4. **观察期收口依赖进程内 tick(30s)**:单机单进程部署形态(D3)下成立;多实例部署需要外部化(当前不做,清单外)。
5. **API token 身份不能看 proposals(403)**:requireHuman 全组生效。若 Checkpoint A 后需要 agent 只读账本,属清单变更,届时报核。

---

## 11. 随包提交的复现脚本

沿用 A0 的 8 个,全部在 `tasks/evidence/`,A3 未新增脚本(全部复用):

| 脚本 | 本包用途 |
|---|---|
| `tree_count.py` | 第 2 节树净计数(`--ref 5b94a8c` / `--ref 0947124`) |
| `upstream_diff.py` | 第 8 节按路径比对 |
| `content_check.py` | 第 8 节按内容比对(路径无关) |
| `content_match.py --mode tree` | 第 8 节 tree 模式(A4 用 history 模式) |
| `deletion_check.py` | 第 8 节删干净验证 |
| `link_check.py` | 第 8 节文档链接检查 |
| `attribution.py` | 第 7 节归属列 |
| `closure_table.py` | 保留闭包复核(新包 `internal/llm` 依赖边指向树内标准库与 `internal/credcrypt`) |
