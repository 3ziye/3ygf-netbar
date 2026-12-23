# 游戏菜单数据格式（17yoo 风格左侧菜单）

本文件描述客户端游戏菜单的数据格式：参照 `https://www.17yoo.cn/` 的左侧导航，采用「左侧一级菜单 + 下方分类菜单 + 中间内容区依次对应」的结构。一级入口固定为 **首页 / 最近玩过 / 热门游戏 / 游戏大全** 四项。

协议定义在 `3zy-IDC/protocol/model.go` 的 `MenuNode`；默认数据在 `3zy-IDC/internal/store/menu.go` 的 `EnsureDefaultMenu()`；客户端渲染在 `3zy-client/y-client-netbar-user/ui/renderer/app.js`。

## 1. 数据链路

```
IDC.idc_kv (menu:node:<id>)  --GetMenuTree()-->  manifest.menu_tree
        |                                             |
        +--> portal /api/bootstrap --------------------+--> 客户端 state.menuTree
                       +--> games / menu / categories / layout --> 客户端 state.items / state.layout
```

- `menu_tree`：一组 `MenuNode`，顶层节点带 `children`（`GetMenuTree()` 只装配一层子节点，正好对应本设计的一级 + 分类两级）。
- `games`：游戏详情数组，每条至少含 `id / name / category / icon / screenshots / tags / description / target / launch_args` 等。图标与截图为 `http(s)://` 绝对地址（本地代理 `http://<host>/api/assets/spider-assets/...`），浏览器可直接加载。
- `menu`、`categories`、`layout`：兼容旧版渲染路径；有 `menu_tree` 时左侧导航以 `menu_tree` 为准，`layout.sidebar` 仅作无菜单树时的回退。
- 客户端 `buildItems()` 把 `games` 与 `menu` 按 `id` 合并去重，得到统一的 `state.items`；菜单节点通过 `filter_cats` / `game_ids` 指向这些游戏。

## 2. MenuNode 字段

| 字段 | 类型 | 含义（本菜单中的用法） |
| --- | --- | --- |
| `id` | string | 节点唯一 ID。**四个一级入口使用固定 ID `home` / `recent` / `hot` / `all`，客户端据此识别内建视图语义。** |
| `type` | string | `group` / `list` / `web`。首页、最近玩过、热门游戏为 `list`；游戏大全为 `group`；本套菜单不使用 `web`。 |
| `label` | string | 显示名称，如 `首页`、`动作`。 |
| `icon` | string | 图标。可为图片 URL（`http(s)://` / `data:`，渲染为 `<img>`，加载失败回退 glyph），也可为内置 glyph 名（`home` / `history` / `fire` / `grid` / `game` / `star` / `tool` 等）。 |
| `sort_order` | int | 同级排序，升序；决定一级入口与分类的先后顺序。 |
| `enabled` | bool | 是否启用；`false` 的节点及其子树不下发、不渲染。 |
| `display` | string | 内容区展现形式：`grid` = 游戏卡片网格，`rank` = 分类排行榜。 |
| `filter_cats` | string[] | 按游戏 `category` 过滤；取值必须与 `games[].category` 完全一致。多个值取并集。 |
| `game_ids` | string[] | 显式指定游戏 ID；非空时优先于 `filter_cats`（本套菜单未使用，保留协议语义）。 |
| `children` | MenuNode[] | 子节点，仅 `group` 有意义；在游戏大全中即下方的分类菜单。 |
| `parent_id` | string | 存储层用于挂子树的字段，`children` 由 `GetMenuTree()` 装配。 |
| `target` / `display_mode` | string | `web` 节点专用，本套菜单不使用。 |

> 本设计**未新增任何协议字段**：一级入口的差异化行为完全由固定 `id` + 已有字段（`type` / `display` / `filter_cats` / `children`）表达。详见第 4、5 节。

## 3. 一级入口约定

| id | label | type | icon | display | 行为约定 | 数据来源 |
| --- | --- | --- | --- | --- | --- | --- |
| `home` | 首页 | `list` | `home` | `grid` | 展示精选游戏：按分类各取头部若干款，保证分类分布，跳过空名称的残缺数据 | `state.items` 按 `hot_score > sales > clicks` 排序后按分类抽取 |
| `recent` | 最近玩过 | `list` | `history` | `grid` | 展示本机点击历史：只取 `uiConfig.clicks` 中计数 > 0 的游戏，按次数降序，取前 N 个 | 本机 `ui-config.json` 的 `clicks`（不来自服务端） |
| `hot` | 热门游戏 | `list` | `fire` | `rank` | 展示分类排行榜：`filter_cats` 限定已有数据的分类，按热度分 > 销量 > 本地点击排序 | `games` 的 `hot_score` / `sales` + 本机 `clicks` |
| `all` | 游戏大全 | `group` | `grid` | `grid` | 分类下钻：点击后在下方 `submenuBar` 展示 `children` 分类菜单，中间网格按所选分类的 `filter_cats` 过滤 | `children`（分类节点） + `games[].category` |

`home` / `recent` 节点不带 `filter_cats` 与 `game_ids`：它们不按分类过滤，而是由客户端按 `id` 走内建视图。其它 `list` 节点仍按 `filter_cats` / `game_ids` 的正常语义渲染。

## 4. 游戏大全的分类子节点

- 每个分类是一个 `type=list`、`display=grid` 的节点，`parent_id=all`。
- `label` 即显示在下方的分类菜单项；`filter_cats` 必须是 `games[].category` 中真实存在的值，点击后中间网格只显示该分类游戏。
- 默认播种 7 个分类：`动作`、`射击`、`益智`、`休闲`、`角色`、`策略`、`体育`。
  - 前 4 个在当前爬取到的 62 条游戏中有真实数据（分别 14 / 13 / 12 / 13 条），且带有本地代理图片图标。
  - `角色`、`策略`、`体育` 为预留分类：当前爬取数据尚无对应 `category`，点开显示空状态；后续数据入库后无需改菜单即可自动展示。
- 图标既可写 glyph 名也可写图片 URL；分类菜单当前以文字 pill 呈现，`icon` 为可选字段。

## 5. JSON 示例

`menu_tree`（`bootstrap.menu_tree`，由 `EnsureDefaultMenu()` 播种）：

```json
[
  { "id": "home", "type": "list", "label": "首页", "icon": "home", "sort_order": 1, "enabled": true, "display": "grid" },
  { "id": "recent", "type": "list", "label": "最近玩过", "icon": "history", "sort_order": 2, "enabled": true, "display": "grid" },
  { "id": "hot", "type": "list", "label": "热门游戏", "icon": "fire", "sort_order": 3, "enabled": true, "display": "rank", "filter_cats": ["动作", "射击", "益智", "休闲"] },
  {
    "id": "all", "type": "group", "label": "游戏大全", "icon": "grid", "sort_order": 4, "enabled": true, "display": "grid",
    "children": [
      { "id": "all_action", "parent_id": "all", "type": "list", "label": "动作", "icon": "fire", "sort_order": 1, "enabled": true, "filter_cats": ["动作"], "display": "grid" },
      { "id": "all_shooter", "parent_id": "all", "type": "list", "label": "射击", "icon": "fire", "sort_order": 2, "enabled": true, "filter_cats": ["射击"], "display": "grid" },
      { "id": "all_puzzle", "parent_id": "all", "type": "list", "label": "益智", "icon": "star", "sort_order": 3, "enabled": true, "filter_cats": ["益智"], "display": "grid" },
      { "id": "all_casual", "parent_id": "all", "type": "list", "label": "休闲", "icon": "game", "sort_order": 4, "enabled": true, "filter_cats": ["休闲"], "display": "grid" },
      { "id": "all_role", "parent_id": "all", "type": "list", "label": "角色", "icon": "game", "sort_order": 5, "enabled": true, "filter_cats": ["角色"], "display": "grid" },
      { "id": "all_strategy", "parent_id": "all", "type": "list", "label": "策略", "icon": "tool", "sort_order": 6, "enabled": true, "filter_cats": ["策略"], "display": "grid" },
      { "id": "all_sports", "parent_id": "all", "type": "list", "label": "体育", "icon": "star", "sort_order": 7, "enabled": true, "filter_cats": ["体育"], "display": "grid" }
    ]
  }
]
```

对应的 `games` 条目（节选，图标为本地代理绝对地址）：

```json
{
  "id": "game_4a3c2acbb84f_1",
  "code": "GAME-4399...",
  "name": "拳王wing1.91",
  "category": "动作",
  "icon": "http://127.0.0.1:8787/api/assets/spider-assets/动作/game_4a3c2acbb84f_1.png",
  "screenshots": ["http://127.0.0.1:8787/api/assets/spider-assets/动作/game_4a3c2acbb84f_1-1.png"],
  "tags": ["动作", "格斗"],
  "description": "经典格斗小游戏",
  "hot_score": 98,
  "sales": 5200,
  "launch_type": "url",
  "target": "https://www.4399.com/flash/....htm"
}
```

## 6. 客户端行为约定

- 左侧一级菜单由 `state.menuTree` 的根节点按 `sort_order` 渲染（`enabledNodes()`），选中态由 `state.activeNodeID` 决定；无 `menu_tree` 时回退到 `layout.sidebar`。
- 点击一级入口：`submenuBar` 与 `gamesGrid` 同步切换到该入口对应的内容；只有 `group` 节点（游戏大全）会填充 `submenuBar`。
  - `home`：`submenuBar` 为空，网格显示精选游戏。
  - `recent`：`submenuBar` 为空，网格显示本机点击历史。
  - `hot`：`submenuBar` 为空，网格显示按分类分组的排行榜（`rank` 样式）。
  - `all`：`submenuBar` 显示「游戏大全」下的全部分类 pill（每个分类对应一个 `all` 的 `list` 子节点，`filter_cats` 与资源 `category` 一一对应，按资源数量排序），默认选中第一个分类；切换 pill 只刷新网格，左侧选中态不变。
- 点击游戏卡片打开详情会调用 `bumpClick(id)`；点击「启动游戏」时再次 `bumpClick(id)`，体现实际游玩。`clicks` 写入本机 `ui-config.json`，供「最近玩过」与排行榜排序使用。
- 排序键统一为 `hot_score > sales > 本地 clicks > 原始顺序`（`rankSort()`）。
- 图片图标一律走本地代理 URL；加载失败时 `<img>` 隐藏并回退到内置 glyph，不出现破图。
- 搜索、详情浮层、启动游戏、关于面板、窗口控制、快照 `--snapshot=`、`NET.trayUpdate` 计费上报均保持不变；界面不显示计费数据。

- 卡片网格为自适应多列（`.games-grid`，`repeat(auto-fill, minmax(160px, 1fr))`），游戏图标统一按 1:1 正方形展示（`aspect-ratio: 1 / 1` + `object-fit: cover`），同时兼容 17yoo 的 1024×1024 图标与 4399 的 72×72 图标。

## 7. 升级与兼容

- `EnsureDefaultMenu()` 只在菜单树为空时播种四个一级入口（`home` / `recent` / `hot` / `all`）。
- `EnsureMenuCategories()` 每次 3zy-IDC 启动时执行：扫描已导入资源的 `category`，为「游戏大全」（`all`）补齐缺失的分类子节点（已有节点不覆盖，保留后台编辑），因此新抓取/新导入的分类重启后会自动出现在二级菜单中。常见分类使用固定 ID（`all_action` / `all_casual` / `all_role` …），其余使用稳定的 `all_cat_<fnv32>`。
- 旧数据库中名称过时或指向不存在分类的节点（例如旧 `all_role` 的「角色」）不会自动删除，可在 IDC 后台删除或用 `DELETE /api/menu/{id}` 清理。

客户端对旧菜单树保持兼容：仍支持 `group` / `list` / `web` 三种类型与 `layout.sidebar` 回退，因此即使某台机器仍是旧数据，界面也不会报错。

## 8. 协议变更

无。`3zy-IDC/protocol/model.go` 未新增字段；`home` / `recent` / `hot` / `all` 的语义由固定 `id` 约定表达，分类过滤复用 `filter_cats`。
