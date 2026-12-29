# 客户端机器与版本上报体系

客户端守护服务 `c-guardian` 周期性把「本机正在运行 + 客户端版本」上报到门店服务端 `portal-ui`，由 `portal-ui` 汇总后上报到 IDC；看板与 IDC 管理后台都能看到每台客户机的**机器名、IP、客户端版本、在线状态与最后心跳**。

## 链路

```
c-guardian（顾客机）
  └─ POST {portal-ui}/api/agent/machine   {machine_id, version}         启动时 + 每 30 秒
       ↓ portal-ui：从 RemoteAddr 取来源 IP，异步入队转发
  └─ POST {clientmgr}/api/machines/heartbeat {machine_id, ip, version}
       ↓ clientmgrd：更新 machines 表（last_heartbeat / ip / version），60 秒内有心跳即 online
  └─ GET  {clientmgr}/api/machines      → idcreport.Reporter 每 report-interval 拉取
  └─ POST {idc}/api/server/machines     ServerReport{server_id, version, machines[], reported_at}
       ↓ IDC：ReplaceMachines 覆盖 mach:<server_id>:<machine_id>，更新服务端记录 last_sync / machine_n
  └─ GET  {idc}/api/servers/{id}        → ServerDetail.machines[]（含 version）
```

所有请求均为 HTTP/JSON；任何一段失败只降级，不阻塞主流程。

## 各段接口

| 段 | 方法 / 路径 | 请求体 | 说明 |
| --- | --- | --- | --- |
| c-guardian → portal-ui | `POST /api/agent/machine` | `{"machine_id":"A01","version":"0.1.0"}` | 见 `y-client/nbclient/c-guardian/internal/agent/agent.go` `ReportMachine()`；启动后立即发一次，之后每 6 个 5 秒 tick（30 秒）发一次；即发即忘、不入事件队列，`machine_id` 为空返回 400 |
| portal-ui → clientmgrd | `POST /api/machines/heartbeat` | `{"machine_id":"A01","ip":"10.0.0.5","version":"0.1.0"}` | `y-server/portal-ui/cmd/portal-ui/main.go`：`ip` 由 `net.SplitHostPort(r.RemoteAddr)` 得到（取不到端口时原样使用）；经 `forwarder.reportMachine` 异步转发；同一函数 `markHeartbeat` 仍用于 checkin / heartbeat 事件（此时 `ip`/`version` 传空串，不覆盖已有值） |
| clientmgrd | `GET /api/machines` | — | 返回 `[{id, ip, version, status, last_heartbeat}]`；`status` 为 `online`（最后心跳 60 秒内）或 `offline` |
| portal-ui → IDC | `POST /api/server/machines` | `{"server_id":"server-01","version":"0.1.0","machines":[{machine_id, ip, version, status, last_seen}],"reported_at":"..."}` | `y-server/portal-ui/internal/idcreport/reporter.go`：`Run(report-interval)` 登录成功后**立刻同步一次**，之后每 `report-interval`（`portal-ui.json`，默认 30s）同步一次；401 自动重新登录并重试一次 |
| IDC | `GET /api/servers`、`GET /api/servers/{id}` | — | `y-IDC/cmd/idcd/main.go`：`handleServerReport` 校验 `X-Server-Token` → `ReplaceMachines` 整体覆盖该服务端的客户机列表并更新服务端记录；`ServerDetail.machines` 原样返回（含 `version`） |

## 字段

| 字段 | 来源 | 说明 |
| --- | --- | --- |
| `machine_id` / `id` | `c-guardian.json` 的 `machine-id` | 客户机唯一标识（机器名） |
| `ip` | portal-ui 观察到的 TCP 来源地址 | 客户机到 portal-ui 的源 IP；心跳里为空时 clientmgrd 保留原值 |
| `version` | `c-guardian` 编译内嵌的 `y-client/nbclient/c-guardian/VERSION`（`/health` 的 `version`） | 客户端版本；为空时 clientmgrd 保留原值 |
| `status` | clientmgrd 由 `last_heartbeat` 计算 | `online` / `offline`（60 秒阈值）；IDC 里原样保存上报值 |
| `last_heartbeat` / `last_seen` | clientmgrd 写入的 RFC3339 时间 | 最后一次收到该机器心跳的时间 |

## 存储与升级

- clientmgrd `machines` 表新增 `version VARCHAR(32) NOT NULL DEFAULT ''`；已有库启动时由 `db.EnsureColumns` 自动 `ALTER TABLE ADD COLUMN`，无需重建（SQLite / MySQL 通用）。
- IDC 侧客户机以 KV 记录 `mach:<server_id>:<machine_id>` 保存整条 `MachineState` JSON，无需改表；记录缺少 `version` 字段时界面显示 `-`。
- 上机会话（checkin / heartbeat 事件）仍走原有 `markHeartbeat` 路径，不带版本也会正常上线；版本由 `ReportMachine` 独立补全。

## 频率与降级

| 行为 | 周期 | 失败表现 |
| --- | --- | --- |
| c-guardian `ReportMachine` | 启动 + 每 30 秒 | 直接忽略错误；下次重发；不写事件队列，不阻塞指令轮询 |
| portal-ui 转发 clientmgr | 即时（异步，2 秒超时） | 记日志，不影响 c-guardian 收到 200 |
| clientmgrd 在线判定 | 60 秒无心跳转 `offline` | 机器记录保留（含最后的 ip/version） |
| portal-ui → IDC 同步 | 启动后立即 + 每 `report-interval`（默认 30s） | 记录到 `portal-ui /health` 的 `idcreport.last_error`，下个周期重试；IDC 不可达不影响门店业务 |

## 查看

```bash
# 门店侧：clientmgrd 原始记录（含 version）
curl --noproxy '*' http://127.0.0.1:22002/api/machines

# IDC 侧：服务端详情 + 客户机列表（含 version）
curl --noproxy '*' http://127.0.0.1:21000/api/servers/server-01
```

- **服务端看板**（Wails，`y-server/portal-ui`）：「客户机列表」表格与状态栏客户机明细弹窗均显示 `客户端版本` 列（数据来自 clientmgrd `/api/machines`）。
- **IDC 管理后台**：「网吧服务端」→ 某服务端「查看客户机」，「客户机列表」中显示 `客户端版本` 列。

## 验证

- 单元测试：`y-server/clientmgrd/internal/store/store_test.go` `TestHeartbeatRecordsVersion` — 首次心跳写入 ip/version/online，空 ip/version 心跳不覆盖已有值。
- 端到端：`scripts/e2e.sh` 增加两项检查 — clientmgrd `/api/machines` 中 A01 的 `version` 等于 `y-client/nbclient/c-guardian/VERSION` 且 `ip` 为 `127.0.0.1`；IDC `/api/servers/server-01` 的客户机 A01 携带同一 `version`。2026-12-22 实测 `bash scripts/e2e.sh` 退出码 0（107 项 PASS / 0 FAIL）。
- 未在真实多机环境验证：`ip` 字段取自 portal-ui 的 TCP 来源地址，经 NAT 时为 NAT 后地址；MySQL 模式下的 `EnsureColumns` 迁移未在本机实测（本机为 SQLite）。
