# 3zy-client · 顾客客户端

## 定位

运行在顾客机与收银机上的本地程序集合。v0.2.0 按职责分为两块：

- `y-client-netbar-user/`：顾客机端（游戏菜单、守护程序、补丁通道）。
- `y-client-cashier/`：收银端客户端（收银台服务 `y-client-cashier` 与 Electron 收银界面 `ui`）。

顾客机侧由 **Electron** 界面负责展示，常驻 Go 守护服务负责计费状态与防逃单；收银端连接门店 `y-server-cashier`（计费收银服务端）。

## 技术栈

守护服务为纯 Go（标准库）；界面为 **Electron**（主进程代理 HTTP 到守护服务，令牌不进入渲染进程）。顾客机界面与守护服务通过 `127.0.0.1:19100` 上的 HTTP/JSON + 令牌通信（协议见 `y-client-netbar-user/guardian/protocol.md`）。业务数据由门店服务端写入数据库，本机不直连业务库。

## 目录

- `y-client-netbar-user/ui/`：Electron 顾客机界面（无边框窗口、自定义标题栏、游戏菜单、皮肤、多语言与顾客交互），代码直接位于此目录（`main.js`、`preload.js`、`renderer/`）。
- `y-client-netbar-user/guardian/`：心跳、计费状态、进程保护与远程指令。
- `y-client-netbar-user/patcher/`：独立 Go 模块 `patcher`，定时拉取补丁配置、校验解压 zip 并在顾客机间 P2P 共享。
- `y-client-cashier/`：收银端（`y-client-cashier` 内嵌收银台网页与 `ui/` Electron 界面），经 `portal /api/cashier/*` 访问 `y-server-cashier` 业务数据。

发布布局（`bash scripts/package.sh` → `dist/`）：`dist/3zy-client/y-client-netbar-user/` 为顾客客户端绿色目录（`y-client-netbar-user-guardian.exe`、`y-client-netbar-user-patcher.exe`、`y-client-netbar-user-ui.exe` 及对应 JSON）；`dist/3zy-client/y-client-cashier/` 为收银端绿色目录。源码构建输出到各模块 `bin/` 目录，界面 exe 在对应 `ui/` 目录执行 `npm run dist` 生成便携版与 NSIS 安装包。

## 约定

- 界面仅负责展示，不包含安全逻辑；即使关闭界面，Go 守护服务仍可锁机或下机。
- 顾客机不直连 IDC；所有业务请求经门户中心 `portal` 转发。
- 收银端不直连业务数据库；本机 SQLite 仅保存操作日志与指令回执。

## 已实现

- `y-client-netbar-user/guardian/`：可运行的 `guardian`（独立 go.mod），仅绑定 `127.0.0.1:19100`，具备令牌鉴权、会话状态机、事件队列、上游 `portal` 同步与指令轮询；**真实游戏进程启动**（白名单校验 + PID 回调 + 多实例阻止 + 退出码上报）、**状态持久化**（会话与队列落盘，重启恢复与事件重放）及白名单预热。
- `y-client-netbar-user/ui/`：仅连接本机守护服务的 Electron 界面——登录、bootstrap 透传、余额倒计时、心跳、游戏启动、更新进度、呼叫网管/下单、广播指令应答与自动重连。
- `y-client-netbar-user/patcher/`：可运行的 `patcher`（独立 go.mod），定时拉取补丁配置、校验解压 zip、在 SQLite 记录已应用补丁（含编码），并通过本机 HTTP P2P 共享；已完成双节点验证。
- `y-client-cashier/`：收银台 P0/P1 控制台（身份核验、发卡、充值、上下机、换机、订单/退款/押金/交接班/日报、呼叫网管收件箱与远程锁/解锁），端到端测试见 `scripts/e2e.sh`。
- **配置文件**：所有程序只认 JSON 配置（默认读取程序同目录对应的 `.json`，如 `y-client-netbar-user-guardian.json`、`y-client-netbar-user-patcher.json`、`y-client-cashier.json`，或 `-config <路径>`）；除 `-config` 外无多余命令行参数（`y-client-netbar-user-guardian` 保留 `-service`）。各工程 `VERSION` 编译内嵌并由 `/health` 与「关于」展示，打包 exe 写入 Windows 版本资源。
