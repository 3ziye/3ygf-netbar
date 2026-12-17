# netbar — Internet Cafe Software Engineering

## Overview

An all-in-one software suite for internet cafes, cyber cafes, and esports venues. It is split into four parts by deployment location: IDC upstream services (the multi-store central hub, with a **single main program `IDC/idcd`** — Go + MySQL backend and Node.js frontend, with a built-in resource center, licensing, operations reports, and remote O&M), 3zy-server (the single-store hub, made up of 9 independent programs), 3zy-client (customer machines: UI + guardian service + patcher), and 3zy-cashier (front-desk card issuance, top-ups, and police ID verification). It covers billing, shop, game, clientmgr, layer3, diskless, ops, and real-name auditing.

## Shared Technical Conventions

- Server and client logic: **Go** (background services / Windows services).
- UI: **Ebitengine (a Go game engine)** for rich visuals; it shares the Go stack with the guardian service and ships as a single-file exe. UI only — no security logic.
- Databases: **MySQL only** (utf8mb4 + InnoDB); no Redis, MongoDB, or ES. In-process state uses Go `sync.Map`; cross-module events use MySQL event tables. **When MySQL is unavailable on the machine, use SQLite as a stopgap** (decided 2026-12-04: modernc.org/sqlite is a pure-Go driver with no CGO; every program defaults to SQLite via `-db` and switches seamlessly to MySQL with `-dsn`; the schema dialect is compatible with the same CREATE TABLE statements; shared open logic lives in `3zy-server/common`).
- Communication: HTTP/JSON end to end; every API can be tested with curl. The IDC backend serves HTTP/JSON to the frontend (Vite dev proxy); server processes talk over local loopback HTTP/JSON (2-second timeout); the customer-machine UI only connects to the local guardian service `guardiand` (`127.0.0.1:19100`), which in turn connects to `portald`. The `portald` `/status` page shows the live connection topology and connection counts.
- **Resource codes**: Every resource, config, and patch carries a stable, readable, shareable code in the format `<prefix>-<8 human-readable characters>`, with prefixes `GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`. The internal `id` is still used for file and version lookup; `code` is used for cross-module communication and troubleshooting, and is passed through by IDC → portald → guardiand → UI, gamed, layer3d, and patchd.
- Diskless: **C++** implements PXE/iSCSI, images, and differential write-back; the virtual disk driver requires WDK development and EV code signing.
- Gateway, surveillance, and real-name auditing: use mature off-the-shelf products (iKuai/ROS/OpenWrt, Hikvision/Dahua NVRs, and the locally designated audit system); Go only handles API integration.

## A Working End-to-End Path

The IDC frontend and backend (Go + MySQL / Node.js) handle resource upload and management → server program skeletons, with portal connecting to all modules concurrently and aggregating them → the customer-machine Go guardian service (local API + sessions + event queue) → the Ebitengine game menu / skinning / i18n / OEM + login heartbeat. In SQLite mode the whole flow works even without MySQL on the machine (including a real billing loop). See `docs/RUNNING.md` for details.

- IDC: `IDC/cmd/idcd` (**the only IDC main program**: resource center + licensing + operations reports + remote O&M; MySQL storage with SQLite/file fallback; upload/manifest/delete/file download; license validation/daily report aggregation/O&M alerts), and `IDC/web` (Node.js + Vite + React admin UI, 13 top-level menus). The old `idc/` directory (update center / licensing / operations reports / remote O&M) was merged and removed on 2026-12-07; the program directory is now named `IDC/`.
- Server: `3zy-server/portal/cmd/portald` (sync + concurrent connections to 6 modules + bootstrap aggregation + reverse diskless authorization API); runnable skeletons exist for billing, shop, clientmgr, game, ops, and audit; diskless is a C++ skeleton.
- Code lives in the planned directories: each program has its own `go.mod`, not in the roots of `idc/`, `3zy-server/`, or `3zy-client/`.
- Client: `3zy-client/ui` (Go + Ebitengine) only connects to `guardiand` in `guardian/` (`127.0.0.1:19100` + token); see `guardian/protocol.md` for the local protocol. All three client programs output to `3zy-client/output/`, each with a matching JSON config file (config precedence: command line > config file > defaults).
- Verified: the IDC frontend pages and static assets are served by the Go backend → 7 resource types uploaded → 7 synced on the first run → bootstrap aggregation and delivery → Chinese/English switching → file download → incremental update (0 downloads when nothing changed; 1 new item downloads only 1) → all 6 modules online with correctly aggregated data → stopping one module only degrades its own data to empty → guardian authentication / login / heartbeat / whitelist / commands / event reporting and offline catch-up.

## Four Parts and Modules

| Part | Directory | Role |
| --- | --- | --- |
| IDC | `IDC` | **The only IDC main program `idcd`**: resource center (game origin, SHA-256 manifests, first tier of three-tier distribution) + licensing (per-seat store licenses, validity periods, offline grace) + operations reports (cross-store revenue / occupancy / CSV) + remote O&M (health heartbeats, component dashboards, alerts) |
| Server | `3zy-server/portal` | `portald`: the single connection point for the customer-machine game menu, aggregating multiple capabilities |
| Server | `3zy-server/billing` | `billingd`: check-in/check-out, timed charging |
| Server | `3zy-server/shop` | `shopd`: members, top-ups, products, payments |
| Server | `3zy-server/clientmgr` | `clientmgrd`: client machine list, status, remote commands |
| Server | `3zy-server/game` | `gamed`: game library management + download + P2P distribution |
| Server | `3zy-server/layer3` | `layer3d`: chunked download of IDC game zips, resumable transfers, node P2P, progress reporting |
| Server | `3zy-server/diskless` | `disklessd`: PXE/iSCSI, images and write-back (C++) |
| Server | `3zy-server/ops` | `opsd`: gateway traffic control + NVR surveillance integration |
| Server | `3zy-server/audit` | `auditd`: real-name verification results, regulatory reporting |
| Customer machine | `3zy-client/ui` | Lock screen, game menu, animations (Ebitengine) |
| Customer machine | `3zy-client/guardian` | Heartbeat, anti-billing-evasion, remote commands |
| Customer machine | `3zy-client/patcher` | `patchd`: scheduled patch downloads, zip verification and extraction, P2P sharing between customer machines |
| Front desk | `3zy-cashier` | Card issuance, top-ups, products, police ID verification |

## Overall TODO

### Phase 1: Disked Closed Loop (Get This Working First)

- [ ] MySQL table creation: `members`, `update_manifest`, `game_categories`, `game_versions`, `game_menu` (the rest — `sessions` / `transactions` / `billing_rules` / `products` / `orders` / `machines` / `commands` / `audit_logs` / `events` / `games` — are already created in SQLite mode)
- [ ] Unified startup / config / logging / auth for the 8 server programs
- [x] 7 Go program skeletons + the C++ diskless skeleton created; `portald` and the connection code for every module are complete
- [x] Code stored in the planned directories: each program has its own `go.mod`; IDC consolidated into a single main program in the root `IDC/` (the old four `idc/` modules were merged)
- [x] portal: single connection point and menu aggregation for customer machines
- [ ] Billing: check-in / check-out / machine switch, transactional row locks, ticker-based periodic charging
- [ ] Member top-ups, product orders, payment callbacks, and reconciliation
- [ ] clientmgr: client machine list, heartbeats, remote command channel
- [x] Ebitengine game menu prototype (connects to portal via the local guardian service; lock screen and real login still to come)
- [ ] Cashier: card issuance / top-up / checkout loop and ID verification
- [ ] ops: allow network access on check-in, cut it on check-out
- [ ] Audit integration: report real-name verification results and internet-use records

### Phase 2: Content Distribution

- [x] IDC update center and manifest format defined
- [x] Server-side layer3 `layer3d`: chunked download of IDC game zips, SHA-256 verification, resumable downloads, inter-node P2P, launch config and progress reporting (verified on two nodes)
- [x] Customer-machine patcher `patchd`: patch config polling, zip verification and extraction, P2P sharing between customer machines (verified on two nodes)
- [ ] game `gamed`: HTTP Range chunking, SHA-256 verification
- [ ] P2P tracker and LAN sharing of game packages between customer machines
- [ ] Resumable downloads, rate limiting, pre-caching of popular games
- [ ] Launch the game library, categories, versions, and menu
- [ ] Polish in-UI update progress and game menu display

### Phase 3: Diskless

- [ ] Technology choice: build our own virtual disk driver or base it on an open-source iSCSI target
- [ ] DHCP/TFTP/iPXE boot (BIOS + UEFI)
- [ ] iSCSI target, base image, differential write-back, cache scheduling
- [x] Pre-boot seat license check (`disklessd` → `portald/api/diskless/auth`, skeleton)
- [ ] Stress test 200 concurrent boots (write-back IOPS, 10 Gbps uplink)
- [ ] EV signing of our own driver

### Phase 4: Multi-Store Chains

- [x] IDC licensing module (issuance / validation / grace / fingerprint-binding fields; portald renews every 30 minutes)
- [x] IDC operations reporting module (per-store daily report upload / cross-store aggregation / CSV export)
- [x] IDC remote O&M module (health heartbeats / component dashboard / alert derivation)
- [ ] Signed license tokens and automatic machine fingerprint collection; proactive push on changes
- [ ] Daily / weekly / monthly report templates and peak-hour trend charts; HQ vs. store data permission isolation
- [ ] Alert notification channels (WeCom / email), canary config rollout and rollback, audit trail for O&M actions

### Completed (Vertical Slice)

- [x] IDC resource upload and management (five resource types + SHA-256 manifest + delete)
- [x] IDC backend Go + MySQL storage (`schema.sql` + auto table creation + file fallback mode)
- [x] IDC frontend Node.js + Vite + React admin UI (served by the Go backend)
- [x] Server-side layer3 incremental sync + bootstrap aggregation API
- [x] `portald` concurrent connections to 6 backend modules + single-module failure degradation
- [x] 6 Go business module skeletons + C++ diskless authorization skeleton
- [x] Customer-machine local protocol defined (login / heartbeat / balance / commands / update progress + token auth)
- [x] Go guardian service skeleton: `guardiand` local API + session state machine + event queue + offline catch-up
- [x] Ebitengine UI integrated with the local guardian service: login, balance countdown, heartbeat, game launch validation, broadcast acknowledgments
- [x] `portald` connection status page `/status` and API `/api/connections`: topology, online count, latency, errors, cumulative request count
- [x] Client Ebitengine game menu + skinning + themes + OEM + i18n
- [x] IDC admin login, theme library / patch management / 3zy-server management / layer3 top-level menus, and overview preview
- [x] `portald` logs in to IDC and periodically reports store info and the client machine list
- [x] IDC consolidated into a single main program in the root: licensing (issuance / grace validation), operations reports (billingd/shopd daily report upload + aggregation / CSV), and remote O&M (portald heartbeat + component health + alert derivation) verified end to end
- [x] End-to-end verification of the three-tier chain

### New TODOs (Found During This Implementation)

- [ ] End-to-end auth: upload APIs, bootstrap, and file downloads are all unauthenticated
- [ ] Chunk-level incremental updates (currently whole-file granularity, so large game updates use a lot of bandwidth)
- [ ] P2P distribution (currently a single server point; concurrent downloads from many machines are heavy)
- [ ] Resumable downloads and retries (currently a dropped connection requires a full re-download)
- [ ] WebSocket push for update progress (the client currently polls bootstrap)
- [x] MySQL persistence implemented (file mode is only a local fallback)
- [ ] Resource review and canary release (uploads need review before entering the manifest)
- [ ] Skin preview thumbnails and theme covers (IDC theme resources)
- [ ] Deliver game launch commands to the customer-machine guardian service
- [ ] Offline fallback: server keeps serving from local cache when IDC is unavailable
- [ ] Per-store config isolation (OEM / skin / language delivered per store)
- [ ] Verify MySQL in a real environment (local port 3306 handshake fails; currently verified using file fallback mode)
- [ ] Node.js frontend auth and operation logs (APIs are currently unauthenticated)
- [ ] Long-term evaluation of gRPC / mTLS (HTTP/JSON is used uniformly for testability; no protoc locally, so not implemented yet)
- [ ] Connection flap alerts: notify the ops program after N consecutive failed probes of a module
- [ ] Inbound connection stats: count active requests and source IPs from the guardian service and diskless program
- [x] All business modules connected to SQLite; demo data replaced with real billing / products / machines / audit / game library data (`-dsn` switches to MySQL; end-to-end verified)
- [ ] Verify the production switch to MySQL and the SQLite→MySQL data migration script
- [ ] Verify the C++ diskless build (no g++ locally; only source and CMakeLists completed)
- [x] Member balance wired up (checkin opens a session with the member balance → checkout deducts actual charges; end-to-end verified; cross-module transactions are still sequential calls)
- [x] Billing charge details persisted by ticker (one `billing_details` row per minute) + balance/time alerts (`alerts` → portald issues `billing_alert` commands)
- [ ] Time-of-day / membership-tier / private-room rates and cap rules (`billing_rules` table already created)
- [x] shopd payment callback loop (`POST /api/orders/{id}/pay` idempotent callback + fulfillment API + balance channel linked to the member balance; real WeChat/Alipay integration still to come)
- [x] auditd reporting worker (periodic queue consumption + 3 retries on failure + status stats, dual HTTP/file targets; real regulatory API still to come)
- [x] gamed game library linked to IDC game resources (batch push to `/api/games/batch` after sync; versions recorded in `game_versions`)
- [x] Remote command results written back to clientmgrd (pending→sent→acked→done/failed + result text, with consistent IDs on both sides)
- [ ] SQLite concurrent-write evaluation (single-connection writer): decide whether to switch to MySQL early after peak-load testing
- [ ] Production switch to MySQL: first migrate data with `common/cmd/dbmigrate`, then point each program's `-dsn` at MySQL (migration script is ready; awaiting a real-environment dry run)
- [ ] Database file backup strategy (periodic snapshots of SQLite WAL files)
- [ ] Cross-module transactions for membership and billing (currently sequential calls + logging on failure; needs compensation or Saga)
- [ ] Renewal flow: automatically extend an in-progress session after a member tops up
- [ ] Persisted deduplication of billing alerts (currently an in-process map in portald, so alerts are re-pushed after a restart)
- [ ] Link product orders to the member balance (full scenario of deducting the member balance automatically after order payment)
- [ ] Build the cashier UI (Ebitengine): card issuance / top-up / real-name verification UI
- [ ] Show the member balance and a top-up entry in the customer-machine UI (currently only the session balance is shown)
- [ ] Categorized stats on command results and failure alerts
- [ ] Implement membership-tier discounts and points rules
- [ ] `layer3d`: chunk-level hashes, multi-source concurrent P2P, download rate limiting, and cache cleanup
- [ ] `patchd`: integrate with the real `portald` proxy chain, report application results, and support delta patches
- [ ] Verify `layer3d` / `patchd` in production MySQL mode (`-dsn` is already supported; currently verified with SQLite locally)
- [ ] Resource code APIs: lookup by code, bulk import, and change audit, so we no longer rely only on internal `id`s for communication
- [ ] Consistent code references: make ad targets, patch-to-game links, and menu layout all reference codes
- [ ] Client search supports filtering by resource code; long-press / detail dialogs show a code QR image
- [ ] Media resource playback chain (local player / URL playback page, categories and popularity stats)
- [ ] Block startup when portald license validation fails (currently it only validates and logs the result, without blocking local services)
- [ ] Backfill of daily operations reports (recover data for periods when a store was offline)

## Risks and Constraints

- Closing the UI must not bypass billing: lock-screen logic must live in the always-on Go service.
- Customer machines only connect to portal; backend program changes stay transparent to the client.
- ID verification must happen at the cashier; no offline pass-through is allowed when the network is down.
- Using MySQL only limits multi-node horizontal scaling; start with a single store and a single node.
- The diskless driver has the longest lead time, so implement it last.
- Real-name auditing must integrate with the locally designated system; it cannot be replaced with an in-house solution.
- Video recordings are stored on the NVR; MySQL only stores index metadata.
