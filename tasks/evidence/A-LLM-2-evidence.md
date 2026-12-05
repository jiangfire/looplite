# A-LLM-2 证据包：LLM 调用缓存优化与计量

> 本卡全部在假端点上做，**零真实 token 消耗**。目的：真端点演示（等 Owner
> 填 .env）之前，把提示词形状调整为提供商侧前缀缓存可命中的形态，并把每次
> 调用的 token 用量亮出来。本卡不验证任何真实模型能力，也不证明缓存真的
> 命中——命中是提供商侧行为，真端点演示时以真实 usage 字段核对。

## 1. 范围与禁令遵守

- 提示词**内容一字未改，只改顺序**（§2 前后对照可逐字核对）；
- A3 判定规则与四条硬约束零触碰（`workflow` 包、`flow_proposals.go` 分诊
  switch 均未动）；
- 数据库 schema / 迁移脚本 / parity 门零触碰；
- 无新端点；CI workflow 未碰（本卡无需 CI 变更）；
- llmtest 请求体三键断言未动：usage 是响应侧，不影响客户端发送形态；
- llmtest 包未发合成 usage（卡外不动）：链路日志计数为零属预期，带缓存
  字段的真实日志样本由 llm 包测试产出（§4）。

## 2. 请求形状：前 → 后（步骤一，提交 543abe5）

`proposalDraftUser`（internal/httpapi/flow_proposals.go:190）：

```
前: "Instruction: " + 指令 + "\n\nCurrent template:\n" + 模板
后: "Current template:\n" + 模板 + "\n\nInstruction: " + 指令
```

真实渲染样本（门测试 -v 输出，`t.Logf` 留档）：

```
"Current template:\n{\"id\":\"x\",\"name\":\"y\"}\n\nInstruction: 把引导语改温和些"
```

缓存赖以命中的性质（同一模板两次起草，指令之前的字节完全一致）由门测试
直接断言，不靠注释承诺。叙事调用（proposalNarrativeUser）未动——它每次
内容都不同，无可缓存前缀。

## 3. 形状成门 + 变异①红证明

门测试 `TestTheDraftPromptKeepsTheVariablePartAtTheTail`
（flow_proposals_prompt_test.go）：user 消息必须以 `"Current template:\n"+模板`
起、以 `"\n\nInstruction: "+指令` 止；两次起草共享稳定前缀。
`TestTheFakeParsesTheNewPromptShape`：替身解析随新形状走——平台用
json.Marshal 出模板必为单行，故**先贪婪定位 JSON**（取前缀后第一行），
真分隔符是其后的第一个标记；指令自带 `\n\nInstruction: ` 文本时模板与
指令都整条到达（last-marker 方案会把指令截断并破坏 JSON 解析，实测咬红
后改正，采监督给的第二式）。

**变异①**：顺序倒回（指令在前）→ 两个门测试红、四处断言全咬：

```
--- FAIL: TestTheDraftPromptKeepsTheVariablePartAtTheTail
    the draft prompt does not start with the template: "Instruction: 把引导语改温和些\n\nCurrent template:\n{\"id\":\"x\",...
    the draft prompt does not end with the instruction: ...
    two drafts of one template do not share the stable prefix
--- FAIL: TestTheFakeParsesTheNewPromptShape
    the template did not parse out of the new shape
```

已还原，还原后全绿。

## 4. usage 计量（步骤二，提交 6ef7a99）

- `llm.Usage`：PromptTokens / CompletionTokens 必取；**整个 usage 对象留存
  `Raw map[string]any`**，不逐家硬编字段。
- `CachedTokens() (int, bool)` 按常见拼写读缓存命中：
  `prompt_cache_hit_tokens`（DeepSeek）→ `prompt_tokens_details.cached_tokens`
  （OpenAI）→ `cached_tokens`（裸字段）；均无 = 无缓存信息，非错误。
- `Complete` 签名 `(string, Usage, error)`；两个调用点
  （flow_proposals.go:67 叙事、:115 草稿）跟随。
- **每次成功调用一行日志**（Complete 内，调用点自动都有）：有缓存信息带
  `cached=`，无则不带。不落库、不加列、不动迁移。

真实日志行样本（`go test ./internal/llm/ -v -run TestCompleteReportsTheUsage`）：

```
llm: model=test-model prompt=120 completion=8 cached=96
```

无缓存信息时（e2e 链路，替身不发 usage）：

```
llm: model=test-model prompt=0 completion=0
```

新测试三例：带 usage 解析（计数 / Raw 整存 / CachedTokens / 日志行）、
三种拼写 + 无缓存信息 + 空 Raw 共五子例、无 usage 不报错且日志不带
`cached=`。

## 5. 变异②红证明

删掉 usage 解析（保留 Raw 留存）→ `TestCompleteReportsTheUsage` 红：

```
llm_test.go: usage = {PromptTokens:0 CompletionTokens:0 ...}
llm_test.go: the call must leave one usage line, got "... prompt=0 completion=0 cached=96"
```

已还原，还原后全绿。

## 6. e2e 复跑与摘要逐字比对（验收③）

自优化链路真机（sqlite 真库，本机）绿；日志恰好 8 行（4 提案 × 草稿+叙事，
一次调用一行）。摘要 8 行状态行与 A-LLM 卡参考逐字 diff：

```
$ diff <A-LLM 卡参考 8 行> <grep -v '^#' 本次摘要>
BYTE-IDENTICAL
```

标记行 `# llm_endpoint=fake-scripted` 在首行。

## 7. CI

本卡未改 workflow；现有三 job 随 push 复跑，run **47522955222** 一次全绿
（sqlite ✓ / mysql ✓ / compare ✓），链接
`https://github.com/jiangfire/looplite/actions/runs/47522955222`。
两份 artifact 均已下载核对：业务链 7 行 + 标记行 + 自优化 8 行状态行两侧
逐字相同，且与 A-LLM 卡记录逐字相同（自优化段）。

## 8. 纪律

- 未改提示词内容（§2 前后对照只有顺序）；
- 未动判定规则 / 硬约束 / schema / 迁移 / parity 门 / CI workflow；
- llmtest 未动（usage 是响应侧）；llmtest_test.go 仅跟随 Complete 签名；
- 全篇无「缓存已命中」「token 已省」读法：形状与计量是**为真端点演示准备
  的管道**，命中与否真端点见。
