# 单机轻量模式（LITE-MODE）

按业务只启动所需程序，全部使用 SQLite、相对路径与本地目录。每个场景列出**完整组件**（含必需依赖）。

## 1. 仅使用无盘

**组件**：`disklessd`（`:22005`、iSCSI `:3260`、ProxyDHCP `:67`、TFTP `:69`）；顾客机可选 `c-diskless`（`:23002`）。

**配置**：`y-server/disklessd/disklessd.json` 设 `strict-auth: false`、`portal: ""`，即可脱离 portal/IDC 独立挂载；`addr` 与 `iscsi-addr` 按需改为 `:22005` / `:3260`，`boot-http` 填本机局域网地址，`machine-images` 配置机位→母盘映射，`chunk` 建盘后不要改。

**启动**：

```bash
bash scripts/fetch-ipxe.sh y-server/disklessd/data/boot
(cd y-server/disklessd && go build -o bin/disklessd ./cmd/disklessd && ./bin/disklessd)
curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d '{"name":"win11-lab","source":"D:\\images\\win11.img"}' \
  http://127.0.0.1:22005/api/images
```

顾客机 PXE 启动（iPXE `sanboot iscsi:`），或用系统 iSCSI 发起端 / `c-diskless` 连接 `iqn.2024-01.netbar:diskless`；机位映射写在 `boot-dir/machines.json`，母盘制作见 [DISKLESS-IMAGE.md](DISKLESS-IMAGE.md)，完整配置见 [DISKLESS-CONFIG.md](DISKLESS-CONFIG.md)。

**验收与排错**：

| 症状 | 处理 |
|---|---|
| `/health`、`/api/status`、`/boot/script?machine_id=PC-01` 异常，或 `POST /api/session` 返回 403 | 检查 `strict-auth` 与 `portal`；`strict-auth: true` 必须有可达的 portal-ui 授权 |
| PXE 不引导 / TFTP 超时 | 下载 iPXE 固件到 `boot-dir`；放行 UDP `67`/`69`；Linux 绑定低端口需 root 或 `CAP_NET_BIND_SERVICE`；`boot-http` 填对主机 IP |
| iSCSI 连不上 / 机位不对 | 放行 TCP `3260`；发起端 IQN 用 `iqn.2024-01.netbar:<机位>`；核对 `iscsi-initiator-prefix` 与 `machine-images` |
| 差分写失败 / 空间不足 | 检查 `data/` 剩余空间与 `chunk` 是否与已有母盘一致；`POST /api/session/{sid}/reset` 清空差分 |

> `strict-auth: false` 不校验机位授权且管理接口无鉴权，仅可信内网使用。

## 2. 仅使用三层更新（单机完整流程）

**组件**：`y-IDC`（`:21000`，源站、授权与 P2P 中继）+ `resource-layer3d`（`:22004`，分块缓存与节点）。不需要 portal-ui、无盘、收银与客户端。

### 2.1 配置

`y-IDC/y-IDC.json`（默认已含 `layer3-01:netbar-secret`）：

```json
{
  "addr": "127.0.0.1:21000",
  "data": "data",
  "db": "data/idcd.db",
  "admin-user": "admin",
  "admin-pass": "改为强口令",
  "server-secrets": "layer3-01:netbar-secret",
  "demo": false
}
```

`y-server/resource-layer3d/resource-layer3d.json`：

```json
{
  "addr": ":22004",
  "idc": "http://127.0.0.1:21000",
  "server-id": "layer3-01",
  "secret": "netbar-secret",
  "peer-url": "http://127.0.0.1:22004",
  "data": "data",
  "db": "data/layer3d.db",
  "chunk": 4,
  "poll": 10,
  "report": 30
}
```

- `server-id` / `secret` 必须与 IDC 的 `server-secrets` 中 `server-id:secret` 一一对应；`idc` 不带尾部斜杠。
- 多节点时把 `peers` 填为其它节点 `peer-url`，`peer-url` 填本机可被其它节点访问的地址；单机留空或保持本机地址即可。`data` 下自动生成 `cache/`（完整 zip，作为 P2P 分块源）、`parts/`（断点续传临时块）、`games/`（解压目录与 `launch.json`）。

### 2.2 启动与验收

```bash
# 1) 启动 IDC
(cd y-IDC && go build -o bin/y-IDC ./cmd/y-IDC && ./bin/y-IDC)

# 2) 启动 resource-layer3d
(cd y-server/resource-layer3d && go build -o bin/resource-layer3d ./cmd/resource-layer3d && ./bin/resource-layer3d)

# 3) 管理员登录并上传桌面游戏整包（zip 根目录含可执行程序与同名 .json；示例为仓库内扫雷）
TOKEN=$(curl -s -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"你的admin-pass"}' \
  http://127.0.0.1:21000/api/login | python -c 'import sys,json; print(json.load(sys.stdin).get("token",""))')
curl -s -X POST -H "X-Admin-Token: $TOKEN" \
  -F kind=game -F name=Minesweeper -F version=0.2.0 -F category=Games \
  -F code=GAME-MINESWEEPER -F platform=windows -F launch_type=file \
  -F file=@games/minesweeper/dist/minesweeper.zip \
  http://127.0.0.1:21000/api/resources
```

也可在 IDC 管理后台 `http://127.0.0.1:21000` 的「游戏与菜单 → 上传游戏 / 资源」中上传（zip 格式见 [GAME-RESOURCE-FORMAT.md](GAME-RESOURCE-FORMAT.md)）。`poll: 10` 表示每 10 秒拉取一次。

验收：

```bash
curl --noproxy '*' http://127.0.0.1:21000/health
curl --noproxy '*' http://127.0.0.1:21000/api/game-packages/config
curl --noproxy '*' http://127.0.0.1:22004/health      # progress[] 中 status=done、percent=100、source=idc
curl --noproxy '*' http://127.0.0.1:22004/api/ping    # 已持有整包 id@hash
curl --noproxy '*' -X POST http://127.0.0.1:22004/api/retry  # 重置失败分块并立即重试
```

下载完成的整包在 `data/cache/<id>.zip`，解压游戏在 `data/games/<safeID>/` 并生成 `launch.json`；IDC 侧 `GET /api/server/game-progress` 可查同步进度，P2P 中继细节见 [THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)。

### 2.3 排错

| 日志 / 症状 | 原因与处理 |
|---|---|
| 上传返回 `未登录或会话已过期` | 先 `POST /api/login` 获取 `token`，上传时带 `X-Admin-Token` 头；或在 IDC 管理后台页面上传 |
| `登录 IDC 失败: ...` / `HTTP 401` | `server-id` 或 `secret` 与 IDC `server-secrets` 不一致；确认 IDC 已启动、`demo: false` 时不能用任意 secret |
| `首次拉取游戏清单失败` / `游戏清单 HTTP 401/500` | 检查 `idc` 地址与 `/api/game-packages/config`；IDC 未登录成功或网络不通时 layer3d 会周期重试 |
| `游戏 <id> 同步失败: 分块 X 下载失败` / `IDC Range HTTP 4xx` | IDC `/api/files/{id}` 文件缺失或中断；重传资源，再用 `POST /api/retry` 重试（已完成分块在 `data/parts/` 续传） |
| `整包 hash 校验失败（期望 ...，实际 ...）` | IDC 记录 hash 与实际文件不一致，重新上传整包 |
| `解压失败` / `写启动配置失败` | zip 内容非法或 `data/` 权限、磁盘空间不足 |
| `向 IDC 中继注册失败（忽略）` | 单机无其它节点时可忽略；多节点时检查 `peer-url` 是否可被其它节点访问 |

## 3. 仅使用 IDC

**组件**：`y-IDC`（`:21000`），自带管理后台 `web/dist`、资源库、授权、更新包与桌面端更新通道。

**配置与启动**：`y-IDC/y-IDC.json` 中设置独立的 `data` / `db`，首次使用修改 `admin-pass` 与 `server-secrets`；`NETBAR_DESKTOP_UPDATES_DIR`（默认 `<data>/desktop-updates`）挂载更新通道。

```bash
(cd y-IDC && go build -o bin/y-IDC ./cmd/y-IDC && ./bin/y-IDC)
```

访问 `http://127.0.0.1:21000`，验收 `GET /health`、`GET /api/manifest`、`GET /api/desktop-updates/manifest.json?channel=stable`；桌面更新清单发布见 [DESKTOP-UPDATE.md](DESKTOP-UPDATE.md)。

## 4. 仅使用 portal-ui

**组件**：`portal-ui`（`:22000`）。

**配置**：`portal-ui.json` 将 `server-id` 置空即进入单机模式，不向 IDC 登录、不做启动授权校验；`db` / `cache` / `updates-dir` 用相对路径。

```bash
(cd y-server/portal-ui && go build -o bin/portal-ui . && ./bin/portal-ui)
```

访问 `http://127.0.0.1:22000/status`。启动时会尝试同步 IDC `/api/manifest`，失败则进入离线回退，仅使用 `cache/manifest.json` 已缓存资源；要获取新资源需连接 IDC 或预先填充缓存。

## 5. 仅使用客户端

客户端侧程序可只安装在顾客机/收银机，服务端在远端；按用途组合：

| 场景 | 组件 | 上游 |
|---|---|---|
| 顾客机守护 + 界面 | `c-guardian`（`:23000`）+ `c-ui` | `portal-ui`（bootstrap 菜单与游戏白名单；无 portal 时白名单为空） |
| 无盘引导代理 | `c-diskless`（`:23002`） | `disklessd`（`:22005`） |
| 补丁与广告代理 | `c-patcher`（`:23001`） | `portal-ui` 拉取配置，其他 `c-patcher` 节点参与 P2P |
| 收银台前端 | `cashier`（`:24000`）+ `cashier-ui` | `cashierd`（`:22001`） |

配置要点：`c-guardian.json` 的 `portal` 指向门户、`machine-id` 逐机唯一、`watch-ui` 指向 `c-ui`，且只允许绑定 `127.0.0.1`；`c-ui.json` 的 `base` 指向本机 `c-guardian`；`c-diskless.json` 的 `diskless` 指向 `disklessd`；`cashier.json` 的 `cashierd` 指向计费服务，且 `admin-pass` 不能是 `admin123`。

## 6. 其他场景

- **仅计费/收银**：`cashierd`（`:22001`）+ `cashier`（`:24000`，可选 `cashier-ui`）。费率、上下机、会员钱包、实名、押金与班次报表本地闭环；呼叫/远程锁机代理需要 `portal-ui`。
- **仅客户机管理**：`clientmgrd`（`:22002`），提供机位心跳、指令队列与统计接口，无其它服务依赖。
- **仅广告与补丁配置代理**：`plugind`（`:22003`），提供广告位与补丁配置接口，`portal` 指向 `portal-ui` 做同步。

通用排错：先用 `go run ./common/go/cmd/configcheck` 校验配置与端口，再看对应程序日志及 [TROUBLESHOOTING.md](TROUBLESHOOTING.md)。
