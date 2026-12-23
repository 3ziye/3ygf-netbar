# 3zy-server · 门店服务端

## 定位

部署在网咖门店本地服务器，是单店业务与基础设施枢纽：向上连接 IDC，向下管理全部顾客机与收银端。它不是单个程序，而是一组可独立部署的服务进程。v0.2.0 以 `portal` 门户中心为枢纽，汇总四块核心业务数据，并将 Electron 看板独立为 `portal-ui`。

## 技术栈

Go 业务服务（标准库 HTTP/JSON，2 秒超时，curl 可直接测试）+ SQLite（默认，可切换 MySQL）；无盘管理同样是 Go 实现。实名记录与会员钱包在 `y-server-cashier` 中。机器状态保存在 `machines.status + last_heartbeat`，配合进程内 `sync.Map` 短期缓存；不使用 Redis。`portal /status` 页面实时展示全部连接状态与计数，不可达连接标红。

## 目录与程序

| 目录 | 程序 | 职责 |
| --- | --- | --- |
| `portal/` | `portal` | 门户中心：顾客机唯一入口、聚合认证/扫码登录/自动更新/上报；`GET /api/overview` 汇总四块核心业务；`/status` 连接状态页 |
| `portal-ui/` | Electron 看板 | 服务端管理看板（主题切换、连接拓扑、客户机、游戏分发、服务状态、客户机分组、业务汇总）；最终打包对象 |
| `y-server-cashier/` | `y-server-cashier` | 计费收银服务端：上机/下机、费率与计时、会员钱包、实名记录、收银 P0/P1（订单/退款/押金/交接班/日报） |
| `y-server-clientmgr/` | `y-server-clientmgr` | 客户机管理：客户机列表、在线状态、心跳、远程指令 |
| `y-server-diskless/` | `y-server-diskless` | 无盘服务：只读基础镜像共享、差分回写、秒级还原、机位授权 |
| `y-server-resource-layer3/` | `y-server-resource-layer3` | 游戏更新：三层分发（IDC → 门店缓存 → 客户端补丁通道）、分块续传、节点 P2P |
| `y-server-plugin/` | `y-server-plugin` | 补丁与营销服务：补丁配置代理、网吧客户端广告位维护与营销汇总（不参与门户四块汇总） |
| `common/` | — | 公共库（SQLite/MySQL 打开逻辑、HTTP/JSON、工具等） |

每个目录自带 `go.mod`，由根目录 `go.work` 串联；`bash scripts/package.sh` 生成发布产物到 `dist/`（每个程序与同目录 JSON 配置、`portal-ui` 便携版 `NetBarDashboard.exe`、签名 NSIS 安装包、按端更新包 zip，见 `docs/PACKAGING.md`）。每个程序的输出文件名与目录名一致，读取同目录对应的 JSON 配置（如 `portal` 读 `portald.json`，或 `-config <路径>`），除 `-config` 外无其他命令行参数。

## 架构说明

- **门户中心汇总**：除补丁服务 `y-server-plugin` 外，四块核心业务（`y-server-cashier`、`y-server-clientmgr`、`y-server-diskless`、`y-server-resource-layer3`）的数据由 `portal /api/overview` 汇总并在 `portal-ui`「业务汇总」页展示；补丁与广告位数据由 IDC「营销」一级菜单汇总。
- **收银端客户端连接收银台服务端**：`3zy-client/y-client-cashier` 只经 `portal /api/cashier/*` 访问 `y-server-cashier` 业务数据，受 `X-Cashier-Token` 与授权闸门保护；本机 SQLite 仅保存操作日志与指令回执。
- **顾客机只连门户中心**：游戏菜单与守护服务通过 `portal` 获取资源与指令，不感知后端模块拆分。
- **前后端分离**：Go 程序留在 `portal/`，Electron 看板独立为 `portal-ui/`，Go 可独立交叉编译，Electron 在目标系统本机打包。

## 约定

- 顾客机须通过计费校验才能进入系统；未授权机位不能启动。
- 业务数据写入服务端数据库，收银端与顾客机不得直连业务库。
- 每个程序拥有独立配置、日志与启停生命周期；状态变更走事务以避免重复会话。
- 所有资源携带稳定 `code`（如 `GAME-...`、`PATCH-...`），由 `portal` 与 `y-server-resource-layer3` 全链路透传；内部 `id` 仍用于文件/版本定位。
