# 3zy Cashier（收银端）

前台开卡、充值、上机/下机、换机、商品销售与实名核验的服务与页面。

## 设计边界

- 只通过 `portald` 的 HTTP/JSON 代理访问 billingd / shopd / auditd / clientmgrd，**不直连任何业务数据库**。
- 本机 SQLite 只保存收银员操作日志（`operation_logs`：操作员、动作、目标、结果、时间），**不保存身份证号、会员交易明细或支付信息**。
- 实名核验必须由收银端发起：身份证号经 `portald → auditd` 上报，auditd 只存脱敏号码；核验通过后发放一次性凭证（10 分钟有效、单次使用），开卡必须携带该凭证。核验失败或网络不通时不允许开卡/上机。
- `portald -cashier-secret` 与 `cashierd -secret` 需配置为同一个值；留空时仅限本机开发调试。

## 构建与运行

```bash
cd 3zy-cashier
go build -o bin/cashierd.exe ./cmd/cashierd
./bin/cashierd.exe -addr :19300 -portal http://127.0.0.1:19001 \
  -secret "$NETBAR_CASHIER_SECRET" -db data/cashierd.db
```

打开 `http://127.0.0.1:19300/` 使用收银台页面。配置优先级：**命令行参数 > 同目录 `cashierd.json` > 默认值**；`-dsn` 可切换到 MySQL（本模块只用于操作日志）。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查 |
| GET | `/` | 收银台页面（内嵌 HTML/JS） |
| POST | `/api/verify` | 上报实名核验，返回一次性 `verification_token` 与脱敏号码 |
| POST | `/api/cards` | 开卡（需核验凭证；可同时预存） |
| POST | `/api/recharge` | 会员充值（portald 会通知 billingd 为进行中的会话续费） |
| POST | `/api/checkin` | 开台上机（自动按会员等级选择计费规则） |
| POST | `/api/checkout` | 结算下机 |
| POST | `/api/switch` | 换机（`session_id` + `new_machine_id` 在 JSON body 中） |
| POST | `/api/orders` | 商品下单 |
| POST | `/api/orders/{id}/pay` | 收款回调（`channel=cash/wechat/alipay/balance`） |
| GET | `/api/state?machine_id=&account=` | 汇总机位、会话、商品、订单、会员、审计与本机操作日志 |
| GET | `/api/operations` | 收银员操作日志（不含敏感字段） |

对应的 portald 代理前缀为 `/api/cashier/*`，全部要求 `X-Cashier-Token`（当 `-cashier-secret` 非空）。

## 测试

```bash
cd 3zy-cashier && go test ./...
```

测试覆盖：实名核验上报、核验失败阻断、一次性凭证、开卡链路、充值代理与令牌传递、本机日志不泄漏身份证号、状态聚合。

## TODO

统一待办见 [TODO.md](../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
