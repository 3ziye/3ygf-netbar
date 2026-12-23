# y-client-cashier · 收银端

前台开卡、充值、上机/下机、换机与实名核验的服务、页面与 Electron 收银台窗口。

## 设计边界

- 只通过 `portal` 的 HTTP/JSON 代理访问 y-server-cashier / y-server-clientmgr，**不直连任何业务数据库**。
- 本机 SQLite 只保存收银员操作日志（`operation_logs`）与呼叫网管处理状态（`call_acks`），**不保存身份证号、会员交易明细或支付信息**；订单、押金、班次、会员流水等业务数据全部通过 portal 存在 y-server-cashier。
- 实名核验必须由收银端发起：身份证号经 `portal → y-server-cashier` 上报，y-server-cashier 只存脱敏号码（公安身份体系对接也在 y-server-cashier，见 TODO）；核验通过后发放一次性凭证（10 分钟有效、单次使用），开卡必须携带该凭证。核验失败或网络不通时不允许开卡/上机。
- `portald.json` 的 `cashier-secret` 与 `cashierui.json` 的 `secret` 需配置为同一个值；留空时仅限本机开发调试。

## 构建与运行

```bash
cd 3zy-client/y-client-cashier
go build -o bin/y-client-cashier.exe ./cmd/cashierui
./bin/y-client-cashier.exe      # 读取同目录 cashierui.json（addr/portal/secret/db/dsn），或 -config <文件>
```

打开 `http://127.0.0.1:19300/` 使用收银台页面。配置全部在 `cashierui.json`（`-config` 可指定其他文件），`dsn` 填 MySQL 连接串即切换存储（本模块只用于操作日志）。版本见 `VERSION`（编译内嵌，`/health` 与收银台「关于」展示）。

## Electron 收银台（`ui/`）

```bash
cd 3zy-client/y-client-cashier/ui && npm install && npm start
# 或 scripts/start.sh 启动时自动拉起（base 默认 http://127.0.0.1:19300，
# 可用 --base= / NETBAR_CASHIER_URL / CashierUI.json 覆盖）
```

窗口只加载本机 y-client-cashier 页面，业务逻辑全部在 y-client-cashier，渲染进程不持有密钥。窗口/任务栏图标（amber 主题）由 `tools/icongen -sync-apps` 同步到 `ui/icon.ico`。功能面板、图标体系与操作链路详见 `docs/CASHIER-CONSOLE.md`。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查 |
| GET | `/` | 收银台页面（内嵌 HTML/JS） |
| POST | `/api/verify` | 上报实名核验，返回一次性 `verification_token` 与脱敏号码 |
| POST | `/api/cards` | 开卡（需核验凭证；可同时预存） |
| POST | `/api/recharge` | 会员充值（portal 会通知 y-server-cashier 为进行中的会话续费） |
| GET | `/api/member?account=` | 会员查询（余额/等级/开卡时间，账本在 y-server-cashier） |
| POST | `/api/checkin` | 开台上机（自动按会员等级选择计费规则） |
| POST | `/api/checkout` | 结算下机 |
| POST | `/api/switch` | 换机（`session_id` + `new_machine_id` 在 JSON body 中） |
| GET | `/api/state?machine_id=&account=` | 汇总机位、会话、会员、实名记录与本机操作日志 |
| GET | `/api/operations` | 收银员操作日志（不含敏感字段） |
| GET | `/api/calls` | 顾客呼叫网管列表（来自 portal 持久化的 type=call 事件，最新 50 条） |
| POST | `/api/remote-command` | 远程锁定/解锁机位（`machine_id` + `action=lock/unlock` + 可选 `reason`，经 portal 指令队列由客户机守护服务执行） |
| GET | `/api/billing?machine_id=` | 机位实时计费查询（余额/剩余时长/账号，对应客户机的计费弹窗） |
| POST | `/api/calls/{id}/ack` | 呼叫网管标记（`status=handled/pending/cancelled`，存本机） |
| GET | `/api/orders?kind=&status=&date=&account=&machine_id=&shift_id=` | 订单流水（y-server-cashier） |
| POST | `/api/orders/{id}/refund` | 订单退款/冲正（部分或全额） |
| POST | `/api/orders/{id}/settle` | 挂账收款 |
| GET | `/api/member/ledger?account=` | 会员余额流水 |
| POST / GET | `/api/deposits` | 收取押金 / 押金列表（可按 `status=open`、`machine_id` 过滤） |
| POST | `/api/deposits/{id}/refund` | 退还押金（部分或全额） |
| GET | `/api/shifts/current` | 当前班次与实时汇总 |
| POST | `/api/shifts/open` | 开班（收银员、备用金） |
| POST | `/api/shifts/{id}/close` | 交班（实收现金、备注） |
| GET | `/api/shifts` | 历史班次与汇总 |
| GET | `/api/reports/daily?date=YYYY-MM-DD` | 日结报表 |

对应的 portal 代理前缀为 `/api/cashier/*`，全部要求 `X-Cashier-Token`（当 `-cashier-secret` 非空）。

## 测试

```bash
cd 3zy-client/y-client-cashier && go test ./...
bash tests/y-client-cashier/e2e.sh     # 对运行中的 y-client-cashier；P1 代理受门店授权门禁时自动 SKIP
bash scripts/e2e.sh            # 全链路（含收银台 P0/P1 订单/押金/交接班/报表流程）
```

单测覆盖：实名核验上报、核验失败阻断、一次性凭证、开卡链路、充值代理与令牌传递、本机日志不泄漏身份证号、状态聚合、结账结算字段转发、订单筛选代理与呼叫处理标记。

`tests/y-client-cashier/e2e.sh` 覆盖收银台页面标记、本地参数校验、呼叫处理状态持久化，以及授权有效时的订单/会员流水/押金/班次/日报代理；`scripts/e2e.sh` 的 `[7]` 段会开班后完整走一遍开卡充值、结账（减免/挂账/收款）、部分与全额退款、充值退款扣余额、押金收取与自动/部分/全额退还、交班汇总与日结报表。


