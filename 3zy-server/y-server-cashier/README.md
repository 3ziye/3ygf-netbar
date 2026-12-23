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
- Stores real-name verification records (masked ID numbers) and the member wallet; the future public-security identity integration plugs in here (shop/audit services were removed on 2026-12-21 and their responsibilities moved into this program).

## Conventions

- Never power off a client directly; commands are sent to the client's resident service for execution.
- Does not store regulatory audit data, only business transactions.
- Timing is accurate to the second; disconnects must be flagged as abnormal.

## Implemented

`go.mod` (module `netbar-billing`) + `cmd/billingd/main.go` + `internal/store/`. Listens on `:9101` by default; configured by `billingd.json` (`addr`, `db` for SQLite, `dsn` to switch to MySQL in production); version from `3zy-server/y-server-cashier/VERSION` (`GET /health` → `version`). Tables: `billing_rules`, `sessions`, `transactions`, `billing_details` (per-minute charge details), `alerts` (balance / time alerts; dialect-compatible schema, one DDL for both databases).

Members and real-name records: `POST /api/members` (open/update card), `GET /api/members?account=`, `POST /api/members/{account}/recharge` (returns a `reference` used by `/api/session/renew` for idempotent renewal), `POST /api/members/{account}/consume` (402 on insufficient balance), `POST /api/identity` (archives a verification result, masked ID only), `GET /api/identity/logs?machine_id=`.

Endpoints: `GET /health`, `POST /api/checkin` (starts a session; accepts `member_level` / `room_type` / `at` and locks the selected rate; returns 409 if the machine already has an active session), `GET /api/session?machine_id=` (real-time balance and remaining seconds), `GET /api/sessions` (all active sessions, for portal probing / aggregation), `POST /api/checkout` (settles on check-out and writes a transaction), `POST /api/sessions/{id}/switch` (machine switch, carries the unused balance over), `POST /api/session/renew` (extends active sessions after a member top-up, idempotent by `reference`), `GET /api/transactions?machine_id=` (transaction query), `GET/POST /api/rules` (rate rules), `GET/POST /api/pricing-rules` and `DELETE /api/pricing-rules/{id}` (rules with scope `time` / `member` / `room`, priority and daily cap).
- Charge details and alerts: `GET /api/details?session_id=&machine_id=` (details list), `GET /api/alerts?machine_id=` (alerts list), `POST /api/tick` (manually trigger one billing tick, useful for testing and backfilling).
- Automatic tick every minute: writes one `billing_details` row per minute for each active session; raises `alerts` when the balance drops below 5 or fewer than 5 minutes remain (at most one alert per session and kind).

Charging model: computed in real time from the start time (duration × hourly rate, rounded to cents, capped by `daily_cap`), with details persisted per minute. Pricing rules are evaluated **at check-in** (and copied into the session), so a session never changes price mid-use; matching order is highest `priority`, then room > member > time, then rule ID. Machine switch and checkout use transactions with `SELECT ... FOR UPDATE` on MySQL to avoid double settlement. After a member recharge, portal calls `/api/session/renew` with the shop transaction ID so in-progress sessions are extended exactly once.

### Cashier back office (P1)

Front-desk business data lives in y-server-cashier so all cashier terminals share one source of truth: tables `orders` (checkout/recharge/refund, discount, payable/paid/credit, payment method, operator, shift), `member_ledger`, `deposits`, `order_settlements`, `shifts`.

Endpoints: `GET /api/orders` (filters `kind`, `status`, `account`, `machine_id`, `shift_id`, `date`), `GET /api/orders/{id}`, `POST /api/orders/{id}/refund` (partial/full refund; recharge refunds deduct the member wallet, balance-paid consumption refunds return to wallet), `POST /api/orders/{id}/settle` (collect credit), `GET /api/members/{account}/ledger`, `POST/GET /api/deposits`, `POST /api/deposits/{id}/refund`, `POST /api/shifts/open`, `GET /api/shifts/current`, `POST /api/shifts/{id}/close`, `GET /api/shifts`, `GET /api/reports/daily?date=`. `POST /api/checkout` accepts `payment_method`, `discount`, `credit`, `memo`, `operator`; it records a checkout order and auto-refunds open deposits for the seat in the same transaction. `POST /api/members/{account}/recharge` accepts `bonus`, `payment_method`, `operator` and writes ledger + recharge order.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
