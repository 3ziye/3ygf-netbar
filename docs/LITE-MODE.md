# 单机轻量模式（LITE-MODE）

按用途在一台机器上只运行所需程序。以下两个场景均给出目的、依赖下载包与可执行步骤。

## 1. 仅使用无盘

### 目的

在一台机器上通过 PXE/iPXE 与 iSCSI 启动无盘系统：母盘只读共享、每机位独立差分回写、秒级还原；不依赖 IDC、门户中心、收银或客户端守护。

### 依赖与下载包

| 下载项 | 说明 |
|---|---|
| `y-server-<版本>-<os>-<arch>.zip`（Windows/macOS）或 `.tar.gz`（Linux） | 门店服务端组件归档；取 `disklessd/`（`disklessd` 程序与 `disklessd.json`）。若顾客机使用 `c-diskless` 代理，同归档还含 `nbclient/c-diskless/`（`c-diskless` 与 `c-diskless.json`） |
| `SHA256SUMS.txt` | Release 校验和文件，用于校验上述归档完整性 |
| `undionly.kpxe`（BIOS）、`ipxe.efi`（x64 UEFI） | iPXE 网络引导固件，从 <https://boot.ipxe.org/> 下载；可用 `bash scripts/fetch-ipxe.sh [boot-dir]` 一键获取 |
| 母盘镜像 | Linux 示例：`bash scripts/fetch-base-image.sh` 下载 OpenWrt / Ubuntu 24.04 并校验 SHA-256，自动生成 raw 母盘；Windows 母盘按 [DISKLESS-IMAGE.md](DISKLESS-IMAGE.md) 用 `scripts/build-windows-image.ps1` 或虚拟机导出制作 |
| `netbar-server-<版本>-windows-<arch>-setup.exe`（可选） | Windows 多端选择 NSIS 安装器，勾选 `disklessd` 即安装为 Windows 服务 `NetBar-disklessd` 并添加防火墙规则；绿色归档部署不需要此项 |

### 操作步骤

1. **下载并校验**：从 GitHub Release 下载对应系统与架构的 `y-server-<版本>-<os>-<arch>.zip`（Linux 为 `.tar.gz`）和 `SHA256SUMS.txt`，执行 `sha256sum -c SHA256SUMS.txt` 中对应的行，解压后进入 `disklessd/` 目录。

2. **配置 `disklessd.json`**（局域网示例，无盘服务器 IP 为 `192.168.1.10`；`strict-auth: false` + `portal: ""` 为独立运行关键）：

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

   `chunk` 建盘后不要修改；`machine-images` 指定机位→母盘映射；只验本机可保留 `127.0.0.1:22005`、`127.0.0.1:3260` 并置空 `pxe-addr` / `tftp-addr`。

3. **下载 iPXE 固件**：

   ```bash
   bash scripts/fetch-ipxe.sh y-server/disklessd/data/boot
   ```

4. **准备母盘**（二选一）：

   ```bash
   # A. 下载 Linux 示例母盘（自动校验并写入 y-server/disklessd/data/images/）
   bash scripts/fetch-base-image.sh                    # OpenWrt 24.10.0（BIOS）
   bash scripts/fetch-base-image.sh --source ubuntu2404 # Ubuntu 24.04 LTS

   # B. 导入已有可引导母盘（source 为无盘服务器本机路径）
   curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"name":"win11-lab","source":"D:\\images\\win11.img"}' \
     http://127.0.0.1:22005/api/images
   ```

   母盘必须是 raw 整盘镜像（文件首字节即磁盘 0 扇区）；`swvdfile` 等私有容器及 ISO/VHDX/qcow2 需先用原软件导出或转换为 raw，参见 [DISKLESS-IMAGE.md](DISKLESS-IMAGE.md)。仅做块协议冒烟可用 `{"name":"test-img","size_gb":8}` 建空白稀疏母盘（不可引导）。

5. **启动 `disklessd`**：

   ```bash
   cd y-server/disklessd
   ./disklessd            # Windows 为 .\disklessd.exe
   ```

   放行防火墙 TCP `22005`、`3260` 与 UDP `67`、`69`；PXE 需与顾客机同广播域，IP 由现有 DHCP 分配（ProxyDHCP 不分配 IP）。Linux 绑定 UDP `67`/`69` 需 root 或 `CAP_NET_BIND_SERVICE`。

6. **顾客机接入**：PXE 启动时由 ProxyDHCP → TFTP 下发 iPXE → `GET /boot/script` 生成 `sanboot iscsi:<服务器IP>::3260:0:iqn.2024-01.netbar:diskless`；机位映射写在 `boot-dir/machines.json`（如 `{"aa:bb:cc:dd:ee:ff":"PC-01"}`）。也可在已有系统中用 Windows「iSCSI 发起程序」/ Linux `open-iscsi` 连接 `192.168.1.10:3260`，发起端 IQN 设为 `iqn.2024-01.netbar:PC-01`；或运行 `c-diskless`（`c-diskless.json` 中 `diskless` 指向 `http://192.168.1.10:22005`、`machine-id` 设为 `PC-01`），由本机 `127.0.0.1:3260` 虚拟盘消费。

7. **验收**：

   ```bash
   curl --noproxy '*' http://127.0.0.1:22005/health
   curl --noproxy '*' http://127.0.0.1:22005/api/status
   curl --noproxy '*' "http://127.0.0.1:22005/boot/script?machine_id=PC-01"
   curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"machine_id":"PC-01"}' http://127.0.0.1:22005/api/session
   ```

   对返回的 `session.id` 写入差分块后调用 `POST /api/session/{sid}/reset`，确认差分清零、读回落母盘。完整配置与 QEMU 启动测试见 [DISKLESS-CONFIG.md](DISKLESS-CONFIG.md)、[DISKLESS-VM-TEST.md](DISKLESS-VM-TEST.md)。

8. **排错**：

   | 症状 | 处理 |
   |---|---|
   | `POST /api/session` 返回 403、挂载被拒 | 检查 `strict-auth` 与 `portal`；`strict-auth: true` 必须有可达的 portal-ui 授权 |
   | PXE 不引导 / TFTP 超时 | `boot-dir` 放入 `undionly.kpxe` / `ipxe.efi`；放行 UDP `67`/`69`；Linux 低端口权限；核对 `boot-http` 主机 IP |
   | iSCSI 连不上 / 机位不对 | 放行 TCP `3260`；发起端 IQN 用 `iqn.2024-01.netbar:<机位>`；核对 `iscsi-initiator-prefix` 与 `machine-images` |
   | 差分写失败 / 空间不足 | 检查 `data/` 剩余空间、`chunk` 是否与已有母盘一致；`POST /api/session/{sid}/reset` 清空差分 |

   > `strict-auth: false` 不校验机位授权且管理接口无鉴权，仅可信内网使用。

## 2. 仅使用三层更新

### 目的

在一台机器上把 IDC 的游戏整包按分块断点续传缓存到本机 `resource-layer3d` 节点，完成 SHA-256 校验、解压与同步进度上报；不需要门户中心、无盘、收银或客户端。

### 依赖与下载包

| 下载项 | 说明 |
|---|---|
| `y-IDC-<版本>-<os>-<arch>.zip`（Windows/macOS）或 `.tar.gz`（Linux） | 第一层源站与 P2P 中继；归档根含 `y-IDC`（或 `y-IDC.exe`）、`y-IDC.json`、内嵌管理后台 `web/dist` |
| `y-server-<版本>-<os>-<arch>.zip`（Windows/macOS）或 `.tar.gz`（Linux） | 第二层门店缓存节点；取 `resource-layer3d/` 子目录（`resource-layer3d` 程序与 `resource-layer3d.json`） |
| `SHA256SUMS.txt` | Release 校验和文件，用于校验上述两份归档 |
| 游戏整包 zip | 上传到 IDC 的资源，zip 根目录含可执行程序与同名 `.json`；示例为仓库内 `games/minesweeper/dist/minesweeper.zip`（格式见 [GAME-RESOURCE-FORMAT.md](GAME-RESOURCE-FORMAT.md)） |
| `netbar-server-<版本>-windows-<arch>-setup.exe`（可选） | Windows 多端选择 NSIS 安装器，勾选 `resource-layer3d` 安装为 Windows 服务；绿色归档部署不需要此项 |

### 操作步骤

1. **下载并校验**：下载对应系统的 `y-IDC-<版本>-<os>-<arch>.*`、`y-server-<版本>-<os>-<arch>.*` 与 `SHA256SUMS.txt`，执行 `sha256sum -c SHA256SUMS.txt` 中对应行，解压两份归档。

2. **配置 IDC**：编辑 `y-IDC/y-IDC.json`（`server-secrets` 必须登记 `layer3-01` 的密钥）：

   ```json
   {
     "addr": "127.0.0.1:21000",
     "data": "data",
     "db": "data/idcd.db",
     "dsn": "",
     "admin-user": "admin",
     "admin-pass": "改为强口令",
     "server-secrets": "layer3-01:netbar-secret",
     "demo": false,
     "wechat-appid": "",
     "wechat-secret": "",
     "mobile-demo": true
   }
   ```

3. **配置 `resource-layer3d`**：编辑 `y-server/resource-layer3d/resource-layer3d.json`（`server-id` / `secret` 与 IDC `server-secrets` 一一对应；`idc` 不带尾斜杠）：

   ```json
   {
     "addr": ":22004",
     "idc": "http://127.0.0.1:21000",
     "server-id": "layer3-01",
     "secret": "netbar-secret",
     "name": "",
     "peers": "",
     "peer-url": "http://127.0.0.1:22004",
     "data": "data",
     "db": "data/layer3d.db",
     "dsn": "",
     "chunk": 4,
     "poll": 10,
     "report": 30
   }
   ```

   `poll: 10` 表示每 10 秒拉取一次游戏清单；`data/` 下自动生成 `cache/`（完整 zip，作为 P2P 分块源）、`parts/`（断点续传临时块）、`games/`（解压目录与 `launch.json`）。多节点时再填 `peers` 为其它节点 `peer-url`。

4. **启动 IDC**：

   ```bash
   cd y-IDC
   ./y-IDC                # Windows 为 .\y-IDC.exe
   ```

5. **启动 `resource-layer3d`**：

   ```bash
   cd y-server/resource-layer3d
   ./resource-layer3d     # Windows 为 .\resource-layer3d.exe
   ```

6. **登录 IDC 并上传游戏整包**：

   ```bash
   TOKEN=$(curl -s -X POST -H 'Content-Type: application/json' \
     -d '{"username":"admin","password":"改为强口令"}' \
     http://127.0.0.1:21000/api/login | python -c 'import sys,json; print(json.load(sys.stdin).get("token",""))')
   curl -s -X POST -H "X-Admin-Token: $TOKEN" \
     -F kind=game -F name=Minesweeper -F version=0.2.0 -F category=Games \
     -F code=GAME-MINESWEEPER -F platform=windows -F launch_type=file \
     -F file=@games/minesweeper/dist/minesweeper.zip \
     http://127.0.0.1:21000/api/resources
   ```

   也可在 IDC 管理后台 `http://127.0.0.1:21000` 的「游戏与菜单 → 上传游戏 / 资源」中上传。上传返回 201 与 `{id, hash, size}` 后，等待 `poll` 周期拉取。

7. **验收**：

   ```bash
   curl --noproxy '*' http://127.0.0.1:21000/health
   curl --noproxy '*' http://127.0.0.1:21000/api/game-packages/config
   curl --noproxy '*' http://127.0.0.1:22004/health      # progress[] 中 status=done、percent=100、source=idc
   curl --noproxy '*' http://127.0.0.1:22004/api/ping    # packages 含已持有整包 id@hash
   curl --noproxy '*' http://127.0.0.1:21000/api/server/game-progress
   ```

   整包落在 `data/cache/<id>.zip`，解压游戏在 `data/games/<safeID>/` 与 `launch.json`；失败分块可用 `POST /api/retry` 重置并立即重试。P2P 中继细节见 [THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)。

8. **排错**：

   | 日志 / 症状 | 原因与处理 |
   |---|---|
   | 上传返回 `未登录或会话已过期` | 先 `POST /api/login` 获取 `token`，上传时带 `X-Admin-Token` 头；或在 IDC 管理后台页面上传 |
   | `登录 IDC 失败: ...` / `HTTP 401` | `server-id` 或 `secret` 与 IDC `server-secrets` 不一致；`demo: false` 时不能用任意 secret |
   | `首次拉取游戏清单失败` / `游戏清单 HTTP 401/500` | 检查 `idc` 地址与 `/api/game-packages/config`；IDC 未就绪或网络不通时 layer3d 会周期重试 |
   | `游戏 <id> 同步失败: 分块 X 下载失败` / `IDC Range HTTP 4xx` | IDC `/api/files/{id}` 文件缺失或中断；重传资源后调用 `POST /api/retry`（已完成分块在 `data/parts/` 续传） |
   | `整包 hash 校验失败（期望 ...，实际 ...）` | IDC 记录 hash 与实际文件不一致，重新上传整包 |
   | `解压失败` / `写启动配置失败` | zip 内容非法或 `data/` 权限、磁盘空间不足 |
   | `向 IDC 中继注册失败（忽略）` | 单机无其它节点时可忽略；多节点时检查 `peer-url` 是否可被其它节点访问 |

通用配置校验：`go run ./common/go/cmd/configcheck`；其它症状见 [TROUBLESHOOTING.md](TROUBLESHOOTING.md)。
