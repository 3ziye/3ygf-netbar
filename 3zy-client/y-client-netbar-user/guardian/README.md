# guardian · 顾客机守护服务

## 定位

部署在顾客机上的常驻 Windows 服务——真正的安全与计费边界。

## 技术

Go 标准库 + `golang.org/x/sys`（Windows 服务 / WTS）；与本地 UI（Electron）经 `127.0.0.1:19100` HTTP/JSON 通信并带令牌认证（接口稳定后可整体切换 gRPC）；与门店服务端走 HTTP/JSON。

## 职责

- 周期上报心跳；断网时把状态缓存在本地，恢复后补报积压事件。
- 接收远程指令：锁机、登出、重启、广播消息。
- 进程防护：防止 UI 或自身被关闭/破解逃费。
- 执行游戏更新下载任务，并把进度回报给 UI 展示。

## 约定

- 不渲染任何 UI；绝不直写 MySQL——状态一律经门店服务端持久化。
- UI 关闭时仍保持工作。
- 意外退出后必须自恢复并上报。

## 已实现

代码全部在本目录：`go.mod`（模块 `y-client-netbar-user-guardian`）、`cmd/y-client-netbar-user-guardian/`（入口）、`internal/agent/`（会话状态机）、`internal/winsvc/`（Windows 服务 + 在用户会话里启动 GUI）、`internal/watchdog/`（看门狗）、`internal/protocol/`（协议结构体）、`protocol.md`（协议文档）。构建产物输出到 `bin/y-client-netbar-user-guardian.exe`；配置为 exe 同目录的 `y-client-netbar-user-guardian.json`（打包产物中为 `dist/client/y-client-netbar-user-guardian.exe` + `y-client-netbar-user-guardian.json`）。

- **配置文件**：exe 同目录 `y-client-netbar-user-guardian.json`（或 `-config <路径>`），键有 `addr`/`portal`/`machine-id`/`token-file`/`data`/`games-root`/`apps-root`/`watchdog`/`watch-interval`/`watch-max-restarts`/`watch-window`/`watch-ui`/`watch-ui-dir`/`watch-patcher`；除 `-service` 外没有其他 CLI 参数，启动日志会打印生效条数。版本来自 `3zy-client/y-client-netbar-user/guardian/VERSION`（`GET /health` → `version`）。
- **Windows 服务模式**（`-service install/uninstall/start/stop/run`）：`install` 注册自启动服务 `NetBarGuardian`，带失败恢复（5s / 5s / 30s；需管理员权限）；服务模式下工作目录切到 exe 所在目录，日志写 `logs/y-client-netbar-user-guardian-service.log`；异常退出以非零码结束，由 SCM 拉起——**守护进程被杀也会回来**。
- **看门狗**（默认开启）：守护 UI 与 exe 旁的 `y-client-netbar-user-patcher.exe`，未运行则重新拉起。默认 UI 目标是 `y-client-netbar-user-guardian.exe` 旁边的 `y-client-netbar-user-ui.exe`，工作目录为 exe 目录（`dist/client/` 中 UI 即便携版 `y-client-netbar-user-ui.exe`）。UI 由 NSIS 安装包装在别处时，在 `y-client-netbar-user-guardian.json` 里把 `watch-ui` / `watch-ui-dir` 指向安装后的 `y-client-netbar-user-ui.exe` 及其目录。服务模式下 GUI 目标经 WTS（`WTSQueryUserToken` + `CreateProcessAsUser`）拉起在**当前登录用户的桌面**，开机登录后 UI 即出现；重启次数超出窗口限制（默认 10 分钟 5 次）则停止守护该目标并立即锁机（有活动会话时）。用 `GET /api/watchdog` 查看状态。patcher 由看门狗拉起时，输出写 `logs/patcher.log`。
- 只绑定 `127.0.0.1:19100`；启动时生成随机令牌写入令牌文件（默认 `%APPDATA%\netbar\guardian.token`，output 部署建议 `data/guardian.token`；权限 0600）。UI 携带 `X-NetBar-Token` 调用；无令牌请求返回 401。
- 本地接口：健康检查、bootstrap 透传（30 秒缓存）、登录/会话/登出、心跳、游戏启动、更新任务、指令轮询与确认、呼叫网管、商品下单、待上报事件队列、资源文件透传、运行进程列表。
- 从 bootstrap `games` 构建游戏白名单；启动游戏要求会话 `active` 且游戏在白名单内，否则拒绝。
- **真实进程启动**（`-games-root` 配置游戏安装根目录）：白名单校验通过后经 `os/exec` 启动 `gamesRoot/<game_id>/game.exe` 并返回 PID 与可执行路径；同一游戏多实例启动会被阻止；后台等待回报退出码，并把 `game_launch` / `game_exit`（含退出码与时长）、`launch_failed`（文件缺失、启动失败）写入事件队列。不带 `-games-root` 时保持演示模式，只做校验。
- **状态持久化**（`-data` 配置数据目录）：会话、事件队列、序号与已确认指令写入 `guardian-state.json`（临时文件 + 原子替换）；重启后恢复会话并上报 `session_restored` 事件，未上报事件不丢失。
- **白名单预热**：启动时预取 bootstrap；白名单为空时启动游戏会再刷新一次，避免误报「不在白名单」。
- 每 5 秒轮询 `portal` 拉取指令并上报事件队列；`portal` 提供 `POST /api/agent/events` 与 `GET /api/agent/commands`。服务端不可达时事件留存磁盘，恢复后按 ID 顺序补报。
- **机器 + 版本上报**：启动时与每 30 秒（每 6 个轮询周期）尽力向 `portal /api/agent/machine` POST `{machine_id, version}`（不入队）；portal 补充来源 IP 后转发给 y-server-clientmgr 作为心跳，再由门店服务端上报 IDC。完整链路见 `docs/REPORTING.md`。
- 已验证：认证 401、bootstrap 透传、登录/心跳、白名单启动与非白名单 404、真实进程启动（返回 PID）、多实例阻止、`game_exit` 事件到达 portal、守护进程重启后会话恢复并上报 `session_restored`、停掉 `portal` 后事件积压与重启后队列清空自动补报。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
