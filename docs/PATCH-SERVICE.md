# 补丁服务设计（3zy-client/y-client-netbar-user/patcher · patcher）

> 2026-12-21 工程简化约定：补丁服务**保留代码**，本文档化其设计，近期不新增功能。游戏整包更新由 `y-server-resource-layer3` 三层分发负责（IDC → 门店缓存 → 客户机）；`patcher` 只负责**小体积增量补丁**（配置文件、活动素材、驱动补丁等 zip 包），二者互补不重叠。

## 定位

```
IDC 补丁配置/文件（源头）
        │  GET /api/patches/config · GET /api/files/{zipID}
        ▼
portal（门店代理，:19001）
        │
        ▼
patcher（客户机常驻 Go 服务，默认 :19210）
        │  同网段 P2P：GET /api/ping（patchID@hash）、GET /api/patch/{id}
        ▼
applied/<patchID>/（本机解压结果，游戏/程序按约定目录读取）
```

## 职责边界

- 只拉补丁：不做游戏整包下载（y-server-resource-layer3）、不做客户端自我升级（未来如需，另行立项）。
- 只存脱敏事实：SQLite 记录 `patchID / hash / apply 时间 / code / 目标目录`，不存业务数据。
- 常驻 + 看门狗友好：与 guardian 同模式，进程崩溃不影响计费（无计费职责）。

## 核心流程

1. **拉配置**：每 `-poll`（默认 1h）经 portal 取生效补丁列表，跳过 `enabled=false`。
2. **去重**：SQLite `IsApplied(id, hash)` 已匹配则跳过；同 patchID 但 hash 变化会重新应用。
3. **取包（P2P 优先）**：并发 ping 同网段 peer，命中 `id@hash` 先从 peer 拉取；失败或 hash 不符回退 portal →（必要时）IDC。
4. **校验与应用**：整包 SHA-256 校验 → 写入 `cache/`（供 P2P 分享）→ 解压到 `applied/<patchID>/`（阻止 zip 路径穿越）→ 记录应用时间与 `code`。

## 接口一览

| 方向 | 接口 | 说明 |
| --- | --- | --- |
| 本机 | `GET /health` | 状态 + 已应用补丁列表 |
| 本机（P2P） | `GET /api/ping` | 自描述，返回 `patches: ["<patchID>@<hash>", ...]` |
| 本机（P2P） | `GET /api/patch/{id}` | 取本节点缓存的补丁 zip |
| 上行 | `GET /api/patches/config`（经 portal） | 生效补丁列表 |
| 上行 | `GET /api/files/{zipID}`（经 portal） | 下载补丁 zip |

## 配置

`-config` 默认读 exe 同目录 `y-client-netbar-user-patcher.json`（键与 flag 一一对应，优先级：命令行 > 配置文件 > 默认值）。关键项：`-peer-addr :19210`、`-portal`、`-peers`（逗号分隔）、`-data`、`-db/-dsn`、`-poll`、`-node-id`。

## 已验证

- IDC 上传测试补丁 zip → 配置下发 → 节点 A 经 portal 下载并解压成功（hash 一致）。
- 节点 B 指向 A 作 peer → 经 P2P 取包应用成功，内容一致（`downloads_from.peer=1`）。

## 近期不做（与 TODO.md 一致）

- 差分/二进制补丁（当前整包 zip）；
- 断点续传（小包体积下不必要，大文件走 y-server-resource-layer3）；
- 灰度/按分组下发（如需要，走 portal 客户机分组的补丁过滤字段）。
