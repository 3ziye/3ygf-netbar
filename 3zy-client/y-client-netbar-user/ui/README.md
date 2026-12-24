# ui · 顾客机界面（Electron）

## 定位

顾客看到的一切——「颜值担当」。采用 **Electron**（v45.6.1）：成熟的技术栈，渲染层用 HTML/CSS/JS 打造科技风界面。

## 技术

- Electron v45.6.1：主进程（Node.js）负责窗口与网络；渲染层（Chromium）负责界面渲染。
- 无边框窗口（`frame: false`）+ 自定义科技风标题栏；最小化/最大化/关闭走原生窗口 API。
- 纯 HTML/CSS/JS 渲染层（无构建步骤）：CSS 变量由 IDC `layout` 配置驱动换肤。
- 数据经主进程代理到本地守护服务 `127.0.0.1:19100`；令牌由主进程探测并携带，绝不暴露给渲染层。
- 外部链接走 http/https 白名单（主进程内校验）。
- 闲置锁屏的扫码凭据经主进程代理到 `portal`（`-portal`，默认 `http://127.0.0.1:19001`）创建/轮询；渲染层只负责展示 PNG 并响应批准。

## 代码结构

- `main.js`：主进程——无边框窗口与原生窗口控制（含闲置锁屏全屏）、令牌候选探测（cwd → APP_DIR → APPDATA，401 时切换来源）、到 guardian 的 HTTP 代理、到 portal 的扫码凭据代理、`--snapshot` / `--sidebar` / `--detail` 校验参数、外部链接白名单。
- `preload.js`：contextBridge 暴露 `netbar` 桥（`api` / `win` / `qr` / `openExternal` / `snapshotReady` / `config`）。
- `renderer/index.html` + `styles.css` + `app.js`：科技风界面——标题栏（客户端图标 + 三叶芽 + 标语，计费 / 呼叫网管 / 扫码 / 闲置锁屏 / 设置工具）、顶栏（游戏菜单 logo + 口号 + 搜索）、左侧菜单树、二级菜单条、内容区（卡片宫格 / 分类排行）、详情浮层、底部广告、呼叫网管 / 计费弹窗，以及全屏科幻风锁屏（密码 + 扫码解锁/登录）。
- `package.json`：`npm start` 启动；`electron@45.6.1` 为 devDependency。

## 职责

- 会话登录、余额与倒计时展示、充值入口（入口待接入）。
- 游戏菜单、软件列表、更新进度展示。
- 皮肤/主题切换：按服务端下发的皮肤色改 UI 配色。
- OEM：软件名（窗口标题）、默认语言与默认皮肤来自服务端配置。
- 多语言：条目由服务端下发，运行时可切换。
- 品牌：标题栏左上显示客户端图标、`三叶芽` 与短标语（`轻松开玩`）；顶栏显示游戏菜单 logo 与中性口号（`打开即玩，快乐不止一局`）。服务端下发的 `欢迎...` 文本会被忽略，口号中不出现计费字样。
- 计费：点击标题栏工具区的卡片图标打开应用内弹窗，展示账户余额、剩余时长、账号/机位/会话 ID 与最后同步时间。打开时刷新，打开期间每 5 秒自动刷新；`刷新` 强制更新，Esc / 点击外部 / `知道了` 关闭。
- 呼叫网管：点击标题栏工具区的耳机图标（闲置锁屏旁）。应用内弹窗提供四条快捷留言与自定义文本框（100 字）；`立即呼叫` 把留言 POST 到 guardian 的 `/api/call`（转发机位 ID 与消息到 portal）。空留言回退为 `顾客呼叫网管`；Esc / 点击外部 / `取消` 关闭。
- 闲置锁屏：点击标题栏 `锁` 按钮——先弹密码框（首次设置 4-20 位数字密码，或校验已有密码），确认后全屏科幻风锁屏覆盖整个 UI。用该密码或手机扫码确认解锁。`扫码解锁` 只解锁；`扫码登录` 解锁并以确认用户的身份开启机位会话。扫码使用 portal 的 `mobile_entry` 场景（120 秒、手机确认），经主进程代理。

## 运行

1. 先从 `guardian` 启动守护服务（会生成令牌文件）。
2. 首次运行需安装依赖并准备 Electron 二进制（受限网络用镜像，见下）：

```bat
cd 3zy-client\y-client-netbar-user\ui
npm install --save-dev electron@45.6.1
npm start
```

> **Electron 二进制下载**：`npm install` 可能只装了包而没下载二进制（GitHub 访问受限）。用镜像 `ELECTRON_MIRROR=https://npmmirror.com/mirrors/electron/` 下载对应 zip，解压到 `node_modules/electron/dist`，并把 `electron.exe` 路径写入 `node_modules/electron/path.txt`。
>
> **启动注意**：环境中若存在 `ELECTRON_RUN_AS_NODE=1`，启动前先清掉（`env -u ELECTRON_RUN_AS_NODE -u NODE_OPTIONS npm start`），否则 Electron 会以 Node 模式运行。

## 截图校验

```bat
npm start -- --snapshot=ui.png --sidebar=hot_games --detail=game_xxx
```

渲染完成后保存 PNG 并退出，用于菜单、排行与详情页的回归检查。

## 约定

- 只做 UI 与交互；所有状态与指令都经本地 HTTP/JSON（`127.0.0.1:19100` + 令牌）发给 Go 守护服务——绝不直连 `portal` 或 IDC。闲置锁屏的扫码是唯一例外，且仍经主进程代理，不由渲染层直取。
- 不保存计费数据、不做进程防护；防逃费逻辑属于守护服务。
- 断连时显示明确提示（标题栏红字），绝不展示过期余额。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
