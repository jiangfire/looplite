# A5 证据包：运营面重建（项目域 / 账号管理 / 定时规则 / 冷却 / Issue 需求域）

> 五步按序执行（A→B→C→E→D），每步单独报送监督，全部通过。本包收口全卡：
> 提交链、真机走查、存量库升级实测、契约门、权限边界与变异咬合。
>
> Owner 拍板（2026-12-06，AskUserQuestion）：①项目成实体、建单必选、存量
> 自由字符串不动；②工单产出保持仅链接 + preview；③定时同模板限速。
> 监督卡「A5 运营面重建」三边界：管理操作仅平台管理员且不入
> `application.PublicOperations()`；限速=固定常量 `ScheduleCooldown`
> （与 A3 `AutoEffectCooldown` 同值同语义）；Issue 状态机
> open→in_progress→done(+cancelled)、无重开、复用 CAS+事件写法。

## 1. 提交链与 CI

| 步 | 提交 | 内容 | CI run |
|---|---|---|---|
| A | bf47297 feat(A5-A) | projects 域（repo+domain+008 双方言+建单校验+管理页+建单项目下拉） | 47659419211（连 B 一起，经修复后绿） |
| B | 382032a fix(A5-B) | 停用后既有会话失效（会话分支回读 user 行查 Disabled，与令牌分支同款）+ 测试 | 同上 |
| C | 3007e12 feat(A5-C) | /api/schedule-rules CRUD + 定时管理页 + 契约门表 +15 对 | 47659419211 |
| E | bba3c62 feat(A5-E) | ScheduleCooldown 冷却：跳过该次、occurrence 照推、last_fired_at 单点写、009 双方言 | 47661216359 |
| ci | 773624a + 41af68f | CI 迁移步期望改按盘上脚本推导（清单写死字面量会腐烂）；业务链测试同库播种 chain-binary 项目前置 | 47661216359 |
| D | ddaef5e feat(A5-D) | Issue 需求域：repo+handlers+010 双方言+契约五件+需求池真需求条目+派生与溯源 | 见 §7（收口时回填） |

CI 事故记录：47659419211 红=workflow 里 `applied [1 2 3 4 5 6 7]` 字面量随
008 腐烂（修 773624a）；47660867045 红=chain.sh 建单 `chain-binary` 项目被
A5-A 校验 404（修 41af68f，前置物由同作业 Go 测试同库播种，与账号先例一致）。

## 2. 权限边界（裁决①）

- 三类管理面全部 `requirePlatformAdmin`（`internal/httpapi/caller.go`：
  resolveCaller → 必须 Human → 回读 user 行 → `domain.IsPlatformAdmin`，
  allowlist 优先）；projects 写、users 全部、schedule-rules 写、issues 写
  （requireHuman——**需求是日常工作面非管理配置**，按裁决①口径不入 admin 门）。
- 管理与需求 handler 零进入 `application.PublicOperations()`：收口前
  `grep -rn "PublicOperations" internal/application/` 仅契约清单自身，
  `internal/mcpserver/` 工具目录无 users/projects/schedules/issues。
- 管理页入口按 `me.isPlatformAdmin` 显示（app.js renderRail），非管理员
  视图不出现入口；直连路由仍被服务端拒（测试在案）。

## 3. 真机走查（.tmpwalk/walk.db @ 127.0.0.1:8090，均用自己实例）

- **A**：项目页建「演示项目」→ 池页项目下拉出现 → 建单成功（demo）→
  API 建单 projectId=ghost 得 404 `project "ghost" does not exist`。
- **B**：账号页建 worker → worker 登录 200 → boss 停用 worker →
  worker 旧会话 401（每请求回读）→ 启用后 200；自停被拒 400。
- **C**：定时页建规则「巡检日报/0 2 * * */demo/验收 a1 必过」→ 行显示
  启用中+下次触发 → bump 到期 → `schedule: generated work order …-0001 (巡检日报)`，
  工单落库（demo #2，open，验收随身）。
- **E**：同一规则 30 秒内再次到期 → `schedule: rule rule-… (巡检日报)
  skipped, cooldown until 2026-12-13 14:22`（=首发+7 天整），generated
  计数仍为 1，next_run 照推；8 天后再到期则正常生成（测试在案）。
- **D**：需求池立需求（项目下拉必选）→ 详情开始处理（v2+事件）→ 评论
  （@提及）→ 派工单（预填标题/描述，验收 a1）→ 工单 #4 生成并出现在
  溯源面板（`GET /api/work-orders?issueId=` total 1）。
- 教训留档：walkseed 不读 .env（播种须 inline `LOOPLITE_PLATFORM_ADMINS`）；
  Git Bash curl 内联中文走本地码页，UTF-8 JSON 走 `--data-binary @file`；
  gorm/glebarez 的 datetime TEXT 为空格分隔 UTC，手写 RFC3339 字符串会
  令字符串比较与 at-most-once 等值静默失配（bump 工具必须走 gorm）。

## 4. 存量库升级实测（008/009，裁决要求的「旧形状库」）

- 008：旧二进制（A5 前启 001–007）建库+种存量行（自由字符串 projectId
  工单、启用中定时规则）→ 拷贝 → tip 二进制 `-migrate` 得
  `migrations: applied [8]` → 存量工单照常可读可推进、登录不受影响、
  projects 空表无回填、存量规则 rule-legacy 原样保留（监督独立复测一致）。
- 009：`applied [8]` 库升 `applied [9]`，存量规则 `last_fired_at=NULL`
  ——首发不因升级受罚，冷却自首发起算（监督复测一致）。
- **存量定时规则运行时语义（监督共同要求②，留档）**：fire 路径
  （`FireDueScheduleRules`）**不校验项目存在**——存量规则升级后照常触发，
  生成自由字符串工单；只在下次对该规则做写入（建/改规则）时被
  `PutScheduleRule` 门口收口到注册表。「存量不动、写入收紧」的机制后果：
  在注册表补齐项目并改绑前，存量规则每次到期仍产出旧口径工单。

## 5. 契约门（A-CONTRACT-2 口径延伸）

- openapi.yaml：新路由全部入契约——/api/projects、/api/users、
  /api/schedule-rules(/{id})、/api/issues(/{id}、/{id}/comments)；
  `openapi_test.go` serviceEndpoints 白名单 24→40，`len(documented) !=
  len(serviceEndpoints)` 即红。
- 调用方字符串第一天定列宽+入口拒（`refuseTooLongID` 复用，400+字段名
  +上限）：projects(id/name)、users(loginName/chineseName/deptName)、
  schedules(name/cron/projectId/flowTemplateId/title/acceptance)、
  issues(projectId/title/assignee/comment author/event actor)。
- 门表与配对：`migrations/dialect-notes.md` +projects.id/name、
  schedule_rules.id（铸造公式 `rule-%013d-%06d`）、dept_name、
  issues.id/issue_comments.id/issue_events.id（铸造公式带连字符前缀）
  +bare `assignee` 128；`migrations/id_limits_test.go` 配对 16→44 对
  （含 create/patch 操作名逐条 ↔ 列 ↔ domain 常量）；`parity_test.go`
  mintedIDRecipes +rule/issue/icomment/event 四条配方（proof 指向源码
  铸造 token）。密码不落列，走登录路由 256 口径（`maxLoginSecret`），
  不进 schema maxLength（保数量配对）。
- 迁移纪律：008/009/010 双方言同 schema 同列序（ALTER 场景列追加表尾，
  模型字段序随之对齐）；`migrations.go` 对 `duplicate column` 宽容
  （两方言均无 ADD COLUMN IF NOT EXISTS，已存在=AutoMigrate 形状），
  `parity_test.go` 补 alter 解析；只增不毁，无删行删列。

## 6. 变异咬合（监督抽做点的自证）

- 删建单项目校验 → `TestANewWorkOrderNamesAnExistingProject` 红（A 卡核验）。
- 删 `IsPlatformAdmin` 检查 → `TestProjectRoutesOpenTheRegistryToTheAdminOnly` 红。
- 删 users 管理 admin 门 → `TestOnlyAPlatformAdminManagesAccounts` 红（B 卡核验）。
- C/E 变异（上游卡核验记录）：删规则门口项目校验/删冷却判定均有测试点名咬合
  （`TestScheduleRuleIsCheckedAtTheDoor`、`TestScheduledRuleKeepsItsDistance`）。

## 7. 终态验证

- 提交时点本地：`go build ./... && go vet ./...` 净；
  `go test ./... -count=1 -p 1` 全 18 包 ok（含 D 收尾后复跑）。
- CI：D 提交 ddaef5e → run **47663007401 = success**（gh run view 确认）。
- Owner :8080 实例升级：重建含全 A5 的二进制后原库重启（A5 全部迁移
  只增，AutoMigrate 增量对齐），登录/工单/规则/需求无缝。

## 8. 遗留与后续卡建议

- projects.description 当前无编辑入口（API 有 PATCH，管理页改名用
  prompt，说明编辑留后续）；用户自改密码无入口（管理员重置制，符合
  派号口径）。
- 需求池列表暂无分页（Limit 200 固定）；issue 评论无 mentions 通知。
- chain.sh 未扩需求链段（回归由 41af68f 保绿，扩展留后续卡）。
