# 无盘虚拟机加速基准（disklessd / QEMU）

本目录存放可复现的无盘启动性能基准，与 `tests/`（功能测试）分开。

## 运行

```bash
bash benchmarks/disklessd/vm-accel.sh
```

脚本用 `tests/disklessd/vm-test.sh` 对同一 `ubuntu-24-04.img` 母盘、相同参数（OVMF + virtio-blk + 2 vCPU + 2048MB + `-cpu max`，串口匹配 `login:`）分别以 `tcg`、`whpx` 启动，输出 `BENCH_RESULT accel=... wall_s=... rc=...`。
可用环境变量覆盖：`BENCH_IMAGE`、`BENCH_MEMORY`、`BENCH_TIMEOUT`、`BENCH_ACCELS`。

## 实测结果（Windows 11 + QEMU 11.2.0，2026-12-28）

纯启动计时（正式 `disklessd` 服务 + `VM-UBUNTU-GUI` 会话，OVMF + virtio-blk + 2 vCPU + 2048MB，终点为串口出现 `login:`）：

| 加速器 | 到 `login:` 耗时 | 期间 QEMU 宿主 CPU 时间 |
|---|---|---|
| `-accel tcg -cpu max` | 55.4 s | 95.0 s |
| `-accel whpx -cpu max` | 16.8 s | 18.0 s |

WHPX 启动快约 3.3 倍，宿主 CPU 消耗减少约 5.3 倍。

`vm-test.sh` 全流程（含 Go 构建、临时 disklessd 与会话还原）：

| 场景 | 耗时 | 结果 |
|---|---|---|
| Ubuntu `--accel tcg` | 222 s | `PASS=6 FAIL=0` |
| Ubuntu `--accel whpx` | 145 s | `PASS=6 FAIL=0` |
| Win10 `--accel whpx --disk-bus sata --memory 4096 --boot-seconds 40` | 97 s | `PASS=6 FAIL=0` |

## 开启 WHPX

管理员 PowerShell 执行后重启宿主机：

```powershell
Enable-WindowsOptionalFeature -Online -FeatureName VirtualMachinePlatform -All
Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All
```

探测：`printf 'quit\n' | qemu-system-x86_64 -accel whpx -machine pc -display none -S -monitor stdio`（能进 monitor 即可用；`WHPX: Failed to set register 00002095` 是可忽略警告）。Windows 顾客机建议 `-accel whpx -cpu host`，Linux 有 KVM 时优先 `-accel kvm`。

更多说明见 [`docs/DISKLESS-VM-TEST.md`](../../docs/DISKLESS-VM-TEST.md) §4.3。
