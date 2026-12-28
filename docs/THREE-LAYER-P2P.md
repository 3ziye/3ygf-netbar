# 三层更新与 IDC 中继 P2P 整体流程（THREE-LAYER-P2P）

> 本文档说明游戏资源从 IDC 上传、下发到门店服务端（`portal-ui` + `resource-layer3d`）、门店节点之间经 **IDC 中继 server** 做 P2P 分块传输、再到客户端虚拟盘映射的完整链路，以及对应的测试、e2e 与验证记录。
> 示例游戏为 `games/minesweeper`（Go + Wails 扫雷，打包产物 `games/minesweeper/dist/minesweeper.zip` 包含 `minesweeper.exe` 与 `minesweeper.json`）。

## 1. 总体架构

```text
                         ┌──────────────────────────────────────────────┐
                         │            y-IDC（第一层 · 源站 + 中继）        │
                         │  /api/resources           资源上传（整包 zip）  │
                         │  /api/manifest            资源/菜单清单         │
                         │  /api/game-packages/config 游戏整包 manifest    │
                         │  /api/files/{id}          HTTP Range 下载       │
                         │  /api/server/relay/*      P2P 中继 server       │
                         │  /api/server/game-progress 进度上报/查询        │
                         └───────▲───────────────────────────▲──────────┘
             announce / peers / piece     │                            │
             (HTTP 中继，无需门店间直连)   │                            │
        ┌────────────────────────────────┴──────────────┐
        │                                               │
┌───────┴─────────────────────────┐      ┌──────────────┴──────────────────────┐
│ 门店 A（第二层 · portal-ui A）    │      │ 门店 B（第二层 · portal-ui B）         │
│  ├─ portal-ui  :19601 看板/门户  │      │  ├─ portal-ui  :19602 看板/门户        │
│  └─ resource-layer3d :19620     │      │  └─ resource-layer3d :19621           │
│     cache/<id>.zip (P2P 分块源)  │      │     cache/<id>.zip ← 经 IDC 中继取块   │
│     games/<safeID>/ + launch.json│      │     games/<safeID>/ + launch.json      │
└───────┬─────────────────────────┘      └──────────────┬──────────────────────┘
        │ 解压到门店共享游戏目录 / 共享镜像                 │
        ▼                                               ▼
┌──────────────────────────────────────────────────────────────────────────┐
│ 客户机（第三层）：c-patcher 增量补丁；无盘虚拟盘映射                        │
│   c-diskless ──HTTP 块协议──▶ disklessd (iSCSI target :13660 / PXE)        │
│   c-diskless 本机 iSCSI target（iqn.2024-01.netbar:c-diskless）暴露虚拟盘  │
└──────────────────────────────────────────────────────────────────────────┘
```

```mermaid
flowchart LR
  U[上传扫雷 zip<br/>minesweeper.exe + minesweeper.json] --> IDC[(y-IDC<br/>源站 + P2P 中继 server)]
  IDC -->|1. manifest + Range 分块| A[门店 A<br/>portal-ui A + layer3d A]
  A -->|2. announce 整包 id@hash| IDC
  IDC -->|3. peers 查询 / relay piece 代理| B[门店 B<br/>portal-ui B + layer3d B]
  A -.->|被中继的 /api/piece 分块| IDC
  B -->|4. 解压 + launch.json| BG[games/&lt;safeID&gt; 共享目录]
  A --> AG[games/&lt;safeID&gt; 共享目录]
  BG --> C[客户机<br/>c-diskless 虚拟盘映射]
  AG --> C
  C <-->|HTTP 块 / iSCSI 虚拟盘| DSK[disklessd 会话与 iSCSI target]
  A -->|5. 进度上报| IDC
  B -->|5. 进度上报| IDC
```

### 节点职责

| 层级 | 组件 | 职责 |
| --- | --- | --- |
| 第一层 | `y-IDC` | 资源中心：接收游戏整包上传、生成 `/api/game-packages/config` manifest、提供 Range 下载（`GET /api/files/{id}`）、接收进度上报；**同时充当门店节点间的 P2P 中继 server**（`relay/announce`、`relay/peers`、`relay/piece`、`relay/status`）。 |
| 第二层 | `y-server/resource-layer3d` | 门店缓存层：登录 IDC → 拉取 manifest → 分块下载（直连 `peers` → IDC 中继 → IDC Range）→ 断点续传 → SHA-256 校验 → `cache/<id>.zip`（作为 P2P 分块源）→ 解压到 `games/<safeID>/` → 自动定位 exe 写 `launch.json` → SQLite 记录并周期上报 IDC；向 IDC 中继注册自己持有的整包。 |
| 看板/门户 | `y-server/portal-ui` | 通过 `layer3` 地址读取 `resource-layer3d /health` 展示「游戏分发」进度（含 `source=relay`），并在 `/api/overview` 的 `resource-layer3d` 块汇总 `progress_total/done/failed/node_id`。 |
| 第三层 | `y-client/nbclient/c-patcher`、`c-diskless` | 增量补丁由 `c-patcher` 负责；无盘客户机经 `c-diskless` 挂载 `disklessd` 会话并暴露本机 iSCSI 虚拟盘（`iqn.2024-01.netbar:c-diskless`），把门店分发的游戏目录/母盘映射到客户机。 |

## 2. 扫雷游戏整包（示例资源）

`games/minesweeper` 使用 **Go + Wails v3**：

- Go 实现全部扫雷逻辑（首次点击安全、洪泛翻开、插旗、胜负判定）与 HTTP API（`/api/state`、`/api/new`、`/api/reveal`、`/api/flag`）；
- Wails 原生窗口通过 `//go:embed all:renderer` 加载 `renderer/`（`index.html`、`styles.css`、`app.js`）；
- 构建打包：`bash games/minesweeper/package.sh` → `bin/minesweeper.exe` 与 `dist/minesweeper.zip`。

zip 根目录仅包含游戏执行程序与游戏配置：

| 文件 | 说明 |
| --- | --- |
| `minesweeper.exe` | 游戏执行程序（Windows；Wails 桌面版，内嵌前端） |
| `minesweeper.json` | 游戏配置：`title`、`rows`、`cols`、`mines`、`width`、`height`（`addr` 仅 `!wails` 无界面调试使用） |

上传到 IDC 有两种方式：

- **IDC 管理端**：资源中心 → 游戏与菜单 → 「＋ 上传游戏 / 资源」，启动方式选「桌面游戏（上传本地游戏包）」，所属平台选 Windows / Linux / macOS，填写名称、版本、分类后上传 zip；编辑资源时也可改所属平台。网页游戏选「网页游戏」并填地址，平台保持「网页 / 不限」。
- **接口**（`POST /api/resources`，`multipart/form-data`）：

```bash
curl -s -X POST \
  -F kind=game -F name=扫雷 -F version=0.2.0 -F category=网吧游戏 \
  -F code=GAME-MINESWEEPER -F platform=windows -F launch_type=file \
  -F file=@games/minesweeper/dist/minesweeper.zip \
  http://127.0.0.1:19000/api/resources
```

> 在 Windows Git Bash 下 `curl -F` 传中文表单值可能按本地编码发送而乱码，可改用英文测试值、浏览器表单，或用 Python `http.client` 构造 UTF-8 multipart。

**所属平台 `platform`** 取值 `windows` / `linux` / `mac`（`win`/`win32`/`win64`/`macos`/`darwin`/`osx` 等别名自动归一化，未知值返回空；`kind=game/app` 的本地包未填时默认 `windows`，网页条目为空）。字段贯穿 IDC 的 `Resource` / `MenuEntry` / `GamePackageItem` / `GameProgress`、layer3d 的 `sync_progress.platform`、portal-ui「游戏分发」的平台列，以及 c-ui 卡片与详情的平台标签。

IDC 只在 `kind=game && launch_type != url` 时把资源纳入 `/api/game-packages/config` 的 `packages[]`（`id`/`code`/`name`/`version`/`hash`/`size`/`platform`/`launch_args`/`launch`），并建议 `chunk_size = 4MB`。`resource-layer3d` 解压后若 manifest 未给出 `launch.exe`，会自动在安装目录（含一级子目录）找第一个 `.exe`，写入 `launch.json`：

```json
{
  "exe": "minesweeper.exe",
  "args": "",
  "work_dir": ""
}
```

## 3. IDC 中继 P2P 协议

门店节点之间不要求互相可达：**IDC 作为 P2P 中继 server**，节点只与 IDC 通信即可完成节点间分块传输。

| 接口 | 鉴权 | 说明 |
| --- | --- | --- |
| `POST /api/server/relay/announce` | `X-Server-Token` | 节点上报自身信息：`{"server_id":"layer3-01","addr":"http://127.0.0.1:19220","packages":["<gameID>@<hash>"]}`。IDC 登记/覆盖该节点目录（内存）。 |
| `GET /api/server/relay/peers?exclude=<server_id>&game=<id\|id@hash>` | — | 返回持有该整包的其他节点列表 `{"ok":true,"peers":[{server_id,addr,packages,updated_at}]}`。 |
| `GET /api/server/relay/piece/{gameID}/{idx}?chunk=N&hash=<hash>&exclude=<server_id>` | — | IDC 按登记目录挑选持有 `gameID@hash` 且不是 `exclude` 的节点（最多尝试 3 个，失败回落下一个），代理其 `GET {addr}/api/piece/{gameID}/{idx}?chunk=N` 并回传分块；响应头 `X-Relay-Node: <server_id>`。无候选返回 `503`，全部失败返回 `502`。 |
| `GET /api/server/relay/status` | — | 节点目录与中继统计：`{"ok":true,"role":"relay","server":"idc","nodes":[...],"relayed_total":N,"by_node":{"layer3-01":M},"last_relay_at":"..."}`。 |

`resource-layer3d` 侧配置（`resource-layer3d.json`）：

| 键 | 默认 | 说明 |
| --- | --- | --- |
| `peer-url` | 由 `addr` 推导（`":19220"` → `http://127.0.0.1:19220`） | 向 IDC 中继注册的本节点可达地址（供 IDC 代理取块），多机部署需写真实地址。 |
| `peers` | 空 | 可选的直连对等节点（逗号分隔 URL）。直连成功时 `source=peer`。 |
| `addr` | `:19220` | 本节点监听地址（`/health`、`/api/ping`、`/api/piece/...`、`/api/retry`）。 |
| `idc` / `server-id` / `secret` | `http://127.0.0.1:19000` / `server-01` / `netbar-secret` | IDC 地址与登录凭据；`announce` 使用登录换取的 `X-Server-Token`。 |
| `chunk` | `4`（MB） | 本地分块大小；IDC manifest 的 `chunk_size` 非 0 时以 IDC 为准。 |
| `poll` / `report` | `10` / `30` | 拉取 manifest / 上报进度的间隔，单位**秒**。 |

分块取数顺序（`fetchChunk`）：

1. 直连 `peers`（若配置且 `/api/ping` 声明持有该 `id@hash`）→ `source=peer`；
2. 经 IDC 中继 `/api/server/relay/piece/...`（发现目录中存在其他节点持有该 `id@hash`）→ `source=relay`；
3. 失败回落 IDC Range（`GET /api/files/{id}`，`Range: bytes=start-end`）→ `source=idc`。

进度记录中 `source` 为实际使用的来源，`downloads_from` 分别统计 `idc` / `peer` / `relay` 的分块数。

### 节点间中继时隙

```mermaid
sequenceDiagram
  participant U as 管理员
  participant IDC as y-IDC（源站+中继）
  participant A as resource-layer3d A (layer3-01)
  participant B as resource-layer3d B (layer3-02)

  U->>IDC: POST /api/resources (minesweeper.zip, kind=game, launch_type=file)
  IDC-->>U: 201 {id, hash, size}
  A->>IDC: POST /api/server/login (layer3-01)
  IDC-->>A: token
  A->>IDC: GET /api/game-packages/config
  IDC-->>A: packages[] {id, hash, size, chunk_size=4MB}
  A->>IDC: GET /api/files/{id} (Range 分块 ×N)
  IDC-->>A: 206 分块
  A->>A: SHA-256 校验 → cache/<id>.zip → 解压 games/&lt;safeID&gt; → launch.json
  A->>IDC: POST /api/server/relay/announce {addr, packages:["id@hash"]}
  A->>IDC: POST /api/server/game-progress (source=idc)
  B->>IDC: GET /api/server/relay/peers?exclude=layer3-02
  IDC-->>B: [{server_id:"layer3-01", addr:"http://...:19220", packages:["id@hash"]}]
  loop 每个未完成分块 idx
    B->>IDC: GET /api/server/relay/piece/{id}/{idx}?chunk=4MB&hash=H&exclude=layer3-02
    IDC->>A: GET /api/piece/{id}/{idx}?chunk=4MB
    A-->>IDC: 分块字节
    IDC-->>B: 分块字节 + X-Relay-Node: layer3-01
  end
  B->>B: SHA-256 校验 → cache/<id>.zip → 解压 → launch.json
  B->>IDC: POST /api/server/relay/announce {packages:["id@hash"]}
  B->>IDC: POST /api/server/game-progress (source=relay)
  A->>IDC: POST /api/server/game-progress
```

## 4. portal-ui 与客户端虚拟盘映射

### portal-ui 展示游戏分发

- `portal-ui.json` 的 `layer3` 指向本门店 `resource-layer3d` 地址（如 `http://127.0.0.1:19220`）。
- 看板「游戏分发」页读取 `layer3d /health` 的 `progress[]`，展示状态、百分比、`platform`（Windows/Linux/macOS）、`source`（`idc` / `peer` / `relay`）、分块进度、安装路径，并支持 `POST /api/retry`（Wails 经 `_bridge/layer-retry` 调用）。
- `GET /api/overview` 的 `blocks[]` 中 `module=resource-layer3d` 汇总 `node_id`、`progress_total`、`done`、`failed`、`online`，用于四块核心业务汇总与联动验证。

### 虚拟盘映射到客户端

```text
门店服务端（resource-layer3d）                        客户机（nbclient）
  games/<safeID>/ + launch.json        c-diskless                               disklessd
        │  （门店共享目录/共享镜像）         │ POST /api/mount {machine_id,image}  │
        └──────────────────────────────▶  ├─▶ POST /api/session ───────────────▶ │ 创建会话/差分盘
                                          │ ◀─ session.id/chunk_size/image_size  │
                                          ├─ HTTP /api/block/{idx} 读写差分       │
                                          ├─ POST /api/flush 批量回写             │
                                          └─ 本机 iSCSI target (127.0.0.1:3260， │
                                             iqn.2024-01.netbar:c-diskless)      │
                                             ▲ OS iSCSI 发起端挂载虚拟盘          │
                                             │            disklessd 同时提供 PXE/iPXE 与 iSCSI target（服务端）
```

- `disklessd` 接受 `POST /api/images`（创建/登记母盘）与 `POST /api/session`（机位挂载会话、差分块、秒级还原）；`c-diskless` 作为客户机侧代理挂载会话，提供本机 HTTP 块接口并暴露本机 iSCSI target，客户机通过系统 iSCSI 发起端得到真实块设备/虚拟盘。
- 游戏整包在门店节点解压到 `games/<safeID>/`（并生成 `launch.json`）后，随门店共享目录/母盘进入客户机可见的虚拟盘；客户机侧通过 `c-diskless` 的虚拟盘映射读取/回写，`flush` 回写差分块，`reset` 秒级还原。
- 验证点（见 `tests/resource-layer3d/p2p-e2e.sh`）：`c-diskless /api/mount` 成功 → 写入 block 3 并 `flush` → 读回一致；`c-diskless /health` 显示 `mounted=true`、`iscsi_addr`/`iscsi_iqn`；`disklessd /health` 显示 iSCSI target 启用；`disklessd /api/status` 会话列表出现该机位与母盘映射。

## 5. 测试与验证

### 5.1 单元测试（`go test ./...`）

- `y-IDC/cmd/y-IDC`：`platform_test.go` 覆盖桌面上传 `platform` 归一化（`Windows` → `windows`）、`/api/game-packages/config` 下发 `platform`、`PATCH` 更新/空值不覆盖、未知平台回落 `windows`、网页条目保留平台但不进包清单；`y-IDC/protocol/platform_test.go` 覆盖 `NormalizePlatform` 别名。
- `y-server/resource-layer3d/internal/layer`：`store_test.go` 的 `TestProgressPlatformRoundTrip` 覆盖 `sync_progress.platform` 往返与 upsert 刷新。
- `y-IDC/cmd/y-IDC`：`relay_test.go`
  - `TestRelayAnnounceAndPeers`：鉴权（错误 token 401）、地址校验（400）、重复包去重、按 `game` / `game@hash` 查询、`exclude` 排除、再次 announce 覆盖包列表；
  - `TestRelayPieceProxyAndFallback`：中继代理返回分块与 `X-Relay-Node`、首个节点失败自动回落下一个、全部失败 502、无候选 503、坏 `idx` 400、状态统计 `relayed_total/by_node/last_relay_at`。
- `y-server/resource-layer3d/internal/layer`：`relay_test.go`
  - `TestRelayP2PFlow`：节点 A 从 IDC Range 下载（`source=idc`，`downloads_from.idc=N`）并写 `launch.json`、announce `id@hash`；节点 B 无直连 `peers`，全部分块经 IDC 中继（`source=relay`，`downloads_from.relay=N`、`idc=0`），解压校验通过并注册到中继目录。
  - `TestRelayFallbackToIDC`：中继对端故障时回落 IDC Range（`source=idc`、`downloads_from.relay=0`）。
- `games/minesweeper`：`game_test.go`（首次点击安全、插旗、踩雷、通关、配置校验）与 `handler_test.go`（HTTP API / 静态页）。
- 运行：`bash tests/y-IDC/unit.sh`、`bash tests/resource-layer3d/unit.sh`、`cd games/minesweeper && go test ./...`。

### 5.2 Live 栈 e2e（`tests/resource-layer3d/e2e.sh`）

针对已经运行的服务（默认 `RESOURCE_LAYER3D_URL=http://127.0.0.1:19220`、`IDC_URL=http://127.0.0.1:19000`）：

```bash
# 由 scripts/e2e.sh 启动完整栈后可运行；也可指向任意已运行的 IDC + layer3d
RESOURCE_LAYER3D_URL=http://127.0.0.1:19220 IDC_URL=http://127.0.0.1:19000 \
  bash tests/resource-layer3d/e2e.sh
```

检查项：`/health`、`/api/ping`、IDC 中继状态接口、`relay_server` 匹配、生成 >4MB 多分块游戏 zip 上传 IDC、等待 layer3d 同步完成（`done`、100%、`chunk_done==chunk_total`）、`/api/ping` 列出 `id@hash`、解压产物与 `launch.json`（`exe=e2e-game.exe`）、IDC 中继目录登记该节点；完成后删除临时资源。

### 5.3 全流程独立 e2e（`tests/resource-layer3d/p2p-e2e.sh`）

脚本在隔离端口（IDC `19600`、layer3d A/B `19620/19621`、portal-ui A/B `19601/19602`、disklessd `19605`、c-diskless `19610`；iSCSI `13660/13661`）启动临时进程（二进制复制为 `p2pidc.exe`/`p2pl3a.exe`… 便于退出清理），数据目录位于 `.run/p2p-e2e-<pid>/`，退出自动清理：

```bash
bash tests/resource-layer3d/p2p-e2e.sh
# 调试：KEEP_P2P=1 保留临时进程与目录
KEEP_P2P=1 bash tests/resource-layer3d/p2p-e2e.sh
```

覆盖的完整流程（18 项检查）：

1. 构建临时 `y-IDC` / `resource-layer3d` / `portal-ui`（`!wails` 后端）/ `disklessd` / `c-diskless`。
2. 使用 `games/minesweeper/dist/minesweeper.zip` 上传到 IDC（若未构建则回退生成同结构测试 zip 并 `SKIP`）。
3. 门店节点 A（`portal-ui A` + `layer3d A`）从 IDC 下载：`source=idc`，全部 2 个 4MB 分块来自 IDC，解压 `minesweeper.exe` + `minesweeper.json` 并写 `launch.json(exe=minesweeper.exe)`，向 IDC 中继登记 `id@hash`。
4. 门店节点 B（`portal-ui B` + `layer3d B`，`peers` 为空）经 IDC 中继 P2P 下载：`source=relay`，`downloads_from.relay=2`、`downloads_from.idc=0`；IDC 中继统计 `relayed_total>=2`、`by_node.layer3-01=2`、节点 B 已注册；同样解压并生成 `launch.json`。
5. `portal-ui A/B` 的 `/api/overview` 中 `resource-layer3d` 块 `online=true`、`node_id=layer3-01/02`、`done>=1`。
6. 虚拟盘映射到客户端：`c-diskless` 挂载 `disklessd` 会话、块写入/回写/读回一致、本机 iSCSI 虚拟盘启用（`127.0.0.1:13661`）、`disklessd` iSCSI target 启用（`127.0.0.1:13660`）、`disklessd` 会话列表出现 `E2E-P2P-CLIENT` / `p2p-img`。

### 5.4 性能基准（`benchmarks/p2p`）

`bash benchmarks/p2p/p2p-bench.sh` 在隔离端口（IDC `19700`、layer3d `19720`/`19721`/`19722`，见 [PORTS.md](PORTS.md)）临时启动 IDC + 三个节点，对 16MB / 64MB 随机负载整包分别测量 `idc`（节点 A 直连 IDC Range）、`relay`（节点 B 经 IDC 中继）、`peer`（节点 C 直连节点 A）三种来源的端到端同步耗时与吞吐，并核对 `source` / `downloads_from` / 中继 `relayed_total`。2026-12-28 本机回环实测 64MB（16 块）`wall_s`：`idc` 2.395s（26.7 MB/s）、`relay` 1.520s（42.1 MB/s）、`peer` 1.619s（39.5 MB/s），全部 `ok=1`、`FAIL=0`；脚本口径、限制与完整结果见 [benchmarks/p2p/README.md](../benchmarks/p2p/README.md)。

### 5.5 实测记录（2026-12-28，Windows 11 + Git Bash）

- `games/minesweeper`：`go test ./...` 通过；`bash package.sh` 生成 `minesweeper.exe`（12,277,248 B）、`minesweeper.json`（142 B），zip（deflate）后 5,005,073 B。
- `y-IDC/cmd/y-IDC` 与 `resource-layer3d/internal/layer` 单元测试全部 `ok`。
- `tests/resource-layer3d/p2p-e2e.sh`：`PASS=18 FAIL=0 SKIP=0`；扫雷 zip 上传 IDC 后按 4MB 切 2 块：
  - 节点 A：`source=idc`，`downloads_from.idc=2`，`downloads_from.relay=0`；
  - 节点 B：`source=relay`，`downloads_from.relay=2`，`downloads_from.idc=0`；
  - IDC 中继：`relayed_total=2`，`by_node.layer3-01=2`，`nodes` 同时包含 `layer3-01`/`layer3-02`；
  - portal-ui A/B `/api/overview` 均显示 layer3d `done>=1`；
  - 虚拟盘块写入/回写/读回一致，iSCSI target 与会话映射均符合预期。
- `tests/resource-layer3d/e2e.sh`（指向临时栈 `IDC=19600`、`L3A=19620`）：`PASS=10 FAIL=0 SKIP=0`。
- 本机全链路复测（IDC `:19000`、layer3d `:19220`、portal-ui `:19001`）：
  - IDC 通过 `POST /api/resources` 上传扫雷整包（`code=GAME-MINESWEEPER`、`name=扫雷`、`platform=windows`、`launch_type=file`、`category=网吧游戏`、`size=5005073`），`GET /api/game-packages/config` 的 `packages[]` 含 `platform=windows`；
  - layer3d `/health` 的 `progress[0]` 为 `game_name=扫雷`、`platform=windows`、`status=done`、`percent=100`、`source=idc`、`chunk_done=2/2`，`relay_announced` 含该包 `id@hash`；
  - portal-ui `/api/overview` 的 `resource-layer3d` 块 `online=true`、`progress_total=1`、`done=1`、`failed=0`，看板「游戏分发」显示扫雷任务与平台列；`/api/bootstrap` 的 `games/menu` 中「网吧游戏」条目含 `platform=windows`；
  - c-ui「游戏大全 → 网吧游戏」显示「扫雷」卡片与 `Windows` 平台标签（详情 badges 同样展示平台）。
  - 收银端（cashier `:19300`）内容区滚动隔离与动态分页：`body` `overflow:hidden`、内容区 `overscroll-behavior:contain` 且隐藏滚动条，订单/现场服务/交接班按窗口高度计算每页行数；1024×680 与 1360×900 下各页签 `documentElement.scrollHeight == innerHeight` 且 `main.scrollHeight == main.clientHeight`（无滚动条）。

## 6. 排查要点

| 现象 | 检查 |
| --- | --- |
| 节点 B 仍从 IDC 下载（`source=idc`） | IDC `/api/server/relay/status` 是否已有节点 A 的 `id@hash`；节点 A `/health` 的 `relay_server` 是否为 IDC 地址；`peer-url` 是否为 IDC 可访问地址。 |
| `announce` 返回 401 | IDC `server-secrets` 是否包含节点 `server-id:secret`；节点是否已登录成功。 |
| 中继 `piece` 返回 503 | 没有其他节点持有该 `id@hash`（或 `exclude` 把唯一节点排除了）。 |
| 中继 `piece` 返回 502 | 目标节点 `/api/piece` 不可达或 `cache/<id>.zip` 尚未提升（同步未完成）。 |
| 同步后找不到游戏文件 | 查看 `layer3d /health` 的 `progress[].install_dir`（已规范为绝对路径）与 `error` 字段；`launch.json` 由 `resource-layer3d` 写入。 |
| 客户机虚拟盘未挂载 | `c-diskless /health` 的 `mounted`/`session_id`；`disklessd` 会话是否存在；iSCSI 端口是否冲突。 |

## 7. 相关文档

- [docs/ARCHITECTURE.md](ARCHITECTURE.md) — 模块划分与架构总览
- [docs/RUNNING.md](RUNNING.md) — 本机启动与端口
- [docs/GAME-RESOURCE-FORMAT.md](GAME-RESOURCE-FORMAT.md) — 资源格式与上传字段
- [docs/PORTS.md](PORTS.md) — 端口总览（默认端口、中继/节点、测试与基准隔离端口）
- [benchmarks/p2p/README.md](../benchmarks/p2p/README.md) — 三层更新 P2P 性能基准与实测结果
- [docs/DISKLESS.md](DISKLESS.md) / [docs/DISKLESS-CONFIG.md](DISKLESS-CONFIG.md) — 无盘服务与引导代理
- [y-server/resource-layer3d/README.md](../y-server/resource-layer3d/README.md) — 门店缓存节点说明
- [y-IDC/README.md](../y-IDC/README.md) — IDC 接口说明
- [games/minesweeper/README.md](../games/minesweeper/README.md) — 扫雷游戏构建与打包
