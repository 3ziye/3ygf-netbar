# 镜像还原点（母盘版本快照与回滚）方案设计

> 状态：v0.7.0 规划（设计稿，未实现）。关联：[`DISKLESS.md`](./DISKLESS.md)（无盘现状与分阶段规划）、[`DISKLESS-CONFIG.md`](./DISKLESS-CONFIG.md)（部署与 API）、[`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)（母盘制作）、[`DISKLESS-VM-TEST.md`](./DISKLESS-VM-TEST.md)（QEMU 测试）、[`PATCH-SERVICE.md`](./PATCH-SERVICE.md)（补丁下发）。

## 1. 背景与目标

现状：

- 母盘 `data/images/<name>.img` 只读共享；每机位一个会话差分 `data/sessions/<sid>/`；「秒级还原」`POST /api/session/{sid}/reset` 只清空**单机差分**，母盘本身不变。
- 门店要升级母盘（装软件、改系统配置、应用补丁），目前只能离线重做母线/复制整盘（32–64 GiB）再替换文件，期间不能保证多机一致，也没有版本与回滚能力。
- portal-ui 的「无盘系统」页目前只有只读总览（卡片/会话表/母盘表），没有操作入口；客户机 c-ui 也没有维护/提交类交互。

目标：给每个镜像增加**还原点（Restore Point）**——镜像内容在某一时刻的不可变快照：

1. **新增还原点**：在 portal-ui 上操作（选定镜像/维护机位），把当前镜像状态（基础母盘 + 该机位维护期间写入的差分）保存为一个新还原点；只额外占用**变更块**，不复制整盘。
2. **回滚/切换**：在 portal-ui 把镜像「当前还原点」或分组/机位绑定切到任意还原点；旧会话不受影响，新会话按新还原点挂载；可批量下发重启让目标机位立即生效。
3. **多机**：多台顾客机共享同一镜像、各自差分；还原点创建/切换不打断其他机位，支持分批灰度；多门店（portal-ui ↔ disklessd 分机）沿用现有 HTTP 调用。
4. **客户端联动**：c-ui 运行在 Windows（含 QEMU 测试环境）里，提供维护模式横幅、提交还原点、重启倒计时等交互；下发走既有客户端指令通道（SSE + 轮询），补丁等载荷仍走 c-patcher / IDC 补丁通道。

非目标（v0.7.0 不做）：跨门店同步/分发还原点、跨镜像去重（内容寻址）、还原点加密、VM 快照式内存态保存。

## 2. 概念与术语

| 术语 | 说明 |
|---|---|
| 镜像（image） | 逻辑母盘名，如 `win10-x64`；文件仍是 `data/images/win10-x64.img`（**基础层 rp0**，只读基准） |
| 还原点（RP） | 镜像的一个不可变版本层：`data/restorepoints/<image>/<rp-id>/`，保存**相对父还原点**的变更块；`parent` 指向上一还原点（或 `base`） |
| 当前还原点（current） | 镜像的默认还原点（`state.json` 的 `current`）；未指定时新会话使用它；缺省即 `base`（兼容现状） |
| 维护会话（maintenance session） | 被标记为维护模式的机位会话：差分受 disklessd 保护（不随关机丢弃、不可被普通还原清掉），可提交为新还原点 |
| 绑定 `image@rp` | 分组 `disk_image` 或会话请求中可写 `win10-x64@rp-20270101-153000`，显式指定还原点；不写 `@` 等价 `@current` |
| 会话固定（pin） | 会话挂载时记录 `rp`；之后无论 current 怎么切，该会话都读写自己的 `rp` 链，互不干扰 |

## 3. 总体架构

```mermaid
flowchart LR
  subgraph 管理端
    P[portal-ui<br/>无盘系统页]
  end
  subgraph 无盘服务器
    D[disklessd<br/>镜像/RP/会话/块协议/iSCSI]
    F[(data/images/*.img<br/>data/restorepoints/<img>/<rp>/<br/>data/sessions/<sid>/)]
  end
  subgraph 顾客机[顾客机 PC-01 / PC-02 / ...]
    C[c-diskless<br/>块代理/本机虚拟盘]
    G[c-guardian<br/>指令执行]
    U[c-ui<br/>维护横幅/提交/倒计时]
    K[c-patcher<br/>补丁应用]
  end
  P -->|admin REST| D
  D --- F
  P -->|/api/commands| G
  G -->|SSE / 轮询| P
  C -->|/api/session* 块协议| D
  G --- U
  C --- U
  K -->|/api/patches/config| P
  P -->|/api/diskless/auth| D
```

- **控制面**：portal-ui（管理员鉴权）→ disklessd 新接口（还原点/维护会话/切换）；portal-ui → 既有指令通道（`/api/commands` → clientmgrd/客户端）。
- **数据面**：不变，仍为 4MB 块协议 + iSCSI/NBD；只是在「会话差分 → 母盘」之间多了一层还原点链。
- **载荷面**：软件/配置补丁仍走 IDC 补丁配置 → portal-ui 代理 → c-patcher 在维护机位落盘（进入该机位差分）→ 再提交为还原点；还原点切换本身是控制操作，不走 c-patcher 的 1 小时轮询。

## 4. 存储设计（disklessd）

### 4.1 目录布局

```text
data/
  images/<image>.img                          # 基础层 rp0（现状，不动）
  restorepoints/<image>/state.json            # {"current":"rp-...","updated_at":"..."}；缺省 = base
  restorepoints/<image>/<rp-id>/meta.json     # 先写临时文件再 rename（提交完成的标志）
  restorepoints/<image>/<rp-id>/<idx>.bin     # 该 RP 相对父 RP 变化的 4MB 块（与会话块同名规则）
  sessions/<sid>/meta.json                    # 新增字段 rp / maintenance / rebasing_to
  sessions/<sid>/<idx>.bin                    # 会话差分（现状）
```

- 现有 `.img` 与 API 完全兼容：没有 `restorepoints/<image>/` 目录时行为与现在一致；`images/` 目录下不会多出非 `.img` 文件（`ListImages` 不用改）。
- `rp-id` 服务端生成，格式 `rp-YYYYMMDD-HHMMSS-<6位随机>`；`label/note/created_by` 仅元数据，不参与路径。
- 虚拟盘大小/块大小继承镜像（`image_size`/`chunk_size`），还原点不可跨镜像。

`meta.json` 示例：

```json
{
  "id": "rp-20270101-153000-a1b2c3",
  "image": "win10-x64",
  "label": "安装收银插件+驱动更新",
  "note": "2027-01 月度补丁基线",
  "parent": "base",
  "created_at": "2027-01-01T15:30:00+08:00",
  "created_by": "manager",
  "source": {"kind": "session", "machine_id": "PC-01", "session_id": "3f2a9c0d..."},
  "chunk_size": 4194304,
  "image_size": 68719476736,
  "chunks": 37,
  "bytes": 155189248
}
```

### 4.2 读取解析

读某会话块 `idx`：

1. 命中会话差分 `sessions/<sid>/<idx>.bin` → 直接返回（会话自己的最新写入）；
2. 否则从 `session.rp` 沿 `parent` 链向上逐层找 `<idx>.bin`，命中即返回；
3. 到 `base` 仍没有 → 读 `images/<image>.img` 的 `idx` 块（现状 `readBaseChunk`）。

读母盘某块 `/api/image/{name}/chunk/{idx}`：默认用镜像 `current` 链，`?rp=<id>` 可读指定还原点（供校验/导出/超级客户端）。

缓存：保留现有 256MB LRU；`o:<sid>:<idx>` 不变，基础层 `b:<image>:<idx>` 不变，新增 `r:<rp>:<idx>`（块只读不可变，安全缓存）。切换 current / 删除 RP / 提交重绑时清对应前缀。

### 4.3 新增还原点（提交）

来源两种（同一接口不同参数）：

- **`source=session`（主流程，从维护机位提交）**：把会话差分快照成新还原点。
  1. 校验：镜像存在；会话存在且属于该镜像；会话 `maintenance=true`；同镜像提交用镜像级互斥锁串行；`dirty_chunks > 0`（或显式 `allow_empty`）。
  2. 一致性：portal-ui 优先引导先关机再提交（磁盘静止）；若在线热提交，短暂持有会话块写锁（阻止新块落盘，单块 4MB 拷贝毫秒级）后取脏块清单快照；前置改造 `WriteChunk` 为「临时文件 + rename」原子落盘，删除/新增块期间不会读到半写文件。
  3. 在 `restorepoints/<image>/<rp-id>/` 写：逐块复制（或 rename）会话 `<idx>.bin`，统计 `chunks/bytes`；`meta.json` 最后原子 rename 生效。
  4. 重绑会话（二次提交）：`session.rp = 新 rp`、清空会话差分文件与脏块、写 `session.meta`（rename 原子）；清 `o:<sid>:` 缓存。此时会话内容前后一致（`旧 rp + 差分 == 新 rp`），后续写入成为新 rp 上的新差分。
  5. 崩溃恢复：会话 meta 先不写 `rebasing_to` 以外的状态；提交阶段在会话 meta 写 `rebasing_to=<rp-id>`，重启加载时若 RP 已存在则补完重绑并清差分；RP 目录缺 `meta.json` 的残留视为未完成，启动时清理。
  6. 不自动切换 current：新还原点默认只是新增，`current` 保持不变，由管理员再选择「设为当前 / 应用到分组」（避免误发布）。
- **`source=current`（无会话打点）**：把当前镜像内容再记一个还原点（0 变更块，`parent=当前 current`），仅作时间线标记/发布基线，秒级完成。

### 4.4 切换与回滚

- 「设为当前」：原子写 `state.json` 的 `current=rp-id`（或 `base`）；只影响**之后新挂载**的会话，运行中会话保持各自 pin 的还原点。
- 「恢复到此还原点」：不改任何已有数据，只是把目标（镜像 current 和/或分组 `disk_image=image@rp`）指向旧 rp；新会话读旧链，可随时再切回新 rp（不删数据）。
- 旧会话清理：普通会话在下次挂载时若目标 rp 与既有会话 `rp` 不一致，则丢弃旧会话（现状普通会话重启本就丢弃差分）并新建；维护会话保持原 rp（见 §6）。
- 删除：只允许删除**叶子**（没有子 RP 的 `parent` 引用）、非 `current`、且无活跃会话 pin 的还原点；删除即移除其目录与缓存。P2 再做容量回收/链合并。

### 4.5 空间与性能

- 每个还原点只占变更块（4MB 粒度）：改几个配置文件 ≈ 几十 MB；安装大型软件按实际写入量（GB 级）；对比整盘副本 32–64 GiB/点。
- 读路径多一层链查找：通常 1–3 层，单块一次 `os.Stat`+`ReadFile`，命中 `r:` 缓存后无额外开销；P2 可选「合并/固化」把长链压成新基础层并导出 raw。
- `/api/status` 与 `/health` 增加 `restorepoint_count`、`restorepoint_bytes`，portal-ui 展示与告警；磁盘不足时拒绝提交并返回明确错误。

## 5. disklessd API 扩展

保持现有接口不变，新增（写接口由 portal-ui 管理员鉴权兜底，与现有「可信内网」约定一致；P1 与 `DISKLESS.md` P0 鉴权改造合并为 MachineSign/token）：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/images/{name}/restorepoints` | 列出还原点（id/label/note/parent/created_at/created_by/source/chunks/bytes/current/in_sessions），按时间倒序；首条隐含 `base` |
| POST | `/api/images/{name}/restorepoints` | 新增：`{"label","note","created_by","source":"session"\|"current","session_id","machine_id","allow_empty"}` → 返回 rp 与重绑后的会话；409 业务冲突（会话非维护/无差分/并发提交） |
| GET | `/api/images/{name}/restorepoints/{rp}` | 详情（含占用统计） |
| POST | `/api/images/{name}/restorepoints/{rp}/activate` | 设为镜像当前还原点（`{"rp":"base"}` 可回基础层） |
| DELETE | `/api/images/{name}/restorepoints/{rp}` | 删除叶子且未被引用的还原点；400/409 说明原因 |
| GET | `/api/images/{name}/current` | 当前还原点与状态 |
| POST | `/api/session/{sid}/maintenance` | `{"enabled":true\|false,"reason":"..."}` 进入/退出维护模式；退出且仍有差分时需指定 `discard=true` 或先提交 |
| POST | `/api/session/{sid}/commit` | 等价于 `POST restorepoints` 的会话视角（`machine_id`+`sid`），方便 c-ui/门户只拿会话 id 调用 |
| POST | `/api/session` | 请求 `image` 支持 `image@rp`；响应新增 `session.rp`、`session.maintenance` |
| GET | `/api/images` `/api/status` `/api/sessions` | 每项新增 `current_rp` / `restorepoint_count` / `rp` / `maintenance` 字段（只增字段，向后兼容） |
| GET | `/api/image/{name}/chunk/{idx}?rp=` | 指定还原点读取（缺省 current） |

`MountSession` 规则调整：

1. `image` 解析为 `name@rp`：`rp` 省略 → 镜像 `current`；`rp` 非法/不存在 → 403。
2. 复用既有会话：仅当 `machine_id`、`image`、`rp` 全部一致；维护会话（`maintenance=true`）总是复用（保持原 rp，便于维护期间多次重启）；普通会话目标 rp 变化则删旧建新。
3. 维护会话在 disklessd 侧受保护：`DELETE /api/session/{sid}` 与 `POST reset` 对维护会话返回 409 且保留差分——即使客户端还没升级、关机时仍调删除接口，差分也不会丢。

## 6. portal-ui 操作设计

「无盘系统」页签（`renderer/index.html` `#view3` + `renderer/app.js` `renderDiskless`）从只读扩展为操作台：

1. **母盘/还原点区**：每个镜像一行（名称、大小、当前还原点、还原点数、占用、会话数），操作：`新增还原点`、`查看还原点`。
2. **还原点列表**（点开镜像）：时间、名称/备注、创建人、来源机位、父还原点、变更块/字节、当前标记、正在使用的会话；操作：`设为当前`、`应用到分组/机位…`、`删除`（禁用态显示原因）。
3. **维护机位区**：从 `/api/sessions` 列出机位（在线状态），操作：`进入维护模式`（可选备注/关联补丁号），维护中的机位高亮显示待提交差分（脏块/字节）；操作：`提交为新还原点`（弹窗填名称/备注，建议先关机）、`放弃维护（还原差分）`。
4. **下发/回滚区**：选择「仅设为当前（新会话生效）」或「应用到分组/机位 + 立即重启生效」；选择目标机位（多选/按分组）；提交后调用 `/api/commands` 批量下发 `apply_image`，表格展示每台机位指令状态（待执行/已执行/失败）与「当前 rp → 目标 rp」差异（对比 `/api/sessions` 的 `rp`）；旧会话未重启时明确标出。
5. **批量补丁→还原点提示**：若维护机位刚应用过 IDC 补丁（c-patcher 上报 `PATCHAPPLY-*` 事件），提交弹窗默认带出补丁号/列表，便于备注审计。

backend（`internal/backend/backend.go`）新增代理端点，统一 `Require("manager")` 并记录事件（复用 `st.SaveEvent`，类别 `diskless_rp_*`：create/activate/delete/maintenance/rollout）供审计与列表展示：

| 方法 | portal-ui 路径 | 代理到 |
|---|---|---|
| GET | `/api/diskless/images` | disklessd `/api/images`（含 rp 统计） |
| GET/POST | `/api/diskless/images/{name}/restorepoints` | disklessd 同路径 |
| POST | `/api/diskless/images/{name}/restorepoints/{rp}/activate` | 同上 |
| DELETE | `/api/diskless/images/{name}/restorepoints/{rp}` | 同上 |
| POST | `/api/diskless/sessions/{sid}/maintenance` | 同上（同时写入 portal-ui 事件） |
| POST | `/api/diskless/restorepoints/rollout` | ① 更新分组/机位绑定的 `disk_image=image@rp`（groups 接口）② 可选循环 `POST /api/commands` 发 `apply_image` 给目标机位 |

分组绑定：沿用 `groups.disk_image` 字符串，允许 `win10-x64@rp-...`；`/api/diskless/auth` 原样返回，disklessd 解析 `@`（旧分组值无 `@` 即 current，无需数据迁移）。`/api/overview` 的无盘块补充 `restorepoint_count/current_rp` 展示。

## 7. 客户端侧：c-ui（QEMU Win10 内）、c-guardian、c-diskless

### 7.1 交互定位

- 管理操作以 portal-ui 为主；**c-ui 只在维护机位上出现维护面板**（普通顾客机不显示管理入口，避免误操作）。
- c-ui 已支持 `portal` 配置（默认 `http://127.0.0.1:22000`，QEMU 用户网络下改为 `http://10.0.2.2:22000`）与登录态；维护/提交接口在 portal-ui 侧要求管理员/操作员令牌，c-ui 用本机维护授权（进入维护模式时 portal-ui 下发的一次性/短期 token，或操作员登录）调用。

### 7.2 c-ui 维护面板（Windows 内）

1. **维护横幅**：轮询本地 guardian/c-diskless 状态（`GET /health` 返回 `maintenance:true, session_id, rp`）或订阅事件；进入维护模式后顶部/悬浮条显示「维护模式：PC-01 · 当前还原点 rp-xxx · 变更将保存为还原点」。
2. **「提交为新还原点」按钮**：弹窗填名称/备注（带出待应用补丁号）→ `POST {portal}/api/diskless/sessions/{sid}/commit`（或直接调 portal-ui 代理端点）→ 成功提示新 rp-id，并给「重启并应用」/「稍后」选择；提交前建议先关闭前台程序（c-ui 调 guardian 优雅退出业务程序，或提示手动关机）。
3. **「放弃维护」按钮**：二次确认 → portal-ui 调 `maintenance {"enabled":false,"discard":true}` → 清差分 → 提示重启恢复原状。
4. **下发切换提示**：正常运行时收到 guardian 转来的 `apply_image` 指令 → c-ui 全屏遮罩「系统将在 N 秒后重启并切换到还原点 xxx（image）」，倒计时结束由 guardian 执行重启（c-ui 也可点「立即重启」）；重启后 c-diskless 以新 `image@rp` 挂载新会话。
5. 超级管理机（可选）：c-ui 提供精简的还原点列表（只读 +「切换并重启」），方便店长在没有打开 portal-ui 的维护机上操作。

### 7.3 指令与代理改动

- **c-guardian**（`y-client/nbclient/c-guardian/internal/agent/agent.go` 的 `Ack` 分发）新增 action：
  - `maintenance`：payload `{enabled, reason}` → 调 portal-ui/disklessd 标记会话维护，本机记录状态；
  - `commit_restorepoint`：payload `{label, note}` → 触发提交（或仅通知 c-ui 弹出提交框）；
  - `apply_image`：payload `{image, rp, delay_s}` → 通知 c-ui 倒计时 → 写目标绑定到本地配置（备用，正常由 portal-ui 分组/会话参数决定）→ 清 c-diskless 本地缓存/刷盘 → 执行系统重启；
  - `reboot` / `shutdown`（通用，供维护「先关机再提交」使用）。
  - 结果仍用既有 `command_result` 事件回传（portal-ui 历史可见）。
- **c-diskless**：
  - `/health`、`/api/status` 增加 `session_id/rp/maintenance`（来自挂载响应）；
  - 维护模式（由 disklessd 响应字段下发）：本地关机不主动 DELETE（即便调了服务端也 409 保留）；在 `GracefulExit` 时仍刷完待写块；
  - 目标 `image@rp` / rp 变化或会话重建时清空本地 LRU 读缓存（否则会读到旧块）；
  - 本机 `/api/reset` 在维护模式返回 409，避免维护机位误清差分。
- **补丁下发联动**（"后续可以通过补丁下发软件进行执行"）：
  - 安装类改动：IDC 补丁（zip/配置）→ portal-ui `/api/patches/config` → 维护机位 c-patcher 应用到 `applied/<patchID>/`（落在会话差分）→ 管理员在 c-ui/portal-ui 提交为新还原点 → 下发切换重启。补丁因此自动进入下一版母盘，不需要重做镜像。
  - 可选自动化（P2）：补丁清单增加 `commit_restorepoint: true` 字段；c-patcher 应用成功并上报后，维护机位 c-guardian 调 `commit_restorepoint` 自动打点（仍不自动切 current，由管理员发布）。
  - 还原点切换/回滚属于控制指令，走 portal-ui `/api/commands` + SSE（即时）而不是 c-patcher（默认 1h 轮询、只会解压文件）；多机批量下发复用 clientmgrd 指令历史与状态。

## 8. 多机运行

- **同镜像多机位**：还原点是镜像级共享版本；每个机位会话记录自己 pin 的 `rp`。A 机位提交后只有 A 重绑到新 rp；B 机位继续旧 rp（内容与体验不变）。管理员切换 current/分组绑定后，B 重启即用新 rp，未重启前仍是旧 rp，portal-ui 列表可见差异。
- **并发**：同镜像提交串行（镜像级锁）；提交持会话写锁仅覆盖单块复制（毫秒级），其他机位读写不受影响；不同镜像互不阻塞。
- **批量下发**：按分组/机位分批；指令通过 `clientmgrd` 队列持久化，离线机位下次上线仍会收到（或直接下次开机由 `/api/diskless/auth` 的绑定切换到新 rp 生效）；portal-ui 展示逐台结果。
- **多门店/分机部署**：portal-ui 与 disklessd 仍是一对一 HTTP（`NETBAR_DISKLESSD_URL`）；还原点数据只存本店无盘服务器，不同门店各自维护；跨店同步还原点列为后续扩展。
- **QEMU 多机测试**：现有 `scripts/run-win10-qemu.sh` 直接用本地 overlay，测不到 disklessd 会话；还原点端到端测试需要机位从 disklessd 启动：
  - 新增 `scripts/run-diskless-seats.sh`：启动（或连接）带数据的 disklessd（HTTP/iSCSI）+ N 个 `nbdproxy`（`IQN=iqn.2024-01.netbar:<机位>`）+ N 个 QEMU GUI（OVMF、WHPX、`-display gtk`、`-nic user`，磁盘接各自的 nbdproxy），即多台 Win10 无盘机位（机位 `PC-01/PC-02/PC-03`）；guest 内 c-ui/c-guardian 配置 `portal=http://10.0.2.2:22000`。
  - 验证剧本：PC-01 进维护 → 在 Win10 里新建文件/应用补丁 → c-ui「提交为新还原点」→ PC-01 重启看到新内容 → 设 current/绑定分组 → PC-02 收 `apply_image` 倒计时重启后看到新内容（PC-03 未重启仍是旧 rp）→ 回滚到 `base`/旧 rp 再验证。

## 9. 一致性、失败与安全

- 提交原子性：块文件先临时写+rename，`meta.json` 最后 rename；会话重绑原子写 meta；启动扫描清理未完成 RP/补全重绑。
- 回滚永不破坏数据：只改指针；误切可再切回；删除只允许叶子且非在用。
- 客户端缓存失效：c-diskless 在 rp/会话变化时清缓存；服务端清 `r:/o:/b:` 对应缓存。
- 权限与审计：portal-ui 全部操作要求 `manager` 角色（复用 `Require`），并写事件（谁在何时对哪个镜像/机位做了什么、备注/补丁号）；维护令牌一次性/限时；disklessd 写接口默认仅内网可达并在 P1 加 MachineSign/token。
- 防误操作：普通会话不可直接提交（必须先进维护）；提交前提示「建议先关机」；发布（设为当前/批量重启）与创建分离，并显示受影响机位数量与在线状态。

## 10. 验证计划

| 层级 | 内容 |
|---|---|
| 单测（disklessd） | 链式读取覆盖顺序、提交重绑（内容不变）、切换 current 后旧会话 pin 不变、回滚、维护会话拒绝 reset/delete、复用规则、删除保护、崩溃恢复（`rebasing_to`/半写 RP）、缓存失效 |
| HTTP e2e（`tests/disklessd/e2e.sh` 或新增 `restorepoint-e2e.sh`） | 探针镜像：会话 A 写块 → 标记维护 → 提交 rp1 → 新会话 B 读到新块、既有非维护会话 C 仍读旧块 → `activate base` → 新会话 D 读旧数据 → 再 `activate rp1` → 删除保护/删 rp；兼容性：无 RP 时旧接口行为不变 |
| portal-ui | 代理与鉴权单测/e2e（非管理员 401/403、事件落库、分组 `image@rp` 校验、rollout 指令下发）、页面按钮静态/交互检查 |
| 客户端 | c-guardian 新 action 单测；c-diskless 维护模式/缓存失效单测；c-ui 维护横幅/提交/倒计时在 QEMU Win10 内实测截图 |
| QEMU 多机 | `scripts/run-diskless-seats.sh` 启动 2–3 台 GUI 机位：维护提交、切换重启、未重启机位保持旧版、回滚，全程抓屏记录 |
| 回归 | `tests/disklessd/unit.sh`、`vm-test.sh`（探针+真实母盘）、`scripts/e2e.sh`、`tests/run-all.sh` 全部通过；现有镜像（win10-x64 等）无需迁移 |

## 11. 里程碑拆分（v0.7.0）

| 阶段 | 内容 | 交付物 |
|---|---|---|
| P0 存储与接口 | disklessd 还原点链存储、提交/切换/删除/维护会话 API、`image@rp` 挂载规则、原子写+崩溃恢复、单测/HTTP e2e | `y-server/disklessd/internal/server`（新文件 `restorepoint.go` 等）+ 测试 |
| P0 门户操作 | portal-ui 无盘页母盘/还原点/维护/下发区 + 代理端点（manager 鉴权 + 审计事件）+ 分组 `image@rp` + overview 扩展 | `internal/backend`、`renderer`、`tests/portal-ui` |
| P1 客户端联动 | c-ui 维护面板（横幅/提交/放弃/重启倒计时）、c-guardian `maintenance/commit_restorepoint/apply_image/reboot/shutdown`、c-diskless 维护不丢差分/缓存失效/健康字段 | `c-ui`、`c-guardian`、`c-diskless` 及测试 |
| P1 补丁联动与验证 | IDC 补丁→维护机位→提交还原点流程文档化；`scripts/run-diskless-seats.sh` 多机 QEMU 验证；文档更新（`DISKLESS-CONFIG.md`、`DISKLESS-VM-TEST.md`、`README.md`） | 脚本、实测记录 |
| P2 后续 | 补丁自动打点（`commit_restorepoint`）、还原点链合并/导出 raw 固化、保留策略自动清理、跨店还原点同步（IDC 分发） | 另立项 |

## 12. 与其他 v0.7.0 规划项的关系

- 依赖现有能力：portal-ui 指令通道/SSE、c-guardian/c-patcher、disklessd 块协议与 NBD/QEMU 测试链路。
- 与 TODO.md v0.7.0 其他条目（公安身份、真实支付、会员折扣/密码、自助下机、收藏列表、NSIS 细化、封面缓存）无耦合，可独立排期；建议 P0 先落地「disklessd + portal-ui」形成可演示闭环，再补客户端界面与多机 QEMU 实测。
