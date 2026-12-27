# 无盘系统现状与规划（disklessd）

> 对应代码：`y-server/disklessd/`（Go，默认 `:9105`）。本文先盘点当前已实现能力，再对照 `docs/PORTAL-AUTH.md`、`docs/ARCHITECTURE.md`、`docs/RUNNING.md`、`docs/SPECIAL-RESOURCES.md` 与 `TODO.md` 找差距，最后给出分阶段路线。配置与部署实践（含 Linux/macOS 支持说明）见 [`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)。

## 1. 当前实现盘点

### 1.1 进程与配置

- 入口：`y-server/disklessd/cmd/disklessd/main.go`，读取同目录 `disklessd.json`（或 `-config <文件>`），`net/http` 标准库起服务。
- 配置项：`addr`（默认 `:9105`）、`portal`（portal-ui 地址，默认 `http://127.0.0.1:19001`）、`data`（数据目录，默认 `data`）、`chunk`（分块 MB，默认 4）、`strict-auth`（默认 `true`）。
- 版本：`VERSION` = `0.2.0`；`/health` 返回 `version`、`uptime_s`、`images`、`sessions`、`chunk_size`。
- 依赖：仅 `netbar-common`（`config`、`httpclient`、`httpx`），无数据库。

### 1.2 存储模型（已实现）

- **母盘**：`data/images/<name>.img`（稀疏文件，只读共享），支持 `POST /api/images` 建空白盘（`size_gb` 1..4096）或从本机文件 `source` 导入；`GET /api/image/{name}/chunk/{idx}` 直读母盘块。
- **差分盘**：每会话 `data/sessions/<sid>/meta.json` + `<idx>.bin`，读块命中脏块读差分，否则回落母盘；写块落差分并同步重写 `meta.json`（含 `dirty_chunks` 全量列表）。
- **秒级还原**：`POST /api/session/{sid}/reset` 删除差分块、清空脏块与 `DirtyBytes`。
- **重启恢复**：启动时 `loadSessions()` 扫描 `sessions/*/meta.json` 与 `<idx>.bin` 重建内存索引。
- **越界保护**：`WriteChunk` 校验 `idx * chunk < image_size`；镜像名 `^[A-Za-z0-9_-]{1,64}$`；会话 ID 为 8 字节随机 hex。

### 1.3 API（当前实际路由）

| 方法 | 路径 | 说明 | 鉴权 |
|---|---|---|---|
| GET | `/health` | 运行状态、母盘/会话数 | 无 |
| GET | `/api/status` | 母盘列表 + 会话列表 + 计数 | 无 |
| GET | `/api/images` | 母盘列表（name/size/chunks/chunk_size） | 无 |
| POST | `/api/images` | 建空白母盘或 `source` 导入 | 无 |
| DELETE | `/api/images/{name}` | 删母盘（有会话占用时拒绝） | 无 |
| GET | `/api/image/{name}/chunk/{idx}` | 母盘块直读（更新代理/超级客户端用） | 无 |
| POST | `/api/session` | 挂载：授权 → 选镜像 → 建/复用会话 | 反向调 portal `/api/diskless/auth` |
| GET | `/api/session/{sid}/chunk/{idx}` | 读块（差分优先回落母盘） | 无 |
| POST | `/api/session/{sid}/chunk/{idx}` | 写块（原始字节体） | 无 |
| POST | `/api/session/{sid}/reset` | 秒级还原 | 无 |
| DELETE | `/api/session/{sid}` | 解除挂载并删会话 | 无 |
| GET | `/api/sessions` | 会话概要列表 | 无 |

### 1.4 授权链路（当前实现）

- `MountSession` 必填 `machine_id`，调用 `POST <portal>/api/diskless/auth?machine_id=<id>`（5s 超时、`httpclient.NoProxy`）。
- portal-ui 侧（`y-server/portal-ui/internal/backend/backend.go`）返回 `{ok, authorized, machine_id, disk_image, group}`；无授权直接 403；`strict-auth=true` 且 portal 不可达/解析失败时拒绝挂载，`false` 时放行。
- 选镜像优先级：请求 `image` > 授权返回的分组 `disk_image` > 首个母盘；授权记录 `group.name` 到会话。
- 同机位同镜像复用既有会话；不同镜像会新建第二个会话。

### 1.5 门户中心与发布侧对接（已存在）

- `portal-ui` 的 `diskless` 端点（默认 `http://127.0.0.1:9105`）用于 `/api/connections` 探活 `/health`；`/api/overview` 调 `/api/status` 汇总镜像数、会话数、uptime（`internal/backend/overview.go`）。
- 分组 `disk_image` 字段在 portal-ui 控制台可编辑（`groups` 表 + 看板分组弹窗），通过 `/api/diskless/auth` 下发给 disklessd。
- 更新包 `target=diskless`：portal-ui 按 IDC manifest 安装到 `updates/diskless/<version>/`，版本可在 `/health` 的 `updates` 中展示（`docs/SPECIAL-RESOURCES.md`）。
- 多机部署：`NETBAR_DISKLESSD_URL` 可覆盖门户中心侧指向。
- `docs/ARCHITECTURE.md` 约定：每个分组一个镜像与有序游戏列表，客户端经 `/api/bootstrap?machine_id=` 获取。
- `docs/RUNNING.md` 与 `tests/disklessd/` 有服务启动与冒烟说明。

### 1.6 测试与验证现状

- `tests/disklessd/unit.sh`：`go test`（当前目录无 `*_test.go`）+ 起真实进程冒烟：health、建母盘、挂载会话、差分块写读一致、reset 后脏块为 0。
- `tests/disklessd/e2e.sh`：仅 4 个 GET（`/health`、`/api/status`、`/api/images`、`/api/sessions`）。
- `scripts/e2e.sh` 全链路包含 diskless 挂载/写读/还原（TODO 已记录）。
- 仓库内残留验证数据：`y-server/disklessd/data/e2e-diskless/`、`data/e2e-disklessd.json`、`data/images/e2e-img.img`、`data/sessions/45fda1205040240c/`。

### 1.7 客户端现状

- 已实现 `y-client/nbclient/c-diskless`（无盘引导协议代理，纯 Go 跨平台，默认监听 `127.0.0.1:19110`）：消费 disklessd HTTP 块协议（挂载/读块/差分写/还原/解除）、本地 LRU 读缓存、待写块合并与定时回写、会话 404 自动重挂（保留待写块）、优雅退出解除挂载，并提供本机 HTTP 块接口供后续驱动/虚拟盘消费。`go test ./...` 覆盖挂载/读写/还原、缓存淘汰、写合并、重挂、重试、403 与代理接口。
- 仍**未实现**块设备驱动（iSCSI/虚拟磁盘）与 PXE/iPXE 引导（另立项，见 P3）；除 `c-diskless` 外 `y-client` 与 `common/go` 无其他无盘代码。

## 2. 差距分析

| 维度 | 现状 | 目标/缺口 |
|---|---|---|
| 鉴权模型 | 裸 `machine_id` query 调 `/api/diskless/auth`；管理与会话块接口全部无鉴权 | `docs/PORTAL-AUTH.md` 要求 `disklessd` 作为 `end`（`end_id=diskless-01`、`kind=diskless`）用 `end_secret` HMAC 登录 `/api/auth/end/login` 换 `nbp_e_` 令牌，请求带 `X-NB-End` + `Authorization`（可附 `X-NB-Actor`）；`/api/diskless/auth` 不再接受裸 `machine_id` |
| 授权语义 | 仅检查 `authorized` 与分组镜像 | 未传机位/令牌绑定、未校验机位与 `X-NB-End` 一致性、无失败审计/限流 |
| 会话管理 | 每次挂载新建或复用；无租约/心跳/超时回收；同机位可并存多镜像会话；删除会话需人工 | 需会话生命周期（active/idle/expired）、单机位唯一会话、空闲自动回收、挂载冲突处理 |
| 镜像管理 | 仅建空白/导入/删除/直读，无元信息（OS/架构/校验和/版本）、无分块上传与断点续传、无变更保护（母盘被写/替换不影响已有会话，但无校验） | 需镜像元数据、校验、上传/更新、版本保留、被占用与引用保护、空间配额 |
| 存储性能 | 每读块 `os.Open` 母盘并 `ReadAt`，无缓存；写块后同步重写整个 `meta.json`；无并发/带宽控制 | 需母盘缓存（LRU/热点块）、批量/异步落盘与 `meta.json` 增量或延迟写入、并发限流与 IO 隔离、磁盘空间监控 |
| 可观测性 | 仅 `/health` 与 `/api/status` 概要；无结构化日志、指标、慢请求 | 补访问/错误日志、会话/IO 指标、异常（磁盘满、母盘缺失、授权失败）汇总，供 portal-ui 看板展示 |
| 与门户中心联动 | 门户侧仅做 `/api/status` 总览与 `/health` 连接状态；无镜像/会话管理界面与操作 | 需 portal-ui 看板增加无盘详情（镜像/会话/还原/回收/容量），并做权限控制 |
| 更新包 | portal-ui 安装 `target=diskless` 包到 `updates/diskless/<ver>/`，disklessd 不感知 | 明确 disklessd 更新方式（停服替换/热更新校验），或由门店脚本读取 `updates/diskless` 执行 |
| 引导链路 | 服务端 HTTP 块协议 + 客户端 `c-diskless` 协议代理已完成；无块设备驱动/PXE | 块设备驱动（iSCSI/虚拟磁盘）与 PXE/iPXE 引导另立项；代理侧后续接 end 令牌鉴权与心跳 |
| 测试 | 无 Go 单测；e2e 仅 4 个 GET；冒烟脚本依赖手工编译 | 补 `internal/server` 单测（授权、挂载、读写、越界、重置、并发）、e2e 覆盖完整会话流程与鉴权失败，CI 接入 |

## 3. 分阶段规划

### P0 — 安全与稳定基线（近期，建议 v0.3）

1. **鉴权对齐 PORTAL-AUTH**：`disklessd.json` 增加 `end_id` / `end_secret`（默认 `diskless-01` 示例值，生产由部署生成）；启动后向 portal-ui `POST /api/auth/end/login` 换 `nbp_e_` 令牌，到期自动重登；`checkAuth` 请求带 `Authorization: Bearer nbp_e_…` 与 `X-NB-End`。
2. **portal-ui 侧 `/api/diskless/auth` 收紧**：改为校验 `diskless` end 令牌，机位由授权上下文给出或校验 `machine_id` 与令牌主体一致，去掉对裸 `machine_id` 的信任；保留演示模式兼容开关（仅本地单测）。
3. **管理接口本地化**：`/api/images*`、`/api/image/*/chunk/*`、`/api/session/*/reset`、`DELETE /api/session/{sid}`、`/api/sessions` 要求管理员令牌或仅监听内网/回环（配置项 `admin-token` 或 `listen` 策略），避免 LAN 任意改盘。
4. **工程化清理**：删除 `data/e2e-*` 残留或用独立 `-data` 目录跑测试；`tests/disklessd/unit.sh` 不依赖仓库内残留数据；补 `internal/server` Go 单测并接入 `tests/disklessd/unit.sh`。
5. **可观测基础**：结构化日志（挂载/还原/删除/授权失败/磁盘错误）、`/api/status` 增加容量与错误计数、优雅关闭（退出前写完 meta）。

验收：`go test ./...` 通过；`tests/disklessd/unit.sh`、`e2e.sh` 覆盖建盘→挂载→写读→reset→删除全流程与未授权 403；`scripts/e2e.sh` 通过。

### P1 — 会话与镜像生命周期（建议 v0.4）

1. **镜像元数据**：`POST /api/images` 支持 `meta`（名称、OS、架构、描述、校验和）；列表返回 `id/name/size/sha256/created_at/refs`；母盘不可变（更新走新镜像名），被会话使用中的母盘禁止删除。
2. **导入/更新**：支持分块上传（`POST /api/image/{name}/chunk/{idx}` 或 upload session）与断点续传/校验；保留导入临时文件与原子改名。
3. **会话租约**：`POST /api/session` 返回 `session.id + ttl`；客户端可 `POST /api/session/{sid}/heartbeat`；超过 TTL 无访问自动回收；同机位仅保留一个活动会话，挂载新镜像时先结束/转换旧会话（策略可配）。
4. **存储优化**：母盘块 LRU 缓存（按内存上限配置）；`writeMeta` 节奏可配置（脏块批量/延迟持久化，退出与 reset 时强制落盘）；支持单会话/全局写带宽与并发限制；磁盘剩余空间与母盘缺失启动检查。
5. **管理能力**：`GET /api/images/{name}`、`GET /api/sessions/{sid}`、`POST /api/session/{sid}/reset` 支持门户中心调用；portal-ui 看板/控制台增加无盘页（镜像列表、会话列表、还原、回收、容量），调用走 `NETBAR_DISKLESSD_URL` 与管理员鉴权。
6. **容量统计**：`/api/status` 增加 `images[].refs`、每会话 `dirty_chunks/written_bytes/age_s` 与磁盘总量/可用量。

验收：并发 10 会话读写压测无明显退化；重启恢复；会话过期回收可验证；portal-ui 能查看并还原会话。

### P2 — 客户端引导代理（已实现 `c-diskless`）

实现位置：`y-client/nbclient/c-diskless`（模块 `c-diskless`，配置 `c-diskless.json`，默认本机 `:19110`；说明见模块 README 与 `docs/DISKLESS-CONFIG.md`）。

- [x] 启动自动挂载（失败重试）与显式挂载：调用 `POST /api/session`，支持 `image`/分组 `disk_image`/默认母盘；当前使用 `machine_id` 授权（end 令牌待 P0 落地后接入，代理已预留配置与请求层）。
- [x] HTTP 分块读取（LRU 内存缓存）、写合并（同一块只保留最新）与定时批量回写（`flush-interval`，`0s` 为同步直写）。
- [x] 断线重试（`retry-count`/`retry-interval`）与会话 404 自动重挂，待写块保留并在新会话回写；显式 flush/reset/unmount。
- [x] 优雅退出回写并解除挂载（`unmount-on-exit`）；启动顺序与健康检查集成（先于 `c-guardian` 启动，`GET :19110/health` 供看门狗/运维检查；支持 `NETBAR_DISKLESSD_URL`）。
- [x] 明确与块设备驱动交界：本机 HTTP 代理接口 `/api/mount`、`/api/block/{idx}`、`/api/flush`、`/api/reset`、`/api/unmount`、`/api/status`，驱动实现另立项。

验收：`go test ./...`（`tests/c-diskless/unit.sh`）与 `scripts/e2e.sh` 已覆盖挂载→读母盘→写差分→flush→reset 回落母盘→解除挂载，以及缓存、写合并、重挂与错误处理。

### P3 — 引导与块设备驱动（另立项）

- PXE/iPXE 引导（DHCP/TFTP 或代理）与 Windows 虚拟磁盘/iSCSI target 驱动；
- 与 y-client 引导代理的接口定义、性能目标（首块延迟、并发机位数）、兼容性矩阵（Win10/Win11 版本）。

### P4 — 生产化与运维

- 多无盘机部署：镜像预分发/同步、门户中心多端点或 LB、故障切换；
- `updates/diskless` 更新流程落地（停服窗口/校验/回滚）；
- 监控告警（磁盘空间、母盘缺失、授权失败率、会话数/带宽）、备份策略（母盘 + 会话元数据）。

## 4. 接口与配置演进建议

### 4.1 新增配置（`disklessd.json`）

```json
{
  "addr": ":9105",
  "portal": "http://127.0.0.1:19001",
  "data": "data",
  "chunk": 4,
  "strict-auth": true,
  "end-id": "diskless-01",
  "end-secret": "",
  "admin-token": "",
  "session-ttl-seconds": 3600,
  "cache-mb": 512
}
```

### 4.2 API 演进（v2 约定，具体字段以实现为准）

- 鉴权头：`Authorization: Bearer nbp_e_…`、`X-NB-End: <end_id>`、`X-NB-Actor: machine:<id>|user:<id>|idc:<admin>`。
- 新增：`POST /api/session/{sid}/heartbeat`、`GET /api/images/{name}`、`GET /api/sessions/{sid}`、`GET /api/status` 扩展容量/统计字段。
- 兼容：P0 期间旧 `/api/diskless/auth?machine_id=` 仅演示/单测模式保留，生产默认关闭；`POST /api/session` 的 `machine_id` 以 `X-NB-Actor`/令牌为准，body 仅兼容校验。

## 5. 验收与测试矩阵

| 用例 | P0 | P1 | P2 |
|---|---|---|---|
| 授权通过/拒绝/portal 不可达（strict on/off） | ✓ | ✓ | ✓ |
| 母盘建/导入/删除保护/块直读越界 | ✓ | ✓ | ✓ |
| 挂载（指定镜像/分组镜像/默认镜像）与复用 | ✓ | ✓ | ✓ |
| 差分写读、reset、删除、重启恢复 | ✓ | ✓ | ✓ |
| 401/403（无令牌、错误 end、跨机位） | ✓ | ✓ | ✓ |
| 并发写同一块/多会话并发/磁盘满 | — | ✓ | ✓ |
| TTL 过期回收/同机位换镜像 | — | ✓ | ✓ |
| 断线重连/会话失效重挂（客户端） | — | — | ✓ |

## 6. 里程碑依赖

- P0 鉴权依赖 `docs/PORTAL-AUTH.md` 中 `end` 登录与令牌校验在 portal-ui 落地（当前 `/api/auth/end/login` 已在 `internal/auth/handlers.go` 存在，需补齐 `/api/diskless/auth` 的令牌校验与签发配置）。
- P1 的 portal-ui 管理页依赖 `y-server/portal-ui` 现有后端与看板布局。
- P2 基础代理 `c-diskless` 已实现（当前基于 `machine_id` 授权与无租约会话）；P0 落地后接入 end 令牌请求头，P1 落地后接入会话租约/心跳，避免客户端挂在旧协议上。
- P3 独立立项，不阻塞 P0–P2。
