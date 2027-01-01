# 三叶芽 · 软件分发与管控体系

> 拥抱新时代，做好软件，做好 AI。
>
> 由开源组织 [3ziye](https://github.com/3ziye) 发起并维护的开源软件分发与管控体系：面向连锁场馆、企业机房与个人多设备，以集中分发、分级管控与终端协同为核心，打造自主可控、开箱即用的软件交付与管控底座。

<p align="center">
  <img src="docs/images/banner.png" alt="三叶芽 · 软件分发与管控体系" width="420" />
</p>


[![CI](https://github.com/3ziye/3yy/actions/workflows/ci.yml/badge.svg)](https://github.com/3ziye/3yy/actions/workflows/ci.yml)
[![Release](https://github.com/3ziye/3yy/actions/workflows/release.yml/badge.svg)](https://github.com/3ziye/3yy/actions/workflows/release.yml)
[![Security](https://github.com/3ziye/3yy/actions/workflows/security.yml/badge.svg)](https://github.com/3ziye/3yy/actions/workflows/security.yml)
![Repo Size](https://img.shields.io/github/repo-size/3ziye/3yy?logo=github&label=Repo%20Size)
![License](https://img.shields.io/github/license/3ziye/3yy?logo=github&label=License)

![Stars](https://img.shields.io/github/stars/3ziye/3yy?logo=github&label=Stars)
![Forks](https://img.shields.io/github/forks/3ziye/3yy?logo=github&label=Forks)
![Contributors](https://img.shields.io/github/contributors/3ziye/3yy?logo=github&label=Contributors)
![Issues](https://img.shields.io/github/issues/3ziye/3yy?logo=github&label=Issues)
![Commit Activity](https://img.shields.io/github/commit-activity/m/3ziye/3yy?logo=github&label=Commits)
![Last Commit](https://img.shields.io/github/last-commit/3ziye/3yy?logo=github&label=Last%20Commit)
[![Discussions](https://img.shields.io/badge/Discussions-欢迎交流-4EA6EA?logo=github)](https://github.com/3ziye/3yy/discussions)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen)](https://github.com/3ziye/3yy/pulls)
[![Open Source Org](https://img.shields.io/badge/Open%20Source-3ziye-181717?logo=github)](https://github.com/3ziye)

[![It Works On My Machine](https://img.shields.io/badge/It%20Works%20On-My%20Machine-4EA6EA)](https://github.com/3ziye/3yy/actions)
[![Powered By](https://img.shields.io/badge/Powered%20By-Coffee-8A5A08?logo=buymeacoffee&logoColor=white)](https://github.com/3ziye/3yy)
[![Bug Free](https://img.shields.io/badge/99.9%25-Bug%20Free-brightgreen)](https://github.com/3ziye/3yy/issues)
[![Features](https://img.shields.io/badge/No%20Bugs-Just%20Features-orange)](https://github.com/3ziye/3yy/issues)
[![Status](https://img.shields.io/badge/Status-积极开发中-blue)](https://github.com/3ziye/3yy/commits)
[![Ctrl C](https://img.shields.io/badge/Tech-Ctrl%2BC%20%2F%20Ctrl%2BV-9C46C4)](https://github.com/3ziye/3yy/graphs/contributors)
[![Made With](https://img.shields.io/badge/Made%20With-%E2%9D%A4%EF%B8%8F%20and%20%E4%B8%89%E5%8F%B6%E8%8A%BD-red)](https://github.com/3ziye/3yy)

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

**三叶芽**是一套开源（MIT）的软件制作、分发与管控体系，由开源组织 [3ziye](https://github.com/3ziye) 发起并维护，仓库地址 [github.com/3ziye/3yy](https://github.com/3ziye/3yy)：面向连锁场馆、企业机房与个人多设备，以集中分发、分级管控与终端协同为核心，打造自主可控、开箱即用的软件交付与管控底座；覆盖 **中心机房、门店服务端、无盘、终端、收银台与移动端** 全链路。

### 愿景与开源理念

- **项目愿景**：让一次软件更新、一次母盘升级、一次门店策略调整，都像版本发布一样**确定、可控、可回滚、可审计**——总部一份内容下发全部门店，成百上千台机器一次编排、无感交付，结果实时回流。
- **开源共建**：完整源码、配置、测试与文档全部公开在 [3ziye 开源组织](https://github.com/3ziye)；从架构取舍（ADR）、接口契约（OpenAPI）到测试与发布全流程透明，任何组织或个人都可以自托管部署、二次开发与定制，无需绑定任何商业服务；欢迎 Issue、Discussions 与 Pull Request，欢迎更多开发者一起完善。
- **交付闭环**：系统按「**① 目标下发 → ② 自主编排 → ③ 执行交付 → ④ 结果回流**」运转——IDC 下发版本/补丁/指令 → 分组与门店策略、更新线路、无盘会话自动编排 → 终端静默更新、无盘挂载、指令执行 → 心跳、进度、报表与审计回流看板。后续可结合 AI 智能体能力进一步实现智能化的分发策略与运维（规划方向）。

### 批量制作与分发场景

三叶芽把传统行业软件「**客户端 / 服务端 / 移动端三端交付**」与「需求沟通 → 方案设计 → 研发实现 → 测试验收 → 部署上线 → 运维保障」六步交付流程的工程经验，落到「批量制作 + 批量分发 + 批量管控」场景，服务制造（车间节拍与批次追溯、上位机直连仪器、断网续传、与 MES/ERP 对齐）、仓储物流、工程巡检、零售连锁等行业的集中管控需求：

| 批量场景 | 三叶芽的落地能力 |
| --- | --- |
| **批量制作** | Windows 10/11 离线母盘构建与 OOBE 无人值守注入、Ubuntu Desktop 24.04 ISO autoinstall 无人值守安装、游戏整包/补丁 zip/更新包/菜单配置/桌面端签名更新包统一制作与校验（SHA-256 / Ed25519） |
| **批量分发** | IDC 一次发布 → 门店缓存（`resource-layer3d`）→ 顾客机（`c-patcher`）；4MB 分块断点续传、整包 SHA-256 校验、门店间 P2P 与 IDC 中继，跨网络门店同样高效同步 |
| **批量落地** | 无盘全店开机：ProxyDHCP/TFTP/iPXE + 内置 iSCSI target 与 HTTP 块协议；母盘只读共享 + 每机位差分回写 + 秒级还原；`c-diskless` 读缓存/写合并/断线重挂；`c-patcher` 静默补丁 |
| **批量管控** | 分组差异化（每组一份有序游戏列表 + 无盘镜像）、远程指令（锁屏/解锁/下机/广播/计费预警等）、计时计费与防逃单、服务端看板与连接拓扑、多店报表与操作审计、扫码登录 |

### 项目亮点

1. **批量分发的完整闭环**：从「制作 → 分发 → 落地 → 管控」一条链路打通，覆盖总部 IDC、门店服务端、无盘、顾客机、收银台与小程序，无需拼接多套独立系统。
2. **三级接力与 P2P 分发**：游戏与更新按「总部 IDC → 门店缓存 → 顾客机」逐级分发，4MB 分块断点续传、整包 SHA-256 校验；门店之间可直连 P2P，也可经 IDC 中继互传分块，跨网络门店同样省带宽。
3. **完整的自研无盘方案**：ProxyDHCP / TFTP / iPXE 引导、内置 iSCSI target（`3260`）与 HTTP 块协议、母盘只读共享 + 机位差分回写 + 秒级还原、挂载前机位授权与分组镜像绑定、`c-diskless` 引导代理与多机并发（详见「[无盘系统亮点](#无盘系统亮点)」）。
4. **母盘制作自动化与多机验证**：Windows 10/11 离线构建 + OOBE 自动登录；Ubuntu Desktop 24.04 autoinstall 自动登录；QEMU 界面版一键并发多机实测直达桌面；规划中的**镜像还原点**（v0.7.0）让母盘升级按版本快照创建、回滚与批量切换。
5. **断网可用的计费安全**：顾客机常驻守护程序独立计时与心跳上报，断网时仍按本机策略锁定到期机器；身份核验与收银操作集中在收银台，关闭界面不影响计费与防逃单。
6. **专业的收银与经营能力**：开卡充值、上下机、按时计费、会员钱包与等级、实名记录、订单/退款/押金、交接班与日报，配合呼叫网管与远程锁机，经营状态清晰可查。
7. **门店管理与实时看板**：客户机每 30 秒自动报到（机器名/IP/版本），门户中心 `/status` 实时连接拓扑，服务端看板汇总客户机、游戏分发、无盘与业务数据；指令经 SSE 即时推送执行并回写结果。
8. **分组差异化运营**：每台电脑归属一个分组，只看到本分组的游戏与无盘镜像；界面只负责展示，锁屏、计时、防逃单都在常驻守护程序中完成。
9. **绿色部署与三端交付**：Go 多模块 + Wails 桌面端 + 微信小程序；程序与同名 JSON 同目录，默认 SQLite 免部署、可切 MySQL；提供 Windows / Linux / macOS 与 amd64 / arm64 发布包、分端 NSIS 安装包、服务端多端安装器、IDC Docker 镜像与 Ansible 批量编排。
10. **安全与可审计**：机器级 HMAC 签名、Ed25519 签名桌面更新、收银端操作员分级、IDC 操作审计留痕、portal-ui 授权门禁与离线回退、本地文件路径穿越防护；配置单一事实源与版本一致性校验。
11. **开放、可验证的工程体系**：MIT 许可开源；Go 工作区多模块组织，OpenAPI 3.0 契约与 Go/JS SDK、Prometheus `/metrics` 与告警规则、单元测试/分端 e2e/全链路 e2e/性能基准、GitHub Actions 三平台自动发布；文档覆盖快速上手、部署、排障、ADR、运维手册与无盘实战。

### 适用场景与经营形态

| 经营形态 | 关注重点 | 三叶芽对应方案 |
| --- | --- | --- |
| **单店** | 更新快、开机稳、吧台少跑腿 | 单机轻量模式或门店全栈：`disklessd` + `resource-layer3d` + 计费收银 + 看板，一台服务器全搞定 |
| **连锁** | 总部统一版本、门店自治运营、报表横向对比 | IDC 一份内容下发全部门店（版本/更新包/补丁/授权），各门店独立计费、分组与无盘，IDC 汇总客户机版本与门店报表 |
| **区域加盟** | 权限分级、结算隔离、操作可审计 | 每家门店独立部署与密钥（`NETBAR_<模块>_URL` 支持把服务端、无盘、收银分离部署到不同机器），操作审计留痕，按店隔离数据与报表 |
| **企业机房 / 个人多设备** | 集中管控、少运维、轻部署 | 仅无盘 / 仅三层更新等轻量组合，默认 SQLite、绿色版单文件运行 |

### 架构图

```mermaid
flowchart TB
    subgraph HQ["🏢 总部 · IDC 中心机房（y-IDC，:21000）"]
        IDC["资源与版本库<br/>游戏整包 / 更新包 / 补丁 / 授权 / 门店 / 桌面更新 / 管理后台"]
    end

    subgraph STORE["🏪 门店服务端（y-server）"]
        PORTAL["portal-ui 门户中心 + 服务端看板（:22000）<br/>认证 · 扫码 · 上报 · 指令 · 业务汇总"]
        LAYER["resource-layer3d 三层更新（:22004）<br/>门店缓存 · 分块续传 · P2P / IDC 中继"]
        DISKLESS["disklessd 无盘服务（:22005）<br/>母盘 · 还原点 · 差分 · iSCSI · ProxyDHCP/TFTP"]
        PAY["cashierd 计费（:22001）<br/>费率 · 会员 · 实名 · 订单"]
        CM["clientmgrd 客户机管理（:22002）<br/>心跳 · 远程指令"]
        PLUGIN["plugind 补丁/营销（:22003）"]
    end

    STORAGE[("无盘存储<br/>母盘 images · 还原点 restorepoints<br/>机位差分 sessions")]

    subgraph FRONT["💳 收银台"]
        CASH["cashier 收银服务 + cashier-ui（:24000）"]
    end

    subgraph CLIENT["🖥️ 顾客机（y-client/nbclient）"]
        OS["顾客机系统<br/>Win10/11 · Ubuntu Desktop（无盘或本地盘）"]
        UI["c-ui 游戏菜单"]
        GUARD["c-guardian 守护（:23000）<br/>计时 · 锁屏 · 指令 · 上报"]
        PATCH["c-patcher 补丁（:23001）"]
        CD["c-diskless 引导代理（:23002）<br/>读缓存 · 写合并 · 自动重挂"]
    end

    WX["📱 微信小程序（扫码确认）"]

    IDC -->|"整包 manifest / 分块 / 更新包 / 补丁"| LAYER
    IDC <-->|"授权 / license / 客户机上报 / 补丁配置 / 报表"| PORTAL
    PORTAL --- PAY
    PORTAL --- CM
    PORTAL --- LAYER
    PORTAL --- DISKLESS
    PORTAL --- PLUGIN
    DISKLESS --- STORAGE
    CASH <-->|"上下机 / 结账 / 会员 / 实名"| PAY
    CM <-->|"心跳 / 远程指令（SSE）"| GUARD
    UI <-->|"本机 API"| GUARD
    UI -->|"bootstrap / 扫码登录 / 事件"| PORTAL
    GUARD -->|"上报 / 指令结果"| PORTAL
    GUARD --> PATCH
    UI --> PATCH
    PATCH -->|"补丁配置 / 下载"| PORTAL
    CD <-->|"HTTP 块协议（读块 / 写差分 / 还原）"| DISKLESS
    CD -->|"本机 iSCSI 虚拟盘"| OS
    UI --- OS
    GUARD --- OS
    PATCH --- OS
    DISKLESS -.->|"PXE/iPXE 引导 + iSCSI sanboot"| OS
    WX -.->|"扫码确认"| PORTAL
```

### 架构说明

整套系统的主线是：**总部管货、门店管家、无盘托底、终端干活、收银管钱、小程序管确认**。

**① 总部层｜IDC 中心机房（`y-IDC`）**
游戏与版本、更新包、补丁、桌面端签名更新清单、门店授权与经营报表统一在这里管理；连锁品牌一份内容多处下发，门店不必四处找资源；管理后台内嵌于程序，支持 Docker Compose 一键部署与多架构镜像。

**② 门店服务层｜`y-server`（每店一套，各服务可分离部署到独立机器）**

- `portal-ui` 门户中心 + 服务端看板：认证与扫码登录、机器上报汇总、远程指令、补丁/更新代理、`/api/overview` 业务汇总、连接拓扑与离线 manifest 回退；各业务端点地址均可用 `NETBAR_<模块>_URL` 覆盖。
- `resource-layer3d` 三层更新：从 IDC 拉取整包 manifest，分块断点续传 + 整包 SHA-256 校验，优先门店间 P2P（直连或 IDC 中继），缓存并解压到本店游戏目录。
- `disklessd` 无盘服务：母盘只读共享、还原点（规划中）、每机位差分、秒级还原、挂载前授权，内置 iSCSI target 与 ProxyDHCP/TFTP/HTTP 引导脚本。
- `cashierd` 计费收银、`clientmgrd` 客户机管理、`plugind` 补丁/营销：各自独立进程与存储（默认 SQLite，可切 MySQL）。

**③ 无盘层**

- 引导链：顾客机 PXE/iPXE → ProxyDHCP（`67`）/ TFTP（`69`）→ HTTP `/boot/script` 返回 `#!ipxe` 脚本 → `sanboot iscsi:<server>:3260:<IQN>` → disklessd 按机位解析会话（挂载前经 `portal-ui /api/diskless/auth` 校验授权并按分组选镜像）→ 母盘只读 + 机位差分。
- 引导代理 `c-diskless`：本地 LRU 读缓存、待写块合并回写、会话失效自动重挂并保留待写块、本机 iSCSI 虚拟盘；QEMU 的 NBD 适配同样走真实 iSCSI 协议。
- 母盘、还原点、会话差分全部落在 `data/` 目录，无数据库依赖；秒级还原只清机位差分，母盘零污染。

**④ 终端层｜顾客机四件套**

- `c-guardian` 守护：本机会话/计时/锁屏、防逃单、远程指令（锁屏/解锁/下机/广播/计费预警）、事件队列与看门狗；断网仍能计时锁屏。
- `c-ui` 游戏菜单：只负责展示，令牌不暴露给界面；按分组拉取 `/api/bootstrap` 展示游戏，支持扫码登录、皮肤与多语言。
- `c-patcher` 补丁：经 portal-ui 拉取补丁配置，同网段 P2P 优先，校验后解压到 `applied/<patchID>/` 并上报结果。
- 上报链路：c-guardian 每 30 秒上报机器与版本 → portal-ui → clientmgrd → IDC 客户机列表。

**⑤ 收银台与移动端**

- 收银台 `cashier`（内嵌收银台网页）/ `cashier-ui`（Wails 窗口）直连 `cashierd`（不经 portal-ui），完成开卡充值、上下机、计费结算、会员与实名、订单/押金/交接班；远程锁机与呼叫通过指令和事件联动。
- 移动端 `y-mobile`（Taro 4 多端：微信小程序 / H5）：扫码登录时在手机端确认，经 portal-ui 票据通道完成上机。

**数据与交付闭环**（① 目标下发 → ② 自主编排 → ③ 执行交付 → ④ 结果回流）：

1. **目标下发**：总部在 IDC 发布游戏整包、更新包、补丁、镜像与门店授权，或由门户中心下达远程指令。
2. **自主编排**：门店按分组与授权决定每台机器能拿到什么（每组一份游戏列表 + 无盘镜像）；`resource-layer3d` 按「门店 P2P → IDC 中继 → IDC Range」择优取块；`disklessd` 按机位授权决定挂载的镜像。
3. **执行交付**：分块下载与校验、补丁静默应用、无盘机位挂载与秒级还原、收银/锁屏/广播等指令执行。
4. **结果回流**：心跳、同步进度、指令回执、计费与事件、客户机版本回流到门户中心看板与 IDC 报表，形成运营与审计依据并持续优化。

### 目录一览

| 位置 | 放的是什么 |
| --- | --- |
| `y-IDC` | 总部大仓：游戏资源、更新与授权的管理后台 |
| `y-server` | 门店服务端：门户中心与看板，以及计费、客户机管理、无盘、游戏同步、营销等业务 |
| `y-client` | 顾客机与收银台：顾客机游戏菜单、守护程序、补丁通道，收银台程序与界面 |
| `common` | 各端公用的基础代码（按语言分目录） |
| `y-mobile` | 移动端工程：Taro 4 多端源码（微信小程序 / H5，扫码登录手机确认） |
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

### 无盘系统亮点

- **一条龙自研启动链路**：ProxyDHCP（`67`）+ TFTP（`69`）+ iPXE 引导脚本 + 内置 iSCSI target（`3260`）+ HTTP 分块协议，一个 `disklessd` 即可带起全店机位，不依赖第三方无盘软件。
- **母盘只读、每机差分、秒级还原**：4MB 分块按需读取，每台机位独立差分回写，母盘零污染；重启或一键还原只需清空该机位差分，秒级回到干净状态；同镜像多机并发读写互不干扰。
- **授权可控、分组可配**：挂载会话前经 portal-ui 校验机位授权，并按分组绑定镜像（支持 `镜像@还原点`）；未授权或严格模式下直接拒绝接入。
- **引导代理 `c-diskless`**：本机 LRU 读缓存、待写块合并回写、会话失效自动重挂并保留待写块、优雅退出刷盘，兼容 iSCSI / NBD 发起端。
- **母盘制作自动化**：Windows 10/11 离线构建与 OOBE 无人值守注入自动登录、Ubuntu Desktop 24.04 官方 ISO autoinstall 无人值守安装并自动登录；QEMU 界面版一键并发多机验证（win10/win11/Ubuntu 桌面实测直达桌面）。
- **镜像还原点（v0.7.0 规划）**：镜像的分块链式不可变版本快照，只保存变更块（改配置几十 MB、装软件按实际写入量）；portal-ui 选择维护机位 → 新增还原点 → 设为当前/应用到分组机位并批量重启 → 任意回滚；旧会话固定在原版本不受影响，IDC 补丁应用到维护机位后即可沉淀为新还原点。

---

## 安装

推荐从 [GitHub Releases](https://github.com/3ziye/3yy/releases) 下载对应平台与系统的发布包，解压即可运行，无需安装额外环境；IDC 中心机房也支持通过 GitHub Packages 镜像配合 `docker compose up -d` 一键启动，挂载存储并保留监听端口（见 **[docker/README.md](docker/README.md)**）。**只想 5 分钟在本机跑通？** 先看 **[docs/QUICKSTART.md](docs/QUICKSTART.md)**；**不知道哪台机器该下哪个包、改什么配置、按什么顺序装？** 先看 **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)**（按 IDC / 门店服务器 / 收银机 / 顾客机 / 小程序角色列出下载附件、配置项与安装顺序）。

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

默认开箱即用，无需额外数据库服务；需要集中部署时可在配置中切换数据库。版本源为各工程根目录 `VERSION`（`bash scripts/version.sh` 查看，`bash scripts/set-version.sh <x.y.z>` 批量修改）；各 Go 程序的版本资源与版权信息在各自工程 `rc/info.json` 中维护。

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
| [docs/DISKLESS-UBUNTU-DESKTOP.md](docs/DISKLESS-UBUNTU-DESKTOP.md) | Ubuntu Desktop 24.04 无盘母盘制作（官方 Desktop ISO + QEMU autoinstall 无人值守安装、自动登录） |
| [docs/DISKLESS-VM-TEST.md](docs/DISKLESS-VM-TEST.md) | 无盘虚拟机测试（QEMU 启动无盘系统、探针/真实母盘/PXE 操作与排查） |
| [docs/DISKLESS-RESTORE-POINT.md](docs/DISKLESS-RESTORE-POINT.md) | 镜像还原点方案设计（母盘分块链式版本快照、portal-ui 操作、c-ui 维护模式、批量切换与回滚） |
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

- **GitHub Discussions**：[创意讨论](https://github.com/3ziye/3yy/discussions/categories/ideas) / [问答](https://github.com/3ziye/3yy/discussions/categories/q-a)，适合交流想法与部署问题。
- **Issues**：[提交 Bug](https://github.com/3ziye/3yy/issues/new/choose)、[功能需求](https://github.com/3ziye/3yy/issues/new?template=feature_request.md) 或 [文档问题](https://github.com/3ziye/3yy/issues/new?template=documentation.md)；提交前请先搜索已有议题。
- **邮件**：开发与合作 `team@3ziye.com`；安全漏洞请使用 `security@3ziye.com`（详见 [SECURITY.md](SECURITY.md)）。
- 社区行为请遵循 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

---

## 贡献者

三叶芽由开源组织 [3ziye](https://github.com/3ziye) 发起并维护，欢迎更多开发者参与。

- [AUTHORS](AUTHORS)：版权所有者与维护者说明
- [CONTRIBUTORS](CONTRIBUTORS)：贡献者名单
- [CONTRIBUTING.md](CONTRIBUTING.md)：参与方式与开发约定

---

## 许可

本项目采用 [MIT License](LICENSE) 开源，版权归 3ziye 及贡献者所有；产品名称为**三叶芽**，由开源组织 [3ziye](https://github.com/3ziye) 维护。
