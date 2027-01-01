# 打包（dist 发布产物）

IDC、顾客侧（客户端 + 收银端）、门店侧（服务端 + 看板 + 游戏同步 + 无盘）与移动端扩展的发布产物由一条命令打包到仓库根目录 `dist/`（`dist/` 已被 `.gitignore` 忽略，不入库）。当前各工程版本统一为 **0.6.0**，修改版本用 `bash scripts/version.sh set <工程> <版本>` 或 `bash scripts/set-version.sh <版本>`，`make check-version`（CI 同步执行）校验版本与各端元数据一致。

顶层保留 4 个大目录（与源码架构目录一一对应）：`y-IDC/`、`y-client/`（内含 `nbclient/`、`cashier/`）、`y-server/`（内含 `portal-ui/`、`cashierd/`、`clientmgrd/`、`plugind/`、`resource-layer3d/`、`disklessd/`）、`y-mobile/`。每个目录的输出程序与 JSON 配置均与目录同名。每个端子目录都是可直接拷贝部署的程序 + 同目录 JSON 配置，不包含 GTK/WebKitGTK 等 Linux 系统运行环境文件（运行时由目标系统提供）。Windows 下 Go exe 与界面 exe 都带版本资源，右键 → 属性 → 详细信息可见版本号；另有 `dist/installers/` 下的分端安装包（Windows NSIS / Linux deb / macOS dmg，按界面程序名 `c-ui` / `cashier-ui` / `portal-ui` 命名）与 `dist/packages/` 下按组件大目录整包的更新包 zip（更新目标 `target` = idc / client / server）。

GitHub Release 最终附件的命名、格式、内容清单、校验和与 IDC 部署约定见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)；按部署角色选包、改配置与安装顺序见 [DEPLOYMENT.md](./DEPLOYMENT.md)。

除 `dist/` 绿色归档外，IDC 还提供容器镜像：`docker/Dockerfile.idc` 与 `docker/docker-compose.yml` 用于本地构建和一键启动，`.github/workflows/docker.yml` 在推送 `main`、`v*` 标签或手动触发时构建 `linux/amd64`、`linux/arm64` 多架构镜像并发布到 GitHub Packages（GHCR，`ghcr.io/3ziye/3yy/idc`）。镜像内嵌与锁定依赖一致构建的前端，运行时通过 `/data` 卷持久化存储、`NETBAR_IDC_ADDR` 与端口映射控制监听端口；详细用法见 [docker/README.md](../docker/README.md)。

## 1. 一键打包

```bash
bash scripts/package.sh
```

默认按本机系统/架构打包（Windows → `windows/amd64`，Linux → `linux/amd64`，macOS → 本机架构）。可用环境变量指定目标：

| 变量 | 默认 | 说明 |
|---|---|---|
| `TARGET_OS` | 本机（`uname -s`） | `windows` / `linux` / `darwin`。Go 程序可交叉编译到任意目标；**桌面界面只能在目标系统本机打包**（macOS 允许在 Intel/ARM 主机间交叉编译；其他跨系统/跨架构需 `SKIP_INSTALLERS=1`） |
| `GOARCH` | 本机架构 | `amd64` / `arm64`（windows 另支持 `386`）。除 macOS 同系统跨架构外，交叉架构需 `SKIP_INSTALLERS=1` |
| `DIST_DIR` | `dist` | 输出目录（交叉验证时可指到别处，避免覆盖 `dist/`） |
| `SKIP_WEB` | `0` | 设为 `1` 跳过 `npm run build`，直接使用现有 `y-IDC/web/dist` |
| `SKIP_INSTALLERS` | `0` | 设为 `1` 跳过桌面界面打包（只出 Go 程序 + 配置 + 4 个组件归档；不生成便携版或分端安装包） |
| `NETBAR_CERT_FILE` | `certs/netbar-codesign.pfx` | **Windows** 代码签名证书；不存在时自动调用 `scripts/sign-cert.ps1` 生成开发自签名证书 |
| `NETBAR_CERT_PASSWORD` | `netbar-dev` | 证书密码（与开发证书一致） |
| `GO` / `PYTHON` | `go` / 自动探测 | 指定 go / python 可执行文件 |

前置条件：

- **Go 1.26+**（版本见 `go.work`）。在 `go.work` 工作区内构建，固定 `CGO_ENABLED=0`（SQLite 为纯 Go 驱动，无需 CGO）。每个 Go 程序工程自带 `rc/` 资源目录（`rc/info.json` 记录版本、版权、公司、产品名与文件说明等，各工程独立维护）；Windows 打包时由仓库内 `tools/winres`（纯标准库）读取该目录生成 `.syso`，不需要 Windows SDK / windres；非 Windows 目标不注入版本资源。
- **Node.js 18+** 与 `y-IDC/web/node_modules`（先构建 IDC 管理后台 `web/dist`，y-IDC 编译时**内嵌**它，不再从磁盘读取）。
- **Wails CLI v3.2.0**（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0`），用于构建和打包三个桌面界面。
- **NSIS 3**（仅 Windows；脚本会自动检查常见安装目录，或从 `PATH` 查找 `makensis.exe`）。
- **Linux Wails 界面**以原生 ELF 可执行文件和 `.deb` 发布，不打包 GTK/WebKitGTK 运行库。构建机与运行目标机都需安装兼容的 GTK4/WebKitGTK 系统运行库（Ubuntu/Debian 包名：`libgtk-4-1`、`libwebkitgtk-6.0-4`、`libjavascriptcoregtk-6.0-1`、`libsoup-3.0-0`）；GitHub Release workflow 会安装构建依赖。
- **Python 3**（生成 zip 更新包与自检）。
- **PowerShell**（仅 Windows：生成开发用签名证书、调用 Windows SDK SignTool 签名并校验产物、自检 exe 版本资源）。

脚本流程：清空并重建输出目录 → 构建 IDC 管理后台 `web/dist` → 编译 11 个 Go 程序（Windows 下 `tools/winres` 读取各工程 `rc/info.json` 注入 VERSIONINFO 版本资源；`-trimpath -ldflags "-s -w"`；`y-IDC` 内嵌 `web/dist`，`cashier` 内嵌收银台网页）→ 拷贝各程序 JSON 配置到程序同目录 → 拷贝 `y-mobile` 移动端源码（Taro 4 多端工程，不含 `node_modules` 与 `dist`） → 使用 Wails CLI 在目标系统本机构建三个桌面界面原生程序及分端安装包（打包前把各界面 `rc/info.json` 的版本/版权/说明同步到 `wails.yaml`；Linux 只打包程序文件和 deb，不包含系统运行库）→ 按组件大目录生成 3 个内部更新包 zip（idc / client / server）→ 在 `dist/` 根目录生成规范化组件归档（idc / client / server / mobile）、分端安装包和 `SHA256SUMS.txt` → 写 `dist/README.md` → 自检产物、归档内容、校验和及 Windows 下 Go 程序的版本资源。Release workflow 仅上传根目录的规范化文件，具体命名见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)。任一编译/打包/拷贝失败即中止（`set -euo pipefail`）。

## 2. 产物结构

以 Windows x64 为例（Linux/macOS 替换后缀与界面便携产物名，见下表）：

```
dist/
├── README.md                              # 自动生成：结构表 + 快速启动命令 + 更新包说明
├── SHA256SUMS.txt                         # 根目录规范化发布文件的 SHA-256 清单
├── y-IDC-<版本>-windows-amd64... / <界面程序名>-...  # 规范化 Release 附件；命名和完整矩阵见 RELEASE_PACKAGING.md
├── y-IDC/                                   # IDC（中心机房）  版本 0.6.0
│   ├── y-IDC.exe                            # 内嵌管理后台前端（web/dist）
│   └── y-IDC.json                           # IDC 配置（端口、数据目录、dsn、管理员、server-secrets、微信等）
├── y-client/                                # 顾客侧（client 组件）
│   ├── nbclient/
│   │   ├── c-guardian/
│   │   │   ├── c-guardian.exe  c-guardian.json          # 0.6.0
│   │   ├── c-patcher/
│   │   │   ├── c-patcher.exe  c-patcher.json            # 0.6.0
│   │   ├── c-diskless/
│   │   │   ├── c-diskless.exe  c-diskless.json          # 0.6.0（无盘引导协议代理）
│   │   └── c-ui/
│   │       ├── c-ui.exe  c-ui.json                     # 顾客客户端界面便携版（0.6.0）
│   └── cashier/
│       ├── cashier.exe  cashier.json                   # 内嵌收银台网页，0.6.0
│       └── ui/
│           └── cashier-ui.exe  cashier-ui.json         # 收银台界面便携版（0.6.0）
├── y-server/                                # 门店侧（server 组件）
│   ├── portal-ui/
│   │   └── portal-ui.exe  portal-ui.json               # 门户中心 + 服务端看板（0.6.0）
│   ├── cashierd/
│   │   └── cashierd.exe  cashierd.json                 # 收银台服务端
│   ├── clientmgrd/
│   │   └── clientmgrd.exe  clientmgrd.json             # 客户机管理
│   ├── plugind/
│   │   └── plugind.exe  plugind.json                   # 补丁与营销
│   ├── resource-layer3d/
│   │   └── resource-layer3d.exe  resource-layer3d.json # 游戏同步服务器 0.6.0
│   └── disklessd/
│       └── disklessd.exe  disklessd.json               # 无盘服务器 0.6.0
├── y-mobile/                                 # 移动端工程：Taro 4 多端源码（weapp/h5；解压后 npm install && npm run build:weapp && npm run build:h5）
├── installers/                              # 分端桌面安装包
│   ├── c-ui/c-ui-<版本>-windows-amd64-setup.exe  # Windows NSIS（已代码签名）
│   ├── cashier-ui/cashier-ui-<版本>-windows-amd64-setup.exe
│   └── portal-ui/portal-ui-<版本>-windows-amd64-setup.exe
└── packages/                                # 更新包 zip（按组件大目录整包，可直接上传到 IDC 特殊资源 → 更新包）
    ├── y-IDC-<y-IDC 版本>.zip
    ├── y-client-<c-guardian 版本>.zip
    └── y-server-<portal-ui 版本>.zip
```

各目标系统的差异：

| | Windows | Linux | macOS |
|---|---|---|---|
| Go 程序 | `y-IDC.exe` 等（带版本资源） | `y-IDC` 等（ELF，无后缀） | `y-IDC` 等（Mach-O，无后缀） |
| 界面程序（放 `dist/<端子目录>/`） | 单个便携 exe：`c-ui.exe` / `portal-ui.exe` / `cashier-ui.exe` | 原生 ELF 可执行文件：`c-ui` 等，不捆绑系统运行库 | `c-ui.zip` / `portal-ui.zip` / `cashier-ui.zip`（解压得 `.app`） |
| 界面安装包（`dist/installers/<界面程序名>/`） | `<界面程序名>-<版本>-windows-<arch>-setup.exe`（NSIS，签名） | `<界面程序名>-<版本>-linux-<arch>.deb`（不捆绑 GTK/WebKitGTK 系统运行库） | `<界面程序名>-<版本>-darwin-<arch>.dmg` |
| 界面配置位置 | 便携 exe 同目录 / NSIS 安装目录 | 原生可执行文件同目录；deb 使用内置默认值，也可用 `--config` 指定 | 便携 zip 的 `<产品>.app/Contents/`；dmg 使用内置默认值，也可用 `--config` 指定 |

约定：

- **版本与 rc 资源**：版本源在各工程源码里（`dist` 不放单独的 `VERSION` 文本文件）：
  - Go 工程：模块根目录 `VERSION` + `version.go`（`//go:embed VERSION`）；`GET /health` 的 `version` 返回它。
  - 每个 Go 程序工程（含三个 Wails 界面）都有自己的 `rc/` 资源目录，其中 `rc/info.json` 保存该程序的版本、产品名、文件说明、公司、版权、内部名称与原始文件名；可直接编辑对应工程的 `rc/info.json` 修改版权/说明等（`version` 需与模块 `VERSION` 一致）。
  - Windows 打包时 `tools/winres -rc <模块>/rc` 读取该工程的 `rc/info.json` 生成 exe 的 VERSIONINFO 版本资源（右键属性 → 详细信息：文件版本、产品版本、产品名称、文件说明、公司、版权等；`FileVersion` 与 `VERSION` 文本一致，固定版本字段为 `x.y.z.0`）；Wails 界面的 `rc/info.json` 会在打包前同步到 `wails.yaml`（`project.version` / `product_name` / `company` / `description` / `copyright`）。
  - IDC 后台版本来自 `y-IDC/web/package.json`；三个 Wails 界面版本来自各自 `wails.yaml` 的 `project.version`（`c-ui` 跟随 `c-guardian`，`cashier-ui` 跟随 `cashier`）。
  - 修改版本用脚本（同步模块 `VERSION`、`rc/info.json` 版本与界面元数据，安装包/便携产物文件名随之变化）：

    ```bash
    bash scripts/version.sh                            # 列出全部工程版本
    bash scripts/version.sh set c-guardian 0.6.0       # 修改单个工程（见 scripts/version.sh 的工程列表）
    bash scripts/version.sh set all 0.6.0              # 修改全部工程
    bash scripts/set-version.sh 0.6.0                  # 批量设置除 tools/ 外全部程序版本
    bash scripts/set-version.sh cashier=0.4.1 portal-ui=0.4.2   # 批量按工程分别设置
    ```

    当前版本：全部工程统一 **0.6.0**（`bash scripts/version.sh` 查看各工程）。package.sh 会校验三个 Wails UI 的 `wails.yaml`/`rc/info.json` 版本和对应 `VERSION` 一致，以及各 Go 程序 `rc/info.json` 版本与 `VERSION` 一致。
- **配置**：所有接口地址、端口、密钥都在 JSON 配置里。Go 服务读取顺序：`-config <文件>` → 程序同目录 `<程序>.json` → 当前目录 `<程序>.json`（都是覆盖默认值，未知键报错）。桌面端配置名为 `c-ui.json` / `cashier-ui.json` / `portal-ui.json`；Wails UI 在 Windows 便携版与 NSIS 安装目录、Linux 原生程序同目录、macOS 便携 `.app/Contents/` 查找配置；Linux deb 与 macOS dmg 使用内置默认值，也可用 `--config` 指定文件。开发时从当前目录或模块目录查找。收银端配置优先级为 `--base` → `NETBAR_CASHIER_URL` → JSON `base` → `http://127.0.0.1:24000`；`--config` 指定 JSON 文件路径。具体示例见 `docs/RUNNING.md`。
  - 唯一保留的命令行参数：`-config <路径>`（所有 Go 程序）和 `c-guardian -service install|start|stop|uninstall`（Windows 服务）。
- **界面形态**：顾客机、看板与收银端均由 Wails 提供 Windows 单 exe + NSIS、Linux 原生可执行文件 + deb、macOS `.app` + dmg；使用系统 WebView（Windows 为 WebView2），不再捆绑 Chromium。Linux 发布物不包含 GTK/WebKitGTK 运行库，目标机需自行安装。
- **客户端目录约定**：`c-guardian`、`c-patcher`、`c-diskless` 与界面程序同在 `y-client/nbclient/`，程序名与配置文件名一一对应；看门狗默认守护同目录的界面与补丁通道。若界面改用安装包装到别处，把 `c-guardian.json` 的 `watch-ui` / `watch-ui-dir` 指向安装目录的界面程序及其目录。
- **运行数据**：`data/`、`cache/`、`*.db`、`updates/`、日志在运行时所在目录生成，不在 dist 内。

## 3. 从 dist 启动

各程序在各自大目录下运行即自动读取同目录 JSON 配置（默认 SQLite，首次启动自动建库）。完整说明见 `dist/README.md`，Windows 摘要（Linux 可执行文件无后缀，macOS 解压 `c-ui.zip` 得 `.app`）：

```bash
# IDC：管理后台 http://127.0.0.1:21000/ 由 y-IDC 内嵌提供，默认账号 admin / admin123（改 y-IDC.json）
cd dist/y-IDC && ./y-IDC.exe

# 门店服务端：cashierd :22001、clientmgrd :22002、plugind :22003、portal-ui :22000
cd dist/y-server/cashierd   && ./cashierd.exe &
cd dist/y-server/clientmgrd && ./clientmgrd.exe &
cd dist/y-server/plugind    && ./plugind.exe &
cd dist/y-server/portal-ui  && ./portal-ui.exe &   # 门户中心 + 服务端看板，配置 portal-ui.json

# 游戏同步服务器 / 无盘服务器（改各自 json 里的 idc / portal 地址）
cd dist/y-server/resource-layer3d && ./resource-layer3d.exe
cd dist/y-server/disklessd        && ./disklessd.exe

# 顾客机：c-guardian :23000、c-patcher :23001、c-diskless :23002（另含本机 iSCSI 127.0.0.1:3260）
cd dist/y-client/nbclient/c-diskless && ./c-diskless.exe &
cd dist/y-client/nbclient/c-guardian && ./c-guardian.exe &
cd dist/y-client/nbclient/c-patcher  && ./c-patcher.exe &
cd dist/y-client/nbclient/c-ui       && ./c-ui.exe &

# 收银机：cashier :24000（内嵌收银台网页）
cd dist/y-client/cashier   && ./cashier.exe &
cd dist/y-client/cashier/ui && ./cashier-ui.exe &
```

常用配置键（详见各 JSON 文件）：`y-IDC.json` 的 `addr`/`db`/`dsn`/`admin-user`/`admin-pass`/`server-secrets`；`portal-ui.json` 的 `addr`/`idc`/`server-id`/`server-secret`/`cashier-secret`/`updates-dir`/`cashier`/`clientmgr`；`resource-layer3d.json` 的 `addr`/`idc`/`server-id`/`secret`/`peers`；`disklessd.json` 的 `addr`/`portal`/`strict-auth`/`iscsi-*`/`pxe-addr`/`tftp-addr`/`boot-*`；`c-guardian.json` 的 `addr`/`portal`/`machine-id`/`games-root`/`apps-root`/`watch-*`；`c-patcher.json` 的 `peer-addr`/`portal`/`peers`/`poll`；`c-diskless.json` 的 `addr`/`diskless`/`machine-id`/`image`/`cache-mb`/`flush-interval`/`iscsi-addr`/`iscsi-iqn`；`cashier.json` 的 `addr`/`cashierd`。

## 4. 更新包 zip（dist/packages/）与自动更新目标

| 文件 | 目标端（`target`） | 内容（对应 dist 组件大目录整包） | 版本来源 |
|---|---|---|---|
| `y-IDC-<v>.zip` | `idc` | `y-IDC(.exe)`、`y-IDC.json` | `y-IDC/VERSION` |
| `y-client-<v>.zip` | `client` | `nbclient/`（`c-guardian/`、`c-patcher/`、`c-diskless/`、`c-ui/` 各自同名程序与配置）+ `cashier/`（`cashier` 与 `ui/cashier-ui` 各自同名程序与配置） | `y-client/nbclient/c-guardian/VERSION` |
| `y-server-<v>.zip` | `server` | `portal-ui/`、`cashierd/`、`clientmgrd/`、`plugind/`、`resource-layer3d/`、`disklessd/`（各自同名程序与配置） | `y-server/portal-ui/VERSION` |

- zip 内路径与 dist 组件目录一致，整目录打包（含程序文件与配置，不含系统运行库及桌面构建工具依赖）；更新包随打包目标系统而定（Windows zip 内含 `.exe`，Linux 内含原生 ELF 可执行文件）。
- 更新目标只有 `idc` / `server` / `client` 三个组件（`y-IDC` 的 `packageTargets` 校验）；移动端 `y-mobile` 走微信平台（小程序）与自有渠道（H5 / APK）发布，不作为 IDC 更新目标。

## 3. 移动端产物发布（weapp / H5 / Android APK）

`y-mobile` 发布包内是 Taro 4 多端源码，产物在各渠道自行构建：

| 渠道 | 命令 | 产物与发布方式 |
| --- | --- | --- |
| 微信小程序 | `cd y-mobile && npm install && npm run build:weapp` | `dist/weapp/`，用微信开发者工具导入 `y-mobile/`（`miniprogramRoot` 指向 `dist/weapp/`）上传发布 |
| H5（公网扫码兜底） | `npm run build:h5` + `bash scripts/build-mobile-h5.sh` | 同步到 `y-IDC/web/dist/m/` 由 y-IDC 内嵌托管 `/m/`（`qr_payload` 统一指向 `<公网地址>/m/scan`），重新编译部署 y-IDC 即生效 |
| Android APK | 见下 | `y-mobile/android/` 工程构建 APK，自行分发或上架应用商店 |

Android APK 构建（Capacitor 9 壳，`webDir` 指向 `dist/h5`，appId `com.sanye.netbar.mobile`）：

```bash
cd y-mobile
npm install && npm run build:h5   # WebView 资源来自 H5 构建
npx cap sync android              # 同步 H5 产物与插件到 android/ 工程
# 方式一：Android Studio 打开 y-mobile/android，选 Build > Build Bundle(s)/APK(s) > Build APK(s)
# 方式二：命令行（需 JDK 17+ 与 Android SDK；SDK 可由 Android Studio 首次运行向导安装）
cd android && ./gradlew assembleDebug     # 调试包 app/build/outputs/apk/debug/app-debug.apk
cd android && ./gradlew assembleRelease   # 发布包（需配置签名 keystore，见下）
```

本机无 SDK 时用 Android Studio 向导安装，或命令行 `sdkmanager` 安装 `platform-tools`、`platforms;android-37.0`、`build-tools;37.0.0` 并在 `android/local.properties` 写 `sdk.dir`（完整步骤与国内 gradle 镜像下载技巧见 `y-mobile/README.md`「Capacitor Android 壳」）。

启动图标与小程序头像/H5 favicon 同源（`tools/icongen -sync` 统一生成，品牌「三叶青」绿系三叶图形，Android 部分遵循官方自适应图标规范：48dp 启动图 / 108dp 前景安全区 / 品牌底色，见 `y-mobile/README.md`「应用图标」）。

发布签名（已内置，遵循 Android 官方签名流程）：`bash scripts/android-keystore.sh` 按项目信息生成 `certs/android-release.jks`，`android/keystore.properties`（不入库）配置密码后 `./gradlew assembleRelease` 即输出已签名 APK（`apksigner verify` 校验）；`keystore.properties` 缺失时回退 debug 签名。版本号在 `android/app/build.gradle`（与 `y-mobile/VERSION` 一并由 `scripts/version.sh set mobile <版本>` 维护）。WebView 资源更新后重新 `npx cap sync android` 再构建即可，无需改动原生代码。
- 上传：IDC 后台「特殊资源 → 更新包」填资源 ID（如 `client`）、名称、目标端（`idc` / `server` / `client`）、版本号（与文件名一致）并选对应 zip；同一资源 ID 再传更高版本即为升级（资源编号沿用）。curl 示例：

```bash
TOKEN=$(curl -s --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:21000/api/login \
  | python -c "import sys,json;print(json.load(sys.stdin)['token'])")
curl -s --noproxy '*' -X POST -H "X-Admin-Token: $TOKEN" \
  -F id=client -F "name=顾客客户端 0.6.0" -F target=client -F version=0.6.0 -F enabled=1 \
  -F "file=@dist/packages/y-client-0.6.0.zip" http://127.0.0.1:21000/api/packages
```

- 同步与安装：IDC 点「同步到服务端」或 `POST /api/sync` → portal-ui 下载并解压到 `<updatesDir>/<target>/<version>/`（默认 `<cache 同级>/updates`，可用 `portal-ui.json` 的 `updates-dir` 覆盖），只升不降，升级后清理旧版本目录，并回报全部组件目标的已安装版本（IDC「服务端已安装版本」表 / `GET /api/server-updates`）。
- portal-ui 只负责落盘到各端目录，不自动重启或替换正在运行的程序：运维/启动脚本从 `updates/<target>/<version>/` 取新文件。细节见 `docs/SPECIAL-RESOURCES.md`。

## 5. 桌面便携产物、安装包与代码签名

三个桌面界面均由 **Wails CLI v3.2.0** 构建，配置分别位于顾客机、收银端和服务端看板目录的 `wails.yaml`：

| 界面目录 | productName | appId | 便携产物（放 dist 端目录） | 安装包（`dist/installers/<界面程序名>/`） | 配置文件与关键项 |
|---|---|---|---|---|---|
| `y-client/nbclient/c-ui` | `c-ui` | `com.netbar.ui` | `y-client/nbclient/c-ui/c-ui.<系统后缀>` | Windows `c-ui/c-ui-<v>-windows-<arch>-setup.exe`；Linux `c-ui-<v>-linux-<arch>.deb`；macOS `c-ui-<v>-darwin-<arch>.dmg` | `c-ui.json` |
| `y-server/portal-ui` | `portal-ui` | `com.netbar.dashboard` | `y-server/portal-ui/portal-ui.<系统后缀>` | 同上，`portal-ui/portal-ui-...` | `portal-ui.json` |
| `y-client/cashier/ui` | `cashier-ui` | `com.netbar.cashier` | `y-client/cashier/ui/cashier-ui.<系统后缀>` | `cashier-ui/cashier-ui-...` | `cashier-ui.json`，键 `base` 指向收银业务服务 URL |

其中 Windows 程序后缀为 `.exe`、Linux 为无后缀 ELF 可执行文件、macOS 便携产物为 `.zip`。

- **Windows**：Wails 生成单 exe 便携版与可选择安装目录的 NSIS 安装包；WebView2 Runtime 可由安装包引导安装。`package.sh` 使用 Windows SDK SignTool 对便携 exe 与安装包签名，并以 `Get-AuthenticodeSignature` 校验，不请求外部时间戳服务器。本机时钟不是可信时间戳；没有可信时间戳时，Windows 会按验证时的本机时间检查签名证书有效期，证书过期后签名不再具有时间戳提供的过期后验证能力。开发自签名证书由 `powershell -NoProfile -ExecutionPolicy Bypass -File scripts/sign-cert.ps1 [-Force]` 创建，证书密码取 `NETBAR_CERT_PASSWORD`（默认 `netbar-dev`）；生产环境设置 `NETBAR_CERT_FILE` 与 `NETBAR_CERT_PASSWORD`。证书与密码不入库；自签名证书未导入「受信任的根证书颁发机构」前会提示未知发布者。
- **Linux**：三个 UI 均生成原生可执行文件 + deb。组件归档内只带可执行文件和 JSON 配置，不携带 GTK/WebKitGTK 等运行库；目标机必须安装兼容的 GTK4/WebKitGTK 系统包。deb 可用 `sudo apt install ./<安装包>.deb` 安装。
- **macOS**：三个 UI 均生成 `.app` + dmg，`.app` 另压成便携 zip。可使用 `WAILS_EXP_USE_WAKE=1` 的纯 Go 后端在 Intel/ARM Mac 间交叉构建（Release 工作流用 `macos-15-intel` 构建 `darwin/arm64`）。

## 6. 跨平台 / 跨架构与 CI

| 目标 | Go 程序（9 个 + 门户中心） | 桌面界面（3 个 Wails） | 本机可行性 |
|---|---|---|---|
| Windows x64（`windows/amd64`） | ✅ | 便携 exe + NSIS（签名） | Release 工作流在 Windows runner 打包 |
| Windows x86（`windows/386`） | ✅（带版本资源） | 仅 `SKIP_INSTALLERS=1` | 本机实测 Go 交叉编译通过 |
| Windows ARM64（`windows/arm64`） | ✅（带版本资源） | 仅 `SKIP_INSTALLERS=1` | Go 交叉编译（CI 验证） |
| Linux x64（`linux/amd64`） | ✅ | 原生可执行文件 + deb（在 Linux 本机） | Go 交叉编译实测通过；Release 工作流由 ubuntu-latest 原生打包 |
| Linux ARM64（`linux/arm64`） | ✅ | 需在 ARM64 Linux 本机打包 | Go 交叉编译实测通过 |
| macOS x64（`darwin/amd64`） | ✅ | dmg + 便携 zip（在 Intel Mac 本机；Go 交叉编译亦通过） | Go 交叉编译实测通过；桌面打包需在 Mac 验证 |
| macOS ARM64（`darwin/arm64`） | ✅ | dmg + 便携 zip（macOS 本机，支持 Intel/ARM 主机交叉构建） | Go 交叉编译实测通过；Release 工作流由 `macos-15-intel` 构建 |

`.github/workflows/`（GitHub Actions）：

- **ci.yml**：持续集成总入口（push `main` / PR / 手动），调用可复用的 `test.yml` 与 `build.yml`。
- **test.yml**：ubuntu-latest 上 `bash -n` 检查全部脚本、`make test` 跑全部 Go 模块单元测试、`npm ci && npm run build` 重建 `y-IDC/web/dist` 并校验与仓库提交的内嵌前端一致。
- **build.yml**：只运行 `cross` 矩阵（ubuntu-latest，7 个）：`SKIP_WEB=1 SKIP_INSTALLERS=1 TARGET_OS=<os> GOARCH=<arch> bash scripts/package.sh`，产出 `windows/{amd64,386,arm64}`、`linux/{amd64,arm64}`、`darwin/{amd64,arm64}` 的 Go 程序 + 配置 + 更新包及规范化组件归档，上传 artifact `netbar-<os>-<arch>-go`。main push、PR 和手动 CI 均不执行 Windows、Linux、macOS 原生打包。
- **release.yml**：推送 `v*` 标签或手动指定标签 → 三平台原生打包 → 只汇总 `dist/` 根目录的规范化发布附件 → 校验附件数量、唯一性并生成 `SHA256SUMS.txt` → 上传 GitHub Release；重发时删除不符合本规范命名的附件，避免同一产物以多个文件名并存。文件清单见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)。
- **deploy.yml**：Release 发布后（或手动 `workflow_dispatch`，可选平台与 `dry_run`）→ 下载对应平台的组件包（Linux `.tar.gz`，Windows/macOS `.zip`）→ Linux 包在上传前转换为 IDC 接口需要的 ZIP → 登录 IDC 上传到 `/api/packages`（`id=target`、`version=<version>`）→ 触发 `POST /api/sync`。需在仓库 Secrets 配置 `IDC_URL`、`IDC_ADMIN_USER`、`IDC_ADMIN_PASS`（`production` 环境）。
- **security.yml**：`govulncheck` 逐个扫描全部 Go 模块、PR 上 `dependency-review-action`（高危失败）、每周一 `npm audit --omit=dev`（非阻塞）。
- **复合 Action** `.github/actions/setup-env`：安装 Go（版本取自 `go.work`）与 Node 22，启用 Go 模块与 IDC 前端 `package-lock.json` 的 npm 缓存，供各工作流复用。
- **dependabot.yml** 每周检查 github-actions / 全部 gomod 模块 / 4 个 npm 前端目录；**CODEOWNERS** 默认 `@3ziye`；Issue / Discussion 模板与 PR 模板在 `.github/` 下。

## 7. 不包含 / 后续

- `tools/`（`idcspider` 爬虫、`icongen` 图标生成器、`winres` 读取各工程 `rc/info.json` 生成版本资源、`testdata` 测试数据工具等开发工具）。
- `common/`（跨端公共 Go 包 `common/go/`，作为库被各模块引用，不单独发布）。
- IDC 爬虫素材（`y-IDC/output/spider-assets/`）与各程序数据库等运行数据。
- 桌面安装包未做自动更新与增量升级；更新包安装后仍需运维替换文件/重装。
- 服务端 Go 程序（portal-ui / 游戏同步 / 无盘）的原生安装器（含端选择）尚未实现，当前以组件归档 + 配置部署。
- macOS 公证、正式 Windows 代码签名证书、Linux 软件源签名均未配置。

## 8. 验证记录（2026-12-29）

- 版本：全部工程 `VERSION`、各工程 `rc/info.json` 与 Wails `wails.yaml` 统一为 **0.6.0**（`bash scripts/set-version.sh 0.6.0`，`bash scripts/version.sh` 列表一致）；`SKIP_WEB=1 SKIP_INSTALLERS=1 TARGET_OS=windows` 实测 `tools/winres` 从 `rc/info.json` 写入 exe 版本资源成功（文件/产品版本、说明、公司、版权、原始文件名）。
- Go 交叉编译（本机 Windows，`SKIP_WEB=1 SKIP_INSTALLERS=1 DIST_DIR=.run/dist-test-<os>-<arch>`）：`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`、`windows/386` 全部退出码 0，`file` 确认产物格式（ELF x86-64 / ELF aarch64 / Mach-O x86_64 / Mach-O arm64 / PE32 i386），6 类更新包 zip 与 `dist/README.md` 生成、自检通过；`TARGET_OS` 跨平台时必须设 `SKIP_INSTALLERS=1`（Wails UI 需在目标系统本机构建）。
- Windows amd64 Wails 构建：在三个 UI 模块分别运行 `wails3 build --targets windows/amd64` 均成功；三个模块的 `go test ./...` 与 `go test -tags wails ./...` 均通过。两类 UI 单元脚本、renderer JavaScript 语法检查也通过。
- `bash scripts/e2e.sh` 退出码 0：120 项 PASS / 0 FAIL（含各端 `/health` 版本与 `VERSION` 一致为 0.6.0、上报体系 clientmgrd 与 IDC 中 `A01` 带客户端版本 0.6.0）。
- Wails 安装包构建计划：三个 UI 的 `wails3 build --targets windows/amd64 --formats nsis --plan` 均通过；本机未安装 NSIS，因此未实际生成/安装 NSIS 包。Wails 桌面运行时交互和 Linux/macOS 打包仍需在对应环境验证；CI 工作流尚未在 GitHub 上实际运行。
