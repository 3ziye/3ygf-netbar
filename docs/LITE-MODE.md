# 单机轻量模式（LITE-MODE）

面向「个人多设备」与小型独立部署：在一台机器上只运行**自己真正需要的那一段业务**，用 SQLite、相对路径与本机目录，不强制 MySQL、Docker、IDC 机房或收银。本文按场景给出本机进程清单、最小配置、外部依赖与适用性评估。

> 说明：每个场景按「本机启动哪些进程」划分；远端依赖（例如三层更新所需的 IDC）可以运行在另一台机器。本文不展示 7 进程全链路管控闭环演示；`scripts/start-lite.sh` 与 `dist/netbar-lite-<版本>.zip` 仅作为开发/回归用的存量工具保留，不作为单机轻量模式的推荐做法。

## 1. 场景总览与合理性评估

| 场景 | 本机进程 | 必须外部依赖 | 合理性与必要性 |
|---|---|---|---|
| **仅无盘**（§2） | `disklessd`（可选 `c-diskless`） | 无（`strict-auth: false`） | **高**。PXE/iSCSI 启动、母盘只读共享、每机差分回写与秒级还原自成闭环；IDC、门户、收银都不是无盘的前置条件 |
| **仅三层更新**（§3） | `resource-layer3d` | IDC（远端或同机）提供资源包与登录鉴权 | **有条件**。适合把 IDC 游戏包缓存到本机并参与 P2P 分发，避免每台机器重复跨公网拉取；孤立运行（无 IDC）没有资源来源 |
| **仅 IDC**（§4） | `y-IDC` | 无 | **高**。资源库、门店授权、管理后台与桌面端更新通道均自包含，可作为中心节点或私有资源库单独运行 |
| **仅 portal-ui**（§5） | `portal-ui`（`server-id: ""`） | 无（新资源需 IDC） | **中高**。适合本地看板、分组管理、连接拓扑与离线菜单；单机模式关闭 IDC 上报与授权门禁，启动时同步 IDC 失败会进入离线回退 |
| **仅客户端**（§6） | `c-guardian` + `c-ui`；或 `c-diskless` / `c-patcher` / `cashier` + `cashier-ui` | 对应服务端在远端；菜单与游戏白名单需 `portal-ui` | **高（瘦客户端）**。客户端侧程序可独立安装运行，但零服务端时拿不到菜单/授权/资源，不能构成完整业务 |
| **仅计费/收银**（§7.1） | `cashierd` + `cashier`（可选 `cashier-ui`） | 无（呼叫/远程锁机代理需 `portal-ui`） | **高**。费率、上下机、会员钱包、实名、押金与班次报表都在 `cashierd` 本地 SQLite 内闭环，可脱离 IDC 与门户 |
| **仅客户机管理**（§7.2） | `clientmgrd` | 无 | **中**。机位心跳、指令队列与统计自包含，适合自建脚本或第三方前端直接调用 API |
| **仅广告与补丁配置代理**（§7.3） | `plugind` | `portal-ui`（或 IDC 经门户间接下发） | **低-中**。单独运行只提供广告位/补丁配置接口，没有消费端时价值有限 |

**哪些「仅使用」并不成立**：把「本机进程」与「远端依赖」区分开后，边界就很清楚——

- 孤立的「仅三层更新」没有 IDC 就没有可下载的游戏包；
- 孤立的「仅客户端」没有 `portal-ui` 就没有 bootstrap 菜单与游戏白名单（`c-guardian` 启动后 `Bootstrap` 会报连接 portal 失败）；
- 「仅 portal-ui」可以提供看板与本地缓存菜单，但要获取新资源仍需 IDC。

因此合理的单机轻量模式不是固定进程组合，而是**选一个主业务进程，再按上表补齐它明确需要的依赖**。

## 2. 仅使用无盘的用户

### 2.1 组件与依赖

- `disklessd`（`y-server/disklessd`，HTTP `:22005`）：母盘只读共享、每机位差分回写、秒级还原、iSCSI target（TCP `:3260`）、ProxyDHCP（UDP `:67`）、TFTP（UDP `:69`）与 HTTP 引导脚本 `/boot/script`；**无数据库**，状态全在 `data/`。
- `c-diskless`（`y-client/nbclient/c-diskless`，`:23002`，可选）：顾客机引导代理，提供本机 HTTP 块接口与本机 iSCSI 虚拟盘；若顾客机直接用系统 iSCSI 发起端连 `disklessd`，可不部署。
- **不需要** `y-IDC`、`portal-ui`、`cashierd`、`cashier`、`clientmgrd`、`plugind`、`c-guardian`、`resource-layer3d`。

独立运行的关键开关是 `disklessd.json` 的 `strict-auth: false` 且 `portal: ""`：挂载会话时 `checkAuth` 在 portal 不可达或响应解析失败时直接放行（`y-server/disklessd/internal/server/server.go:350`）。

### 2.2 配置与启动

1. 获取程序：从 `dist/y-server-<版本>-windows-<架构>.zip`（Linux 为 `.tar.gz`）取 `disklessd` 与 `disklessd.json`；或源码编译：
   ```bash
   (cd y-server/disklessd && go build -o bin/disklessd ./cmd/disklessd)
   ```
2. 下载 iPXE 固件到 `boot-dir`：
   ```bash
   bash scripts/fetch-ipxe.sh y-server/disklessd/data/boot
   ```
3. 编辑 `disklessd.json`（局域网示例，无盘服务器 IP 为 `192.168.1.10`）：
   ```json
   {
     "addr": ":22005",
     "portal": "",
     "data": "data",
     "chunk": 4,
     "strict-auth": false,
     "iscsi-addr": ":3260",
     "iscsi-iqn": "iqn.2024-01.netbar:diskless",
     "iscsi-initiator-prefix": "iqn.2024-01.netbar:",
     "iscsi-image": "",
     "machine-images": { "PC-01": "win11-lab" },
     "pxe-addr": ":67",
     "tftp-addr": ":69",
     "boot-dir": "data/boot",
     "boot-http": "http://192.168.1.10:22005",
     "boot-machine-prefix": "PXE-"
   }
   ```
   - `chunk` 一旦有母盘/会话就不要再改；`machine-images` 给不同机位指定不同母盘，机位 ID 取自 iSCSI 发起端 IQN 前缀后的部分或 PXE 机位参数。
   - 只验本机可保留 `127.0.0.1:22005` 与 `127.0.0.1:3260`，并把 `pxe-addr` / `tftp-addr` 置空；Linux 绑定 UDP `67`/`69` 需 root 或 `CAP_NET_BIND_SERVICE`。
4. 启动：`cd y-server/disklessd && ./bin/disklessd`（Windows 为 `.\disklessd.exe`）。
5. 导入可引导母盘（制作见 [DISKLESS-IMAGE.md](DISKLESS-IMAGE.md)）：
   ```bash
   curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"name":"win11-lab","source":"D:\\images\\win11.img"}' \
     http://127.0.0.1:22005/api/images
   ```
   仅做块协议冒烟可用 `{"name":"test-img","size_gb":8}` 建空白稀疏母盘（不可引导）。
6. 防火墙放行 TCP `22005`、`3260` 与 UDP `67`、`69`；PXE 需与顾客机同广播域，IP 由现有 DHCP 分配（ProxyDHCP 只下发引导信息）。

### 2.3 顾客机接入与验收

- **PXE/iPXE 真无盘启动**：ProxyDHCP（UDP 67）下发 iPXE → TFTP（UDP 69）取固件 → `GET /boot/script` 生成 `sanboot iscsi:<服务器IP>::3260:0:iqn.2024-01.netbar:diskless` → 按发起端 IQN 解析机位并挂载差分盘；机位映射可写在 `boot-dir/machines.json`（如 `{"aa:bb:cc:dd:ee:ff":"PC-01"}`）。
- **已有系统挂载为虚拟盘**：Windows「iSCSI 发起程序」或 Linux `open-iscsi` 连接 `192.168.1.10:3260`，目标 `iqn.2024-01.netbar:diskless`，发起端 IQN 设为 `iqn.2024-01.netbar:PC-01`；或运行 `c-diskless`（`diskless` 指向 `http://192.168.1.10:22005`、`machine-id: "PC-01"`），由本机 `127.0.0.1:3260` 虚拟盘消费。

验收：
```bash
curl --noproxy '*' http://127.0.0.1:22005/health
curl --noproxy '*' http://127.0.0.1:22005/api/status
curl --noproxy '*' "http://127.0.0.1:22005/boot/script?machine_id=PC-01"
curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"PC-01"}' http://127.0.0.1:22005/api/session
```
对返回的 `session.id` 写入差分块后调用 `POST /api/session/{sid}/reset` 可验证秒级还原；详见 [DISKLESS-CONFIG.md](DISKLESS-CONFIG.md) 与 [DISKLESS-VM-TEST.md](DISKLESS-VM-TEST.md)。

> 安全提醒：`strict-auth: false` 不校验机位授权，且镜像/会话管理接口当前无鉴权，仅适合可信内网。需要机位授权与看板时，可另起 `portal-ui`（`server-id: ""`，无需 IDC）并把 `strict-auth` 改为 `true`。

## 3. 仅使用三层更新的用户

`resource-layer3d`（`:22004`）负责从 IDC 按分块断点续传下载游戏资源包、在门店/节点间做 P2P 分块共享并回报同步进度。它**不需要 `portal-ui`、`disklessd`、收银或 `c-guardian`**，但**必须有 IDC 作为资源源**（可在远端 IDC 机房，或与本机同机）。

- 配置要点（`y-server/resource-layer3d/resource-layer3d.json`）：`idc` 指向 IDC 地址（如 `http://192.168.1.10:21000`）；`server-id` 与 `secret` 需与 IDC `server-secrets` 中登记的一致；`peer-url` 填本机可被其他节点访问的地址，多节点再填 `peers`；`data` / `db` 用相对路径，`chunk` 固定后不要改。
- 启动：`(cd y-server/resource-layer3d && go build -o bin/resource-layer3d ./cmd/resource-layer3d && ./bin/resource-layer3d)`。
- 验收：`GET /health`（同步状态）、`GET /api/ping`（P2P 节点信息）、`GET /api/piece/{gameID}/{idx}`（分块服务）、`POST /api/retry`（重试失败分块）；IDC 侧可查 `GET /api/server-updates` 与同步进度。
- 适用性：适合把大体积游戏包缓存到门店/本地节点，让多台机器只走内网拉取并参与 P2P；若只是单人使用一份资源，直接走 IDC 下载即可，不必单独部署本进程。三层更新与 IDC 中继 P2P 细节见 [THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)。

## 4. 仅使用 IDC 的用户

`y-IDC`（`:21000`）是唯一自带完整管理后台（`web/dist`）的中心节点，独立运行无需任何其它服务：维护资源库与菜单、门店/机位授权、更新包、运维报表，并通过 `NETBAR_DESKTOP_UPDATES_DIR`（默认 `<data>/desktop-updates`）挂载签名桌面更新通道。

- 配置要点（`y-IDC/y-IDC.json`）：`data` / `db` 指向独立目录，首次使用立即修改 `admin-pass`（默认 `admin123`）与 `server-secrets`；仅本机用 `127.0.0.1:21000`，局域网用 `:21000`。
- 启动：`(cd y-IDC && go build -o bin/y-IDC ./cmd/y-IDC && ./bin/y-IDC)`；管理后台 `http://127.0.0.1:21000`。
- 验收：`GET /health`、`POST /api/login`、`GET /api/manifest`、`GET /api/desktop-updates/manifest.json?channel=stable`。
- 适用性：个人私有资源库、授权中心、或桌面端更新发布节点；发布签名更新清单见 [DESKTOP-UPDATE.md](DESKTOP-UPDATE.md)。如果只想无盘启动或只想本地看板，IDC 并非必需。

## 5. 仅使用 portal-ui 的用户

`portal-ui`（`:22000`）单机模式只需把 `server-id` 置空（见 `y-server/portal-ui/internal/idcreport/reporter.go:61`）：此时不向 IDC 登录、不做启动授权校验，也不启用收银授权闸门。它仍提供 `/status` 连接拓扑、`/api/bootstrap` 菜单与皮肤、分组管理、事件/指令与本地缓存资源。

- 配置要点：`server-id: ""`，`idc` 可留默认或置空；`db`、`cache`、`updates-dir` 用相对路径；`auth-mode: "compat"` 可本地演示扫码登录。
- 启动：`(cd y-server/portal-ui && go build -o bin/portal-ui . && ./bin/portal-ui)`；看板 `http://127.0.0.1:22000/status`。
- 边界：启动时 `p.Sync()` 会尝试拉取 IDC `/api/manifest`，失败后进入离线回退，仅使用 `cache/manifest.json` 已缓存的菜单与资源（`docs/PORTAL-AUTH.md` §10）。因此「仅 portal-ui」适合本地看板、分组配置与离线菜单浏览；要获取或更新实际资源，仍需 IDC 或预先填充缓存。

## 6. 仅使用客户端的用户

客户端侧程序可以只装在一台机器上，连远端服务端；它们**彼此之间不互相依赖**，但各自有明确的上游：

| 客户端 | 本机作用 | 必须上游 | 适用性与边界 |
|---|---|---|---|
| `c-guardian` + `c-ui` | 守护服务（`:23000`，会话、指令、事件队列、看门狗、Windows 服务）+ 顾客机界面（游戏菜单/搜索/挂机锁/扫码登录） | `portal-ui`（bootstrap 菜单与游戏白名单）；资源文件可来自本地 `games-root`/`apps-root` | 最完整的「瘦客户端」组合；无 portal 时守护服务能启动，但游戏白名单为空、不能启动游戏 |
| `c-diskless` | 无盘引导代理（`:23002`）+ 本机 iSCSI 虚拟盘（`127.0.0.1:3260`） | `disklessd`（`:22005`） | 顾客机已装系统但需挂载无盘差分盘时使用；详见 §2.3 |
| `c-patcher` | 补丁与广告配置代理（`:23001`），P2P 分发补丁 | `portal-ui` 拉取配置，其他 `c-patcher` 节点参与 P2P | 轻量补充组件，单独运行无法决定补丁内容；见 [PATCH-SERVICE.md](PATCH-SERVICE.md) |
| `cashier` + `cashier-ui` | 收银台前端（`:24000`）与窗口 | `cashierd`（`:22001`） | 仅作收银操作终端；代理呼叫与远程锁机还需 `portal-ui` |

配置要点：`c-guardian.json` 的 `portal` 指向门店/远端门户、`machine-id` 逐机唯一、`watch-ui` 指向 `c-ui` 可执行程序；`c-ui.json` 的 `base` 指向本机 `c-guardian`（`127.0.0.1:23000`），`portal` 指向门户；`c-guardian` 只允许绑定 `127.0.0.1`。收银端见 [CASHIER-CONSOLE.md](CASHIER-CONSOLE.md)。

## 7. 其他合理场景

用户列为主场景之外，还有以下单机独立用途同样成立，按必要性补充：

### 7.1 仅计费/收银

`cashierd`（`:22001`）+ `cashier`（`:24000`，可选 `cashier-ui`）：费率规则、上下机、会员钱包、实名记录、押金、订单与班次报表全部在 `cashierd` 的 SQLite 内闭环，不依赖 IDC 与门户。只有当需要呼叫事件、远程锁机、客户机列表代理时才接入 `portal-ui`（对应端点在 portal 不可达时返回 502）。配置：`cashierd.json` 的 `portal` 可留空，`cashier.json` 的 `admin-pass` 禁止使用 `admin123`（生产环境启动阻断）。

### 7.2 仅客户机管理

`clientmgrd`（`:22002`）独立 SQLite，提供 `GET /api/machines`、`POST /api/machines/heartbeat`、`POST /api/commands`、`GET /api/commands/stats` 与指令 ack/result。适合已有前端或自动化脚本只想管理机位与指令队列的场景；无其它服务依赖。

### 7.3 仅广告与补丁配置代理

`plugind`（`:22003`）提供 `GET /api/patches/config`、`GET /api/marketing/overview` 与 `POST /api/marketing/ad-slots`，`portal` 指向 `portal-ui` 做同步。单独部署可作为独立配置接口，但没有 `portal-ui` 或客户端消费时业务价值有限。

## 8. 通用局域网与安全规则

- 本文各场景默认配置多为 `127.0.0.1:<端口>`；局域网访问时把对应服务 `addr` 改为 `:端口`，并放行防火墙入站端口（无盘另需 UDP `67`/`69` 与 TCP `3260`）。
- 首次暴露到局域网前必须修改默认凭据：`y-IDC.json` 的 `admin-pass` / `server-secrets`、`cashier.json` 的 `admin-pass`（禁止 `admin123`）、`portal-ui.json` 的 `server-secret` 与 `resource-layer3d.json` 的 `secret`。见 [PORTAL-AUTH.md](PORTAL-AUTH.md)。
- `disklessd` 的管理接口当前无鉴权，不要暴露到公网；仅本机/可信内网使用。
- `portal-ui` 单机模式不要填写 `server-id`，否则会触发 IDC 授权校验与启动阻断。

## 9. 数据备份与排障

- 备份：按场景打包对应进程的 `data/`（母盘与差分在 `y-server/disklessd/data/`，IDC 在 `y-IDC/data/`，门户在 `y-server/portal-ui/data/` 与 `cache/`，三层更新在 `y-server/resource-layer3d/data/`，计费在 `y-server/cashierd/data/`）。SQLite 处于 WAL 时建议先停服或用 `common/go/cmd/dbbackup -once` 做一致快照，见 [RUNBOOK.md](RUNBOOK.md) §2.1。
- 排障：先运行 `go run ./common/go/cmd/configcheck` 校验配置与端口，再看各进程日志；无盘与 iPXE 见 [DISKLESS-CONFIG.md](DISKLESS-CONFIG.md)，通用症状见 [TROUBLESHOOTING.md](TROUBLESHOOTING.md)。
