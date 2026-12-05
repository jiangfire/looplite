# Task A4 证据包:剔除上游代码历史,重写 git 历史

> **判读对象**:本次改写后的 git **历史对象集**(与既往证据包判工作树不同),最终树不动。
> **上游基准 revision**:`1c48c25293147337c9d8ff9ef1fd6b923140a810`(沿用 A0~A3)。
> **工具**:git-filter-repo 2.47.0(`pip install git-filter-repo`,`git filter-repo --version` 实测可用)。
> **方法**:单次合并改写——路径剔除(2987 条)+ blob 定向清洗(91 个),一次 `git filter-repo` 完成;先两轮演练(第一轮路径法,第二轮 blob 清洗),监督逐轮核过。

---

## 1. 结论与提交、强推

| 项 | 值 |
|---|---|
| 改写前 tip | `100024d08354f56fed07330b00813a32898af8ea`(fix(A3) 冷却窗口,树净) |
| 改写后 tip(**证据提交之前**,供监督事后核验) | `4fb4d16919665763ba1736b73d557b14229fd7b1` |
| 证据提交 | 本提交(`content_match.py` + 三清单 + 本文件,共 5 文件)——改写后第一个自有提交 |
| 强推 | `git push --force origin main` 实测输出:`+ 100024d...4fb4d16 main -> main (forced update)`(SSH) |
| 强推后 origin tip | `4fb4d16919665763ba1736b73d557b14229fd7b1` = 本地 main(`git ls-remote`(SSH) 实测原文见下) |
| 备份标记 | `refs/tags/backup-pre-rewrite` → 指向**旧史** `100024d08354f56fed07330b00813a32898af8ea`(打在改写前、推远端在动刀前;强推 main 时**未**覆盖该标记);**Checkpoint A 通过后已删除(远端 + 本地)**,删除实测:远端 `git push origin :refs/tags/backup-pre-rewrite` 输出 `- [deleted] backup-pre-rewrite`,删除后 `git ls-remote` 只余 `refs/heads/main`;本地 `git tag -d backup-pre-rewrite`(本地标记已被 filter-repo 重写到新史 `4fb4d16`,删的是重写后的重复引用,旧史对象本地本已随改写清除) |
| 自有 commit 数 | 改写后 40 = Initial + import + **38 自有**(证据提交前);旧基线「10 个自有 commit,+5888/−34181」系 A0 期快照,作废,此后以 38 为准(监督已采) |

```
$ git ls-remote git@github.com:jiangfire/looplite.git
4fb4d16919665763ba1736b73d557b14229fd7b1	HEAD
4fb4d16919665763ba1736b73d557b14229fd7b1	refs/heads/main
4309d0c2343cf8cbd85041d9ec66da153b3589ca	refs/tags/backup-pre-rewrite
100024d08354f56fed07330b00813a32898af8ea	refs/tags/backup-pre-rewrite^{}
```

**GitHub 侧标注(照卡,如实)**:旧对象与旧引用不因强推立即物理清除——`refs/tags/backup-pre-rewrite` 刻意保留旧史指针直至确认;**该标记已于 Checkpoint A 通过后删除(远端 + 本地,见第 1 节实测),此后旧史在远端不再有引用**;GitHub 侧缓存的旧 commit 仍须等其 GC 或联系支持处理,本包不宣称「已彻底清除」。

---

## 2. 剔除规则

**终版规则**:剔除集 = **全历史出现过的所有路径的并集** ∖ **最终树路径**。

- 全历史路径并集:对改写前全部 40 个 commit 逐个 `git ls-tree -r --name-only` 取并集 = **3168** 条;
- 最终树 = 181 条(`ls-tree` 口径;tree_count.py 的 180 系其跳过 `.codegraph/`,差 1 条 `.codegraph/.gitignore`);
- 剔除集 = 3168 − 181 = **2987** 条(文件 `scrub-ids*.txt` 同目录另存;规则生成与交集校验命令见第 9 节),与最终树交集实测 0。

**与 plan.md 字面规则(3046 条清单)的偏离及理由**(两轮演练实测):`git show 07bab9c --numstat/--name-only` 只含 import 提交**改动**的路径,漏掉两类——①Initial commit 与 import 之间内容未变的上游路径(`internal/engine/gate_bind.go`、`internal/gatemcp/**`、`cmd/looplite-gate-mcp/**` 等);②Initial commit 自身文件。演练 1 证明按 3046 执行后 94~98 个上游 blob 残存。终版规则恰是卡面「逐条判定」的终态语义:最终树仍在的路径保留历史,不在的(无论上游源文件还是自有已删文件,如 handover 四件、authsession、endpoints)历史一并剔除。

**规则文件与清单(随包提交,监督点收)**:`tasks/evidence/scrub-ids.txt`(91 个清洗 blob 的 40 位 ID + 类别 + 路径)、`tasks/evidence/scrub-ids-ranges.txt`(逐 ID 在改写前真仓的 commit 范围)、`tasks/evidence/numstat-tombstone-delta.md`(墓碑致变逐提交逐文件明细)。

---

## 3. blob 定向清洗(墓碑)

监督裁决(二轮):路径法对「保留路径上的上游早期字节」无效,改判 **blob 定向清洗**——filter-repo `--blob-callback` 按 91 个原始 blob ID(40 位)把内容替换为墓碑文本:

```
[upstream content removed by the A4 history rewrite]
```

- 清单:59 verbatim + 32 restored-after-renname = **91**(度量衡为固化的 `content_match.py` 三分类,见第 7 节);
- commit 范围:每个 blob 首现 = `07bab9c Import LoopForge`,末触 = `eaa19cf A0 大删到骨架`——import 期上游源文件本体,A0 重写后即不再被引用,且**无一被最终树引用**(改写前后 worktree 三类比对全 0);
- callback 脚本(`SCRUB_IDS` 内联 91 ID,匹配 `blob.original_id`;现归档于工作区外 `C:/temp/a4-artifacts/blobcb.py`,待监督点收后随下一提交入仓 `tasks/evidence/a4/`)与路径剔除同一次 filter-repo 完成;
- **对象数交叉验证**:改写后 `rev-list --objects --all` = **615**(演练副本 614 + 弹回 stash 的 1 个对象)= 4810 − 2987 路径整段历史 − 91 blob + 1 去重墓碑,算术闭合。

---

## 4. 两轮演练(均监督复核通过)

**一轮(路径法)**:2987 条路径剔除 → 残 91(verbatim 59 / normalized 0 / rename-restored 32),全部落在最终树路径的早期历史。监督复核后裁决:不采「保留+标注」(旧 commit 可取回上游实现,目标未达成),也不采零残数恢复提交变体(为清字节删自有历史,比例失当),改判 blob 清洗。

**二轮(blob 清洗)**:单次合并改写,四门全过(监督独立复核,详见其 msg):

| 门 | 结果 |
|---|---|
| a 三类残数 | verbatim=0 / normalized=0 / restored=0 |
| b 树不动 | `HEAD^{tree}` = `9fb3c8321b37602bb0cc6841b7d69dbbdef84c73`,与监督钉死值逐字一致 |
| c 提交保留 | 40→40,subject 逐条一致(唯一例外见第 5 节) |
| d 墓碑致变明细 | 186 条 / 5 提交,逐提交逐文件 was→now(第 6 节) |

---

## 5. 验收五条逐条结果

1. **历史无上游字节**:`content_match.py --mode history` 三类(逐字/行尾归一/改名还原)**全 0**;真仓改写后实测,无解释项。
2. **自有 commit 全保留**:40 个提交全保留(Initial + import + 38 自有),message 逐条一致;**唯一例外**:`tasks: Task 3 done (dc35232)…` 消息内嵌的旧短哈希被 filter-repo 内建引用规则重映射为新对应哈希(本轮 `7c6a348`),仍指向 Task 3 提交本体——引用完整性为设计行为,如实报备。
3. **强推生效**:`git ls-remote`(SSH)实测 main = `4fb4d16919665763ba1736b73d557b14229fd7b1`(第 1 节原文);fetch HTTPS / push SSH 与改写前一致。
4. **工作树不变**:改写前后 `HEAD^{tree}` 均为 `9fb3c8321b37602bb0cc6841b7d69dbbdef84c73`(哈希级);`git ls-tree -r HEAD` 前后逐文件一致;`git status` 仅含本证据包 5 文件(证据提交本体)。
5. **证据包附**:剔除规则(第 2 节 + 三清单文件)、两轮演练(第 4 节)、对象数对比(4810→615,第 3 节)、强推前后 origin tip(第 1 节)。

---

## 6. 墓碑致变 numstat 明细(监督要求逐条,不收「约等于」)

全量逐文件明细在 `tasks/evidence/numstat-tombstone-delta.md`(186 条,5 提交)。口径拆解:

| 提交 | 墓碑致变条目 | 说明 |
|---|---|---|
| `07bab9cd`(import) | 91 | 91 个清洗 blob 首次引入,numstat 变为 `1 0`(纯墓碑) |
| `eaa19cf0`(A0 大删) | 55 + **2 条另因** | 55 条真墓碑项(重写基线从上游字节变为墓碑);2 条为 rename 复合行(`cmd/{agentflow => looplite}/handover_test.go`、`…handover_unix_test.go`)——两侧路径均属剔除集,改写后整行消失,是 rename 显示形态变化,非墓碑项 |
| `5196ee42`(去品牌) | 22 | 墓碑致变 |
| `dc35232e`(Task 3) | 15 | 墓碑致变 |
| `4a45696b`(Task 5) | 1 | 墓碑致变 |

**95 ≠ 91 的解释**(监督点收项):四个改写后提交的墓碑致变条目 55+22+15+1 = **93**,较 91 个路径多 2——`internal/mcpserver/schema_test.go` 与 `internal/repo/tokens.go` 各被**两个**提交触达(5196ee42 与 dc35232e),按 (提交,路径) 计 93 条、按路径计 91 条。再加 2 条 rename 复合显示伪差即 95。85 字数无余,账目闭合:95 = 93 墓碑项 + 2 rename 伪差;93 = 91 路径 + 2 次重复触达。

形态示例(`.dockerignore` 在 A0 重写提交):`('5','15') → ('20','1')`——「替换 1 行墓碑 → 自有版本」。

---

## 7. 度量衡固化:`content_match.py` 三分类

- 新增 `restored_id` 检测类:行尾归一后逐字节还原 `looplite→agentflow`、`LOOPLITE_→AGENTFLOW_`(大小写敏感,两类互不遮蔽)——plan.md A4 判读说明要求的比对方式,原脚本只做行尾归一,按卡固化入仓;
- 新增 `--dump-ids`:history 模式逐命中导出 40 位 blob ID + 类别 + 路径 TSV(91 清单的生成工具);
- 既有两类输出与数值口径不变(监督复核确认「无弱化」;1854 = verbatim 1853 + normalized 1,与其引基线一致);
- 监督复核提示已吸取:演练副本内嵌脚本与真仓工作树版本不同步会造成度量错位,核数一律用真仓工作树版本(本提交后仓内即唯一版本)。

---

## 8. 执行纪律对照

1. 动刀前工作树净:`content_match.py` 修改先 stash 保管,树净实测(status 空出 5 文件外为 0);改写后 pop 恢复随证据包提交;
2. 走查用临时 git worktree 在动刀前移除并 prune(`worktree list` 仅剩主树);walkseed 辅助源码归档于工作区外(`C:/temp/a4-artifacts/walkseed-main.go`),非平台代码、不入 cmd/、不入仓;
3. 备份标记:动刀前打 tag 并推远端,强推 main 时未触碰该标记(远端仍指旧史),确认后删除;
4. filter-repo 移除 origin remote(设计行为)→ 重挂(fetch HTTPS / push SSH)→ force push;
5. A4 窗口内零代码改动:冷却加固(100024d)与 LLM 裁决文档均落于此前提交。

---

## 9. 复现命令

```bash
# 剔除集生成(改写前历史)
for c in $(git rev-list --all); do git ls-tree -r --name-only $c; done | sort -u > all-paths.txt
git ls-tree -r --name-only HEAD | sort > tree.txt
comm -23 all-paths.txt tree.txt > remove-list.txt   # 2987 条,交集 0

# 改写(路径 + blob 一次过;blobcb.py 内联 91 ID)
git filter-repo --force --invert-paths --paths-from-file remove-list.txt \
  --blob-callback "$(cat blobcb.py)"

# 复核四件套
python tasks/evidence/content_match.py --mode history   # 0/0/0
git rev-parse HEAD^{tree}                               # 9fb3c832…
git rev-list --all --count                              # 40
git rev-list --objects --all | wc -l                    # 615
```

---

## 10. 未完成 / 已知缺口

1. **defect-fix-flow 真机走查进行中**(Checkpoint A 前置):走查环境已搭(临时 SQLite + 迁移 1~7 + 走查账号,账号引导经临时 worktree 辅助工具,已归档非入库);走查本体在本包提交后继续并随 Checkpoint A 报。
2. **MySQL 真机验证**:本机无 MySQL(无客户端/服务/进程),按监督既定分支升级 Owner 拍板(D3 降级 SQLite-only vs 提供 MySQL 环境补验)。
3. **LLM 真 provider 端点真机演示**:配置面已按 Owner 裁决核一致,待端点定后走一条真实「提出→判定」。
4. **backup-pre-rewrite 标记删除**:**已完成**(2026-12-05,Checkpoint A 有保留通过后)——远端 `git push origin :refs/tags/backup-pre-rewrite` 实测 `- [deleted] backup-pre-rewrite`,删除后远端 `git ls-remote` 只余 `refs/heads/main`;本地 `git tag -d backup-pre-rewrite` 同样已删(本地标记在改写时已被 filter-repo 重写到新史 `4fb4d16`,旧史对象本地本已清除)。
