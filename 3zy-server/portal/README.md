# portal · 门户中心（Go 程序）

## 定位

`portal` 是顾客机与各端唯一连接入口，也是 v0.2.0 门店服务的枢纽：连接 IDC、收银台服务端（`y-server-cashier`）、客户机管理（`y-server-clientmgr`）、无盘（`y-server-diskless`）、游戏更新（`y-server-resource-layer3`）、补丁与营销（`y-server-plugin`）、收银端（`y-client-cashier`）与顾客机（`y-client-netbar-user`）。Electron 看板已独立为 [`../portal-ui`](../portal-ui)，最终打包 `portal-ui`。

## 核心职责

- **资源聚合与同步**：启动时从 IDC 拉取 manifest，按 SHA-256 增量同步到本地缓存，每 30 秒增量同步；`GET /api/bootstrap?lang=` 一次返回 OEM 配置、当前语言菜单、皮肤、游戏列表与更新列表；`GET /api/files/{id}` 提供本地缓存资源；`POST /api/sync` 手动同步。
- **四块业务汇总**：`GET /api/overview` 并发汇总 `y-server-cashier`（收银日报与在线会话）、`y-server-clientmgr`（客户机列表与在线数）、`y-server-diskless`（镜像与无盘会话数）、`y-server-resource-layer3`（分发进度与节点）四块核心数据。补丁服务 `y-server-plugin` 不参与此汇总，由 IDC「营销」模块按广告位汇总。
- **连接状态与拓扑**：`internal/webui/status.go` + `GET /status` 以 SVG 展示 IDC、无盘、收银台、游戏更新、客户端全部连向门户中心的拓扑与在线计数；`GET /api/connections` 返回同源 JSON；`GET /api/modules` 返回各模块在线状态。
- **事件与指令**：`POST /api/agent/events` 持久化客户机事件（SQLite/MySQL 事件表，重试去重）并转发业务模块；`GET /api/agent/events` 查询；`POST /api/agent/machine` 接收守护服务上报的 `{machine_id, version}`，补来源 IP 后转发 `y-server-clientmgr` 心跳；`idcreport.Reporter` 每 `report-interval`（默认 30 秒）向 IDC `/api/server/machines` 上报客户机列表（含 `version`），详见 `docs/REPORTING.md`。
- **业务编排**：上机先查会员余额并以之开台（非会员用默认余额）→ 创建 `y-server-cashier` 会话；下机先结算再按实际消费扣减会员钱包；心跳类事件转发 `y-server-clientmgr`；每 30 秒拉取 `y-server-cashier /api/alerts` 转为 `billing_alert` 指令下发机位（去重表 `alert_dispatches`）；充值成功后转发 `y-server-cashier /api/session/renew` 延长在线会话一次。
- **收银代理**：`/api/cashier/*` 向 `y-client-cashier` 暴露客户机、会话、上下机/换机、会员、身份核验与收银 P0/P1 接口；`cashier-secret` 要求 `X-Cashier-Token`，并受授权闸门保护。收银端不直连业务库。
- **鉴权与扫码登录**：`internal/auth` 管理令牌、授权、QR 票据与端点；`/qrlogin`、`/qrshow`、`GET /api/license` 等接口见 `docs/PORTAL-AUTH.md`、`docs/QR-LOGIN.md`。
- **无盘授权**：`POST /api/diskless/auth?machine_id=` 供 `y-server-diskless` 挂载会话前反向校验机位授权。

## 配置

`portald.json`（默认程序同目录或当前目录，`-config` 可覆盖）：

```json
{
  "addr": ":19001",
  "idc": "http://127.0.0.1:19000",
  "billing": "http://127.0.0.1:9101",
  "clientmgr": "http://127.0.0.1:9103",
  "diskless": "http://127.0.0.1:9105",
  "layer3": "http://127.0.0.1:19220",
  "cashier-secret": "netbar-cashier",
  "report-interval": "30s"
}
```

各模块地址也可用 `NETBAR_<module>_URL` 环境变量覆盖（如 `NETBAR_DISKLESSD_URL=http://<无盘机>:9105`）。

## 连接关系

| 对端 | 方向 | 协议 | 用途 |
| --- | --- | --- | --- |
| 顾客机界面 / `guardian` | 入站（经本机 `:19100`） | HTTP/JSON | 登录、菜单、余额、更新进度、指令应答 |
| 收银端 `y-client-cashier` | 入站 | HTTP/JSON `:19300` + 代理 | 收银台经 `/api/cashier/*` 访问 `y-server-cashier` |
| `y-server-cashier` `y-server-cashier` | 出站 `:9101` | HTTP/JSON | 会话、会员钱包、实名记录、收银 P0/P1 |
| `y-server-clientmgr` `y-server-clientmgr` | 出站 `:9103` | HTTP/JSON | 客户机列表、在线状态、指令下发与应答 |
| `y-server-diskless` `y-server-diskless` | 入站 + 探测 `:9105` | HTTP/JSON | 无盘机位授权校验与拓扑探测 |
| `y-server-resource-layer3` `y-server-resource-layer3` | 探测 `:19220` | HTTP/JSON | 游戏更新进度与健康探测（y-server-resource-layer3 自行向 IDC 拉取） |
| `y-server-plugin` `y-server-plugin` | 独立 | HTTP/JSON `:9106` | 补丁配置代理与营销广告位（不纳入门户汇总） |

## 降级策略

- 后端模块不可用时返回最近缓存状态并标记 `offline`，不阻塞其他功能；`internal/clients` 统一记录各端点状态与累计请求/失败计数。
- 计费服务不可用时不允许上机，安全第一。

统一待办见 [TODO.md](../../TODO.md)。
