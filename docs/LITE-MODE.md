# 单机轻量模式（LITE-MODE）

「个人多设备」不是一套固定进程清单，而是**按实际用途裁剪的单机部署**。本文先梳理单机轻量模式的意义与各档位边界，再给出「仅使用无盘」的最少部署做法，最后说明当前 `scripts/start-lite.sh` 一键包承担的角色。

## 1. 单机轻量模式的意义：先选业务，再选进程

面向个人多设备、实验室与小型场馆，单机部署的价值是**用尽量少的进程、SQLite 与相对路径跑通自己真正需要的那一段业务**，不强制引入 MySQL、Docker、IDC 机房与门店收银。

但当前 `scripts/start-lite.sh` 一键启动的 7 个进程，明确**不启动** `resource-layer3d`（游戏同步）、`disklessd`（无盘）、`c-diskless`、`c-patcher`、`c-ui`：

| 进程 | 在当前一键包里的作用 | 什么时候才真的需要 |
|---|---|---|
| `y-IDC` | 资源库、门店授权与桌面更新通道；`portal-ui` 配置了 `server-id` 与 `idc` 时启动会调用 IDC `/api/server/license/check`，无授权直接阻断启动，所以脚本先登录 IDC 为 `portal-01` 签发长期授权 | 需要集中资源库、门店授权或桌面端更新通道时；仅无盘、仅本地门户可完全不要 |
| `cashierd` + `cashier` | 计费、会员钱包、实名记录与收银台页面 | 需要按机位计费、开卡充值、实名核验时；仅无盘或仅软件分发不需要 |
| `portal-ui` | 门户聚合、连接拓扑 `/status`、分组管理与无盘授权 `/api/diskless/auth` | 需要多端看板、机位分组授权或客户端 bootstrap 时 |
| `clientmgrd` / `plugind` / `c-guardian` | 客户机列表与指令队列、广告位与补丁配置代理、本机守护服务 | 需要客户机管控闭环时 |

也就是说，**当前一键包交付的是「门店授权 → 门户 → 守护 → 收银」的管控闭环演示，而不是无盘或软件分发的业务闭环**。早先文档把它笼统描述为「单机跑通软件分发与管控闭环」，容易让人误以为装了 IDC 和收银就能用无盘或分发游戏。对个人用户，应按需求选择档位：

| 需求档位 | 最少进程 | 需要 IDC | 需要收银 | 说明 |
|---|---|---|---|---|
| **仅无盘**（PXE/iSCSI、母盘共享、差分回写、秒级还原） | `disklessd`（可选 `c-diskless`） | 否 | 否 | `strict-auth: false` 独立运行，见 §2 |
| **无盘 + 机位分组/授权/看板** | `disklessd` + `portal-ui` | 否（`server-id: ""` 单机模式） | 否 | `strict-auth: true`，由 portal `/api/diskless/auth` 授权 |
| **无盘 + 计费/实名/会员** | 上一档 + `cashierd` + `cashier` | 否 | 是 | 门店收银场景，仍可脱离 IDC |
| **单机门店全链路演示**（当前一键包） | 7 个进程 | 是 | 是 | `bash scripts/start-lite.sh`，含自动签发授权 |

> 结论：IDC 负责「集中资源与授权」，收银负责「计费与实名」，两者都不是无盘的前置条件；只使用无盘的用户不必启动它们。

## 2. 仅使用无盘的用户（最少部署）

### 2.1 组件与依赖

- `disklessd`（`y-server/disklessd`，HTTP `:22005`）：母盘只读共享、每机位差分回写、秒级还原、iSCSI target（TCP `:3260`）、ProxyDHCP（UDP `:67`）、TFTP（UDP `:69`）与 HTTP 引导脚本 `/boot/script`；**无数据库**，母盘与会话状态全部落在 `data/`。
- `c-diskless`（`y-client/nbclient/c-diskless`，`:23002`，可选）：顾客机引导代理，提供本机 HTTP 块接口与本机 iSCSI 虚拟盘；若顾客机直接用系统 iSCSI 发起端连接 `disklessd`，可不部署。
- **不需要** `y-IDC`、`portal-ui`、`cashierd`、`cashier`、`clientmgrd`、`plugind`、`c-guardian`、`resource-layer3d`。

能够独立运行的关键开关是 `disklessd.json` 的 `strict-auth: false` 且 `portal: ""`：挂载会话时 `checkAuth` 在 portal 不可达或响应解析失败时直接放行（见 `y-server/disklessd/internal/server/server.go:350`），因此不需要启动 portal-ui 或 IDC。

### 2.2 配置与启动

1. 获取程序：从 `dist/y-server-<版本>-windows-<架构>.zip`（Linux 为 `.tar.gz`）取出 `disklessd` 与 `disklessd.json`；或在源码目录编译：
   ```bash
   (cd y-server/disklessd && go build -o bin/disklessd ./cmd/disklessd)
   ```
2. 下载 iPXE 引导固件到 `boot-dir`：
   ```bash
   bash scripts/fetch-ipxe.sh y-server/disklessd/data/boot
   ```
3. 编辑 `disklessd.json`（局域网示例，假设无盘服务器 IP 为 `192.168.1.10`）：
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
   - `chunk` 一旦有母盘/会话就不要再改，否则块偏移与已有会话不一致；`machine-images` 用于给不同机位指定不同母盘，机位 ID 取自 iSCSI 发起端 IQN 前缀后的部分或 PXE 机位参数。
   - 只验本机可保留 `127.0.0.1:22005` 与 `127.0.0.1:3260`，并把 `pxe-addr` / `tftp-addr` 置空；Linux 绑定 UDP `67`/`69` 需 root 或 `CAP_NET_BIND_SERVICE`。
4. 启动（Windows）：
   ```powershell
   cd D:\netbar\y-server\disklessd
   .\disklessd.exe
   ```
   Linux/macOS：`cd y-server/disklessd && ./bin/disklessd`。
5. 导入可引导母盘（制作流程见 [DISKLESS-IMAGE.md](DISKLESS-IMAGE.md)；`source` 是无盘服务器本机路径）：
   ```bash
   curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"name":"win11-lab","source":"D:\\images\\win11.img"}' \
     http://127.0.0.1:22005/api/images
   ```
   仅做块协议冒烟时可用 `{"name":"test-img","size_gb":8}` 建空白稀疏母盘（不可引导）。
6. 放行防火墙：TCP `22005`（HTTP 与引导脚本）、TCP `3260`（iSCSI）、UDP `67`（ProxyDHCP）与 `69`（TFTP）。PXE 需与顾客机同一广播域，IP 由现有 DHCP 分配（ProxyDHCP 只下发引导信息，不分配 IP）。

### 2.3 顾客机接入与验收

- **PXE/iPXE 真无盘启动**：顾客机网卡 PXE 启动 → ProxyDHCP（UDP 67）下发 iPXE → TFTP（UDP 69）取固件 → `GET /boot/script` 生成 `sanboot iscsi:<服务器IP>::3260:0:iqn.2024-01.netbar:diskless` → 按发起端 IQN 解析机位并挂载该机位差分盘。机位映射可写在 `boot-dir/machines.json`（如 `{"aa:bb:cc:dd:ee:ff":"PC-01"}`），否则按 `boot-machine-prefix` + MAC 推导。
- **已有系统挂载为虚拟盘**：Windows「iSCSI 发起程序」或 Linux `open-iscsi` 连接 `192.168.1.10:3260`，目标 `iqn.2024-01.netbar:diskless`，发起端 IQN 设为 `iqn.2024-01.netbar:PC-01`；也可在顾客机运行 `c-diskless`（`c-diskless.json` 的 `diskless` 指向 `http://192.168.1.10:22005`，`machine-id` 为 `PC-01`），通过本机的 `127.0.0.1:3260` 虚拟盘消费。

验收命令（在无盘服务器本机执行）：
```bash
curl --noproxy '*' http://127.0.0.1:22005/health
curl --noproxy '*' http://127.0.0.1:22005/api/status
curl --noproxy '*' "http://127.0.0.1:22005/boot/script?machine_id=PC-01"
curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"PC-01"}' http://127.0.0.1:22005/api/session
```
对返回的 `session.id` 写入差分块后调用 `POST /api/session/{sid}/reset`，可验证秒级还原；完整引导配置与 QEMU 虚拟机测试见 [DISKLESS-CONFIG.md](DISKLESS-CONFIG.md) 与 [DISKLESS-VM-TEST.md](DISKLESS-VM-TEST.md)。

> 安全提醒：`strict-auth: false` 不做机位授权校验，且镜像/会话管理接口当前无鉴权，仅适合可信内网或本机验证。需要机位授权与看板时，启动 `portal-ui`（`server-id: ""` 单机模式，无需 IDC）并把 `strict-auth` 改为 `true`；不要把 `:22005` 直接暴露到公网。

## 3. 一键启动门店管控闭环演示（7 进程档位）

以下命令与配置仅针对 §1 的「单机门店全链路演示」档位；仅用无盘请按 §2 操作。

```bash
bash scripts/start-lite.sh            # 首次自动编译，前台运行，Ctrl+C 自动清理
bash scripts/start-lite.sh --rebuild  # 强制重新编译后启动
bash scripts/stop-lite.sh             # 按 PID 文件停止（若在另一终端启动）
```

| 组件 | 端口 | 作用 |
|---|---|---|
| `y-IDC` | `21000` | 资源库、授权、管理后台（内嵌 `web/dist`）、桌面端更新通道 |
| `cashierd` | `22001` | 计费、会员钱包、实名记录 |
| `clientmgrd` | `22002` | 客户机列表与指令队列 |
| `plugind` | `22003` | 广告位与补丁配置代理 |
| `portal-ui` | `22000` | 门户中心聚合、连接拓扑 `/status`、服务看板 |
| `c-guardian` | `23000` | 本机守护服务（机位 `LITE-PC-01`） |
| `cashier` | `24000` | 收银端页面与代理 API |

- 配置模板在 `deploy/lite/config/`，启动时复制到 `deploy/lite/run/`；所有 SQLite 数据库、缓存、令牌与日志副本都集中在 `deploy/lite/run/`，可用 `NETBAR_LITE_RUN` 覆盖，不污染开发/演示数据。
- 服务日志写入 `${NETBAR_LOG:-/tmp/netbar}/lite-<组件>.log`。
- 启动顺序：先起 `y-IDC` 并为 `portal-01` 自动签发长期授权，再启动其余 6 个服务，避免 `portal-ui` 的授权门禁阻断启动。
- 启动后访问：IDC 管理后台 `http://127.0.0.1:21000`（默认 `admin` / `admin123`）、门户中心 `http://127.0.0.1:22000/status`、收银端 `http://127.0.0.1:24000`（默认 `admin` / `lite123456`，`cashier.json` 禁止使用 `admin123`）。

## 4. 局域网多设备访问（7 进程档位）

默认绑定 `127.0.0.1` 仅限本机；要让手机或其他电脑访问，在 `deploy/lite/run/` 的配置副本中改为本机局域网 IP（例如 `192.168.1.10`）：

1. `y-IDC.json`：`addr` 改为 `:21000`，**修改 `admin-pass`** 与 `server-secrets`。
2. `portal-ui.json`：`addr` 改为 `:22000`，`idc` 改为 `http://192.168.1.10:21000`，`portal-ui` 改为 `http://192.168.1.10:22000`，`server-secret` 与 IDC 一致。
3. `cashierd.json` / `clientmgrd.json` / `plugind.json` / `cashier.json`：`addr` 改为 `:22001`…`:24000`；`c-guardian.json` 的 `portal` 改为 `http://192.168.1.10:22000`，并为每台设备设置唯一 `machine-id`。
4. 重启并放行防火墙入站端口；其它设备访问 `http://192.168.1.10:21000` 与 `:22000`。

> 局域网暴露时务必修改 `admin123`、`lite123456` 与 `netbar-secret` 等默认凭据，见 [docs/PORTAL-AUTH.md](PORTAL-AUTH.md)。仅用无盘时的局域网配置见 §2.2。

## 5. 入门包

执行 `bash scripts/package.sh` 会生成 `dist/netbar-lite-<版本>.zip`，对应 §3 的 **7 进程档位**：包含 7 个最小 Go 程序、`config/` 模板、`start-lite.sh` / `stop-lite.sh` 与本说明；解压后直接 `bash start-lite.sh` 即可，无需 Go 编译环境。入门包是独立体验归档，不作为 IDC 更新包目标，也不计入 GitHub Release 规范附件。

仅使用无盘的用户取 `dist/y-server-<版本>-<系统>-<架构>.zip`（或 `.tar.gz`）中的 `disklessd` 与 `disklessd.json` 即可，无需入门包里的 IDC、收银与守护程序。

## 6. 数据备份与排障

- 备份：7 进程档位打包 `deploy/lite/run/data/`（SQLite 处于 WAL 时建议先停止服务或用 `common/go/cmd/dbbackup -once` 做一致快照），见 [RUNBOOK.md](RUNBOOK.md) §2.1；仅无盘档位备份 `y-server/disklessd/data/`（母盘与会话差分）。
- 启动失败：查看 `NETBAR_LOG/lite-<组件>.log`、端口占用与 `go run ./common/go/cmd/configcheck`；无盘启动、iPXE 与客户端挂载问题见 [DISKLESS-CONFIG.md](DISKLESS-CONFIG.md) 与 [TROUBLESHOOTING.md](TROUBLESHOOTING.md)。
