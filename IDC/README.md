# IDC (primary program: idcd)

## Purpose

`idcd` is the **single primary program** of the IDC tier; one process hosts all headquarters capabilities:

1. **Resource center (formerly the update center)**: the central origin for game/software/movie/web/theme/patch resources, the first tier of the three-tier distribution system.
2. **Licensing** (formerly the license service, now merged): whether a store may open, seat count, feature modules, validity window, and offline grace.
3. **Operations reports** (formerly the reports service, now merged): cross-store business data aggregation, daily report queries, and CSV export.
4. **Remote ops** (formerly the ops service, now merged): store server health heartbeats, component status dashboard, and alert center.

> Change on 2026-12-07: the `idc/` directory was removed and the three planned modules (license service / operations reports / remote ops) were merged into this program; this directory moved to the repository root as a top-level program (alongside `3zy-server/` and `3zy-client/`).

## Technology

Go + MySQL (SQLite for transition / file-mode fallback) + a Node.js frontend; license results are cached in the store server process with no Redis dependency; reports generate CSV in Go with no ES/BI.

## Layout and conventions

All code lives in this directory: `go.mod` (module `netbar-idc`), `cmd/idcd/` (entry point), `internal/store/` (storage layer: `store.go` for resources, `entities.go` for business records, `business.go` for licensing/reports/ops), `protocol/` (protocol models shared with store servers), `schema.sql` (schema script), `web/` (React admin UI), `output/` (unified deployment artifacts: `idcd.exe` + the `idcd.json` config file; copy the whole directory to run). Store servers reference the `protocol/` package via `go.mod`'s `replace netbar-idc => ../../IDC`.

- Config file: on startup it automatically reads `idcd.json` next to the executable (or a path given by `-config`); config keys map one-to-one to CLI flags, with priority explicit CLI flag > config file > default; see `output/README.md`.

- Storage: `-dsn` or `NETBAR_MYSQL_DSN` takes priority for production MySQL; when empty, SQLite is used (`-db data/idcd.db`); `-db ""` selects file fallback (`meta.json` + `files/` + `kv.json`).
- Auth: admin `POST /api/login` + `X-Admin-Token`; store servers `POST /api/server/login` (pre-shared secret) + `X-Server-Token`.
- Admin UI top-level menus (13): Overview / UI Theme / OEM Config / Internet-Cafe Marketing / Game Resources / Menu List / Patch Manager / 3zy-server / layer3 / **License Manager** / **Operations Reports** / **Remote Ops** / System & Tools.

## Resource code APIs (implemented)

- `GET /api/resources/by-code?code=` — all versions sharing a stable readable code (case-insensitive).
- `POST /api/resources/bulk-import` (admin) — register URL-based resources in one batch with explicit codes; file-backed resources must still use `POST /api/resources`. Set `overwrite: true` to update an existing code's entry; conflicts and invalid rows are reported per item without aborting the batch.
- `GET /api/resources/code-audits?code=` (admin) — creation/import/update history (newest first, capped at 500 entries, stored in the shared KV table so it works in MySQL/SQLite/file modes).
- Uploads and metadata edits automatically record an audit entry. Legacy rows without a code are backfilled on startup; the generator derives its alphabet length from the character table to avoid index errors.

## Licensing (merged, implemented)

- Data: `LicenseRecord` (KV `lic:<serverID>`) — store name, seat count, feature modules (billing/shop/game/diskless/ops/audit), start/end dates, offline grace days, machine fingerprint binding, and status.
- Admin APIs: `GET/POST /api/licenses`, `DELETE /api/licenses/{serverID}` (all require an admin token).
- Store check: `POST /api/server/license/check` (X-Server-Token) → `LicenseCheckResult`. Rules: reject when unlicensed/disabled/fingerprint mismatch/not yet valid; allow within the validity window; after expiry, allow during `grace_days` with a renewal notice; reject once past the grace period.
- Store side: portald checks on startup and every 30 minutes, caching the result in `Reporter.License()`; `GET /api/license` exposes it.

## Operations reports (merged, implemented)

- Data: `StoreDailyStats` (KV `stats:<serverID>:<date>`) — session count/revenue, shop/top-up revenue, new/active members, session hours, seat count; store reports overwrite idempotently.
- Store reporting chain: billingd and shopd each expose `GET /api/stats/daily?date=`; portald aggregates every 6 hours and reports via `POST /api/server/stats` (no report on days with no data).
- HQ APIs: `GET /api/reports/stats?server_id&from&to`, `GET /api/reports/summary?from&to` (cross-store summary), `GET /api/reports/export.csv` (with BOM, opens directly in Excel).

## Remote ops (merged, implemented)

- Data: `OpsHeartbeat` (KV `ops:<serverID>`) — CPU/memory/disk/network metrics + component health (up/degraded/down).
- Store reporting chain: portald normalizes module-to-hub connection status every minute and POSTs to `/api/server/heartbeat`.
- HQ APIs: `GET /api/ops/status` (dashboard: servers + health status + latest heartbeat + license summary), `GET /api/ops/alerts` (alerts).
- Alert rules: server with no heartbeat for >15 min (critical), component down (critical), <20GB disk free (warn), license expiring within 7 days (warn), license expired (critical).
- Conventions: manage servers and infrastructure only, never remotely control customer machines; staged rollout/rollback of config delivery, notification channels, and audit trails are follow-up TODOs.

## End-to-end verification (2026-12-07)

- Licensing: issue → server login → check passes; expired + 7-day grace → allowed with notice; expired with no grace → rejected; unlicensed store → rejected.
- Ops: real portald heartbeats reach IDC, component health billingd/shopd/clientmgrd=up, a stopped module triggers a `component_down` alert.
- Reports: daily report → summary (35 sessions / CNY 860.5 / 96.5 h / 4.02% occupancy) → CSV export (with BOM, Chinese renders correctly).

## 4399 resource crawler (idcspider)

`cmd/idcspider` scrapes games from https://www.4399.com/, parses list pages (`/flash_fl/{category}_{page}.htm`) and detail pages (`/flash/{id}.htm`), downloads covers/thumbnails into `output/spider-assets/{category}/`, then calls the IDC API to store them directly.

```bash
# Run from IDC/output (idcd must be running)
./idcspider.exe -cats "2:动作,4:射击,5:益智,12:休闲" -pages 1 -limit 15 -sleep 350
./idcspider.exe -cats "2:动作" -pages 1 -limit 5 -dry-run   # parse/download only, no DB write
```

- `-cats` category ID:name (comma-separated); `-pages` list pages per category; `-limit` max stored entries per category; `-sleep` request interval in ms; `-dry-run` dry run; `-api` IDC address (default `http://127.0.0.1:19000`); `-out` asset directory.
- Pages are GB2312 encoded; the program converts to UTF-8 with `golang.org/x/text/encoding/simplifiedchinese`; UA spoofing + rate limiting.
- Scraped fields: game name, category, description, developer (4399), cover/thumbnail, `_strGamePath` direct-play URL (`game_url`), detail page URL (`target`), and auto tags (category + online game + file size).
- Resource code is `GAME-4399{game ID}`; reruns are idempotent (upsert by ID); the report is written to `spider-assets/spider-report.json`.
- Verified: 60 games from 4 categories stored, 53 with direct-play URLs, 60 with tags, covers downloaded successfully; portald and client menus both synced.
- Simulated left-menu config: `PUT /api/config/layout` delivers the `sidebar` array, each item with `id` (unique selection state), `category`, and `filter_cats` (actual resource categories, e.g. popular games = [动作,射击,益智,休闲]). This avoids multiple menus sharing a category highlighting together and gives each item matching content.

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
- Delivery chain: `GET /api/manifest` carries `menu_tree` → portald caches and merges into `bootstrap.menu_tree` → guardiand passes it through unchanged → the client renders by type.
- The IDC admin UI's "Menu List" page supports graphical CRUD for all three kinds; demo menus are seeded on first startup (one of each kind), never overwriting existing data.

## TODO

统一待办见 [TODO.md](../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
