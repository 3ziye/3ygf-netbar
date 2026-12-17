# 3zy-client

## Purpose

A local program running on customer machines. Ebitengine (a Go game engine) handles the rich UI, while a resident Go service handles billing state and fare-evasion prevention.

## Technology

The client is entirely pure Go: the UI uses **Ebitengine** (since 2026-12-04, replacing the original Godot approach; compiled into a single-file exe with no extra engine runtime), and the resident daemon uses the Go standard library. The UI and daemon communicate over HTTP/JSON + token on `127.0.0.1:19100` (see `guardian/protocol.md` for the protocol). Business data is written to MySQL via the store server; the local machine never connects to the database directly.

## Included Directories

- `output/`: **unified delivery directory** — the executables of the three programs and their respective JSON config files (`guardiand.exe + guardiand.json`, `NetBarUI.exe + NetBarUI.json`, `patchd.exe + patchd.json`); the whole directory can be copied directly to a customer machine for deployment. Build command for each program: `go build -o ../output/<程序名>.exe ./cmd/<入口>`.
- `ui/`: the Ebitengine UI — full-screen lock screen (TODO), game menu, animations, and customer-facing interactions. **The code lives directly in this directory** (`go.mod`, `cmd/netbarui/`, `internal/`).
- `guardian/`: heartbeats, billing state, process protection, and remote commands.
- `patcher/`: an independent Go module, `patchd`, which periodically fetches IDC patch configs, verifies and extracts zip patches, and shares patches between customer machines over P2P.

The front-desk cashier program is deployed separately and is not in this directory.

## Conventions

- The UI only handles presentation and contains no security logic. Even after the UI is closed, the Go daemon can still lock or log off the machine.
- Customer machines do not connect directly to the IDC; all business requests go through the store server.

## Implemented

- `guardian/`: a runnable `guardiand` (independent go.mod) bound only to `127.0.0.1:19100`, with token authentication, a session state machine, an event queue, upstream `portald` synchronization and command polling; **real game process launching** (whitelist check + PID callback + prevention of multiple instances + exit-code reporting), **state persistence** (`-data` writes sessions and queues to disk, restoring sessions and replaying events after a restart), and whitelist launch pre-warming.
- `ui/`: the Ebitengine version of the UI (a feature-equivalent port of the original Godot vertical slice), connecting only to the local daemon — login, bootstrap pass-through, balance countdown (turns red as a warning), heartbeats, real game launch (echoes the PID), update progress display, call-staff and order-placement buttons, broadcast command acknowledgements, and automatic reconnection.
- `patcher/`: a runnable `patchd` (independent go.mod) that fetches patch configs hourly, verifies and extracts zips, records applied patches in SQLite (including patch codes), and shares patches over local HTTP P2P; verified on two nodes.
- **Config files (2026-12-07)**: all three programs support JSON config files (by default the same-named `.json` in the program's own directory, overridable with `-config`), with precedence: explicit command-line arguments > config file > defaults; `output/` includes a full set of config samples and a `README.md` describing each field, and all three programs have been verified to load them correctly.
- End-to-end verification: auth 401 / bootstrap pass-through / login and heartbeat / whitelist allowed and non-whitelist 404 / real process launch and multi-instance blocking / `game_exit` event reaching portald / session recovery after daemon restart / event backlog and replay / patch application via two-node P2P / end-to-end pass-through and card display of resource codes.

## TODO

### 1. Session-Ready Loop (P0)

- [x] Define the local communication protocol (login, heartbeat, balance, commands, update progress; see `guardian/protocol.md`)
- [ ] Register the Go daemon as a Windows Service with auto-recovery from unexpected exits
- [x] UI session login and state (skeleton: default machine A01 / automatic guest login; member ID / ID card / QR-code login TODO)
- [x] Real-time balance and countdown display (skeleton: demo balance; real billing integration TODO)
- [x] Low-balance and countdown warnings: text turns red when less than 5 minutes remain or the balance is under 5 yuan, with a prompt
- [x] Game launch flow: UI click → Go daemon actually starts the process → PID callback → exit-code reporting
- [x] Automatic reconnection (background retry every 5 seconds, re-fetch bootstrap after recovery)
- [x] Event queue and session persistence to disk (`-data` flag, atomic writes)
- [ ] Installer, auto-start on boot, and first-run setup
- [x] Real billing integration: the login `checkin` event is forwarded via portald to billingd to create a session; the daemon refreshes the real-time balance and remaining seconds every 5 seconds via the billing proxy; logout is reported immediately to trigger settlement

### 2. Customer Self-Service (P1)

- [x] Menu cards display resource codes for easy on-site communication and troubleshooting
- [x] Call-staff button (event reported to portald; handling-status display TODO)
- [x] Order-placement button (event reported to portald; order-status display TODO)
- [ ] QR-code entry for top-ups / extra time
- [ ] Server broadcast pop-ups and store announcement board
- [ ] Customer self-service checkout and logoff
- [ ] Game categories, search, favorites, and recently played
- [ ] Search filtering by resource code; detail pop-up showing the code and a QR code
- [ ] Media section: category entry points, player / playback-page links, popularity and recently watched

### 3. Branding and Visuals (P1)

- [ ] Actually load OEM icons (the backend already sends `icon_file`; the UI does not use it yet)
- [ ] **Inject exe icon and version info** (rsrc / goversioninfo, replacing the icon at compile time for Ebitengine programs)
- [ ] **Bundle a Chinese font** (embed Source Han Sans via go:embed, with no dependency on the target machine's system fonts)
- [ ] **Build a set of custom-drawn UI widgets** (scrolling lists / input boxes / pop-ups, or evaluate ebitenui)
- [ ] Persist language and skin selections locally
- [ ] Skin preview thumbnails (currently only the skin name is shown)
- [ ] Game-themed cover images / video backgrounds (IDC theme resources)
- [ ] kage shader / particles / animated visuals
- [ ] Multi-resolution and multi-monitor support (logical resolution fixed at 1280x720; pending real-device verification with multiple DPIs)
- [ ] Full-screen kiosk mode (`ebiten.SetFullscreen`)
- [ ] Accessible large-font mode

### 4. Operations and Security (P2)

- [ ] Integrate patcher with the real portald proxy chain and report application results
- [ ] Register patcher as a Windows Service with auto-start on boot
- [ ] Client version upgrades and rollback
- [ ] Local log collection and reporting
- [ ] State cleanup after uninstall / restore
- [x] Authenticate local communication between the UI and the Go daemon (token file + `X-NetBar-Token`; caller-process whitelist TODO)
- [ ] Client integrity checks and tamper resistance
- [ ] Hardware information collection and reporting (CPU / GPU / memory / temperature)
- [ ] Remote screenshots and assistance (for network-staff troubleshooting)
- [ ] Process whitelist and anti-cheat
- [ ] Crash dumps and automatic session recovery (Ebitengine has no built-in crash handler; requires panic capture + automatic restart)

## Newly Identified Feature Ideas

- **Input method support**: Ebitengine text input requires custom IME handling (e.g., member search and top-up notes).
- **Gamepad / touch input**: Ebitengine's built-in gamepad API can be reused on touchscreen all-in-one machines.
- **Power-saving mode**: lower the TPS when a customer machine stays idle for a long time to save power.
- **Single-instance enforcement**: prevent the UI from being opened twice.
- **Advance low-balance warning**: notify the customer before the countdown ends, to avoid an abrupt logoff.
- **Game launch failure handling**: show error codes + limited automatic retries, rather than just changing a status label.
- **Network-staff shortcut panel**: lock / restart / broadcast, with front desk and network staff sharing one set of actions.
- **Store promotional slots**: IDC-configurable campaign banners and ad carousels, targeted by store / time slot.
- **Member preference memory**: save language, skin, and frequently played games per member account so they persist across machines.
- **Hardware anomaly alerts**: report to the ops program when temperature, disk space, or memory usage exceeds a threshold.
