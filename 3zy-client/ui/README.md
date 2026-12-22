# ui (Electron)

## Purpose

Everything the customer sees — the "look and feel". Built with **Electron** (v45.6.1): a mature UI stack with HTML/CSS/JS in the renderer for a tech-style interface.

## Tech

- Electron v45.6.1: the main process (Node.js) handles windows and networking; the renderer (Chromium) handles UI rendering.
- Frameless window (`frame: false`) + custom tech-style title bar; minimize/maximize/close use native window APIs.
- Pure HTML/CSS/JS renderer (no build step): CSS variables are driven by the IDC `layout` config for skinning.
- Data is proxied through the main process to the local daemon at `127.0.0.1:19100`; the token is probed and carried by the main process, never exposed to the renderer.
- External links go through an http/https whitelist (validated in the main process).
- The idle-lock QR ticket is created/polled through the main process proxy to `portald` (`-portal`, default `http://127.0.0.1:19001`); the renderer only displays the PNG and reacts to approval.

## Code layout

- `main.js`: main process — frameless window and native window controls (including fullscreen for the idle lock), token candidate probing (cwd → APP_DIR → APPDATA, switch source on 401), HTTP proxy to guardiand, QR ticket proxy to portald, `--snapshot` / `--sidebar` / `--detail` verification flags, external-link whitelist.
- `preload.js`: contextBridge exposes the `netbar` bridge (`api` / `win` / `qr` / `openExternal` / `snapshotReady` / `config`).
- `renderer/index.html` + `styles.css` + `app.js`: tech-style UI — title bar (client icon + 三叶工坊 + tagline, billing / call-staff / QR / idle-lock / settings tools), top bar (game menu logo + slogan + search), left menu tree, secondary menu bar, content area (card grid / category rankings), detail overlay, bottom ad, call-staff / billing dialogs, and a full-screen idle-lock overlay with password + QR unlock/login.
- `package.json`: `npm start` to launch; `electron@45.6.1` as a devDependency.

## Responsibilities

- Session login, balance and countdown display, top-up entry (entry pending).
- Game menu, software list, update progress display.
- Skin/theme switching: change the UI palette from server-delivered skin colors.
- OEM: software name (window title), default language and default skin come from server config.
- Multi-language: entries delivered by the server, switchable at runtime.
- Branding: the top-left title bar shows the client icon, `三叶工坊` and a short tagline (`轻松开玩`); the top bar shows the game-menu logo and a neutral slogan (`打开即玩，快乐不止一局`). Server-delivered `欢迎...` text is ignored, and billing words are never shown in the slogan.
- Billing: click the card icon in the title-bar tool area to open an in-app dialog with account balance, remaining time, account/machine/session ID and last sync time. It refreshes on open and every 5 seconds while open; `刷新` forces an update, while Esc / click-outside / `知道了` closes it.
- Call staff: click the headset icon in the title-bar tool area (next to idle lock). An in-app dialog offers four quick messages and a custom textarea (100 chars); `立即呼叫` posts the message to guardiand's `/api/call`, which forwards the machine ID and message to portal. Empty messages fall back to `顾客呼叫网管`; Esc / click-outside / `取消` closes the dialog.
- Idle lock: click the title-bar `锁` button — a password dialog appears first (set a 4-20 digit password on first use, or verify the existing one), and only after confirmation does the fullscreen sci-fi lock screen cover the whole UI. Unlock with that password or by phone QR confirmation. `扫码解锁` only unlocks; `扫码登录` also starts the seat session with the confirming user's ID. The QR uses portald's `mobile_entry` scene (120s, phone confirm), proxied by the main process.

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

- UI and interactions only; all state and commands go to the Go daemon over local HTTP/JSON (`127.0.0.1:19100` + token) — never directly to `portald` or IDC. The idle-lock QR is the one exception, and it is still proxied through the main process, not fetched by the renderer.
- No billing data stored, no process protection; anti-fee-evasion logic belongs in the daemon.
- On disconnect, show a clear message (red text in the title bar) and never display stale balances.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
