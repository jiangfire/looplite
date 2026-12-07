# A-PAGE 证据包

卡：需求池与工单列表的分页（offset 分页，监督裁决 msg_ee9a8a54bcf2 六条 + 核准补充 msg_1e69fbda3987 五条）。
执行：本会话（执行方），监督：bot 助手，拍板：Owner。

## 0. 盘点（开工前报备，msg_333bde64af15，盘点核验通过）

- 固定/无上限 Limit 的列表端点只有两个：`/api/work-orders`（limit 参数无上限、不传=全量、total=len(out) 假 total）与 `/api/issues`（写死 200、total 同假）。
- 六个无 cap 端点不动（监督核准二）：projects / schedule-rules / flow-templates 全量返回无截断；proposals / tokens / resources 量级趋势见 §8。
- 详情随带集合（comments/events/outputs/verdicts）不适用分页，不动。
- `internal/repo/pagination.go`（clampPageLimit/pageOffset，page 语义+静默钳制 50/500）零调用死代码，删除（监督核准三）。

## 1. 实现

- repo：`WorkOrderFilter`/`IssueFilter` 加 `Offset`；`workOrdersMatching`/`issuesMatching` 共享查询构建器；`WorkOrdersFiltered`/`Issues` 应用 `Limit+Offset`；新增 `CountWorkOrders`/`CountIssues`（过滤后全量计数）。
- handler：包级常量 `listLimitCap = 200`（internal/httpapi/work_orders.go:29）。显式 `limit>200` → 400 `limit must not exceed 200`（响亮拒，不钳制）；非整数/负值 limit 与 offset → 400；issues 缺省 `Limit: listLimitCap`（保持改前「一页 200」的现行为）；响应三元 `{"items", "total": CountXxx(filter), "hasMore": int64(offset+len(items)) < total}`。
- **total 语义（监督确认一）**：两处统一为「过滤后全量计数」；不传 limit 的调用方 `len(items)==total` 恒成立（看板计数零破坏，见 §6 走查与 §7 非对称性）。
- 契约：openapi.yaml 两处 get 补 A-PAGE description、limit 参数 `maximum: 200` 与语义说明、新增 offset 参数、200 schema 加 `total`（带说明）+`hasMore`、required 三元、400 Invalid 引用（issues get 同时补 401）；MCP `list_work_orders` description 同步（total 全量计数+hasMore 含义，外部消费者须知，监督确认一）。
- web：需求池列表分页器（`第 x–y 条 · 共 z 条`+上一页/下一页，边界禁用）；看板不加控件（全量读语义未变）。

## 2. 行为门（internal/httpapi/pagination_gates_test.go）

- TestIssuePoolPagingGates：五个响亮拒（limit=201 精确报文/limit=-1/limit=abc/offset=-1/offset=abc）+ 页走查（DESC 序 5→4 / 3→2 / 1，hasMore 逐页正确）+ 末页外空页（total 保持 204 语义）+ 缺省全量读。
- TestWorkOrderListPagingGates：同五拒 + `limit=1&offset=1`（number 2，total 4，hasMore）+ 尾页 + **无界读 `len(orders)==total`**（兼容条款）。

## 3. parity 门（监督裁决五：独立文件，文件名不撒谎）

- internal/httpapi/pagination_parity_test.go（不并入 id_limits_parity_test.go）。
- TestThePagingParityHoldsOnBothDatabases：双 env（LOOPLITE_PARITY_SQLITE_DSN/LOOPLITE_PARITY_MYSQL_DSN）缺一即 skip；同 fixture（1 项目+5 需求+4 工单，经同一 HTTP 路径播种）双库执行相同页走查（五步×两端点），逐词对比 rows 序（按 number）+total+hasMore，排除时钟字段（id/时间戳）；无界读 `rows==total==4` 双库各验。
- CI：mysql job 新步骤 `the paging walks are the same on both databases`（照 id-limits 步骤同款：parity.db 先 -migrate 再双 DSN 跑）。

## 4. 变异自证（监督裁决六，两条均咬合后还原）

1. 删上限拒绝（work_orders.go 条件置 false）→ `--- FAIL: TestWorkOrderListPagingGates … GET /api/work-orders?limit=201: status 200, want 400`（整页 4 单照常返回）→ 还原绿。
2. total 退回页内行数（issues.go `total := len(issues)`+hasMore false）→ `--- FAIL: TestIssuePoolPagingGates … first page: total 2 hasMore false, want 5 and true` → 还原绿。

## 5. 真机走查（8090 walk 实例，A-PAGE 二进制）

- 播种：API 连建 203 条需求（UTF-8 JSON 文件法），demo 项目共 204 条。
- API：`limit=201` → 400 `{"error":"limit must not exceed 200"}`；缺省 → rows 200 + total 204 + hasMore true（=改前一页 200 行为，行数不因 total 语义改变）；`limit=200&offset=200` → 尾页 4 行 hasMore false（最老在尾）；`offset=abc` → 400；工单无界读 `len==total==4`；`limit=1&offset=2` → number 3 + hasMore true。
- UI：需求池第一页 200 行 + `第 1–200 条 · 共 204 条` + 上一页禁用/下一页可用 → 点「下一页」→ 第 201–204 条 4 行（旧需求按序补齐，状态保留）+ 下一页变灰（截图留存于会话记录 m02328）。

## 6. 非对称性说明（监督核准五①）

「显式 limit>200 → 400」与「缺省=全量（issues 一页 200）」并存是刻意的：看板/存量调用方依赖无参读返回完整集合（工单）或既有单页（需求池），兼容优先；上限只约束显式分页者。行为门两组用例分别钉死两侧。

## 7. 量级趋势注记（监督核准二）

proposals（自优化提案，人工驱动，年量级）与 resources（资源仓库，百量级内）当前无界返回无实际风险；若将来有界性变差（自动提案、资源批量导入），立卡补分页，本卡不动。

## 8. 三绿（passed / skipped 单列）

- `go test ./internal/httpapi/ -run 'Paging'`：PASS（2 passed：两行为门；1 skipped：parity 双 env 未设）。
- 全仓 `go build ./... && go vet ./...`：净。
- 全仓 `go test ./... -count=1 -p 1`：全过（无非 ok 行，本地）。
- CI 链（三 job：sqlite 链 / mysql 链含新 parity 步骤 / compare）：
  - 47829087240 红（c49d815）——红在 parity 测试自身断言 bug（子串 `rows=4` 认不出 `rows=[1 2 3 4]`），产品代码零涉及，五步×两端点逐词对比已全过；
  - 47829959246 红（c79ad29）——parity 测试密闭性缺失（页走查未按项目过滤，同 job id-limits 步骤在共享 parity.db 的种子泄入对拍：sqlite 侧 total=6、rows=[1 1] 两项目撞号）；parity 门机制本身正常——真实差异被抓并逐词 dump，这正是该门存在的意义；
  - **47830482372 绿（cbec1bf，报送以它为准）**——走查双端点均按本跑项目过滤后，双库同 fixture 页走查逐词一致。

## 9. 零调用证明（监督核准三）

`grep -rn "clampPageLimit\|pageOffset\|pageLimit" --include="*.go" .`（排除 _test.go）→ 零命中；`git status` 显示 `D internal/repo/pagination.go`。
