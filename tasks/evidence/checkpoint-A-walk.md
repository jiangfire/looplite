# Checkpoint A 走查证据:defect-fix-flow + 四出口真机

> **判读对象**:真机走查(运行中的平台 + 浏览器 + 两个出口二进制),不是单元测试。
> **走查环境**:本机 SQLite(`C:/temp/walk.db`,迁移 1~7 全量),`looplite-server.exe -addr 127.0.0.1:8799`;浏览器为 Orca 内建(chrome-devtools MCP 因本机无 Chrome 不可用);走查账号 `walk` 经 `walkseed`(账号引导辅助工具,见 `a4/walkseed-main.go`)引导。
> **时间**:2026-12-05,走查与证据包同一工作日。

---

## 1. 卡面四条逐条

### ① 外部 agent 经 MCP/CLI 领活 → 回写 → 人工关口 → 完成

- **MCP 出口**:`looplite-mcp.exe`(stdio JSON-RPC,`LOOPLITE_API_URL` + `LOOPLITE_API_TOKEN`);
  - `initialize` → serverInfo `looplite-platform 1.0.0`;`tools/list` = **7 条**,与操作目录(`internal/application/operations.go`)逐一同名;
  - 工单 #3:`claim_work_order`(200,快照锁资源 v1)→ `update_work_order action=start`(200,→ in_progress v3)→ `action=output`(200,挂报告产出,v5)→ `submit_work_order`(200,三条自评,→ in_review v4);
  - 工单 #2(定时生成件):同一 MCP 链路 `claim → start → submit` 全 200;
  - 人工在浏览器逐条判定 → 通过 → 两单均 `已完成`;MCP `get_work_order` 复读,判定留痕双轨可读(`wr1/wl1/wa1` 各有 `agent pass`(带证据 note)+ `human pass`)。
- **CLI 出口**:`looplite.exe tasks list --status open` 与 `tasks show wo-…-0002`(PAT 鉴权)实跑返回 200 JSON。
- 「至少一种真实 agent 验证」:平台不运行 agent(AGENTS.md 边界);走查以独立客户端(stdio JSON-RPC 驱动 + CLI)经出口操作平台,即外部 agent 的真实调用形态。

### ② 工单字段完整性(需求 + 逐条验收 + 流程模板 + 锁版本资源 + 逐条自评)

以工单 #3 为准(面板与 MCP `get_work_order` 双向核对):

| 字段 | 实测 |
|---|---|
| 需求 | 全量巡检需求正文在单(创建时录入) |
| 逐条验收 | `wr1/wl1/wa1` 三条,全部必过(*),来自模板节点声明聚合(`FlowAcceptance`) |
| 流程模板 | `walk-report-flow v1`,创建即锁版本 |
| 锁版本资源 | 快照锁 `skill/walk-pack v1`;认领**之后**发布 v2,工单仍引 v1、目录当前已 v2(`get_resource`=2)——D23 冻结实证;对照件 #2 创建于 v2 发布后,锁 v2,同模板两单各锁各版 |
| 逐条自评 | 提交携带三条 `acceptanceResults`(agent pass + 证据 note),面板逐条显示「agent 通过」 |

### ③ 多流程各一条

- 流程 1 `defect-fix-flow(缺陷修改流程)v1`:工单 #1,浏览器全人工环(建单 → 认领 → 开始 → 登记产出 → 六条自评 → 提交 → 关口六条判定 → 完成,时间线 `claim→start→submit→approve` 完整);
- 流程 2 `walk-report-flow v1`(走查专用新模板,节点声明资源 + approval 关口):工单 #3(MCP 环)、工单 #2(定时生成 + MCP 环);
- 两模板各至少一条走完到 done。

### ④ 定时生成一条(非人工创建,被 agent 领走完成)

- 规则 `walk-tick`(cron `* * * * *`,project `walk-proj`,模板 `walk-report-flow`)经 `walkflow` 辅助工具落库(平台无规则管理端点,repo 层直写,见 `a4/walkflow-main.go`);
- 调度器 30s ticker 到点生成:**#2、#4~#12 共 10 条**「定时巡检报告」自动出现在需求池,创建者非人工;
- #2 被 MCP agent 认领 → 自评提交 → 人工关口通过 → `已完成`(非人工创建 + agent 领走 + 完成,链路闭合);
- 规则已停用(每分钟一条的量级属演示规则);其余生成件**有意留在待认领**,作为生成节奏的留痕,平台无批量撤销面,不伪造清理。

## 2. 走查发现并修复的缺陷:MCP 出口 PATCH 漂移

**现象**:MCP `update_work_order`(PATCH)任何带载荷的调用被输入校验拒绝:`arguments.body is not a documented parameter`;同一载荷走 HTTP 200。代理回写环(start/progress/block/output/comment)在 MCP 出口整体不可用——**提交后无法开工**,是出口级缺陷。

**根因**:`internal/mcpserver/schema.go` 的 `toolInputSchema` 只给 `POST || PUT` 挂请求体 schema,`update_work_order` 是 `PATCH` → body 容器未发布,校验器按未文档化参数拒绝。openapi.yaml 的 PATCH requestBody 本身是齐的,纯解析分支遗漏。

**修复与钉子**:`schema.go` 分支补 `PATCH`(一行);新增 `TestToolInputSchemaDocumentsTheBodyOfPatchOperations`——遍历目录内全部 PATCH 操作,断言 body 容器发布、文档化字段(expectedVersion/action/body)在场、文档化载荷通过校验。`go test ./...` 15 包全绿;重建 `looplite-mcp.exe` 后同一链路重跑全 200(#3 的 start/output/submit 即修复后实跑)。

## 3. 观察项(非缺陷,不改代码)

1. **「剩余关口」在完成后仍显示**:面板渲染认领时刻冻结的 `snapshot.remainingGates`(面板自带说明「认领时锁定,工单期间不随模板漂移」),工单完成后不回写——语义正确,首读易误解,记录备查(`web/app.js:454-456`、`internal/workflow/template.go:310`)。
2. **令牌签发后列表区不刷新**:签发成功只更新「明文只显一次」区域,不重渲染列表(重渲染会抹掉一次性明文,系有意取舍);吊销路径则整页重渲。代价是签发后下方列表短暂滞后,导航一次即正确(`web/app.js:970-979`)。
3. **服务器重启即全员掉线**:会话签名键为进程内生成(`authsession`),重启后浏览器与 curl 会话同时失效,重登即恢复。走查如实重登两次,不影响功能;是否需要持久签名键属产品决策,不在本卡范围。
4. **定时规则一条/分钟**:规则粒度完全由 cron 决定,平台按 `next_run` 如实生成;演示用 `* * * * *` 产生了 10 条,操作面(无规则管理端点)意味着生产使用前需要规则管理入口——属后续卡范围,记录不扩卡。

## 4. 前置两条状态(Checkpoint A 报备口径)

- **MySQL 真机验证**:本机无 MySQL(无客户端/服务/进程),已按监督分支升级 Owner 拍板(D3 降级 SQLite-only vs 提供 MySQL 环境),item 4 待决,不阻塞本包;
- **LLM 真 provider 端点**:配置面已按 Owner 裁决核一致(OpenAI 兼容端点,baseURL/model/key 全自配,key 走 credcrypt);真端点未定,「提出→判定」真机演示待端点到位后补。

## 5. 复现命令

```bash
# 环境(走查机现场)
/c/temp/looplite-server.exe -addr 127.0.0.1:8799 -db /c/temp/walk.db   # 迁移 1~7 已应用
# MCP 驱动(独立客户端形态)
LOOPLITE_API_URL=http://127.0.0.1:8799 LOOPLITE_API_TOKEN=<PAT> /c/temp/looplite-mcp.exe
#   initialize → tools/list(7) → claim_work_order → update_work_order(start/output) → submit_work_order
# CLI
LOOPLITE_API_URL=... LOOPLITE_API_TOKEN=<PAT> looplite tasks list --status open
# 修复回归
go test ./internal/mcpserver/ -run TestToolInputSchemaDocumentsTheBodyOfPatchOperations -v
```

## 6. 遗留

1. **backup-pre-rewrite 远端标记**:按 A4 裁决保留至 Checkpoint A 通过,过线后删(远端 + 本地)并补记,监督核验;
2. **走查工件的归宿**:`walk-mcp.py`(驱动脚本)、`walk.db`/`walk-key.txt` 留 `C:/temp` 至监督点收;模板与规则的 helper 源码已随包入 `tasks/evidence/a4/`;
3. **模板优化真机演示**:A3 的提案管线已有 HTTP 全环测试;真 LLM 端点到位后补一条真机「提出→判定」,随前置两条一并报。
