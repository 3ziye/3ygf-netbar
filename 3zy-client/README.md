# 3zy-client

## Purpose

A local program running on customer machines. An **Electron** UI handles what the customer sees, while a resident Go service handles billing state and fare-evasion prevention.

## Technology

The daemon services are pure Go (standard library); the UI is **Electron** (finalized 2026-12-18, replacing the earlier Ebitengine approach; the Electron main process proxies HTTP to the daemon and the token never reaches the renderer). The UI and daemon communicate over HTTP/JSON + token on `127.0.0.1:19100` (see `guardian/protocol.md` for the protocol). Business data is written to MySQL via the store server; the local machine never connects to the database directly.

## Included Directories

- `output/`: **unified delivery directory** — the Go executables and their JSON config files (`guardiand.exe + guardiand.json`, `patchd.exe + patchd.json`); the whole directory can be copied directly to a customer machine for deployment. Build command for each program: `go build -o ../output/<程序名>.exe ./cmd/<入口>`. The Electron UI is not built — it ships as the `ui/` directory (needs `node_modules`, launch with `electron.exe .` or `npm start`).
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
- **Config files (2026-12-07)**: all three programs support JSON config files (by default the same-named `.json` in the program's own directory, overridable with `-config`), with precedence: explicit command-line arguments > config file > defaults; `output/` includes a full set of config samples and a `README.md` describing each field, and all three programs have been verified to load them correctly.
- End-to-end verification: auth 401 / bootstrap pass-through / login and heartbeat / whitelist allowed and non-whitelist 404 / real process launch and multi-instance blocking / `game_exit` event reaching portald / session recovery after daemon restart / event backlog and replay / patch application via two-node P2P / end-to-end pass-through and card display of resource codes.

## TODO

统一待办见 [TODO.md](../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
