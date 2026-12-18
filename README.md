# netbar — Internet Cafe Software Engineering

## Overview

An all-in-one software suite for internet cafes, cyber cafes, and esports venues. It is split into four parts by deployment location: IDC upstream services (the multi-store central hub, with a **single main program `IDC/idcd`** — Go + MySQL backend and Node.js frontend, with a built-in resource center, licensing, operations reports, and remote O&M), 3zy-server (the single-store hub, made up of 9 independent programs), 3zy-client (customer machines: UI + guardian service + patcher), and 3zy-cashier (front-desk card issuance, top-ups, and police ID verification). It covers billing, shop, game, clientmgr, layer3, diskless, ops, and real-name auditing.

## Shared Technical Conventions

- Server and client logic: **Go** (background services / Windows services).
- UI: **Electron** for rich visuals (HTML/CSS/JS renderer; the Electron main process proxies HTTP to the guardian service, the token never reaches the renderer). UI only — no security logic.
- Databases: **MySQL only** (utf8mb4 + InnoDB); no Redis, MongoDB, or ES. In-process state uses Go `sync.Map`; cross-module events use MySQL event tables. **When MySQL is unavailable on the machine, use SQLite as a stopgap** (decided 2026-12-04: modernc.org/sqlite is a pure-Go driver with no CGO; every program defaults to SQLite via `-db` and switches seamlessly to MySQL with `-dsn`; the schema dialect is compatible with the same CREATE TABLE statements; shared open logic lives in `3zy-server/common`).
- Communication: HTTP/JSON end to end; every API can be tested with curl. The IDC backend serves HTTP/JSON to the frontend (Vite dev proxy); server processes talk over local loopback HTTP/JSON (2-second timeout); the customer-machine UI only connects to the local guardian service `guardiand` (`127.0.0.1:19100`), which in turn connects to `portald`. The `portald` `/status` page shows the live connection topology and connection counts.
- **Resource codes**: Every resource, config, and patch carries a stable, readable, shareable code in the format `<prefix>-<8 human-readable characters>`, with prefixes `GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`. The internal `id` is still used for file and version lookup; `code` is used for cross-module communication and troubleshooting, and is passed through by IDC → portald → guardiand → UI, gamed, layer3d, and patchd.
- Diskless: **C++** implements PXE/iSCSI, images, and differential write-back; the virtual disk driver requires WDK development and EV code signing.
- Gateway, surveillance, and real-name auditing: use mature off-the-shelf products (iKuai/ROS/OpenWrt, Hikvision/Dahua NVRs, and the locally designated audit system); Go only handles API integration.

## A Working End-to-End Path

The IDC frontend and backend (Go + MySQL / Node.js) handle resource upload and management → server program skeletons, with portal connecting to all modules concurrently and aggregating them → the customer-machine Go guardian service (local API + sessions + event queue) → the Electron game menu / skinning / i18n / OEM + login heartbeat. In SQLite mode the whole flow works even without MySQL on the machine (including a real billing loop). See `docs/RUNNING.md` for details.

- IDC: `IDC/cmd/idcd` (**the only IDC main program**: resource center + licensing + operations reports + remote O&M; MySQL storage with SQLite/file fallback; upload/manifest/delete/file download; license validation/daily report aggregation/O&M alerts), and `IDC/web` (Node.js + Vite + React admin UI, 13 top-level menus). The old `idc/` directory (update center / licensing / operations reports / remote O&M) was merged and removed on 2026-12-07; the program directory is now named `IDC/`.
- Server: `3zy-server/portal/cmd/portald` (sync + concurrent connections to 6 modules + bootstrap aggregation + reverse diskless authorization API); runnable skeletons exist for billing, shop, clientmgr, game, ops, and audit; diskless is a C++ skeleton.
- Code lives in the planned directories: each program has its own `go.mod`, not in the roots of `idc/`, `3zy-server/`, or `3zy-client/`.
- Client: `3zy-client/ui` (Electron, launched via `npm start` or `electron.exe .`) only connects to `guardiand` in `guardian/` (`127.0.0.1:19100` + token); see `guardian/protocol.md` for the local protocol. The Go client programs output to `3zy-client/output/`, each with a matching JSON config file (config precedence: command line > config file > defaults).
- Verified: the IDC frontend pages and static assets are served by the Go backend → 7 resource types uploaded → 7 synced on the first run → bootstrap aggregation and delivery → Chinese/English switching → file download → incremental update (0 downloads when nothing changed; 1 new item downloads only 1) → all 6 modules online with correctly aggregated data → stopping one module only degrades its own data to empty → guardian authentication / login / heartbeat / whitelist / commands / event reporting and offline catch-up.

## Game Resource Crawler, Client Groups and Per-End Tests

- **Crawler** `IDC/cmd/idcspider` fetches game resources from **4399** and **17yoo.cn** into the repo-root `data/` directory: `data/spider/<source>/games.json`, downloaded covers/icons under `data/spider/<source>/assets/`, and an `index.json` summary. Run `cd IDC && go run ./cmd/idcspider -source 4399,17yoo` to crawl (default: write to `data/` only). `./scripts/import-spider-data.sh` copies assets into IDC's `output/spider-assets/` and imports the games into `idcd` (idempotent by `code`). The game-resource schema (icon, name, tags, screenshots, description, launch args, etc.) is documented in `docs/GAME-RESOURCE-FORMAT.md`.
- **Client groups** (portald + dashboard): each group owns a diskless system image and an ordered game list; a machine joins at most one group. The dashboard's "客户机分组" tab supports create/join/leave, drag-and-drop game ordering, and game search. On startup the customer UI requests `/api/bootstrap?machine_id=...` and receives only its group's games plus the diskless image; `/api/diskless/auth` returns the same image for the diskless boot. Program names are shown in Chinese/English from `docs/translations.json` (toggle in the topology header) — display only.
- **Per-end tests** live in `tests/<endpoint>/{unit,e2e}.sh` for all 14 endpoints; `bash tests/run-all.sh` runs them all (CI-friendly: `ONLY=<name>`, `SKIP_UNREACHABLE=0`, `*_URL` env overrides). The dashboard topology is now a computer-style live view with per-end icons.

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
| Customer machine | `3zy-client/ui` | Lock screen, game menu, animations (Electron) |
| Customer machine | `3zy-client/guardian` | Heartbeat, anti-billing-evasion, remote commands |
| Customer machine | `3zy-client/patcher` | `patchd`: scheduled patch downloads, zip verification and extraction, P2P sharing between customer machines |
| Front desk | `3zy-cashier` | Card issuance, top-ups, products, police ID verification |

## TODO

全项目统一待办见 [TODO.md](TODO.md)（2026-12-17 起集中维护）。
## Risks and Constraints

- Closing the UI must not bypass billing: lock-screen logic must live in the always-on Go service.
- Customer machines only connect to portal; backend program changes stay transparent to the client.
- ID verification must happen at the cashier; no offline pass-through is allowed when the network is down.
- Using MySQL only limits multi-node horizontal scaling; start with a single store and a single node.
- The diskless driver has the longest lead time, so implement it last.
- Real-name auditing must integrate with the locally designated system; it cannot be replaced with an in-house solution.
- Video recordings are stored on the NVR; MySQL only stores index metadata.
