# Shop

## Purpose

Membership, recharge, retail products, and payment reconciliation.

## Tech

Go + MySQL; `transactions`, `products`, and `orders` tables; payment callbacks go through WeChat / Alipay APIs; concurrency control relies on transactions and row locks, with no Redis.

## Responsibilities

- Member tiers, discount rules, points, and recharge bonuses.
- Product listing, QR-code ordering, counter orders, and lightweight inventory.
- Payment callbacks, refunds, shift-change reconciliation, and receipts.

## Conventions

- Notify billing only after recharge / consumption results are written to MySQL.
- Payment callbacks must be idempotent to prevent duplicate crediting.
- Never store sensitive payment data such as card numbers.

## Implemented

`go.mod` (module `netbar-shop`) + `cmd/shopd/main.go` + `internal/store/`. Listens on `:9102` by default; data goes to SQLite (`-db data/shopd.db`, transitional), pass `-dsn` to switch to MySQL. Tables: `products`, `orders`, `members`, `member_transactions` (seeds demo cola / chips products on first start).

Endpoints:
- Products: `GET /api/products`, `POST /api/products` (add / update a product).
- Orders: `POST /api/orders` (place an order: validate and decrement stock, total rounded to cents from unit price × quantity), `GET /api/orders?machine_id=`.
- Payment flow: `POST /api/orders/{id}/pay` (payment callback, **idempotent**: duplicate callbacks never charge twice; channel supports cash/wechat/alipay/balance, with balance deducting the member balance), `POST /api/orders/{id}/deliver` (delivery).
- Members: `GET /api/members?account=` (look up a member; without `account`, returns the list), `POST /api/members` (create / update a member), `POST /api/members/{account}/recharge` (recharge; the response includes `reference`, the member transaction ID used by portald/billingd for idempotent session renewal), `POST /api/members/{account}/consume` (charge, rejected if the balance is insufficient), `GET /api/members/{account}/transactions` (balance transactions).

Client orders flow through the daemon event queue → portald → this service; fetching the member balance at check-in and charging at check-out are orchestrated by portald (see the portal README).

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
