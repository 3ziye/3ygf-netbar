# 5 分钟快速上手（QUICKSTART）

目标：在一台机器上跑通「IDC 资源中心 → 门户中心 → 计费/客户机 → 顾客机守护与界面」整条链路，并确认各端健康。默认全部使用 SQLite，无需 MySQL 或 Docker。

## 前置条件

- **Go 1.26+**（版本见 `go.work`）；首次运行需能下载依赖。
- （可选）Node.js 22：仅修改 IDC 管理后台前端时需要重新构建 `y-IDC/web/dist`，仓库已内嵌构建产物。
- **Python 3**：`scripts/e2e.sh` 与配置校验脚本使用。
- 端口 `21000`、`22000`–`22005`、`23000`–`23003`、`24000` 未被占用；本机 `curl` 访问 `127.0.0.1` 建议加 `--noproxy '*'`（见排障手册）。

## 1. 一键启动（约 2 分钟）

```bash
git clone https://github.com/3ziye/3ygf-netbar.git
cd netbar
bash scripts/start.sh --no-ui      # Windows Git Bash / Linux / macOS；--no-ui 不打开 Wails 桌面界面
```

脚本会编译并依次启动 IDC、门户中心与各业务模块、守护服务与收银端，日志统一写入 `/tmp/netbar/`（可用 `NETBAR_LOG` 覆盖）。也可使用 Docker 只启动 IDC：`docker compose -f docker/docker-compose.yml up -d`（见 `docker/README.md`）。

> 若希望连桌面界面一起启动，去掉 `--no-ui`；Windows 下需要 Wails 桌面运行库，打包方式见 `docs/PACKAGING.md`。

## 2. 30 秒验收

```bash
# 全部服务健康检查（端口与版本）
for p in 21000 22000 22001 22002 22003 22004 22005 23000 23001 23002 24000; do
  printf '%s ' "$p"; curl -s --noproxy '*' "http://127.0.0.1:$p/health" | head -c 120; echo
done

# 配置单一事实源与版本一致性校验
go run ./common/go/cmd/configcheck
bash scripts/check-versions.sh

# 端到端全链路检查（自动起停独立 e2e 服务，约 1 分钟）
bash scripts/e2e.sh
```

`bash scripts/e2e.sh` 末尾输出 `结果: 全部通过` 即表示全链路、API 契约与性能基线均通过。

## 3. 打开管理后台与第一步操作

1. 浏览器访问 **http://127.0.0.1:21000**，用 `y-IDC.json` 中的 `admin` / `admin123` 登录（**生产环境务必修改默认口令**）。
2. 在「资源中心 → 游戏与菜单」上传一个桌面游戏整包（zip，示例见 `games/minesweeper/dist/minesweeper.zip`）或导入网页游戏，确认 `GET /api/manifest` 可见。
3. 在门户中心 **http://127.0.0.1:22000/status** 查看各模块连接拓扑；`/api/overview` 查看四块业务汇总。
4. 顾客机配置 `c-guardian.json` 的 `machine-id`（每台唯一）与 `portal`（指向门店服务器 `http://<IP>:22000`），启动 c-guardian 与 c-ui 即可看到菜单；首次登录/充值流程见 `docs/QR-LOGIN.md` 与 `docs/CASHIER-CONSOLE.md`。

## 4. 停止与清理

```bash
bash scripts/stop.sh              # 停止全部进程
```

## 5. 接下来读什么

| 目标 | 文档 |
|---|---|
| 从 Release 选包部署到不同机器 | [docs/DEPLOYMENT.md](DEPLOYMENT.md) |
| 仅用 1 台设备体验个人多设备模式 | [docs/LITE-MODE.md](LITE-MODE.md) |
| 升级、备份、SQLite→MySQL 切换 | [docs/RUNBOOK.md](RUNBOOK.md) |
| 端口、配置键与调用关系 | [docs/PORTS.md](PORTS.md) / [docs/CONFIG-SPEC.md](CONFIG-SPEC.md) |
| 遇到问题怎么排查 | [docs/TROUBLESHOOTING.md](TROUBLESHOOTING.md) |
| 桌面端自动更新通道 | [docs/DESKTOP-UPDATE.md](DESKTOP-UPDATE.md) |
