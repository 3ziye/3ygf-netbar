# 无盘虚拟机测试（QEMU）

> 适用范围：`y-server/disklessd` 的 iSCSI target / PXE-iPXE 引导链路。配置见 [`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)，母盘制作见 [`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)，现状与规划见 [`DISKLESS.md`](./DISKLESS.md)。
>
> 测试脚本：`tests/disklessd/vm-test.sh`（传输方式自动选择：QEMU 支持 libiscsi 时 `driver=iscsi` 直连，Windows 官方 QEMU 无 iSCSI 驱动时用内置 NBD 适配 `cmd/nbdproxy` + `internal/vmtest/nbd.go`）；配套单元测试：`tests/disklessd/unit.sh`（含 Go 测试 `internal/vmtest` 的引导探针与 NBD 协议、`internal/server` 的 iSCSI 探针启动测试）；配套 e2e 检查：`tests/disklessd/e2e.sh`、`scripts/e2e.sh`。

## 1. 原理与两种启动方式

虚拟机测试用本机 QEMU 作为顾客机，直接验证 `disklessd` 提供的无盘启动盘，不需要另接一台物理机：

```text
方式 A（脚本默认，iSCSI 直连 或 NBD 适配，等价于 iPXE sanboot 的最终阶段）
  QEMU 虚拟机
    ├─ 路径 1（--transport iscsi，或 QEMU 支持 libiscsi 时的 auto）
    │    └─ blockdev driver=iscsi（initiator-name=iqn.2024-01.netbar:<机位>）
    │         → disklessd iSCSI target（默认 :3260，测试用 :27360）
    │
    └─ 路径 2（--transport nbd，或 --transport auto 且 QEMU 无 iSCSI 驱动）
         └─ blockdev driver=nbd（QEMU 内置 NBD 客户端，127.0.0.1:<临时端口>）
              → nbdproxy（内部用 iSCSI 发起端登录 disklessd，IQN 后缀=<机位>）
                   → disklessd iSCSI target（127.0.0.1:27360）
                        → 按发起端 IQN 解析机位并自动挂载会话（每机独立差分盘）
                          → LUN 0 首扇区/分区 → 虚拟机固件执行引导代码或操作系统

方式 B（完整 PXE/iPXE 网络启动，手工/独立网段）
  虚拟机 PXE ROM → 主 DHCP 分配 IP + disklessd ProxyDHCP(:67) 下发引导信息
    → TFTP(:69) 下载 undionly.kpxe / ipxe.efi
      → HTTP GET /boot/script?mac=... → #!ipxe 脚本
        → sanboot iscsi:<无盘机>::<端口>:0:<target-iqn>
```

- **方式 A** 由 `tests/disklessd/vm-test.sh` 自动执行：脚本临时起一个 `disklessd`（独立数据目录、HTTP `127.0.0.1:27305`、iSCSI `127.0.0.1:27360`，关闭 PXE/TFTP），QEMU 经上述两条路径之一连接其 iSCSI 目标启动，验证虚拟机固件 → iSCSI 读取 → 执行引导代码/系统，以及机位会话自动创建、秒级还原。**Windows 官方 QEMU（如 winget 安装的 11.x）没有编译 libiscsi**，`driver=iscsi` 会报 `Unknown driver 'iscsi'`，此时脚本自动改用 NBD 适配：`nbdproxy` 以真实 iSCSI 协议登录 `disklessd`，把 LUN 0 导出为本地 NBD 服务供 QEMU 内置客户端读写，因此被测的 disklessd iSCSI 路径与直连完全一致。
- **方式 B** 额外覆盖 ProxyDHCP、TFTP 与 iPXE 脚本这几段网络协议；这些段落已由 `internal/boot` 的 Go 单元测试与 `tests/disklessd/e2e.sh` 覆盖，真机网络启动步骤见 §3.3。

## 2. 前置条件

| 依赖 | 说明 |
|---|---|
| QEMU | `qemu-system-x86_64`（x86_64 虚拟机）。脚本找不到时按 `tests/common.sh` 约定记 `SKIP` 并退出 0；不在 PATH 时自动探测 Windows 常见安装目录（如 `C:\Program Files\qemu`） |
| Go | 脚本运行时把 `disklessd` 与 `vmprobe`（默认 NBD 适配时连同 `nbdproxy`）构建到临时目录（Go 1.26+） |
| Python（可选） | 解析 `/api/sessions` JSON 做会话断言；找不到时跳过这两项断言，不影响启动校验 |
| 母盘（仅 `--image` 模式） | 已放在 `y-server/disklessd/data/images/<name>.img`（`bash scripts/fetch-base-image.sh`，见 `DISKLESS-IMAGE.md`；原始下载文件保留在 `data/images/originals/`） |
| OVMF（仅 `--firmware uefi`） | UEFI 固件 **CODE + 配套 VARS 变量模板** 两个文件；脚本按常见路径自动探测（系统 `ovmf` 包、`%LOCALAPPDATA%\netbar\ovmf\OVMF_CODE_4M.fd` 等），也可用环境变量 `OVMF_CODE` / `OVMF_VARS` 显式指定。缺失时脚本 `SKIP` |
| iPXE 固件（仅方式 B） | `bash scripts/fetch-ipxe.sh` 下载到 `boot-dir` |
| Windows 硬件加速（推荐） | 开启 `VirtualMachinePlatform` + `HypervisorPlatform` 并重启宿主机，QEMU 用 `-accel whpx`（见 §4.3）；否则只能 `-accel tcg` 软件模拟，Windows 10/11 启动明显偏慢 |

安装 QEMU：

```powershell
# Windows（管理员 PowerShell，安装后重开终端确认 qemu-system-x86_64 --version）
winget install SoftwareFreedomConservancy.QEMU
```

```bash
# Debian/Ubuntu（含 OVMF，安装后得到 /usr/share/OVMF/OVMF_CODE_4M.fd 与 OVMF_VARS_4M.fd）
sudo apt-get install -y qemu-system-x86 ovmf
# Fedora
sudo dnf install -y qemu-system-x86 edk2-ovmf
# macOS
brew install qemu
```

Windows QEMU 与 UEFI 注意点：

1. Windows 官方 QEMU 构建**没有 libiscsi**（`qemu-img info iscsi://...` 报 `Unknown protocol 'iscsi'`），脚本 `--transport auto` 会自动改用 NBD 适配；`--transport iscsi` 会明确失败，`--transport nbd` 强制走 NBD。需要验证 libiscsi 直连请在 Linux 等带 libiscsi 的 QEMU 环境执行。
2. Windows QEMU 的 `share\edk2-x86_64-code.fd` 只有 CODE 没有配套 VARS，且用 `-bios edk2-x86_64-code.fd` 会报 `could not load PC BIOS`；正确做法是 **两段 pflash**（脚本已如此实现）：`-drive if=pflash,unit=0,format=raw,readonly=on,file=<OVMF_CODE_4M.fd>` + `-drive if=pflash,unit=1,format=raw,file=<每个虚拟机独立的 OVMF_VARS_4M.fd 副本>`。脚本每次启动前把 VARS 模板复制到临时目录，不会污染模板。
3. Windows 上缺 VARS 模板时，可从 Ubuntu/Debian 的 `ovmf` 包提取 `OVMF_CODE_4M.fd`（3,653,632 字节）与 `OVMF_VARS_4M.fd`（540,672 字节）放到 `%LOCALAPPDATA%\netbar\ovmf\`（脚本自动识别），或设置 `OVMF_CODE`/`OVMF_VARS`。已实测该目录可被 `--check --firmware uefi` 识别并通过 OpenWrt/Ubuntu UEFI 启动。

加速器：默认 `tcg`（纯软件模拟，探针模式毫秒级，真实系统启动较慢）。Linux 可用 `--accel kvm`；Windows 开启「Windows 虚拟机监控程序平台 / Hypervisor Platform」后可用 `--accel whpx`。真实母盘建议配合加速器或加大 `--timeout`。

> 注意：虚拟机测试不使用系统 iSCSI 发起端服务，也不修改本机磁盘；QEMU 通过块层直接连接 `disklessd`（iSCSI 直连或本地 NBD 适配）。

## 3. 快速开始

### 3.1 探针模式（默认，推荐先跑）

```bash
bash tests/disklessd/vm-test.sh
```

脚本行为：

1. 构建临时 `disklessd` 与 `vmprobe`，生成 1 MiB 探针镜像 `vm-probe.img`（首扇区为 512 字节 x86 实模式 MBR）。
2. 以 `strict-auth:false`、仅监听 `127.0.0.1:27305`（HTTP）与 `127.0.0.1:27360`（iSCSI）、禁用 PXE/TFTP 的配置启动临时 `disklessd`。
3. 依次用两个机位（`VM-PC-01` 与 `VM-PC-01-B`）启动 QEMU，各连接一次 `disklessd`（QEMU 支持 libiscsi 时 `-blockdev driver=iscsi` 直连；否则脚本自动起 `nbdproxy` 把同一 iSCSI LUN 转为本地 NBD 给 QEMU）：
   - 探针引导代码把 `NETBAR-DISKLESS-BOOT-OK` 写到 QEMU `isa-debugcon` 端口（`0xE9`），再写 `isa-debug-exit` 端口（`0xF4`）让 QEMU 以退出码 `33` 结束。
   - 脚本校验 debug 日志含标记、QEMU 退出码为 `33`（超时或其它退出码判失败）。
4. 通过 HTTP 校验：`/health` 报告 iSCSI 已启用；`/api/sessions` 中两个机位各自有独立会话、镜像为 `vm-probe`、`dirty_chunks=0`；对首个会话执行 `POST /api/session/{sid}/reset` 成功。

通过时输出 `PASS` 项（正常为 9 项）与汇总：

```text
NB_RESULT name=disklessd/vm pass=9 fail=0 skip=0
```

无 QEMU 时输出 `SKIP QEMU 未安装...` 并返回 0，便于 CI 在无虚拟化环境直接跳过。

### 3.2 真实母盘启动

前置：母盘已在 `y-server/disklessd/data/images/`（可用 `scripts/fetch-base-image.sh` 下载生成；原始下载文件保留在 `data/images/originals/`，与母盘一一对应）。

```bash
# OpenWrt 24.10.0（BIOS / UEFI 两个母盘，均约 120.5 MiB）
bash tests/disklessd/vm-test.sh --image openwrt-x86-64 --firmware bios --timeout 90 --machine-id VM-OWRT-01
bash tests/disklessd/vm-test.sh --image openwrt-x86-64-efi --firmware uefi --timeout 90 --machine-id VM-OWRT-EFI-01

# Ubuntu 24.04 LTS 云镜像（BIOS / UEFI 均可引导）
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware bios --timeout 240 --machine-id VM-UB-01
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware uefi --timeout 240 --machine-id VM-UB-EFI-01

# Windows 11 / 10 母盘（Windows 无串口日志；必须用 SATA 控制器 + 4GB 内存 + boot-seconds 判定）
bash tests/disklessd/vm-test.sh --image win11-x64 --firmware uefi --disk-bus sata --memory 4096 --boot-seconds 40 --timeout 180 --machine-id VM-WIN11-01
bash tests/disklessd/vm-test.sh --image win10-x64 --firmware uefi --disk-bus sata --memory 4096 --boot-seconds 40 --timeout 180 --machine-id VM-WIN10-01

# Windows 上启用 WHPX 加速 / Linux 上 KVM
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --accel whpx --timeout 180
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware uefi --accel kvm --timeout 180
```

本仓库工作区实测结果（Windows 11 + QEMU 11.2.0 winget 安装，`--transport auto` 自动选择 NBD 适配，默认 `tcg` 加速）：

| 母盘 | 固件 | 结果 | 耗时（近似） | 备注 |
|---|---|---|---|---|
| `openwrt-x86-64.img`（BIOS） | `bios` | PASS 6 / FAIL 0 | ~11 s | 串口出现 GRUB `*OpenWrt` 菜单 |
| `openwrt-x86-64-efi.img`（UEFI） | `uefi` | PASS 6 / FAIL 0 | ~13 s | OVMF pflash（CODE+VARS 模板副本） |
| `ubuntu-24-04.img`（BIOS） | `bios` | PASS 6 / FAIL 0 | ~19 s | 串口出现 `Linux version 6.8.0-155-generic` |
| `ubuntu-24-04.img`（UEFI） | `uefi` | PASS 6 / FAIL 0 | ~18 s | 同上，GPT + EFI 分区由 OVMF 引导 |
| `win11-x64.img`（Windows 11 26H2 评估版，UEFI） | `uefi` | PASS 6 / FAIL 0 | ~67 s | `--disk-bus sata --memory 4096 --boot-seconds 40`；无串口，按存活且无引导错误判定 |
| `win10-x64.img`（Windows 10 22H2 评估版，UEFI） | `uefi` | PASS 6 / FAIL 0 | ~110 s | 同上参数 |

> Windows 10/11 母盘由 `scripts/build-windows-image.ps1` 从微软官方 ISO 离线制作（见 `DISKLESS-IMAGE.md` §4），原始 ISO 保留在 `data/images/originals/`。构建时 DISM 必须以 `SYSTEM` 身份运行（WIM 内 Defender `DLP` 目录 ACL 会拒绝管理员写入，详见 `DISKLESS-IMAGE.md` §4.1）。

脚本行为与校验：

- 临时起 `disklessd`（数据目录默认 `y-server/disklessd/data`，`iscsi-image` 固定为 `--image` 指定的母盘），QEMU 从该 iSCSI 目标启动，串口日志写入临时 `serial-<机位>.log`。
- 在 `--timeout` 内匹配 `--expect`（默认 `Linux version|Booting Linux|Welcome to GRUB|Welcome to|OpenWrt|iPXE`）；匹配即通过并终止 QEMU。若虚拟机提前退出或超时仍未匹配则失败，并打印串口尾部与 QEMU 日志尾部。
- 校验 `/api/sessions` 中机位 `--machine-id` 的会话对应指定母盘；对会话执行秒级还原并校验 `dirty_chunks=0`。
- 复用仓库 `data/` 时会先记录既有会话；结束时只 `DELETE` 本次新产生的会话。若 `--machine-id` 命中既有会话，脚本只校验会话存在且镜像一致，跳过还原/清理（记 `SKIP`）以免影响已有数据；建议使用不重复的 `--machine-id`（例如 `VM-UB-01`）。
- 真实系统没有写盘也能通过；还原后 `dirty_chunks=0` 同时验证了还原接口。

各系统提示：

- Ubuntu 24.04 云镜像：GRUB 与内核默认带串口输出，直接可用；默认无登录密码（见 `DISKLESS-IMAGE.md` §5），测试只看启动日志，无需登录。
- OpenWrt：已提供 `openwrt-x86-64`（BIOS，MBR）与 `openwrt-x86-64-efi`（UEFI，GRUB EFI）两个母盘，分别配 `--firmware bios` / `--firmware uefi`，默认 `--expect` 即可匹配（GRUB 菜单行含 `OpenWrt`）。
- Windows 母盘：默认不向串口输出启动日志，**串口 `--expect` 判定不适用**；需同时使用：
  - `--disk-bus sata`：Windows 自带 AHCI 驱动（`storahci`），没有 VirtIO 块驱动；用默认 `virtio-blk-pci` 时 OVMF 能读出引导器但 Windows 内核阶段会退出（测试报 `状态=exited`）。
  - `--memory 4096`：Windows 11 至少 4GB 内存（默认 1024 会在启动早期退出）。
  - 默认 `--cpu max`：真实母盘 + `tcg` 时脚本自动加 `-cpu max`；QEMU 默认 `qemu64` 缺 SSE4.2/POPCNT，Windows 11 24H2+ 无法启动。
  - `--boot-seconds 40`（或 30）：确认 QEMU 持续运行且串口/QEMU 日志无 `No bootable device` / `Boot Failed` / `INACCESSIBLE_BOOT_DEVICE`。
  也可按 §4.2 的手工 QEMU 命令加 `-display gtk`（或 VNC）观察启动画面，并确认会话语义正确。

### 3.3 完整 PXE/iPXE 网络启动（方式 B，手工）

条件：

1. `disklessd` 与虚拟机处于**同一二层广播域**，且网段内已有**主 DHCP 服务器**分配 IP（`disklessd` 的 ProxyDHCP 只提交引导信息、不分配 IP）。
2. `disklessd` 配置好 `pxe-addr`（UDP 67）、`tftp-addr`（UDP 69）、`boot-http`（虚拟机可达的 HTTP 基地址）、`boot-dir` 含 `undionly.kpxe` / `ipxe.efi`（`bash scripts/fetch-ipxe.sh`），防火墙放行 UDP 67/69、TCP 22005/3260。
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

QEMU 使用该 TAP 从网络启动（BIOS 用 SeaBIOS 自带 PXE ROM；UEFI 用两段 pflash 加载 OVMF CODE+VARS，OVMF 自带网络栈）：

```bash
# BIOS PXE
sudo qemu-system-x86_64 -machine pc -accel kvm -m 2048 \
  -netdev tap,id=net0,ifname=nb-tap0,script=no,downscript=no \
  -device virtio-net-pci,netdev=net0,bootindex=0 \
  -boot order=n,menu=on -display gtk

# x64 UEFI PXE（OVMF 用两段 pflash：CODE 只读 + VARS 可写副本；路径按发行版/安装位置调整）
cp /usr/share/OVMF/OVMF_VARS_4M.fd /tmp/nb-ovmf-vars.fd
sudo qemu-system-x86_64 -machine pc -accel kvm -m 2048 \
  -drive if=pflash,unit=0,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd \
  -drive if=pflash,unit=1,format=raw,file=/tmp/nb-ovmf-vars.fd \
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
{"addr":"127.0.0.1:27305","portal":"http://127.0.0.1:1","data":"/tmp/nb-vm","chunk":4,"strict-auth":false,"iscsi-addr":"127.0.0.1:27360","iscsi-iqn":"iqn.2024-01.netbar:diskless","iscsi-initiator-prefix":"iqn.2024-01.netbar:","iscsi-image":"vm-probe","pxe-addr":"","tftp-addr":"","boot-dir":"/tmp/nb-vm/boot"}
JSON
./disklessd -config /tmp/nb-vm/disklessd.json &
```

```bash
# 3) QEMU 通过 iSCSI 启动探针（BIOS）
qemu-system-x86_64 -machine pc -accel tcg -m 512 -display none -no-reboot \
  -chardev file,id=dbg,path=/tmp/nb-vm/debug.log \
  -device isa-debugcon,iobase=0xe9,chardev=dbg \
  -device isa-debug-exit,iobase=0xf4,iosize=0x04 \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:27360","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0
echo "qemu 退出码=$?"       # 应为 33
cat /tmp/nb-vm/debug.log   # 应包含 NETBAR-DISKLESS-BOOT-OK
curl --noproxy '*' http://127.0.0.1:27305/api/sessions
```

Windows Git Bash 下将配置/镜像/日志路径写成 `C:/...` 形式（脚本内部用 `cygpath -m` 处理）；`-blockdev` 的 JSON 用单引号整体传入即可。

QEMU 不支持 `driver=iscsi` 时，可改用脚本里的 NBD 适配手工复现：先启动 `go run ./cmd/nbdproxy -portal 127.0.0.1:27360 -target iqn.2024-01.netbar:diskless -initiator iqn.2024-01.netbar:VM-PC-01 -addr 127.0.0.1:27365`，再把上面的 `-blockdev` 换成：

```bash
-blockdev '{"driver":"nbd","node-name":"vmdisk","server":{"type":"inet","host":"127.0.0.1","port":"27365"},"export":"vmdisk"}'
```

### 4.2 手工用真实母盘启动（含 Windows 画面观察）

配置与 §4.1 相同，把 `data` 指向仓库 `y-server/disklessd/data`、`iscsi-image` 设为已有母盘名（如 `ubuntu-24-04`），或直接使用正式 `disklessd.json`（注意其默认 iSCSI 端口是 `3260`，把 URL 中的端口同步改掉）。QEMU 命令：

```bash
# BIOS；加 -display gtk 可看画面（Windows 母盘用此方式）
qemu-system-x86_64 -machine pc -accel kvm -m 2048 -display gtk \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:27360","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0 -boot order=c

# 无界面 + 串口日志（脚本对 Linux/OpenWrt 母盘的做法）
qemu-system-x86_64 -machine pc -accel kvm -m 2048 -display none -no-reboot \
  -serial file:/tmp/nb-vm/serial.log \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:27360","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0 -boot order=c

# x64 UEFI：改用两段 pflash（CODE 只读 + VARS 副本；Windows 上 -bios 加载 edk2 code fd 会报 could not load PC BIOS）
cp /usr/share/OVMF/OVMF_VARS_4M.fd /tmp/nb-ovmf-vars.fd
qemu-system-x86_64 -machine pc -accel kvm -m 2048 -display gtk \
  -drive if=pflash,unit=0,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE_4M.fd \
  -drive if=pflash,unit=1,format=raw,file=/tmp/nb-ovmf-vars.fd \
  -blockdev '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:27360","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:VM-PC-01"}' \
  -device virtio-blk-pci,drive=vmdisk,bootindex=0 -boot order=c
```

说明：`initiator-name` 的最后一段（`VM-PC-01`）就是 `disklessd` 解析出的机位 ID；两次不同 IQN 会创建两个独立会话。真实母盘需包含与磁盘控制器 / iSCSI 相关的引导能力：BIOS 用 MBR 引导代码（grub BIOS 等），UEFI 用 EFI 系统分区；如需在操作系统内核接管后继续访问磁盘，还需内核/initramfs 带 iSCSI 发起端（详见 `DISKLESS-CONFIG.md` 与 `DISKLESS-IMAGE.md` §2 的条件说明；Ubuntu 云镜像的 BIOS/UEFI 本地启动测试用于验证母盘可引导与会话链路，不等同于真实 iPXE iSCSI 系统启动）。Windows 官方 QEMU 无 `driver=iscsi` 时，请先起 `nbdproxy` 并用 `driver=nbd` 的 blockdev（见 §4.1 末尾）。**Windows 母盘手工启动**需把 `-m 2048` 改为 `-m 4096`、加 `-cpu max`，并把 `virtio-blk-pci` 换成 AHCI SATA 控制器（`-device ich9-ahci,id=sata -device ide-hd,drive=vmdisk,bus=sata.0,bootindex=0`），否则会出现固件能引导但内核阶段退出的现象。要在本机界面版同时启动多台已完成的 Windows 母盘（默认 3 台，直接进桌面）做演示/并发查看，使用 `scripts/run-win10-qemu.sh`，说明见 [`DISKLESS-WIN10-QEMU.md`](./DISKLESS-WIN10-QEMU.md)；母盘 OOBE 自动化见 [`DISKLESS-WIN10-OOBE.md`](./DISKLESS-WIN10-OOBE.md)。

### 4.3 Windows WHPX 硬件加速与速度对比

> 可复现基准脚本与实测记录见 [`benchmarks/disklessd/`](../benchmarks/disklessd/README.md)（`bash benchmarks/disklessd/vm-accel.sh`）。

Windows 上若未开启硬件虚拟化，QEMU 只能 `-accel tcg`（逐条软件翻译 x86 指令），Windows 10/11 启动和桌面响应会明显偏慢，多机并发时更突出。以管理员 PowerShell 开启以下两项并重启宿主机，即可改用 `-accel whpx`：

```powershell
Enable-WindowsOptionalFeature -Online -FeatureName VirtualMachinePlatform -All
Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All
```

可用性探测（能进入 QEMU monitor 即已启用；`WHPX: Failed to set register 00002095` 是可忽略的 MSR 警告）：

```bash
printf 'quit\n' | qemu-system-x86_64 -accel whpx -machine pc -display none -S -monitor stdio
```

脚本加 `--accel whpx`；手工命令把 `-accel tcg` 换成 `-accel whpx`，Windows 仍保留 `-cpu max -m 4096` + SATA/OVMF（Linux 有 KVM 时优先 `-accel kvm`）。

本机实测（Windows 11 + QEMU 11.2.0，同一 `ubuntu-24-04.img` 母盘、同一 `VM-UBUNTU-GUI` 会话、OVMF + virtio-blk + 2 vCPU + 2048MB，终点为串口出现 `login:`）：

| 加速器 | 到 `login:` 耗时 | 期间 QEMU 宿主 CPU 时间 |
|---|---|---|
| `-accel tcg -cpu max` | 55.4 s | 95.0 s（约 1.7 核持续满载） |
| `-accel whpx -cpu max` | 16.8 s | 18.0 s |

即 WHPX 启动快约 **3.3 倍**、宿主 CPU 消耗减少约 **5.3 倍**。用 `tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware uefi --memory 2048 --cpu max --expect 'login:'` 跑全流程（含 Go 构建与会话还原）：TCG 222 s、WHPX 145 s，两者均 `PASS=6 FAIL=0`。Windows 10 用 `--accel whpx --disk-bus sata --memory 4096 --boot-seconds 40` 跑 `vm-test.sh` 同样 `PASS=6 FAIL=0`（全流程 97 s，含 40 s 固定观测与 Go 构建）。Windows 10/11 在 WHPX 下同样显著加快；Win11 相对 Win10 更慢主要来自系统自身更重（TPM/Secure Boot 检查、VBS、更多后台服务与页面文件写入），而非无盘链路。

注意：开启 HypervisorPlatform 会重启宿主机并清空本机后台 `disklessd` / `nbdproxy` / QEMU 进程，重启后需重新按单一 `disklessd.json` 启动服务与顾客机。

## 5. 脚本参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `--image <name>` | 空（探针模式） | 用 `$DATA_ROOT/images/<name>.img` 启动真实系统；不给则生成 1 MiB 探针镜像 |
| `--firmware bios\|uefi` | `bios` | 虚拟机固件；`uefi` 用 OVMF 两段 pflash（自动探测常见 CODE+VARS 配对路径，或 `OVMF_CODE`/`OVMF_VARS`） |
| `--transport auto\|iscsi\|nbd` | `auto` | QEMU 连接 disklessd 的方式：`auto` 探测 QEMU 是否支持 libiscsi（支持则 `driver=iscsi` 直连，否则走内置 NBD 适配 `nbdproxy`）；`iscsi` 强制直连（不支持的 QEMU 直接失败）；`nbd` 强制 NBD 适配 |
| `--accel <值>` | `tcg` | QEMU `-accel`；Windows 可试 `whpx`，Linux `kvm` |
| `--memory <MB>` | `1024` | 虚拟机内存（MB）；Windows 11 建议 `4096` |
| `--cpu <模型>` | 空（真实母盘 + `tcg` 时自动 `max`） | QEMU `-cpu` 值；Windows 11 24H2+ 需要 SSE4.2/POPCNT，默认 `qemu64` 不满足 |
| `--disk-bus virtio\|sata` | `virtio` | 真实母盘磁盘控制器：`virtio` 用 `virtio-blk-pci`；`sata` 用 ICH9 AHCI（`ide-hd`），Windows 母盘必须用 `sata` |
| `--timeout <秒>` | `60` | 单次 QEMU 启动超时（探针/真实母盘共用） |
| `--machine-id <id>` | `VM-PC-01` | 机位 ID（对应 `initiator-name` 后缀）；探针模式第二机位为 `<id>-B` |
| `--expect <正则>` | 见 §3.2 | 真实母盘模式串口日志的 `grep -E` 匹配 |
| `--boot-seconds <秒>` | `0` | 真实母盘无串口日志时（如 Windows）：改为确认 QEMU 持续运行 N 秒且串口/QEMU 日志无 `No bootable device` / `Boot Failed` / `INACCESSIBLE_BOOT_DEVICE`；`0` 表示按 `--expect` 匹配串口 |
| `--data-dir <目录>` | `y-server/disklessd/data` | 母盘/会话数据目录（`--image` 模式复用） |
| `--port-http <端口>` | `27305` | 临时 disklessd HTTP 端口（避开 `:22005`） |
| `--port-iscsi <端口>` | `27360` | 临时 disklessd iSCSI 端口（避开 `:3260`） |
| `--keep` | 关 | 结束保留临时目录（配置、日志、探针镜像）并打印路径 |
| `--check` | 关 | 仅预检并打印 `[OK]`/`[MISSING]`：就绪退出 0，有缺项退出 2（不启动服务、不运行 QEMU） |
| `-h`, `--help` | | 显示帮助 |

环境变量：`QEMU`（qemu-system-x86_64 路径）、`OVMF_CODE` / `OVMF_VARS`（UEFI 固件 CODE 与配套变量模板路径）、`VM_TEST_DATA`（等同 `--data-dir`）、`VM_TEST_ACCEL`（等同 `--accel`）、`VM_TEST_MACHINE_ID`、`VM_TEST_PORT_HTTP`、`VM_TEST_PORT_ISCSI`。命令行参数优先于环境变量。

`--keep` 保留的日志文件：

- `disklessd.log`：临时 disklessd 日志（含 iSCSI 会话连接记录、可能出现的监听失败原因）
- `debug-<机位>.log`：QEMU `isa-debugcon` 输出（探针标记）
- `serial-<机位>.log`：QEMU 串口输出（真实母盘启动日志）
- `qemu-<机位>.log`：QEMU stderr（缺固件、参数错误、iSCSI 连接失败等）
- `nbd-<机位>.addr` / `nbd-<机位>.log`：NBD 适配时 `nbdproxy` 监听地址（`127.0.0.1:<端口>`）与 iSCSI 登录/NBD 服务日志
- `build-disklessd.log` / `build-nbdproxy.log` / `build-vmprobe.log` / `vmprobe.log`：构建与探针生成日志

## 6. 与单元测试 / e2e / CI 的关系

| 层 | 位置 | 内容 | QEMU 依赖 |
|---|---|---|---|
| Go 单元测试 | `y-server/disklessd/internal/vmtest/probe_test.go` | 探针引导扇区结构：512 字节、`55aa`、标记偏移与 `mov si` 立即数一致、循环/结束跳转相对偏移、端口常量、镜像零填充 | 无 |
| Go 单元测试 | `y-server/disklessd/internal/vmtest/nbd_test.go` | 内置 NBD 服务端协议：握手/客户端标志校验、`NBD_OPT_GO`（导出大小、块大小信息、ACK、NO_ZEROES 零填充）、`NBD_OPT_EXPORT_NAME`、不支持选项 `ERR_UNSUP`、`ABORT`、读/写（含 FUA）/FLUSH/TRIM/越界/未知命令/DISC 与后端读错误映射 | 无 |
| Go 单元测试 | `y-server/disklessd/internal/server/iscsi_test.go::TestISCSIProbeBootSector` | 探针镜像放入母盘目录后，iSCSI 发起端以机位 IQN 登录读容量/首扇区、会话自动挂载、还原 | 无 |
| 单元冒烟 | `tests/disklessd/unit.sh` | `go test ./...`（含 `internal/boot` 的 ProxyDHCP/TFTP/iPXE 脚本测试与上述测试）、`vmprobe` 生成与签名、`vm-test.sh` 语法/帮助/`--check`、无 QEMU 时 SKIP 行为 | 无 |
| e2e | `tests/disklessd/e2e.sh`、`scripts/e2e.sh` | 对运行中的 disklessd 校验 `/health` 的 `iscsi`/`boot` 字段、`/boot/script` 的 `initiator-iqn` 与 `sanboot iscsi:...`、会话读写/还原；`scripts/e2e.sh` 启动全链路时包含 `[4b] 无盘服务 disklessd` | 无 |
| 虚拟机 e2e | `tests/disklessd/vm-test.sh` | 真 QEMU 虚拟机从 disklessd iSCSI 启动（探针双机位 / 真实母盘，iSCSI 直连或 NBD 适配）、串口日志、会话与还原 | 有则运行，无则 SKIP |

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
| `--check` 或运行时报 `[MISSING] 传输方式: 当前 QEMU 不支持 iSCSI 块驱动` | 指定了 `--transport iscsi`，但当前 QEMU 未编译 libiscsi（Windows 官方 QEMU 常见） | 改用 `--transport nbd` 或 `auto`（脚本默认 `auto` 会自动回退到 NBD 适配）；需测 libiscsi 直连请换 Linux 等带 libiscsi 的 QEMU |
| 运行日志出现 `Unknown driver 'iscsi'` / `Unknown protocol 'iscsi'` | QEMU 无 libiscsi；或 `--transport iscsi` 被强制使用 | 同上一行；探针模式下加 `--keep` 看 `nbd-<机位>.log` 确认 `nbdproxy` 已登录 iSCSI |
| 报 `nbdproxy 启动失败` 或 `NBD 适配出错` | `nbdproxy` 登录 iSCSI 失败（端口/目标/发起端错误、临时 disklessd 未就绪）或 NBD 客户端异常断开 | 看 `nbd-<机位>.log`（含登录目标、容量与 NBD 监听地址）与 `disklessd.log`；确认 27360 未被占用；重跑 `--transport nbd` |
| `--firmware uefi` 直接 SKIP 或报缺少 OVMF / OVMF VARS | 未找到 OVMF CODE，或只有 CODE 没有配套 VARS 模板；`OVMF_CODE`/`OVMF_VARS` 未设置 | Linux 装 `ovmf`/`edk2-ovmf`（得到 CODE+VARS 对）；Windows 按 §2 从 Ubuntu/Debian 的 `ovmf` 包提取 `OVMF_CODE_4M.fd` 与 `OVMF_VARS_4M.fd` 放到 `%LOCALAPPDATA%\netbar\ovmf\`，或显式设置 `OVMF_CODE` / `OVMF_VARS` |
| UEFI 测试失败，`qemu-<机位>.log` 报 `could not load PC BIOS '...edk2-x86_64-code.fd'` | 用 `-bios` 加载 edk2 CODE fd（或只有 CODE 没有 VARS） | 脚本已改用两段 pflash（`if=pflash,unit=0/1` + CODE 只读 + VARS 副本）；确认 `--check --firmware uefi` 同时显示 code 与 vars 均为 `[OK]` |
| 探针模式 `未输出探针标记` 且 QEMU 退出码非 33 | QEMU 参数/固件/端口错误；临时 disklessd 未监听 iSCSI | 加 `--keep` 看 `qemu-<机位>.log`（缺固件、设备名不支持等）与 `disklessd.log`；确认端口 27360/27305 未被占用（`--port-iscsi`/`--port-http` 改端口） |
| 探针模式有标记但提示退出码不等于 33 | 版本较旧的 QEMU 或 `isa-debug-exit` 不可用/语法不同 | 查看 `qemu-<机位>.log`；升级 QEMU；或按 §4.1 手工执行确认 `isa-debug-exit,iobase=0xf4,iosize=0x04` 是否被接受 |
| 真实母盘 `未在 Ns 内匹配启动特征`，串口日志为空 | 母盘系统未启用串口输出（如 Windows）；或 `--expect` 不匹配 | Ubuntu 云镜像默认带串口；Windows 用 §4.2 `-display gtk` 观察；自定义 Linux 在 grub/内核加 `console=ttyS0` 后用 `--expect` 匹配 |
| 真实母盘启动超时但 QEMU 仍在运行 | 默认 `tcg` 软件模拟较慢 | 按 §4.3 开启 `VirtualMachinePlatform` + `HypervisorPlatform` 并重启，使用 `--accel kvm`（Linux）或 `--accel whpx`（Windows，见 §4.3 实测对比），必要时增大 `--timeout` |
| Windows 母盘 `状态=exited`，串口只有 OVMF `BdsDxe: starting Boot...` | 默认 `virtio-blk-pci`（Windows 无 VirtIO 块驱动）、`-m 1024` 内存不足、或 `qemu64` CPU 缺 SSE4.2/POPCNT | 加 `--disk-bus sata --memory 4096`；脚本在真实母盘+`tcg` 下会自动 `-cpu max`，也可显式 `--cpu max` |
| `--image` 报 `母盘不存在` | `--data-dir`/默认数据目录下没有 `<name>.img` | 先运行 `bash scripts/fetch-base-image.sh --source ubuntu2404`（或 `--uefi` 生成 `openwrt-x86-64-efi`）或导入/复制母盘到 `y-server/disklessd/data/images/`；名称不能含点；原始下载文件保留在 `data/images/originals/`，可用 `--force` 重新生成同名母盘 |
| 启动报 `No bootable device` / 卡在引导 | 母盘不是可引导 raw（空白盘/ISO），或固件模式（BIOS/UEFI）与母盘分区表不匹配 | 按 `DISKLESS-IMAGE.md` 重新制作；BIOS 母盘需 MBR，UEFI 母盘需 GPT+EFI 分区并用 `--firmware uefi` |
| 虚拟机认出磁盘但系统内核接管后找不到根盘 | 真实 OS 的 initramfs 未包含 iSCSI 发起端（与本地启动不同） | 这是真实 iSCSI 无盘启动的系统侧条件，见 `DISKLESS-CONFIG.md` §6 与 `DISKLESS-IMAGE.md` §2；或先用本地系统 + `c-diskless` 本机虚拟盘方案 |
| 手工/完整 PXE 模式虚拟机停在 DHCP 或 `PXE-E51` | 同一广播域没有主 DHCP，或 ProxyDHCP 未启动/被防火墙拦截 | 确认主 DHCP 可用（ProxyDHCP 不分配 IP）；确认 `disklessd` 日志有 `ProxyDHCP 监听`、UDP 67 放行；`-netdev user` 不支持 |
| PXE 取到引导信息但下载固件超时 | TFTP 端口 69 被拦截，或 `boot-dir` 缺对应固件 | 放行 UDP 69；运行 `bash scripts/fetch-ipxe.sh` 把 `undionly.kpxe`/`ipxe.efi` 放到 `boot-dir` |
| iPXE 能启动但获取 boot 脚本失败 | `boot-http` 不是虚拟机可达地址，或 HTTP 22005 被防火墙拦截 | 配置 `boot-http` 为无盘机 IP（不要写 `127.0.0.1`），防火墙放行 TCP 22005 |
| 真实母盘模式结束后会话未删除 | 复用已有 `--machine-id` 的会话（脚本只删本次新建会话），或无 Python | 用新的 `--machine-id`；或手动 `DELETE /api/session/{sid}`；需要会话断言请安装 Python |

## 8. 相关文件

- `tests/disklessd/vm-test.sh`：QEMU 虚拟机测试脚本（本文档 §3–§5）
- `tests/disklessd/unit.sh`、`tests/disklessd/e2e.sh`：单元冒烟与 e2e 检查（§6）
- `y-server/disklessd/internal/vmtest/probe.go`、`probe_test.go`：引导探针镜像生成与结构单测
- `y-server/disklessd/internal/vmtest/nbd.go`、`nbd_test.go`：内置 NBD 服务端（simple reply）与协议单测
- `y-server/disklessd/cmd/vmprobe/main.go`：探针镜像命令行工具（`vmprobe -out <路径>`）
- `y-server/disklessd/cmd/nbdproxy/main.go`：NBD 适配器（iSCSI 发起端登录 disklessd → 本地 NBD，供无 libiscsi 的 QEMU 使用）
- `y-server/disklessd/internal/server/iscsi_test.go`：iSCSI 探针启动/读写会话单测
- 母盘脚本：`scripts/fetch-base-image.sh`（Ubuntu 24.04 / OpenWrt，原始下载保留在 `data/images/originals/`）、`scripts/build-windows-image.ps1`（Windows 10/11）
- 相关文档：[`DISKLESS.md`](./DISKLESS.md)、[`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)、[`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)、[`../tests/README.md`](../tests/README.md)
