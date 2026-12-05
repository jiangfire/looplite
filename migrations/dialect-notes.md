# 方言说明与长度下界

本文件记两件事:两种方言在同一列上怎么写,以及每一列的**长度下界**。

下界不是从行模型里写的 `size` 反推出来的,是**按实际值的形态**定的:一个 id 恒
是多少字符、一个登录名最多多少字符、一个枚举有多长。下界表因此独立于行模型
——行模型被谁改窄了,测试会红,而不是让数据在 MySQL 上被悄悄截断。

表是**可执行的门**:`migrations/parity_test.go` 读这张表,脚本里的 `varchar(N)`
与行模型里的 `size` 任一侧低于下界,测试即红。改下界就是改这张表,改完跑一次
`go test ./migrations/` 就知道两边还站不站得住。

## 长度下界

| 列 | 下界 | 实际值形态与依据 |
|---|---|---|
| `id` | 64 | 调用方给的 id:验收条件、产出、评审、节点快照、资源绑定、计划规则、工单预览。契约未限长,平台也不裁剪,窄于 64 就是截断 |
| `work_orders.id` | 32 | `NewWorkOrderID()` = `wo-%013d-%04d`,恒 21 字符 |
| `api_tokens.id` | 32 | `tok-` 加 16 位十六进制,恒 20 字符 |
| `work_order_comments.id` | 32 | `newCollabID("comment")` = `comment-%013d-%06d`,恒 29 字符 |
| `work_order_events.id` | 32 | `newCollabID("event")` = `event-%013d-%06d`,恒 27 字符 |
| `workflow_template_proposals.id` | 32 | `newCollabID("proposal")` = `proposal-%013d-%06d`,恒 30 字符 |
| `preview_sessions.id` | 40 | `ps-` 加 16 字节随机数的十六进制,恒 35 字符 |
| `login_name` | 128 | 工号或账号,被唯一索引;与中文名同一个口径 |
| `chinese_name` | 128 | 中文名,与账号共用唯一索引的口径 |
| `author` | 128 | 登录名(`Author: who.LoginName`) |
| `claimed_by` | 128 | 登录名,或请求里给的 claimant |
| `actor` | 128 | 登录名或 agent 名,与登录名同宽 |
| `reviewer` | 128 | 登录名 |
| `proposed_by` | 128 | 登录名 |
| `decided_by` | 128 | 登录名 |
| `published_by` | 128 | 登录名 |
| `watcher` | 128 | 登录名 |
| `disabled_by` | 128 | 登录名 |
| `status` | 32 | 短枚举:open、claimed、in_progress、in_review、done 一类 |
| `type` | 32 | 短枚举:资源类型、事件类型一类 |
| `kind` | 32 | 短枚举:产出的形态(doc、code 一类) |
| `judge` | 32 | `agent` 或 `human` |
| `verdict` | 32 | `pass` 或 `fail` |
| `author_kind` | 32 | `agent` 或 `human` |
| `decision` | 32 | `approve` 或 `reject` |
| `platform_role` | 32 | 短枚举:平台角色 |
| `node_id` | 32 | 节点标识,形如 `pd-clarify` |
| `flow_node_id` | 32 | 节点标识,与 `node_id` 同形 |
| `flow_template_id` | 128 | 模板标识,形如 `generic-frontend-delivery`,被索引 |
| `template_id` | 128 | 模板标识,与 `flow_template_id` 同形,被主键与索引引用 |
| `resource_id` | 128 | 资源标识,被主键与索引引用 |
| `project_id` | 128 | 项目标识,被索引 |
| `title` | 255 | 标题,人写的整句 |
| `token_hash` | 64 | sha256 的十六进制,长度由算法定死,不能短 |
| `upload_token_hash` | 64 | sha256 的十六进制,与 `token_hash` 同形 |

列名写成 `表.列` 时,只管那一列;只写列名时,管所有叫这个名字的列。

装登录名的列(`author`、`claimed_by`、`actor`、`reviewer`、`proposed_by`、
`decided_by`、`published_by`、`watcher`、`disabled_by`)与 `login_name` 一样宽:
同一个值在两个列里宽度不同,MySQL 上就是一个装得进另一个装不进。

## 已知的一条方言差异

调用方给的 id(验收条件、产出、评审、节点快照、资源绑定、计划规则、工单预览)
在契约里没有限长。SQLite 的列没有长度上限,MySQL 的 `varchar(64)` 会拒掉更长
的值——同一个请求在两个库上结果不同。要消掉它得先给契约补 `maxLength`,那是
API 契约那一层的事,不在本文件的范围内;这里只把它记下来,免得有人以为两库
在这件事上一样。
