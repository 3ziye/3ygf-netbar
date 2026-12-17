# ui (Electron)

## Purpose

Everything the customer sees — the "look and feel". Built with **Electron** (v45.6.1): a mature UI stack with HTML/CSS/JS in the renderer for a tech-style interface.

## Tech

- Electron v45.6.1: the main process (Node.js) handles windows and networking; the renderer (Chromium) handles UI rendering.
- Frameless window (`frame: false`) + custom tech-style title bar; minimize/maximize/close use native window APIs.
- Pure HTML/CSS/JS renderer (no build step): CSS variables are driven by the IDC `layout` config for skinning.
- Data is proxied through the main process to the local daemon at `127.0.0.1:19100`; the token is probed and carried by the main process, never exposed to the renderer.
- External links go through an http/https whitelist (validated in the main process).

## Code layout

- `main.js`: main process — frameless window and native window controls, token candidate probing (cwd → APP_DIR → APPDATA, switch source on 401), HTTP proxy to guardiand, `--snapshot` / `--sidebar` / `--detail` verification flags, external-link whitelist.
- `preload.js`: contextBridge exposes the `netbar` bridge (`api` / `win` / `openExternal` / `snapshotReady` / `config`).
- `renderer/index.html` + `styles.css` + `app.js`: tech-style UI — top bar (title bar, balance/time, language, search), left menu tree, secondary menu bar, content area (card grid / category rankings), detail overlay, bottom ad.
- `package.json`: `npm start` to launch; `electron@45.6.1` as a devDependency.
- The legacy Go UI code remains in `cmd/` and `internal/` but is no longer maintained.

## Responsibilities

- Session login, balance and countdown display, top-up entry (entry pending).
- Game menu, software list, update progress display.
- Skin/theme switching: change the UI palette from server-delivered skin colors.
- OEM: software name (window title), default language and default skin come from server config.
- Multi-language: entries delivered by the server, switchable at runtime.
- Entry points for call-staff, product orders, and similar interactions.

## Running

1. First start `guardiand` from `guardian` (it generates the token file).
2. Install dependencies and prepare the Electron binary on first run (use a mirror on restricted networks, see below):

```bat
cd 3zy-client\ui
npm install --save-dev electron@45.6.1
npm start
```

> **Electron binary download**: `npm install` may install the package without downloading the binary (GitHub access is restricted). Use the mirror `ELECTRON_MIRROR=https://npmmirror.com/mirrors/electron/` to fetch the matching zip, extract it into `node_modules/electron/dist`, and write `electron.exe` into `node_modules/electron/path.txt`.
>
> **Startup note**: if the environment has `ELECTRON_RUN_AS_NODE=1`, clear it before starting (`env -u ELECTRON_RUN_AS_NODE -u NODE_OPTIONS npm start`), otherwise Electron runs in Node mode.

## Screenshot verification

```bat
npm start -- --snapshot=ui.png --sidebar=hot_games --detail=game_xxx
```

After rendering completes, it saves a PNG and exits, for regression checks of menus, rankings and detail pages.

## Conventions

- UI and interactions only; all state and commands go to the Go daemon over local HTTP/JSON (`127.0.0.1:19100` + token) — never directly to `portald` or IDC.
- No billing data stored, no process protection; anti-fee-evasion logic belongs in the daemon.
- On disconnect, show a clear message (red text in the title bar) and never display stale balances.

## TODO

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
- [ ] Embed web-type top-level menus in an iframe (currently an entry card + open in browser)
- [ ] Drag-to-reorder menu tree and custom secondary-menu icons (the IDC editor currently uses numeric ordering)

### Visuals and adaptation

- [ ] Layout theme switching: IDC config with multiple themes and a theme selector in the UI (currently only skin colors)
- [ ] Content-page animation: hover transitions, page-switch animations, loading skeletons (CSS transition / animation)
- [ ] Responsive layout: grid columns and layout reflow on window resize / large screens (currently fixed)
- [ ] Game theme cover images (IDC theme resources → card backgrounds)
- [ ] Real OEM icon loading (`oem.icon_file` → `/api/files/{id}` downloaded at runtime)
- [ ] Skin preview thumbnails (currently only the skin name is shown)
- [ ] Fullscreen kiosk mode: client machines locked fullscreen by default (`kiosk` / fullscreen flag)
- [ ] Accessible large-font mode
- [ ] Packaging and distribution: electron-builder installer / single file (with icon, version info, default assets)

### Communication reliability

- [ ] WebSocket long connection instead of polling (balance, commands, progress pushes)
- [ ] Local bootstrap cache: show the last menu even when the daemon is unavailable
- [ ] Persist language / skin selection to local config
- [ ] Single-instance lock (`app.requestSingleInstanceLock`, prevent a second UI)
- [ ] Version negotiation between UI and daemon: boot response includes the guardiand version, prompt an upgrade on mismatch

### Newly identified features

- [ ] Pop-up reminder in the last 5 minutes of countdown (with a renew button)
- [ ] Network-staff shortcut panel (lock / restart / broadcast)
- [ ] Store campaign banners and ad carousel (IDC config, targeted by store / time slot)
- [ ] Member preference memory: language, skin and favorite games saved per account
- [ ] Degraded UI mode when the daemon is abnormal: show cached menu, disable launch and orders
- [ ] Independent refresh of layout regions: apply `layout` changes incrementally without refetching the whole bootstrap
- [ ] Wire up login / register entry points: the top area already renders per layout text; clicks should go to member login / top-up flows (currently display only)
- [ ] Real sorting for the popular slot: order by `hot` flag / click counts / IDC recommendation config
- [ ] Real ranking data: IDC-delivered popularity / sales fields, or sort by measured clicks (currently list order)
- [ ] Window state persistence: save maximized / position / size to local config and restore on restart
- [ ] Crash recovery: main-process exception handling + auto-restart (recover from a white renderer screen)
- [ ] Touch / large-screen all-in-one interaction adaptation (hover → tap, large-button mode)
