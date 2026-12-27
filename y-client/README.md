# y-client · 顾客客户端与收银端

## 定位

运行在顾客机与收银机上的本地程序集合，按职责分为两块：

- `nbclient/`：顾客机端（顾客机界面 `c-ui`、守护程序 `c-guardian`、补丁通道 `c-patcher`、无盘引导代理 `c-diskless`）。
- `cashier/`：收银端（收银台服务 `cashier` 与收银台窗口 `ui/cashier-ui`）。

顾客机侧由界面负责展示，常驻守护程序负责计费状态与防逃单；收银端连接门店 `cashierd`（计费收银服务端）。

## 目录

| 目录 | 程序 / 配置 | 职责 |
| --- | --- | --- |
| `nbclient/c-ui/` | `c-ui` / `c-ui.json` | 顾客机游戏菜单（无边框窗口、皮肤、多语言、扫码登录与顾客交互） |
| `nbclient/c-guardian/` | `c-guardian` / `c-guardian.json` | 心跳、计费状态、进程保护、事件队列与远程指令（协议见 [c-guardian/protocol.md](nbclient/c-guardian/protocol.md)） |
| `nbclient/c-patcher/` | `c-patcher` / `c-patcher.json` | 定时拉取补丁配置、校验解压 zip 并在顾客机间 P2P 共享 |
| `nbclient/c-diskless/` | `c-diskless` / `c-diskless.json` | 无盘引导协议代理：挂载 disklessd 会话、读缓存、写合并回写、自动重挂，本机 iSCSI target 虚拟盘 |
| `cashier/` | `cashier` / `cashier.json` | 收银台服务（内嵌收银台网页），只连接门店 `cashierd` |
| `cashier/ui/` | `cashier-ui` / `cashier-ui.json` | 收银台桌面窗口，代理本机 `cashier` 页面与接口 |

顾客机界面与守护服务通过 `127.0.0.1:19100` 上的 HTTP/JSON + 令牌通信；业务数据由门店服务端写入数据库，本机不直连业务库。

发布布局（`bash scripts/package.sh` → `dist/`）：`dist/y-client/nbclient/` 下各同名目录包含 `c-guardian`、`c-patcher`、`c-diskless`、`c-ui` 及其同名 JSON；`dist/y-client/cashier/` 下包含 `cashier` 与 `ui/cashier-ui` 及其同名 JSON。各端版本与启动说明见 [docs/RUNNING.md](../docs/RUNNING.md)。

## 约定

- 界面仅负责展示，不包含安全逻辑；即使关闭界面，常驻守护程序仍可锁机或下机。
- 顾客机不直连总部 IDC；所有业务请求经门店门户中心 `portal-ui` 转发。
- 收银端不直连业务数据库，本机不保存业务数据；身份核验在服务端完成，身份证号在服务端脱敏存储。
- 所有程序只认 JSON 配置（默认读取程序同目录对应的 `.json`，或 `-config <路径>`）；除 `-config` 外无多余命令行参数（`c-guardian` 保留 `-service`）。

## 已实现

- `c-guardian`：仅绑定 `127.0.0.1:19100`，具备令牌鉴权、会话状态机、事件队列、上游同步与指令轮询；真实游戏进程启动（白名单校验 + PID 回调 + 多实例阻止 + 退出码上报）、状态持久化（会话与队列落盘，重启恢复与事件重放）及白名单预热。
- `c-ui`：仅连接本机守护服务——登录、bootstrap 透传、心跳、游戏启动、更新进度、呼叫网管/下单、广播指令应答与自动重连。
- `c-patcher`：定时拉取补丁配置、校验解压 zip、记录已应用补丁（含编码），并通过本机 HTTP P2P 共享；已完成双节点验证。
- `c-diskless`：无盘引导协议代理（`127.0.0.1:19110`），消费 disklessd HTTP 块协议，支持读缓存/写合并回写/会话失效自动重挂/秒级还原/优雅解除挂载；并提供本机 iSCSI target 虚拟盘（`iscsi-addr`，默认 `127.0.0.1:3260`），Windows/Linux 用系统 iSCSI 发起端接入；PXE/iPXE 引导由服务端 `disklessd` 提供。
- `cashier`：收银台 P0/P1 控制台（身份核验、发卡、充值、上下机、换机、订单/退款/押金/交接班/日报、呼叫网管收件箱与远程锁/解锁），端到端测试见 `scripts/e2e.sh`。

技术栈与通信约定见 [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md)。
