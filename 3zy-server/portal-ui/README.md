# portal-ui · 服务端管理看板（Electron）

## 定位

`portal-ui` 是 v0.2.0 从 `3zy-server/portal`（Go 门户中心）拆分出的独立 Electron 看板工程，也是**最终打包对象**。Go 程序与界面分离后，Go 可独立交叉编译，Electron 在目标系统本机打包（`portal-ui.exe` / AppImage / dmg 等，见 `docs/PACKAGING.md`）。

## 数据源与刷新

主进程 `main.js` 并发轮询门户中心 `portal` 的 `/api/connections` 与 `/api/overview`，每 2 秒聚合一次快照推送给渲染层（`renderer/app.js` 只负责展示）。任一数据源异常仅单独标注，不阻塞其他视图。配置文件 `portal-ui.json`（或 `--key=value` 覆盖 `portal`、`clientmgr`、`y-server-resource-layer3` 地址、刷新间隔、超时等）；`--snapshot x.png` 截图校验，`--debug` 打开 DevTools；托盘可查看整体状态。

### 拓扑导出：截图按钮 / GIF 按钮 / CLI（--export-gif）

看板可**主动输出**「连接拓扑」的图片与循环动画 GIF（README 架构展示用，代替外部采集）：

- **工具栏按钮**：「📷 截图」把拓扑画布保存为 PNG；「🎞 导出 GIF」导出无缝循环动画
  （弹出系统保存对话框选择位置；导出约 3-6 秒，期间动画暂停、快照轮询暂停，完成后自动恢复），
  结果反馈在底部状态栏。
- **CLI 模式**（供脚本调用，导出后自动退出）：

```bash
./portal-ui.exe --export-gif=docs/images/portal-topology.gif \
  --gif-frames=40 --gif-interval=60 --gif-width=560 --gif-colors=256
```

- `--gif-frames` 帧数（默认 24）、`--gif-interval` 每帧毫秒（默认 100，两者乘积为动画周期，
  帧间隔需为 10 的倍数以对齐 GIF 延迟精度）、`--gif-width` 输出宽度（默认 720）、
  `--gif-colors` 调色板颜色数（默认 256）。
- 导出把全部动画统一到同一周期并按相位暂停渲染，因此首尾帧严格衔接；
  截图与 GIF 均只取 `.topo-wrap` 画布区域（不含页签栏 / 标题栏 / 状态栏）。
- 编码为内置 `gifenc.js`（纯 Node：PNG 解码 → 盒式缩放 → 全局中位切分调色板 → LZW/GIF89a），
  无第三方依赖；`scripts/readme-images.sh`（`make readme-images`）自动调用 CLI 模式。

## 视图

- **连接拓扑**：IDC、无盘、收银台、游戏更新、客户端全部连向紫色门户中心；各端独立配色并带状态灯（IDC 银白、无盘青绿、收银橙、游戏更新蓝、客户端绯红、门户中心紫）；链路为端点→门户中心渐变与流动光点；节点静止不抖动，门户中心保留扫描刷新，无内部组成 chip 与旋转圆环；客户端 ≤3 台全部显示，>3 台显示前两台 + `…` + 最后一台，屏幕中间显示机器名（过长省略号）。
- **客户机列表**：在线/离线客户机、IP、客户端版本、状态与最近心跳。
- **游戏分发**：`y-server-resource-layer3` P2P 任务进度、来源与分块情况，支持重试失败任务。
- **服务状态**：各端点延迟、请求数、失败数与最近检查时间。
- **客户机分组**：按分组管理客户机与无盘镜像。
- **业务汇总**：门户中心 `/api/overview` 汇总的四块核心业务（`y-server-cashier`、`y-server-clientmgr`、`y-server-diskless`、`y-server-resource-layer3`）在线状态与核心指标；补丁服务 `y-server-plugin` 不在此汇总内，由 IDC「营销」模块汇总。
- **大屏模式**：汇总关键页面信息。

## 主题

右上角标题栏提供浅色（默认）/护眼/深色三套主题，选择保存在 `localStorage`（`netbar.dashboard.theme`），基于 `:root[data-theme]` CSS 变量与 `color-scheme` 覆盖所有视图、弹窗、大屏与 SVG 拓扑配色。

## 开发与打包

```bash
npm install
npm start                 # 开发运行（读取同目录 portal-ui.json）
npm run dist              # electron-builder 生成便携版与 NSIS 安装包
```

打包配置在 `package.json` 中，`extraFiles` 随包携带 `portal-ui.json`；`icons/` 为各端统一图标。详见 `docs/PACKAGING.md`。
