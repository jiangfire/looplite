# looplite Todo(对应 tasks/plan.md)

> 每完成一项勾选并在下方追加一行验证证据(命令 + 结果)。

## Phase 0: 移植与编译恢复

- [x] Task 1: 导入源码 + module/env 改名(looplite)——2026-12-04 完成
  - [x] 复制源码(排除 .git/构建产物/local/third_party/e2e/webtest/deploy/.github),保留 LICENSE(Apache 项目协议 + licenses/LoopLite-LICENSE 保留 MIT 归属)
  - [x] module `agentflow`→`looplite`,env `AGENTFLOW_`→`LOOPLITE_`(go 文件零残留)
  - [x] go.mod 沿用上游依赖集(goproxy.cn 拉取);creack/pty 去留推迟到 Task 7
  - 备注:上游从未在 Windows 编译过;web/native-chat 放占位符供 embed;robocopy 误删的 browser_assets/Dockerfile 已补
- [x] Task 2: 删除外围包与外围前端文件——2026-12-04 完成(前端文件留给 Task 9)
  - [x] 后端整包:knowledge/evolution/botinteraction/notification/preview?(保留!产物预览网关)/gongfeng/gitegress/runeval/runner/gatemcp/observability/auth(SSO)/tracker(交付通道全删,用户拍板)/deploy(bind-cli 遗产)
  - [x] cmd:agentflow-runner、agentflow-gate-mcp、looplite-account
  - [x] engine 文件级:cloud_pool/evolution_*/gate_bind/gate_mr/gate_submit/integrate/legacy_handoff/runner_integrate(+各测试)
  - 备注:preview 决策反转保留(产物预览是核心 UX);tracker 用户拍板全删
- [x] Task 3: 断链接线修复(编译错误驱动,含 Windows 平台拆分——从 Task 7 并入)——2026-12-04 完成,commit dc35232
  - 勘测结论:150+ 文件引用被删包(大半是测试);httpapi 整删 knowledge*/evolution*/bot_*/notifications/gongfeng_oauth/clarify*/run_eval/assistant_workspace_mr/assistant_notification_report/git_http_credentials/git_token_verify;engine 摘 knowledge/observability/远程 runner 分支;cmd/main.go 摘 credcrypt/notification/tracker;schedule 摘 tracker;runtime 摘 command_binding/hooks/provider_codebuddy 的被删包引用
  - [x] 3a engine + repo
  - [x] 3b httpapi(server.go 装配、assistantHandlers 反向注入、cmd/main.go)
  - [x] 3c Windows 平台拆分(flock/Setpgid/Exec/Stat_t/O_NOFOLLOW/ECONNREFUSED,正确实现不做假 stub;knowledge/gitegress/runner 已删自动减面)
  - 验收:`go build ./...` + `go vet ./...` 绿 —— 2026-12-04 达成,commit dc35232(已推 origin,SSH)
  - 证据:build/vet/tidy 三绿(GOOS=windows go1.27.4);476 文件 +1086/-31051;83 文件删除;go.sum -95 行(IM SDK 等失依赖清理)
  - 复核修正:agent 5 处偏离均为正确判断(gate_bind/gate_submit=通用验证关口、clarify_mcp=需求澄清流、integrate=无MR交付合并、legacy_handoff=归档兼容、evolution_canary=诚实stub);我裁掉 evolution_replay 不可达回放入口
  - 遗留:全量测试 307 失败/~3714(8%),11/17 包红,engine/runtime/managedcli 撞 600s 默认超时 → Task 3.5
- [ ] Task 3.5: 测试套件 Windows 硬化(新增,Checkpoint 0 前置)
  - [x] A 桶:已删功能残留测试——2026-12-04 删 6 处(SSO 注册选项 x2、localhost SSO 重定向、工蜂 OAuth 通知整文件、公共目录 MR 门禁 x2);git_token_verify 属保留功能不删(归 F 诊断)
  - [x] B 桶:symlink 权限跳过 helper——2026-12-04 完成:internal/testutil.RequireSymlink 单一 helper,34 文件 70 处插入,vet 全绿
  - [ ] C 桶:docker 缺席跳过 helper(~20;Task 6 删 docker 沙箱时这些测试随功能删除)
  - [ ] D 桶:进程树/信号 unix 语义测试平台标注
  - [x] E 桶:挂起型失败根因——2026-12-04 确诊非进程死锁,而是 native 沙箱驱动拒绝 Windows → 子测试空等 30s → 包撞 600s;Task 5 解禁后该桶基本清零(仅 1 例 >30s 残留)
  - [ ] F 桶:web/node 测试——2026-12-04 根因修复:appBundlePath 返回正斜杠路径(JS 字符串吃反斜杠),web 包 30→5 失败;剩余 5 个中 3 个是 CRLF(归 G)、1 个 native-chat 占位(Task 9 构建后消)、1 个待诊断
  - [ ] G 桶(新发现):工作树 CRLF 归一——953 个文本文件工作树 CRLF(仓库存 LF 正确),致精确匹配测试失败(public_catalog/toast/assets 样式等);方案:.gitattributes `* text=auto eol=lf` + 强制重检出;须在 B 桶 agent 完工提交后做,避免踩踏
  - 验收:`go test ./... -p 1` 全绿或仅剩带 issue 标注的已知跳过
- [ ] Task 4: SQLite 主通路 + 种子
  - [ ] repo.Open 加 sqlite 分支(env `LOOPLITE_DB`),MySQL 默认关闭
  - [ ] 启动仅靠 automigrate + Go 端种子(内置 LOOP/角色 JSON)
  - 验收:空目录启动→自动建表→注册管理员→登录;`go test ./... -p 1` 全绿

### Checkpoint 0:`looplite serve` 启动,web 可登录,需求列表空态正常 —— [ ] 人工确认

## Phase 1: 去沙箱 + Windows

- [x] Task 5: local driver 解禁——2026-12-04 完成,commit 4a45696
  - [x] assets.go ValidateFrozenSandbox 去掉 local 拒绝分支
  - [x] ResolveSandboxDriver 加 windows→local;默认沙箱=local
  - [x] 顺带修 4 个 Windows 执行障碍:rename 覆盖只读文件、checkpoint 发布前关句柄、无 symlink 权限降级复制、锁文件 FILE_SHARE_DELETE
  - [x] 恢复误删的 cmd/looplite-gate-mcp + internal/gatemcp(gate 机制,非通道)并加 windows 支持
  - 验收:build/vet 绿;TestConditionalRoutingScriptEndToEnd 由 60s 失败转 2s 通过
- [ ] Task 6: docker 专属调用点清零
  - [ ] node_execute bindDockerWorkspace / workspace_preparation / sop_sandbox / sandbox_docker* / git_isolation 删改
  - 验收:`grep -r "docker" internal/` 仅注释命中;agent 节点走 local 跑通
- [ ] Task 7: Windows 平台适配
  - [ ] syscall.Flock → 跨平台文件锁;pty unix-only 调用点 build tag 隔离
  - 验收:Checkpoint 0 流程在 Windows 真机复跑无平台报错

### Checkpoint 1(核心里程碑):无 Docker Windows 真机:建需求→agent 本机干活→人工确认→完成回写 —— [ ] 人工确认
- [ ] CLI 矩阵逐个真机验证(headless):claude -p / codex exec / opencode / deepseek harness(DSH) / pi
  - 上游 runtime provider 层已覆盖 10 种 CLI(agent_cli*.go / provider_*.go),验证而非新写;每种 CLI:凭证渲染→发起→流式解析→完成留痕

## Phase 2: 产品面裁剪

- [ ] Task 8: Main Bot 提示词与审批简化(assistant.go:1304-1330;drafts→直接执行+人工关口)
- [ ] Task 9: 前端外围视图清理(web rail 四视图 + settings 精简;chatbot 删 SopDesigner/AgentBrowser/WorkspaceIDE;需求页去 TAPD 入口)
  - 验收:`npm --prefix chatbot test` + build 绿;console 无错误
- [ ] Task 10: httpapi 外围路由收尾清理

### Checkpoint 2:四核心视图 + 会话可用,核心流顺滑 —— [ ] 人工确认

## Phase 3: 入口完备

- [ ] Task 11: 认证简化(密码 + PAT;删 SSO 残留)
- [ ] Task 12: MCP 网关瘦身(工具清单收敛;cmd/looplite-mcp stdio)
- [ ] Task 13: CLI 薄壳(cmd/looplite:login/issues/runs)

### Checkpoint 3(交付):agent 挂 MCP 领活干活回写全链路 + CLI 可用 —— [ ] 人工确认

## Phase 4(二期,不实施)

- [ ] runner 守护进程自动派发(「待派发」态)
- [ ] Jira/禅道同步适配器 → 需求池
- [ ] managedcli → 纯 PATH 查找

## 待用户确认的开放问题

1. LOOP 交付通道:保留 GitHub PR 适配器(建议)还是全删靠 gh CLI?
2. 需求池附件存储:沿用本地盘(默认)还是进 DB?

## 验证命令基线

```bash
go build ./... && go vet ./...
go test ./... -p 1
npm --prefix chatbot test && npm --prefix chatbot run build
```
