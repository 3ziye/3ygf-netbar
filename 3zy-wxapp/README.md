# 网吧服务微信小程序

门店手机端：微信登录（手机号即 user_id）、扫码确认上机/员工登录、查余额/充值/续费/点单。
架构与全套认证设计见 [`docs/PORTAL-AUTH.md`](../docs/PORTAL-AUTH.md)。小程序只做「收集身份 + 展示 + 发起动作」，不持有门店密钥，所有门店操作经 **IDC 中继** 回传到本店 portal，由 portal 按本店 `auth_grants` 二次校验。

## 运行（微信开发者工具）

当前仓库状态：`project.config.json` 已填 AppID `wx4525fce1b5449cf2`，`project.private.config.json` 已关闭合法域名校验（`urlCheck: false`），`config.js` 保持 `demo: true`（手机号手输，适合测试号/未认证主体）。

1. 启动服务：在仓库根目录执行 `.\scripts\start.ps1`（或 `bash scripts/start.sh`），确认 `http://127.0.0.1:19000/health` 与 `http://127.0.0.1:19001/health` 返回 200。
   - 脚本默认给 IDC 配 `portal-01:netbar-secret`，并让 portald 以 `-server-id portal-01` 登录 IDC，手机扫码中继（IDC ↔ 门店 portal 长轮询通道）才能通。
2. 微信开发者工具 → 导入项目 → 目录选本文件夹（`3zy-wxapp/`），AppID 会自动带出 `wx4525fce1b5449cf2`。
3. 「详情 → 本地设置」确认已勾选 **不校验合法域名、web-view（业务域名）、TLS 版本以及 HTTPS 证书**（`urlCheck: false` 已写入私有配置）。
4. 如需把登录手机号绑定到门店角色（扫码确认时 portal 会校验 `auth_grants`），在服务启动后执行一次：

   ```bash
   # 顾客（可扫码上机 / 手机端入场）
   curl -s --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"phone":"13900000002","role":"customer","account":"M001"}' \
     http://127.0.0.1:19001/api/auth/grants
   # 店长（可扫码做员工登录）
   curl -s --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"phone":"13900000001","role":"manager","account":"mgr1","secret":"pw123"}' \
     http://127.0.0.1:19001/api/auth/grants
   ```

5. 编译后模拟器即可运行：首页「扫一扫」→ 扫题库 `/qrshow` 页面上的二维码（模拟器可用工具栏「预览」旁边的二维码工具，或扫屏幕端出码页）。模拟器里 `idcBase: http://127.0.0.1:19000` 可直接访问。
6. 安卓真机：把 `config.js` 的 `idcBase` 改成电脑的局域网地址（如 `http://192.168.1.10:19000`，手机与电脑同一 Wi-Fi），关闭域名校验后用「预览」扫码。注意微信**测试号一般只能模拟器调试、不能真机预览**，真机请用正式/个人小程序 AppID。

### 切换真实微信登录（可选）

测试号 + 默认 `demo: true` 已足够走通全流程（`wx.login` 拿 code，IDC 未配 AppSecret 时用 code 哈希派生演示身份，手机号手输）。

若要真调微信 `code2session`：

```powershell
$env:NETBAR_WECHAT_APPID='wx4525fce1b5449cf2'
$env:NETBAR_WECHAT_SECRET='<小程序后台的 AppSecret>'
$env:NETBAR_MOBILE_DEMO='false'
.\scripts\start.ps1
```

- 此时登录页仍可保持 `config.js` 的 `demo: true`（手输手机号，不依赖 `getPhoneNumber` 权限）。
- 只有把 `config.js` 改为 `demo: false` 才显示「微信一键登录」（`getPhoneNumber`）；该能力要求**非个人主体且已认证**的小程序，测试号/个人号不可用，会报「未授权手机号」。
- `-mobile-demo=false` 必须显式设置，否则 IDC 即使配了 AppID/Secret 仍按演示身份处理（见 `3zy-IDC/internal/auth/mobile.go` 的 `code2session`）。

### 常见问题

- 模拟器请求超时/`url not in domain list`：检查私有配置 `urlCheck` 是否为 `false`，或工具「本地设置」勾选不校验域名。
- 扫码后提示「portal 响应超时」(504)：portald 未登录 IDC（检查 `portald.log` 的 `[channel]`，确认启动参数有 `-server-id portal-01`、IDC 的 `-server-secrets` 含 `portal-01:netbar-secret`）。
- 确认时提示「游客不能扫码上机」/「未开通员工权限」：先用上面 curl 给对应手机号建 `auth_grants`（store 默认取当前 portald 的 `portal-01`）。


> 手机 4G/5G 访问不到门店局域网，因此小程序始终连 IDC（公网），不直连门店 portal。门店内网直连仅作为 H5 保底方案。

## 页面与流程

| 页面 | 作用 |
| --- | --- |
| `index` | 首页：登录态、扫一扫入口、会员入口 |
| `login` | `wx.login` → IDC `code2session` → 授权手机号（或 demo 输入）→ `user_id` + `nbi_u_` |
| `scan` | 扫码后查票 `/api/mobile/qr/redeem`（info）→ 确认（approve）→ 客户端轮询拿到令牌 |
| `member` | 余额/充值/续费/点单，走 `/api/mobile/store/{server}/{action}` 中继 |
| `guest` | 游客引导：只看公开信息，引导登录 |

## 依赖的 IDC 接口

- `POST /api/mobile/wechat/login {code}` → 临时身份（need_phone）
- `POST /api/mobile/wechat/phone {phone_code|phone}` → 稳定 `user_id` + `nbi_u_`
- `POST /api/mobile/qr/redeem {server_id, ticket, action, confirm}` → 中继 `qr.lookup`/`qr.approve`
- `POST /api/mobile/store/{server}/{action} {params}` → 中继白名单动作
- `POST /api/mobile/logout`、`GET /api/mobile/me`

令牌统一放 `Authorization: Bearer nbi_u_`，存小程序 `wx.Storage`。

## 与 H5 的关系

本小程序与后续 H5/Android WebView 壳共用同一套 IDC 接口与 `user_id`。H5 只是把 `wx.login/getPhoneNumber` 换成短信验证码（`/api/mobile/otp/send|verify`），其余流程一致。转安卓时把页面放进 WebView 即可，无需改后端。

## 待接入（需外部资质/组件）

- 微信支付商户号：充值 `member.recharge` 目前返回引导文案，接支付回调后经同一通道以支付单号幂等入账。
- 微信认证 + `getPhoneNumber`：非个人主体且已认证的小程序才能一键取手机号；未认证前用 demo 模式。
- 合法域名 + 小程序备案：上线前必须完成。
- `order.create`/`order.pay` 的下单落库：商城服务已删除，点单暂不接入（`dispatchMobileCall` 做授权校验并回显）。
