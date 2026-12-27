# 无盘母盘镜像制作流程（Windows / Linux / macOS）

> 适用范围：为 `y-server/disklessd` 准备母盘（`data/images/<name>.img`）。配置、部署与 PXE/iPXE 引导步骤见 [`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)，系统现状与规划见 [`DISKLESS.md`](./DISKLESS.md)。
>
> 配套脚本：[`scripts/fetch-base-image.sh`](../scripts/fetch-base-image.sh) 可从官网下载一个可直接导入的 Linux 示例母盘；Windows 母盘按本文流程用官方 ISO 在虚拟机中安装后导出 raw。

## 1. 母盘是什么

- 位置与命名：无盘服务器 `data/images/<name>.img`（`<name>` 仅 `A-Za-z0-9_-`，1..64 字符，不含 `.img`）。
- 格式：**原始（raw）整盘镜像**——不是 ISO、不是 VHD/VHDX/qcow2/vmdk、不能带快照或压缩，文件第一个字节就是磁盘的 0 扇区。
- 内容：一块完整的可引导磁盘，包含分区表（BIOS 为 MBR、UEFI 为 GPT）、引导分区/引导程序、系统分区与操作系统；不是单个分区镜像，也不是系统文件夹打包。
- 容量：大小为 512 字节整数倍（建议 1MiB 对齐）；按 `disklessd` 的 `chunk`（默认 4MB）切块，末块不足会按实际大小计。母盘只读共享，每台机位的写入落在独立差分盘，因此服务器磁盘需预留 `母盘大小 + 并发机位差分增量`。
- 不可变性：母盘创建/导入后视为只读快照；更新系统要制作新名称的母盘并切换分组或 `iscsi-image`，不要覆盖正在被会话使用的旧母盘。母盘存在后不要改 `chunk` 配置。
- 其他前置：`disklessd` 的 iSCSI 与 iPXE 固件（见 `DISKLESS-CONFIG.md` §6.2）；机位在 `portal-ui` 分组里的 `disk_image` 填母盘名（不含 `.img`）。

## 2. 支持哪些操作系统

| 母盘类型 | 是否支持 | 说明 |
|---|---|---|
| Windows 10 / 11 x64（BIOS 或 UEFI） | ✅ 支持，网咖生产主用 | 用官方 ISO 在虚拟机安装到虚拟磁盘后导出 raw；见 §4 |
| Linux x86_64（BIOS 或 UEFI） | ✅ 支持 | 任意可引导 Linux 发行版；脚本可直接下载 OpenWrt 示例；见 §3、§5 |
| macOS | ❌ 不可作为母盘 | Apple 授权仅允许在 Apple 硬件运行，普通 PC 不能合法安装；macOS 也没有 BIOS/UEFI iBFT iSCSI 启动与原生 iSCSI 发起端。本仓库的 `disklessd` 服务端与 `c-diskless` 代理可以在 macOS 上运行（服务器角色），但**不能把 macOS 做成顾客机母盘** |
| ARM（Windows on ARM / ARM Linux） | ⚠️ 未支持 | 当前固件流程是 BIOS / x64 UEFI；`fetch-ipxe.sh` 只下载 `undionly.kpxe` 与 x64 `ipxe.efi`，未验证 ARM 引导 |

补充两点边界：

1. **引导固件要与母盘一致**：母盘按 BIOS/MBR 装的就用 BIOS 模式 PXE，按 UEFI/GPT 装的就用 UEFI 模式 PXE（`ipxe.efi`）。混用会停在 "No bootable device" 或引导失败。
2. **iSCSI 启动的操作系统侧条件**：iPXE `sanboot` 把 iSCSI 盘作为带 BIOS/UEFI 磁盘服务启动，系统内核接管后 BIOS 磁盘服务不再可用，系统需要自己能重新连上 iSCSI 盘：
   - Windows：使用支持 iSCSI 启动（iBFT，网卡/主板固件提供或支持 Windows iSCSI Boot）的硬件；或先本地系统启动，再用 `c-diskless` 本机 iSCSI 虚拟盘作为游戏盘/数据盘（`DISKLESS-CONFIG.md` §6.3）。
   - Linux：initramfs 需带 iSCSI/iBFT 模块并能按 iBFT 挂根（如 dracut `--add iscsi`、`rd.iscsi.ibft=1`）；**云镜像/发行版默认镜像不一定带**，需要验证或改用本机 iSCSI 发起端方案。
   - macOS：同 §2 不支持。

## 3. 最快得到第一个母盘：运行下载脚本（Linux 示例）

不想先装虚拟机时，可直接下载一个官方提供、带 SHA-256 校验的 Linux 原始磁盘镜像作为第一个母盘，验证「下载 → 导入 → `/api/images` → 机位挂载 / iSCSI 读取」整条链路：

```bash
# 默认下载 OpenWrt 24.10.0 x86-64 generic ext4 combined（BIOS）→ 约 120.5MB raw
bash scripts/fetch-base-image.sh

# UEFI 版本（combined-efi，配合 ipxe.efi）
bash scripts/fetch-base-image.sh --uefi

# 自定义名称/目标目录；名称已存在时默认拒绝，确认无会话占用才加 --force
bash scripts/fetch-base-image.sh --name lab-linux --dest /srv/disklessd/data/images
```

脚本做的事（与 `scripts/fetch-ipxe.sh` 同样直接从官网下载，不经过第三方网盘）：

- 下载源：`https://downloads.openwrt.org/releases/24.10.0/targets/x86/64/`（可用环境变量 `OPENWRT_BASE_URL` 换镜像站，内容需一致）。
- 下载 `openwrt-24.10.0-x86-64-generic-ext4-combined.img.gz`（UEFI 为 `-combined-efi.img.gz`），按内置官方 SHA-256 校验。
- 解压为原始镜像，默认写入 `y-server/disklessd/data/images/openwrt-x86-64.img`（UEFI 为 `openwrt-x86-64-efi.img`）。
- 只做格式与大小自检（≥1MiB、512 字节对齐），不修改镜像内容。

下载完成后，若 `disklessd` 正在运行且 `data` 目录就是仓库下的 `y-server/disklessd/data`，`GET /api/images` 会立即看到该母盘（列表每次扫描目录），无需重启：

```bash
curl --noproxy '*' http://127.0.0.1:9105/api/images
# 应出现 {"name":"openwrt-x86-64","size":126353408,...}
```

> 该 OpenWrt 镜像是**链路验证用 Linux 示例**，不是网咖营业用的 Windows 母盘：它默认没有配置 iBFT/iSCSI 根，直接 PXE `sanboot` 未必能启动，但可用于验证母盘导入、iSCSI 读取与本地 iSCSI 发起端挂载。真实 Windows 母盘见 §4。

## 4. 制作 Windows 母盘（推荐流程）

原则：**在虚拟机里用官方安装镜像正常安装到一个虚拟磁盘，关机后把虚拟磁盘转成 raw 文件导入**。不要用第三方修改版系统盘；Windows 安装 ISO 本身不能直接当母盘。

### 4.1 准备

- 官方 Windows 10/11 安装 ISO：自有授权镜像，或微软 Evaluation Center 的 Windows 10/11 Enterprise 评估版（90 天，需接受许可；仅用于评估/测试）。
- 虚拟机软件：Hyper-V、VMware Workstation、VirtualBox 任选。
- 转换工具：`qemu-img`（Windows 可安装 QEMU；Linux 用 `qemu-utils`；macOS 用 `brew install qemu`）。
- 磁盘空间：虚拟机虚拟磁盘建议 64GB 起（动态分配即可，转成 raw 后为固定大小文件，约等于虚拟磁盘容量）。

### 4.2 建虚拟机并安装系统

1. 新建虚拟机，固件类型选 **BIOS** 或 **UEFI**（与网吧顾客机 PXE 启动模式一致），内存/CPU 按实际门店机器规模给。
2. 添加一块虚拟磁盘（SCSI/SATA/IDE 均可；建议 SATA/AHCI 等通用控制器，避免临时使用只有虚拟机才有的驱动），容量如 64GB；挂载 Windows ISO 安装系统到这块磁盘。
3. 安装过程中按普通电脑完成：创建本地管理员账户、进入桌面（不要加入域）；不要装虚拟机增强驱动（Guest Additions/VMware Tools/Integration Services 中的显示鼠标驱动可不装，若装了通用驱动无妨但避免绑定虚拟硬件）。
4. 按网咖实际需要做基础配置：系统激活/评估期、关闭休眠与快速启动（管理员命令 `powercfg /h off`）、关闭系统还原、按需关 Windows 自动更新、设置桌面/电源计划、安装通用运行库。**不要**在母盘里写入需要每台机器唯一的配置（机器名、静态 IP、会员数据）。
5. 正常「关机」（不要重启进系统；让虚拟磁盘处于一致状态）。

### 4.3 泛化（多台机器共用时推荐）

每台顾客机应从同一母盘得到独立 SID/计算机名：

1. 在虚拟机里以管理员身份运行：
   ```powershell
   %SystemRoot%\System32\Sysprep\sysprep.exe /generalize /oobe /shutdown
   ```
2. 等待虚拟机自动关机；不要再次启动该盘（再次启动会消耗首次体验配置）。若只需单机自用可跳过 Sysprep，但多机共享同一母盘时**必须**泛化或做好 Windows 首次启动的 OOBE 处理，否则同网多机可能域/账户/SID 冲突。
3. Sysprep 后如果已有组策略/专用驱动被清理，按需准备 `unattend.xml` 自动应答（可选，先用自动应答或手动完成首次进桌面验证一次再重新泛化）。

### 4.4 导出为 raw 镜像

在宿主机（或把虚拟磁盘拷贝到装有 `qemu-img` 的机器）关机后转换：

```bash
# Hyper-V：win10.vhdx -> raw
qemu-img convert -f vhdx -O raw win10.vhdx win10-base.img

# VMware：win10.vmdk -> raw
qemu-img convert -f vmdk -O raw win10.vmdk win10-base.img

# VirtualBox：win10.vdi -> raw
qemu-img convert -f vdi -O raw win10.vdi win10-base.img
```

从物理机迁移（把一台已装好系统的机器整盘做成母盘）：

- Windows 用 `disk2vhd` 做成 VHDX，再按上面 `qemu-img convert -f vhdx -O raw ...`。
- 或 Linux 下用 `dd if=/dev/sda of=win10-base.img bs=1M conv=sparse` / Clonezilla 等方式导出整盘 raw；注意源盘固件模式（BIOS/UEFI）要与顾客机一致。
- 若原本是动态 VHDX/VMDK/qcow2，转换后为固定大小 raw；检查文件大小为 512 的整数倍：

```bash
ls -l win10-base.img
python - <<'PY'
b=open('win10-base.img','rb').read(2)
import os; s=os.path.getsize('win10-base.img')
print('size', s, 'mod512', s%512)
PY
# MBR 引导盘：510 字节后两字节应为 55aa；UEFI GPT 盘首扇区有 "EFI PART"
xxd -s 510 -l 2 win10-base.img
xxd -s 512 -l 8 win10-base.img
```

### 4.5 导入 disklessd

方式 A（推荐，直接放进母盘目录，不额外复制一份）：

```bash
cp win10-base.img y-server/disklessd/data/images/win10-base.img
# 若 data 目录配到了别处，放到 <data>/images/ 下
```

方式 B（用 HTTP API 导入；`source` 是**无盘服务器本机路径**，整文件复制，需要源与目标两份空间；同名已存在会被覆盖）：

```bash
# Linux/macOS
curl --noproxy '*' -X POST http://127.0.0.1:9105/api/images \
  -H "Content-Type: application/json" \
  -d '{"name":"win10-base","source":"/srv/images/win10-base.img"}'
```

```powershell
# Windows PowerShell
'{"name":"win10-base","source":"D:\\srv\\images\\win10-base.img"}' | Set-Content -Encoding ascii image.json
curl.exe --noproxy "*" -X POST http://127.0.0.1:9105/api/images `
  -H "Content-Type: application/json" --data-binary "@image.json"
```

验证列表：

```bash
curl --noproxy '*' http://127.0.0.1:9105/api/images
```

### 4.6 挂到机位并验证

1. `portal-ui` 分组 `disk_image` 填 `win10-base`（或 `disklessd.json` 的 `iscsi-image` 指定 `win10-base`，或 `POST /api/session` 请求体显式带 `image`）。
2. 先不接 PXE 真实启动，用 iSCSI 发起端验证母盘可读、会话可挂：
   - Linux：`iscsiadm -m discovery -t st -p <无盘机>:3260`，发起端 IQN 设为 `iqn.2024-01.netbar:<机位>`，登录目标 `iqn.2024-01.netbar:diskless`；`fdisk -l` 应看到分区。
   - Windows：「iSCSI 发起程序」→ 发现门户 `<无盘机>` → 连接目标 `iqn.2024-01.netbar:diskless`，磁盘管理里应看到分区（只读查看，勿在测试机写入）。
   - 或看日志 `[disklessd] iSCSI 会话已连接 machine=...` 与 `GET /api/sessions`。
3. 真实 PXE/iPXE 启动按 `DISKLESS-CONFIG.md` §6.2 执行；首次启动若蓝屏/找不到系统盘，按 §6 排查（多数是 BIOS/UEFI 不匹配、母盘缺 iSCSI 启动支持或系统驱动与磁盘控制器不兼容）。

### 4.7 更新母盘

1. 在虚拟机挂旧母盘/用新 ISO 装好新系统，导出 `win10-base-20261227.img` 这类新名称（不要覆盖正在用的 `win10-base.img`）。
2. 导入并先小范围测试机位（改测试分组或 `iscsi-image`），确认能启动/进桌面后再切换门店分组。
3. 旧母盘在无会话占用后，用 `DELETE /api/images/<旧名>` 删除；有会话时先处理会话。

## 5. 制作 Linux 母盘

- 现成原始镜像：选发行版官网提供的 raw 镜像（如 Fedora Cloud 的 `raw.xz`、OpenWrt 的 `*-combined.img.gz`、各类通用云镜像的 raw 版）。下载 `.xz` 用 `xz -d`、`.gz` 用 `gzip -d`，得到 raw 后可直接按 §4.5 导入；若是 qcow2/vmdk 先用 `qemu-img convert -f qcow2 -O raw ...`。
- 自己装：与 §4 相同，在虚拟机里装 Linux 到虚拟磁盘，关机后 `qemu-img convert` 导出 raw；若希望 iPXE iSCSI 直接启动，需要把 iSCSI/iBFT 支持编进 initramfs（各发行版不同），否则建议让顾客机本地启动系统后用 `c-diskless` 本机 iSCSI 虚拟盘挂数据盘（`DISKLESS-CONFIG.md` §6.3）。
- 脚本示例：`bash scripts/fetch-base-image.sh` 下载的 OpenWrt 原始镜像就是一个最小 Linux 母盘（约 120.5MB，BIOS/UEFI 可选），可用来先跑通导入/挂载/还原链路。

## 6. 校验与排查

上线前检查清单：

- `GET /api/images` 能看到母盘，`size` 与本地文件字节数一致且是 512 整数倍。
- raw 文件不是 ISO/VHDX/qcow2（例如文件头不是 `QFI`/`vhdxfile`/`# cloud-config` 等）。
- BIOS 母盘首扇区有 MBR `55aa`；UEFI 母盘使用 GPT + EFI 系统分区，且顾客机 PXE 用 UEFI 模式。
- 用机位 IQN 登录 iSCSI 目标后能看到分区与会话；`disklessd` 日志出现该机位挂载记录。
- 写入测试（在测试母盘/测试机位）：写少量数据 → 还原会话 → 差分块清零、数据回落母盘。

| 现象 | 可能原因 | 处理 |
|---|---|---|
| 导入后 PXE 启动提示无启动设备 | 母盘实际是空白盘/ISO/未完成安装，或母盘 BIOS/UEFI 与 PXE 模式不匹配 | 按 §4 重新导出可引导 raw；确认固件模式与 MBR/GPT 对应 |
| 启动到 Windows 徽标后蓝屏 `INACCESSIBLE_BOOT_DEVICE` / 0x7B | 母盘系统用虚拟机专用磁盘控制器驱动启动，或内核接管后连不上 iSCSI 盘 | 用通用 SATA/AHCI 控制器重新制作；确认网卡/固件支持 iBFT，或改用本机 iSCSI 虚拟盘方案 |
| 母盘只读测试正常，多台同时启动后每台数据串了/重复 SID | 未 Sysprep 泛化或误覆盖了正在使用的母盘 | 按 §4.3 泛化；更新母盘用新名称并切分组 |
| 导入报错 `no such file` / 找不到镜像 | API 的 `source` 是无盘服务器本机路径，不是 URL/本机浏览器路径 | 把文件放到无盘服务器本机可读路径，或直接复制到 `data/images/` |
| 磁盘空间不足或导入很慢 | API 导入是整文件复制，源与目标各占一份 | 直接复制到 `data/images/`；预先按 `母盘大小 + 并发差分` 预留 |
| 脚本下载很慢或校验失败 | 国际线路慢或镜像被篡改 | 用 `OPENWRT_BASE_URL` 指向可信镜像站重试；校验失败一定不要使用 |
| macOS 能当母盘吗 | 授权与引导均不支持 | 不能；macOS 只能作为运行 `disklessd`/`c-diskless` 的服务器/开发平台 |

## 7. 相关脚本与链接

- iPXE 固件下载：`bash scripts/fetch-ipxe.sh`（产物在 `y-server/disklessd/data/boot/`，详见 `DISKLESS-CONFIG.md` §6.2）。
- 母盘下载示例：`bash scripts/fetch-base-image.sh`（OpenWrt 官方 x86-64 镜像，内置官方 SHA-256 校验）。
- 官方来源：
  - OpenWrt 镜像目录：<https://downloads.openwrt.org/releases/24.10.0/targets/x86/64/>
  - iPXE 固件：<https://boot.ipxe.org/>
  - 微软评估中心（Windows 10/11 Enterprise 评估版 ISO）：<https://www.microsoft.com/evalcenter/>
