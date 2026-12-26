# 三叶芽发布打包规范

本文规定 GitHub Release 最终附件的命名、格式、内容和校验要求。Release 附件在页面上以扁平列表呈现；构建时的 `dist/` 可以保留中间目录，但 Release 只上传本规范列出的最终文件和 `SHA256SUMS.txt`。

> 0.3.0 起打包组件归并：`client + cashier` 合并为 `3zy-client`（顾客侧），`dashboard + server + layer3 + diskless` 合并为 `3zy-server`（门店侧）；顶层只保留与源码架构目录同名的 `3zy-IDC`、`3zy-client`、`3zy-server`、`3zy-wxapp` 四个组件，安装/部署时再按端区分。

## 命名规则

组件归档以架构目录名开头，格式如下（`component` 为 `IDC` / `client` / `server`）：

```text
3zy-<component>-<version>-<os>-<arch>.<ext>
```

移动端扩展 `3zy-wxapp` 为平台无关源码包，不带 os/arch：

```text
3zy-wxapp-<version>.zip
```

分端安装包以界面程序名开头，Windows 安装包以 `-setup` 结尾：

```text
<界面程序名>-<version>-<os>-<arch>-setup.exe
<界面程序名>-<version>-<os>-<arch>.<deb|dmg>
```

约定：

- 组件名与源码架构目录名一致：`3zy-IDC` / `3zy-client` / `3zy-server` / `3zy-wxapp`，不带 `netbar-` 前缀，也不使用 `idc` / `ui` / `cashier` / `dashboard` 等别名。
- 界面程序名与界面目录名及配置文件名一致：`y-client-netbar-user-ui` / `y-client-cashier-ui` / `portal-ui`；Go 服务端（portal / 游戏同步 / 无盘）当前通过组件归档 + 配置部署，安装器在规划中（见 TODO）。
- IDC 更新包的 `target` 仍是 `idc`、`server`、`client` 三个逻辑端点（见「IDC 更新包格式」），与归档文件名的 `3zy-IDC` / `3zy-server` / `3zy-client` 一一对应。
- `version` 使用对应组件源码中的版本，不从 Release tag 推导。Release tag 与组件版本通常一致，但两者是独立值。
- `os` 使用 `linux`、`windows`、`darwin`；macOS 不使用 `mac` 或 `macos`。
- `arch` 使用 Go 架构名，例如 `amd64`、`arm64`。
- Linux 组件包使用 `.tar.gz`；Windows/macOS 组件包使用 `.zip`。
- Windows 分端安装包使用 `-setup.exe`；Linux 分端安装包使用 `.deb`；macOS 分端安装包使用 `.dmg`。

## 发布文件清单

| 组件 | Linux | Windows | macOS |
|---|---|---|---|
| `3zy-IDC` | `.tar.gz` | `.zip` | `.zip` |
| `3zy-client` | `.tar.gz` | `.zip` | `.zip` |
| `3zy-server` | `.tar.gz` | `.zip` | `.zip` |
| `3zy-wxapp` | `.zip`（平台无关） | `.zip`（平台无关） | `.zip`（平台无关） |

分端安装包（Wails 桌面界面，随平台可选）：

| 端 | 所属组件 | Linux | Windows | macOS |
|---|---|---|---|---|
| `y-client-netbar-user-ui`（顾客客户端界面） | `3zy-client` | `.deb` | `-setup.exe` | `.dmg` |
| `y-client-cashier-ui`（收银台界面） | `3zy-client` | `.deb` | `-setup.exe` | `.dmg` |
| `portal-ui`（服务端看板） | `3zy-server` | `.deb` | `-setup.exe` | `.dmg` |

例如，版本为 `0.3.0` 时，附件包括：

```text
3zy-IDC-0.3.0-linux-amd64.tar.gz
3zy-IDC-0.3.0-windows-amd64.zip
3zy-IDC-0.3.0-darwin-arm64.zip
3zy-client-0.3.0-linux-amd64.tar.gz
3zy-client-0.3.0-windows-amd64.zip
3zy-client-0.3.0-darwin-arm64.zip
3zy-server-0.3.0-linux-amd64.tar.gz
3zy-server-0.3.0-windows-amd64.zip
3zy-server-0.3.0-darwin-arm64.zip
3zy-wxapp-0.3.0.zip
y-client-netbar-user-ui-0.3.0-windows-amd64-setup.exe
y-client-cashier-ui-0.3.0-windows-amd64-setup.exe
portal-ui-0.3.0-windows-amd64-setup.exe
```

每个平台的组件归档为 3 份（`3zy-IDC` / `3zy-client` / `3zy-server`），加上平台无关的 `3zy-wxapp` 与该平台的 3 份分端安装包；此外只发布一份 `SHA256SUMS.txt`。

## 文件内容与版本来源

### 组件归档

- 归档包是对应 `dist/<组件>/` 运行目录的完整包，内部保留相对路径（`dist/3zy-IDC/...` → 归档根为 `3zy-IDC.exe`、`3zy-IDC.json`；`dist/3zy-client/...` → 归档内为 `y-client-netbar-user/`、`y-client-cashier/` 子目录）。
  - `3zy-client` 归档包含顾客侧全部端：`y-client-netbar-user/`（guardian + patcher + 顾客客户端界面）与 `y-client-cashier/`（收银端服务 + 收银台界面）。
  - `3zy-server` 归档包含门店侧全部端：`portal/`（门户中心 + 计费 + 客户机管理 + 营销）、`portal-ui/`（服务端看板）、`y-server-resource-layer3/`（游戏同步）、`y-server-diskless/`（无盘）。
- Linux 归档包为 `.tar.gz`；Windows 和 macOS 归档包为 `.zip`。归档内部使用相对于组件目录的路径，不额外套一层带版本号的目录。
- Linux 组件归档只包含应用 ELF 可执行文件与配置，不包含 GTK/WebKitGTK 系统运行库；运行目标机需自行安装兼容的系统依赖。Windows 便携 exe 和 macOS `.app` 便携 zip 同样只作为组件归档内的程序产物，不额外重复上传。

### 分端安装包

- `.deb`、`-setup.exe`、`.dmg` 是可安装的 Wails 桌面界面安装包，不替代同组件的完整运行目录归档。
- 服务端 Go 程序（portal / 游戏同步 / 无盘）为绿色目录部署；为其提供带端选择的原生安装器在后续版本规划中（见 `TODO.md`）。

版本来源：

| 组件 | 版本源 |
|---|---|
| `3zy-client` | `3zy-client/y-client-netbar-user/guardian/VERSION`（收银端单独版本：`3zy-client/y-client-cashier/VERSION`） |
| `3zy-server` | `3zy-server/portal/VERSION`（看板/游戏同步/无盘各自 VERSION 见 `bash scripts/version.sh`） |
| `3zy-IDC` | `3zy-IDC/VERSION` |
| `3zy-wxapp` | `3zy-wxapp/VERSION` |

### 校验和

`SHA256SUMS.txt` 使用标准 `sha256sum` 文本格式，按文件名排序，逐一列出本次 Release 上传的所有最终附件；不对 `SHA256SUMS.txt` 自身计算校验和。下载后可在包含这些文件的目录执行：

```bash
sha256sum --check SHA256SUMS.txt
```

Windows 可使用 Git Bash、WSL 或其他兼容 SHA-256 清单格式的工具进行校验。

## IDC 更新包格式

IDC `/api/packages` 接收 ZIP 更新包，`target` 仅接受 `idc`、`server`、`client` 三个组件（与 `packageTargets` 一致）；`wxapp` 走微信平台发布，不是 IDC 更新目标。Deploy workflow 在上传前将 Linux `.tar.gz` 转换为 ZIP，并保留归档内相对路径和文件权限；Windows/macOS 的 `.zip` 可直接上传。转换后的临时 ZIP 不是额外的 Release 附件。

Deploy 只上传 `idc`、`server`、`client` 三类更新包；分端安装包（`-setup.exe` / `.deb` / `.dmg`）与 `wxapp` 源码包不会被当作更新包上传。

## 去重与发布检查

Release 附件必须满足以下条件：

1. 只上传本规范列出的最终文件，不上传 `dist/installers/`、`dist/packages/` 等中间目录中的原始产物。
2. 每个组件、平台和用途只保留一个文件；不得同时上传同一产物的原始名与规范名，也不得重复上传内容完全相同的附件。
3. Release 文件名统一以架构目录名（`3zy-IDC` / `3zy-client` / `3zy-server` / `3zy-wxapp`）或界面程序名（`y-client-netbar-user-ui` / `y-client-cashier-ui` / `portal-ui`）开头，不使用 `netbar-` 前缀或旧别名。
4. 每个组件归档文件名均包含组件、组件版本、操作系统和架构；`wxapp` 为平台无关命名；分端安装包额外携带端名并以 `-setup.exe` / `.deb` / `.dmg` 结尾。
5. Release 附件齐全后再生成 `SHA256SUMS.txt`，并检查清单中的每个文件都存在且校验通过。
6. 同一 Release 重发时，应移除不符合本规范命名的附件，避免同一产物以多个文件名并存。

## 发布流程说明

`docs/PACKAGING.md` 说明本地 `dist/` 的构建结构和运行方式；本文件定义 GitHub Release 的最终附件契约。Release 与 Deploy workflow 按本规范筛选、命名和上传文件，不能直接将所有构建目录内容复制到 Release。

Release workflow 从每个平台构建产生的 `dist/` 根目录收集规范化文件：每个平台收集 3 份组件归档和 3 份分端安装包；平台无关的 wxapp 源码包只收集一次。合并后共有 19 个规范附件（9 份组件归档、9 份安装包、1 份 wxapp），再生成唯一的 `SHA256SUMS.txt`，检查附件数量及重复内容后上传。更新已有 Release 时会覆盖同名规范附件并移除不符合本规范命名的附件。

Deploy workflow 只选择 `idc`、`server`、`client` 三类更新目标，不会将分端安装包或 `wxapp` 当作更新包上传；Linux 归档在提交给 IDC 前转换为 ZIP。
