# Deployment

Deployment topology (tiers → machines):

| Tier | Directory | Machine | Role |
|------|-----------|---------|------|
| IDC | `3zy-IDC/` | 中心机房 | Multi-store center: resource hub, licensing, reporting, remote ops |
| Server | `3zy-server/` | 门店服务器 | Per-store hub: `portal` (+ y-server-cashier / y-server-clientmgr local) |
| Game sync | `3zy-server/y-server-resource-layer3/` | 游戏同步服务器（独立机器） | `y-server-resource-layer3`: three-tier game update cache + node P2P |
| Diskless | `3zy-server/y-server-diskless/` | 无盘服务器（独立机器） | `y-server-diskless`: base-image sharing, differential write-back, instant restore |
| Client | `3zy-client/` | 顾客机 | Guardian daemon, UI, patcher |
| Cashier | `3zy-client/y-client-cashier/` | 收银机（独立机器） | `y-client-cashier` + Electron cashier UI: account opening, top-up, ID verification |

服务端与这些独立机器之间全部走 HTTP/JSON：portal 侧每个端点地址都支持
`NETBAR_<module>_URL` 环境变量覆盖（如 `NETBAR_DISKLESSD_URL=http://无盘机:9105`、
`NETBAR_LAYER3D_URL=http://游戏同步机:19220`、`NETBAR_CASHIERD_URL=http://收银机:19300`），
不改代码即可拆机部署。

Each program ships as a single binary with a sibling JSON config file. Build outputs land in
`*/output/` or `*/bin/`. To assemble a deployment, copy the binary (plus `data/` conventions)
to the target machine and point the env/flags at the right addresses.

- Start order and config reference: `docs/RUNNING.md`
- End-to-end smoke test: `scripts/e2e.sh`
- Local startup: `scripts/start.sh`

Runtime data (`*.db`, `data/`, `cache/`, `*.log`) is intentionally excluded from git.
