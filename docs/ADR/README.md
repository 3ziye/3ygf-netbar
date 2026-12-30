# 架构决策记录（ADR）

本目录记录影响系统结构的关键决策及其背景与取舍，按时间编号；新增决策请复制模板并追加编号，不修改历史条目。

| 编号 | 决策 | 状态 |
|---|---|---|
| [0001](0001-central-idc-and-portal-aggregation.md) | 单 IDC 中心机房 + 门店门户中心聚合 | 已采纳 |
| [0002](0002-sqlite-default-and-mysql-switch.md) | 默认 SQLite、生产可切换 MySQL 与备份演练 | 已采纳 |
| [0003](0003-windows-native-services.md) | Windows 不做容器化，采用原生服务 + NSIS 安装器 | 已采纳 |
| [0004](0004-segmented-ports.md) | 按端分段规划默认端口（v0.5.0 不兼容变更） | 已采纳 |
| [0005](0005-signed-desktop-update.md) | 桌面端更新通道采用 Ed25519 清单签名 + SHA-256 校验 | 已采纳 |

模板：

```markdown
# ADR-XXXX：标题

- 状态：提议 / 已采纳 / 已取代
- 日期：YYYY-MM-DD

## 背景
## 决策
## 后果（正面 / 代价）
## 替代方案
```
