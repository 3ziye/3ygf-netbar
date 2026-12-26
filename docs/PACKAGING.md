# 打包（dist 发布产物）

IDC、顾客侧（客户端 + 收银端）、门店侧（服务端 + 看板 + 游戏同步 + 无盘）与移动端扩展的发布产物由一条命令打包到仓库根目录 `dist/`（`dist/` 已被 `.gitignore` 忽略，不入库）。当前各工程版本统一为 **0.2.0**。

顶层只保留 4 个大目录（与源码工程一一对应，目录命名参考 `tests/` 的工程目录名）：`3zy-IDC/`、`3zy-client/`（内含 `y-client-netbar-user/`、`y-client-cashier/`）、`3zy-server/`（内含 `portal/`、`portal-ui/`、`y-server-resource-layer3/`、`y-server-diskless/`）、`3zy-wxapp/`。每个端子目录都是可直接拷贝部署的程序 + 同目录 JSON 配置，不包含 GTK/WebKitGTK 等 Linux 系统运行环境文件（运行时由目标系统提供）。Windows 下 Go exe 与界面 exe 都带版本资源，右键 → 属性 → 详细信息可见版本号；另有 `dist/installers/` 下的分端安装包（Windows NSIS / Linux deb / macOS dmg，按 ui / cashier / dashboard 端命名）与 `dist/packages/` 下按组件大目录整包的更新包 zip（target = idc / client / server）。

GitHub Release 最终附件的命名、格式、内容清单、校验和与 IDC 部署约定见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)。

## 1. 一键打包

```bash
bash scripts/package.sh
```

默认按本机系统/架构打包（Windows → `windows/amd64`，Linux → `linux/amd64`，macOS → 本机架构）。可用环境变量指定目标：

| 变量 | 默认 | 说明 |
|---|---|---|
| `TARGET_OS` | 本机（`uname -s`） | `windows` / `linux` / `darwin`。Go 程序可交叉编译到任意目标；**桌面界面只能在目标系统本机打包**（`SKIP_INSTALLERS=1` 时无此限制） |
| `GOARCH` | 本机架构 | `amd64` / `arm64`（windows 另支持 `386`）。交叉架构需 `SKIP_INSTALLERS=1` |
| `DIST_DIR` | `dist` | 输出目录（交叉验证时可指到别处，避免覆盖 `dist/`） |
| `SKIP_WEB` | `0` | 设为 `1` 跳过 `npm run build`，直接使用现有 `3zy-IDC/web/dist` |
| `SKIP_INSTALLERS` | `0` | 设为 `1` 跳过桌面界面打包（只出 Go 程序 + 配置 + 4 个组件归档；不生成便携版或分端安装包） |
| `NETBAR_CERT_FILE` | `certs/netbar-codesign.pfx` | **Windows** 代码签名证书；不存在时自动调用 `scripts/sign-cert.ps1` 生成开发自签名证书 |
| `NETBAR_CERT_PASSWORD` | `netbar-dev` | 证书密码（与开发证书一致） |
| `GO` / `PYTHON` | `go` / 自动探测 | 指定 go / python 可执行文件 |

前置条件：

- **Go 1.26+**（版本见 `go.work`）。在 `go.work` 工作区内构建，固定 `CGO_ENABLED=0`（SQLite 为纯 Go 驱动，无需 CGO）。Windows 版本资源由仓库内 `tools/winres`（纯标准库，按 `GOARCH` 生成 `.syso`）在打包时注入，不需要 Windows SDK / windres；非 Windows 目标不注入版本资源。
- **Node.js 18+** 与 `3zy-IDC/web/node_modules`（先构建 IDC 管理后台 `web/dist`，3zy-IDC 编译时**内嵌**它，不再从磁盘读取）。
- **Wails CLI v3.2.0**（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0`），用于构建和打包三个桌面界面。
- **NSIS 3**（仅 Windows；脚本会自动检查常见安装目录，或从 `PATH` 查找 `makensis.exe`）。
- **Linux Wails 界面**以原生 ELF 可执行文件和 `.deb` 发布，不打包 GTK/WebKitGTK 运行库。构建机与运行目标机都需安装兼容的 GTK4/WebKitGTK 系统运行库（Ubuntu/Debian 包名：`libgtk-4-1`、`libwebkitgtk-6.0-4`、`libjavascriptcoregtk-6.0-1`、`libsoup-3.0-0`）；GitHub Release workflow 会安装构建依赖。
- **Python 3**（生成 zip 更新包与自检）。
- **PowerShell**（仅 Windows：生成开发用签名证书、调用 Windows SDK SignTool 签名并校验产物、自检 exe 版本资源）。

脚本流程：清空并重建输出目录 → 构建 IDC 管理后台 `web/dist` → 编译 10 个 Go 程序（Windows 下 `tools/winres` 注入 VERSIONINFO 版本资源；`-trimpath -ldflags "-s -w"`；`3zy-IDC` 内嵌 `web/dist`，`y-client-cashier` 内嵌收银台网页）→ 拷贝各程序 JSON 配置到程序同目录 → 拷贝 `3zy-wxapp` 小程序源码 → 使用 Wails CLI 在目标系统本机构建三个桌面界面原生程序及分端安装包（Linux 只打包程序文件和 deb，不包含系统运行库）→ 按组件大目录生成 3 个内部更新包 zip（idc / client / server）→ 在 `dist/` 根目录生成规范化组件归档（idc / client / server / wxapp）、分端安装包和 `SHA256SUMS.txt` → 写 `dist/README.md` → 自检产物、归档内容、校验和及 Windows 下 Go 程序的版本资源。Release workflow 仅上传根目录的规范化文件，具体命名见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)。任一编译/打包/拷贝失败即中止（`set -euo pipefail`）。

## 2. 产物结构

以 Windows x64 为例（Linux/macOS 替换后缀与界面便携产物名，见下表）：

```
dist/
├── README.md                              # 自动生成：结构表 + 快速启动命令 + 更新包说明
├── SHA256SUMS.txt                         # 根目录规范化发布文件的 SHA-256 清单
├── netbar-<组件>-<版本>-windows-amd64...  # 规范化 Release 附件；命名和完整矩阵见 RELEASE_PACKAGING.md
├── 3zy-IDC/                               # IDC（中心机房）  版本 0.2.0
│   ├── 3zy-IDC.exe                           # 内嵌管理后台前端（web/dist）
│   └── idcd.json                          # IDC 配置（端口、数据目录、dsn、管理员、server-secrets、微信等）
├── 3zy-client/                            # 顾客侧（client 组件）
│   ├── y-client-netbar-user/              # 顾客客户端
│   │   ├── y-client-netbar-user-y-client-netbar-user-guardian.exe  y-client-netbar-user-guardian.json      # 0.2.0
│   │   ├── y-client-netbar-user-y-client-netbar-user-patcher.exe  y-client-netbar-user-patcher.json          # 0.2.0
│   │   └── y-client-netbar-user-ui.exe  y-client-netbar-user-ui.json       # 顾客客户端界面便携版（0.2.0）
│   └── y-client-cashier/                  # 收银端
│       ├── y-client-cashier.exe  y-client-cashier.json  # 内嵌收银台网页，0.2.0
│       └── y-client-cashier-ui.exe  y-client-cashier-ui.json     # 收银台界面便携版（0.2.0）
├── 3zy-server/                            # 门店侧（server 组件）
│   ├── portal/                            # 门店服务端
│   │   ├── portald.exe  portald.json         # 门户中心（同步/聚合/汇总/自动更新）
│   │   ├── cashierd.exe  cashierd.json             # 收银台服务端
│   │   ├── y-server-clientmgr.exe  clientmgrd.json   # 客户机管理
│   │   └── y-server-plugin.exe  plugin.json          # 补丁与营销
│   ├── portal-ui/
│   │   └── portal-ui.exe  portal-ui.json      # 服务端看板便携版
│   ├── y-server-resource-layer3/
│   │   └── y-server-resource-layer3.exe  layer3d.json   # 游戏同步服务器 0.2.0
│   └── y-server-diskless/
│       └── y-server-diskless.exe  disklessd.json     # 无盘服务器 0.2.0
├── 3zy-wxapp/                             # 移动端扩展：微信小程序源码（导入微信开发者工具）
├── installers/                            # 分端桌面安装包
│   ├── ui/netbar-client-ui-setup-<版本>.exe          # Windows NSIS（已代码签名）
│   ├── cashier/netbar-client-cashier-setup-<版本>.exe
│   └── dashboard/netbar-server-dashboard-setup-<版本>.exe
└── packages/                              # 更新包 zip（按组件大目录整包，可直接上传到 IDC 特殊资源 → 更新包）
    ├── netbar-idc-<3zy-IDC 版本>.zip
    ├── netbar-client-<guardian 版本>.zip
    └── netbar-server-<portal 版本>.zip
```

各目标系统的差异：

| | Windows | Linux | macOS |
|---|---|---|---|
| Go 程序 | `3zy-IDC.exe` 等（带版本资源） | `3zy-IDC` 等（ELF，无后缀） | `3zy-IDC` 等（Mach-O，无后缀） |
| 界面程序（放 `dist/<端子目录>/`） | 单个便携 exe：`y-client-netbar-user-ui.exe` / `portal-ui.exe` / `y-client-cashier-ui.exe` | 原生 ELF 可执行文件：`y-client-netbar-user-ui` 等，不捆绑系统运行库 | `y-client-netbar-user-ui.zip` / `portal-ui.zip` / `y-client-cashier-ui.zip`（解压得 `.app`） |
| 界面安装包（`dist/installers/<端>/`） | `netbar-<组件>-<端>-setup-<版本>.exe`（NSIS，签名） | `netbar-<组件>-<端>-<版本>-<arch>.deb`（不捆绑 GTK/WebKitGTK 系统运行库） | `netbar-<组件>-<端>-<版本>-<arch>.dmg` 与 `.zip` |
| 界面配置位置 | 便携 exe 同目录 / NSIS 安装目录 | 原生可执行文件同目录；deb 使用内置默认值，也可用 `--config` 指定 | 便携 zip 的 `<产品>.app/Contents/`；dmg 使用内置默认值，也可用 `--config` 指定 |

约定：

- **版本**：版本源在各工程源码里（`dist` 不放单独的 `VERSION` 文本文件）：
  - Go 工程：模块根目录 `VERSION` + `version.go`（`//go:embed VERSION`）；`GET /health` 的 `version` 返回它，Windows 打包时 `tools/winres` 把它写成 exe 的 Windows 版本资源（右键属性 → 详细信息：文件版本、产品版本、产品名称、文件说明、公司等；`FileVersion` 与 `VERSION` 文本一致，固定版本字段为 `x.y.z.0`）。
  - 三个 Wails 界面的版本来自各自 `wails.yaml` 的 `project.version`；IDC 后台版本仍来自 `3zy-IDC/web/package.json`。`scripts/version.sh` 会将其与模块 `VERSION` 同步。
  - 修改版本用脚本（同步界面元数据与模块 `VERSION`，安装包/便携产物文件名随之变化）：

    ```bash
    bash scripts/version.sh                       # 列出全部工程版本
    bash scripts/version.sh set guardian 0.2.0    # 修改单个工程（idc portal cashierd clientmgr layer3 diskless guardian patcher cashier）
    bash scripts/version.sh set all 0.2.0         # 修改全部工程
    ```

    当前版本：全部工程统一 **0.2.0**（idc / portal / cashierd / clientmgr / layer3 / diskless / guardian / patcher / cashier）。package.sh 会校验三个 Wails UI 的 `wails.yaml` 版本和对应 `VERSION` 一致。
- **配置**：所有接口地址、端口、密钥都在 JSON 配置里。Go 服务读取顺序：`-config <文件>` → 程序同目录 `<程序>.json` → 当前目录 `<程序>.json`（都是覆盖默认值，未知键报错）。桌面端配置名为 `y-client-netbar-user-ui.json` / `y-client-cashier-ui.json` / `portal-ui.json`；Wails UI 在 Windows 便携版与 NSIS 安装目录、Linux 原生程序同目录、macOS 便携 `.app/Contents/` 查找配置；Linux deb 与 macOS dmg 使用内置默认值，也可用 `--config` 指定文件。开发时从当前目录或模块目录查找。收银端配置优先级为 `--base` → `NETBAR_CASHIER_URL` → JSON `base` → `http://127.0.0.1:19300`；`--config` 指定 JSON 文件路径。具体示例见 `docs/RUNNING.md`。
  - 唯一保留的命令行参数：`-config <路径>`（所有 Go 程序）和 `guardian -service install|start|stop|uninstall`（Windows 服务）。
- **界面形态**：顾客机、看板与收银端均由 Wails 提供 Windows 单 exe + NSIS、Linux 原生可执行文件 + deb、macOS `.app` + dmg；使用系统 WebView（Windows 为 WebView2），不再捆绑 Chromium。Linux 发布物不包含 GTK/WebKitGTK 运行库，目标机需自行安装。
- **客户端目录约定**：`y-client-netbar-user-guardian`、`y-client-netbar-user-patcher` 与界面便携产物同在 `3zy-client/y-client-netbar-user/`；看门狗默认守护同目录的界面与补丁通道。若界面改用安装包装到别处，把 `y-client-netbar-user-guardian.json` 的 `watch-ui` / `watch-ui-dir` 指向安装目录的界面程序及其目录。
- **运行数据**：`data/`、`cache/`、`*.db`、`updates/`、日志在运行时所在目录生成，不在 dist 内。

## 3. 从 dist 启动

各程序在各自大目录下运行即自动读取同目录 JSON 配置（默认 SQLite，首次启动自动建库）。完整说明见 `dist/README.md`，Windows 摘要（Linux 可执行文件无后缀，macOS 解压 `y-client-netbar-user-ui.zip` 得 `.app`）：

```bash
# IDC：管理后台 http://127.0.0.1:19000/ 由 3zy-IDC 内嵌提供，默认账号 admin / admin123（改 idcd.json）
cd dist/3zy-IDC && ./3zy-IDC.exe

# 门店服务端：y-server-cashier :9101、y-server-clientmgr :9103、portal :19001
cd dist/3zy-server/portal && ./y-server-cashier.exe & ./y-server-clientmgr.exe & ./portald.exe &
../portal-ui/portal-ui.exe                           # 服务端看板（便携版，配置 portal-ui.json）

# 游戏同步服务器 / 无盘服务器（改各自 json 里的 idc / portal 地址）
cd dist/3zy-server/y-server-resource-layer3 && ./y-server-resource-layer3.exe
cd dist/3zy-server/y-server-diskless        && ./y-server-diskless.exe

# 顾客机：guardian :19100、patcher :19210
cd dist/3zy-client/y-client-netbar-user && ./y-client-netbar-user-guardian.exe & ./y-client-netbar-user-patcher.exe &
./y-client-netbar-user-ui.exe                                             # 顾客客户端界面（便携版，配置 y-client-netbar-user-ui.json）

# 收银机：y-client-cashier :19300（内嵌收银台网页）
cd dist/3zy-client/y-client-cashier && ./y-client-cashier.exe &
./y-client-cashier-ui.exe                                        # 收银台界面（便携版，配置 y-client-cashier-ui.json）
```

常用配置键（详见各 JSON 文件）：`idcd.json` 的 `addr`/`db`/`dsn`/`admin-user`/`admin-pass`/`server-secrets`；`portald.json` 的 `addr`/`idc`/`server-id`/`server-secret`/`cashier-secret`/`updates-dir`/`cashier`/`clientmgr`；`layer3d.json` 的 `addr`/`idc`/`server-id`/`secret`/`peers`；`disklessd.json` 的 `addr`/`portal`/`strict-auth`；`y-client-netbar-user-guardian.json` 的 `addr`/`portal`/`machine-id`/`games-root`/`apps-root`/`watch-*`；`y-client-netbar-user-patcher.json` 的 `peer-addr`/`portal`/`peers`/`poll`；`y-client-cashier.json` 的 `addr`/`portal`/`secret`。

## 4. 更新包 zip（dist/packages/）与自动更新目标

| 文件 | 目标端（`target`） | 内容（对应 dist 组件大目录整包） | 版本来源 |
|---|---|---|---|
| `netbar-idc-<v>.zip` | `idc` | `3zy-IDC(.exe)`、`idcd.json` | `3zy-IDC/VERSION` |
| `netbar-client-<v>.zip` | `client` | `y-client-netbar-user/`（guardian、patcher、各自 json、界面便携产物、`y-client-netbar-user-ui.json`）+ `y-client-cashier/`（y-client-cashier、`y-client-cashier.json`、界面便携产物、`y-client-cashier-ui.json`） | `3zy-client/y-client-netbar-user/guardian/VERSION` |
| `netbar-server-<v>.zip` | `server` | `portal/`（portald、y-server-cashier、y-server-clientmgr、y-server-plugin、各自 json）+ `portal-ui/`（看板便携产物、`portal-ui.json`）+ `y-server-resource-layer3/` + `y-server-diskless/` | `3zy-server/portal/VERSION` |

- zip 内路径与 dist 组件目录一致，整目录打包（含程序文件与配置，不含系统运行库及桌面构建工具依赖）；更新包随打包目标系统而定（Windows zip 内含 `.exe`，Linux 内含原生 ELF 可执行文件）。
- 更新目标只有 `idc` / `server` / `client` 三个组件（`3zy-IDC` 的 `packageTargets` 校验）；`wxapp` 走微信平台发布，不作为 IDC 更新目标。
- 上传：IDC 后台「特殊资源 → 更新包」填资源 ID（如 `client`）、名称、目标端（`idc` / `server` / `client`）、版本号（与文件名一致）并选对应 zip；同一资源 ID 再传更高版本即为升级（资源编号沿用）。curl 示例：

```bash
TOKEN=$(curl -s --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:19000/api/login \
  | python -c "import sys,json;print(json.load(sys.stdin)['token'])")
curl -s --noproxy '*' -X POST -H "X-Admin-Token: $TOKEN" \
  -F id=client -F "name=顾客客户端 0.2.0" -F target=client -F version=0.2.0 -F enabled=1 \
  -F "file=@dist/packages/netbar-client-0.2.0.zip" http://127.0.0.1:19000/api/packages
```

- 同步与安装：IDC 点「同步到服务端」或 `POST /api/sync` → portal 下载并解压到 `<updatesDir>/<target>/<version>/`（默认 `<cache 同级>/updates`，可用 `portald.json` 的 `updates-dir` 覆盖），只升不降，升级后清理旧版本目录，并回报全部组件目标的已安装版本（IDC「服务端已安装版本」表 / `GET /api/server-updates`）。
- portal 只负责落盘到各端目录，不自动重启或替换正在运行的程序：运维/启动脚本从 `updates/<target>/<version>/` 取新文件。细节见 `docs/SPECIAL-RESOURCES.md`。

## 5. 桌面便携产物、安装包与代码签名

三个桌面界面均由 **Wails CLI v3.2.0** 构建，配置分别位于顾客机、收银端和服务端看板目录的 `wails.yaml`：

| 界面目录 | productName | appId | 便携产物（放 dist 端目录） | 安装包（`dist/installers/<端>/`） | 配置文件与关键项 |
|---|---|---|---|---|---|
| `3zy-client/y-client-netbar-user/ui` | `y-client-netbar-user-ui` | `com.netbar.ui` | `3zy-client/y-client-netbar-user/y-client-netbar-user-ui.<系统后缀>` | Windows `ui/netbar-client-ui-setup-<v>.exe`；Linux `ui/netbar-client-ui-<v>-<arch>.deb`；macOS `ui/netbar-client-ui-<v>-<arch>.{dmg,zip}` | `y-client-netbar-user-ui.json` |
| `3zy-server/portal-ui` | `portal-ui` | `com.netbar.dashboard` | `3zy-server/portal-ui/portal-ui.<系统后缀>` | 同上，`dashboard/netbar-server-dashboard-...` | `portal-ui.json` |
| `3zy-client/y-client-cashier/ui` | `y-client-cashier-ui` | `com.netbar.cashier` | `3zy-client/y-client-cashier/y-client-cashier-ui.<系统后缀>` | `cashier/netbar-client-cashier-...` | `y-client-cashier-ui.json`，键 `base` 指向收银业务服务 URL |

其中 Windows 程序后缀为 `.exe`、Linux 为无后缀 ELF 可执行文件、macOS 便携产物为 `.zip`。

- **Windows**：Wails 生成单 exe 便携版与可选择安装目录的 NSIS 安装包；WebView2 Runtime 可由安装包引导安装。`package.sh` 使用 Windows SDK SignTool 对便携 exe 与安装包签名，并以 `Get-AuthenticodeSignature` 校验，不请求外部时间戳服务器。本机时钟不是可信时间戳；没有可信时间戳时，Windows 会按验证时的本机时间检查签名证书有效期，证书过期后签名不再具有时间戳提供的过期后验证能力。开发自签名证书由 `powershell -NoProfile -ExecutionPolicy Bypass -File scripts/sign-cert.ps1 [-Force]` 创建，证书密码取 `NETBAR_CERT_PASSWORD`（默认 `netbar-dev`）；生产环境设置 `NETBAR_CERT_FILE` 与 `NETBAR_CERT_PASSWORD`。证书与密码不入库；自签名证书未导入「受信任的根证书颁发机构」前会提示未知发布者。
- **Linux**：三个 UI 均生成原生可执行文件 + deb。组件归档内只带可执行文件和 JSON 配置，不携带 GTK/WebKitGTK 等运行库；目标机必须安装兼容的 GTK4/WebKitGTK 系统包。deb 可用 `sudo apt install ./<安装包>.deb` 安装。
- **macOS**：三个 UI 均生成 `.app` + dmg，`.app` 另压成便携 zip。macOS 打包需在目标架构的 Mac 本机完成。

## 6. 跨平台 / 跨架构与 CI

| 目标 | Go 程序（9 个） | 桌面界面（3 个 Wails） | 本机可行性 |
|---|---|---|---|
| Windows x64（`windows/amd64`） | ✅ | 便携 exe + NSIS（签名） | Release 工作流在 Windows runner 打包 |
| Windows x86（`windows/386`） | ✅（带版本资源） | 仅 `SKIP_INSTALLERS=1` | 本机实测 Go 交叉编译通过 |
| Windows ARM64（`windows/arm64`） | ✅（带版本资源） | 仅 `SKIP_INSTALLERS=1` | Go 交叉编译（CI 验证） |
| Linux x64（`linux/amd64`） | ✅ | 原生可执行文件 + deb（在 Linux 本机） | Go 交叉编译实测通过；Release 工作流由 ubuntu-latest 原生打包 |
| Linux ARM64（`linux/arm64`） | ✅ | 需在 ARM64 Linux 本机打包 | Go 交叉编译实测通过 |
| macOS x64（`darwin/amd64`） | ✅ | dmg + 便携 zip（在 Intel Mac 本机） | Go 交叉编译实测通过；需在 Intel Mac 验证桌面打包 |
| macOS ARM64（`darwin/arm64`） | ✅ | dmg + 便携 zip（在 Apple Silicon 本机） | Go 交叉编译实测通过；Release 工作流由 macos-15 原生打包 |

`.github/workflows/`（GitHub Actions）：

- **ci.yml**：持续集成总入口（push `main` / PR / 手动），调用可复用的 `test.yml` 与 `build.yml`。
- **test.yml**：ubuntu-latest 上 `bash -n` 检查全部脚本、`make test` 跑全部 Go 模块单元测试、`npm ci && npm run build` 重建 `3zy-IDC/web/dist` 并校验与仓库提交的内嵌前端一致。
- **build.yml**：只运行 `cross` 矩阵（ubuntu-latest，7 个）：`SKIP_WEB=1 SKIP_INSTALLERS=1 TARGET_OS=<os> GOARCH=<arch> bash scripts/package.sh`，产出 `windows/{amd64,386,arm64}`、`linux/{amd64,arm64}`、`darwin/{amd64,arm64}` 的 Go 程序 + 配置 + 更新包及规范化组件归档，上传 artifact `netbar-<os>-<arch>-go`。main push、PR 和手动 CI 均不执行 Windows、Linux、macOS 原生打包。
- **release.yml**：推送 `v*` 标签或手动指定标签 → 三平台原生打包 → 只汇总 `dist/` 根目录的规范化发布附件 → 校验附件数量、唯一性并生成 `SHA256SUMS.txt` → 上传 GitHub Release；重发时删除不符合本规范命名的附件，避免同一产物以多个文件名并存。文件清单见 [RELEASE_PACKAGING.md](./RELEASE_PACKAGING.md)。
- **deploy.yml**：Release 发布后（或手动 `workflow_dispatch`，可选平台与 `dry_run`）→ 下载对应平台的组件包（Linux `.tar.gz`，Windows/macOS `.zip`）→ Linux 包在上传前转换为 IDC 接口需要的 ZIP → 登录 IDC 上传到 `/api/packages`（`id=target`、`version=<version>`）→ 触发 `POST /api/sync`。需在仓库 Secrets 配置 `IDC_URL`、`IDC_ADMIN_USER`、`IDC_ADMIN_PASS`（`production` 环境）。
- **security.yml**：`govulncheck` 逐个扫描 13 个 Go 模块、PR 上 `dependency-review-action`（高危失败）、每周一 `npm audit --omit=dev`（非阻塞）。
- **复合 Action** `.github/actions/setup-env`：安装 Go（版本取自 `go.work`）与 Node 22，启用 Go 模块与 IDC 前端 `package-lock.json` 的 npm 缓存，供各工作流复用。
- **dependabot.yml** 每周检查 github-actions / 13 个 gomod 模块 / 4 个 npm 前端目录；**CODEOWNERS** 默认 `@3ziye`；Issue / Discussion 模板与 PR 模板在 `.github/` 下。

## 7. 不包含 / 后续

- `tools/`（`idcspider` 爬虫、`icongen` 图标生成器、`winres` 版本资源生成器、`testdata` 测试数据工具等开发工具）。
- `common/`（跨端公共 Go 包 `common/go/`，作为库被各模块引用，不单独发布）。
- IDC 爬虫素材（`3zy-IDC/output/spider-assets/`）与各程序数据库等运行数据。
- 桌面安装包未做自动更新与增量升级；更新包安装后仍需运维替换文件/重装。
- 服务端 Go 程序（portal / 游戏同步 / 无盘）的原生安装器（含端选择）尚未实现，当前以组件归档 + 配置部署。
- macOS 公证、正式 Windows 代码签名证书、Linux 软件源签名均未配置。

## 8. 验证记录（2026-12-22）

- 版本：全部工程 `VERSION` 与 Wails `wails.yaml` 统一为 **0.2.0**（`bash scripts/version.sh set all 0.2.0`，`bash scripts/version.sh` 列表一致）。
- Go 交叉编译（本机 Windows，`SKIP_WEB=1 SKIP_INSTALLERS=1 DIST_DIR=.run/dist-test-<os>-<arch>`）：`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`、`windows/386` 全部退出码 0，`file` 确认产物格式（ELF x86-64 / ELF aarch64 / Mach-O x86_64 / Mach-O arm64 / PE32 i386），6 类更新包 zip 与 `dist/README.md` 生成、自检通过；`TARGET_OS` 跨平台时必须设 `SKIP_INSTALLERS=1`（Wails UI 需在目标系统本机构建）。
- Windows amd64 Wails 构建：在三个 UI 模块分别运行 `wails3 build --targets windows/amd64` 均成功；三个模块的 `go test ./...` 与 `go test -tags wails ./...` 均通过。两类 UI 单元脚本、renderer JavaScript 语法检查也通过。
- `bash scripts/e2e.sh` 退出码 0：107 项 PASS / 0 FAIL（含各端 `/health` 版本与 `VERSION` 一致为 0.2.0、上报体系 y-server-clientmgr 与 IDC 中 `A01` 带客户端版本 0.2.0）。
- Wails 安装包构建计划：三个 UI 的 `wails3 build --targets windows/amd64 --formats nsis --plan` 均通过；本机未安装 NSIS，因此未实际生成/安装 NSIS 包。Wails 桌面运行时交互和 Linux/macOS 打包仍需在对应环境验证；CI 工作流尚未在 GitHub 上实际运行。
