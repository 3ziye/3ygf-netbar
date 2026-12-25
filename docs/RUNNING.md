# 端到端运行指南（IDC → 门店服务端 → 客户端）

已打通纵向链路：IDC（Go 后端 + MySQL / Node.js 前端）资源上传与管理 → 门店服务端程序 + 门户中心聚合 → 顾客机游戏菜单 / 常用软件菜单 / 皮肤 / 多语言 / OEM。若本机没有 MySQL，可全程使用 SQLite 运行。

## 0. 一键启动（首次完整运行推荐）

```bash
bash scripts/start.sh            # 启动 IDC + 门户中心与各业务模块 + 守护服务 + 界面
bash scripts/stop.sh             # 停止全部进程
bash scripts/e2e.sh              # 启动全部程序并运行端到端检查
bash scripts/snapshot.sh         # 截取界面 PNG（验证渲染）
bash scripts/package.sh          # 打包各端产物到 dist/（绿色目录 + 签名安装包 + 更新包 zip，见 docs/PACKAGING.md）
```

脚本日志统一写入 `/tmp/netbar/`（可用 `NETBAR_LOG` 环境变量覆盖）。各程序的源码与编译产物都在各自模块目录中，脚本按目录启动。

## 1. 编译后端

每个程序有独立的 `go.mod`，代码位于对应模块目录。推荐将二进制编译到各自模块的 `bin/` 目录（`scripts/start.sh` 使用此约定）：

```bash
go work sync
(cd 3zy-IDC && go build -o bin/3zy-IDC.exe ./cmd/idcd)
for spec in "portal|portal" "y-server-cashier|y-server-cashier" "y-server-clientmgr|y-server-clientmgr" "y-server-plugin|y-server-plugin"; do
  dir="${spec%%|*}"; cmd="${spec##*|}"
  (cd "3zy-server/$dir" && go build -o "bin/$dir.exe" "./cmd/$cmd")
done
(cd 3zy-server/y-server-resource-layer3 && go build -o bin/y-server-resource-layer3.exe ./cmd/layer3d)
(cd 3zy-server/y-server-diskless && go build -o bin/y-server-diskless.exe ./cmd/disklessd)
for spec in "guardian|guardian" "patcher|patcher"; do
  dir="${spec%%|*}"; cmd="${spec##*|}"
  (cd "3zy-client/y-client-netbar-user/$dir" && go build -o "bin/$dir.exe" "./cmd/$cmd")
done
# 顾客机、看板和收银端界面均使用 Wails（发布打包流程见 docs/PACKAGING.md）
(cd 3zy-client/y-client-cashier && go build -o bin/y-client-cashier.exe ./cmd/y-client-cashier)
```

发布目录由 `bash scripts/package.sh` 生成到 `dist/`（见 `docs/PACKAGING.md`）：`idc/`、`server/`、`layer3/`、`diskless/`、`client/`、`cashier/` 每个大目录都是可直接拷贝运行的绿色版，包含程序、同目录 JSON 配置与桌面便携版（`y-client-netbar-user-ui.exe`、`portal-ui.exe`、`y-client-cashier-ui.exe`）。服务端看板源自 `3zy-server/portal-ui`；`3zy-IDC.exe` 内嵌 `3zy-IDC/web/dist`，`y-client-cashier.exe` 内嵌收银台网页。版本号来源为各模块根目录 `VERSION` 与 Wails `wails.yaml`；Go 程序编译内嵌 `VERSION` 并由 `tools/winres` 写入 Windows 版本资源（右键 → 属性 → 详细信息）。

**所有监听地址 / 端口 / 密钥都写在 JSON 配置中，不使用命令行参数。** 启动时依次读取 `-config <路径>` → 程序同目录 `<程序>.json` → 当前目录 `./<程序>.json`；未知键会报错，相对路径按工作目录解析。仅保留 `-config`（Go 服务）与 `guardian -service install|start|stop|uninstall`。版本由 `bash scripts/version.sh [list | set <工程|all> <x.y.z>]` 统一查看/修改并同步 Wails `wails.yaml`；`GET /health` 返回 `version`。

## 2. 编译 IDC 管理后台（Node.js + Vite + React）

```bash
cd 3zy-IDC/web
npm install --registry=https://registry.npmmirror.com
npm run build          # 输出到 web/dist/，编译 3zy-IDC 时通过 //go:embed 内嵌
```

开发时也可运行 `npm run dev`（Vite 监听 5173，`/api` 已代理到 19000）。

## 3. 启动 IDC（端口 19000）

部署时拷贝 `dist/idc/`（或含 `3zy-IDC.exe` + `idcd.json` 的模块目录）到 IDC 机器，修改 `idcd.json` 后双击或脚本启动。

配置为 `3zy-IDC/idcd.json`（内置默认值）：`addr`（:19000）、`data`（data）、`db`（data/idcd.db）、`dsn`（"" = SQLite；MySQL 示例 `root:pass@tcp(127.0.0.1:3306)/netbar?charset=utf8mb4&parseTime=true`）、`admin-user`/`admin-pass`（admin / admin123，环境变量 `NETBAR_ADMIN_USER`/`NETBAR_ADMIN_PASS` 可覆盖）、`server-secrets`（`portal-01:netbar-secret,layer3-01:netbar-secret`）、`demo`、`wechat-appid`/`wechat-secret`、`mobile-demo`。启动：

```bash
cd 3zy-IDC && ./bin/3zy-IDC.exe                 # 读取 ./idcd.json
./bin/3zy-IDC.exe -config /path/to/idcd.json    # 或显式指定文件
```

建表脚本为 `schema.sql`，`3zy-IDC` 启动时也会自动建表。编译 3zy-IDC 前先构建管理后台，运行时直接由内嵌的 `web/dist` 提供服务。打开 `http://127.0.0.1:19000/` 进入 IDC 管理后台。v0.2.0 按运营动线组织为**五大一级菜单**，明细模块保留在分组中，不重复建设：

| 一级菜单 | 功能 |
| --- | --- |
| 资源中心 | 游戏菜单与游戏资源上传同步（内嵌「游戏与菜单」「特殊资源」两个页签）；`POST /api/sync` 一键同步到在线门店 |
| 客户机 | 跨门店客户机列表、在线状态、IP / 客户端版本 / 心跳汇总（来自 portal 上报） |
| 收银 | 门店收银汇总（`y-server-cashier` 日报，含上机流水、充值流水、会员与 CSV 导出） |
| 无盘 | 无盘系统汇总（`y-server-diskless`、更新包与游戏分发进度） |
| 营销 | 通过补丁（`y-server-plugin`）汇总补丁与网吧客户端广告位投放状态 |

除五大一级菜单外，侧边栏还保留：总览（含五大模块入口与浅色/深色切换）、资源中心 · 明细（游戏与菜单、特殊资源）、门店与分发（网吧服务端、游戏分发）、运营与授权（授权管理、运营报表、远程运维）、系统与工具。补丁管理、网吧营销与 OEM 配置统一在「特殊资源」中管理。

接口：

- `GET /health`（返回 `store: mysql|sqlite|file`）、`GET /api/manifest`
- `POST /api/login` 管理员登录（返回令牌；管理接口需 `X-Admin-Token`）
- `GET/PUT/POST /api/config/{name}`：区域配置单例读写，`name ∈ {layout,oem,marketing,menu,i18n}`；`GET /api/config` 列出已配置项
- `POST /api/resources`（multipart：`code`、`kind`、`name`、`version`、`lang`、`category`、`target`、`launch_type`、`launch_args`、`description`、`icon`、`developer`、`hot`、文件）
- `GET /api/resources?kind=`、`PATCH /api/resources/{id}`（改编码/元数据而不重传文件）、`DELETE /api/resources/{id}`、`GET /api/files/{id}`（支持 Range/206）
- `GET /api/patches` / `POST /api/patches` / `DELETE /api/patches/{id}` / `GET /api/patches/config`：补丁库与客户端配置（仍由 `patcher` 消费）
- `GET /api/packages` / `POST /api/packages`（管理员，multipart：`id`、`name`、`target`∈{idc,server,layer3,diskless,client,cashier}、`version`、`description`、`enabled`、`code`、`file`）/ `DELETE /api/packages/{id}`：特殊资源更新包，启用的包会以 `packages` 出现在 manifest 中
- `POST /api/server/updates`（X-Server-Token）/ `GET /api/server-updates`（管理员）：门店上报 / 管理员查看各目标端已安装版本
- `POST /api/server/login` / `POST /api/server/machines` / `GET /api/servers`：服务端登录、客户机上报、服务端列表
- `GET/POST /api/menu`、`DELETE /api/menu/{id}`（管理员）：客户端菜单树节点（通过 `parent_id` 挂载二级菜单）
- `POST /api/sync`（管理员）：「同步到客户端」——向最近 60 秒活跃的所有门店推送签名通道 `sync` 消息；各 `portal` 立即重新拉取 manifest（不再等 30 秒定时器），返回 `{downloaded, resources}` → `{ok, online, synced, results[{server_id, ok, data, error}]}`
- `GET /api/game-packages/config` / `POST /api/server/game-progress` / `GET /api/server/game-progress`：layer3 游戏包清单与分发进度

`kind` 支持：`game`（网咖游戏）、`app`（常用软件）、`movie`（影视资源）、`skin`、`i18n`（`lang=zh-CN`）、`oem`、`theme`、`layout`（界面布局配置）、`patch`（补丁 zip）、`package`（由 `portal` 安装的特殊资源更新包）、`config`（管理后台区域配置单例）。

基于资源编码的操作（见 `3zy-IDC/README.md`）：`GET /api/resources/by-code?code=` 列出同编码全部版本；`POST /api/resources/bulk-import`（管理员）按显式编码批量登记 URL 条目（`overwrite: true` 更新已有条目）；`GET /api/resources/code-audits?code=`（管理员）返回编码变更历史。上传与 PATCH 修改自动记录审计。

### 资源编码

每个资源、补丁与区域配置都带稳定的可读 `code`，用于跨模块通信与排障；内部 `id` 仍用于文件/版本定位。

- 格式：`<前缀>-<8 位可读字符>`，固定前缀：`GAME`、`APP`、`MOV`、`WEB`、`SKIN`、`I18N`、`OEM`、`THEME`、`LAYOUT`、`PATCH`、`PKG`、`CFG`。
- URL/网页条目固定使用 `WEB-...`；区域配置固定为 `CFG-LAYOUT / CFG-OEM / CFG-MARKETING / CFG-MENU / CFG-I18N`。
- 未填编码时自动生成；同一资源的不同版本共享一个编码。启动时 `3zy-IDC` 会自动补齐空编码。
- 上传时可自定义编码，`PATCH /api/resources/{id}` 也可修改（冲突时给出明确错误）。
- 编码贯穿全链路：IDC manifest → `portal` bootstrap → `guardian` / 界面卡片、`y-server-resource-layer3` 更新进度、`patcher` 应用记录、IDC 分发页面。

### 区域配置与界面布局（五大区域 + 全局配色）

配置有两种存储方式：**区域配置** `/api/config/{name}`（单例，推荐；管理模块保存后立即生效）与**游戏/软件资源** `/api/resources`。portal 每 30 秒同步一次（也可 `curl -X POST http://127.0.0.1:19001/api/sync` 强制同步，或从 IDC 点击「同步到客户端」执行 `curl -X POST -H "X-Admin-Token: …" http://127.0.0.1:19000/api/sync`）；优先使用配置单例，同时也支持 `kind=layout/oem/i18n` 资源。注意：`portal` 用 35 秒超时的 HTTP 客户端轮询 IDC 签名通道（长轮询保持 25 秒），推送约 1 秒内可达。

布局 JSON（`layout` 配置）结构：

- **全局配色 `theme`**：`primary`、`accent`、`background`、`surface`、`header`、`sidebar`、`text`、`sub_text`、`border`、`hot`，均为 `#RRGGBB`，作用于五大区域。
- **顶部菜单 / 用户区 `header`**：`logo`、`welcome`、`login`、`register`、`user_label`。
- **侧边栏 `sidebar[]`**：每项含 `label` + `category`（关联游戏分类）+ `icon`（fire/globe/tool/game）。
- **搜索与推荐 `search`**：`placeholder`、`button`、`keywords[]`。
- **内容区分类 `categories[]`** + 排序 `sorts[]` + 游戏网格。
- **底部广告 `footer`** + **多广告位 `ads[]`**（`position`=footer/banner/popup、`enabled`、`start_at`/`end_at` 时间窗、`sort_order`、`image`）。

用 curl 直接写入区域配置：

```bash
curl -X PUT -H "Content-Type: application/json" \
  --data-binary @layout.json http://127.0.0.1:19000/api/config/layout
```

未配置时客户端使用内置默认布局；默认配置与主题预设见 `3zy-IDC/web/src/presets.js`，预览渲染逻辑在 `ThemePreview.jsx`。

**游戏与常用软件均由 IDC 下发**：条目既可以是上传的资源包（从本地安装目录启动），也可以是纯 URL 网页（`launch_type=url`，用默认浏览器打开）。上传时带 `category`（网咖游戏 / 常用软件 / 办公等分组），客户端按 `category` 自动生成页签。

```bash
# 上传游戏包（可自定义 code；不填则自动生成）
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=game" -F "code=GAME-LOL01" -F "name=英雄联盟" -F "version=1.0.0" -F "category=网吧游戏" -F "file=@game.zip"

# 上传影视资源
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=movie" -F "name=热门电影" -F "version=1.0.0" -F "category=影视" -F "file=@movie.zip"

# 上传常用软件包
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=app" -F "name=微信" -F "version=3.9.0" -F "category=常用软件" -F "file=@wechat.zip"

# 登记纯 URL 网页条目（无需文件）
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=game" -F "name=网吧活动页" -F "version=1.0" -F "category=网吧游戏" \
  -F "target=https://www.example.com/netbar" -F "launch_type=url"
```

**游戏详情与启动参数**（文件类）：上传时带 `launch_args`（空格分隔；守护服务用 `strings.Fields` 拆分后传给 `exec.Command`）、`description`、`icon`、`developer`、`hot`。已上传资源可用 PATCH 更新而不重传文件：

```bash
curl -X POST http://127.0.0.1:19000/api/resources \
  -F "kind=game" -F "name=英雄联盟" -F "version=1.0" -F "category=网吧游戏" \
  -F "launch_args=-windowed -noborder" -F "developer=拳头游戏" -F "hot=1" -F "file=@lol.zip"

curl -X PATCH -H "Content-Type: application/json" \
  -d '{"launch_args":"-fullscreen","description":"5v5 竞技"}' \
  http://127.0.0.1:19000/api/resources/game_xxxx_1.0
```

链路：`IDC Resource.launch_args → portal MenuEntry → guardian MenuEntry → exec.Command(exe, args...)`；`description/icon/developer/hot` 随菜单下发，供客户端展示详情与热门角标。

## 4. 启动门店服务端程序

部署时可将发布包 `dist/server/`、`dist/layer3/`、`dist/diskless/` 拷贝到对应服务器，修改各自 `*.json`（端口、IDC 地址、server-id/secret 等），按以下顺序启动。使用源码目录的等价命令：

```bash
cd 3zy-server/y-server-cashier          && ./bin/cashierd.exe             # 9101，读 cashierd.json (addr, db, dsn, portal)
cd ../y-server-clientmgr                && ./bin/y-server-clientmgr.exe   # 9103，读 clientmgrd.json
cd ../y-server-plugin                   && ./bin/y-server-plugin.exe      # 9106，读 plugin.json (addr, portal, ad_slots)
cd ../y-server-resource-layer3          && ./bin/y-server-resource-layer3.exe      # 19220，读 layer3d.json (idc, server-id, secret, peers, chunk, poll, data, db)
cd ../y-server-diskless                 && ./bin/y-server-diskless.exe    # 9105，读 disklessd.json (portal, data, chunk, strict-auth)
cd ../portal                            && ./bin/portal.exe      # 19001，读 portald.json (idc, server-id, server-secret, cashier-secret, updates-dir, cashier, clientmgr, diskless, layer3, ...)
cd ../portal-ui                         && go run -tags wails .    # Wails 服务端看板：读 portal-ui.json
```

随仓库提供的 `portald.json` 使用 `server-id` `portal-01`（与 `idcd.json` 的 `server-secrets` 匹配）；e2e 测试会自行写入 `data/e2e-*.json` 并通过 `-config` 指定。多门店/多节点时，用各自的 JSON 启动额外的 `y-server-resource-layer3`（`server-id`、`addr`、`data`、`db`、`peers: ["http://其它节点:19220"]`）；节点优先从 P2P 对等节点拉取分块，失败时回退 IDC。

**门户中心四块业务汇总**：`portal` 提供 `GET /api/overview`，并发汇总 `y-server-cashier`（收银日报与在线会话）、`y-server-clientmgr`（客户机在线/离线数）、`y-server-diskless`（镜像与无盘会话数）、`y-server-resource-layer3`（分发进度与节点）四块核心数据；补丁服务 `y-server-plugin` 独立，不参与该汇总，由 IDC「营销」模块按补丁与广告位消费。`portald.json` 中的 `diskless`、`layer3` 分别默认指向 `http://127.0.0.1:9105` 与 `http://127.0.0.1:19220`。

**特殊资源自动更新**：`portal` 按 IDC manifest 将更新包安装到 `updates/<target>/<version>/`（目标：`idc` / `server` / `layer3` / `diskless` / `client` / `cashier`；默认在 `cache` 同级的 `updates` 目录，可用 `portald.json` 的 `updates-dir` 覆盖），仅允许版本递增，上报已安装版本并在 `/health` 中展示 `version` + `updates`。详见 `docs/SPECIAL-RESOURCES.md`。

**服务端看板 `portal-ui`（可选）**：在 `3zy-server/portal-ui/` 执行 `npm install` 后 `npm start`。它以门户中心为枢纽展示连接拓扑（IDC、无盘、收银台、游戏更新、客户端全部连向门户中心；节点独立配色与状态灯、渐变链路与流动光点；客户端 ≤3 台全部显示，>3 台显示前两台 + `…` + 最后一台，屏幕中间为机器名且过长省略）、客户机列表、游戏分发进度、服务状态、客户机分组与「业务汇总」四块核心指标。拓扑节点无抖动，门户中心保留扫描刷新。数据源为 `portal /api/connections` 与 `/api/overview`，每 2 秒刷新；右上角可切换浅色（默认）/护眼/深色主题并本地持久化；`--snapshot x.png` 截图校验、`--debug` 打开 DevTools；托盘可查看整体状态。最终打包对象即 `portal-ui`。

所有服务端程序与 IDC 默认使用 **SQLite**（JSON 配置的 `db` 指定路径；首次启动自动建表并保留数据）；配置 `dsn`（或 IDC 的 `NETBAR_MYSQL_DSN`）即可切到 **MySQL**（生产模式）。新增字段时会自动执行 `ALTER TABLE ADD COLUMN`，无需重建数据库。

`portal` 作为业务编排枢纽：
- 上机 → 向 `y-server-cashier` 查询会员余额（会员用余额开台，非会员用默认余额）→ 创建 `y-server-cashier` 会话；
- 下机 → 与 `y-server-cashier` 结算 → 按实际消费扣减会员余额；
- 心跳类请求 → `y-server-clientmgr`（机位自动上线）；
- 机器上报（`POST /api/agent/machine`，由 `guardian` 启动时及每 30 秒携带 `machine_id` + `version` 发送）→ 附来源 IP 与客户端版本转发 `y-server-clientmgr` 心跳 → `portal` 登录后立即及每 `report-interval`（默认 30 秒）向 IDC `/api/server/machines` 上报机器列表（含 `version`）；详见 `docs/REPORTING.md`；
- 计费提醒（余额 < 5 元或剩余时长 < 5 分钟）→ 转为 `billing_alert` 指令下发到机位；

## 4.1 收银台控制台（`y-client-cashier`，:19300）

前台程序位于 `3zy-client/y-client-cashier/`，由 `scripts/start.sh` / `scripts/e2e.sh` 启动：

```bash
cd 3zy-client/y-client-cashier
./bin/y-client-cashier.exe    # 读 y-client-cashier.json (addr, cashierd)
# cashierd 默认 http://127.0.0.1:9101，须先启动 y-server-cashier（其 cashierd.json 的 portal 指向门户中心，默认 http://127.0.0.1:19001）
```

打开 `http://127.0.0.1:19300/` 进入收银台（身份核验 → 发卡 → 充值 → 上机/下机 → 换机 → 呼叫网管收件箱 → 单机计费查询 → 远程锁/解锁 → 状态）。它**只连接服务端收银台 `cashierd`（y-server-cashier），不直连 portal 也不直连业务数据库**；呼叫事件与远程指令经 cashierd 转发 portal 取得，本机 SQLite 仅保存收银操作日志，身份证号留在服务端（`y-server-cashier` 存储前脱敏）。

与客户端界面对应的柜台能力：`GET /api/calls` 列出顾客呼叫网管事件（经 cashierd 代理 portal 的 `call` 事件，最新 50 条）；`POST /api/remote-command` 为机位入队 `lock`/`unlock`（经 cashierd 代理 portal 指令队列 → guardian 执行，与客户端空闲锁同一链路）；`GET /api/billing?machine_id=` 代理实时计费会话（余额 / 剩余秒数 / 账号）。

计费费率规则可直接配置：

```bash
curl -X POST http://127.0.0.1:9101/api/pricing-rules -H 'Content-Type: application/json' \
  -d '{"id":"vip","name":"会员价","scope":"member","match":"vip","hourly_price":2,"daily_cap":100,"priority":9}'
# scope：time（match "HH:MM-HH:MM"，支持跨零点）、member（会员等级）、room（如包间）
```

选定费率在上机（及换机）时锁定进会话；下机与换机使用事务并在 MySQL 下行锁。会员充值调用 `y-server-cashier /api/session/renew`，每次充值仅延长一次在线会话。

## 5. 授权 / 运营报表 / 远程运维（IDC 内置）

IDC 只有 `3zy-IDC` 一个主程序，授权服务 / 运营报表 / 远程运维内置其中（程序位于仓库根目录 `3zy-IDC/`）。

**授权管理**：在管理后台「授权管理」或 curl 签发门店授权，`portal` 自动校验：

```bash
TOKEN=$(curl -s -H 'Content-Type: application/json' -d '{"username":"admin","password":"admin123"}' \
  http://127.0.0.1:19000/api/login | python -c "import json,sys;print(json.load(sys.stdin)['token'])")
# 签发：server_id 对应 portal 的 -server-id
curl -s -H "X-Admin-Token: $TOKEN" -H 'Content-Type: application/json' \
  -d '{"server_id":"server-01","store_name":"云海网咖","seats":100,"modules":["billing","clientmgr","layer3"],"valid_until":"2027-12-31","grace_days":7}' \
  http://127.0.0.1:19000/api/licenses
# portal 启动时及每 30 分钟校验；本地查看校验结果：
curl -s http://127.0.0.1:19001/api/license
```

规则：无授权、已禁用、指纹不匹配或未生效时拒绝；过期后在 `grace_days` 内允许访问并提示续费；超出宽限期拒绝。

**运营报表**：`y-server-cashier` 提供 `GET /api/stats/daily?date=YYYY-MM-DD`；`portal` 每 6 小时聚合上报 `POST /api/server/stats`（整天无数据不上报；同一天幂等覆盖）。总部查询与导出：

```bash
curl -s -H "X-Admin-Token: $TOKEN" "http://127.0.0.1:19000/api/reports/summary?from=2026-12-01&to=2026-12-07"
curl -s -H "X-Admin-Token: $TOKEN" "http://127.0.0.1:19000/api/reports/export.csv?from=2026-12-01&to=2026-12-07" -o report.csv
```

**远程运维**：`portal` 每分钟上报运维心跳（组件健康来自模块连接中心；探测地址可用 `NETBAR_<module>_URL` 环境变量覆盖）；超过 15 分钟无心跳视为离线。看板与告警：

```bash
curl -s -H "X-Admin-Token: $TOKEN" http://127.0.0.1:19000/api/ops/status   # 服务端健康 + 授权汇总
curl -s -H "X-Admin-Token: $TOKEN" http://127.0.0.1:19000/api/ops/alerts   # 告警：离线 / 组件异常 / 磁盘不足 / 授权到期
```

授权管理 / 运营报表 / 远程运维三个后台标签页均已实现（列表、表单、汇总卡片、15 秒自动刷新）。

**从 SQLite 切换到 MySQL（生产切换）**：

```bash
# 1. 用目标 DSN 启动各程序一次，在 MySQL 中自动建表（每个模块一个库）

# 2. 用迁移工具迁移 SQLite 数据
cd common/go
go run ./cmd/dbmigrate -from ../y-server-cashier/data/cashierd.db \
  -dsn "root:pass@tcp(127.0.0.1:3306)/netbar_billing?charset=utf8mb4&parseTime=true"
# 可选：-tables 限制表、-truncate 先清空目标表、-dry-run 只统计不写入

# 3. 生产环境在各程序 JSON 配置中设置 "dsn"
```

迁移前务必备份目标 MySQL 库，迁移后人工核对行数与关键字段（会员余额、订单金额）。

`portal` 启动时并行连接各模块（2 秒超时）；单个模块不可用仅标记 `offline`，不影响 bootstrap。无盘程序 `y-server-diskless`（Go 版 `3zy-server/y-server-diskless`，独立部署在无盘服务器）监听 `:9105`，挂载会话前反向调用 `portal POST /api/diskless/auth?machine_id=A01` 校验机位授权；各端点地址均可用 `NETBAR_<module>_URL`（如 `NETBAR_DISKLESSD_URL=http://<无盘机>:9105`）覆盖以支持多机部署。

验证命令：

```bash
curl http://127.0.0.1:19001/api/modules
curl http://127.0.0.1:19001/api/overview           # 四块核心业务汇总
curl "http://127.0.0.1:19001/api/bootstrap?lang=zh-CN"   # modules 字段含各模块聚合数据
curl -X POST "http://127.0.0.1:19001/api/diskless/auth?machine_id=A01"
curl http://127.0.0.1:19001/api/agent/events      # 客户机上报的事件
curl "http://127.0.0.1:19001/api/agent/commands?machine_id=A01"
curl http://127.0.0.1:9103/api/machines           # clientmgr 客户机列表（含客户端版本）
curl http://127.0.0.1:9106/api/marketing/overview # y-server-plugin 广告位与营销汇总
curl http://127.0.0.1:19000/api/servers/server-01 # IDC 服务端详情（含客户机与版本）
```

连接状态总览：浏览器打开 `http://127.0.0.1:19001/status`。页面用 SVG 绘制 IDC → portal → 各模块、无盘、顾客机守护的入站连接，顶部显示在线/离线计数与累计请求/失败数，表格列出每条连接的地址、探测端点、延迟、最近成功时间与错误；不可达连接标红而非隐藏，每 5 秒刷新。接口 `GET /api/connections` 返回同源数据供脚本测试。

## 6. 启动顾客机客户端

打包后的顾客机端在 `dist/client/` 中为平铺结构：`y-client-netbar-user-guardian.exe`、`y-client-netbar-user-patcher.exe`、`y-client-netbar-user-ui.exe`（Wails 单文件便携版）与三份 JSON 配置（`y-client-netbar-user-guardian.json`、`y-client-netbar-user-patcher.json`、`y-client-netbar-user-ui.json`）；`dist/installers/client/` 另附签名 NSIS 安装包（见 `docs/PACKAGING.md`）。源码位于 `3zy-client/y-client-netbar-user/`。

**配置仅用 JSON：优先级 `-config <路径>` > 程序同目录 `<程序>.json` > `./<程序>.json` > 程序默认值**（未知键报错）。无配置文件时使用全部默认值。整个目录可拷贝到顾客机双击运行。

```bash
cd 3zy-client/y-client-netbar-user/guardian && ./bin/y-client-netbar-user-guardian.exe    # 守护服务，按 y-client-netbar-user-guardian.json 启动
cd ../ui && go run -tags wails .                         # Wails 开发界面（见该目录 README）
cd ../patcher && ./bin/y-client-netbar-user-patcher.exe    # 补丁通道（可选），按 y-client-netbar-user-patcher.json 启动
```

**防篡改部署（生产推荐）**：guardian 内置 Windows 服务模式与看门狗。在每台顾客机以管理员命令提示符执行一次：

```bat
y-client-netbar-user-guardian.exe -service install   :: 注册自动启动系统服务 "NetBar Guardian"，失败自动重启（5s/5s/30s）
y-client-netbar-user-guardian.exe -service start     :: 启动服务（同目录 UI / 补丁通道由看门狗自动拉起；默认 UI 目标为 y-client-netbar-user-guardian.exe 同目录的 y-client-netbar-user-ui.exe，工作目录为 exe 所在目录；若界面在其他位置，请修改 y-client-netbar-user-guardian.json 的 watch-ui / watch-ui-dir）
```

以服务运行后：守护服务以 SYSTEM 权限运行（普通用户无法结束）；看护界面（被结束后在当前登录用户桌面重新拉起，登录后自动出现）与 `y-client-netbar-user-patcher.exe`（被结束后自动重启，日志 `logs/patcher.log`）；守护服务自身异常退出由系统重启；10 分钟内重启任一目标超过 5 次触发立即锁机。服务模式日志：`logs/y-client-netbar-user-guardian-service.log`；看门狗状态：`GET :19100/api/watchdog`（需令牌）。卸载：`-service stop && -service uninstall`。前台运行（调试用）同样启用看门狗。

修改机器编号、游戏根目录等只需编辑对应 JSON，例如：

```json
{ "machine-id": "B07", "games-root": "D:\\Games", "portal": "http://10.0.0.10:19001" }
```

- `y-client-netbar-user-guardian.json`：`addr`/`portal`/`machine-id`/`token-file`/`data`（状态持久化）/`games-root`（游戏安装根目录）/`apps-root`/`watchdog`（看门狗开关，默认开启）/`watch-interval`/`watch-max-restarts`/`watch-window`/`watch-ui`/`watch-ui-dir`/`watch-patcher`。
- `y-client-netbar-user-ui.json`：`base`（守护服务地址）/`token-file`（须与 guardian 一致）/`log-file`，对应 Wails 顾客机界面 `3zy-client/y-client-netbar-user/ui/`。
- `y-client-netbar-user-patcher.json`：`peer-addr`/`portal`/`peers`（同子网 P2P 节点）/`poll`/`data`/`db`/`dsn`/`node-id`。

Wails 界面只连接本机守护服务，Go 壳读取同一令牌文件并发送 `X-NetBar-Token` 请求头，处理登录、bootstrap 拉取、心跳、菜单启动（游戏 / 常用软件 / 网页）、更新进度、呼叫网管 / 下单与远程指令轮询；断线后每 5 秒自动重连。余额与剩余时长不再在界面主区域显示，而是由系统托盘基于同一会话数据更新。本机协议见 `3zy-client/y-client-netbar-user/guardian/protocol.md`。

`patcher` 按配置间隔轮询补丁；对已生效但未应用的 zip 补丁，优先从 P2P 节点下载，失败回退 `portal`（代理 `/api/patches/config` 与 `/api/files/{zipID}`），校验 SHA-256 后解压到 `data/applied/<patchID>/`。`GET :19210/health` 显示应用记录与下载来源统计。

**守护服务未启动时界面不崩溃**：缺少令牌仅记录日志并重试；窗口正常打开并在顶部显示红色横幅「守护服务未就绪…」，守护服务起来后自动连接。

**验证界面渲染（Wails 截图）**：从仓库根目录执行 `bash scripts/snapshot.sh [输出路径]`，脚本通过 WebView 调试端口保存 PNG，用于菜单、游戏网格与详情页回归检查。

### 顾客机打包

```bash
cd 3zy-client/y-client-netbar-user/guardian && go build -o bin/y-client-netbar-user-guardian.exe ./cmd/y-client-netbar-user-guardian
cd ../patcher && go build -o bin/y-client-netbar-user-patcher.exe ./cmd/y-client-netbar-user-patcher
bash scripts/package.sh     # 生成完整 dist/（绿色目录 + 便携界面 + zip + 签名 NSIS 安装包）
```

## 6.1 收银端 Wails 界面配置

收银端桌面窗口是 Wails 壳，继续代理本机 `y-client-cashier` 的 `:19300` 页面和 API；桌面端配置独立于服务程序的 `y-client-cashier.json`。配置文件名为 `y-client-cashier-ui.json`，只需设置 `base`，指向运行收银业务服务的 HTTP(S) 地址：

```json
{
  "base": "http://127.0.0.1:19300"
}
```

配置来源优先级由高到低为 `--base=<URL>`（或 `--base <URL>`）→ `NETBAR_CASHIER_URL` 环境变量 → JSON 的 `base` → 默认值 `http://127.0.0.1:19300`。JSON 默认从桌面程序 exe 同目录读取；macOS `.app` 会在 `Contents/MacOS/` 与 `Contents/` 查找，开发运行时还会查当前目录与其 `ui/` 子目录。用 `--config=<路径>`（或 `--config <路径>`）指定 JSON 文件；相对路径按当前工作目录解析。需要读取 JSON 时，显式指定的配置文件不存在或无法解析会报错，不会静默退回默认值。

开发启动：

```bash
cd 3zy-client/y-client-cashier/ui
go run -tags wails .
```

相关文件：`3zy-client/y-client-cashier/ui/y-client-cashier-ui.json` 是开发配置示例；发布目录 `dist/3zy-client/y-client-cashier/y-client-cashier-ui.json` 与便携桌面程序并列。当前安装包流程未验证是否自动安装配置文件，部署安装版时请确认并将 JSON 放在桌面程序 exe 同目录（macOS 放在 `.app/Contents/`）。

发布包中顾客机端平铺为 `dist/client/`（`y-client-netbar-user-guardian.exe`、`y-client-netbar-user-patcher.exe`、`y-client-netbar-user-ui.exe` 与各自 JSON）。`y-client-netbar-user-ui.exe` 由 `3zy-client/y-client-netbar-user/ui/` 打包为单文件便携版；签名 NSIS 安装包位于 `dist/installers/client/netbar-client-setup-<版本>.exe`。

> 字体说明：界面使用系统字体（优先 `simhei.ttf` / 黑体）。黑体不含半角 `¥`（U+00A5）与 `⚠`（U+26A0），因此界面统一使用全角 `￥`，警告与网页图标采用**自绘矢量图形**，避免显示为方块。跨平台分发需内置开源中文字体，见 TODO。

验证命令（填入实际使用的令牌文件路径）：

```bash
TOKEN=$(cat "$APPDATA/netbar/guardian.token")
curl http://127.0.0.1:19100/health
curl -H "X-NetBar-Token: $TOKEN" http://127.0.0.1:19100/api/session
curl -H "X-NetBar-Token: $TOKEN" http://127.0.0.1:19100/api/queue
```

## 7. 已验证流程

- IDC 前端构建产物（HTML/JS/CSS）由 Go 后端正确提供；文件回退模式下上传、manifest、删除接口正常。
- 全部后端模块运行时，`portal /api/modules` 与 `/api/overview` 均返回各模块在线状态，bootstrap 聚合余额、商品、机器列表、游戏版本、网关/NVR 状态与审计状态。
- 无盘反向授权调用返回 `authorized: true`。
- 顾客机守护服务：无令牌请求返回 401；bootstrap 透传 OEM / 游戏菜单；登录创建会话，心跳与呼叫/下单请求入队；白名单游戏**实际启动并回报 PID**，运行期间禁止重复实例，非白名单游戏返回 404；`game_launch`/`game_exit`（含退出码）事件到达 portal；指令下发与应答正常。
- IDC → 客户端菜单/资源同步：`POST /api/sync`（「同步到客户端」按钮）约 1 秒内经签名通道到达 `portal`；客户端界面每 5 秒经 guardian 轮询 `/api/bootstrap`（bootstrap 缓存 30 秒），当 `idc_revision` 变化时重建当前菜单状态（`3zy-client/y-client-netbar-user/ui/renderer/app.js` 的 `refreshActiveNode`），新增/改名/删除的二级菜单与资源无需重新点击侧边栏即可生效；e2e `[3b]` 覆盖菜单/资源增删改 + 同步 + portal bootstrap。
- 守护服务持久化与恢复：`data`（y-client-netbar-user-guardian.json 中）将会话与队列落盘；重启后恢复 `active` 会话并上报 `session_restored`；`portal` 停止期间积压事件落盘，恢复后自动重报并清空队列。
- 离线降级：`portal` 停止时事件在本地队列积压，恢复后自动重报，队列清空且 `portal_connected` 恢复 `true`。
- 早期验证：7 类资源上传 → 首次同步 7 条 → bootstrap 中英文切换 → 文件下载 → 增量更新（无变更时 0 下载；新增 1 条仅下载 1 条）。

### 统一菜单与界面渲染

- IDC 上传 5 个资源（3 个游戏 + 2 个常用软件，其中一个是纯 URL 网页）→ portal 同步 → bootstrap 的 `menu` 输出 5 条且 `categories` 分组正确 → 守护服务白名单同为这 5 条。
- 菜单项启动：网页条目提示「已在默认浏览器打开页面」；常用软件条目正确解析本地路径 `apps/<id>/app.exe`（未安装时明确提示「文件不存在」）；非白名单条目被拒绝。
- 界面渲染截图校验（`-snapshot`）：按 `category` 自动生成页签（全部 / 办公 / 常用软件 / 网咖游戏），卡片区分游戏与常用软件，网页条目角标为自绘地球图标，副标题统一显示版本号。
- 完整计费提醒链路：`y-server-cashier` 生成 `balance_low` 提醒 → `portal` 转成 `billing_alert` 指令 → 守护服务 `/api/alert` 返回 `active: true` → 界面顶部红色横幅与自绘警告三角。

### 五大区域布局与全局配色

- IDC 上传 `kind=layout` JSON（顶部文案 / 侧边栏 / 关键词 / 分类 / 排序 / 底部广告 / `theme` 配色）→ portal 聚合进 `bootstrap.layout` → 守护服务原样透传 → 客户端按配置渲染五大区域，`theme` 驱动全局配色。截图确认：「云海游戏」顶部栏 + 欢迎语 + 余额、6 个自绘图标侧边栏项、搜索框 + 关键词、6 列游戏网格（网页条目带地球角标）与 4399 底部广告均正确渲染；浅绿色主题来自 IDC 配置。
- 提醒横幅出现时，内容区按 `bannerOffset` 下移，不再遮挡搜索区与关键词。
- 搜索框支持键盘输入 / 退格 / 回车；关键词与分类标签点击筛选，四种排序可切换；广告与关键词 URL 须通过守护服务 `/api/open-url` 白名单检查后才在浏览器打开。
- **所有本机 HTTP 客户端禁用系统代理**（`Transport.Proxy=nil`）：客户端、守护服务与 portal 端到端直连 `127.0.0.1`，避免环境 `HTTP_PROXY` 拦截本机请求导致 bootstrap 拉取失败。早期「守护服务无响应」截图正是由此代理问题引起。

### 指令可靠性修复

原实现在指令被拉取时就标记 `sent`；若机位在应答前离线，指令会永远卡在 `sent`——既不重投也不可见。现改为**至少一次投递**语义：

- `portal` 与 `y-server-clientmgr` 的 `PendingCommands` 同时返回 `pending` 与 `sent` 状态；终结由 `ack` / `done` / `failed` 处理；机位按指令 ID 去重，重投不会重复执行。
- 界面 `pollCommands` 遍历所有待应答指令（此前只处理 `cmds[0]`，导致后续指令永久卡住）。
- 实测：一条历史卡在 `sent` 的提醒指令被重投，正常到达 `done` 并成功回写结果文本。

### layer3 与 patcher

- IDC 上传 9.3MB 游戏 zip → `GET /api/game-packages/config` 下发哈希/大小/启动参数 → `y-server-resource-layer3` 节点 A 按 IDC 建议的 4MB 分块，发起 3 次 Range 请求，`chunk_done=3/3`，整包 SHA-256 校验通过，解压并生成 `launch.json`（自动定位 `Game.exe` 并带入 `launch_args`）。
- `y-server-resource-layer3` 节点 B 通过 `layer3d.json` 的 `peers` 指向节点 A；三个游戏包均以 `source=peer` 完成，`downloads_from.peer=5`；IDC 分发页面 / `GET /api/server/game-progress` 展示 server-01 与 server-02 的完整进度（版本、百分比、来源、分块、安装目录）。
- IDC 上传 zip 补丁并设定生效时间 → `patcher` 节点 A 启动时拉取配置、校验哈希、解压应用并写入 SQLite；节点 B 通过 P2P 获取同一 zip 并成功应用（`downloads_from.peer=1`），`/health` 显示已应用补丁与来源统计。
- 两个程序均支持 JSON 配置中的 `dsn` 切换 MySQL；当前端到端验证使用 SQLite。

### 收银台、费率规则与资源编码 API

`bash scripts/e2e.sh` 启动 IDC + 各服务端程序 + 守护服务 + 收银端并执行完整检查套件，全部通过：健康检查；身份核验 → 一次性令牌 → 发卡 → VIP 费率锁定 → 上机 → portal 余额代理 → 收银台计费查询 → 幂等续费 → 换机 → 下机；资源编码 `WEB-E2E01` 的批量导入 / 查询 / 审计；模块状态、指令统计、bootstrap、守护服务健康与收银台页面；呼叫网管事件 → `call_staff` 指令 → 收银台呼叫收件箱 → 呼叫应答（列表反映已处理状态）；远程指令参数校验；patcher 应用结果上报；机器与客户端版本上报（clientmgr `/api/machines` 与 IDC `/api/servers/server-01` 均含 `A01` 及 `version` = `3zy-client/y-client-netbar-user/guardian/VERSION`，见 `docs/REPORTING.md`）；以及收银台 P0/P1 流程——开班（含备用金，重复开班拒绝）→ 核验发卡 → 充值含赠送与账本 → 高费率会话 → 下机（现金 + 减免 0.5 + 赊账 1）→ 按类型/机位/班次筛选订单 → 微信结算赊账 → 订单部分/全额退款 → 充值退款扣减会员钱包 → 上机收押金并在下机时自动退还 → 押金部分/全额退款 → 交班（现金零差异）与汇总校验 → 班次历史 → 日报。（2026-12-21 简化：移除 shop/ops/audit/game 模块并下线对应检查；实名记录现落入 `y-server-cashier`。）

已修复两处建库缺陷：IDC 的 `CREATE INDEX ... (code)` 在表结构补列前执行，以及编码生成器对 31 字符字母表取模 32（回填空编码时 panic）。两者均已补充回归测试。

## 8. 与目标架构的差距

业务模块仍有演示数据，需接入真实 MySQL 与完整业务逻辑；内部各端（3zy-IDC、portal、各 y-server 模块、layer3、diskless 授权、顾客机守护/补丁通道）统一使用 HTTP/JSON，因此每个接口都可用 curl 测试，连接状态可在 `/status` 查看。尚待补充：认证体系、WebSocket 推送、分块级增量更新、下载限速。无盘已有真实 Go 实现（`3zy-server/y-server-diskless`：基础镜像共享 + 差分回写 + 基于 HTTP 分块协议的秒级还原）；PXE/iPXE 启动与块设备驱动（iSCSI target / WDK 虚拟磁盘）仍属客户端侧工作。详见各目录 README 中的 TODO。
