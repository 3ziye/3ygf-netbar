# Go Daemon Service

## Purpose

A resident Windows service on client machines — the real security and billing boundary.

## Tech

Go standard library + `golang.org/x/sys` (Windows service / WTS); communicates with the local UI (Ebitengine) over `127.0.0.1:19100` HTTP/JSON with token auth (can move to gRPC once the API stabilizes); communicates with the store server over HTTP/JSON.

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

All code lives in this directory: `go.mod` (module `netbar-guardian`), `cmd/guardiand/` (entry point), `internal/agent/` (session state machine), `internal/winsvc/` (Windows service + launching GUI in a user session), `internal/watchdog/` (watchdog), `internal/protocol/` (protocol structs), `protocol.md` (protocol doc). Build output goes to `../output/guardiand.exe`, with config at `../output/guardiand.json`.

- **Config file**: by default `guardiand.json` next to the exe (override with `-config`), using the same names as the CLI flags (`addr`/`portal`/`machine-id`/`token-file`/`data`/`games-root`/`apps-root`/`watchdog`/`watch-interval`/`watch-max-restarts`/`watch-window`/`watch-netbarui`/`watch-patchd`); priority is explicit CLI args > config file > defaults, and the startup log prints how many entries took effect.
- **Windows service mode** (`-service install/uninstall/start/stop/run`): `install` registers the auto-start service `NetBarGuardian` with failure recovery (5s / 5s / 30s; admin rights required); in service mode the working dir switches to the exe folder and logs go to `logs/guardiand-service.log`; an abnormal exit ends with a non-zero code so SCM restarts it — **the daemon comes back even if killed**.
- **Watchdog** (on by default): guards `NetBarUI.exe` and `patchd.exe` next to the exe, relaunching them if not running; in service mode GUI targets are brought to the **currently logged-in user's desktop** via WTS (`WTSQueryUserToken` + `CreateProcessAsUser`), so the UI appears as soon as a user logs in after boot; if restarts exceed the window limit (5 in 10 minutes by default) it stops guarding that target and locks the machine immediately (when a session is active). Check status with `GET /api/watchdog`. When patchd is launched by the watchdog its output goes to `logs/patchd.log`.
- Binds only `127.0.0.1:19100`; on startup generates a random token into the token file (default `%APPDATA%\netbar\guardian.token`, `data/guardian.token` recommended for output deployment; mode 0600). The UI calls with `X-NetBar-Token`; requests without a token get 401.
- Local API: health check, bootstrap pass-through (30-second cache), login/session/logout, heartbeat, game launch, update tasks, command polling and acknowledgment, call staff, product orders, pending-event queue, resource file pass-through, running process list.
- Builds the game whitelist from bootstrap `games`; launching a game requires an `active` session and the game to be whitelisted, otherwise the request is rejected.
- **Real process launch** (`-games-root` configures the game install root): after whitelist validation, spawns `gamesRoot/<game_id>/game.exe` via `os/exec` and returns the PID and executable path; multiple instances of the same running game are blocked; a background wait reports the exit code, and `game_launch` / `game_exit` (with exit code and duration) and `launch_failed` (missing file, start failure) are written to the event queue. Without `-games-root` it stays in demo mode and only validates.
- **State persistence** (`-data` configures the data directory): session, event queue, sequence and acknowledged commands are written to `guardian-state.json` (temp file + atomic replace); on restart the session is restored and a `session_restored` event is reported, so unreported events aren't lost.
- **Whitelist warm-up**: pre-fetches bootstrap at startup; if the whitelist is empty, launching a game refreshes it once to avoid false "not in whitelist" errors.
- Every 5 seconds it polls `portald` for commands and reports the event queue; `portald` provides `POST /api/agent/events` and `GET /api/agent/commands`. When the server is unreachable, events are kept on disk and reported by ID after recovery.
- Verified: auth 401, bootstrap pass-through, login/heartbeat, whitelisted launch and non-whitelisted 404, real process launch (PID returned), multi-instance blocking, `game_exit` event reaching portald, session restored after daemon restart with `session_restored` reported, event backlog after stopping `portald`, and automatic catch-up with a cleared queue after restart.

## TODO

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
- [ ] Encrypt local cache: balance and session state not stored in plain text

### Operations and observability

- [ ] Logs and crash dumps, size-based rotation and periodic reporting
- [ ] Hardware info collection (CPU / GPU / memory / disk / temperature) reported to the ops program
- [ ] Hardware threshold alerts (overheating, low disk, abnormal memory usage)
- [ ] Remote screenshot and assistance (for network-staff troubleshooting, with a customer consent prompt)
- [ ] Client version upgrade and rollback (daemon self-update)
- [ ] State cleanup after uninstall / restore-card reset

### Newly identified features

- [ ] Offline grace period: keep timing by local rules during brief server outages, reconcile afterward
- [ ] Auto-reconnect the UI after multi-monitor / resolution changes
- [ ] Daemon health self-check port (for ops to batch-inspect client machines)
- [ ] Integrate the startup authorization chain with the diskless program `disklessd` (currently only a C++ skeleton calls portald)
- [ ] Local decrement of remaining session time: the UI display doesn't depend on the server between heartbeats; thresholds trigger pre-reminder events
- [ ] Report balance-deduction events: game process runtime as the billing basis reported to portald (reconciled with billingd)
- [ ] Relay call-staff / order events: portald forwards `call` / `order` events to clientmgrd / shopd to close the loop
- [ ] Report retry backoff: exponential backoff on repeated failures to avoid high-frequency useless requests
