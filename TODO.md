# TODO — 统一待办清单

> 规则（2026-12-17 起）：全项目待办只维护在本文件，各模块 README 不再保留 TODO 区块。
> 条目来源：原根 README「Overall TODO」+ 各模块 README 的 TODO 区块；已完成项以 [x] 保留作记录。

## Overall TODO

### Phase 1: Disked Closed Loop (Get This Working First)

- [ ] MySQL table creation: `update_manifest`, `game_categories`, `game_menu` (`members` is already created by shopd; `sessions` / `transactions` / `billing_rules` / `products` / `orders` / `machines` / `commands` / `audit_logs` / `events` / `games` are already created in SQLite mode)
- [ ] Unified startup / config / logging / auth for the 8 server programs (config loading is unified via `common/config`; logging and auth remain)
- [x] 7 Go program skeletons + the C++ diskless skeleton created; `portald` and the connection code for every module are complete
- [x] Code stored in the planned directories: each program has its own `go.mod`; IDC consolidated into a single main program in the root `IDC/` (the old four `idc/` modules were merged)
- [x] portal: single connection point and menu aggregation for customer machines
- [x] Billing: check-in / check-out / machine switch, transactional row locks, ticker-based periodic charging
- [x] Member top-ups, product orders, payment callbacks (reconciliation reports still to come)
- [x] clientmgr: client machine list, heartbeats, remote command channel (machines auto-registration on heartbeat, command state machine with result write-back, offline queueing)
- [x] Ebitengine game menu prototype (connects to portal via the local guardian service; lock screen and real login still to come)
- [x] Cashier: card issuance / top-up / checkout / machine switch and ID verification (`3zy-cashier/cmd/cashierd`)
- [x] ops: allow network access on check-in, cut it on check-out (portald checkin/checkout + cashier proxy now call opsd allow/deny; real gateway API integration remains)
- [ ] Audit integration: report real-name verification results and internet-use records (both now archived in auditd via portald; the real regulator API integration remains)

### Phase 2: Content Distribution

- [x] IDC update center and manifest format defined
- [x] Server-side layer3 `layer3d`: chunked download of IDC game zips, SHA-256 verification, resumable downloads, inter-node P2P, launch config and progress reporting (verified on two nodes)
- [x] Customer-machine patcher `patchd`: patch config polling, zip verification and extraction, P2P sharing between customer machines (verified on two nodes)
- [ ] game `gamed`: HTTP Range chunking, SHA-256 verification
- [ ] P2P tracker and LAN sharing of game packages between customer machines
- [ ] Resumable downloads, rate limiting, pre-caching of popular games (layer3d resumable transfers verified; rate limiting and pre-caching remain)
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
- [ ] WebSocket push for update progress (the client currently polls bootstrap)
- [x] MySQL persistence implemented (file mode is only a local fallback)
- [ ] Resource review and canary release (uploads need review before entering the manifest)
- [ ] Skin preview thumbnails and theme covers (IDC theme resources)
- [ ] Deliver game launch commands to the customer-machine guardian service
- [ ] Offline fallback: server keeps serving from local cache when IDC is unavailable
- [ ] Per-store config isolation (OEM / skin / language delivered per store)
- [ ] Verify MySQL in a real environment (local port 3306 handshake fails; currently verified using file fallback mode)
- [ ] Node.js frontend auth and operation logs (admin token exists but upload/file routes are not covered; operation logs not implemented)
- [ ] Long-term evaluation of gRPC / mTLS (HTTP/JSON is used uniformly for testability; no protoc locally, so not implemented yet)
- [ ] Connection flap alerts: notify the ops program after N consecutive failed probes of a module
- [ ] Inbound connection stats: count active requests and source IPs from the guardian service and diskless program
- [x] All business modules connected to SQLite; demo data replaced with real billing / products / machines / audit / game library data (`-dsn` switches to MySQL; end-to-end verified)
- [ ] Verify the production switch to MySQL and the SQLite→MySQL data migration script
- [ ] Verify the C++ diskless build (no g++ locally; only source and CMakeLists completed)
- [x] Member balance wired up (checkin opens a session with the member balance → checkout deducts actual charges; end-to-end verified; cross-module transactions are still sequential calls)
- [x] Billing charge details persisted by ticker (one `billing_details` row per minute) + balance/time alerts (`alerts` → portald issues `billing_alert` commands)
- [x] Time-of-day / membership-tier / private-room rates and cap rules (`pricing_rules`; rate locked into the session at check-in)
- [x] shopd payment callback loop (`POST /api/orders/{id}/pay` idempotent callback + fulfillment API + balance channel linked to the member balance; real WeChat/Alipay integration still to come)
- [x] auditd reporting worker (periodic queue consumption + 3 retries on failure + status stats, dual HTTP/file targets; real regulatory API still to come)
- [x] gamed game library linked to IDC game resources (batch push to `/api/games/batch` after sync; versions recorded in `game_versions`)
- [x] Remote command results written back to clientmgrd (pending→sent→acked→done/failed + result text, with consistent IDs on both sides)
- [ ] SQLite concurrent-write evaluation (single-connection writer): decide whether to switch to MySQL early after peak-load testing
- [ ] Production switch to MySQL: first migrate data with `common/cmd/dbmigrate`, then point each program's `-dsn` at MySQL (migration script is ready; awaiting a real-environment dry run)
- [ ] Database file backup strategy (periodic snapshots of SQLite WAL files)
- [ ] Cross-module transactions for membership and billing (currently sequential calls + logging on failure; needs compensation or Saga)
- [x] Renewal flow: automatically extend an in-progress session after a member tops up (idempotent by shop transaction ID)
- [x] Persisted deduplication of billing alerts (`portald.alert_dispatches`; no re-push after a restart)
- [x] Link product orders to the member balance (balance payment deducts the member; top-ups renew active sessions)
- [x] Build the cashier UI: Go HTTP + embedded web page (`3zy-cashier`), card issuance / top-up / check-in / switch / real-name verification
- [ ] Show the member balance and a top-up entry in the customer-machine UI (currently only the session balance is shown)
- [x] Categorized stats on command results and failure alerts (`GET /api/commands/stats`; proactive alert notifications still pending)
- [ ] Implement membership-tier discounts and points rules
- [ ] `layer3d`: chunk-level hashes, multi-source concurrent P2P, download rate limiting, and cache cleanup
- [ ] `patchd`: report application results, and support delta patches (portald proxy endpoints ready, default targets portald; end-to-end apply verification still points at IDC directly)
- [ ] Verify `layer3d` / `patchd` in production MySQL mode (`-dsn` is already supported; currently verified with SQLite locally)
- [x] Resource code APIs: lookup by code, bulk import, and change audit (`/api/resources/by-code`, `/api/resources/bulk-import`, `/api/resources/code-audits`)- [ ] Consistent code references: make ad targets, patch-to-game links, and menu layout all reference codes
- [ ] Client search supports filtering by resource code; long-press / detail dialogs show a code QR image
- [ ] Media resource playback chain (local player / URL playback page, categories and popularity stats)
- [ ] Block startup when portald license validation fails (currently it only validates and logs the result, without blocking local services)
- [ ] Backfill of daily operations reports (recover data for periods when a store was offline)

### Implemented and Verified (Phase 1 follow-up)

- `3zy-cashier/cmd/cashierd` (Go HTTP + embedded page, `:19300`): real-name verification → one-time token → card issuance → top-up → check-in/out → machine switch → product sale. It only calls `portald /api/cashier/*` proxies (shared-secret gate via `-cashier-secret`) and stores operation logs locally — no ID numbers or payment details.
- `billingd`: `pricing_rules` with time/member/room scopes, priority and daily cap; rate is locked into the session at check-in, transactional machine switch carries the unused balance over, and `POST /api/session/renew` extends active sessions after a recharge (idempotent by shop transaction ID).
- `portald`: billing-alert deduplication is persisted (`alert_dispatches`), command results are categorized in `GET /api/commands/stats`, and check-in passes the member tier so rate rules apply.
- IDC: resource-code lookup/bulk import/change audit; legacy-schema startup and code-generator edge cases fixed with regression tests.
- Verification: `bash scripts/e2e.sh` starts 11 programs and its 24 checks all pass; `go test ./...` passes in every module. See `docs/RUNNING.md`.


## 3zy-server/portal

- [x] Game menu aggregation endpoint (games in bootstrap)
- [x] Client config and version delivery (oem / skins / i18n in bootstrap)
- [x] UI layout config aggregation (`layout` in bootstrap: IDC `kind=layout` JSON → `rebuild` parse → pass through to client; keep the last valid config on parse failure)
- [x] Game update progress aggregation (update_list in bootstrap)
- [x] HTTP/JSON API definition for clients (via local daemon; WebSocket push pending)
- [x] Client session management and live balance retrieval (billing proxy endpoint; WebSocket push pending)
- [x] Product ordering and call-staff entry points (order events forwarded to shopd; call events persisted, pending workbench integration)
- [x] Remote command persistence and relay (pending→sent→acked→done/failed state machine, with result write-back and two-way sync)
- [ ] Authentication, rate limiting, and session timeout (cashier proxy endpoints support a shared-secret gate; client APIs remain unauthenticated)
- [ ] Cross-module transaction for member balance and billing session (currently sequential calls + error logging, not a distributed transaction)
- [x] Persistent deduplication of billing alerts (`alert_dispatches` table)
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
- [ ] P2P distribution and resumable downloads (layer3d node-to-node P2P verified; portald `/api/files` serving remains single-point)
- [ ] Game launch command delivery to the client daemon
- [ ] Canary client upgrades: different configs by machine type/group
- [ ] Push of layout config hot updates (currently takes effect with the 30-second incremental sync, no active client notification)
- [ ] Offline fallback: keep serving from local cache when IDC is unavailable
- [ ] portaldgui: embed a Chinese font via go:embed (avoid missing glyphs on machines without system fonts)


## 3zy-server/billing

- [x] `billing_rules` table and default rate (rule-standard, 5 CNY/hour, seeded on first start)
- [x] Time-of-day / member tier / private room / capped rates (`pricing_rules`, selected and locked at check-in)
- [x] Check-in / check-out APIs (checkin / checkout / session query, including duplicate check-in rejection)
- [x] Seat switching API (transactional, balance carried over); idle/hang mode still pending
- [x] `SELECT ... FOR UPDATE` to prevent concurrent seat grabs (MySQL; SQLite uses transactional conditional updates)
- [x] Real-time charging from start time (computed on query, rounded to cents)
- [x] Ticker persistence of charge details (`billing_details`, one per minute) and balance / time alerts (`alerts`)
- [x] Alerts delivered to machines via portald (billing_alert command, shown in the UI)
- [ ] Hourly / daily detail aggregation and reports (`GET /api/stats/daily` exists for IDC reports; hourly aggregation and report templates remain)
- [ ] Offline re-accounting and abnormal-disconnect flags
- [ ] In-memory WebSocket hub for balance / countdown push
- [ ] Forced check-out and admin overrides
- [x] Check-in / check-out events forwarded for billing via portald (daemon logout triggers immediate reporting)
- [ ] Push events to the audit integration service
- [x] Renewal / recharge endpoint (extends session time after the member balance increases; idempotent by shop transaction ID)
- [ ] Charge detail export (for financial reports)
- [x] Unit + HTTP integration tests for pricing rules, switching, renewal and validation (`go test ./...`)

## 3zy-server/shop

- [x] Members table (`members`: account / name / tier / balance) and create / update endpoints
- [x] Recharge / consumption transactions (`member_transactions`, with balance snapshots)
- [ ] Member tier discounts, points rules, balance expiry
- [ ] Refund / bonus transactions and operation logs
- [x] Products and orders tables with lightweight inventory (stock decrement on order + reject when out of stock)
- [ ] Product categories, images, listing status
- [x] Payment callback endpoint with idempotency (`POST /api/orders/{id}/pay`, duplicate callbacks never charge twice; the balance channel ties into the member balance)
- [ ] Real WeChat / Alipay callback integration (signature and amount verification, refund callbacks)
- [ ] Auto-close timed-out payments and roll back stock
- [ ] QR-code ordering and counter orders
- [ ] Shift-change reconciliation and receipt printing
- [ ] Reconcile member consumption with billing transactions (cross-module)
- [x] Daily summary SQL (`GET /api/stats/daily`, consumed by IDC operations reports)

## 3zy-server/clientmgr

- [x] `machines` table design (id, IP, MAC, group, online status, billing status, hardware info; created in `internal/store/store.go`)
- [x] Client registration and auto-discovery (heartbeat auto-registers unknown machines)
- [x] Heartbeat reception and offline detection (60-second threshold, auto-register unknown machines)
- [ ] Client list API (CRUD, grouping, filtering)
- [x] Remote command persistence, per-machine delivery (pending→sent), and acknowledgement (acked)
- [x] Real command delivery channel + execution result write-back (portald → daemon pull → result written back here as done/failed)
- [x] Categorized command stats (`GET /api/commands/stats`: counts by status/action, recent failures); failure-reason taxonomy and retry counts still pending
- [ ] Hardware inventory collection and reporting
- [ ] Bulk operations (group restart, group broadcast)
- [ ] In-process `sync.Map` heartbeat cache with periodic persistence
- [x] Queue commands while offline and deliver on reconnect (commands table persists pending; portald `/api/agent/commands` pull mode delivers on reconnect)

## 3zy-server/game

- [x] `games` and `game_versions` table design (`game_categories`, `game_menu` pending)
- [x] Game ingestion / editing endpoint (POST /api/games upsert)
- [ ] Delete / unpublish endpoints (the `visible` field is already in place)
- [x] Launch validation (exists + visible + ready, 404 with reason)
- [ ] Category, tag, featured, and VIP visibility rules
- [ ] Version release and rollback
- [ ] Menu ordering and personalized grouping
- [ ] Fetch and verify manifests from the source
- [ ] File chunking and HTTP Range serving
- [ ] SHA-256 verification and re-download on failure
- [ ] P2P tracker (peer / chunk index)
- [ ] LAN peer sharing and rate-limiting policies
- [ ] Resumable downloads and incremental updates
- [ ] Pre-caching of popular games
- [x] Provide menu and ready status to portal (IDC → game library → bootstrap flow wired up)
- [ ] Usage stats (launch counts, popularity ranking)

## 3zy-server/layer3

- [ ] Share server ID/secret config with `portald` to avoid two programs logging in repeatedly under the same store identity
- [ ] Query/filter update progress by `game_code`; let the P2P chunk API locate chunks by code (game_code is already stored and reported; the filter API remains)
- [ ] Chunk-level hashes (currently only whole-package SHA-256; a bad chunk requires re-downloading the whole package)
- [ ] Download rate limiting, disk-space estimation, and automatic cleanup of old version caches
- [ ] Concurrent multi-source P2P chunk fetching (currently one package is pinned to a single peer)
- [ ] IDC policies for "intranet peers only / no fallback to origin" and version canary releases
- [ ] Launch config support for multiple exes, runtime detection, and registry scripts
- [ ] Self-healing when resume records or `.part` files are corrupted
- [ ] IDC page showing node online status, last report time, and rate curves

## 3zy-server/audit

- [ ] Confirm the system and API spec designated by the local public security / culture and tourism authorities
- [x] Receive ID verification results (POST /api/identity; number masked before storage and queued for reporting)
- [ ] Validate verification result format and block blacklisted entries
- [x] Reporting worker (periodic queue consumption + 3 retries + status stats, dual HTTP / file targets)
- [ ] Integrate with the real regulator API (signature, encryption, retransmission policy)
- [x] `audit_logs` table and `report_queue` (GET /api/logs, GET /api/reports/pending)
- [ ] Automatic retention cleanup and archiving
- [ ] Reporting reconciliation (receipt checks, failure alerts)
- [ ] Dead-letter view for the report queue (failed status exists in the store; a query endpoint for failed entries remains)
- [ ] Minor-protection and blacklist rules
- [ ] Abnormal-behavior alerts
- [ ] Periodic export and support for regulatory inspections

## 3zy-server/ops

- [ ] Router selection (iKuai / ROS / OpenWrt) and API enablement
- [ ] Per-machine MAC/IP binding table
- [x] Persist check-in allow / check-out deny actions (POST /api/network allow/deny)
- [ ] Integrate with the real gateway API (iKuai / ROS)
- [ ] Rate-limiting and traffic-splitting policy templates
- [ ] Multi-WAN and failover
- [ ] NVR and camera placement (cashier, entrances/exits, game floor)
- [ ] RTSP streaming and video retrieval endpoints
- [ ] Clip snapshots and download
- [ ] Video retention period configuration
- [ ] Locate footage by alert event timestamp
- [ ] External device offline alerts
- [ ] Video access permissions and privacy protection

## 3zy-server/diskless

- [ ] 技术选型：自研驱动 or 基于开源 iSCSI Target
- [ ] DHCP / TFTP / iPXE 引导配置（BIOS + UEFI）
- [ ] iSCSI Target、CHAP、IQN 规划
- [ ] 母盘制作（sysprep、驱动、关闭休眠与自动更新）
- [ ] 差分回写盘与 NVMe / 内存缓存
- [ ] 镜像版本管理、分组、秒级还原
- [ ] 网卡显卡 PNP 驱动库
- [x] 启动前机位授权校验（骨架已实现：`src/main.cpp` 反向调用 portald `/api/diskless/auth`；正式版能力并入 PXE/iSCSI 各项）
- [ ] 200 台并发启动压测（回写 IOPS、万兆上行）
- [ ] 自研驱动的 EV 签名

## 3zy-client/ui

### Done (Electron version)

- [x] Electron project (v45.6.1): main-process window/proxy/token, preload bridge, tech-style renderer
- [x] Frameless window + custom title bar + native minimize / maximize / close
- [x] **Three forms of IDC menu tree**: `group` (secondary menu → game list) / `list` (direct game list) / `web` (web entry card), with a single selected state on the left
- [x] **Content-area secondary menu bar**: single selected state + an "全部" entry, filtered by `filter_cats` / `game_ids`
- [x] **Two content-area presentations** (menu node `display` field): `grid` card grid / `rank` category rankings (rank badges 1 gold / 2 silver / 3 bronze, grouped by category)
- [x] Game / software detail overlay: cover, name, tags, intro, system requirements, game URL, screenshot area, "启动 / 打开网页" and close (ESC / ×)
- [x] Real game card cover images (lazy URL loading + fallback to a first-character color block on failure)
- [x] Search box (input, focus / hover effects) + language switching (server-delivered entries, switched at runtime)
- [x] Live balance and countdown (turn red when balance < 5 or remaining < 5 minutes; the warning only appears in the top chip, not the content area)
- [x] bootstrap / login / heartbeat / command polling and acknowledgment / update progress polling
- [x] Disconnect notice and auto-reconnect; call-staff and order buttons
- [x] Theming: IDC `layout` color values drive CSS variables (dark tech style by default)
- [x] Screenshot verification flags `--snapshot` / `--sidebar` / `--detail`

### Session and core interactions

- [ ] Login screen (member ID / ID card / QR code) and login-state display (currently auto-login as A01/guest)
- [ ] Top-up / time-add entry and payment result feedback
- [ ] Customer self-service logout and checkout
- [ ] Error-code notice and limited retry on game launch failure
- [ ] Minimize to tray / hide while a game runs, restore when the process exits
- [ ] Favorites and recently played (pagination / filter controls)
- [ ] Drag-to-reorder menu tree and custom secondary-menu icons (the IDC editor currently uses numeric ordering; the Ebitengine UI has no iframe concept — the web entry card + browser is the final form)

### Visuals and adaptation

- [ ] Layout theme switching: IDC config with multiple themes and a theme selector in the UI (currently only skin colors)
- [ ] Content-page animation: hover transitions, page-switch animations, loading skeletons (CSS transition / animation)
- [ ] Responsive layout: grid columns and layout reflow on window resize / large screens (currently fixed)
- [ ] Game theme cover images (IDC theme resources → card backgrounds)
- [ ] Real OEM icon loading (`oem.icon_file` → `/api/files/{id}` downloaded at runtime)
- [ ] Skin preview thumbnails (currently only the skin name is shown)
- [ ] Fullscreen kiosk mode: client machines locked fullscreen by default (`kiosk` / fullscreen flag)
- [ ] Accessible large-font mode
- [ ] Packaging and distribution: single-file exe is produced by `go build` (bin/NetBarUI.exe); exe icon and version info injection remain

### Communication reliability

- [ ] WebSocket long connection instead of polling (balance, commands, progress pushes)
- [ ] Local bootstrap cache: show the last menu even when the daemon is unavailable
- [ ] Persist language / skin selection to local config
- [ ] Single-instance lock (Windows mutex / lock file; prevent a second UI)
- [ ] Version negotiation between UI and daemon: boot response includes the guardiand version, prompt an upgrade on mismatch

### Newly identified features

- [ ] Pop-up reminder in the last 5 minutes of countdown (with a renew button)
- [ ] Network-staff shortcut panel (lock / restart / broadcast)
- [ ] Store campaign banners and ad carousel (IDC config, targeted by store / time slot)
- [ ] Member preference memory: language, skin and favorite games saved per account
- [x] Degraded UI mode when the daemon is abnormal: show cached menu, disable launch and orders
- [ ] Independent refresh of layout regions: apply `layout` changes incrementally without refetching the whole bootstrap
- [ ] Wire up login / register entry points: the top area already renders per layout text; clicks should go to member login / top-up flows (currently display only)
- [ ] Real sorting for the popular slot: order by `hot` flag / click counts / IDC recommendation config
- [ ] Window state persistence: save maximized / position / size to local config and restore on restart
- [ ] Touch / large-screen all-in-one interaction adaptation (hover → tap, large-button mode)

## 3zy-client/guardian

### Basic operation

- [x] Windows Service registration (`-service install`, auto-start + SCM failure recovery) and watchdog guarding NetBarUI/patchd (local lock on too many restarts)
- [x] Local API (HTTP/JSON over `127.0.0.1`, used by the UI; gRPC upgrade below)
- [x] Local API auth: token file + `X-NetBar-Token` header (caller process whitelist pending)
- [x] Heartbeat reporting and server command receiving
- [x] Local cache during outages, catch-up after recovery
- [x] lock / logout / broadcast command execution and acknowledgment (lock/unlock/logout work)
- [x] Session persistence: restore the current session after daemon or UI restart (`-data` on disk)
- [x] Real billing integration: refresh balance/remaining seconds every 5 seconds via portald's billing proxy (`/api/billing/session`); checkout settlement event reported immediately (without waiting for periodic flush)
- [x] Remote command execution and acknowledgment: after running lock/unlock/logout/broadcast, immediately report `command_ack` + `command_result` events and write the execution result back to portald (done/failed + result text); the result is also written back to the clientmgr service
- [x] Event queue persisted to local disk: unreported events survive a restart (same state file as above)
- [ ] Upgrade the local protocol to gRPC (proto contract derived from `protocol.md`)
- [ ] After gRPC, validate caller process whitelists so web pages or external programs can't forge a token
- [ ] Encrypt persisted files: store session and balance encrypted to prevent tampering

### Games and updates

- [ ] Game update download tasks (fetch from the store server, verify SHA-256)
- [ ] Resumable downloads, rate limiting and retry on failure
- [x] Receive launch commands from the UI, really start the game process and return the PID; report exit code via `game_exit`
- [ ] Auto-restart game crashes and report error codes (non-zero `game_exit` is currently only reported, not handled)
- [x] Process whitelist: only launch programs from the game library, block multi-instance while running
- [ ] Game file integrity: verify local files against manifest hashes before launch
- [ ] Launch timeout detection: if no window appears within N seconds, treat as failed and clean up

### Security boundary

- [ ] Advanced process protection: the service already runs as SYSTEM and self-restarts; add driver-level anti-kill (ObRegisterCallbacks, C++) and UI handle protection
- [x] Self-recovery after unexpected exit (SCM recovery policy + non-zero exit code triggers restart)
- [x] Watchdog: relaunch a killed UI into the user's desktop session, restart a killed patcher, lock machine on too many restarts (observable via `GET /api/watchdog`)
- [ ] Service binary signing and tamper checks
- [ ] Client integrity check (self-test at startup, refuse login on anomaly)
- [ ] Anti-cheat: block common debuggers / memory-editing tools (per compliance requirements)
- [ ] Encrypt local cache: balance and session state not stored in plain text (merged into "Encrypt persisted files" above)

### Operations and observability

- [ ] Logs and crash dumps, size-based rotation and periodic reporting
- [ ] Hardware info collection (CPU / GPU / memory / disk / temperature) reported to the ops program
- [ ] Hardware threshold alerts (overheating, low disk, abnormal memory usage)
- [ ] Remote screenshot and assistance (for network-staff troubleshooting, with a customer consent prompt)
- [ ] Client version upgrade and rollback (daemon self-update)
- [ ] State cleanup after uninstall / restore-card reset

### Newly identified features

- [x] Offline grace period: keep timing by local rules during brief server outages, reconcile afterward (UI decrements locally per second; billing refresh failures keep the local value and re-sync every 5 s on recovery)
- [ ] Auto-reconnect the UI after multi-monitor / resolution changes
- [x] Daemon health self-check port (for ops to batch-inspect client machines) (`GET /health` is token-free and returns version / portal state / queue / process count / uptime; still bound to 127.0.0.1)
- [ ] Integrate the startup authorization chain with the diskless program `disklessd` (currently only a C++ skeleton calls portald)
- [x] Local decrement of remaining session time: the UI display doesn't depend on the server between heartbeats; thresholds trigger pre-reminder events
- [ ] Report balance-deduction events: game process runtime as the billing basis reported to portald (reconciled with billingd)
- [x] Relay call-staff / order events: portald forwards `call` / `order` events to clientmgrd / shopd to close the loop (call → call_staff command via clientmgr, verified in e2e)
- [ ] Report retry backoff: exponential backoff on repeated failures to avoid high-frequency useless requests

## 3zy-client/patcher

- [ ] Verify the real chain proxied through `portald` (the current test points directly at IDC; the `portald` proxy endpoints are ready)
- [x] Report apply results to IDC / portald (success rate, failure reasons, version distribution by patch `code`) (basic apply-result reporting to portald implemented; success-rate aggregation remains)
- [ ] Query / filter patch apply status by `code` and define local cleanup policy
- [ ] Make patch application transactional: roll back / clean up half-extracted directories on failure
- [ ] Scheduled application for future `effective_at` (wait rather than poll again when the time hasn't arrived)
- [ ] Patch execution hooks (run install.bat / registry changes / service restarts after apply)
- [ ] Differential patches (file/block diffs) to reduce full-zip traffic
- [ ] P2P chunking and resumable transfers (currently the whole zip is transferred)
- [ ] Patch signature verification (guard against tampered zips; currently only the hash is checked)
- [ ] Integrate with `guardiand`: notify the daemon to restart at a suitable time before applying patches that require a restart

## 3zy-client (整体)

### 1. Session-Ready Loop (P0)

- [x] Define the local communication protocol (login, heartbeat, balance, commands, update progress; see `guardian/protocol.md`)
- [x] Register the Go daemon as a Windows Service with auto-recovery from unexpected exits (guardian winsvc + `-service install`)
- [x] UI session login and state (skeleton: default machine A01 / automatic guest login; member ID / ID card / QR-code login TODO)
- [x] Real-time balance and countdown display (skeleton: demo balance; real billing integration TODO)
- [x] Low-balance and countdown warnings: text turns red when less than 5 minutes remain or the balance is under 5 yuan, with a prompt
- [x] Game launch flow: UI click → Go daemon actually starts the process → PID callback → exit-code reporting
- [x] Automatic reconnection (background retry every 5 seconds, re-fetch bootstrap after recovery)
- [x] Event queue and session persistence to disk (`-data` flag, atomic writes)
- [ ] Installer, auto-start on boot, and first-run setup
- [x] Real billing integration: the login `checkin` event is forwarded via portald to billingd to create a session; the daemon refreshes the real-time balance and remaining seconds every 5 seconds via the billing proxy; logout is reported immediately to trigger settlement

### 2. Customer Self-Service (P1)

- [x] Menu cards display resource codes for easy on-site communication and troubleshooting
- [x] Call-staff button (event reported to portald; handling-status display TODO)
- [x] Order-placement button (event reported to portald; order-status display TODO)
- [ ] QR-code entry for top-ups / extra time
- [ ] Server broadcast pop-ups and store announcement board
- [ ] Customer self-service checkout and logoff
- [ ] Game categories, search, favorites, and recently played
- [ ] Search filtering by resource code; detail pop-up showing the code and a QR code
- [ ] Media section: category entry points, player / playback-page links, popularity and recently watched

### 3. Branding and Visuals (P1)

- [ ] Actually load OEM icons (the backend already sends `icon_file`; the UI does not use it yet)
- [ ] **Inject exe icon and version info** (rsrc / goversioninfo, replacing the icon at compile time for Ebitengine programs)
- [ ] **Bundle a Chinese font** (embed Source Han Sans via go:embed, with no dependency on the target machine's system fonts)
- [x] **Build a set of custom-drawn UI widgets** (techstyle 切角面板 / window 标题栏按钮 / pages 滚动条 / 自绘输入框+光标+详情弹层已实现；ebitenui 评估跳过)
- [ ] Persist language and skin selections locally
- [ ] Skin preview thumbnails (currently only the skin name is shown)
- [ ] Game-themed cover images / video backgrounds (IDC theme resources)
- [ ] kage shader / particles / animated visuals
- [ ] Multi-resolution and multi-monitor support (logical resolution fixed at 1280x720; pending real-device verification with multiple DPIs)
- [ ] Full-screen kiosk mode (`ebiten.SetFullscreen`)
- [ ] Accessible large-font mode

### 4. Operations and Security (P2)

- [ ] Integrate patcher with the real portald proxy chain and report application results
- [ ] Register patcher as a Windows Service with auto-start on boot
- [ ] Client version upgrades and rollback
- [ ] Local log collection and reporting
- [ ] State cleanup after uninstall / restore
- [x] Authenticate local communication between the UI and the Go daemon (token file + `X-NetBar-Token`; caller-process whitelist TODO)
- [ ] Client integrity checks and tamper resistance
- [ ] Hardware information collection and reporting (CPU / GPU / memory / temperature)
- [ ] Remote screenshots and assistance (for network-staff troubleshooting)
- [ ] Process whitelist and anti-cheat
- [ ] Crash dumps and automatic session recovery (Ebitengine has no built-in crash handler; requires panic capture + automatic restart)

## Newly Identified Feature Ideas

- **Input method support**: Ebitengine text input requires custom IME handling (e.g., member search and top-up notes).
- **Gamepad / touch input**: Ebitengine's built-in gamepad API can be reused on touchscreen all-in-one machines.
- **Power-saving mode**: lower the TPS when a customer machine stays idle for a long time to save power.
- **Single-instance enforcement**: prevent the UI from being opened twice.
- **Advance low-balance warning**: notify the customer before the countdown ends, to avoid an abrupt logoff.
- **Game launch failure handling**: show error codes + limited automatic retries, rather than just changing a status label.
- **Network-staff shortcut panel**: lock / restart / broadcast, with front desk and network staff sharing one set of actions.
- **Store promotional slots**: IDC-configurable campaign banners and ad carousels, targeted by store / time slot.
- **Member preference memory**: save language, skin, and frequently played games per member account so they persist across machines.
- **Hardware anomaly alerts**: report to the ops program when temperature, disk space, or memory usage exceeds a threshold.

## IDC

### Resources and distribution
- [ ] Verify against a real MySQL environment (local 3306 handshake failed; currently verified in SQLite/file mode)
- [ ] Chunk-level splitting (currently compares at whole-file granularity, not chunk level)
- [ ] Incremental package (diff) generation and old-version cleanup
- [ ] Push update tasks to store nodes (currently stores poll)
- [ ] Popular-game pre-cache strategy configuration
- [ ] Staged rollout and version rollback for layout config across stores
- [ ] Ad slot asset upload and rotation scheduling; popup ad slot client implementation
- [ ] Real image delivery/rendering for game icons and detail screenshots (`screenshots` already reaches the client detail page, currently shown as placeholders)
- [ ] Complete detail-page fields in the admin resource edit form (`requirements`/`screenshots` are supported in the API but not yet in the frontend form)
- [ ] Launch-argument templates and a dangerous-argument whitelist
- [ ] Config operation audit (operator/time/change diff/rollback) and multi-level permissions (top-level menus authorized by role)
- [ ] Drag-and-drop menu tree ordering and visual preview (currently numeric ordering + text list)
- [ ] Per-store/per-role staged delivery of menu nodes (`menu_tree` is currently uniform across stores)

### Licensing
- [ ] License credential signing and automatic machine fingerprint collection (the binding field exists; collection is not implemented)
- [ ] Notify stores on license changes (push proactively on disable/expansion)
- [ ] License unit tests: expired / forged / concurrent checks
- [ ] Server admission check limiting concurrency by seat count (currently only delivers the `seats` value)

### Operations reports
- [ ] Daily / weekly / monthly report templates and scheduled generation
- [ ] Peak-hour and occupancy trend charts (the frontend currently shows tables + summary cards)
- [ ] Data permission isolation between HQ and stores
- [ ] Pagination and archiving for large datasets; read-only archive of audit logs

### Remote ops
- [ ] Config templates and version management, staged rollout and rollback
- [ ] Alert notification channels (WeCom / email webhook)
- [ ] Config caching while a store is offline
- [ ] Audit trail for ops operations

## 3zy-cashier

- [ ] 接入当地公安指定实名核验设备的 SDK（当前 `verified` 由调用方/页面传入，服务端对 false 直接拒绝）
- [ ] 收银员账号登录与权限分级（当前只有共享密钥与操作日志中的操作员字段）
- [ ] 退款、交班对账与小票打印
- [ ] 微信/支付宝真实支付回调（当前为本地 cash/balance 通道）

## 2026-12-17 调试与审计新发现

- [x] ~~layer3d 进度上报持续 401「服务端 token 无效」（e2e 调试发现）~~ 已修复：portald 与 layer3d 共用 server-01，IDC 每次 login 只保留最新 token，后者登录把前者顶掉。修复：layer3d 改用独立身份 `layer3-01`（scripts/e2e.sh、scripts/start.sh）。长期方案见「layer3 Share server ID/secret config」条目。
- [ ] portald 授权校验未通过「未授权：请联系运营开通门店授权」（e2e 调试发现）：e2e 环境 idcd 数据无门店授权记录，确认 e2e 是否需要先发授权（当前校验失败仅日志不阻断）。
- [x] ~~guardian `call` 事件未转发 clientmgrd~~ 已修复：portald dispatch `call` → 创建 call_staff 指令并同步 clientmgrd，e2e [6] 验证通过。
- [ ] IDC 演示游戏资源整包 hash 校验失败（e2e 调试发现，12 个演示游戏中 3 个同步失败）：`IDC/data/files` 为空，manifest 声明的 hash 与实际可下载内容不一致，疑似历史运行切换存储模式（file→SQLite）导致 blob 与 manifest 脱节；需重新上传演示资源或清理重建演示数据。
