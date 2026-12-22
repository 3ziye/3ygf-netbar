# netbar — Internet Cafe Software Engineering

## Overview

An all-in-one software suite for internet cafes, cyber cafes, and esports venues. It is split into four parts by deployment location: IDC upstream services (the multi-store central hub, with a **single main program `3zy-IDC/idcd`** — Go + MySQL backend and Node.js frontend, with a built-in resource center, licensing, operations reports, and remote O&M), 3zy-server (the single-store hub: billingd / clientmgrd / portald), with `3zy-layer3` (game sync server) and `3zy-diskless` (diskless server) as standalone top-level programs that will be deployed on separate machines (same for the cashier machine), 3zy-client (customer machines: UI + guardian service + patcher), and 3zy-cashier (front-desk card issuance, top-ups, and police ID verification, Electron UI). It covers billing (member wallet + real-name records, future public-security identity integration), clientmgr, layer3 game distribution, and diskless. 2026-12-21 simplification: the shop / ops / audit / game-library services were removed; the member wallet and real-name verification live in billingd; game updates are handled end to end by layer3d (IDC → store cache → client patcher); the patch service design is documented in `docs/PATCH-SERVICE.md`.

## Shared Technical Conventions

- Server and client logic: **Go** (background services / Windows services).
- UI: **Electron** for rich visuals (HTML/CSS/JS renderer; the Electron main process proxies HTTP to the guardian service, the token never reaches the renderer). UI only — no security logic.
- Databases: **MySQL only** (utf8mb4 + InnoDB); no Redis, MongoDB, or ES. In-process state uses Go `sync.Map`; cross-module events use MySQL event tables. **When MySQL is unavailable on the machine, use SQLite as a stopgap** (decided 2026-12-04: modernc.org/sqlite is a pure-Go driver with no CGO; every program defaults to SQLite via `-db` and switches seamlessly to MySQL with `-dsn`; the schema dialect is compatible with the same CREATE TABLE statements; shared open logic lives in `3zy-server/common`).
- Communication: HTTP/JSON end to end; every API can be tested with curl. The IDC backend serves HTTP/JSON to the frontend (Vite dev proxy); server processes talk over local loopback HTTP/JSON (2-second timeout); the customer-machine UI only connects to the local guardian service `guardiand` (`127.0.0.1:19100`), which in turn connects to `portald`. The `portald` `/status` page shows the live connection topology and connection counts (vertical structure: data center → portal center → client; diskless / cashier / game updates in the parallel row; the daemon and client UI merged into one client node with the online count).
- **Resource codes**: Every resource, config, and patch carries a stable, readable, shareable code in the format `<prefix>-<8 human-readable characters>`, with prefixes `GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`. The internal `id` is still used for file and version lookup; `code` is used for cross-module communication and troubleshooting, and is passed through by IDC → portald → guardiand → UI, layer3d, and patchd.
- Diskless: **C++** implements PXE/iSCSI, images, and differential write-back; the virtual disk driver requires WDK development and EV code signing.
- Gateway, surveillance, and real-name auditing: use mature off-the-shelf products (iKuai/ROS/OpenWrt, Hikvision/Dahua NVRs, and the locally designated audit system); Go only handles API integration.

## A Working End-to-End Path

The IDC frontend and backend (Go + MySQL / Node.js) handle resource upload and management → server program skeletons, with portal connecting to all modules concurrently and aggregating them → the customer-machine Go guardian service (local API + sessions + event queue) → the Electron game menu / skinning / i18n / OEM + login heartbeat. In SQLite mode the whole flow works even without MySQL on the machine (including a real billing loop). See `docs/RUNNING.md` for details.
- **Authentication & login**: portal login for customer machines, seat/member sessions, QR scan (PC + mobile via IDC), WeChat mini program, staff/cashier, plus portal↔IDC enrollment/HMAC-login/signed-channel — design in `docs/PORTAL-AUTH.md`. Implemented: `3zy-server/portal/internal/auth` (tokens/grants/QR/endpoints), `3zy-IDC/internal/auth` (mobile identity/enroll/HMAC login/channel), `3zy-wxapp/` (WeChat mini program, import into 微信开发者工具). Start portald with `-auth-mode=compat|strict` (default compat); `-qr-base https://host` sets the public QR domain (default derives from request Host). QR entry points on all four ends (client UI / cashier / dashboard / console) and the phone confirmation page are documented in `docs/QR-LOGIN.md`; self-check with `bash tests/auth/e2e.sh` (33 checks).

- IDC: `3zy-IDC/cmd/idcd` (**the only IDC main program**: resource center + licensing + operations reports + remote O&M; MySQL storage with SQLite/file fallback; upload/manifest/delete/file download; license validation/daily report aggregation/O&M alerts), and `3zy-IDC/web` (Node.js + Vite + React admin UI, 13 top-level menus). The old `idc/` directory (update center / licensing / operations reports / remote O&M) was merged and removed on 2026-12-07; the program directory is now named `3zy-IDC/`.
- Server: `3zy-server/portal/cmd/portald` (sync + concurrent connections to 3 modules: billingd / clientmgrd / layer3d + bootstrap aggregation + reverse diskless authorization API); every endpoint address supports the `NETBAR_<module>_URL` env override because layer3 / diskless / cashier run on separate machines.
- Code lives in the planned directories: each program has its own `go.mod`, not in the roots of `idc/`, `3zy-server/`, or `3zy-client/`.
- Client: `3zy-client/ui` (Electron, launched via `npm start` or `electron.exe .`) only connects to `guardiand` in `guardian/` (`127.0.0.1:19100` + token); see `guardian/protocol.md` for the local protocol. The Go client programs output to `3zy-client/output/`, each with a matching JSON config file (config precedence: command line > config file > defaults).
- Verified: the IDC frontend pages and static assets are served by the Go backend → 7 resource types uploaded → 7 synced on the first run → bootstrap aggregation and delivery → Chinese/English switching → file download → incremental update (0 downloads when nothing changed; 1 new item downloads only 1) → all 6 modules online with correctly aggregated data → stopping one module only degrades its own data to empty → guardian authentication / login / heartbeat / whitelist / commands / event reporting and offline catch-up.

## Game Resource Crawler, Client Groups and Per-End Tests

- **Crawler** `idcspider` (module under `tools/idcspider`) fetches game resources from **4399** and **17yoo.cn** into the repo-root `tools/spider/` directory: `tools/spider/<source>/games.json`, downloaded covers/icons under `tools/spider/<source>/assets/`, and an `index.json` summary. Use `./scripts/spider.sh` (`crawl` | `import` | `sync`, default `sync`): default crawl = **full 4399 + full 17yoo** (all pages/categories; every 17yoo game saves exactly two images — `<id>.<ext>` icon + `<id>-cover.<ext>` cover, games missing either are dropped), with a `-workers` pool (default 0 = `runtime.NumCPU()`, per-worker `-sleep` rate limit) — crawl only writes local `tools/spider/`, import hard-links (or copies) assets into IDC's `output/spider-assets/` and uploads to `idcd` (idempotent by `code`); `./scripts/import-spider-data.sh` remains as an alias of `import`. Latest sync report: `docs/SPIDER-SYNC-REPORT.md`. The game-resource schema (icon, name, tags, screenshots, description, launch args, etc.) is documented in `docs/GAME-RESOURCE-FORMAT.md`.
- **Client groups** (portald + dashboard): each group owns a diskless system image and an ordered game list; a machine joins at most one group. The dashboard's "客户机分组" tab supports create/join/leave, drag-and-drop game ordering, and game search. On startup the customer UI requests `/api/bootstrap?machine_id=...` and receives only its group's games plus the diskless image; `/api/diskless/auth` returns the same image for the diskless boot. Program names are shown in Chinese/English from `docs/translations.json` (toggle in the topology header) — display only.
- **Per-end tests** live in `tests/<endpoint>/{unit,e2e}.sh` for all 15 endpoints (incl. `disklessd`); `bash tests/run-all.sh` runs them all (CI-friendly: `ONLY=<name>`, `SKIP_UNREACHABLE=0`, `*_URL` env overrides).

## Four Parts and Modules

| Part | Directory | Role |
| --- | --- | --- |
| IDC | `3zy-IDC` | **The only IDC main program `idcd`**: resource center (game origin, SHA-256 manifests, first tier of three-tier distribution) + licensing (per-seat store licenses, validity periods, offline grace) + operations reports (cross-store revenue / occupancy / CSV) + remote O&M (health heartbeats, component dashboards, alerts) |
| Server | `3zy-server/portal` | `portald`: the single connection point for the customer-machine game menu, aggregating multiple capabilities |
| Server | `3zy-server/billing` | `billingd`: check-in/check-out, timed charging, member wallet, real-name records (future public-security identity integration) |
| Server | `3zy-server/clientmgr` | `clientmgrd`: client machine list, status, remote commands |
| Server | `3zy-layer3` | `layer3d`: the game service (three-tier update download: IDC → store cache → client patcher; chunked/resumable, node P2P, progress reporting). Deployed on its own game-sync server machine |
| Diskless server | `3zy-diskless` | `disklessd`: base-image read-only sharing + per-machine differential write-back + instant restore + seat authorization (Go, HTTP chunk protocol). Deployed on its own diskless server machine |
| Customer machine | `3zy-client/ui` | Lock screen, game menu, animations (Electron) |
| Customer machine | `3zy-client/guardian` | Heartbeat, anti-billing-evasion, remote commands |
| Customer machine | `3zy-client/patcher` | `patchd`: scheduled patch downloads, zip verification and extraction, P2P sharing between customer machines; design in `docs/PATCH-SERVICE.md` |
| Front desk | `3zy-cashier` | Card issuance, top-ups, police ID verification (`cashierd`) + Electron cashier UI (`3zy-cashier/ui`) |

## TODO

全项目统一待办见 [TODO.md](TODO.md)（2026-12-17 起集中维护）。
## Risks and Constraints

- Closing the UI must not bypass billing: lock-screen logic must live in the always-on Go service.
- Customer machines only connect to portal; backend program changes stay transparent to the client.
- ID verification must happen at the cashier; no offline pass-through is allowed when the network is down.
- Using MySQL only limits multi-node horizontal scaling; start with a single store and a single node.
- The diskless driver has the longest lead time, so implement it last.
- Public-security / police identity integration is carried by billingd (real-name records are stored there); the concrete regulator API is a future task.
- Video recordings are stored on the NVR; MySQL only stores index metadata.
