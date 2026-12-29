# 配置单一事实源（CONFIG-SPEC）

本文说明全项目配置的唯一权威来源、校验命令与修改流程。端口总览与部署地址见 [PORTS.md](PORTS.md)，配置键在各程序中的使用见 [RUNNING.md](RUNNING.md)。

## 1. 权威来源

**`common/go/config/spec.json` 是唯一事实源**，集中声明全部 14 个模块的配置键、类型、默认值、环境变量覆盖、端口与角色，以及端口分段规则（`production_range`、`test_range`、`protocol_defaults`、`example_ports`、`exclusive_listeners`）。

由它派生并保证一致：

- **Go 默认值**：`common/go/config` 通过 `//go:embed spec.json` 内嵌规范；各 Go 程序启动时调用 `config.Defaults("<模块名>", &cfg)` 初始化默认值并应用 `env` 环境变量，再由 `config.Load` 加载同目录 JSON 覆盖。Go 代码中不再维护第二份默认端口/地址。
- **各模块 JSON**：`y-IDC.json`、`portal-ui.json` 等 14 份发布配置由 `configcheck` 校验键名、类型、端口与 URL 合法性；生产默认配置中的端口必须与 spec 一致。
- **JSON Schema**：`config/schema/<模块>.schema.json` 由 spec 生成（`additionalProperties: false`、`required` 为全部配置键），可用于编辑器补全与 CI/外部工具校验。
- **端口文档与示例**：`docs/PORTS.md` 默认端口表、Go 源码、Markdown 文档、脚本与配置中的端口引用均纳入一致性校验。

## 2. 校验命令

```bash
make check-config                                   # 全仓库一致性校验（CI 门禁）
go run ./common/go/cmd/configcheck -schema y-IDC    # 输出单个模块的 JSON Schema
go run ./common/go/cmd/configcheck -write-schemas   # 从 spec 重新生成 config/schema/*.schema.json
```

`make check-config` 依次检查：

1. 14 份模块 JSON：未知键、类型、时长格式、HTTP(S) URL、端口范围与规范端口一致性；
2. 各模块 Go 默认值：已接入 `config.Defaults` 的模块校验调用与模块名；界面/游戏模块校验源码端口字面量在规范端口集内；
3. `docs/PORTS.md` 表格：每个默认端口对应正确的程序与规范端口，且无遗漏；
4. 文档、脚本与配置示例中的端口引用：生产段仅允许规范端口，测试段 `27000–27599` 与标准协议端口（`67/69/3260/3306/4173/5173`）允许；旧端口与拼写错误会报错。

单程序自检（不启动服务，按真实查找顺序加载配置并校验生效值）：

```bash
cd y-IDC && ./y-IDC --check-config
cd y-server/portal-ui && ./portal-ui --check-config -config /path/to/portal-ui.json
```

所有接入 `config.Defaults` 的 11 个 Go 服务程序均支持 `--check-config`（同时兼容 `-check-config`）。环境变量样例见仓库根目录 `.env.example`（含 `NETBAR_LOG_LEVEL` 与 Docker Compose 变量）；日志与监控契约见 [OBSERVABILITY.md](OBSERVABILITY.md)。

## 3. 修改配置或端口的流程

1. 修改 `common/go/config/spec.json` 中的默认值、端口或环境变量映射；
2. 同步更新引用该端口的模块 JSON（如 `portal-ui.json` 的 `cashier` 字段）与 `docs/PORTS.md` 表格；
3. 若新增/修改配置键，执行 `go run ./common/go/cmd/configcheck -write-schemas` 重新生成 `config/schema/`；
4. 运行 `make check-config` 与 `make test` 确认通过；CI 与 `scripts/package.sh` 会自动执行该校验。

端口规划规则见 [PORTS.md](PORTS.md) §0；发布与部署示例的版本/端口变更同样受此门禁约束。

## 4. 配置优先级

所有 Go 程序统一：`-config <路径>` > 程序同目录 `<程序>.json` > 当前目录 `<程序>.json` > 环境变量（仅 spec 中标明 `env` 的键）> spec 内建默认值。JSON 中出现的键覆盖环境变量；未出现的键沿用环境变量或内建默认值。`common/go/config` 的 `Load` 使用 `DisallowUnknownFields`，拼写错误的键会直接失败。
