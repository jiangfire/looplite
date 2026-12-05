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

- [ ] Task A0: 大删到骨架
  - 前置:preview 路线裁决 = 甲(瘦身重写),理由与实测依据见 plan.md「preview 路线裁决」节
  - [ ] 删 internal/runtime(258)、internal/engine(162)、internal/gitwork(47)、internal/managedcli(31)、internal/gatemcp、internal/procwatch、internal/schedule
  - [ ] 删 internal/httpapi 全部文件,只留 server.go 裁成的路由装配骨架(Server + New + GET /api/health)
  - [ ] 删 internal/domain:只留 preview.go / user.go / workflow.go / verification.go / catalog.go 五个文件,按 plan.md A.6.1 的符号表裁剪;其余文件(含 _test.go)全删
  - [ ] 新建 internal/domain/workorder.go:WorkOrder(照规格一)/ WorkOrderOutput / WorkOrderResource / AcceptanceItem / WorkOrderPreview / 工单状态常量
  - [ ] 删 internal/repo:只留 plan.md A.6.2 表中的文件,其余全删;新建 pagination.go 承接 clampPageLimit
  - [ ] 删 internal/application 操作清单(只留骨架类型);必须删 sandboxes_list / sandboxes_save / sandboxes_delete(operations.go:78-80)
  - [ ] 删 internal/preview 的 repository_build.go / picker.go / devserver.go;删 web/previewui
  - [ ] 删 web 除最小静态壳(登录页 + 空 index)外全部;删 chatbot 全部
  - [ ] 删 migrations 上游专属部分;删 docs/scripts/skills 上游部分
  - [ ] 删 cmd/looplite-gate-mcp;改名 cmd/agentflow → cmd/looplite、cmd/agentflow-mcp → cmd/looplite-mcp
  - [ ] 删 internal/repo/codebuddy_sponsor.go 与 internal/repo/adapter.go
  - [ ] 留:apperr/config/credcrypt/cronexpr/fslock/authsession/preview/mcpclient/mcpserver/application(骨架)/testutil
  - [ ] internal/testutil 处置:保留 RequireSymlink 与统一 skip 原因字符串;明确不引入 junction 降级(Windows Go 1.23+ junction 报为 ModeIrregular,不满足 archive.go:209 的 ModeSymlink 拒绝断言)—— 理由见 plan.md A.6.4
  - 验收:①go build ./... && go vet ./... 绿;②go 与前端文件数/行数实测数字写进证据包;③厂商零保留四条 grep 逐条列 文件:行号+理由;④无空壳包、无残留 import、go mod tidy 两次后 diff 为空;⑤上游逐字代码清零(基准 revision = 上游 HEAD 1c48c25293147337c9d8ff9ef1fd6b923140a810,与导入 commit 交集 3042 文件;逐字相同文件数与忽略改名后实质等同文件数目标均为 0,非 0 须逐条列 文件:行号+理由);⑥许可声明:licenses/LoopForge-LICENSE 保留、根 LICENSE 保留不动、README License 段改写、THIRD_PARTY_NOTICES.md 删已失效 Superpowers 条目(web/monaco、vscode-web、vendor 删除时其许可一并清理,保留的 vendored 件 LICENSE 随件保留);⑦证据包标注「上游代码仍存在于公开历史,尚未清除」;⑧**保留闭包自洽**:逐包列直接内部依赖并标注是否在保留清单内,清单外依赖 = 失败(除非同批重写或删除),基线表见 plan.md 验收第 8 条

## Phase A1: 骨架自洽

- [ ] Task A1: migrations 装配 + SQLite 落地 + config/authsession/credcrypt/fslock/apperr/cronexpr 接通
  - 验收:单二进制在 Windows 真机启动,空态正常;build/vet 绿

## Phase A2: 三域重建

- [ ] Task A2: 三域重建(原 A3~A7 合并)
  - [ ] 流程域 internal/workflow:模板/节点/边/条件/关口/模板版本/NextStatus/ClassifyRisk
  - [ ] 工单域:WorkOrder + 协同七件套 + CAS 认领(规格一、规格二)
  - [ ] 资源仓库:三类资源 + 版本化 + 领单快照(规格三)
  - [ ] 模板库六条(A7 全文:三条交付 + 开发/测试/缺陷修改三类)
  - [ ] 出口:MCP 工具 + CLI + HTTP 按规格五
  - [ ] 定时生成工单(D19)
  - [ ] 前端重做:工单板/需求池/资源仓库/人工关口
  - 验收:规格五接口全通;A7 三类模板各建一工单走完;CAS 并发单领;定时生成一条并被领走

## Phase A3: 自优化闭环

- [ ] Task A3: internal/llm 最小客户端 + workflow_template_proposals 留痕 + ClassifyRisk 规则引擎 + 离线评估 + 自动生效与回滚
  - [ ] 低风险白名单 4 条 / 高风险 5 条,判定为纯函数
  - [ ] 硬约束:样本门槛(20 单中至少 15 个完整)、观察期(10 单或 14 天)+劣化自动回滚、频率上限(每 7 天 1 次)、留痕含判定规则命中项
  - [ ] 劣化判定:节点耗时中位数 +30%(样本≥8)/退回率 +10pt/验收不通过率 +10pt
  - 验收:低风险自动生效走通;高风险未确认不得生效;劣化触发自动回滚且记录可查;ClassifyRisk 单测覆盖 9 条规则且不依赖 llm

## Task A4: 剔除上游代码历史,重写 git 历史

- [ ] Task A4: 用 git filter-repo 剔除上游路径(不用另起干净仓库——会丢 10 个自有 commit)
  - [ ] pip install git-filter-repo,确认 git filter-repo --version 可用(装不上则报告,不用其他工具硬凑)
  - [ ] 先在本地副本演练一次(复制仓库到临时目录),演练结果报核后再动真实仓库
  - [ ] 剔除集 = git show 07bab9c --numstat --format="" 导出的 3046 条文件清单
  - [ ] 自有 commit 修改过的 651 个文件逐条判定:最终树仍在且为重写版本则保留最终版本,最终树已无则历史版本一并剔除
  - [ ] 强推前在远程留 backup-pre-rewrite 标记,确认新历史可用后再删
  - 验收:①历史中不再含上游导入文件(rev-list --all --objects 逐对象检查);②10 个自有 commit 仍在且统计与基线一致(10 commit,净 +5888/−34181);③git ls-remote --heads origin 强推已生效,远程 tip 与本地一致;④工作树与剔除前完全一致;⑤证据包附规则文件/演练结果/对象数对比/强推前后 tip;⑥如实标注 GitHub 侧旧对象需等 GC
  - 纪律:演练中发现规则会误删自有 commit 或改变最终树内容时停下报告,不放宽规则

## Checkpoint A

- [ ] Checkpoint A:①真实 agent 经 MCP/CLI 领活→回写→人工关口→完成闭环;②工单字段完整性;③多流程各一条;④定时生成一条

## 开放问题(等用户答案)

1. 工单产出是否要支持「上传文件到 looplite」而非仅链接?(当前:仅链接 + preview)
2. 人工关口的逐条判定,是否允许 agent 只读回看人的驳回意见?(当前:可读,经评论串)
3. 定时规则是否需要限制同一模板的生成速率?(当前:不限)
4. A3 的 LLM 走哪个 provider 与端点?(当前:internal/llm 抽象 provider/baseURL/model,凭据走 credcrypt,待定)

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
```
