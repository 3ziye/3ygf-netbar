# 3zy-server

## Purpose

Deployed on the internet cafe's local server, it is the business and infrastructure hub of a single store: it connects upward to the IDC and manages all customer machines below. It is not a single program, but a set of independently deployed service processes.

## Technology

Go business services + MySQL (the only database); diskless management uses C++; auditing is integrated via API with the locally designated system. Machine status is stored in `machines.status + last_heartbeat`, with an in-process Go `sync.Map` as a short-term cache; Redis is not used. Inter-process communication uses standard-library HTTP/JSON (local loopback, 2-second timeout, directly testable with curl); intra-process events use a MySQL event table. The `portald` `/status` page shows the status and count of every connection in real time, marking unreachable ones in red.

## Program List (9 in Total)

| Program | Directory | Executable | Responsibility |
| --- | --- | --- | --- |
| portal | `portal/` | `portald` | Sole connection point for the customer-machine game menu; aggregates menu, balance, products, update progress, and remote commands |
| Billing | `billing/` | `billingd` | Session start/end, rates, timed billing |
| Shop | `shop/` | `shopd` | Members, top-ups, products, payments |
| Client manager | `clientmgr/` | `clientmgrd` | Client list, online status, heartbeats, grouping, remote commands |
| Game | `game/` | `gamed` | Game library management + download + chunk verification + P2P distribution |
| Layer 3 | `layer3/` | `layer3d` | Downloads full game zips and launch configs from the IDC, transfers between nodes over P2P, and reports update status |
| Diskless service | `diskless/` | `disklessd` | PXE/iSCSI boot, images and differencing write-back (C++) |
| Ops | `ops/` | `opsd` | Unified integration of gateway traffic control + NVR surveillance |
| Audit integration | `audit/` | `auditd` | Receives real-name verification results, regulatory reporting, log retention |

All 9 programs have code skeletons in place: `portald`, the 6 Go business modules, and `layer3d` each have their own `go.mod` and can be compiled and run; `diskless/` contains C++ sources and CMakeLists. `portald` has implemented concurrent connections and failure degradation to each module; the 6 business modules are wired to real SQLite data; `layer3d` has completed resumable chunked downloads and two-node P2P verification.

Unified deployment artifacts are under `output/`: the exes of 8 Go programs + their identically named JSON config files (`portald.json`, `billingd.json`, …); the whole directory can be copied to the store server and run as-is. The diskless C++ program is built separately and is not included. On startup each program automatically reads `<program-name>.json` from its own directory (or you can specify it explicitly with `-config`); config items map one-to-one to command-line flags, with precedence: explicit command-line arguments > config file > defaults. See `output/README.md` for descriptions of each config item.

## Merge Notes

- The former "Game Update" and "Game Management" were merged into **game**: game library metadata is tightly coupled with download and distribution, and splitting them would only add an extra interface layer.
- The former "Gateway" and "Surveillance" were merged into **ops**: both are adapter layers to external off-the-shelf devices and do not need separate processes.
- Added **portal**: the customer-machine game menu connects only to it, and it aggregates the capabilities of all programs, so the client does not need to know which back-end programs exist.
- Billing, shop, clientmgr, audit, and diskless remain separate: their responsibilities and crash boundaries differ, and merging them would reduce stability.

## Conventions

- Customer machines must pass billing verification before boot; unauthorized machines cannot enter the system.
- All business data is written to MySQL; never connect directly to a customer machine's database.
- Each program has its own config, logs, and start/stop lifecycle; they share a single MySQL initialization script.
- All resources carry a stable `code` (e.g., `GAME-...`, `PATCH-...`), which is passed through by `portald`, `gamed`, and `layer3d` to ease cross-end communication; the internal `id` is still used for file/version addressing.
- Single-machine status changes must go through a transaction to avoid duplicate sessions.

## TODO

- [ ] Prepare the local server environment (Go runtime, MySQL, backups)
- [ ] Standardize startup / configuration / logging across all 8 programs
- [ ] MySQL initialization script and backup strategy
- [ ] Authenticate inter-process APIs (HTTP/JSON currently has no authentication; add a fixed token or mTLS later)
- [x] Provide a unified connection point for customer machines via portal
- [x] Skeletons for 7 Go programs and the C++ diskless service are in place; `portald` connection code is complete and verified
- [x] Added `layer3/layer3d`: chunked download of IDC game zips, resumable transfers, node-to-node P2P, launch config `launch.json`, and progress reporting (verified on two nodes)
- [ ] Integrate IDC authorization checks and data reporting
- [ ] Power-loss recovery and billing continuation after network loss
- [ ] System logging standards and alerting
