# 打包（dist 发布产物）

IDC、服务端、游戏同步、无盘、客户端、收银端各端的发布产物由一条命令打包到仓库根目录 `dist/`（`dist/` 已被 `.gitignore` 忽略，不入库）。产物按大目录分端，包含**程序（内嵌前端与版本）+ JSON 配置 + 版本文件**，可直接分发运行；另有 Electron 安装包（NSIS，已代码签名）与 `dist/packages/` 下按大目录的更新包 zip。

## 1. 一键打包

```bash
bash scripts/package.sh
```

前置条件：

- **Go 1.26+**（版本见 `go.work`）。在 `go.work` 工作区内构建，固定 `GOOS=windows CGO_ENABLED=0`；SQLite 为纯 Go 驱动，无需 CGO。
- **Node.js 18+** 与 `3zy-IDC/web/node_modules`（先构建 IDC 管理后台 `web/dist`，idcd 编译时**内嵌**它，不再从磁盘读取）。
- **Python 3**（生成 zip 更新包）。
- **Electron 与 electron-builder**：三个界面目录（`3zy-client/ui`、`3zy-server/portal`、`3zy-cashier/ui`）已安装 `node_modules/electron` 与 `node_modules/electron-builder`（`npm install` 即得）；electron-builder 使用本机缓存（`%LOCALAPPDATA%\electron-builder\Cache` 的 nsis / winCodeSign），Electron 运行时通过 `electronDist: node_modules/electron/dist` 直接取本地，不联网下载。
- **PowerShell**（生成开发用签名证书、校验安装包签名）。

可选环境变量：

| 变量 | 默认 | 说明 |
|---|---|---|
| `GOARCH` | `amd64` | 目标 Windows 架构（如 `386`） |
| `WITH_ELECTRON` | `1` | 设为 `0` 不拷贝 Electron 运行时到 `dist/*/ui` / `dist/server/dashboard`（`node_modules/electron`） |
| `SKIP_WEB` | `0` | 设为 `1` 跳过 `npm run build`，直接使用现有 `3zy-IDC/web/dist` |
| `SKIP_INSTALLERS` | `0` | 设为 `1` 跳过 Electron 安装包打包与签名 |
| `NETBAR_CERT_FILE` | `certs/netbar-codesign.pfx` | 代码签名证书；不存在时自动调用 `scripts/sign-cert.ps1` 生成开发自签名证书 |
| `NETBAR_CERT_PASSWORD` | `netbar-dev` | 证书密码（与开发证书一致） |
| `GO` | `go` | 指定 go 可执行文件 |

脚本流程：清空并重建 `dist/` → 构建 IDC 管理后台 `web/dist` → 编译 9 个 Go 程序（`-trimpath -ldflags "-s -w"`；`idcd` 内嵌 `web/dist`，`cashierd` 内嵌收银台网页）→ 拷贝各程序 JSON 配置与 `VERSION` 到程序同目录 → 拷贝三个 Electron 界面（源码 + 配置 + 运行时）→ 按大目录生成 6 个更新包 zip → 用 electron-builder 打三个 NSIS 安装包并签名、校验签名 → 写 `dist/README.md` → 自检产物是否齐全。任一编译/打包/拷贝失败即中止（`set -euo pipefail`）。

## 2. 产物结构

```
dist/
├── README.md                              # 自动生成：结构表 + 快速启动命令 + 更新包说明
├── idc/                                   # IDC（中心机房）  版本 1.0.0
│   ├── idcd.exe                           # 内嵌管理后台前端（web/dist）
│   ├── idcd.json                          # IDC 配置（端口、数据目录、dsn、管理员、server-secrets、微信等）
│   └── VERSION
├── server/                                # 门店服务端
│   ├── portald.exe  portald.json  VERSION          # 1.0.0（同步/聚合/自动更新）
│   ├── billingd.exe  billingd.json  VERSION.billing   # 1.0.0
│   ├── clientmgrd.exe  clientmgrd.json  VERSION.clientmgr  # 1.0.0
│   └── dashboard/                         # 服务端看板（Electron）portaldgui.json + main.js/renderer/icons + node_modules/electron
├── layer3/                                # 游戏同步服务器 1.0.0
│   ├── layer3d.exe  layer3d.json  VERSION
├── diskless/                              # 无盘服务器 1.0.0
│   ├── disklessd.exe  disklessd.json  VERSION
├── client/                                # 顾客机
│   ├── bin/guardiand.exe  guardiand.json  VERSION   # 1.1.0
│   ├── bin/patchd.exe  patchd.json  VERSION.patchd  # 1.0.0
│   └── ui/                                # 客户端界面（Electron）NetBarUI.json + main.js/preload.js/renderer/assets/icons + node_modules/electron
├── cashier/                               # 收银机
│   ├── bin/cashierd.exe                   # 内嵌收银台网页，版本 2.0.0
│   ├── bin/cashierd.json  bin/VERSION
│   └── ui/                                # 收银台界面（Electron）CashierUI.json + main.js/icon.* + node_modules/electron
├── installers/                            # Electron 安装包（NSIS，已代码签名，每个约 120MB）
│   ├── client/netbar-client-setup-<guardiand 版本>.exe
│   ├── dashboard/netbar-dashboard-setup-<portald 版本>.exe
│   └── cashier/netbar-cashier-setup-<cashierd 版本>.exe
└── packages/                              # 更新包 zip（按大目录，可直接上传到 IDC 特殊资源 → 更新包）
    ├── netbar-idc-<idcd 版本>.zip
    ├── netbar-server-<portald 版本>.zip
    ├── netbar-layer3-<layer3d 版本>.zip
    ├── netbar-diskless-<disklessd 版本>.zip
    ├── netbar-client-<guardiand 版本>.zip
    └── netbar-cashier-<cashierd 版本>.zip
```

约定：

- **版本文件**：每个工程根目录有 `VERSION`（`3zy-IDC`、`3zy-server/{portal,billing,clientmgr}`、`3zy-layer3`、`3zy-diskless`、`3zy-client/{guardian,patcher}`、`3zy-cashier`）。Go 程序编译时通过 `//go:embed VERSION` 内嵌，`GET /health` 的 `version` 字段返回，界面「关于」弹窗读取展示；`dist` 各目录也附带 `VERSION`。修改版本用脚本（同时同步界面 `package.json` 的 `version`，安装包文件名随之变化）：

  ```bash
  bash scripts/version.sh                       # 列出全部工程版本
  bash scripts/version.sh set guardian 1.2.0    # 修改单个工程（idc portal billing clientmgr layer3 diskless guardian patcher cashier）
  bash scripts/version.sh set all 1.2.0         # 修改全部工程
  ```

  当前版本：idc 1.0.0、portal 1.0.0、billing 1.0.0、clientmgr 1.0.0、layer3 1.0.0、diskless 1.0.0、guardian 1.1.0、patcher 1.0.0、cashier 2.0.0。package.sh 会校验界面 `package.json` 版本与 `VERSION` 一致（不一致时提示先跑 `version.sh`）。
- **配置**：所有接口地址、端口、密钥都在 JSON 配置里，不再用命令行参数。Go 程序读取顺序：`-config <文件>` → 程序同目录 `<程序>.json` → 当前目录 `<程序>.json`（都是覆盖默认值，未知键报错）。三个 Electron 界面读自身目录的 `NetBarUI.json` / `CashierUI.json` / `portaldgui.json`（安装包里读安装目录即 exe 同目录的该文件）。键名见 `docs/RUNNING.md` 与各 `.json` 文件本身（键与端口一一对应）。
  - 唯一保留的命令行参数：`-config <路径>`（所有 Go 程序）和 `guardiand -service install|start|stop|uninstall`（Windows 服务）。
- **客户端目录约定**：`guardiand.exe` 与 `patchd.exe` 同在 `client/bin/`；看门狗默认守护同目录 `patchd.exe` 与 `../ui/node_modules/electron/dist/electron.exe`。若界面改用安装包安装，把 `guardiand.json` 的 `watch-netbarui` / `watch-ui-dir` 指向安装目录的 `NetBarUI.exe` 及其目录。
- **运行数据**：`data/`、`cache/`、`*.db`、`updates/`、日志在运行时目录生成，不在 dist 内。

## 3. 从 dist 启动

各程序在各自目录下运行时自动读取同目录 JSON 配置（默认 SQLite，首次启动自动建库）。完整说明见 `dist/README.md`，摘要：

```bash
# IDC：管理后台 http://127.0.0.1:19000/ 由 idcd 内嵌提供，默认账号 admin / admin123（改 idcd.json）
cd dist/idc && ./idcd.exe

# 门店服务端：billingd :9101、clientmgrd :9103、portald :19001
cd dist/server && ./billingd.exe & ./clientmgrd.exe & ./portald.exe &
cd dashboard && ./node_modules/electron/dist/electron.exe .        # 服务端看板（可选；portaldgui.json）

# 游戏同步服务器 / 无盘服务器（改各自 json 里的 idc / portal 地址）
cd dist/layer3   && ./layer3d.exe
cd dist/diskless && ./disklessd.exe

# 顾客机：guardiand :19100、patchd :19210
cd dist/client/bin && ./guardiand.exe & ./patchd.exe &
cd ../ui && ./node_modules/electron/dist/electron.exe .            # 客户端界面（NetBarUI.json）

# 收银机：cashierd :19300（内嵌收银台网页）
cd dist/cashier/bin && ./cashierd.exe &
cd ../ui && ./node_modules/electron/dist/electron.exe .            # 收银台界面（CashierUI.json）
```

常用配置键（详见各 JSON 文件）：`idcd.json` 的 `addr`/`db`/`dsn`/`admin-user`/`admin-pass`/`server-secrets`；`portald.json` 的 `addr`/`idc`/`server-id`/`server-secret`/`cashier-secret`/`updates-dir`/`billing`/`clientmgr`；`layer3d.json` 的 `addr`/`idc`/`server-id`/`secret`/`peers`；`disklessd.json` 的 `addr`/`portal`/`strict-auth`；`guardiand.json` 的 `addr`/`portal`/`machine-id`/`games-root`/`apps-root`/`watch-*`；`patchd.json` 的 `peer-addr`/`portal`/`peers`/`poll`；`cashierd.json` 的 `addr`/`portal`/`secret`。

## 4. 更新包 zip（dist/packages/）与自动更新目标

| 文件 | 目标端（`target`） | 内容（对应 dist 大目录） | 版本来源 |
|---|---|---|---|
| `netbar-idc-<v>.zip` | `idc` | `idcd.exe`、`idcd.json`、`VERSION` | `3zy-IDC/VERSION` |
| `netbar-server-<v>.zip` | `server` | `portald.exe`、`billingd.exe`、`clientmgrd.exe`、各自 json、`dashboard/`（源码） | `3zy-server/portal/VERSION` |
| `netbar-layer3-<v>.zip` | `layer3` | `layer3d.exe`、`layer3d.json`、`VERSION` | `3zy-layer3/VERSION` |
| `netbar-diskless-<v>.zip` | `diskless` | `disklessd.exe`、`disklessd.json`、`VERSION` | `3zy-diskless/VERSION` |
| `netbar-client-<v>.zip` | `client` | `bin/guardiand.exe`、`bin/patchd.exe`、各自 json、`ui/`（源码） | `3zy-client/guardian/VERSION` |
| `netbar-cashier-<v>.zip` | `cashier` | `bin/cashierd.exe`、`bin/cashierd.json`、`ui/`（源码） | `3zy-cashier/VERSION` |

- zip 内路径与 dist 对应端目录一致；**不含 Electron 运行时**（`node_modules`），更新包只更新程序本体。
- 上传：IDC 后台「特殊资源 → 更新包」填资源 ID（如 `client`）、名称、目标端（`idc` / `server` / `layer3` / `diskless` / `client` / `cashier`）、版本号（与文件名一致）并选对应 zip；同一资源 ID 再传更高版本即为升级（资源编号沿用）。curl 示例：

```bash
TOKEN=$(curl -s -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:19000/api/login \
  | python -c "import sys,json;print(json.load(sys.stdin)['token'])")
curl -s -X POST -H "X-Admin-Token: $TOKEN" \
  -F id=layer3 -F "name=游戏更新 1.0.0" -F target=layer3 -F version=1.0.0 -F enabled=1 \
  -F "file=@dist/packages/netbar-layer3-1.0.0.zip" http://127.0.0.1:19000/api/packages
```

- 同步与安装：IDC 点「同步到服务端」或 `POST /api/sync` → portald 下载并解压到 `<updatesDir>/<target>/<version>/`（默认 `<cache 同级>/updates`，可用 `portald.json` 的 `updates-dir` 覆盖），只升不降，升级后清理旧版本目录，并回报全部 6 类目标的已安装版本（IDC「服务端已安装版本」表 / `GET /api/server-updates`）。
- portald 只负责落盘到各端目录，不自动重启或替换正在运行的程序：运维/启动脚本从 `updates/<target>/<version>/` 取新文件。细节见 `docs/SPECIAL-RESOURCES.md`。

## 5. Electron 安装包与代码签名

三个界面用 **electron-builder 26** 打成 NSIS 安装包，配置在各自 `package.json` 的 `build` 字段（`npm run dist` 也可单独打包，产物在其 `dist/`）：

| 界面目录 | productName | appId | 安装包 | 随装配置（exe 同目录） |
|---|---|---|---|---|
| `3zy-client/ui` | `NetBarUI` | `com.netbar.ui` | `installers/client/netbar-client-setup-<v>.exe` | `NetBarUI.json` |
| `3zy-server/portal` | `NetBarDashboard` | `com.netbar.dashboard` | `installers/dashboard/netbar-dashboard-setup-<v>.exe` | `portaldgui.json` |
| `3zy-cashier/ui` | `NetBarCashier` | `com.netbar.cashier` | `installers/cashier/netbar-cashier-setup-<v>.exe` | `CashierUI.json` |

- NSIS：非一键（可选择安装目录）、默认按用户安装到 `%LOCALAPPDATA%\Programs\<productName>`、创建桌面与开始菜单快捷方式。配置文件通过 `extraFiles` 放在 exe 同目录，安装后可直接用记事本改地址。
- 签名：`package.sh` 自动生成/使用 `certs/netbar-codesign.pfx`（**已 gitignore**），通过 `CSC_LINK` / `CSC_KEY_PASSWORD` / `CSC_IDENTITY_AUTO_DISCOVERY=false` 传给 electron-builder，对 `NetBarUI.exe` / 安装器 / 卸载器签名，并在打包后用 `Get-AuthenticodeSignature` 校验 `SignerCertificate` 存在（自签名证书链不受信任时 `Status=UnknownError` 属预期，Subject 为 `CN=NetBar Dev Code Signing`）。
- 开发自签名证书：`powershell -NoProfile -ExecutionPolicy Bypass -File scripts/sign-cert.ps1 [-Force]`（密码取 `NETBAR_CERT_PASSWORD`，默认 `netbar-dev`；导出 `.pfx` + `.cer` 到 `certs/`，不进系统证书存储）。
- 生产正式证书：设置 `NETBAR_CERT_FILE=<pfx 路径>`、`NETBAR_CERT_PASSWORD=<密码>` 后运行 `package.sh`（替换默认开发证书；证书与密码不入库）。
- 注意：自签名证书未导入「受信任的根证书颁发机构」前，Windows 运行安装包会提示未知发布者；正式证书可消除该提示。

## 6. 不包含 / 后续

- `3zy-wxapp/`（微信小程序，用微信开发者工具导入，不是 Windows 端程序）。
- `tools/`（`idcspider` 爬虫、`icongen` 图标生成器等开发工具）。
- IDC 爬虫素材（`3zy-IDC/output/spider-assets/`）与各程序数据库等运行数据。
- 安装包未做自动更新（electron-updater）与增量升级；更新包安装后仍需运维替换文件/重装。

## 7. 验证记录（2026-12-22）

- `bash scripts/e2e.sh` 退出码 0：105 项 PASS / 0 FAIL（含 6 类更新包目标安装与 `/api/server-updates` 回报、各端 `/health` 版本与 `VERSION` 一致）。
- `bash scripts/package.sh` 退出码 0，自检通过；dist 内 9 个 exe、各 JSON 配置、`VERSION`、三个安装包、6 个 zip 齐全。
- dist 冒烟（各程序带同目录 JSON 配置直接运行）：
  - `dist/idc/idcd.exe` → `GET /` 返回内嵌管理后台（`assets/index-C3aEdMjI.js` 200，219KB；dist 内无 `web/dist` 目录）；`/health` → `version=1.0.0`；
  - `portald` 1.0.0、`billingd` 1.0.0、`clientmgrd` 1.0.0、`layer3d` 1.0.0、`disklessd` 1.0.0、`guardiand` 1.1.0、`patchd` 1.0.0、`cashierd` 2.0.0 的 `/health` 均返回内嵌版本；`cashierd` 内嵌收银台页面正常（`/health` 的 `version` 2.0.0）；
  - 三个安装包签名校验：`SignerCertificate.Subject = CN=NetBar Dev Code Signing`（自签名，链不受信任）；解包后的 `NetBarUI.exe` 同样带签名，`NetBarUI.json` 位于 exe 同目录。
- 未验证：安装包未实际双击安装到本机（NSIS 安装流程未实机走完）；Electron 界面安装版窗口未实机打开（只在开发目录与解包目录核对了文件与签名）。
