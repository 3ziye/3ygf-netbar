# 分端单元 / e2e 测试脚本

每个端都有自己的独立脚本组合。脚本**从不启动或停止服务**：只测试已在运行的服务（或执行进程内单元测试）。一键全链路测试脚本 `scripts/e2e.sh` 不受影响。

## 目录结构

```text
tests/
  common.sh                公共辅助函数（被 source，不直接执行）
  run-all.sh               依次运行全部端：先 unit，后 e2e
  <端名>/unit.sh           单个端的单元测试
  <端名>/e2e.sh            单个端的 HTTP e2e 检查
```

端名即 `tests/` 下的目录名（与程序目录名一致），与 [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) 对应：

`y-IDC`、`portal-ui`、`auth`、`cashierd`、`clientmgrd`、`plugind`、`resource-layer3d`、`disklessd`、`c-patcher`、`c-guardian`、`c-ui`、`cashier`、`cashier-ui`。

所有脚本都会向上层目录查找 `go.work` 来定位仓库根，因此在任意工作目录下都能运行；脚本内路径均相对仓库根。

## 运行单个端

```bash
bash tests/y-IDC/unit.sh
bash tests/y-IDC/e2e.sh

bash tests/portal-ui/unit.sh
bash tests/portal-ui/e2e.sh
```

或用 `run-all.sh` 的过滤参数：

```bash
ONLY=y-IDC bash tests/run-all.sh
```

`unit.sh` 在端的 Go 模块里执行 `go test ./...`；界面端还会对各自 renderer JavaScript 执行 `node --check`。

`resource-layer3d/e2e.sh` 除健康检查外，会在 IDC 可达时上传一个多分块测试游戏 zip，等待运行的 layer3d 同步完成并校验解压/`launch.json`/IDC 中继登记。

`e2e.sh` 先做前置检查，然后用 `check_http` 验证 `/health` 与 1-3 个关键 HTTP 接口。
`portal-ui/e2e.sh` 额外覆盖分组接口（`GET/POST /api/groups`、`/api/groups/games?query=`、
`/api/groups/machine?machine_id=A01`）、`GET /api/bootstrap?lang=zh-CN&machine_id=A01`
以及携带 `machine_id` 的 `POST /api/diskless/auth`；POST 使用随机分组名，避免 CI 重复运行时冲突。

`cashier/e2e.sh` 额外检查收银台页面标记、本地参数校验、呼叫处理状态持久化
（`POST /api/calls/{id}/ack`，之后恢复为 `pending`）以及 P1 代理（订单、会员流水、押金、
班次、日报）。这些代理位于 `cashierd` 上游链路之后：授权无效（403）时记为一个 `SKIP`
而不是失败；`scripts/e2e.sh` 会先签发授权再完整走一遍 P0/P1 收银流程
（结账减免/挂账/结算/退款、押金、交接班汇总、日报）。

`portal-ui`、`c-ui` 与 `cashier-ui` 是桌面界面端；它们的 e2e 只检查各自消费的后端接口
（分别为 `portal-ui`、`c-guardian` 与 `cashier`）。`auth` 是按功能划分的认证与扫码登录测试套件，
同样消费 `portal-ui` 的接口。

## 无盘虚拟机测试（可选，需要 QEMU）

`disklessd` 另提供 `tests/disklessd/vm-test.sh`，用 QEMU 虚拟机验证无盘启动链路（不属于 `run-all.sh`，因为需要安装 QEMU 且耗时更长）：

```bash
bash tests/disklessd/vm-test.sh --check          # 预检：QEMU / OVMF / Go / 母盘（就绪 0，缺项 2）
bash tests/disklessd/vm-test.sh                  # 探针模式：临时 disklessd + 512B 引导探针，双机位启动（QEMU 无 libiscsi 时自动 NBD 适配）
bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware bios --timeout 180   # 真实母盘启动
bash tests/disklessd/vm-test.sh --image openwrt-x86-64-efi --firmware uefi --timeout 90   # UEFI 母盘 + OVMF pflash
bash tests/disklessd/vm-test.sh --image win11-x64 --firmware uefi --disk-bus sata --memory 4096 --boot-seconds 40 --timeout 180   # Windows 母盘
```

- 默认生成最小引导探针镜像：QEMU 通过 `disklessd` 的 iSCSI target（`127.0.0.1:13270`）启动，校验 debugcon 标记、QEMU 退出码 33、机位会话自动挂载与秒级还原。
- `--transport auto|iscsi|nbd` 选择 QEMU 连接方式：`auto` 在 QEMU 无 iSCSI 块驱动（Windows 官方 QEMU 无 libiscsi）时自动改用内置 NBD 适配（`cmd/nbdproxy`），`iscsi` 强制直连，`nbd` 强制适配；`--firmware uefi` 需 OVMF CODE+VARS 模板（或 `OVMF_CODE`/`OVMF_VARS`）。
- Windows 母盘：`--disk-bus sata`（Windows 无 VirtIO 块驱动，用 ICH9 AHCI）、`--memory 4096`、`--boot-seconds 40`（Windows 无串口日志，按持续运行且无引导错误判定）；真实母盘 + `tcg` 时自动 `-cpu max`（Windows 11 需要 SSE4.2/POPCNT）。
- `--image <name>` 使用 `y-server/disklessd/data/images/<name>.img` 启动真实系统，按串口日志匹配启动特征并校验会话；测试结束只清理本次新产生的会话。原始下载镜像保留在 `data/images/originals/`（见 `DISKLESS-IMAGE.md`）。
- 未安装 QEMU 时记 `SKIP` 并退出 0；有 QEMU 时输出 `NB_RESULT name=disklessd/vm ...`。详细操作、完整 PXE 网络启动步骤与排查见 [docs/DISKLESS-VM-TEST.md](../docs/DISKLESS-VM-TEST.md)。

## 三层更新 P2P 全流程 e2e（独立临时栈，可选）

`tests/resource-layer3d/p2p-e2e.sh` 不依赖已运行的服务：它在隔离端口临时启动 IDC + 两个门店节点（`portal-ui` + `resource-layer3d`）+ `disklessd` + `c-diskless`，验证「扫雷 zip 上传 IDC → 节点 A 从 IDC 下载 → 节点 B 经 **IDC 中继** P2P → 两个 `portal-ui /api/overview` 展示 → 客户端虚拟盘映射」完整链路，退出自动清理临时进程与 `.run/p2p-e2e-*` 目录：

```bash
bash tests/resource-layer3d/p2p-e2e.sh
KEEP_P2P=1 bash tests/resource-layer3d/p2p-e2e.sh   # 调试时保留临时栈
```

详细说明与实测记录见 [docs/THREE-LAYER-P2P.md](../docs/THREE-LAYER-P2P.md)；性能基准（非功能测试）见 `bash benchmarks/p2p/p2p-bench.sh`（[benchmarks/p2p/README.md](../benchmarks/p2p/README.md)）。测试与基准使用的隔离端口（`196xx` / `197xx` / `136xx` / `132xx` 等）集中整理在 [docs/PORTS.md](../docs/PORTS.md)。

## CI 中全量运行

```bash
bash tests/run-all.sh
```

CI 可以解析每个脚本输出的机器可读 `NB_RESULT` 行，也可以只看退出码：

- 退出码 `0`：没有端失败（允许 SKIP）；
- 退出码 `1`：至少一个端失败。

`run-all.sh` 为每个端打印一行 `PASS` / `FAIL` / `SKIP`，最后输出 `TOTAL:` 汇总；
任何失败都会让整体退出码非零。

**服务不可达不会按成功处理。** 默认 `SKIP_UNREACHABLE=1`：端无法连接时，其 e2e 打印
明确的 `SKIP` 并按跳过计数。设为 `0` 可把不可达视为硬失败：

```bash
SKIP_UNREACHABLE=0 bash tests/run-all.sh
```

`run-all.sh` 会把该变量传递给每个子脚本。

## 环境变量 / 覆盖项

默认值如下（在脚本前 export 即可覆盖）：

| 变量 | 默认地址 | 端 |
| --- | --- | --- |
| `IDC_URL` | `http://127.0.0.1:19000` | y-IDC |
| `PORTAL_UI_URL` | `http://127.0.0.1:19001` | portal-ui / auth |
| `CASHIERD_URL` | `http://127.0.0.1:9101` | cashierd |
| `CLIENTMGRD_URL` | `http://127.0.0.1:9103` | clientmgrd |
| `PLUGIND_URL` | `http://127.0.0.1:9106` | plugind |
| `RESOURCE_LAYER3D_URL` | `http://127.0.0.1:19220` | resource-layer3d |
| `DISKLESSD_URL` | `http://127.0.0.1:9105` | disklessd |
| `C_PATCHER_URL` | `http://127.0.0.1:19210` | c-patcher |
| `C_GUARDIAN_URL` | `http://127.0.0.1:19100` | c-guardian / c-ui |
| `CASHIER_URL` | `http://127.0.0.1:19300` | cashier / cashier-ui |

示例：

```bash
IDC_URL=http://10.0.0.8:19000 bash tests/y-IDC/e2e.sh
```

其他开关：

- `SKIP_UNREACHABLE`（默认 `1`）——不可达端按 SKIP 还是 FAIL 处理。
- `HTTP_TIMEOUT`（默认 `10`）——每次 curl 请求的超时秒数。
- `HEALTH_WAIT`（默认 `5`）——`wait_health` 等待 `/health` 的秒数。
- `NETBAR_ENV_FILE`（默认 `<仓库根>/.env`）——可选的 `KEY=VALUE` 默认值文件；
  环境变量优先于文件。

仓库根的 `.env`（如存在）会被加载：支持 `#` 注释、空行、可选的 `export ` 前缀与
单/双引号值。环境变量始终优先于 `.env`，且 `.env` 只填充尚未设置的变量。

## common.sh 辅助 API

- `wait_health <url> [timeout]`——轮询 `<url>/health`（用 sleep 实现，不依赖 `timeout` 命令）。
- `check_http <method> <url> [expected_code] [json_body]`——通过返回 `0`、失败 `1`、跳过 `2`；
  `expected_code` 支持逗号列表（如 `200,201`）。
- `go_unit <module>`——在 `<仓库根>/<module>` 里执行 `go test ./...`。
- `nb_pass` / `nb_fail` / `nb_skip` / `nb_summary`——统一的输出与退出状态。

## 运行环境

`#!/usr/bin/env bash`；在 Windows Git Bash 上验证过。脚本只依赖 `bash`、`curl`
（启动时检查）与标准 coreutils；不使用 `timeout` 命令，也不需要 `jq` 或 `python`。
