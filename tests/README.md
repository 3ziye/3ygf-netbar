# 分端单元 / e2e 测试脚本

每个端都有自己的独立脚本组合。脚本**从不启动或停止服务**：只测试已在运行的服务（或执行进程内单元测试）。原有的一键链路脚本 `scripts/e2e.sh` 不受影响。

## 目录结构

```
tests/
  common.sh                公共辅助函数（被 source，不直接执行）
  run-all.sh               依次运行全部端：先 unit，后 e2e
  <端名>/unit.sh           单个端的单元测试
  <端名>/e2e.sh            单个端的 HTTP e2e 检查
```

端名即 `tests/` 下的目录名（与 Go 模块目录名一致）：`3zy-IDC`、`portal`、`auth`、
`y-server-cashier`、`y-server-clientmgr`、`y-server-diskless`、`y-server-resource-layer3`、
`y-client-netbar-user-patcher`、`y-client-netbar-user-guardian`、`y-client-cashier`、
`portal-ui`、`y-client-netbar-user-ui`。

所有脚本都会向上层目录查找 `go.work` 来定位仓库根，因此在任意工作目录下都能运行；
脚本内路径均相对仓库根。

## 运行单个端

```bash
bash tests/3zy-IDC/unit.sh
bash tests/3zy-IDC/e2e.sh

bash tests/portal/unit.sh
bash tests/portal/e2e.sh
```

或用 `run-all.sh` 的过滤参数：

```bash
ONLY=3zy-IDC bash tests/run-all.sh
```

`unit.sh` 在端的 Go 模块里执行 `go test ./...`。两个 Electron 端没有 Go 模块：
它们的 `unit.sh` 改为对渲染层（及 main / preload）JavaScript 执行 `node --check`。

`e2e.sh` 先做前置检查，然后用 `check_http` 验证 `/health` 与 1-3 个关键 HTTP 接口。
`portal/e2e.sh` 额外覆盖分组接口（`GET/POST /api/groups`、`/api/groups/games?query=`、
`/api/groups/machine?machine_id=A01`）、`GET /api/bootstrap?lang=zh-CN&machine_id=A01`
以及携带 `machine_id` 的 `POST /api/diskless/auth`；POST 使用随机分组名，避免 CI 重复运行时冲突。

`y-client-cashier/e2e.sh` 额外检查收银台页面标记、本地参数校验、呼叫处理状态持久化
（`POST /api/calls/{id}/ack`，之后恢复为 `pending`）以及 P1 代理（订单、会员流水、押金、
班次、日报）。这些代理位于 portal 的门店授权门禁之后：授权无效（403）时记为一个 `SKIP`
而不是失败；`scripts/e2e.sh` 会先签发授权再完整走一遍 P0/P1 收银流程
（结账减免/挂账/结算/退款、押金、交接班汇总、日报）。

`portal-ui` 与 `y-client-netbar-user-ui` 是没有独立 HTTP 端口的 Electron 应用；
它们的 e2e 只检查各自消费的后端接口（分别为 `portal` 与 `guardian`）。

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
| `IDC_URL` | `http://127.0.0.1:19000` | 3zy-IDC |
| `PORTALD_URL` | `http://127.0.0.1:19001` | portal / portal-ui |
| `CASHIERD_URL` | `http://127.0.0.1:9101` | y-server-cashier |
| `CLIENTMGRD_URL` | `http://127.0.0.1:9103` | y-server-clientmgr |
| `LAYER3D_URL` | `http://127.0.0.1:19220` | y-server-resource-layer3 |
| `Y_CLIENT_NETBAR_USER_PATCHER_URL` | `http://127.0.0.1:19210` | y-client-netbar-user-patcher |
| `Y_CLIENT_NETBAR_USER_GUARDIAN_URL` | `http://127.0.0.1:19100` | y-client-netbar-user-guardian / y-client-netbar-user-ui |
| `Y_CLIENT_CASHIER_URL` | `http://127.0.0.1:19300` | y-client-cashier |

示例：

```bash
IDC_URL=http://10.0.0.8:19000 bash tests/3zy-IDC/e2e.sh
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
