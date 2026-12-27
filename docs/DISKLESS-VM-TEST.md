# 无盘虚拟机测试（QEMU）

> 适用范围：`y-server/disklessd` 的 iSCSI target / PXE-iPXE 引导链路。配置见 [`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)，母盘制作见 [`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)，现状与规划见 [`DISKLESS.md`](./DISKLESS.md)。
>
> 测试脚本：`tests/disklessd/vm-test.sh`；配套单元测试：`tests/disklessd/unit.sh`（含 Go 测试 `internal/vmtest`、`internal/server` 的 iSCSI 探针启动测试）；配套 e2e 检查：`tests/disklessd/e2e.sh`、`scripts/e2e.sh`。

## 1. 原理与两种启动方式

虚拟机测试用本机 QEMU 作为顾客机，直接验证 `disklessd` 提供的无盘启动盘，不需要另接一台物理机：

```text
方式 A（脚本默认，iSCSI 直连，等价于 iPXE sanboot 的最终阶段）
  QEMU 虚拟机
    └─ blockdev driver=iscsi（initiator-name=iqn.2024-01.netbar:<机位>）
         → disklessd iSCSI target（默认 :3260，测试用 :13270）
           → 按发起端 IQN 解析机位并自动挂载会话（每机独立差分盘）
             → LUN 0 首扇区/分区 → 虚拟机固件执行引导代码或操作系统

方式 B（完整 PXE/iPXE 网络启动，手工/独立网段）
  虚拟机 PXE ROM → 主 DHCP 分配 IP + disklessd ProxyDHCP(:67) 下发引导信息
    → TFTP(:69) 下载 undionly.kpxe / ipxe.efi
      → HTTP GET /boot/script?mac=... → #!ipxe 脚本
        → sanboot iscsi:<无盘机>::<端口>:0:<target-iqn>
```

- **方式 A** 由 `tests/disklessd/vm-test.sh` 自动执行：脚本临时起一个 `disklessd`（独立数据目录、HTTP `127.0.0.1:19125`、iSCSI `127.0.0.1:13270`，关闭 PXE/TFTP），QEMU 用 `-blockdev` 连接其 iSCSI 目标启动，验证虚拟机固件 → iSCSI 读取 → 执行引导代码/系统，以及机位会话自动创建、秒级还原。
- **方式 B** 额外覆盖 ProxyDHCP、TFTP 与 iPXE 脚本这几段网络协议；这些段落已由 `internal/boot` 的 Go 单元测试与 `tests/disklessd/e2e.sh` 覆盖，真机网络启动步骤见 §3.3。

## 2. 前置条件

| 依赖 | 说明 |
|---|---|
| QEMU | `qemu-system-x86_64`（x86_64 虚拟机）。脚本找不到时按 `tests/common.sh` 约定记 `SKIP` 并退出 0 |
| Go | 脚本运行时把 `disklessd` 与 `vmprobe` 构建到临时目录（Go 1.26+） |
| Python（可选） | 解析 `/api/sessions` JSON 做会话断言；找不到时跳过这两项断言，不影响启动校验 |
| 母盘（仅 `--image` 模式） | 已放在 `y-server/disklessd/data/images/<name>.img`（`bash scripts/fetch-base-image.sh`，见 `DISKLESS-IMAGE.md`） |
| OVMF（仅 `--firmware uefi`） | UEFI 固件；缺失时脚本 `SKIP`，也可用 `OVMF_CODE` 指定路径 |
| iPXE 固件（仅方式 B） | `bash scripts/fetch-ipxe.sh` 下载到 `boot-dir` |

安装 QEMU：

```powershell
# Windows（管理员 PowerShell，安装后重开终端确认 qemu-system-x86_64 --version）
winget install SoftwareFreedomConservancy.QEMU
```

```bash
# Debian/Ubuntu（含 OVMF）
sudo apt-get install -y qemu-system-x86 ovmf
# Fedora
sudo dnf install -y qemu-system-x86 edk2-ovmf
# macOS
brew install qemu
```

加速器：默认 `tcg`（纯软件模拟，探针模式毫秒级，真实系统启动较慢）。Linux 可用 `--accel kvm`；Windows 开启「Windows 虚拟机监控程序平台 / Hypervisor Platform」后可用 `--accel whpx`。真实母盘建议配合加速器或加大 `--timeout`。

> 注意：虚拟机测试不使用系统 iSCSI 发起端服务，也不修改本机磁盘；QEMU 直接通过块层 iSCSI 协议连接 `disklessd`。

## 3. 快速开始

### 3.1 探针模式（默认，推荐先跑）

```bash
bash tests/disklessd/vm-test.sh
```

脚本行为：

1. 构建临时 `disklessd` 与 `vmprobe`，生成 1 MiB 探针镜像 `vm-probe.img`（首扇区为 512 字节 x86 实模式 MBR）。
2. 以 `strict-auth:false`、仅监听 `127.0.0.1:19125`（HTTP）与 `127.0.0.1:13270`（iSCSI）、禁用 PXE/TFTP 的配置启动临时 `disklessd`。
3. 依次用两个机位（`VM-PC-01` 与 `VM-PC-01-B`）启动 QEMU，各连接一次 iSCSI 目标：
   - 探针引导代码把 `NETBAR-DISKLESS-BOOT-OK` 写到 QEMU `isa-debugcon` 端口（`0xE9`），再写 `isa-debug-exit` 端口（`0xF4`）让 QEMU 以退出码 `33` 结束。
   - 脚本校验 debug 日志含标记、QEMU 退出码为 `33`（超时或其它退出码判失败）。
4. 通过 HTTP 校验：`/health` 报告 iSCSI 已启用；`/api/sessions` 中两个机位各自有独立会话、镜像为 `vm-probe`、`dirty_chunks=0`；对首个会话执行 `POST /api/session/{sid}/reset` 成功。

通过时输出 `PASS` 项（正常为 9 项）与汇总：

```text
NB_RESULT name=disklessd/vm pass=9 fail=0 skip=0
```

无 QEMU 时输出 `SKIP QEMU 未安装...` 并返回 0，便于 CI 在无虚拟化环境直接跳过。

### 3.2 真实母盘启动

前置：母盘已在 `y-server/disklessd/data/images/`（例如已生成的 `ubuntu-24-04.img`）。

```bash
# BIOS + Ubuntu 24.04（默认数据目录 y-server/disklessd/data）
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware bios --timeout 180

# Windows 上启用 WHPX 加速 / Linux 上 KVM
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --accel whpx --timeout 180
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware uefi --accel kvm --timeout 180
```

脚本行为与校验：

- 临时起 `disklessd`（数据目录默认 `y-server/disklessd/data`，`iscsi-image` 固定为 `--image` 指定的母盘），QEMU 从该 iSCSI 目标启动，串口日志写入临时 `serial-<机位>.log`。
- 在 `--timeout` 内匹配 `--expect`（默认 `Linux version|Booting Linux|Welcome to GRUB|Welcome to|OpenWrt|iPXE`）；匹配即通过并终止 QEMU。若虚拟机提前退出或超时仍未匹配则失败，并打印串口尾部与 QEMU 日志尾部。
- 校验 `/api/sessions` 中机位 `--machine-id` 的会话对应指定母盘；对会话执行秒级还原并校验 `dirty_chunks=0`。
- 复用仓库 `data/` 时会先记录既有会话；结束时只 `DELETE` 本次新产生的会话。若 `--machine-id` 命中既有会话，脚本只校验会话存在且镜像一致，跳过还原/清理（记 `SKIP`）以免影响已有数据；建议使用不重复的 `--machine-id`（例如 `VM-UB-01`）。
- 真实系统没有写盘也能通过；还原后 `dirty_chunks=0` 同时验证了还原接口。

各系统提示：

- Ubuntu 24.04 云镜像：GRUB 与内核默认带串口输出，直接可用；默认无登录密码（见 `DISKLESS-IMAGE.md` §5），测试只看启动日志，无需登录。
- OpenWrt：若母盘在 `data/images/openwrt-24-10.img`，用 `--image openwrt-24-10 --expect 'OpenWrt|Linux version'`。
- Windows 母盘：默认不向串口输出启动日志，**本脚本的串口判定不适用**；请按 §4.2 的手工 QEMU 命令加 `-display gtk`（或 VNC）观察启动画面，并确认会话语义正确。

### 3.3 完整 PXE/iPXE 网络启动（方式 B，手工）

条件：

1. `disklessd` 与虚拟机处于**同一二层广播域**，且网段内已有**主 DHCP 服务器**分配 IP（`disklessd` 的 ProxyDHCP 只提交引导信息、不分配 IP）。
2. `disklessd` 配置好 `pxe-addr`（UDP 67）、`tftp-addr`（UDP 69）、`boot-http`（虚拟机可达的 HTTP 基地址）、`boot-dir` 含 `undionly.kpxe` / `ipxe.efi`（`bash scripts/fetch-ipxe.sh`），防火墙放行 UDP 67/69、TCP 9105/3260。
3. 母盘可引导且与虚拟机固件模式一致（BIOS 看 MBR，UEFI 看 GPT + EFI 系统分区）。
4. 主 DHCP 与 `disklessd` 不能在同一主机同一地址上同时占用 UDP 67：单机实验时请把主 DHCP 放在另一台机器/路由器，或使用独立 IP 的两套环境。

Linux 桥接示例（root；把 `eth0` 换成与主 DHCP 同网段的网卡，可能中断本机网络，建议在测试机/备用网卡或独立实验室操作）：

```bash
sudo ip link add name br0 type bridge
sudo ip link set eth0 master br0
sudo ip addr flush dev eth0
sudo ip addr add 192.168.1.20/24 dev br0   # 无盘服务器地址（按实际网段替换）
sudo ip link set br0 up
sudo ip tuntap add dev nb-tap0 mode tap user "$USER"
sudo ip link set nb-tap0 master br0
sudo ip link set nb-tap0 up
```

QEMU 使用该 TAP 从网络启动（BIOS 用 SeaBIOS 自带 PXE ROM；UEFI 需 `-bios` 或 pflash 加载 OVMF，OVMF 自带网络栈）：

```bash
# BIOS PXE
sudo qemu-system-x86_64 -machine pc -accel kvm -m 2048 \
  -netdev tap,id=net0,ifname=nb-tap0,script=no,downscript=no \
  -device virtio-net-pci,netdev=net0,bootindex=0 \
  -boot order=n,menu=on -display gtk

# x64 UEFI PXE（OVMF 路径按发行版/安装位置调整）
sudo qemu-system-x86_64 -machine pc -accel kvm -m 2048 \
  -bios /usr/share/OVMF/OVMF_CODE.fd \
  -netdev tap,id=net0,ifname=nb-tap0,script=no,downscript=no \
  -device virtio-net-pci,netdev=net0,bootindex=0 \
  -boot order=n,menu=on -display gtk
```

观察点：虚拟机依次出现 PXE 获取地址、下载 iPXE 固件（`undionly.kpxe` 或 `ipxe.efi`）、`NETBAR diskless boot machine=...`、`sanboot` 连接 iSCSI 并进入系统；`disklessd` 日志出现 `ProxyDHCP 监听...`、`iSCSI 会话已连接 machine=...`，`GET /api/sessions` 能看到机位会话。

> QEMU 的 `-netdev user`（用户态网络）不能用于完整 PXE 测试：它内置了独立的 DHCP/TFTP 且不把广播转发给宿主机的 `disklessd`，只能走 §3.1 的 iSCSI 直连模式。

## 4. 不用脚本的手工操作

### 4.1 手工复现探针模式

```bash
# 1) 生成探针镜像并拷入数据目录
cd y-server/disklessd
mkdir -p /tmp/nb-vm/images
go run ./cmd/vmprobe -out /tmp/nb-vm/images/vm-probe.img

# 2) 起一个测试用 disklessd（配置片段保存为 /tmp/nb-vm/disklessd.json）
cat > /tmp/nb-vm/disklessd.json <<'JSON'
{"addr":"127.0.0.1:19125","portal":"http://127.0.0.1:1","data":"/tmp/nb-vm","chunk":4,"strict-auth":false,"iscsi-addr":"127.0.0.1:13270","iscsi-iqn":"iqn.2024-01.netbar:diskless","iscsi-initiator-prefix":"iqn.2024-01.netbar:","iscsi-image":"vm-probe","pxe-addr":"","tftp-addr":"","boot-dir":"/tmp/nb-vm/boot"}
JSON
./disklessd -config /tmp/nb-vm/disklessd.json &
```

```bash
# 3) QEMU 通过 iSCSI 启动探针（BIOS）
qemu-system-x86_64 -machine pc -accel tcg -m 512 -display none -no-reboot \
  -chardev file,id=dbg,path=/tmp/nb-vm/debug.log \
  -device isa-debugcon,iobase=0xe9,chardev=dbg \
  -device isa-debug-exit,iobase=0xf4,iosize=0x04 \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:13270","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0
echo "qemu 退出码=$?"       # 应为 33
cat /tmp/nb-vm/debug.log   # 应包含 NETBAR-DISKLESS-BOOT-OK
curl --noproxy '*' http://127.0.0.1:19125/api/sessions
```

Windows Git Bash 下将配置/镜像/日志路径写成 `C:/...` 形式（脚本内部用 `cygpath -m` 处理）；`-blockdev` 的 JSON 用单引号整体传入即可。

### 4.2 手工用真实母盘启动（含 Windows 画面观察）

配置与 §4.1 相同，把 `data` 指向仓库 `y-server/disklessd/data`、`iscsi-image` 设为已有母盘名（如 `ubuntu-24-04`），或直接使用正式 `disklessd.json`（注意其默认 iSCSI 端口是 `3260`，把 URL 中的端口同步改掉）。QEMU 命令：

```bash
# BIOS；加 -display gtk 可看画面（Windows 母盘用此方式）
qemu-system-x86_64 -machine pc -accel kvm -m 2048 -display gtk \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:13270","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0 -boot order=c

# 无界面 + 串口日志（脚本对 Linux/OpenWrt 母盘的做法）
qemu-system-x86_64 -machine pc -accel kvm -m 2048 -display none -no-reboot \
  -serial file:/tmp/nb-vm/serial.log \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:13270","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0 -boot order=c

# x64 UEFI：追加 -bios /usr/share/OVMF/OVMF_CODE.fd（路径按本机安装调整）
```

说明：`initiator-name` 的最后一段（`VM-PC-01`）就是 `disklessd` 解析出的机位 ID；两次不同 IQN 会创建两个独立会话。真实母盘需包含与 `virtio-blk` / iSCSI 相关的引导能力：BIOS 用 MBR 引导代码（grub BIOS 等），UEFI 用 EFI 系统分区；如需在操作系统内核接管后继续访问磁盘，还需内核/initramfs 带 iSCSI 发起端（详见 `DISKLESS-CONFIG.md` 与 `DISKLESS-IMAGE.md` §2 的条件说明；Ubuntu 云镜像的 BIOS/UEFI 本地启动测试用于验证母盘可引导与会话链路，不等同于真实 iPXE iSCSI 系统启动）。

## 5. 脚本参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `--image <name>` | 空（探针模式） | 用 `$DATA_ROOT/images/<name>.img` 启动真实系统；不给则生成 1 MiB 探针镜像 |
| `--firmware bios\|uefi` | `bios` | 虚拟机固件；`uefi` 需 OVMF（自动探测常见路径或 `OVMF_CODE`） |
| `--accel <值>` | `tcg` | QEMU `-accel`；Windows 可试 `whpx`，Linux `kvm` |
| `--timeout <秒>` | `60` | 单次 QEMU 启动超时（探针/真实母盘共用） |
| `--machine-id <id>` | `VM-PC-01` | 机位 ID（对应 `initiator-name` 后缀）；探针模式第二机位为 `<id>-B` |
| `--expect <正则>` | 见 §3.2 | 真实母盘模式串口日志的 `grep -E` 匹配 |
| `--data-dir <目录>` | `y-server/disklessd/data` | 母盘/会话数据目录（`--image` 模式复用） |
| `--port-http <端口>` | `19125` | 临时 disklessd HTTP 端口（避开 `:9105`） |
| `--port-iscsi <端口>` | `13270` | 临时 disklessd iSCSI 端口（避开 `:3260`） |
| `--keep` | 关 | 结束保留临时目录（配置、日志、探针镜像）并打印路径 |
| `--check` | 关 | 仅预检并打印 `[OK]`/`[MISSING]`：就绪退出 0，有缺项退出 2（不启动服务、不运行 QEMU） |
| `-h`, `--help` | | 显示帮助 |

环境变量：`QEMU`（qemu-system-x86_64 路径）、`OVMF_CODE`（UEFI 固件文件）、`VM_TEST_DATA`（等同 `--data-dir`）、`VM_TEST_ACCEL`（等同 `--accel`）、`VM_TEST_MACHINE_ID`、`VM_TEST_PORT_HTTP`、`VM_TEST_PORT_ISCSI`。命令行参数优先于环境变量。

`--keep` 保留的日志文件：

- `disklessd.log`：临时 disklessd 日志（含 iSCSI 会话连接记录、可能出现的监听失败原因）
- `debug-<机位>.log`：QEMU `isa-debugcon` 输出（探针标记）
- `serial-<机位>.log`：QEMU 串口输出（真实母盘启动日志）
- `qemu-<机位>.log`：QEMU stderr（缺固件、参数错误、iSCSI 连接失败等）
- `build-disklessd.log` / `build-vmprobe.log` / `vmprobe.log`：构建与探针生成日志

## 6. 与单元测试 / e2e / CI 的关系

| 层 | 位置 | 内容 | QEMU 依赖 |
|---|---|---|---|
| Go 单元测试 | `y-server/disklessd/internal/vmtest/probe_test.go` | 探针引导扇区结构：512 字节、`55aa`、标记偏移与 `mov si` 立即数一致、循环/结束跳转相对偏移、端口常量、镜像零填充 | 无 |
| Go 单元测试 | `y-server/disklessd/internal/server/iscsi_test.go::TestISCSIProbeBootSector` | 探针镜像放入母盘目录后，iSCSI 发起端以机位 IQN 登录读容量/首扇区、会话自动挂载、还原 | 无 |
| 单元冒烟 | `tests/disklessd/unit.sh` | `go test ./...`（含 `internal/boot` 的 ProxyDHCP/TFTP/iPXE 脚本测试与上述测试）、`vmprobe` 生成与签名、`vm-test.sh` 语法/帮助/`--check`、无 QEMU 时 SKIP 行为 | 无 |
| e2e | `tests/disklessd/e2e.sh`、`scripts/e2e.sh` | 对运行中的 disklessd 校验 `/health` 的 `iscsi`/`boot` 字段、`/boot/script` 的 `initiator-iqn` 与 `sanboot iscsi:...`、会话读写/还原；`scripts/e2e.sh` 启动全链路时包含 `[4b] 无盘服务 disklessd` | 无 |
| 虚拟机 e2e | `tests/disklessd/vm-test.sh` | 真 QEMU 虚拟机从 disklessd iSCSI 启动（探针双机位 / 真实母盘）、串口日志、会话与还原 | 有则运行，无则 SKIP |

`tests/run-all.sh` 只调用各端的 `unit.sh` 与 `e2e.sh`，不包含较慢的 `vm-test.sh`；CI 可单独加一步：

```bash
bash tests/disklessd/vm-test.sh --check
bash tests/disklessd/vm-test.sh                      # 探针模式（无 QEMU 自动 SKIP）
# 有母盘时追加真实系统启动：
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware bios --timeout 180
```

退出码：`0` 通过或 SKIP；`1` 有任何失败项；`2` 参数错误或 `--check` 存在缺项。也可解析汇总行 `NB_RESULT name=disklessd/vm pass=… fail=… skip=…`。

## 7. 排查

| 现象 | 可能原因 | 处理 |
|---|---|---|
| 输出 `SKIP QEMU 未安装` | PATH 中无 `qemu-system-x86_64` | 按 §2 安装 QEMU 并重开终端；或用 `QEMU=/path/to/qemu-system-x86_64` 指定 |
| `--check` 报 `[MISSING] QEMU` / 退出码 2 | 同上 | 安装 QEMU；`--check` 退出码 2 表示环境未就绪，不是测试失败 |
| `--firmware uefi` 直接 SKIP 或报缺少 OVMF | 未安装 OVMF / `OVMF_CODE` 未设置 | Linux 装 `ovmf`/`edk2-ovmf`；Windows 检查 QEMU 目录 `share\edk2-x86_64-code.fd`；或 `OVMF_CODE=/path/to/OVMF_CODE.fd` |
| 探针模式 `未输出探针标记` 且 QEMU 退出码非 33 | QEMU 参数/固件/端口错误；临时 disklessd 未监听 iSCSI | 加 `--keep` 看 `qemu-<机位>.log`（缺固件、设备名不支持等）与 `disklessd.log`；确认端口 13270/19125 未被占用（`--port-iscsi`/`--port-http` 改端口） |
| 探针模式有标记但提示退出码不等于 33 | 版本较旧的 QEMU 或 `isa-debug-exit` 不可用/语法不同 | 查看 `qemu-<机位>.log`；升级 QEMU；或按 §4.1 手工执行确认 `isa-debug-exit,iobase=0xf4,iosize=0x04` 是否被接受 |
| 真实母盘 `未在 Ns 内匹配启动特征`，串口日志为空 | 母盘系统未启用串口输出（如 Windows）；或 `--expect` 不匹配 | Ubuntu 云镜像默认带串口；Windows 用 §4.2 `-display gtk` 观察；自定义 Linux 在 grub/内核加 `console=ttyS0` 后用 `--expect` 匹配 |
| 真实母盘启动超时但 QEMU 仍在运行 | 默认 `tcg` 软件模拟较慢 | 使用 `--accel kvm`（Linux）或 `--accel whpx`（Windows，需开启 Hypervisor Platform），并增大 `--timeout` |
| `--image` 报 `母盘不存在` | `--data-dir`/默认数据目录下没有 `<name>.img` | 先运行 `bash scripts/fetch-base-image.sh --source ubuntu2404` 或导入/复制母盘到 `y-server/disklessd/data/images/`；名称不能含点 |
| 启动报 `No bootable device` / 卡在引导 | 母盘不是可引导 raw（空白盘/ISO），或固件模式（BIOS/UEFI）与母盘分区表不匹配 | 按 `DISKLESS-IMAGE.md` 重新制作；BIOS 母盘需 MBR，UEFI 母盘需 GPT+EFI 分区并用 `--firmware uefi` |
| 虚拟机认出磁盘但系统内核接管后找不到根盘 | 真实 OS 的 initramfs 未包含 iSCSI 发起端（与本地启动不同） | 这是真实 iSCSI 无盘启动的系统侧条件，见 `DISKLESS-CONFIG.md` §6 与 `DISKLESS-IMAGE.md` §2；或先用本地系统 + `c-diskless` 本机虚拟盘方案 |
| 手工/完整 PXE 模式虚拟机停在 DHCP 或 `PXE-E51` | 同一广播域没有主 DHCP，或 ProxyDHCP 未启动/被防火墙拦截 | 确认主 DHCP 可用（ProxyDHCP 不分配 IP）；确认 `disklessd` 日志有 `ProxyDHCP 监听`、UDP 67 放行；`-netdev user` 不支持 |
| PXE 取到引导信息但下载固件超时 | TFTP 端口 69 被拦截，或 `boot-dir` 缺对应固件 | 放行 UDP 69；运行 `bash scripts/fetch-ipxe.sh` 把 `undionly.kpxe`/`ipxe.efi` 放到 `boot-dir` |
| iPXE 能启动但获取 boot 脚本失败 | `boot-http` 不是虚拟机可达地址，或 HTTP 9105 被防火墙拦截 | 配置 `boot-http` 为无盘机 IP（不要写 `127.0.0.1`），防火墙放行 TCP 9105 |
| 真实母盘模式结束后会话未删除 | 复用已有 `--machine-id` 的会话（脚本只删本次新建会话），或无 Python | 用新的 `--machine-id`；或手动 `DELETE /api/session/{sid}`；需要会话断言请安装 Python |

## 8. 相关文件

- `tests/disklessd/vm-test.sh`：QEMU 虚拟机测试脚本（本文档 §3–§5）
- `tests/disklessd/unit.sh`、`tests/disklessd/e2e.sh`：单元冒烟与 e2e 检查（§6）
- `y-server/disklessd/internal/vmtest/probe.go`、`probe_test.go`：引导探针镜像生成与结构单测
- `y-server/disklessd/cmd/vmprobe/main.go`：探针镜像命令行工具（`vmprobe -out <路径>`）
- `y-server/disklessd/internal/server/iscsi_test.go`：iSCSI 探针启动/读写会话单测
- 母盘脚本：`scripts/fetch-base-image.sh`（Ubuntu 24.04 / OpenWrt）、`scripts/build-windows-image.ps1`（Windows 10/11）
- 相关文档：[`DISKLESS.md`](./DISKLESS.md)、[`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)、[`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)、[`../tests/README.md`](../tests/README.md)
