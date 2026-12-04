# Implementation Plan: looplite —— 派活方(任务台 + 资源供给中心)

## Overview

looplite 是小团队的**派活方**:外部 code agent(claude code / codex / opencode / DSH / pi 等)主动来领活。looplite 提供需求任务池、资源仓库(CLI 配置 / skills / MCP 服务定义,纯存放)、状态机(领取/进度/回写/人工关口),并通过 MCP + CLI 双通道对外。不调用 CLI、不驱动 agent、不装 CLI、不做沙箱执行、不做会话工作区、不做浏览器。

本文件于 2026-12-04 按用户定位裁决整体重写(原 fork-and-prune 计划的 Phase 1-3 作废)。

## 架构决策

| # | 决策 | 理由 | 状态 |
|---|---|---|---|
| D1 | fork-and-prune 起步,定位反转后继续裁剪 | 已导入 3318 文件,重写不划算 | 沿用 |
| D2 | module `looplite`,env `LOOPLITE_`,cmd `looplite` / `looplite-mcp` | 对外一致 | 执行中 |
| D3 | SQLite 为主存储(glebarez),启动靠 automigrate + Go 端种子 | 单机部署;sqlite 通路上游已验证 | 待做 |
| D4 | **沙箱概念整体删除**(原:只留 local driver) | 沙箱是「自己执行」的概念,新定位无执行者 | 改写 |
| D5 | **交付通道全删**(原:保留 GitHub PR 适配器) | 用户已定:MR 交付靠 agent 自带工具,gate_mr 一并删 | 改写 |
| D6 | **managedcli 立即删除**(原:先保留) | 用户裁决:纯存放 CLI 配置,不安装不升级 | 改写 |
| D7 | **schedule 删除**(原:保留供 v2 自动派发) | 自动派发由 agent 主动领活实现,定时器是派活方残留 | 改写 |
| D8 | 前端保留任务域四视图,chatbot 聊天主体删除 | 会话域与新定位冲突;preview 归跟踪域保留 | 改写 |
| D9 | preview(产物预览)保留 | 用户拍板,归跟踪域:看 agent 产出 | 沿用 |
| D10 | **删除 internal/runtime 全部**(provider/协议层/沙箱/会话/浏览器) | 不调用 CLI,无执行者 | 新增 |
| D11 | **删除 internal/engine 全部**(LOOP 执行器/工作区/runner 派发) | 流程只剩「模板定义 + 状态机」,迁到新包 `internal/workflow` | 新增 |
| D12 | **删除 internal/managedcli / internal/gatemcp / internal/gitwork / internal/procwatch** | 分别是:托管安装、门禁执行器、平台自跑 git、回收平台子进程——全属「自己干活」 | 新增 |
| D13 | **删除 internal/schedule** | 定时派发是派活方残留 | 新增 |
| D14 | **保留 internal/mcpclient** | 资源仓库要校验 MCP 服务定义可用,需以客户端身份探测 | 新增 |
| D15 | 状态机独立成 `internal/workflow`(模板/节点定义/关口/流转) | 流程域的最小内核,不依赖执行器 | 新增 |
| D16 | 资源仓库存三类:CLI 配置模板 / skills / MCP 服务定义 | 用户明确「提供 cli、skills 和 mcp 服务」 | 新增 |
| D17 | CodeBuddy 降为普通 CLI 配置项,不再一等公民 | 无执行者,不需要专属 auth/共享 Key/模型目录 | 新增 |
| D18 | 任务认领用 CAS(状态+版本号)防双领 | 派活方唯一的并发正确性要求 | 新增 |

## 四域归属(监督核验口径)

| 域 | 内容 |
|---|---|
| **任务域** | repo(需求池仓储)、domain(模型)、httpapi(接口)、cmd/looplite-mcp + mcpserver/application(出口)、config、authsession(账号+PAT)、credcrypt(凭据)、fslock(锁) |
| **流程域** | internal/workflow(LOOP 模板定义、节点类型、关口、状态流转) |
| **跟踪域** | preview(产出预览)、任务状态与评论历史 |
| **基础设施** | mcpclient(MCP 服务定义探测)、apperr、cronexpr(仅表达式解析,随 schedule 删除后无用则删) |
| **越界待删** | runtime、engine、managedcli、gatemcp、gitwork、procwatch、schedule、cmd/looplite-gate-mcp、chatbot 聊天主体 |

## 新架构

```
                    ┌──────────── MCP + CLI 双出口 ────────────┐
                    │  list_tasks / claim / update / comment   │
                    │  list_skills / get_mcp_config / ...      │
                    ▼
┌─────────────────────────────────────────────────────────┐
│ 任务域:需求池(issue) + 任务(task) + 认领锁(CAS)          │
│ 流程域:internal/workflow —— LOOP 模板 + 节点 + 关口       │
│ 跟踪域:状态历史 + 评论 + preview 产出预览                │
│ 资源仓库:CLI 配置模板 / skills / MCP 服务定义            │
└─────────────────────────────────────────────────────────┘
                    ▲
        外部 code agent 主动领活(Claude Code / Codex / OpenCode / DSH / pi)
```

agent 侧工作流:列任务 → 领取(拿 CLI 配置 + skills + MCP 定义)→ 在自己仓库干活 → 回写进度 → 过人工关口 → 完成并附产出。

## Task List

### Phase A: 定位反转的减法(当前)

- [ ] **Task A1: 删 internal/runtime 全部 + internal/engine 全部**
  连带删除依赖它们的 httpapi 文件(assistant_* 全部、run_*、runner_*、workspace_*、stream、space_lanes、catalog 的 executor 部分、executor_models、clarify_session、cli_models_probe 等);domain 中仅被它们使用的模型随之删除(runs/run/agent 的大部分字段、sandbox profile、artifact blob、observability 等)。
  验收:`go build ./...` 绿;`grep -rn "internal/runtime\|internal/engine" --include="*.go" .` 仅剩零星允许项。
  规模:XL(文件数 >200)

- [ ] **Task A2: 删 managedcli / gatemcp / gitwork / procwatch / schedule + cmd/looplite-gate-mcp**
  cmd/agentflow 的 cli 子命令(托管 CLI 升级)删除;httpapi 的 cli-install 端点、stream.go 的 managedcli 段删除;repo 的 git_http_hosts/git_ssh_credentials/ssh_host_trust 等删除。
  验收:无残留 import;`go mod tidy` 后 go.sum 移除 larksuite/dingtalk/creack-pty 等孤儿。
  规模:L

- [ ] **Task A3: 抽 internal/workflow(流程域最小内核)**
  从 domain/workflow.go + domain/verification.go + engine 的图与路由逻辑中抽出:WorkflowDefinition/Node/Edge/VerificationGate、模板 CRUD、条件路由的**纯判定**函数(无执行)、关口状态。
  验收:workflow 包不 import runtime/engine/repo;路由纯函数有单测。
  规模:M

- [ ] **Task A4: 状态机 + 任务认领 CAS**
  需求/任务状态:待领取 → 已领取 → 进行中 → 待确认 → 完成/取消;认领用 `UPDATE ... WHERE status='待领取' AND version=?` 保证单领;回写进度与产出链接。
  验收:并发认领测试(双客户端同时领同一任务,只一个成功)。
  规模:M

- [ ] **Task A5: 资源仓库三件套**
  CLI 配置模板(给 agent 用的配置文件,如 claude/codex/opencode/dsh/pi 的配置片段 + 凭据占位)、skills 文件存储、MCP 服务定义 + 探测(用 mcpclient)。
  验收:agent 能通过 MCP 取到自己的 CLI 配置与 skills 列表。
  规模:M

- [ ] **Task A6: cmd 改名 + 双出口**
  cmd/agentflow → cmd/looplite;cmd/agentflow-mcp → cmd/looplite-mcp;CLI 薄壳:login / tasks list|claim|update|comment / skills list|get / mcp list|config。
  验收:agent 挂 MCP 能领活回写;CLI 能列出并领取任务。
  规模:M

- [ ] **Checkpoint A(新定位里程碑)**:外部 agent 经 MCP 领活 → 回写进度 → 人工关口 → 完成,链路闭环(至少一种真实 agent 验证)。

### Phase B: 精简面

- [ ] **Task B1: SQLite 主通路 + 种子**(原 Task 4)
- [ ] **Task B2: 前端裁剪**:web 保留 issues/tasks/runs(状态跟踪)/settings;chatbot 聊天主体删除,只留 MCP 配置与 skills 浏览(资源仓库视图)
- [ ] **Task B3: 认证简化**:密码 + PAT(原 Task 11)
- [ ] **Task B4: httpapi 路由收尾 + 测试套件重写**

### Phase C: 打磨

- [ ] README 重写(looplite 原生文档,不得照抄上游)
- [ ] 端到端演示脚本 + 文档

## Risks and Mitigations

| 风险 | 影响 | 缓解 |
|---|---|---|
| 删 runtime/engine 触及 httpapi 60+ 文件,断链面巨大 | 高 | 按 A1→A6 顺序,每步以 build 绿为界;先删后接线,不追求一次到位 |
| 删过头:agent 侧需要的「配置/技能/MCP 定义」也被删 | 高 | 资源仓库三件套(A5)在删除后立刻重建,先定接口再删 |
| 状态机与上游 run 模型命名冲突 | 中 | 任务域用独立模型(Task/Claim),不沿用 run/issue 混合 |
| 原 LoopForge 的 LOOP 语义丢失过多 | 中 | A3 保留模板/节点/关口/路由纯判定,够 agent 自行执行 |
| 现有 186 个测试失败混淆新删除的回归 | 中 | 删除后重写受影响测试;以「能编译 + 关键路径有测试」为基线 |

## Open Questions

1. 人工关口形态:agent 主动 POST「我准备好了,请审」→ 平台置「待确认」→ 人在 web 点通过?还是 MCP 工具触发?
2. 产出预览:agent 上传文件到 looplite,还是只贴 URL/摘要?(preview 保留的前提下)
3. 资源仓库是否需要「版本」概念(skills 升级、MCP 定义变更)?

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
npm --prefix chatbot test && npm --prefix chatbot run build
```
