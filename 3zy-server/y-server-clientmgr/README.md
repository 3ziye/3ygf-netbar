# y-server-clientmgr · 客户机管理服务

## 定位

维护全部客户机的列表、状态与远程指令通道。服务端的「机器列表」由本服务提供。

## 技术

Go + MySQL；`machines` 表存机器 id、IP、MAC、分组、计费状态、在线状态、`last_heartbeat` 与硬件信息；进程内 `sync.Map` 缓存心跳并周期回写 MySQL；经 portal 与客户机 HTTP/JSON 通信，向收银端与管理后台暴露列表接口。

## 职责

- 机器列表：新增 / 移除 / 分组 / 改名 / 绑定 IP 与 MAC。
- 在线状态：接收客户机守护服务心跳，判定在线、离线或异常。
- 远程指令通道：锁机、结账下机、重启、消息广播、截屏。
- 硬件信息：CPU / GPU / 网卡 / 驱动版本，供无盘 PNP 与排障。
- 上机时把机位标记为占用、下机时释放；计费状态变更由计费服务消费。

## 约定

- 客户机在线状态由本服务维护；计费服务只读写计费状态字段。
- 绝不直写客户机本地磁盘；指令由客户机的 Go 守护服务执行。
- 不保存顾客身份信息。

## 已实现

`go.mod`（模块 `netbar-clientmgr`）+ `cmd/clientmgrd/main.go` + `internal/store/`。默认监听 `:9103`；配置 `y-server-clientmgr.json`（`addr`、SQLite 用 `db`、生产切 MySQL 用 `dsn`）；版本来自 `3zy-server/y-server-clientmgr/VERSION`（`GET /health` → `version`）。表：`machines`、`commands`（首次启动播种 A01/A02 演示机）。

接口：`GET /health`、`GET /api/commands/stats`（指令结果分类统计）、`GET /api/machines`（60 秒内有心跳视为在线；每台机器带 `id`/`ip`/`version`/`status`/`last_heartbeat`）、`POST /api/machines/heartbeat`（`{machine_id, ip, version}`；未知机器自动注册；`ip`/`version` 为空则保留原值；已有库经 `EnsureColumns` 自动补 `version` 列）、`POST /api/commands`（创建远程指令，可携带 `id` 与 portal 保持同步）、`GET /api/commands?machine_id=`（单机全部指令历史含结果）或 `?status=pending`（按状态过滤）、`POST /api/commands/{id}/ack`（确认）、`POST /api/commands/{id}/result`（**执行结果回写**：done / failed 加结果消息）。portal 把守护服务的机器上报（`POST /api/agent/machine`）与 checkin / heartbeat 事件作为心跳转发到这里，机器自动上线并记录客户端版本；远程指令在创建时镜像到这里（同 ID），客户机执行结果由 portald 转发回来。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
