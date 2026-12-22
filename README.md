# netbar — 网咖软件工程

## 概述

面向网咖、网吧与电竞场馆的一体化软件套件。按部署位置分为四部分：IDC 上游服务（多门店中心枢纽，**唯一主程序 `3zy-IDC/idcd`**——Go + MySQL 后端与 Node.js 前端，内置资源中心、授权、运营报表与远程运维）、3zy-server（单店枢纽：billingd / clientmgrd / portald），以及作为独立顶层程序、将部署在独立机器上的 `3zy-layer3`（游戏同步服务器）与 `3zy-diskless`（无盘服务器）（收银机同理），3zy-client（顾客机：UI + 守护服务 + 补丁服务）和 3zy-cashier（前台开卡、充值、公安身份核验，Electron UI）。覆盖计费（会员钱包 + 实名记录，后续对接公安身份核验）、客户机管理、layer3 游戏分发与无盘。2026-12-21 简化：移除商城 / 运维 / 审计 / 游戏库服务；会员钱包与实名核验归入 billingd；游戏更新由 layer3d 端到端完成（IDC → 门店缓存 → 客户端补丁服务）；补丁服务设计见 `docs/PATCH-SERVICE.md`。

## 通用技术约定

- 服务端与客户端逻辑：**Go**（后台服务 / Windows 服务）。
- 界面：需要丰富视觉效果时使用 **Electron**（HTML/CSS/JS 渲染进程；Electron 主进程代理到守护服务的 HTTP 请求，令牌不会进入渲染进程）。界面只负责展示，不承载安全逻辑。
- 数据库：**仅 MySQL**（utf8mb4 + InnoDB），不引入 Redis、MongoDB、ES。进程内状态使用 Go `sync.Map`；跨模块事件使用 MySQL 事件表。**本机没有 MySQL 时用 SQLite 兜底**（2026-12-04 决定：modernc.org/sqlite 为纯 Go 驱动，无需 CGO；各程序默认用 SQLite（JSON 配置的 `db` 字段），把 `dsn` 配成 MySQL 连接串即无缝切换到 MySQL；建表语句方言兼容；共用打开逻辑位于 `3zy-server/common`）。
- 通信：端到端 HTTP/JSON；所有接口都可用 curl 测试。IDC 后端向前端提供 HTTP/JSON（Vite 开发代理）；服务端进程之间通过本机回环 HTTP/JSON 通信（2 秒超时）；顾客机 UI 只连接本机守护服务 `guardiand`（`127.0.0.1:19100`），再由其连接 `portald`。`portald` 的 `/status` 页面实时展示连接拓扑与连接计数（上下结构：数据中心 → 门户中心 → 客户端；无盘 / 收银 / 游戏更新位于中间平行行；守护与客户端界面合并为一个客户端节点并显示在线数量）。
- **资源编码**：每个资源、配置与补丁都带有稳定、可读、可分享的编码，格式为 `<前缀>-<8 位可读字符>`，前缀包括 `GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`。内部 `id` 仍用于文件和版本查找；`code` 用于跨模块通信与排障，并由 IDC → portald → guardiand → UI、layer3d、patchd 一路透传。
- 无盘：**C++** 实现 PXE/iSCSI、镜像与差分回写；虚拟磁盘驱动需要 WDK 开发与 EV 代码签名。
- 网关、监控与实名审计：使用成熟商用产品（爱快 / ROS / OpenWrt、海康 / 大华 NVR、当地指定审计系统）；Go 只负责 API 对接。

## 已打通的一条端到端链路

IDC 前后端（Go + MySQL / Node.js）完成资源上传与管理 → 服务端程序骨架，portald 并发连接并对接全部模块进行聚合 → 顾客机 Go 守护服务（本地 API + 会话 + 事件队列）→ Electron 游戏菜单 / 皮肤 / 多语言 / OEM + 登录心跳。在 SQLite 模式下，即使本机没有 MySQL，整条链路也能完整运行（含真实计费闭环）。详见 `docs/RUNNING.md`。
- **认证与登录**：顾客机 portal 登录、机位 / 会员会话、扫码登录（PC + 手机经 IDC）、微信小程序、员工 / 收银台，以及 portal↔IDC 注册 / HMAC 登录 / 签名通道——设计见 `docs/PORTAL-AUTH.md`。已实现：`3zy-server/portal/internal/auth`（令牌 / 授权 / 扫码 / 端点）、`3zy-IDC/internal/auth`（手机身份 / 注册 / HMAC 登录 / 通道）、`3zy-wxapp/`（微信小程序，导入微信开发者工具）。portald 配置 `portald.json` 的 `auth-mode`（`compat`/`strict`，默认 compat）；`qr-base`（如 `https://host`）设置对外扫码域名（默认根据请求 Host 推导）。四个端（客户端 UI / 收银台 / 服务端看板 / 收银控制台）的扫码入口以及手机确认页见 `docs/QR-LOGIN.md`；自检命令 `bash tests/auth/e2e.sh`（33 项检查）。

- IDC：`3zy-IDC/cmd/idcd`（**唯一 IDC 主程序**：资源中心 + 授权 + 运营报表 + 远程运维；MySQL 存储，支持 SQLite/文件兜底；上传 / 清单 / 删除 / 文件下载；授权校验 / 日报汇总 / 运维告警），以及 `3zy-IDC/web`（Node.js + Vite + React 管理后台，13 个一级菜单）。旧的 `idc/` 目录（更新中心 / 授权 / 运营报表 / 远程运维）已于 2026-12-07 合并并删除；程序目录现名为 `3zy-IDC/`。
- 服务端：`3zy-server/portal/cmd/portald`（同步 + 并发连接 3 个模块：billingd / clientmgrd / layer3d + bootstrap 聚合 + 无盘反向授权接口）；各端点地址均支持 `NETBAR_<module>_URL` 环境变量覆盖，因为 layer3 / diskless / 收银台运行在独立机器上。
- 代码位于规划目录中：每个程序自带 `go.mod`，不放在 `idc/`、`3zy-server/`、`3zy-client/` 根目录。
- 客户端：`3zy-client/ui`（Electron，通过 `npm start` 或 `electron.exe .` 启动）只连接 `guardian/` 中的 `guardiand`（`127.0.0.1:19100` + 令牌）；本地协议见 `guardian/protocol.md`。Go 程序一律用 JSON 配置文件（程序同目录 `<程序>.json`，或 `-config <路径>` 指定；不再用命令行参数）；各工程根目录有 `VERSION` 版本文件（`bash scripts/version.sh` 查看/修改，编译内嵌，`/health` 与界面「关于」展示）。
- 已验证：IDC 前端页面与静态资源由 Go 后端提供 → 上传 7 类资源 → 首次同步到 7 项 → bootstrap 聚合与下发 → 中英文切换 → 文件下载 → 增量更新（无变化时 0 下载；新增 1 项只下载 1 项）→ 6 个模块全部在线且聚合数据正确 → 停掉某个模块只让其自身数据降级为空 → 守护服务认证 / 登录 / 心跳 / 白名单 / 指令 / 事件上报与离线补报。
- **打包发布**：`bash scripts/package.sh` 把 IDC / 服务端 / 游戏同步 / 无盘 / 客户端 / 收银端打包到仓库根目录 `dist/`：9 个 Go 程序（`idcd` 内嵌管理后台前端、`cashierd` 内嵌收银台网页）、每个程序同目录的 JSON 配置与 `VERSION`、Electron 界面、三个已签名的 Electron NSIS 安装包（`dist/installers/`），以及按 6 个大目录生成的更新包 zip（`dist/packages/`，可直接上传到 IDC 特殊资源，更新目标含 `idc` / `server` / `layer3` / `diskless` / `client` / `cashier`），详见 `docs/PACKAGING.md`。

## 游戏资源爬虫、客户机分组与分端测试

- **爬虫** `idcspider`（模块位于 `tools/idcspider`）从 **4399** 与 **17yoo.cn** 抓取游戏资源到仓库根目录的 `tools/spider/`：`tools/spider/<source>/games.json`、下载的封面 / 图标存放于 `tools/spider/<source>/assets/`，以及汇总文件 `index.json`。使用 `./scripts/spider.sh`（`crawl` | `import` | `sync`，默认 `sync`）：默认抓取 = **完整 4399 + 完整 17yoo**（所有页面 / 分类；每个 17yoo 游戏保存两张图片——`<id>.<ext>` 图标 + `<id>-cover.<ext>` 封面，缺少任一张的游戏会被丢弃），支持 `-workers` 并发池（默认 0 = `runtime.NumCPU()`，每个 worker 有 `-sleep` 限速）——抓取只写本地 `tools/spider/`，导入会把素材硬链接（或复制）到 IDC 的 `output/spider-assets/` 并上传到 `idcd`（按 `code` 幂等）；`./scripts/import-spider-data.sh` 仍作为 `import` 的别名保留。最新同步报告：`docs/SPIDER-SYNC-REPORT.md`。游戏资源格式（图标、名称、标签、截图、描述、启动参数等）见 `docs/GAME-RESOURCE-FORMAT.md`。
- **客户机分组**（portald + 看板）：每个分组拥有一个无盘系统镜像和有序游戏列表；每台机器最多属于一个分组。看板的“客户机分组”标签页支持创建 / 加入 / 退出、拖拽排序游戏以及游戏搜索。客户端 UI 启动时请求 `/api/bootstrap?machine_id=...`，只拿到所属分组的游戏与无盘镜像；`/api/diskless/auth` 为无盘启动返回同一镜像。程序名中英文显示来自 `docs/translations.json`（在拓扑标题栏切换）——仅用于展示。
- **分端测试**位于 `tests/<endpoint>/{unit,e2e}.sh`，覆盖全部 15 个端点（含 `disklessd`）；`bash tests/run-all.sh` 可运行全部（适配 CI：`ONLY=<name>`、`SKIP_UNREACHABLE=0`、`*_URL` 环境变量覆盖）。

## 四部分与模块

| 部分 | 目录 | 职责 |
| --- | --- | --- |
| IDC | `3zy-IDC` | **唯一 IDC 主程序 `idcd`**：资源中心（游戏源、SHA-256 清单、三层分发第一层）+ 授权（按机位门店授权、有效期、离线宽限）+ 运营报表（跨门店营收 / 上座率 / CSV）+ 远程运维（健康心跳、组件看板、告警） |
| 服务端 | `3zy-server/portal` | `portald`：顾客机游戏菜单的唯一连接入口，聚合多项能力 |
| 服务端 | `3zy-server/billing` | `billingd`：上机 / 下机、按时间计费、会员钱包、实名记录（后续对接公安身份核验） |
| 服务端 | `3zy-server/clientmgr` | `clientmgrd`：客户机列表、状态、远程指令 |
| 服务端 | `3zy-layer3` | `layer3d`：游戏服务（三层更新下载：IDC → 门店缓存 → 客户端补丁服务；分块 / 断点续传、节点 P2P、进度上报）。部署在独立的游戏同步服务器上 |
| 无盘服务器 | `3zy-diskless` | `disklessd`：基础镜像只读共享 + 按机差分回写 + 即时还原 + 机位授权（Go，HTTP 分块协议）。部署在独立无盘服务器上 |
| 顾客机 | `3zy-client/ui` | 锁屏、游戏菜单、动画（Electron） |
| 顾客机 | `3zy-client/guardian` | 心跳、防逃单、远程指令 |
| 顾客机 | `3zy-client/patcher` | `patchd`：定时下载补丁、zip 校验与解压、顾客机之间 P2P 共享；设计见 `docs/PATCH-SERVICE.md` |
| 前台 | `3zy-cashier` | 开卡、充值、公安身份核验（`cashierd`）+ Electron 收银台界面（`3zy-cashier/ui`） |

## TODO

全项目统一待办见 [TODO.md](TODO.md)（2026-12-17 起集中维护）。
## 风险与约束

- 关闭界面不能绕过计费：锁屏逻辑必须放在常驻 Go 服务中。
- 顾客机只连接 portal；后端程序变更对客户端保持透明。
- 身份核验必须在收银台完成；断网时不允许离线放行。
- 仅使用 MySQL 会限制多节点横向扩展；先从单店单节点起步。
- 无盘驱动开发周期最长，因此放在最后实现。
- 公安身份核验对接由 billingd 承载（实名记录保存在 billingd）；具体监管接口为后续任务。
- 录像文件保存在 NVR 上；MySQL 只保存索引元数据。
