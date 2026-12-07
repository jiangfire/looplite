# A-MENTIONS 证据包：评论 mentions 站内通知

卡：监督 msg_6d1b75c0e28a（Owner 指令「都做完吧」，A5 §8 最后一项）。
三拍板（监督方取默认值，Owner 已知悉可推翻）：站内 only 无邮件；read_at 单字段显式标已读（GET 纯读）；@ 任何已存在 login（不存在忽略不报错）。

## 0. 机制一句话

评论创建时由服务端统一解析 `@<login>`（`parseMentions`，`internal/repo/workorder_collab.go:34`）：同评论同 login 去重；作者自己跳过；查无此人忽略（不报错，正文照存）。每个命中的收件人在**同一事务**里得到一条通知（`AddWorkOrderComment`，workorder_collab.go:87）——评论与它的通知从不分家。收件箱纯读；`POST /api/notifications/:id/read` 只认收件人本人，幂等（重标返回原条目，时间戳不动）；非本人与未知 id 一律 404，不泄露存在性。

## 1. 权限与出口

- 两条新路由挂 `requireCaller`（GET 是读自己的收件箱，agent 可读；POST 标已读也放 agent——裁决只框「管理面」，通知是人的事）。未进 `application.PublicOperations()`：grep `PublicOperations` 仅命中 application/operations.go 与其测试，零新泄漏（对照 A5 收口先例）。
- 收件人隔离：`NotificationsByRecipient(recipient)` 与 `MarkNotificationRead(id, recipient)` 都把 login 编进查询——不存在跨收件箱读写路径。

## 2. 迁移 011（只增不毁 + 存量实测）

- `migrations/sqlite/011_notifications.sql` 与 `migrations/mysql/` 同名脚本：一张 notifications 表（id/recipient/work_order_id/comment_id/read_at datetime NULL/created_at）+ recipient 索引；无删无改。
- **存量库实测**（2026-12-07）：拷 Owner 库 `looplite.db`（schema_migrations 停在 7、表到 010 的 AutoMigrate 形状）→ `.tmpwalk/legacy011.db` → `-migrate` 得 **`applied [8 9 10 11]`** → 起临时实例（:8095）：admin 登录 200；存量单 `wo-1796562135211541000-0001`（体验工单：走一遍领取-提交-验收状态机 / demo / open）原样可读；`GET /api/notifications` → `{"notifications":[],"unread":0}`（新表空、旧数据无感）。实测后实例已停，拷贝留存 `.tmpwalk/`（gitignore）。

## 3. 行为门（四态解析 + 收件箱语义）

`internal/repo/notifications_test.go`：
- `TestACommentNotifiesTheLoginsItMentions`：一条评论 `@ada @ada @no-such-login @agent-a` → ada 恰 **1** 条（去重+忽略+自跳）；字段断言（recipient/workOrderId/commentId/read_at NULL）；无提及评论不铸任何行。
- `TestIssueCommentsDoNotNotify`：需求评论同样带 @ 不铸（解析只在工单评论路径）。
- `TestMarkingReadIsPerRecipient`：bob 标 ada 的 → false；未知 id → false；ada 标 → read_at 落、unread 0；重标幂等（同一时间戳）；条目不消失。

`internal/httpapi/notifications_test.go`：全 HTTP 弧 `TestAMentionReachesTheRightInbox`——boss 建单评论 @peer×2+@ghost+@boss → peer 收 1 条 unread 1；boss 自己收件箱空；boss 标 peer 的 → 404；未知 id → 404；peer 标 → 200 带 readAt；重标 200 幂等；unread 归 0 而条目仍在。

## 4. parity 门（独立文件，双库对拍）

`internal/httpapi/notifications_parity_test.go`（监督要求四：不并入 id_limits_parity_test.go，文件名不撒谎）：`TestTheMentionInboxIsTheSameOnBothDatabases` 双 env（复用家族常量 `LOOPLITE_PARITY_SQLITE_DSN`/`LOOPLITE_PARITY_MYSQL_DSN`）缺一 skip；同一 fixture 走完整弧（作者+peer 双账号、@peer×2+@ghost+@self、双方收件箱 digest、peer 标已读后再 digest）逐词对拍。本地双 sqlite 实跑 **PASS**（验测试体本身）；真方言对拍在 CI mysql job 新步骤 `the mention inbox is the same on both databases`（ci.yml，paging 步骤后，同 env 模式）。

## 5. 契约四向门（day-one）

- openapi.yaml：`/api/notifications`（list_notifications）+ `/api/notifications/{id}/read`（mark_notification_read）；components `Notification` schema（recipient maxLength 128；readAt 缺省=未读）。openapi_test.go 白名单 45→**47**。
- `migrations/id_limits_test.go` +1 对：`Notification.recipient ↔ notifications.recipient ↔ domain.LoginNameWidth`（收件人是唯一 caller 面字符串；三个 id 全平台铸造，不设调用方上限）。
- `migrations/dialect-notes.md`：铸造行 `notifications.id`（下界 47 / 实测 26 / `notif-%013d-%06d` / 最长 6+20+1+20=47；列物理宽 64 同裸 id 行）+ 裸行 `recipient` 128（登录名族）。
- `migrations/parity_test.go` mintedIDRecipes +1（proof=`newCollabID("notif")` @ workorder_collab.go）。门测试（minted 实测宽、列长下界、契约配对数）全绿。

## 6. 变异自证（两条，红行原文）

1. **拆铸造**：`notifications := r.mentionNotifications(c)` → `var notifications []domain.Notification`（可编译）→ `notifications_test.go:51: ada inbox = [], want one entry (duplicate mention, unknown login and self are dropped)` 红；还原后同测试绿。
2. **读了的还算未读**：`UnreadNotificationCount` 去掉 `AND read_at IS NULL`（可编译）→ `notifications_test.go:145: ada unread = 1 after marking, want 0` 红；还原后 repo+httpapi 相关测试绿。

## 7. 前端（最小实现）

web/app.js：导航「通知」入口+未读角标（`loadNotifCount`，仅登录后轮询一次/发评论后刷新）；`viewNotifs` 列表（未读加粗+时间+所属工单链接+「标已读」按钮只对未读显示）；`/order/:id` 链接跳工单详情。动态文本全走 `esc()`（正文原样存储是裁决⑤，XSS 兜底在渲染层）。

## 8. 终态验证

- 全仓（2026-12-07，7446cd0 前重跑）：`go build ./... && go vet ./...` 净；`go test ./... -count=1 -p 1`：**315 passed / 12 skipped / 0 failed**，17 包 ok（另一路径无测试文件）。skip 全部是需外部数据库的 parity/live 测试在无 env 处按设计跳过（含 `TestTheMentionInboxIsTheSameOnBothDatabases`）。
- **真机走查**（:8090 walk 实例，7446cd0 二进制，2026-12-07）：①agent 侧——admin 经账号页重置 yun 密码 → yun 登录铸令牌 → 令牌对 demo 工单发评论 `@admin 通知走查…`（201）→ admin `GET /api/notifications` 得 1 条（notif-1796653441698448000-000002，workOrderId/commentId/recipient 全对）unread=1；②浏览器侧——导航「通知」入口带角标 **1** → 通知页列条目（工单号/未读 badge/相对时间/标已读按钮）→ 点「标已读」→ 行翻「已读」按钮消失 → 角标熄灭；③隔离与幂等——admin 标 peer 的通知 404、未知 id 404；重标同一条 200 且 readAt 不动；GET 列表始终纯读。
- **真方言对拍**：CI mysql job 新步骤 `the mention inbox is the same on both databases`（ci.yml，paging 步骤后）跑 `TestTheMentionInboxIsTheSameOnBothDatabases`；本地双 sqlite 实跑 PASS 验过测试体。CI run 见报送信。
- 遗留（如实）：无邮件/推送渠道（拍板①）；无批量已读、无删除（裁决范围外）；GET 不自动已读（拍板②）；编辑评论不重解析（裁决①）。
