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
- CI：run **47835121649 = success**（0c1463d，三 job：sqlite 链 / mysql 链 / compare）。

## §2 Part 2（A-CHAIN）：chain.sh 需求链段

改动清单（不改 Go 产品代码）：
- `.github/ci/chain.sh` 追加需求链段（46 行）：建 issue（chain-issue 项目）→ 从 issue 派生工单（body 带 `issueId`）→ 同项目种一条无 issue 的诱饵单 → `GET /api/work-orders?issueId=` 溯源断言 `total==1` 且 `orders[0].id`==派单 id（与 A5-D 溯源测试同语义，诱饵单保证过滤真生效）。溯源不符 `exit 1` 即红；call() 本身失败即红，无 set -e 之外的吞错。每步 `echo "issue chain: …"` 使 CI 输出可见。
- `internal/httpapi/chain_e2e_test.go` 播种循环加 `{ID: "chain-issue", Name: "the issue chain of the shipped binary"}`——种子独立前缀，与 chain/chain-binary 各段互不泄入（A-PAGE parity 教训同源）。测试代码非产品代码，且为既有播种模式（41af68f 先例）的顺延。

本地仿真（CI 作业序复刻）：fresh db → `-migrate`（applied [1..10]）→ 同 keyring 跑 Go 链测试（播种 chain/chain-binary/chain-issue + chain-human）→ `bash .github/ci/chain.sh ./bin/looplite.exe`：工单链 `status=done version=6 events=claim,start,submit,approve`，新段 `filed issue-…-000005 → derived wo-…-0002 → traced=1`。仿真踩坑两条（均为本地环境，非脚本缺陷）：漏 `LOOPLITE_DB_DSN` 服务起不来（CI 里由步骤 env 携带）；chain.sh 起的服务端与 Go 测试用了不同 keyring 键→登录 401（同壳传同键解决）。

CI：run **47835536752 = success**（f4b31ce，三 job）。新段输出两个方言 job 均可见（摘录）：
```
the chain on sqlite  … issue chain: filed issue-1796651645831905530-000005
the chain on sqlite  … issue chain: derived wo-1796651645865182197-0002 from it
the chain on sqlite  … the binary served the issue chain: … traced=1
the chain on mysql   … issue chain: filed issue-1796651667864820280-000005
the chain on mysql   … issue chain: derived wo-1796651667905748718-0002 from it
the chain on mysql   … the binary served the issue chain: … traced=1
```

## §3 CI 记录

| 提交 | 内容 | run | 结论 |
|---|---|---|---|
| 0c1463d | feat(A-DESC) web 说明编辑 | 47835121649 | success |
| f4b31ce | feat(A-CHAIN) chain.sh 需求链段 | 47835536752 | success（三 job，双方言新段输出在案） |
| （docs 回填提交） | 本文件两 part 证据 | （见行内） | （随提交回填） |
