# 3zy-client

## Purpose

A local program running on customer machines. An **Electron** UI handles what the customer sees, while a resident Go service handles billing state and fare-evasion prevention.

## Technology

The daemon services are pure Go (standard library); the UI is **Electron** (the Electron main process proxies HTTP to the daemon and the token never reaches the renderer). The UI and daemon communicate over HTTP/JSON + token on `127.0.0.1:19100` (see `guardian/protocol.md` for the protocol). Business data is written to MySQL via the store server; the local machine never connects to the database directly.

## Included Directories

- Release layout (`bash scripts/package.sh` → `dist/`): `dist/client/` is a flat green directory — `guardiand.exe`, `patchd.exe`, `NetBarUI.exe` (the Electron UI packaged as a single portable exe) and their JSON configs (`guardiand.json`, `patchd.json`, `NetBarUI.json`); copy the whole directory to a customer machine. Source builds go to each module's `bin/` directory (`go build -o bin/guardiand.exe ./cmd/guardiand`). Building the UI exe: `npm run dist` in `ui/` (electron-builder, outputs portable + NSIS installer).
- `ui/`: the Electron UI — frameless window with custom title bar, game menu, skinning, i18n, and customer-facing interactions. **The code lives directly in this directory** (`main.js` main process, `preload.js`, `renderer/`).
- `guardian/`: heartbeats, billing state, process protection, and remote commands.
- `patcher/`: an independent Go module, `patchd`, which periodically fetches IDC patch configs, verifies and extracts zip patches, and shares patches between customer machines over P2P.

The front-desk cashier program is deployed separately and is not in this directory.

## Conventions

- The UI only handles presentation and contains no security logic. Even after the UI is closed, the Go daemon can still lock or log off the machine.
- Customer machines do not connect directly to the IDC; all business requests go through the store server.

## Implemented

- `guardian/`: a runnable `guardiand` (independent go.mod) bound only to `127.0.0.1:19100`, with token authentication, a session state machine, an event queue, upstream `portald` synchronization and command polling; **real game process launching** (whitelist check + PID callback + prevention of multiple instances + exit-code reporting), **state persistence** (`-data` writes sessions and queues to disk, restoring sessions and replaying events after a restart), and whitelist launch pre-warming.
- `ui/`: the Electron UI, connecting only to the local daemon — login, bootstrap pass-through, balance countdown (turns red as a warning), heartbeats, real game launch (echoes the PID), update progress display, call-staff and order-placement buttons, broadcast command acknowledgements, and automatic reconnection.
- `patcher/`: a runnable `patchd` (independent go.mod) that fetches patch configs hourly, verifies and extracts zips, records applied patches in SQLite (including patch codes), and shares patches over local HTTP P2P; verified on two nodes.
- **Config files**: all three programs are configured only through JSON config files (default: the same-named `.json` next to the program, or `-config <path>`); CLI flags other than `-config` were removed (guardiand keeps `-service`). Each project has a `VERSION` file embedded at build time and shown by `/health` and the UI About dialog; packaged exes also carry a Windows version resource (right-click → Properties → Details). Release artifacts (flat green directories with JSON configs and portable UI exes, update zips, signed NSIS installers) are produced into `dist/` by `bash scripts/package.sh`.
- End-to-end verification: auth 401 / bootstrap pass-through / login and heartbeat / whitelist allowed and non-whitelist 404 / real process launch and multi-instance blocking / `game_exit` event reaching portald / session recovery after daemon restart / event backlog and replay / patch application via two-node P2P / end-to-end pass-through and card display of resource codes.


