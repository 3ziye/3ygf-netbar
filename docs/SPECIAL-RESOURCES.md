# 特殊资源（更新包 / 客户机补丁 / 营销配置）与服务端自动更新

IDC 后台左侧原「补丁管理」「网吧营销」「OEM配置」三个入口已合并为一个 **特殊资源** 模块（`#special`；旧书签 `#patch` / `#marketing` / `#oem` 自动跳转过来）。特殊资源是 IDC 集中管理、按唯一资源 ID 标识、随同步下发到门店服务端并自动生效的一类资源：

| 子页签 | 说明 | 状态 |
|---|---|---|
| 更新包 | 各端程序更新包（目标端 idc / server / layer3 / diskless / client / cashier，对应 dist 的 6 个大目录），每个包有唯一资源 ID、目标端、版本号与文件 | 已实现（本文档） |
| 客户机补丁 | 原有补丁（zip、预约生效时间、按需/强制模式），由客户端 `patcher` 拉取应用 | 保持原有 `/api/patches*` 接口与 `patcher` 流程，入口并入本页 |
| 网吧营销配置 | 营销活动、广告位与轮播配置 | 占位，后续补充 |

> OEM 配置、网吧营销的旧编辑页面已从后台移除（IDC 仍兼容读取 `kind=oem` 资源与 `/api/config/oem`，portal 侧未改动）。

## 1. 数据模型

`3zy-IDC/protocol/model.go`：

- `PackageRecord`（KV 前缀 `pkg:<id>`，`Store.SavePackage / GetPackage / ListPackages / DeletePackage`）
  `id`（操作员指定的特殊资源 ID，必填且唯一）、`code`（资源编号，自动生成 `PKG-XXXXXXXX`）、`name`、`target`（`idc` / `server` / `layer3` / `diskless` / `client` / `cashier`，对应游戏更新、无盘、服务端、IDC 等大目录模块）、`version`、`description`、`file_id`（指向存放包字节的 `kind=package` 资源）、`hash`、`size`、`enabled`、`created_at`。
- `TargetUpdate`：某个目标端在门店服务端上的已安装版本 —— `version`、`package_id`、`name`、`hash`、`dir`（相对更新根目录，如 `client/1.2.0`）、`updated_at`。
- `ServerUpdates`（KV 前缀 `upd:<serverID>`，`Store.SaveServerUpdates / ListServerUpdates`）：`server_id`、`updated_at`、`targets: map[target]TargetUpdate`。
- 清单 `Manifest.Packages []PackageRecord`：`GET /api/manifest` 只携带 `enabled=true` 的更新包（停用的不下发）。包字节放在常规资源列表里（`kind=package`，`Resources` 中也带该文件），portal 走既有资源同步下载缓存。

包的底层文件资源 `version` 字段写成 `<version>-<target>`，避免不同目标端上传相同字节时资源 ID 冲突（资源 ID 会拼进 `/api/files/{id}` 路径，不能含 `#` 等保留字符）；重复上传同一个资源 ID 时先删旧文件资源再写入新资源，`code` 沿用。

## 2. IDC 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/packages` | 列出全部更新包（新建在前）→ `{packages: [...]}` |
| POST | `/api/packages`（admin，multipart） | 字段：`id`（必填，特殊资源 ID）、`name`（必填）、`target`（必填，`idc`/`server`/`layer3`/`diskless`/`client`/`cashier`）、`version`（必填）、`description`、`enabled`（缺省视为启用）、`code`（可选）、`file`（必填，zip/exe 等）。返回保存后的 `PackageRecord` |
| DELETE | `/api/packages/{id}`（admin） | 删除更新包记录及其文件资源（已安装到服务端的不会卸载） |
| POST | `/api/server/updates` | 门店服务端回报各端已安装版本（`X-Server-Token` 校验），请求体 `ServerUpdates`，`updated_at` 由 IDC 填写 |
| GET | `/api/server-updates`（admin） | 列出各服务端最近一次回报 → `{updates: [ServerUpdates]}` |

`POST /api/sync`（后台「同步到服务端」按钮）沿用原签名通道：向在线 portal 推送 `sync`，portal 立即拉取清单、下载新资源、自动安装更新包、回报已安装版本后返回。

## 3. portal 自动更新

代码：`3zy-server/portal/internal/portal/updates.go`，入口 `Portal.Sync()` 在下载完资源后调用 `applyPackages(&m)`。

流程（每次同步，无论来自启动同步、30 秒定时同步、IDC「同步到服务端」推送还是 `POST /api/sync`）：

1. 遍历清单 `packages` 中 `target`、`file_id` 非空的包；
2. 与本地 `state.json` 中该目标端的记录比较：`package_id` 与 `hash` 都相同 → 跳过；`compareVersion(pkg.version, cur.version) < 0` → 跳过（**只升不降**）；
3. 读取已缓存的包文件（`<cache>/<file_id>`；尚未缓存则跳过，等下一轮下载完再安装）；
4. 安装到 `<updatesDir>/<target>/<version>/`：zip 包（`PK` 魔数）用 `netbar-common/archive.Unzip` 解压（拒绝 `..`/绝对路径条目）；其他文件（exe 等）原样写成 `package.bin`；先装进 `<version>.tmp` 再替换，成功后删除该目标端其它版本目录；
5. 更新 `<updatesDir>/state.json` 并刷新内存状态，日志 `[update] <target> 自动更新到 <version>（<package_id>）`。

`updatesDir` 默认取 `cache` 的同级 `updates` 目录（如 `3zy-server/portal-ui/updates`），可用 `portald.json` 的 `updates-dir` 覆盖。`applyPackages` 不限定目标端取值：清单里 `target` 为上述 6 个值之一即安装到 `<updatesDir>/<target>/<version>/`。

状态与回报：

- `GET /health` 提供 `version`（内嵌 `3zy-server/portal/VERSION`）与 `updates`（各目标端 `TargetUpdate`，含 idc/server/layer3/diskless/client/cashier）；
- portal 每次同步成功后调用 `reporter.SendUpdates(p.Updates())` → `POST /api/server/updates`（启动同步、定时同步、通道推送、本地 `POST /api/sync` 后都会回报）；
- IDC「特殊资源 → 更新包 → 服务端已安装版本」表格读取 `/api/server-updates`。

边界（有意不做）：只负责把包下载、解压/落盘到各端目录，不自动重启或替换正在运行的程序（由运维/启动脚本使用 `<updatesDir>/<target>/<version>/` 下的文件）；删除或停用更新包不会卸载服务端已安装的版本；不做回滚到旧版本。

## 4. 各端版本

每个工程根目录有 `VERSION` 文件作为唯一版本源；Go 程序编译时内嵌（`version.go` 的 `//go:embed VERSION`），`GET /health` 的 `version` 字段返回；界面「关于」弹窗读取 `/health` 展示；Electron 界面 `package.json` 的 `version` 用 `scripts/version.sh` 同步（便携版/安装包 exe 的版本资源与文件名用）；打包时 `tools/winres` 把 `VERSION` 写入 Go exe 的 Windows 版本资源（右键属性 → 详细信息可见）。

| 端 | 程序 | 版本文件 | 当前版本 | 展示位置 |
|---|---|---|---|---|
| IDC | `3zy-IDC` | `3zy-IDC/VERSION` | 0.1.0 | `GET /health` → `version`；IDC 后台「关于」 |
| 门店服务端 | `portal` / `y-server-cashier` / `y-server-clientmgr` | `3zy-server/{portal,billing,clientmgr}/VERSION` | 0.1.0 | 各自 `/health` → `version`；看板「关于」 |
| 游戏同步 | `y-server-resource-layer3` | `3zy-server/y-server-resource-layer3/VERSION` | 0.1.0 | `GET /health` → `version` |
| 无盘 | `y-server-diskless` | `3zy-server/y-server-diskless/VERSION` | 0.1.0 | `GET /health` → `version` |
| 客户端守护 / 补丁 | `guardian` / `patcher` | `3zy-client/{guardian,patcher}/VERSION` | 0.1.0 / 0.1.0 | `GET /health` → `version`；客户端界面「关于」 |
| 收银端 | `y-client-cashier` | `3zy-client/y-client-cashier/VERSION` | 0.1.0 | `GET /health` → `version`；收银台界面「关于」 |

改版本：`bash scripts/version.sh set <工程> <x.y.z>`（或 `set all <x.y.z>`），重新编译后生效；更新包的 `version` 与该端程序版本对应（如 `dist/packages/netbar-client-0.1.0.zip` 来自 `guardian VERSION=0.1.0`），服务端只按更新包自身的版本号比较升级。

## 5. 后台页面

「特殊资源」顶部工具栏：页签 `更新包（N）` / `客户机补丁（N）` / `网吧营销配置`，右侧「同步到服务端」与「刷新」。

- 更新包：上传表单（资源 ID、名称、目标端、版本号、说明、启用、文件）+ 更新包列表（资源 ID、资源编号、名称、目标端、版本、大小、状态、说明、删除）+ 服务端已安装版本表（各端版本与更新时间）。
- 客户机补丁：原「补丁管理」的表单与列表原样迁入（保存后仍走 `POST /api/patches`，`patcher` 下一轮轮询生效）。
- 网吧营销配置：占位说明，后续补充。

## 6. e2e 覆盖（`scripts/e2e.sh` 第 [8] 节）

e2e 为各程序写独立的 `data/e2e-*.json` 配置（portal 的 `updates-dir=data/e2e-updates`），并覆盖：

1. 缺资源 ID 上传被拒（400）；带 ID/target/version 上传 zip 更新包成功、`code` 为 `PKG-*`、`GET /api/packages` 可见；
2. `POST /api/sync` 后 portal `/health` 的 `updates.client.version` 变为该版本，`<updates>/client/<version>/` 解压出文件，`state.json` 记录一致；
3. 同一资源 ID 再传更高版本 → 同步后升级到新版本目录、旧版本目录被删除；
4. 另一个目标端（`cashier`）上传非 zip 文件 → 安装为 `<updates>/cashier/<version>/package.bin`；
5. 目录模块 `idc` / `server` / `layer3` / `diskless` 同样上传更新包 → 同步后安装到 `<updates>/<target>/<version>/app.txt`；IDC `GET /api/server-updates` 包含 server-01 回报的全部 6 类目标版本（client/cashier 及上述 4 个目录模块）；
6. 回传更低版本 → 同步后服务端仍保持高版本（不降级）；
7. 各端 `/health` 的 `version` 与对应 `VERSION` 文件一致：IDC、y-server-resource-layer3、y-server-diskless、guardian、y-client-cashier、portal、patcher；
8. 删除更新包后列表不再包含、同步后服务端已安装版本保持不变；清理 e2e 更新目录。

## 7. 单元测试

`3zy-server/portal/internal/portal/updates_test.go`：`compareVersion` 数值比较（`1.10.0 > 1.9.0`、`v` 前缀、缺段按 0）；`applyPackages` 首次安装 zip、重复同步幂等、升级删除旧版本目录、低版本不降级、非 zip 落盘 `package.bin`、未缓存跳过、重启后从 `state.json` 恢复且 `/health` 带版本。
