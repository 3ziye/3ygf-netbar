# 部署拓扑

部署拓扑（层级 → 机器）：

| 层级 | 目录 | 机器 | 职责 |
|------|-----------|---------|------|
| IDC | `3zy-IDC/` | 中心机房 | 多门店中心：资源枢纽、授权、报表、远程运维 |
| 服务端 | `3zy-server/` | 门店服务器 | 门店枢纽：`portal`（本机集成 y-server-cashier / y-server-clientmgr） |
| 游戏同步 | `3zy-server/y-server-resource-layer3/` | 游戏同步服务器（独立机器） | `y-server-resource-layer3`：三层游戏更新缓存 + 节点 P2P |
| 无盘 | `3zy-server/y-server-diskless/` | 无盘服务器（独立机器） | `y-server-diskless`：基础镜像共享、差分回写、秒级还原 |
| 客户端 | `3zy-client/` | 顾客机 | guardian 守护服务、Electron 界面、patcher |
| 收银端 | `3zy-client/y-client-cashier/` | 收银机（独立机器） | `y-client-cashier` + Electron 收银界面：开卡、充值、实名核验 |

服务端与这些独立机器之间全部走 HTTP/JSON：portal 侧每个端点地址都支持
`NETBAR_<module>_URL` 环境变量覆盖（如 `NETBAR_DISKLESSD_URL=http://无盘机:9105`、
`NETBAR_LAYER3D_URL=http://游戏同步机:19220`、`NETBAR_Y-CLIENT-CASHIER_URL=http://收银机:19300`），
不改代码即可拆机部署。

每个程序都是单个二进制 + 同目录 JSON 配置文件。构建产物落在 `*/output/` 或 `*/bin/`。
组装部署时，把二进制（连同 `data/` 目录约定）拷到目标机器，把环境变量/参数指向正确地址即可。

- 启动顺序与配置参考：`docs/RUNNING.md`
- 端到端冒烟测试：`scripts/e2e.sh`
- 本地一键启动：`scripts/start.sh`

运行时数据（`*.db`、`data/`、`cache/`、`*.log`）有意排除在 git 之外。
