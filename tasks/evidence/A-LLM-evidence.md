# A-LLM 证据包：自优化链路的管道验证（假端点）

> 本卡验证的是**管道**：一个真的 chat-completion 响应如何从端点出发，经平台
> 的真客户端（payload、鉴权头、响应解析）变成草稿、风险判定、台账记录与发布
> 的版本。**本卡不验证任何真实模型的能力**——端点是仓库内的剧本替身
> （`internal/llm/llmtest`），CI 摘要带 `# llm_endpoint=fake-scripted` 标记。
> 「真端点」一节留空，等 Owner 提供端点与 key。

## 1. 放置方式（监督批准，msg_9ff13fae3c73）

替身在 `internal/llm/llmtest`，独立小包：

- 不放 `cmd/`：产物是「链路可跑」，不是多一个可执行文件；
- 不塞进 package llm：生产文件只引 bytes/context/json/errors/fmt/io/net/http/
  os/strings/time + credcrypt，httptest 只在 `_test.go`；internal/llm 被
  `cmd/looplite/main.go`、`internal/httpapi/flow_templates.go`、`server.go`
  三处生产代码引用，替身进包 = httptest 链进生产件；
- 不做成 `_test.go`：跨包不可引，而链路测试在 httpapi 侧；
- 先例：`internal/repo/opentest.go`（测试专用可被引、生产不引）。
  `internal/mcpserver/server.go` 的 `httptest.NewRequest` 是造请求对象不是
  起服务器，不构成先例（监督指出，采）。

## 2. 替身断言的是平台发来的请求（逐字段）

核了 `internal/llm/llm.go:105-149` 后，替身对每个平台生成的字段都有断言：

| 断言 | 依据 |
|---|---|
| `POST /chat/completions` | llm.go:116 `c.baseURL+"/chat/completions"` |
| `Content-Type: application/json` | llm.go:120 |
| `Authorization: Bearer <key>` 精确匹配；未配 key 时该头必须缺席 | llm.go:121-123（仅 key 非空时设） |
| 请求体**恰好** `model`/`messages`/`temperature` 三键，多一个少一个都记失败 | llm.go:105-112 |
| `model` 等于替身期望的模型名 | 剧本自持期望值，与环境变量独立 |
| `temperature == 0.2` | llm.go:111 字面量 |
| `messages` 恰好 `[system, user]` 两条，各自只含 role/content，content 非空 | llm.go:107-110 |

断言失败 = 回 500 + 记 `Failures()` + `t.Errorf`：客户端调用随之报错，链路
必红。每个请求（含被拒的）记录在 `Requests()`，替身回的 answer 也记录——
上层测试据此断言「平台存的就是模型回的」，而**不需要与剧本共享任何字符串**。

## 3. 剧本由请求内容选回复（不符即红的前提）

替身只提供规则表 `Match(Request) bool / Answer(Request) string`，**没有回放
固定答案的接口**。A3 剧本模拟「按指令改写模板的模型」：从 user 消息解析
`Current template:` 后的模板 JSON，按 instruction 做模型行为——

- 指令含「温和」→ 把 `nodes[0].rolePrompt` 改成替身自己选的措辞；
- 指令含「压测」→ 给 `nodes[0]` 加一条替身自己起 id 的验收条件
  （`llmtest-load-1`）；
- 叙事调用（system = proposalNarrativeSystem）→ 一段替身自己的说明。

无规则匹配 = 500 + 记失败。收敛过程中这条真的咬过一次：管道测试里冷却提案
的指令是「再改一次」，不含任何片段，替身拒答、链路 502——一条没有可执行内
容的指令拿不到答案，这正是设计要的行为（该测试的指令随后改成「把引导语再
改温和些」，冷却断言与指令文本无关）。

## 4. 替身只有一份（验收 grep）

```
$ grep -rn "httptest.NewServer" internal/ --include=*.go | grep -v "_test.go"
internal/llm/llmtest/llmtest.go:90   ← 唯一的 LLM 端点替身
```

`flow_proposals_test.go` 的 `fakeCompletionClient`（只回固定文本的裸服务器）
已删，三个既有测试改用 `llm_fake_test.go` 的剧本规则；它们的断言本来就只断
语义（status/risk/version），不引用替身文本，收敛后依然如此。
`internal/llm/llm_test.go` 保留——它测客户端，与端点替身职责不同（监督划界）。

## 5. 管道验证（假端点）：A3 全链真机

`internal/httpapi/selfopt_e2e_test.go`（`LOOPLITE_E2E_DSN` 门控，与业务链
同一套 helper、同一个库）：真 HTTP、真库、真客户端。链路：

1. 首提 → **样本门槛**：pending / sample_insufficient，hitRules=[LOW_PROMPT]；
2. 20 单真 HTTP 走完（建单→认领→开工→提交→关口通过）攒历史；
3. 再提 → **自动生效** v2，记录带非零 `decidedAt`（7 天冷却的键，100024d）；
4. 新单绑定 v2（锁版本实证）；
5. 冷却期再提 → **frequency_limit** 拦截，人拒；过时首提人也拒掉；
6. 新版本上 10 单、3 单关口驳回（回流率 +30 点）→
   `CloseTemplateProposalObservations` **自动回滚**到 v1，rollback 记录
   reason=auto:degradation:*；
7. 高风险提案（替身加验收）→ **HIGH_ACCEPTANCE** → pending/risk_high →
   人工 adopt → **发布 v3**，decidedBy 落账；
8. 新单绑定 v3；台账 4 条逐条带 hitRules；替身零 flag、恰好 8 次调用
   （4 提案 × 草稿+叙事）。

四条硬约束各自有独立断言，不是靠链路跑完顺带覆盖。**范围说明**：观察期收
口在真服务里由调度器 30s tick 调 `CloseTemplateProposalObservations`，测试
在同一个 store 上直接调这同一个方法；调度器 tick 的接线不在本卡范围。

本机实测（SQLite 真库）：链路 0.7s 绿。

### 5.1 变异测试（三条，全红，均已还原）

| 变异 | 红的落点 |
|---|---|
| 冷却判定放宽（httpapi 分诊 `case false`） | **store 事务内复查兜住**：409 frequency limit——分诊层被绕过仍有第二道，纵深防御实证 |
| `workflow.Degraded` 恒 false | 「the degraded template is still v2, want rolled back to v1」 |
| `TemplateSampleSufficient` 恒 true | 首提 statusReason 变成 offline_eval_failed（空基线评估不过），断言咬住 |

### 5.2 CI

两个 job 各加一步（`TestTheSelfOptimizationChainOnARealDatabase`，复用
`LOOPLITE_E2E_DSN`/`LOOPLITE_E2E_SUMMARY`），摘要在业务链之后**追加**：

```
# llm_endpoint=fake-scripted      ← 标记行，compare 剥 # 行时不进状态比对
llm.requests=8
proposal.sample=pending/sample_insufficient
proposal.auto=auto_effective
proposal.cooldown=pending/frequency_limit
proposal.highrisk=pending/risk_high/HIGH_ACCEPTANCE
proposal.adopted=adopted
observation=auto_rollback
ledger=4
```

状态行全部方言无关（语义值，无 id、无时间戳），两库逐字相同。
本机模拟两链共写一份摘要 + `grep -v '^#'` 比对：机制成立。
CI run **47517697006** 一次全绿（sqlite ✓ / mysql ✓ / compare ✓），链接
`https://github.com/jiangfire/looplite/actions/runs/47517697006`；两份
artifact 均已下载核对：标记行与 8 行状态行两侧逐字相同。

## 6. 真端点（待 Owner）

**未做。** 等 Owner 给一个 OpenAI 兼容端点与 key（形态已裁决：baseURL/model/
key 全自配置，key 走 credcrypt `lf1:` 封存），做一次真机「提出→判定」，验
模型输出能不能进决策链。本卡的绿色**不构成**对真实模型能力的任何结论。

## 7. 纪律

- 未改 A3 的判定规则（ClassifyRisk 规则集与命中逻辑零改动）；
- 未动 `internal/llm` 客户端形态（零改动，`llm.FromEnv` 直接造）；
- 未放宽任何硬约束（三条变异证明它们仍然咬）；
- CI workflow 只加了两个步骤与注释，其余部分未碰；
- 全篇无「自优化闭环验证完毕」读法：本卡 = 管道验证（假端点）。

## 8. 收口

监督复审**通过，收口**（msg_9db45eb76b9f，2026-12-05）。六条验收监督全部独立
核过，未采用本包结论：三次替身变异（temperature 改值 / payload 加键 / 路径加
前缀）各红；劣化规则变异红在 `selfopt_e2e_test.go:251`；CI 步骤两侧
RUN→PASS 非 SKIP；两份 artifact 监督自行下载 diff 逐字节相同；替身唯一性
全量 grep 分类核对；禁区（判定规则 / 客户端形态 / 硬约束）零触碰。
监督留档一点：冷却变异红在 store 事务内复查（分诊层被绕过仍 409 兜住）是
纵深防御的实证，不是测试巧合（§5.1）。

项目唯一开口：真端点（Owner 侧 .env 三行，文件已建好等填）。Owner 填好后
监督给真机演示的验收口径，届时开卡。
