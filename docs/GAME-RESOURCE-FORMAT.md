# 游戏资源格式（idcspider）

本文件描述 `tools/idcspider` 模块抓取落盘的统一游戏资源格式、与 y-IDC `/api/resources` 的字段映射，以及 `tools/spider/` 目录布局和导入用法。

爬虫支持两个数据源：

- `4399`：沿用原有解析逻辑（列表页 + `/flash/{id}.htm` 详情页，GBK 编码）。
- `17yoo`（易起游）：`https://www.17yoo.cn/` 列表页 + `/detail/{id}` 详情页。页面为 UTF-8；编码探测先按 UTF-8 解码，失败再回退 GBK/GB18030。

职责分离：抓取**只写本地 `tools/spider/`**，从不访问 y-IDC；导入模式 `-import` 读取已落盘数据后再上传，从不抓取。两者共用同一套资源格式。日常用 `scripts/spider.sh crawl|import|sync` 统一入口。

## 资源字段

`tools/spider/<source>/games.json` 是一个 JSON 数组，每一项为下列对象。`tags` 与 `screenshots` 始终是数组（无内容时为 `[]`）。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `code` | string | 稳定资源编号，格式 `GAME-<SOURCE><id>`，如 `GAME-17YOO3681`。导入按此编号幂等。 |
| `name` | string | 游戏名称。17yoo 取自详情页 JSON-LD 的 `name`；4399 取自 `game_title`。 |
| `icon` | string | 游戏图标，**只存本地相对路径**（相对 `tools/spider/<source>/`，如 `assets/<分类>/<id>.png`）；下载失败时为空字符串，**绝不写源站 URL**。17yoo 从 JSON-LD 与详情页内嵌 JSON（`props` RSC / `#js-detailGame`）抽取，gif 优先。 |
| `tags` | string[] | 游戏标签。17yoo 取 JSON-LD `mainEntity.genre`；4399 由分类、Flash/在线、文件大小推导。 |
| `screenshots` | string[] | 游戏封面列表，**只存本地相对路径数组**。两个数据源都只有一张封面 `<id>-cover.<ext>`：4399 取详情页大图；17yoo 只取当前游戏的 `cover_url`（不取 `screenshots` 数组与页面散图，避免混入广告/推荐图）。下载失败直接留空。 |
| `description` | string | 游戏介绍（HTML 标签已去除，最长 1000 字符）。 |
| `launch_type` | string | 启动方式，固定为 `url`（网页游戏，打开 `target`）。 |
| `target` | string | 启动目标，即详情页 URL，也是 y-IDC 计算资源 id 的依据。 |
| `launch_args` | string | 启动参数。17yoo 为 `cid=..&pid=..&env=..&platform=17yoo`（其客户端通过这些常量调用自有 API 启动游戏）；4399 为 `_strGamePath` 解析出的真实 swf/H5 地址。 |
| `category` | string | 分类名。17yoo 取面包屑第二项；4399 取 `-cats` 中配置的中文名。 |
| `version` | string | 版本号，固定 `1`。 |
| `developer` | string | 来源方，`4399` 或 `17yoo`。 |
| `size` | string | 文件大小，如 `69.07MB`；17yoo 页面未提供时为空字符串。 |
| `requirements` | string | 运行要求，固定 `网页游戏，浏览器直接运行`。 |
| `source` | string | 数据源标识：`4399` 或 `17yoo`。 |
| `source_url` | string | 原始详情页 URL，便于追溯；本格式中与 `target` 相同。 |

### 关于外链的唯一例外

`icon`、`screenshots` 等**图片字段完全本地化**：只保存下载到本地的相对路径，下载失败留空或从数组剔除，不保留任何源站图片 URL。唯一的 http(s) 例外是 `target` 与 `source_url`：它们是网页游戏的启动地址（以及追溯用的来源页），必须外链才能启动游戏，不是图片链接。

图片文件扩展名按源站数据保留，由响应 `Content-Type` 决定，其次取 URL 路径，支持 `.gif`、`.png`、`.jpg`、`.jpeg`、`.webp`，不再一律写成 `.jpg`（17yoo 存在 gif 图标/封面）。

## JSON 示例

```json
{
  "code": "GAME-17YOO3681",
  "name": "宠物连连看",
  "icon": "assets/休闲/3681.gif",
  "tags": ["经典", "女生喜欢", "消除", "益智", "休闲"],
  "screenshots": [
    "assets/休闲/3681-1.png",
    "assets/休闲/3681-2.gif"
  ],
  "description": "《宠物连连看》经典休闲消除游戏，在线畅玩萌宠连线冒险！",
  "launch_type": "url",
  "target": "https://www.17yoo.cn/detail/3681",
  "launch_args": "cid=2A318B5E&pid=PIDpSQkF1hkH&env=pc-std&platform=17yoo",
  "category": "休闲",
  "version": "1",
  "developer": "17yoo",
  "size": "",
  "requirements": "网页游戏，浏览器直接运行",
  "source": "17yoo",
  "source_url": "https://www.17yoo.cn/detail/3681"
}
```

## 字段到 y-IDC API 的映射

上传走 `POST /api/resources`（multipart/form-data）。`launch_type=url` 且 `target` 为 http(s) 时，y-IDC 走 `AddURL` 免文件直登；`code` 与 `target` 在重复导入时保持稳定，y-IDC 按目标哈希生成同一 id 并覆盖更新，因此按 `code` 幂等。

| 资源字段 | y-IDC 表单字段 | 备注 |
| --- | --- | --- |
| `code` | `code` | 稳定编号；被其它 id 占用时 y-IDC 会返回冲突错误。 |
| `name` | `name` | 必填。 |
| `icon` | `icon` | 字符串字段，不是文件字段。 |
| `tags` | `tags`（可重复） | y-IDC 以 `r.Form["tags"]` 收集数组。 |
| `screenshots` | `screenshots`（可重复） | y-IDC 以 `r.Form["screenshots"]` 收集数组。 |
| `description` | `description` | — |
| `launch_type` | `launch_type` | 固定 `url`。 |
| `target` | `target` | 必填，须以 `http://` 或 `https://` 开头。 |
| `launch_args` | `launch_args` | 4399 中若以 `http` 开头，会额外写入 `game_url`。 |
| `category` | `category` | — |
| `version` | `version` | 空则 y-IDC 默认 `1`。 |
| `developer` | `developer` | — |
| `requirements` | `requirements` | — |
| `size` | （无对应字段） | 仅本地记录，可在 y-IDC 后台查看不到该字段。 |
| `platform`（网页游戏为空） | `platform` | 可选，所属平台：`windows` / `linux` / `mac`（别名自动归一化）。网页游戏留空；桌面游戏（`kind=game/app` 且 `launch_type=file`）未填时默认 `windows`。 |
| `source` / `source_url` | （无对应字段） | 仅本地追溯用。 |

此外上传时固定附带 `kind=game`。

## tools/spider/ 目录布局

爬虫启动时从当前目录向上查找 `go.work` 定位仓库根，默认输出根目录为 `<仓库根>/tools`，可用 `-out` 覆盖。

```text
tools/
└── spider/
    ├── index.json                    # manifest：数据源、games.json 路径、资源数、素材目录
    ├── 4399/
    │   ├── games.json
    │   └── assets/<分类>/<id><ext>        # 缩略图，<ext> 如 .jpg/.png/.gif
    │       └── <id>-cover<ext>            # 详情大图
    └── 17yoo/
        ├── games.json
        └── assets/<分类>/<id><ext>        # 游戏图标（当前游戏块 icon，gif 优先）
            └── <id>-cover<ext>            # 游戏封面（当前游戏块 cover_url）
```

17yoo 每款只保存两张图：`<id>.<ext>`（图标）和 `<id>-cover.<ext>`（封面），与 4399 命名一致。**两张图任缺一张的游戏直接丢弃**，不写入 `games.json`、不导入 IDC。

`<ext>` 是下载时按源站内容推断的真实扩展名，同一 `<id>` 下各图可能不同（例如图标为 `.gif`、展示图为 `.png`）。

`index.json` 形如：

```json
{
  "generated_at": "2026-12-18T12:00:00+08:00",
  "root": "spider",
  "sources": [
    {
      "source": "17yoo",
      "games_file": "spider/17yoo/games.json",
      "count": 15,
      "assets_dir": "spider/17yoo/assets"
    }
  ]
}
```

## 用法

从仓库根用统一脚本（`scripts/spider.sh`）或直接 `cd tools/idcspider && go run .`：

```bash
# 默认同步：4399 全量 + 17yoo 全量（每款只下图标 + 封面两张图），先落盘 tools/spider/ 再上传 y-IDC
./scripts/spider.sh
# 只抓取（只写 tools/spider/，不访问 y-IDC）
./scripts/spider.sh crawl
# 只抓 4399 全量
./scripts/spider.sh crawl -source 4399
# 自定义 17yoo 抽样（显式 -source 时按你给的参数执行）
./scripts/spider.sh crawl -source 17yoo -pages 2 -limit 100
# 限制并发数（默认 = 机器 CPU 核数）
SPIDER_WORKERS=8 ./scripts/spider.sh crawl
# 只同步（把已落盘的 tools/spider/ 硬链接到 y-IDC/output/spider-assets/ 并逐条 POST）
./scripts/spider.sh import -idc http://127.0.0.1:19000
# 自定义输出根目录时直接调程序
cd tools/idcspider && go run . -out D:/F/netbar/tools
```

脚本 `scripts/spider.sh crawl|sync` 默认：**4399 全量 + 17yoo 全量**（`-pages 0 -limit 0`；可用环境变量 `SPIDER_17YOO_PAGES`、`SPIDER_17YOO_LIMIT`、`SPIDER_WORKERS` 覆盖）。17yoo 实测 32 分类 / 417 页 / 约 2.9 万个去重游戏 ID，每款只下两张图（图标 + 封面），全量素材约 35GB；导入时优先硬链接到 IDC 目录，不重复占用双份空间。显式传入 `-source` 时脚本完全按调用方参数执行。

17yoo 的 404 详情（多来自首页轮播推荐里的已下架/未上线卡片）按“失效卡片”跳过并汇总计数；4399 返回 403 的个别详情也跳过。并发由 `-workers` 控制，**默认 0 = `runtime.NumCPU()`（本机 20）**，每个 worker 独立按 `-sleep` 限速，理论峰值约 `workers/sleep` 请求/秒；如担心对端限流可用 `SPIDER_WORKERS` 调低或加 `-sleep`。

导入入口为 `scripts/spider.sh import`（`scripts/import-spider-data.sh` 是它的直调别名）。

常用参数：

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-source` | `4399,17yoo` | 数据源，逗号分隔 |
| `-cats` | `auto` | 4399 分类：`auto` 自动从 4399 分类页发现全部分类；也可显式 `catID:中文名` |
| `-pages` | `0` | 列表页上限；`0` = 全部。4399 自动翻到无新内容；17yoo 每个分类沿"下一页"翻到最后一页（安全上限 1000 页/分类） |
| `-limit` | `0` | 每源（4399 每分类）入库上限；`0` = 不限 |
| `-out` | `<仓库根>/tools` | 数据输出根目录 |
| `-sleep` | `400` | 每个 worker 的相邻请求间隔毫秒（页面与素材共用）；不能为负 |
| `-timeout` | `15` | 单请求超时秒数；必须 >= 1 |
| `-workers` | `0` | 详情/素材并发 worker 数；`0` = `runtime.NumCPU()`（本机为 20）；`1` = 串行；不能为负 |
| `-import` | `false` | 导入模式（只同步，不抓取） |
| `-idc` | `http://127.0.0.1:19000` | y-IDC 地址（仅 `-import` 使用） |

抓取规则：页面与素材下载共用同一个 HTTP client、同一个 `-sleep` 间隔与 `-timeout` 超时；单个请求失败自动重试一次；详情+素材按 `-workers` 并发抓取、结果保持原列表顺序。17yoo 只从当前游戏对象取 `icon`（图标）与 `cover_url`（封面），忽略 `screenshots` 数组和整页图片扫描；下载后图标或封面缺失的游戏直接丢弃。某个数据源本次抓到 0 款时保留原 `games.json`，不用空结果覆盖已有数据；`index.json` 每次从磁盘上所有 `spider/*/games.json` 重建，不会因分源运行丢掉另一个源。

导入时 `icon`/`screenshots` 中已被复制的本地路径会改写为 `spider-assets/<source>/assets/...` 形式后再提交；下载失败留下的空值/缺失文件不会提交任何图片字段。重复执行同一份数据不会生成重复资源。

## y-IDC 对外提供图片：`GET /assets/*`

y-IDC 在 SPA 兜底路由之前注册了 `GET /assets/{path...}`，用于对外提供上述本地素材。资源里保存的是 `spider-assets/<source>/assets/...`，下游（portal-ui）据此拼出：

```text
GET /assets/spider-assets/17yoo/assets/休闲/3681.gif
```

该请求对应 y-IDC 工作目录下的 `output/spider-assets/17yoo/assets/休闲/3681.gif`（URL 中开头的 `spider-assets/` 前缀会被去掉后再拼到 `output/spider-assets/` 下）。路由会清理路径并禁止 `..` 目录穿越，按文件真实扩展名返回正确的 `Content-Type`（`mime.TypeByExtension`），因此 gif/png/jpg/webp 都能被浏览器正确识别。未找到文件返回 404。

注意：只有图片走 `/assets/*`；`target` / `launch_args` / `source_url` 等启动相关字段仍是外链，由客户端直接打开网页游戏。


## 桌面游戏整包（`launch_type=file`）

除网页游戏（`launch_type=url`）外，桌面游戏以 zip 整包上传，IDC 仅在 `kind=game && launch_type != url` 时纳入 `GET /api/game-packages/config` 下发清单：

- 上传：`POST /api/resources`（`multipart/form-data`）字段 `kind=game`、`name`、`version`、`category`、`platform=windows|linux|mac`、`launch_type=file`、`file=@<游戏>.zip`；IDC 记录整包 SHA-256、大小并分配资源 `id`/`code`。也可在 y-IDC 管理端「资源中心 → 游戏与菜单 → ＋ 上传游戏 / 资源」选择「桌面游戏（上传本地游戏包）」与所属平台后上传。
- 所属平台 `platform` 由 IDC `/api/game-packages/config` 下发到 layer3d，经 portal-ui「游戏分发」平台列与 c-ui 卡片/详情平台标签展示（全链路见 `docs/THREE-LAYER-P2P.md`）。
- 整包内容：可执行程序 + 游戏配置（根目录），例如扫雷 `games/minesweeper/dist/minesweeper.zip` 内为 `minesweeper.exe` 与 `minesweeper.json`（构建见 `games/minesweeper/README.md`）。
- 门店 `resource-layer3d` 按 4MB 分块下载（直连对端 → IDC 中继 → IDC Range）、整包 SHA-256 校验、解压到 `games/<safeID>/`，自动定位 exe 并生成 `launch.json`（`exe`/`args`/`work_dir`）；`sync_progress` 记录 `platform` 并在 IDC 元数据变化时刷新已安装包的进度行。
- 三层更新与 IDC 中继 P2P 的完整链路、图示与 e2e 见 [docs/THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)。
