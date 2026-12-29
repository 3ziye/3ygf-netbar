# 无盘配置实践（disklessd）

> 适用范围：`y-server/disklessd`（当前 `0.4.0`，默认 `:22005`）与 `y-server/portal-ui` 的 `/api/diskless/auth` 对接。实现盘点与后续路线见 [`DISKLESS.md`](./DISKLESS.md)。
>
> 说明：当前版本已实现**完整无盘链路**：服务端 HTTP 分块协议（母盘只读共享、每机位差分回写、秒级还原、挂载前授权）、**iSCSI target**（iPXE sanboot / 系统 iSCSI 发起端）、**PXE/iPXE 引导**（ProxyDHCP + TFTP + HTTP 引导脚本）以及**顾客机引导代理** `y-client/nbclient/c-diskless`（HTTP 块协议代理 + 本机 iSCSI 虚拟盘）。本文指导如何配置服务端、引导链路、引导代理与发起端，并给出验证步骤。

## 1. 部署形态与前置条件

```
portal-ui（门户中心，默认 :22000）
   ▲  POST /api/diskless/auth?machine_id=A01（挂载前反向授权）
   │
disklessd（无盘服务器，独立机器，默认 :22005）
   ├─ data/images/<name>.img        母盘（只读共享）
   └─ data/sessions/<sid>/...       每机位差分盘（meta.json + <idx>.bin）

顾客机 c-diskless（引导代理，默认 127.0.0.1:23002）→ HTTP 分块协议访问 disklessd
  └─ 本机 HTTP 块接口供后续块设备驱动/虚拟磁盘层消费
```

前置条件：

- 一台部署 `disklessd` 的无盘服务器（与门店服务器可以是同一台，也可以是独立机器）；磁盘容量按 `母盘大小 + 并发机位差分增量` 预留。
- 一台可访问的 `portal-ui`（门店服务器），且看板/控制台能管理分组与机位成员。
- 网络：无盘服务器到 `portal-ui` 的 `:22000` 可达；顾客机到无盘服务器的 `:22005/tcp`（HTTP 与引导脚本）、`:3260/tcp`（iSCSI）可达；PXE 启动还需同一广播域内放行 UDP `67`（ProxyDHCP）与 UDP `69`（TFTP）。
- iPXE 固件（`undionly.kpxe` / `ipxe.efi`）放到 `disklessd` 的 `boot-dir`（运行 `bash scripts/fetch-ipxe.sh` 下载）；母盘需为可引导的操作系统镜像（Windows/Linux 支持及 macOS 不支持的说明、母盘制作流程与下载脚本见 [`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)）。
- 部署顺序：先起 `portal-ui`（至少保证授权接口可用），再起 `disklessd`；单机开发可用 `bash scripts/start.sh` 一键拉起。

## 2. 配置 portal-ui（授权与分组）

`y-server/portal-ui/portal-ui.json` 中把 `diskless` 指向无盘服务器地址（默认 `http://127.0.0.1:22005`；多机部署时改这里，或用环境变量 `NETBAR_DISKLESSD_URL=http://<无盘机>:22005` 覆盖，环境变量优先于 JSON）：

```json
{
  "addr": ":22000",
  "diskless": "http://192.168.1.20:22005"
}
```

分组镜像配置（授权返回的 `disk_image` 来源）：

1. 打开 portal-ui 看板/控制台（`http://<门店服务器>:22000/status`），进入分组管理。
2. 新建/编辑分组，`disk_image` 填**无盘服务器上的母盘名**（不含 `.img`，如 `win11-lab`）。
3. 把机位（`machine_id`，如 `A01`）加入该分组的成员列表。
4. 校验授权接口：

```bash
# 返回 {"ok":true,"authorized":true,"machine_id":"A01","disk_image":"win11-lab","group":{...}}
curl --noproxy '*' -X POST "http://127.0.0.1:22000/api/diskless/auth?machine_id=A01"
```

当前授权语义（演示版）：`machine_id` 非空即 `authorized=true`；有分组则带出 `group` 与 `disk_image`。生产鉴权已规划为 `end` 令牌（`docs/PORTAL-AUTH.md`、`docs/DISKLESS.md` P0）。

## 3. 配置并启动 disklessd

### 3.1 配置文件

`disklessd.json` 与程序同目录（或当前工作目录），也可用 `-config <文件>` 指定。查找顺序：`-config` → 程序同目录 → 当前目录；**未知键会报错**（拼写错误会启动失败）。

```json
{
  "addr": ":22005",
  "portal": "http://127.0.0.1:22000",
  "data": "data",
  "chunk": 4,
  "strict-auth": true,
  "iscsi-addr": ":3260",
  "iscsi-iqn": "iqn.2024-01.netbar:diskless",
  "iscsi-initiator-prefix": "iqn.2024-01.netbar:",
  "iscsi-image": "",
  "iscsi-chap-user": "",
  "iscsi-chap-secret": "",
  "pxe-addr": ":67",
  "tftp-addr": ":69",
  "boot-dir": "data/boot",
  "boot-http": "",
  "boot-bios-file": "undionly.kpxe",
  "boot-efi-file": "ipxe.efi",
  "boot-machine-prefix": "PXE-"
}
```

| 键 | 默认值 | 说明 |
|---|---|---|
| `addr` | `:22005` | 监听地址。`0.0.0.0:22005` 或 `:22005` 允许局域网访问；只验本机可设 `127.0.0.1:22005` |
| `portal` | `http://127.0.0.1:22000` | portal-ui 基地址，**不要带尾部斜杠**（代码直接拼接 `/api/diskless/auth`） |
| `data` | `data` | 数据目录（`images/`、`sessions/`）。**相对路径按进程当前工作目录解析**，生产建议写绝对路径（如 `D:\\netbar\\disklessd\\data` 或 `/var/lib/disklessd`） |
| `chunk` | `4` | 分块大小（MB），`<=0` 按 4。**一旦有母盘/会话后不要再改**，否则块偏移与已有会话不一致 |
| `strict-auth` | `true` | `true`：portal 不可达或响应异常时拒绝挂载；`false`：仅本机单测/离线演示用，不可达时放行 |
| `iscsi-addr` | `:3260` | iSCSI target 监听地址（TCP）；空字符串关闭。与 `c-diskless` 同机联调时改其一端口 |
| `iscsi-iqn` | `iqn.2024-01.netbar:diskless` | iSCSI 目标 IQN（iPXE SAN URI / 发起端连接的目标名） |
| `iscsi-initiator-prefix` | `iqn.2024-01.netbar:` | 从发起端 IQN 解析机位的前缀：前缀后的部分即机位 ID；不匹配时取最后一个 `:` 后的部分 |
| `iscsi-image` | 空 | iSCSI 挂载指定母盘；空则按授权分组 `disk_image`、`machine-images`、机位已有会话母盘、首个母盘的顺序选择 |
| `machine-images` | 空 | 单配置文件内的机位→母盘映射，如 `{"VM-WIN10-GUI": "win10-x64", "VM-WIN11-GUI": "win11-x64"}`；`iscsi-image` 为空时优先于会话复用，避免多机位多镜像需要多个配置/服务实例 |
| `iscsi-chap-user` / `iscsi-chap-secret` | 空 | 配置 `iscsi-chap-secret` 后强制 CHAP/MD5；用户名留空接受任意 CHAP 名；引导脚本同步下发 `set username/password` |
| `pxe-addr` | `:67` | ProxyDHCP UDP 监听地址（需可绑定低端口权限）；空字符串关闭 |
| `tftp-addr` | `:69` | TFTP UDP 监听地址；空字符串关闭 |
| `boot-dir` | `data/boot` | iPXE 固件目录（`undionly.kpxe` / `ipxe.efi`）与 `machines.json` 机位映射 |
| `boot-http` | 空（自动） | 下发给 iPXE 的 HTTP 基地址（如 `http://192.168.1.20:22005`）；空时自动取本机非回环 IPv4 + `addr` 端口 |
| `boot-bios-file` / `boot-efi-file` | `undionly.kpxe` / `ipxe.efi` | BIOS 与 x64 UEFI PXE 下发的固件文件名（须存在于 `boot-dir`） |
| `boot-machine-prefix` | `PXE-` | 未在 `machines.json` 找到 MAC 映射时的机位前缀，实际机位为前缀 + 大写 MAC（无分隔符） |

> 安全提醒：当前版本的镜像管理、会话读写/还原/删除接口均**无鉴权**，仅适合可信内网或本机验证。生产环境请用防火墙限制 `:22005` 只允许无盘服务器网段访问，并关注 `docs/DISKLESS.md` 的 P0 鉴权改造。

### 3.2 启动命令

Windows（发行目录为绿色目录）：

```powershell
cd D:\netbar\y-server\disklessd
.\disklessd.exe
# 或显式指定配置：
.\disklessd.exe -config D:\netbar\disklessd\disklessd.json
```

Linux / macOS：

```bash
cd /opt/netbar/y-server/disklessd
chmod +x ./disklessd
./disklessd
# 或：./disklessd -config /etc/netbar/disklessd.json
```

放行防火墙（按需）：

```powershell
# Windows
netsh advfirewall firewall add rule name="disklessd 22005" dir=in action=allow protocol=TCP localport=22005
netsh advfirewall firewall add rule name="disklessd iscsi 3260" dir=in action=allow protocol=TCP localport=3260
netsh advfirewall firewall add rule name="disklessd pxe 67" dir=in action=allow protocol=UDP localport=67,69
```

```bash
# Linux (ufw / firewalld)
sudo ufw allow 22005/tcp
sudo ufw allow 3260/tcp
sudo ufw allow 67/udp
sudo ufw allow 69/udp
sudo firewall-cmd --add-port=22005/tcp --add-port=3260/tcp --add-port=67/udp --add-port=69/udp --permanent && sudo firewall-cmd --reload
```

启动日志示例：`disklessd 0.4.0 监听 :22005（portal=http://127.0.0.1:22000 data=D://...//data chunk=4MB strict-auth=true iSCSI=:3260 iqn=iqn.2024-01.netbar:diskless ProxyDHCP=:67 TFTP=:69 boot-http=http://... boot-dir=data/boot）`；端口绑定失败（如 Linux 非 root 绑定 67/69 或 `c-diskless` 已占用 3260）会记录日志并跳过该服务，HTTP/iSCSI 仍可用。

### 3.3 常驻运行（Linux systemd / macOS launchd）

Linux `systemd` 示例（`/etc/systemd/system/disklessd.service`）：

```ini
[Unit]
Description=netbar disklessd
After=network-online.target

[Service]
WorkingDirectory=/opt/netbar/y-server/disklessd
ExecStart=/opt/netbar/y-server/disklessd/disklessd -config /etc/netbar/disklessd.json
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now disklessd
```

macOS `launchd` 示例（`~/Library/LaunchAgents/com.netbar.disklessd.plist`，加载前把路径与配置改为实际值）：

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>com.netbar.disklessd</string>
  <key>WorkingDirectory</key><string>/opt/netbar/y-server/disklessd</string>
  <key>ProgramArguments</key><array>
    <string>/opt/netbar/y-server/disklessd/disklessd</string>
    <string>-config</string><string>/etc/netbar/disklessd.json</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict></plist>
```

```bash
launchctl load -w ~/Library/LaunchAgents/com.netbar.disklessd.plist
```

## 4. 准备母盘

> 完整母盘制作流程（Windows 用 `scripts/build-windows-image.ps1` 从官方 ISO 直接构建或虚拟机安装→导出 raw；Ubuntu 24.04 / OpenWrt 用 `scripts/fetch-base-image.sh` 下载并转 raw；macOS 不可作为母盘；支持矩阵与排查）见 [`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)。

母盘命名为 `^[A-Za-z0-9_-]{1,64}$`，存放在 `data/images/<name>.img`。两种方式：

方式 A：创建空白稀疏母盘（秒级完成，适合先跑通协议；空白盘写入真实系统需要用导入方式）：

```bash
curl --noproxy '*' -X POST http://127.0.0.1:22005/api/images \
  -H "Content-Type: application/json" \
  -d '{"name":"win11-lab","size_gb":64}'
```

方式 B：从无盘服务器本机文件导入原始镜像（`source` 是**无盘服务器上的本地路径**，不是 URL；导入是整文件复制，耗时与文件大小成正比；**已存在同名镜像会被覆盖**，勿在机位使用中覆盖，建议换新名字）：

```bash
# Linux/macOS
curl --noproxy '*' -X POST http://127.0.0.1:22005/api/images \
  -H "Content-Type: application/json" \
  -d '{"name":"win11-lab","source":"/srv/images/win11-lab.img"}'
```

```powershell
# Windows PowerShell：把 JSON 写入文件再上传，避免命令行引号转义问题
'{"name":"win11-lab","source":"D:\\images\\win11-lab.img"}' | Set-Content -Encoding ascii image.json
curl.exe --noproxy "*" -X POST http://127.0.0.1:22005/api/images `
  -H "Content-Type: application/json" --data-binary "@image.json"
```

查看母盘列表：

```bash
curl --noproxy '*' http://127.0.0.1:22005/api/images
# {"images":[{"name":"win11-lab","size":68719476736,"chunks":16384,"chunk_size":4194304}]}
```

- 删除母盘（有会话占用时拒绝）：`curl -X DELETE http://127.0.0.1:22005/api/images/win11-lab`
- 当前版本无校验和与元数据，导入前请自行确认镜像完整性与可用空间（导入期间源文件与目标文件同时占盘）。

## 5. 挂载会话与块协议验证

母盘、分组与授权都就绪后，按顾客机流程验证：

```bash
BASE=http://127.0.0.1:22005

# 1) 挂载：不传 image 时按“分组 disk_image > 首个母盘”选择
curl --noproxy '*' -X POST $BASE/api/session \
  -H "Content-Type: application/json" \
  -d '{"machine_id":"A01"}'
# 返回 {"ok":true,"session":{"id":"<sid>","machine_id":"A01","image":"win11-lab",...},"chunk_size":4194304}

SID=<上一步返回的 session.id>

# 2) 读分块（差分为先，未命中回落母盘；idx 从 0 开始）
curl --noproxy '*' -o chunk0.bin $BASE/api/session/$SID/chunk/0

# 3) 写分块（请求体为原始字节，<= chunk_size；实际使用时建议写满一个块）
curl --noproxy '*' -X POST --data-binary @chunk0.bin $BASE/api/session/$SID/chunk/0

# 4) 查看会话与脏块数
curl --noproxy '*' $BASE/api/sessions

# 5) 秒级还原（清空该会话差分块，母盘不动）
curl --noproxy '*' -X POST $BASE/api/session/$SID/reset

# 6) 解除挂载并删除会话（同时释放该机位对母盘的占用）
curl --noproxy '*' -X DELETE $BASE/api/session/$SID
```

规则与注意事项：

- 选镜像优先级：请求 `image`（需为已存在母盘）> 授权返回的分组 `disk_image` > 母盘列表第一个。
- 同机位同镜像重复 `POST /api/session` 会复用既有会话；同一机位换镜像会新建另一个会话，旧会话需手动 `DELETE` 清理。
- 写块 `idx` 必须满足 `idx * chunk_size < image_size`；最后一块可短于 `chunk_size`，读回为实际写入长度。
- `POST /api/session` 失败（未授权/portal 不可达）统一返回 `403`；块接口会话不存在返回 `404`，参数或越界返回 `400`。
- `reset` 后客户端需丢弃本地缓存，否则会继续读到旧脏块。
- 重启 `disklessd` 会自动扫描 `data/sessions/*/meta.json` 与 `<idx>.bin` 恢复会话；**不要手工删改 `data/sessions` 下的 meta.json**。

## 6. 联调验证清单

```bash
# 无盘服务健康
curl --noproxy '*' http://127.0.0.1:22005/health
# 状态全量（母盘 + 会话）
curl --noproxy '*' http://127.0.0.1:22005/api/status
# 门户中心汇总（无盘块含 images/sessions/uptime_s）
curl --noproxy '*' http://127.0.0.1:22000/api/overview
# 门户中心连接状态（disklessd 应为 online，探活 /health）
curl --noproxy '*' http://127.0.0.1:22000/api/connections
# 浏览器查看连接拓扑
# http://<门店服务器>:22000/status
```

- 仓库自带脚本：`bash tests/disklessd/unit.sh`（编译 + 真实进程冒烟：建盘→挂载→写读→还原 + 探针/虚拟机测试预检）、`bash tests/disklessd/e2e.sh`（对运行中的 disklessd 校验 iSCSI/PXE 引导字段与脚本）、`bash tests/c-diskless/unit.sh`（引导代理单测）、`bash scripts/e2e.sh`（全链路含无盘与引导代理）。
- QEMU 虚拟机验证（无需物理机）：`bash tests/disklessd/vm-test.sh`（探针模式）或 `--image ubuntu-24-04`（真实母盘），操作、完整 PXE 虚拟机步骤与排查见 [`DISKLESS-VM-TEST.md`](./DISKLESS-VM-TEST.md)。
- 本机单测若不想连 portal-ui，可临时把 `strict-auth` 设为 `false`（仅测试环境）。

### 6.1 顾客机引导代理 `c-diskless` 配置实践

`c-diskless` 运行在顾客机上，作为 disklessd 的协议客户端与后续块设备驱动的本机接口层（源码 `y-client/nbclient/c-diskless`，详见模块 README）。

1. 配置文件 `c-diskless.json` 与程序同目录（或 `-config <文件>`；未知键报错）：

```json
{
  "addr": "127.0.0.1:23002",
  "diskless": "http://192.168.1.20:22005",
  "machine-id": "A01",
  "image": "",
  "cache-mb": 64,
  "flush-interval": "1s",
  "retry-count": 3,
  "retry-interval": "1s",
  "request-timeout": "15s",
  "auto-mount": true,
  "unmount-on-exit": true
}
```

   - `machine-id` 必填（留空取本机 hostname，再取 `A01`），须与 `portal-ui` 分组/授权里的机位一致；`image` 留空时按分组 `disk_image` 或磁盘列表首个母盘选择；
   - `diskless` 也可用环境变量 `NETBAR_DISKLESSD_URL` 覆盖；`addr` 保持 `127.0.0.1` 回环，不要绑到公网；
   - `flush-interval` 默认 `1s`（写合并+定时回写）；设 `0s` 为同步直写；`cache-mb: 0` 关闭读缓存；`unmount-on-exit: true` 正常退出时回写并删除会话（下次启动干净基线），异常退出时会话保留在无盘服务器。

2. 启动与验证（先确保 `portal-ui`、`disklessd`、母盘就绪）：

```bash
cd y-client/nbclient/c-diskless
./c-diskless.exe          # 或 go build -o bin/c-diskless.exe ./cmd/c-diskless；Linux/macOS 用 ./c-diskless
```

```bash
AGENT=http://127.0.0.1:23002
curl --noproxy '*' $AGENT/health                     # 代理存活/是否已挂载
curl --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"A01","image":""}' $AGENT/api/mount   # 显式挂载（空字段用配置值）
curl --noproxy '*' $AGENT/api/block/0 -o block0.bin  # 读块（先查待写/缓存，再访问 disklessd）
curl --noproxy '*' -X POST --data-binary @block0.bin $AGENT/api/block/0   # 写块（进入待写队列）
curl --noproxy '*' -X POST $AGENT/api/flush          # 立即回写全部待写块
curl --noproxy '*' -X POST $AGENT/api/reset          # 秒级还原（清 disklessd 差分与本地缓存/待写）
curl --noproxy '*' $AGENT/api/status                 # 会话/缓存/待写/统计/最近错误
curl --noproxy '*' -X POST $AGENT/api/unmount        # 回写并解除挂载、删除会话
```

   - 本机接口仅面向驱动/测试工具，不做登录鉴权，依赖回环监听保护；块读取返回 `application/octet-stream`，写请求体不超过会话 `chunk_size`；
   - 会话丢失（上游 404）会自动重新挂载并保留待写块继续回写；网络错误/5xx 按 `retry-count`/`retry-interval` 重试；磁盘满等上游错误原样返回提示；
   - 启动顺序建议：`disklessd` / `portal-ui` → `c-diskless` → `c-guardian` / `c-patcher` / `c-ui`；`c-diskless` 不在 `c-guardian` 看门狗目标内，请用系统服务管理器（Windows 服务包装 / systemd / launchd）托管，健康检查用 `GET /health`。
   - 当前授权仍为 `machine_id`（`disklessd → portal-ui /api/diskless/auth?machine_id=`）；`docs/PORTAL-AUTH.md` 的 end 令牌鉴权落地后再由代理补充请求头。

### 6.2 PXE/iPXE 无盘启动配置实践（disklessd 引导链路）

> 目标：顾客机网卡 PXE 启动 → ProxyDHCP 下发 iPXE 固件 → TFTP 传输固件 → iPXE 通过 HTTP 获取引导脚本 → `sanboot iscsi:...` 连接 disklessd iSCSI target → 从该机位差分盘引导操作系统。母盘镜像本身需包含可引导系统（分区表/引导分区/系统文件）。

1. 放置 iPXE 固件（`boot-dir`，默认 `y-server/disklessd/data/boot`）：

```bash
bash scripts/fetch-ipxe.sh                      # 默认下载到 y-server/disklessd/data/boot
# 或手工：
# curl -fL -o y-server/disklessd/data/boot/undionly.kpxe https://boot.ipxe.org/undionly.kpxe
# curl -fL -o y-server/disklessd/data/boot/ipxe.efi     https://boot.ipxe.org/x86_64-efi/ipxe.efi
```

`boot-bios-file` 默认 `undionly.kpxe`（BIOS PXE 链式加载），`boot-efi-file` 默认 `ipxe.efi`（x64 UEFI PXE 链式加载），文件必须与这两个配置名一致。

2. `disklessd.json` 引导与 iSCSI 关键项：

```json
{
  "iscsi-addr": ":3260",
  "iscsi-iqn": "iqn.2024-01.netbar:diskless",
  "iscsi-initiator-prefix": "iqn.2024-01.netbar:",
  "iscsi-chap-user": "",
  "iscsi-chap-secret": "",
  "pxe-addr": ":67",
  "tftp-addr": ":69",
  "boot-dir": "data/boot",
  "boot-http": "http://192.168.1.20:22005",
  "boot-bios-file": "undionly.kpxe",
  "boot-efi-file": "ipxe.efi",
  "boot-machine-prefix": "PXE-"
}
```

- `boot-http` 必须是**顾客机可访问的无盘服务器地址**（局域网 IP，不要填 `127.0.0.1`）；留空时自动取 `boot-http` 主机 IP 或本机首个非回环 IPv4 + `addr` 端口，跨网段部署建议显式填写。
- `iscsi-addr` 必须监听在顾客机可达网卡（`:3260` = 所有网卡）；`iscsi-chap-secret` 非空即强制 CHAP/MD5，`iscsi-chap-user` 留空接受任意用户名；引导脚本会自动带上 `set username/password`。
- `pxe-addr`/`tftp-addr` 留空字符串可关闭对应服务；HTTP 与 iSCSI 可单独工作。需要与局域网现有 DHCP 共存：本服务的 ProxyDHCP 只响应 `PXEClient`/`iPXE` 客户端且 `yiaddr=0`、不分配 IP，不抢主 DHCP 角色；PXE 客户端必须与无盘服务器在同一广播域（或经 DHCP relay `giaddr` 转发）。
- 放行端口：`22005/tcp`（HTTP 与引导脚本）、`3260/tcp`（iSCSI）、`67/udp`（ProxyDHCP）、`69/udp`（TFTP）。Linux 绑定 67/69 需要 root 或 `sudo setcap 'cap_net_bind_service=+ep' ./disklessd`。

3. 机位映射：引导脚本的机位 ID 依次取 `?machine_id=`、`boot-dir/machines.json` 的 MAC→机位映射、`boot-machine-prefix` + MAC（如 `PXE-AABBCCDDEEFF`）。建议在 `data/boot/machines.json` 写：

```json
{"aa:bb:cc:dd:ee:ff": "A01"}
```

机位 ID 要能被 portal-ui 分组/授权识别（当前演示版任意非空即授权，生产接机位授权与 `docs/PORTAL-AUTH.md`）。

4. 启动脚本与 iSCSI 自检：

```bash
curl --noproxy '*' "http://127.0.0.1:22005/boot/script?machine_id=A01&mac=aa:bb:cc:dd:ee:ff"
# 期望包含：
#   #!ipxe
#   dhcp || goto retry
#   set initiator-iqn iqn.2024-01.netbar:A01
#   sanboot --no-describe iscsi:192.168.1.20::3260:0:iqn.2024-01.netbar:diskless || goto retry
curl --noproxy '*' http://127.0.0.1:22005/health   # iscsi.enabled=true / boot.http 为下发地址
```

非 PXE 启动验证（Linux 已装 open-iscsi）：

```bash
iscsiadm -m discovery -t st -p 192.168.1.20:3260          # 应发现 iqn.2024-01.netbar:diskless
iscsiadm -m node -T iqn.2024-01.netbar:diskless -p 192.168.1.20:3260 --login
lsblk                                                       # 新出现的盘即该发起端 IQN 对应机位的差分盘
iscsiadm -m node -T iqn.2024-01.netbar:diskless -p 192.168.1.20:3260 --logout
```

Windows：开始菜单运行「iSCSI 发起程序」→「发现门户」填 `<无盘服务器 IP>`（默认端口 3260）→「目标」选中 `iqn.2024-01.netbar:diskless` 连接；配置了 CHAP 时在「配置」页启用 CHAP 并填用户名/密钥。注意 iSCSI 目标名是共用的，机位由**发起端 IQN** 决定：请在「配置 → 发起程序名称」把 IQN 改成 `iqn.2024-01.netbar:A01`（与机位一致），或使用 `iscsi-initiator-prefix` 约定。

5. 真实 PXE 启动流程（排查顺序）：
   1. 顾客机 BIOS/UEFI 开启网络启动（PXE），与无盘服务器同一网段；
   2. 服务器日志出现 `ProxyDHCP 监听 :67`、`TFTP 监听 :69`；`GET /boot/undionly.kpxe` 或 `/boot/ipxe.efi` 返回固件字节（缺失时 `404` 并提示放入 `boot-dir`）；
   3. PXE ROM 通过 TFTP 下载 iPXE 固件，iPXE 再次 DHCP 收到 `http://<server>:22005/boot/script?...`；
   4. iPXE 执行 `sanboot iscsi:...`，`disklessd` 日志出现 `iSCSI 会话已连接 machine=... session=...`，此时 `GET /api/sessions` 可见挂载会话；
   5. 若母盘不是可引导系统（例如用 `POST /api/images` 建的空白盘或在用已安装系统的原始磁盘镜像），iPXE 会在 iSCSI 读盘后提示无可启动设备——请导入可引导的母盘镜像（含分区表/引导分区）。

> 没有物理顾客机时，可用 QEMU 验证无盘链路：`bash tests/disklessd/vm-test.sh`（iSCSI 直连启动探针/真实母盘）或按 [`DISKLESS-VM-TEST.md`](./DISKLESS-VM-TEST.md) §3.3 用 TAP 网桥做完整 PXE/iPXE 网络启动。

### 6.3 顾客机本机 iSCSI 虚拟盘（`c-diskless` 的 `iscsi-addr`）

`c-diskless` 既是 HTTP 协议代理，也在本机提供 iSCSI target，供 Windows/Linux 系统自带的 iSCSI 发起端把无盘会话挂成真实块设备（无需内核驱动）：

```json
{
  "iscsi-addr": "127.0.0.1:3260",
  "iscsi-iqn": "iqn.2024-01.netbar:c-diskless",
  "iscsi-chap-user": "",
  "iscsi-chap-secret": ""
}
```

- `iscsi-addr` 设空字符串关闭本机 iSCSI；默认只监听回环 `127.0.0.1:3260`，不要暴露到公网。若与 `disklessd` 在同一台机器联调，`disklessd` 已占用 `:3260`，请把 `c-diskless.json` 的 `iscsi-addr` 改成 `127.0.0.1:3261` 并在发起端填端口 3261。
- 连接前 `c-diskless` 需已能挂载会话（`auto-mount: true` 或 `POST /api/mount`）；iSCSI 登录时若尚未挂载会自动挂载，挂载被授权拒绝（403）则登录失败并记录日志。
- Windows：iSCSI 发起程序添加目标门户 `127.0.0.1`（或 `127.0.0.1:3261`）→ 连接目标 `iqn.2024-01.netbar:c-diskless`，在磁盘管理里联机/初始化即可看到该盘。
- Linux：`iscsiadm -m discovery -t st -p 127.0.0.1:3260 && iscsiadm -m node -T iqn.2024-01.netbar:c-diskless -p 127.0.0.1:3260 --login`，随后 `lsblk` 出现 `/dev/sdX`。
- 写路径：块写按分块做读-改-写并进入待写队列，SYNCHRONIZE CACHE（系统卸载/同步/关机前）触发 `Flush` 回写差分；`POST /api/reset` 后发起端需重新读取（或重新 scan）。
- macOS 无系统自带 iSCSI 发起端，需第三方发起工具；如使用 iSCSI 启动场景，则由 iPXE 直接连 `disklessd` 的 `iscsi-addr`，不经过本机代理。

## 7. 平台支持：Windows / Linux / macOS

### 7.1 支持结论

| 组件 | Windows | Linux | macOS | 说明 |
|---|---|---|---|---|
| `disklessd` 服务端 | ✅ | ✅ | ✅ | 纯 Go + 标准库，`CGO_ENABLED=0`，代码中无 Windows 专用 API；`package.sh` 交叉编译矩阵覆盖 `windows/{amd64,386,arm64}`、`linux/{amd64,arm64}`、`darwin/{amd64,arm64}`。Linux 归档为 `.tar.gz`，Windows/macOS 为 `.zip`；可执行文件 Windows 为 `disklessd.exe`，Linux 为 ELF `disklessd`，macOS 为 Mach-O `disklessd` |
| `portal-ui`（授权来源） | ✅ | ✅ | ✅ | 服务端 Go 程序跨平台；看板桌面界面 Wails 支持 Windows NSIS / Linux deb / macOS dmg（Linux 需系统 GTK4/WebKitGTK，macOS 为 `.app` 便携 zip + dmg） |
| 顾客机引导代理 `c-diskless` | ✅ | ✅ | ✅ | 纯 Go 标准库 + `CGO_ENABLED=0`，无平台专用代码；`package.sh` 交叉编译覆盖三平台（随 `y-client` 组件包发布，端口 `127.0.0.1:23002`）。负责 HTTP 块协议代理、缓存、写合并回写与重挂 |
| 顾客机虚拟磁盘 / PXE/iPXE 引导 | ✅（系统 iSCSI 发起端 + PXE/iPXE） | ✅（open-iscsi + PXE/iPXE） | ✅ 服务端（PXE/iPXE + iSCSI target） | `disklessd` 提供 iSCSI target 与 ProxyDHCP/TFTP/HTTP 引导脚本（纯 Go 跨平台）；`c-diskless` 提供本机 iSCSI target 供系统发起端接入。macOS 无内置 iSCSI 发起端，需第三方发起工具；iPXE 固件需放置到 `boot-dir`（`scripts/fetch-ipxe.sh`） |

也就是说：**无盘服务端（含 iSCSI target 与 PXE/iPXE 引导）和顾客机代理 `c-diskless`（HTTP 代理 + 本机 iSCSI 虚拟盘）均支持 Windows / Linux / macOS**。顾客机可通过两条路径把会话变成真实块设备：① PXE/iPXE 网络启动后由 iPXE 直接 `sanboot iscsi:...` 连服务端 iSCSI target（无需本机代理）；② 启动后在顾客机运行 `c-diskless`，用系统自带 iSCSI 发起端连接本机回环 iSCSI target（Windows 原生 / Linux open-iscsi；macOS 需第三方 iSCSI 发起端）。服务端协议、代理与 `.img` 原始镜像格式与宿主系统无关，可跨系统互通；真实无盘引导还要求母盘本身是可启动的系统镜像。

### 7.2 在 Linux / macOS 上构建

在仓库根目录（工作区已配置 `go.work`）：

```bash
# Linux 本机
cd y-server/disklessd && CGO_ENABLED=0 go build -o disklessd ./cmd/disklessd
cd ../../y-client/nbclient/c-diskless && CGO_ENABLED=0 go build -o c-diskless ./cmd/c-diskless

# macOS 本机
cd y-server/disklessd && CGO_ENABLED=0 go build -o disklessd ./cmd/disklessd

# 交叉编译示例（在任意平台产出目标平台可执行文件）
cd y-server/disklessd
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o disklessd-linux-amd64 ./cmd/disklessd
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o disklessd-linux-arm64 ./cmd/disklessd
GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -o disklessd-darwin-arm64 ./cmd/disklessd
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o disklessd.exe ./cmd/disklessd
```

整包产物（含配置与归档）可用打包脚本交叉构建（**非目标系统本机打包桌面界面时需设置 `SKIP_INSTALLERS=1`**）：

```bash
# 在 Linux/macOS/Windows 上均可执行，产出 dist/ 下对应平台目录与 y-server-<版本>-<os>-<arch> 归档
SKIP_INSTALLERS=1 TARGET_OS=linux  GOARCH=amd64 bash scripts/package.sh
SKIP_INSTALLERS=1 TARGET_OS=darwin GOARCH=arm64 bash scripts/package.sh
```

### 7.3 Linux / macOS 部署差异与注意点

- 可执行权限：解压/拷贝后 `chmod +x disklessd c-diskless`。
- 路径：`data` 相对路径按启动时工作目录解析；systemd/launchd 请显式写 `WorkingDirectory` 或使用绝对 `data` 路径。
- 大小写敏感：Linux 文件系统通常区分大小写，镜像名 `Win11` 与 `win11` 是两个母盘；`portal-ui` 分组里的 `disk_image` 必须与无盘服务器上的镜像名**完全一致**。建议统一用小写字母、数字、下划线/中划线。
- 权限：运行用户需对 `data/` 有读写权限（含 `data/images`、`data/sessions`）；若用 systemd 建议使用独立用户并 `chown -R` 数据目录。
- 端口与防火墙：Linux 用 ufw/firewalld 放行 `22005/tcp`、`3260/tcp`、`67/udp`、`69/udp`；`disklessd` 绑定 67/69 需 root 或 `setcap cap_net_bind_service=+ep`；macOS 首次监听会触发“允许传入连接”提示，或用 `pfctl` 放行。
- `-config` 指向绝对路径，避免依赖服务管理器的工作目录。
- `disklessd` 与 `c-diskless` 没有各平台的原生安装包/服务注册（见 `docs/PACKAGING.md` 的分端安装包只覆盖三个桌面界面）；Windows 可用任务计划/服务包装器，Linux 用 systemd，macOS 用 launchd（见 §3.3）。

## 8. 常见问题排查

| 现象 | 可能原因 | 处理 |
|---|---|---|
| 启动即退出并报 `json: unknown field` | `disklessd.json` 有多余/拼写错误的键 | 只保留 `addr`/`portal`/`data`/`chunk`/`strict-auth` |
| `POST /api/session` 返回 `403` 且提示 portal 不可达 | `portal` 地址错误、带尾部斜杠、或未启动 portal-ui；`strict-auth=true` | 检查 `portal`（如 `http://192.168.1.10:22000`），`curl http://<portal>/api/diskless/auth?machine_id=A01` 验证；确认网络/防火墙 |
| 挂载提示“尚无母盘” | 未创建/导入母盘，或 `data` 路径与预期不一致 | 查看 `/api/images` 与启动日志中的 `data=`；`data` 建议绝对路径 |
| 挂载提示“母盘 X 不存在” | 分组 `disk_image` 与母盘名不一致（大小写/拼写） | 修正分组 `disk_image` 或 `POST /api/images` 使用同名 |
| 403 “未授权” | portal-ui 返回 `authorized:false`（当前为空 `machine_id` 才会出现） | 请求体确保带 `machine_id` |
| 写块 400 `bad body` / `块号越界` | 请求体为空、超过 `chunk_size`，或 `idx * chunk_size >= 镜像大小` | 用 `head -c <chunk_size>` 控制大小，核对 `/api/images` 的 `size` 与 `chunk_size` |
| 读块 404 | `sid` 不存在/已删除，或 `idx` 非法 | `/api/sessions` 确认会话仍存在 |
| 删除母盘报“正在被机位使用” | 仍有会话引用该镜像 | 先 `DELETE /api/session/{sid}` 释放所有相关会话 |
| 改了 `chunk` 后读块内容错乱 | 已有母盘/会话按旧块大小写入 | 恢复原 `chunk`，或清空全部会话后统一重建 |
| 还原后仍读到旧数据 | 客户端本地缓存未失效 | 还原后丢弃客户端缓存并重新读取块 |
| `curl` 访问本机被代理拦截 | 系统设置了 HTTP_PROXY | 加 `--noproxy '*'`（或 `curl.exe --noproxy "*"`） |
| 镜像名非法 | 含点号、空格、中文或超长 | 使用字母/数字/下划线/中划线，长度 ≤ 64 |
| 启动日志提示 ProxyDHCP/TFTP 监听失败 | 端口 67/69 被占用（如 dnsmasq）、Linux 非 root 无低端口权限，或地址配置非法 | 停止冲突服务；用 root/systemd 或 `setcap cap_net_bind_service=+ep disklessd`；或改用高位端口并在测试时显式配置 |
| PXE 客户端拿不到引导文件 / 一直 DHCP | 与主 DHCP 不在同一广播域、VLAN 未放行、或主 DHCP 已下发其他 bootfile | 确认同一二层网段并放行 UDP 67/69；无盘服务器 `boot-http` 用客户端可达 IP；`curl /boot/script?...` 自检 |
| `/boot/undionly.kpxe` 返回 404 | `boot-dir` 中没有对应固件，或 `boot-bios-file`/`boot-efi-file` 名字不一致 | 运行 `bash scripts/fetch-ipxe.sh`，核对 `boot-dir` 与配置项 |
| iPXE 执行脚本后停在 `sanboot` 或报目标错误 | 3260 未放行、`iscsi-iqn` 不一致、CHAP 配置与脚本不一致、或母盘不可引导 | 用 `iscsiadm -m discovery -t st -p <server>:3260` 验证；`/api/sessions` 看是否有新会话；确认镜像含可引导系统 |
| iSCSI 登录返回 Authorization failure / 机位未授权 | portal 授权拒绝、`iscsi-initiator-prefix` 解析出的机位不对、或 CHAP 密钥不一致 | 查看发起端 IQN 是否为 `iqn.2024-01.netbar:<机位>`；检查 `iscsi-chap-user/secret` 与脚本/发起端一致；检查 `disklessd` 日志 |
| `c-diskless` 日志“本机 iSCSI 监听 3260 失败” | 同机运行了 `disklessd` 或另一代理占用 3260 | 把 `c-diskless.json` 的 `iscsi-addr` 改为 `127.0.0.1:3261`（或关闭 `disklessd` 的 iSCSI）并在发起端填对应端口 |
| 系统 iSCSI 发起端连接成功但看不到盘 | 未在 iSCSI 会话上建立/扫描磁盘，或会话挂载被拒 | Windows 在磁盘管理中联机/重新扫描；Linux 执行 `iscsiadm -m session --rescan`；确认 `c-diskless` 已挂载且 `/health` 显示 `mounted` |

## 9. 备份、容量与运维建议

- **母盘备份**：`data/images/*.img` 是唯一基础数据，建议保留原始镜像副本或定期快照；会话目录是临时差分，无需长期备份。
- **容量估算**：`母盘总量 + 并发机位数 × 平均差分写入量`；启动前确认磁盘余量，避免写块时磁盘满导致接口报错（当前无磁盘空间预检）。
- **日常清理**：离场机位调用 `DELETE /api/session/{sid}`；换场次/换机位前调用 `reset` 或重新挂载。
- **安全**：本版 HTTP/iSCSI 管理与会话接口无鉴权，务必用防火墙/内网隔离限制 `:22005`、`:3260`、`67/udp`、`69/udp`；不要把服务暴露到公网。生产接入 `docs/PORTAL-AUTH.md` 的 end 鉴权与 CHAP 后再开放给顾客机网段。
- **升级与更新**：`portal-ui` 会按 IDC manifest 把 `target=diskless` 的更新包安装到 `updates/diskless/<版本>/`，但当前 `disklessd` 不自动消费该目录；升级时停服替换可执行文件并保留 `disklessd.json` 与 `data/`（版本变化见 `/health` 的 `version`）。
