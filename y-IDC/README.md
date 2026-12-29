# IDC（主程序：y-IDC）

## 定位

`y-IDC` 是 IDC 层的**唯一主程序**：一个进程承载全部总部能力：

1. **资源中心（原更新中心）**：游戏/软件/影视/网页/主题/补丁资源的中央源站，三层分发体系的第一层。
2. **授权管理（原授权服务，已并入）**：门店能否开业、机位数量、功能模块、有效期与离线宽限。
3. **经营报表（原报表服务，已并入）**：跨门店经营数据汇总、日报查询与 CSV 导出。
4. **远程运维（原运维服务，已并入）**：门店服务端健康心跳、组件状态看板与告警中心。

> 2026-12-07 变更：移除 `idc/` 目录，授权服务 / 经营报表 / 远程运维三个规划模块合并进本程序；本目录上移到仓库根作为顶层程序（与 `y-server/`、`y-client/` 平级）。

## 技术

Go + MySQL（SQLite 过渡 / 文件模式兜底）+ Node.js 前端；授权结果缓存在门店服务端进程内，不依赖 Redis；报表在 Go 里直接生成 CSV，不依赖 ES/BI。

## 目录与约定

代码全部在本目录：`go.mod`（模块 `y-IDC`）、`cmd/y-IDC/`（入口）、`internal/store/`（存储层：`store.go` 资源、`entities.go` 业务记录、`business.go` 授权/报表/运维）、`protocol/`（与门店服务端共享的协议模型）、`schema.sql`（建表脚本）、`web/`（React 管理后台）、`output/`（统一部署产物：`y-IDC.exe` + `y-IDC.json` 配置文件；整目录拷贝即可运行）。门店服务端通过 `go.mod` 的 `replace y-IDC => ../../y-IDC` 引用 `protocol/` 包。

- 配置文件：exe 同目录的 `y-IDC.json`（或 `-config <路径>`），全部设置都在 JSON 里（没有其他 CLI 参数）。`y-IDC.exe` 内嵌构建好的管理后台（`y-IDC/web/dist`，`//go:embed`），运行时磁盘上不需要 web 文件。

- 存储：`y-IDC.json` 的 `dsn`（或 `NETBAR_MYSQL_DSN`）选择生产 MySQL；为空时用 SQLite（`db`，默认 `data/idcd.db`）；`db: ""` 选择文件模式兜底（`meta.json` + `files/` + `kv.json`）。版本来自 `y-IDC/VERSION`（`GET /health` → `version`）。
- 认证：管理员 `POST /api/login` + `X-Admin-Token`；门店服务端 `POST /api/server/login`（预共享密钥）+ `X-Server-Token`。
- 管理后台一级菜单（9 个）：总览 / 游戏与菜单（含资源中心）/ 特殊资源（idc/server/layer3/diskless/client/cashier 更新包、客户机补丁、营销配置占位——见 `docs/SPECIAL-RESOURCES.md`）/ 网吧服务端 / 游戏分发 / **授权管理** / **经营报表** / **远程运维** / 系统与工具。（原 UI 主题 / OEM 配置 / 网吧营销 / 游戏资源 / 菜单列表 / 补丁管理菜单已合并或移除。）

## 资源编码接口（已实现）

- `GET /api/resources/by-code?code=` — 同一稳定可读编码下的全部版本（编码不区分大小写）。
- `POST /api/resources/bulk-import`（管理员）— 按显式编码批量登记 URL 型资源；文件型资源仍需走 `POST /api/resources`。设 `overwrite: true` 可更新已有编码；冲突行与非法行逐条上报，不中断整批。
- `GET /api/resources/code-audits?code=`（管理员）— 编码的创建/导入/更新历史（最新在前，最多 500 条，存共享 KV 表，MySQL/SQLite/文件模式均可用）。
- 上传与元数据修改会自动记录审计；启动时回填无编码的历史行；编码生成器按字符表推导字母表长度，避免索引越界。

## 授权管理（已并入，已实现）

- 数据：`LicenseRecord`（KV `lic:<serverID>`）——门店名、机位数、功能模块（billing/shop/game/diskless/ops/audit）、起止日期、离线宽限天数、机器指纹绑定与状态。
- 管理接口：`GET/POST /api/licenses`、`DELETE /api/licenses/{serverID}`（均需管理员令牌）。
- 门店校验：`POST /api/server/license/check`（X-Server-Token）→ `LicenseCheckResult`。规则：未授权/禁用/指纹不符/未到生效期一律拒绝；有效期内放行；过期后 `grace_days` 内放行并提示续费；超过宽限期拒绝。
- 门店侧：portal-ui 启动时与每 30 分钟校验一次，结果缓存在 `Reporter.License()`；`GET /api/license` 对外暴露。

## 经营报表（已并入，已实现）

- 数据：`StoreDailyStats`（KV `stats:<serverID>:<date>`）——上机数/营收、商城/充值营收、新增/活跃会员、上机时长、机位数；门店上报按日期幂等覆盖。
- 门店上报链路：cashierd 暴露 `GET /api/stats/daily?date=`；portal-ui 每 6 小时汇总并通过 `POST /api/server/stats` 上报（无数据的日子不上报）。
- 总部接口：`GET /api/reports/stats?server_id&from&to`、`GET /api/reports/summary?from&to`（跨店汇总）、`GET /api/reports/export.csv`（带 BOM，Excel 直接打开中文不乱码）。

## 远程运维（已并入，已实现）

- 数据：`OpsHeartbeat`（KV `ops:<serverID>`）——CPU/内存/磁盘/网络指标 + 组件健康（up/degraded/down）。
- 门店上报链路：portal-ui 每分钟把模块到中心的连接状态归一化后 POST 到 `/api/server/heartbeat`。
- 客户机上报：portal-ui 把机器列表（机器 id、IP、客户端版本、状态、最后心跳）上报到 `POST /api/server/machines`（`ServerReport`，`X-Server-Token`）；`ReplaceMachines` 覆写 `mach:<serverID>:<machineID>` 并更新服务端记录的 `last_sync` / `machine_n`。总部接口：`GET /api/servers` 与 `GET /api/servers/{id}`（`ServerDetail` 含 `machines`）；管理后台「网吧服务端 → 查看客户机」展示客户端版本。完整链路见 `docs/REPORTING.md`。
- 总部接口：`GET /api/ops/status`（看板：服务端 + 健康状态 + 最新心跳 + 授权摘要）、`GET /api/ops/alerts`（告警）。
- 告警规则：服务端超过 15 分钟无心跳（严重）、组件 down（严重）、磁盘剩余 <20GB（警告）、授权 7 天内到期（警告）、授权已过期（严重）。
- 约定：只管理服务端与基础设施，绝不远程操控顾客机；配置下发的灰度/回滚、通知渠道与审计留痕是后续待办。

## 游戏三层更新 P2P 中继（已实现）

IDC 作为门店节点间 P2P 传输的**中继 server**：门店 `resource-layer3d` 只与 IDC 通信即可互传游戏整包分块，不要求门店之间直连。

- `POST /api/server/relay/announce`（`X-Server-Token`）：门店节点上报 `server_id`、可达地址 `addr` 与已缓存整包 `packages: ["<gameID>@<hash>"]`（内存目录，重复上报覆盖）。
- `GET /api/server/relay/peers?exclude=<server_id>&game=<id|id@hash>`：查询持有整包的其他节点。
- `GET /api/server/relay/piece/{gameID}/{idx}?chunk=N&hash=<hash>&exclude=<server_id>`：IDC 挑选持有该整包的节点（最多尝试 3 个）并代理其 `/api/piece` 分块，响应头 `X-Relay-Node` 标记实际来源；无候选返回 `503`，全部失败返回 `502`。
- `GET /api/server/relay/status`：返回节点目录、`relayed_total`、`by_node` 计数与 `last_relay_at`。
- 配合既有接口：`POST /api/resources` 上传游戏整包（桌面游戏 `launch_type=file`，可带 `platform=windows|linux|mac`；管理端「资源中心 → 游戏与菜单 → ＋ 上传游戏 / 资源」可选启动方式与所属平台）、`GET /api/game-packages/config` 下发 manifest（含 `platform`）、`GET /api/files/{id}` 支持 Range、`POST /api/server/game-progress` 接收进度（含 `platform`）。
- 完整流程、图示与 e2e 见 [docs/THREE-LAYER-P2P.md](../docs/THREE-LAYER-P2P.md)；单元测试见 `cmd/y-IDC/relay_test.go`。

## 端到端验证（2026-12-07）

- 授权：签发 → 服务端登录 → 校验通过；过期 + 7 天宽限 → 放行并提示；过期无宽限 → 拒绝；未授权门店 → 拒绝。
- 运维：真实 portal-ui 心跳到达 IDC，组件健康 cashierd/clientmgrd/resource-layer3d=up；停掉一个模块会触发 `component_down` 告警。
- 报表：日报 → 汇总（35 单 / 860.5 元 / 96.5 小时 / 4.02% 上座率）→ CSV 导出（带 BOM，中文正常）。

## 游戏资源爬虫（idcspider）

爬虫已是 `tools/` 下的独立模块：`tools/idcspider/`（原 `IDC/cmd/idcspider`）。它把 4399 与 17yoo 抓取到仓库根 `tools/spider/`，再分别导入 y-IDC。

```bash
# 在仓库根执行；字段与参数见 docs/GAME-RESOURCE-FORMAT.md
./scripts/spider.sh              # 抓取 + 导入（sync）
./scripts/spider.sh crawl -source 4399,17yoo -pages 1 -limit 15
./scripts/spider.sh import -idc http://127.0.0.1:21000
```

- 抓取只写 `tools/spider/<source>/games.json` + `assets/`，不会调用 y-IDC。导入（`-import`）读取 `games.json`，把素材硬链接/复制到 `y-IDC/output/spider-assets/<source>/` 并 POST 到 `/api/resources`（按 `code` upsert）。
- 抓取礼节：页面与素材共用一个 HTTP 客户端/超时，请求间统一 `-sleep` 间隔，失败重试一次；列表页通过 `golang.org/x/text` 做 GBK 解码。

### 菜单树存储设计（三种一级菜单）

一级菜单可以是「分组 → 子菜单 → 游戏列表」「直接游戏列表」或「网页」；全部复用菜单树存储，新增种类无需改表结构：

| 层级 | 存储 | 关键字段 |
| --- | --- | --- |
| 每节点一行 | `idc_kv` 表，key = `menu:node:{id}`，value = `MenuNode` JSON | `id` / `parent_id` / `type` / `label` / `icon` / `sort_order` / `enabled` |
| 一级分组 | `type=group`，`parent_id` 为空 | 子节点经 `parent_id` 指向它；`Children` 为下发到客户端的子菜单 |
| 子菜单列表 | `type=list`，`parent_id=<一级 ID>` | `filter_cats`（按资源分类过滤）/ `game_ids`（显式资源 ID，优先） |
| 一级列表 | `type=list`，`parent_id` 为空 | 同上，直接展示游戏宫格，无子菜单 |
| 一级网页 | `type=web`，`parent_id` 为空 | `target`（URL）/ `display_mode`（`browser` 开系统浏览器 / `iframe` 内嵌内容区） |

- 接口：`GET /api/menu`（返回 `tree` + 扁平 `nodes`）、`POST /api/menu`（插入/更新节点，需管理员令牌）、`DELETE /api/menu/{id}`（级联删除子树）。
- 下发链路：`GET /api/manifest` 携带 `menu_tree` → portal-ui 缓存并合并进 `bootstrap.menu_tree` → c-guardian 原样透传 → 客户端按类型渲染。
- IDC 管理后台「菜单列表」页对三种类型都提供图形化增删改查；首次启动播种演示菜单（每类一个），不覆盖已有数据。
