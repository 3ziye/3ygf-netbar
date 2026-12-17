# portal

## Purpose

The single server entry point for client-machine UIs (the Ebitengine game menu). It is not a simple forwarding gateway but a client-facing "main UI service": it aggregates the game menu, balance, products, update progress, call-staff requests, and remote command acknowledgments into one interface layer.

## Technology

Go + MySQL; client machines connect through the local daemon over HTTP/JSON; internally it calls billing, shop, clientmgr, game, audit, and other programs over HTTP/JSON, and also reads display data directly from MySQL. Sessions are managed in-process with `sync.Map`; no Redis. The `/status` page shows all connection states in real time.

## Responsibilities

- Game menu data aggregation: game list, categories, versions, launch args, icons, VIP visibility.
- Client sessions: login, balance, countdown, session state, checkout push.
- Entry points for product orders, call-staff, and message broadcasts.
- Display of game update progress and version-readiness status.
- Remote command relay: execution results for lock, logoff, and reboot.
- Client config and version delivery.

## Conventions

- Clients connect only to this program, never directly to other server programs.
- Only aggregate and forward; do not reimplement core logic such as billing, inventory, or downloads.
- Restore session state after reconnect; never show stale balances.
- All requests require authentication and rate limiting.

## Implemented

- This directory is the `portald` program directory, containing `go.mod` (module `netbar-server`), `cmd/portald/`, `internal/portal/`, and `bin/portald.exe`. It uses only the Go standard library and is not placed in the `3zy-server/` root.
- On startup it pulls the manifest from IDC and incrementally syncs resources to the local cache by SHA-256, syncing every 30 seconds.
- `GET /api/bootstrap?lang=` returns OEM config, current-language entries, skin list, game menu, and update list in one request.
- `GET /api/files/{id}` serves locally cached resources; `POST /api/sync` triggers a manual sync; `GET /health` reports status.
- `internal/clients/clients.go`: connection code to 6 backend programs, local HTTP/JSON with a 2-second timeout; addresses can be overridden with `NETBAR_<module>_URL`. `Snapshot()` concurrently fetches balances, products, machines, game versions, ops, and audit status; any failed module is only marked `offline`.
- `GET /api/modules` checks each module's online status; `POST /api/diskless/auth?machine_id=` lets the C++ diskless program verify seat authorization inbound.
- Client daemon integration: `POST /api/agent/events` receives checkin/heartbeat/call/order events and **persists them to an SQLite/MySQL events table** (`-db data/portald.db`, `-dsn` to switch to MySQL, deduplicated on retry); `GET /api/agent/events` queries them.
- **Event forwarding orchestration**: `checkin` → first check the member balance (shopd); use it to start the session if a member exists, otherwise use the default 28.5 yuan, then create the billing session; `checkout` → after settling the billing session, deduct the actual charge from the member balance (insufficient balance logs an error without blocking checkout); `order` → forward to shopd to create the order; `command_result` → write the command result back to clientmgr; heartbeat-type events → clientmgr (seat comes online automatically).
- **Proxy endpoints**: `GET /api/billing/session?machine_id=` (billing proxy for the daemon to refresh live balance), `GET /api/member?account=` (member query), `POST /api/member/recharge` (recharge).
- **Remote commands**: `GET /api/agent/commands?machine_id=` delivers from the command table (fetching marks them sent), `POST /api/commands` creates commands (also syncing a copy to clientmgr with matching IDs), `POST /api/agent/commands/{id}/ack` acknowledges, `POST /api/agent/commands/{id}/result` writes back execution results (done/failed + result text), `GET /api/commands?machine_id=` queries command history (including results; clients fetch pending commands via `/api/agent/commands`).
- **Billing alert delivery**: every 30 seconds the backend pulls `billingd /api/alerts` and turns low-balance/low-time alerts into `billing_alert` commands delivered to seats (each alert pushed only once).
- **IDC → game library integration**: after each IDC sync, game resources (kind=game) are batch-pushed to gamed (`/api/games/batch`), automatically updating the game library and version records.
- `internal/webui/status.go` + `GET /status`: SVG connection topology + online/offline counts + cumulative requests/failures + each connection's address, probe endpoint, latency, last success, and errors, auto-refreshing every 5 seconds; `GET /api/connections` returns the same data as JSON. `internal/clients` uniformly records the status and counters of 8 connections (IDC + 6 Go modules + diskless probe).
- **`portaldgui` server dashboard (Ebitengine GUI)**: `cmd/portaldgui/` (entry) + `internal/dashboard/` (concurrently polls portald `/api/connections`, clientmgrd `/api/machines`, layer3d `/health`; any failed source only records an error) + `internal/gui/` (rendering). Four views (switch with number keys 1-4 or by clicking tabs): ① connection topology — IDC/diskless/client daemon/portald/6-module node graph, green online / red offline, latency on edges; ② client list — seat/IP/online status/last heartbeat; ③ layer3 P2P — node info, chunk-source stats (IDC/P2P), per-game progress bars and chunk details; ④ service status — a table of all connections' latency/requests/failures/errors. Refreshes every 2 seconds; config file `portaldgui.json` (`portald`/`clientmgr`/`layer3d` addresses, refresh interval, window size, initial view); `-snapshot view.png -view N` for screenshot verification. Build output goes to `../output/portaldgui.exe`.
- Verified: IDC uploads 7 resource types → server sync → bootstrap aggregate delivery → file download → incremental update (0 downloads when unchanged, 1 download when 1 is added); all 6 modules online with correct aggregated data; after stopping `shopd` only the product list degrades to empty, other data unaffected; daemon event reporting and offline catch-up work; the status page showed 5 online / 3 offline of 8 connections, rising to 7 online after starting two more modules, with the cumulative request counter steadily increasing.

## TODO

- [x] Game menu aggregation endpoint (games in bootstrap)
- [x] Client config and version delivery (oem / skins / i18n in bootstrap)
- [x] UI layout config aggregation (`layout` in bootstrap: IDC `kind=layout` JSON → `rebuild` parse → pass through to client; keep the last valid config on parse failure)
- [x] Game update progress aggregation (update_list in bootstrap)
- [x] HTTP/JSON API definition for clients (via local daemon; WebSocket push pending)
- [x] Client session management and live balance retrieval (billing proxy endpoint; WebSocket push pending)
- [x] Product ordering and call-staff entry points (order events forwarded to shopd; call events persisted, pending workbench integration)
- [x] Remote command persistence and relay (pending→sent→acked→done/failed state machine, with result write-back and two-way sync)
- [ ] Authentication, rate limiting, and session timeout
- [ ] Cross-module transaction for member balance and billing session (currently sequential calls + error logging, not a distributed transaction)
- [ ] Persistent deduplication of billing alerts (currently an in-process map; re-pushes after restart)
- [ ] Session state recovery after reconnect
- [x] Backend module connection code and concurrent snapshots (`internal/clients/`)
- [x] Single-module failure degradation (only mark offline, do not block bootstrap)
- [x] Integration with real business logic (all modules use SQLite; checkin/checkout/heartbeat/command forwarding verified end-to-end)
- [x] Member balance integration (checkin starts session with member balance → checkout deducts actual charge, verified end-to-end 100 yuan → 99.99 yuan)
- [x] IDC → game library integration (batch push to gamed after sync, `games_synced` counter)
- [x] Billing alert delivery (`billing_alert` commands pushed to seats)
- [ ] Long-term evaluation of gRPC (currently unified HTTP/JSON for testability; no protoc toolchain locally)
- [ ] Connection-flap alerts: notify ops after N consecutive probe failures
- [ ] Status page filtering by module and connection report export (JSON/CSV)
- [ ] Configurable probe paths (currently fixed `/api/...` and `/health`)
- [ ] Inbound connection stats: daemon and diskless request counts, source IPs, and last call time
- [ ] WebSocket push of update progress (clients currently poll)
- [ ] P2P distribution and resumable downloads (currently server-side single-point download)
- [ ] Game launch command delivery to the client daemon
- [ ] Canary client upgrades: different configs by machine type/group
- [ ] Push of layout config hot updates (currently takes effect with the 30-second incremental sync, no active client notification)
- [ ] Offline fallback: keep serving from local cache when IDC is unavailable

## Connections to other programs

**The topology is a star**: the client UI connects only to the local daemon `guardiand`, which then connects to this program; this program calls other programs over local HTTP/JSON; backend programs call each other directly as needed (e.g. billing calls clientmgr to lock a machine) without going through this program. This program is the sole entry point on the client side, not a hub for all server-to-server calls. All connection states are shown live on the `/status` page and turn red when unreachable.

| Target | Direction | Protocol | Purpose |
| --- | --- | --- | --- |
| Client UI menu | Inbound (via `guardiand`) | local HTTP/JSON `:19100` → server HTTP/JSON | login, menu, balance, products, update progress, command results |
| Billing `billingd` | Outbound HTTP/JSON, port 9101 | sync + push | balance, countdown, session state, forced logoff |
| Shop `shopd` | Outbound HTTP/JSON, port 9102 | sync | member info, recharge, orders, payment results |
| clientmgr `clientmgrd` | Outbound HTTP/JSON, port 9103 | sync + push | client list, online status, command delivery and acknowledgment |
| game `gamed` | Outbound HTTP/JSON, port 9104 | sync + push | game menu, version readiness, update progress subscription |
| Diskless `disklessd` | Inbound HTTP/JSON (currently the C++ client calls `POST /api/diskless/auth`) | sync | verify seat authorization before diskless boot |
| ops `opsd` | Outbound HTTP/JSON, port 9106 | sync | network allow/block, recording-clip lookup |
| Audit `auditd` | Outbound HTTP/JSON, port 9107 | sync | real-name verification result registration, checkin/checkout reporting |

**Three communication modes** (the following is the target design; the current code implements only the HTTP/JSON version of the first mode; streaming push and the event table are pending):

- Synchronous request/response (HTTP/JSON): menu queries, balance queries, orders, command delivery. Currently a 2-second timeout; results count toward connection stats.
- Server push (HTTP long polling / later WebSocket): backend programs push balance changes, update progress, and command results to this program, which then pushes them to clients.
- Persistent events (MySQL `events` table): key commands and state changes are persisted before being pushed, and replayed by event ID after reconnect. No Redis or message queue.

**Sessions and authentication**:

- When a client logs in, this program verifies the session credential with billing, generates a session token, stores it in an in-process `sync.Map`, and writes it to the `sessions` table.
- Inter-process communication uses a fixed token from config or mTLS, with addresses pinned in local config.
- Reconnect restores the session by ID and replays unacknowledged events.

**Degradation policy**:

- When a backend is unavailable, return the last cached state and mark it "offline" without blocking other features.
- When billing is unavailable, do not allow checkin — safety first.
