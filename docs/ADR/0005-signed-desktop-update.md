# ADR-0005：桌面端更新通道采用 Ed25519 清单签名 + SHA-256 校验

- 状态：已采纳
- 日期：2026-12-30

## 背景

分端桌面安装包（`c-ui`/`cashier-ui`/`portal-ui` 与服务端安装器）已通过 Release 发布，但缺少自动更新通道；仅靠 HTTPS 或单个哈希无法防止更新通道被替换、版本回退或下载被篡改。

## 决策

- IDC 挂载只读更新通道 `GET /api/desktop-updates/manifest.json?channel=<channel>` 与 `GET /api/desktop-updates/files/{file}`，目录由 `NETBAR_DESKTOP_UPDATES_DIR` 指定。
- 发布方用 Ed25519 私钥对规范化清单 JSON 签名；客户端内置/配置公钥验签后，再按清单中的 SHA-256 与大小校验下载的安装包（`common/go/update`）。
- `scripts/publish-desktop-updates.sh` 负责从 `dist/` 生成并签名清单；私钥由发布方保管在 CI Secret，不入库；演示公钥存 `deploy/keys/update.pub`。

## 后果

- 正面：端到端防篡改，支持多通道与离线分发；`desktop-update` 可检查、下载、校验并按需静默安装。
- 代价：需安全管理私钥；客户端公钥更新需要随版本发布。

## 替代方案

- 仅 HTTPS + 文件名版本号：无法抵御通道被替换且无完整性清单，未采用。
- HMAC 共享密钥：客户端内嵌对称密钥即可被逆向提取，不适合公开分发，未采用。
