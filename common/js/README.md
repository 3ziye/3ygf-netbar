# 前端公共库与界面规范（common/js）

跨界面共享的格式化、状态展示与多语言逻辑只维护在这里，避免 Wails renderer、IDC React 与收银台内嵌页面各自复制一份。

## 目录与唯一事实源

| 文件 | 作用 |
| --- | --- |
| `format.js` | 唯一实现：经典脚本 IIFE，挂到 `globalThis.NetbarCommon`，同时支持 `module.exports` |
| `index.mjs` | ESM 包装，供 Vite / React 按名导入（不含重复实现） |
| `api-client.mjs` | REST API v1 轻量 JS SDK（`createApiClient` / `API_VERSION`，版本头与鉴权头自动附加） |
| `format.test.mjs`、`api-client.test.mjs` | 公共库单元测试（`node --test common/js/*.test.mjs`） |

提供能力：`esc`、`fmtTime`、`fmtBytes`（别名 `fmtSize`）、`fmtDuration`、`fmtMoney`、`statusInfo`、`statusText`、`t`、`createI18n`。

## 各前端接入方式

| 前端 | 技术栈 | 接入方式 |
| --- | --- | --- |
| `y-IDC/web` | React 19 + Vite | `import { fmtTime } from '../../../../common/js/index.mjs'`；`vite.config.js` 已放宽 `server.fs.allow` 以允许开发服务器读取仓库根 `common/js` |
| `y-server/portal-ui/renderer`、`y-client/nbclient/c-ui/renderer` | Wails 原生 + 经典 JS | 使用 `<script src="common.js"></script>` 后访问 `globalThis.NetbarCommon` |
| `y-client/cashier/cmd/cashier/web/index.html` | 单文件内嵌 HTML | 需要共享能力时按同一 `NetbarCommon` 约定引入，不复制格式化实现 |

**Wails 副本同步**：Go 的 `//go:embed` 不能引用模块目录外的 `..` 路径，因此两个 Wails renderer 中的 `common.js` 是 `format.js` 的同步副本。修改 `format.js` 后执行：

```bash
bash scripts/sync-common-js.sh        # 同步到所有 Wails renderer
bash scripts/sync-common-js.sh -check # CI 校验副本一致
```

## 组件与构建规范

- **样式与主题**：各端保留自己的 `styles.css` 与主题变量，公共库只放无 DOM 依赖的纯函数，不耦合任何 UI 框架。
- **组件边界**：IDC React 的页面组件放 `y-IDC/web/src/modules/`，可复用展示组件放 `y-IDC/web/src/components/`；Wails renderer 使用原生 DOM 与事件委托，不引入打包器，不新增前端运行时依赖。
- **构建产物**：`y-IDC/web/dist` 随仓库提交并被 `y-IDC/web/embed.go` 内嵌，改完 React 源码必须 `cd y-IDC/web && npm run build` 并一并提交；Wails renderer 直接提交源码与同步后的 `common.js`，不提交 `node_modules/`、`bin/`、`.wails/`。
- **校验门禁**：CI 执行 `node --test common/js/format.test.mjs`、`bash scripts/sync-common-js.sh -check`，以及 `y-IDC/web/dist` 内嵌一致性校验。

## 多语言用法

```js
import { createI18n } from '../../../../common/js/index.mjs'

const i18n = createI18n({
  'zh-CN': { 'greet': '你好，{name}' },
  'en-US': { 'greet': 'Hello, {name}' },
})
i18n.setLocale('en-US')
i18n.t('greet', { name: '三叶芽' }) // Hello, 三叶芽
```
