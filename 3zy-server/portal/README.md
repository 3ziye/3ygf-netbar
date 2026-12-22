# portal

## Purpose

The single server entry point for client-machine UIs (the game menu). It is not a simple forwarding gateway but a client-facing "main UI service": it aggregates the game menu, balance, products, update progress, call-staff requests, and remote command acknowledgments into one interface layer.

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
- `internal/clients/clients.go`: connection code to 3 backend programs (billingd / clientmgrd / layer3d), local HTTP/JSON with a 2-second timeout; addresses can be overridden with `NETBAR_<module>_URL`. `Snapshot()` concurrently fetches sessions and machine lists and probes layer3d; any failed module is only marked `offline`.
- `GET /api/modules` checks each module's online status; `POST /api/diskless/auth?machine_id=` lets the C++ diskless program verify seat authorization inbound.
- Client daemon integration: `POST /api/agent/events` receives checkin/heartbeat/call/order events and **persists them to an SQLite/MySQL events table** (configured by `portald.json`: `db` default `data/portald.db`, `dsn` switches to MySQL; deduplicated on retry); `GET /api/agent/events` queries them. `POST /api/agent/machine` receives the daemon's machine report `{machine_id, version}`, derives the client IP from `RemoteAddr`, and forwards `{machine_id, ip, version}` to clientmgr `POST /api/machines/heartbeat`; `idcreport.Reporter.Run` (`report-interval`, default 30s) pulls clientmgr `/api/machines` (including `version`) and reports to IDC `POST /api/server/machines` right after login and on every interval — see `docs/REPORTING.md`.
- **Event forwarding orchestration**: `checkin` → first check the member balance (billingd members); use it to start the session if a member exists, otherwise use the default balance, then create the billing session; `checkout` → after settling the billing session, deduct the actual charge from the member wallet (insufficient balance logs an error without blocking checkout); `command_result` → write the command result back to clientmgr; heartbeat-type events → clientmgr (seat comes online automatically).
- **Proxy endpoints**: `GET /api/billing/session?machine_id=` (billing proxy for the daemon to refresh live balance), `GET /api/member?account=` (member query), `POST /api/member/recharge` (recharge).
- **Remote commands**: `GET /api/agent/commands?machine_id=` delivers from the command table (fetching marks them sent), `POST /api/commands` creates commands (also syncing a copy to clientmgr with matching IDs), `POST /api/agent/commands/{id}/ack` acknowledges, `POST /api/agent/commands/{id}/result` writes back execution results (done/failed + result text), `GET /api/commands?machine_id=` queries command history (including results; clients fetch pending commands via `/api/agent/commands`).
- **Billing alert delivery**: every 30 seconds the backend pulls `billingd /api/alerts` and turns low-balance/low-time alerts into `billing_alert` commands delivered to seats. Deduplication is persisted in `alert_dispatches` (SQLite/MySQL), so a restart never re-pushes an old alert.
- **Member renewal**: after `POST /api/member/recharge` succeeds, the billing recharge reference is forwarded to `billingd /api/session/renew` to extend in-progress sessions exactly once.
- **Cashier proxy**: `/api/cashier/*` exposes machines, sessions, check-in/out/switch, member creation/recharge, and identity reporting (billingd) to `3zy-cashier`. `cashier-secret` (in `portald.json`) optionally requires `X-Cashier-Token`; `GET /api/commands/stats` returns command counts by status/action plus recent failures.
- `internal/webui/status.go` + `GET /status`: SVG connection topology + online/offline counts + cumulative requests/failures + each connection's address, probe endpoint, latency, last success, and errors, auto-refreshing every 5 seconds; `GET /api/connections` returns the same data as JSON. `internal/clients` uniformly records the status and counters of 6 connections (IDC + 3 Go modules + disklessd / cashierd inbound probes). `GET /api/connections` also reports `clients_online` (customer machines with live heartbeats). The topology is a vertical structure: data center (top) → portal center (billingd / clientmgrd drawn as its built-in business-module chips) → client (bottom; the daemon and the net-cafe client merged into one node showing the online count); diskless / cashier / game-update sit in the parallel middle row; the game-update node links to the data center as its update source.
- **Server dashboard (Electron)**: `main.js` (Electron main process, concurrent polling of portald `/api/connections`, clientmgrd `/api/machines`, layer3d `/health`; any failed source only records an error) + `renderer/` (display only). Aggregated status views with 2-second refresh; config file `portaldgui.json` or CLI `--key=value` (`portald`/`clientmgr`/`layer3d` addresses, refresh interval, timeout); `node tools/snapshot.js` for screenshot verification. Launch with `npm start` / `npx electron .` — no Go build needed. **Theme selection**: the top-right titlebar has a theme switcher with three themes — light (default, 浅色), eye-care (护眼), and dark (深色); the choice is persisted in `localStorage` (`netbar.dashboard.theme`) and implemented with CSS custom properties on `:root[data-theme]` plus a `color-scheme` switch, covering dashboard views, modals, big-screen mode, and the SVG topology. **Connection topology**: each endpoint has its own theme-matched color — silver-white IDC, teal diskless, purple portal center, orange cashier, blue game update, crimson clients — with a status LED; nodes stay static (no jitter), while the portal center shows a moving scan line and glow breathing; links use endpoint-to-portal gradients, animated flow dashes, and traveling packets; the portal center has no inner component chips or rotating rings; client machines are drawn individually (up to 3 shown in full, more than 3 shows first two + `…` + last) with the machine name centered on each screen (long names truncated with `…`). The topology SVG only re-renders when endpoint/machine data changes so CSS/SMIL animations stay continuous.
- Verified: IDC uploads 7 resource types → server sync → bootstrap aggregate delivery → file download → incremental update (0 downloads when unchanged, 1 download when 1 is added); all modules online with correct aggregated data; daemon event reporting and offline catch-up work; the status page reflects live connection counts.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
## Connections to other programs

**The topology is a star**: the client UI connects only to the local daemon `guardiand`, which then connects to this program; this program calls other programs over local HTTP/JSON; backend programs call each other directly as needed (e.g. billing calls clientmgr to lock a machine) without going through this program. This program is the sole entry point on the client side, not a hub for all server-to-server calls. All connection states are shown live on the `/status` page and turn red when unreachable.

| Target | Direction | Protocol | Purpose |
| --- | --- | --- | --- |
| Client UI menu | Inbound (via `guardiand`) | local HTTP/JSON `:19100` → server HTTP/JSON | login, menu, balance, update progress, command results |
| Cashier `cashierd` | Inbound probe | local HTTP/JSON `:19300` `/health` | cashier console health (business calls go through `/api/cashier/*`) |
| Billing `billingd` | Outbound HTTP/JSON, port 9101 | sync + push | sessions, member wallet (recharge/consume), real-name records, session renewal |
| clientmgr `clientmgrd` | Outbound HTTP/JSON, port 9103 | sync + push | client list, online status, command delivery and acknowledgment |
| Layer3 `layer3d` | Outbound HTTP/JSON, port 19220 | probe | game update cache health (layer3d pulls from IDC on its own) |
| Diskless `disklessd` | Inbound HTTP/JSON (currently the C++ client calls `POST /api/diskless/auth`) | sync | verify seat authorization before diskless boot |

**Three communication modes** (the following is the target design; the current code implements only the HTTP/JSON version of the first mode; streaming push and the event table are pending):

- Synchronous request/response (HTTP/JSON): menu queries, balance queries, orders, command delivery. Currently a 2-second timeout; results count toward connection stats.
- Server push (HTTP long polling / later WebSocket): backend programs push balance changes, update progress, and command results to this program, which then pushes them to clients.
- Persistent events (MySQL `events` table): key commands and state changes are persisted before being pushed, and replayed by event ID after reconnect. No Redis or message queue.

**Sessions and authentication** (full design: [`docs/PORTAL-AUTH.md`](../../docs/PORTAL-AUTH.md)):

- When a client logs in, this program verifies the session credential with billing, generates a session token, stores it in an in-process `sync.Map`, and writes it to the `sessions` table.
- Inter-process communication uses a fixed token from config or mTLS, with addresses pinned in local config.
- Reconnect restores the session by ID and replays unacknowledged events.

**Degradation policy**:

- When a backend is unavailable, return the last cached state and mark it "offline" without blocking other features.
- When billing is unavailable, do not allow checkin — safety first.
