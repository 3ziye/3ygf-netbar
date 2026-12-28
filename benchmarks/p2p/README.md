# 三层更新 P2P 基准（IDC / IDC 中继 / 直连对端）

本目录存放可复现的三层更新分发性能基准，与 `tests/`（功能/e2e 测试）分开。整体链路与协议见 [`docs/THREE-LAYER-P2P.md`](../../docs/THREE-LAYER-P2P.md)。

## 运行

```bash
bash benchmarks/p2p/p2p-bench.sh
# 调整包大小（MB，默认 "16 64"）与端口
BENCH_SIZES_MB="64" bash benchmarks/p2p/p2p-bench.sh
KEEP_BENCH=1 bash benchmarks/p2p/p2p-bench.sh      # 保留临时进程与 .run/p2p-bench-* 便于排查
```

可用环境变量：`BENCH_SIZES_MB`、`BENCH_IDC_PORT`（`19700`）、`BENCH_L3A_PORT` / `BENCH_L3B_PORT` / `BENCH_L3C_PORT`（`19720` / `19721` / `19722`）。

脚本在同一台机器上用隔离端口与独立数据目录临时启动临时 `y-IDC` 与三个 `resource-layer3d` 节点（构建产物为临时 `benchidc.exe` / `benchl3a..c.exe`，退出自动清理），对每个包大小：

1. 生成不可压缩的随机负载 zip（`bench.exe` + `bench.json` + `payload.bin`，`ZIP_STORED`）并上传到 IDC；
2. 节点 A：直接从 IDC HTTP Range 下载全部分块（`source=idc`，`downloads_from.idc=chunks`）；
3. 节点 B：`peers` 为空，全部分块经 IDC 中继 P2P（`source=relay`，`downloads_from.relay=chunks`，并核对 IDC `relayed_total` 增量）；
4. 节点 C：`peers` 指向节点 A，直连对端取块（`source=peer`，`downloads_from.peer=chunks`）；
5. 每个包大小结束后删除资源，避免影响下一轮。

每个场景输出一行 `BENCH_RESULT`（`mode` / `size_mb` / `chunks` / `wall_s` / `mbps` / `source` / `downloads_from` / `ok`），脚本退出码由 `FAIL` 计数决定。

### 测量口径与限制

- 计时从**启动节点进程**到 `/health` 中该包 `status=done` 且 `percent=100`，包含登录 IDC、拉取 manifest、分块下载、整包 SHA-256 校验、解压与写 `launch.json`；不包含 `poll` 轮询等待（节点启动时立即执行首次 `PollOnce`，配置 `poll=1` / `report=1`）。
- 分块大小由 IDC manifest 固定为 4MB（`/api/game-packages/config` 的 `chunk_size`），`downloads_from` 计数应与分块数一致。
- 测试数据都在本机回环网络，数值主要反映协议/序列化/校验与解压开销，不代表跨机真实带宽。
- 三种模式按 `idc → relay → peer` 顺序执行，后两种模式受益于已缓存的上传文件与系统页缓存；小包还受进程启动/登录固定开销影响，多次运行会有波动。需要对比跨机/跨网络性能时请在不同机器上分别部署 IDC 与节点后重复运行相同思路的测试。

## 实测结果（2026-12-28，Windows 11 + Git Bash，包大小 16MB / 64MB，本机回环）

| 包大小 | 分块数 | 模式 | 来源 `source` | `downloads_from` | 端到端耗时 `wall_s` | 吞吐 | 校验 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 16MB（16,776,552 B，上传 0.356 s） | 4 | 节点 A：IDC 直连 | `idc` | `{"idc":4}` | 1.150 s | 13.9 MB/s | ok=1 |
| 16MB | 4 | 节点 B：经 IDC 中继 P2P | `relay` | `{"relay":4}` | 1.140 s | 14.0 MB/s | ok=1（中继代理 4 块） |
| 16MB | 4 | 节点 C：直连对端 A | `peer` | `{"peer":4}` | 1.098 s | 14.6 MB/s | ok=1 |
| 64MB（67,108,200 B，上传 0.763 s） | 16 | 节点 A：IDC 直连 | `idc` | `{"idc":16}` | 2.395 s | 26.7 MB/s | ok=1 |
| 64MB | 16 | 节点 B：经 IDC 中继 P2P | `relay` | `{"relay":16}` | 1.520 s | 42.1 MB/s | ok=1（中继代理 16 块） |
| 64MB | 16 | 节点 C：直连对端 A | `peer` | `{"peer":16}` | 1.619 s | 39.5 MB/s | ok=1 |

- `FAIL=0`：三种来源均完成整包同步、校验通过，`source` 与 `downloads_from` 和预期一致，IDC 中继目录正确登记 `layer3-01` 持有整包。
- 64MB 时 `relay` / `peer` 耗时低于 `idc`，一部分原因是节点 A 首轮读取时 IDC 文件尚未进入系统页缓存，且中继/对端只是本机回环代理；64MB 实际传输时间已占主导（16 分块 × 4MB），16MB 则接近进程启动与登录的固定开销（约 1.1 s）。
- 基准不修改仓库内任何运行时数据：临时目录位于 `.run/p2p-bench-<pid>/`，退出自动删除（`KEEP_BENCH=1` 可保留）。
