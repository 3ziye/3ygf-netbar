# 按角色部署指南（选包 · 机器 · 配置 · 安装顺序）

本文回答一个实际问题：**从 GitHub Release 下载哪些文件、放到哪台机器、改哪些配置、按什么顺序启动**。附件命名与校验规范见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)，本地打包与产物结构见 [PACKAGING.md](./PACKAGING.md)，各程序配置与接口细节见 [RUNNING.md](./RUNNING.md)，默认端口与防火墙见 [PORTS.md](./PORTS.md)。

> 以 0.6.0 发布产物为例；实际下载时把版本号替换为 Release 标签版本。

## 1. 部署总览与先后顺序

一套完整门店至少涉及 4 类机器：**IDC 中心机房（总部）1 台 → 门店服务器 1 台（可加 1 台无盘服务器）→ 收银机 ≥1 台、顾客机 N 台**；微信小程序另行发布。

```mermaid
flowchart LR
    IDC["IDC 中心机房<br/>附件：y-IDC-*（zip/tar.gz）<br/>y-IDC :21000 管理后台 / 资源库 / 授权 / 更新包"]
    SRV["门店服务器<br/>附件：y-server-*（zip/tar.gz）<br/>portal-ui :22000 · cashierd :22001<br/>clientmgrd :22002 · plugind :22003 · layer3d :22004"]
    DSK["无盘服务器（可选，可同门店服务器）<br/>附件：同 y-server-* 归档内 disklessd/<br/>disklessd :22005 · iSCSI :3260 · PXE/TFTP 67,69"]
    CASHIER["收银机<br/>附件：y-client-* 归档内 cashier/<br/>+ cashier-ui-*-setup.exe/.deb/.dmg（可选）<br/>cashier :24000 + cashier-ui"]
    CLIENT["顾客机<br/>附件：y-client-* 归档内 nbclient/<br/>+ c-ui-*-setup.exe/.deb/.dmg（可选）<br/>c-guardian :23000 · c-patcher :23001 · c-ui<br/>无盘另加 c-diskless :23002"]
    WX["微信小程序<br/>附件：y-mobile-*.zip 源码"]

    IDC -->|"资源/更新包下发（HTTP）"| SRV
    SRV -->|"授权校验 / 机器与更新上报（HTTP）"| IDC
    SRV -->|"cashierd :22001：计费/会员/指令代理（HTTP）"| CASHIER
    SRV -->|"portal-ui :22000：菜单/登录/会话/心跳/补丁（HTTP）"| CLIENT
    DSK -->|"挂载前授权 /api/diskless/auth（HTTP）"| SRV
    SRV -->|"汇总 diskless 状态（HTTP）"| DSK
    DSK -.->|"无盘引导/块协议：HTTP :22005 · iSCSI :3260 · PXE 67/69"| CLIENT
    WX -.->|"扫码登录确认（经门店 portal-ui）"| SRV
```

推荐安装顺序（后一步依赖前一步的地址与密钥）：

1. **IDC**：解压 `y-IDC` → 改 `y-IDC.json`（管理员口令、`server-secrets`）→ 启动并打开 `:21000` 管理后台 → 上传游戏资源/更新包 → 为门店 `server_id` 签发授权。
2. **门店服务端**：解压 `y-server` → 改 `portal-ui.json` 与各业务模块 JSON（IDC 地址、`server-id`/`server-secret`）→ 先启动业务模块，再启动 `portal-ui` → 用 `:22000/health`、`/api/license`、`/status` 验证；需要无盘时再准备 `disklessd` 母盘与引导文件。
3. **收银机**：从 `y-client` 归档取 `cashier/`，改 `cashier.json` 指向门店 `cashierd` → 启动 `cashier` → 安装/运行收银台界面 `cashier-ui`（或直接用浏览器打开 `:24000`）。
4. **顾客机**：从 `y-client` 归档取 `nbclient/`（`c-guardian`、`c-patcher`、`c-ui`，无盘店加 `c-diskless`）→ **逐台**改 `machine-id`、门店 `portal` 地址 → 启动并验证；无盘机先 `c-diskless` 再守护/界面。
5. **微信小程序 / H5 / Android（可选）**：解压 `y-mobile` 源码执行 `npm install && npm run build:weapp`，用微信开发者工具导入目录（`miniprogramRoot` 指向 `dist/weapp/`）并发布；H5 执行 `npm run build:h5` 后用 `bash scripts/build-mobile-h5.sh` 同步到 y-IDC 托管 `/m/`（公网扫码兜底入口 `/m/scan`）；Android APK 用 `y-mobile/android/` 工程构建（`npx cap sync android && cd android && ./gradlew assembleDebug`，见 `docs/PACKAGING.md` §3）。
6. **升级**：用 `y-IDC` / `y-client` / `y-server` 更新包经 IDC「特殊资源 → 更新包」下发，见 §7。

## 2. 角色 → 下载哪些附件 → 装到哪台机器 → 改什么

### 2.1 选择表

| 角色 / 机器 | Release 下载附件 | 解压/安装后运行什么 | 必改配置（相对程序同目录） |
|---|---|---|---|
| **总部运维（IDC 机房，1 台）** | `y-IDC-<v>-windows-amd64.zip` / `y-IDC-<v>-linux-amd64.tar.gz` / `y-IDC-<v>-darwin-arm64.zip` 三选一 | `y-IDC`（内嵌管理后台，监听 `:21000`） | `y-IDC.json`：`admin-pass`（替换 `admin123`）、`server-secrets`（门店 `server_id:secret` 列表）、`data`/`db` 或 `dsn`、`addr`（对外暴露时按需） |
| **门店服务器运维（门店服务器 1 台，可另加无盘机）** | `y-server-<v>-windows-amd64.zip` / `y-server-<v>-linux-amd64.tar.gz` / `y-server-<v>-darwin-arm64.zip` 三选一 | `portal-ui`（门户中心 `:22000`，绿色版含看板）、`cashierd` `:22001`、`clientmgrd` `:22002`、`plugind` `:22003`、`resource-layer3d` `:22004`、`disklessd` `:22005` | `portal-ui.json`：`idc`、`server-id`（默认 `portal-01`）、`server-secret`（与 IDC `server-secrets` 对应）；`cashierd.json`/`plugind.json` 的 `portal`；`resource-layer3d.json`：`idc`、`server-id`（默认 `layer3-01`）、`secret`；`disklessd.json`：`portal`、`addr`、`data`、iSCSI/PXE 项（无盘时） |
| **店长 / 服务端看板（可选，装在办公电脑）** | `portal-ui-<v>-<os>-<arch>-setup.exe` / `portal-ui-<v>-linux-amd64.deb` / `portal-ui-<v>-darwin-arm64.dmg` | 桌面看板 `portal-ui`（只是看板界面，**不替代** `y-server` 服务端归档） | `portal-ui.json`：`portal-ui`/`addr` 指向门店门户中心地址（默认本机 `127.0.0.1:22000`，远程看板改成 `http://<门店服务器IP>:22000`） |
| **收银员（收银机，前台 Windows 为主）** | 业务服务：`y-client-<v>-windows-amd64.zip`（或 Linux 对应包）里的 `cashier/`；界面：`cashier-ui-<v>-<os>-<arch>-setup.exe`（推荐安装版）或同归档里的 `cashier/ui/cashier-ui(.exe|.zip)` 便携版 | `cashier`（监听 `:24000`，内嵌收银台网页）；`cashier-ui` 桌面窗口（可选） | `cashier.json`：`addr`（`:24000`）、`cashierd`（`http://<门店服务器IP>:22001`）；`cashier-ui.json`：`base`（`http://127.0.0.1:24000`，若 `cashier` 在别处则填其地址） |
| **顾客机（网吧终端，每台）** | `y-client-<v>-<os>-<arch>` 组件归档中的 `nbclient/`；界面可选 `c-ui-<v>-<os>-<arch>-setup.exe` 安装版或归档内 `nbclient/c-ui/c-ui` 便携版 | `c-guardian`（必装，`:23000`）、`c-patcher`（补丁，建议装）、`c-ui`（游戏菜单界面）、`c-diskless`（仅无盘顾客机，`:23002`） | 每台 `c-guardian.json`：`machine-id`（唯一机位）、`portal`（`http://<门店服务器IP>:22000`）、`token-file`、`games-root`/`apps-root`；`c-ui.json`：`base`（`http://127.0.0.1:23000`）、`portal`、`token-file`（与 guardian 一致）；`c-patcher.json`：`portal`、`peer-addr`（可选 `peers`）；无盘 `c-diskless.json`：`machine-id`、`diskless`（`http://<无盘服务器IP>:22005`） |
| **移动端 / 小程序维护** | `y-mobile-<v>.zip`（平台无关源码包） | 微信开发者工具导入源码，配置 AppID 与服务端地址后上传发布 | 小程序工程配置与后端地址（非 PC 程序，不需解压到服务器运行） |
| **发布 / 升级运维** | `SHA256SUMS.txt` 校验；升级使用仓库打包生成的 `dist/packages/y-{IDC,client,server}-<v>.zip`（或 Deploy workflow 自动上传到 IDC） | IDC「特殊资源 → 更新包」→ 同步；`portal-ui` 落盘 `<updates>/<target>/<version>/` | 无需改配置；运维停服替换程序并保留各端 JSON 与 `data/` |

补充说明：

- **收银机和顾客机共用 `y-client` 归档，但不是同一形态**：收银机只部署 `cashier/`（业务进程 + 收银台界面/网页），**不要**装 `c-guardian`/`c-ui`；顾客机只部署 `nbclient/`，**不要**装 `cashier`。
- **看板 UI 与门户中心是两件事**：`y-server` 归档里的 `y-server/portal-ui/portal-ui` 绿色版同时提供门户中心 HTTP 后端与看板；`portal-ui-*-setup.exe/.deb/.dmg` 只是可选的桌面看板窗口，看板需要能访问门店门户中心 `:22000`。
- **无盘服务器可独立机器**：不把 `disklessd` 与 `portal-ui` 放同一台时，`disklessd.json` 的 `portal` 填门店服务器 `:22000`，`portal-ui.json` 的 `diskless` 填无盘机 `:22005`；顾客机 `c-diskless.json` 的 `diskless` 填无盘机地址。

### 2.2 平台/架构对应关系

| 主机系统与架构 | 组件归档后缀 | 分端安装包 | 说明 |
|---|---|---|---|
| Windows x64 | `-windows-amd64.zip` | `-windows-amd64-setup.exe`（NSIS） | 网吧主力平台；程序带 VERSIONINFO，安装包带自签名签名 |
| Linux x64 | `-linux-amd64.tar.gz` | `-linux-amd64.deb` | 组件归档内为原生 ELF；界面需目标机安装 GTK4/WebKitGTK 系统库（见 [PACKAGING.md](./PACKAGING.md)） |
| macOS Apple Silicon（M 系列） | `-darwin-arm64.zip` | `-darwin-arm64.dmg` | 当前仅发布 `darwin-arm64`；Intel Mac 需从源码构建 |
| Windows ARM64 / x86、Linux ARM64、macOS Intel | 未发布 Release 附件 | 无 | 可由 `build.yml` 交叉编译 Go 程序（`SKIP_INSTALLERS=1`）自行产出 |

## 3. 详细部署步骤

### 3.1 IDC 中心机房

> **容器化部署（可选）**：IDC 也可直接使用 GitHub Packages 发布的镜像 `ghcr.io/3ziye/3yy/idc:0.6.0`，通过 `docker/docker-compose.yml` 执行 `docker compose up -d` 启动；数据卷挂在 `/data`，宿主机端口默认映射 `21000`，环境变量与备份升级见 **[docker/README.md](../docker/README.md)**。以下为绿色归档部署方式。

```bash
# 例：Linux x64（Windows 解压 zip 到 D:\netbar\y-IDC，运行 y-IDC.exe）
mkdir -p /opt/netbar/idc && tar -xzf y-IDC-0.6.0-linux-amd64.tar.gz -C /opt/netbar/idc
cd /opt/netbar/idc && ./y-IDC -config y-IDC.json
```

`y-IDC.json` 关键项（完整说明见 [RUNNING.md](./RUNNING.md) §3）：

```json
{
  "addr": ":21000",
  "data": "data",
  "db": "data/idcd.db",
  "dsn": "",
  "admin-user": "admin",
  "admin-pass": "改成强口令",
  "server-secrets": "portal-01:门店1强密钥,layer3-01:门店1强密钥",
  "demo": false
}
```

- `server-secrets` 是 `server_id:secret` 逗号列表；这里列出的 `server_id` 必须与门店 `portal-ui.json` 的 `server-id`、`resource-layer3d.json` 的 `server-id` 一致，密钥分别与 `portal-ui.json` 的 `server-secret`、`resource-layer3d.json` 的 `secret` 一致。仓库默认值是 `layer3-01:netbar-secret,portal-01:netbar-secret`（**生产必须替换**）。
- 多门店时每店使用不同的 `portal-<n>` / `layer3-<n>` ID 与密钥。
- 需要外网访问地址时在前面加 HTTPS 反向代理；数据库切换 MySQL 时填 `dsn`（见 [RUNNING.md](./RUNNING.md) §5）。
- 启动后在 IDC 后台或 curl 为门店签发授权（`server_id` 填门店 `portal-ui.json` 的 `server-id`）：

```bash
TOKEN=$(curl -s -H 'Content-Type: application/json' -d '{"username":"admin","password":"改成强口令"}' \
  http://<IDC地址>:21000/api/login | python -c "import json,sys;print(json.load(sys.stdin)['token'])")
curl -s -H "X-Admin-Token: $TOKEN" -H 'Content-Type: application/json' \
  -d '{"server_id":"portal-01","store_name":"示例网咖","seats":100,"modules":["billing","clientmgr","layer3"],"valid_until":"2027-12-31","grace_days":7}' \
  http://<IDC地址>:21000/api/licenses
```

- 在后台「资源中心」上传游戏、菜单与「特殊资源 → 更新包」（升级包见 §7）。

### 3.2 门店服务器

```bash
mkdir -p /opt/netbar/server && tar -xzf y-server-0.6.0-linux-amd64.tar.gz -C /opt/netbar/server
cd /opt/netbar/server     # 子目录：portal-ui/ cashierd/ clientmgrd/ plugind/ resource-layer3d/ disklessd/
```

需要修改的配置（键只列跨机/跨门店必须改的，其余保持默认或参考 [RUNNING.md](./RUNNING.md) §4 与 [DISKLESS-CONFIG.md](./DISKLESS-CONFIG.md)）：

| 文件 | 关键改动 |
|---|---|
| `portal-ui/portal-ui.json` | `idc` 改 `http://<IDC地址>:21000`；`server-id` 填 `portal-01`（或自定义且同步 IDC `server-secrets`）；`server-secret` 填该 ID 的密钥；`addr` 若需局域网访问用 `:22000`；`cashier`/`clientmgr`/`layer3`/`diskless` 默认指向同机端口，分机部署时改成对应地址；`updates-dir` 可选（默认 `cache` 同级 `updates`）；`qr-base` 用于扫码登录时填门店对外地址 |
| `cashierd/cashierd.json` | `portal` 填门户中心地址（默认同机 `http://127.0.0.1:22000`）；`db`/`dsn` 按数据存放调整 |
| `clientmgrd/clientmgrd.json` | 默认即可；集中数据库时填 `dsn` |
| `plugind/plugind.json` | `portal` 填门户中心地址 |
| `resource-layer3d/resource-layer3d.json` | `idc` 填 IDC 地址；`server-id` 填 `layer3-01`（或自定义且同步 IDC `server-secrets`）；`secret` 填该 ID 的密钥；`peer-url` 填门店对外可访问地址（同店多节点/中继时）；`peers` 可选直连对端（见 [THREE-LAYER-P2P.md](./THREE-LAYER-P2P.md)） |
| `disklessd/disklessd.json`（无盘时） | `portal` 填门户中心地址；`addr` 改为 `:22005`（默认 `127.0.0.1:22005` 只允许本机访问）；`data`、`boot-dir` 按实际磁盘路径；`boot-http` 填顾客机可达的 `http://<无盘服务器IP>:22005`（留空自动探测）；iSCSI/PXE/CHAP 项见 [DISKLESS-CONFIG.md](./DISKLESS-CONFIG.md) |

启动顺序（建议用 systemd / 服务管理器常驻；Windows 可直接各目录双击或用计划任务）：

```bash
cd /opt/netbar/server
(cd cashierd   && ./cashierd   > /var/log/netbar-cashierd.log 2>&1 &)
(cd clientmgrd && ./clientmgrd > /var/log/netbar-clientmgrd.log 2>&1 &)
(cd plugind    && ./plugind    > /var/log/netbar-plugind.log 2>&1 &)
(cd resource-layer3d && ./resource-layer3d > /var/log/netbar-layer3d.log 2>&1 &)
(cd disklessd  && sudo ./disklessd > /var/log/netbar-disklessd.log 2>&1 &)  # 可选；Linux 绑定 67/69 需 root 或 setcap
(cd portal-ui  && ./portal-ui  > /var/log/netbar-portal-ui.log 2>&1 &)       # 最后启动，聚合各模块
```

验证：

```bash
curl http://127.0.0.1:22001/health     # cashierd
curl http://127.0.0.1:22002/health     # clientmgrd
curl http://127.0.0.1:22003/health     # plugind
curl http://127.0.0.1:22004/health    # resource-layer3d（同步节点需能连 IDC）
curl http://127.0.0.1:22005/health     # disklessd（无盘时）
curl http://127.0.0.1:22000/api/license   # 门店授权校验结果
curl http://127.0.0.1:22000/api/modules   # 各模块连接状态
# 浏览器打开 http://<门店服务器>:22000/status 查看拓扑
```

无盘店还需：准备母盘（[DISKLESS-IMAGE.md](./DISKLESS-IMAGE.md)）、iPXE 固件放 `boot-dir`（`bash scripts/fetch-ipxe.sh` 或手工下载 `undionly.kpxe`/`ipxe.efi`）、在门户中心配置分组 `disk_image` 与机位成员（[DISKLESS-CONFIG.md](./DISKLESS-CONFIG.md)）。

### 3.3 收银机

只需 `y-client` 归档中的 `cashier/` 目录（Linux 解压 `tar -xzf y-client-0.6.0-linux-amd64.tar.gz cashier`；Windows 解压 zip 后保留 `y-client\cashier\`）：

```json
// cashier/cashier.json（收银机本机业务进程）
{ "addr": ":24000", "cashierd": "http://192.168.1.10:22001" }
```

```json
// cashier/ui/cashier-ui.json 或安装版同目录的 cashier-ui.json
{ "base": "http://127.0.0.1:24000" }
```

1. 启动 `cashier`（`cashier.exe` / `./cashier`，读取同目录 `cashier.json`）。
2. 收银台界面二选一：
   - **安装版**：运行 `cashier-ui-<v>-windows-amd64-setup.exe`（Linux `sudo apt install ./cashier-ui-<v>-linux-amd64.deb`；macOS 打开 dmg 拖入 Applications）。安装包不保证自动写入 JSON 配置：把 `cashier-ui.json` 放到程序可读取位置（Windows 安装目录 exe 同目录、macOS `.app/Contents/`），或启动时用 `--config <文件>` / `--base http://<收银机>:24000` 指定。
   - **便携版**：使用归档内 `cashier/ui/cashier-ui`（Windows `.exe`、Linux ELF、macOS 解压 `cashier-ui.zip` 得 `.app`），配置 `cashier-ui.json` 放同目录（macOS 放 `.app/Contents/`）。
   - 也可不装桌面窗口：用浏览器打开 `http://<收银机IP>:24000/` 使用内嵌收银台网页。
3. 验证：浏览器打开收银台能加载机位/费率，`cashier` 只连接 `cashierd`，不需要直连 `portal-ui` 或数据库。

### 3.4 顾客机

从 `y-client` 归档中取 `nbclient/`（Windows zip 解压后为 `y-client\nbclient\`，Linux 归档内为 `nbclient/`），放到顾客机固定目录（如 `D:\netbar\y-client\nbclient`）。每台机器需要修改（示例）：

```json
// c-guardian/c-guardian.json：每台 machine-id 唯一，portal 指向门店服务器
{
  "addr": "127.0.0.1:23000",
  "portal": "http://192.168.1.10:22000",
  "machine-id": "A01",
  "token-file": "",
  "data": "data",
  "games-root": "games",
  "apps-root": "apps",
  "watchdog": true,
  "watch-ui": "",
  "watch-ui-dir": "",
  "watch-patcher": ""
}
```

```json
// c-ui/c-ui.json（便携版；安装版放在程序可读取目录，用 --config 指定）
{
  "base": "http://127.0.0.1:23000",
  "portal": "http://192.168.1.10:22000",
  "token-file": "",
  "lang": "zh-CN"
}
```

```json
// c-patcher/c-patcher.json（可选补丁通道）
{
  "peer-addr": ":23001",
  "portal": "http://192.168.1.10:22000",
  "peers": "",
  "poll": "1h",
  "data": "data",
  "db": "data/c-patcher.db",
  "dsn": "",
  "node-id": ""
}
```

```json
// c-diskless/c-diskless.json（仅无盘顾客机；普通有盘顾客机不装）
{
  "addr": "127.0.0.1:23002",
  "diskless": "http://192.168.1.20:22005",
  "machine-id": "A01",
  "image": "",
  "cache-mb": 64,
  "iscsi-addr": "127.0.0.1:3260",
  "iscsi-iqn": "iqn.2024-01.netbar:c-diskless"
}
```

- **`machine-id` 必须与门店门户中心分组/授权中的机位一致**（`c-guardian.json`、`c-diskless.json` 两台同机时填同一个值；无盘 PXE 启动时由 MAC 映射或 `PXE-<MAC>` 决定，见 [DISKLESS-CONFIG.md](./DISKLESS-CONFIG.md) §6）。
- `c-ui.json` 与 `c-guardian.json` 的 `token-file` 必须指向同一个文件或都留空使用默认位置，否则界面会显示「守护服务未就绪」。
- 如果 `c-ui` 用安装版（`c-ui-<v>-windows-amd64-setup.exe`）装到其他目录，需要把 `c-guardian.json` 的 `watch-ui` 指向安装后的 `c-ui.exe`、`watch-ui-dir` 指向其目录；更省事的做法是直接使用归档里的 `nbclient/c-ui/` 便携版，无需修改看门狗配置。

启动顺序：

```bash
# 无盘顾客机：先让 disklessd/portal-ui 就绪，再起 c-diskless
# 普通顾客机跳过这步
cd nbclient/c-diskless && ./c-diskless.exe    # Windows: c-diskless.exe

# 守护服务（生产推荐注册 Windows 服务，开机自动启动并由看门狗拉起 c-ui/c-patcher）
cd nbclient/c-guardian && ./c-guardian.exe -service install && ./c-guardian.exe -service start
# 调试/非 Windows：直接运行 c-guardian，c-ui 与 c-patcher 由看门狗自动拉起（需同目录）
cd nbclient/c-ui && ./c-ui.exe    # 便携版；未注册服务时手动启动
```

验证：`curl http://127.0.0.1:23000/health`；Windows 顾客机可在服务管理器看到 `NetBar Guardian`；顾客机界面显示菜单/登录，门店看板与 IDC「客户机」能看到该 `machine-id` 上线与版本。

### 3.5 微信小程序（可选）

`y-mobile-<v>.zip` 是移动端工程源码包（Taro 4 多端：微信小程序 + H5 + Capacitor Android 壳），解压后 `npm install && npm run build:weapp`，用微信开发者工具导入目录，按需填写 AppID、后端服务地址，上传体验版/正式版发布；H5 用 `npm run build:h5` 后 `bash scripts/build-mobile-h5.sh` 由 y-IDC 内嵌托管 `/m/`；Android APK 构建见 `docs/PACKAGING.md` §3。它不是 PC 程序，不需要解压到门店服务器运行；扫码登录链路配置见 [QR-LOGIN.md](./QR-LOGIN.md)。

## 4. Release 附件合理性评估与使用边界（0.6.0）

当前 Release 共 19 个规范附件 + `SHA256SUMS.txt`（20 个文件）：

| 附件组 | 内容 | 对应角色 |
|---|---|---|
| 9 个组件归档 | `y-IDC` / `y-client` / `y-server` × Windows `.zip`、Linux `.tar.gz`、macOS `.zip` | IDC 运维、门店运维、收银机与顾客机部署（绿色版，含程序 + 默认 JSON） |
| 9 个分端安装包 | `c-ui` / `cashier-ui` / `portal-ui` × `-setup.exe`、`.deb`、`.dmg` | 桌面界面首次安装（顾客机界面、收银台窗口、服务端看板窗口） |
| 1 个 `y-mobile` | 移动端源码（Taro 4，可构建微信小程序 / H5 / Android APK） | 移动端维护 |
| 1 个 `SHA256SUMS.txt` | 全部附件的 SHA-256 清单 | 所有下载者校验完整性 |

评估结论：**结构基本合理**，覆盖三种发布系统 × 四类组件/界面，命名与版本统一，安装包与“更新包”分离，`y-mobile` 只发布一份避免重复，组件归档同时是 Deploy workflow 的上传源；对网吧实际场景（Windows x64 为主、Linux x64 服务器）足够使用。需要注意的边界与已知缺口：

1. **平台范围有限**：macOS 只发布 Apple Silicon（`darwin-arm64`），Intel Mac 需源码自行构建；Windows 只发布 x64（无 arm64/x86 安装包）；Linux 只发布 x64（无 arm64）。这符合网吧主流 x64 硬件，但文档与 Release 页面应明确，不宣称全架构可用。
2. **服务端没有独立安装器**：`portal-ui` 后端、`cashierd`、`clientmgrd`、`plugind`、`resource-layer3d`、`disklessd` 目前以组件归档绿色目录部署（`TODO.md` 中的服务端安装器）。`portal-ui-*.exe/.deb/.dmg` 仅是桌面看板窗口，不包含门户中心后端，不能拿它代替 `y-server` 归档。
3. **安装包与配置文件分离**：NSIS/deb/dmg 安装界面后，配置不会自动随安装包写入（或需手动放置），默认连接 `127.0.0.1`；部署到真实网络时务必按 §3 把对应 JSON 放到程序可读取位置，或用 `--config` / `--base` 指定，否则界面会连不上服务。
4. **默认配置是开发值**：`admin/admin123`、`netbar-secret`、`netbar-cashier`、`127.0.0.1:22000` 等只适合单机试用；生产必须改口令/密钥/地址，无盘端口只允许内网访问（无盘管理接口目前无鉴权，见 [DISKLESS-CONFIG.md](./DISKLESS-CONFIG.md)）。
5. **签名与运行库**：Windows 安装包/程序为自签名证书（会提示未知发布者）；macOS 未公证（首次可能需右键打开）；Linux 界面不捆绑 GTK4/WebKitGTK，需目标机自行安装系统运行库。
6. **升级不走安装包**：安装包用于首次安装；后续版本升级应使用 `dist/packages` 生成的 `y-IDC`/`y-client`/`y-server` 更新包经 IDC「特殊资源 → 更新包」下发，`portal-ui` 只负责下载解压到 `updates/<target>/<version>/`，不会自动替换正在运行的程序（见 §7）。
7. **Release 页面不附带本仓库文档**：下载附件后请先阅读仓库中的 [DEPLOYMENT.md](./DEPLOYMENT.md)（本文）、[RUNNING.md](./RUNNING.md) 与 [PORTS.md](./PORTS.md)。

## 5. 配置速查（只列部署必看项）

| 程序 | 配置文件 | 必看键 | 默认值 |
|---|---|---|---|
| 总部 IDC | `y-IDC.json` | `addr`、`admin-user`/`admin-pass`、`server-secrets`、`data`/`db`/`dsn` | `:21000`、`admin/admin123`、`layer3-01:netbar-secret,portal-01:netbar-secret` |
| 门户中心 / 看板 | `portal-ui.json` | `addr`、`idc`、`server-id`、`server-secret`、`cashier`/`clientmgr`/`layer3`/`diskless`、`cashier-secret`、`updates-dir` | `:22000`、`http://127.0.0.1:21000`、`portal-01`、`netbar-secret` |
| 计费收银服务 | `cashierd.json` | `addr`、`portal`、`db`/`dsn` | `:22001`、`http://127.0.0.1:22000` |
| 客户机管理 | `clientmgrd.json` | `addr`、`db`/`dsn` | `:22002` |
| 补丁与营销 | `plugind.json` | `addr`、`portal` | `:22003`、`http://127.0.0.1:22000` |
| 游戏同步 | `resource-layer3d.json` | `addr`、`idc`、`server-id`、`secret`、`peers`/`peer-url`、`data`/`db` | `:22004`、`http://127.0.0.1:21000`、`layer3-01`、`netbar-secret` |
| 无盘服务 | `disklessd.json` | `addr`、`portal`、`data`、`strict-auth`、`iscsi-*`、`pxe-addr`/`tftp-addr`/`boot-*`、`machine-images` | `127.0.0.1:22005`（局域网部署改 `:22005`）、`127.0.0.1:22000`、`data` |
| 顾客机守护 | `c-guardian.json` | `addr`、`portal`、`machine-id`、`token-file`、`games-root`/`apps-root`、`watch-*` | `127.0.0.1:23000`、`http://127.0.0.1:22000` |
| 顾客机界面 | `c-ui.json` | `base`、`portal`、`token-file`、`lang` | `http://127.0.0.1:23000`、`http://127.0.0.1:22000` |
| 顾客机补丁 | `c-patcher.json` | `peer-addr`、`portal`、`peers`、`poll` | `:23001`、`http://127.0.0.1:22000` |
| 顾客机无盘代理 | `c-diskless.json` | `addr`、`diskless`、`machine-id`、`image`、`iscsi-*` | `127.0.0.1:23002`、`http://127.0.0.1:22005` |
| 收银端业务 | `cashier.json` | `addr`、`cashierd` | `:24000`、`http://127.0.0.1:22001` |
| 收银台界面 | `cashier-ui.json` | `base` | `http://127.0.0.1:24000` |

端口、调用方向与防火墙放行详见 [PORTS.md](./PORTS.md)；各键完整说明、鉴权、MySQL 切换、授权与报表见 [RUNNING.md](./RUNNING.md)。所有程序支持 `-config <文件>` 显式指定配置；未知键会启动报错。

## 6. 常见问题

| 现象 | 排查 |
|---|---|
| 门店 `portal-ui` 报未授权/授权失败 | IDC `server-secrets` 中没有该门店 `server-id`，或 `portal-ui.json` 的 `server-id` / `server-secret` 不一致；在 IDC 签发授权后重启/等待校验（`GET :22000/api/license`） |
| `portal-ui` 看板各模块 `offline` | 对应服务未启动或 `portal-ui.json` 中 `cashier`/`clientmgr`/`layer3`/`diskless` 等地址不对；分机部署时改地址并放行端口（`22001/22002/22003/22005/22004`） |
| `resource-layer3d` 同步失败 / 401 | IDC 未启动/地址不对（`idc`），或 `server-id`/`secret` 不在 `server-secrets`，或 IDC 防火墙未放行 |
| 顾客机界面显示「守护服务未就绪」 | `c-guardian` 未启动、`c-ui.json` 的 `base` 不是 `http://127.0.0.1:23000`，或 `c-ui.json` 与 `c-guardian.json` 的 `token-file` 不一致 |
| 顾客机不上线/看不到机位 | `c-guardian.json` 的 `portal` 不是门店服务器可达地址，或 `machine-id` 为空/重复，或门店 `:22000` 防火墙拦截 |
| 无盘顾客机挂载失败 | `disklessd` 的 `portal` 不可达、`c-diskless.json` 的 `diskless` 端口错误、`machine-id` 不在分组中、母盘未导入（见 [DISKLESS-CONFIG.md](./DISKLESS-CONFIG.md) §6 排查表） |
| 收银台界面打开空白/连不上 | `cashier-ui.json` 的 `base` 不是收银机 `cashier` 的 `:24000`（或 `cashier` 未启动）；安装版需把配置放到安装目录或用 `--base` 指定 |
| 安装版界面连 `127.0.0.1` 失败 | 安装包没有带上 JSON 配置；按 §3 放置对应 `*.json` 或使用 `--config` |
| Linux 界面报 GTK/WebKit 错误 | 安装系统库：`libgtk-4-1 libwebkitgtk-6.0-4 libjavascriptcoregtk-6.0-1 libsoup-3.0-0` |
| Windows/macOS 提示未知发布者/无法验证开发者 | 自签名证书未受信任、macOS 未公证；确认下载自本仓库 Release 并用 `SHA256SUMS.txt` 校验后按系统提示允许运行 |

## 7. 版本升级（与首次安装区分）

- 首次安装/全新开门店：使用本文 §2 的组件归档与安装包。
- 日常升级：使用 IDC「特殊资源 → 更新包」上传（Deploy workflow 也会在 Release 发布后自动下载并上传对应平台包，见 [SPECIAL-RESOURCES.md](./SPECIAL-RESOURCES.md)）。更新包来自 `scripts/package.sh` 的 `dist/packages/`：`y-IDC-<版本>.zip`（target `idc`）、`y-client-<版本>.zip`（target `client`）、`y-server-<版本>.zip`（target `server`），不是 Release 根目录的组件归档（Linux `.tar.gz` 由 Deploy 在上传前转 ZIP）。
- 同步流程：`portal-ui` 下载并解压到 `<updatesDir>/<target>/<version>/`，只升不降，不自动重启或替换运行中的程序。升级时：停对应服务 → 备份并保留各程序 JSON 与 `data/` → 用新版本目录中的程序文件替换（`y-client` 对应顾客机/收银机的 `nbclient`、`cashier` 程序；`y-server` 对应门店服务器各模块程序；`y-IDC` 在 IDC 停机替换）→ 启动并核对 `/health` 的 `version` 与 `SHA256SUMS.txt` 对应版本。
- 数据库结构：程序启动自动建表/补列；切换 MySQL 或数据迁移见 [RUNNING.md](./RUNNING.md) §5，迁移前备份。
