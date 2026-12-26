# 技术架构（ARCHITECTURE）

> 本文档面向开发者，说明三叶芽的模块划分、通信链路与技术约定。通俗版介绍见 [README](../README.md) 的「架构图 / 架构说明」章节；运行与配置细节见 [docs/RUNNING.md](RUNNING.md)。

## 总览

- 后端：Go 多模块单仓库，根目录 `go.work` 串联全部 **15 个模块**，每个工程自带 `go.mod`；输出程序名与所在架构目录名一致，配置文件与程序同名（仅后缀 `.json` 不同），发布产物按架构目录名/界面程序名命名，便于在进程列表、配置与发布目录中识别。
- 前端：顾客机、服务端看板与收银台均使用 Wails；IDC 管理后台为内嵌 Vite/React 应用，构建产物 `3zy-IDC/web/dist` 编译进 Go 二进制。
- 存储：默认 SQLite（纯 Go 驱动，`CGO_ENABLED=0`），各程序配置 `dsn` 即可切换 MySQL；无 Redis/MongoDB。
- 通信：端到端 HTTP/JSON；`portal` 的 `/status` 页面实时展示连接拓扑与连接计数。
- `Makefile` 提供 `make build` / `make test` / `make package` / `make e2e`。

```text
IDC(3zy-IDC)（资源中心/客户机/收银/无盘/营销）
     ▲
     └── portal 门户中心（汇总四块核心业务 /api/overview）──► portal-ui 服务端看板
          ├── y-server-cashier          计费收银服务端 ◄── y-client-cashier 收银端客户端（不经 portal）
          ├── y-server-clientmgr        客户机管理
          ├── y-server-diskless         无盘系统
          ├── y-server-resource-layer3  游戏软件同步（三层更新分发）
          ├── y-server-plugin           补丁与营销（独立，不参与四块汇总）
          └── y-client-netbar-user      guardian / patcher / 顾客机游戏菜单
```

## 目录与模块

| 部分 | 目录 | 说明 |
| --- | --- | --- |
| IDC | `3zy-IDC` | 唯一 IDC 主程序 `3zy-IDC`（内嵌 `3zy-IDC/web` 管理后台） |
| 服务端 | `3zy-server/portal` | `portal`：门户中心、认证、扫码登录、自动更新、上报与 `/api/overview` 四块汇总 |
| 服务端界面 | `3zy-server/portal-ui` | Wails 服务端看板（主题切换、连接拓扑、四块业务汇总；最终打包对象） |
| 服务端 | `3zy-server/y-server-cashier` | `y-server-cashier`：上机/下机、按时计费、会员钱包、实名记录、收银 P0/P1 |
| 服务端 | `3zy-server/y-server-clientmgr` | `y-server-clientmgr`：客户机列表、心跳、远程指令 |
| 服务端 | `3zy-server/y-server-plugin` | `y-server-plugin`：补丁配置代理与网吧客户端广告位/营销汇总 |
| 公共 | `common/go` | 跨端公共 Go 包（模块 `netbar-common`：SQLite/MySQL 打开逻辑等；后续可扩展 `common/js` 等其他语言） |
| 游戏软件同步 | `3zy-server/y-server-resource-layer3` | `y-server-resource-layer3`：三层更新下载、分块续传、节点 P2P |
| 无盘 | `3zy-server/y-server-diskless` | `y-server-diskless`：只读基础镜像共享、差分回写、还原、机位授权 |
| 顾客机 | `3zy-client/y-client-netbar-user/ui` | Wails 游戏菜单（锁屏、游戏列表、皮肤、多语言、扫码登录） |
| 顾客机 | `3zy-client/y-client-netbar-user/guardian` | `guardian`：本地 API、心跳、防逃单、远程指令、上报 |
| 顾客机 | `3zy-client/y-client-netbar-user/patcher` | `patcher`：定时下载补丁、zip 校验解压、P2P 共享 |
| 收银台 | `3zy-client/y-client-cashier` | `y-client-cashier`（内嵌收银台网页）与 `3zy-client/y-client-cashier/ui` Wails 界面 |
| 小程序 | `3zy-wxapp` | 微信小程序（扫码登录手机确认端） |
| 工具 | `tools/` | `idcspider` 爬虫、`icongen` 图标、`testdata` 测试数据模拟、`winres` 版本资源 |

## 核心机制（技术细节）

### 上报体系

客户机 `guardian` 启动时及每 30 秒向 `portal` 上报运行机器与客户端版本（`POST /api/agent/machine`）→ `portal` 附上来源 IP 转发到 `y-server-clientmgr` 心跳（`POST /api/machines/heartbeat`）→ `portal` 每 `report-interval`（默认 30 秒）向 IDC 上报客户机列表（`POST /api/server/machines`）。服务端看板与 IDC「网吧服务端 → 查看客户机」显示机器名 / IP / 客户端版本 / 状态 / 最后心跳。详见 [docs/REPORTING.md](REPORTING.md)。

### 三层更新与游戏软件同步

`tools/idcspider` 从 4399 与 17yoo.cn 抓取游戏资源到 `tools/spider/`，`./scripts/spider.sh crawl|import|sync`（默认 `sync`）抓取并导入 IDC（按 `code` 幂等）；`y-server-resource-layer3` 负责 IDC → 门店缓存 → 客户端补丁通道的三层分发、分块续传与 P2P 共享。资源格式与抓取用法见 [docs/GAME-RESOURCE-FORMAT.md](GAME-RESOURCE-FORMAT.md)。

### 客户机分组

每个分组拥有一个无盘系统镜像和有序游戏列表，每台机器最多属于一个分组；客户端 UI 通过 `/api/bootstrap?machine_id=...` 只拿到所属分组的游戏与镜像。

### 技术约定

- 服务端与客户端逻辑为 **Go**（默认 SQLite 兜底，可切换 MySQL；无 Redis/MongoDB）；桌面界面使用 **Wails**（仅负责展示，不承载安全逻辑；本机令牌不暴露给界面）。
- 端到端 HTTP/JSON 通信；`portal` 的 `/status` 页面实时展示连接拓扑与连接计数。
- 资源编码 `<前缀>-<8 位可读字符>`（`GAME / APP / MOV / WEB / SKIN / I18N / OEM / THEME / LAYOUT / PATCH / CFG`）跨模块透传。
- 无盘 PXE/iSCSI 与差分回写保留给独立驱动层（C++ / WDK）。
- 认证与签名通道设计见 [docs/PORTAL-AUTH.md](PORTAL-AUTH.md)；补丁服务设计见 [docs/PATCH-SERVICE.md](PATCH-SERVICE.md)。

## 相关文档

| 文档 | 内容 |
| --- | --- |
| [docs/RUNNING.md](RUNNING.md) | 本机运行、配置、端口与各程序说明 |
| [docs/REPORTING.md](REPORTING.md) | 客户端版本与机器上报体系 |
| [docs/PORTAL-AUTH.md](PORTAL-AUTH.md) | 登录认证与 portal↔IDC 签名通道设计 |
| [docs/PATCH-SERVICE.md](PATCH-SERVICE.md) | 客户端补丁服务 `patcher` 设计 |
| [docs/PACKAGING.md](PACKAGING.md) | 打包、产物结构、跨平台与 CI |
| [docs/RELEASE_PACKAGING.md](RELEASE_PACKAGING.md) | 发布打包规范（四大发布目录与分端安装包） |
