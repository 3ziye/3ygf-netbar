# ADR-0002：默认 SQLite、生产可切换 MySQL 与备份演练

- 状态：已采纳
- 日期：2026-12-29

## 背景

单机/小型门店希望零依赖启动；连锁生产部署需要集中数据库与更高的并发/备份能力。此前直接复制 SQLite `.db` 文件在 WAL 模式下存在不一致风险，且缺少迁移校验与演练手段。

## 决策

- 所有模块默认 SQLite（纯 Go 驱动 `modernc.org/sqlite`，`CGO_ENABLED=0`），通过 `dsn` 配置切换 MySQL；`common/go/repo` 统一事务边界与方言差异。
- 备份使用 `common/go/db.BackupSQLiteTo`（`VACUUM INTO` 写临时文件后原子重命名）与 `BackupScheduler` 定时保留最近 N 份；`common/go/cmd/dbbackup` 支持 cron / 任务计划程序。
- 切换前必须运行 `dbmigrate -drill`（源库一致快照 + `-truncate -verify` 全量重放）与 CI `mysql-drill` 作业，校验行数与各同名列去重计数；任意失败返回非零退出码。

## 后果

- 正面：开发/单机零依赖；生产切换有可重复、不触碰线上源库的演练与明确失败码。
- 代价：跨库迁移需保证表结构一致；备份磁盘占用随保留份数增长（默认 7 份，建议生产 14 份）。

## 替代方案

- 强制 MySQL：抬高个人多设备与单机上手门槛，未采用。
- 直接拷贝 `.db` 文件：WAL 下可能丢事务，已废弃。
