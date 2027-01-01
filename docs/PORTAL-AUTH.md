# Portal 登录与 IDC 连接认证设计

> 状态：核心已实现（2026-12-19），四端扫码出码界面已接线并实测，部分能力待外部资质/下游接线（见 §9 与 y-mobile/README.md）；v0.6.0 机器级鉴权、IDC 操作审计、收银端操作员权限、启动授权阻断与离线回退已落地（见 §10）
> 扫码落地细节（QR 在哪、各端入口、e2e）：见 `docs/QR-LOGIN.md`
> 适用：`portal-ui`（门店服务端）、`c-guardian` + 顾客机 UI、`cashier`、服务端看板、移动端 H5、微信小程序、`y-IDC`（IDC）
> 已落地：`y-server/portal-ui/internal/auth`（令牌/授权/QR/端点/分发）、`y-IDC/internal/auth`（手机身份/enroll/HMAC 登录/签名通道）、`y-mobile/`（Taro 4 多端：微信小程序 / H5，`npm run build:weapp` 后用微信开发者工具导入即可跑）
> 关联模块：`y-server/portal-ui`、`y-client/nbclient/c-guardian`、`y-client/cashier`、`IDC`、`y-server/resource-layer3d`

## 设计思想

全系统只有 **5 个 id**（`idc_id`、`server_id`、`machine_id`、`end_id`、`user_id`）、**5 个角色**（超级管理员、店长、收银员、顾客、游客）和 **1 个签发方**（portal-ui；IDC 只签自己那层的手机身份与门店令牌）。人是 `user_id + 角色`，端是 `end_id + 密钥`，哪个端、哪家店、什么角色全部写在同一张授权表里，不再为会员、员工、收银台、无盘各造一套账号体系。顾客机、收银台、看板、portal-ui 控制台这四类有界面的程序也不各造登录框，而是共用同一条"扫码确认"通道：界面按场景领一张 120 秒一次性 ticket 展示二维码，已登录的手机扫码确认，界面轮询直接拿到对应令牌。长期密钥只留在后台进程，界面只认二维码和短令牌；新增场景只加一个 `scene` 枚举，不新增鉴权体系。

## 0. 结论摘要

1. **5 个 ID**：`idc_id`（平台，仅超管）、`server_id`（= portal-ui id，门店主键）、`machine_id`（客户机）、`end_id`（收银台/看板/分发/无盘/业务模块等其他端）、`user_id`（人，顾客/员工/管理员统一，由 IDC 按手机号生成）。`guest` 没有 id、没有令牌。
2. **5 个角色**：`super`（超级管理员，仅 IDC）、`manager`（网吧侧管理员/店长/网管，可多店）、`cashier`（收银员，可多店）、`customer`（顾客）、`guest`（游客，未登录）。人与门店的关系只存在一张 `auth_grants(user_id, store_id, role, account)`：多店就是多行，不同店角色可不同。
3. **2 种凭据换 5 类令牌**：
   - 端（客户机 + 其他端同机制）：`end_id + end_secret` HMAC 登录 → `nbp_e_` 端令牌（24h）；
   - 人：密码 / 短信验证码 / 微信（含手机号，统一出 `user_id`）→ `nbp_u_` 人令牌（员工 8h，顾客到本机上机会话结束）；
   - `nbp_q_` 二维码票（120s 一次）、`nbi_s_` 门店↔IDC 令牌（1h）、`nbi_u_` 手机在 IDC 的身份令牌（24h 滑动）。全部不透明随机、库里只存 SHA-256、可即时吊销。
4. **端登录一套**：客户机 `machine_id` 与其他端 `end_id` 用同一个 `POST /api/auth/end/login`，令牌按 `kind` 限定可用端点（machine / cashier / board / module / diskless / layer3）。
5. **人登录一套**：`POST /api/auth/user/login`，返回 `user_id + 该店角色`。顾客与员工的区别只是 `auth_grants` 里的 `role`，没有第二张账号表。
6. **四端统一出码（4 个 scene）**：`seat_login`（顾客机上机）、`mobile_entry`（进手机端）、`staff_login`（收银台/看板/portal 控制台员工登录）、`store_enroll`（portal-ui 控制台绑定 IDC）。同一 ticket 状态机、同一组接口、同一个前端 `<QrAuth>` 组件。
7. **移动端与小程序走 IDC**：IDC 统一发手机号登录（微信 `getPhoneNumber` / 短信），产出 `user_id`；IDC 通过 portal-ui 主动建立的**出站长连接**回传扫码确认、移动端操作与运维指令，portal-ui 再按本店 `auth_grants` 二次校验。
8. **portal-ui ↔ IDC**：一次性注册码/扫码绑定换 32B `server_secret`；登录用 HMAC（不明文传密钥）换 1h `nbi_s_`；业务请求只带 Bearer（TLS），通道下行消息逐条 HMAC 签名；`resource-layer3d` 不再单独登录 IDC。
9. 分 4 期落地；portal-ui 加 `-auth-mode=compat|strict` 平滑迁移。

---

## 1. 边界与现状

### 1.1 拓扑

```
                        公网（仅出站）              ┌──────────────────────────┐
   ┌───────────┐  HTTPS + HMAC   ┌──────────────┐  │  门店局域网               │
   │   y-IDC    │◀───────────────▶│  portal-ui     │  │                          │
   │  (IDC)    │  出站长连接/中继  │  22000       │─▶│ c-guardian 23000 ──▶ 顾客机 UI │
   └─────▲─────┘                 └──────┬───────┘  │                          │
         │ HTTPS                        │ HTTP/JSON │ cashier 24000 ──▶ 收银台  │
   ┌─────┴─────┐                        ├──────────▶│ 看板 / 业务模块 22000~22005  │
   │ 微信/手机  │── 中继(经 IDC) ────────┘           │ 无盘 / 分发（均为 end）     │
   └───────────┘                                   └──────────────────────────┘
```

| 信任域 | 成员 | 边界 | 基线 |
| --- | --- | --- | --- |
| 门店 LAN | 顾客机、收银台、看板、无盘、业务模块 | 顾客物理可达，**不可信** | 每端 end 凭据 + 短期令牌 |
| 门店 ↔ IDC | portal-ui ↔ y-IDC | 公网，仅 portal-ui 出站 | HMAC 登录 + Bearer + 通道签名 + TLS |
| 公网用户 | 手机 H5、小程序 | 完全不可信 | IDC 身份 + 中继二次校验 |
| IDC 后台 | 超管 | 公网/专线 | 现有 admin 登录（视为 `super`） |

### 1.2 现状缺口

| 链路 | 现状 | 问题 |
| --- | --- | --- |
| c-guardian ↔ portal-ui | `machine_id` 明文参数，bootstrap/agent 无鉴权 | 任何人可伪造机器上报、拉配置 |
| 顾客会话 | c-guardian 本地直接造会话，余额写死演示值 | 无会员校验；换机可冒用 |
| 收银 `/api/cashier/*` | 共享密钥 `-cashier-secret`，空则全禁用 | 没有操作员身份与角色 |
| 其他 portal-ui API | groups/member/commands/diskless/config 基本开放 | LAN 内任意设备可改配置、充值、发指令 |
| 看板 / 业务模块 | 看板无登录；模块回环无凭据 | 严格模式下需员工身份/服务凭据 |
| portal-ui ↔ IDC | 明文 `server_id + secret`，默认 `netbar`，`resource-layer3d` 也单独登录 | 弱密钥、静态 24h 令牌、无签名、IDC 侧接口开放 |
| 移动端/小程序 | 未实现 | 本设计补齐 |
| IDC 管理端 | 账号密码 + `X-Admin-Token` | 沿用，归入 `super` |

---

## 2. 身份与授权（极简模型）

### 2.1 五个 ID

| ID | 示例 | 是谁 | 长期凭据 / 来源 |
| --- | --- | --- | --- |
| `idc_id` | `idc-main` | IDC 平台实例；超管归属、门店授权与跨店运维的接收方 | IDC 后台管理员账号密码 |
| `server_id`（portal-ui id） | `store-001` | 一家门店的 `portal-ui`，IDC 侧门店主键 | `server_secret`（32B 随机，HMAC） |
| `machine_id` | `A01` | 客户机（座位/机器编号），`kind=machine` 的 end | `end_secret`（绑定机器时生成） |
| `end_id`（其他端 id） | `cashier-01`、`board-01`、`layer3`、`diskless-01`、`billing` | 收银台、看板、游戏分发、无盘、业务模块，各有 `kind` | `end_secret`（每端一把） |
| `user_id` | `u_7f3a2c9b1d0e4a55` | 一个自然人（顾客 = 员工 = 管理员同一 id） | 由 IDC 按**手机号**生成：`u_` + sha256(phone) 前 16 hex；登录方式：密码 / 短信验证码 / 微信（须授权手机号） |

- 客户机与"其他端"在数据里同属 `auth_ends`，只是 `kind` 不同；登录、令牌、校验完全同一套。
- `user_id` 只依赖手机号，不依赖门店：同一个人在各门店是同一个 `user_id`，在哪家店是什么身份由该店的 `auth_grants` 决定（不是员工的手机号就扫不出员工登录）。

### 2.2 五个角色

| 角色 | 作用域（`auth_grants` 的 `store_id`） | 谁 | 能力概要 |
| --- | --- | --- | --- |
| `super` 超级管理员 | `*`（仅 IDC 承认，门店不认） | IDC 运营人员 | IDC 后台全部：建门店、发授权、轮换密钥、远程运维、批准 `store_enroll` |
| `manager` 网吧侧管理员（店长/网管） | 一个或多个 `server_id` | 网吧老板、店长、网管 | 门店配置、员工（收银员）管理、分组/机器绑定、补丁、看板/报表、收银与退款、查看授权 |
| `cashier` 收银员 | 一个或多个 `server_id` | 门店收银 | 上机/下机、收银、开卡充值、退款、点单、查会员；不能改员工与配置 |
| `customer` 顾客 | 绑定到的 `server_id` | 扫码付费的会员 | 仅本人：扫码上机、查余额、充值、续费、点单 |
| `guest` 游客 | 无（不登录、无 `user_id`、无令牌） | 路过扫码的手机 | 只看门店公开信息/引导登录，不能动账、看不到会员数据 |

**唯一授权表** `auth_grants(user_id, store_id, role, account)`：

- 一个 `(user_id, store_id)` 一行、一个角色；多店 = 多行；同一个人可以在 A 店是 `cashier`、B 店是 `manager`、C 店是 `customer`。
- `account` 是该店里的业务账号：`customer` 存会员号（账本在 `cashierd` 会员表）；`manager`/`cashier` 存员工用户名（审计展示用）。顾客/员工不再各自维护第二套账号表。
- 店长开员工：填 `username + 手机号 + 角色 + 初始密码` → 直接写入 `auth_grants`（`user_id` 由手机号算出）和本店 `auth_passwords`；员工用该手机号微信/短信登录即自动对应上。
- 顾客成会员：扫码后无 `auth_grants` 行 → 输入会员号/手机号 + 会员密码（或门店允许自动开卡）→ 写 `role=customer, account=<会员号>`。
- `super` 只在 IDC 生效；门店侧任何接口不认 `store_id='*'`。IDC 要操作门店只能走签名运维通道（`ops.command`），审计记 `idc:<admin>`。

### 2.3 令牌（五类，全部不透明随机）

不透明随机 32 字节（`crypto/rand`）→ base64url，带前缀；库里只存 SHA-256；校验常量时间；不用 JWT（需要即时吊销与改角色立即生效）。

| 令牌 | 前缀 | 主体与绑定 | TTL | 谁持有 |
| --- | --- | --- | --- | --- |
| 人令牌 | `nbp_u_` | `user_id + role + store_id`；顾客另绑 `machine_id + session_id` | 员工 8h（空闲 2h 失效）；顾客到会话结束 +5 分钟 | 员工：收银台/看板/portal 控制台**内存**；顾客：c-guardian 持有（UI 不接触） |
| 端令牌 | `nbp_e_` | `end_id + kind + store_id` | 24h，到期前自动续 | c-guardian、cashier、看板、模块、disklessd、resource-layer3d |
| 二维码票 | `nbp_q_` | `scene + 出码端标识` | 120s 一次 | 只出现在二维码与轮询接口 |
| 门店令牌（IDC） | `nbi_s_` | `server_id` | 1h，到期前自动续 | portal-ui 内存 |
| 手机身份令牌（IDC） | `nbi_u_` | `user_id` | 24h 滑动续期至 7d | 小程序 storage / H5 `HttpOnly` cookie |

- 省掉的旧令牌：`machine_token`/`staff_token`/`seat_token` 统一为 `nbp_u_` 或 `nbp_e_`；`service_token`/`diskless_token` 统一为 `nbp_e_`；`mobile_token` 即 `nbi_u_`。
- 游客没有令牌：`guest` 只是"未登录"的描述，扫码页只允许看公开信息并引导登录。
- 传输统一 `Authorization: Bearer <token>`；不写 URL（仅 IDC 现有下载类 GET 暂时兼容 `?token=`）。`401`=无/过期/无效，`403`=身份有效但角色或绑定不符。兼容模式下额外接受旧 `X-Cashier-Token`、`X-Server-Token` 并打弃用日志。

### 2.4 校验中间件（portal-ui）

```
require(场景: 角色下限 或 end kind) -> handler:
  tok := bearer(r)                    // 或 compat 旧 header
  rec := cache[sha256(tok)]           // 内存缓存 30s，DB 为准
  if !rec || rec.revoked || now > rec.expires -> 401
  switch rec.prefix:
    nbp_u_:  role 按 super>manager>cashier>customer 比较，不足 -> 403
             若绑定 machine_id/session_id，必须与请求机器、当前会话一致（防换机冒用）
    nbp_e_:  kind 必须匹配端点组（见 3.1），否则 403
    其他    只在其专属通道校验
  资金类端点（收银/充值/退款）再过 licenseGate
  ctx = {subject, role, store_id, machine_id}，写 auth_audit
```

---

## 3. 各端登录与连接流程

### 3.1 端登录（客户机 + 其他端同一机制）

```
POST /api/auth/end/login
{ end_id, ts, sig = HMAC(end_secret, "end-login\n"+end_id+"\n"+ts) }
→ 200 { end_token, end_id, kind, store_id, ttl:86400 }
```

- 注册：客户机由收银台/看板"绑定机器"生成 `end_secret` 写入 c-guardian 配置（0600）；其他端由 portal-ui 控制台/部署脚本生成 `end_id + end_secret` 写入各自配置。
- 令牌按 `kind` 限定端点：

| kind | 典型 end_id | 可用端点 |
| --- | --- | --- |
| `machine` | `A01` | `/api/bootstrap`、`/api/files/*`、`/api/patches/config`、`/api/agent/*`、`/api/billing/session` |
| `cashier` | `cashier-01` | `/api/cashier/*` 代理（操作人另带 `nbp_u_`，角色 cashier/manager） |
| `board` | `board-01` | 看板只读接口 |
| `module` | `billing`、`shop`、`clientmgr`、`game`、`ops`、`audit` | 各自模块前缀（仅回环） |
| `diskless` | `diskless-01` | `/api/diskless/auth`（不再接受裸 `machine_id`） |
| `layer3` | `layer3` | 分发同步接口；不再单独登录 IDC（见 3.6） |

- c-guardian 到期前 10% 自动用 HMAC 重登；遇 401 立即重登一次。每个请求带 `X-NB-End: <end_id>`，服务器侧**不再信任 body/query 里的 machine_id**。

### 3.2 人登录（顾客 / 员工 / 管理员同一机制）

```
POST /api/auth/user/login
{ account, password | sms_code }      // account = 手机号 / 会员号 / 员工用户名
→ 200 { user_token, user_id, role, store_id, account, expires_at }
 420/403 未开通：该手机号在本店无授权（提示联系店长或去绑定会员）
```

- 密码：员工与顾客均存本店 `auth_passwords`（argon2id）；会员钱包在 `cashierd` 会员表。
- 短信验证码：复用 §4.5 的 IDC OTP，或店内直连兜底（见 §4.5）。
- 手机端走微信/短信时由 IDC 完成认证，portal-ui 经中继拿 `user_id` 后查出本店 `auth_grants` 行并签发 `nbp_u_`（绑定该店与角色）。
- 登录与权限全部由 `auth_grants` 决定；不区分"员工账号表"与"会员账号表"。

### 3.3 顾客上机（客户机）

- UI 不直连 portal-ui；`c-guardian` 持 `end_token` 代为调用 `POST /api/auth/seat/login`（可由 `/api/billing/session` 会话创建入口承载）：
  - 扫码（主）：见 3.4 `seat_login`，手机确认后由 c-guardian 轮询拿到 `nbp_u_`（role=`customer`，绑定 `machine_id + session_id`）。
  - 本机登录（兜底）：`account + password` 或证件核验（调 `cashierd /api/identity`，只存脱敏号）→ 校验 `auth_grants` 有 `customer` 行（无则按门店配置自动开卡）→ 创建 `cashierd` 会话 → 发 `nbp_u_`。
  - 访客上机（门店开关）：不发 grant，直接发 `role=customer, account="guest"` 的临时 `nbp_u_`，仅限本次会话、余额现金结算。
- 下机/退费/余额耗尽/收银强退 → 立即吊销顾客 `nbp_u_`；结算（checkout）必须带该令牌，portal-ui 校验 `machine_id` 与 `session_id`。
- 余额/倒计时由 c-guardian 用 `end_token` 或顾客 `nbp_u_` 代查。

### 3.4 四端统一出码（一套 ticket，4 个场景）

顾客机、收银台、服务端看板、portal-ui 控制台全部复用同一个 ticket 状态机与同一组接口，差别只在 `scene`：

| `scene` | 出码界面 | 谁扫码（确认方） | 轮询得到 |
| --- | --- | --- | --- |
| `seat_login` | 客户机 UI（c-guardian 持 `end_token` 领票） | 已登录的 `customer`（本店已绑定） | `nbp_u_`（顾客，绑机器+会话） |
| `mobile_entry` | 客户机 UI、收银台 | 任意手机（含 `guest`） | 无令牌，引导打开本店手机页 |
| `staff_login` | 收银台、看板、portal-ui 控制台 | 本店 `manager` / `cashier` 的手机 | `nbp_u_`（员工，绑角色） |
| `store_enroll` | portal-ui 控制台（未绑 IDC 时） | 已登录 IDC 的 `super` 手机 | portal-ui 领取 `server_id + 注册码`，完成绑定 |

**票与载荷**

```
POST /api/auth/qr/challenges        (end_token；portal-ui 控制台用本机身份)
{ "scene": "seat_login", "end_ref": "A01" }
→ 200 { "ticket":"nbp_q_…", "expires_at":"+120s", "poll_interval_ms":2000,
        "qr_payload":"netbar://auth?store=store-001&scene=seat_login&ticket=nbp_q_…&portal-ui=http%3A%2F%2F192.168.1.10%3A22000&idc=https%3A%2F%2Fidc.example.com" }
```

- ticket 128 位随机、只存哈希；状态 `pending → approved → consumed`（或 `expired/cancelled`）；一次性，`approved` 后 30 秒未取走即作废；每个出码端同时只有 1 个有效票，重复申请使旧票失效。
- 二维码只含随机 ticket、门店与入口地址，不含任何个人信息；手机先试 `portal-ui`（店内直连），失败走 `idc`（中继）。

**确认方接口（手机，带 `nbp_u_` 或经 IDC 中继）**

```
GET  /api/auth/qr/info/{ticket}      → { 门店名, 座位/界面, 账号, 角色 }  确认页展示
POST /api/auth/qr/approve/{ticket}   { confirm: true }                   校验后写 approved
出码端 GET /api/auth/qr/challenges/{ticket} 每 2s 轮询 → { status, token? }
```

校验规则：
- `seat_login`：确认方必须有本店 `customer` 行；没有则先走绑定会员流程（3.5）；访客手机提示"游客不能扫码上机"。
- `staff_login`：确认方必须有本店 `manager` 或 `cashier` 行；没有则页面提示"未开通员工权限，请联系店长"。
- `store_enroll`：确认方是 IDC `super`；批准后 IDC 生成 `server_id` 与一次性注册码，portal-ui 轮询 `enroll/poll` 领取（见 3.6）。
- `mobile_entry`：无门槛，直接跳本店 H5 页，不签任何令牌；游客由此进入公开页或登录页。

**四端摆放（已落地，2026-12-19）**

四个端共用同一出码页 `/qrshow`（服务端渲染二维码 PNG，`<img>` 直接显示，前端零依赖），且都在**本端窗口内弹窗**（iframe 加载 `&embed=1`），不跳转系统浏览器；差别只在入口场景：

| 界面 | 入口位置 | 本端弹窗内嵌 | 场景 |
| --- | --- | --- | --- |
| 客户机 UI | 标题栏 `▦` 按钮 | `/qrshow?scene=seat_login&embed=1` | 扫码上机（真实出码由 c-guardian 持 machine 令牌，匿名页仅说明） |
| 收银台 | 顶栏 `▦ 扫码登录` 按钮 | `/qrshow?scene=staff_login&embed=1` | 员工登录 |
| 服务端看板 | 标题栏 `▦ 扫码登录` 按钮 | `/qrshow?scene=staff_login&embed=1` | 员工登录 |
| portal-ui 控制台 | `/status` 标题栏 `▦ 扫码登录` 按钮 | `/qrshow?scene=staff_login&embed=1` | 员工登录 |

- 手机扫码打开 `qr_payload`（默认 `<portal-ui>/qrlogin?scene=&ticket=&store=`，可用 `-qr-base` 指向公网域名），在 `/qrlogin` 页确认；屏幕端轮询 `/api/auth/qr/info/{ticket}` 拿状态。
- PNG 端点 `GET /api/auth/qr/png?ticket=` 返回 `image/png`；payload 不再写死 `idc.local` 占位域名。
- 防滥用：每端出码 6 次/分钟、每手机确认 10 次/分钟；过期票保留 5 分钟返回 `expired`；日志只记 ticket 前 8 位；界面显示倒计时环、过期自动换码。
- 具体入口、流程、边界与 e2e 见 `docs/QR-LOGIN.md`。

### 3.5 移动端与微信小程序（IDC 统一手机身份 + 中继）

**为什么走 IDC**：小程序要求 HTTPS 合法域名且访问不到门店局域网；手机 4G/5G 到不了 `192.168.x.x`；微信 `AppID/AppSecret` 不应下发到每家门店。

**登录（全部由 IDC 签发 `nbi_u_`）**

| 方式 | 流程 | 结果 |
| --- | --- | --- |
| 微信小程序 | `wx.login()` → `POST https://idc/api/mobile/wechat/login {code}` → `POST /api/mobile/wechat/phone {phone_code}` 取手机号 | `user_id`（手机号派生）+ `nbi_u_` |
| H5 手机号 | `POST /api/mobile/otp/send {phone}` → `verify` | 同上，`nbi_u_` 放 `HttpOnly` cookie |
| 本机号码一键登录 | 手机端 SDK 向运营商网关取 `access_token` → `POST /api/mobile/onetap/login {token}` → IDC 调换号服务（`NETBAR_ONETAP_URL`）POST `{token}` 换 `{phone}` | 同上；Android 原生壳可用（Capacitor 插件 `OneTapLogin.getToken`），未配置换号服务返回 503 前端降级 OTP，demo 模式 token 即手机号 |
| H5 会员密码（店内兜底） | 店内 Wi-Fi 直连 portal-ui `POST /api/auth/user/login` | portal-ui 直接发 `nbp_u_`，不经 IDC |

- 微信必须授权手机号才给 `user_id`；不授权即 `guest`（只能看公开页、不能扫码上机/充值）。这样 `user_id` 全系统只有一种来源、不需要合并/别名表。
- 游客 `guest` = 未登录的手机；H5/小程序只给他看门店公开信息、引导登录，不签发任何 token。

**门店绑定（`auth_grants` 怎么来的）**

```
手机(iDC 登录后 nbi_u_) → 扫某店码/选某店
  → 经通道向该店 portal-ui 查 auth_grants(user_id, store_id)
  → 有：直接可确认二维码/查余额/充值/续费
  → 无且是顾客：手机端绑定会员（已有会员号+密码，或门店允许自动开卡 via cashierd）
                → portal-ui 写 auth_grants(user_id, store_id, "customer", 会员号)
  → 无且想登录员工端：提示"未开通员工权限，请联系店长"
```

**中继白名单动作**（IDC 只转发 `action`，不透传 URL；portal-ui 每笔都按本店 `auth_grants` 再校验）

| action | 作用 | 要求 |
| --- | --- | --- |
| `qr.approve` | 代手机确认扫码（`seat_login` / `staff_login`） | 本店 customer 或 manager/cashier |
| `member.balance` / `member.recharge` | 查余额 / 充值入账（支付单号幂等） | 本人 customer；充值再过 license |
| `session.status` / `session.renew` | 查上机状态 / 续费（续费金额 `amount>0`，`reference` 取 `request_id`） | 本人 customer；员工可代查任意 `machine_id` |
| `order.create` / `order.pay` | 扫码点单 | 本人 |

**`mobile.call` 真实中继（v0.7.0，IDC `POST /api/mobile/store/{server}/{action}`）**

IDC 侧只做动作白名单（`request_id`/`confirm` 透传，超时 15s 返回 504）；portal-ui `mobileService` 做真实实现：按本店 `auth_grants` 校验角色（customer=1、cashier=2、manager=3，员工= cashier 及以上）、控制动作必须 `confirm=true`、按 `request_id` 幂等缓存 5 分钟（重放返回 `idempotent:true`）、每笔写 `auth_audit`。动作分组：

| 分组 | action | 说明 |
| --- | --- | --- |
| member | `member.balance` / `member.recharge` / `session.status` / `session.renew` / `order.create` / `order.pay` | 本人数据；`member.recharge` / `order.*` 待支付商户接入，返回提示性失败 |
| read | `store.overview` / `machines.list` / `sessions.list` / `events.list` / `updates.status` / `patches.status` / `commands.list` / `command.status` | 门店内容查看（`command.status` 按指令 ID 查执行结果） |
| control | `command.lock` / `command.unlock` / `command.logoff` / `command.reset_session` / `command.reboot` / `command.shutdown` / `command.broadcast` | 机位控制（`machine_id` 必填；`broadcast` 需 `message`；`logoff`/`reset_session` 映射 guardian `logout`）；写指令、SSE 推送并同步 clientmgr |

- 控制结果经 `command.status` 查询；`c-guardian` 的 `reboot`/`shutdown` 以 60 秒延迟执行（`shutdown /a` 可取消）。
- 每个中继请求带 `request_id`，portal-ui 按它幂等缓存 5 分钟。
- 支付回调（微信支付）→ IDC 验签 → 同一通道 `member.recharge`（带支付单号做幂等键）。

### 3.6 portal-ui ↔ IDC 连接与登录

**两条通道，都由 portal-ui 主动发起**：

1. **API（HTTPS 短连接）**：登录、授权校验、上报、同步；只带 `Authorization: Bearer nbi_s_…`（TLS 保护，不再每请求 HMAC）。
2. **事件通道（长轮询，常驻）**：登录返回的 `channel_url`，25s 一次空轮询、有消息立即返回；IDC→portal-ui 每条消息用 `server_secret` 签名防伪造。

**首次绑定（enroll）**

- **方式 A：portal-ui 控制台扫码（推荐）**：未绑定时控制台显示 `store_enroll` 二维码（载荷含 `rid`、portal-ui 局域网地址、店名、IDC 地址）。IDC `super` 手机扫码确认 → IDC 生成 `server_id + 一次性注册码` 并绑定 `rid` → portal-ui 每 2s 轮询 `GET /api/server/enroll/poll?rid=…`（带 `X-NB-Proof: sha256(rid_secret)`）领取 → 继续下面第 2~4 步。
- **方式 B：命令行**：IDC 后台建店生成 8 位分组注册码（哈希存、24h、单次）→ 门店执行 `portal-ui enroll -idc https://idc -code XXXX-XXXX`。
- 绑定步骤：portal-ui 本地生成 32B `server_secret` → `POST /api/server/enroll {code, server_id?, name, version, secret_proof}` → IDC 校验后存 `SHA256(server_secret)`、激活门店，返回 `server_id` → portal-ui 写 `portal-ui.json`（0600），注册码作废。
- 兼容：保留手工配 `-server-id/-server-secret` 作为迁移路径；`strict` 下拒绝 `netbar` 或不足 32B 的密钥。

**登录（HMAC，不明文传 secret）**

```
POST https://idc/api/server/login
{ "server_id":"store-001", "name":"XX 网咖一店", "version":"0.1.0", "ts":1766100000,
  "nonce":"b7d1c0e2…", "sig":"HMAC-SHA256(server_secret, \"login\\nstore-001\\n1766100000\\nb7d1c0e2…\")" }
→ 200 { access_token, expires_at(1h), channel_url, heartbeat_s:15, license:{state, expires_at} }
```

- IDC 校验：门店存在且启用 → `ts` ±300s → `nonce` 10 分钟内未用过 → 常量时间比较 `sig` → 发 `nbi_s_`（每店最多 2 个有效，新增不立刻踢旧的，便于无缝续期）。失败按门店/IP 限流（20 次/分钟）。
- 到期前 5 分钟门户后台静默重登替换，通道不断；401 时立即重登一次。
- 密钥轮换：IDC 生成新 `server_secret`（IDC 存哈希、经控制台/扫码展示一次），旧密钥保留 24h 容忍登录后失效。

**通道消息（信封简化）**

```json
{ "id": "m-000123", "type": "mobile.call", "ts": 1766100015,
  "payload": { "action": "member.balance", "user_id": "u_7f3a…", "params": {} },
  "sig": "HMAC-SHA256(server_secret, id+type+ts+sha256(canonical(payload)))" }
```

| 方向 | type | 说明 |
| --- | --- | --- |
| IDC→portal-ui | `license.update` | 授权签发/变更/吊销，portal-ui 落库立即生效 |
| IDC→portal-ui | `ops.command` | 远程运维（重启/下发指令），带 `admin_id` 与幂等 `id` |
| IDC→portal-ui | `mobile.call` | 手机端白名单动作（3.5） |
| IDC→portal-ui | `qr.lookup` / `qr.approve` | 小程序扫 PC 码时的查票与代确认 |
| IDC→portal-ui | `sync.hint` / `token.revoke` / `ping` | 提示同步 / 强制重登 / 保活 |
| portal-ui→IDC | `hello` / `heartbeat` | 上线信息；15~30s 心跳，连续 3 次缺失判 offline |
| portal-ui→IDC | `response` | `POST /api/server/channel/reply {id, ok, data\|error}`，作为回执与重试依据 |

- 至少一次投递：IDC 未收到 `response` 15s 后重试（最多 3 次）；portal-ui 按 `id` 去重（缓存最近 1000 条）。
- 通道请求带 `Bearer access_token`；令牌过期返回 401，portal-ui 重登并重连。

**授权与离线**

- 授权变更/门店停用：IDC 推 `license.update` / `token.revoke` 并吊销 `nbi_s_`；停用后 portal-ui 只读，资金接口 403。
- IDC 不可达：用本地缓存的上次已签名授权 + 7 天宽限（沿用现有）；超期后资金接口 403，开台按门店配置降级；指数退避重连（1s→…→60s 带抖动）。
- `resource-layer3d`：不再持有 `server_id/secret`，改为 `kind=layer3` 的 `end_token` 只与 portal-ui 通信，上游同步由 portal-ui 代理或由 portal-ui 下发同步结果。

### 3.7 业务模块、看板、无盘

- 模块与无盘、看板、收银台都用 `end_token`（3.1）；模块监听 `127.0.0.1`（或指定内网地址），portal-ui 调用时带 `X-NB-End: <module>` 与 `Authorization: Bearer nbp_e_…`，并附 `X-NB-Actor`（`user:<id>` / `machine:<id>` / `idc:<admin>`）供审计。
- 看板 Wails：先员工登录（`staff_login` 扫码或密码），`nbp_u_` 只存内存，重开需重登；`manager` 看全部，`cashier` 可只读。
- 收银台 `cashier`：自身用 `cashier` end 凭据转发；收银操作必须带收银员/店长的 `nbp_u_`；旧的 `-cashier-secret` 降级为仅 `cashier` end 的引导密钥（随机 32B），不再代表"人可以收银"。

---

## 4. 数据模型

### 4.1 portal-ui（`portald.db`，SQLite/MySQL）

```sql
-- 唯一授权表：人 × 门店 × 角色。store_id='*' 只属于 IDC，portal-ui 不认
auth_grants(
  user_id TEXT, store_id TEXT, role TEXT,      -- manager | cashier | customer
  account TEXT,                                 -- 会员号或员工用户名
  created_at TEXT, updated_at TEXT,
  PRIMARY KEY (user_id, store_id)
);

-- 员工与顾客本地密码
auth_passwords(
  user_id TEXT PRIMARY KEY, password_hash TEXT, must_change INTEGER, updated_at TEXT
);

-- 所有端（machine + 其他端）的长期凭据
auth_ends(
  end_id TEXT PRIMARY KEY, kind TEXT,           -- machine|cashier|board|module|diskless|layer3
  secret_hash TEXT, enabled INTEGER, created_at TEXT, rotated_at TEXT
);

-- 所有短期令牌（只存哈希）
auth_tokens(
  token_hash TEXT PRIMARY KEY, prefix TEXT,     -- nbp_u_ | nbp_e_
  subject_id TEXT,                              -- user_id 或 end_id
  role TEXT, store_id TEXT,
  bind_json TEXT,                               -- 顾客：{machine_id, session_id}
  expires_at TEXT, revoked_at TEXT
);

-- 扫码挑战（四端共用）
auth_qr_challenges(
  ticket_hash TEXT PRIMARY KEY, scene TEXT, end_ref TEXT,
  state TEXT,                                   -- pending|approved|consumed|expired|cancelled
  user_id TEXT, result_token TEXT,              -- approved 后暂存待取明文，取走即清空
  created_at TEXT, expires_at TEXT, done_at TEXT
);

auth_audit(
  id INTEGER PRIMARY KEY AUTOINCREMENT, at TEXT,
  subject TEXT, role TEXT, action TEXT, result TEXT,
  store_id TEXT, machine_id TEXT, ip TEXT, detail_json TEXT
);
```

- 顾客会话仍用现有 `sessions`/`events` 表；`nbp_u_` 的 `bind_json.session_id` 关联计费会话，会话结束即吊销。
- 令牌缓存：进程内 `map[token_hash]record`，TTL 30s；吊销/改角色直接删缓存并写库。

### 4.2 IDC（`idcd.db`）

```sql
idc_stores(server_id TEXT PRIMARY KEY, name TEXT, secret_hash TEXT, status TEXT,
           enrolled_at TEXT, last_seen_at TEXT, offline_alert_at TEXT);
idc_enroll_codes(code_hash TEXT PRIMARY KEY, server_id TEXT, expires_at TEXT, used_at TEXT);
idc_enroll_requests(rid TEXT PRIMARY KEY, proof_hash TEXT, status TEXT,
                    server_id TEXT, code_hash TEXT, expires_at TEXT);
idc_store_tokens(token_hash TEXT PRIMARY KEY, server_id TEXT, expires_at TEXT, revoked_at TEXT);
idc_users(user_id TEXT PRIMARY KEY, phone TEXT, unionid TEXT, created_at TEXT);
idc_mobile_tokens(token_hash TEXT PRIMARY KEY, user_id TEXT, expires_at TEXT, revoked_at TEXT);
idc_nonces(nonce TEXT PRIMARY KEY, seen_at TEXT);   -- 仅登录防重放，保留 10 分钟
```

- 现有 `servers`/`srvtoken:*` 可平滑迁到上述表；IDC 超管沿用现有 admin 账号与 `X-Admin-Token`（语义即 `super`）。
- `auth_grants` **不在 IDC**：IDC 不维护跨店权限，只做手机身份与门店级通道。

---

## 5. API 清单（新增/改造）

### 5.1 portal-ui（portal-ui）

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/auth/end/login` | `end_secret` HMAC | 机器/其他端统一登录 → `nbp_e_` |
| POST | `/api/auth/user/login` | 无（密码/验证码） | 顾客/员工统一登录 → `nbp_u_` + 角色 |
| POST | `/api/auth/qr/challenges` | `end_token` | 生成一次性 ticket + QR 载荷 |
| POST | `/api/auth/qr/console` | 无 | 匿名出码（staff_login / mobile_entry / store_enroll） |
| GET | `/api/auth/qr/png?ticket=` | 无 | QR 载荷渲染为 PNG 图片（`image/png`） |
| GET | `/qrshow` / `/qrlogin` | 无 | 屏幕端出码页 / 手机端确认页 |
| GET | `/api/auth/qr/challenges/{ticket}` | `end_token` | 出码端轮询：pending/approved/expired |
| GET | `/api/auth/qr/info/{ticket}` | `nbp_u_`（或中继） | 确认页展示 |
| POST | `/api/auth/qr/approve/{ticket}` | `nbp_u_`（或中继） | 手机确认 |
| GET | `/api/auth/me` | Bearer | 当前主体、角色、门店 |
| POST | `/api/auth/logout` | Bearer | 吊销当前令牌（下机/退出共用） |
| POST | `/api/auth/refresh` | Bearer | 端/员工令牌滑动续期 |
| — | 现有 `/api/*` | 按 §6 挂中间件 | 行为不变，鉴权收紧；`/api/diskless/auth` 改认 `diskless` end 令牌 |

### 5.2 IDC（y-IDC）

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/server/enroll` | 一次性注册码 + secret_proof | 门店首次绑定 |
| GET | `/api/server/enroll/poll?rid=` | `X-NB-Proof` | 控制台扫码绑定领取 `server_id + code` |
| POST | `/api/admin/enroll/requests/{rid}/approve` | admin（`super`） | 手机扫码批准门店绑定 |
| POST | `/api/server/login` | `server_id` + HMAC | 换 1h `nbi_s_` + `channel_url` |
| GET | `/api/server/channel` | Bearer | 出站长轮询（下行消息带签名） |
| POST | `/api/server/channel/reply` | Bearer | 回执 `{id, ok, data}` |
| POST | `/api/server/license/check` 等现有 | Bearer（compat 兼 `X-Server-Token`） | 保留 |
| POST | `/api/mobile/wechat/login` + `/phone` | 微信 code | 取手机号 → `user_id` + `nbi_u_` |
| POST | `/api/mobile/otp/send` / `verify` | 手机号 | H5 短信登录（限流 + 防刷） |
| POST | `/api/mobile/qr/redeem` | `nbi_u_` + ticket | 触发通道 `qr.lookup/qr.approve` |
| POST | `/api/mobile/store/{server_id}/{action}` | `nbi_u_` | 白名单动作 → 通道 `mobile.call` |
| POST | `/api/mobile/logout` | `nbi_u_` | 吊销手机令牌 |
| POST | `/api/admin/stores` 等现有 | admin（`super`） | 建店、注册码、轮换密钥、强制下线 |

---

## 6. 角色权限矩阵

`✓` 允许，`own` 仅本人/本机，`—` 禁止。角色高低：`super > manager > cashier > customer`。

| 能力 | super | manager | cashier | customer | guest | 端（按 kind） |
| --- | --- | --- | --- | --- | --- | --- |
| IDC 后台：建店/授权/轮换/批准绑定 | ✓ | — | — | — | — | — |
| 门店配置 / 员工（收银员）管理 / 看板 / 报表 | — | ✓ | — | — | — | board 只读 |
| 分组 / 机器绑定 / 补丁 | — | ✓ | — | — | — | machine 拉取 |
| 收银 / 上下机 / 退款 / 开卡充值 / 查他人会员 | — | ✓ | ✓ | — | — | cashier 代理需人令牌 |
| 本人：查余额 / 充值 / 续费 / 点单 / 扫码上机 | — | ✓ | ✓ | own | — | — |
| 看门店公开信息 / 登录页 | — | ✓ | ✓ | ✓ | ✓ | — |
| bootstrap / agent 事件与指令 | — | — | — | — | — | machine |
| 模块内部接口 | — | — | — | — | — | module（own 前缀） |
| 无盘启动 | — | — | — | — | — | diskless |
| 分发同步 | — | — | — | — | — | layer3（只连 portal-ui） |
| 远程运维指令 | 经通道签名 | — | — | — | — | 记审计 `idc:<admin>` |

- 资金类接口（收银、充值、退款）再叠加现有 `licenseGate`：授权无效时连 `manager` 也不能操作。
- 角色变更立即生效：改 `auth_grants` 时删该 `user_id` 在本店的 `nbp_u_` 缓存并标记吊销。

---

## 7. 安全威胁与对策

| 威胁 | 场景 | 对策 |
| --- | --- | --- |
| 伪造机器/其他端 | LAN 内自带设备调 agent/bootstrap | `end_secret` HMAC 登录 + `nbp_e_`；`end_id` 必须与令牌一致；strict 无令牌 401 |
| 冒用会员上机 | 知道会员号直接开台 | 密码/证件/扫码三选一；argon2id + 失败限流（5 次/分钟，15 分钟锁定） |
| 员工权限伪造 | 普通手机冒充 `staff_login` | 确认方必须在本店 `auth_grants` 有 manager/cashier 角色 |
| 二维码被拍/替换 | 远处拍屏幕抢确认或贴假码 | 120s 单次、绑定出码端、同时仅 1 票；确认页显示门店+座位/界面+账号+角色；换票即旧票失效 |
| 扫码钓鱼 | 假码指向第三方 | 二维码只含 `netbar://` 或官方域名 + 随机 ticket；不把输密码页面放在扫码结果里；员工密码只在确认页由本人输入 |
| 收银共享密钥滥用 | 旧 `X-Cashier-Token` 泄漏 | 只作服务级引导，不再代表操作员；收银动作必须带员工 `nbp_u_` + 审计 |
| 重放 IDC 登录 | 抓包重放 login | HMAC + `ts` ±300s + `nonce` 10 分钟去重；失败限流 |
| 令牌被盗 | 截获 token | 不透明短时效 + 可吊销；顾客令牌绑 `machine + session`，别人机器不可用；员工令牌只存内存 |
| 越权（收银→店长） | cashier 调员工/配置接口 | 中间件按角色下限拦截；角色变更即时踢令牌 |
| 跨店访问 | A 店手机操作 B 店 | portal-ui 只认本店 `auth_grants`；中继按 `server_id` 定向且只透传白名单 action |
| 内部进程冒充 | 同机进程调模块端口 | 模块只监听回环 + 每端 `end_secret`；无凭据 401 |
| 离线绕过授权 | 断网继续收银 | 本地已签名授权 + 7 天宽限；超期资金接口 403 |
| 密码库泄漏 | DB 被拖 | argon2id + 独立盐；令牌只存 SHA-256；日志脱敏（密钥只显示前 6 位） |

密钥管理：`server_secret`、`end_secret` 均 `crypto/rand` 32 字节；比较用 `subtle.ConstantTimeCompare`；配置写 0600；提供控制台/CLI 轮换入口（旧密钥保留 24h）。

---

## 8. 落地路径

### Phase 1 — 身份基础（portal-ui）
- 建 `auth_grants/auth_passwords/auth_ends/auth_tokens/auth_audit`；`internal/auth` 令牌签发/校验/吊销 + 中间件 + `-auth-mode=compat|strict`。
- `/api/auth/end/login`、`/api/auth/user/login`；c-guardian 接入 `end_secret` 登录与 401 自动重登；现有 `/api/bootstrap`、`/api/agent/*`、`/api/cashier/*`、`/api/groups*`、`/api/member*`、`/api/commands*` 挂中间件。
- 看板、收银台按员工角色登录；首个 `manager` 账号由首次启动打印一次性密码创建。
- 测试：令牌签发/过期/吊销/角色/绑定、compat 与 strict 行为。

### Phase 2 — 顾客上机与全端出码
- `seat` 登录入口（密码/证件/访客）+ `nbp_u_` 绑机器/会话，checkout 校验；扫码 `seat_login`。
- `/api/auth/qr/*` 四场景 + `<QrAuth>`；顾客机 UI（上机大码 + 手机端小码）、收银台、看板、portal-ui 控制台接入出码。
- 验收：strict 下无令牌访问全部 401；四端扫码可完成各自登录；兼容模式原 e2e 可跑。

### Phase 3 — IDC 手机身份、通道与门户↔IDC
- IDC：`enroll`（扫码/注册码）、HMAC `login`、`channel` 长轮询与签名、`mobile/wechat|otp|qr|store` 接口、受保护端点补齐鉴权。
- portal-ui：`idcreport` 改 HMAC 登录 + 自动续期 + 通道客户端/消息分发；`resource-layer3d` 去掉独立 IDC 登录；移动端中继白名单接入 `cashierd`。
- 验收：扫码 `seat_login` 全链路（含小程序）；断网重连；吊销门店 5 秒内资金接口 403。

### Phase 4 — 收口加固
- 收银台/看板/portal 强制 HTTPS；strict 成默认并删 compat 分支与旧 header；密钥轮换工具、登录审计报表、管理员 TOTP；断网/通道半开/重放/时钟漂移演练。

---

## 9. 待确认

1. **微信 AppID/支付商户号归属**：默认 IDC 统一持有；若门店自行申请，`code2session` 需下沉到 portal-ui。
2. **会员跨店**：会员钱包在 `cashierd` 按店独立库；IDC 只做手机身份，不存余额。跨店通用会员不在本设计范围。
3. **短信服务商**：默认 IDC 统一采购；店内断外网时，H5 直连改用员工/会员密码兜底（`auth_passwords`）。
4. **顾客机 HTTPS**：Phase 2 先收银/员工端强制，顾客机按门店 VLAN 情况决定。
5. **访客上机规则**：门店开关，默认关闭；开启时仍须发临时 `nbp_u_` 并实名登记（经 `cashierd /api/identity`）。

---

## 附：关键时序速查

**扫屏幕上机（`seat_login`）**
```
UI/c-guardian → portal-ui: POST /api/auth/qr/challenges (end_token) → ticket + qr_payload
手机扫 → 已登录（H5 或小程序经 IDC）→ GET /api/auth/qr/info/{ticket}
  → 本店 auth_grants 有 customer 行？无则先绑会员
  → POST /api/auth/qr/approve/{ticket} {confirm:true}
c-guardian 轮询 /api/auth/qr/challenges/{ticket} → {approved, nbp_u_(顾客, 绑机器+会话)} → 开台
```

**员工扫码登录（`staff_login`，收银台/看板/portal 控制台通用）**
```
界面(end_token) → POST /api/auth/qr/challenges {scene:"staff_login"} → ticket + 二维码
手机扫 → 确认页显示门店/界面/账号/角色 → approve（无 manager/cashier 行则提示联系店长）
界面轮询 → {approved, nbp_u_(员工, 绑角色)} → 进入界面
```

**portal-ui 控制台扫码绑定 IDC（`store_enroll`）**
```
portal-ui 控制台出码：netbar://auth?scene=store_enroll&rid=R&portal-ui=http://192.168.1.10:22000&idc=https://idc
IDC 超管手机扫码确认 → POST /api/admin/enroll/requests/{rid}/approve → 生成 server_id + 注册码
portal-ui 轮询 GET /api/server/enroll/poll?rid=R（X-NB-Proof）→ 生成 server_secret → POST /api/server/enroll → 完成
```

**Portal 登录 IDC 与通道**
```
POST /api/server/login {server_id, ts, nonce, sig=HMAC(server_secret,...)}
  ← {access_token(1h), channel_url, license}
GET /api/server/channel (Bearer)  ← 签名消息（license.update / mobile.call / qr.lookup / ops.command）
POST /api/server/channel/reply {id, ok, data}
到期前 5 分钟静默重登
```

---

## 10. v0.6.0 已落地安全加固（机器级签名与生产可用性）

> 落地范围：`TODO.md`「安全与生产可用性（P0）」前五项。下述接口与完整 `auth_grants`/扫码设计并存，是当前已实际运行的机器级鉴权兜底方案（`-auth-mode=compat|strict`）。

### 10.1 机器级 HMAC 签名（公共库）

`common/go/authkit/machine.go`：

```go
const MachineSigMaxSkew = 300 // 秒，±5 分钟防重放

func MachineSign(secret, action, machineID string, ts int64) string
func VerifyMachineSign(secret, action, machineID, ts, sig string) bool
```

签名消息为 `"nb-machine\n" + action + "\n" + machineID + "\n" + ts`，`HMAC-SHA256(secret, msg)` 转 hex，比较用常量时间；`ts` 为 Unix 秒，超出 ±300s 拒绝。`action` 绑定具体端点与资源，例如 `bootstrap`、`file:A01`、`assets:images/foo.png`、`machine-token`，防止签名跨接口/跨资源重放。

### 10.2 portal-ui 客户端 API 鉴权

| 端点 | 保护方式 |
| --- | --- |
| `POST /api/auth/machine/token` | 验 `machine-token` 签名后签发 24h `nbp_e_`（`kind=machine`） |
| `GET /api/bootstrap` | `MachineGuard(..., "bootstrap")` |
| `GET /api/assets/` | `MachineGuard(..., "assets:"+rel)`，转发 IDC 时附加签名参数 |
| `GET /api/files/{id}` | `MachineGuard(..., "file:"+id)` |

`y-server/portal-ui/internal/auth/machine.go` 的 `MachineGuard` 接受三种凭据：

1. `Authorization: Bearer nbp_e_`（必须 `kind=machine`，且 `X-NB-Machine-ID` 与令牌主体一致）；
2. 签名头 `X-NB-Machine-ID` / `X-NB-Timestamp` / `X-NB-Signature`（query 参数 `machine_id` / `ts` / `sig` 等价，供 `<img>` 等无法带 Header 的场景）；
3. `compat` 模式放行匿名旧调用；`strict` 模式拒绝匿名；**已提供但无效的凭据始终拒绝**。

`portal.SignBootAssetURLs` 给 bootstrap 中 `/api/assets/` 的图片 URL 附加 `ts` / `machine_id=portal-assets` / `sig`，使浏览器图片请求可无 Header 完成签名校验。

`c-guardian` 通过 `c-guardian.json` 的 `machine-secret`（默认 `netbar-secret`，须与 portal-ui `server-secret` 一致）在 `signedGet` 中自动签名 bootstrap 与文件下载请求。

### 10.3 IDC 上传、`/assets/*` 鉴权与操作审计

- `POST /api/resources`、`DELETE/PATCH /api/resources/{id}`、`POST /api/rank`、`GET /api/ops/audit` 均挂 `withAdmin`（`X-Admin-Token`）。
- `GET /assets/{path...}` 挂 `withAdminOrSigned`：管理员令牌或遍历已配置门店 `server-secret` 校验机器签名；拒绝时写审计并返回 401。
- `auditOp` 以 JSONL 追加写 `<data>/ops-audit.jsonl`，字段 `ts / actor / action / target / status / ip`，覆盖登录、资源上传/修改/删除、拒绝访问等；`GET /api/ops/audit` 返回最近 200 条（倒序）。
- 配套调用方已补齐管理员登录令牌：`tools/idcspider`（`-admin-user` / `-admin-pass` / `NETBAR_ADMIN_PASS`）、`scripts/e2e.sh`、`tests/resource-layer3d/e2e.sh`。

### 10.4 收银端操作员账号与权限分级

`y-client/cashier` 的 `operators.json`（`operator-file`，默认 `data/operators.json`，0600）持久化 `username / salt / hash / role`，口令为 `authkit.Hash(salt + ":" + password)`（salted SHA-256，不存明文）；令牌存内存、12h 有效。

| 角色 | 能力 |
| --- | --- |
| `viewer` | `GET /api/*` 只读 |
| `cashier` | 非 GET 业务操作（收银、班次、订单等） |
| `admin` | `/api/auth/operators` 操作员管理与班次关闭 |

新增 `POST /api/auth/login`、`GET /api/auth/me`、`POST /api/auth/logout`、`GET /api/auth/operators`，Web 收银台通过 `X-Operator-Token` 调用并在 401 时弹出登录窗。

**默认口令阻断**：`cashier.json` 的 `auth-enabled` 默认 `true`，`admin-pass` 默认 `admin123`；启用鉴权时若仍为 `admin123` 且未设 `NETBAR_ALLOW_DEFAULT_PASS=1`，进程直接 `log.Fatal` 拒绝启动，生产环境必须设置 `admin-pass` 或 `NETBAR_OPERATOR_PASS`。

### 10.5 启动授权阻断与 portal-ui 离线回退

- **启动授权阻断**：`portal-ui` 启用 IDC 上报时同步调用 `reporter.CheckLicense()`，授权无效或校验失败直接阻断启动（`startupLicenseError`），不再仅记日志继续运行。
- **离线回退**：`portal.Portal` 将每次成功同步的清单快照落盘到 `cache/manifest.json`；IDC 不可达时 `Sync()` 置 `offline=true` 并基于本地缓存菜单与资源继续服务，`Status()` 增加 `offline` 字段；`LocalFile(id)` 增加路径穿越防护（拒绝空值、斜杠、反斜杠与 `..`）。
