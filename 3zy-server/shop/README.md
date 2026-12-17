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
- Members: `GET /api/members?account=` (look up a member; without `account`, returns the list), `POST /api/members` (create / update a member), `POST /api/members/{account}/recharge` (recharge), `POST /api/members/{account}/consume` (charge, rejected if the balance is insufficient), `GET /api/members/{account}/transactions` (balance transactions).

Client orders flow through the daemon event queue → portald → this service; fetching the member balance at check-in and charging at check-out are orchestrated by portald (see the portal README).

## TODO

- [x] Members table (`members`: account / name / tier / balance) and create / update endpoints
- [x] Recharge / consumption transactions (`member_transactions`, with balance snapshots)
- [ ] Member tier discounts, points rules, balance expiry
- [ ] Refund / bonus transactions and operation logs
- [x] Products and orders tables with lightweight inventory (stock decrement on order + reject when out of stock)
- [ ] Product categories, images, listing status
- [x] Payment callback endpoint with idempotency (`POST /api/orders/{id}/pay`, duplicate callbacks never charge twice; the balance channel ties into the member balance)
- [ ] Real WeChat / Alipay callback integration (signature and amount verification, refund callbacks)
- [ ] Auto-close timed-out payments and roll back stock
- [ ] QR-code ordering and counter orders
- [ ] Shift-change reconciliation and receipt printing
- [ ] Reconcile member consumption with billing transactions (cross-module)
- [ ] Refund approval and operation logs
- [ ] Daily summary SQL
