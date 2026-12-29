# 部署拓扑

部署拓扑（层级 → 机器）：

| 层级 | 目录 | 机器 | 职责 |
|------|-----------|---------|------|
| IDC | `y-IDC/` | 中心机房 | 多门店中心：资源枢纽、授权、报表、远程运维 |
| 服务端 | `y-server/` | 门店服务器 | 门店枢纽：`portal`（本机集成 cashierd / clientmgrd） |
| 游戏同步 | `y-server/resource-layer3d/` | 游戏同步服务器（独立机器） | `resource-layer3d`：三层游戏更新缓存 + 节点 P2P |
| 无盘 | `y-server/disklessd/` | 无盘服务器（独立机器） | `disklessd`：基础镜像共享、差分回写、秒级还原 |
| 客户端 | `y-client/` | 顾客机 | c-guardian 守护服务、Wails 界面、c-patcher |
| 收银端 | `y-client/cashier/` | 收银机（独立机器） | `cashier` + Wails 收银界面：开卡、充值、实名核验 |

服务端与这些独立机器之间全部走 HTTP/JSON：portal 侧每个端点地址都支持
`NETBAR_<module>_URL` 环境变量覆盖（如 `NETBAR_DISKLESSD_URL=http://无盘机:22005`、
`NETBAR_LAYER3D_URL=http://游戏同步机:22004`、`NETBAR_Y-CLIENT-CASHIER_URL=http://收银机:24000`），
不改代码即可拆机部署。

每个程序都是单个二进制 + 同目录 JSON 配置文件。构建产物落在 `*/output/` 或 `*/bin/`。
组装部署时，把二进制（连同 `data/` 目录约定）拷到目标机器，把环境变量/参数指向正确地址即可。

- 启动顺序与配置参考：`docs/RUNNING.md`
- 端到端冒烟测试：`scripts/e2e.sh`
- 本地一键启动：`scripts/start.sh`

## 多平台编排

| 场景 | 方案 | 入口 |
|---|---|---|
| IDC / 门店服务端（Linux） | Docker Compose，卷持久化 + 端口映射 | `docker/docker-compose.yml`、`docker/docker-compose.server.yml`、`docker/README.md` |
| 门店服务端 / 收银机 / 顾客机（Windows） | 原生 Windows 服务（`tools/winsvc` + `sc.exe`）+ NSIS 安装包，**不使用容器** | `deploy/windows/install.ps1`、`deploy/windows/README.md` |
| 批量分发（Linux SSH / Windows WinRM） | Ansible playbook + inventory 样例，Helm 暂不立项 | `deploy/ansible/site.yml`、`deploy/ansible/README.md` |
| 升级与回滚 | 版本回退、Docker 卷与 SQLite/MySQL 数据迁移 | `docs/RUNBOOK.md` |

运行时数据（`*.db`、`data/`、`cache/`、`*.log`）有意排除在 git 之外。
