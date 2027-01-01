# 扫码登录：QR code 在哪、各端怎么互相登录

> 状态：已实现并实测（2026-12-19）。设计原理见 `PORTAL-AUTH.md`，本文件只讲"在哪、怎么用、怎么测"。
> 一键自检：`bash tests/auth/e2e.sh`（需先启动 portal-ui :22000，实测 33 项全通过）。

## 1. 为什么之前"各端看不到 QR"

设计文档写了"四端统一出码"，但代码里只实现了后端的二维码**状态机接口**，缺三件事，导致界面上根本看不到二维码：

1. `/api/auth/qr/challenges` 只返回一个 `qr_payload` 字符串，且写死为占位域名 `https://idc.local/m/scan`——手机打不开。
2. 没有任何端点把 payload 渲染成二维码图片，前端也没有二维码库。
3. 客户机 UI、收银台、看板、portal-ui 控制台四个界面都没有渲染二维码的入口代码；且 c-guardian(:23000)/cashier(:24000) 都不代理 `/api/auth/*`，界面无法直接出码。

本次修复补齐了这三环：payload 改为可扫的真实 URL、新增 PNG 图片端点、新增统一出码页并在四个端加了入口。

## 2. QR code 在哪（四个端的入口）

| 端 | 入口位置 | 点击后行为 | 场景 |
| --- | --- | --- | --- |
| **客户机 UI**（`y-client/nbclient/c-ui`） | 标题栏 `▦` 按钮（"关于"左侧） | 应用内弹窗 iframe：`<portal-ui>/qrshow?scene=seat_login&embed=1` | 扫码上机 |
| **收银台**（`y-client/cashier`，浏览器 `:24000`） | 顶栏 `▦ 扫码登录` 按钮 | 页面内弹窗 iframe：`<portal-ui>/qrshow?scene=staff_login&embed=1`（portal-ui 地址取自 `/health`） | 员工登录 |
| **服务端看板**（`y-server/portal-ui` Wails） | 标题栏 `▦ 扫码登录` 按钮 | 应用内弹窗 iframe：`<portal-ui>/qrshow?scene=staff_login&embed=1`（portal-ui 地址取自 `config().endpoints.portald`） | 员工登录 |
| **portal-ui 控制台**（`:22000/status`） | 标题栏 `▦ 扫码登录` 按钮 | 页面内弹窗 iframe：`/qrshow?scene=staff_login&embed=1` | 员工登录 |

各端都是**在自己的窗口内弹窗显示二维码**，不打开系统浏览器、不跳转页面；弹窗可点右上角 `×` / 遮罩 / `Esc` 关闭，关闭时清空 iframe 以停止轮询。`embed=1` 只去掉出码页外层标题与留白，供 iframe 内嵌；直接访问 `<portal-ui>/qrshow?scene=xxx` 仍可使用完整独立页面。

`<portal-ui>` 默认是 `http://127.0.0.1:22000`。出码页 `/qrshow` 有四个场景标签可切换：`staff_login` / `mobile_entry` / `store_enroll` / `seat_login`。

> `seat_login`（扫码上机）在匿名演示页只显示说明——真实出码由客户机守护进程持 `machine` 端令牌调 `/api/auth/qr/challenges` 完成（见 `tests/auth/e2e.sh` 第 3 节）。

## 3. 一屏一手机：扫码登录流程

```
[屏幕端] 本端弹窗内嵌 /qrshow?scene=xxx&embed=1（不跳浏览器）
   → POST /api/auth/qr/console {scene, end_ref}   拿到 ticket + qr_payload
   → <img src="/api/auth/qr/png?ticket=...">      显示二维码（服务端渲染，前端零依赖）
   → 每 2s GET /api/auth/qr/info/{ticket}         轮询状态

[手机] 扫二维码 → 打开 qr_payload（默认 <portal-ui>/m/scan?scene=&ticket=&store=，H5 确认页由 y-IDC 公网托管兜底）
   → GET /api/auth/qr/info/{ticket}               显示门店/目标/场景
   → POST /api/auth/qr/approve/{ticket} {confirm:true, user_id}  确认
       （user_id 由 IDC 按手机号派生；生产由微信小程序经 IDC 中继带入，演示页可手填）

[屏幕端] 轮询拿到 {status: approved, token}        → 进入界面
   二维码一次性：approved 后第二次轮询返回 consumed，token 只在第一次给出
```

场景与确认人权限（在 `auth_grants` 里校验，见 `PORTAL-AUTH.md` §2.2）：

| 场景 | 谁可确认 | 屏幕端得到 |
| --- | --- | --- |
| `staff_login` | 本店 `manager` / `cashier` | `nbp_u_` 员工令牌（绑角色） |
| `seat_login` | 本店 `customer` | `nbp_u_` 顾客令牌（绑 `machine_id`） |
| `mobile_entry` | 任意手机（含游客） | 无令牌，仅确认状态（approved 轮询附带 `user_id`；客户端挂机锁「扫码登录」用它作为上机账号，「扫码解锁」只取确认状态） |
| `store_enroll` | IDC `super` | 门店绑定流程 |

## 4. 二维码相关的 HTTP 接口

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| GET | `/qrshow` | 无 | 屏幕端统一出码页（`&embed=1` 为各端弹窗 iframe 嵌入模式） |
| GET | `/m/scan?scene=&ticket=&store=` | 无 | 手机端扫码确认页（`/qrlogin` 保留为兼容别名，同一页面） |
| POST | `/api/auth/qr/console` | 无 | 匿名出码（仅 staff_login / mobile_entry / store_enroll） |
| POST | `/api/auth/qr/challenges` | `end_token` | 端点出码（seat_login 等需机器令牌） |
| GET | `/api/auth/qr/png?ticket=` | 无 | 把 payload 渲染成 PNG 图片，返回 `image/png` + `X-QR-Scene` |
| GET | `/api/auth/qr/info/{ticket}` | 无 | 手机确认页读票据信息 / 屏幕端轮询状态 |
| POST | `/api/auth/qr/approve/{ticket}` | `nbp_u_` 或中继 user_id | 手机确认 |
| GET | `/api/auth/qr/challenges/{ticket}` | `end_token` | 屏幕端轮询取令牌（一次性） |

**payload 根地址**：默认随请求 Host 生成（局域网演示开箱即用，如 `http://192.168.1.10:22000/m/scan?...`；门店局域网可达 portal-ui，公网兜底页由 IDC 托管 `/m/`）。公网部署用 `-qr-base https://idc.example.com` 指定合法域名（微信小程序扫普通链接二维码要求已配置的域名）。

## 5. e2e 测试：各端互相登录

```
bash tests/auth/e2e.sh                 # 需要先启动 portal-ui
ONLY=auth bash tests/run-all.sh        # 通过 run-all 纳管（unit + e2e）
```

覆盖内容（实测 33 项）：

1. **各端 end 登录**：machine / cashier / board / module 四类 `end_id` 用 HMAC 登录，均换发 `nbp_e_`。
2. **四场景 QR 全流程**：出码 → payload 可扫（指向 `/m/scan`，非占位域名）→ PNG 图片 → info → approve → 轮询拿令牌 → 一次性消费；`seat_login` 额外校验令牌绑定 `machine_id`。
3. **越权拒绝**：顾客确认 `staff_login` 被拒（403）。
4. **换码失效**：同一 `end_ref` 重新出码使旧票失效。
5. **页面可达**：`/qrshow`、`/qrlogin`、`/m/scan` 返回 200。

单测（Go）：`go test ./internal/auth/...`（在 `y-server/portal-ui`），含 PNG 渲染、payload 根地址、QR 状态机、令牌吊销、角色校验。

## 6. 已知边界

- 演示页 `/qrlogin` 的确认人 `user_id` 是手填的；**生产必须**经 IDC 中继（微信小程序 `getPhoneNumber` → IDC 派生 `user_id` → 签名通道 `qr.approve`），portal-ui 再按本店 `auth_grants` 二次校验。手填仅用于本地演示/测试，部署时应对匿名 approve 收紧。
- `-qr-base` 留空时，payload 用浏览器/host 请求里的 Host；若 portal-ui 在反向代理后，需显式设置 `-qr-base` 为对外域名，否则手机扫到内网地址。
- `seat_login` 真实出码依赖 c-guardian 的 `machine` 端令牌，不在匿名出码页范围内（避免任意设备伪造上机码）。
