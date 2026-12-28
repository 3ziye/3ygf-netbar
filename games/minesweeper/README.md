# minesweeper · 扫雷（Go + Wails）

## 定位

`games/minesweeper` 是一个用 **Go + Wails v3** 实现的桌面扫雷游戏，同时作为三层更新（IDC → 门店 `resource-layer3d` → 客户机）的整包游戏示例：

- 游戏逻辑（布雷、首次点击安全、洪泛翻开、插旗、胜负判定）全部在 Go 中实现，前端只负责渲染与交互。
- Wails v3 原生窗口内嵌渲染层（`renderer/` 经 `//go:embed` 编译进 exe），无需安装额外运行时（使用系统 WebView2）。
- 游戏配置 `minesweeper.json` 与 exe 同目录（或 `-config <路径>`）：棋盘行列、雷数、窗口尺寸。

## 目录

```text
games/minesweeper/
  main.go           Wails 桌面入口（-tags wails）
  main_stub.go      无 Wails 的 HTTP 调试入口（!wails，供本地/测试使用）
  game.go           扫雷引擎（thread-safe）
  handler.go        内嵌资源 + Go 游戏 API（/api/state /api/new /api/reveal /api/flag）
  config.go         minesweeper.json 加载与校验
  renderer/         index.html / styles.css / app.js
  minesweeper.json  游戏配置
  package.sh        构建 exe 并压缩为 zip
  go.mod / VERSION
```

## 构建与打包

```bash
cd games/minesweeper
go test ./...            # 游戏逻辑与 HTTP API 单元测试
bash package.sh          # 构建 bin/minesweeper.exe 并打包 dist/minesweeper.zip
```

`dist/minesweeper.zip` 根目录包含：

- `minesweeper.exe`：游戏可执行程序；
- `minesweeper.json`：游戏配置。

该 zip 可直接通过 IDC `POST /api/resources`（`kind=game`、`launch_type=file`）上传为游戏整包；门店 `resource-layer3d` 校验整包 SHA-256、解压并自动生成 `launch.json`（`exe`/`args`/`work_dir`）。

## 配置示例

```json
{
  "title": "扫雷 · Minesweeper",
  "rows": 9,
  "cols": 9,
  "mines": 10,
  "width": 520,
  "height": 660,
  "addr": "127.0.0.1:19888"
}
```

`addr` 仅在 `!wails` 无界面调试构建中生效；桌面版使用 Wails 窗口。游戏内也可切换初级（9×9/10 雷）、中级（16×16/40 雷）与高级（16×30/99 雷）。
