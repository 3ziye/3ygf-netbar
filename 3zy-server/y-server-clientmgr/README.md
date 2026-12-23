# clientmgr Service

## Purpose

Maintains the list, status, and remote command channel for all client machines. The "machine list" in 3zy-server is provided by this service.

## Tech

Go + MySQL; the `machines` table stores machine id, IP, MAC, group, billing status, online status, `last_heartbeat`, and hardware info; an in-process `sync.Map` caches heartbeats and writes them back to MySQL periodically; talks to client machines over HTTP/JSON via portal, and exposes list APIs to the cashier and admin UIs.

## Responsibilities

- Machine list: add / remove / group / rename / bind IP and MAC.
- Online status: receives heartbeats from the client daemon and determines online, offline, or abnormal.
- Remote command channel: lock, check out, restart, message broadcast, screen capture.
- Hardware inventory: CPU / GPU / NIC / driver versions, for diskless PNP and troubleshooting.
- Marks a seat as occupied on check-in and releases it on check-out; billing status changes are consumed by the billing service.

## Conventions

- Online status of client machines is maintained here; the billing service only reads and writes the billing status field.
- Never write to a client's local disk directly; commands are executed by the client's Go daemon.
- Does not store customer identity information.

## Implemented

`go.mod` (module `netbar-clientmgr`) + `cmd/clientmgrd/main.go` + `internal/store/`. Listens on `:9103` by default; configured by `clientmgrd.json` (`addr`, `db` for SQLite, `dsn` to switch to MySQL); version from `3zy-server/y-server-clientmgr/VERSION` (`GET /health` → `version`). Tables: `machines`, `commands` (seeds A01/A02 demo machines on first start).

Endpoints: `GET /health`, `GET /api/commands/stats` (categorised command outcomes), `GET /api/machines` (a heartbeat within 60 seconds counts as online; each machine carries `id`/`ip`/`version`/`status`/`last_heartbeat`), `POST /api/machines/heartbeat` (`{machine_id, ip, version}`; unknown machines are auto-registered; empty `ip`/`version` keep the stored values; older databases get the `version` column automatically via `EnsureColumns`), `POST /api/commands` (create a remote command, may carry an `id` to stay in sync with portal), `GET /api/commands?machine_id=` (full command history for a machine, including results) or `?status=pending` (filter by status), `POST /api/commands/{id}/ack` (acknowledgement), `POST /api/commands/{id}/result` (**execution result write-back**: done / failed plus a result message). portald forwards the daemon's machine report (`POST /api/agent/machine`) and checkin / heartbeat events as heartbeats here, bringing machines online automatically and recording the client version; remote commands are mirrored here on creation (same ID), and client execution results are forwarded back by portald.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
