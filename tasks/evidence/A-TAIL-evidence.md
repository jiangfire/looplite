# A-TAIL 证据包：A5 §8 两个 S 遗留项收尾

卡面：监督 msg_2716ccfb5292（Part 1=A-DESC 纯 web description 编辑，Part 2=A-CHAIN chain.sh 需求链段）。变异抽做本轮免（纯 web+脚本链）。

## §1 Part 1（A-DESC）：web 项目 description 编辑入口

改动清单（零后端 diff）：
- `web/app.js` viewProjects 三处：①行数据加 `descById` 映射（回填初始值用，避免把多行文本塞进 data 属性）；②项目行加「说明」按钮（admin 可见，与「改名」并排）；③新增 `#projectDescPanel` 编辑面板（textarea 初始填当前 description、无 maxlength、提交走既有 `PATCH /api/projects/:id`，body 只带 `{description}` → name 保持 nil=不动）。

所见即所得语义（裁决②）：textarea 初始值=当前值；提交发送 textarea 原文（不做 trim）——空值=提交空串=清空，「不动」只属于不发 PATCH 的场景（取消/不点开）。

走查（自有 8090 实例，admin 会话）：
1. 打开 demo 项目「说明」→ textarea 预填「A5 走查用的第一个项目」（回读一致）；
2. 改写为多行值保存 → 行显示新值；重开面板 → 预填=保存值含换行（回读一致）；
3. 清空保存 → 行显示「—」（清空语义）；
4. 改名照旧：`PATCH {name}` 200，且**只发 name 的 PATCH 不动 description**（改名试验后 desc kept: True——nil 指针语义回归确认）；
5. CreatedAt 全程显示「1 天前」不动。

走查插曲（两条工具教训，非产品缺陷）：a) 探测脚本 `json.load(sys.stdin)` 只包 stdout 不包 stdin，GET 响应被控制台 GBK 解码造成假阴性（desc kept: False 虚惊）——探针必须 stdin/stdout 都按 UTF-8 包；b) curl 内联中文再次踩码页坑（A-DEMO 勘误同源），一律改 `--data-binary @utf8文件`。

三绿（passed/skipped 单列）：
- `node --check web/app.js`：过；
- `go build ./... && go vet ./...`：净；
- `go test ./... -count=1 -p 1`：无非 ok 行（全过，18 包）。
- CI：run __RUN1__（结论与 job 明细见 §3）。

## §2 Part 2（A-CHAIN）：chain.sh 需求链段

（随 part 2 报送回填）

## §3 CI 记录

（随两 part 提交回填 run id 与结论）
