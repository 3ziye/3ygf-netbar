# y-server-cashier · 计费服务

## 定位

网咖核心业务服务：管理机位、费率、计时与收费。

## 技术

Go + MySQL。上机用 `SELECT ... FOR UPDATE` 保证机位分配原子性；计费用 Go ticker + 事务周期累加。实时推送用进程内 WebSocket hub，不依赖 Redis。

## 职责

- 上机、下机、换机、空闲/挂账模式、包厢计费与分时段费率。
- 会员余额扣减、余额不足提醒与强制下机。
- 上机/下机时更新机位计费状态；客户机在线状态与心跳由 clientmgr 维护。
- 向客户端 UI 推送余额与倒计时。
- 保存实名核验记录（脱敏号码）与会员钱包；后续公安身份体系对接也在此接入（商城/审计服务已于 2026-12-21 移除，职责并入本程序）。

## 约定

- 绝不直接给客户机断电；指令发给客户机常驻服务执行。
- 不保存监管审计数据，只存业务流水。
- 计时精确到秒；断连必须标记为异常。

## 已实现

`go.mod`（模块 `netbar-cashier`）+ `cmd/cashierd/main.go` + `internal/store/`。默认监听 `:9101`；配置 `y-server-cashier.json`（`addr`、SQLite 用 `db`、生产切 MySQL 用 `dsn`）；版本来自 `3zy-server/y-server-cashier/VERSION`（`GET /health` → `version`）。表：`billing_rules`、`sessions`、`transactions`、`billing_details`（按分钟计费明细）、`alerts`（余额/时长提醒；方言兼容建表，两库共用一份 DDL）。

会员与实名记录：`POST /api/members`（开卡/更新）、`GET /api/members?account=`、`POST /api/members/{account}/recharge`（返回 `reference`，供 `/api/session/renew` 幂等续费）、`POST /api/members/{account}/consume`（余额不足返回 402）、`POST /api/identity`（归档核验结果，仅存脱敏号码）、`GET /api/identity/logs?machine_id=`。

接口：`GET /health`、`POST /api/checkin`（开启会话；接受 `member_level` / `room_type` / `at` 并锁定所选费率；机位已有活动会话返回 409）、`GET /api/session?machine_id=`（实时余额与剩余秒数）、`GET /api/sessions`（全部活动会话，供 portal 探测/汇总）、`POST /api/checkout`（下机结算并写交易）、`POST /api/sessions/{id}/switch`（换机，结转未用余额）、`POST /api/session/renew`（会员充值后延长活动会话，按 `reference` 幂等）、`GET /api/transactions?machine_id=`（交易查询）、`GET/POST /api/rules`（费率规则）、`GET/POST /api/pricing-rules` 与 `DELETE /api/pricing-rules/{id}`（scope 为 `time` / `member` / `room` 的规则，带优先级与单日封顶）。
- 计费明细与提醒：`GET /api/details?session_id=&machine_id=`（明细列表）、`GET /api/alerts?machine_id=`（提醒列表）、`POST /api/tick`（手动触发一次计费 tick，测试与补数用）。
- 每分钟自动 tick：为每个活动会话每分钟写一条 `billing_details`；余额低于 5 或剩余不足 5 分钟时产生 `alerts`（每会话每类最多一条）。

计费模型：按开始时间实时计算（时长 × 时价，四舍五入到分，受 `daily_cap` 封顶），明细按分钟落库。计价规则在**上机时**评估（并复制进会话），会话使用中不改价；匹配顺序为 `priority` 最高优先，其次 room > member > time，再按规则 ID。换机与结账在 MySQL 上用 `SELECT ... FOR UPDATE` 事务避免双重结算。会员充值后，portal 携带商城交易 ID 调 `/api/session/renew`，确保进行中的会话恰好延长一次。

### portal 连接（收银端代理）

y-server-cashier 直连 portal（`y-server-cashier.json` 的 `portal`，默认 `http://127.0.0.1:19001`），为只连 y-server-cashier 的客户端收银台（y-client-cashier）代取 portal 侧数据。客户端收银台不再连 portal，portal 的 `/api/cashier/*` 代理仅为遗留保留。代理端点：`GET /api/agent/events`（转发 portal 顾客呼叫事件，供 `GET /api/calls`）、`POST /api/commands`（转发远程锁/解锁指令入队）、`GET /api/machines`（转发 portal 客户机列表）。转发超时 5 秒，portal 侧对这三条路径免鉴权。

### 收银后台（P1）

前台业务数据存 y-server-cashier，让所有收银端共享同一事实来源：表 `orders`（结账/充值/退款、折扣、应付/实收/挂账、支付方式、操作员、班次）、`member_ledger`、`deposits`、`order_settlements`、`shifts`。

接口：`GET /api/orders`（过滤 `kind`、`status`、`account`、`machine_id`、`shift_id`、`date`）、`GET /api/orders/{id}`、`POST /api/orders/{id}/refund`（部分/全额退款；充值退款扣减会员钱包，余额支付的消费退款退回钱包）、`POST /api/orders/{id}/settle`（挂账收款）、`GET /api/members/{account}/ledger`、`POST/GET /api/deposits`、`POST /api/deposits/{id}/refund`、`POST /api/shifts/open`、`GET /api/shifts/current`、`POST /api/shifts/{id}/close`、`GET /api/shifts`、`GET /api/reports/daily?date=`。`POST /api/checkout` 接受 `payment_method`、`discount`、`credit`、`memo`、`operator`；记录结账订单并在同一事务中自动退还该机位的未退押金。`POST /api/members/{account}/recharge` 接受 `bonus`、`payment_method`、`operator`，写流水 + 充值订单。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
