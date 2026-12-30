# 三叶芽 · 软件分发与管控体系

> 面向连锁场馆、企业机房与个人多设备，以集中分发、分级管控与终端协同为核心，打造自主可控、开箱即用的软件交付与管控底座。

<p align="center">
  <img src="docs/images/banner.png" alt="三叶芽 · 软件分发与管控体系" width="420" />
</p>


[![CI](https://github.com/3ziye/3ygf-netbar/actions/workflows/ci.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/ci.yml)
[![Release](https://github.com/3ziye/3ygf-netbar/actions/workflows/release.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/release.yml)
[![Security](https://github.com/3ziye/3ygf-netbar/actions/workflows/security.yml/badge.svg)](https://github.com/3ziye/3ygf-netbar/actions/workflows/security.yml)
![Repo Size](https://img.shields.io/github/repo-size/3ziye/3ygf-netbar?logo=github&label=Repo%20Size)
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

[![OpenAPI](https://img.shields.io/badge/API-OpenAPI%203.0-85EA2D?logo=openapiinitiative&logoColor=black)](docs/openapi/netbar.json)
[![Metrics](https://img.shields.io/badge/Metrics-Prometheus-E6522C?logo=prometheus&logoColor=white)](docs/OBSERVABILITY.md)
[![Realtime](https://img.shields.io/badge/Realtime-SSE-4EA6EA)](docs/OBSERVABILITY.md)
[![Signed Updates](https://img.shields.io/badge/Updates-Ed25519%20Signed-9C46C4)](docs/DESKTOP-UPDATE.md)
[![Installer](https://img.shields.io/badge/Windows-NSIS%20Installer-0078D6?logo=windows&logoColor=white)](docs/RELEASE_PACKAGING.md)
[![Docker](https://img.shields.io/badge/Docker-GHCR-2496ED?logo=docker&logoColor=white)](docker/README.md)
[![Ansible](https://img.shields.io/badge/Deploy-Ansible-EE0000?logo=ansible&logoColor=white)](deploy/ansible/)
[![Database](https://img.shields.io/badge/Database-SQLite%20%7C%20MySQL-003B57?logo=sqlite&logoColor=white)](docs/RUNBOOK.md)

---

## 简介

**三叶芽**（三叶工坊软件套件）是一套通用的软件分发与管控体系，覆盖 **中心机房、服务端、终端与收银台** 全链路；既服务网咖、网吧与电竞场馆的连锁运营，也适用于个人多设备与小型机房的集中管理。

### 项目优点

1. **全链路一体化**：覆盖总部 IDC、门店服务端、顾客机、收银台与微信小程序，资源、授权、计费、分发、无盘与经营看板在同一体系内协同运转，无需拼接多套独立系统。
2. **三级接力与 P2P 分发**：游戏与更新按「总部 → 门店 → 顾客机」逐级分发，支持断点续传与门店间 P2P（含 IDC 中继），跨网络门店亦可高效同步，显著降低总部带宽压力。
3. **断网可用的计费安全**：顾客机常驻守护程序独立计时与心跳上报，网络中断时仍按本机策略锁定到期机器；身份核验与收银操作集中在收银台完成，关闭界面不会影响计费与防逃单。
4. **开箱即用的绿色部署**：程序与同名 JSON 配置同目录，默认 SQLite 免部署数据库服务，可按需切换 MySQL；提供 Windows / Linux / macOS 原生组件归档、桌面安装包与 SHA-256 校验清单。
5. **清晰统一的端口体系**：按端分段规划默认端口（`21` IDC、`22` 门店服务端、`23` 顾客机、`24` 收银端），标准协议端口保持不变，测试与调试端口独立隔离，降低部署冲突并便于网络策略配置。
6. **完整的无盘解决方案**：集成 ProxyDHCP / TFTP / iPXE 引导、iSCSI 与 HTTP 块协议、机位差分盘与秒级还原，配套母盘制作及 QEMU 虚拟机回归测试能力。
7. **专业的收银与经营能力**：覆盖开卡充值、上下机、结算减免与挂账、退款、押金、交接班与日报，配合呼叫网管与实时连接拓扑，门店经营状态清晰可查。
8. **一致的多端界面体验**：IDC 管理后台、服务端看板、顾客机游戏菜单与收银台采用统一品牌视觉与主题，桌面端基于系统 WebView 构建，轻量且跨端一致。
9. **开放透明的工程体系**：MIT 许可开源，Go 工作区多模块组织，配套单元测试、分端与全链路端到端测试、性能基准及三平台自动化发布流程，便于审计、定制与持续演进。

### 架构图

```mermaid
flowchart LR
    IDC["🏢 IDC 中心机房（总部）<br/>所有游戏、更新与授权的大仓库"]
    SERVER["🏪 门店服务端（店里的总管家）"]
    CLIENT["🖥️ 顾客机<br/>顾客用的电脑，开机即游戏菜单"]
    CASHIER["💰 收银台<br/>前台开卡、充值、结账"]
    DISKLESS["💿 无盘系统<br/>一台母盘带全店电脑"]
    WX["📱 微信小程序<br/>扫码登录时手机确认"]

    IDC -->|"游戏与更新统一下发"| SERVER
    SERVER --> CLIENT
    SERVER --> CASHIER
    SERVER --- DISKLESS
    WX -.->|扫码确认| SERVER
```

### 架构说明

整套软件就一层关系：**总部管货、门店管家、终端干活**。

- **IDC 中心机房（总部大仓）**：所有游戏、补丁、授权都放在这里统一管理。连锁品牌有多少家门店，都由总部一份内容、多处下发，门店不用自己四处找游戏资源。
- **门店服务端（店里的总管家）**：每家店装一套，是整个店的中枢——把总部的游戏分发到每台电脑、记录谁在上机、上了多久、该收多少钱、机器是否在线，全由它打理。店长打开「服务端看板」，全店经营情况一眼看清。
- **顾客机（顾客用的电脑）**：开机直接进入游戏菜单，点开即玩。电脑里有一个常驻的「守护程序」，就算顾客拔了网线，上机时间照常记录、到期照常锁屏，防止逃单。
- **收银台（前台）**：办卡、充值、结账、给顾客上下机、处理「呼叫网管」的求助，都在前台这台电脑上完成。
- **微信小程序**：顾客扫码登录时，用手机确认是本人在操作。

游戏更新走「三级接力」：**总部 → 门店 → 顾客机**。门店先从总部拿一份存好，店里的电脑之间再互相分享，同一款游戏不必每台机器都从总部重新下载——省带宽、更新快。

### 目录一览

| 位置 | 放的是什么 |
| --- | --- |
| `y-IDC` | 总部大仓：游戏资源、更新与授权的管理后台 |
| `y-server` | 门店服务端：门户中心与看板，以及计费、客户机管理、无盘、游戏同步、营销等业务 |
| `y-client` | 顾客机与收银台：顾客机游戏菜单、守护程序、补丁通道，收银台程序与界面 |
| `common` | 各端公用的基础代码（按语言分目录） |
| `y-wxapp` | 微信小程序（扫码登录手机确认） |
| `tools` | 辅助工具：资源爬虫、图标生成、README 截图、测试数据模拟等 |

每个程序与目录的详细对照、模块划分与技术约定见 **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**。

### 界面截图

| 顾客机游戏菜单 | 服务端看板（业务汇总） |
| --- | --- |
| ![客户端游戏菜单](docs/images/client-menu.jpg) | ![服务端看板](docs/images/server-dashboard.jpg) |
| **IDC 管理后台 · 总览** | **IDC · 网吧服务端 / 客户机版本** |
| ![IDC 总览](docs/images/idc-overview.jpg) | ![IDC 网吧服务端](docs/images/idc-servers.jpg) |
| **收银台** | **服务端看板 · 客户机列表** |
| ![收银台](docs/images/cashier.jpg) | ![客户机列表](docs/images/server-clients.jpg) |
| **IDC · 游戏与菜单** | **门户中心连接拓扑** |
| ![IDC 游戏与菜单](docs/images/idc-games.jpg) | ![门户中心连接状态](docs/images/portal-status.jpg) |

**服务端连接拓扑**（门户中心实时视图，动画循环）：

![服务端连接拓扑](docs/images/portal-topology.gif)

（截图由本机实际运行界面采集，连接拓扑动画由服务端看板主动导出；重新生成方式见 [tools/uisnap/README.md](tools/uisnap/README.md)。）

### 核心机制

- **每台电脑都自动「报到」**：顾客机上的守护程序每 30 秒向店里报一次到（机器名、IP、软件版本），前台与总部后台随时能看到每台机器是否在线、装的什么版本。
- **游戏更新三级接力**：总部 → 门店 → 顾客机逐级分发；门店先存一份，店里的电脑之间再互相分享，同一款游戏不必每台机器都重新下载——断点续传、又快又省带宽。
- **按分组开机**：每台电脑归入一个分组，开机只看到本分组允许的游戏；每个分组还可以配自己的无盘镜像。
- **界面只管显示，安全在后台**：顾客机的锁屏、计时、防逃单都在常驻后台程序里完成，界面关掉也不影响计费。

模块划分、上报链路、资源编码等技术细节见 **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**。

---

## 安装

推荐从 [GitHub Releases](https://github.com/3ziye/3ygf-netbar/releases) 下载对应平台与系统的发布包，解压即可运行，无需安装额外环境；IDC 中心机房也支持通过 GitHub Packages 镜像配合 `docker compose up -d` 一键启动，挂载存储并保留监听端口（见 **[docker/README.md](docker/README.md)**）。**只想 5 分钟在本机跑通？** 先看 **[docs/QUICKSTART.md](docs/QUICKSTART.md)**；**不知道哪台机器该下哪个包、改什么配置、按什么顺序装？** 先看 **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)**（按 IDC / 门店服务器 / 收银机 / 顾客机 / 小程序角色列出下载附件、配置项与安装顺序）。

每个发布目录都是绿色版：程序与同名配置文件放在同一目录，按需部署到总部机房、门店服务器、顾客机与收银机。Linux 桌面界面只带程序本身，目标机需自行安装配套桌面运行库（见 [docs/PACKAGING.md](docs/PACKAGING.md)）。

想从源码构建，请见 [CONTRIBUTING.md](CONTRIBUTING.md) 中的开发环境与技术文档索引。

### 单机轻量模式（重点）

个人多设备与小型机房按用途只启动所需程序；以下两种模式附有目的、下载包清单与可执行分步操作：

- **仅使用无盘**：`disklessd`（可选 `c-diskless`），PXE/iPXE + iSCSI 启动，母盘只读共享、每机位差分回写与秒级还原，不依赖 IDC、门户或收银。见 [docs/LITE-MODE.md §1](docs/LITE-MODE.md#1-仅使用无盘)。
- **仅使用三层更新**：`y-IDC` + `resource-layer3d`，把 IDC 游戏整包按分块缓存到本机，支持断点续传、SHA-256 校验与 P2P 分发，不需要门户、无盘或收银。见 [docs/LITE-MODE.md §2](docs/LITE-MODE.md#2-仅使用三层更新)。

---

## 快速开始

按部署角色分别启动对应目录中的程序：

1. **总部机房**：启动 `y-IDC/y-IDC`，打开管理后台 `http://127.0.0.1:21000/`（默认账号 `admin / admin123`），录入游戏资源、门店授权并发布更新包。
2. **门店服务器**：启动 `y-server` 下的 `cashierd`、`clientmgrd`、`plugind`、`resource-layer3d`、`disklessd` 与 `portal-ui`；打开门户中心 `http://127.0.0.1:22000/status` 可查看实时连接拓扑。
3. **顾客机**：启动 `y-client/nbclient` 下的 `c-guardian`、`c-patcher` 与 `c-ui`，开机即可进入游戏菜单；无盘环境先启动 `c-diskless` 无盘引导代理（见 `docs/DISKLESS-CONFIG.md`）。
4. **收银机**：启动 `y-client/cashier/cashier`（内嵌收银台网页），也可搭配 `y-client/cashier/ui` 的收银台窗口。

本机一键启动整套链路与停止方式、端口清单、配置项说明见 **[docs/RUNNING.md](docs/RUNNING.md)**。

---

## 如何配置

所有程序只认 JSON 配置文件：默认读取程序同目录同名的 `.json`，也可通过 `-config <路径>` 指定。**程序名、所在目录名与配置文件名三者一致**（仅后缀不同）：

| 程序 / 配置文件 | 部署位置 | 主要用途 |
| --- | --- | --- |
| `y-IDC` / `y-IDC.json` | 总部机房 | 监听地址、管理员账号、门店密钥、数据与演示设置 |
| `portal-ui` / `portal-ui.json` | 门店服务器 | 门户中心与看板：上游总部、各业务模块地址、授权与上报间隔 |
| `cashierd` / `cashierd.json` | 门店服务器 | 计费收银服务：费率、会话、会员与实名记录 |
| `clientmgrd` / `clientmgrd.json` | 门店服务器 | 客户机列表、心跳与远程指令 |
| `plugind` / `plugind.json` | 门店服务器 | 补丁配置代理、广告位与营销汇总 |
| `resource-layer3d` / `resource-layer3d.json` | 游戏同步服务器 | 游戏软件同步、分块大小与节点认证 |
| `disklessd` / `disklessd.json` | 无盘服务器 | 无盘镜像目录、机位授权、iSCSI target、PXE/iPXE 引导 |
| `c-guardian` / `c-guardian.json` | 顾客机 | 守护服务、会话与看门狗 |
| `c-patcher` / `c-patcher.json` | 顾客机 | 补丁下载与节点共享 |
| `c-diskless` / `c-diskless.json` | 顾客机 | 无盘引导代理（挂载/缓存/写合并回写/本机 iSCSI 虚拟盘） |
| `c-ui` / `c-ui.json` | 顾客机 | 游戏菜单界面的连接地址 |
| `cashier` / `cashier.json` | 收银机 | 收银端端口与上游服务端地址 |
| `cashier-ui` / `cashier-ui.json` | 收银机 | 收银台窗口的连接地址 |

默认开箱即用，无需额外数据库服务；需要集中部署时可在配置中切换数据库。版本源为各工程根目录 `VERSION`（当前统一 `0.5.0`），`bash scripts/version.sh` 查看/修改；各 Go 程序的版本资源与版权信息在各自工程 `rc/info.json` 中维护，`bash scripts/set-version.sh <x.y.z>` 可批量设置除工具外全部程序版本。

完整配置项、端口清单、鉴权与运行细节见 **[docs/RUNNING.md](docs/RUNNING.md)**；安全相关配置见 [SECURITY.md](SECURITY.md) 与 [docs/PORTAL-AUTH.md](docs/PORTAL-AUTH.md)。

---

## 如何贡献

欢迎提交 Issue、参与 Discussions 或直接发起 Pull Request：

1. 阅读 [CONTRIBUTING.md](CONTRIBUTING.md)：参与方式、提交规范与代码约定。
2. 从 [TODO.md](TODO.md) 挑选待实现事项，或先在 Discussions 讨论想法。
3. 提交前请完成端到端自检、分端测试与单元测试（具体命令见 [CONTRIBUTING.md](CONTRIBUTING.md)）。
4. 参与讨论与代码评审时请遵守 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

---

## 安全性

- 安全漏洞请**不要**公开提交，按 [SECURITY.md](SECURITY.md) 通过 GitHub 私有漏洞报告或 `security@3ziye.com` 私下反馈；我们会尽快确认、评估并发布修复公告。
- 默认管理员口令 `admin / admin123`、门店密钥与收银代理密钥必须在生产环境替换为强随机值；对外暴露 `portal-ui` / `y-IDC` 时启用 HTTPS 与严格鉴权模式。
- 身份核验必须在收银台完成，断网时不允许离线放行；关闭界面不能绕过计费，锁屏逻辑位于顾客机常驻守护程序 `c-guardian`；顾客机只连接门店服务端，不直连业务数据库。
- 自动化安全扫描与依赖审计情况见 [SECURITY.md](SECURITY.md)。

---

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 技术架构：模块划分、通信链路与技术约定 |
| [docs/QUICKSTART.md](docs/QUICKSTART.md) | 5 分钟快速上手：一键启动、健康验收与首次操作 |
| [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) | 故障排查手册：启动/鉴权/数据/无盘/更新/测试症状与处理 |
| [docs/PORT-MIGRATION.md](docs/PORT-MIGRATION.md) | v0.4→v0.5 端口迁移指南：旧→新映射、配置与防火墙升级步骤 |
| [docs/DEPLOYMENT-TOPOLOGIES.md](docs/DEPLOYMENT-TOPOLOGIES.md) | 示例部署拓扑：单机轻量、单门店、连锁多门店 P2P 与无盘门店 |
| [docs/LITE-MODE.md](docs/LITE-MODE.md) | 个人多设备单机轻量模式：按场景选择组件与配置 |
| [docs/DESKTOP-UPDATE.md](docs/DESKTOP-UPDATE.md) | 桌面端自动更新通道：Ed25519 清单签名、SHA-256 校验与发布流程 |
| [docs/ADR/README.md](docs/ADR/README.md) | 架构决策记录（ADR）：核心架构背景、决策与取舍 |
| [docs/RUNNING.md](docs/RUNNING.md) | 本机运行、配置、端口与各程序说明 |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | 按角色部署：从 Release 选包、部署到哪台机器、改哪些配置、安装顺序、升级与常见问题 |
| [docker/README.md](docker/README.md) | IDC 端 Docker 部署：GHCR 镜像、docker compose 启动、存储挂载、端口映射与升级 |
| [docs/PORTS.md](docs/PORTS.md) | 端口与监听地址总览：默认端口、配置键、调用关系、调试端口、测试/基准隔离端口与冲突提示 |
| [docs/CONFIG-SPEC.md](docs/CONFIG-SPEC.md) | 配置单一事实源：spec、JSON Schema、`--check-config` 与 `make check-config` 校验流程 |
| [docs/OBSERVABILITY.md](docs/OBSERVABILITY.md) | 可观测性与运维契约：结构化日志、请求 ID、审计、Prometheus `/metrics`、告警规则、健康检查契约与 `.env.example` |
| [docs/RUNBOOK.md](docs/RUNBOOK.md) | 升级与回滚手册：备份、Docker 卷/Windows 服务/SQLite/MySQL 升级回滚与故障排查 |
| [docs/OPENAPI.md](docs/OPENAPI.md) | REST API 契约、版本化与客户端 SDK：OpenAPI 3.0 规范、鉴权方案、Go/JS SDK 与契约校验 |
| [docs/PACKAGING.md](docs/PACKAGING.md) | 打包、产物结构、桌面界面打包与签名、跨平台与 CI（技术） |
| [docs/RELEASE_PACKAGING.md](docs/RELEASE_PACKAGING.md) | 发布打包规范（技术） |
| [docs/REPORTING.md](docs/REPORTING.md) | 客户端版本与机器上报体系 |
| [docs/PORTAL-AUTH.md](docs/PORTAL-AUTH.md) | 登录认证与门户中心↔IDC 签名通道设计（技术） |
| [docs/QR-LOGIN.md](docs/QR-LOGIN.md) | 扫码登录流程与各端入口 |
| [docs/PATCH-SERVICE.md](docs/PATCH-SERVICE.md) | 客户端补丁服务 `c-patcher` 设计（技术） |
| [docs/DISKLESS-CONFIG.md](docs/DISKLESS-CONFIG.md) | 无盘配置实践与平台支持 |
| [docs/DISKLESS-IMAGE.md](docs/DISKLESS-IMAGE.md) | 无盘母盘镜像制作流程（Windows/Ubuntu 24.04 母盘脚本、macOS 不支持说明） |
| [docs/DISKLESS-VM-TEST.md](docs/DISKLESS-VM-TEST.md) | 无盘虚拟机测试（QEMU 启动无盘系统、探针/真实母盘/PXE 操作与排查） |
| [docs/SPECIAL-RESOURCES.md](docs/SPECIAL-RESOURCES.md) | 特殊资源、更新包上传与服务端自动更新 |
| [docs/GAME-RESOURCE-FORMAT.md](docs/GAME-RESOURCE-FORMAT.md) | 游戏资源数据格式（含桌面游戏 `platform` 字段） |
| [docs/THREE-LAYER-P2P.md](docs/THREE-LAYER-P2P.md) | 三层更新与 IDC 中继 P2P 整体流程、图示、e2e 与实测记录 |
| [benchmarks/README.md](benchmarks/README.md) | 性能基准脚本与实测结果（无盘虚拟机加速、三层更新 P2P 分发） |
| [docs/CASHIER-CONSOLE.md](docs/CASHIER-CONSOLE.md) | 收银台控制台 |
| [docs/MENU-FORMAT.md](docs/MENU-FORMAT.md) | 菜单/布局格式 |
| [docs/TRANSLATIONS.md](docs/TRANSLATIONS.md) / [docs/translations.json](docs/translations.json) | 程序名中英文对照 |
| [docs/ICONS.md](docs/ICONS.md) | 各端图标与主题色 |
| [CHANGELOG](CHANGELOG) | 整体版本变更记录 |
| [ROADMAP.md](ROADMAP.md) | 公开 Roadmap / 里程碑与版本节奏 |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 贡献指南：提交规范、good-first-issue 与翻译协作流程 |
| [HISTORY.md](HISTORY.md) | 项目里程碑 |
| [TODO.md](TODO.md) | 全项目统一待办（按版本安排） |
| [DONE.md](DONE.md) | 完成事项清单（历史交付与已完成待办归档） |

---

## 部署与自动化

发布包按 Windows / Linux / macOS 与 x86 / ARM 提供，包含可直接运行的绿色版目录、分端安装包与可供总部下发的中立更新包。

- `dist/installers/<界面程序名>/`：顾客客户端 `c-ui`、收银台 `cashier-ui`、服务端看板 `portal-ui` 的分端安装包。
- `dist/packages/`：`y-IDC-<版本>.zip`、`y-client-<版本>.zip`、`y-server-<版本>.zip`，可上传总部后台「特殊资源 → 更新包」，由门户中心自动下发安装。
- `dist/` 根目录：规范化发布附件与 `SHA256SUMS.txt` 校验清单。

打包参数、跨平台矩阵、CI 工作流与代码签名等技术细节见 **[docs/PACKAGING.md](docs/PACKAGING.md)** 与 **[docs/RELEASE_PACKAGING.md](docs/RELEASE_PACKAGING.md)**。

---

## 交流

- **GitHub Discussions**：[创意讨论](https://github.com/3ziye/3ygf-netbar/discussions/categories/ideas) / [问答](https://github.com/3ziye/3ygf-netbar/discussions/categories/q-a)，适合交流想法与部署问题。
- **Issues**：[提交 Bug](https://github.com/3ziye/3ygf-netbar/issues/new/choose)、[功能需求](https://github.com/3ziye/3ygf-netbar/issues/new?template=feature_request.md) 或 [文档问题](https://github.com/3ziye/3ygf-netbar/issues/new?template=documentation.md)；提交前请先搜索已有议题。
- **邮件**：开发与合作 `team@3ziye.com`；安全漏洞请使用 `security@3ziye.com`（详见 [SECURITY.md](SECURITY.md)）。
- 社区行为请遵循 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

---

## 贡献者

三叶芽由 3ziye 发起并维护，欢迎更多开发者参与。

- [AUTHORS](AUTHORS)：版权所有者与维护者说明
- [CONTRIBUTORS](CONTRIBUTORS)：贡献者名单
- [CONTRIBUTING.md](CONTRIBUTING.md)：参与方式与开发约定

---

## 许可

本项目采用 [MIT License](LICENSE) 开源，版权归 3ziye 所有；产品名称为**三叶芽**（三叶工坊软件套件）。
