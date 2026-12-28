# 基准测试（benchmarks）

本目录存放可复现的性能基准脚本与实测结果，与 `tests/`（功能/端到端测试）分开。每个基准只依赖仓库内源码与临时数据目录，退出自动清理，不修改运行中的本机默认服务。

| 基准 | 目录 | 说明 |
| --- | --- | --- |
| 无盘虚拟机加速（QEMU TCG vs WHPX） | [`disklessd/`](disklessd/README.md) | 同一 Ubuntu 母盘、相同参数分别以 `tcg` / `whpx` 启动到 `login:`，对比耗时与宿主 CPU |
| 三层更新 P2P 分发（IDC / IDC 中继 / 直连对端） | [`p2p/`](p2p/README.md) | 隔离端口启动 IDC + 3 个 `resource-layer3d` 节点，测量 16MB / 64MB 游戏整包三种分块来源的端到端同步耗时与吞吐 |

```bash
bash benchmarks/disklessd/vm-accel.sh
bash benchmarks/p2p/p2p-bench.sh
```

三层更新链路与中继协议见 [`docs/THREE-LAYER-P2P.md`](../docs/THREE-LAYER-P2P.md)，无盘虚拟机测试见 [`docs/DISKLESS-VM-TEST.md`](../docs/DISKLESS-VM-TEST.md)，端口总览见 [`docs/PORTS.md`](../docs/PORTS.md)。
