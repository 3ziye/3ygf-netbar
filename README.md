# 3ygf-netbar · 三叶工坊网咖软件套件

[![CI](https://github.com/3ziye/3ygf-netbar/actions/workflows/ci.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![Node](https://img.shields.io/badge/Node-22-5FA04E?logo=nodedotjs&logoColor=white)
![Electron](https://img.shields.io/badge/Electron-45-47848F?logo=electron&logoColor=white)
![Platform](https://img.shields.io/badge/Windows%20%7C%20Linux%20%7C%20macOS-amd64%20%7C%20arm64-4c6ef5)
![Version](https://img.shields.io/badge/version-0.2.0-orange)
![License](https://img.shields.io/badge/license-MIT-green)

面向网咖、网吧与电竞场馆的一体化软件套件，Go 多模块单仓库（`go.work`，14 个模块）。覆盖 IDC 中心机房、门店服务端、游戏同步、无盘服务、顾客机与收银台全链路。

> 当前为 **v0.2.0** 版本，目录与模块按职责统一命名，门户中心汇总四块核心业务数据。变更原因与明细见 [CHANGELOG](CHANGELOG)。

## 界面截图

| 顾客机游戏菜单 | 服务端看板（连接拓扑） |
| --- | --- |
| ![客户端游戏菜单](docs/images/client-menu.png) | ![服务端看板](docs/images/server-dashboard.png) |
| **IDC 管理后台 · 总览** | **IDC · 网吧服务端 / 客户机版本** |
| ![IDC 总览](docs/images/idc-overview.png) | ![IDC 网吧服务端](docs/images/idc-servers.png) |
| **收银台** | **服务端看板 · 客户机列表** |
| ![收银台](docs/images/cashier.png) | ![客户机列表](docs/images/server-clients.png) |
| **IDC · 游戏与菜单** | **portald 连接状态页** |
| ![IDC 游戏与菜单](docs/images/idc-games.png) | ![portald 连接状态](docs/images/portal-status.png) |

（截图取自本机 SQLite 模式运行的实际界面；图中版本号 1.1.0 为改为 0.1.0 统一版本前的旧截图。）

## 概述

按部署位置分为四个部分：

- **IDC 上游服务**（`3zy-IDC`，唯一主程序 `idcd`）：Go 后端 + 内嵌的 Vite/React 管理后台（`3zy-IDC/web/dist`，编译进二进制），五大一级模块为**资源中心、客户机、收银、无盘、营销**，并保留授权、运营报表、远程运维与系统工具。
- **门店服务端**（`3zy-server`）：`portald` 门户中心作为枢纽，汇总 `y-server-cashier`（`billingd` 计费/会员钱包/实名记录）、`y-server-clientmgr`（`clientmgrd` 客户机心跳与远程指令）、`y-server-diskless`（`disklessd` 无盘）、`y-server-resource-layer3`（`layer3d` 游戏更新）四块核心业务数据；`y-server-plugin`（`plugind` 补丁与营销）独立服务，不纳入 portal 四块汇总。Electron 看板独立为 `3zy-server/portal-ui`。
- **前台与终端**：`3zy-client/y-client-netbar-user`（顾客机：Electron 游戏菜单 `ui` + 守护服务 `guardiand` + 补丁通道 `patchd`）、`3zy-client/y-client-cashier`（收银端 `cashierd` + Electron 界面 `ui`）。

另有微信小程序 `3zy-wxapp`（扫码登录确认）与开发工具 `tools/`（`idcspider` 爬虫、`icongen` 图标生成、`winres` Windows 版本资源生成）。

```text
IDC(idcd)（资源中心/客户机/收银/无盘/营销）
     ▲
     └── portald 门户中心（汇总四块核心业务 /api/overview）──► portal-ui 服务端看板
          ├── y-server-cashier          billingd 计费收银服务端
          ├── y-server-clientmgr        clientmgrd 客户机管理
          ├── y-server-diskless         disklessd 无盘系统
          ├── y-server-resource-layer3  layer3d 游戏更新分发
          ├── y-server-plugin           plugind 补丁与营销（独立，不参与四块汇总）
          ├── y-client-cashier          cashierd ◄── NetBarCashier 收银端客户端
          └── y-client-netbar-user      guardiand / patchd / NetBarUI 顾客机
```

## 目录与模块

| 部分 | 目录 | 说明 |
| --- | --- | --- |
| IDC | `3zy-IDC` | 唯一 IDC 主程序 `idcd`（内嵌 `3zy-IDC/web` 管理后台） |
| 服务端 | `3zy-server/portal` | `portald`：门户中心、认证、扫码登录、自动更新、上报与 `/api/overview` 四块汇总 |
| 服务端界面 | `3zy-server/portal-ui` | 服务端 Electron 看板（主题切换、连接拓扑、四块业务汇总；最终打包对象） |
| 服务端 | `3zy-server/y-server-cashier` | `billingd`：上机/下机、按时计费、会员钱包、实名记录、收银 P0/P1 |
| 服务端 | `3zy-server/y-server-clientmgr` | `clientmgrd`：客户机列表、心跳、远程指令 |
| 服务端 | `3zy-server/y-server-plugin` | `plugind`：补丁配置代理与网吧客户端广告位/营销汇总 |
| 服务端 | `3zy-server/common` | 公共库（SQLite/MySQL 打开逻辑等） |
| 游戏更新 | `3zy-server/y-server-resource-layer3` | `layer3d`：三层更新下载、分块续传、节点 P2P |
| 无盘 | `3zy-server/y-server-diskless` | `disklessd`：只读基础镜像共享、差分回写、还原、机位授权 |
| 顾客机 | `3zy-client/y-client-netbar-user/ui` | Electron 游戏菜单（锁屏、游戏列表、皮肤、多语言、扫码登录） |
| 顾客机 | `3zy-client/y-client-netbar-user/guardian` | `guardiand`：本地 API、心跳、防逃单、远程指令、上报 |
| 顾客机 | `3zy-client/y-client-netbar-user/patcher` | `patchd`：定时下载补丁、zip 校验解压、P2P 共享 |
| 收银台 | `3zy-client/y-client-cashier` | `cashierd`（内嵌收银台网页）与 `3zy-client/y-client-cashier/ui` Electron 界面 |
| 小程序 | `3zy-wxapp` | 微信小程序（扫码登录手机确认端） |
| 工具 | `tools/` | `idcspider` 爬虫、`icongen` 图标、`winres` 版本资源 |

每个程序自带 `go.mod`，全部由根目录 `go.work` 串联；`Makefile` 提供 `make build` / `make test` / `make package` / `make e2e`。

## 快速开始

前置：Go 1.26+（见 `go.work`）、Node.js 18+（建议 22）。各 Go 程序默认 SQLite（纯 Go 驱动，无需 CGO），JSON 配置里把 `dsn` 换成 MySQL 连接串即可切换。

```bash
# 本机启动整套服务（开发模式）
bash scripts/start.sh          # Linux / macOS / Git Bash；Windows 可用 scripts/start.ps1
bash scripts/e2e.sh            # 端到端自检（107 项检查）
make test                      # 全部 Go 模块单元测试
bash tests/run-all.sh          # 15 个端点的分端测试
```

- IDC 管理后台：`http://127.0.0.1:19000/`，默认账号 `admin / admin123`（配置在 `idcd.json`）。
- 各 Go 程序一律用 JSON 配置文件：程序同目录 `<程序>.json`，或 `-config <路径>`。
- 版本源为各工程根目录 `VERSION`（当前统一 `0.2.0`），`bash scripts/version.sh` 查看/修改。
- 运行与配置细节见 [docs/RUNNING.md](docs/RUNNING.md)。

## 打包发布（Windows / Linux / macOS · x86 / ARM）

```bash
bash scripts/package.sh                                   # 按本机系统与架构打包到 dist/
TARGET_OS=linux GOARCH=amd64 SKIP_WEB=1 SKIP_INSTALLERS=1 bash scripts/package.sh   # 交叉编译 Go 程序
```

| 目标 | Go 程序（10 个） | Electron 界面（3 个，需在目标系统本机打包；服务端看板打包 `portal-ui`） |
| --- | --- | --- |
| Windows amd64（x64） | ✅ | ✅ 便携 exe + NSIS 安装包（自签名） |
| Windows 386 / arm64（x86 / ARM） | ✅ 交叉编译（含版本资源） | 仅 `SKIP_INSTALLERS=1` 出 Go 部分 |
| Linux amd64 / arm64（x86_64 / ARM64） | ✅ 交叉编译 | ✅ AppImage + deb |
| macOS amd64 / arm64（Intel / Apple Silicon） | ✅ 交叉编译 | ✅ dmg + zip |

每个大目录（`idc/`、`server/`、`layer3/`、`diskless/`、`client/`、`cashier/`）是可直接运行的绿色版目录：程序 + 同目录 JSON 配置 + Electron 界面便携产物（Windows `NetBarUI.exe` 等 / Linux `NetBarUI.AppImage` 等 / macOS `NetBarUI.zip` 等）。另有：

- `dist/installers/<端>/`：Windows NSIS `netbar-<端>-setup-<版本>.exe`（自动代码签名）、Linux `netbar-<端>-<版本>-<arch>.deb`、macOS `.dmg` 与 `.zip`；
- `dist/packages/netbar-{idc,server,layer3,diskless,client,cashier}-<版本>.zip`：按端整包的更新包，可直接上传 IDC 特殊资源 → 更新包，经 `portald` 自动下发到各端。

`dist/` 不入库。完整参数（`TARGET_OS` / `GOARCH` / `DIST_DIR` / `SKIP_WEB` / `SKIP_INSTALLERS` / `NETBAR_CERT_FILE`）、产物结构与签名说明见 [docs/PACKAGING.md](docs/PACKAGING.md)。

## CI 与自动化（`.github/`）

| 工作流 | 触发 | 内容 |
| --- | --- | --- |
| [`ci.yml`](.github/workflows/ci.yml) | push `main`、PR、手动 | 持续集成总入口：调用 `test.yml` 与 `build.yml` |
| [`test.yml`](.github/workflows/test.yml) | 被 `ci.yml` 调用 / 手动 | shell 脚本语法检查、`make test` 全部 Go 模块单元测试、重建 `3zy-IDC/web/dist` 并校验与仓库内嵌前端一致 |
| [`build.yml`](.github/workflows/build.yml) | 被 `ci.yml` 调用 / 手动 | `cross` 矩阵 7 组（`windows/{amd64,386,arm64}`、`linux/{amd64,arm64}`、`darwin/{amd64,arm64}`，`SKIP_WEB=1 SKIP_INSTALLERS=1` 打包 Go 产物并上传 `netbar-<os>-<arch>-go`）；`package` 矩阵在 windows-latest / ubuntu-latest / macos-latest 原生打包完整产物（Go + Electron 便携/安装包 + 更新包 zip，artifact `netbar-<os>-<arch>`） |
| [`release.yml`](.github/workflows/release.yml) | 推送 `v*` 标签 / 手动 | 三平台原生打包并创建 GitHub Release，上传安装包、便携产物与按平台加后缀的更新包（`netbar-<target>-<version>-<os>-<arch>.zip`） |
| [`deploy.yml`](.github/workflows/deploy.yml) | Release 发布 / 手动 | 下载发布产物中对应平台的更新包，上传到 IDC「特殊资源 → 更新包」并触发 `/api/sync`（需 Secrets：`IDC_URL`、`IDC_ADMIN_USER`、`IDC_ADMIN_PASS`，环境 `production`） |
| [`security.yml`](.github/workflows/security.yml) | push `main`、PR、每周一、手动 | `govulncheck` 扫描全部 Go 模块、PR 依赖变更审查（dependency-review）、npm 生产依赖审计 |

其他平台配置：`.github/actions/setup-env`（Go 版本取自 `go.work` + Node 22 的复合 Action）、`.github/dependabot.yml`（gomod / npm / github-actions 每周更新）、`.github/CODEOWNERS`、`.github/ISSUE_TEMPLATE/`（Bug / 功能需求 / 文档问题模板）、`.github/DISCUSSION_TEMPLATE/`（创意 / 问答模板）、`.github/PULL_REQUEST_TEMPLATE.md`。

## 上报体系

客户机 `guardiand` 启动时及每 30 秒向 `portald` 上报运行机器与客户端版本（`POST /api/agent/machine`）→ `portald` 附上来源 IP 转发到 `clientmgrd` 心跳（`POST /api/machines/heartbeat`）→ `portald` 每 `report-interval`（默认 30 秒）向 IDC 上报客户机列表（`POST /api/server/machines`）。服务端看板与 IDC「网吧服务端 → 查看客户机」显示机器名 / IP / 客户端版本 / 状态 / 最后心跳。详见 [docs/REPORTING.md](docs/REPORTING.md)。

## 游戏资源与爬虫

- **爬虫** `tools/idcspider` 从 4399 与 17yoo.cn 抓取游戏资源到 `tools/spider/`，`./scripts/spider.sh crawl|import|sync`（默认 `sync`）抓取并导入 IDC（按 `code` 幂等）。最新同步报告见 [docs/SPIDER-SYNC-REPORT.md](docs/SPIDER-SYNC-REPORT.md)。
- **游戏资源格式**（图标、名称、标签、截图、描述、启动参数）见 [docs/GAME-RESOURCE-FORMAT.md](docs/GAME-RESOURCE-FORMAT.md)。
- **客户机分组**：每个分组拥有一个无盘系统镜像和有序游戏列表，每台机器最多属于一个分组；客户端 UI 通过 `/api/bootstrap?machine_id=...` 只拿到所属分组的游戏与镜像。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [docs/RUNNING.md](docs/RUNNING.md) | 本机运行、配置、端口与各程序说明 |
| [docs/PACKAGING.md](docs/PACKAGING.md) | 打包、产物结构、Electron 打包与代码签名、跨平台与 CI |
| [docs/REPORTING.md](docs/REPORTING.md) | 客户端版本与机器上报体系 |
| [docs/PORTAL-AUTH.md](docs/PORTAL-AUTH.md) | 登录认证与 portal↔IDC 签名通道设计 |
| [docs/QR-LOGIN.md](docs/QR-LOGIN.md) | 扫码登录流程与各端入口 |
| [docs/PATCH-SERVICE.md](docs/PATCH-SERVICE.md) | 客户端补丁服务 `patchd` 设计 |
| [docs/SPECIAL-RESOURCES.md](docs/SPECIAL-RESOURCES.md) | 特殊资源、更新包上传与端口自动更新 |
| [docs/GAME-RESOURCE-FORMAT.md](docs/GAME-RESOURCE-FORMAT.md) | 游戏资源数据格式 |
| [docs/CASHIER-CONSOLE.md](docs/CASHIER-CONSOLE.md) | 收银台控制台 |
| [docs/MENU-FORMAT.md](docs/MENU-FORMAT.md) | 菜单/布局格式 |
| [docs/TRANSLATIONS.md](docs/TRANSLATIONS.md) / [docs/translations.json](docs/translations.json) | 程序名中英文对照 |
| [docs/ICONS.md](docs/ICONS.md) | 各端图标与主题色（`make icons` / `make icons-preview`） |
| [docs/SOFTWARE-INVENTORY.md](docs/SOFTWARE-INVENTORY.md) | 软件清单 |
| [CHANGELOG](CHANGELOG) | 整体版本变更记录（含 v0.2.0 重构原因） |
| [TODO.md](TODO.md) | 全项目统一待办 |

## 技术约定

- 服务端与客户端逻辑：**Go**（默认 SQLite 兜底，可切换 MySQL；无 Redis/MongoDB）。
- 界面：**Electron**（仅负责展示，不承载安全逻辑；主进程代理到本机守护服务的 HTTP 请求，令牌不进渲染进程）。
- 通信：端到端 HTTP/JSON；`portald` 的 `/status` 页面实时展示连接拓扑与连接计数。
- 资源编码：`<前缀>-<8 位可读字符>`（`GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`），跨模块透传。
- 无盘：PXE/iSCSI 与差分回写保留给独立驱动层（C++ / WDK）。

## 参与贡献

欢迎提交 Issue、参与 Discussions 或直接发起 Pull Request：

- [CONTRIBUTING.md](CONTRIBUTING.md)：开发环境、常用命令、提交规范与代码约定
- [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)：贡献者行为准则
- [SECURITY.md](SECURITY.md)：漏洞报告渠道与部署安全提示
- [HISTORY.md](HISTORY.md)：项目里程碑；[AUTHORS](AUTHORS) / [CONTRIBUTORS](CONTRIBUTORS)：作者与贡献者
- [LICENSE](LICENSE)：MIT License

## 风险与约束

- 关闭界面不能绕过计费：锁屏逻辑必须放在常驻 Go 服务 `guardiand` 中。
- 顾客机只连接 `portald`；后端程序变更对客户端保持透明。
- 身份核验必须在收银台完成；断网时不允许离线放行；公安身份核验具体监管接口为后续任务。
- 仅使用 MySQL 会限制多节点横向扩展；先从单店单节点起步。
- Linux / macOS 的 Electron 安装包需在对应系统本机打包（CI 的 `package` job 覆盖），Windows 正式代码签名证书与 macOS 公证尚未配置。
