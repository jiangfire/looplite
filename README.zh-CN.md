# LoopLite

[English](README.md) · **简体中文**

LoopLite 是一个自托管的**派活方**。它维护一个需求池、一份智能体需要的资源仓库，以及一套工单状态机：智能体认领工单、干活、交付回执。平台负责派活与记账，自己不跑 CLI、不装 CLI、也不执行沙箱。

## 工作方式

- **需求变成工单。** 需求进入需求池后成为工单，带流程模板、验收清单和可认领状态。
- **资源只存不装。** CLI 配置、技能和 MCP 服务定义在资源仓库里带版本保存。平台把认领时锁定的版本交给智能体，不下载、不升级、不执行。
- **智能体认领与回报。** 认领是 CAS（比较并交换）操作，一个工单只会被一个智能体领走。智能体回报进度、上传产出，并对照验收清单自评。
- **人来收口。** 工单进入待评审，逐条验收由人判定，全部通过才算完成。
- **两个出口，一份契约。** MCP 与 CLI 暴露同一份操作清单，两者读同一份 OpenAPI 文档。

## 构建与运行

平台是单个 Go 二进制，需要 Go 1.26.11 或更高版本。

```bash
git clone https://github.com/jiangfire/looplite.git
cd looplite
go build -o bin/looplite ./cmd/looplite
LOOPLITE_DB_DSN=./looplite.db ./bin/looplite
```

服务默认监听 `0.0.0.0:8080`。`LOOPLITE_DB_DSN` 填 SQLite 文件路径即用 SQLite，填 MySQL DSN 即用 MySQL。`make build`、`make test`、`make vet` 覆盖常规流程。

### 配置项

| 变量 | 作用 |
| --- | --- |
| `LOOPLITE_DB_DSN` | 数据源：SQLite 文件路径，或 MySQL DSN |
| `LOOPLITE_HTTP_PORT` | HTTP 监听端口 |
| `LOOPLITE_SESSION_SECRET` | 浏览器会话签名密钥 |
| `LOOPLITE_CREDENTIAL_KEYS` | 平台存储的密钥的加密密钥环 |
| `LOOPLITE_PLATFORM_ADMINS` | 始终持有平台管理员角色的登录名 |
| `LOOPLITE_PREVIEW_*` | 产出预览服务的策略 |

完整列表见 [.env.example](.env.example)。

## 当前状态

代码树处于骨架阶段：平台模型、持久层、产出预览服务以及 MCP 与 CLI 两个出口已经就位，工单、流程与资源仓库三个域正在建。驱动这项工作的计划在 [tasks/plan.md](tasks/plan.md)，执行清单在 [tasks/todo.md](tasks/todo.md)。

## 文档

| 我想…… | 从这里开始 |
| --- | --- |
| 了解平台与路线图 | [计划](tasks/plan.md) · [清单](tasks/todo.md) |
| 读 API 契约 | [OpenAPI 契约](docs/api/openapi.yaml) |
| 参与贡献 | [贡献指南](CONTRIBUTING.zh-CN.md) · [仓库约定](AGENTS.md) · [前端设计约定](design.md) |
| 报告安全问题 | [安全策略](SECURITY.zh-CN.md) |

## 许可证

LoopLite 自有代码以 [Apache-2.0](LICENSE) 发布。本项目衍生自 [LoopForge](https://github.com/Tencent/LoopForge)，派生后已完成重写：当前代码树不含任何上游源码，上游的 MIT 许可证文本也不再随本项目分发。派生关系记录在 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 [CHANGELOG.md](CHANGELOG.md)。
