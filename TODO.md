# TODO — 统一待办清单

> 规则：全项目待办只维护在本文件。只保留近期可落地的接口与功能项；远期设想（gRPC/WebSocket、驱动级防护、真实支付等）不在本文件维护，启动前再立项。
>
> 2026-12-21 简化约定：删除商城（shopd）、运维（opsd）、审计（auditd）、游戏库（gamed）四个服务；会员钱包与实名核验并入 cashierd（计费服务，后续对接公安身份体系）；游戏更新统一走 resource-layer3d 三层分发；补丁服务（y-client/nbclient/c-patcher）保留代码、设计见 `docs/PATCH-SERVICE.md`。
>
> 2026-12-21 多机部署约定：根目录 `IDC` 改名 `y-IDC`；`y-server/resource-layer3d`（游戏同步服务器）与 `y-server/disklessd`（无盘服务器，母盘共享/差分回写/秒级还原）为独立工程，将分别部署到独立机器；收银台同样单独一台收银机。门户中心侧端点地址全部支持 `NETBAR_<模块>_URL` 环境变量覆盖。
>
> 2026-12-23 v0.3.0 发布架构约定：发布产物只保留四大目录 `y-IDC/ y-client/ y-server/ y-wxapp/`（移动端扩展后续继续追加）；跨端公用代码收进顶层 `common/`（按语言分目录）；安装包按端细分（c-ui / cashier-ui / portal-ui）；IDC 更新包 target 收敛为 `idc / server / client` 三种。规范见 `docs/RELEASE_PACKAGING.md`。

## 总体进度（已完成）

- **服务端**：IDC 资源/授权/运维报表 + portal-ui 门户中心（菜单/计费/指令/事件/汇总）+ cashierd（费率/结算/续费/预警/会员钱包/实名记录）+ clientmgrd（客户机/指令）+ resource-layer3d（三层游戏更新下载，IDC→门店缓存→客户机）。
- **客户端**：c-guardian 守护服务（会话/指令/事件队列/看门狗/Windows 服务）+ 顾客机界面（游戏菜单/详情/搜索/皮肤/扫码登录/挂机锁/呼叫网管/计费信息）+ c-patcher 补丁服务。
- **收银端**：cashier（实名核验/开卡/充值/会员查询/上下机/换机 + 呼叫接收/机位计费查询/远程锁机）+ 收银台窗口（amber 图标、托盘常驻，功能见 docs/CASHIER-CONSOLE.md）。
- **无盘**：y-server/disklessd（:22005）— 母盘只读共享 + 每机差分回写 + 秒级还原 + 挂载前经 portal-ui 机位授权；块协议 API 见模块 README，现状盘点与分阶段规划见 `docs/DISKLESS.md`。
- **内容**：idcspider 双源爬虫（4399/17yoo，5654 条资源全本地化素材）+ icongen 图标工具（21 主题按端分配）。
- **验证**：`bash scripts/e2e.sh` 全链路检查（含 diskless 挂载/写读/还原）；`tests/<端>/e2e.sh` 覆盖全部端点；各模块单元测试通过；`tools/testdata` 模拟产生各端测试数据。
- **发布架构（v0.3.0 已落地）**：打包组件归并为 `y-IDC / y-client / y-server / y-wxapp` 四大目录；跨端公共代码迁移到 `common/go/`；安装包按端细分命名（`{c-ui,cashier-ui,portal-ui}-...`）；`tools/testdata` 测试数据模拟工具；IDC 更新包 target 收敛为 idc/server/client。

## v0.3.0 规划（下个版本）

### 打包与安装

- [ ] 服务端程序原生安装器（NSIS/MSI）：单安装包内按端选择安装（portal-ui 门户中心与看板 / cashierd 收银台服务端 / clientmgrd 客户机 / resource-layer3d 游戏同步 / disklessd 无盘），独立机器可只装所需端
- [ ] NSIS 组件选择页细化：分端安装包（c-ui / cashier-ui / portal-ui）支持勾选附属项（开机自启、防火墙规则、开始菜单）
- [ ] `y-wxapp` 移动端扩展纳入 version.sh 版本发布流程的验证（当前已打包 zip，待补 CI 校验）
- [ ] 桌面端自动更新（分端安装包已就绪，补更新通道与签名校验）

### 公共代码

- [ ] `common/go` 继续收敛：各模块重复的日志/启动样板、健康检查、store 抽象上提
- [ ] `common/` 多语言扩展：新增 `common/js/`（跨界面共享的格式化、多语言与展示逻辑）

## 待办

### 接口安全（优先）

- [ ] portal-ui 客户端 API 鉴权：bootstrap、session/login、文件下载目前无鉴权，补机器级 token 或签名
- [ ] IDC 上传/文件接口鉴权补齐：admin token 已有，上传与 `/assets/*` 路由未覆盖；补操作日志
- [ ] 收银端操作员账号与权限分级（当前仅共享密钥 + 操作日志操作员字段）

### 存储与部署

- [ ] SQLite → MySQL 生产切换演练（`common/go/cmd/dbmigrate` 已备，待真实环境跑通）
- [ ] SQLite WAL 备份策略（定时快照）
- [ ] portal-ui 离线回退：IDC 不可用时用本地缓存继续服务菜单/资源

### 业务闭环

- [x] 无盘引导代理（`y-client/nbclient/c-diskless`）：消费 disklessd HTTP 块协议（母盘挂载、读缓存、写合并差分回写、会话失效自动重挂、秒级还原/解除挂载、本机 HTTP 块接口），配置实践见 `docs/DISKLESS-CONFIG.md`
- [x] PXE/iPXE 引导与 iSCSI/虚拟磁盘（无盘完整链路）：`disklessd` 内置 iSCSI target + ProxyDHCP + TFTP + HTTP 引导脚本，`c-diskless` 提供本机 iSCSI 虚拟盘；原生内核驱动（Windows WDK vDisk / Linux nbd/iscsi boot）与多平台固件矩阵按需增强（见 `docs/DISKLESS.md` P3）
- [x] 无盘虚拟机测试（QEMU）：`tests/disklessd/vm-test.sh` 临时起 disklessd，用引导探针镜像/真实母盘经 iSCSI 启动虚拟机并校验会话与还原，配套 `internal/vmtest`、`TestISCSIProbeBootSector`、`tests/disklessd/unit.sh`/`e2e.sh`；操作文档 `docs/DISKLESS-VM-TEST.md`
- [ ] 公安身份体系对接（计费服务承载：cashierd 实名记录表/接口已就绪，补真实设备读卡与上报 API）
- [ ] 授权校验失败阻断启动（当前仅日志，不阻断本地服务）
- [ ] 微信/支付宝真实支付回调（本地 cash/balance 通道已闭环，补签名/金额校验/退款）
- [ ] 会员等级折扣规则（等级已参与计费，折扣系数待加）
- [ ] 会员密码体系（顾客密码当前存门户中心 auth_passwords，与 cashierd 会员表打通）

### 客户端

- [ ] 登录界面（会员账号/扫码登录，扫码票据通道已通，缺 UI）
- [ ] 游戏启动失败错误码展示 + 有限重试
- [ ] 顾客自助下机/结账
- [ ] 收藏与最近玩过（点击统计已有，缺列表入口）
- [ ] 桌面安装包（图标/版本信息/自动启动）——分端命名已完成（c-ui / cashier-ui / portal-ui），补自动启动验证

### 内容运营

- [ ] 媒体资源播放链路（分类入口/播放页/热度统计）
- [ ] 广告位与活动位（IDC 配置素材 + 客户端轮播展示）
- [ ] 游戏封面离线缓存（当前外站 URL 失败显示占位字）

## 已知问题

- [ ] IDC 演示游戏资源 3/12 整包 hash 校验失败（`y-IDC/data/files` 与 manifest 脱节，需重建演示数据）
- [ ] 客户端"最近玩过"仅存本机 ui-config，跨机器不同步（设计如此，如需同步再立项）
