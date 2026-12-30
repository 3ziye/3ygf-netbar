# 桌面端自动更新通道与签名校验

分端桌面安装包（`c-ui` / `cashier-ui` / `portal-ui`，以及 Windows 服务端多端安装器 `netbar-server`）已就绪；本文说明如何把安装包发布到 IDC 的签名更新通道，以及客户端如何验签、下载校验并静默安装。

## 流程

1. **发布方生成 Ed25519 密钥对**（私钥不入库，公钥随客户端分发）：

   ```bash
   cd common/go
   go run ./cmd/updatesign genkey -priv /secure/netbar-update.hex -pub ../../deploy/keys/update.pub
   ```

   仓库随附演示公钥 `deploy/keys/update.pub`，生产发布请自行生成密钥对并替换客户端 `-pub` / `NETBAR_UPDATE_PUB_KEY`。

2. **打包并发布更新清单**：执行 `bash scripts/package.sh` 生成 `dist/` 后，运行：

   ```bash
   NETBAR_UPDATE_PRIV_KEY=/secure/netbar-update.hex \
   NETBAR_DESKTOP_UPDATES_DIR=/srv/idc-data/desktop-updates \
     bash scripts/publish-desktop-updates.sh dist stable
   ```

   脚本从 `dist/` 收集四个产品的安装包，复制到 `<发布目录>/stable/files/`，生成 `<发布目录>/stable/manifest.json` 并用私钥签名，再用公钥验签确认。清单包含每个产品的 `version`、`file`、`sha256`、`size` 与 `published`。

3. **IDC 提供只读 HTTP 通道**：`y-IDC` 默认把 `<data>/desktop-updates` 挂载为更新通道（可用 `NETBAR_DESKTOP_UPDATES_DIR` 覆盖）：

   - `GET /api/desktop-updates/manifest.json?channel=stable`：返回签名清单（无清单时 404）。
   - `GET /api/desktop-updates/files/{file}?channel=stable`：下载安装包（禁止路径穿越与隐藏文件）。

4. **客户端检查、下载与安装**：桌面程序（Wails 托盘/菜单）或运维脚本调用 `common/go/cmd/desktop-update`：

   ```bash
   # 仅检查是否有新版本（输出 JSON：update/product/version/sha256/url）
   desktop-update -idc http://127.0.0.1:21000 -product c-ui -version 0.6.0

   # 下载并校验 SHA-256，再静默安装（NSIS 默认 /S）
   desktop-update -idc http://127.0.0.1:21000 -product c-ui -version 0.6.0 \
     -download C:\Temp\c-ui-setup.exe -apply
   ```

   `-apply` 仅在 Windows 且目标为 `.exe` 时执行安装程序，其余平台仅完成下载与校验；可用 `-install-args` 自定义安装参数。更新通道支持 `?channel=` 多通道（字母数字/下划线/中划线，最多 32 字符）。

## 安全设计

- **清单防篡改**：规范化 JSON（不含 `signature` 字段）进行 Ed25519 签名；客户端内置/配置公钥 `update.Parse` / `Manifest.Verify` 验签，篡改版本号、下载地址或哈希均会拒绝。
- **安装包防替换**：`update.Download` 流式计算 SHA-256 并核对清单中的 `sha256` 与 `size`，不匹配时删除临时文件；`update.VerifyFile` 可在安装前再次校验。
- **版本比较**：`update.CompareVersion` 按语义化版本比较，预发布版（如 `0.6.0-rc.1`）视为旧于正式版；无新版本时返回 `{"update":false}`。
- **路径隔离**：HTTP 通道仅允许 `<channel>/files/` 下合法文件名，拒绝 `..`、斜杠与隐藏文件，通道名正则校验。

## 手工校验工具

```bash
cd common/go
go run ./cmd/updatesign hash -file dist/c-ui-0.6.0-windows-amd64-setup.exe
go run ./cmd/updatesign verify -in <data>/desktop-updates/stable/manifest.json \
  -pub ../../deploy/keys/update.pub -artifact dist/c-ui-0.6.0-windows-amd64-setup.exe -product c-ui
```

核心实现位于 `common/go/update`（`manifest.go` / `http.go` / `manifest_test.go`），单测覆盖签名与篡改检测、版本比较、HTTP 通道、下载校验与路径穿越拦截。
