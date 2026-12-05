# Third-Party Notices

This file records the third-party components that this repository actually contains. LoopLite's own code is licensed by the root `LICENSE`.

## Go modules

`go.mod` and `go.sum` list the Go modules the platform builds on: the HTTP framework and its helpers, the ORM together with its database drivers, the SQLite driver, the YAML parser, the compression library, and the system calls of the Go project. The modules those pull in are listed in the same files as indirect requirements.

Every one of these modules keeps its own license. The license texts travel with the module sources: `go mod download` fetches the module directories, and each directory holds the license file its author shipped. A redistributed binary must carry those texts along with it.

## Static web shell

The shell in `web/` is written for this project. It holds the landing page, the login page, the two boot scripts, the login script and the icon, and no third-party code, so no separate third-party license file ships with it.

## Derivative work

LoopLite was derived from Tencent LoopForge, which is licensed under the MIT License. Since the fork, the upstream code has been rewritten: no upstream source file is part of the current tree, and LoopForge's own license text is not shipped with LoopLite. The derivation is recorded in `CHANGELOG.md`. The upstream import is still present in this repository's git history, and removing it is tracked as task A4 in `tasks/plan.md`. The root `LICENSE` covers LoopLite's own code.
