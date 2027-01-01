# 公开 Roadmap / 里程碑

本文件面向用户与贡献者公开版本节奏。近期可落地条目维护在 [TODO.md](TODO.md)，已完成条目归档在 [DONE.md](DONE.md)，版本变更明细见 [CHANGELOG](CHANGELOG) 与 [HISTORY.md](HISTORY.md)。

## 已完成里程碑

### v0.3.0（已并入 v0.4.0）

目录与发布架构重整：顶层 `y-IDC / y-client / y-server / y-mobile` 四大目录，跨端公共代码收进 `common/`，安装包按端细分，IDC 更新包 target 收敛为 `idc / server / client`。

### v0.4.0（2026-12-28）

无盘完整链路（`c-diskless` 引导代理、`disklessd` iSCSI/PXE/TFTP/HTTP 引导、QEMU 虚拟机测试）、扫雷桌面游戏与 `platform` 字段、三层更新 IDC 中继 P2P、收银台布局与动态分页、初版端口与基准文档。

### v0.5.0（2026-12-29）

按端分段重新规划默认端口（不兼容变更，见 [PORT-MIGRATION.md](docs/PORT-MIGRATION.md)）、按角色部署指南、三平台 Release 20 个规范附件、IDC GHCR 多架构镜像与 Docker Compose、README 定位与入口优化。

### v0.6.0（2026-12-30）

聚焦「可运维、可验证、易上手」的工程治理与体验补齐：配置单一事实源与 `--check-config`、可观测性（结构化日志/请求 ID/指标/告警）、安全与生产可用性（机器签名/操作审计/操作员分级/授权门禁/离线回退）、测试与质量门禁（覆盖率/lint/Trivy/API 契约/性能基线/e2e 入 CI）、REST OpenAPI 契约与 Go/JS SDK、SSE 实时推送与持久化任务队列、统一仓储层与事务边界、SQLite WAL 定时快照备份与 MySQL 切换演练、服务端多端选择 NSIS 安装器、桌面端签名更新通道、会员账号/扫码登录界面与游戏启动失败错误码有限重试、`y-mobile` 版本流程与 CI 校验，以及快速上手/排障/ADR/部署拓扑/单机轻量模式等文档。

## v0.7.0（业务闭环与内容运营，规划中）

在 v0.6.0 基础上补齐无盘/更新分发闭环与顾客侧体验：

- 无盘鉴权与机位绑定（还原点前置）、会话生命周期与容量治理、批量机位运维
- 更新包应用/备份/回滚（服务端/无盘/IDC）、客户端组件更新通道
- 镜像还原点（母盘分块链式版本快照：portal-ui 维护机位 → 新增还原点 → 批量切换/回滚，c-ui 维护模式，方案见 [docs/DISKLESS-RESTORE-POINT.md](docs/DISKLESS-RESTORE-POINT.md)）
- 顾客自助下机/结账、收藏列表、NSIS 安装包组件细化、游戏封面离线缓存
- 移动端与微信端统一：`y-mobile` 为 Taro 4 多端工程（微信小程序 + H5），IDC `mobile.call` 读取/控制中继、扫码兜底公网入口（`/m/scan`）与 Capacitor Android 壳已落地

## 暂不立项（保留结论）

- 公安身份体系对接（实名读卡与上报）、微信/支付宝真实支付回调：依赖真实外部设备/资质，暂不排期。
- 会员等级折扣规则与会员密码体系：与会员权益、跨机漫游一并按会员体系整体重新立项。
- 媒体资源播放链路、广告位与活动位运营化、客户端「最近玩过」跨机器同步：与「软件分发与管控体系」定位相关性较弱或属刻意设计取舍；如需运营化能力再单独立项。
- 母盘/还原点导出与跨店同步、补丁自动打点与按分组灰度、门店数据定时备份界面、原生无盘内核态虚拟磁盘驱动：维持另立项或属 P2，后续单独立项。

## 参与贡献

欢迎从 [CONTRIBUTING.md](CONTRIBUTING.md) 的 good-first-issue 与翻译协作流程入手；提交前请按 [docs/QUICKSTART.md](docs/QUICKSTART.md) 跑通本地链路。
