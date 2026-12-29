# c-diskless · 顾客机无盘引导代理

## 定位

运行在顾客机侧的**无盘引导协议代理**：作为 `y-client` 与无盘服务器 `y-server/disklessd` 之间的客户端实现，消费 disklessd 的 HTTP 分块协议（母盘挂载 / 差分回写 / 秒级还原），并为后续块设备驱动或虚拟磁盘层提供稳定的本机 HTTP 块接口。

- 提供**本机 iSCSI target 虚拟盘**（默认 `127.0.0.1:3260`，目标 `iqn.2024-01.netbar:c-diskless`），Windows/Linux 用系统自带 iSCSI 发起端连接即可得到真实块设备（无需内核驱动）；PXE/iPXE 引导由服务端 `disklessd` 提供（见 `docs/DISKLESS-CONFIG.md` §6.2）。
- 纯 Go 标准库实现，可交叉编译到 Windows / Linux / macOS；默认只监听 `127.0.0.1`。
- 不直连数据库；所有状态经 `disklessd` HTTP API 落在无盘服务器上。

## 职责

1. 启动后（或首次读写块时）调用 `disklessd POST /api/session` 挂载会话，取得 `session.id`、分块大小与镜像大小。
2. 按块读取母盘/差分数据，本地维护一个内存 LRU 读缓存（`cache-mb` 限制容量）。
3. 写块进入待写队列（按块号合并，同一块多次写只保留最新内容），按 `flush-interval` 定时批量回写到 disklessd 的差分盘；`flush-interval` 设为 `0s` 时退化为同步直写。
4. 会话丢失（上游 404）自动重新挂载并重试请求，待写块保留并在新会话继续回写；网络错误/5xx 按 `retry-count`、`retry-interval` 重试。
5. 提供显式还原（清空差分与本地缓存）、解除挂载（先回写再删除会话）；退出时默认回写并解除挂载（`unmount-on-exit`）。
6. 本机 HTTP 接口供测试工具/运维消费；另在本机提供 **iSCSI target**，把 OS 原生 iSCSI 发起端的块读写映射到上述 HTTP 块协议后端（部分块写做读-改-写、SYNCHRONIZE CACHE 触发回写），`iscsi-addr` 置空可关闭。
7. 本机接口与 iSCSI 均只监听回环地址，不做登录鉴权，依赖本机隔离。

## 配置

`c-diskless.json` 与程序同目录（或当前目录，`-config <文件>` 指定）；未知键会报错。优先级：`-config` → 程序同目录 → 当前目录 → 内置默认值；`NETBAR_DISKLESSD_URL` 环境变量可覆盖 `diskless`。

```json
{
  "addr": "127.0.0.1:23002",
  "diskless": "http://127.0.0.1:22005",
  "machine-id": "",
  "image": "",
  "cache-mb": 64,
  "flush-interval": "1s",
  "retry-count": 3,
  "retry-interval": "1s",
  "request-timeout": "15s",
  "auto-mount": true,
  "unmount-on-exit": true,
  "iscsi-addr": "127.0.0.1:3260",
  "iscsi-iqn": "iqn.2024-01.netbar:c-diskless",
  "iscsi-chap-user": "",
  "iscsi-chap-secret": ""
}
```

| 键 | 默认值 | 说明 |
|---|---|---|
| `addr` | `127.0.0.1:23002` | 本机代理 HTTP 监听地址；只供本机驱动/测试使用，勿绑定公网地址 |
| `diskless` | `http://127.0.0.1:22005` | disklessd 基地址（不带尾部斜杠） |
| `machine-id` | 空 = 本机 hostname，取不到时 `A01` | 机位 ID，作为 `POST /api/session` 的 `machine_id` |
| `image` | 空 = 由 disklessd 按分组 `disk_image` 或首个母盘选择 | 指定母盘名（不含 `.img`） |
| `cache-mb` | `64` | 本地读缓存上限（MB）；`0` 关闭读缓存 |
| `flush-interval` | `1s` | 待写块定时回写间隔；`0s` 表示同步直写（每次写请求立即落差分） |
| `retry-count` | `3` | 上游网络错误/5xx 的重试次数（不含首次请求） |
| `retry-interval` | `1s` | 重试间隔；也用于启动挂载失败后的重试间隔 |
| `request-timeout` | `15s` | 单次请求 disklessd 的超时 |
| `auto-mount` | `true` | 启动后在后台尝试挂载（失败按 `retry-interval` 持续重试，直到成功或退出） |
| `unmount-on-exit` | `true` | 正常退出时先回写待写块并 `DELETE /api/session/{sid}` 解除挂载（下次启动从干净基线开始）；崩溃/断电时会话保留在 disklessd，重启后复用（可手工还原） |
| `iscsi-addr` | `127.0.0.1:3260` | 本机 iSCSI 虚拟盘监听地址（TCP）；空字符串关闭。同机运行 `disklessd` 时改高位端口（如 `127.0.0.1:3261`）避免 3260 冲突 |
| `iscsi-iqn` | `iqn.2024-01.netbar:c-diskless` | 本机 iSCSI target 名称（OS 发起端连接的目标 IQN） |
| `iscsi-chap-user` / `iscsi-chap-secret` | 空 | 配置 `iscsi-chap-secret` 后要求发起端 CHAP/MD5 认证；用户名留空接受任意 CHAP 名 |

> 当前 `disklessd` 的授权为 `machine_id` 反向校验（`POST /api/diskless/auth?machine_id=`）；`docs/PORTAL-AUTH.md` 的 end 令牌鉴权（`diskless-01` / `nbp_e_`）落地时由后续版本补充到本代理请求头。

## 本机 HTTP 接口（协议代理）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 存活检查：`{ok, service:"c-diskless", version, mounted, machine_id, session_id, chunk_size, pending_chunks, iscsi_addr, iscsi_iqn}` |
| GET | `/api/status` | 会话、缓存、待写块、累计统计与最近错误（供看门狗/测试查看） |
| POST | `/api/mount` | 请求体可选 `{machine_id, image}`；挂载/复用会话（不传字段用配置值），返回 `{ok, session}` |
| GET | `/api/block/{idx}` | 读一个分块，返回 `application/octet-stream` 原始字节；优先待写块与本地缓存，未命中走 disklessd |
| POST | `/api/block/{idx}` | 写一个分块，请求体为原始字节（`<= chunk_size`）；`flush-interval>0` 时先入待写队列，否则同步回写 |
| POST | `/api/flush` | 立即回写全部待写块，返回 `{ok, flushed, pending}` |
| POST | `/api/reset` | 秒级还原：清空该会话在 disklessd 的差分块，同时清空本地缓存与待写块 |
| POST | `/api/unmount` | 回写待写块后解除挂载并删除会话 |

错误统一返回 JSON `{ok:false, error}`：参数错误 `400`、授权拒绝 `403`、上游异常 `502`、disklessd 不可达 `503`；块读取的未找到/越界由上游或本地参数校验决定。

### 本机 iSCSI 虚拟盘（驱动接入）

- 启动后 `c-diskless` 在 `iscsi-addr` 上提供 iSCSI target：`Open` 时若尚未挂载会先按配置（`machine-id`/`image`）挂载会话；挂载被授权拒绝时 iSCSI 登录失败并在日志记录原因。
- Windows（系统「iSCSI 发起程序」）：发现门户 `127.0.0.1`（或配置端口）→ 连接目标 `iqn.2024-01.netbar:c-diskless`（配置了 CHAP 则填用户名/密钥）→ 磁盘管理联机即可看到块设备。
- Linux（`open-iscsi`）：`iscsiadm -m discovery -t st -p 127.0.0.1:3260`；`iscsiadm -m node -T iqn.2024-01.netbar:c-diskless -p 127.0.0.1:3260 --login`；`lsblk` 查看新盘。
- macOS 无内置 iSCSI 发起端，需第三方 iSCSI initiator；PXE/iSCSI 启动场景由服务端 `disklessd` 直接提供。
- 能力边界：支持 READ/WRITE(6/10/12/16)、INQUIRY、READ CAPACITY(10/16)、SYNCHRONIZE CACHE、MODE SENSE/SELECT、REPORT LUNS、TEST UNIT READY/REQUEST SENSE 等最小 SCSI 子集；只暴露 LUN 0（当前会话盘），不协商 digest/ERL；逻辑块 512 字节；`iscsi-addr` 默认只监听回环。
- 写路径：部分块写入按分块读-改-写并进入待写队列，系统发 SYNCHRONIZE CACHE（卸载/同步/关机前）时触发 `Flush` 回写差分；`POST /api/reset` 后需让发起端重新读取（重新 scan/挂载）。

## 与块设备/虚拟盘的边界约定

- 驱动/虚拟磁盘层只需实现本机 HTTP 客户端：`POST /api/mount` → 按 `chunk_size`（来自 `/api/status` 的 `chunk_size`）读写 `/api/block/{idx}` → 关机前 `POST /api/unmount`。
- 驱动层负责把扇区/偏移换算成 `idx = offset / chunk_size` 与块内偏移；对跨越块边界的 IO 需自行拆分。
- 代理不暴露原始块设备节点，也不处理分区表/文件系统语义（由驱动或镜像内操作系统处理）。

## 运行

```bash
cd y-client/nbclient/c-diskless
go build -o bin/c-diskless.exe ./cmd/c-diskless
./bin/c-diskless.exe                  # 读取同目录 c-diskless.json
./bin/c-diskless.exe -config /path/to/c-diskless.json
```

发布产物位于 `dist/y-client/nbclient/c-diskless/`（`c-diskless(.exe)` + `c-diskless.json`）；Linux 产物无后缀，macOS 为原生 Mach-O 可执行文件。

## 与守护服务 / 看门狗的启动顺序

1. 无盘服务器 `disklessd` 与门店 `portal-ui` 先就绪；
2. 顾客机启动 `c-diskless`（无盘环境建议作为开机早期服务；代理默认会自动重试挂载，不阻塞本机启动）；
3. 再启动 `c-guardian`、`c-patcher` 与界面 `c-ui`。`c-guardian` 或运维脚本可用 `GET http://127.0.0.1:23002/health` 判断无盘代理是否已就绪；`c-diskless` 不参与 `c-guardian` 看门狗列表，需由系统服务管理器（Windows 服务包装 / systemd / launchd）托管。

## 测试

- `go test ./...`：使用本地假 disklessd 覆盖挂载/读写/还原/解除、缓存命中与淘汰、异步写合并、404 自动重挂并保留待写块、读取重试、授权 403、本机 HTTP 代理接口，以及本机 iSCSI target 端到端（真实 iSCSI 协议读写/部分块读改写/SYNCHRONIZE CACHE 回写/Reset 回落母盘/授权拒绝）。
- `bash tests/c-diskless/unit.sh`、`bash tests/c-diskless/e2e.sh`、`bash scripts/e2e.sh`（全链路含代理挂载/写合并/回写/还原）。

## TODO

统一待办见 [TODO.md](../../../TODO.md)；无盘系统规划见 [`docs/DISKLESS.md`](../../../docs/DISKLESS.md)，配置实践见 [`docs/DISKLESS-CONFIG.md`](../../../docs/DISKLESS-CONFIG.md)。
