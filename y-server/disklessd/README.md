# y-server/disklessd（无盘服务 disklessd）

## 定位

独立的**无盘服务器**程序（后续部署到与门店服务器分离的机器）：母盘只读共享、每顾客机独立差分回写、秒级还原、挂载前机位授权。Go 实现，替代原 `y-server/disklessd` 的 C++ 骨架（骨架仅有授权校验，未实现存储）。

顾客机侧驱动与守护程序由 `y-client` 提供；本模块只承担服务端部分。真正的块设备级 PXE/iSCSI 引导不在本程序内（引导代理通过本模块的 HTTP 块协议读写盘块）。

## 存储模型

- **母盘**：`data/images/<name>.img` 原始镜像文件，只读共享，按固定分块（默认 4MB）被机位按需读取。
- **差分盘**：每台顾客机一个 `data/sessions/<sid>/` 目录，`meta.json` 记录机位/母盘/脏块清单，`<idx>.bin` 是该机位写过的块。读请求优先命中差分块，未命中回落母盘。
- **秒级还原**：清空某会话的差分块即可，母盘不动。
- **重启恢复**：服务重启后自动扫描会话目录重建索引，机位状态不丢。

## 构建与运行

```bash
cd y-server/disklessd
go build -o bin/disklessd.exe ./cmd/disklessd

./bin/disklessd.exe   # 读取同目录 disklessd.json（addr/portal/data/chunk/strict-auth），或 -config <文件>
```

- `portal`（`disklessd.json`）：portal-ui 地址；挂载会话前调用 `POST /api/diskless/auth?machine_id=` 校验机位授权，返回里带顾客机分组指定的 `disk_image`。
- `strict-auth`：portal-ui 不可达时是否拒绝挂载（默认拒绝；本机单测可关）。
- 无数据库：母盘与会话状态全部落在 `data` 目录的文件里。版本见 `VERSION`（`/health` 的 `version`）。

## API

- `GET /health`：运行状态 + 母盘/会话数量。
- `GET /api/status`：母盘与会话全量概要。
- 母盘管理：
  - `GET /api/images`：列表（名称/大小/分块数）。
  - `POST /api/images`：`{"name":"win11-lab","size_gb":64}` 建空白稀疏母盘；或 `{"name":"...","source":"D:\\img\\win11.img"}` 从本机文件导入。
  - `DELETE /api/images/{name}`：删除（有机位在使用时拒绝）。
  - `GET /api/image/{name}/chunk/{idx}`：母盘只读直读（更新代理/超级客户端用）。
- 会话（机位挂载 / 差分回写）：
  - `POST /api/session`：`{"machine_id":"PC-01","image":""}` → 授权校验 → 选母盘（请求指定 > 分组 disk_image > 首个母盘）→ 建/复用会话，返回 `session.id` 与分块大小。
  - `GET /api/session/{sid}/chunk/{idx}`：读块（差分优先，回落母盘）。
  - `POST /api/session/{sid}/chunk/{idx}`：写块（原始字节体），落为差分块。
  - `POST /api/session/{sid}/reset`：秒级还原（清差分块）。
  - `DELETE /api/session/{sid}`：解除挂载。
  - `GET /api/sessions`：会话列表（机位/镜像/脏块数/回写量）。

## 约定

- 授权链路与其他模块一致：disklessd → portal-ui → （演示版只校验格式与分组；生产接计费/授权体系）。
- 网关、监控、审计不属于本模块。
- 部署：独立机器上运行，`-portal` 指向门店服务器（或中心）地址；门店服务器侧在 portal-ui 里通过 `disklessd` 端点探活（默认 `http://<无盘机>:9105/health`，支持环境变量覆盖）。

## TODO

统一待办见 [TODO.md](../TODO.md)；现状盘点、差距分析与分阶段规划见 [`docs/DISKLESS.md`](../../docs/DISKLESS.md)；配置与部署实践（含 Windows/Linux/macOS 支持说明）见 [`docs/DISKLESS-CONFIG.md`](../../docs/DISKLESS-CONFIG.md)。
