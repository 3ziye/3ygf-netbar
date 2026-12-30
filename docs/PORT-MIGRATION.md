# v0.4 → v0.5 端口迁移指南（PORT-MIGRATION）

v0.5.0 起默认端口按端重新分段规划，**不保留旧端口兼容**。本文列出旧→新映射与升级步骤；新端口权威表见 [PORTS.md](PORTS.md)，配置单一事实源见 [CONFIG-SPEC.md](CONFIG-SPEC.md)，决策背景见 [ADR-0004](ADR/0004-segmented-ports.md)。

## 1. 端口对照表

| 程序 / 角色 | v0.4 旧端口 | v0.5+ 新端口 | 主要受影响配置项 |
|---|---|---|---|
| `y-IDC` | `19000` | `21000` | `y-IDC.json` `addr`；各端 `idc` 地址；`y-IDC/web/vite.config.js` 代理 |
| `portal-ui`（门户中心 + 看板） | `19001` | `22000` | `portal-ui.json` `addr`；`portal-ui`/`portal-ui.json` 看板 `base`；各端 `portal` 地址 |
| `cashierd` | `9101` | `22001` | `cashierd.json` `addr`；`portal-ui.json` `cashier`；`cashier.json` `cashierd` |
| `clientmgrd` | `9103` | `22002` | `clientmgrd.json` `addr`；`portal-ui.json` `clientmgr` |
| `plugind` | `9106` | `22003` | `plugind.json` `addr` / `portal` |
| `resource-layer3d` | `19220` | `22004` | `resource-layer3d.json` `addr` / `peer-url` / `idc`；`portal-ui.json` `layer3` / `layer3d` |
| `disklessd` | `9105` | `22005` | `disklessd.json` `addr` / `portal` / `boot-http`；`c-diskless.json` `diskless` |
| `c-guardian` | `19100` | `23000` | `c-guardian.json` `addr`；`c-ui.json` `base` |
| `c-patcher` | `19210` | `23001` | `c-patcher.json` `peer-addr` / `peers` / `portal` |
| `c-diskless` | `19110` | `23002` | `c-diskless.json` `addr` |
| `cashier`（收银端） | `19300` | `24000` | `cashier.json` `addr`；`cashier-ui.json` `base` |
| `minesweeper`（调试入口） | — | `23003` | `games/minesweeper/minesweeper.json` `addr` |

**保持不变的标准端口**：MySQL `3306`、iSCSI `3260`、ProxyDHCP `67`、TFTP `69`、Vite 开发/预览 `5173`/`4173`、测试/基准隔离 `270xx`–`275xx`。

## 2. 迁移步骤（推荐停机窗口内完成）

1. **备份**：按 [RUNBOOK.md](RUNBOOK.md) §2 备份各程序 `data/`（SQLite/MySQL）与全部 `*.json` 配置；记录当前防火墙入站规则。
2. **停机**：`bash scripts/stop.sh` 或停止 Windows 服务 / Docker Compose。
3. **替换配置**：用 v0.5+ 发布包中的默认 JSON 作为基线，再迁入本机自定义项（`admin-pass`、`server-secrets`、授权、`dsn`、`machine-id`、`peer-url`、母盘路径等）；不要只做blind 全局替换，务必核对 `server-id`/`server-secret` 与 `idc` 地址是否指向正确机器。
4. **防火墙与路由**：按新端口放行入站 TCP（`21000`、`22000`–`22005`、`23000`–`23003`、`24000`），保留 UDP `67`/`69` 与 TCP `3260`；反向代理、局域网客户端与小程序配置同步更新。
5. **校验**：
   ```bash
   go run ./common/go/cmd/configcheck
   bash scripts/check-versions.sh
   bash scripts/e2e.sh
   ```
   `configcheck` 会比对 `common/go/config/spec.json`、`docs/PORTS.md`、各端 JSON 与示例端口；`e2e.sh` 验证整条链路与 API 契约。
6. **启动顺序**：IDC → 门店业务模块 → `portal-ui` → 收银端 → 顾客机（无盘机先 `c-diskless`）。

## 3. 旧端口残留排查

```bash
# 仓库内旧端口检索（配置/脚本/文档）
grep -RnE '19000|19001|19100|19110|19210|19220|19300|9101|9103|9105|9106' \
  --include='*.json' --include='*.sh' --include='*.md' --include='*.js' --exclude-dir=node_modules .

# 运行期监听确认
curl -s --noproxy '*' http://127.0.0.1:21000/health
curl -s --noproxy '*' http://127.0.0.1:22000/api/connections
```

## 4. 回滚

若迁移失败，恢复步骤 1 备份的旧 JSON 与旧版本程序并重启；端口变更不涉及数据库表结构改动，恢复配置后数据可直接复用。若已执行过数据迁移或升级，请先按 [RUNBOOK.md](RUNBOOK.md) §4 回滚数据库备份再恢复旧程序。
