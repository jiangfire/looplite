# LoopLite

**English** · [简体中文](README.zh-CN.md)

LoopLite is a self-hosted platform for delivering software with coding agents. You describe a requirement in chat; the platform runs the work in sandboxed workspaces, keeps a human approval gate where you want one, and records what happened. A delivery flow that works can be saved as a **LOOP** — a reusable workflow of agent, script and human-gate steps — so the next requirement goes through the same stages with the same checks.

Coding-agent CLIs do the work (CodeBuddy, Codex, Claude Code, OpenCode, Cursor CLI, Antigravity, Kimi Code, Pi, DeepSeek Harness, ZCode); LoopLite provides the roles, sandboxes, approvals and run history around them, on your own infrastructure.

## How it works

- **Chat with Main Bot.** Main Bot opens a conversation workspace (a Docker sandbox with your repositories checked out), delegates to project roles as subagents, and can open a PR/MR or merge into a shared branch.
- **Run a LOOP.** The engine executes Agent, Script and Human-gate nodes in order inside their own sandbox. You approve at gates, send work back to an earlier step, or retry from any node. See [conditional routing and branch joins](docs/sop-conditional-routing.md).
- **Requirements tie both paths together.** Work done in chat or by a LOOP links back to the requirement it came from and counts toward delivery and cost reports.

## Quick start

You need Git and Docker. The installer checks Docker, Compose, Python 3 and curl and offers to install what is missing.

```bash
git clone https://github.com/jiangfire/looplite.git
cd looplite
./start.sh
```

`./start.sh` pulls the release image pinned in `compose.yaml` and starts the MySQL and platform services; it also installs the built-in sandboxes, starter LOOPs and a welcome project. No host Go or Node.js is required. Configure model API keys and Git hosting authorization after startup. Manage the service with `./start.sh logs`, `stop`, `restart`, `pull`, or build this checkout from source with `./start.sh dev`.

The service listens on `0.0.0.0:8090` by default; the first account created becomes the administrator. For GitLab, Gitea, Gogs and other Git hosts, see [Git repositories over SSH](docs/deployment.md#git-repositories-over-ssh).

### What you need

| I want to… | You need |
| --- | --- |
| Run the built-in script + approval demo | Nothing |
| Chat with Main Bot, generate documents or a new project | An API key for the selected executor |
| Change an existing repository and open a PR | Model credentials and a GitHub repository |

## Features

| Area | What you get |
| --- | --- |
| Chat workbench | Main Bot with per-conversation executor, model and permission mode; `@` references to roles, skills, requirements, LOOPs and repositories |
| Conversation workspaces | On-demand Docker sandboxes with project repositories checked out, and direct pause/resume/takeover of a running LOOP workspace |
| LOOP designer | Visual canvas with Agent, Script, Human-gate, Sub-LOOP and Preview nodes, validation, version history and publishing |
| Runs & approvals | Live node status, tool traces, worker logs, per-node artifacts, and a single review inbox for every waiting gate |
| Insights & cost | Engineering metrics and token/cost accounting for LOOPs and conversations |
| Execution environments | Platform workers, Docker sandboxes, or a connected local execution machine |
| Team-ready | Password accounts, projects and members, light/dark themes, an OpenAPI-described HTTP and MCP API |

## Documentation

| I want to… | Start here |
| --- | --- |
| Deploy and manage the platform | [Deployment](docs/deployment.md) |
| Understand chat workspaces and scheduled tasks | [Conversation workspaces](docs/conversation-workspaces.md) |
| Extend the platform or use the API | [Architecture](docs/architecture.md) · [API reference](docs/api/README.md) |
| Contribute | [Contributing guide](CONTRIBUTING.md) · [Frontend design conventions](design.md) |
| Report a security issue | [Security policy](SECURITY.md) |

## License

LoopLite is licensed under [Apache-2.0](LICENSE). It is derived from the LoopForge project, whose portions remain under the MIT license — see [licenses/LoopForge-LICENSE](licenses/LoopForge-LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
