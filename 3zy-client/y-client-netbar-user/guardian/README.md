# Go Daemon Service

## Purpose

A resident Windows service on client machines — the real security and billing boundary.

## Tech

Go standard library + `golang.org/x/sys` (Windows service / WTS); communicates with the local UI (Electron) over `127.0.0.1:19100` HTTP/JSON with token auth (can move to gRPC once the API stabilizes); communicates with the store server over HTTP/JSON.

## Responsibilities

- Periodically report heartbeats; cache state locally during network outages and report the backlog once connectivity returns.
- Receive remote commands: lock machine, logout, restart, broadcast message.
- Process protection: keep the UI or itself from being closed or cracked to evade fees.
- Run game update download tasks and report progress back to the UI for display.

## Conventions

- Renders no UI; never writes MySQL directly — state is persisted through the store server.
- Keeps working even when the UI is closed.
- Must self-recover and report if it exits unexpectedly.

## Implemented

All code lives in this directory: `go.mod` (module `netbar-guardian`), `cmd/guardiand/` (entry point), `internal/agent/` (session state machine), `internal/winsvc/` (Windows service + launching GUI in a user session), `internal/watchdog/` (watchdog), `internal/protocol/` (protocol structs), `protocol.md` (protocol doc). Build output goes to `bin/guardian.exe`; config is `guardiand.json` next to the exe (in the packaged dist: `dist/client/guardian.exe` + `guardiand.json`).

- **Config file**: `guardiand.json` next to the exe (or `-config <path>`), keys `addr`/`portal`/`machine-id`/`token-file`/`data`/`games-root`/`apps-root`/`watchdog`/`watch-interval`/`watch-max-restarts`/`watch-window`/`watch-netbarui`/`watch-ui-dir`/`watch-patchd`; there are no other CLI flags except `-service`, and the startup log prints how many entries took effect. Version comes from `3zy-client/y-client-netbar-user/guardian/VERSION` (`GET /health` → `version`).
- **Windows service mode** (`-service install/uninstall/start/stop/run`): `install` registers the auto-start service `NetBarGuardian` with failure recovery (5s / 5s / 30s; admin rights required); in service mode the working dir switches to the exe folder and logs go to `logs/guardiand-service.log`; an abnormal exit ends with a non-zero code so SCM restarts it — **the daemon comes back even if killed**.
- **Watchdog** (on by default): guards the UI and `patcher.exe` next to the exe, relaunching them if not running. By default the UI target is `NetBarUI.exe` next to `guardian.exe`, with working directory the exe's directory (in `dist/client/` the UI is the portable `NetBarUI.exe`). When the UI is installed from the NSIS installer elsewhere, set `watch-netbarui` / `watch-ui-dir` in `guardiand.json` to the installed `NetBarUI.exe` and its directory. In service mode GUI targets are brought to the **currently logged-in user's desktop** via WTS (`WTSQueryUserToken` + `CreateProcessAsUser`), so the UI appears as soon as a user logs in after boot; if restarts exceed the window limit (5 in 10 minutes by default) it stops guarding that target and locks the machine immediately (when a session is active). Check status with `GET /api/watchdog`. When patcher is launched by the watchdog its output goes to `logs/patchd.log`.
- Binds only `127.0.0.1:19100`; on startup generates a random token into the token file (default `%APPDATA%\netbar\guardian.token`, `data/guardian.token` recommended for output deployment; mode 0600). The UI calls with `X-NetBar-Token`; requests without a token get 401.
- Local API: health check, bootstrap pass-through (30-second cache), login/session/logout, heartbeat, game launch, update tasks, command polling and acknowledgment, call staff, product orders, pending-event queue, resource file pass-through, running process list.
- Builds the game whitelist from bootstrap `games`; launching a game requires an `active` session and the game to be whitelisted, otherwise the request is rejected.
- **Real process launch** (`-games-root` configures the game install root): after whitelist validation, spawns `gamesRoot/<game_id>/game.exe` via `os/exec` and returns the PID and executable path; multiple instances of the same running game are blocked; a background wait reports the exit code, and `game_launch` / `game_exit` (with exit code and duration) and `launch_failed` (missing file, start failure) are written to the event queue. Without `-games-root` it stays in demo mode and only validates.
- **State persistence** (`-data` configures the data directory): session, event queue, sequence and acknowledged commands are written to `guardian-state.json` (temp file + atomic replace); on restart the session is restored and a `session_restored` event is reported, so unreported events aren't lost.
- **Whitelist warm-up**: pre-fetches bootstrap at startup; if the whitelist is empty, launching a game refreshes it once to avoid false "not in whitelist" errors.
- Every 5 seconds it polls `portal` for commands and reports the event queue; `portal` provides `POST /api/agent/events` and `GET /api/agent/commands`. When the server is unreachable, events are kept on disk and reported by ID after recovery.
- **Machine + version report**: at startup and every 30 seconds (every 6th loop tick) it POSTs `{machine_id, version}` to `portal /api/agent/machine` (best effort, not queued); portal adds the source IP and forwards it to y-server-clientmgr as a heartbeat, and the store server then reports it to IDC. Full chain: `docs/REPORTING.md`.
- Verified: auth 401, bootstrap pass-through, login/heartbeat, whitelisted launch and non-whitelisted 404, real process launch (PID returned), multi-instance blocking, `game_exit` event reaching portal, session restored after daemon restart with `session_restored` reported, event backlog after stopping `portal`, and automatic catch-up with a cleared queue after restart.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
