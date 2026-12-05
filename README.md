# LoopLite

**English** · [简体中文](README.zh-CN.md)

LoopLite is a self-hosted **task dispatcher**. It keeps a requirement pool, a repository of resources that agents need, and a work-order state machine that agents claim, work through and hand back. The platform hands out work and records what came back. It never runs a CLI, never installs one and never executes a sandbox itself.

## How it works

- **Requirements become work orders.** A requirement enters the pool and becomes a work order with a flow template, an acceptance list and a claimable status.
- **Resources are stored, not installed.** CLI configurations, skills and MCP server definitions live in the repository with their versions. The platform hands the pinned version to the agent that claims the work order; it never downloads, upgrades or runs it.
- **Agents claim and report.** Claiming is a compare-and-swap, so exactly one agent gets a work order. The agent reports progress, uploads its output and self-assesses against the acceptance list.
- **A human closes the loop.** A work order waits in review until a person judges every acceptance item. Only then does it close.
- **Two exits, one contract.** MCP and CLI expose the same operation catalog, and both read the same OpenAPI document.

## Build and run

The platform is a single Go binary and needs Go 1.26.11 or newer.

```bash
git clone https://github.com/jiangfire/looplite.git
cd looplite
go build -o bin/looplite ./cmd/looplite
LOOPLITE_DB_DSN=./looplite.db ./bin/looplite
```

The service listens on `0.0.0.0:8080` by default. Set `LOOPLITE_DB_DSN` to a SQLite file path, or to a MySQL DSN to run against MySQL. `make build`, `make test` and `make vet` cover the usual loop.

### Settings

| Variable | What it does |
| --- | --- |
| `LOOPLITE_DB_DSN` | Datastore: a SQLite file path, or a MySQL DSN |
| `LOOPLITE_HTTP_PORT` | Port of the HTTP listener |
| `LOOPLITE_SESSION_SECRET` | Secret that signs the browser session |
| `LOOPLITE_CREDENTIAL_KEYS` | Keyring that seals the secrets the platform stores |
| `LOOPLITE_PLATFORM_ADMINS` | Logins that always hold the platform-admin role |
| `LOOPLITE_PREVIEW_*` | Policy of the preview service that serves a work order's output |

See [.env.example](.env.example) for the full list.

## Status

The tree is at the skeleton stage: the platform model, the repository, the preview service and the MCP and CLI exits are in place, and the work-order, workflow and resource-hub domains are being built. The plan that drives the work is in [tasks/plan.md](tasks/plan.md), and the running checklist in [tasks/todo.md](tasks/todo.md).

## Documentation

| I want to… | Start here |
| --- | --- |
| Understand the platform and the roadmap | [Plan](tasks/plan.md) · [Checklist](tasks/todo.md) |
| Read the API contract | [OpenAPI contract](docs/api/openapi.yaml) |
| Contribute | [Contributing guide](CONTRIBUTING.md) · [Repository rules](AGENTS.md) · [Frontend design conventions](design.md) |
| Report a security issue | [Security policy](SECURITY.md) |

## License

LoopLite's own code is licensed under [Apache-2.0](LICENSE). LoopLite was derived from the [LoopForge](https://github.com/Tencent/LoopForge) project and has been rewritten since; no upstream source file is part of the current tree, so LoopForge's MIT license text is not shipped with it. The derivation is recorded in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and in [CHANGELOG.md](CHANGELOG.md).
