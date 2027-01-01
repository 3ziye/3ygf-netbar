# 技术架构（ARCHITECTURE）

> 本文档面向开发者，说明三叶芽的模块划分、通信链路与技术约定。通俗版介绍见 [README](../README.md) 的「架构图 / 架构说明」章节；运行与配置细节见 [docs/RUNNING.md](RUNNING.md)。

## 总览

- 后端：Go 多模块单仓库，根目录 `go.work` 串联全部 Go 模块，每个工程自带 `go.mod`。
- 前端：顾客机、服务端看板与收银台均使用 Wails；IDC 管理后台为内嵌 Vite/React 应用，构建产物 `y-IDC/web/dist` 编译进 Go 二进制。
- 存储：默认 SQLite（纯 Go 驱动，`CGO_ENABLED=0`），各程序配置 `dsn` 即可切换 MySQL；无 Redis/MongoDB。
- 通信：端到端 HTTP/JSON；`portal-ui` 的 `/status` 页面实时展示连接拓扑与连接计数。
- `Makefile` 提供 `make build` / `make test` / `make package` / `make e2e`。

**命名约定**：顶层目录统一以 `y-` 开头（`y-IDC`、`y-server`、`y-client`、`y-mobile`）；`y-server/` 下的常驻服务目录统一以 `d` 结尾（`portal-ui`、`cashierd`、`clientmgrd`、`plugind`、`resource-layer3d`、`disklessd`）；`y-client/` 下为 `nbclient/`（`c-guardian`、`c-patcher`、`c-diskless`、`c-ui`）与 `cashier/`（含 `ui/cashier-ui`）。**每个目录的输出程序名与 JSON 配置文件名均与该目录同名（仅后缀不同）**。

```text
IDC(y-IDC)（资源中心/客户机/收银/无盘/营销）
     ▲
     └── portal-ui 门户中心 + 服务端看板（汇总四块核心业务 /api/overview）
          ├── cashierd           计费收银服务端 ◄── cashier 收银端客户端（不经 portal-ui）
          ├── clientmgrd         客户机管理
          ├── disklessd          无盘系统
          ├── resource-layer3d   游戏软件同步（三层更新分发）
          ├── plugind            补丁与营销（独立，不参与四块汇总）
          └── nbclient           c-guardian / c-patcher / c-diskless / c-ui 顾客机游戏菜单
```

## 目录与模块

| 部分 | 目录 | 输出程序 / 配置 | 说明 |
| --- | --- | --- | --- |
| IDC | `y-IDC` | `y-IDC` / `y-IDC.json` | 唯一 IDC 主程序（内嵌 `y-IDC/web` 管理后台） |
| 服务端 | `y-server/portal-ui` | `portal-ui` / `portal-ui.json` | 门户中心（认证、扫码登录、自动更新、上报、`/api/overview` 四块汇总）+ Wails 服务端看板（主题切换、连接拓扑、四块业务汇总）；`portal` 与 `portal-ui` 合并于此 |
| 服务端 | `y-server/cashierd` | `cashierd` / `cashierd.json` | 上机/下机、按时计费、会员钱包、实名记录、收银 P0/P1 |
| 服务端 | `y-server/clientmgrd` | `clientmgrd` / `clientmgrd.json` | 客户机列表、心跳、远程指令 |
| 服务端 | `y-server/plugind` | `plugind` / `plugind.json` | 补丁配置代理与网吧客户端广告位/营销汇总 |
| 公共 | `common/go` | — | 跨端公共 Go 包（公共模块：SQLite/MySQL 打开逻辑等；后续可扩展 `common/js` 等其他语言） |
| 游戏软件同步 | `y-server/resource-layer3d` | `resource-layer3d` / `resource-layer3d.json` | 三层更新下载、分块续传、节点 P2P（可经 IDC 中继） |
| 无盘 | `y-server/disklessd` | `disklessd` / `disklessd.json` | 只读基础镜像共享、差分回写、还原、机位授权；iSCSI target 与 PXE/iPXE 引导（ProxyDHCP/TFTP/HTTP 脚本） |
| 顾客机 | `y-client/nbclient/c-ui` | `c-ui` / `c-ui.json` | Wails 游戏菜单（锁屏、游戏列表、皮肤、多语言、扫码登录） |
| 顾客机 | `y-client/nbclient/c-guardian` | `c-guardian` / `c-guardian.json` | 本地 API、心跳、防逃单、远程指令、上报 |
| 顾客机 | `y-client/nbclient/c-patcher` | `c-patcher` / `c-patcher.json` | 定时下载补丁、zip 校验解压、P2P 共享 |
| 顾客机 | `y-client/nbclient/c-diskless` | `c-diskless` / `c-diskless.json` | 无盘引导协议代理：HTTP 块协议挂载/读写、读缓存、写合并回写、自动重挂；本机 iSCSI target 虚拟盘供系统发起端接入 |
| 收银台 | `y-client/cashier` | `cashier` / `cashier.json`；`cashier-ui` / `cashier-ui.json` | `cashier`（内嵌收银台网页）与 `y-client/cashier/ui` Wails 界面 |
| 移动端 | `y-mobile` | — | Taro 4 多端工程（微信小程序 / H5 / Capacitor Android 壳）：扫码登录手机确认、门店/机位控制 |
| 工具 | `tools/` | — | `idcspider` 爬虫、`icongen` 图标、`testdata` 测试数据模拟、`winres` 读取各工程 `rc/` 资源生成版本资源 |

## 核心机制（技术细节）

### 上报体系

客户机 `c-guardian` 启动时及每 30 秒向门户中心上报运行机器与客户端版本（`POST /api/agent/machine`）→ 附上来源 IP 转发到 `clientmgrd` 心跳（`POST /api/machines/heartbeat`）→ 门户中心每 `report-interval`（默认 30 秒）向 IDC 上报客户机列表（`POST /api/server/machines`）。服务端看板与 IDC「网吧服务端 → 查看客户机」显示机器名 / IP / 客户端版本 / 状态 / 最后心跳。详见 [docs/REPORTING.md](REPORTING.md)。

### 三层更新与游戏软件同步

`tools/idcspider` 从 4399 与 17yoo.cn 抓取游戏资源到 `tools/spider/`，`./scripts/spider.sh crawl|import|sync`（默认 `sync`）抓取并导入 IDC（按 `code` 幂等）；`resource-layer3d` 负责 IDC → 门店缓存 → 客户端补丁通道的三层分发、分块续传与 P2P 共享；门店节点之间可由 **IDC 作为 P2P 中继 server** 互传分块（`/api/server/relay/*`，无需门店直连）。桌面游戏整包示例见 `games/minesweeper`，资源格式与抓取用法见 [docs/GAME-RESOURCE-FORMAT.md](GAME-RESOURCE-FORMAT.md)，三层更新与中继 P2P 整体流程见 [docs/THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)。

### 客户机分组

每个分组拥有一个无盘系统镜像和有序游戏列表，每台机器最多属于一个分组；客户端 UI 通过 `/api/bootstrap?machine_id=...` 只拿到所属分组的游戏与镜像。

### 技术约定

- 服务端与客户端逻辑为 **Go**（默认 SQLite 兜底，可切换 MySQL；无 Redis/MongoDB）；桌面界面使用 **Wails**（仅负责展示，不承载安全逻辑；本机令牌不暴露给界面）。
- 端到端 HTTP/JSON 通信；门户中心的 `/status` 页面实时展示连接拓扑与连接计数。
- 资源编码 `<前缀>-<8 位可读字符>`（`GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`）跨模块透传。
- 无盘存储、HTTP 块协议代理、iSCSI target（服务端 `disklessd` 与顾客机本机虚拟盘 `c-diskless`，公共包 `common/go/iscsi`）及 PXE/iPXE 引导（ProxyDHCP/TFTP/HTTP 引导脚本）均已实现，详见 `docs/DISKLESS.md`。
- 认证与签名通道设计见 [docs/PORTAL-AUTH.md](PORTAL-AUTH.md)；补丁服务设计见 [docs/PATCH-SERVICE.md](PATCH-SERVICE.md)。

## 相关文档

| 文档 | 内容 |
| --- | --- |
| [docs/RUNNING.md](RUNNING.md) | 本机运行、配置、端口与各程序说明 |
| [docs/PORTS.md](PORTS.md) | 端口与监听地址总览（默认端口、调用关系、调试端口、测试/基准隔离端口） |
| [docs/REPORTING.md](REPORTING.md) | 客户端版本与机器上报体系 |
| [docs/PORTAL-AUTH.md](PORTAL-AUTH.md) | 登录认证与门户中心↔IDC 签名通道设计 |
| [docs/PATCH-SERVICE.md](PATCH-SERVICE.md) | 客户端补丁服务 `c-patcher` 设计 |
| [docs/DISKLESS.md](DISKLESS.md) | 无盘系统现状盘点与分阶段规划 |
| [docs/DISKLESS-CONFIG.md](DISKLESS-CONFIG.md) | 无盘配置实践（服务端/引导代理/平台支持） |
| [docs/DISKLESS-IMAGE.md](DISKLESS-IMAGE.md) | 无盘母盘镜像制作流程（Windows/Ubuntu 24.04 母盘脚本、macOS 不支持说明） |
| [docs/DISKLESS-VM-TEST.md](DISKLESS-VM-TEST.md) | 无盘虚拟机测试（QEMU 启动无盘系统、探针/真实母盘/PXE 操作与排查） |
| [docs/THREE-LAYER-P2P.md](THREE-LAYER-P2P.md) | 三层更新与 IDC 中继 P2P 整体流程、图示、e2e 与实测 |
| [benchmarks/README.md](../benchmarks/README.md) | 性能基准（无盘 QEMU 加速对比、三层更新 P2P 分发） |
| [docs/THREE-LAYER-P2P.md](THREE-LAYER-P2P.md) | 三层更新与 IDC 中继 P2P 整体流程（扫雷整包、测试/e2e、虚拟盘映射） |
| [docs/PACKAGING.md](PACKAGING.md) | 打包、产物结构、跨平台与 CI |
| [docs/RELEASE_PACKAGING.md](RELEASE_PACKAGING.md) | 发布打包规范（四大发布目录与分端安装包） |
