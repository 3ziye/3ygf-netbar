# REST API 契约、版本化与客户端 SDK

本文件是跨端 HTTP 接口的统一入口。机器可读契约维护在 [docs/openapi/netbar.json](openapi/netbar.json)（OpenAPI 3.0.3），覆盖 8 个 HTTP 服务的 54 条路径 / 61 个 operation；默认端口与 `config/spec.json` 保持单一事实源一致。

## 1. 版本化约定

- **当前主版本**：`X-NB-API-Version: 1`（常量 `httpx.APIVersion` / `apisdk.APIVersion` / `common/js` 的 `API_VERSION`）。
- 所有经 `httpx.Wrap` 接入的 HTTP 服务在**每个响应**回写 `X-NB-API-Version` 与 `X-Request-ID`。
- 客户端可在请求头发送 `X-NB-API-Version` 显式锁定版本；若与服务端主版本不一致，返回 `400` 与 `{"ok":false,"error":"unsupported API version: ...","supported":"1"}`。
- `/health` 统一契约：`ok` / `module` / `version` + 响应头 `X-Request-ID` / `X-NB-API-Version`，由 `tests/api-contract.sh` 逐端校验。
- 版本升级规则：新增字段与新增端点属于兼容变更；删除或改变既有字段语义须提升主版本，并保留旧版本的适配窗口。

## 2. 鉴权方案

| 方案 | 请求头 | 使用方 |
| --- | --- | --- |
| `AdminToken` | `X-Admin-Token` | IDC 管理接口（登录后获取，见 `POST /api/login`） |
| `MachineToken` | `Authorization: Bearer nbp_e_*` | portal-ui 机器级接口（`POST /api/auth/machine/token` 换取） |
| `MachineSign` | `X-NB-Machine-ID` + `X-NB-Timestamp` + `X-NB-Signature` | c-guardian / SDK 机器级 HMAC 签名，action 绑定端点与资源（见 `docs/PORTAL-AUTH.md` §10） |
| `OperatorToken` | `X-Operator-Token` | 收银台操作员（`POST /api/auth/login`，`viewer/cashier/admin` 分级） |
| `GuardianToken` | `X-NetBar-Token` | c-guardian 本机 API |

## 3. 契约校验

```bash
python scripts/check-openapi.py                          # 语法、$ref、operationId、路径参数、端口与 spec.json 一致性
bash tests/api-contract.sh                               # 服务存活时校验 8 端 /health、/metrics、版本协商与鉴权 401
```

`scripts/check-openapi.py` 已接入 CI `unit` 作业；`tests/api-contract.sh` 已并入 `scripts/e2e.sh` 在服务存活期间执行。

## 4. Go SDK（`common/go/apisdk`）

```go
import (
    "context"
    "netbar-common/apisdk"
)

c := apisdk.New("http://127.0.0.1:22000")
c.MachineID, c.MachineSecret = "A01", "machine-secret"
if _, err := c.PortalIssueMachineToken(context.Background(), "A01"); err != nil {
    return err
}
boot, err := c.PortalBootstrap(context.Background(), "zh-CN", "A01")
```

能力：`Health` / `Metrics` / `IDCLogin` / `IDCManifest` / `IDCOpsAudit` / `PortalIssueMachineToken` / `PortalBootstrap` / `CashierOperatorLogin`，以及通用的 `GetJSON` / `PostJSON` / `Do`；非 2xx 返回 `*APIError`（含 `Status`、`Body`、`Message`）。模块已加入 `go.work`，`go test ./...` 覆盖鉴权头、机器签名、版本协商与错误处理。

## 5. JS SDK（`common/js/api-client.mjs`）

```js
import { createApiClient } from '../../../../common/js/index.mjs'

const api = createApiClient({ baseURL: 'http://127.0.0.1:21000', adminToken })
const { data } = await api.post('/api/resources/bulk-import', { resources: [] })
```

能力：`request` / `get` / `post` / `health` / `metrics`，自动附加 `X-NB-API-Version` 与各类鉴权头，非 2xx 抛出带 `status` 与 `body` 的 Error。单测：`node --test common/js/*.test.mjs`。

## 6. 新增接口时的维护清单

1. 在 `docs/openapi/netbar.json` 增加 path / operation，优先复用 `components/schemas` 与 `responses`；端口沿用 `config/spec.json` 的默认值。
2. 运行 `python scripts/check-openapi.py` 与 `bash tests/api-contract.sh`。
3. 若需 SDK 便捷方法，在 `common/go/apisdk` 或 `common/js/api-client.mjs` 补充并附单测。
