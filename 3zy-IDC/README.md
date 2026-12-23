# IDC (primary program: 3zy-IDC)

## Purpose

`3zy-IDC` is the **single primary program** of the IDC tier; one process hosts all headquarters capabilities:

1. **Resource center (formerly the update center)**: the central origin for game/software/movie/web/theme/patch resources, the first tier of the three-tier distribution system.
2. **Licensing** (formerly the license service, now merged): whether a store may open, seat count, feature modules, validity window, and offline grace.
3. **Operations reports** (formerly the reports service, now merged): cross-store business data aggregation, daily report queries, and CSV export.
4. **Remote ops** (formerly the ops service, now merged): store server health heartbeats, component status dashboard, and alert center.

> Change on 2026-12-07: the `idc/` directory was removed and the three planned modules (license service / operations reports / remote ops) were merged into this program; this directory moved to the repository root as a top-level program (alongside `3zy-server/` and `3zy-client/`).

## Technology

Go + MySQL (SQLite for transition / file-mode fallback) + a Node.js frontend; license results are cached in the store server process with no Redis dependency; reports generate CSV in Go with no ES/BI.

## Layout and conventions

All code lives in this directory: `go.mod` (module `netbar-idc`), `cmd/idcd/` (entry point), `internal/store/` (storage layer: `store.go` for resources, `entities.go` for business records, `business.go` for licensing/reports/ops), `protocol/` (protocol models shared with store servers), `schema.sql` (schema script), `web/` (React admin UI), `output/` (unified deployment artifacts: `3zy-IDC.exe` + the `idcd.json` config file; copy the whole directory to run). Store servers reference the `protocol/` package via `go.mod`'s `replace netbar-idc => ../../IDC`.

- Config file: `idcd.json` next to the executable (or `-config <path>`); all settings live in JSON (no other CLI flags). `3zy-IDC.exe` embeds the built admin web (`3zy-IDC/web/dist`, `//go:embed`), so no web files are needed on disk at runtime.

- Storage: `dsn` in `idcd.json` (or `NETBAR_MYSQL_DSN`) selects production MySQL; when empty SQLite is used (`db`, default `data/idcd.db`); `db: ""` selects file fallback (`meta.json` + `files/` + `kv.json`). Version comes from `3zy-IDC/VERSION` (`GET /health` → `version`).
- Auth: admin `POST /api/login` + `X-Admin-Token`; store servers `POST /api/server/login` (pre-shared secret) + `X-Server-Token`.
- Admin UI top-level menus (9): Overview / 游戏与菜单 (Games & Menus, includes resource center) / 特殊资源 (Special Resources: update packages for idc/server/layer3/diskless/client/cashier, client patches, marketing config placeholder — see `docs/SPECIAL-RESOURCES.md`) / 网吧服务端 (Store Server) / 游戏分发 (Game Distribution) / **License Manager** / **Operations Reports** / **Remote Ops** / System & Tools. (The former UI Theme / OEM Config / Internet-Cafe Marketing / Game Resources / Menu List / Patch Manager menus were merged or removed.)

## Resource code APIs (implemented)

- `GET /api/resources/by-code?code=` — all versions sharing a stable readable code (case-insensitive).
- `POST /api/resources/bulk-import` (admin) — register URL-based resources in one batch with explicit codes; file-backed resources must still use `POST /api/resources`. Set `overwrite: true` to update an existing code's entry; conflicts and invalid rows are reported per item without aborting the batch.
- `GET /api/resources/code-audits?code=` (admin) — creation/import/update history (newest first, capped at 500 entries, stored in the shared KV table so it works in MySQL/SQLite/file modes).
- Uploads and metadata edits automatically record an audit entry. Legacy rows without a code are backfilled on startup; the generator derives its alphabet length from the character table to avoid index errors.

## Licensing (merged, implemented)

- Data: `LicenseRecord` (KV `lic:<serverID>`) — store name, seat count, feature modules (billing/shop/game/diskless/ops/audit), start/end dates, offline grace days, machine fingerprint binding, and status.
- Admin APIs: `GET/POST /api/licenses`, `DELETE /api/licenses/{serverID}` (all require an admin token).
- Store check: `POST /api/server/license/check` (X-Server-Token) → `LicenseCheckResult`. Rules: reject when unlicensed/disabled/fingerprint mismatch/not yet valid; allow within the validity window; after expiry, allow during `grace_days` with a renewal notice; reject once past the grace period.
- Store side: portal checks on startup and every 30 minutes, caching the result in `Reporter.License()`; `GET /api/license` exposes it.

## Operations reports (merged, implemented)

- Data: `StoreDailyStats` (KV `stats:<serverID>:<date>`) — session count/revenue, shop/top-up revenue, new/active members, session hours, seat count; store reports overwrite idempotently.
- Store reporting chain: y-server-cashier exposes `GET /api/stats/daily?date=`; portal aggregates every 6 hours and reports via `POST /api/server/stats` (no report on days with no data).
- HQ APIs: `GET /api/reports/stats?server_id&from&to`, `GET /api/reports/summary?from&to` (cross-store summary), `GET /api/reports/export.csv` (with BOM, opens directly in Excel).

## Remote ops (merged, implemented)

- Data: `OpsHeartbeat` (KV `ops:<serverID>`) — CPU/memory/disk/network metrics + component health (up/degraded/down).
- Store reporting chain: portal normalizes module-to-hub connection status every minute and POSTs to `/api/server/heartbeat`.
- Client machine reporting: portal reports the machine list (machine id, IP, client version, status, last seen) to `POST /api/server/machines` (`ServerReport`, `X-Server-Token`); `ReplaceMachines` overwrites `mach:<serverID>:<machineID>` and updates the server record's `last_sync` / `machine_n`. HQ APIs: `GET /api/servers` and `GET /api/servers/{id}` (`ServerDetail` incl. `machines`); the admin UI 「网吧服务端 → 查看客户机」 shows 客户端版本. Full chain: `docs/REPORTING.md`.
- HQ APIs: `GET /api/ops/status` (dashboard: servers + health status + latest heartbeat + license summary), `GET /api/ops/alerts` (alerts).
- Alert rules: server with no heartbeat for >15 min (critical), component down (critical), <20GB disk free (warn), license expiring within 7 days (warn), license expired (critical).
- Conventions: manage servers and infrastructure only, never remotely control customer machines; staged rollout/rollback of config delivery, notification channels, and audit trails are follow-up TODOs.

## End-to-end verification (2026-12-07)

- Licensing: issue → server login → check passes; expired + 7-day grace → allowed with notice; expired with no grace → rejected; unlicensed store → rejected.
- Ops: real portal heartbeats reach IDC, component health billingd/clientmgrd/layer3d=up, a stopped module triggers a `component_down` alert.
- Reports: daily report → summary (35 sessions / CNY 860.5 / 96.5 h / 4.02% occupancy) → CSV export (with BOM, Chinese renders correctly).

## Game resource crawler (idcspider)

The crawler is now its own module under `tools/`: `tools/idcspider/` (previously `IDC/cmd/idcspider`). It crawls 4399 and 17yoo into the repo-root `tools/spider/`, and imports into 3zy-IDC separately.

```bash
# From repo root; see docs/GAME-RESOURCE-FORMAT.md for the schema and flags
./scripts/spider.sh              # crawl + import (sync)
./scripts/spider.sh crawl -source 4399,17yoo -pages 1 -limit 15
./scripts/spider.sh import -idc http://127.0.0.1:19000
```

- Crawl only writes `tools/spider/<source>/games.json` + `assets/`; it never calls idcd. Import (`-import`) reads `games.json`, copies assets to `IDC/output/spider-assets/<source>/`, and POSTs to `/api/resources` (upsert by `code`).
- Politeness: one HTTP client/timeout for pages and assets, one `-sleep` interval between requests, one retry on failure; list pages are GBK-decoded via `golang.org/x/text`.

### Menu tree storage design (three top-level menu kinds)

A top-level menu can be "group → submenu → game list", "direct game list", or "web page"; all use the menu tree storage so new kinds need no schema change:

| Level | Storage | Key fields |
| --- | --- | --- |
| One row per node | `idc_kv` table, key = `menu:node:{id}`, value = `MenuNode` JSON | `id` / `parent_id` / `type` / `label` / `icon` / `sort_order` / `enabled` |
| Top-level group | `type=group`, empty `parent_id` | Child nodes point to it via `parent_id`; `Children` are the delivered submenus |
| Submenu list | `type=list`, `parent_id=<top-level ID>` | `filter_cats` (filter by resource category) / `game_ids` (explicit resource IDs, takes precedence) |
| Top-level list | `type=list`, empty `parent_id` | Same as above, shows the game grid directly, no submenu |
| Top-level web | `type=web`, empty `parent_id` | `target` (URL) / `display_mode` (`browser` opens the system browser / `iframe` embeds in the content area) |

- APIs: `GET /api/menu` (returns `tree` + flat `nodes`), `POST /api/menu` (insert/update a node, admin token required), `DELETE /api/menu/{id}` (cascading subtree delete).
- Delivery chain: `GET /api/manifest` carries `menu_tree` → portal caches and merges into `bootstrap.menu_tree` → guardian passes it through unchanged → the client renders by type.
- The IDC admin UI's "Menu List" page supports graphical CRUD for all three kinds; demo menus are seeded on first startup (one of each kind), never overwriting existing data.


