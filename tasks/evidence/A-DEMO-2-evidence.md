# A-DEMO-2 证据包：补跑——真模型对真指令的回应

> 本包回答 A-DEMO 因传输损坏（见 `A-DEMO-evidence.md` §8 勘误）未能回答的
> 问题：**真实模型对真实指令的回应是什么**。补跑参数照监督裁决
> （msg_7d1242e9f0ca）：@file 传输修复、指令逐字节沿用、无 20 单历史、
> 4 次真实调用、不追 auto_effective。结论先行：**两次草稿都精准回应了
> 指令——措辞指令得到纯措辞改写，加验收指令得到恰好一条新验收；护栏
> 各自按正确理由拦下。**

## 1. 干净往返证明（库内 hex）

demo2.db `workflow_template_proposals.instruction` 前 24 字节（hex）：

```
提案一: E68A8A E5BC95 E5AFBC E8AFAD E694B9 E6B8A9 E5928C E4BA9B  = 把引导语改温和些
提案二: E58AA0 E4B880 E69DA1 E58E8B E6B58B E9AA8C E694B6 E69DA1 E4BBB6 = 加一条压测验收条件
```

与 intended 逐字节一致（对照 demo-1 库内同字段全为 EF BF BD）。传输修复
（body 走 `@file`，不过 curl argv）有效。

## 2. 提案弧（API 原文要点）

**提案一「把引导语改温和些」→ pending / sample_insufficient**，
hitRules=`[LOW_PROMPT×5]`：模型只动措辞，无任何结构性命中。离线评估
fail / findings=`[no_baseline_history]`——无历史基线，评估如实报「比不了」。
样本门拦下（无 20 单历史是本次设计，监督批准）。

**提案二「加一条压测验收条件」→ pending / risk_high**，
hitRules=`[HIGH_ACCEPTANCE]`：恰好一条高风险命中。离线评估
findings=`[acceptance_grew:5->6, no_baseline_history]`——验收 5→6，正是
指令所求。

## 3. 模型到底改了什么（newDefinition vs v1，逐字段 diff）

两条提案均起草于 v1（未采纳任何一条，见 §6 说明）。

> 读法注记（监督 msg_fa5a05864127）：种子 v1 的手写 JSON 省略
> position/maxAttempts/maxReworks 等键，平台重 marshal 的草稿把它们写成
> 显式零值——缺席键与显式零值解析后是同一个 Go 零值，**语义零差异，
> 不计为改动**。拿裸 JSON diff 读会报出十余处伪差异，勿踩。

**提案一草稿**：节点集不变；6 处措辞改写、零结构改动——

```
[test-plan.rolePrompt]   你负责把需求变成可执行的测试安排。
                      → 想请你帮忙把需求梳理成可执行的测试安排。
[test-plan.taskPrompt]   定范围、策略与通过标准,写清不测什么。
                      → 麻烦先把范围、策略与通过标准定下来,也顺便写清这次不测什么…
[test-cases.taskPrompt]  按范围写用例与脚本,用例可重复执行。
                      → 请按已定的范围编写用例与脚本,尽量让用例可以重复执行…
[test-execute.taskPrompt] 执行全部用例,逐条留结果与证据。
                      → 请把全部用例执行一遍,逐条留下结果与证据,方便后续核对。
[test-judge.taskPrompt]  判定每条失败用例:是缺陷就建缺陷修改工单…
                      → 麻烦逐条看一下失败的用例:如果判断是缺陷,就建一个缺陷修改工单…
[test-report.taskPrompt] 核对报告与判定结论一致,逐条给出通过或驳回。
                      → 请帮忙核对报告与判定结论是否一致,并逐条给出通过或驳回即可。
```

**提案二草稿**：节点集不变；恰好一处新增、零其他改动——

```
[新增验收] test-execute / t-e2: 压测场景按计划执行且关键指标达标 (required=true)
```

对照 demo-1（乱码指令）：模型动流转、裁节点、合并验收项——自由发挥。
同一模型、同一模板，指令可读后行为从「自由发挥」变成「精准执行」。

## 4. usage 日志行与 token 合计

```
2026/12/06 09:11:10 llm: model=deepseek-flash prompt=696 completion=974 cached=512   ← 草稿 1
2026/12/06 09:11:11 llm: model=deepseek-flash prompt=93 completion=206 cached=0     ← 叙事 1
2026/12/06 09:11:15 llm: model=deepseek-flash prompt=696 completion=1061 cached=512  ← 草稿 2
2026/12/06 09:11:16 llm: model=deepseek-flash prompt=105 completion=217 cached=0    ← 叙事 2
```

| 调用 | prompt | completion | cached |
|---|---|---|---|
| 草稿 1 | 696 | 974 | **512** |
| 叙事 1 | 93 | 206 | 0 |
| 草稿 2 | 696 | 1061 | **512** |
| 叙事 2 | 105 | 217 | 0 |
| **本跑合计** | **1590** | **2458** | **1024** |
| 项目累计（9 次） | 3188 | 11661 | 1536 |

- **跨运行缓存命中**：本跑草稿 1 是「冷启动」却 cached=512——DeepSeek 的
  前缀缓存跨运行存活（demo-1 昨晚缓存的同一 v1 前缀，约 10.5 小时后仍
  命中）。两次草稿各命中 512/696。
- completion 远低于 demo-1（974/1061 vs 4706/4186）：指令可读后模型的
  推理量大幅下降——乱码让模型「绞尽脑汁」，真话让模型「照章办事」。

## 5. 现场保留

```
C:\Users\yimo\AppData\Roaming\orca\chat-scratch\9c7a656efa19b630d294acca38a9ae87\a-demo-2\
  demo2.db       补跑库（迁移 [1..7] + 账户 + 台账 2 行，test-flow 仍 v1）
  server2.log    完整服务日志（含 4 行 usage）
  answers\       提案弧 API 原文 + 请求 body 文件（p1-body.json / p2-body.json）
  arc2.sh        驱动脚本（@file 传输）
```

demo-1 现场（`a-demo/`）原样保留，勘误引它。key 不在任何现场文件。

## 6. 说明与纪律

- **未采纳任何提案**（两条均 pending 留人工队列）：裁决口径「不追
  auto_effective」；两条草稿同基 v1，若都采纳会产生一个也基于 v1 的
  误导性 v3；人工关口机制已由 demo-1 证明。diff 用 newDefinition vs v1
  呈现，「模型改了什么」不依赖发布。
- 平台代码零改动；预算：本跑 4 次（项目累计 9 次）；失败即停、零重试。
- 全篇无「能力验证完毕」读法：本包 = 一次补跑的事实记录。

## 7. 收口与 CI

监督裁决**通过，(a)+(b) 全部收口**（msg_fa5a05864127，2026-12-06）：六项
核验独立做过（干净往返 hex、提案弧与 diff、usage 合计、勘误 §8 三要素、
泄漏与提交、CI）。收口 docs 提交 `fae58db` 的 CI run **47593079398**
三 job 全绿（sqlite ✓ / mysql ✓ / compare ✓）；前一笔证据提交
`2f67298` 的 run **47591862803** 亦全绿。
