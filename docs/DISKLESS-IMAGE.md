# 无盘母盘镜像制作流程（Windows / Linux / macOS）

> 适用范围：为 `y-server/disklessd` 准备母盘（`data/images/<name>.img`）。配置、部署与 PXE/iPXE 引导步骤见 [`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)，系统现状与规划见 [`DISKLESS.md`](./DISKLESS.md)。
>
> 配套脚本：
> - [`scripts/fetch-base-image.sh`](../scripts/fetch-base-image.sh)：从官网下载 Linux 母盘（OpenWrt x86-64 或 Ubuntu 24.04 amd64），校验 SHA-256、必要时转换 qcow2→raw 后写入母盘目录；**原始下载文件保留在 `data/images/originals/`**（gzip 包 / qcow2 云镜像 / `SHA256SUMS`），与母盘一一对应，已有且 SHA-256 相符时直接复用不重复下载；`scripts/qcow2-to-raw.py` 是无 qemu-img 时的内置转换器。
> - [`scripts/build-windows-image.ps1`](../scripts/build-windows-image.ps1)：在 64 位 Windows 上以管理员身份，从微软官方 Windows 10/11 x64 ISO 直接构建 raw 母盘（离线建 VHDX → DISM 应用 `install.wim` → `bcdboot` → `qemu-img` 转 raw，无需虚拟机安装）。

## 1. 母盘是什么

- 位置与命名：无盘服务器 `data/images/<name>.img`（`<name>` 仅 `A-Za-z0-9_-`，1..64 字符，不含点号与 `.img`）。
- 格式：**原始（raw）整盘镜像**——不是 ISO、不是 VHD/VHDX/qcow2/vmdk、不能带快照或压缩，文件第一个字节就是磁盘的 0 扇区。
- 内容：一块完整的可引导磁盘，包含分区表（BIOS 为 MBR、UEFI 为 GPT）、引导分区/引导程序、系统分区与操作系统；不是单个分区镜像，也不是系统文件夹打包。
- 容量：大小为 512 字节整数倍（建议 1MiB 对齐）；按 `disklessd` 的 `chunk`（默认 4MB）切块，末块不足会按实际大小计。母盘只读共享，每台机位的写入落在独立差分盘，因此服务器磁盘需预留 `母盘大小 + 并发机位差分增量`。
- 不可变性：母盘创建/导入后视为只读快照；更新系统要制作新名称的母盘并切换分组或 `iscsi-image`，不要覆盖正在被会话使用的旧母盘。母盘存在后不要改 `chunk` 配置。
- 其他前置：`disklessd` 的 iSCSI 与 iPXE 固件（见 `DISKLESS-CONFIG.md` §6.2）；机位在 `portal-ui` 分组里的 `disk_image` 填母盘名（不含 `.img`）。

## 2. 支持哪些操作系统

| 母盘类型 | 是否支持 | 说明 |
|---|---|---|
| Windows 10 / 11 x64（BIOS 或 UEFI） | ✅ 支持，网咖生产主用 | 用微软官方 ISO 制作：`scripts/build-windows-image.ps1` 直接应用 `install.wim` 生成 raw；也可在虚拟机安装后导出 raw（见 §4） |
| Ubuntu 24.04 LTS x86_64（BIOS 或 UEFI） | ✅ 支持 | 官方云镜像 `noble-server-cloudimg-amd64.img`（qcow2）经脚本校验并转 raw；首次启动由 cloud-init 初始化（见 §3） |
| Linux x86_64（其他发行版，BIOS 或 UEFI） | ✅ 支持 | 任意可引导 Linux 发行版；OpenWrt 示例可由脚本直接下载；见 §3、§5 |
| macOS | ❌ 不可作为母盘 | Apple 授权仅允许在 Apple 硬件运行，普通 PC 不能合法安装；macOS 也没有 BIOS/UEFI iBFT iSCSI 启动与原生 iSCSI 发起端。本仓库的 `disklessd` 服务端与 `c-diskless` 代理可以在 macOS 上运行（服务器角色），但**不能把 macOS 做成顾客机母盘** |
| ARM（Windows on ARM / ARM Linux） | ⚠️ 未支持 | 当前固件流程是 BIOS / x64 UEFI；`fetch-ipxe.sh` 只下载 `undionly.kpxe` 与 x64 `ipxe.efi`，未验证 ARM 引导 |

补充两点边界：

1. **引导固件要与母盘一致**：母盘按 BIOS/MBR 装的就用 BIOS 模式 PXE，按 UEFI/GPT 装的就用 UEFI 模式 PXE（`ipxe.efi`）。混用会停在 "No bootable device" 或引导失败。
2. **iSCSI 启动的操作系统侧条件**：iPXE `sanboot` 把 iSCSI 盘作为带 BIOS/UEFI 磁盘服务启动，系统内核接管后 BIOS 磁盘服务不再可用，系统需要自己能重新连上 iSCSI 盘：
   - Windows：使用支持 iSCSI 启动（iBFT，网卡/主板固件提供或支持 Windows iSCSI Boot）的硬件；或先本地系统启动，再用 `c-diskless` 本机 iSCSI 虚拟盘作为游戏盘/数据盘（`DISKLESS-CONFIG.md` §6.3）。
   - Linux：initramfs 需带 iSCSI/iBFT 模块并能按 iBFT 挂根（如 dracut `--add iscsi`、`rd.iscsi.ibft=1`）；**云镜像/发行版默认镜像不一定带**，需要验证或改用本机 iSCSI 发起端方案。
   - macOS：同 §2 不支持。
3. **Windows 11 硬件要求**：Windows 11 官方要求 TPM 2.0、Secure Boot、4GB 内存与 64GB 磁盘；无盘/PXE/iSCSI 环境若无 TPM/Secure Boot，首次启动可能提示不满足要求。可用 `-Unattend` 应答文件（合规性自行评估）或选择 Windows 10 / LTSC（Windows 10 已于 2025-10 停止支持，仅作兼容参考）。

## 3. 直接下载母盘：OpenWrt 示例 / Ubuntu 24.04

直接下载官方原始镜像（带 SHA-256 校验），验证「下载 → 导入 → `/api/images` → 机位挂载 / iSCSI 读取」整条链路：

```bash
# OpenWrt 24.10.0 x86-64 generic ext4 combined（BIOS）→ 约 120.5MB raw，母盘名 openwrt-x86-64
bash scripts/fetch-base-image.sh

# OpenWrt UEFI 版本（combined-efi，配合 ipxe.efi）→ 母盘名 openwrt-x86-64-efi
bash scripts/fetch-base-image.sh --uefi

# Ubuntu 24.04 LTS amd64 云镜像（qcow2 → raw）→ 母盘名 ubuntu-24-04
# 官方源在境外，国内建议用清华镜像（脚本仍从官方获取 SHA256SUMS 校验）：
UBUNTU_IMAGE_BASE_URL=https://mirrors.tuna.tsinghua.edu.cn/ubuntu-cloud-images/noble/current \
  bash scripts/fetch-base-image.sh --source ubuntu2404

# 通用选项：--name 自定义母盘名、--dest 目标目录、--force 覆盖同名母盘（确认无会话占用）
```

脚本做的事：

- **原始下载保留**：下载的原始文件不删除，存放到 `y-server/disklessd/data/images/originals/`：OpenWrt 为 `openwrt-24.10.0-x86-64-generic-ext4-combined.img.gz` / `...-combined-efi.img.gz`，Ubuntu 为 `noble-server-cloudimg-amd64.img`（qcow2）与官方 `SHA256SUMS`。再次执行时若原始文件已在且 SHA-256 相符则直接复用，不再重复下载；母盘与原始文件的对应关系见下方实测表。
- **OpenWrt**：从 `https://downloads.openwrt.org/releases/24.10.0/targets/x86/64/` 下载 `*.img.gz`（可用 `OPENWRT_BASE_URL` 换镜站），按内置官方 SHA-256 校验后解压为 raw。
- **Ubuntu 24.04**：从 `UBUNTU_IMAGE_BASE_URL`（默认 `https://cloud-images.ubuntu.com/noble/current`）下载 `noble-server-cloudimg-amd64.img`（当前 607,831,552 字节），从官方 `SHA256SUMS` 取哈希校验（本次值 `8b30889c4dd7210ebb9a875fb57ea0a678064afcbeea2c73fc921352dacf8757`，随 noble/current 更新会变化，以官方文件为准），然后转换为 raw：
  - 本机有 `qemu-img` 时用 `qemu-img convert -f qcow2 -O raw`；
  - 没有时自动调用内置 `scripts/qcow2-to-raw.py`（Python 3 标准库即可，支持 qcow2 标准簇与 deflate 压缩簇，拒绝 backing/加密/扩展 L2/zstd/快照）。
- 产物默认写入 `y-server/disklessd/data/images/<name>.img`，只做大小自检（≥1MiB、512 字节对齐）；已存在的同名母盘默认拒绝覆盖。
- 母盘名不能含 `.`，所以 Ubuntu 24.04 默认命名为 `ubuntu-24-04`。

本次实测（本仓库工作区已生成，`data/` 已 gitignore 不入库；原始文件保留在 `data/images/originals/`）：

| 母盘 | 原始下载文件（`originals/`） | 原始文件大小 / SHA-256 | raw 大小 | 分区结构 | 虚拟机测试（QEMU，详见 `DISKLESS-VM-TEST.md` §3.2） |
|---|---|---|---|---|---|
| `ubuntu-24-04.img` | `noble-server-cloudimg-amd64.img`（qcow2，来源 Noble current，本次用清华镜像下载） | 607,831,552 字节 / `8b30889c4dd7210ebb9a875fb57ea0a678064afcbeea2c73fc921352dacf8757`（以官方 `originals/SHA256SUMS` 为准） | 3,758,096,384 字节（3.50 GiB） | GPT 混合：BIOS boot 分区 + EFI System 分区 + `/boot` + ext4 根分区；BIOS/UEFI 均可引导 | `--firmware bios` PASS 6/6（~19s）；`--firmware uefi` PASS 6/6（~18s） |
| `ubuntu-24-04-desktop.img` | `originals/ubuntu-24.04.5.1-desktop-amd64.iso`（官方 Ubuntu Desktop 24.04.5.1 LTS，清华镜像下载，未运行 `fetch-base-image.sh`） | 6,250,332,160 字节 / `4da4a0c9035da8e68a59a838674f403f0a54472c78a83b4fb7f78d03588f85a7`（另存 `originals/SHA256SUMS.ubuntu-desktop-24.04.5.1`） | 34,359,738,368 字节（32 GiB，稀疏占用约 7.9 GiB） | GPT（UEFI）：EFI 系统分区 + ext4 根分区；`grub-install --removable`；由 QEMU autoinstall 安装，见 `DISKLESS-UBUNTU-DESKTOP.md` | QEMU UEFI + WHPX + virtio-blk + `-display gtk` 约 65s 自动登录 `netbar` 直达桌面（截屏确认） |
| `openwrt-x86-64.img` | `openwrt-24.10.0-x86-64-generic-ext4-combined.img.gz` | 13,614,829 字节 / `a873d9f2e6e667d03dd06f75ed1f1b580beb7ce4337d5a44b60911a266965fb5` | 126,353,408 字节（120.5 MiB） | MBR 引导盘（GRUB，BIOS） | `--firmware bios` PASS 6/6（~11s） |
| `openwrt-x86-64-efi.img` | `openwrt-24.10.0-x86-64-generic-ext4-combined-efi.img.gz` | 13,809,666 字节 / `b0f3ba38bd9d6274fcf7868c02704eaa2c2caee62629b22828f6543dc27d6092` | 126,123,520 字节（120.3 MiB） | GPT + EFI 系统分区（GRUB，UEFI） | `--firmware uefi` PASS 6/6（~13s，OVMF pflash） |
| `win11-x64.img` | `26300.9457.260913-1737.26h2_ge_release_svc_refresh_CLIENTENTERPRISEEVAL_OEMRET_x64FRE_en-us.iso`（Windows 11 Enterprise Evaluation 26H2 x64，微软评估中心） | 8,225,329,152 字节 / `bc3f24086ebadc94489066b5ad78089e2cf5c3491e90e790bb81a2b199c10e38` | 68,719,476,736 字节（64 GiB） | GPT（UEFI）：EFI 260MB FAT32 + MSR 16MB + NTFS Windows | `--firmware uefi --disk-bus sata --memory 4096 --boot-seconds 40` PASS 6/6（~67s；Windows 无串口，按存活且无引导错误判定） |
| `win10-x64.img` | `Windows10_Enterprise_Eval_22H2_x64_en-us.iso`（Windows 10 Enterprise Evaluation 22H2 x64，微软评估中心） | 5,550,497,792 字节 / `ef7312733a9f5d7d51cfa04ac497671995674ca5e1058d5164d6028f0938d668` | 68,719,476,736 字节（64 GiB） | GPT（UEFI）：EFI 260MB FAT32 + MSR 16MB + NTFS Windows | `--firmware uefi --disk-bus sata --memory 4096 --boot-seconds 40` PASS 6/6（~110s） |

> Windows 10/11 x64 母盘已用微软官方评估版 ISO 制作并完成 QEMU 虚拟机测试。注意：Windows 11 24H2+ 的 `install.wim` 中 `ProgramData\Microsoft\Windows Defender Advanced Threat Protection\DLP` 目录带受限 ACL，管理员令牌下 `dism /Apply-Image` 会报 `0x80070005`，需以 `SYSTEM` 身份运行构建脚本（见 §4.1）。

下载完成后，若 `disklessd` 正在运行且 `data` 目录就是仓库下的 `y-server/disklessd/data`，`GET /api/images` 会立即看到该母盘（列表每次扫描目录），无需重启：

```bash
curl --noproxy '*' http://127.0.0.1:22005/api/images
# Ubuntu 应出现 {"name":"ubuntu-24-04","size":3758096384,"chunks":896,"chunk_size":4194304}
```

说明与边界：

- **OpenWrt**：链路验证用最小 Linux 示例；默认没有配置 iBFT/iSCSI 根，直接 PXE `sanboot` 未必能启动，适合验证导入、iSCSI 读取与本地发起端挂载。
- **Ubuntu 24.04 云镜像**：完整 Linux 系统 + cloud-init，默认无登录密码/需通过 cloud-init seed（NoCloud）或离线修改镜像注入用户与配置；GPT 同时带 BIOS boot 与 EFI 分区，可作为 Linux 母盘基础继续定制（安装桌面/软件、关闭 cloud-init、配置 autologin 等）。是否可直接 iSCSI 启动同样取决于 initramfs 的 iSCSI/iBFT 支持（见 §2 第 2 条）。

## 4. 制作 Windows 10/11 x64 母盘

原则：**母盘来自微软官方 Windows 10/11 x64 ISO**；ISO 本身不能直接当母盘，必须把 `sources\install.wim`（或 `install.esd`）部署到虚拟磁盘并写入引导后转为 raw。不要用第三方修改版系统盘。

### 4.1 方式 A（推荐）：脚本从官方 ISO 直接构建，无需装虚拟机

`scripts/build-windows-image.ps1` 在 64 位 Windows 上离线建 VHDX、分区、DISM 应用 `install.wim`、`bcdboot` 写引导，再用 `qemu-img` 转为 raw。`install.wim` 是微软已 Sysprep 的通用系统，首次启动每台机器各自进入 OOBE 并可生成唯一 SID；无需再手动 Sysprep。

前提：

- **管理员权限**：挂载 ISO/VHDX、DISM 应用镜像、`bcdboot` 都需要管理员；请以「以管理员身份运行」的 PowerShell 执行。
- **SYSTEM 身份（Windows 11 24H2+ 必须）**：Windows 11 24H2+ 的 `install.wim` 含 `ProgramData\Microsoft\Windows Defender Advanced Threat Protection\DLP\Archive` / `Classification` 等目录，其父目录 `DLP` 的 ACL 不授予管理员写权限；管理员令牌下 DISM 创建子目录会报 `错误: 5 拒绝访问`（`dism.log`：`WimCreateDirectory ... DLP\Archive (HRESULT=0x80070005)`）。Windows 安装程序本身以 SYSTEM 运行，因此请用 SYSTEM 计划任务执行构建（**不要**用 `schtasks /Create /RU SYSTEM` 后直接等，电池供电需允许电池启动；推荐下面 PowerShell 方式）：
  ```powershell
  $action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument '-NoProfile -ExecutionPolicy Bypass -File D:\code\netbar\scripts\build-windows-image.ps1 -Iso D:\iso\win11.iso -Name win11-x64 -Firmware UEFI -SizeGB 64 -QemuImg "C:\Program Files\qemu\qemu-img.exe"'
  $principal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
  $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable
  Register-ScheduledTask -TaskName 'netbar-win11-build' -Action $action -Principal $principal -Settings $settings -Force
  Start-ScheduledTask -TaskName 'netbar-win11-build'
  ```
  完成后用 `Get-ScheduledTaskInfo -TaskName 'netbar-win11-build'` 查看 `LastTaskResult`，或 `Unregister-ScheduledTask -TaskName 'netbar-win11-build'` 清理。
- 微软官方 Windows 10/11 x64 ISO：自有授权镜像，或微软 Evaluation Center 的 Windows 11 Enterprise 评估版（90 天，仅评估/测试；Windows 10 已停止支持）。
- `qemu-img`：`winget install SoftwareFreedomConservancy.QEMU`（安装后重开终端；或已装 QEMU/`qemu-utils`/Homebrew qemu）。
- 空间：脚本在临时目录建 `SizeGB`（默认 64GB）VHDX，转 raw 时目标目录还需同等大小；建议至少 130GB 可用（或调小 `-SizeGB` / 用 `-KeepVhdx` 保留 VHDX 后再转）。

```powershell
# 1) 预检（不修改系统）：检查管理员、ISO、qemu-img、系统工具与目标路径
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-windows-image.ps1 -CheckOnly

# 2) 构建 UEFI 母盘（BIOS 启动用 -Firmware BIOS）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-windows-image.ps1 `
  -Iso D:\iso\Windows11EnterpriseEval.iso -Name win11-x64 -Firmware UEFI -SizeGB 64

# 可选：注入自动应答文件（跳过部分 OOBE 交互 / 创建本地账户等）
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-windows-image.ps1 `
  -Iso D:\iso\Windows11EnterpriseEval.iso -Name win11-x64 -Unattend D:\iso\unattend.xml
```

主要参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `-Iso` | 必填 | 官方 Windows 10/11 x64 ISO 路径（`-CheckOnly` 时可空） |
| `-Name` | `win11-x64` | 母盘名（写入 `<Dest>\<Name>.img`） |
| `-Dest` | `y-server\disklessd\data\images` | 母盘输出目录 |
| `-Firmware` | `UEFI` | `UEFI`（GPT：EFI 260MB + MSR + NTFS）或 `BIOS`（MBR：活动 NTFS 引导分区 + NTFS 主分区） |
| `-SizeGB` | `64` | 虚拟磁盘容量（GB）；raw 输出为固定大小约等于该值 |
| `-Index` | `0`（自动） | 应用 WIM 中的版本索引；0 自动优先 Enterprise，其次 Pro（排除 N 版），否则取第一个 |
| `-Unattend` | 空 | 复制到系统盘 `Windows\Panther\unattend.xml` 的应答文件 |
| `-QemuImg` | `qemu-img` | qemu-img 命令名/路径 |
| `-Force` | 关 | 覆盖已存在的同名母盘（确认无会话占用） |
| `-KeepVhdx` | 关 | 保留中间 VHDX 到 `<Dest>\<Name>.vhdx` |
| `-CheckOnly` | 关 | 只做环境预检并退出（缺项返回退出码 2） |

脚本步骤：挂载 ISO → 自动查找 `sources\install.wim`（无则 `install.esd`）并选版本 → `diskpart` 创建动态 VHDX 并分区（自动挑空闲盘符，避开 MountedDevices/WMI 残留占位）→ `dism /Apply-Image` →（可选）写入 `unattend.xml` → `bcdboot <Windows> /s <系统分区>: /f UEFI|BIOS`（镜像缺 `Boot\EFI_EX` 时自动加 `/offline`）→ 分离 VHDX（失败也强制清理）→ `qemu-img convert -f vhdx -O raw` 输出校验（512 字节对齐）→ 清理临时 VHDX。

注意事项：

- 本脚本不会注入第三方驱动；首次启动仍需完成 OOBE（账户、区域、隐私等），按需用 `-Unattend` 预配置。若镜像已经构建完成且不想重新构建，可参考 [`DISKLESS-WIN10-OOBE.md`](./DISKLESS-WIN10-OOBE.md) 用 QEMU + WinPE 离线注入 `unattend.xml`，让母盘首次启动自动完成 OOBE 并直达桌面。
- `bcdboot` 与旧版镜像：Windows 10 22H2 等镜像内只有 `Windows\Boot\EFI\`、没有 `Windows\Boot\EFI_EX\bootmgfw_EX.efi`；宿主 UEFI 安全启动 db 含 2023 PCA 时，在线 `bcdboot` 会强制改用 `EFI_EX` 并以 `Error = 0xc1`（`尝试复制启动文件失败。`，退出码 193）失败。脚本检测到镜像缺少 `EFI_EX` 时自动追加 `/offline`（跳过宿主固件探测，改用镜像内 `EFI\` 引导文件）；在线方式失败也会回退用 `/offline` 重试。手工执行时同样加 `/offline`，或使用 `/bootex` 指定启动文件目录。
- 若目标机没有 TPM/Secure Boot，Windows 11 评估版可能提示硬件不满足要求（见 §2 第 3 条）。
- 当前环境若不是管理员或缺少 `-Iso` / `qemu-img`，脚本会在预检阶段明确指出缺项，不会修改系统。

### 4.2 方式 B：虚拟机安装后导出（可预装软件/精细调优）

如果需要在母盘里预装软件、调整系统设置，仍可按以下流程在虚拟机里手工安装：

1. 新建虚拟机，固件类型选 **BIOS** 或 **UEFI**（与顾客机 PXE 模式一致），内存/CPU 按门店机型给。
2. 添加虚拟磁盘（64GB 起，SATA/AHCI 等通用控制器），挂载 Windows ISO 安装系统到该磁盘（不要加入域，不装绑定虚拟硬件的增强驱动）。
3. 按需配置：创建本地管理员、关闭休眠与快速启动（`powercfg /h off`）、关闭系统还原、按需关自动更新、设置桌面/电源计划、安装通用运行库；不要写入每台机器唯一的配置（机器名、静态 IP、会员数据）。
4. 正常关机；多机共用时执行 `C:\Windows\System32\Sysprep\sysprep.exe /generalize /oobe /shutdown` 泛化。
5. 关机后从宿主机转换虚拟磁盘为 raw：
   ```bash
   qemu-img convert -f vhdx -O raw win11.vhdx win11-base.img
   qemu-img convert -f vmdk -O raw win11.vmdk win11-base.img
   qemu-img convert -f vdi  -O raw win11.vdi  win11-base.img
   ```
   物理机迁可用 `disk2vhd` 生成 VHDX 再转换；Linux 可用 `dd if=/dev/sda of=win11-base.img bs=1M conv=sparse` / Clonezilla。检查文件大小为 512 整数倍。
6. 把得到的 raw 按 §4.3 导入母盘目录并验证。

### 4.3 导入并挂到机位验证

方式 A（推荐，直接放进母盘目录并原子替换，不额外占空间）：

```bash
cp win11-base.img y-server/disklessd/data/images/win11-base.img
# 若 data 目录配到了别处，放到 <data>/images/ 下
```

方式 B（HTTP API 导入；`source` 是**无盘服务器本机路径**，整文件复制，需要两份空间；同名已存在会被覆盖）：

```bash
# Linux/macOS
curl --noproxy '*' -X POST http://127.0.0.1:22005/api/images \
  -H "Content-Type: application/json" \
  -d '{"name":"win11-base","source":"/srv/images/win11-base.img"}'
```

```powershell
# Windows PowerShell
'{"name":"win11-base","source":"D:\\srv\\images\\win11-base.img"}' | Set-Content -Encoding ascii image.json
curl.exe --noproxy "*" -X POST http://127.0.0.1:22005/api/images `
  -H "Content-Type: application/json" --data-binary "@image.json"
```

验证列表：

```bash
curl --noproxy '*' http://127.0.0.1:22005/api/images
```

挂到机位：

1. `portal-ui` 分组 `disk_image` 填 `win11-base`（或 `disklessd.json` 的 `iscsi-image` 指定，或 `POST /api/session` 请求体显式带 `image`）。
2. 先不接 PXE，用 iSCSI 发起端验证母盘可读、会话可挂：
   - Linux：`iscsiadm -m discovery -t st -p <无盘机>:3260`，发起端 IQN 设为 `iqn.2024-01.netbar:<机位>`，登录目标 `iqn.2024-01.netbar:diskless`；`fdisk -l` 应看到分区。
   - Windows：「iSCSI 发起程序」→ 发现门户 `<无盘机>` → 连接目标 `iqn.2024-01.netbar:diskless`，磁盘管理里应看到分区（只读查看，勿在测试机写入）。
   - 或看日志 `[disklessd] iSCSI 会话已连接 machine=...` 与 `GET /api/sessions`。
3. 真实 PXE/iPXE 启动按 `DISKLESS-CONFIG.md` §6.2 执行；首次启动蓝屏/找不到系统盘按 §6 排查。

### 4.4 更新母盘

1. 用新 ISO / 新配置生成新名称母盘（如 `win11-base-20261227.img`），不要覆盖正在使用的 `win11-base.img`。
2. 导入并先小范围测试机位（测试分组或 `iscsi-image`），确认能启动/进桌面后再切门店分组。
3. 旧母盘在无会话占用后，用 `DELETE /api/images/<旧名>` 删除；有会话时先处理会话。

## 5. 制作 Linux 母盘

- 现成原始镜像：
  - Ubuntu 24.04：直接运行 §3 的脚本（自动校验官方 SHA-256 并把 qcow2 转 raw，内置转换器兼容无 qemu-img 环境）。
  - 其他发行版：官网提供的 raw（OpenWrt `*-combined.img.gz` 等）可直接解压导入；qcow2 用 `qemu-img convert -f qcow2 -O raw`（或本仓库 `scripts/qcow2-to-raw.py`）；`.xz` 用 `xz -d`，`.gz` 用 `gzip -d`。
- 自己装：与 §4.2 相同，在虚拟机里装 Linux 到虚拟磁盘，关机后 `qemu-img convert` 导出 raw。若要 iPXE iSCSI 直接启动，需把 iSCSI/iBFT 支持做进 initramfs（各发行版不同）；否则建议本地系统启动后用 `c-diskless` 本机 iSCSI 虚拟盘挂数据盘（`DISKLESS-CONFIG.md` §6.3）。
- Ubuntu 云镜像二次定制提示：首次启动由 cloud-init 初始化（默认无密码、需 NoCloud seed/SSH key）；可在离线挂载/启动后创建用户、关闭 cloud-init、配置自动登录与桌面，再重新导出 raw 作为生产母盘。
- Ubuntu Desktop（图形桌面）母盘：不依赖云镜像，直接用官方 Desktop ISO + QEMU autoinstall 无人值守安装到虚拟盘后导出 raw，完整步骤见 [`DISKLESS-UBUNTU-DESKTOP.md`](./DISKLESS-UBUNTU-DESKTOP.md)（成品 `ubuntu-24-04-desktop.img`，自动登录 `netbar`）。

## 6. 校验与排查

上线前检查清单：

- `GET /api/images` 能看到母盘，`size` 与本地文件字节数一致且是 512 整数倍。
- raw 文件不是 ISO/VHDX/qcow2（例如文件头不是 `QFI`/`vhdxfile`/`# cloud-config` 等）。
- BIOS 母盘首扇区有 MBR `55aa`；UEFI 母盘使用 GPT + EFI 系统分区，且顾客机 PXE 用 UEFI 模式。
- 用机位 IQN 登录 iSCSI 目标后能看到分区与会话；`disklessd` 日志出现该机位挂载记录。
- 写入测试（在测试母盘/测试机位）：写少量数据 → 还原会话 → 差分块清零、数据回落母盘。

| 现象 | 可能原因 | 处理 |
|---|---|---|
| 导入后 PXE 启动提示无启动设备 | 母盘实际是空白盘/ISO/未完成安装，或母盘 BIOS/UEFI 与 PXE 模式不匹配 | 按 §4/§5 重新制作可引导 raw；确认固件模式与 MBR/GPT 对应 |
| 启动到 Windows 徽标后蓝屏 `INACCESSIBLE_BOOT_DEVICE` / 0x7B | 母盘系统用虚拟机专用磁盘控制器驱动启动，或内核接管后连不上 iSCSI 盘 | 方式 A 生成的是官方通用镜像；方式 B 用通用 SATA/AHCI 控制器重做；确认网卡/固件支持 iBFT，或改用本机 iSCSI 虚拟盘方案 |
| 多台同时启动后每台数据串了/重复 SID | 未泛化或误覆盖了正在使用的母盘 | 方式 A 的 `install.wim` 已是通用状态；方式 B 按 §4.2 第 4 步 Sysprep；更新母盘用新名称并切分组 |
| `build-windows-image.ps1 -CheckOnly` 报 `[MISSING] 管理员权限` | 当前 PowerShell 非管理员 | 以「以管理员身份运行」的 PowerShell 重跑 |
| `build-windows-image.ps1` 报缺少 qemu-img | 未安装 QEMU | `winget install SoftwareFreedomConservancy.QEMU` 后重开终端；或用 `-KeepVhdx` 保留 VHDX 手动转换 |
| `build-windows-image.ps1` 报找不到 install.wim/esd | ISO 非 Windows 安装盘或已损坏 | 使用微软官方 Windows 10/11 x64 ISO；核对 `-Iso` 路径 |
| `fetch-base-image.sh --source ubuntu2404` 下载慢或校验失败 | 官方源线路慢或镜像内容不一致 | 设置 `UBUNTU_IMAGE_BASE_URL` 为可信镜像站后重试；校验失败不要使用 |
| 导入报错 `no such file` / 找不到镜像 | API 的 `source` 是无盘服务器本机路径，不是 URL/本机浏览器路径 | 把文件放到无盘服务器本机可读路径，或直接复制到 `data/images/` |
| 磁盘空间不足或导入很慢 | API 导入是整文件复制，源与目标各占一份 | 直接复制到 `data/images/`；预先按 `母盘大小 + 并发差分` 预留 |
| Ubuntu 镜像启动后无法登录 | cloud 镜像默认未设置密码，需 cloud-init 注入 | 用 NoCloud seed 或离线修改镜像创建用户/配置 autologin 后重新导出 |
| macOS 能当母盘吗 | 授权与引导均不支持 | 不能；macOS 只能作为运行 `disklessd`/`c-diskless` 的服务器/开发平台 |

## 7. 相关脚本与链接

- iPXE 固件下载：`bash scripts/fetch-ipxe.sh`（产物在 `y-server/disklessd/data/boot/`，详见 `DISKLESS-CONFIG.md` §6.2）。
- 母盘下载：`bash scripts/fetch-base-image.sh [--source openwrt|ubuntu2404] [--uefi] [--name ...] [--dest ...] [--force]`；原始下载文件保留到 `<dest>/originals/`（默认 `y-server/disklessd/data/images/originals/`），再次执行命中相同 SHA-256 时复用不重下。
- qcow2 转 raw（纯 Python）：`python scripts/qcow2-to-raw.py <输入.qcow2> <输出.img>`。
- Windows 母盘构建（管理员 Windows）：`powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-windows-image.ps1 -CheckOnly` / `-Iso <ISO> -Name win11-x64`。
- 官方来源：
  - OpenWrt 镜像目录：<https://downloads.openwrt.org/releases/24.10.0/targets/x86/64/>
  - Ubuntu 24.04 云镜像：<https://cloud-images.ubuntu.com/noble/current/>（国内镜像：<https://mirrors.tuna.tsinghua.edu.cn/ubuntu-cloud-images/noble/current/>）
  - iPXE 固件：<https://boot.ipxe.org/>
  - 微软评估中心（Windows 10/11 Enterprise 评估版 ISO）：<https://www.microsoft.com/evalcenter/>
