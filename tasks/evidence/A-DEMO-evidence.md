# A-DEMO 证据包：真端点「提出→判定」演示（一次运行）

> 本演示验的是**真实模型的输出能不能进决策链**这一次运行的事实：真
> completion → 真客户端解析 → 草稿进 ClassifyRisk → 提案落库 → 人工裁决
> → 模板发布。不验模型质量，不做点预测，不写「自优化能力验证完毕」。
> 缓存命中如实报，不承诺必中（服务商有最低缓存门槛）。

## 1. 配置与边界

- 端点：`https://api.deepseek.com`（OpenAI 兼容），模型 `deepseek-flash`，
  key 从 `.env` 读（`<redacted>`，全程未落任何文件/日志/命令行/回信——
  预检走 curl `--config` 临时文件，用后已删）。
- 一次运行卡：任何平台代码零改动；预算 ≤7 次真实调用（预检 1 + 演示弧 4
  + 诊断余量 2）。
- **模型形态如实记录**：`deepseek-flash` 是推理型模型——响应带
  `reasoning_content`，推理 token 计入 completion。平台客户端不设
  `max_tokens`，答复落点是 `choices[0].message.content`，解析路径不受
  影响（预检实测：max_tokens=1 时 content 空、finish_reason=length）。

## 2. 机制（监督裁决 msg_165ab059d2ee）

卡面「HTTP 发模板」在当前树没有路径（模板写口只有 GET
`/api/flow-templates`，server.go:91；PublishFlowTemplate 被测试与
`tasks/evidence/a4/walkflow/main.go:74` 调用，HTTP/MCP 均无写口——
申报措辞曾过头为「只被测试调用」，监督指正，结论不变）。裁决的合规路径：

- **模板**：`-migrate` 应用的 `migrations/sqlite/004_seed_flow_templates.sql`
  种子 6 个已发布模板，按「payload 最小」选定 **test-flow（1159 字节）**
  （库实测：test-flow 1159 / generic-product-delivery 1243 /
  defect-fix-flow 1399 / generic-frontend-delivery 1412 /
  generic-backend-delivery 1468 / dev-flow 1507）。
- **账户**：committed 走查工具 `tasks/evidence/a4/walkseed`
  （`-db -login -password`，走 store.PutUser + SetUserCredential 正路
  封存，零副作用）。
- 20 单历史纯 HTTP（建单带 flowTemplateId），零 token。

## 3. 预检（1 次真实调用）

HTTP 200，模型在答。usage 实数（端点原文）：

```json
{"prompt_tokens":31,"completion_tokens":1,"total_tokens":32,"prompt_tokens_details":{"cached_tokens":0},"completion_tokens_details":{"reasoning_tokens":1},"prompt_cache_hit_tokens":0,"prompt_cache_miss_tokens":31}
```

端点同时回报 DeepSeek 拼写（prompt_cache_hit_tokens）与 OpenAI 拼写
（prompt_tokens_details.cached_tokens）及 miss 数——Raw 整存的价值当场兑现。

## 4. 演示弧（4 次真实调用）

20 单历史（纯 HTTP，test-flow，全部 done）后，两条提案的 API 原文要点：

**提案一**「把引导语改温和些」→ **pending / risk_high**，hitRules=`[HIGH_TRANSITION]`。
真模型保持 5 节点不变，但动了流转（defaultTarget/edges 层面）——超出
「只改措辞」的指令范围，风险引擎拦下，留在人工队列（未裁决，decidedAt 空）。
离线评估 verdict=pass；叙事说明由模型撰写（"…test-flow v1, with the node
count unchanged from 5 to 5…"）。

**提案二**「加一条压测验收条件」→ **pending / risk_high**，hitRules=
`[HIGH_ACCEPTANCE×2, HIGH_NODE_SET, HIGH_SCOPE, HIGH_TRANSITION×2]`。
真模型加验收条件的同时**自行裁掉了 test-cases 与 test-judge 两个节点**
（5→3），风险引擎逐条命中。人工裁决 adopt（decidedBy=chain-human，
decidedAt=2026-12-05T14:38:03Z）→ **发布 v2**（published_by=chain-human，
current=1；v1 种子版本保留可读）。库实测：flow_template_versions 两行、
workflow_template_proposals 台账两行、20 单 done。

这次运行的如实读法：真模型的草稿两次都**改超了指令范围**（一次动流转、
一次裁节点），风险引擎两次都拦下并给出逐条命中，人工关口完成裁决与发布
——「真模型输出进决策链」成立，且链路的护栏对真实模型的过度发挥有效。
草稿解析零失败（无 markdown 围栏问题），诊断余量 2 次未动用。

## 5. usage 日志行与 token 合计

服务日志原文（完整日志见 §6 路径）：

```
2026/12/05 22:37:40 llm: model=deepseek-flash prompt=695 completion=4706 cached=0
2026/12/05 22:37:41 llm: model=deepseek-flash prompt=88 completion=204 cached=0
2026/12/05 22:38:01 llm: model=deepseek-flash prompt=696 completion=4186 cached=512
2026/12/05 22:38:02 llm: model=deepseek-flash prompt=88 completion=106 cached=0
```

| 调用 | prompt | completion | cached |
|---|---|---|---|
| 预检 ping | 31 | 1 | 0 |
| 草稿 1 | 695 | 4706 | 0 |
| 叙事 1 | 88 | 204 | 0 |
| 草稿 2 | 696 | 4186 | **512** |
| 叙事 2 | 88 | 106 | 0 |
| **合计（5 次）** | **1598** | **9203** | **512** |

- 预算：5/7 次（预检 1 + 弧 4），诊断余量 2 次未用。
- **缓存命中实数**：第二次草稿调用 696 个 prompt token 中 512 个命中前缀
  缓存（两条草稿读同一 v1 前缀：system + 模板 JSON；第一次调用冷缓存为
  0）。A-LLM-2 的重排在真端点上兑现。叙事调用 prompt 仅 88 token，未命中
  （端点未回报命中，如实记 0）。
- completion 远高于普通对话模型：deepseek-flash 是推理型，推理 token 计入
  completion（预检响应含 completion_tokens_details.reasoning_tokens）。

## 6. 现场保留

本机原位（监督在库副本上独立核，不重跑）：

```
C:\Users\yimo\AppData\Roaming\orca\chat-scratch\9c7a656efa19b630d294acca38a9ae87\a-demo\
  demo.db          演示库（迁移 [1..7] + walkseed 账户 + 20 done 单 + v1/v2 + 台账 2 行）
  server.log       完整服务日志（含上面 4 行 usage）
  summary.txt      摘要（首行 # llm_endpoint=real-deepseek）
  answers\         提案弧 API 原文（proposal-1.json / proposal-2.json /
                   proposal-2-adopted.json / flow-templates-final.json）
  arc.sh           驱动脚本（本次运行的准确步骤）
```

key 不在现场任何文件中（.env 留在仓库根，未复制；env.sh 只含一次性
keyring/会话密钥，非真实凭据）。

## 7. 纪律

- 平台代码零改动（运行卡）；A3 判定规则零触碰；
- key 全程 <redacted>；预算 7 次封顶（实耗 5），失败不自动重试超 1 次
  （演示弧一次跑通，零重试）；
- 全篇无「验证完毕」读法：本包 = 一次运行的事实记录。

## 8. 勘误（2026-12-06，监督裁决 msg_7d1242e9f0ca）

**§4 的两处语义框架作废。** 演示的传输层有一个当时无人核到的缺陷：
curl `--data-binary` 的 argv 中文在 Git Bash → UCRT64 原生 curl 的参数
转码中变成 GBK 字节（echo 服务器字节级实证），平台收到后按 JSON 规范
把无效 UTF-8 替换为 U+FFFD 落库。三件事写清：

1. **intended 指令原文**：「把引导语改温和些」「加一条压测验收条件」
   （arc.sh 文件字节正确，od 验证）；
2. **模型实际收到的字节**：乱码——两条 instruction 与 20 个工单标题在
   库内均为 U+FFFD（EF BF BD）替换符。**「模型对真指令的回应」本次未
   被证明**；
3. **模型实际做了什么**：提案一在指令不可读的情况下保持了 5 节点但动
   了流转；提案二是**合并精简**——裁掉 test-cases 与 test-judge，并把
   它们的验收项并入存活节点（t-c1→test-plan、t-j1→test-execute），
   **没有新增验收条件**。§4「加验收条件的同时自行裁掉两节点」的措辞
   作废（监督原措辞一并作废）。

不受影响、仍然成立的：4 次真实调用与 usage 合计、缓存命中 512/696
（前缀=system+模板 JSON，来自平台自身 DB，UTF-8 完好）、风险引擎两次
逐条命中、人工 adopt 发 v2、草稿解析零失败。**护栏结论按更强读法保留：
指令完全不可读时，真模型仍给出结构合法的改写，引擎照样逐条咬住。**

修复（已验证）：body 走文件 `--data-binary @file.json`，不过 argv，
字节级干净。补跑（A-DEMO-2）用修复后的传输回答「模型对真指令的回应」。

## 9. CI

本卡未改代码；证据提交（789a723）触发的既有三 job 复跑全绿：run
**47531791894**（sqlite ✓ / mysql ✓ / compare ✓），
`https://github.com/jiangfire/looplite/actions/runs/47531791894`。
