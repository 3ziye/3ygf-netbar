# 界面截图工具（uisnap）

为 README 生成小体积展示图的工具：连接 Chromium 调试协议（CDP）对界面截图，
并把帧序列组装成小体积循环 GIF（README 的「服务端连接拓扑」动画）。零第三方依赖
（Node 使用内置 fetch / WebSocket，Go 只用标准库）。

组成：

| 文件 | 作用 |
| --- | --- |
| `capture.mjs` | CDP 截图助手：小体积 JPEG 截图（默认 960×600、质量 72）或 PNG 帧序列 |
| `main.go` | GIF 组装器：盒式下采样 + 统一 RGB 网格调色板，控制体积 |

一般不直接使用两者，而是运行编排脚本（见下）。

## 一键生成 README 展示图

```bash
bash scripts/readme-images.sh
```

前置：门店服务端在线（19000/19001/19100/19300，见 `docs/RUNNING.md`）；
三个 Electron 界面已 `npm install`；本机装有 Chrome 或 Edge（截 IDC 管理后台用）。
脚本会临时拉起顾客客户端界面、收银台界面、服务端看板（均带 `--remote-debugging-port`）
与 Chrome headless（自动登录 IDC 后台），生成后自动清理进程，输出到 `docs/images/`：

| 输出 | 来源 | 内容 |
| --- | --- | --- |
| `client-menu.jpg` | 顾客客户端界面 | 游戏菜单 |
| `cashier.jpg` | 收银台界面 | 收银台主页 |
| `portal-status.jpg` | 服务端看板 | 连接拓扑 |
| `server-clients.jpg` | 服务端看板 | 客户机列表 |
| `server-dashboard.jpg` | 服务端看板 | 业务汇总 |
| `idc-overview.jpg` | IDC 管理后台 | 总览 |
| `idc-servers.jpg` | IDC 管理后台 | 网吧服务端 |
| `idc-games.jpg` | IDC 管理后台 | 游戏与菜单 |
| `portal-topology.gif` | 服务端看板 | 连接拓扑画布动画（portal-ui `--export-gif` 主动导出，560 宽、40 帧 @60ms 约 2.4s 无缝循环） |

旧的同名 PNG 截图会被删除（`banner.png` 品牌横幅不受影响，由 `make icons-banner` 生成）。

## 单独使用

对任意带调试端口的目标截图（例如手动拉起的 Electron、Chrome headless 或浏览器）：

```bash
# Electron / Chrome 先带调试端口启动
./node_modules/electron/dist/electron.exe . --remote-debugging-port=9231
node tools/uisnap/capture.mjs --cdp 9231 --out shot.jpg --width 960 --height 600 --quality 72

# 支持导航 / hash 路由 / 点击 / 页面内脚本 / 帧序列
node tools/uisnap/capture.mjs --cdp 9225 --goto http://127.0.0.1:19000/ \
  --eval '@login.js' --reload --hash '#games' --out games.jpg
node tools/uisnap/capture.mjs --cdp 9231 --frames 16 --interval 1500 --frames-dir /tmp/frames

# 帧序列组装 GIF（-levels 为 R,G,B 分级数，越小体积越小）
go run ./tools/uisnap -frames /tmp/frames -out topology.gif -delay 150 -max-width 640 -levels 5,5,5
```

体积调优：截图调低 `--quality`（60 起可接受）或缩小 `--width/--height`；
GIF 调低 `-levels`（如 `4,4,4`）、`-max-width` 或减少帧数。
