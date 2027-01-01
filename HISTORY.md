# 项目历史

三叶芽（三叶工坊软件套件）的关键里程碑（更细的历史提交记录见 `git log`，提交信息均为中文）。

## 能力总览（截至 2027-01-01）

- **服务端**：IDC 资源/授权/运维报表 + portal-ui 门户中心（菜单/计费/指令/事件/汇总）+ cashierd（费率/结算/续费/预警/会员钱包/实名记录）+ clientmgrd（客户机/指令）+ resource-layer3d（三层游戏更新下载，IDC→门店缓存→客户机）+ disklessd（无盘服务）。
- **客户端**：c-guardian 守护服务（会话/指令/事件队列/看门狗/Windows 服务）+ 顾客机界面（游戏菜单/详情/搜索/皮肤/扫码登录/挂机锁/呼叫网管/计费信息）+ c-patcher 补丁服务 + c-diskless 无盘引导代理。
- **收银端**：cashier（实名核验/开卡/充值/会员查询/上下机/换机 + 呼叫接收/机位计费查询/远程锁机）+ 收银台窗口（amber 图标、托盘常驻）。
- **无盘**：disklessd（`:22005`）母盘只读共享 + 机位差分回写 + 秒级还原 + 挂载前机位授权 + 内置 iSCSI/ProxyDHCP/TFTP/HTTP 引导；`c-diskless` 引导代理（本地读缓存、写合并回写、断线自动重挂）；母盘制作覆盖 Windows 10/11（离线构建 + OOBE 无人值守自动登录）与 Ubuntu 24.04（云镜像 / Desktop ISO autoinstall 自动登录）；QEMU 界面版多机并发与 HMP 抓屏工具；镜像还原点方案已立项（`docs/DISKLESS-RESTORE-POINT.md`）。
- **内容与工具**：idcspider 双源爬虫（4399/17yoo，5654 条资源全本地化素材）+ icongen 图标工具（21 主题按端分配）+ tools/testdata 模拟工具 + tools/uisnap 界面截图。
- **验证**：`bash scripts/e2e.sh` 全链路检查（含无盘挂载/写读/还原与契约/性能基线）；`tests/<端>/e2e.sh` 与 `tests/run-all.sh` 覆盖各端；`tests/disklessd/vm-test.sh` QEMU 真实母盘回归；各模块单元测试与 CI 门禁。
- **发布与部署**：四大目录 `y-IDC / y-client / y-server / y-mobile` + 跨端公共库 `common/`；分端 NSIS 安装包与三平台 Release 附件、SHA-256 清单；默认端口按端分段；IDC GHCR 多架构镜像与 Docker Compose；Windows 原生服务/Ansible 编排。

## 0.6.0（2026-12-30）

全部工程版本统一为 **0.6.0**，工程治理、可观测性与客户端体验全面发展；端口沿用 0.5.0 分段规划。

- **安全与生产可用性**：机器级 HMAC 签名保护 portal-ui bootstrap/资源下载，IDC 资源与排行接口鉴权及操作审计，收银端操作员分级与默认口令启动阻断，portal-ui 授权门禁与离线 manifest 回退、本地文件路径穿越防护。
- **可观测性与运维**：结构化 JSON 日志与轮转、请求 ID、W3C `traceparent`、统一 `/metrics` 与 8 端 `/health` 契约、Prometheus 抓取与告警规则；Linux 服务端 Docker Compose、Windows 原生命令服务宿主 `winsvc`、Ansible 批量编排与 RUNBOOK。
- **架构与质量门禁**：配置单一事实源与 JSON Schema、`common/go/repo` 统一仓储与事务边界、SSE 实时推送与持久化任务队列、SQLite WAL 定时快照备份与 MySQL 切换演练、OpenAPI 3.0.3 契约与 Go/JS SDK、全模块覆盖率/lint/Trivy/API 契约/性能基线门禁。
- **客户端与发布**：会员账号/扫码登录界面、游戏启动失败错误码展示与有限重试（含 Windows 扫雷拉起修复）、三端 NSIS 安装包自动运行与开机自启、服务端多端选择安装器、桌面端 Ed25519 签名自动更新通道、`y-mobile` 版本纳入发布与 CI 校验、IDC 整包资源 hash 校验工具。
- **文档与验证**：快速上手、故障排查、ADR、端口迁移、公开 Roadmap、部署拓扑与单机轻量模式文档，README 增加能力徽章；全量模块单测、configcheck、版本/OpenAPI/安装包校验与全链路 e2e 通过，GitHub Release 发布三平台 20 个附件。

## 0.5.0（2026-12-29）

全部工程版本统一为 **0.5.0**，不保留旧端口兼容。

- **默认端口按端分段重规划**：IDC `21000`；门店服务端 `22000`–`22005`；顾客机 `23000`–`23003`；收银端 `24000`；测试/基准/调试隔离到 `270xx`–`275xx`；标准协议端口（MySQL `3306`、iSCSI `3260`、ProxyDHCP `67`、TFTP `69`、Vite `5173`/`4173`）不变。代码、配置、脚本、测试与文档共 109 个文件全局替换，`docs/PORTS.md` 重写。
- **按角色部署指南**：新增 `docs/DEPLOYMENT.md`（部署顺序与总览图、角色选包与必改配置、平台架构对应、详细步骤、Release 附件边界、升级流程），并在 README / RUNNING / PACKAGING / RELEASE_PACKAGING 建立索引。
- **发布与 CI 修复**：macOS 发布打包改用 `macos-15-intel` 交叉编译 `darwin/arm64`，`scripts/package.sh` 允许 macOS 同系统跨架构构建；用锁定依赖重建 `y-IDC/web/dist`、统一 HTML/CSS 行尾为 LF 修复 CI 内嵌前端校验；`disklessd.json` 默认数据路径改为相对路径并自动推导 `boot-http`。
- **验证**：全部 Go 模块单元测试通过；`scripts/e2e.sh`、`tests/run-all.sh`（14 端）、`tests/resource-layer3d/p2p-e2e.sh`（18 项）全部通过；GitHub CI / Security 通过，v0.5.0 Release 发布三平台附件。

## 0.4.0（2026-12-28）

全部工程版本统一为 **0.4.0**（含 0.3.0 目录与命名重整，未单独发布）。

- **无盘虚拟机测试与加速**：新增 `tests/disklessd/vm-test.sh`（QEMU + UEFI pflash + virtio-blk，`iscsi`/`nbd`/`auto` 传输）、`benchmarks/disklessd/vm-accel.sh` 与 Windows 10/11 母盘构建/测试文档；Ubuntu 24.04 实测 WHPX 启动 16.8s vs TCG 55.4s。
- **扫雷桌面游戏与平台类型**：新增 `games/minesweeper`（Go + Wails 扫雷）并打包 `minesweeper.zip`；新增 `platform`（`windows`/`linux`/`mac`）贯穿 IDC 上传入口（桌面游戏 zip / 网页游戏）、`/api/game-packages/config`、layer3d `sync_progress`、portal-ui 游戏分发平台列、c-guardian 与 c-ui 卡片/详情标签；实测扫雷上传到 IDC 并完成门店同步与客户端展示。
- **三层更新 IDC 中继 P2P**：IDC 新增 `/api/server/relay/*` 中继，`resource-layer3d` 分块来源直连 peers → IDC 中继 → IDC Range；新增 `tests/resource-layer3d/p2p-e2e.sh`（18 项 PASS）、`docs/THREE-LAYER-P2P.md` 与 `benchmarks/p2p/p2p-bench.sh`（16MB/64MB 实测 `idc`/`relay`/`peer`）。
- **收银端布局**：收银台页面整页固定视口无滚动条、内容区独立滚动（`overscroll-behavior:contain`），订单/现场服务/交接班按窗口高度动态分页。
- **文档与发布**：新增 `docs/PORTS.md` 端口总览；更新 CHANGELOG / HISTORY / PACKAGING / RELEASE_PACKAGING / RUNNING / ARCHITECTURE / THREE-LAYER-P2P / GAME-RESOURCE-FORMAT 等文档；`scripts/package.sh` 生成 0.4.0 Windows amd64 发布产物。

## 0.1.0（2026-12-22）

首个公开版本号（项目当前处于早期阶段，全部工程版本统一为 **0.1.0**）。

- **GitHub 平台化**：新增 `.github/workflows/`（`ci.yml` 总入口，`test.yml` 单元测试与内嵌前端校验，`build.yml` 7 组 Go 交叉编译 + 三平台原生打包，`release.yml` 标签发布 GitHub Release，`deploy.yml` 将更新包上传至 IDC，`security.yml` Go 漏洞扫描 / 依赖审查 / npm 审计）、`.github/actions/setup-env` 复合 Action、`dependabot.yml`、`CODEOWNERS`、Issue / Discussion 模板与 PR 模板；新增 `CONTRIBUTING.md`、`CODE_OF_CONDUCT.md`、`SECURITY.md`、`LICENSE`（MIT）、`AUTHORS`、`CONTRIBUTORS`、`HISTORY.md`。
- **跨平台与跨架构打包**：`scripts/package.sh` 支持 Windows / Linux / macOS 与 amd64 / arm64（另有 Windows 386 / arm64 Go 交叉编译）；Electron 界面产出便携产物与安装包（Windows NSIS + portable、Linux AppImage + deb、macOS dmg + zip）；新增纯标准库 Windows 版本资源工具 `tools/winres`，打包时注入 9 个 Go exe；`Makefile` 覆盖全部 13 个模块。
- **上报体系**：`guardiand` 定时上报运行机器与客户端版本 → `portald` → `clientmgrd` 心跳（含 `version` 字段与旧库迁移）→ IDC 客户机列表；服务端看板与 IDC「查看客户机」展示客户端版本（`docs/REPORTING.md`）。
- **文档与截图**：`docs/images/` 新增 8 张实际运行界面截图并嵌入重写后的 README；`docs/PACKAGING.md` 按跨平台与 CI 重写；文档示例版本统一为 0.1.0。
- **验证**：`scripts/e2e.sh` 107 项检查全部通过（含各端 `/health` 版本 0.1.0 与上报检查）；本机 Windows amd64 全量打包通过；Linux / macOS / Windows 各架构 Go 交叉编译通过。

## 2026-12-21

- 发布产物 `dist/` 与配置化启动：`idcd` 内嵌 IDC 管理后台（`3zy-IDC/web/dist`）、`cashierd` 内嵌收银台页面；全部程序改为 JSON 配置（`-config` > 同目录 `<程序>.json` > 当前目录 > 默认值），仅保留 `-config` 与 `guardiand -service`；各工程 `VERSION` 文件 + `scripts/version.sh`；更新包目标扩展到 `idc / server / layer3 / diskless / client / cashier` 六类；Electron 开发自签名证书与签名安装包（`scripts/sign-cert.ps1`）；IDC 游戏与菜单合并、特殊资源（更新包 / 补丁 / 营销配置）。
- 架构简化：移除商城 / 运维 / 审计 / 游戏库服务；会员钱包与实名记录归入 `billingd`；游戏更新由 `layer3d` 端到端完成。

## 2026-12-20 及更早

- 仓库重组为 `3zy-` 前缀目录与 Go 工作区（`go.work`，13 个模块），抽取 `3zy-server/common` 公共包（config / httpx / httpclient / db / archive / authkit）。
- 收银台控制台（工作台、呼叫提醒、订单、支付方式、折扣 / 挂账、退款、押金、交接班、会员流水、日报）与服务端看板的主题切换、连接拓扑重构；扫码登录（PC + 手机 + 小程序确认）与 portal↔IDC 签名通道（`docs/PORTAL-AUTH.md`、`docs/QR-LOGIN.md`）。
- 移除早期 Go/Ebitengine 界面（NetBarUI 与 portaldgui），统一使用 Electron 界面；四个界面统一三叶芽品牌、图标与关于对话框。
- 游戏资源爬虫 `tools/idcspider`（4399 / 17yoo）与图标生成工具 `tools/icongen`；客户机分组（无盘镜像 + 有序游戏列表）；分端单元 / e2e 测试（`tests/run-all.sh`）。
- 第一阶段功能：收银模块、费率规则与续费、资源编码接口、跨程序互联闭环（网络放行 / 会话日志 / 呼叫指令 / 补丁上报结果）。
- 项目起步：IDC（`idcd`）+ 服务端（portald / billingd / clientmgrd）+ 顾客机（guardian / patcher / Electron UI）+ 收银台，SQLite 兜底与 MySQL 可切换，资源编码沿 IDC → portald → guardiand → UI 透传。
