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

`go.mod` (module `netbar-clientmgr`) + `cmd/clientmgrd/main.go` + `internal/store/`. Listens on `:9103` by default; data goes to SQLite (`-db data/clientmgrd.db`, transitional), pass `-dsn` to switch to MySQL. Tables: `machines`, `commands` (seeds A01/A02 demo machines on first start).

Endpoints: `GET /health`, `GET /api/machines` (a heartbeat within 60 seconds counts as online), `POST /api/machines/heartbeat` (heartbeat report; unknown machines are auto-registered), `POST /api/commands` (create a remote command, may carry an `id` to stay in sync with portal), `GET /api/commands?machine_id=` (full command history for a machine, including results) or `?status=pending` (filter by status), `POST /api/commands/{id}/ack` (acknowledgement), `POST /api/commands/{id}/result` (**execution result write-back**: done / failed plus a result message). portald forwards client checkin / heartbeat events as heartbeats here, bringing machines online automatically; remote commands are mirrored here on creation (same ID), and client execution results are forwarded back by portald.

## TODO

- [ ] `machines` table design (id, IP, MAC, group, online status, billing status, hardware info)
- [ ] Client registration and auto-discovery
- [x] Heartbeat reception and offline detection (60-second threshold, auto-register unknown machines)
- [ ] Client list API (CRUD, grouping, filtering)
- [x] Remote command persistence, per-machine delivery (pending→sent), and acknowledgement (acked)
- [x] Real command delivery channel + execution result write-back (portald → daemon pull → result written back here as done/failed)
- [ ] Command result details (failure reason categories, retry counts)
- [ ] Hardware inventory collection and reporting
- [ ] Bulk operations (group restart, group broadcast)
- [ ] In-process `sync.Map` heartbeat cache with periodic persistence
- [ ] Queue commands while offline and deliver on reconnect
