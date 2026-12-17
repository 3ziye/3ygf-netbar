# Billing Service

## Purpose

The core business service of the internet cafe: manages machine seats, rates, timing, and charging.

## Tech

Go + MySQL. Check-in uses `SELECT ... FOR UPDATE` to guarantee atomic seat assignment; charging uses a Go ticker plus transactions to accrue periodically. Real-time push uses an in-process WebSocket hub, with no Redis.

## Responsibilities

- Check-in, check-out, seat switching, idle/hang mode, private-room billing, and time-of-day rates.
- Member balance deduction, low-balance alerts, and forced check-out.
- Updates a seat's billing status on check-in / check-out; client online status and heartbeats are maintained by clientmgr.
- Pushes balance and countdown to the client UI.
- Hands check-in / check-out events to the audit integration service for reporting to the regulator.

## Conventions

- Never power off a client directly; commands are sent to the client's resident service for execution.
- Does not store regulatory audit data, only business transactions.
- Timing is accurate to the second; disconnects must be flagged as abnormal.

## Implemented

`go.mod` (module `netbar-billing`) + `cmd/billingd/main.go` + `internal/store/`. Listens on `:9101` by default; data goes to SQLite (`-db data/billingd.db`, transitional), pass `-dsn` to switch to MySQL (production mode). Tables: `billing_rules`, `sessions`, `transactions`, `billing_details` (per-minute charge details), `alerts` (balance / time alerts; dialect-compatible schema, one DDL for both databases).

Endpoints: `GET /health`, `POST /api/checkin` (starts a session; accepts `member_level` / `room_type` / `at` and locks the selected rate; returns 409 if the machine already has an active session), `GET /api/session?machine_id=` (real-time balance and remaining seconds), `GET /api/sessions` (all active sessions, for portald probing / aggregation), `POST /api/checkout` (settles on check-out and writes a transaction), `POST /api/sessions/{id}/switch` (machine switch, carries the unused balance over), `POST /api/session/renew` (extends active sessions after a member top-up, idempotent by `reference`), `GET /api/transactions?machine_id=` (transaction query), `GET/POST /api/rules` (rate rules), `GET/POST /api/pricing-rules` and `DELETE /api/pricing-rules/{id}` (rules with scope `time` / `member` / `room`, priority and daily cap).
- Charge details and alerts: `GET /api/details?session_id=&machine_id=` (details list), `GET /api/alerts?machine_id=` (alerts list), `POST /api/tick` (manually trigger one billing tick, useful for testing and backfilling).
- Automatic tick every minute: writes one `billing_details` row per minute for each active session; raises `alerts` when the balance drops below 5 or fewer than 5 minutes remain (at most one alert per session and kind).

Charging model: computed in real time from the start time (duration × hourly rate, rounded to cents, capped by `daily_cap`), with details persisted per minute. Pricing rules are evaluated **at check-in** (and copied into the session), so a session never changes price mid-use; matching order is highest `priority`, then room > member > time, then rule ID. Machine switch and checkout use transactions with `SELECT ... FOR UPDATE` on MySQL to avoid double settlement. After a member recharge, portald calls `/api/session/renew` with the shop transaction ID so in-progress sessions are extended exactly once.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
