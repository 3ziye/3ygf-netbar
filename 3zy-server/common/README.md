# common (netbar-common)

## Purpose

Shared infrastructure for the server's Go programs: database opening, cross-dialect upsert, column migration, and the SQLite→MySQL migration tool; avoids duplicating driver configuration in every module.

## Technology

- `db.Open(sqlitePath, mysqlDSN)`: dual-driver opening.
  - Non-empty `mysqlDSN` → MySQL (production mode).
  - Otherwise open SQLite at `sqlitePath` (modernc.org/sqlite, pure Go driver, no CGO; WAL + busy_timeout + single-connection writer).
- `db.Upsert(d, driver, table, keyCol, keyVal, cols, vals)`: cross-dialect upsert (SQLite `ON CONFLICT DO UPDATE` / MySQL `ON DUPLICATE KEY UPDATE`).
- `db.EnsureColumns(d, driver, table, cols)`: **column migration**. On upgrades it adds fields to old DBs (detect with SQLite `PRAGMA table_info` / MySQL `SHOW COLUMNS`, then `ALTER TABLE ADD COLUMN`), so old DBs need no rebuild.
- `cmd/dbmigrate/`: **SQLite→MySQL migration tool** (for the production switch). `go run ./cmd/dbmigrate -from data/billingd.db -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true"`; inserts row by row over the intersection of same-named columns in source and target tables. `-tables` limits tables, `-truncate` empties target tables first, `-dry-run` only counts without writing. The target DB must first be created by starting the corresponding program once with `-dsn`.
- **SQL dialect convention**: all module schemas use MySQL-compatible syntax — `VARCHAR(n)`/`DOUBLE`/`BIGINT` types, primary keys are Go-generated string IDs (no auto-increment), and times are stored as RFC3339 strings. The same `CREATE TABLE` runs directly on both SQLite and MySQL; switching to MySQL later only requires changing the `-dsn` argument.

## Usage

Reference in each module's `go.mod` (same replace pattern as `netbar-idc`):

```
require netbar-common v0.0.0

replace netbar-common => ../common
```

## Conventions

- No business logic; only cross-module infrastructure.
- SQLite is only transitional (no MySQL locally); switch to MySQL in production deployments.
- Back up the target MySQL DB before migrating; the tool only moves data and does not change schema.
- Manually verify row counts and key fields (balance, order amounts) after migration.
