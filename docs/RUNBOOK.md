# 升级与回滚手册（RUNBOOK）

本文给出三叶芽各端的升级、回滚与数据保护步骤。部署拓扑与选包见 [DEPLOYMENT.md](DEPLOYMENT.md)，容器部署见 [docker/README.md](../docker/README.md)，Windows 服务见 [deploy/windows/README.md](../deploy/windows/README.md)，可观测性排障见 [OBSERVABILITY.md](OBSERVABILITY.md)。

## 1. 升级前检查（所有端）

1. **备份数据与配置**：按 §2 备份对应端的数据目录与 JSON 配置；不要只备份程序目录。
2. **记录版本与端口**：`bash scripts/version.sh` 查看各模块版本；对照 `docs/PORTS.md` 确认端口未被占用。
3. **核对不兼容变更**：阅读 `CHANGELOG` 对应版本说明（例如 v0.5.0 端口重规划、旧端口不兼容；v0.6.0 收银端默认口令 `admin123` 启动阻断与机器级鉴权）。
4. **校验配置**：`go run ./common/go/cmd/configcheck` 或 `cd <模块> && ./<程序> --check-config`。
5. **选择低峰时段**：先升级 IDC，再门店服务端，最后收银机与顾客机；无盘服务器与母盘分开处理。

## 2. 数据备份

| 端 | 数据内容 | 备份方式 |
|---|---|---|
| IDC（Docker） | 命名卷 `netbar_idc-data:/data`（`idcd.db`、`files/`、`kv.json`、`ops-audit.jsonl`） | `docker run --rm -v netbar_idc-data:/data -v "$PWD":/backup alpine tar -czf /backup/idc-data-backup.tgz -C /data .` |
| IDC（绿色） | `<data>/`（默认 `y-IDC/data`）与 `y-IDC.json` | 停服后整目录压缩：SQLite 用 `sqlite3 idcd.db ".backup 'idcd.bak'"` 保证 WAL 一致性 |
| 门店服务端（Docker） | 命名卷 `netbar-server_server-data`（`/data/<模块>/`） | 同上，把卷名换为 `netbar-server_server-data` |
| 门店服务端（绿色） | 各模块 `data/`、`cache/`、`*.db` 与同名 JSON | 停服后复制 `data/` 与 `*.json` |
| 收银端 | `cashier` 的 `data/`（含 `operators.json`、`*.db`）与 `cashier.json` | 停服后复制；升级前确认已替换默认口令 |
| 顾客机 | `c-guardian.json`、`c-ui.json`、本机 `ui-config` | 逐台或由管理端批量收集 `machine-id` 与配置 |
| MySQL | 全部业务库 | `mysqldump --single-transaction --routines --triggers <db> > backup.sql` |

> SQLite WAL 模式下不要直接复制正在写入的 `.db` 文件；使用 `.backup` 或停服后复制 `-wal`/`-shm` 一并保存。

### 2.1 SQLite 定时快照备份（`cmd/dbbackup`）

`dbbackup` 用 `VACUUM INTO` 为 WAL 库生成一致快照（先写临时文件再原子重命名），并按数量只保留最近 N 份，无需停服：

```bash
cd common/go
# 单次快照（适合 cron / Windows 任务计划程序）
go run ./cmd/dbbackup -db /data/portal-ui/portal-ui.db -out /backups/portal-ui -once
# 进程内定时：启动时立即备份一次，之后每 6h 一份，保留 14 份
go run ./cmd/dbbackup -db /data/portal-ui/portal-ui.db -out /backups/portal-ui -every 6h -keep 14
```

- 覆盖模块：`portal-ui/portal-ui.db`、`cashierd/cashierd.db`、`clientmgrd/clientmgrd.db`、`plugind/plugind.db`、`resource-layer3d/resource-layer3d.db`、IDC 的 `idcd.db`；每个库建议独立输出目录。
- 建议策略：每 6 小时一份 + 每日低峰期一份独立异地目录，保留 7~14 份；备份目录与数据盘分离。
- cron 示例：`0 */6 * * * /usr/local/bin/dbbackup -db /data/portal-ui/portal-ui.db -out /backups/portal-ui -once`（先 `cd common/go && go build -o /usr/local/bin/dbbackup ./cmd/dbbackup` 编译一次）。
- Windows 任务计划程序：程序 `dbbackup.exe`，参数 `-db C:\netbar\server\data\portal-ui.db -out C:\netbar\backups\portal-ui -once`，触发器每 6 小时。
- 恢复：停服 → 用最新快照覆盖 `*.db`（同时删除旧 `-wal`/`-shm`）→ 启动并核对 `/health`；快照本身即完整 SQLite 库，也可用 `sqlite3` 直接查看。

### 2.2 SQLite → MySQL 生产切换演练

演练在真实 MySQL 8 上验证全量迁移、校验与源库快照重放：

```bash
# 本地：自动启动临时 docker MySQL 容器
bash scripts/mysql-switch-drill.sh
# CI / 已有 MySQL：
NETBAR_MYSQL_DSN="root:pass@tcp(127.0.0.1:3306)/netbar_drill?charset=utf8mb4&parseTime=true" \
  bash scripts/mysql-switch-drill.sh
```

正式切换步骤（每个模块一个库，先停写或低峰执行）：

```bash
# 1) 先用 -drill 演练：对源库做一致快照后全量重放并校验，不触碰线上源库
cd common/go
go run ./cmd/dbmigrate -from ../../y-server/cashierd/data/cashierd.db \
  -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true" -drill

# 2) 目标库需先用对应程序以 -dsn 启动一次建好表（或用 -drill 前已建表）

# 3) 正式迁移：清空目标表 + 行数/列去重校验，失败时非零退出码
go run ./cmd/dbmigrate -from ../../y-server/cashierd/data/cashierd.db \
  -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true" -truncate -verify

# 4) 备份源 SQLite（dbbackup -once）→ 在程序 JSON 配置中填写 "dsn" → 重启并跑 scripts/e2e.sh
```

迁移前备份目标 MySQL 库；`-verify` 对比源表与目标表的行数及各同名列去重计数，`-truncate` 模式要求完全一致。回滚到 SQLite：停服 → 去掉配置中的 `dsn` → 用 §2.1 快照覆盖源 `*.db` → 启动。

## 3. 升级步骤

### 3.1 IDC（Docker Compose）

```bash
cd docker
echo "NETBAR_VERSION=<目标版本>" >> .env      # 或编辑已有值
docker compose pull
docker compose up -d
docker compose ps
curl -fsS http://127.0.0.1:21000/health
```

### 3.2 门店服务端（Linux Docker Compose）

```bash
cd docker
echo "NETBAR_VERSION=<目标版本>" >> .env
docker compose -f docker-compose.server.yml pull
docker compose -f docker-compose.server.yml up -d
curl -fsS http://127.0.0.1:22000/health
```

### 3.3 Windows 原生服务（门店服务端 / 收银机）

```powershell
# 1) 停止服务
.\install.ps1 -Action stop -Name NetBarPortal
# 2) 备份 C:\netbar\server\data 与 portal-ui.json
# 3) 用新版本二进制替换 portal-ui.exe（保留 JSON 与 data/）
# 4) 启动并验证
.\install.ps1 -Action start -Name NetBarPortal
Invoke-RestMethod http://127.0.0.1:22000/health
```

顾客机 `c-guardian` 用 `c-guardian.exe -service stop` / 替换程序 / `-service start`；桌面界面 `c-ui`、`cashier-ui` 用 NSIS 安装覆盖升级。

### 3.4 升级后验证

```bash
bash scripts/e2e.sh          # 全链路冒烟（含 diskless、授权、收银闭环）
bash tests/run-all.sh        # 14 个端点单元 + e2e
go run ./common/go/cmd/configcheck
```

核对各端 `/health` 的 `version` 与 `ok: true`，并检查访问日志中的 5xx 与 `X-Request-ID`。

## 4. 回滚步骤

**原则：先回滚程序，再按需回滚数据；切勿把旧程序直接指向已迁移的新库结构。**

1. **Docker 回滚**：把 `.env` 的 `NETBAR_VERSION` 改回旧版本，重复 `pull` + `up -d`；数据卷保持不变。
2. **Windows 回滚**：停止服务 → 还原旧版可执行文件 → 启动服务；配置与 `data/` 保持现状。
3. **IDC 更新包下发回滚**：若门店已通过 IDC「特殊资源 → 更新包」自动升级，可在 IDC 发布更低/旧版本包；注意 `portal-ui` 不会自动降级（低版本更新包不会覆盖已安装版本），需手动替换程序目录。
4. **数据回滚**（仅在确认业务数据损坏时）：停服 → 用 §2 备份还原 `data/` 或卷 → 启动并跑 `scripts/e2e.sh`。MySQL 用 `mysql < backup.sql` 恢复。
5. **端口不兼容回滚**：若从 v0.5.0 及之后回退到旧端口版本，必须同步还原各端 JSON、防火墙与代理商配置中的全部端口（旧端口无兼容层）。

## 5. 常见故障排查

| 现象 | 排查步骤 |
|---|---|
| `/health` 不可达 | 查进程与端口（`docs/PORTS.md`）；Docker 用 `docker compose logs --tail=100 <服务>`；用 `curl -i` 查看响应头 `X-Request-ID` 并在日志中定位 |
| 启动报授权校验失败 | `portal-ui` 启用 IDC 上报时授权无效会阻断启动；检查 IDC 授权有效期、`portal-ui.json` 的 `idc`/`server-id`/`server-secret`，详见 `docs/PORTAL-AUTH.md` §10.5 |
| 启动报默认口令 `admin123` | 收银端生产环境禁止默认口令；设置 `cashier.json` 的 `admin-pass` 或环境变量 `NETBAR_OPERATOR_PASS` 后重启 |
| 客户端 bootstrap/下载 401 | 核对 `c-guardian.json` 的 `machine-secret` 与 `portal-ui.json` 的 `server-secret` 一致、时钟偏差在 ±300s 内 |
| IDC 上传/资源修改 401 | 先 `POST /api/login` 获取 `X-Admin-Token`；`/assets/*` 支持管理员令牌或机器签名；拒绝记录见 `GET /api/ops/audit` |
| 菜单与资源显示离线缓存 | IDC 不可达时 `portal-ui` 使用 `cache/manifest.json` 离线服务，`/health` 的 `offline=true`；恢复连通后自动同步 |
| 容器卷权限不足 | 非 root UID `10001`；绑定目录需 `chown -R 10001:10001 ./idc-data` |
| 指标缺失 | 确认访问 `/metrics` 返回 `text/plain; version=0.0.4`，Prometheus 抓取配置见 `monitoring/prometheus.yml` |
