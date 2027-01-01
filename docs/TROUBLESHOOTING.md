# 故障排查手册（TROUBLESHOOTING）

按症状定位常见问题；升级/回滚与备份步骤见 [RUNBOOK.md](RUNBOOK.md)，端口与配置权威表见 [PORTS.md](PORTS.md) 与 [CONFIG-SPEC.md](CONFIG-SPEC.md)。

## 1. 启动与连接

| 症状 | 快速检查 | 处理 |
|---|---|---|
| 程序启动即退出，提示未知配置键 | `go run ./common/go/cmd/configcheck`；核对程序同目录 `<程序>.json` | 配置键由 `common/go/config/spec.json` 定义，删除或更正未知键；相对路径按工作目录解析，建议在程序所在目录启动 |
| `bind: address already in use` | Windows `netstat -ano \| findstr :21000`；Linux `ss -ltnp \| grep 21000` | 停掉旧进程（`bash scripts/stop.sh`），或在 JSON 中改 `addr` 并同步更新所有引用该地址的 `idc`/`portal`/`cashierd` 等字段；从旧端口升级见 [PORT-MIGRATION.md](PORT-MIGRATION.md) |
| `curl` 本机接口超时，服务日志无请求 | 检查 `HTTP_PROXY`/`HTTPS_PROXY` 环境变量 | 本机访问一律加 `--noproxy '*'`；脚本已内置，手动命令需自行添加 |
| 门户中心 `/status` 显示业务模块离线 | `curl -s --noproxy '*' http://127.0.0.1:22000/api/connections`；对照 `docs/PORTS.md` 第 2 节 | 先启动 `cashierd`/`clientmgrd`/`plugind`/`resource-layer3d`/`disklessd`，再启动 `portal-ui`；`portal-ui.json` 的 `cashier`/`clientmgr`/`layer3`/`layer3d` 地址需指向真实 IP |
| IDC 管理后台打开空白或 404 | `curl -s --noproxy '*' http://127.0.0.1:21000/health`；检查 `y-IDC/web/dist/index.html` | `y-IDC` 内嵌 `web/dist`，缺构建产物时在 `y-IDC/web` 执行 `npm ci && npm run build` 再重新编译 `y-IDC` |

## 2. 鉴权、授权与令牌

| 症状 | 原因 | 处理 |
|---|---|---|
| 启动报「授权校验失败」并阻断 | portal-ui 启用 IDC 上报时 `CheckLicense()` 未通过 | 在 IDC 为门店 `server-id` 签发有效 `valid_until` 授权；确认 `y-IDC.json` 的 `server-secrets` 与 `portal-ui.json` 的 `server-id`/`server-secret` 一致 |
| 客户端接口返回 403 / 401 | 机器令牌或 HMAC 签名校验失败 | 确认 `c-guardian.json` 的 `machine-secret` 与门户中心一致；`X-NetBar-Token` 从 `%APPDATA%/netbar/c-guardian.token`（Linux/macOS 为 `~/.config/netbar/c-guardian.token`）读取，令牌文件丢失时重启 c-guardian 重新登录 |
| 收银端启动报默认口令禁止 | 生产环境禁止 `admin123` | 修改 `operators.json` / 环境变量 `NETBAR_OPERATOR_PASS`，本地演示可临时设 `NETBAR_ALLOW_DEFAULT_PASS=1` |
| 扫码确认提示「游客不能扫码上机」 | 手机号未建 `auth_grants` | 按 `y-mobile/README.md` 调用 `POST /api/auth/grants` 绑定顾客/店长角色；扫码通道经 IDC 中继，确认 portal-ui 已登录 IDC |

## 3. 数据、备份与数据库

| 症状 | 检查 | 处理 |
|---|---|---|
| SQLite 锁库或 WAL 持续增长 | 检查是否有长事务或备份任务并发 | 按 [RUNBOOK.md](RUNBOOK.md) §2.1 用 `common/go/cmd/dbbackup -once` 做一致快照（`VACUUM INTO`），不要直接复制 `.db` 文件；定时备份保留策略默认 7 份 |
| 切换 MySQL 后行数/去重校验失败 | `scripts/mysql-switch-drill.sh` 或 `dbmigrate -drill -verify` | 先建目标表，再 `-drill` 演练（源库快照重放，不触碰线上源库）；失败时查看非零退出码与差异表，切换步骤见 [RUNBOOK.md](RUNBOOK.md) §2.2 |
| 游戏整包下载后校验失败 | 比对 IDC manifest `hash` 与门店缓存文件 SHA-256 | 重新上传整包并同步（避免手工改动 `y-IDC/data/files` 与 manifest）；三层更新按 4MB 分块与整包 SHA-256 校验，详见 [GAME-RESOURCE-FORMAT.md](GAME-RESOURCE-FORMAT.md) |

## 4. 无盘与 iSCSI/PXE

| 症状 | 检查 | 处理 |
|---|---|---|
| `disklessd` 启动跳过 ProxyDHCP/TFTP | 日志中 `:67` / `:69` 绑定失败 | Linux 绑定特权端口需要 root 或 `CAP_NET_BIND_SERVICE`；Windows 需管理员权限；也可按 `docs/DISKLESS-CONFIG.md` 关闭 PXE 仅用 HTTP/块协议 |
| 同机运行 `disklessd` 与 `c-diskless` 端口冲突 | 两者 `iscsi-addr` 默认都是 `127.0.0.1:3260` | 按设计分属无盘服务器与顾客机；同机测试时改为不同端口（如 `27460`/`27461`，见 `scripts/e2e.sh`） |
| 写入差分块报「块号越界」或「尚无母盘」 | `curl -s --noproxy '*' http://127.0.0.1:22005/api/images` | 先 `POST /api/images` 建母盘再创建会话；若镜像已存在（`400 镜像已存在`）说明数据目录未清理或复用既有会话，核对 `disklessd.json` 的 `data` 路径 |
| 虚拟机无法从 iSCSI 引导 | `tests/disklessd/vm-test.sh`、引导脚本 `/boot/script`、iPXE 文件 | 检查 OVMF/引导文件与 `boot-http` 地址；QEMU 加速对比与排障见 [DISKLESS-VM-TEST.md](DISKLESS-VM-TEST.md) |

## 5. 桌面端自动更新

| 症状 | 检查 | 处理 |
|---|---|---|
| `desktop-update` 报「获取更新清单失败：HTTP 404」 | `curl -s --noproxy '*' 'http://<IDC>/api/desktop-updates/manifest.json?channel=stable'` | 未发布清单：运行 `scripts/publish-desktop-updates.sh`，或检查 `NETBAR_DESKTOP_UPDATES_DIR` 指向 `<data>/desktop-updates` |
| 「更新清单签名校验失败」 | 用 `updatesign verify -pub <公钥> -in <manifest.json>` 复核 | 发布私钥与客户端公钥不匹配；重新生成密钥对并同步 `deploy/keys/update.pub` 或 `-pub` 参数，切勿把私钥入库 |
| 「安装包 SHA-256 不匹配」 | `updatesign hash -file <安装包>` 与清单比对 | 下载被中断或文件被替换；重新下载，脚本会自动清理 `.tmp` 临时文件 |

## 6. 端到端测试与 CI

| 症状 | 检查 | 处理 |
|---|---|---|
| `scripts/e2e.sh` 出现 `FAIL` 且日志显示 `POST /api/images 400` | 查看 `/tmp/netbar/disklessd.log` 与数据目录 | 清理 `y-server/disklessd/data/e2e-diskless` 后重跑（脚本启动时会自动清理独立 e2e 数据目录，避免与开发数据混用） |
| `tests/run-all.sh` 全部 SKIP | 确认是否已先运行 `scripts/e2e.sh` | `tests/common.sh` 默认 `SKIP_UNREACHABLE=1`，需在 e2e 启动的服务存活期间执行 |
| GitHub Actions `golangci-lint` 报 QF/SA/U 告警 | 按注解给出的 `file:line` 定位 | 本地 `go vet ./...` 与 `staticcheck` 可覆盖大部分问题；QF 类以 CI 注解为准 |
| Docker 镜像 Trivy 报 busybox HIGH | 查看 `docker.yml` 扫描表 | `docker/Dockerfile.idc` 与 `Dockerfile.server` 运行时已执行 `apk upgrade --no-cache` 拉取 Alpine 最新补丁包 |

## 7. 收集诊断信息

提交问题前建议附带：

```bash
bash scripts/start.sh --no-ui    # 或复现步骤
go run ./common/go/cmd/configcheck
bash scripts/check-versions.sh
ls -la /tmp/netbar/*.log
curl -s --noproxy '*' http://127.0.0.1:22000/api/connections
```
