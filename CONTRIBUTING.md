# 贡献指南

感谢你愿意为 **三叶芽**（三叶工坊软件套件）做出贡献！无论是修 Bug、加功能、改进文档、补充测试还是反馈问题，都非常欢迎。

## 行为准则

参与本项目即表示你同意遵守 [行为准则（CODE_OF_CONDUCT.md）](CODE_OF_CONDUCT.md)。请保持友善、尊重与包容。

## 从哪里开始

- 先阅读 [README.md](README.md) 了解项目结构与运行方式。
- 待办事项集中在 [TODO.md](TODO.md)，标注为待实现或未完成的事项是很好的切入点。
- 想讨论还不太成熟的想法，请使用 [GitHub Discussions（创意 / 问答）](https://github.com/3ziye/3ygf-netbar/discussions)。
- 提交 Bug 或功能需求前请先搜索已有 Issues；安全漏洞请勿公开提交，按 [SECURITY.md](SECURITY.md) 私下报告。

## 开发环境

| 工具 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.26+（见 `go.work`） | 全部 Go 模块（固定 `CGO_ENABLED=0`，SQLite 为纯 Go 驱动） |
| Node.js | 18+（建议 22） | 构建 IDC 管理后台、Electron 界面与打包 |
| Python 3 | 3.x | zip 更新包生成、e2e 辅助脚本 |
| Git Bash / PowerShell | — | Windows 下脚本（`scripts/start.ps1` 会自动寻找 Git Bash） |

各子模块依赖相互独立，首次使用请安装前端依赖：

```bash
for d in 3zy-IDC/web 3zy-client/y-client-netbar-user/ui 3zy-server/portal-ui 3zy-client/y-client-cashier/ui; do
  (cd "$d" && npm ci)
done
```

## 常用命令

```bash
make build          # 编译全部 13 个 Go 模块
make test           # 运行全部 Go 模块单元测试（CI 同款）
make package        # 打包 dist/（TARGET_OS / GOARCH 可交叉；Electron 界面需本机同系统架构）
make e2e            # 端到端自检（scripts/e2e.sh，约 2 分钟）
bash tests/run-all.sh   # 15 个端点的分端测试
bash scripts/version.sh # 查看各工程版本
```

修改版本号请使用 `bash scripts/version.sh set <工程|all> <x.y.z>`，它会同时同步界面 `package.json` 的版本，不要手改单个文件。

## 提交规范

1. **Issue 先行并一一对应**：每项工作先建一个 Issue；一个 Issue 对应一个 PR，一个 PR 只处理并关闭一个 Issue。PR 正文必须有且仅有一条 `Closes #<issue>`。不同目标拆成不同 Issue 和 PR；自动依赖更新也按此规则登记。安全问题按 [SECURITY.md](SECURITY.md) 私下报告，不创建公开 Issue。
2. **分支**：从最新 `main` 创建简短描述的分支，如 `feat/cashier-refund`、`fix/guardian-watchdog`、`docs/packaging-cross`。
3. **提交信息必须有类型前缀**：每条提交标题都使用 `类型: 简要说明` 或 `类型(范围): 简要说明`，类型只能是 `feat`、`fix`、`docs`、`refactor`、`test`、`chore`、`ci`、`build`、`perf`、`revert` 之一；禁止不带前缀或使用列表外类型。标题使用中文说明，正文用短横线列出要点，重点说明「做了什么、为什么」。一个提交保持一个完整主题，尽量可独立构建与回滚。
4. **更新分支只用 rebase**：PR 提交前将分支变基到最新 `main`，禁止把 `main` merge 到功能分支，也不创建 merge commit：

   ```bash
   git fetch origin-hub
   git rebase origin-hub/main
   git push --force-with-lease
   ```

   rebase 有冲突时，在当前分支解决并继续 rebase。
5. **提交 PR**：填写 PR 模板。标题格式为 `类型: 简要说明 (Issue #<issue>)`，类型必须使用上述允许值；正文只引用对应 Issue 的 `Closes #<issue>`。CI 会检查 PR 标题和 PR 中每条提交标题的类型前缀。
6. **合并方式与最终日志**：只允许使用 GitHub 的 **Squash and merge**；禁止 **Create a merge commit** 和 **Rebase and merge**。合并前确认 PR 分支已 rebase 到最新 `main`。Squash 提交标题必须保留类型前缀和 Issue 编号，GitHub 会追加 PR 编号；最终日志例如：`fix: 修复收银台启动失败 (Issue #123) (#456)`。不要直接向 `main` 推送普通功能提交。

**历史记录说明**：`8e01910` 之后的旧 PR #4、#6、#11、#12、#13、#14 当时均未关联 Issue；整理后的提交保留各自 PR 编号，不虚构 Issue。此前无类型前缀的直接提交已按内容补齐前缀。以上一一对应规则适用于新贡献。

## 代码约定

- 所有程序使用 **JSON 配置文件**（程序同目录 `<程序>.json`，或 `-config <路径>`），不要新增命令行参数承载业务配置。
- 服务端/客户端逻辑用 Go，界面逻辑用 Electron；界面只负责展示，不承载安全逻辑，令牌不进入渲染进程。
- 请求/响应使用 HTTP/JSON，所有接口都应能用 `curl` 测试；新增接口请同步补充 e2e 检查（`scripts/e2e.sh`）或单元测试。
- 公共能力优先复用 `common/go`（跨端公共 Go 包）（`config`、`httpx`、`httpclient`、`db`、`archive`、`authkit`），不重复造轮子，不引入不需要的依赖。
- 代码注释和开发者文档使用中文；面向顾客的界面文案按需保持中文。
- Go 代码提交前执行 `gofmt`；新增非平凡逻辑请附带小测试。
- 修改 `3zy-IDC/web` 源码后，运行 `npm run build` 并把生成的 `3zy-IDC/web/dist` 一并提交（该目录入库并被 `3zy-IDC` 内嵌，CI 会校验一致）。

## 不要提交的内容

`dist/`、`*.syso`、`certs/` 与 `*.pfx` / `*.p12`、`**/node_modules/`、运行数据（`**/data/`、`*.db`、`cache/`）、`*.log` 已被 `.gitignore` 忽略，请勿强制加入版本库；任何密钥、密码、真实门店与个人信息都不得写入仓库或日志。

## 文档

- 用户与开发者文档位于 `docs/`（索引见 [README.md](README.md#文档索引)）。接口、配置键、打包方式或版本策略变化时，请在同一个 PR 中更新对应文档。
- 新文档请使用中文与相对链接，确保在 GitHub 上可直接浏览。

## 许可

向本项目提交贡献即表示你同意你的贡献以 [MIT License](LICENSE) 授权发布。贡献者名单维护在 [CONTRIBUTORS](CONTRIBUTORS)，首次贡献可在 PR 中一并添加自己的名字。
