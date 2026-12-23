# 三叶芽

[![CI](https://github.com/3ziye/3ygf-netbar/actions/workflows/ci.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/ci.yml)
[![Release](https://github.com/3ziye/3ygf-netbar/actions/workflows/release.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/release.yml)
[![Deploy](https://github.com/3ziye/3ygf-netbar/actions/workflows/deploy.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/deploy.yml)
[![Security](https://github.com/3ziye/3ygf-netbar/actions/workflows/security.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/security.yml)
![Code Lines](https://tokei.rs/b1/github/3ziye/3ygf-netbar?category=code&label=Code%20Lines)
![Repo Size](https://img.shields.io/github/repo-size/3ziye/3ygf-netbar?logo=github&label=Repo%20Size)
![Top Language](https://img.shields.io/github/languages/top/3ziye/3ygf-netbar?logo=github&label=Top%20Language)
![Languages](https://img.shields.io/github/languages-count/3ziye/3ygf-netbar?logo=github&label=Languages)
![Latest Release](https://img.shields.io/github/v/release/3ziye/3ygf-netbar?label=Latest%20Release)
![License](https://img.shields.io/github/license/3ziye/3ygf-netbar?logo=github&label=License)

![Stars](https://img.shields.io/github/stars/3ziye/3ygf-netbar?logo=github&label=Stars)
![Forks](https://img.shields.io/github/forks/3ziye/3ygf-netbar?logo=github&label=Forks)
![Contributors](https://img.shields.io/github/contributors/3ziye/3ygf-netbar?logo=github&label=Contributors)
![Issues](https://img.shields.io/github/issues/3ziye/3ygf-netbar?logo=github&label=Issues)
![Commit Activity](https://img.shields.io/github/commit-activity/m/3ziye/3ygf-netbar?logo=github&label=Commits)
![Last Commit](https://img.shields.io/github/last-commit/3ziye/3ygf-netbar?logo=github&label=Last%20Commit)
[![Discussions](https://img.shields.io/badge/Discussions-欢迎交流-4EA6EA?logo=github)](https://github.com/3ziye/3ygf-netbar/discussions)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen)](https://github.com/3ziye/3ygf-netbar/pulls)

[![It Works On My Machine](https://img.shields.io/badge/It%20Works%20On-My%20Machine-4EA6EA)](https://github.com/3ziye/3ygf-netbar/actions)
[![Powered By](https://img.shields.io/badge/Powered%20By-Coffee-8A5A08?logo=buymeacoffee&logoColor=white)](https://github.com/3ziye/3ygf-netbar)
[![Bug Free](https://img.shields.io/badge/99.9%25-Bug%20Free-brightgreen)](https://github.com/3ziye/3ygf-netbar/issues)
[![Features](https://img.shields.io/badge/No%20Bugs-Just%20Features-orange)](https://github.com/3ziye/3ygf-netbar/issues)
[![Status](https://img.shields.io/badge/Status-积极开发中-blue)](https://github.com/3ziye/3ygf-netbar/commits)
[![Ctrl C](https://img.shields.io/badge/Tech-Ctrl%2BC%20%2F%20Ctrl%2BV-9C46C4)](https://github.com/3ziye/3ygf-netbar/graphs/contributors)
[![Made With](https://img.shields.io/badge/Made%20With-%E2%9D%A4%EF%B8%8F%20and%20%E4%B8%89%E5%8F%B6%E8%8A%BD-red)](https://github.com/3ziye/3ygf-netbar)

<p align="center">
  <img src="docs/images/banner.png" alt="三叶芽 · 三叶工坊软件套件" width="420" />
</p>


---

## 简介

**三叶芽**（三叶工坊软件套件）是面向网咖、网吧与电竞场馆的一体化软件套件，采用**三层更新架构**，覆盖 **IDC 中心机房、门店服务端、游戏软件同步、无盘服务、顾客机与收银台**全链路。

### 架构总览

```text
IDC(3zy-IDC)（资源中心/客户机/收银/无盘/营销）
     ▲
     └── portal 门户中心（汇总四块核心业务 /api/overview）──► portal-ui 服务端看板
          ├── y-server-cashier          计费收银服务端
          ├── y-server-clientmgr        客户机管理
          ├── y-server-diskless         无盘系统
          ├── y-server-resource-layer3  游戏软件同步（三层更新分发）
          ├── y-server-plugin           补丁与营销（独立，不参与四块汇总）
          ├── y-client-cashier          ◄── NetBarCashier 收银端客户端
          └── y-client-netbar-user      guardian / patcher / NetBarUI 顾客机
```

按部署位置分为四个部分：

- **IDC 上游服务**（`3zy-IDC`，唯一主程序 `3zy-IDC`）：Go 后端 + 内嵌的 Vite/React 管理后台（`3zy-IDC/web/dist`，编译进二进制），三层更新架构的第一层与中心机房；五大一级模块为**资源中心、客户机、收银、无盘、营销**，并保留授权、运营报表、远程运维与系统工具。
- **门店服务端**（`3zy-server`）：`portal` 门户中心作为枢纽，汇总 `y-server-cashier`（计费/会员钱包/实名记录）、`y-server-clientmgr`（客户机心跳与远程指令）、`y-server-diskless`（无盘）、`y-server-resource-layer3`（游戏软件同步）四块核心业务数据；`y-server-plugin`（补丁与营销）独立服务，不纳入门户四块汇总。Electron 看板独立为 `3zy-server/portal-ui`。
- **前台与终端**：`3zy-client/y-client-netbar-user`（顾客机：Electron 游戏菜单 `ui` + 守护服务 `guardian` + 补丁通道 `patcher`）、`3zy-client/y-client-cashier`（收银端 `y-client-cashier` + Electron 界面 `ui`）。
- **辅助端与工具**：微信小程序 `3zy-wxapp`（扫码登录手机确认）与 `tools/`（`idcspider` 爬虫、`icongen` 图标生成、`winres` Windows 版本资源生成）。

### 目录与模块

| 部分 | 目录 | 说明 |
| --- | --- | --- |
| IDC | `3zy-IDC` | 唯一 IDC 主程序 `3zy-IDC`（内嵌 `3zy-IDC/web` 管理后台） |
| 服务端 | `3zy-server/portal` | `portal`：门户中心、认证、扫码登录、自动更新、上报与 `/api/overview` 四块汇总 |
| 服务端界面 | `3zy-server/portal-ui` | 服务端 Electron 看板（主题切换、连接拓扑、四块业务汇总；最终打包对象） |
| 服务端 | `3zy-server/y-server-cashier` | `y-server-cashier`：上机/下机、按时计费、会员钱包、实名记录、收银 P0/P1 |
| 服务端 | `3zy-server/y-server-clientmgr` | `y-server-clientmgr`：客户机列表、心跳、远程指令 |
| 服务端 | `3zy-server/y-server-plugin` | `y-server-plugin`：补丁配置代理与网吧客户端广告位/营销汇总 |
| 公共 | `common/go` | 跨端公共 Go 包（SQLite/MySQL 打开逻辑等；后续可扩展 common/js 等其他语言） |
| 游戏软件同步 | `3zy-server/y-server-resource-layer3` | `y-server-resource-layer3`：三层更新下载、分块续传、节点 P2P |
| 无盘 | `3zy-server/y-server-diskless` | `y-server-diskless`：只读基础镜像共享、差分回写、还原、机位授权 |
| 顾客机 | `3zy-client/y-client-netbar-user/ui` | Electron 游戏菜单（锁屏、游戏列表、皮肤、多语言、扫码登录） |
| 顾客机 | `3zy-client/y-client-netbar-user/guardian` | `guardian`：本地 API、心跳、防逃单、远程指令、上报 |
| 顾客机 | `3zy-client/y-client-netbar-user/patcher` | `patcher`：定时下载补丁、zip 校验解压、P2P 共享 |
| 收银台 | `3zy-client/y-client-cashier` | `y-client-cashier`（内嵌收银台网页）与 `3zy-client/y-client-cashier/ui` Electron 界面 |
| 小程序 | `3zy-wxapp` | 微信小程序（扫码登录手机确认端） |
| 工具 | `tools/` | `idcspider` 爬虫、`icongen` 图标、`winres` 版本资源 |

每个程序自带 `go.mod`，全部由根目录 `go.work` 串联；输出程序名与工程目录名一致，便于在进程列表与发布目录中识别。`Makefile` 提供 `make build` / `make test` / `make package` / `make e2e`。

### 界面截图

| 顾客机游戏菜单 | 服务端看板（连接拓扑） |
| --- | --- |
| ![客户端游戏菜单](docs/images/client-menu.png) | ![服务端看板](docs/images/server-dashboard.png) |
| **IDC 管理后台 · 总览** | **IDC · 网吧服务端 / 客户机版本** |
| ![IDC 总览](docs/images/idc-overview.png) | ![IDC 网吧服务端](docs/images/idc-servers.png) |
| **收银台** | **服务端看板 · 客户机列表** |
| ![收银台](docs/images/cashier.png) | ![客户机列表](docs/images/server-clients.png) |
| **IDC · 游戏与菜单** | **portal 连接状态页** |
| ![IDC 游戏与菜单](docs/images/idc-games.png) | ![portal 连接状态](docs/images/portal-status.png) |

（截图取自本机 SQLite 模式运行的实际界面；图中版本号 1.1.0 为改为 0.1.0 统一版本前的旧截图。）

### 核心机制

- **上报体系**：客户机 `guardian` 启动时及每 30 秒向 `portal` 上报运行机器与客户端版本（`POST /api/agent/machine`）→ `portal` 附上来源 IP 转发到 `y-server-clientmgr` 心跳（`POST /api/machines/heartbeat`）→ `portal` 每 `report-interval`（默认 30 秒）向 IDC 上报客户机列表（`POST /api/server/machines`）。服务端看板与 IDC「网吧服务端 → 查看客户机」显示机器名 / IP / 客户端版本 / 状态 / 最后心跳。详见 [docs/REPORTING.md](docs/REPORTING.md)。
- **三层更新与游戏软件同步**：`tools/idcspider` 从 4399 与 17yoo.cn 抓取游戏资源到 `tools/spider/`，`./scripts/spider.sh crawl|import|sync`（默认 `sync`）抓取并导入 IDC（按 `code` 幂等）；`y-server-resource-layer3` 负责 IDC → 门店缓存 → 客户端补丁通道的三层分发、分块续传与 P2P 共享。资源格式与抓取用法见 [docs/GAME-RESOURCE-FORMAT.md](docs/GAME-RESOURCE-FORMAT.md)。
- **客户机分组**：每个分组拥有一个无盘系统镜像和有序游戏列表，每台机器最多属于一个分组；客户端 UI 通过 `/api/bootstrap?machine_id=...` 只拿到所属分组的游戏与镜像。
- **技术约定**：服务端与客户端逻辑为 **Go**（默认 SQLite 兜底，可切换 MySQL；无 Redis/MongoDB）；界面为 **Electron**（仅负责展示，不承载安全逻辑；主进程代理本机守护服务的 HTTP 请求，令牌不进渲染进程）；端到端 HTTP/JSON 通信，`portal` 的 `/status` 页面实时展示连接拓扑与连接计数；资源编码 `<前缀>-<8 位可读字符>`（`GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`）跨模块透传；无盘 PXE/iSCSI 与差分回写保留给独立驱动层（C++ / WDK）。

---

## 安装

### 前置条件

| 工具 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.26+（见 `go.work`） | 全部 14 个 Go 模块（固定 `CGO_ENABLED=0`，SQLite 为纯 Go 驱动） |
| Node.js / npm | 18+（建议 22） | IDC 管理后台与三个 Electron 界面 |
| Git Bash / PowerShell | — | Windows 下运行 `scripts/*.sh` 或 `scripts/start.ps1` |

### 获取源码并构建

```bash
git clone https://github.com/3ziye/3ygf-netbar.git
cd 3ygf-netbar

# 同步 Go 工作区依赖并构建全部模块
go work sync
bash scripts/start.sh        # 首次启动会自动构建缺失的 Go 二进制

# 如需重建 IDC 内嵌管理后台（修改 3zy-IDC/web 后）
cd 3zy-IDC/web && npm ci && npm run build && cd ../..
```

也可以从 [GitHub Releases](https://github.com/3ziye/3ygf-netbar/releases) 下载对应平台的绿色版目录或安装包，直接运行，无需本地编译。

---

## 快速开始

```bash
# 本机启动整套服务（开发模式）
bash scripts/start.sh          # Linux / macOS / Git Bash；Windows 可用 scripts/start.ps1

# 端到端自检（113 项检查）
bash scripts/e2e.sh

# 单元测试与分端测试
make test                      # 全部 Go 模块单元测试
bash tests/run-all.sh          # 15 个端点的分端测试

# 停止全部服务
bash scripts/stop.sh
```

启动后即可访问：

- IDC 管理后台：`http://127.0.0.1:19000/`，默认账号 `admin / admin123`（配置在 `idcd.json`）。
- 门户中心状态页：`http://127.0.0.1:19001/status`（连接拓扑与实时计数）。
- 顾客机守护服务：`http://127.0.0.1:19100/health`；收银端：`http://127.0.0.1:19300`。

---

## 如何配置

所有程序只认 JSON 配置文件：默认读取程序同目录对应的 JSON，或使用 `-config <路径>` 指定；输出程序名与工程目录名一致，但配置文件名保持沿用，例如：

| 程序 | 配置文件 | 主要用途 |
| --- | --- | --- |
| `3zy-IDC` | `idcd.json` | 监听地址、管理员账号、门店密钥、数据库与演示数据 |
| `portal` | `portald.json` | 上游 IDC、计费/客户机/无盘/游戏同步地址、授权与上报间隔 |
| `y-server-cashier` | `billingd.json` | 计费端口、SQLite/MySQL 连接串 |
| `y-server-clientmgr` | `clientmgrd.json` | 客户机管理端口与数据库 |
| `y-server-resource-layer3` | `layer3d.json` | 游戏软件同步、分块大小、节点与 IDC 认证 |
| `y-server-diskless` | `disklessd.json` | 无盘镜像目录、机位授权与严格鉴权 |
| `y-server-plugin` | `plugin.json` | 补丁配置代理、广告位与营销汇总 |
| `guardian` / `patcher` | `guardiand.json` / `patchd.json` | 顾客机守护、看门狗与补丁 P2P |
| `y-client-cashier` | `cashierd.json` | 收银端端口、门户地址与代理密钥 |
| Electron 界面 | `portaldgui.json` / `NetBarUI.json` / `CashierUI.json` | 各界面连接的上游地址 |

默认 SQLite、首次启动自动建库；把各配置中的 `dsn` 换成 MySQL 连接串即可切换数据库。版本源为各工程根目录 `VERSION`（当前统一 `0.2.0`），`bash scripts/version.sh` 查看/修改。

完整配置项、端口清单、鉴权与运行细节见 **[docs/RUNNING.md](docs/RUNNING.md)**；安全相关配置见 [SECURITY.md](SECURITY.md) 与 [docs/PORTAL-AUTH.md](docs/PORTAL-AUTH.md)。

---

## 如何贡献

欢迎提交 Issue、参与 Discussions 或直接发起 Pull Request：

1. 阅读 [CONTRIBUTING.md](CONTRIBUTING.md)：开发环境、常用命令、提交规范与代码约定。
2. 从 [TODO.md](TODO.md) 挑选待实现事项，或先在 Discussions 讨论想法。
3. 提交前至少运行 `bash scripts/e2e.sh`、`bash tests/run-all.sh` 与 `make test`；修改 `3zy-IDC/web` 后请重建 `3zy-IDC/web/dist`（CI 会校验一致性）。
4. 参与讨论与代码评审时请遵守 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

---

## 安全性

- 安全漏洞请**不要**公开提交，按 [SECURITY.md](SECURITY.md) 通过 GitHub 私有漏洞报告或 `security@3ziye.com` 私下反馈；我们会尽快确认、评估并发布修复公告。
- 默认管理员口令 `admin / admin123`、门店密钥与收银代理密钥必须在生产环境替换为强随机值；对外暴露 `portal` / `3zy-IDC` 时启用 HTTPS 与 `auth-mode=strict`。
- 身份核验必须在收银台完成，断网时不允许离线放行；关闭界面不能绕过计费，锁屏逻辑位于常驻 Go 服务 `guardian`；顾客机只连接 `portal`，不直连业务数据库。
- CI 通过 `security.yml` 运行 `govulncheck`、依赖变更审查与 npm 生产依赖审计。

---

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/RUNNING.md](docs/RUNNING.md) | 本机运行、配置、端口与各程序说明 |
| [docs/PACKAGING.md](docs/PACKAGING.md) | 打包、产物结构、Electron 打包与代码签名、跨平台与 CI |
| [docs/REPORTING.md](docs/REPORTING.md) | 客户端版本与机器上报体系 |
| [docs/PORTAL-AUTH.md](docs/PORTAL-AUTH.md) | 登录认证与 portal↔IDC 签名通道设计 |
| [docs/QR-LOGIN.md](docs/QR-LOGIN.md) | 扫码登录流程与各端入口 |
| [docs/PATCH-SERVICE.md](docs/PATCH-SERVICE.md) | 客户端补丁服务 `patcher` 设计 |
| [docs/SPECIAL-RESOURCES.md](docs/SPECIAL-RESOURCES.md) | 特殊资源、更新包上传与端口自动更新 |
| [docs/GAME-RESOURCE-FORMAT.md](docs/GAME-RESOURCE-FORMAT.md) | 游戏资源数据格式 |
| [docs/CASHIER-CONSOLE.md](docs/CASHIER-CONSOLE.md) | 收银台控制台 |
| [docs/MENU-FORMAT.md](docs/MENU-FORMAT.md) | 菜单/布局格式 |
| [docs/TRANSLATIONS.md](docs/TRANSLATIONS.md) / [docs/translations.json](docs/translations.json) | 程序名中英文对照 |
| [docs/ICONS.md](docs/ICONS.md) | 各端图标与主题色（`make icons` / `make icons-preview`） |
| [CHANGELOG](CHANGELOG) | 整体版本变更记录（含 v0.2.0 重构原因） |
| [HISTORY.md](HISTORY.md) | 项目里程碑 |
| [TODO.md](TODO.md) | 全项目统一待办 |

---

## 部署

### 打包发布（Windows / Linux / macOS · x86 / ARM）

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

每个大目录（`idc/`、`server/`、`layer3/`、`diskless/`、`client/`、`cashier/`）是可直接运行的绿色版目录：输出程序名与工程目录名一致的程序 + 同目录 JSON 配置 + Electron 界面便携产物（Windows `NetBarUI.exe` 等 / Linux `NetBarUI.AppImage` 等 / macOS `NetBarUI.zip` 等）。另有：

- `dist/installers/<端>/`：Windows NSIS `netbar-<端>-setup-<版本>.exe`（自动代码签名）、Linux `netbar-<端>-<版本>-<arch>.deb`、macOS `.dmg` 与 `.zip`；
- `dist/packages/netbar-{idc,server,layer3,diskless,client,cashier}-<版本>.zip`：按端整包的更新包，可直接上传 IDC 特殊资源 → 更新包，经 `portal` 自动下发到各端。

`dist/` 不入库。完整参数（`TARGET_OS` / `GOARCH` / `DIST_DIR` / `SKIP_WEB` / `SKIP_INSTALLERS` / `NETBAR_CERT_FILE`）与签名说明见 [docs/PACKAGING.md](docs/PACKAGING.md)。

### CI 与自动化（`.github/`）

| 工作流 | 触发 | 内容 |
| --- | --- | --- |
| [`ci.yml`](.github/workflows/ci.yml) | push `main`、PR、手动 | 持续集成总入口：调用 `test.yml` 与 `build.yml` |
| [`test.yml`](.github/workflows/test.yml) | 被 `ci.yml` 调用 / 手动 | shell 脚本语法检查、`make test` 全部 Go 模块单元测试、重建 `3zy-IDC/web/dist` 并校验与仓库内嵌前端一致 |
| [`build.yml`](.github/workflows/build.yml) | 被 `ci.yml` 调用 / 手动 | `cross` 矩阵 7 组（`windows/{amd64,386,arm64}`、`linux/{amd64,arm64}`、`darwin/{amd64,arm64}`，`SKIP_WEB=1 SKIP_INSTALLERS=1` 打包 Go 产物并上传 `netbar-<os>-<arch>-go`）；`package` 矩阵在 windows-latest / ubuntu-latest / macos-latest 原生打包完整产物（Go + Electron 便携/安装包 + 更新包 zip，artifact `netbar-<os>-<arch>`） |
| [`release.yml`](.github/workflows/release.yml) | 推送 `v*` 标签 / 手动 | 三平台原生打包并创建 GitHub Release，上传安装包、便携产物与按平台加后缀的更新包（`netbar-<target>-<version>-<os>-<arch>.zip`） |
| [`deploy.yml`](.github/workflows/deploy.yml) | Release 发布 / 手动 | 下载发布产物中对应平台的更新包，上传到 IDC「特殊资源 → 更新包」并触发 `/api/sync`（需 Secrets：`IDC_URL`、`IDC_ADMIN_USER`、`IDC_ADMIN_PASS`，环境 `production`） |
| [`security.yml`](.github/workflows/security.yml) | push `main`、PR、每周一、手动 | `govulncheck` 扫描全部 Go 模块、PR 依赖变更审查（dependency-review）、npm 生产依赖审计 |

其他平台配置：`.github/actions/setup-env`（Go 版本取自 `go.work` + Node 22 的复合 Action）、`.github/dependabot.yml`（gomod / npm / github-actions 每周更新）、`.github/CODEOWNERS`、`.github/ISSUE_TEMPLATE/`（Bug / 功能需求 / 文档问题模板）、`.github/DISCUSSION_TEMPLATE/`（创意 / 问答模板）、`.github/PULL_REQUEST_TEMPLATE.md`。

### 风险与约束

- 仅使用 MySQL 会限制多节点横向扩展；先从单店单节点起步。
- Linux / macOS 的 Electron 安装包需在对应系统本机打包（CI 的 `package` job 覆盖），Windows 正式代码签名证书与 macOS 公证尚未配置。
- 公安身份核验具体监管接口为后续任务。

---

## 交流

- **GitHub Discussions**：[创意讨论](https://github.com/3ziye/3ygf-netbar/discussions/categories/ideas) / [问答](https://github.com/3ziye/3ygf-netbar/discussions/categories/q-a)，适合交流想法与部署问题。
- **Issues**：[提交 Bug](https://github.com/3ziye/3ygf-netbar/issues/new/choose)、[功能需求](https://github.com/3ziye/3ygf-netbar/issues/new?template=feature_request.md) 或 [文档问题](https://github.com/3ziye/3ygf-netbar/issues/new?template=documentation.md)；提交前请先搜索已有议题。
- **邮件**：开发与合作 `team@3ziye.com`；安全漏洞请使用 `security@3ziye.com`（详见 [SECURITY.md](SECURITY.md)）。
- 社区行为请遵循 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

---

## 贡献者

三叶芽由 3ziye（杭州三子叶科技有限公司）发起并维护，欢迎更多开发者参与。

- [AUTHORS](AUTHORS)：版权所有者与维护者说明
- [CONTRIBUTORS](CONTRIBUTORS)：贡献者名单
- [CONTRIBUTING.md](CONTRIBUTING.md)：参与方式与开发约定

---

## 许可

本项目采用 [MIT License](LICENSE) 开源，版权归杭州三子叶科技有限公司所有；产品名称为**三叶芽**（三叶工坊软件套件）。
