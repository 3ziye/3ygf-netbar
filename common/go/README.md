# common · 跨端公共包（common/go，模块 netbar-common）

## 定位

服务端各 Go 程序的共享基础设施：配置单一事实源、双驱动数据库与 store 底座、健康检查、日志初始化、跨方言 upsert、列迁移与 SQLite→MySQL 迁移工具；避免每个模块重复启动样板。

## 技术

- `config.Defaults(module, &cfg)` / `config.Check(module, path, defaultName, &cfg)`：从 `spec.json` 加载默认值与环境变量覆盖，并提供 `--check-config` 校验。
- `httpx.WriteJSON(w, code, v)` / `httpx.Health(module, version, extra)` / `httpx.RegisterHealth(mux, ...)`：统一 JSON 与 `/health` 响应（`ok`、`module`、`version` 及端级扩展字段）。
- `httpx.Wrap(module, next)`：统一 `RequestID` / `AccessLog` / `APIVersionGuard`（`X-NB-API-Version` 版本协商）/ Prometheus 指标。
- `apisdk.Client`：REST API v1 客户端 SDK（管理员/机器签名/操作员/守护令牌、`Health`/`Metrics`/`IDCLogin`/`IDCOpsAudit`/`PortalBootstrap`/`CashierOperatorLogin` 与通用 `Do`/`GetJSON`/`PostJSON`），契约见 `docs/OPENAPI.md`。
- `httpx.SSEBroker`：进程内 SSE 主题广播与 `text/event-stream` 处理器（心跳、非阻塞丢弃慢订阅者），portal-ui `/api/events/stream` 使用。
- `taskqueue.Queue`：SQLite/MySQL 通用的任务队列（`Register` / `Enqueue` / `RunOnce` / `Start` / `Stats`，指数退避重试与死信标记），portal-ui 指令结果回写使用。
- `repo.Repo`：统一仓储层与事务边界。`repo.New(store).WithTx(ctx, fn)` 负责 Begin/Commit/Rollback（含 panic 回滚）；`repo.Upsert` / `repo.InsertIgnore` / `repo.Insert` / `repo.Update` / `repo.Delete` / `repo.Count` 同时接受 `*sql.DB` 与 `*sql.Tx`，内部按 `sqlite`（`ON CONFLICT ... DO UPDATE/DO NOTHING`）与 `mysql`（`ON DUPLICATE KEY UPDATE` / `INSERT IGNORE`）选择方言，业务 store 不再手写 `Driver() == "sqlite"` 分支与重复事务样板。
- `logx.InitFile(dir, name, teeStdout)`：统一进程日志初始化（标准库 `log` 带微秒时间戳，输出到文件或同时 tee 标准输出），服务进程不再各自写 `log.SetOutput`。
- `db.Store` / `db.OpenStore(sqlitePath, mysqlDSN, schema, ensure)`：各模块 store 的公共底座，统一打开双驱动、建表与补列；业务 store 嵌入 `*db.Store` 后获得 `DB()`、`Driver()`、`Mode()`、`Close()`。
- `db.Open(sqlitePath, mysqlDSN)`：双驱动打开。
  - `mysqlDSN` 非空 → MySQL（生产模式）。
  - 否则在 `sqlitePath` 打开 SQLite（modernc.org/sqlite 纯 Go 驱动，无 CGO；WAL + busy_timeout + 单连接写入）。
- `db.Upsert(d, driver, table, keyCol, keyVal, cols, vals)`：跨方言 upsert（SQLite `ON CONFLICT DO UPDATE` / MySQL `ON DUPLICATE KEY UPDATE`）。
- `db.EnsureColumns(d, driver, table, cols)`：**列补齐**。升级时给已有库补字段（SQLite 用 `PRAGMA table_info`、MySQL 用 `SHOW COLUMNS` 检测，再 `ALTER TABLE ADD COLUMN`），无需重建数据库。
- `cmd/dbmigrate/`：**SQLite→MySQL 迁移工具**（生产切换用）。`go run ./cmd/dbmigrate -from data/cashierd.db -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true"`；按源表与目标表同名列的交集逐行插入。`-tables` 限定表，`-truncate` 先清空目标表，`-dry-run` 只统计不写入。目标库需先用对应程序以 `-dsn` 启动一次建好表。
- **SQL 方言约定**：所有模块建表使用 MySQL 兼容语法——`VARCHAR(n)`/`DOUBLE`/`BIGINT` 类型、主键为 Go 生成的字符串 ID（不自增）、时间存 RFC3339 字符串。同一份 `CREATE TABLE` 可直接在 SQLite 与 MySQL 上执行；后续切 MySQL 只需改 `-dsn` 参数。

## 引用

在各模块 `go.mod` 中引用（与 `y-IDC` 相同的 replace 模式）：

```
require netbar-common v0.0.0

replace netbar-common => ../common/go
```

## 约定

- 不含业务逻辑；只放跨模块基础设施。
- 新增服务统一使用 `config.Defaults` + `--check-config`、`httpx.RegisterHealth` 与 `logx.InitFile`；数据库 store 优先嵌入 `*db.Store`，不重复实现双驱动与补列。
- SQLite 仅作过渡（本地无 MySQL）；生产部署切换 MySQL。
- 迁移前备份目标 MySQL 库；工具只搬数据，不改表结构。
- 迁移后人工核对行数与关键字段（余额、订单金额）。
