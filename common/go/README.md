# common · 跨端公共包（common/go，模块 netbar-common）

## 定位

服务端各 Go 程序的共享基础设施：数据库打开、跨方言 upsert、列迁移与 SQLite→MySQL 迁移工具；避免每个模块重复配置驱动。

## 技术

- `db.Open(sqlitePath, mysqlDSN)`：双驱动打开。
  - `mysqlDSN` 非空 → MySQL（生产模式）。
  - 否则在 `sqlitePath` 打开 SQLite（modernc.org/sqlite 纯 Go 驱动，无 CGO；WAL + busy_timeout + 单连接写入）。
- `db.Upsert(d, driver, table, keyCol, keyVal, cols, vals)`：跨方言 upsert（SQLite `ON CONFLICT DO UPDATE` / MySQL `ON DUPLICATE KEY UPDATE`）。
- `db.EnsureColumns(d, driver, table, cols)`：**列补齐**。升级时给已有库补字段（SQLite 用 `PRAGMA table_info`、MySQL 用 `SHOW COLUMNS` 检测，再 `ALTER TABLE ADD COLUMN`），无需重建数据库。
- `cmd/dbmigrate/`：**SQLite→MySQL 迁移工具**（生产切换用）。`go run ./cmd/dbmigrate -from data/cashierd.db -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true"`；按源表与目标表同名列的交集逐行插入。`-tables` 限定表，`-truncate` 先清空目标表，`-dry-run` 只统计不写入。目标库需先用对应程序以 `-dsn` 启动一次建好表。
- **SQL 方言约定**：所有模块建表使用 MySQL 兼容语法——`VARCHAR(n)`/`DOUBLE`/`BIGINT` 类型、主键为 Go 生成的字符串 ID（不自增）、时间存 RFC3339 字符串。同一份 `CREATE TABLE` 可直接在 SQLite 与 MySQL 上执行；后续切 MySQL 只需改 `-dsn` 参数。

## 引用

在各模块 `go.mod` 中引用（与 `netbar-idc` 相同的 replace 模式）：

```
require netbar-common v0.0.0

replace netbar-common => ../common
```

## 约定

- 不含业务逻辑；只放跨模块基础设施。
- SQLite 仅作过渡（本地无 MySQL）；生产部署切换 MySQL。
- 迁移前备份目标 MySQL 库；工具只搬数据，不改表结构。
- 迁移后人工核对行数与关键字段（余额、订单金额）。
