# 完成事项清单（DONE）

本文件记录已经完成并落地的事项，与 [TODO.md](TODO.md) 配套使用：**TODO.md 中的条目完成后，从待办移除并追加到本清单对应版本分组**（勾选 `- [x]`、写明版本/日期与简要交付物）；历史完成事项已按版本归档，便于按版本追溯交付内容与回归范围。更细的提交记录见 `git log`，版本说明见 [CHANGELOG](CHANGELOG) 与 [HISTORY.md](HISTORY.md)。

## v0.6.0（进行中，已落地）

- [x] **`y-wxapp` 纳入版本发布流程与 CI 校验**：`scripts/version.sh` 为 `wxapp` 增加 `y-wxapp/config.js` 的 `version` 同步（`set wxapp <版本>` 同时更新 `VERSION` 与 `config.js`），`package.sh` 继续以 `y-wxapp/VERSION` 生成 `y-wxapp-<版本>.zip`；新增 `scripts/check-versions.sh` 与 `make check-version`，校验 12 个工程 `VERSION` 与 `rc/info.json`、`wails.yaml`、`y-IDC/web/package.json`、`y-wxapp/config.js` 一致，并接入 CI 测试作业；`docs/RELEASE_PACKAGING.md` 补充版本修改与校验说明。
- [x] **SQLite WAL 定时快照备份与 SQLite→MySQL 切换演练（P0）**：`common/go/db` 新增 `BackupSQLiteTo`（`VACUUM INTO` 临时文件 + 原子重命名的一致快照）与 `BackupScheduler`（进程内定时、按文件名时间倒序保留最近 `Keep` 份，默认 7），新增 `common/go/cmd/dbbackup`（`-db -out -every -keep -once`，`-once` 适配 cron / Windows 任务计划程序）；`cmd/dbmigrate` 增强：任意表失败或校验不通过返回非零退出码，新增 `-verify`（核对行数与各同名列去重计数，`-truncate` 要求完全一致）、`-drill`（先对源库做一致快照再以 `-truncate -verify` 全量重放，不触碰线上源库）；新增 `scripts/mysql-switch-drill.sh` 与 CI `mysql-drill` 作业（MySQL 8 service，`TestMySQLSwitchDrill` 覆盖首次迁移、幂等重放、演练、dry-run、校验差异与缺表失败）；`docs/RUNBOOK.md` 新增 §2.1/§2.2 与 `docs/RUNNING.md`、`common/go/README.md` 同步备份与切换步骤。验证：`common/go` 全部模块 vet+单测（dbbackup 调度、快照与保留单测；MySQL 演练在本机无 docker/DSN 时跳过，由 CI 执行）、configcheck、OpenAPI 校验、前端单测、全链路 e2e（契约 22/22，含性能基线）与 `tests/run-all.sh` 14/14 全部通过。
- [x] **统一仓储层与事务边界（P2）**：`common/go/repo` 新增 `Repo`（`WithTx` 统一 Begin/Commit/Rollback 并处理 panic 回滚）与同时接受 `*sql.DB`/`*sql.Tx` 的 `Upsert`/`InsertIgnore`/`Insert`/`Update`/`Delete`/`Count`，内部按 `sqlite`/`mysql` 选择方言；迁移 portal-ui（`SaveEvent`、`MarkAlertDispatched`、`DeleteGroup` 事务、auth upsert）、cashierd（`Renew` 事务与重复回调幂等、`consumeWithOperator` 事务）、clientmgrd（指令 upsert）、resource-layer3d（分块进度 upsert）、c-patcher（补丁应用 upsert）、y-IDC（`idc_kv` upsert），业务 store 不再手写 `Driver() == "sqlite"` 分支与重复事务样板；新增 `repo` 单测覆盖 upsert/insert-ignore/复合唯一键/校验、事务提交/回滚/panic 回滚。验证：受影响 7 个模块 vet+单测、全量模块测试、configcheck、OpenAPI 校验、前端单测、全链路 e2e（契约 22/22）与 `tests/run-all.sh` 全部通过。
- [x] **SSE 实时推送与持久化任务队列（P2）**：`common/go/httpx` 新增 `SSEBroker`（按主题发布/订阅、非阻塞丢弃慢订阅者、`text/event-stream` 处理器与心跳），`statusRecorder` 透传 `http.Flusher`/`Unwrap` 使 SSE 经中间件包装仍可逐帧刷新；portal-ui 新增 `GET /api/events/stream`（机器令牌/HMAC 签名鉴权）推送 `command` / `sync` / `command_result`，新指令、计费预警、同步与指令结果即时广播；c-guardian 新增 `ListenEvents` 后台订阅并在收到 `command` 事件时立即拉取指令（指数退避重连，5 秒轮询保留为兜底）；`common/go/taskqueue` 提供 SQLite/MySQL 通用的 `task_queue` 持久化队列（`Register`/`Enqueue`/`RunOnce`/`Start`/`Stats`、指数退避重试与死信标记），portal-ui 用其异步回写指令结果到 clientmgr 并新增 `GET /api/queue/stats`。验证：`httpx`/`taskqueue`/`c-guardian` 单测、OpenAPI 契约（56 paths / 63 operations）、全链路 e2e 与 API 契约 22/22 全部通过。
- [x] **REST 契约、API 版本化与客户端 SDK（P2）**：新增 `docs/openapi/netbar.json`（OpenAPI 3.0.3，覆盖 8 个服务 54 条路径 / 61 个 operation、5 种鉴权方案与统一 schema）与 `scripts/check-openapi.py`（校验 `$ref`、operationId 唯一、路径参数、端口与 `config/spec.json` 一致），接入 CI；`httpx.Wrap` 新增 `APIVersionGuard`，所有响应回写 `X-NB-API-Version: 1` 并校验请求头版本（不支持返回 400），`tests/api-contract.sh` 补齐版本协商契约；新增 Go SDK `common/go/apisdk` 与零依赖 JS SDK `common/js/api-client.mjs`（版本头、管理员/机器签名/机器令牌/操作员/守护令牌、健康检查与指标、错误处理与单测）；新增 `docs/OPENAPI.md` 并在 README / common 文档建立入口。验证：OpenAPI 校验、configcheck、21 个 Go 模块 vet+单测、`node --test common/js/*.test.mjs`、IDC React `npm test`、全链路 e2e（契约 20/20）与 `tests/run-all.sh` 全部通过。
- [x] **测试与质量门禁（P1，4 项）**：为 `c-guardian/internal/agent`、`c-patcher/internal/downloader`、`plugind/cmd/plugind`、`clientmgrd/cmd/clientmgrd` 补齐单元测试，消除相关模块 `no test files`；IDC React 引入 Vitest + `@testing-library/react` + jsdom，新增 `CoreMenus` / `OpsMonitor` 组件测试并接入 `npm test`；CI 新增全模块 Go 覆盖率报告（上传 `go-coverage` artifact）、按模块运行的 `golangci-lint`（`.golangci.yml` v2）、Docker 镜像 Trivy 高危漏洞扫描、API 契约校验（`tests/api-contract.sh`，校验 8 端 `/health` 的 `ok/module/version/X-Request-ID`、`/metrics` 与鉴权 401）与固定 fixture 的 HTTP 性能回归基线（`benchmarks/regression/http-baseline.sh`）；契约与基线并入 `scripts/e2e.sh` 服务存活期执行，`scripts/e2e.sh` 跨平台化并纳入 CI 与 `tests/run-all.sh` 门禁；统一 `/health` 的 `module` 字段、修复 `disklessd` 拷贝 `sync.WaitGroup` 的 vet 告警与 `setup-env` 的 `python` 命令兼容。验证：configcheck、全部 21 个 Go 模块测试、`go vet`、`npm test`、全链路 e2e（含契约与性能基线）与 `tests/run-all.sh` 全部通过。
- [x] **配置单一事实源**：建立 `common/go/config/spec.json`（14 个模块的配置键、类型、默认值、环境变量与端口规则），`config.Defaults` 内嵌 spec 作为 Go 默认配置入口并统一环境变量覆盖；11 个 Go 服务程序接入 `--check-config`；生成 `config/schema/*.schema.json`（14 份 JSON Schema）；新增 `common/go/cmd/configcheck` 与 `make check-config`，校验各端 JSON、Go 默认值、`docs/PORTS.md` 默认端口表及文档/脚本示例端口；CI（`test.yml`）与 `scripts/package.sh` 接入门禁；新增 `docs/CONFIG-SPEC.md`。验证：`make check-config` 等价命令、全部 Go 单元测试、`scripts/e2e.sh` 120 项全部通过。
- [x] **目录与代码卫生（P0，4 项）**：清理 `IDC/output/spider-assets`、根目录 `dist/` 0.4.0 产物、孤立 `favicon.png` 与本地 `certs/` 自签名证书（构建时自动生成），图标源统一指向 `tools/icongen/favicon.png`；`.gitignore` 统一忽略各模块 `node_modules/`、`bin/`、`data/`、`cache/`、`updates/`、`*.db`，并明确 `y-IDC/web/dist` 内嵌例外；新增 `common/js/`（`format.js` / `index.mjs` / 单测 / `README.md`）沉淀格式化、状态展示与多语言，Wails renderer 经 `scripts/sync-common-js.sh` 同步、IDC React 按 ESM 导入，CI 增加副本一致性与 JS 单测门禁；`common/go` 上提 `logx.InitFile`、`httpx.Health/RegisterHealth`、`db.Store/OpenStore`，接入 c-guardian、y-IDC、cashierd、clientmgrd、plugind、cashier 与 3 个业务 store。验证：configcheck、JS 单测、19 个 Go 模块测试、`scripts/e2e.sh` 全部通过。
- [x] **可观测性与运维（P1，5 项）**：`common/go/logx` 新增结构化 JSON 日志（级别、UTC 时间戳、字段平铺、`NETBAR_LOG_LEVEL`、`RotateWriter` 按大小轮转、`InitJSON`），`common/go/httpx` 新增 `RequestID`/`AccessLog`/`MetricsMiddleware`/`Wrap` 与 `GET /metrics`（Prometheus 文本格式、动态路径归一化、W3C `traceparent` 关联），8 个 HTTP 服务统一接入并带 `X-Request-ID`；新增 `monitoring/prometheus.yml` 与 `monitoring/alerts/netbar.yml`；新增 `.env.example`、`docs/OBSERVABILITY.md`（日志/追踪/审计/指标/健康检查契约）与 `docs/RUNBOOK.md`（升级回滚、Docker 卷、SQLite/MySQL、Windows 服务与排障）；部署编排补齐 `docker/Dockerfile.server` + `docker/docker-compose.server.yml`（Linux 门店服务端 5 个 HTTP 服务）、`tools/winsvc` + `deploy/windows/install.ps1`（Windows 原生服务宿主，失败自动重启）、`deploy/ansible/`（Linux SSH/Windows WinRM 批量编排，Helm 暂不立项）。验证：configcheck、19 个 Go 模块测试、`tools/winsvc` Windows 交叉编译、5 个服务端 `CGO_ENABLED=0` 静态构建与 `scripts/e2e.sh` 全部通过。
- [x] **安全与生产可用性（P0，5 项）**：`common/go/authkit` 新增机器级 HMAC 签名（`MachineSign` / `VerifyMachineSign`，±300s 防重放，action 绑定端点与资源）；portal-ui 以 `MachineGuard` 保护 `/api/bootstrap`、`/api/assets/`、`/api/files/{id}` 并新增 `POST /api/auth/machine/token`，bootstrap 图片 URL 自动签名，c-guardian 用 `machine-secret` 签名请求；IDC 为资源上传/修改/删除、排行、`/assets/*` 补齐鉴权并追加 `<data>/ops-audit.jsonl` 结构化操作日志与 `GET /api/ops/audit`，`idcspider` 与 e2e 脚本补齐管理员令牌；收银端新增 `operators.json` 操作员账号与 `viewer/cashier/admin` 角色分级、Web 登录弹窗及生产环境默认口令 `admin123` 启动阻断；portal-ui 启用 IDC 上报时启动同步 `CheckLicense()` 失败即阻断启动；`portal.Portal` 持久化 `cache/manifest.json` 实现 IDC 不可用时菜单与资源离线回退（`Status().offline`），并加固 `LocalFile` 路径穿越防护。配置 spec 同步 `c-guardian.machine-secret` 与 `cashier.auth-enabled/admin-pass/operator-file`；设计说明见 `docs/PORTAL-AUTH.md` §10。验证：configcheck、相关 Go 单测、`scripts/e2e.sh` 全部通过。

## v0.5.0 及之后（2026-12-29）

- [x] **默认端口按端分段重规划**：IDC `21000`；门店服务端 `22000`–`22005`；顾客机 `23000`–`23003`；收银端 `24000`；测试/基准/调试隔离到 `270xx`–`275xx`；标准协议端口（MySQL `3306`、iSCSI `3260`、ProxyDHCP `67`、TFTP `69`、Vite `5173`/`4173`）保持不变；109 个文件全局替换、旧端口零残留，`docs/PORTS.md` 重写。
- [x] **按角色部署指南**：新增 `docs/DEPLOYMENT.md`（部署顺序与总览图、角色选包与必改配置、平台架构对应、详细步骤、Release 附件边界、升级流程），并在 README / RUNNING / PACKAGING / RELEASE_PACKAGING 建立索引。
- [x] **macOS 发布打包与 CI 修复**：`.github/workflows/release.yml` 改用 `macos-15-intel` 交叉编译 `darwin/arm64`，`scripts/package.sh` 放开 macOS 同系统跨架构；用锁定依赖重建 `y-IDC/web/dist`，`.gitattributes` 固定 HTML/CSS 为 LF，修复内嵌前端校验。
- [x] **无盘默认配置本地化**：`y-server/disklessd/disklessd.json` 的 `data`/`boot-dir` 改为相对路径、`boot-http` 留空自动推导，去掉开发机绝对路径。
- [x] **发布 v0.5.0**：全部工程版本统一 `0.5.0`，`CHANGELOG` / `HISTORY.md` 与文档版本示例同步；GitHub Release 发布三平台 20 个附件（19 规范附件 + `SHA256SUMS.txt`）；修复 `tests/cashier/e2e.sh` 动态分页断言。
- [x] **IDC Docker 部署与 GitHub Packages 镜像**：新增 `docker/Dockerfile.idc`、`docker/docker-compose.yml`、`docker/README.md`、`.dockerignore` 与 `.github/workflows/docker.yml`；IDC 支持 `NETBAR_IDC_ADDR` / `NETBAR_DATA_DIR` / `NETBAR_DB_PATH` 环境变量；`/data` 卷持久化存储、宿主机端口映射可配；GHCR 发布 `ghcr.io/3ziye/3ygf-netbar/idc:0.5.0` 与 `:latest`（`linux/amd64`、`linux/arm64`）。
- [x] **README 定位与入口优化**：标题定为「三叶芽 · 软件分发与管控体系」，新增一句愿景定位说明与「项目优点」9 条，定位从网咖扩展到连锁场馆、企业机房与个人多设备。
- [x] **TODO 清单重整**：按合理性与紧迫性将历史待办归并至 `TODO.md` 的 v0.6.0 / v0.7.0 / 暂不立项，已完成项移入本清单，消除多章节重复维护。

## v0.4.0（2026-12-28）

- [x] **无盘完整链路（原 TODO 已勾选 3 项）**：`y-client/nbclient/c-diskless` 消费 disklessd HTTP 块协议（母盘挂载、读缓存、写合并差分回写、会话失效自动重挂、秒级还原/解除挂载、本机 HTTP 块接口）；`disklessd` 内置 iSCSI target + ProxyDHCP + TFTP + HTTP 引导脚本，`c-diskless` 提供本机 iSCSI 虚拟盘；`tests/disklessd/vm-test.sh` 临时起 disklessd，用引导探针/真实母盘经 iSCSI 启动 QEMU 虚拟机并校验会话与还原（配套 `internal/vmtest`、`TestISCSIProbeBootSector`、`docs/DISKLESS-VM-TEST.md`）。
- [x] **无盘虚拟机测试与加速对比**：新增 `tests/disklessd/vm-test.sh`（UEFI pflash、OVMF + virtio-blk、`iscsi`/`nbd`/`auto` 传输、`cmd/nbdproxy` NBD 适配）与 `benchmarks/disklessd/vm-accel.sh`；Ubuntu 24.04 实测 WHPX 16.8s vs TCG 55.4s（约 3.3 倍），补充 Windows 10/11 母盘构建与测试文档（`docs/DISKLESS-IMAGE.md`、`docs/DISKLESS-CONFIG.md`）。
- [x] **扫雷桌面游戏与平台类型**：新增 `games/minesweeper`（Go + Wails 扫雷，打包 `minesweeper.zip`）；新增 `platform`（`windows`/`linux`/`mac`）贯穿 IDC 上传入口、`/api/game-packages/config`、layer3d `sync_progress`、portal-ui 游戏分发平台列、c-guardian 与 c-ui 卡片/详情标签；实测扫雷上传 IDC 并完成门店同步与客户端展示。
- [x] **三层更新 IDC 中继 P2P**：IDC 新增 `/api/server/relay/*` 中继接口，`resource-layer3d` 分块来源直连 peers → IDC 中继 → IDC Range；新增 `tests/resource-layer3d/p2p-e2e.sh`（18 项 PASS）、`docs/THREE-LAYER-P2P.md`、`benchmarks/p2p/p2p-bench.sh`（16MB/64MB 实测 `idc`/`relay`/`peer`）。
- [x] **收银端布局与动态分页**：收银台整页固定视口无滚动条、内容区独立滚动，订单/现场服务/交接班按内容区高度动态分页，窄窗口隐藏次要列。
- [x] **文档与基准**：初版 `docs/PORTS.md`、`benchmarks/README.md`，同步更新 `docs/THREE-LAYER-P2P.md`、`docs/GAME-RESOURCE-FORMAT.md` 与各模块 README。

## v0.3.0（已并入 v0.4.0，未单独发布）

- [x] **目录与命名最终重整**：顶层统一 `y-` 前缀（`y-IDC / y-client / y-server / y-wxapp`）；服务端目录去前缀加 `d`（`cashierd / clientmgrd / disklessd / plugind / resource-layer3d`）；`portal` 与 `portal-ui` 合并；跨端公共代码收进 `common/go/`；发布产物归并为 `y-IDC / y-client / y-server / y-wxapp` 四大目录；安装包按端细分；IDC 更新包 target 收敛为 `idc / server / client`。
- [x] **发布架构与工具**：`scripts/package.sh`、`tools/testdata` 测试数据模拟工具、`tools/winres` 版本资源注入、桌面端主题图标与品牌统一。
- [x] **上报体系**：`c-guardian` → `portal-ui` → `clientmgrd` 心跳（含 `version` 字段与旧库迁移）→ IDC 客户机列表；服务端看板与 IDC「查看客户机」展示客户端版本（`docs/REPORTING.md`）。

## v0.2.0（2026-12-23）

- [x] **登录认证与扫码登录**：portal↔IDC 签名通道、PC + 手机 + 小程序扫码确认流程（`docs/PORTAL-AUTH.md`、`docs/QR-LOGIN.md`）。
- [x] **客户机分组与菜单**：无盘镜像 + 有序游戏列表的分组模型、菜单/布局格式（`docs/MENU-FORMAT.md`）。
- [x] **内容工具**：`tools/idcspider`（4399 / 17yoo 双源，5654 条资源全本地化素材）、`tools/icongen`（21 主题按端分配）。

## v0.1.0（2026-12-22）

- [x] **GitHub 平台化**：`.github/workflows/`（`ci.yml`、`test.yml`、`build.yml`、`release.yml`、`deploy.yml`、`security.yml`）、`setup-env` 复合 Action、`dependabot.yml`、`CODEOWNERS`、Issue / Discussion / PR 模板；`CONTRIBUTING.md`、`CODE_OF_CONDUCT.md`、`SECURITY.md`、`LICENSE`（MIT）、`AUTHORS`、`CONTRIBUTORS`、`HISTORY.md`。
- [x] **跨平台与跨架构打包**：`scripts/package.sh` 支持 Windows / Linux / macOS 与 amd64 / arm64（另有 Windows 386 / arm64 Go 交叉编译）；NSIS / AppImage / deb / dmg 安装包；`Makefile` 覆盖全部模块。
- [x] **文档与截图**：`docs/images/` 8 张实际运行界面截图、重写后的 README 与 `docs/PACKAGING.md`。

## 早期基础（2026-12-20 及更早）

- [x] **配置化启动与内嵌前端**：程序与同名 JSON 配置同目录，`-config` 覆盖；`y-IDC` 内嵌管理后台 `web/dist`、`cashier` 内嵌收银台页面；各工程 `VERSION` 文件与 `scripts/version.sh`。
- [x] **收银台控制台与看板**：工作台、呼叫提醒、订单、支付方式、折扣/挂账、退款、押金、交接班、会员流水、日报；服务端看板主题切换与连接拓扑。
- [x] **第一阶段闭环**：IDC → portald → guardiand → UI 资源编码透传、计费与费率规则、跨程序互联闭环、SQLite 兜底与 MySQL 可切换、分端单元/e2e 测试（`tests/run-all.sh`）。
