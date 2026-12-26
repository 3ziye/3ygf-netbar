# y-server-resource-layer3 · 游戏资源门店缓存层

## 定位

部署在网咖本地服务器的**游戏资源三层分发程序**：从 IDC 下载整包游戏资源 zip 与启动配置到门店服务器；多家门店/节点之间经 HTTP P2P 互传分块，降低 IDC 出口压力；并周期把每个游戏的更新进度上报给 IDC 的「IDC → 分发」页面。

三层定位：IDC 源站（第一层）→ `y-server-resource-layer3` 门店服务端缓存（第二层，本程序）→ 客户机 `patcher`（第三层；设计见 `docs/PATCH-SERVICE.md`）。

## 构建与运行

```bash
cd 3zy-server/y-server-resource-layer3
go build -o bin/y-server-resource-layer3.exe ./cmd/layer3d

./bin/y-server-resource-layer3.exe   # 读取同目录 y-server-resource-layer3.json（或 -config <文件>）：addr/idc/server-id/secret/name/peers/data/chunk/poll/report/db/dsn
```

- `peers`（`y-server-resource-layer3.json` 内；逗号分隔字符串）：其他 `y-server-resource-layer3` 节点地址。节点用 `GET /api/ping` 互相发现整包归属，优先从对端取分块，失败回落 IDC。
- `chunk`：建议本地分块大小（MB）。IDC manifest 提供 `chunk_size` 时以 IDC 为准。
- `dsn`：MySQL DSN（非空优先）；默认 SQLite `data/layer3d.db`（`db`）。
- `poll` / `report`：拉取游戏 manifest 与上报进度的间隔（秒）。
- 版本来自 `3zy-server/y-server-resource-layer3/VERSION`（构建时内嵌，`GET /health` 返回 `version`）。

## 接口

本节点 HTTP 服务：

- `GET /health`：运行状态 + 全部本地游戏进度。
- `GET /api/ping`：P2P 自描述，返回 `packages: ["<gameID>@<hash>", ...]`。
- `GET /api/piece/{gameID}/{idx}?chunk=N`：从本节点缓存的 zip 切出第 `idx` 块。
- `POST /api/retry`：把 `failed` 进度重置为 `pending` 并立即触发一次异步拉取。无 body / `{}` 重试全部失败游戏；`{"game_id":"<id>"}` 只重试该游戏。返回 `{"ok":true,"retried":N}`。

依赖的 IDC 接口：

- `POST /api/server/login`：服务端登录换取令牌。
- `GET /api/game-packages/config`：拉取游戏整包 manifest（整包 hash/大小/启动配置）。
- `GET /api/files/{id}`：HTTP Range 分块下载文件。
- `POST /api/server/game-progress`：上报进度（`X-Server-Token`）。

## 同步流程

1. 登录 IDC → 拉取游戏整包 manifest（含资源编码 `code`）→ 并发 ping 对端构建 `gameID@hash → 对端` 索引。
2. 逐包处理：已安装且 hash 一致则跳过；hash 变化时清掉旧断点状态。
3. 分块下载（优先对端，失败回落 IDC Range），写入 `.part` 文件并记录已完成分块，支持断点续传。
4. 写完后关闭 `.part` → 校验整包 SHA-256 → 提升为 `cache/<gameID>.zip`（同时作为 P2P 源）→ 解压到 `games/<safeID>/`。
5. 自动定位 zip 内第一个 exe（含一级子目录）并写 `launch.json`（`exe`/`args`/`work_dir`）。
6. 进度（状态、百分比、来源 `idc|peer`、分块进度、错误、资源编码 `game_code`）持久化到 SQLite，并周期分批上报 IDC。

## 验证记录（2026-12-07）

- 节点 A 从 IDC 下载 9.3MB 游戏整包，切 3 块×4MB，`chunk_done=3/3`，整包 hash 校验通过，解压出 `Game.exe` 并生成 `launch.json`。
- 节点 B `-peers` 指向 A；3 个包全部 `source=peer` 下载完成，`downloads_from.peer=5`，IDC `/api/server/game-progress` 收到 server-01 / server-02 的全部进度。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
