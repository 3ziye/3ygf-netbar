# 无盘配置实践（disklessd）

> 适用范围：`y-server/disklessd`（当前 `0.2.0`，默认 `:9105`）与 `y-server/portal-ui` 的 `/api/diskless/auth` 对接。实现盘点与后续路线见 [`DISKLESS.md`](./DISKLESS.md)。
>
> 说明：当前版本已实现**服务端 HTTP 分块协议**（母盘只读共享、每机位差分回写、秒级还原、挂载前授权）与**顾客机引导协议代理** `y-client/nbclient/c-diskless`（挂载、读缓存、写合并回写、自动重挂、还原/解除挂载，本机 HTTP 块接口）；块设备驱动（iSCSI/虚拟磁盘）与 PXE/iPXE 引导另立项。本文指导如何把服务端、授权链路与引导代理配好并用 curl 验证。

## 1. 部署形态与前置条件

```
portal-ui（门户中心，默认 :19001）
   ▲  POST /api/diskless/auth?machine_id=A01（挂载前反向授权）
   │
disklessd（无盘服务器，独立机器，默认 :9105）
   ├─ data/images/<name>.img        母盘（只读共享）
   └─ data/sessions/<sid>/...       每机位差分盘（meta.json + <idx>.bin）

顾客机 c-diskless（引导代理，默认 127.0.0.1:19110）→ HTTP 分块协议访问 disklessd
  └─ 本机 HTTP 块接口供后续块设备驱动/虚拟磁盘层消费
```

前置条件：

- 一台部署 `disklessd` 的无盘服务器（与门店服务器可以是同一台，也可以是独立机器）；磁盘容量按 `母盘大小 + 并发机位差分增量` 预留。
- 一台可访问的 `portal-ui`（门店服务器），且看板/控制台能管理分组与机位成员。
- 网络：无盘服务器到 `portal-ui` 的 `:19001` 可达；顾客机到无盘服务器的 `:9105` 可达（由 `c-diskless` 或 curl 访问）。
- 部署顺序：先起 `portal-ui`（至少保证授权接口可用），再起 `disklessd`；单机开发可用 `bash scripts/start.sh` 一键拉起。

## 2. 配置 portal-ui（授权与分组）

`y-server/portal-ui/portal-ui.json` 中把 `diskless` 指向无盘服务器地址（默认 `http://127.0.0.1:9105`；多机部署时改这里，或用环境变量 `NETBAR_DISKLESSD_URL=http://<无盘机>:9105` 覆盖，环境变量优先于 JSON）：

```json
{
  "addr": ":19001",
  "diskless": "http://192.168.1.20:9105"
}
```

分组镜像配置（授权返回的 `disk_image` 来源）：

1. 打开 portal-ui 看板/控制台（`http://<门店服务器>:19001/status`），进入分组管理。
2. 新建/编辑分组，`disk_image` 填**无盘服务器上的母盘名**（不含 `.img`，如 `win11-lab`）。
3. 把机位（`machine_id`，如 `A01`）加入该分组的成员列表。
4. 校验授权接口：

```bash
# 返回 {"ok":true,"authorized":true,"machine_id":"A01","disk_image":"win11-lab","group":{...}}
curl --noproxy '*' -X POST "http://127.0.0.1:19001/api/diskless/auth?machine_id=A01"
```

当前授权语义（演示版）：`machine_id` 非空即 `authorized=true`；有分组则带出 `group` 与 `disk_image`。生产鉴权已规划为 `end` 令牌（`docs/PORTAL-AUTH.md`、`docs/DISKLESS.md` P0）。

## 3. 配置并启动 disklessd

### 3.1 配置文件

`disklessd.json` 与程序同目录（或当前工作目录），也可用 `-config <文件>` 指定。查找顺序：`-config` → 程序同目录 → 当前目录；**未知键会报错**（拼写错误会启动失败）。

```json
{
  "addr": ":9105",
  "portal": "http://127.0.0.1:19001",
  "data": "data",
  "chunk": 4,
  "strict-auth": true
}
```

| 键 | 默认值 | 说明 |
|---|---|---|
| `addr` | `:9105` | 监听地址。`0.0.0.0:9105` 或 `:9105` 允许局域网访问；只验本机可设 `127.0.0.1:9105` |
| `portal` | `http://127.0.0.1:19001` | portal-ui 基地址，**不要带尾部斜杠**（代码直接拼接 `/api/diskless/auth`） |
| `data` | `data` | 数据目录（`images/`、`sessions/`）。**相对路径按进程当前工作目录解析**，生产建议写绝对路径（如 `D:\\netbar\\disklessd\\data` 或 `/var/lib/disklessd`） |
| `chunk` | `4` | 分块大小（MB），`<=0` 按 4。**一旦有母盘/会话后不要再改**，否则块偏移与已有会话不一致 |
| `strict-auth` | `true` | `true`：portal 不可达或响应异常时拒绝挂载；`false`：仅本机单测/离线演示用，不可达时放行 |

> 安全提醒：当前版本的镜像管理、会话读写/还原/删除接口均**无鉴权**，仅适合可信内网或本机验证。生产环境请用防火墙限制 `:9105` 只允许无盘服务器网段访问，并关注 `docs/DISKLESS.md` 的 P0 鉴权改造。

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
netsh advfirewall firewall add rule name="disklessd 9105" dir=in action=allow protocol=TCP localport=9105
```

```bash
# Linux (ufw / firewalld)
sudo ufw allow 9105/tcp
sudo firewall-cmd --add-port=9105/tcp --permanent && sudo firewall-cmd --reload
```

启动日志示例：`disklessd 0.2.0 监听 :9105（portal=http://127.0.0.1:19001 data=D:\...\data chunk=4MB strict-auth=true）`。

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

母盘命名为 `^[A-Za-z0-9_-]{1,64}$`，存放在 `data/images/<name>.img`。两种方式：

方式 A：创建空白稀疏母盘（秒级完成，适合先跑通协议；空白盘写入真实系统需要用导入方式）：

```bash
curl --noproxy '*' -X POST http://127.0.0.1:9105/api/images \
  -H "Content-Type: application/json" \
  -d '{"name":"win11-lab","size_gb":64}'
```

方式 B：从无盘服务器本机文件导入原始镜像（`source` 是**无盘服务器上的本地路径**，不是 URL；导入是整文件复制，耗时与文件大小成正比；**已存在同名镜像会被覆盖**，勿在机位使用中覆盖，建议换新名字）：

```bash
# Linux/macOS
curl --noproxy '*' -X POST http://127.0.0.1:9105/api/images \
  -H "Content-Type: application/json" \
  -d '{"name":"win11-lab","source":"/srv/images/win11-lab.img"}'
```

```powershell
# Windows PowerShell：把 JSON 写入文件再上传，避免命令行引号转义问题
'{"name":"win11-lab","source":"D:\\images\\win11-lab.img"}' | Set-Content -Encoding ascii image.json
curl.exe --noproxy "*" -X POST http://127.0.0.1:9105/api/images `
  -H "Content-Type: application/json" --data-binary "@image.json"
```

查看母盘列表：

```bash
curl --noproxy '*' http://127.0.0.1:9105/api/images
# {"images":[{"name":"win11-lab","size":68719476736,"chunks":16384,"chunk_size":4194304}]}
```

- 删除母盘（有会话占用时拒绝）：`curl -X DELETE http://127.0.0.1:9105/api/images/win11-lab`
- 当前版本无校验和与元数据，导入前请自行确认镜像完整性与可用空间（导入期间源文件与目标文件同时占盘）。

## 5. 挂载会话与块协议验证

母盘、分组与授权都就绪后，按顾客机流程验证：

```bash
BASE=http://127.0.0.1:9105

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
curl --noproxy '*' http://127.0.0.1:9105/health
# 状态全量（母盘 + 会话）
curl --noproxy '*' http://127.0.0.1:9105/api/status
# 门户中心汇总（无盘块含 images/sessions/uptime_s）
curl --noproxy '*' http://127.0.0.1:19001/api/overview
# 门户中心连接状态（disklessd 应为 online，探活 /health）
curl --noproxy '*' http://127.0.0.1:19001/api/connections
# 浏览器查看连接拓扑
# http://<门店服务器>:19001/status
```

- 仓库自带脚本：`bash tests/disklessd/unit.sh`（编译 + 真实进程冒烟：建盘→挂载→写读→还原）、`bash tests/c-diskless/unit.sh`（引导代理单测）、`bash scripts/e2e.sh`（全链路含无盘与引导代理）。
- 本机单测若不想连 portal-ui，可临时把 `strict-auth` 设为 `false`（仅测试环境）。

### 6.1 顾客机引导代理 `c-diskless` 配置实践

`c-diskless` 运行在顾客机上，作为 disklessd 的协议客户端与后续块设备驱动的本机接口层（源码 `y-client/nbclient/c-diskless`，详见模块 README）。

1. 配置文件 `c-diskless.json` 与程序同目录（或 `-config <文件>`；未知键报错）：

```json
{
  "addr": "127.0.0.1:19110",
  "diskless": "http://192.168.1.20:9105",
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
AGENT=http://127.0.0.1:19110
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

## 7. 平台支持：Windows / Linux / macOS

### 7.1 支持结论

| 组件 | Windows | Linux | macOS | 说明 |
|---|---|---|---|---|
| `disklessd` 服务端 | ✅ | ✅ | ✅ | 纯 Go + 标准库，`CGO_ENABLED=0`，代码中无 Windows 专用 API；`package.sh` 交叉编译矩阵覆盖 `windows/{amd64,386,arm64}`、`linux/{amd64,arm64}`、`darwin/{amd64,arm64}`。Linux 归档为 `.tar.gz`，Windows/macOS 为 `.zip`；可执行文件 Windows 为 `disklessd.exe`，Linux 为 ELF `disklessd`，macOS 为 Mach-O `disklessd` |
| `portal-ui`（授权来源） | ✅ | ✅ | ✅ | 服务端 Go 程序跨平台；看板桌面界面 Wails 支持 Windows NSIS / Linux deb / macOS dmg（Linux 需系统 GTK4/WebKitGTK，macOS 为 `.app` 便携 zip + dmg） |
| 顾客机引导代理 `c-diskless` | ✅ | ✅ | ✅ | 纯 Go 标准库 + `CGO_ENABLED=0`，无平台专用代码；`package.sh` 交叉编译覆盖三平台（随 `y-client` 组件包发布，端口 `127.0.0.1:19110`）。负责 HTTP 块协议代理、缓存、写合并回写与重挂 |
| 顾客机块设备驱动 / PXE 引导 | ⏳ 未实现 | ⏳ 未实现 | ⏳ 未实现 | iSCSI/虚拟磁盘驱动与 PXE/iPXE 引导另立项（`docs/DISKLESS.md` P3）；当前各平台只能通过 `c-diskless` 的本机 HTTP 块接口读写块，尚不能让操作系统直接无盘启动 |

也就是说：**无盘服务端与引导协议代理 `c-diskless` 本身完整支持 Linux 与 macOS**，在 Linux/macOS 上可以部署服务端、建母盘、挂载会话、差分读写与还原，并在顾客机上运行 `c-diskless` 通过协议代理读写块；但**目前还没有能把块设备暴露给操作系统并完成网络启动的驱动/PXE 实现**（无论哪个平台），所以 Linux/macOS 暂时只能作为无盘服务端、协议验证环境或协议代理运行环境，不能直接完成“无盘启动顾客机”。服务端协议、代理与 `.img` 原始镜像格式与宿主系统无关，可跨系统互通。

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
- 端口与防火墙：Linux 用 ufw/firewalld 放行 `9105/tcp`；macOS 首次监听会触发“允许传入连接”提示，或用 `pfctl` 放行。
- `-config` 指向绝对路径，避免依赖服务管理器的工作目录。
- `disklessd` 与 `c-diskless` 没有各平台的原生安装包/服务注册（见 `docs/PACKAGING.md` 的分端安装包只覆盖三个桌面界面）；Windows 可用任务计划/服务包装器，Linux 用 systemd，macOS 用 launchd（见 §3.3）。

## 8. 常见问题排查

| 现象 | 可能原因 | 处理 |
|---|---|---|
| 启动即退出并报 `json: unknown field` | `disklessd.json` 有多余/拼写错误的键 | 只保留 `addr`/`portal`/`data`/`chunk`/`strict-auth` |
| `POST /api/session` 返回 `403` 且提示 portal 不可达 | `portal` 地址错误、带尾部斜杠、或未启动 portal-ui；`strict-auth=true` | 检查 `portal`（如 `http://192.168.1.10:19001`），`curl http://<portal>/api/diskless/auth?machine_id=A01` 验证；确认网络/防火墙 |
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

## 9. 备份、容量与运维建议

- **母盘备份**：`data/images/*.img` 是唯一基础数据，建议保留原始镜像副本或定期快照；会话目录是临时差分，无需长期备份。
- **容量估算**：`母盘总量 + 并发机位数 × 平均差分写入量`；启动前确认磁盘余量，避免写块时磁盘满导致接口报错（当前无磁盘空间预检）。
- **日常清理**：离场机位调用 `DELETE /api/session/{sid}`；换场次/换机位前调用 `reset` 或重新挂载。
- **安全**：本版接口无鉴权，务必用防火墙/内网隔离限制 `:9105`；不要把 `:9105` 暴露到公网。生产接入 `docs/PORTAL-AUTH.md` 的 end 鉴权后再开放给顾客机网段。
- **升级与更新**：`portal-ui` 会按 IDC manifest 把 `target=diskless` 的更新包安装到 `updates/diskless/<版本>/`，但当前 `disklessd` 不自动消费该目录；升级时停服替换可执行文件并保留 `disklessd.json` 与 `data/`（版本变化见 `/health` 的 `version`）。
