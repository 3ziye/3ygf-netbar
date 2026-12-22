# End-to-End Running Guide (IDC → Server → Client)

Vertical slice already implemented: IDC (Go + MySQL backend / Node.js frontend) resource upload and management → server program skeletons + portal aggregation → client game menu / common software menu / skinning / i18n / OEM. If MySQL is unavailable on the machine, SQLite can run the whole flow.

## 0. One-Command Start (recommended for a first full run)

```bash
bash scripts/start.sh            # start IDC + 7 server programs + guardian + UI
bash scripts/stop.sh             # stop everything
bash scripts/e2e.sh              # start all 12 programs (incl. disklessd) and run 107 end-to-end checks
bash scripts/snapshot.sh         # capture UI PNGs (verify rendering)
bash scripts/package.sh          # package every tier into dist/: flat green dirs (exes with embedded web+VERSION and version resource + JSON configs + portable UI exes), signed NSIS installers, 6 directory update zips (see docs/PACKAGING.md)
```

Script logs all go to `/tmp/netbar/` (override with the `NETBAR_LOG` env var). Source code and build outputs for each program live in its own planned directory; the scripts simply launch them by directory.

## 1. Build the Backend

Each program has its own `go.mod`, and all code lives in its corresponding planned directory.

```bash
cd 3zy-IDC && go build -o bin/idcd.exe ./cmd/idcd
cd ../3zy-server
for spec in "portal|portald" "billing|billingd" "clientmgr|clientmgrd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  (cd "$dir" && go build -o "bin/$bin.exe" "./cmd/$bin")
done
cd ../../3zy-layer3 && go build -o bin/layer3d.exe ./cmd/layer3d
cd ../3zy-diskless && go build -o bin/disklessd.exe ./cmd/disklessd
cd ../3zy-client/guardian && go build -o bin/guardiand.exe ./cmd/guardiand
cd ../patcher && go build -o bin/patchd.exe ./cmd/patchd
cd ../../3zy-cashier && go build -o bin/cashierd.exe ./cmd/cashierd
```

The recommended local build writes each binary into its own module `bin/` directory (what `scripts/start.sh` uses):

```bash
go work sync
(cd 3zy-IDC && go build -o bin/idcd.exe ./cmd/idcd)
for spec in "portal|portald" "billing|billingd" "clientmgr|clientmgrd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  (cd "3zy-server/$dir" && go build -o "bin/$bin.exe" "./cmd/$bin")
done
(cd 3zy-layer3 && go build -o bin/layer3d.exe ./cmd/layer3d)
(cd 3zy-diskless && go build -o bin/disklessd.exe ./cmd/disklessd)
for spec in "guardian|guardiand" "patcher|patchd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"; cmd=guardiand
  [ "$bin" = "patchd" ] && cmd=patchd
  (cd "3zy-client/$dir" && go build -o "bin/$bin.exe" "./cmd/$cmd")
done
# The UI is Electron (no Go build): it runs from 3zy-client/ui via electron.exe (see section 5).
(cd 3zy-cashier && go build -o bin/cashierd.exe ./cmd/cashierd)
```

The release layout is produced by `bash scripts/package.sh` into `dist/` (see `docs/PACKAGING.md`): each big directory (`idc/`, `server/`, `layer3/`, `diskless/`, `client/`, `cashier/`) is a flat, copy-and-run green directory holding the program exes, their JSON configs and the Electron UI portable exe (`NetBarUI.exe`, `NetBarDashboard.exe`, `NetBarCashier.exe`); `idcd.exe` embeds the built admin web (`3zy-IDC/web/dist`) and `cashierd.exe` embeds the cashier page. Version sources stay in the source projects (`VERSION` files at Go module roots, `version` in UI `package.json`); packaged Go exes embed `VERSION` and carry a Windows version resource (`tools/winres`; right-click → Properties → Details), and Electron portable/installer exes carry the `package.json` version.

**All interface/port/secret settings live in JSON config files — not CLI flags.** At startup each program reads `-config <path>` if given, otherwise `<program>.json` next to the executable, otherwise `./<program>.json`; keys override built-in defaults (unknown keys are rejected) and relative paths resolve against the working directory. The only remaining CLI flags are `-config` (all Go programs) and `guardiand -service install|start|stop|uninstall`. Versions come from each module's `VERSION` file, embedded at compile time (`bash scripts/version.sh [list | set <project|all> <x.y.z>]` edits it and syncs UI `package.json`); `GET /health` returns `version`, and packaged exes carry a Windows version resource (right-click → Properties → Details; from `VERSION` for Go exes, from `package.json` version for Electron portable/installer exes).

## 2. Build the IDC Frontend (Node.js + Vite + React)

```bash
cd 3zy-IDC/web
npm install --registry=https://registry.npmmirror.com
npm run build          # output goes to web/dist/, embedded into idcd at compile time (//go:embed)
```

For development you can also run `npm run dev` (Vite listens on 5173, with `/api` already proxied to 19000).

## 3. Start IDC (port 19000)

Deployment: copy `dist/idc/` (or the module directory with `idcd.exe` + `idcd.json`) to the IDC machine, edit `idcd.json`, then launch by double-click or script.

Configuration is `3zy-IDC/idcd.json` (built-in defaults shown): `addr` (:19000), `data` (data), `db` (data/idcd.db), `dsn` ("" = SQLite; set e.g. `root:pass@tcp(127.0.0.1:3306)/netbar?charset=utf8mb4&parseTime=true` for MySQL), `admin-user`/`admin-pass` (admin / admin123; env `NETBAR_ADMIN_USER`/`NETBAR_ADMIN_PASS` override), `server-secrets` ("portal-01:netbar-secret,layer3-01:netbar-secret"), `demo`, `wechat-appid`/`wechat-secret`, `mobile-demo`. Start with:

```bash
cd 3zy-IDC && ./bin/idcd.exe                 # reads ./idcd.json
./bin/idcd.exe -config /path/to/idcd.json    # or an explicit file
```

The schema script is `schema.sql`, and `idcd` also creates tables automatically at startup. Build the admin web before compiling idcd — `idcd.exe` serves the embedded `web/dist` directly (no files on disk needed). Open `http://127.0.0.1:19000/` to enter the IDC admin console. The console is organized into top-level menus, 9 modules in all (the resource/config modules are listed below; licensing, operations reports and remote ops are described in §5; the old「补丁管理」「网吧营销」「OEM配置」entries were merged into「特殊资源」, and old `#patch`/`#marketing`/`#oem` hashes redirect there):

| Top-Level Menu | Function |
|---|---|
| Overview | Config status for each area; the console itself has a light/dark toggle (light by default) in the header |
| 游戏与菜单 (Games & Menus) | Merged resource-center module (replaces the separate "Game Resources" + "Menu List" modules): tab 菜单设计 edits the client's left sidebar tree (same icons/style as the client; the active top-level category expands to list its sub-menus indented below) with live WYSIWYG preview of sub-menu pills and game cards; tab 游戏配置 browses/searches/filters resources and edits metadata, hot badge and launch args (PATCH, no re-upload). 「新增资源」 opens a modal; 「同步到客户端」 calls `POST /api/sync` to push edits to online store servers immediately (clients refresh within ~30s: guardiand bootstrap cache 30s + UI poll 5s); legacy `#menu` hash redirects here |
| 特殊资源 (Special Resources) | Tabs: 更新包 (update packages for idc/server/layer3/diskless/client/cashier, each with a unique resource ID + target + version + file; uploaded then synced to store servers which auto-install the highest version and report back installed versions), 客户机补丁 (legacy patch upload: zip, scheduled effective time, enabled/mode → client patch config for `patchd`), 网吧营销配置 (placeholder, to be added). 「同步到服务端」 calls `POST /api/sync`. See `docs/SPECIAL-RESOURCES.md` |
| 网吧服务端 (Store Server) | Server IDs, versions, online status, last login time, client machine list |
| 游戏分发 (Game Distribution) | Update progress of each server's game resource package (source 3zy-IDC/P2P, chunk progress, errors) |
| System & Tools | Service status, resource distribution, default language pack zh-CN |

The old "UI Themes" module (theme library, 10-color palette, five-area editor) was removed on 2026-12-18: the client renders with its own built-in palette, and IDC no longer stores or delivers theme colors.

APIs:

- `GET /health` (returns `store: mysql|sqlite|file`), `GET /api/manifest`
- `POST /api/login` admin login (returns a token; admin APIs require `X-Admin-Token`)
- `GET/PUT/POST /api/config/{name}`: read/write an area-config singleton, `name ∈ {layout,oem,marketing,menu,i18n}`, overwritten at a fixed ID; `GET /api/config` lists configured items
- `POST /api/resources` (multipart: `code`, `kind`, `name`, `version`, `lang`, `category`, `target`, `launch_type`, `launch_args`, `description`, `icon`, `developer`, `hot`, file)
- `GET /api/resources?kind=`, `PATCH /api/resources/{id}` (change code/metadata without re-upload), `DELETE /api/resources/{id}`, `GET /api/files/{id}` (supports Range/206)
- `GET /api/themes` / `POST /api/themes` / `POST /api/themes/{id}/activate`: theme library and activation
- `GET /api/patches` / `POST /api/patches` / `DELETE /api/patches/{id}` / `GET /api/patches/config`: patch library and client config (still consumed by `patchd`)
- `GET /api/packages` / `POST /api/packages` (admin, multipart: `id`, `name`, `target`∈{idc,server,layer3,diskless,client,cashier}, `version`, `description`, `enabled`, `code`, `file`) / `DELETE /api/packages/{id}` (admin): special-resource update packages; enabled ones are listed in the manifest as `packages`
- `POST /api/server/updates` (X-Server-Token) / `GET /api/server-updates` (admin): store server reports / admin lists installed package versions per target end
- `POST /api/server/login` / `POST /api/server/machines` / `GET /api/servers`: server login, machine reporting, server list
- `GET/POST /api/menu`, `DELETE /api/menu/{id}` (admin): client menu tree nodes (sub-menus under a top-level group via `parent_id`)
- `POST /api/sync` (admin): 「同步到客户端」 — pushes a signed-channel `sync` message to every store server seen in the last 60s; each `portald` immediately re-pulls the manifest (instead of waiting for its 30s timer) and returns `{downloaded, resources}` → `{ok, online, synced, results[{server_id, ok, data, error}]}`
- `GET /api/game-packages/config` / `POST /api/server/game-progress` / `GET /api/server/game-progress`: layer3 game package manifest and progress

`kind` supports: `game` (internet cafe games), `app` (common software), `movie` (media resources), `skin`, `i18n` (with `lang=zh-CN`), `oem`, `theme`, `layout` (UI layout config), `patch` (patch zip), `package` (special-resource update package for idc/server/layer3/diskless/client/cashier, installed by `portald`), `config` (admin area-config singleton).

Code-based operations (see `3zy-IDC/README.md`): `GET /api/resources/by-code?code=` lists every version of a code; `POST /api/resources/bulk-import` (admin) registers URL entries in bulk with explicit codes (`overwrite: true` updates an existing entry); `GET /api/resources/code-audits?code=` (admin) returns the code change history. Uploads and PATCH edits record audit entries automatically.

### Resource Codes

Every resource, theme, patch, and area config carries a stable, readable `code` used for cross-module communication and troubleshooting; the internal `id` is still used for file/version lookup.

- Format: `<prefix>-<8 human-readable characters>`, with a fixed prefix per type: `GAME`, `APP`, `MOV`, `WEB`, `SKIN`, `I18N`, `OEM`, `THEME`, `LAYOUT`, `PATCH`, `PKG`, `CFG`.
- URL/web-page entries always use `WEB-...`; area configs are fixed as `CFG-LAYOUT / CFG-OEM / CFG-MARKETING / CFG-MENU / CFG-I18N`.
- A `code` is generated automatically if none is provided; different versions of the same resource share one code. On startup `idcd` automatically fills in empty codes in legacy databases.
- You can supply a custom `code` on upload; `PATCH /api/resources/{id}` can also change it (conflicts return a clear error).
- Codes pass through the entire chain: IDC manifest → `portald` bootstrap → `guardiand` / UI cards, `layer3d` update progress, `patchd` application records, and the IDC "layer3" page.

### Area Config and UI Layout (Five Areas + Global Color Scheme)

Config is stored in two ways: **area config** via `/api/config/{name}` (a singleton, recommended; each admin module saves it and it takes effect immediately), and **game/software resources** via `/api/resources`. portald syncs every 30 seconds (or force it with `curl -X POST http://127.0.0.1:19001/api/sync`, or push all online servers from IDC with `curl -X POST -H "X-Admin-Token: …" http://127.0.0.1:19000/api/sync` — the 「同步到客户端」 button in 游戏与菜单); it prefers config singletons while remaining compatible with legacy `kind=layout/oem/i18n` resources. Note: `portald` polls the IDC signed channel with a 35s HTTP client (the channel long-poll holds 25s), so pushes reach it within ~1s.

Structure of the UI layout JSON (`layout` config):

- **Global color scheme `theme`**: `primary`, `accent`, `background`, `surface`, `header`, `sidebar`, `text`, `sub_text`, `border`, `hot` — all `#RRGGBB`, applied across the five areas.
- **Top menu / user area `header`**: `logo`, `welcome`, `login`, `register`, `user_label`.
- **Sidebar `sidebar[]`**: each item has `label` + `category` (linked to a game category) + `icon` (fire/globe/tool/game).
- **Search and recommendations `search`**: `placeholder`, `button`, `keywords[]`.
- **Content-area categories `categories[]`** + sorting `sorts[]` + the game grid.
- **Footer ad `footer`** + **multiple ad slots `ads[]`** (`position`=footer/banner/popup, `enabled`, `start_at`/`end_at` time window, `sort_order`, `image`).

Write an area config directly with curl:

```bash
curl -X PUT -H "Content-Type: application/json" \
  --data-binary @layout.json http://127.0.0.1:19000/api/config/layout
```

When nothing is configured, the client works out of the box with a built-in default layout. Default configs and theme presets are in `3zy-IDC/web/src/presets.js`; preview rendering logic is in `ThemePreview.jsx`.

**Games and common software are both delivered by IDC**: an entry can be an uploaded resource package (launched from the local install directory) or a pure-URL web page (`launch_type=url`, opened in the default browser). Upload with a `category` (groups such as internet cafe games / common software / office); the client automatically generates tabs from `category`.

```bash
# Upload a game package (you can set a custom code; leave it out to auto-generate)
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=game" -F "code=GAME-LOL01" -F "name=英雄联盟" -F "version=1.0.0" -F "category=网吧游戏" -F "file=@game.zip"

# Upload a media resource
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=movie" -F "name=热门电影" -F "version=1.0.0" -F "category=影视" -F "file=@movie.zip"

# Upload a common-software package
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=app" -F "name=微信" -F "version=3.9.0" -F "category=常用软件" -F "file=@wechat.zip"

# Register a pure-URL web entry (no file needed)
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=game" -F "name=网吧活动页" -F "version=1.0" -F "category=网吧游戏" \
  -F "target=https://www.example.com/netbar" -F "launch_type=url"
```

**Game details and launch args** (file type): upload with `launch_args` (space-separated; the guardian service splits them with `strings.Fields` before passing them to `exec.Command`), `description`, `icon`, `developer`, and `hot`. Already-uploaded resources can be updated via PATCH without re-uploading the file:

```bash
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=game" -F "name=英雄联盟" -F "version=1.0" -F "category=网吧游戏" \
  -F "launch_args=-windowed -noborder" -F "developer=拳头游戏" -F "hot=1" -F "file=@lol.zip"

curl -X PATCH -H "Content-Type: application/json" \
  -d '{"launch_args":"-fullscreen","description":"5v5 竞技"}' \
  http://127.0.0.1:19000/api/resources/game_xxxx_1.0
```

Chain: `IDC Resource.launch_args → portald MenuEntry → guardiand MenuEntry → exec.Command(exe, args...)`; `description/icon/developer/hot` are delivered with the menu for the client to show details and the hot badge.

## 4. Start the 8 Server Programs

Deployment: simply copy `3zy-server/output/` to the store server, edit each `*.json` (ports, IDC address, server-id/secret, etc.; see that directory's README), then start in the order shown below. The equivalent form using source directories and CLI flags is:

```bash
cd 3zy-server/billing      && ./bin/billingd.exe     # 9101, reads billingd.json (addr, db, dsn)
cd ../clientmgr            && ./bin/clientmgrd.exe   # 9103, reads clientmgrd.json
cd ../../3zy-layer3        && ./bin/layer3d.exe      # 19220, reads layer3d.json (idc, server-id, secret, peers, chunk, poll, data, db)
cd ../3zy-diskless         && ./bin/disklessd.exe    # 9105, reads disklessd.json (portal, data, chunk, strict-auth)
cd ../3zy-server/portal    && ./bin/portald.exe      # 19001, reads portald.json (idc, server-id, server-secret, cashier-secret, updates-dir, billing, clientmgr, ...)
cd ../3zy-server/portal    && npm start              # Electron server dashboard: reads portaldgui.json
```

Note the shipped `portald.json` uses `server-id` `portal-01` (matching `idcd.json`'s `server-secrets`); the e2e suite writes its own `data/e2e-*.json` configs and passes `-config`.
For multiple stores/nodes, start another `layer3d` with its own JSON (`server-id`, `addr`, `data`, `db`, `peers: ["http://其它节点:19220"]`); a node fetches game chunks from its peer first and falls back to IDC on failure.

**Special-resource auto-update**: `portald` installs update packages from the IDC manifest under `updates/<target>/<version>/` for targets `idc` / `server` / `layer3` / `diskless` / `client` / `cashier` (default: sibling `updates` directory of `cache`; override with `updates-dir` in `portald.json`), only moving forward in version, reports installed versions to IDC and shows `version` + `updates` on `/health`. Versions come from each project's `VERSION` file (embedded at build time). See `docs/SPECIAL-RESOURCES.md`.

**Server dashboard (Electron, optional)**: in `3zy-server/portal/`, run `npm install --save-dev electron@45.6.1` once, then `npm start`. It aggregates the connection topology (IDC / diskless / cashier / game update / clients all linked to the portal center; each endpoint has its own theme-matched color with a status LED, gradient links with animated flow and latency; clients show up to 3 machines individually, or the first two + `…` + last when more than 3), the client machine list (seat / IP / online / heartbeat), game distribution progress (layer3d P2P, chunk source 3zy-IDC/P2P, progress bars), client groups, and a table of all service statuses. The topology view also shows game update status and a big-screen mode that summarizes all five views. Data sources: portald `/api/connections` + clientmgrd `/api/machines` + layer3d `/health`, refreshed every 2 seconds, with five views switched by tabs at the top; the top-right titlebar has a theme switcher (light default / eye-care / dark, persisted locally), `--snapshot x.png` takes a screenshot for verification and `--debug` opens DevTools. The system tray shows overall status on demand.

All server programs and IDC store data in **SQLite** by default (`db` in each JSON config sets the path; tables and demo data are created automatically on first start and survive restarts); setting `dsn` in the JSON (or IDC's `NETBAR_MYSQL_DSN`) switches seamlessly to **MySQL** (production mode). When an upgrade adds fields, the program automatically runs `ALTER TABLE ADD COLUMN`, so old databases do not need to be rebuilt.

portald acts as the business orchestration hub:
- checkin → query billingd for the member balance (members open the session using their balance; non-members use the default balance) → create a billingd session;
- checkout → settle with billingd → deduct the member balance by the actual charges;
- heartbeat-type requests → clientmgrd (the seat automatically comes online);
- machine report (`POST /api/agent/machine`, sent by guardiand at startup and every 30s with `machine_id` + `version`) → clientmgrd heartbeat with the source IP and client version → portald reports the machine list (incl. `version`) to IDC `/api/server/machines` immediately after login and every `report-interval` (default 30s); see `docs/REPORTING.md`;
- billing alerts (balance < 5 yuan or < 5 minutes remaining) → converted to `billing_alert` commands and delivered to the seat;

## 4.1 Cashier Console (`cashierd`, :19300)

The front-desk program lives in `3zy-cashier/` and is started by `scripts/start.sh` / `scripts/e2e.sh`:

```bash
cd 3zy-cashier
./bin/cashierd.exe    # reads cashierd.json (addr, portal, secret, db)
# portald.json's cashier-secret must equal cashierd.json's secret (default "netbar-cashier" in both)
```

Open `http://127.0.0.1:19300/` for the console (verification → card issuance → top-up → check-in/out → switch → call-staff inbox → per-seat billing lookup → remote lock/unlock → state). It only calls `portald` proxies and never connects to a business database. Its local SQLite stores only cashier operation logs — ID numbers stay on the server side (billingd masks the ID before storage).

Counter features mirroring the client UI: `GET /api/calls` lists customer call-staff events (from portald-persisted `call` events, newest 50), `POST /api/remote-command` queues `lock`/`unlock` for a seat (portald command queue → guardiand executes, same path as the client idle lock), and `GET /api/billing?machine_id=` proxies the live billing session (balance / remaining seconds / account).

Billing rate rules can be configured directly:

```bash
curl -X POST http://127.0.0.1:9101/api/pricing-rules -H 'Content-Type: application/json' \
  -d '{"id":"vip","name":"会员价","scope":"member","match":"vip","hourly_price":2,"daily_cap":100,"priority":9}'
# scopes: time (match "HH:MM-HH:MM", wraps midnight), member (tier), room (e.g. private)
```

The chosen rate is locked into the session at check-in (and on machine switch); checkout and switch use transactions with row locks on MySQL. Member top-ups call `billingd /api/session/renew` with the billing recharge reference, so an active session is extended once per recharge.

## 5. Licensing / Operations Reports / Remote O&M (Built into IDC)

IDC has a single main program, `idcd`; the former Licensing Service / Operations Reports / Remote O&M modules have been merged into it (the old `idc/` directory was removed, and the program moved to the root `3zy-IDC/`).

**Licensing**: issue a store license from the admin console's "License Management" tab (or via curl), and portald validates it automatically:

```bash
TOKEN=$(curl -s -H 'Content-Type: application/json' -d '{"username":"admin","password":"admin123"}' \
  http://127.0.0.1:19000/api/login | python -c "import json,sys;print(json.load(sys.stdin)['token'])")
# Issue: server_id corresponds to portald's -server-id
curl -s -H "X-Admin-Token: $TOKEN" -H 'Content-Type: application/json' \
  -d '{"server_id":"server-01","store_name":"云海网咖","seats":100,"modules":["billing","clientmgr","layer3"],"valid_until":"2027-12-31","grace_days":7}' \
  http://127.0.0.1:19000/api/licenses
# portald validates at startup and every 30 minutes; check the result locally:
curl -s http://127.0.0.1:19001/api/license
```

Rules: reject if there is no license, it is disabled, the fingerprint does not match, or it is not yet effective; after expiry, allow access within `grace_days` with a renewal prompt; reject once the grace period is exceeded.

**Operations reports**: billingd provides `GET /api/stats/daily?date=YYYY-MM-DD`; portald aggregates and reports via `POST /api/server/stats` every 6 hours (no report if a whole day has no data; idempotent overwrite for the same day). HQ query and export:

```bash
curl -s -H "X-Admin-Token: $TOKEN" "http://127.0.0.1:19000/api/reports/summary?from=2026-12-01&to=2026-12-07"
curl -s -H "X-Admin-Token: $TOKEN" "http://127.0.0.1:19000/api/reports/export.csv?from=2026-12-01&to=2026-12-07" -o report.csv
```

**Remote O&M**: portald reports an O&M heartbeat every minute (component health comes from the module connection hub; probe addresses can be overridden with the `NETBAR_<module>_URL` env var); no heartbeat for more than 15 minutes is treated as offline. Dashboard and alerts:

```bash
curl -s -H "X-Admin-Token: $TOKEN" http://127.0.0.1:19000/api/ops/status   # server health + license summary
curl -s -H "X-Admin-Token: $TOKEN" http://127.0.0.1:19000/api/ops/alerts   # alerts: offline / component down / low disk / license expiry
```

All three admin tabs — License Management / Operations Reports / Remote O&M — are implemented (lists, forms, summary cards, 15-second auto-refresh).

**Switching from SQLite to MySQL (production cutover)**:

```bash
# 1. Start each program once with the target DSN to auto-create its tables in MySQL (one DB per module)

# 2. Migrate the SQLite data with the migration tool
cd 3zy-server/common
go run ./cmd/dbmigrate -from ../billing/data/billingd.db \
  -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true"
# Optional: -tables limits tables, -truncate clears target tables first, -dry-run only counts without writing

# 3. In production, set "dsn" in each program's JSON config
```

Always back up the target MySQL database before migration, and manually verify row counts and key fields (member balances, order amounts) afterwards.

`portald` connects to each module in parallel at startup (2-second timeout); if a single module is unavailable it is simply marked `offline` and bootstrap is unaffected. The diskless `disklessd` (Go 版 `3zy-diskless`，独立部署在无盘服务器) listens on `:9105`, and calls `portald`'s `POST /api/diskless/auth?machine_id=A01` in reverse before mounting a session to validate seat authorization; every endpoint address can be overridden with `NETBAR_<module>_URL` (e.g. `NETBAR_DISKLESSD_URL=http://<无盘机>:9105`) for multi-machine deployment.

Verification:

```bash
curl http://127.0.0.1:19001/api/modules
curl "http://127.0.0.1:19001/api/bootstrap?lang=zh-CN"   # the modules field holds aggregated data from each module
curl -X POST "http://127.0.0.1:19001/api/diskless/auth?machine_id=A01"
curl http://127.0.0.1:19001/api/agent/events      # events reported by customer machines
curl "http://127.0.0.1:19001/api/agent/commands?machine_id=A01"
curl http://127.0.0.1:9103/api/machines           # clientmgr machine list incl. client version
curl http://127.0.0.1:19000/api/servers/server-01 # IDC server detail incl. machines + version
```

Connection status overview: open `http://127.0.0.1:19001/status` in a browser. The page draws the inbound connections of IDC → portald → six modules, diskless, and the customer-machine guardian in SVG, shows online/offline counts and cumulative request/failure counts at the top, and lists each connection's address, probe endpoint, latency, last success time, and errors in a table; unreachable connections are marked red rather than hidden. It refreshes every 5 seconds. The API version `GET /api/connections` returns the same data for script testing.

## 5. Start the Customer-Machine Client

The packaged client tier is flat in `dist/client/`: `guardiand.exe`, `patchd.exe`, `NetBarUI.exe` (the Electron UI packaged as a single portable exe) and the three JSON configs (`guardiand.json`, `patchd.json`, `NetBarUI.json`). A signed NSIS installer of the UI is also shipped in `dist/installers/client/` (see `docs/PACKAGING.md`).

**Config is JSON only: `-config <path>` > `<program>.json` next to the executable > `./<program>.json` > program defaults** (unknown keys are rejected). If no file exists, all defaults are used. The whole directory can be copied to a customer machine and launched by double-clicking.

```bash
cd 3zy-client/guardian && ./bin/guardiand.exe    # guardian service, starts per guardiand.json
cd ../ui && ./node_modules/electron/dist/electron.exe .   # dev UI (Electron; or `npm start`; see 3zy-client/ui/README)
cd ../patcher && ./bin/patchd.exe    # patcher (optional), starts per patchd.json
```

**Tamper-resistant deployment (recommended for production)**: guardiand has a built-in Windows service mode and watchdog. On each customer machine, run the following once from an administrator command prompt:

```bat
guardiand.exe -service install   :: register an auto-start system service, "NetBar Guardian", with auto-restart on failure (5s/5s/30s)
guardiand.exe -service start     :: start the service (the UI / patchd next to the daemon are then relaunched automatically by the watchdog; the default UI target is `NetBarUI.exe` next to `guardiand.exe`, working directory the exe's directory — point `watch-netbarui` / `watch-ui-dir` in `guardiand.json` at an installed `NetBarUI.exe` and its directory if the UI lives elsewhere)
```

Once running as a service: guardiand runs with SYSTEM privileges (ordinary users cannot kill it); it watches over the UI (`NetBarUI.exe` next to the daemon; if killed, it is relaunched on the current logged-in user's desktop and appears automatically after login) and `patchd.exe` (restarted automatically if killed, with logs in `logs/patchd.log`); if guardiand itself exits abnormally, the system restarts it; restarting any target more than 5 times within 10 minutes triggers an immediate local machine lock. Service-mode logs: `logs/guardiand-service.log`; watchdog status: `GET :19100/api/watchdog` (requires a token). To uninstall: `-service stop && -service uninstall`. Running in the foreground (for debugging) also enables the watchdog.

To change the machine ID, games root, etc., just edit the corresponding JSON, for example:

```json
{ "machine-id": "B07", "games-root": "D:\\Games", "portal": "http://10.0.0.10:19001" }
```

- `guardiand.json`: `addr`/`portal`/`machine-id`/`token-file`/`data` (state persistence)/`games-root` (game install root)/`apps-root`/`watchdog` (watchdog toggle, on by default)/`watch-interval`/`watch-max-restarts`/`watch-window`/`watch-netbarui`/`watch-ui-dir`/`watch-patchd`.
- `NetBarUI.json`: `base` (guardian service address)/`token-file` (must match guardiand)/`log-file` for the Electron customer UI (`3zy-client/ui/`).
- `patchd.json`: `peer-addr`/`portal`/`peers` (P2P nodes on the same subnet)/`poll`/`data`/`db`/`dsn`/`node-id`.

The Electron UI only connects to the local guardian service, reads the same token file and sends the `X-NetBar-Token` header, and handles login, bootstrap fetch, heartbeat, menu launches (game / common software / web page), update progress, calling the attendant / placing orders, and remote command polling; after a disconnection it automatically reconnects every 5 seconds. Billing balance and remaining time are no longer shown in the UI — they live in the system tray, which is updated from the same session data. See `3zy-client/guardian/protocol.md` for the local protocol.

`patchd` polls the patch config at the configured interval; for zip patches that are already effective but not yet applied, it downloads from a peer first and falls back to `portald` on failure (`/api/patches/config` and `/api/files/{zipID}` are proxied), verifies the SHA-256 hash, then extracts to `data/applied/<patchID>/`. `GET :19210/health` shows applied records and download-source stats.

**The UI does not crash if the guardian service is not running**: a missing token is only logged and retried; the UI window opens normally with a red banner at the top reading "Guardian service not ready…", and it connects automatically once the guardian service comes up.

**Verify UI rendering (Electron screenshot)**: in `3zy-client/ui/`, `npm start -- --snapshot=ui.png` saves a PNG when rendering finishes and exits, for regression checks of the menu, game grid, and detail page.

### Client Packaging

```bash
cd 3zy-client/guardian && go build -o bin/guardiand.exe ./cmd/guardiand
cd ../patcher && go build -o bin/patchd.exe ./cmd/patchd
bash scripts/package.sh     # full release into dist/ (flat green dirs with portable UI exe, zips, signed NSIS installers)
```

In the packaged dist the client tier is flat: `dist/client/` holds `guardiand.exe`, `patchd.exe`, `NetBarUI.exe` and their JSON configs. `NetBarUI.exe` is the Electron UI (`3zy-client/ui/`, HTML/CSS/JS renderer) packaged as a portable single exe; a signed NSIS installer is also produced at `dist/installers/client/netbar-client-setup-<version>.exe`.

> Font note: the UI loads from system fonts (preferring `simhei.ttf` / SimHei). SimHei does not include the half-width `¥` (U+00A5) or `⚠` (U+26A0), so the UI uses the full-width `￥` throughout and draws the warning and web icons as **custom vector graphics** to avoid rendering them as tofu boxes. For cross-platform distribution, an open-source Chinese font needs to be bundled, as noted in the TODO.

Verification (fill in the token file path actually used above):

```bash
TOKEN=$(cat "$APPDATA/netbar/guardian.token")
curl http://127.0.0.1:19100/health
curl -H "X-NetBar-Token: $TOKEN" http://127.0.0.1:19100/api/session
curl -H "X-NetBar-Token: $TOKEN" http://127.0.0.1:19100/api/queue
```

## 6. Verified Flows

- The IDC frontend build output (HTML/JS/CSS) is served correctly by the Go backend; in file fallback mode, upload, manifest, and delete APIs work.
- With all 6 backend modules running, `portald`'s `api/modules` shows 6 `online`, and bootstrap aggregates the balance, products, machine list, game versions, gateway/NVR status, and audit status.
- The reverse diskless authorization call returns `authorized: true`.
- Customer-machine guardian service: tokenless requests return 401; bootstrap passes through OEM/game menu; login creates a session, and heartbeats and attendant/order requests are queued; whitelisted games **actually launch and report their PID**, multiple instances are blocked while running, and non-whitelisted games return 404; `game_launch`/`game_exit` (including exit code) events reach portald; command delivery and acknowledgments work.
- IDC → client menu/resource sync (2026-12-22): `POST /api/sync` (the 「同步到客户端」 button) reaches `portald` over the signed channel within ~1s; the client UI polls `/api/bootstrap` every 5s through guardiand (30s bootstrap cache), and when `idc_revision` changes it rebuilds the active menu state (`refreshActiveNode` in `3zy-client/ui/renderer/app.js`) so added/renamed/removed sub-menus and resources show up without re-clicking the sidebar; e2e `[3b]` covers menu/resource CRUD + sync + portal bootstrap.
- Guardian persistence and recovery: `data` (in guardiand.json) persists sessions and the queue to disk; after a restart it restores `active` sessions and reports `session_restored`; when `portald` is stopped, backlogged events are written to disk and automatically re-reported after restart, clearing the queue.
- Offline degradation: when `portald` is stopped, events backlog in the local queue and are automatically re-reported after restart; the queue clears and `portal_connected` returns to `true`.
- Earlier verification: 7 resource types uploaded → 7 synced on the first run → bootstrap Chinese/English switching → file download → incremental update (0 downloads when nothing changed; 1 new item downloads only 1).

### Unified Menu and UI Rendering (added in this round)

- IDC uploads 5 resources (3 games + 2 common software apps, one of them a pure-URL web entry) → portald syncs → bootstrap's `menu` outputs 5 items with correct `categories` grouping → the guardian whitelist has the same 5 items.
- Menu item launch: a web entry returns "Opened the page in the default browser"; a common-software entry resolves the local path `apps/<id>/app.exe` correctly (explicitly reports "file not found" when not installed); non-whitelisted entries are rejected.
- UI rendering screenshot verification (`-snapshot`): tabs are generated automatically from `category` (All / Office / Common Software / Internet Cafe Games), cards distinguish games from common software, web entries have a custom-drawn globe icon in the top-right corner, and subtitles uniformly show the version number.
- Full billing-alert chain: billingd generates a `balance_low` alert → portald converts it to a `billing_alert` command → the guardian service's `/api/alert` returns `active: true` → a red banner at the top of the UI plus a custom-drawn warning triangle.

### Five-Area Layout and Global Color Scheme (added in this round)

- IDC uploads a `kind=layout` JSON (header text / sidebar / keywords / categories / sorting / footer ads / `theme` colors) → portald aggregates it into `bootstrap.layout` → the guardian service passes it through unchanged → the client renders the five areas per config, with the global color scheme driven by `theme`. The screenshot `.workbuddy/ui_layout2.png` confirms: the header showing '云海游戏' + welcome text + balance, 6 sidebar items with custom-drawn icons, the search box + keywords, a 6-column game grid with globe badges for web entries, and the 4399 footer ad all render correctly; the light-green theme comes from the IDC config.
- When the alert banner appears, the content area shifts down by `bannerOffset` so it no longer covers the search area and keywords.
- The search box supports keyboard input / backspace / Enter; keywords and category tags filter on click, and four sort modes can be switched; ad and keyword URLs are opened in the browser only after passing the guardian service's `/api/open-url` whitelist check.
- **All local HTTP clients disable the system proxy** (`Transport.Proxy=nil`): the client, guardian service, and portald connect directly to `127.0.0.1` end to end, so an environment `HTTP_PROXY` cannot intercept local requests and cause bootstrap fetch failures. An earlier screenshot showing "Guardian service not responding" was caused by exactly this proxy issue.

### Command Reliability Fix

The original implementation marked a command `sent` as soon as it was fetched; if a seat went offline before acknowledging, the command stayed stuck in `sent` forever — neither redelivered nor visible. It has been changed to **at-least-once delivery** semantics:

- `PendingCommands` in both `portald` and `clientmgrd` returns commands in `pending` and `sent` states; termination is handled by `ack` / `done` / `failed`; the seat deduplicates by command ID, so redelivery does not cause repeated execution.
- The UI's `pollCommands` now iterates over all commands awaiting acknowledgment (previously it only handled `cmds[0]`, leaving later commands stuck forever).
- Verified in practice: a historical alert command stuck in `sent` was redelivered, reached `done` normally, and its result text was written back successfully.

### layer3 and patcher (added in this round, verified end to end)

- IDC uploads a 9.3MB game zip → `GET /api/game-packages/config` delivers the hash/size/launch args → `layer3d` node A follows IDC's 4MB suggestion, splits into 3 Range requests, reaches `chunk_done=3/3`, passes whole-package SHA-256 verification, extracts, and generates `launch.json` (automatically locating `Game.exe` with `launch_args`).
- `layer3d` node B points to node A via `peers` in `layer3d.json`; all three game packages finish with `source=peer` and `downloads_from.peer=5`; the IDC admin "layer3" page / `GET /api/server/game-progress` shows full progress for server-01 and server-02 (version, percentage, source, chunks, install directory).
- IDC uploads a zip patch and schedules its effective time → `patchd` node A fetches the config at startup, verifies the hash, extracts and applies the patch, and records it in SQLite; node B obtains the same zip via peer P2P and applies it successfully (`downloads_from.peer=1`), with `/health` showing applied patches and source stats.
- Both programs support `dsn` in their JSON config to switch to MySQL; the current end-to-end verification uses SQLite.

### Cashier, rate rules and code APIs (verified in this round)

`bash scripts/e2e.sh` starts IDC + server programs + guardian + cashier and runs the full check suite (107 checks), all passing: health endpoints; real-name verification → one-time token → card issuance → VIP rate locked → check-in → portald balance proxy → cashier billing lookup → idempotent renewal → machine switch → checkout; bulk import / lookup / audit of resource code `WEB-E2E01`; module status, command stats, bootstrap, guardian health and cashier page; call-staff event → `call_staff` command → cashier call inbox → call ack (handled status reflected in the list); remote-command validation; patchd apply-result reporting; machine + client-version reporting (clientmgr `/api/machines` and IDC `/api/servers/server-01` carry `A01` with `version` = `3zy-client/guardian/VERSION`, see `docs/REPORTING.md`); and the cashier P0/P1 flow — open shift with opening cash (duplicate open rejected) → verified card issue → top-up with bonus and ledger → fast-rate session → checkout with cash + discount 0.5 + credit 1 → order filter by kind/machine/shift → credit settlement via WeChat → partial then full order refund → recharge refund deducting the member wallet → deposit collected at check-in with auto-refund on checkout → partial/full deposit refund → shift close with zero cash difference and summary checks → shift history → daily report. (2026-12-21 simplification: shop/ops/audit/game modules were removed, so the corresponding checks were retired; real-name records now land in billingd.)

Two legacy-database defects were found and fixed during the run: IDC's `CREATE INDEX ... (code)` ran before the old schema was upgraded, and the code generator used modulo 32 against a 31-character alphabet (panic while backfilling legacy rows). Both have regression tests.

## 7. Gap vs. the Target Architecture

Business modules currently return demo data and still need real MySQL and business logic; internals (3zy-IDC, portald, the six modules, layer3, diskless authorization, customer-machine guardian/patcher) uniformly use HTTP/JSON, so every API can be tested with curl and connection status is available at `/status`. Still to be added: authentication, WebSocket push, chunk-level incremental updates, download rate limiting. Diskless now has a real Go implementation (`3zy-diskless`: base-image sharing + differential write-back + instant restore over HTTP chunk protocol); PXE/iPXE boot and block-device drivers (iSCSI target / WDK virtual disk) remain client-side work. See the TODOs in each directory's README.
