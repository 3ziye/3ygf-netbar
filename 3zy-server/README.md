# 3zy-server

## Purpose

Deployed on the internet cafe's local server, it is the business and infrastructure hub of a single store: it connects upward to the IDC and manages all customer machines below. It is not a single program, but a set of independently deployed service processes.

## Technology

Go business services + MySQL (the only database); diskless management uses C++. Real-name records and the member wallet live in billingd (future public-security identity integration). Machine status is stored in `machines.status + last_heartbeat`, with an in-process Go `sync.Map` as a short-term cache; Redis is not used. Inter-process communication uses standard-library HTTP/JSON (local loopback, 2-second timeout, directly testable with curl); intra-process events use a MySQL event table. The `portald` `/status` page shows the status and count of every connection in real time, marking unreachable ones in red.

## Program List (4 in Total)

| Program | Directory | Executable | Responsibility |
| --- | --- | --- | --- |
| portal | `portal/` | `portald` | Sole connection point for the customer-machine game menu; aggregates menu, balance, update progress, and remote commands |
| Billing | `billing/` | `billingd` | Session start/end, rates, timed billing, member wallet, real-name records (future public-security identity integration) |
| Client manager | `clientmgr/` | `clientmgrd` | Client list, online status, heartbeats, grouping, remote commands |
| Layer 3 (games) | `layer3/` | `layer3d` | The game service: three-tier update download (IDC → store cache → client patcher), node P2P, update status reporting |
| Diskless service | `diskless/` | `disklessd` | PXE/iSCSI boot, images and differencing write-back (C++) |

All programs have code in place: `portald`, `billingd`, `clientmgrd`, and `layer3d` each have their own `go.mod` and can be compiled and run; `diskless/` contains C++ sources and CMakeLists. `portald` has implemented concurrent connections and failure degradation to each module. 2026-12-21 simplification: the shop / game / ops / audit services were removed; members and real-name verification moved into billingd; game distribution is handled by layer3d end to end.

Unified deployment artifacts are under `output/`: the exes of 8 Go programs + their identically named JSON config files (`portald.json`, `billingd.json`, …); the whole directory can be copied to the store server and run as-is. The diskless C++ program is built separately and is not included. On startup each program automatically reads `<program-name>.json` from its own directory (or you can specify it explicitly with `-config`); config items map one-to-one to command-line flags, with precedence: explicit command-line arguments > config file > defaults. See `output/README.md` for descriptions of each config item.

## Merge Notes

- 2026-12-21: **shop / game / ops / audit removed**. Member wallet + real-name records are in billingd (public-security identity integration goes there); game updates are handled by layer3d (three-tier: IDC → store cache → client patcher, design in `docs/PATCH-SERVICE.md` for the patcher side); gateway/surveillance integration is dropped for now and can be re-scoped later if needed.
- The customer-machine game menu connects only to **portal**, which aggregates the capabilities of all programs, so the client does not need to know which back-end programs exist.
- Billing, clientmgr, and diskless remain separate: their responsibilities and crash boundaries differ, and merging them would reduce stability.

## Conventions

- Customer machines must pass billing verification before boot; unauthorized machines cannot enter the system.
- All business data is written to MySQL; never connect directly to a customer machine's database.
- Each program has its own config, logs, and start/stop lifecycle; they share a single MySQL initialization script.
- All resources carry a stable `code` (e.g., `GAME-...`, `PATCH-...`), which is passed through by `portald` and `layer3d` to ease cross-end communication; the internal `id` is still used for file/version addressing.
- Single-machine status changes must go through a transaction to avoid duplicate sessions.


