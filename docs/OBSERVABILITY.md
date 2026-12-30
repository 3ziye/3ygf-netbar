# 可观测性与运维契约（OBSERVABILITY）

本文说明全项目统一的日志、请求追踪、指标、健康检查与配置样例，供部署、排障与接入监控使用。端口总览见 [PORTS.md](PORTS.md)，配置单一事实源见 [CONFIG-SPEC.md](CONFIG-SPEC.md)，升级与回滚见 [RUNBOOK.md](RUNBOOK.md)。

## 1. 结构化日志

公共库 `common/go/logx` 提供 JSON 行日志，每行一条 JSON 对象：

```json
{"ts":"2026-12-29T13:58:51.3678029Z","level":"info","msg":"http access","module":"portal-ui","request_id":"fc37ce78b6aa5038","method":"GET","path":"/api/bootstrap","status":200,"duration_ms":0.42,"response_bytes":1024,"ip":"192.168.1.20"}
```

- **格式**：单行 JSON（`ts` 为 UTC RFC3339Nano），字段平铺；固定字段 `ts / level / msg / module`，业务字段以 map 附加。
- **级别**：`debug < info < warn < error`，默认 `info`；`NETBAR_LOG_LEVEL` 覆盖（`debug|info|warn|error`）。HTTP 4xx 记 `warn`、5xx 记 `error`、其余 `info`。
- **轮转**：`logx.NewFile` / `logx.InitJSON` 使用 `RotateWriter`，按大小轮转为 `name.1`、`name.2` …并保留 `keep` 个历史文件（默认 3），`teeStdout=true` 时同时写标准输出。
- **使用**：`logx.New(w, module, level)` 创建日志器；`logx.InitJSON(dir, name, module, level, maxMB, keep, teeStdout)` 设为全局默认日志器并返回关闭函数。现有 `log.Printf` 调用继续走标准库 `log`，不会破坏 JSON 行格式。

## 2. 请求 ID 与链路关联

`common/go/httpx` 的 `Wrap(module, next)` 在 8 个 HTTP 服务入口统一组合 `RequestID` → `AccessLog` → `MetricsMiddleware`：

- 请求头 `X-Request-ID` 合法时（64 字符内字母数字与 `-_`）沿用，否则读取 W3C `traceparent` 的 trace-id 前 16 位，再否则生成 16 位随机 hex；
- 响应头回写 `X-Request-ID`，并存入 request context（`httpx.RequestIDFrom(r)`）；
- 访问日志记录 `request_id / method / path / status / duration_ms / response_bytes / ip`，**不记录 query 与请求体**，避免泄露令牌。

排障时用客户端收到的 `X-Request-ID` 在日志中检索即可串起整次请求；接入 OpenTelemetry 后可用同一 ID 关联分布式 trace。

## 3. 审计日志

| 端 | 位置 | 内容 |
|---|---|---|
| `portal-ui` | `auth_audit` 表（SQLite/MySQL） | 令牌签发/校验、二维码出码与确认、授权拒绝、机器令牌失败 |
| `y-IDC` | `<data>/ops-audit.jsonl`；`GET /api/ops/audit`（管理员令牌，最近 200 条） | 登录、资源上传/修改/删除、排行同步、拒绝访问 |
| 各 HTTP 服务 | 结构化访问日志 | 每次 HTTP 请求的 `request_id`、状态码与耗时 |

## 4. 指标与告警

`common/go/httpx` 在各服务注册 `GET /metrics`（Prometheus 文本格式，无第三方依赖），`Wrap` 自动采集：

- `netbar_http_requests_total{method,path,status}`：请求计数；
- `netbar_http_request_duration_seconds_sum/_count{...}`：耗时总和与次数（可算平均延迟）；
- `netbar_go_goroutines`、`netbar_go_mem_alloc_bytes`、`netbar_process_start_time_seconds`、`netbar_build_info{module,version}`。

路径经 `NormalizePath` 折叠动态段（纯数字、含 6 位以上连续数字的 ID、令牌前缀等折叠为 `{id}`），防止指标基数爆炸。

抓取与告警规则样例：

- `monitoring/prometheus.yml`：按 `docs/PORTS.md` 默认端口抓取 IDC、门店服务端与收银端；
- `monitoring/alerts/netbar.yml`：服务不可达、5xx 率超 5%、平均响应超 1s、Go 堆分配超 512MB。

启动：`prometheus --config.file=monitoring/prometheus.yml`。生产环境把 `127.0.0.1` 替换为目标主机地址并配置 Alertmanager 路由。

## 5. 健康检查契约

所有 Go HTTP 服务提供 `GET /health`，统一契约：

| 字段 | 类型 | 含义 |
|---|---|---|
| `ok` | bool | 必须为 `true`（HTTP 200） |
| `module` | string | 模块名（如 `idc`、`portal-ui`、`cashierd`） |
| `version` | string | 与 `VERSION` 一致 |

各端可附加扩展字段（如 `store`、`updates`、`offline`、`idc_report`、`health` 等），但不得改变上述核心字段。探针与 e2e 只需判断 HTTP 200 且 `ok == true`；`httpx.Health` / `httpx.RegisterHealth` 为公共实现。

## 6. 环境变量样例与配置校验

- `.env.example`：列出 spec 中的环境变量、日志级别、收银端默认口令开关与 Docker Compose 变量；复制为 `.env` 后按需修改，不要提交真实密钥。
- 校验命令（详见 [CONFIG-SPEC.md](CONFIG-SPEC.md) §2）：
  ```bash
  go run ./common/go/cmd/configcheck          # 全仓库配置与端口一致性
  cd y-server/portal-ui && ./portal-ui --check-config   # 单程序生效配置自检
  ```

## 7. 实时推送（SSE）与任务队列

- **SSE 广播**：`common/go/httpx.SSEBroker` 提供进程内按主题发布/订阅；`portal-ui` 在 `GET /api/events/stream`（`text/event-stream`，15 秒注释心跳）推送 `command`、`sync`、`command_result` 事件，鉴权沿用机器令牌或 HMAC 签名（action=`events`，compat 模式允许匿名）。
- **客户端订阅**：`c-guardian` 的 `ListenEvents` 在后台订阅该流，收到 `command` 事件立即 `PollCommands`（指数退避重连，5 秒轮询保留为降级兜底）；新指令与计费预警无需等待下一轮轮询。
- **持久化任务队列**：`common/go/taskqueue` 基于 `SQLite/MySQL` 的 `task_queue` 表，支持 `Register` / `Enqueue` / `RunOnce` / `Start` / `Stats`，失败按指数退避重试（5s 起，最长 5 分钟），超过 `max_attempts` 标记 `dead`。`portal-ui` 用其异步回写指令执行结果到 `clientmgr`（失败自动重试），并提供 `GET /api/queue/stats` 观测各状态数量。
- 契约见 `docs/openapi/netbar.json` 的 `/api/events/stream` 与 `/api/queue/stats`；`tests/api-contract.sh` 校验 SSE 连接帧与队列统计。
