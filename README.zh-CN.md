# LoopLite

[English](README.md) · **简体中文**

LoopLite 是一个自托管平台，用编码智能体（coding agent）交付软件。你在对话中描述需求，平台在沙箱工作区中执行，在你需要的地方保留人工审批关口，并记录全过程。跑通一次的交付方式可以保存为 **LOOP**——由智能体、脚本和人工关口组成的可复用工作流——让下一个需求走同样的阶段、过同样的检查。

实际干活的是各家编码智能体 CLI（CodeBuddy、Codex、Claude Code、OpenCode、Cursor CLI、Antigravity、Kimi Code、Pi、DeepSeek Harness、ZCode）；LoopLite 在它们之外提供角色、沙箱、审批和运行历史，全部部署在你自己的基础设施上。

## 工作方式

- **与 Main Bot 对话。** Main Bot 按需打开对话工作区（检出项目仓库的 Docker 沙箱），把项目角色作为子智能体调用，可以提交 PR/MR 或直接合入共享分支。
- **运行 LOOP。** 引擎在独立沙箱中按顺序执行智能体、脚本和人工关口节点。你可以在关口审批、把活退回前面的步骤，或从任意节点重试。支持[条件路由与分支汇合](docs/sop-conditional-routing.md)。
- **需求把两条路径串起来。** 无论是在对话中完成还是由 LOOP 交付，工作都关联回对应的需求，并计入交付与成本报表。

## 快速开始

需要 Git 和 Docker。安装脚本会检查 Docker、Compose、Python 3 和 curl，并提示安装缺失组件。

```bash
git clone https://github.com/jiangfire/looplite.git
cd looplite
./start.sh
```

`./start.sh` 拉取 `compose.yaml` 中指定的发布镜像并启动 MySQL 与平台服务，同时安装内置沙箱、入门 LOOP 和欢迎项目，不要求宿主机安装 Go 或 Node.js。启动后再配置模型 API Key 和 Git 托管授权。用 `./start.sh logs`、`stop`、`restart`、`pull` 管理服务，用 `./start.sh dev` 从源码构建当前检出。

服务默认监听 `0.0.0.0:8090`，第一个注册的账号即管理员。GitLab、Gitea、Gogs 等 Git 托管见[通过 SSH 使用 Git 仓库](docs/deployment.md#git-repositories-over-ssh)。

### 我需要准备什么

| 我想…… | 需要 |
| --- | --- |
| 跑内置的脚本 + 审批演示 | 什么都不用 |
| 与 Main Bot 对话、生成文档或新项目 | 所选执行器的 API Key |
| 修改已有仓库并提交 PR | 模型凭据和一个 GitHub 仓库 |

## 功能

| 领域 | 能力 |
| --- | --- |
| 对话工作台 | Main Bot，按对话选择执行器、模型和权限模式；`@` 引用角色、技能、需求、LOOP 和仓库 |
| 对话工作区 | 按需创建的 Docker 沙箱，检出项目仓库，可直接暂停/恢复/接管运行中的 LOOP 工作区 |
| LOOP 设计器 | 可视化画布，支持智能体、脚本、人工关口、子 LOOP 和预览节点，带校验、版本历史和发布 |
| 运行与审批 | 实时节点状态、工具轨迹、执行日志、按节点的产物快照，以及统一的待审批收件箱 |
| 洞察与成本 | 工程效能指标，LOOP 与对话的 token/成本核算 |
| 执行环境 | 平台 worker、Docker 沙箱，或接入你自己的本地执行机 |
| 团队就绪 | 密码账号、项目与成员、明暗主题、OpenAPI 描述的 HTTP 与 MCP API |

## 文档

| 我想…… | 从这里开始 |
| --- | --- |
| 部署和管理平台 | [部署](docs/deployment.md) |
| 了解对话工作区与定时任务 | [对话工作区](docs/conversation-workspaces.md) |
| 扩展平台或使用 API | [架构](docs/architecture.md) · [API 参考](docs/api/README.md) |
| 参与贡献 | [贡献指南](CONTRIBUTING.zh-CN.md) · [前端设计约定](design.md) |
| 报告安全问题 | [安全策略](SECURITY.zh-CN.md) |

## 许可证

LoopLite 以 [Apache-2.0](LICENSE) 发布。本项目衍生自 LoopForge，其原有部分仍遵循 MIT 许可证——见 [licenses/LoopForge-LICENSE](licenses/LoopForge-LICENSE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
