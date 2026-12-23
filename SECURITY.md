# 安全策略

感谢你帮助保护 **三叶芽**（三叶工坊软件套件）及其用户的安全。

## 支持的版本

本项目目前处于 **0.2.0** 阶段，仅对 `v0.2.0` 及 `main` 分支上的最新版本提供安全修复，旧版本不再单独维护。

| 版本 | 是否支持安全修复 |
| --- | --- |
| 0.2.x（v0.2.0 / main） | ✅ |
| 其他 / 更早 | ❌ |

## 报告漏洞

**请勿在公开的 Issue、Discussions 或 Pull Request 中披露安全漏洞。**

请通过以下任一私下渠道报告：

1. GitHub 私有漏洞报告：仓库 **Security → Advisories → Report a vulnerability**（<https://github.com/3ziye/3ygf-netbar/security/advisories/new>）；
2. 邮件：**security@3ziye.com**（可同时抄送 team@3ziye.com）。

报告时请尽量包含：

- 受影响的组件与版本（如 `portal`、`guardian`、`3zy-IDC`、`y-client-cashier` 等）以及部署方式；
- 漏洞类型与影响（如认证绕过、越权访问、命令注入、敏感信息泄露）；
- 最小复现步骤、请求示例或 PoC（请使用本地测试环境与测试数据）；
- 如有，你建议的修复方向。

**请勿**在报告中附带真实的门店数据、顾客个人信息或生产环境密钥。

## 响应流程

- 我们会尽量在 **3 个工作日内**确认收到报告，并在 **7 个工作日内**给出初步评估（是否受理、严重程度与影响范围）。
- 受理后我们会与你保持沟通，确认修复方案并在修复发布后发布安全公告（Security Advisory），在公告中致谢报告者（如你同意）。
- 在修复版本发布前，请对漏洞细节保密。

## 范围说明

在范围内：

- 仓库内 Go 程序、Electron 界面、IDC 管理后台前端及打包/脚本中的安全缺陷；
- 默认配置下的安全问题（如认证逻辑、令牌校验、签名通道、更新包校验、路径遍历等）。

不在范围内：

- 需要攻击者已经拥有本机管理员权限或可读取配置文件（含密钥）的问题；
- 依赖项的已知漏洞（请直接反馈给上游，或通过 Dependabot / Security 工作流处理）；
- 社会工程、物理访问、拒绝服务流量等非代码层面的问题；
- 用户自行修改默认口令、密钥或关闭认证（如 `auth-mode=compat`、`strict-auth=false`）导致的问题。

## 部署安全提示

- **务必修改默认管理员口令**：`idcd.json` 的 `admin-user` / `admin-pass` 默认 `admin / admin123`（启动日志会给出警告），`portald.json` 的 `server-secret`、`y-client-cashier.json` 的 `secret` 等也应在生产环境替换为强随机值。
- 对外暴露 `portal` / `3zy-IDC` 时启用 HTTPS，并按需使用 `auth-mode=strict`；`3zy-IDC` 的 `server-secrets` 分发到各服务端时使用独立密钥。
- 开发用代码签名证书位于 `certs/`（已被 `.gitignore` 忽略），切勿提交或复用；生产环境请使用正式的 Windows 代码签名证书与 macOS 签名/公证。
- 更新包仅从可信 IDC 下载，不要在生产环境关闭授权校验或使用来历不明的 zip。
