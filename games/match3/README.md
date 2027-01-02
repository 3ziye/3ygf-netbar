# match3 · 消消乐（三叶芽，Go + Wails）

## 定位

`games/match3` 是一个用 **Go + Wails v3** 实现的三消闯关桌面游戏（类似「开心消消乐」），也是 `games/` 下第二款可经三层更新（IDC → 门店 `resource-layer3d` → 客户机）分发的整包游戏：

- 游戏逻辑（棋盘生成、相邻交换、匹配消除、连锁下落、计分、10 关目标、死局重排）全部在 Go 中实现，前端只负责渲染与交互。
- Wails v3 原生窗口内嵌渲染层（`renderer/` 经 `//go:embed` 编译进 exe），无需额外运行时（使用系统 WebView2）。
- 游戏配置 `match3.json` 与 exe 同目录（或 `-config <路径>`）：标题、窗口宽高、无界面调试地址。

完整玩法规则、框架说明与 **10 关策划表** 见 [DESIGN.md](DESIGN.md)。

## 目录

```text
games/match3/
  main.go           Wails 桌面入口（-tags wails）
  main_stub.go      无 Wails 的 HTTP 调试入口（!wails，默认 :23004）
  game.go           三消引擎（thread-safe）
  levels.go         10 关配置与目标定义
  handler.go        内嵌资源 + Go 游戏 API（/api/levels /api/state /api/start /api/swap /api/restart）
  config.go         match3.json 加载与校验
  renderer/         index.html / styles.css / app.js
  match3.json       游戏配置
  package.sh        构建 exe 并压缩为 zip
  DESIGN.md         游戏策划与框架设计
  go.mod / VERSION
```

## 玩法速览

点击选中一个元素，再点击相邻元素交换；横/纵三连及以上消除，掉落补位可触发连锁，连击按波次倍数加分。有效交换才扣步数，无效交换自动还原。在限定步数内达成关卡目标（分数或收集指定颜色数量）即过关，共 10 关，通关自动解锁下一关。

## 构建与打包

```bash
cd games/match3
go test ./...            # 引擎与 HTTP API 单元测试
bash package.sh          # 构建 bin/match3.exe 并打包 dist/match3.zip
```

`dist/match3.zip` 根目录包含：

- `match3.exe`：游戏可执行程序；
- `match3.json`：游戏配置。

该 zip 可直接通过 IDC `POST /api/resources`（`kind=game`、`launch_type=file`）上传为游戏整包；门店 `resource-layer3d` 校验整包 SHA-256、解压并自动生成 `launch.json`（`exe`/`args`/`work_dir`）。

## 配置示例

```json
{
  "title": "消消乐 · 三叶芽",
  "width": 860,
  "height": 920,
  "addr": "127.0.0.1:23004"
}
```

`addr` 仅在 `!wails` 无界面调试构建中生效；桌面版使用 Wails 窗口。本地无界面调试：`go run .`（不带 `-tags wails`）后访问 `http://127.0.0.1:23004/`。
