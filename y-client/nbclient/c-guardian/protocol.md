# 顾客机本地通信协议 v1

## 1. 连接边界

```text
ui (Wails)  --127.0.0.1:19100/X-NetBar-Token-->  Go 守护服务  --HTTP/JSON-->  门店服务端 portal(:19001)
```

- UI **只连本地守护服务**——绝不直连 `portal`、IDC 或任何业务模块。
- 守护服务**只绑定 `127.0.0.1`**，绝不监听外网网卡；上游只连 `portal`。
- 协议当前为 HTTP/JSON（Go 标准库，无外部依赖）。接口稳定后可整体替换为 gRPC，路径与字段保持不变。

## 2. 认证

1. 守护服务启动时生成随机令牌写入令牌文件：
   - Windows：`%APPDATA%\netbar\c-guardian.token`
   - 其他系统：`~/.config/netbar/c-guardian.token`
   - 可用 `-token-file` 覆盖路径。
2. UI 启动时读取同一文件，之后每个请求携带头：`X-NetBar-Token: <token>`。
3. 令牌不匹配的请求返回 `401`，令牌不会写入日志正文。
4. 令牌文件仅当前用户可读（权限 0600）。

## 3. 接口列表

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查（无需令牌）；返回版本、会话状态、上游连接状态 |
| GET | `/api/bootstrap?lang=&machine_id=` | 从 `portal` 取回并缓存的资源包（OEM / 语言 / 皮肤 / 游戏菜单 / 更新列表 / 模块状态 / **UI 布局**），结构原样透传与 `portal` 完全一致。`machine_id` 由守护服务的 `-machine-id` 参数补充；属于客户机分组的机器只收到该组的游戏/菜单/分类及顶层 `group`（`id`、`name`、`disk_image`），未分组机器收到全量目录。机器 ID 参与 bootstrap 缓存键。 |
| POST | `/api/session/login` | 会话登录；参数 `machine_id`、`account`、`ticket` |
| GET | `/api/session` | 当前会话：余额、剩余秒数、状态、会话 ID |
| POST | `/api/session/logout` | 登出并结算会话 |
| POST | `/api/heartbeat` | 心跳；更新 `last_seen` 并入队事件 |
| POST | `/api/games/launch` | 启动游戏，参数 `game_id`；仅 bootstrap 白名单内的游戏可启动 |
| POST | `/api/menu/launch` | 打开菜单项，参数 `entry_id`；`file` 启动本地程序，`url` 用默认浏览器打开 |
| GET | `/api/menu` | 菜单项白名单（游戏 + 常用软件 + 网页） |
| POST | `/api/open-url` | 从布局配置打开任意 `http(s)` 链接（服务条款 / 广告）；要求会话 `active`，参数 `url` |
| GET | `/api/updates` | 更新任务列表与进度 |
| GET | `/api/commands` | 服务端下发的远程指令（锁机 / 登出 / 重启 / 广播） |
| POST | `/api/commands/{id}/ack` | 指令确认 |
| POST | `/api/call` | 呼叫网管；入队上报 |
| POST | `/api/orders` | 商品下单；入队上报 |
| GET | `/api/queue` | 查看待上报事件（调试与离线对账用） |
| GET | `/api/files/{id}` | 从 `portal` 透传下载资源文件（图标、封面等） |
| GET | `/api/watchdog` | 看门狗状态：运行中 / 重启计数 / 各目标是否放弃守护（调试用） |

菜单项（`GET /api/menu` 与 `bootstrap.menu` 的元素）除基础字段外还携带游戏详情与启动参数，全部由 IDC 配置后台下发：

| 字段 | 说明 |
|---|---|
| `launch_args` | 本地程序启动参数；用 `strings.Fields` 切分后传给 `exec.Command(exe, args...)`，如 `-windowed -noborder` |
| `description` | 游戏详情介绍 |
| `icon` | 图标资源 ID 或 URL（客户端当前显示色块 + 首字符；图片渲染待接入） |
| `developer` | 开发商 / 发行商 |
| `hot` | 是否显示「热门」角标 |

bootstrap 中的 `layout.ads[]` 是网吧营销广告位（`position` = footer/banner/popup、时间窗、排序）；客户端当前渲染 footer 文字位。

## 4. 核心数据结构

会话状态：

```json
{
  "session_id": "S-20261204-0001",
  "machine_id": "A01",
  "account": "guest",
  "status": "active",
  "balance": 28.5,
  "remaining_seconds": 7200,
  "last_seen": "2026-12-04T13:40:00+08:00"
}
```

`status` 取值：`offline`（未登录）、`active`（会话进行中）、`locked`（已锁机）、`ended`（已登出）。

指令：

```json
{"id": "C-001", "action": "lock", "payload": {"reason": "insufficient balance"}, "created_at": "..."}
```

事件队列条目：

```json
{"id": "E-001", "type": "heartbeat", "payload": {...}, "created_at": "..."}
```

错误统一为 `{"error": "错误描述"}`；HTTP 状态码：`400`（参数错误）、`401`（令牌无效）、`404`（资源不存在）、`502`（上游不可用）。

## 5. 会话状态机

```text
offline --login--> active --logout--> ended
                    |  ^
                    +--+  心跳续期

active --lock 指令--> locked --unlock 指令--> active
```

- `login` 时守护服务生成 `session_id` 并入队 `checkin` 事件；服务端确认后状态保持 `active`。
- 心跳周期 5 秒。超过 30 秒无心跳，UI 应显示「连接异常」，但守护服务仍保留锁机能力。
- 剩余秒数归零或余额不足时，守护服务立即切到 `locked` 并写入本地事件，不等服务端——**安全优先**。
- 服务端短暂不可用期间，事件留在本地队列，恢复后按 `id` 顺序补报，避免重复结算。

## 6. 游戏启动边界

- 守护服务保存从 `bootstrap.games` 解析的游戏白名单（ID → 名称/版本）。
- `POST /api/games/launch` 只接受白名单内的 `game_id`，否则返回 `404`。
- 真实进程启动已实现：`POST /api/games/launch` 启动白名单内的 exe、返回 PID、回报 `game_exit` 退出码，并阻止第二个实例；崩溃自动重启仍在待办。
- 启动前守护服务检查会话状态：非 `active` 一律拒绝，防止未付费使用。

## 7. 与 gRPC 规划的关系

本协议中的路径、字段与状态机是未来 gRPC 服务的契约来源。升级时：

- `GET /api/bootstrap` → `Portal.Bootstrap`
- `POST /api/session/login` → `Guardian.Login`
- `GET /api/commands` → `Guardian.WatchCommands`（服务端流）
- 其余接口一一对应；JSON 字段名即 protobuf 字段名（保持 snake_case）。
