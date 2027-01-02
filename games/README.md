# games · 可分发游戏包

本目录存放可经过三层更新（IDC → 门店 `resource-layer3d` → 客户机）分发的独立游戏工程与打包产物。

## 当前游戏

| 目录 | 说明 | 打包命令 | 产物 |
| --- | --- | --- | --- |
| [minesweeper/](minesweeper/README.md) | 扫雷（Go + Wails v3 桌面游戏） | `bash games/minesweeper/package.sh` | `minesweeper/dist/minesweeper.zip`（`minesweeper.exe` + `minesweeper.json`） |
| [match3/](match3/README.md) | 消消乐（三叶芽，10 关闯关，Go + Wails v3 桌面游戏，策划见 [DESIGN.md](match3/DESIGN.md)） | `bash games/match3/package.sh` | `match3/dist/match3.zip`（`match3.exe` + `match3.json`） |

游戏 zip 通过 IDC `POST /api/resources`（`kind=game`、`launch_type=file`）上传，由 `resource-layer3d` 校验 SHA-256、分块续传、解压并生成 `launch.json`。三层更新与 IDC 中继 P2P 的完整流程、测试与图示见 [docs/THREE-LAYER-P2P.md](../docs/THREE-LAYER-P2P.md)。

约定：

- 每个游戏独立子目录，自带 `go.mod`（并登记在根 `go.work`）、`VERSION`、配置与 `README.md`；
- Go 单元测试放包内 `*_test.go`，全流程/e2e 脚本统一放仓库根 `tests/`；
- 构建产物写入各游戏 `bin/`、`dist/`（均已在 `.gitignore` 中忽略），不把二进制提交进仓库。
