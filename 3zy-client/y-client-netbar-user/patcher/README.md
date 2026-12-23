# patcher · 客户端补丁服务

## 定位

部署在顾客机上的常驻 Go 程序：周期（默认每小时）经门店服务端 `portal` 拉取 IDC 补丁配置；下载已生效但未应用的 zip 补丁，校验 SHA-256 后按需解压/应用；同子网节点通过本地 HTTP P2P 共享补丁 zip，减少对 IDC / 门店上行链路的重复请求。

## 构建与运行

```bash
cd 3zy-client/y-client-netbar-user/patcher
go build -o bin/y-client-netbar-user-patcher.exe ./cmd/y-client-netbar-user-patcher

# 推荐：使用配置文件——exe 同目录 y-client-netbar-user-patcher.json（dist/client/y-client-netbar-user-patcher.exe + y-client-netbar-user-patcher.json）
./bin/y-client-netbar-user-patcher.exe

# 或指定其他配置文件
./bin/y-client-netbar-user-patcher.exe -config /path/to/y-client-netbar-user-patcher.json
```

- `-config`：JSON 配置文件路径，默认 exe 同目录 `y-client-netbar-user-patcher.json`；文件缺失时全部用默认值。
- `portal`：门店服务端地址；`patcher` 只请求 `/api/patches/config` 与 `/api/files/{zipID}`（当前测试环境可直接指向 IDC）。
- `peers`：同子网的其他客户机节点。节点经 `GET /api/ping` 交换 `patchID@hash`；命中则从对端下载 zip。
- `data`：缓存与解压目录（`cache/` 保存 zip 供 P2P 共享，`applied/<patchID>/` 存放解压结果）。
- `db` / `dsn`：SQLite 状态库；生产可切换 MySQL。
- `poll`：配置拉取间隔，默认 `1h`。版本来自 `3zy-client/y-client-netbar-user/patcher/VERSION`（编译内嵌，`GET /health` → `version`）。

## 接口

本节点 HTTP 服务：

- `GET /health`：状态 + 已应用补丁列表。
- `GET /api/ping`：P2P 自描述，返回 `patches: ["<patchID>@<hash>", ...]`。
- `GET /api/patch/{id}`：本节点缓存的补丁 zip。

上游服务端 / IDC 接口：

- `GET /api/patches/config`：生效补丁列表（ID/hash/zipID/effective_at/mode/enabled）。
- `GET /api/files/{zipID}`：下载补丁 zip。

## 应用流程

1. 拉取补丁配置，跳过 `enabled=false` 的条目。
2. SQLite 中 `IsApplied(id, hash)` 已匹配则跳过（同一补丁 hash 变化会触发重新应用）。
3. 并发 ping 各对端；`id@hash` 命中优先从对端取 zip；失败或 hash 不符回落到 portal。
4. 校验整包 SHA-256 → 写入缓存 → 解压到 `applied/<patchID>/`（阻断 zip 路径穿越）→ 记录应用时间、补丁编码（`code`）与目标目录。

## 验证记录（2026-12-07）

- IDC 上传 269 字节测试补丁 zip（`effective_at=2026-12-07T00:00:00+08:00`、`enabled=true`）；配置下发成功。
- 节点 A 启动后直接从 portal 下载并应用：`downloads_from.portal=1`，`applied` 记录 hash 正确，`config/settings.ini` 与 `docs/readme.txt` 解压成功。
- 节点 B `-peers` 指向 A：`downloads_from.peer=1`，经 P2P 应用同一补丁，解压内容一致。

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
