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

**三叶芽**是一套开源（MIT）的软件分发与电脑管理工具，由开源组织 [3ziye](https://github.com/3ziye) 发起并维护，仓库地址 [github.com/3ziye/3yy](https://github.com/3ziye/3yy)。它主要面向**网吧 / 电竞馆等连锁门店、企业机房和个人多设备**：软件在总部更新一次，就能自动发到各门店和每台电脑；门店里的电脑还能统一开机、计费、锁屏、查看状态，不用一台台手动折腾。

**一句话理解**：把三叶芽想成一个「门店管家」——总部负责统一发软件；门店服务器负责把游戏送到每台电脑、让没装硬盘的电脑也能开机、记录每台机器是否在线；顾客机上的常驻程序负责计时、锁屏和接收远程指令；收银台负责开卡、充值、上下机与账目；顾客用手机扫码就能确认上机。覆盖 **总部机房、门店服务器、无盘（电脑不装硬盘，开机时从服务器读取系统）、顾客机、收银台和手机端** 整条链路。

### 愿景与开源理念

- **项目愿景**：让一次软件更新、一次系统盘升级、一次门店策略调整，都像发新版本一样**确定、可控、能回滚、有记录**——总部一份内容下发全部门店，成百上千台机器一次安排到位，结果实时汇总回来。
- **开源共建**：完整源码、配置、测试与文档全部公开在 [3ziye 开源组织](https://github.com/3ziye)；从设计取舍、接口约定到测试与发布流程全部透明，任何组织或个人都可以自己部署、二次开发与定制，无需绑定商业服务；欢迎 Issue、Discussions 与 Pull Request，欢迎更多开发者一起完善。
- **它怎么运转**：简单说就是四步——**① 总部下发**要更新的软件、补丁或指令 → **② 门店按规则决定**哪些分组、哪些机器该拿到什么 → **③ 机器执行**（自动更新、无盘开机、执行指令）→ **④ 结果回报**（在线状态、进度、报表与操作记录汇总到看板）。后续计划结合 AI 能力，让分发策略和日常运维更智能（规划方向）。

### 解决什么痛点

| 常见痛点 | 三叶芽的做法 |
| --- | --- |
| **软件更新靠 U 盘拷、远程工具一台台操作**：版本对不齐、容易漏、断了要重来，门店越多越乱 | 总部上传一次，门店和顾客机自动接力下发；支持断点续传、下载后校验文件是否完整；门店之间还能互相传，跨网络也能同步 |
| **电脑多、装机杂，出问题靠人跑**：重装慢、缺环境，装完还要一台台重复设置 | 整店电脑可以「无盘」开机：系统放在服务器上统一维护，每台机器有自己的临时改动，重启就恢复干净；Windows 和 Ubuntu 系统盘都能自动装好 |
| **计费怕逃单、靠人工盯**：界面被关掉或断网就失效，账目和机位状态对不上 | 顾客机上有常驻程序负责计时和锁屏，关掉界面也不影响；断网时照常按本机规则计时。收银台统一管开卡、上下机、计费、会员、订单和交接班 |
| **机器和经营数据散落各处**：多少台在线、装的什么版本、谁在消费、哪里出问题，全靠问 | 顾客机定时自动上报，门店和总部看板能看到实时状态、版本、营业额和异常；下发指令后能看到每台机器的执行结果 |
| **部署和升级门槛高**：依赖一堆数据库和中间件，安装、升级、回滚都麻烦 | 程序免安装，解压就能运行，配置就是一个同名 JSON 文件；默认用自带数据库（SQLite），需要时再换 MySQL。也提供 Docker、Ansible、Windows 服务和各端安装包 |
| **出了事查不到是谁做的**：谁改了什么、哪台机器执行过指令说不清 | 关键通信带签名，防伪造防篡改；桌面更新包有签名；收银员分权限操作；总部和门店的操作都有记录可查 |
| **顾客和线下流程割裂**：上机、确认、查询都要到吧台排队 | 手机扫码就能确认上机，还能查余额、看上机状态、在线续费；微信小程序和网页版都能用 |

除了网吧/机房场景，「一次做好、批量发给很多台电脑、再统一管理」这套能力也能用在制造车间（记录每个工位做了什么、断网也能继续、和工厂管理系统对接）、仓储物流、工程巡检、零售连锁等需要集中管理大量设备的行业：

| 批量场景 | 三叶芽能做什么 |
| --- | --- |
| **批量制作** | 自动制作 Windows 10/11 和 Ubuntu Desktop 24.04 的无人值守安装盘；统一生成游戏包、补丁包、更新包和菜单配置，并附带校验值，防止文件损坏或被篡改 |
| **批量分发** | 总部发布一次 → 门店服务器缓存 → 各台电脑下载，三级接力；支持断点续传和完整性校验，门店之间可以互相分享，跨网络门店也能同步 |
| **批量落地** | 整店无盘开机，系统盘统一放在服务器上，每台机器的改动互不影响，重启即还原；顾客机自动打补丁、缓存常用数据，断线会自动重连 |
| **批量管控** | 可按分组给不同电脑安排不同的游戏和系统盘；远程锁屏 / 解锁 / 下机 / 广播 / 计费预警；统一计费并防止逃单；门店和总部看板、多店报表、操作记录、扫码登录 |

### 项目亮点

1. **从制作到管控一条龙**：制作、分发、开机、计费和管控都在一套系统里，不用拼几套软件；覆盖总部、门店、无盘、顾客机、收银台和手机端。
2. **省带宽的三级接力分发**：游戏和更新按「总部 → 门店 → 顾客机」逐级下发，下载中断可续传、下载后校验完整性；门店之间还能互相传文件，跨网络门店也照样省流量。
3. **自研无盘方案**：一台服务器带起全店电脑开机，系统盘只读共享，每台机器的改动单独保存，重启或一键还原几秒钟回到干净状态（详见「[无盘系统亮点](#无盘系统亮点)」）。
4. **系统盘自动制作并实测**：Windows 10/11 和 Ubuntu Desktop 24.04 都能无人值守装好系统并自动登录；还能用虚拟机同时多开几台，一键验证是否真的进到桌面；规划中的**系统盘还原点**（v0.7.0）可以把系统盘按版本存档、回滚和批量切换。
5. **断网也能计费防逃单**：顾客机常驻程序独立计时和上报，断网时仍按本机规则锁屏；身份核验和收银操作集中在收银台，关掉界面不影响计费。
6. **收银与经营**：开卡充值、上下机、按时计费、会员等级、实名登记、订单/退款/押金、交接班和日报，配合呼叫网管和远程锁机，经营情况一目了然。
7. **实时看板**：客户机每隔 30 秒自动报到（机器名、IP、版本），门店和总部能看到实时连接状态、分发进度、无盘状态和经营数据；远程指令实时下发并回传结果。
8. **分组管理**：每台电脑属于一个分组，只显示这个分组允许的游戏和系统盘；界面只负责展示，计时、锁屏、防逃单都在后台常驻程序里完成。
9. **部署简单、多端可用**：程序解压即用，配置写在同名 JSON 文件里；默认自带 SQLite 数据库，需要时换 MySQL；提供 Windows / Linux / macOS（x86 和 ARM）发布包、各端安装包、总部 Docker 一键部署、Ansible 批量安装（一次给多台机器装好），还有微信小程序和网页版手机端。
10. **安全可追溯**：关键数据带签名，防伪造防篡改；桌面更新包有签名校验；收银员操作分权限；总部操作留记录；门店后台有授权校验，并防止常见的非法路径访问；各处版本号保持一致。
11. **开放且可验证**：MIT 开源；接口有公开文档和 Go / JS 开发包；带监控指标、告警规则、单元测试、整体联调测试和性能基准；自动构建 Windows / Linux / macOS 发布包；文档覆盖上手指南、部署、排障和设计说明。

### 适用场景与经营形态

| 经营形态 | 关注重点 | 三叶芽对应方案 |
| --- | --- | --- |
| **单店** | 更新快、开机稳、吧台少跑腿 | 一台服务器装齐无盘、更新缓存、计费和看板；也可只挑需要的程序单独运行 |
| **连锁** | 总部统一版本、各店自己经营、报表能横向对比 | 总部下发一份内容到全部门店，各门店独立计费、分组和无盘；总部汇总各店机器版本和经营报表 |
| **区域加盟** | 权限分级、账目分开、操作有记录 | 每家门店独立部署和独立密钥，无盘、收银等服务可分开装到不同机器上；操作全程留记录，数据与报表按店隔离 |
| **企业机房 / 个人多设备** | 集中管理、少维护、装起来轻 | 可以只用无盘或只用更新缓存等轻量组合；自带数据库、程序免安装即可运行 |

### 架构图

```mermaid
flowchart TB
    subgraph HQ["🏢 总部机房（y-IDC，:21000）"]
        IDC["总部后台<br/>管理游戏、更新包、补丁、授权与门店数据"]
    end

    subgraph STORE["🏪 门店服务器（y-server）"]
        PORTAL["portal-ui 门店总控（:22000）<br/>登录扫码 · 数据汇总 · 远程指令 · 看板"]
        LAYER["resource-layer3d 更新缓存（:22004）<br/>拉取并缓存游戏 · 支持门店互传"]
        DISKLESS["disklessd 无盘服务（:22005）<br/>系统盘 · 每台机器的独立改动 · 无盘开机"]
        PAY["cashierd 计费（:22001）<br/>费率 · 会员 · 实名 · 订单"]
        CM["clientmgrd 客户机管理（:22002）<br/>在线状态 · 远程指令"]
        PLUGIN["plugind 补丁与营销（:22003）"]
    end

    STORAGE[("无盘存储<br/>系统盘 · 还原点 · 每台机器的临时改动")]

    subgraph FRONT["💳 收银台"]
        CASH["cashier 收银服务 + 窗口（:24000）"]
    end

    subgraph CLIENT["🖥️ 顾客机（y-client/nbclient）"]
        OS["顾客机系统<br/>Win10/11 · Ubuntu Desktop（无盘或本地盘）"]
        UI["c-ui 游戏菜单"]
        GUARD["c-guardian 常驻守护（:23000）<br/>计时 · 锁屏 · 指令 · 上报"]
        PATCH["c-patcher 补丁（:23001）"]
        CD["c-diskless 无盘引导（:23002）<br/>本机缓存 · 断线重连"]
    end

    WX["📱 手机端（微信小程序 / 网页版）"]

    IDC -->|"游戏、更新包与补丁"| LAYER
    IDC <-->|"授权、机器上报、报表"| PORTAL
    PORTAL --- PAY
    PORTAL --- CM
    PORTAL --- LAYER
    PORTAL --- DISKLESS
    PORTAL --- PLUGIN
    DISKLESS --- STORAGE
    CASH <-->|"上下机、结账、会员、实名"| PAY
    CM <-->|"在线状态、远程指令"| GUARD
    UI <-->|"本机接口"| GUARD
    UI -->|"菜单、扫码登录、事件"| PORTAL
    GUARD -->|"上报、指令结果"| PORTAL
    GUARD --> PATCH
    UI --> PATCH
    PATCH -->|"补丁配置、下载"| PORTAL
    CD <-->|"读写系统盘数据"| DISKLESS
    CD -->|"提供本机虚拟硬盘"| OS
    UI --- OS
    GUARD --- OS
    PATCH --- OS
    DISKLESS -.->|"网线启动电脑"| OS
    WX -.->|"扫码确认上机"| PORTAL
```

### 架构说明

整套系统的分工一句话概括：**总部管资源、门店管分发和机器、无盘负责开机、顾客机负责执行、收银台管钱、手机端管扫码确认**。

**① 总部｜总部机房（`y-IDC`）**
游戏与版本、更新包、补丁、桌面端更新包、门店授权和经营报表都在这里统一管理；连锁品牌在总部放一份内容就能发到各门店，不用四处找资源。管理后台就装在这个程序里，支持 Docker 一键部署。

**② 门店服务器｜`y-server`（每店一套，各程序可以分开装到不同机器）**

- `portal-ui` 门店总控 + 看板：负责登录与扫码、汇总机器上报、下发远程指令、转发补丁与更新，并展示经营数据和联网状态；连不上总部时可以用上次同步的数据顶一阵。各业务的地址都能在配置里改到别的机器。
- `resource-layer3d` 更新缓存：从总部拿到游戏清单，把游戏下载并校验后存在本店，优先向附近门店或总部取数据，再提供给本店电脑。
- `disklessd` 无盘服务：统一保存系统盘（母盘），给每台电脑单独的临时改动区，重启或还原就清空；同时负责让电脑从网络启动。
- `cashierd` 计费、`clientmgrd` 客户机管理、`plugind` 补丁与营销：各自独立运行、独立存数据（默认自带 SQLite，需要时换 MySQL）。

**③ 无盘**（电脑不装硬盘，开机从服务器读取系统）

- 开机过程：电脑开机 → 通过网线找到服务器 → 服务器告诉它用哪块系统盘并校验这台机器有没有授权、属于哪个分组 → 电脑加载系统进入桌面，之后用起来和普通电脑一样。
- 系统盘本身只读、不会被弄脏；每台电脑的改动单独存放，互不影响。还原只需要清掉这台机器的改动区，几秒钟回到干净状态。
- 顾客机上的 `c-diskless` 负责本机缓存加速、把零散改动合并后写回服务器，网络断了会自动重连并保留还没写回的数据。

**④ 顾客机｜四个程序各管一摊**

- `c-guardian` 常驻守护：计时、锁屏、防逃单、执行远程指令（锁屏/解锁/下机/广播/计费预警）、上报状态；关掉界面或断网都不影响它工作。
- `c-ui` 游戏菜单：只负责展示，核心密钥不会给到界面；按分组显示允许玩的游戏，支持扫码登录、皮肤和多语言。
- `c-patcher` 自动打补丁：从门店总控拿补丁清单，优先从同网段其他电脑下载，校验后安装并上报结果。
- 上报：`c-guardian` 每 30 秒上报一次机器名、IP 和版本，经 `portal-ui`、`clientmgrd` 汇总到总部。

**⑤ 收银台与手机端**

- 收银台 `cashier`（自带收银页面）/ `cashier-ui`（独立窗口）直接连 `cashierd`，不经过 `portal-ui`；负责开卡充值、上下机、计费结算、会员与实名、订单/押金/交接班；远程锁机和呼叫网管通过指令联动。
- 手机端 `y-mobile`（微信小程序与网页版）：扫码登录时在手机上确认，经门店总控确认后完成上机。

**信息怎么流转起来**（① 总部下发 → ② 门店安排 → ③ 机器执行 → ④ 结果回报）：

1. **总部下发**：在总部后台发布游戏包、更新包、补丁、系统盘和门店授权，或从门店看板直接下达远程指令。
2. **门店安排**：门店按分组和授权决定每台电脑能用什么——每个分组一份游戏清单和一块系统盘；下载时按「附近门店 → 总部」的顺序择优获取；无盘开机前先校验这台机器是否被授权、该用哪块系统盘。
3. **机器执行**：下载与校验、安装补丁、无盘开机与还原，以及锁屏、广播、计费提醒等指令。
4. **结果回报**：在线状态、下载进度、指令执行结果、计费与操作记录回到门店看板和总部报表，方便查看和追溯，也用来调整后续策略。

### 目录一览

| 位置 | 放的是什么 |
| --- | --- |
| `y-IDC` | 总部：游戏资源、更新与授权的管理后台 |
| `y-server` | 门店服务器：门店总控与看板，以及计费、客户机管理、无盘、游戏缓存、补丁与营销等程序 |
| `y-client` | 顾客机与收银台：游戏菜单、常驻守护、补丁与无盘助手，以及收银台程序和界面 |
| `common` | 各端公用的基础代码（按语言分目录） |
| `y-mobile` | 手机端工程：微信小程序和网页版源码（扫码登录时在手机上确认） |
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

- **每台电脑都自动「报到」**：顾客机上的守护程序每 30 秒向店里报一次到（机器名、IP、软件版本），门店看板与总部后台随时能看到每台机器是否在线、装的什么版本。
- **游戏更新三级接力**：总部 → 门店 → 顾客机逐级分发；门店先存一份，店里的电脑之间再互相分享，同一款游戏不必每台机器都重新下载——下载可续传，又快又省带宽。
- **按分组开机**：每台电脑归入一个分组，开机只看到本分组允许的游戏；每个分组还可以配自己的系统盘。
- **界面只管显示，安全在后台**：顾客机的锁屏、计时、防逃单都在常驻后台程序里完成，界面关掉也不影响计费。

模块划分、上报链路、资源编码等技术细节见 **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**。

### 无盘系统亮点

- **一整套自己实现，不依赖第三方无盘软件**：电脑插上网线就能从服务器启动，找服务器、加载系统盘和保存每台机器的改动，都由 `disklessd` 一个程序完成。
- **系统盘只读共享，每台机器互不干扰**：系统盘内容按需分块读取，每台电脑的改动单独保存；重启或一键还原只需清掉这台机器的改动，几秒钟回到干净状态，多人同时用也没问题。
- **授权与分组可配**：开机挂载前先确认这台机位有没有授权、属于哪个分组、该用哪块系统盘；未授权或严格模式下直接拒绝进入。
- **顾客机上的小助手 `c-diskless`**：在本机做缓存加速，把零散改动合并后再写回服务器；网络断了自动重连并保留未写回的数据，正常退出时会把数据写干净。
- **系统盘自动制作**：Windows 10/11 和 Ubuntu Desktop 24.04 都能无人值守装好系统并自动登录；还能用虚拟机同时开几台，一键验证是否真的进入桌面。
- **系统盘还原点（v0.7.0 规划）**：把系统盘按版本存档，每次只保存改动的部分（改配置可能只有几十 MB）；门店在维护机上装好软件后可以存成新版本，再切给分组里的机器并批量重启，随时能回滚；已开机的电脑不受影响，总部补丁装到维护机后也能存成新版本。

---

## 安装

推荐从 [GitHub Releases](https://github.com/3ziye/3yy/releases) 下载对应系统（Windows / Linux / macOS）的发布包，解压就能运行，不用另外安装环境；总部机房也可以直接用 Docker 镜像一条命令启动（见 **[docker/README.md](docker/README.md)**）。**只想 5 分钟在本机跑通？** 先看 **[docs/QUICKSTART.md](docs/QUICKSTART.md)**；**不知道哪台机器该下哪个包、改什么配置、按什么顺序装？** 先看 **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)**（按总部 / 门店服务器 / 收银机 / 顾客机 / 手机端分别列出要下载什么、改什么配置、装的顺序）。

每个发布目录都不用安装（绿色版）：程序文件和同名配置文件放在同一个文件夹里，按需复制到总部机房、门店服务器、顾客机或收银机即可。Linux 桌面界面只带程序本身，目标机需要自己装配套的桌面运行库（见 [docs/PACKAGING.md](docs/PACKAGING.md)）。

想从源码构建，请见 [CONTRIBUTING.md](CONTRIBUTING.md) 中的开发环境与技术文档索引。

### 单机轻量模式（重点）

个人多设备与小型机房按用途只启动所需程序；以下两种模式附有目的、下载包清单与可执行分步操作：

- **仅使用无盘**：只装 `disklessd`（电脑端可选装 `c-diskless`），让电脑从网络启动并统一维护系统盘，每台机器的改动单独保存，重启即还原；不需要总部、门店总控和收银。见 [docs/LITE-MODE.md §1](docs/LITE-MODE.md#1-仅使用无盘)。
- **仅使用更新缓存**：只装 `y-IDC` + `resource-layer3d`，把总部的游戏下载并缓存到本机，支持断点续传、完整性校验和互相分享；不需要门店总控、无盘和收银。见 [docs/LITE-MODE.md §2](docs/LITE-MODE.md#2-仅使用三层更新)。

---

## 快速开始

按部署角色分别启动对应目录中的程序：

1. **总部机房**：启动 `y-IDC/y-IDC`，打开管理后台 `http://127.0.0.1:21000/`（默认账号 `admin / admin123`），录入游戏、门店授权并发布更新包。
2. **门店服务器**：启动 `y-server` 下的 `cashierd`、`clientmgrd`、`plugind`、`resource-layer3d`、`disklessd` 与 `portal-ui`；打开门店总控 `http://127.0.0.1:22000/status` 可查看各机器实时连接状态。
3. **顾客机**：启动 `y-client/nbclient` 下的 `c-guardian`、`c-patcher` 与 `c-ui`，开机即可进入游戏菜单；无盘电脑先启动 `c-diskless` 引导助手（见 `docs/DISKLESS-CONFIG.md`）。
4. **收银机**：启动 `y-client/cashier/cashier`（自带收银页面），也可搭配 `y-client/cashier/ui` 的收银台窗口。

本机一键启动整套系统与停止方式、端口清单、配置项说明见 **[docs/RUNNING.md](docs/RUNNING.md)**。

---

## 如何配置

每个程序只读一个 JSON 配置文件：默认读取程序同目录同名的 `.json`，也可以用 `-config <路径>` 指定。**程序名、所在文件夹名与配置文件名三者保持一致**（仅后缀不同）：

| 程序 / 配置文件 | 部署位置 | 主要用途 |
| --- | --- | --- |
| `y-IDC` / `y-IDC.json` | 总部机房 | 监听地址、管理员账号、门店密钥、数据与演示设置 |
| `portal-ui` / `portal-ui.json` | 门店服务器 | 门店总控与看板：总部地址、各业务地址、授权与上报间隔 |
| `cashierd` / `cashierd.json` | 门店服务器 | 计费收银服务：费率、上机记录、会员与实名记录 |
| `clientmgrd` / `clientmgrd.json` | 门店服务器 | 客户机列表、在线状态与远程指令 |
| `plugind` / `plugind.json` | 门店服务器 | 补丁配置转发、广告位与营销汇总 |
| `resource-layer3d` / `resource-layer3d.json` | 更新缓存服务器 | 游戏下载与缓存、分块大小与节点认证 |
| `disklessd` / `disklessd.json` | 无盘服务器 | 系统盘目录、机位授权与网络启动设置 |
| `c-guardian` / `c-guardian.json` | 顾客机 | 常驻守护服务、上机状态与看门狗 |
| `c-patcher` / `c-patcher.json` | 顾客机 | 补丁下载与节点共享 |
| `c-diskless` / `c-diskless.json` | 顾客机 | 无盘引导助手（缓存、改动写回、提供本机虚拟硬盘） |
| `c-ui` / `c-ui.json` | 顾客机 | 游戏菜单的连接地址 |
| `cashier` / `cashier.json` | 收银机 | 收银端端口与上游服务地址 |
| `cashier-ui` / `cashier-ui.json` | 收银机 | 收银台窗口的连接地址 |

默认装好就能用，不用额外安装数据库；需要集中部署时可在配置里换数据库。版本号统一写在各工程根目录的 `VERSION` 文件里（`bash scripts/version.sh` 查看，`bash scripts/set-version.sh <x.y.z>` 批量修改）；各 Go 程序的版本与版权信息在各自工程 `rc/info.json` 中维护。

完整配置项、端口清单、鉴权与运行细节见 **[docs/RUNNING.md](docs/RUNNING.md)**；安全相关配置见 [SECURITY.md](SECURITY.md) 与 [docs/PORTAL-AUTH.md](docs/PORTAL-AUTH.md)。

---

## 如何贡献

欢迎提交 Issue、参与 Discussions 或直接发起 Pull Request：

1. 阅读 [CONTRIBUTING.md](CONTRIBUTING.md)：参与方式、提交规范与代码约定。
2. 从 [TODO.md](TODO.md) 挑选待实现事项，或先在 Discussions 讨论想法。
3. 提交前请完成整体联调、各端测试与单元测试（具体命令见 [CONTRIBUTING.md](CONTRIBUTING.md)）。
4. 参与讨论与代码评审时请遵守 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

---

## 安全性

- 安全漏洞请**不要**公开提交，按 [SECURITY.md](SECURITY.md) 通过 GitHub 私有漏洞报告或 `security@3ziye.com` 私下反馈；我们会尽快确认、评估并发布修复公告。
- 默认管理员口令 `admin / admin123`、门店密钥与收银密钥，上线前必须换成足够复杂的随机值；如果把 `portal-ui` / `y-IDC` 开放到外网，请启用 HTTPS 和严格登录校验。
- 实名核验必须在收银台完成，断网时不允许跳过核验；关掉界面不能绕过计费，计时和锁屏由顾客机常驻程序 `c-guardian` 负责；顾客机只连门店服务器，不直接连业务数据库。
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

发布包覆盖 Windows / Linux / macOS 和 x86 / ARM，包含解压就能运行的程序目录、各端安装包，以及可在总部后台统一下发的通用更新包。

- `dist/installers/<界面程序名>/`：顾客机菜单 `c-ui`、收银台 `cashier-ui`、门店看板 `portal-ui` 的安装包。
- `dist/packages/`：`y-IDC-<版本>.zip`、`y-client-<版本>.zip`、`y-server-<版本>.zip`，可上传总部后台「特殊资源 → 更新包」，由门店自动下载安装。
- `dist/` 根目录：整理好的发布文件与 `SHA256SUMS.txt` 校验清单（用来核对文件是否完整、有没有被改动）。

打包参数、各平台差异、自动构建与代码签名等技术细节见 **[docs/PACKAGING.md](docs/PACKAGING.md)** 与 **[docs/RELEASE_PACKAGING.md](docs/RELEASE_PACKAGING.md)**。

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
