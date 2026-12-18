# Client-Machine Local Communication Protocol v1

## 1. Connection boundary

```text
ui (Electron)  --127.0.0.1:19100/X-NetBar-Token-->  Go daemon  --HTTP/JSON-->  store portal portald(:19001)
```

- The UI connects **only to the local daemon** — never directly to `portald`, IDC, or any business module.
- The daemon **binds only to `127.0.0.1`** and never listens on external NICs; upstream it connects only to `portald`.
- The protocol is currently HTTP/JSON (Go standard library, no external dependencies). Once the API is stable it can be replaced wholesale with gRPC while keeping the same paths and fields.

## 2. Authentication

1. At startup the daemon generates a random token and writes it to a token file:
   - Windows: `%APPDATA%\netbar\guardian.token`
   - Other systems: `~/.config/netbar/guardian.token`
   - Override the path with `-token-file`.
2. At startup the UI reads the same file, then sends this header on every request: `X-NetBar-Token: <token>`.
3. Requests with a mismatched token return `401`, and the token is never written into log bodies.
4. The token file is readable only by the current user (mode 0600).

## 3. Endpoint list

| Method | Path | Description |
| --- | --- | --- |
| GET | `/health` | Health check (no token required); returns version, session status, upstream connection status |
| GET | `/api/bootstrap?lang=&machine_id=` | Resource bundle fetched and cached from `portald` (OEM / language / skins / game menu / update list / module status / **UI layout**), passed through unchanged with exactly the same structure as `portald`. `machine_id` is appended from the daemon's `-machine-id` flag; a machine in a client-machine group receives only that group's games/menu/categories plus a top-level `group` (`id`, `name`, `disk_image`), while an ungrouped machine receives the full catalog. The machine ID is part of the bootstrap cache key. |
| POST | `/api/session/login` | Session login; params `machine_id`, `account`, `ticket` |
| GET | `/api/session` | Current session: balance, remaining seconds, status, session ID |
| POST | `/api/session/logout` | Logout and settle the session |
| POST | `/api/heartbeat` | Heartbeat; updates `last_seen` and enqueues an event |
| POST | `/api/games/launch` | Launch a game, param `game_id`; only games in the bootstrap whitelist may start |
| POST | `/api/menu/launch` | Open a menu entry, param `entry_id`; `file` starts a local program, `url` opens it in the default browser |
| GET | `/api/menu` | Menu entry whitelist (games + common software + web pages) |
| POST | `/api/open-url` | Open an arbitrary `http(s)` URL from the layout config (recommended terms / ads); requires an active session, param `url` |
| GET | `/api/updates` | Update task list and progress |
| GET | `/api/commands` | Remote commands issued by the server (lock / logout / restart / broadcast) |
| POST | `/api/commands/{id}/ack` | Command acknowledgment |
| POST | `/api/call` | Call staff; enqueued for reporting |
| POST | `/api/orders` | Place a product order; enqueued for reporting |
| GET | `/api/queue` | Inspect pending events (debugging and offline reconciliation) |
| GET | `/api/files/{id}` | Pass-through download of a resource file from `portald` (icons, covers, etc.) |
| GET | `/api/watchdog` | Watchdog status: running / restart counts / whether guarding was abandoned for each target (debugging) |

Menu entries (elements of `GET /api/menu` and `bootstrap.menu`) carry game details and launch parameters in addition to the base fields, all delivered by the IDC config backend:

| Field | Description |
|---|---|
| `launch_args` | Local program launch arguments; split with `strings.Fields` and passed to `exec.Command(exe, args...)`, e.g. `-windowed -noborder` |
| `description` | Game detail intro |
| `icon` | Icon resource ID or URL (the client currently shows a color block + first character; image rendering pending) |
| `developer` | Developer / publisher |
| `hot` | Whether to show the "hot" badge |

`layout.ads[]` in bootstrap is the internet-cafe marketing slot (`position` = footer/banner/popup, time window, ordering); the client currently renders the footer text slot.

## 4. Core data structures

Session state:

```json
{
  "session_id": "S-20261204-0001",
  "machine_id": "A01",
  "account": "guest",
  "status": "active",
  "balance": 28.5,
  "remaining_seconds": 7200,
  "last_seen": "2026-12-04T13:40:00+08:00"
}
```

`status` values: `offline` (not logged in), `active` (session running), `locked` (machine locked), `ended` (logged out).

Command:

```json
{"id": "C-001", "action": "lock", "payload": {"reason": "insufficient balance"}, "created_at": "..."}
```

Event queue item:

```json
{"id": "E-001", "type": "heartbeat", "payload": {...}, "created_at": "..."}
```

Errors are uniformly `{"error": "error description"}`; HTTP status codes are `400` (bad parameters), `401` (invalid token), `404` (resource not found), and `502` (upstream unavailable).

## 5. Session state machine

```text
offline --login--> active --logout--> ended
                    |  ^
                    +--+  heartbeat renewal

active --lock command--> locked --unlock command--> active
```

- On `login` the daemon generates a `session_id` and enqueues a `checkin` event; after server confirmation the state stays `active`.
- Heartbeat period is 5 seconds. With no heartbeat for over 30 seconds the UI should show a "connection error", but the daemon still retains the ability to lock the machine.
- When remaining seconds reach 0 or the balance is insufficient, the daemon switches to `locked` and writes a local event without waiting for the server — **safety first**.
- During brief server outages events stay in the local queue and are reported by `id` order after recovery, avoiding duplicate settlements.

## 6. Game launch boundary

- The daemon keeps the game whitelist parsed from `bootstrap.games` (ID → name/version).
- `POST /api/games/launch` only accepts a `game_id` in the whitelist; otherwise it returns `404`.
- Real process launch is implemented: `POST /api/games/launch` spawns the whitelisted exe, returns the PID, reports `game_exit` with the exit code, and blocks a second instance; crash auto-restart is still on the TODO list.
- Before launching, the daemon checks session state: anything other than `active` is rejected outright to prevent unpaid usage.

## 7. Relationship to the gRPC plan

The paths, fields and state machine in this protocol are the contract source for the future gRPC service. On upgrade:

- `GET /api/bootstrap` → `Portal.Bootstrap`
- `POST /api/session/login` → `Guardian.Login`
- `GET /api/commands` → `Guardian.WatchCommands` (server stream)
- The remaining endpoints map one-to-one; JSON field names are the protobuf field names (keeping snake_case).
