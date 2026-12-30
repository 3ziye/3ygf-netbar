# Windows 原生服务部署

Windows 端**不使用 Docker 容器化**：顾客机/收银机依赖 Wails 桌面界面、Windows 服务与无盘驱动；门店服务器启用 WSL2/Hyper-V 会与 `disklessd` 的 PXE/iSCSI 及网卡驱动冲突。因此 Windows 端统一采用「绿色归档 + 原生系统服务 + NSIS 安装包」，批量分发用 Ansible（WinRM）。

## 1. 构建 winsvc.exe

`tools/winsvc` 是通用 Windows 服务宿主，把任意普通 Go 程序包装为系统服务（自动启动、异常退出 5s/5s/30s 自动重启、停止时终止子进程树）：

```bash
cd tools/winsvc
GOOS=windows GOARCH=amd64 go build -o winsvc.exe .
```

将 `winsvc.exe` 与目标程序（如 `portal-ui.exe`、`cashier.exe`）放在同一目录。

## 2. 服务端多端选择安装器（NSIS）

Windows Release 附件中的 `netbar-server-<版本>-windows-<arch>-setup.exe` 由 `deploy/windows/server-installer.nsi` 模板生成，单个安装包内可按需勾选安装：

| 组件 | 安装目录 | 服务名 | 端口 |
|---|---|---|---|
| portal-ui 门户中心与看板 | `$INSTDIR\portal-ui` | `NetBar-portal-ui` | 22000 |
| cashierd 计费收银服务端 | `$INSTDIR\cashierd` | `NetBar-cashierd` | 22001 |
| clientmgrd 客户机管理 | `$INSTDIR\clientmgrd` | `NetBar-clientmgrd` | 22002 |
| resource-layer3d 游戏同步 | `$INSTDIR\resource-layer3d` | `NetBar-resource-layer3d` | 22004 |
| disklessd 无盘服务 | `$INSTDIR\disklessd` | `NetBar-disklessd` | 22005（另需 3260/67/69） |

安装器内置 `winsvc.exe`，勾选的组件会自动注册为开机自启 Windows 服务并添加对应入站防火墙规则；卸载器会停止并删除服务、防火墙规则与安装目录。若服务注册失败（例如非管理员运行），安装不会中断，可按下一节手动用 `install.ps1` 补注册。各组件配置文件为同目录 `<组件>.json`，启动前按需调整 IDC 地址、数据库路径等。

## 3. 注册服务（管理员 PowerShell）

```powershell
cd C:\netbar\server
.\install.ps1 -Action install -Name NetBarPortal -Bin .\portal-ui.exe -Port 22000
.\install.ps1 -Action status   -Name NetBarPortal
.\install.ps1 -Action restart  -Name NetBarPortal
.\install.ps1 -Action uninstall -Name NetBarPortal
```

若需要指定配置文件，用 `-ProgramArgs @('-config','C:\netbar\server\portal-ui.json')`；程序默认读取同目录同名 JSON，通常无需传参。默认端口见 `docs/PORTS.md`。

| 机器 | 常用服务名 | 程序 | 端口 |
|---|---|---|---|
| 门店服务器 | `NetBarPortal` | `portal-ui.exe` | 22000 |
| 门店服务器 | `NetBarCashierd` | `cashierd.exe` | 22001 |
| 门店服务器 | `NetBarClientmgrd` | `clientmgrd.exe` | 22002 |
| 门店服务器 | `NetBarPlugind` | `plugind.exe` | 22003 |
| 门店服务器 | `NetBarLayer3d` | `resource-layer3d.exe` | 22004 |
| 无盘服务器 | 宿主机直接运行 | `disklessd.exe` | 22005 / 3260 / 67 / 69 |
| 收银机 | `NetBarCashier` | `cashier.exe` | 24000 |
| 顾客机 | `NetBarGuardian`（自带） | `c-guardian.exe -service install` | 23000 |

> 顾客机 `c-guardian` 已内置 `winsvc` 服务管理，直接用 `c-guardian.exe -service install` / `-service uninstall`，不要再用本脚本包装。

## 4. 与 Ansible 批量分发

见 `deploy/ansible/README.md`：Linux 主机走 Docker Compose，Windows 主机走 WinRM 调用本脚本。
