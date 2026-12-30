# ADR-0003：Windows 不做容器化，采用原生服务 + NSIS 安装器

- 状态：已采纳
- 日期：2026-12-29

## 背景

顾客机与收银机依赖 Wails 桌面界面、Windows 服务与无盘驱动；门店服务器启用 WSL2/Hyper-V 会与 `disklessd` 的 PXE/iSCSI 及网卡驱动冲突。Linux 侧则适合 Docker Compose。

## 决策

- Linux 门店服务端与 IDC 提供 Docker Compose 与 GHCR 镜像；Windows 端统一使用绿色归档 + 原生 Windows 服务（`tools/winsvc`、`c-guardian -service install`）+ NSIS 安装包。
- Windows 服务端提供单安装包多端选择 NSIS 安装器（`deploy/windows/server-installer.nsi`），按端勾选 `portal-ui` / `cashierd` / `clientmgrd` / `resource-layer3d` / `disklessd`，自动注册服务与防火墙规则。
- 批量编排通过 Ansible（Linux SSH / Windows WinRM），暂不引入 Helm/Kubernetes。

## 后果

- 正面：避免 Hyper-V 与无盘冲突；独立机器可只装所需端；安装/卸载与防火墙规则一致。
- 代价：Windows 与 Linux 部署方式不统一，需要维护两套运维脚本与安装器。

## 替代方案

- Windows 全量容器化 / WSL2：与无盘PXE/iSCSI冲突，已否决。
- 仅绿色归档：缺少服务自启与卸载治理，已补充 NSIS 安装器。
