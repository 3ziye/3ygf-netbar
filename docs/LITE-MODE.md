# 单机轻量模式（LITE-MODE）

面向「个人多设备」定位：在一台电脑上用最少的服务跑通软件分发与管控闭环，无需 MySQL、Docker、无盘与游戏同步节点；手机/平板/其他电脑可通过局域网访问 IDC 管理后台与门店门户。

## 包含组件与端口

由 `bash scripts/start-lite.sh` 一键启动，默认只监听 `127.0.0.1`：

| 组件 | 端口 | 作用 |
|---|---|---|
| `y-IDC` | `21000` | 资源库、授权、管理后台（内嵌 `web/dist`）、桌面端更新通道 |
| `cashierd` | `22001` | 计费、会员钱包、实名记录 |
| `clientmgrd` | `22002` | 客户机列表与指令队列 |
| `plugind` | `22003` | 广告位与补丁配置代理 |
| `portal-ui` | `22000` | 门户中心聚合、连接拓扑 `/status`、服务看板 |
| `c-guardian` | `23000` | 本机守护服务（机位 `LITE-PC-01`） |
| `cashier` | `24000` | 收银端页面与代理 API |

与完整门店链路相比，**不启动** `resource-layer3d`（三层游戏同步）、`disklessd`（无盘）、`c-patcher`、`c-diskless`、`c-ui`；需要时按 [DEPLOYMENT.md](DEPLOYMENT.md) 扩展为单门店标准拓扑。

## 启动与停止

```bash
bash scripts/start-lite.sh            # 首次自动编译，前台运行，Ctrl+C 自动清理
bash scripts/start-lite.sh --rebuild  # 强制重新编译后启动
bash scripts/stop-lite.sh             # 按 PID 文件停止（若在另一终端启动）
```

- 配置模板在 `deploy/lite/config/`，启动时复制到 `deploy/lite/run/`；所有 SQLite 数据库、缓存、令牌与日志副本都集中在 `deploy/lite/run/`，可用 `NETBAR_LITE_RUN` 覆盖，不污染开发/演示数据。
- 服务日志写入 `${NETBAR_LOG:-/tmp/netbar}/lite-<组件>.log`。
- 启动后访问：IDC 管理后台 `http://127.0.0.1:21000`（默认 `admin` / `admin123`）、门户中心 `http://127.0.0.1:22000/status`、收银端 `http://127.0.0.1:24000`（默认 `admin` / `lite123456`，`cashier.json` 禁止使用 `admin123`）。

## 局域网多设备访问

默认绑定 `127.0.0.1` 仅限本机；要让手机或其他电脑访问，在 `deploy/lite/run/` 的配置副本中改为本机局域网 IP（例如 `192.168.1.10`）：

1. `y-IDC.json`：`addr` 改为 `:21000`，**修改 `admin-pass`** 与 `server-secrets`。
2. `portal-ui.json`：`addr` 改为 `:22000`，`idc` 改为 `http://192.168.1.10:21000`，`portal-ui` 改为 `http://192.168.1.10:22000`，`server-secret` 与 IDC 一致。
3. `cashierd.json` / `clientmgrd.json` / `plugind.json` / `cashier.json`：`addr` 改为 `:22001`…`:24000`；`c-guardian.json` 的 `portal` 改为 `http://192.168.1.10:22000`，并为每台设备设置唯一 `machine-id`。
4. 重启并放行防火墙入站端口；其它设备访问 `http://192.168.1.10:21000` 与 `:22000`。

> 局域网暴露时务必修改 `admin123`、`lite123456` 与 `netbar-secret` 等默认凭据，见 [docs/PORTAL-AUTH.md](PORTAL-AUTH.md)。

## 入门包

执行 `bash scripts/package.sh` 会生成 `dist/netbar-lite-<版本>.zip`，包含当前平台的 7 个最小 Go 程序、`config/` 模板、`start-lite.sh` / `stop-lite.sh` 与本说明；解压后直接 `bash start-lite.sh` 即可，无需 Go 编译环境。入门包是独立体验归档，不作为 IDC 更新包目标，也不计入 GitHub Release 规范附件。

## 数据备份与排障

- 备份：直接打包 `deploy/lite/run/data/`（SQLite 处于 WAL 时建议先停止服务或用 `common/go/cmd/dbbackup -once` 做一致快照），见 [RUNBOOK.md](RUNBOOK.md) §2.1。
- 启动失败：查看 `NETBAR_LOG/lite-<组件>.log`、端口占用与 `go run ./common/go/cmd/configcheck`；常见问题见 [TROUBLESHOOTING.md](TROUBLESHOOTING.md)。
