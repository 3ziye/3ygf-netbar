# portal-ui · 门户中心与服务端看板

## 定位

`portal-ui` 是门店服务端枢纽，同时承载 **门户中心后端** 与 **服务端看板界面**（原 `portal` 与 `portal-ui` 合并于此），也是最终打包对象。所有顾客机、收银链路与运维模块都围绕它连接。

- 默认构建（`go build .`）仅启动门户中心后端（`main_stub.go`）。
- 带 `wails` 标签构建（`go build -tags wails .`）运行看板，并在同一进程内并发拉起门户中心后端；截图/GIF 导出模式只启动看板，避免与已运行的门户中心争用端口。

配置文件为 `portal-ui.json`（同时包含门户中心与看板配置），程序名与配置名同名。

## 门户中心职责

- **资源聚合与同步**：启动时从 IDC 拉取 manifest，按 SHA-256 增量同步到本地缓存，每 30 秒增量同步；`GET /api/bootstrap?lang=` 一次返回 OEM 配置、当前语言菜单、皮肤、游戏列表与更新列表；`GET /api/files/{id}` 提供本地缓存资源；`POST /api/sync` 手动同步。
- **四块业务汇总**：`GET /api/overview` 并发汇总 `cashierd`（收银日报与在线会话）、`clientmgrd`（客户机列表与在线数）、`disklessd`（镜像与无盘会话数）、`resource-layer3d`（分发进度与节点）四块核心数据。补丁服务 `plugind` 不参与此汇总，由 IDC「营销」模块按广告位汇总。
- **连接状态与拓扑**：`internal/webui/status.go` + `GET /status` 以 SVG 展示 IDC、无盘、收银台、游戏更新、客户端全部连向门户中心的拓扑与在线计数；`GET /api/connections` 返回同源 JSON；`GET /api/modules` 返回各模块在线状态。
- **事件与指令**：`POST /api/agent/events` 持久化客户机事件（SQLite/MySQL 事件表，重试去重）并转发业务模块；`GET /api/agent/events` 查询；`POST /api/agent/machine` 接收守护服务上报的 `{machine_id, version}`，补来源 IP 后转发 `clientmgrd` 心跳；`idcreport.Reporter` 每 `report-interval`（默认 30 秒）向 IDC `/api/server/machines` 上报客户机列表（含 `version`），详见 `docs/REPORTING.md`。
- **业务编排**：上机先查会员余额并以之开台（非会员用默认余额）→ 创建 `cashierd` 会话；下机先结算再按实际消费扣减会员钱包；心跳类事件转发 `clientmgrd`；每 30 秒拉取 `cashierd /api/alerts` 转为 `billing_alert` 指令下发机位（去重表 `alert_dispatches`）；充值成功后转发 `cashierd /api/session/renew` 延长在线会话一次。
- **鉴权与扫码登录**：`internal/auth` 管理令牌、授权、QR 票据与端点；`/qrlogin`、`/qrshow`、`GET /api/license` 等接口见 `docs/PORTAL-AUTH.md`、`docs/QR-LOGIN.md`。
- **无盘授权**：`POST /api/diskless/auth?machine_id=` 供 `disklessd` 挂载会话前反向校验机位授权。

### 配置

`portal-ui.json`（默认程序同目录或当前目录，`-config` 可覆盖）：

```json
{
  "addr": ":22000",
  "idc": "http://127.0.0.1:21000",
  "cashier": "http://127.0.0.1:22001",
  "clientmgr": "http://127.0.0.1:22002",
  "diskless": "http://127.0.0.1:22005",
  "layer3": "http://127.0.0.1:22004",
  "cashier-secret": "netbar-cashier",
  "report-interval": "30s"
}
```

各模块地址也可用 `NETBAR_<module>_URL` 环境变量覆盖（如 `NETBAR_DISKLESSD_URL=http://<无盘机>:22005`）。

### 连接关系

| 对端 | 方向 | 用途 |
| --- | --- | --- |
| 顾客机界面 / `c-guardian` | 入站（经本机 `:23000`） | 登录、菜单、余额、更新进度、指令应答 |
| `cashierd` | 出站 `:22001` | 计费会话、会员钱包、实名记录、收银 P0/P1；代理呼叫事件与远程指令 |
| `clientmgrd` | 出站 `:22002` | 客户机列表、在线状态、指令下发与应答 |
| `disklessd` | 入站 + 探测 `:22005` | 无盘机位授权校验与拓扑探测 |
| `resource-layer3d` | 探测 `:22004` | 游戏更新进度与健康探测（自行向 IDC 拉取） |
| `plugind` | 独立 `:22003` | 补丁配置代理与营销广告位（不纳入门户汇总） |

### 降级策略

- 后端模块不可用时返回最近缓存状态并标记 `offline`，不阻塞其他功能；`internal/clients` 统一记录各端点状态与累计请求/失败计数。
- 计费服务不可用时不允许上机，安全第一。

## 服务端看板

看板并发轮询门户中心 `/api/connections` 与 `/api/overview`，每 2 秒聚合一次快照；renderer 通过本地资源桥读取快照并负责展示。任一数据源异常仅单独标注，不阻塞其他视图。配置文件 `portal-ui.json`（`--key=value` 可覆盖 `portald`、`clientmgr`、`layer3d` 地址、刷新间隔、超时等）；`--debug` 打开 WebView 开发者工具；托盘可查看整体状态。

### 拓扑导出：截图按钮 / GIF 按钮 / CLI（--export-gif）

看板可**主动输出**「连接拓扑」的图片与循环动画 GIF（README 架构展示用，代替外部采集）：

- **工具栏按钮**：「📷 截图」把拓扑画布保存为 PNG；「🎞 导出 GIF」导出无缝循环动画
  （弹出系统保存对话框选择位置；导出约 3-6 秒，期间动画暂停、快照轮询暂停，完成后自动恢复），
  结果反馈在底部状态栏。
- **CLI 模式**（供脚本调用，导出后自动退出）：

```bash
./portal-ui.exe --export-gif=docs/images/portal-topology.gif \
  --gif-frames=36 --gif-interval=70 --gif-width=800 --gif-colors=256
```

- `--gif-frames` 帧数（默认 36）、`--gif-interval` 每帧毫秒（默认 70，两者乘积为动画周期，
  帧间隔需为 10 的倍数以对齐 GIF 延迟精度）、`--gif-width` 输出宽度（默认 800）、
  `--gif-colors` 调色板颜色数（默认 256）。
- 导出把全部动画统一到同一周期并按相位暂停渲染，因此首尾帧严格衔接；
  截图与 GIF 均只取 `.topo-wrap` 画布区域（不含页签栏 / 标题栏 / 状态栏）。
- 帧捕获和 GIF89a 编码在 `renderer/capture.js` / `renderer/gifenc.js` 中由 WebView 完成，Go 壳负责保存结果；无 Node 运行时或第三方 JS 依赖。`scripts/readme-images.sh`（`make readme-images`）调用 CLI 导出模式。

### 视图

- **连接拓扑**：IDC、无盘、收银台、游戏更新、客户端全部连向门户中心；各端独立配色并带状态灯；节点静止不抖动，保留流动虚线与扫描刷新；客户端 ≤3 台全部显示，>3 台显示前两台 + `…` + 最后一台。
- **客户机列表**：在线/离线客户机、IP、客户端版本、状态与最近心跳。
- **游戏分发**：`resource-layer3d` P2P 任务进度、所属平台（Windows/Linux/macOS）、来源与分块情况，支持重试失败任务。
- **服务状态**：各端点延迟、请求数、失败数与最近检查时间。
- **客户机分组**：按分组管理客户机与无盘镜像。
- **业务汇总**：门户中心 `/api/overview` 汇总的四块核心业务在线状态与核心指标；补丁服务 `plugind` 不在此汇总内，由 IDC「营销」模块汇总。
- **大屏模式**：汇总关键页面信息。

### 主题

右上角标题栏提供浅色（默认）/护眼/深色三套主题，选择保存在 `localStorage`（`netbar.dashboard.theme`），基于 `:root[data-theme]` CSS 变量与 `color-scheme` 覆盖所有视图、弹窗、大屏与 SVG 拓扑配色。

## 开发与打包

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
go run -tags wails .      # 开发运行（读取同目录 portal-ui.json）
```

打包配置在 `wails.yaml` 中；JSON 配置文件名 `portal-ui.json`、应用名 `portal-ui` 和 `dist/` 输出目录保持一致。`icons/` 为各端统一图标。详见 `docs/PACKAGING.md`。

统一待办见 [TODO.md](../../TODO.md)。
