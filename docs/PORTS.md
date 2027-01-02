# 端口与监听地址总览（PORTS）

本文件集中整理各程序的默认监听端口、配置项、调用关系、测试/基准隔离端口与界面调试端口，作为端口相关排障的唯一入口。默认端口与配置值的机器可读权威来源是 [`common/go/config/spec.json`](../common/go/config/spec.json)，由 `make check-config` 校验本表与各端配置一致（见 [CONFIG-SPEC.md](CONFIG-SPEC.md)）。配置项与完整运行说明见 [RUNNING.md](RUNNING.md)；所有监听地址都在各程序同名 `.json` 配置中，不使用命令行参数。

## 1. 默认端口（生产/本机默认配置）

| 端口 | 程序 | 配置文件与键 | 协议 | 用途 |
| --- | --- | --- | --- | --- |
| `21000` | `y-IDC` | `y-IDC/y-IDC.json` → `addr`（`:21000`） | HTTP | IDC 管理后台（内嵌 `web/dist`）、`/api/*`、`/api/files/{id}` Range 下载、P2P 中继 `/api/server/relay/*` |
| `22000` | `portal-ui` | `y-server/portal-ui/portal-ui.json` → `addr`（`:22000`） | HTTP | 门户中心后端：认证、`/api/bootstrap`、`/api/overview`、`/api/connections`、`/status` 连接拓扑页、看板数据源；Wails 看板与后端同进程 |
| `22001` | `cashierd` | `y-server/cashierd/cashierd.json` → `addr`（`:22001`） | HTTP | 计费收银服务端：上机/下机、会员钱包、订单、押金、班次、日报、计费提醒 |
| `22002` | `clientmgrd` | `y-server/clientmgrd/clientmgrd.json` → `addr`（`:22002`） | HTTP | 客户机列表、心跳、远程指令队列 |
| `22003` | `plugind` | `y-server/plugind/plugind.json` → `addr`（`:22003`） | HTTP | 补丁配置代理与广告位/营销汇总（不参与门户四块汇总） |
| `22004` | `resource-layer3d` | `y-server/resource-layer3d/resource-layer3d.json` → `addr`（`:22004`）、`peer-url` | HTTP | 门店游戏同步节点：`/health`、`/api/ping`、`/api/piece/{id}/{idx}` P2P 分块源、`/api/retry`；向 IDC 中继注册自身可达地址 `peer-url` |
| `22005` | `disklessd` | `y-server/disklessd/disklessd.json` → `addr`（默认 JSON 为 `127.0.0.1:22005`）、`boot-http` | HTTP | 无盘服务：镜像/会话/差分块 HTTP 协议、iPXE 引导脚本 `/boot/script`、HTTP 引导文件（`boot-http` 默认 `http://127.0.0.1:22005`） |
| `3260` | `disklessd` | `disklessd.json` → `iscsi-addr`（`127.0.0.1:3260`） | iSCSI/TCP | 无盘 iSCSI target（`iqn.2024-01.netbar:diskless`），供系统 iSCSI 发起端 / iPXE `sanboot` 挂载机位差分盘 |
| `67` | `disklessd` | `disklessd.json` → `pxe-addr`（`:67`） | ProxyDHCP/UDP | PXE/iPXE 引导发现（UDP 广播）；Linux 非 root 绑定失败会跳过，需 root 或 `CAP_NET_BIND_SERVICE` |
| `69` | `disklessd` | `disklessd.json` → `tftp-addr`（`:69`） | TFTP/UDP | 提供 `undionly.kpxe` / `ipxe.efi` 等引导文件 |
| `23000` | `c-guardian` | `y-client/nbclient/c-guardian/c-guardian.json` → `addr`（`127.0.0.1:23000`） | HTTP | 顾客机守护服务本机 API（需 `X-NetBar-Token`）：会话、菜单启动、事件、看门狗状态、补丁/远程指令 |
| `23002` | `c-diskless` | `y-client/nbclient/c-diskless/c-diskless.json` → `addr`（`127.0.0.1:23002`） | HTTP | 顾客机无盘引导代理：本机块协议代理、挂载/写合并/回写/读缓存 |
| `3260` | `c-diskless` | `c-diskless.json` → `iscsi-addr`（`127.0.0.1:3260`） | iSCSI/TCP | 顾客机本机 iSCSI target（`iqn.2024-01.netbar:c-diskless`），把虚拟盘暴露给系统发起端 |
| `23001` | `c-patcher` | `y-client/nbclient/c-patcher/c-patcher.json` → `peer-addr`（`:23001`） | HTTP | 补丁通道与同子网 P2P 补丁分块共享（`/health` 等） |
| `23003` | `minesweeper` | `games/minesweeper/minesweeper.json` → `addr`（`127.0.0.1:23003`） | HTTP | 扫雷桌面游戏无界面调试入口（Wails 桌面版不使用该地址） |
| `23004` | `match3` | `games/match3/match3.json` → `addr`（`127.0.0.1:23004`） | HTTP | 消消乐桌面游戏无界面调试入口（Wails 桌面版不使用该地址） |
| `24000` | `cashier` | `y-client/cashier/cashier.json` → `addr`（`:24000`） | HTTP | 收银端页面（内嵌 HTML/JS）与业务代理 API：核验/开卡/充值/上机/结算/订单/班次/呼叫/押金 |
| `3306` | MySQL（可选） | 各程序 `*.json` → `dsn`（或 IDC `NETBAR_MYSQL_DSN`） | MySQL/TCP | 默认使用 SQLite（`db` 文件），仅生产集中部署时切换 MySQL |
| `5173` | `y-IDC/web` 开发服务器 | `vite.config.js`（默认端口） | HTTP | 仅开发：`npm run dev`，`/api` 代理到 `http://127.0.0.1:21000`；生产由 `y-IDC` 内嵌提供 |

### 端口冲突与部署提示

- **同机部署 `disklessd` 与 `c-diskless`**：两者默认 `iscsi-addr` 都是 `127.0.0.1:3260`，同一台机器同时运行会冲突；按设计它们分属无盘服务器与顾客机，测试栈会把端口改成 `27460` / `27461`（见第 4 节）。`disklessd` 的 `:67` / `:69` 在 Linux 需要特权端口权限。
- **`y-IDC/web` 生产构建**：改端口后必须重新构建内嵌前端（或在 `vite.config.js` 调整代理目标）；`scripts/start.sh` / `scripts/e2e.sh` 即使用 `21000`。
- **`portal-ui.json` 的 `layer3` / `layer3d` 别名**：两个键都指向 `http://127.0.0.1:22004`（`resource-layer3d`），保留旧键兼容；看板与 `/api/overview` 的 `resource-layer3d` 汇总均读取该地址。
- **`peer-url`**：多机部署 `resource-layer3d` 时 `addr` 可监听 `:22004`，但注册到 IDC 中继的 `peer-url` 必须是其他门店节点可访问的真实地址，否则中继代理 `GET {peer-url}/api/piece/...` 会失败（`502`）。
- **检查占用**：Windows 可用 `netstat -ano | findstr :21000` 或 PowerShell `Get-NetTCPConnection -LocalPort 21000`；Linux/macOS 可用 `ss -ltnp | grep 21000` / `lsof -i :21000`。

## 2. 调用关系（默认地址）

```text
y-IDC :21000
  ├─ portal-ui :22000           拉取 manifest / bootstrap / 签名通道、上报机器与进度
  ├─ resource-layer3d :22004    登录、拉取游戏清单、上报进度、中继 announce / 取 peers
  └─ 管理后台 / 「同步到客户端」/ 特殊资源更新包 / 经营报表 / 远程运维汇总

portal-ui :22000（门户中心，被调用）
  ├── cashierd :22001            计费/会员/会话/概览汇总
  ├── clientmgrd :22002          客户机心跳/指令
  ├── plugind :22003             补丁配置/营销汇总（独立页）
  ├── disklessd :22005           无盘授权与镜像/会话汇总
  └── resource-layer3d :22004   游戏分发进度（/health）
cashierd :22001 ── portal-ui :22000     （呼叫事件/远程指令/机位状态）
cashier :24000 ── cashierd :22001       （收银端只连 cashierd，不直连 portal-ui）
c-guardian :23000 ── portal-ui :22000  （bootstrap、事件、指令、心跳）
c-patcher :23001 ── portal-ui :22000 / 对等 peers（补丁配置与下载）
c-diskless :23002 ── disklessd :22005   （HTTP 块协议挂载）
c-ui      ── c-guardian :23000 / portal-ui :22000（扫码登录代理）
disklessd :22005 ── portal-ui :22000    （/api/diskless/auth 机位授权）
```

各模块地址均可在自己的 JSON 配置中修改；门户中心探测地址还可用环境变量 `NETBAR_<module>_URL` 覆盖（如 `NETBAR_DISKLESSD_URL=http://<无盘机>:22005`）。

## 3. 桌面界面与调试端口

| 界面 | 监听的 HTTP 端口 | 连接目标 | 配置 |
| --- | --- | --- | --- |
| `portal-ui`（Wails 看板） | 同进程门户中心 `:22000` | 自身后端 `portal-ui` 键、各业务模块 | `y-server/portal-ui/portal-ui.json` |
| `cashier-ui`（Wails 收银台） | 不监听业务端口 | `base` → `http://127.0.0.1:24000`（`cashier`） | `y-client/cashier/ui/cashier-ui.json` |
| `c-ui`（Wails 顾客端） | 不监听业务端口 | `base` → `http://127.0.0.1:23000`（`c-guardian`）、`portal` → `22000` | `y-client/nbclient/c-ui/c-ui.json` |

调试/截图端口（仅开发与截图，不参与生产通信，均通过 `--remote-debugging-port=<端口>` 临时开启）：

| 场景 | 端口 | 来源 |
| --- | --- | --- |
| 顾客端快照 `scripts/snapshot.sh`（`c-ui --snapshot`） | `27500` | `scripts/snapshot.sh` |
| README 展示图 `scripts/readme-images.sh` | `c-ui` `27501`、`cashier-ui` `27502`、`portal-ui` `27503`、IDC 后台 Chrome headless `27504` | `scripts/readme-images.sh` |
| 手工截任意 Wails 界面示例 | 任意空闲端口（如 `27501`） | `tools/uisnap/README.md` |

## 4. 测试、基准与隔离端口

测试与基准脚本使用独立端口与独立数据目录（`.run/` 或 `data/e2e-*`），避免与正在运行的本机默认服务冲突：

| 脚本 | 隔离端口 | 说明 |
| --- | --- | --- |
| `tests/resource-layer3d/p2p-e2e.sh` | IDC `27000`、portal-ui A/B `27001`/`27002`、disklessd `27005`、c-diskless `27010`、layer3d A/B `27020`/`27021`、iSCSI `27060`/`27061`、PXE `27067`、TFTP `27069` | 临时栈全部复制为 `p2pidc.exe` 等进程名便于清理；退出自动清理 `.run/p2p-e2e-*` |
| `benchmarks/p2p/p2p-bench.sh` | IDC `27100`、layer3d 节点 A/B/C `27120`/`27121`/`27122` | 三层更新 P2P 基准（临时进程 `benchidc.exe`/`benchl3a..c.exe`），可用 `BENCH_IDC_PORT` 等覆盖 |
| `scripts/e2e.sh` | 默认端口（与第 1 节一致），但配置/数据库均为 `data/e2e-*`；iSCSI `27460`/`27461`、PXE `27467`、TFTP `27469` | 需先停止本机默认服务，或按 `tests/README.md` 修改环境变量 |
| `tests/disklessd/unit.sh` | 临时 disklessd `127.0.0.1:27205`、iSCSI `27260`、NBD 代理 `27265` | 单元测试独立数据目录 |
| `tests/disklessd/vm-test.sh` | 临时 disklessd HTTP `27305`（`VM_TEST_PORT_HTTP`）、iSCSI `27360`（`VM_TEST_PORT_ISCSI`） | QEMU 启动真实母盘时使用；`p2p-e2e.sh` 之外都可单独运行 |
| `tests/resource-layer3d/e2e.sh` | 默认指向已运行的 `IDC_URL=http://127.0.0.1:21000`、`RESOURCE_LAYER3D_URL=http://127.0.0.1:22004` | 验证在线栈 |

## 5. 快速自检

```bash
# 默认端口健康检查
curl -s http://127.0.0.1:21000/health          # y-IDC
curl -s http://127.0.0.1:22000/api/modules     # 门户中心与各模块在线状态
curl -s http://127.0.0.1:22004/health          # resource-layer3d（progress/downloads_from）
curl -s http://127.0.0.1:22005/health           # disklessd（iSCSI/PXE/TFTP/boot）
curl -s http://127.0.0.1:23000/health          # c-guardian
curl -s http://127.0.0.1:24000/health          # cashier

# 全部程序端口与版本
bash scripts/version.sh
```

更多启动方式、配置项与功能验证见 [RUNNING.md](RUNNING.md)、[THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)、[DISKLESS-CONFIG.md](DISKLESS-CONFIG.md) 与 [tests/README.md](../tests/README.md)。
