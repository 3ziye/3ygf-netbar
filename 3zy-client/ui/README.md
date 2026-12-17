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

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
