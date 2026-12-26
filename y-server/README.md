# y-server · 门店服务端

## 定位

部署在网咖门店本地服务器，是单店业务与基础设施枢纽：向上连接总部 IDC，向下管理全部顾客机与收银端。它不是单个程序，而是一组可独立部署的服务进程，以 `portal-ui` 门户中心为枢纽，汇总四块核心业务数据并展示服务端看板。

## 目录与程序

| 目录 | 程序 / 配置 | 职责 |
| --- | --- | --- |
| `portal-ui/` | `portal-ui` / `portal-ui.json` | 门户中心与服务端看板：顾客机唯一入口、聚合认证、扫码登录、自动更新、上报、`GET /api/overview` 四块汇总与 `/status` 连接拓扑 |
| `cashierd/` | `cashierd` / `cashierd.json` | 计费收银服务端：上机/下机、费率与计时、会员钱包、实名记录、收银 P0/P1（订单/退款/押金/交接班/日报） |
| `clientmgrd/` | `clientmgrd` / `clientmgrd.json` | 客户机管理：客户机列表、在线状态、心跳、远程指令 |
| `disklessd/` | `disklessd` / `disklessd.json` | 无盘服务：只读基础镜像共享、差分回写、秒级还原、机位授权 |
| `resource-layer3d/` | `resource-layer3d` / `resource-layer3d.json` | 游戏更新：三层分发（IDC → 门店缓存 → 客户端补丁通道）、分块续传、节点 P2P |
| `plugind/` | `plugind` / `plugind.json` | 补丁与营销服务：补丁配置代理、网吧客户端广告位维护与营销汇总（不参与门户四块汇总） |

每个目录的输出程序名与 JSON 配置文件名均与目录同名，默认读取程序同目录的 `.json`（或 `-config <路径>`）。`bash scripts/package.sh` 生成发布产物到 `dist/`（见 [docs/PACKAGING.md](../docs/PACKAGING.md)）。

## 架构说明

- **门户中心汇总**：除补丁服务 `plugind` 外，四块核心业务（`cashierd`、`clientmgrd`、`disklessd`、`resource-layer3d`）的数据由 `portal-ui /api/overview` 汇总并在「业务汇总」页展示；补丁与广告位数据由 IDC「营销」一级菜单汇总。
- **收银端客户端连接收银台服务端**：`y-client/cashier` 只连接 `cashierd`，不直连门户中心与业务数据库；呼叫事件与远程指令由 `cashierd` 代理门户中心取得，本机不保存业务数据。
- **顾客机只连门户中心**：游戏菜单与守护服务通过门户中心获取资源与指令，不感知后端模块拆分。
- **看板与门户中心合一**：`portal-ui` 既运行门户中心，也展示连接拓扑、客户机、游戏分发、服务状态与业务汇总。

## 约定

- 顾客机须通过计费校验才能进入系统；未授权机位不能启动。
- 业务数据写入服务端数据库，收银端与顾客机不得直连业务库。
- 每个程序拥有独立配置、日志与启停生命周期；状态变更走事务以避免重复会话。
- 所有资源携带稳定 `code`（如 `GAME-...`、`PATCH-...`），由门户中心与 `resource-layer3d` 全链路透传；内部 `id` 仍用于文件/版本定位。

技术栈、模块划分与通信约定见 [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md)；运行与配置见 [docs/RUNNING.md](../docs/RUNNING.md)。
