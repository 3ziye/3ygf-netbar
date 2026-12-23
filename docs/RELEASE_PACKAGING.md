# NetBar 发布打包规范

本文规定 GitHub Release 最终附件的命名、格式、内容和校验要求。Release 附件在页面上以扁平列表呈现；构建时的 `dist/` 可以保留中间目录，但 Release 只上传本规范列出的最终文件和 `SHA256SUMS.txt`。

## 命名规则

普通文件使用以下格式：

```text
netbar-<component>-<version>-<os>-<arch>.<ext>
```

Windows 安装包在架构后增加 `-setup`：

```text
netbar-<component>-<version>-windows-amd64-setup.exe
```

约定：

- `component` 只能是 `client`、`cashier`、`dashboard`、`server`、`idc`、`layer3` 或 `diskless`，统一小写。
- `version` 使用对应组件源码中的版本，不从 Release tag 推导。Release tag 与组件版本通常一致，但两者是独立值。
- `os` 使用 `linux`、`windows`、`darwin`；macOS 不使用 `mac` 或 `macos`。
- `arch` 使用 Go 架构名，例如 `amd64`、`arm64`。
- Linux 桌面包和服务端包使用 `.tar.gz`；Linux 桌面安装包使用 `.deb`。
- Windows/macOS 桌面便携包及服务端包使用 `.zip`；Windows 安装包使用 `-setup.exe`；macOS 安装包使用 `.dmg`。

## 发布文件清单

| 组件 | Linux | Windows | macOS |
|---|---|---|---|
| `client` | `.deb`、`.tar.gz` | `-setup.exe`、`.zip` | `.dmg`、`.zip` |
| `cashier` | `.deb`、`.tar.gz` | `-setup.exe`、`.zip` | `.dmg`、`.zip` |
| `dashboard` | `.deb`、`.tar.gz` | `-setup.exe`、`.zip` | `.dmg`、`.zip` |
| `server` | `.tar.gz` | `.zip` | `.zip` |
| `idc` | `.tar.gz` | `.zip` | `.zip` |
| `layer3` | `.tar.gz` | `.zip` | `.zip` |
| `diskless` | `.tar.gz` | `.zip` | `.zip` |

例如，版本为 `0.1.0` 时，文件名包括：

```text
netbar-client-0.1.0-linux-amd64.deb
netbar-client-0.1.0-linux-amd64.tar.gz
netbar-client-0.1.0-windows-amd64-setup.exe
netbar-client-0.1.0-windows-amd64.zip
netbar-client-0.1.0-darwin-arm64.dmg
netbar-client-0.1.0-darwin-arm64.zip
netbar-server-0.1.0-linux-amd64.tar.gz
netbar-server-0.1.0-windows-amd64.zip
netbar-server-0.1.0-darwin-arm64.zip
```

完整的 `0.1.0` 清单按上表展开；此外只发布一份 `SHA256SUMS.txt`。

完整的平铺附件清单示例（所有组件版本均为 `0.1.0`）：

```text
dist/
├── SHA256SUMS.txt
├── netbar-client-0.1.0-linux-amd64.deb
├── netbar-client-0.1.0-linux-amd64.tar.gz
├── netbar-client-0.1.0-windows-amd64-setup.exe
├── netbar-client-0.1.0-windows-amd64.zip
├── netbar-client-0.1.0-darwin-arm64.dmg
├── netbar-client-0.1.0-darwin-arm64.zip
├── netbar-cashier-0.1.0-linux-amd64.deb
├── netbar-cashier-0.1.0-linux-amd64.tar.gz
├── netbar-cashier-0.1.0-windows-amd64-setup.exe
├── netbar-cashier-0.1.0-windows-amd64.zip
├── netbar-cashier-0.1.0-darwin-arm64.dmg
├── netbar-cashier-0.1.0-darwin-arm64.zip
├── netbar-dashboard-0.1.0-linux-amd64.deb
├── netbar-dashboard-0.1.0-linux-amd64.tar.gz
├── netbar-dashboard-0.1.0-windows-amd64-setup.exe
├── netbar-dashboard-0.1.0-windows-amd64.zip
├── netbar-dashboard-0.1.0-darwin-arm64.dmg
├── netbar-dashboard-0.1.0-darwin-arm64.zip
├── netbar-server-0.1.0-linux-amd64.tar.gz
├── netbar-server-0.1.0-windows-amd64.zip
├── netbar-server-0.1.0-darwin-arm64.zip
├── netbar-idc-0.1.0-linux-amd64.tar.gz
├── netbar-idc-0.1.0-windows-amd64.zip
├── netbar-idc-0.1.0-darwin-arm64.zip
├── netbar-layer3-0.1.0-linux-amd64.tar.gz
├── netbar-layer3-0.1.0-windows-amd64.zip
├── netbar-layer3-0.1.0-darwin-arm64.zip
├── netbar-diskless-0.1.0-linux-amd64.tar.gz
├── netbar-diskless-0.1.0-windows-amd64.zip
└── netbar-diskless-0.1.0-darwin-arm64.zip
```

## 文件内容与版本来源

### 组件包

- `client`、`cashier`、`server`、`idc`、`layer3` 和 `diskless` 的归档包是对应 `dist/<component>/` 运行目录的完整包，包含程序、同目录配置，以及该组件需要的便携界面文件。
- Linux 归档包为 `.tar.gz`；Windows 和 macOS 归档包为 `.zip`。归档内部使用相对于组件目录的路径，不额外套一层带版本号的目录。
- `dashboard` 的 `.zip` / `.tar.gz` 是单独的便携看板应用包；它与 `server` 完整组件包用途不同。`server` 包继续包含服务端看板文件，以保持服务端更新包完整。
- 桌面 `.deb`、`-setup.exe`、`.dmg` 是可安装的 Electron 安装包，不替代同组件的完整运行目录归档。
- Linux AppImage、Windows 便携 exe 和 Electron 原始 macOS zip 不作为额外、重复的 Release 附件上传；它们只作为相应组件归档的内容，或用于生成 `dashboard` 便携包。

版本来源：

| 组件 | 版本源 |
|---|---|
| `client` | `3zy-client/y-client-netbar-user/guardian/VERSION` |
| `cashier` | `3zy-client/y-client-cashier/VERSION` |
| `dashboard`、`server` | `3zy-server/portal/VERSION`（看板：`3zy-server/portal-ui/package.json`） |
| `idc` | `3zy-IDC/VERSION` |
| `layer3` | `3zy-server/y-server-resource-layer3/VERSION` |
| `diskless` | `3zy-server/y-server-diskless/VERSION` |

### 校验和

`SHA256SUMS.txt` 使用标准 `sha256sum` 文本格式，按文件名排序，逐一列出本次 Release 上传的所有最终附件；不对 `SHA256SUMS.txt` 自身计算校验和。下载后可在包含这些文件的目录执行：

```bash
sha256sum --check SHA256SUMS.txt
```

Windows 可使用 Git Bash、WSL 或其他兼容 SHA-256 清单格式的工具进行校验。

## IDC 更新包兼容性

IDC `/api/packages` 当前接收 ZIP 更新包。Release 采用本规范后，Deploy workflow 必须在上传前将 Linux `.tar.gz` 转换为 ZIP，并保留归档内相对路径和文件权限；Windows/macOS 的 `.zip` 可直接上传。转换后的临时 ZIP 不是额外的 Release 附件。

Deploy 只上传 `idc`、`server`、`layer3`、`diskless`、`client` 和 `cashier` 六类更新包；`dashboard` 是独立桌面应用，不是 IDC 更新目标。

## 去重与发布检查

Release 附件必须满足以下条件：

1. 只上传本规范列出的最终文件，不上传 `dist/installers/`、`dist/packages/` 等中间目录中的原始产物。
2. 每个组件、平台和用途只保留一个文件；不得同时上传同一 Electron 文件的原始名与规范名，也不得重复上传内容完全相同的附件。
3. 不混用 `NetBar*`、`netbar-*` 大小写风格；Release 文件名全部以小写 `netbar-` 开头。
4. 每个文件名均包含组件、组件版本、操作系统和架构；Windows 安装包额外使用 `-setup.exe` 后缀。
5. Release 附件齐全后再生成 `SHA256SUMS.txt`，并检查清单中的每个文件都存在且校验通过。
6. 同一 Release 重发新格式附件时，应移除旧格式附件，避免新旧命名并存。

## 发布流程说明

`docs/PACKAGING.md` 说明本地 `dist/` 的构建结构和运行方式；本文件定义 GitHub Release 的最终附件契约。Release 与 Deploy workflow 按本规范筛选、命名和上传文件，不能直接将所有构建目录内容复制到 Release。

Release workflow 从每个平台构建产生的 `dist/` 根目录收集规范化文件，合并后生成唯一的 `SHA256SUMS.txt`，检查附件数量及重复内容，再上传。更新已有 Release 时会覆盖同名规范附件并移除旧格式附件。

Deploy workflow 只选择六类 IDC 更新目标，不会将 dashboard 安装包当作更新包上传；Linux 归档在提交给 IDC 前转换为 ZIP。
