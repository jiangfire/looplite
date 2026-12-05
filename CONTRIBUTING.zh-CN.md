# 参与贡献

平台代码位于仓库根目录，本地工作流版本在仓库之外单独维护。开始修改前请阅读根目录的 `AGENTS.md`。

平台改动应保留该文件规定的 repo 与 handler 分层；部署差异应通过明确适配实现。修复行为问题时附带回归测试，说明 schema 与协议兼容性。

平台是单个 Go 二进制，web 静态壳从 `web/` 内嵌，没有独立的前端构建步骤。提交 PR 前跑这些检查：

```bash
go build ./...
go test -p=16 ./... -count=1 -timeout=4m
go vet ./...
```

`make build`、`make test`、`make vet` 跑的是同样的命令。工具链需要 Go 1.26.11 或更高版本，见 `go.mod`。

社区贡献不需要私有来源清单，也不需要更新文件哈希。维护者在本地保存来源与同步审计记录，公共检查不依赖这些资料。

不属于增量 DDL 的 schema 改动写成 `migrations/` 下的手工 SQL 脚本，规则见 [`migrations/README.md`](migrations/README.md)。服务自身不做数据迁移，也不做 seed。

PR 不应包含凭据、内部基础设施、员工权限默认值或生产数据。保留用户文件和第三方许可，并记录贡献来源。PR 说明应写清问题、最终行为和实际验证结果。提交信息遵循 Conventional Commits。

## Issue 状态标签

为方便外部贡献者判断 Issue 的当前评估阶段与参与时机，仓库使用以下互斥的状态标签：

- `needs-triage`：新提交，待维护者分诊确认。
- `need more info`：信息不完整，待补充复现步骤或上下文。
- `discussion`：设计方案或产品路线仍在讨论评估中。
- `pending`：暂缓处理，或等待前置架构改动/排期条件。
- `accepted`：已确认纳入处理，方向明确。
- `in progress`：已有团队成员或社区贡献者正在推进。

协作意愿标签可与状态标签叠加使用：

- `help wanted`：欢迎社区认领并提交 PR。
- `good first issue`：范围清晰，适合首次参与贡献的任务。

建议外部贡献者优先筛选带有 `accepted` + `help wanted`（或 `good first issue`）的 Issue；开始实现前请在 Issue 下留言确认，便于维护者更新为 `in progress`，避免重复投入。
