# 游戏资源格式（idcspider）

本文件描述 `IDC/cmd/idcspider` 抓取落盘的统一游戏资源格式、与 idcd `/api/resources` 的字段映射，以及 `data/` 目录布局和导入用法。

爬虫支持两个数据源：

- `4399`：沿用原有解析逻辑（列表页 + `/flash/{id}.htm` 详情页，GBK 编码）。
- `17yoo`（易起游）：`https://www.17yoo.cn/` 列表页 + `/detail/{id}` 详情页。页面为 UTF-8；编码探测先按 UTF-8 解码，失败再回退 GBK/GB18030。

抓取默认**只写本地 `data/`**，不会写 idcd；只有显式加 `-upload` 才在抓取后直接 POST。导入模式 `-import` 读取已落盘数据后再上传。两者共用同一套资源格式。

## 资源字段

`data/spider/<source>/games.json` 是一个 JSON 数组，每一项为下列对象。`tags` 与 `screenshots` 始终是数组（无内容时为 `[]`）。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `code` | string | 稳定资源编号，格式 `GAME-<SOURCE><id>`，如 `GAME-17YOO3681`。导入按此编号幂等。 |
| `name` | string | 游戏名称。17yoo 取自详情页 JSON-LD 的 `name`；4399 取自 `game_title`。 |
| `icon` | string | 游戏图标，**只存本地相对路径**（相对 `data/spider/<source>/`，如 `assets/<分类>/<id>.png`）；下载失败时为空字符串，**绝不写源站 URL**。17yoo 从 JSON-LD 与详情页内嵌 JSON（`props` RSC / `#js-detailGame`）抽取，gif 优先。 |
| `tags` | string[] | 游戏标签。17yoo 取 JSON-LD `mainEntity.genre`；4399 由分类、Flash/在线、文件大小推导。 |
| `screenshots` | string[] | 游戏展示图，**只存本地相对路径数组**（下载失败的项直接剔除，不留外链）。17yoo 取 JSON-LD 与内嵌 JSON 的 `cover_url`/`screenshots`/图标去重结果，最多 12 张；4399 取详情页大图。扩展名按源保留，支持 gif。 |
| `description` | string | 游戏介绍（HTML 标签已去除，最长 1000 字符）。 |
| `launch_type` | string | 启动方式，固定为 `url`（网页游戏，打开 `target`）。 |
| `target` | string | 启动目标，即详情页 URL，也是 idcd 计算资源 id 的依据。 |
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

图片文件扩展名按源站数据保留，由响应 `Content-Type` 决定，其次取 URL 路径，支持 `.gif`、`.png`、`.jpg`、`.jpeg`、`.webp`，不再一律写成 `.jpg`（17yoo 存在 gif 图标/展示图）。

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

## 字段到 idcd API 的映射

上传走 `POST /api/resources`（multipart/form-data）。`launch_type=url` 且 `target` 为 http(s) 时，idcd 走 `AddURL` 免文件直登；`code` 与 `target` 在重复导入时保持稳定，idcd 按目标哈希生成同一 id 并覆盖更新，因此按 `code` 幂等。

| 资源字段 | idcd 表单字段 | 备注 |
| --- | --- | --- |
| `code` | `code` | 稳定编号；被其它 id 占用时 idcd 会返回冲突错误。 |
| `name` | `name` | 必填。 |
| `icon` | `icon` | 字符串字段，不是文件字段。 |
| `tags` | `tags`（可重复） | idcd 以 `r.Form["tags"]` 收集数组。 |
| `screenshots` | `screenshots`（可重复） | idcd 以 `r.Form["screenshots"]` 收集数组。 |
| `description` | `description` | — |
| `launch_type` | `launch_type` | 固定 `url`。 |
| `target` | `target` | 必填，须以 `http://` 或 `https://` 开头。 |
| `launch_args` | `launch_args` | 4399 中若以 `http` 开头，会额外写入 `game_url`。 |
| `category` | `category` | — |
| `version` | `version` | 空则 idcd 默认 `1`。 |
| `developer` | `developer` | — |
| `requirements` | `requirements` | — |
| `size` | （无对应字段） | 仅本地记录，可在 idcd 后台查看不到该字段。 |
| `source` / `source_url` | （无对应字段） | 仅本地追溯用。 |

此外上传时固定附带 `kind=game`。

## data/ 目录布局

爬虫启动时从当前目录向上查找 `go.work` 定位仓库根，默认输出根目录为 `<仓库根>/data`，可用 `-out` 覆盖。

```text
data/
└── spider/
    ├── index.json                    # manifest：数据源、games.json 路径、资源数、素材目录
    ├── 4399/
    │   ├── games.json
    │   └── assets/<分类>/<id><ext>        # 缩略图，<ext> 如 .jpg/.png/.gif
    │       └── <id>-cover<ext>            # 详情大图
    └── 17yoo/
        ├── games.json
        └── assets/<分类>/<id><ext>        # 图标（thumbnail / props icon，gif 优先）
            └── <id>-N<ext>                # 展示图（cover_url + screenshots）
```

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

在 `IDC` 模块目录下执行抓取（默认只写 `data/`，不上传）：

```bash
cd IDC
go run ./cmd/idcspider -source 4399,17yoo -pages 1 -limit 15
```

只抓 17yoo、指定输出目录、抓取后直接上传 idcd：

```bash
go run ./cmd/idcspider -source 17yoo -pages 2 -limit 30 -out D:/F/netbar/data -upload
```

常用参数：

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-source` | `4399,17yoo` | 数据源，逗号分隔 |
| `-cats` | 见程序 | 4399 分类 `catID:中文名` |
| `-pages` | `1` | 每源列表页数（17yoo 第 1 页为首页，后续页为 `/category/N`） |
| `-limit` | `15` | 每源（4399 每分类）入库上限 |
| `-out` | `<仓库根>/data` | 数据输出根目录 |
| `-sleep` | `400` | 请求间隔毫秒（礼貌限速） |
| `-timeout` | `15` | 单请求超时秒数 |
| `-upload` | `false` | 抓取后上传到 idcd（默认不上传） |
| `-import` | `false` | 导入模式 |
| `-idc` | `http://127.0.0.1:19000` | idcd 地址 |

导入（从仓库根运行包装脚本；它 `cd` 到 `IDC` 再 `go run`，把 `data/` 下素材复制到 `IDC/output/spider-assets/<source>/assets/...`，并逐条 POST）：

```bash
./scripts/import-spider-data.sh
./scripts/import-spider-data.sh -idc http://127.0.0.1:19000
```

导入时 `icon`/`screenshots` 中已被复制的本地路径会改写为 `spider-assets/<source>/assets/...` 形式后再提交；下载失败留下的空值/缺失文件不会提交任何图片字段。重复执行同一份数据不会生成重复资源。

## idcd 对外提供图片：`GET /assets/*`

idcd 在 SPA 兜底路由之前注册了 `GET /assets/{path...}`，用于对外提供上述本地素材。资源里保存的是 `spider-assets/<source>/assets/...`，下游（portald）据此拼出：

```text
GET /assets/spider-assets/17yoo/assets/休闲/3681.gif
```

该请求对应 idcd 工作目录下的 `output/spider-assets/17yoo/assets/休闲/3681.gif`（URL 中开头的 `spider-assets/` 前缀会被去掉后再拼到 `output/spider-assets/` 下）。路由会清理路径并禁止 `..` 目录穿越，按文件真实扩展名返回正确的 `Content-Type`（`mime.TypeByExtension`），因此 gif/png/jpg/webp 都能被浏览器正确识别。未找到文件返回 404。

注意：只有图片走 `/assets/*`；`target` / `launch_args` / `source_url` 等启动相关字段仍是外链，由客户端直接打开网页游戏。
