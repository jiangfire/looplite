# Contributing

LoopLite has a platform at the repository root and a complementary local workflow edition that is maintained outside this repository. Read the applicable `AGENTS.md` before changing either.

For platform changes, preserve the repository and handler boundaries the root `AGENTS.md` describes. Keep deployment adaptations explicit. Add a regression test for a behavioral fix and document schema or protocol compatibility changes.

The platform is a single Go binary; the web shell is embedded from `web/`, so there is no separate front-end build step. Run the checks before you open a pull request:

```bash
go build ./...
go test -p=16 ./... -count=1 -timeout=4m
go vet ./...
```

`make build`, `make test` and `make vet` run the same commands. The toolchain needs Go 1.26.11 or newer; see `go.mod`.

Community contributions do not require private source manifests or hash updates. Maintainers keep source synchronization records locally, separate from the public checks.

Schema changes that are not plain incremental DDL belong in `migrations/` as a hand-written SQL script; the rules are in [`migrations/README.md`](migrations/README.md). The service never migrates or seeds data on its own.

Public pull requests must not contain credentials, private infrastructure, employee access defaults or production datasets. Preserve existing user files. Keep source attribution and third-party licenses. Describe the problem, the resulting behavior and the validation actually performed in the pull request. Commit messages should follow Conventional Commits.

## Issue status labels

To help external contributors tell which issues are still under evaluation versus ready to work on, the repository uses a mutually exclusive set of status labels:

- `needs-triage`: Newly opened and awaiting maintainer classification.
- `need more info`: Needs additional details or reproduction steps before triage can proceed.
- `discussion`: Under design or roadmap discussion.
- `pending`: On hold or blocked by prerequisite architectural changes or scheduling.
- `accepted`: Confirmed and ready to be worked on.
- `in progress`: A maintainer or community contributor is actively working on it.

Collaboration labels can be combined with status labels:

- `help wanted`: Maintainers welcome community pull requests.
- `good first issue`: A scoped task suitable for a first contribution.

External contributors should look for issues labeled `accepted` together with `help wanted` (or `good first issue`). Please leave a comment on the issue before starting implementation so maintainers can mark it `in progress` and avoid duplicated effort.
