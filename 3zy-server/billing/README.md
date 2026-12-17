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

Endpoints: `GET /health`, `POST /api/checkin` (starts a session; returns 409 if the machine already has an active session), `GET /api/session?machine_id=` (real-time balance and remaining seconds), `GET /api/sessions` (all active sessions, for portald probing / aggregation), `POST /api/checkout` (settles on check-out and writes a transaction), `GET /api/transactions?machine_id=` (transaction query), `GET/POST /api/rules` (rate rules).
- Charge details and alerts: `GET /api/details?session_id=&machine_id=` (details list), `GET /api/alerts?machine_id=` (alerts list), `POST /api/tick` (manually trigger one billing tick, useful for testing and backfilling).
- Automatic tick every minute: writes one `billing_details` row per minute for each active session; raises `alerts` when the balance drops below 5 or fewer than 5 minutes remain (at most one alert per session and kind).

Charging model: computed in real time from the start time (duration × hourly rate, rounded to cents), with details persisted per minute. After portald receives checkin / checkout events from the daemon, it forwards them here to complete the real billing loop, and handles fetching and deducting the member balance.

## TODO

- [x] `billing_rules` table and default rate (rule-standard, 5 CNY/hour, seeded on first start)
- [ ] Time-of-day / member tier / private room / capped rates
- [x] Check-in / check-out APIs (checkin / checkout / session query, including duplicate check-in rejection)
- [ ] Seat switching / idle-mode APIs
- [ ] `SELECT ... FOR UPDATE` to prevent concurrent seat grabs
- [x] Real-time charging from start time (computed on query, rounded to cents)
- [x] Ticker persistence of charge details (`billing_details`, one per minute) and balance / time alerts (`alerts`)
- [x] Alerts delivered to machines via portald (billing_alert command, shown in the UI)
- [ ] Hourly / daily detail aggregation and reports
- [ ] Offline re-accounting and abnormal-disconnect flags
- [ ] In-memory WebSocket hub for balance / countdown push
- [ ] Forced check-out and admin overrides
- [x] Check-in / check-out events forwarded for billing via portald (daemon logout triggers immediate reporting)
- [ ] Push events to the audit integration service
- [ ] Renewal / recharge endpoint (extends session time after the member balance increases)
- [ ] Charge detail export (for financial reports)
- [ ] Concurrency and accounting consistency tests
