# 品牌图标生成工具（icongen）

`tools/icongen` 是仓库唯一的图标生成入口，也是唯一需要进入的目录：图形源 `tools/icongen/favicon.png`（内含 256px PNG 的 ICO）随工具一起存放，直接在该目录运行 `go run .` 即可生成。默认按端使用不同主题同步：客户端 ruby、服务端 royal、IDC slate、收银端 amber、移动端 sprout；`tools/icongen/icons/` 为 green 默认主副本（官网横幅与项目本身使用 green）。

## 图标设计要点

- 从 `tools/icongen/favicon.png` 的白底抗锯齿版本反解每个像素的覆盖率，Catmull-Rom 上采样后做轮廓锐化重建，再按目标尺寸 4×4 超采样合成，输出 **8 位真彩 + Alpha（colorType=6）**，不使用调色板，避免量化毛刺与色带。
- 图标采用 **渐变底板 + 三叶图形**：默认白叶，也可选嫩芽绿、冰蓝、金色、珊瑚等叶色；底板与叶色保证足够对比度，在浅色界面、深色界面、深色/浅色任务栏、手机桌面都能看清。
- 小尺寸（16 / 20 / 24 / 32px）自动放大并微调图形粗细，保证 Windows 任务栏与浏览器标签页可辨认。

## 用法

在 `tools/icongen` 目录执行（以下命令中的 `go run .` 均在此目录；在仓库根也可用 `make` 目标）：

```bash
cd tools/icongen

# 按端主题一次性生成并同步（ruby 客户端 / royal 服务端 / slate IDC / amber 收银端 / sprout 移动端）
go run . -sync-apps
# 或在仓库根：make icons

# 只生成一个主题到 tools/icongen/icons（默认 green）
go run . -theme forest
# 同步某一个主题到所有端（覆盖按端分配，谨慎使用）
go run . -theme forest -sync

# 查看全部主题（分组列出）
go run . -list-themes

# 生成三叶芽横向横幅（GitHub README 顶部展示，官网风格 1200×400）
# 写入 tools/icongen/icons/banner.png，并同步到 docs/images/banner.png
go run . -banner

# 切换主题：自然绿 / 科技风 / 暖色 / 叶色 / 叶形
go run . -theme sprout -sync     # 嫩叶绿
go run . -theme forest -sync     # 深森绿
go run . -theme tech -sync       # 深空科技
go run . -theme cyber -sync      # 赛博霓虹
go run . -theme leaf-gold -sync  # 金叶
go run . -theme leaf-small -sync # 小叶

# 任意主题上单独改叶片颜色 / 大小（可与 -theme 组合）
go run . -theme forest -leaf-color '#FFD76A' -sync
go run . -theme tech -leaf-color '#F2FAFF,#71F5E4' -leaf-scale 1.2 -sync

# 生成全部主题的分组场景图到 tools/icongen/icon-themes/<主题>/ 并重写 icon-themes.html
# 在仓库根执行：make icons-preview
# 等价：go run . -preview-all（预览页固定输出 tools/icongen/icon-themes.html，docs 不存放预览产物）
# 批量预览同一叶色/叶形：go run . -preview-all -leaf-color '#FFD76A' -leaf-scale 0.8
```

参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-src` | `favicon.png` | 图形源，默认取工具目录内的副本；支持 ICO 或 PNG（ICO 取最大尺寸） |
| `-out` | `icons` | 输出目录（相对当前目录，`tools/icongen/icons`）；`-preview-only` 时若以 `.png` 结尾则直接写到该文件 |
| `-theme` | `green` | 主题名，可用 `-list-themes` 查看全部 21 个 |
| `-leaf-color` | 空 | 覆盖叶片颜色：`#RRGGBB` 或 `#TOP,#BOTTOM`（顶色,底色） |
| `-leaf-scale` | `0` | 覆盖叶片占比：`0.8` 小叶 / `1.2` 大叶，不传则用主题默认值 |
| `-sync` | `false` | 把当前单个主题同步到所有端（会覆盖按端分配） |
| `-sync-apps` | `false` | 按端主题一次性生成并同步：ruby / royal / slate / amber / sprout |
| `-preview-only` | `false` | 只输出浅色/深色/任务栏/多尺寸对照图 `preview.png` |
| `-preview-all` | `false` | 生成全部主题的分组场景图（每主题 4 张）与 `icon-themes.html`（固定在 `tools/icongen/` 下） |
| `-list-themes` | `false` | 分组列出全部主题并退出 |

## 输出物与使用场景

| 文件 | 尺寸 / 形态 | 场景 |
| --- | --- | --- |
| `favicon-16/32/48/96/128x128.png`、`icon-source.png` | 透明圆角底板 | 浏览器标签页、y-IDC/看板/收银台界面 logo、桌面端关于页 |
| `favicon.ico` | 16/20/24/32/40/48/64/128/256（内嵌 PNG） | Windows 任务栏、资源管理器、快捷方式、Wails 窗口图标 |
| `apple-touch-icon.png` | 180，满版不透明 | iOS 主屏幕（系统自行裁圆角） |
| `android-chrome-192/512x192/512.png` | 满版不透明 | Android 主屏幕、PWA `any` 图标 |
| `maskable-icon-192/512x512.png` | 满版不透明，图形居中收进安全区 | Android 自适应图标 / PWA `maskable` |
| `msapplication-icon-150x150.png` | 满版不透明 | Windows 磁贴 |
| `miniprogram-icon-144x144.png` | 满版不透明 | 微信小程序头像（微信公众平台上传） |
| `preview.png` | 对照图 | 验收与配色参考 |

同步目标（`-sync-apps`，每端 14 个文件，不含 preview）：

| 端 | 主题 | 目标目录 |
| --- | --- | --- |
| 主副本 | `green` 三叶青 | `tools/icongen/icons/`（仓库内，官网横幅与项目本身） |
| 客户端 | `ruby` 宝石红 | `y-client/nbclient/c-ui/icons/` |
| 服务端 | `royal` 皇家紫 | `y-server/portal-ui/icons/` |
| IDC | `slate` 石墨蓝灰 | `y-IDC/web/public/icons/`、`y-IDC/web/dist/icons/` |
| 收银端 | `amber` 琥珀棕 | `y-client/cashier/cmd/cashier/web/icons/`（同步 `y-client/cashier/ui/icon.ico`、`icon.png`） |
| 移动端 | `sprout` 嫩叶绿 | `y-mobile/src/icons/`、`y-mobile/android/app/src/main/res/mipmap-*`（Android 启动图标底色 `#2E8B57`） |

`-sync` 把 `-theme` 指定的单一主题写到上述所有端目录（会覆盖按端分配，谨慎使用）。移动端图标更新后运行 `bash scripts/build-mobile-h5.sh` 同步到 `y-IDC/web/dist/m/` 与 Android 内嵌资源，再重建 APK 更新桌面启动图标。

## icongen.exe 命令行

预览开发机以外也可编译成独立 exe 使用（在 `tools/icongen` 下）：

```bash
go build -o icongen.exe .

icongen.exe -list-themes                 # 查看全部主题
icongen.exe -theme ruby -sync            # 单主题生成并同步到各端
icongen.exe -sync-apps                   # 按端主题一键同步（推荐）
icongen.exe -banner                      # 生成 README 横幅并同步 docs/images/
icongen.exe -preview-all                 # 生成全部主题场景图与预览页
icongen.exe -theme amber -leaf-color '#FFD76A'   # 临时换叶色
icongen.exe -theme amber -leaf-scale 0.8         # 临时换叶片大小
icongen.exe -preview-only -out preview.png       # 单主题对比预览图
```

参数与上表一致；仓库根的 `make icons` / `make icons-preview` / `make icons-banner` 是上述命令的等价入口。

## 主题与预览

预览页 [tools/icongen/icon-themes.html](../tools/icongen/icon-themes.html) 按组展示，页面包含：官网风格品牌横幅、各端应用展现（客户端 / 服务端 / IDC / 收银端 / 移动端当前实际图标）、每个主题的「使用中 / 未使用」状态标注与已用/未用配色汇总、`icongen.exe` 命令使用说明。每组顶部有该组所有主题的独立图标条，每组下有多张主题卡片，每张卡片下是这一主题的 4 张场景图（浅色背景、深色背景、任务栏、满版/小程序）以及 6 张可直接取用的单张图标（`icon-32/64/128/256/512.png`、`maskable-512.png`），便于直接拿某一颜色的图标去用。场景图在 `tools/icongen/icon-themes/<主题>/{light,dark,taskbar,full}.png`，独立图标同目录（docs 不存放预览产物）。

| 分组 | `-theme` | 名称 | 底板渐变 / 叶片 | 气质 |
| --- | --- | --- | --- | --- |
| 自然绿系 | `green` | 三叶青（主副本） | `#1FA55E → #119B7A → #0C8F96` / 白叶 | 呼应三叶芽，清新自然 |
| 自然绿系 | `sprout` | 嫩叶绿 | `#2E8B57 → #1F9D6B → #138A80` / 嫩芽黄绿 | 更嫩的叶，春天新绿 |
| 自然绿系 | `forest` | 深森绿 | `#0B5D3B → #0A4F3C → #073B36` / 雾白叶 | 更深沉的森林绿，稳重 |
| 自然绿系 | `mint` | 薄荷青 | `#35C9A0 → #16B398 → #0B8F96` / 白叶 | 清凉通透 |
| 科技风 | `tech` | 深空科技 | `#0F2A5C → #123E7A → #0B6FA8` / 冰蓝叶 | 未来感，克制冷冽 |
| 科技风 | `blue` | 蓝青科技 | `#2F66DB → #1E7FC8 → #1497B0` / 白叶 | 原 logo 基因，稳重专业 |
| 科技风 | `cyber` | 赛博霓虹 | `#1B0B4A → #4B1D9E → #0E7BA6` / 荧光青叶 | 电竞、夜间场景 |
| 科技风 | `neon` | 霓虹酷炫 | `#7C3AED → #4A46E0 → #0D97BC` / 白叶 | 年轻个性 |
| 科技风 | `aurora` | 极光幻彩 | `#103C6B → #1E8C87 → #6B46A8` / 冰青叶 | 冷色渐变，幻彩 |
| 温馨暖色 | `warm` | 暖阳温馨 | `#DB742A → #D4593F → #C64A6E` / 暖白叶 | 面向顾客场景 |
| 温馨暖色 | `sunset` | 落日橘 | `#F2A03D → #E4654B → #A83C7A` / 奶白叶 | 明亮友好 |
| 叶片换色 | `leaf-gold` | 金叶 | 深绿底 / 金色叶 | 尊享、会员质感 |
| 叶片换色 | `leaf-ice` | 冰叶 | 深蓝底 / 冰晶叶 | 清透冷冽 |
| 叶片换色 | `leaf-coral` | 珊瑚叶 | 深莓紫底 / 珊瑚粉叶 | 柔和有温度 |
| 叶片尺寸 | `leaf-small` | 小叶 | 三叶青底 / 叶片 78% | 留白多，精致克制 |
| 叶片尺寸 | `leaf-large` | 大叶 | 三叶青底 / 叶片 118% | 饱满有力，远看醒目 |
| 纯色底板（白叶） | `ruby` | 宝石红 | `#8E1B3F → #B32450 → #D13A63` / 白叶 | 热烈醒目 |
| 纯色底板（白叶） | `royal` | 皇家紫 | `#4A2A8C → #6B3FB5 → #8A5BD6` / 白叶 | 优雅有辨识度 |
| 纯色底板（白叶） | `slate` | 石墨蓝灰 | `#2F4054 → #42566E → #5E7896` / 白叶 | 低调耐看 |
| 纯色底板（白叶） | `amber` | 琥珀棕 | `#7A3F05 → #9A5A08 → #B8700C` / 白叶 | 复古温暖 |
| 纯色底板（白叶） | `ink` | 墨夜黑 | `#111820 → #1E2A38 → #33475C` / 白叶 | 极简沉稳 |

新增主题只需在 `tools/icongen/main.go` 的 `palettes` 追加一项，并在 `groups` 里把它放进对应分组，然后重跑 `make icons-preview`。任意主题也可用 `-leaf-color` / `-leaf-scale` 临时换叶色或叶大小，不必新增主题。
