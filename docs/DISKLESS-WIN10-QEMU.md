# 多实例启动 Windows 无盘母盘（QEMU 界面版脚本）

> 配套脚本：[`scripts/run-win10-qemu.sh`](../scripts/run-win10-qemu.sh)。母盘制作与 OOBE 自动化见 [`DISKLESS-WIN10-OOBE.md`](./DISKLESS-WIN10-OOBE.md) 与 [`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)；自动化 iSCSI 测试见 [`DISKLESS-VM-TEST.md`](./DISKLESS-VM-TEST.md)。

## 1. 用途

一条命令同时启动多台（默认 3 台）`win10-x64` 无盘母盘的 **QEMU 界面版（GTK 窗口）** 虚拟机，用于：

- 演示/验证已经完成 OOBE 的 Windows 母盘：每台开机无 OOBE 界面、自动登录 `netbar`、直接进入桌面；
- 模拟多机位并发：每台使用独立 qcow2 overlay（挂在只读母盘上，写入不落母盘）和独立 OVMF NVRAM 副本，互不干扰；
- 不依赖 `disklessd` 服务，适合本地快速确认母盘状态（真实无盘链路回归仍用 `tests/disklessd/vm-test.sh`）。

## 2. 前置条件

| 依赖 | 说明 |
|---|---|
| 母盘 | `y-server/disklessd/data/images/win10-x64.img`（UEFI/GPT，已完成 OOBE 自动登录；可用 `--image` 指定其他已做好的 UEFI 母盘，如 `ubuntu-24-04-desktop`，见 [`DISKLESS-UBUNTU-DESKTOP.md`](./DISKLESS-UBUNTU-DESKTOP.md) §5.1） |
| QEMU | `qemu-system-x86_64` 与 `qemu-img`（PATH 中或 Windows 默认安装目录 `C:\Program Files\qemu`；可用环境变量 `QEMU` 指定） |
| OVMF | `OVMF_CODE_4M.fd` + 配套 `OVMF_VARS_4M.fd`（脚本自动探测 `%LOCALAPPDATA%\netbar\ovmf\` 与系统 ovmf 路径，也可用 `OVMF_CODE` / `OVMF_VARS` 指定） |
| 图形界面 | 默认 `-display gtk`，需要宿主机桌面环境；无界面机器可用 `--display vnc` 等替代（同时改连 VNC） |
| 内存 | 每台默认 2 GB，3 台约 6 GB；建议同时注意宿主机剩余物理内存，按需调 `--memory` / `--count` |
| 加速器 | Windows 推荐开启 VirtualMachinePlatform/HypervisorPlatform 用 `whpx`（脚本 `--accel auto` 自动检测，没有则退回 `tcg`，TCG 下启动很慢） |

## 3. 快速开始

```bash
# 启动 3 台（默认：win10-x64 / 2048MB / 2vCPU / WHPX / gtk 界面 / monitor 27421-27423）
bash scripts/run-win10-qemu.sh

# 自定义：2 台、每台 4GB 内存
bash scripts/run-win10-qemu.sh --count 2 --memory 4096

# 其他母盘示例：3 台 Ubuntu 桌面（4GB 内存，脚本与输出前缀仍为 win10-N）
bash scripts/run-win10-qemu.sh --image ubuntu-24-04-desktop --count 3 --memory 4096 --smp 2

# 查看状态 / 停止全部并清理临时 overlay
bash scripts/run-win10-qemu.sh --status
bash scripts/run-win10-qemu.sh --stop
```

后台运行：脚本用 `nohup ... &` + `disown` 启动每台 QEMU，普通终端下进程常驻；在 IDE/Agent/CI 等按任务回收进程组的环境中需保持承载任务存活（如前台 `exec sleep`），否则任务结束时 QEMU 子进程会一起退出。

首次运行典型输出：

```text
QEMU:      /c/Program Files/qemu/qemu-system-x86_64.exe
qemu-img:  /c/Program Files/qemu/qemu-img.exe
OVMF:      C:/Users/jacky/AppData/Local/netbar/ovmf/OVMF_CODE_4M.fd + C:/Users/jacky/AppData/Local/netbar/ovmf/OVMF_VARS_4M.fd
加速器:    whpx   显示: gtk   内存: 2048MB   CPU: 2
工作目录：/tmp/nb-win10-qemu.cWcDPb
母盘：    /d/code/netbar/y-server/disklessd/data/images/win10-x64.img
启动 win10-1：PID=685  monitor=127.0.0.1:27421  日志=/tmp/nb-win10-qemu.cWcDPb/qemu-1.log
启动 win10-2：PID=699  monitor=127.0.0.1:27422  日志=/tmp/nb-win10-qemu.cWcDPb/qemu-2.log
启动 win10-3：PID=713  monitor=127.0.0.1:27423  日志=/tmp/nb-win10-qemu.cWcDPb/qemu-3.log

已启动 3 台 Windows 实例（窗口标题 win10-1 .. win10-3）。
```

实测（Windows 11 宿主机 + QEMU 11.2 + WHPX + 每台 2GB/2vCPU）：3 台并发启动约 **75 秒** 全部自动登录到 Windows 10 桌面（窗口标题 `win10-1`、`win10-2`、`win10-3`，桌面右下角显示 Enterprise Evaluation 水印）。

## 4. 参数与环境变量

| 参数 | 默认 | 说明 |
|---|---|---|
| `--image <name>` | `win10-x64` | 母盘名（读取 `y-server/disklessd/data/images/<name>.img`） |
| `--count <N>` | `3` | 同时启动的实例数 |
| `--memory <MB>` | `2048` | 每台内存（Win10 22H2 2GB 可进桌面；要更流畅可给 4096） |
| `--smp <N>` | `2` | 每台 vCPU 数 |
| `--accel <值>` | `auto` | `auto`/`whpx`/`tcg`/`kvm`；`auto` 在 Windows 检测到 whpx 就用 whpx，Linux 有 `/dev/kvm` 用 kvm，否则 tcg |
| `--display <值>` | `gtk` | QEMU 显示后端，值直接传给 `-display`（如 `gtk`、`sdl`、`vnc`） |
| `--monitor-base <port>` | `27421` | monitor TCP 基准端口，第 i 台使用 `base+i-1`（第 1 台 `27421`） |
| `--work-dir <dir>` | 自动 `mktemp` | 临时工作目录（overlay、VARS 副本、日志、pids） |
| `--status` | - | 显示上次启动的实例 PID 与存活状态 |
| `--stop` | - | 停止上次启动的全部实例并删除临时工作目录 |
| `-h`, `--help` | - | 帮助 |

环境变量：`QEMU`（qemu 可执行文件路径）、`OVMF_CODE`、`OVMF_VARS`、`NETBAR_IMAGES_DIR`（默认 `y-server/disklessd/data/images`）。

## 5. 运行时文件结构

脚本把状态写入 `${TMPDIR:-/tmp}/nb-win10-qemu.last`（指向本次工作目录），工作目录内：

```text
win10-1.qcow2 win10-2.qcow2 win10-3.qcow2   # 每台独立 overlay（backing = 母盘 raw，写入不落母盘）
vars-1.fd vars-2.fd vars-3.fd                # 每台独立 OVMF NVRAM 副本（互不共享）
qemu-1.log qemu-2.log qemu-3.log             # QEMU stderr/stdout（WHPX 的 MSR 告警无害）
pids                                         # 各台 QEMU PID
```

每台 QEMU 关键参数：`-machine pc -accel <accel> -m <memory> -smp <smp> -cpu max`、两段 pflash（OVMF CODE 只读 + VARS 副本）、`ich9-ahci + ide-hd`（Windows 内置 AHCI 驱动）、`qemu-xhci + usb-tablet`（鼠标绝对定位）、`-boot order=c`、`-display <display> -vga std`、`-monitor tcp:127.0.0.1:<port>,server=on,wait=off`。

## 6. 抓屏与调试

每台都开了 monitor TCP（第 1 台 `27421`，第 2 台 `27422`，第 3 台 `27423`），可用仓库自带辅助脚本 [`scripts/qemu-hmp.py`](../scripts/qemu-hmp.py)（仅 Python 标准库）操作：

```bash
# 抓屏并转 PNG（无需外部图片工具）
python scripts/qemu-hmp.py shot 27421 /tmp/vm1.png
python scripts/qemu-hmp.py shot 27422 /tmp/vm2.png

# 发送按键 / 逐字符键入（大写和符号自动映射；--enter 末尾补回车）
python scripts/qemu-hmp.py key 27421 shift-f10,ret
python scripts/qemu-hmp.py type 27421 "cmd" --enter

# 查看状态或发送任意 HMP 命令
python scripts/qemu-hmp.py raw 27421 info status
python scripts/qemu-hmp.py raw 27421 system_powerdown

# 连发同一按键（UEFI 光驱「Press any key to boot from CD...」引导窗口）
python scripts/qemu-hmp.py spam 27421 25 --key spc

# 相对鼠标点击（默认 -usb-tablet 绝对指针；如需相对指针设备用 --scale 校准）
python scripts/qemu-hmp.py click 27421 640 400 --scale 2.1
```

也可直接看三个 GTK 窗口；关闭某个窗口即关闭该台（`--status` 会显示已退出），`--stop` 会停止全部并清理工作目录（残留的 overlay 一并删除）。抓屏与发键的用法同样适用于 `DISKLESS-WIN10-OOBE.md` 的 WinPE/OOBE 阶段。

## 7. 排错

| 现象 | 处理 |
|---|---|
| 脚本提示找不到母盘 / OVMF / qemu | 确认 `win10-x64.img` 已按 `DISKLESS-WIN10-OOBE.md` 制作；Windows 把 OVMF 放到 `%LOCALAPPDATA%\netbar\ovmf\` 或设置 `OVMF_CODE`/`OVMF_VARS`；QEMU 安装后重开终端 |
| 窗口出现但极慢 / 黑屏很久 | 大概率走的是 `tcg`：检查是否启用 WHPX（`--accel whpx`），`--status`/日志开头会打印实际加速器；3 台并发下 TCG 会非常慢 |
| 启动即退出 | 看/打印 `qemu-i.log` 末尾；常见原因是端口被占用（换 `--monitor-base`）或内存不足 |
| 显示器/远程桌面里看不到窗口 | GTK 需要可交互桌面；尝试直接本机登录的桌面会话，或改 `--display sdl` / `--display vnc` |
| 宿主机内存吃紧 | 减少 `--count` 或 `--memory`（2GB 可进桌面；3 台 4096MB 需约 12GB 可用内存） |
| 关闭后想保持母盘干净 | overlay 已在 `/tmp/nb-win10-qemu.*` 中，母盘始终只读；`--stop` 会删除临时目录 |

## 8. 与无盘自动测试的分工

| 场景 | 工具 |
|---|---|
| 自动回归 disklessd（iSCSI/会话/还原/探针） | `tests/disklessd/vm-test.sh`（`-display none`，见 `DISKLESS-VM-TEST.md`） |
| 手动看 Windows 母盘桌面 / 多机位并发演示 | `scripts/run-win10-qemu.sh`（本文档） |
| 母盘首次制作与 OOBE 自动化 | `scripts/build-windows-image.ps1`（`-Unattend`）或 `DISKLESS-WIN10-OOBE.md` 的 WinPE 离线注入流程 |
