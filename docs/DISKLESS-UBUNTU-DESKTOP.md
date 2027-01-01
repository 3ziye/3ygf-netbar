# 实战：Ubuntu Desktop 24.04 无盘母盘制作（autoinstall 自动安装）

> 背景：[`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md) §3 的 `fetch-base-image.sh --source ubuntu2404` 下载的是 **Ubuntu 24.04 Server 云镜像**（`noble-server-cloudimg-amd64.img`，无桌面、无密码、需 cloud-init seed），只适合做 Linux 基础母盘。门店顾客机需要的是**开机直进图形桌面**的完整 Ubuntu Desktop。
>
> 本文记录一次已实测成功的做法：下载官方 Ubuntu Desktop ISO，用 QEMU 界面版 + Casper/Subiquity 的 **autoinstall**（NoCloud seed 由宿主 HTTP 服务提供）无人值守安装到 32 GiB 虚拟磁盘，安装完成后自动关机，导出 raw 作为无盘母盘 `ubuntu-24-04-desktop.img`，并配置 GDM 自动登录 `netbar`。
>
> 关联文档：[`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)（母盘制作总流程）、[`DISKLESS-WIN10-OOBE.md`](./DISKLESS-WIN10-OOBE.md)（同类思路的 Windows 版）、[`DISKLESS-VM-TEST.md`](./DISKLESS-VM-TEST.md)（QEMU/OVMF/WHPX 环境说明）。

## 1. 实测环境

| 项 | 值 |
|---|---|
| 宿主 | Windows 11，QEMU 11.2.0（`C:\Program Files\qemu`，含 `qemu-img` / `qemu-system-x86_64`），7-Zip（解 ISO 里的内核/initrd） |
| 加速器 | `-accel whpx`（仅有无害 `WHPX: Failed to set register 00002095` 告警） |
| 固件 | OVMF：`C:\Users\<user>\AppData\Local\netbar\ovmf\OVMF_CODE_4M.fd`（只读）+ 复制一份 `OVMF_VARS_4M.fd` 作可变 NVRAM |
| ISO | `y-server/disklessd/data/images/originals/ubuntu-24.04.5.1-desktop-amd64.iso`（6,250,332,160 字节，`SHA256 4da4a0c9035da8e68a59a838674f403f0a54472c78a83b4fb7f78d03588f85a7`） |
| 工作盘 | `disk.qcow2`（`qemu-img create -f qcow2 disk.qcow2 32G`） |
| 安装方式 | ISO 内核 `casper/vmlinuz` + `casper/initrd` 直接引导，附加 `autoinstall ds=nocloud-net;s=http://10.0.2.2:3003/`；ISO 作为 CD-ROM 挂在 SATA 上供安装器读取 squashfs |
| 内存/CPU | `-m 4096 -smp 2 -cpu max`（母盘安装全程约 40 分钟，全桌面 squashfs 解包很吃 CPU） |
| 显示 | `-display gtk -vga std`（界面版，可直接观察安装进度）+ `-monitor tcp:127.0.0.1:27430,server=on,wait=off` |
| 串口日志 | `-serial file:serial.log`（自动安装期间确认启动；安装后的镜像 GRUB 也带 `console=ttyS0`） |

## 2. 下载 ISO 并校验

```bash
cd y-server/disklessd/data/images/originals
# 清华镜像；curl -C - 支持断点重试（首次 schannel 可能在 2% 左右被对端关闭，重试即可续传）
for i in 1 2 3 4 5; do
  curl -C - -L --retry 5 -o ubuntu-24.04.5.1-desktop-amd64.iso \
    https://mirrors.tuna.tsinghua.edu.cn/ubuntu-releases/24.04.5.1/ubuntu-24.04.5.1-desktop-amd64.iso && break
done
sha256sum ubuntu-24.04.5.1-desktop-amd64.iso
# 4da4a0c9035da8e68a59a838674f403f0a54472c78a83b4fb7f78d03588f85a7
```

官方校验值来自 `https://releases.ubuntu.com/24.04.5.1/SHA256SUMS`，已另存为 `originals/SHA256SUMS.ubuntu-desktop-24.04.5.1`。

## 3. 准备 autoinstall seed 与内核文件

工作目录（示例：`%TEMP%/nb-ubuntu-desktop/`）下建立 `seed/user-data`、`seed/meta-data`，并用 7-Zip 从 ISO 解出 `casper/vmlinuz`、`casper/initrd`、`casper/install-sources.yaml`（只看默认变体，不必解出整个 squashfs）：

```bash
mkdir -p seed casper
printf '#cloud-config\n' > seed/meta-data
7z e -o/tmp/extract ../originals/ubuntu-24.04.5.1-desktop-amd64.iso \
  casper/vmlinuz casper/initrd casper/install-sources.yaml boot/grub/grub.cfg
cp /tmp/extract/{vmlinuz,initrd} casper/
```

`seed/user-data`（完整可用版本，密码哈希用 `openssl passwd -6 netbar` 生成）：

```yaml
#cloud-config
autoinstall:
  version: 1
  locale: en_US.UTF-8
  keyboard:
    layout: us
  timezone: Asia/Shanghai
  identity:
    hostname: netbar-pc
    username: netbar
    password: '$6$netbar$9iZQMo8Xc0ac0Fsng2b7pRbohVHEX1dcXVJUdVD3hr7IME8Drlus764FTPKDmkMeQiAGMmWDPva0CnBvFjdGU/'
  ssh:
    install-server: false
    allow-pw: true
  network:
    network:
      version: 2
      ethernets:
        eth-all:
          match:
            name: "e*"
          dhcp4: true
  storage:
    layout:
      name: direct
  updates: security
  shutdown: poweroff
  late-commands:
    - |
      mkdir -p /target/etc/gdm3
      printf '[daemon]\nAutomaticLoginEnable=true\nAutomaticLogin=netbar\n' > /target/etc/gdm3/custom.conf
    - |
      sed -i 's/^GRUB_CMDLINE_LINUX_DEFAULT=.*/GRUB_CMDLINE_LINUX_DEFAULT="quiet splash console=ttyS0,115200n8"/' /target/etc/default/grub
      sed -i 's/^#*GRUB_TIMEOUT=.*/GRUB_TIMEOUT=0/' /target/etc/default/grub
      sed -i 's/^#*GRUB_TIMEOUT_STYLE=.*/GRUB_TIMEOUT_STYLE=hidden/' /target/etc/default/grub
      printf '\nGRUB_TERMINAL="console serial"\nGRUB_SERIAL_COMMAND="serial --speed=115200 --unit=0 --word=8 --parity=no --stop=1"\n' >> /target/etc/default/grub
    - curtin in-target --target=/target -- grub-install --target=x86_64-efi --efi-directory=/boot/efi --bootloader-id=ubuntu --removable || true
    - curtin in-target --target=/target -- update-grub
    - curtin in-target --target=/target -- install -d -o netbar -g netbar /home/netbar/.config
    - curtin in-target --target=/target -- install -o netbar -g netbar -m 644 /dev/null /home/netbar/.config/gnome-initial-setup-done
```

要点：

- `storage.layout: direct` = 自动选整盘、单分区 ext4 + EFI 系统分区（安装器在 32 GiB 盘上自动分区，不用手写 `storage.config`）。
- `updates: security` 只装安全更新，避免全量更新拖慢安装。
- `shutdown: poweroff`：安装结束后客户机自动关机，QEMU 进程随之退出，可据此判断安装完成。
- `late-commands` 里 GDM 自动登录写成 `[daemon] AutomaticLoginEnable=true / AutomaticLogin=netbar`；GRUB 加 `console=ttyS0` 仅为了后续在 QEMU 中通过串口文件确认启动（无串口也能正常进桌面）；`grub-install --removable` 把引导装到 `/boot/efi/EFI/BOOT/BOOTX64.EFI`，不依赖 NVRAM 启动项，适合无盘/换主板场景（`|| true` 避免重复安装时非致命失败中断自动安装）；最后两条在 `netbar` 的 `~/.config/` 预置空的 `gnome-initial-setup-done`，使首次登录不再弹出「Welcome to Ubuntu」向导。

启动宿主 HTTP 服务（QEMU 用户网络下客户机经 `10.0.2.2` 访问宿主）：`python -m http.server 3003 --bind 127.0.0.1 --directory seed`，确认访问 `/user-data` 返回 200。

## 4. 启动 QEMU 自动安装

```bash
cd "$TEMP/nb-ubuntu-desktop"
qemu-img create -f qcow2 disk.qcow2 32G
cp "$LOCALAPPDATA/netbar/ovmf/OVMF_VARS_4M.fd" vars.fd
"/c/Program Files/qemu/qemu-system-x86_64.exe" -name ubuntu-desktop-install \
  -machine pc -accel whpx -m 4096 -smp 2 -cpu max \
  -drive if=pflash,unit=0,format=raw,readonly=on,file=C:/Users/<user>/AppData/Local/netbar/ovmf/OVMF_CODE_4M.fd \
  -drive if=pflash,unit=1,format=raw,file=C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/vars.fd \
  -kernel C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/casper/vmlinuz \
  -initrd C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/casper/initrd \
  -append "quiet splash console=ttyS0,115200n8 autoinstall ds=nocloud-net;s=http://10.0.2.2:3003/" \
  -drive file=C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/disk.qcow2,format=qcow2,if=none,id=vmdisk \
  -device virtio-blk-pci,drive=vmdisk \
  -drive file=D:/code/netbar/y-server/disklessd/data/images/originals/ubuntu-24.04.5.1-desktop-amd64.iso,media=cdrom,readonly=on,if=none,id=cd \
  -device ich9-ahci,id=sata -device ide-cd,drive=cd,bus=sata.1 \
  -nic user,model=e1000 -display gtk -vga std \
  -serial file:serial.log -monitor tcp:127.0.0.1:27430,server=on,wait=off > qemu-install.log 2>&1
```

实测时间线与现象（WHPX 2 vCPU）：

| 阶段 | 现象 |
|---|---|
| 0–1 分钟 | 内核与 Casper 引导，`serial.log` 出现 systemd 启动日志；cloud-init 从 `10.0.2.2:3003` 拉取 `meta-data` / `user-data` |
| ~1.5 分钟 | 进入 live 桌面会话，出现 Ubuntu Desktop 安装器（`ubuntu-desktop-bootstrap`）的幻灯片窗口「Fast, free and full of new features」，进度条显示 `Copying files...`；此时 `disk.qcow2` 只有 197 KB，**不要误判为没触发 autoinstall**——它在解 squashfs 前不会写盘 |
| 2–30 分钟 | `Copying files...` 进度条缓慢推进，`disk.qcow2` 涨到 4–8 GiB；WHPX 下解压整个桌面 squashfs 是 CPU 瓶颈（QEMU 进程 CPU 时间持续增长即正常） |
| ~30 分钟 | 安装完成，自动执行 late-commands，随后关机：`serial.log` 末尾出现 `reboot: Power down`，QEMU 退出 |
| 产物 | `disk.qcow2` 虚拟大小 32 GiB，占用约 7.9 GiB |

可用 [`scripts/qemu-hmp.py`](../scripts/qemu-hmp.py) 监控进度：

```bash
python scripts/qemu-hmp.py shot 27430 "$TEMP/nb-ubuntu-desktop/shot.png"   # 抓屏看进度条
tail -n 5 "$TEMP/nb-ubuntu-desktop/serial.log"                            # 看是否已经 Power down
```

## 5. 导出 raw 母盘并验证启动

安装结束（QEMU 已退出）后导出：

```bash
qemu-img convert -p -O raw disk.qcow2 \
  y-server/disklessd/data/images/ubuntu-24-04-desktop.img
qemu-img info y-server/disklessd/data/images/ubuntu-24-04-desktop.img
# virtual size: 32 GiB（raw 稀疏文件，NTFS 实际占用约 7.9 GiB）
```

验证（用 qcow2 overlay 保护母盘，全新启动应**无登录界面、自动登录 `netbar` 直达桌面**）：

```bash
qemu-img create -f qcow2 -F raw -b <绝对路径>/ubuntu-24-04-desktop.img verify/overlay.qcow2
cp "$LOCALAPPDATA/netbar/ovmf/OVMF_VARS_4M.fd" verify/vars.fd
"/c/Program Files/qemu/qemu-system-x86_64.exe" -name ubuntu-desktop-verify \
  -machine pc -accel whpx -m 4096 -smp 2 -cpu max \
  -drive if=pflash,unit=0,format=raw,readonly=on,file=C:/Users/<user>/AppData/Local/netbar/ovmf/OVMF_CODE_4M.fd \
  -drive if=pflash,unit=1,format=raw,file=C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/verify/vars.fd \
  -drive file=C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/verify/overlay.qcow2,format=qcow2,if=none,id=vmdisk \
  -device virtio-blk-pci,drive=vmdisk \
  -device ich9-ahci,id=sata -nic user,model=e1000 \
  -display gtk -vga std \
  -serial file:C:/Users/<user>/AppData/Local/Temp/nb-ubuntu-desktop/verify/serial.log \
  -monitor tcp:127.0.0.1:27431,server=on,wait=off
```

实测：`-display gtk` 窗口 45 秒左右看到 GNOME 顶栏与暗色背景（GDM 已按 `AutomaticLogin=netbar` 自动登录），约 65 秒完整桌面加载完成：左侧 Dock（Firefox / 文件 / 软件 / 帮助 / 安装器 / 记事本 / 回收站）、右侧 Home 目录，**无任何欢迎向导弹窗**（已预置 `~/.config/gnome-initial-setup-done`，见下）。

> 首次登录会弹出「Welcome to Ubuntu 24.04.5 LTS!」向导（`gnome-initial-setup`，由 `/usr/lib/systemd/user/gnome-initial-setup-first-login.service` 触发，条件为 `ConditionPathExists=!%E/gnome-initial-setup-done`；`/etc/xdg/autostart/gnome-initial-setup-first-login.desktop` 也带 `AutostartCondition=unless-exists gnome-initial-setup-done`）。成品母盘通过在用户配置目录预置空的 `~/.config/gnome-initial-setup-done`（属主 `netbar:netbar`）跳过该向导；对应的 `late-commands` 已写入 §3 的 `user-data`。若已装好的镜像需要补做：在客户机里以 `netbar` 登录后执行 `touch ~/.config/gnome-initial-setup-done` 并关机回写即可（本次即用 qcow2 overlay + 串口 TCP 登录终端执行 `touch ~/.config/gnome-initial-setup-done` → 关机 → `qemu-img commit` 增量提交母盘；实测全新 overlay 启动无向导直达桌面）。

### 5.1 多实例并发启动（3 台 Ubuntu 桌面）

复用多实例脚本 `scripts/run-win10-qemu.sh`（按 `--image` 读取 `y-server/disklessd/data/images/<name>.img`，每台独立 qcow2 overlay、OVMF VARS 副本与 monitor 端口）：

```bash
# 一次启动 3 台 Ubuntu 桌面 QEMU 界面版实例（每台 4GB 内存 / 2 vCPU，monitor 27421-27423）
bash scripts/run-win10-qemu.sh --image ubuntu-24-04-desktop --count 3 --memory 4096 --smp 2

# 查看状态 / 停止并清理临时 overlay 与工作目录
bash scripts/run-win10-qemu.sh --status
bash scripts/run-win10-qemu.sh --stop
```

实测（WHPX + `-display gtk`）：3 台并发约 65 秒内自动登录 `netbar` 直达桌面；窗口标题与输出前缀仍沿用脚本固定的 `win10-1..3`，不影响 Ubuntu 母盘。参数含义、抓屏与排错见 [`DISKLESS-WIN10-QEMU.md`](./DISKLESS-WIN10-QEMU.md)。

后台运行注意：脚本启动每台 QEMU 时使用 `nohup ... &` 并 `disown`，在普通本机终端/脚本中进程会常驻至关闭窗口或 `--stop`；但在 IDE、Agent 或 CI 等**按任务回收进程组**的环境中，需要让承载命令的任务保持存活（例如前台 `exec sleep` 或把脚本作为前台进程运行），否则任务结束时 QEMU 子进程会随之退出（`--status` 显示「已退出」）。工作目录与状态文件位于 `/tmp/nb-win10-qemu.*` 与 `/tmp/nb-win10-qemu.last`，可用 `--stop` 清理或保留现场。

## 6. 成品母盘信息

| 项 | 值 |
|---|---|
| 母盘 | `y-server/disklessd/data/images/ubuntu-24-04-desktop.img`（32 GiB raw 稀疏，实际占用约 7.9 GiB） |
| 来源 | `originals/ubuntu-24.04.5.1-desktop-amd64.iso`（`SHA256 4da4a0c9…85a7`）+ 上节 autoinstall |
| 分区/固件 | GPT（UEFI）：EFI 系统分区 + ext4 根分区；`/boot/efi/EFI/BOOT/BOOTX64.EFI`（`grub-install --removable`） |
| 系统 | Ubuntu 24.04.5 LTS Desktop（en_US、us 键盘、Asia/Shanghai、主机名 `netbar-pc`） |
| 登录 | 用户 `netbar` / 密码 `netbar`（管理员），GDM 自动登录（`/etc/gdm3/custom.conf`）；已预置 `~/.config/gnome-initial-setup-done` 跳过首次登录欢迎向导；未安装 openssh-server |
| 网络 | 安装时按 `e*` 网卡 DHCP；镜像内使用 NetworkManager，换机后自动对 `e*` 网卡 DHCP |
| 引导 | GRUB 隐藏菜单（`GRUB_TIMEOUT=0`/`hidden`），内核参数含 `console=ttyS0,115200n8`，串口可看启动日志 |
| 验证 | 全新 overlay + OVMF(UEFI) + WHPX + virtio-blk 启动 PASS：无登录提示，自动进入桌面，截屏确认如上 |

注意事项：

- 母盘名不能含 `.`，所以命名为 `ubuntu-24-04-desktop`（区别于云镜像 `ubuntu-24-04`）。
- 与云镜像一样，是否可直接 iPXE/iSCSI 引导取决于 initramfs 的 iBFT/iSCSI 支持（见 `DISKLESS-IMAGE.md` §2）；作为本地数据盘/虚拟机启动已验证。
- 磁盘写入量：安装过程对工作盘写入约 8 GiB 数据，临时工作盘 `disk.qcow2` 只需保留到导出 raw 完成，随后可删除。
- 如需重装（例如修改 seed 后），删除 `disk.qcow2` 重建即可，seed 与内核文件可复用。
