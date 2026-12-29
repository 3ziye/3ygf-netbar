# resource-layer3d · 游戏资源门店缓存层

## 定位

部署在网咖本地服务器的**游戏资源三层分发程序**：从 IDC 下载整包游戏资源 zip 与启动配置到门店服务器；多家门店/节点之间经 HTTP P2P 互传分块，降低 IDC 出口压力；并周期把每个游戏的更新进度上报给 IDC 的「IDC → 分发」页面。

三层定位：IDC 源站（第一层）→ `resource-layer3d` 门店服务端缓存（第二层，本程序）→ 客户机 `c-patcher`（第三层；设计见 `docs/PATCH-SERVICE.md`）。

## 构建与运行

```bash
cd y-server/resource-layer3d
go build -o bin/resource-layer3d.exe ./cmd/resource-layer3d

./bin/resource-layer3d.exe   # 读取同目录 resource-layer3d.json（或 -config <文件>）：addr/idc/server-id/secret/name/peers/peer-url/data/chunk/poll/report/db/dsn
```

- `peer-url`（可选）：本节点对外可达地址（如 `http://127.0.0.1:22004`），用于向 IDC 中继注册；留空时由 `addr` 推导（`":22004"` → `http://127.0.0.1:22004`）。多机部署请填写真实地址。
- `peers`（`resource-layer3d.json` 内；逗号分隔字符串）：可选的直连对等节点地址。节点用 `GET /api/ping` 互相发现整包归属，优先从对端取分块；未配置直连对等节点（或对端不可用）时，经 **IDC 中继** 取分块，仍失败再回落 IDC Range。
- `chunk`：建议本地分块大小（MB）。IDC manifest 提供 `chunk_size` 时以 IDC 为准。
- `dsn`：MySQL DSN（非空优先）；默认 SQLite `data/layer3d.db`（`db`）。
- `poll` / `report`：拉取游戏 manifest 与上报进度的间隔（秒）；每次上报周期也会向 IDC 中继重新注册本节点整包。
- 版本来自 `y-server/resource-layer3d/VERSION`（构建时内嵌，`GET /health` 返回 `version`）。

## 接口

本节点 HTTP 服务：

- `GET /health`：运行状态 + 全部本地游戏进度（含 `relay_server`、`relay_peers`、`relay_announced`、`downloads_from.idc|peer|relay`）。
- `GET /api/ping`：P2P 自描述，返回 `packages: ["<gameID>@<hash>", ...]`。
- `GET /api/piece/{gameID}/{idx}?chunk=N`：从本节点缓存的 zip 切出第 `idx` 块（供直连对端或 IDC 中继代理调用）。
- `POST /api/retry`：把 `failed` 进度重置为 `pending` 并立即触发一次异步拉取。无 body / `{}` 重试全部失败游戏；`{"game_id":"<id>"}` 只重试该游戏。返回 `{"ok":true,"retried":N}`。

依赖的 IDC 接口：

- `POST /api/server/login`：服务端登录换取令牌。
- `GET /api/game-packages/config`：拉取游戏整包 manifest（整包 hash/大小/启动配置）。
- `GET /api/files/{id}`：HTTP Range 分块下载文件。
- `POST /api/server/game-progress`：上报进度（`X-Server-Token`）。
- `POST /api/server/relay/announce`：向 IDC（P2P 中继 server）注册本节点可达地址与已缓存整包（`id@hash`）。
- `GET /api/server/relay/peers`：查询其他门店节点持有的整包。
- `GET /api/server/relay/piece/{gameID}/{idx}?chunk=N&hash=...&exclude=...`：经 IDC 中继拉取分块（响应头 `X-Relay-Node` 指示实际提供节点）。

## 同步流程

1. 登录 IDC → 拉取游戏整包 manifest（含资源编码 `code`）→ 并发 ping 直连对端构建 `gameID@hash → 对端` 索引，并向 IDC 查询中继目录 → 向 IDC 中继注册当前已缓存整包。
2. 逐包处理：已安装且 hash 一致则跳过；hash 变化时清掉旧断点状态。
3. 分块下载：优先直连对端（`source=peer`）→ 经 IDC 中继（`source=relay`）→ 回落 IDC Range（`source=idc`）；写入 `.part` 文件并记录已完成分块，支持断点续传。
4. 写完后关闭 `.part` → 校验整包 SHA-256 → 提升为 `cache/<gameID>.zip`（同时作为 P2P 源）→ 解压到 `games/<safeID>/`。
5. 自动定位 zip 内第一个 exe（含一级子目录）并写 `launch.json`（`exe`/`args`/`work_dir`）。
6. 进度（状态、百分比、来源 `idc|peer|relay`、分块进度、错误、资源编码 `game_code`、绝对安装目录 `install_dir`）持久化到 SQLite，并周期分批上报 IDC；每个包同步完成后立即向 IDC 中继注册。

## 测试

```bash
bash tests/resource-layer3d/unit.sh   # go test ./...（含 IDC 中继 P2P 单元测试）
bash tests/resource-layer3d/e2e.sh    # live 栈：上传 IDC → 本节点同步 → 中继登记（需 IDC 可达）
bash tests/resource-layer3d/p2p-e2e.sh # 独立全流程：临时 IDC + 两门店节点中继 P2P + portal-ui + 客户端虚拟盘
```

三层更新与 IDC 中继 P2P 的整体图示与验证记录见 [docs/THREE-LAYER-P2P.md](../../docs/THREE-LAYER-P2P.md)。

## 验证记录（2026-12-07）

- 节点 A 从 IDC 下载 9.3MB 游戏整包，切 3 块×4MB，`chunk_done=3/3`，整包 hash 校验通过，解压出 `Game.exe` 并生成 `launch.json`。
- 节点 B `-peers` 指向 A；3 个包全部 `source=peer` 下载完成，`downloads_from.peer=5`，IDC `/api/server/game-progress` 收到 server-01 / server-02 的全部进度。

## 验证记录（2026-12-28，IDC 中继 P2P + 扫雷整包）

- `tests/resource-layer3d/p2p-e2e.sh`：`PASS=18 FAIL=0`；`games/minesweeper/dist/minesweeper.zip`（5,005,073 B，4MB 分块 2 块）上传 IDC 后：
  - 节点 A（`layer3-01`）：从 IDC 下载 `source=idc`（`downloads_from.idc=2`），解压出 `minesweeper.exe` + `minesweeper.json` 并生成 `launch.json`；
  - 节点 B（`layer3-02`，`peers` 为空）：经 IDC 中继完成 P2P，`source=relay`（`downloads_from.relay=2`、`downloads_from.idc=0`），IDC 中继统计 `relayed_total=2`、`by_node.layer3-01=2`；
  - 两个门店的 `portal-ui /api/overview` 均显示 `resource-layer3d` 在线且 `done>=1`。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
