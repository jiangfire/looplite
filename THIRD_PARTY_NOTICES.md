# Third-Party Notices

This file records the third-party components that this repository actually contains. LoopLite's own code is licensed by the root `LICENSE`.

## Go modules

`go.mod` and `go.sum` list the Go modules the platform builds on: the HTTP framework and its helpers, the ORM together with its database drivers, the SQLite and MySQL drivers, the WebSocket library, the YAML and TOML parsers, the platform keyring, and the cryptography, image, compression, networking and text packages of the Go project. The modules those pull in are listed in the same files as indirect requirements.

Every one of these modules keeps its own license. The license texts travel with the module sources: `go mod download` fetches the module directories, and each directory holds the license file its author shipped. A redistributed binary must carry those texts along with it.

## Static web shell

The shell in `web/` is written for this project. It holds the landing page, the login page, the two boot scripts, the login script and the icon, and no third-party code, so no separate third-party license file ships with it.

## Derivative work

LoopLite is derived from Tencent LoopForge, which is licensed under the MIT License. That license, together with LoopForge's copyright notice and the third-party attributions LoopForge itself carried, is kept in `licenses/LoopForge-LICENSE`, which is where the derivation and the files taken from it are tracked. The root `LICENSE` covers LoopLite's own code.
