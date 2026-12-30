# 贡献指南

感谢你愿意为 **三叶芽**（三叶工坊软件套件）做出贡献！无论是修 Bug、加功能、改进文档、补充测试还是反馈问题，都非常欢迎。

## 行为准则

参与本项目即表示你同意遵守 [行为准则（CODE_OF_CONDUCT.md）](CODE_OF_CONDUCT.md)。请保持友善、尊重与包容。

## 从哪里开始

- 先阅读 [README.md](README.md) 了解项目结构与运行方式。
- 待办事项集中在 [TODO.md](TODO.md)，标注为待实现或未完成的事项是很好的切入点；首次参与建议从带 `good first issue` 标签的 Issue 开始（见下文）。
- 公开版本节奏见 [ROADMAP.md](ROADMAP.md)，已落地事项见 [DONE.md](DONE.md)。
- 想讨论还不太成熟的想法，请使用 [GitHub Discussions（创意 / 问答）](https://github.com/3ziye/3ygf-netbar/discussions)。
- 提交 Bug 或功能需求前请先搜索已有 Issues；安全漏洞请勿公开提交，按 [SECURITY.md](SECURITY.md) 私下报告。

## 开发环境与常用命令

项目的技术栈、目录与模块划分见 **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**；本机运行所需环境、配置与端口见 **[docs/RUNNING.md](docs/RUNNING.md)**；打包与自动化见 **[docs/PACKAGING.md](docs/PACKAGING.md)**。

```bash
make build             # 编译全部模块
make test              # 运行全部单元测试（CI 同款）
make check-config      # 校验配置单一事实源（spec / JSON / Go 默认值 / 端口文档）
make check-version     # 校验各工程 VERSION 与 rc/info.json、wails.yaml、package.json、wxapp config.js 一致
python scripts/check-openapi.py # 校验 OpenAPI 契约与端口一致
bash scripts/sync-common-js.sh -check # 校验 Wails renderer 前端公共库副本一致
node --test common/js/format.test.mjs # 前端公共库单元测试
bash scripts/e2e.sh    # 全链路端到端自检（约 2 分钟）
bash tests/run-all.sh  # 分端单元与接口测试（13 个端）
bash scripts/version.sh     # 查看各工程版本
bash scripts/set-version.sh 0.6.0 # 批量设置除 tools/ 外全部程序版本（不带参数查看用法）
```

修改版本号请使用 `bash scripts/set-version.sh <x.y.z>`（批量）或 `bash scripts/version.sh set <工程|all> <x.y.z>`，它会同步各模块 `VERSION`、各工程 `rc/info.json` 版本与各界面元数据，不要手改单个文件。各 Go 程序的版权、公司、说明等 Windows 资源信息在各自工程的 `rc/info.json` 中独立维护。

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

- 所有程序使用 **JSON 配置文件**（程序同目录 `<程序名>.json`，或 `-config <路径>`），不要新增命令行参数承载业务配置。输出程序名、目录名与配置文件名保持一致。
- 界面只负责展示，不承载安全逻辑；计时、锁屏、防逃单等安全机制放在常驻服务中。
- 接口统一采用 HTTP/JSON，所有接口都应能用 `curl` 测试；新增接口请同步补充端到端检查（`scripts/e2e.sh`）或分端测试（`tests/<端名>/`）。
- 公共能力优先复用 `common/` 下的基础代码，不重复造轮子，不引入不需要的依赖。
- 代码注释和开发者文档使用中文；面向顾客的界面文案按需保持中文。
- 代码提交前执行格式化与单元测试；新增非平凡逻辑请附带小测试。
- 修改 `y-IDC/web` 源码后，重新构建并一并提交 `y-IDC/web/dist`（该目录入库并被总部程序内嵌，CI 会校验一致）。

## 不要提交的内容

源码目录与运行产物分离：各模块工作目录下的程序二进制（`**/bin/`）、`**/node_modules/`、`**/output/`、`dist/`、运行数据（`**/data/`、`**/cache/`、`**/updates/`、`*.db`）、`*.syso`、`certs/` 与 `*.pfx` / `*.p12`、`*.log` 均已由 `.gitignore` 统一忽略，请勿强制加入版本库；唯一例外是编译内嵌所需的 `y-IDC/web/dist`。任何密钥、密码、真实门店与个人信息都不得写入仓库或日志。

## 文档

- 用户与开发者文档位于 `docs/`（索引见 [README.md](README.md#文档)）。接口、配置键、打包方式或版本策略变化时，请在同一个 PR 中更新对应文档。
- 新文档请使用中文与相对链接，确保在 GitHub 上可直接浏览。

## Good First Issue（入门任务）

维护者用 `good first issue` 标签标记范围明确、无需外部资质或专用硬件的任务，适合首次贡献：

| 类型 | 示例 | 主要涉及 |
|---|---|---|
| 文档 | 补充端点 curl 示例、完善 [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) 排障条目 | `docs/*.md` |
| 翻译 | 增补程序显示名中英文映射、校对文档术语 | `docs/translations.json`、`docs/TRANSLATIONS.md` |
| 单测 | 为纯函数/HTTP handler 补边界与错误路径单测 | 各模块 `*_test.go` |
| 校验 | 为 `scripts/check-openapi.py`、`common/go/cmd/configcheck` 补检查项 | `scripts/`、`common/go/cmd/` |
| 前端 | 修复菜单/看板小组件样式与可访问性 | `y-IDC/web/src/`、`*/renderer/` |

认领流程：在 Issue 下留言「我来认领」→ 从最新 `main` 建分支 → 完成改动与本地验证（见上文命令）→ 按提交规范提交 PR 并关联 `Closes #<issue>`。范围不明确时先在 Issue 中确认验收标准。

## 翻译协作流程

程序显示名的唯一事实源是 [`docs/translations.json`](docs/translations.json)（规则见 [docs/TRANSLATIONS.md](docs/TRANSLATIONS.md)）：

1. 仅编辑 `docs/translations.json` 中对应程序 id 的 `zh` / `en` 字段；**不要修改**主进程内置副本、后端标识、API 路径、配置键或文件名，界面的「中 / EN」切换只改变显示名称。
2. 键名与程序 id 保持一致；新增程序时同时补齐 `zh` 与 `en`，避免渲染层出现空名称。
3. 用 `python -m json.tool docs/translations.json >/dev/null` 校验格式，并运行 `bash scripts/e2e.sh` 确认看板拓扑显示正常。
4. 提交标题使用 `docs(i18n): ...`，PR 中说明新增/修改的键与显示效果（可附截图）。

界面文案（菜单、按钮、提示）位于各端前端资源中；改动时保持已有术语一致，不改动接口字段名与协议常量。

## 许可

向本项目提交贡献即表示你同意你的贡献以 [MIT License](LICENSE) 授权发布。贡献者名单维护在 [CONTRIBUTORS](CONTRIBUTORS)，首次贡献可在 PR 中一并添加自己的名字。
