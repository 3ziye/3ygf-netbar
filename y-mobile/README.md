# 移动端工程（y-mobile，Taro 4 多端：微信小程序 / H5）

三芽叶门店手机端：Taro 4 + React 18 + TypeScript 单源码多端，构建 `weapp`（微信小程序）与 `h5`（由 y-IDC 内嵌托管 `/m/`），Capacitor 9 壳打包 Android（原生扫码 + `netbar://` 深链）。登录入口先选「扫码登录」或「手机号验证码登录」，各页面均附界面说明。微信端支持微信登录（手机号即 user_id）、扫码确认上机/员工登录、查余额/充值/续费/点单；H5 端登录走短信验证码，扫码走浏览器摄像头（不支持时粘贴二维码内容）。

架构与全套认证设计见 [`docs/PORTAL-AUTH.md`](../docs/PORTAL-AUTH.md)。移动端只做「收集身份 + 展示 + 发起动作」，不持有门店密钥，所有门店操作经 **IDC 中继** 回传到本店 portal，由 portal 按本店 `auth_grants` 二次校验。

## 开发调试工具

| 工具 | 版本/说明 | 用途 |
| --- | --- | --- |
| Node.js + npm | Node 22 LTS（Taro 4.4 要求 `^20.19.0 \|\| >=22.13.0`） | 安装依赖、`npm run build/dev`、`npm run typecheck` |
| 微信开发者工具 | 最新稳定版（测试号/正式 AppID `wx4525fce1b5449cf2`） | 导入项目根目录 `y-mobile/`（`miniprogramRoot` 指向 `dist/weapp/`）编译、模拟器/真机调试与上传 |
| 浏览器（Chrome/Edge） | 支持 `BarcodeDetector` 的版本可选 | H5 端调试（`npm run dev:h5`，默认端口 10086），扫码需 `localhost`/HTTPS 与摄像头权限 |
| Git Bash | Windows 下运行仓库脚本 | `scripts/version.sh`、`scripts/check-versions.sh`、`scripts/start.ps1` 等 |
| Go 1.26+ | 启动 y-IDC / y-server / y-client | 本地联调后端与扫码中继（`scripts/start.ps1`） |
| Python 3 | 仓库版本/打包脚本依赖 | `scripts/check-versions.sh`、`scripts/package.sh` |
| Android Studio / JDK 17+（可选） | 仅 Capacitor 壳打包 Android 时需要 | 生成 APK/AAB |
| Xcode / CocoaPods（可选） | 仅 macOS 上打包 iOS 时需要 | 生成 iOS 工程与安装包 |

H5 构建无需额外工具，Node.js 即可。小程序上传发布需在微信开发者工具中登录对应 AppID（`wx4525fce1b5449cf2`）。

## 安装与构建

```bash
cd y-mobile
npm install                # 首次安装 Taro 4 依赖
npm run build:weapp        # 产物 dist/weapp/（微信开发者工具导入项目根目录即可）
npm run dev:weapp          # 监听源码改动持续构建
npm run build:h5           # 产物 dist/h5/（index.html + js/css/chunk）
npm run dev:h5             # H5 开发服务器（默认 http://localhost:10086）
npm run typecheck          # tsc --noEmit 类型检查
```

- 版本号由 `y-mobile/VERSION` 统一维护，`bash scripts/version.sh set mobile <版本>` 会同步 `src/config.ts` 与 `package.json` 的 `version`；`bash scripts/check-versions.sh` 校验一致性。
- 后端地址与登录开关在 `src/config.ts`：`idcBase`（默认 `http://127.0.0.1:21000`）、`demo`、`loginMode`（`auto`/`wechat`/`otp`）。H5 同源部署时可把 `idcBase` 留空走相对路径。
- y-IDC 的 CORS 已允许 `Authorization` 请求头，H5 开发服务器（`http://localhost:10086`）可直接跨域请求本机 IDC。

## 运行（微信开发者工具）

当前仓库状态：`project.config.json` 已填 AppID `wx4525fce1b5449cf2` 且 `miniprogramRoot: "dist/weapp/"`；`project.private.config.json`（本地，不入库）已关闭合法域名校验（`urlCheck: false`）；`src/config.ts` 保持 `demo: true`（手机号手输，适合测试号/未认证主体）。

1. 启动服务：在仓库根目录执行 `.\scripts\start.ps1`（或 `bash scripts/start.sh`），确认 `http://127.0.0.1:21000/health` 与 `http://127.0.0.1:22000/health` 返回 200。
   - 脚本默认给 IDC 配 `portal-01:netbar-secret`，并让 portal 以 `-server-id portal-01` 登录 IDC，手机扫码中继（IDC ↔ 门店 portal 长轮询通道）才能通。
2. 先执行 `npm install && npm run build:weapp`（或开发期保持 `npm run dev:weapp`）。
3. 微信开发者工具 → 导入项目 → 目录选 `y-mobile/`（根目录），`miniprogramRoot` 会定位到 `dist/weapp/`，AppID 自动带出 `wx4525fce1b5449cf2`。
4. 「详情 → 本地设置」确认已勾选 **不校验合法域名、web-view（业务域名）、TLS 版本以及 HTTPS 证书**（`urlCheck: false` 已写入私有配置）。
5. 如需把登录手机号绑定到门店角色（扫码确认时 portal 会校验 `auth_grants`），在服务启动后执行一次：

   ```bash
   # 顾客（可扫码上机 / 手机端入场）
   curl -s --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"phone":"13900000002","role":"customer","account":"M001"}' \
     http://127.0.0.1:22000/api/auth/grants
   # 店长（可扫码做员工登录）
   curl -s --noproxy '*' -X POST -H 'Content-Type: application/json' \
     -d '{"phone":"13900000001","role":"manager","account":"mgr1","secret":"pw123"}' \
     http://127.0.0.1:22000/api/auth/grants
   ```

6. 编译后模拟器即可运行：首页「扫一扫」→ 扫题库 `/qrshow` 页面上的二维码（模拟器可用工具栏「预览」旁边的二维码工具，或扫屏幕端出码页）。模拟器里 `idcBase: http://127.0.0.1:21000` 可直接访问。
7. 安卓真机：把 `src/config.ts` 的 `idcBase` 改成电脑的局域网地址（如 `http://192.168.1.10:21000`，手机与电脑同一 Wi-Fi），关闭域名校验后用「预览」扫码。注意微信**测试号一般只能模拟器调试、不能真机预览**，真机请用正式/个人小程序 AppID。

## 运行（H5 调试）

```bash
npm run dev:h5
```

- 浏览器打开 `http://localhost:10086`，登录页自动使用短信 OTP 模式：输入手机号「获取验证码」，非 demo IDC 会把验证码打入日志，demo 模式返回 `demo_code` 自动填入。
- 扫码页在 H5 用 `navigator.mediaDevices.getUserMedia` + `BarcodeDetector`；不支持的浏览器会提示粘贴二维码内容，首页也提供「二维码内容」输入框手工解析。
- H5 构建产物 `dist/h5/` 可由 y-IDC 的 `/m/` 静态托管（同源部署后 `idcBase` 可留空；接口与微信端相同）。

### 切换真实微信登录（可选）

测试号 + 默认 `demo: true` 已足够走通全流程（`wx.login` 拿 code，IDC 未配 AppSecret 时用 code 哈希派生演示身份，手机号手输）。

若要真调微信 `code2session`：

```powershell
$env:NETBAR_WECHAT_APPID='wx4525fce1b5449cf2'
$env:NETBAR_WECHAT_SECRET='<小程序后台的 AppSecret>'
$env:NETBAR_MOBILE_DEMO='false'
.\scripts\start.ps1
```

- 此时登录页仍可保持 `src/config.ts` 的 `demo: true`（手输手机号，不依赖 `getPhoneNumber` 权限）。
- 只有把 `src/config.ts` 改为 `demo: false` 才显示「微信一键登录」（`getPhoneNumber`）；该能力要求**非个人主体且已认证**的小程序，测试号/个人号不可用，会报「未授权手机号」。
- `-mobile-demo=false` 必须显式设置，否则 IDC 即使配了 AppID/Secret 仍按演示身份处理（见 `y-IDC/internal/auth/mobile.go` 的 `code2session`）。

### 常见问题

- 模拟器请求超时/`url not in domain list`：检查私有配置 `urlCheck` 是否为 `false`，或工具「本地设置」勾选不校验域名。
- 扫码后提示「portal 响应超时」(504)：portal 未登录 IDC（检查 `portal.log` 的 `[channel]`，确认启动参数有 `-server-id portal-01`、IDC 的 `-server-secrets` 含 `portal-01:netbar-secret`）。
- 确认时提示「游客不能扫码上机」/「未开通员工权限」：先用上面 curl 给对应手机号建 `auth_grants`（store 默认取当前 portal 的 `portal-01`）。
- 开发者工具打开报找不到 `app.json`：确认先执行了 `npm run build:weapp`，且导入的是 `y-mobile/` 根目录（`project.config.json` 的 `miniprogramRoot` 指向 `dist/weapp/`）。
- H5 扫码提示「当前浏览器不支持摄像头扫码」：使用 Chrome/Edge（`BarcodeDetector` 支持）或改用首页粘贴二维码内容。

> 手机 4G/5G 访问不到门店局域网，因此小程序始终连 IDC（公网），不直连门店 portal。门店内网直连仅作为 H5 保底方案。

## 目录结构

| 路径 | 作用 |
| --- | --- |
| `src/pages/index/` | 首页：登录态、扫一扫入口、会员入口、我的状态与界面说明；H5 额外提供二维码内容粘贴解析 |
| `src/pages/login-select/` | 登录入口：选择「扫码登录」（扫客户端二维码进入确认页）或「手机号验证码登录」，附界面说明 |
| `src/pages/login/` | 微信端 `wx.login` → IDC `code2session` → 授权手机号（或 demo 输入）；H5 短信 OTP |
| `src/pages/scan/` | 扫码后查票 `/api/mobile/qr/redeem`（info）→ 确认（approve）→ 客户端轮询拿到令牌 |
| `src/pages/member/` | 余额/等级、上机状态（`session.status`）、在线续费（`session.renew`）、账号退出，走 `mobile.call` 中继 |
| `src/pages/guest/` | 游客引导：只看公开信息，引导登录 |
| `src/pages/stores/` | 门店列表（`GET /api/servers`）：在线状态/机位数，选店进入门店页 |
| `src/pages/store/` | 门店详情与机位控制：`store.overview`、`sessions.list`、`machines.list`、控制按钮组（锁定/解锁/下机/重置会话/重启/关机/广播，二次确认）、指令记录与结果查询、事件/更新/补丁状态 |
| `src/platform/index.ts` | 平台差异适配层：`isH5`/`isWeapp`/`isNative`、扫码 `scanCode()`（小程序 `Taro.scanCode` / H5 摄像头 `BarcodeDetector` / Capacitor 原生 mlkit 扫码） |
| `src/request.ts` | `Taro.request` 封装：`Authorization: Bearer nbi_u_`、401 自动跳登录、微信/OTP/一键登录、`mobileMe`/`mobileLogout`、`callStoreAction`（自动 `request_id` 幂等并拆 IDC `ChannelReply`） |
| `src/store.ts` | 会话与门店 ID 的本地存储（`Taro.setStorageSync`/`getStorageSync`） |
| `src/utils/qr.ts` | 二维码内容解析（类型化包装仓库根 `common/js/mobile.mjs`，兼容 `/m/scan`、`/qrlogin`、`netbar://auth?...` 与裸 query） |
| `capacitor.config.ts` | Capacitor 配置：`webDir: dist/h5`、`appId: com.sanye.netbar.mobile`、`androidScheme: https` |
| `config/` | Taro 构建配置（`index.ts`、`dev.ts`、`prod.ts`） |

## 依赖的 IDC 接口

- `POST /api/mobile/wechat/login {code}` → 临时身份（need_phone）
- `POST /api/mobile/wechat/phone {phone_code|phone}` → 稳定 `user_id` + `nbi_u_`
- `POST /api/mobile/otp/send {phone}`、`POST /api/mobile/otp/verify {phone, code}` → H5/短信登录
- `POST /api/mobile/onetap/login {token}` → 本机号码一键登录：手机端 SDK 从运营商网关取 `access_token`，IDC 调换号服务（`NETBAR_ONETAP_URL`，部署方接聚合认证/运营商适配器）POST `{token}` 换 `{phone}` 后签发令牌；未配置返回 503 前端自动降级短信 OTP，demo 模式 token 即手机号（离线联调）。Android 壳接入方式：安装/自研 Capacitor 插件（注册名 `OneTapLogin`，方法 `getToken()` 返回 `{token}`），登录页会自动出现「本机号码一键登录」按钮（`src/platform/index.ts` 的 `oneTapAvailable/oneTapToken`）
- `POST /api/mobile/qr/redeem {server_id, ticket, action, confirm}` → 中继 `qr.lookup`/`qr.approve`
- `POST /api/mobile/store/{server}/{action} {params, request_id, confirm}` → 中继白名单动作（读/控制动作分组见 `docs/PORTAL-AUTH.md` §3.5；`y-mobile/src/request.ts` 的 `callStoreAction` 自动生成 `request_id`）
- `POST /api/mobile/logout`、`GET /api/mobile/me`

令牌统一放 `Authorization: Bearer nbi_u_`，存本地存储（小程序 `Taro` Storage / H5 `localStorage`）。

## 待接入（需外部资质/组件）

- 微信支付商户号：充值 `member.recharge` 目前返回引导文案，接支付回调后经同一通道以支付单号幂等入账。
- 微信认证 + `getPhoneNumber`：非个人主体且已认证的小程序才能一键取手机号；未认证前用 demo 模式。
- 合法域名 + 小程序备案：上线前必须完成。
- `order.create`/`order.pay` 的下单落库：商城服务已删除，点单暂不接入（中继返回提示性失败）。
- 短信服务商：IDC 配置 `NETBAR_SMS_WEBHOOK` 后 `otp/send` 会 POST `{phone, code, ttl_s}` 给部署方的短信网关，失败返回 502；未配置仍记日志（demo 模式返回 `demo_code`）。
- iOS 壳：Capacitor 9 同一配置在 macOS 上 `npx cap add ios` 即可（本仓库当前只提交 `android/`）。

## 应用图标（全端同源）

所有 `y-mobile` 端共用同一品牌图标（三叶芽「三叶青」绿系三叶图形，源自 `tools/icongen/favicon.png`）：

| 端 | 图标 | 来源 |
| --- | --- | --- |
| Android 启动图标 | `android/app/src/main/res/mipmap-*`（ic_launcher / 圆形 / 自适应前景 + 品牌底色 `#2E8B57`） | `cd tools/icongen && go run . -sync-apps`（移动端使用 `sprout` 嫩叶绿主题）自动生成，遵循 Android 官方自适应图标规范（48dp 启动图 + 108dp 前景安全区） |
| H5 页面图标 | `src/icons/`（favicon.ico / PNG / apple-touch-icon），构建时拷贝到 `dist/h5/` 根，`src/index.html` 引用 `/m/favicon.ico` | 同上 |
| 微信小程序头像 | 后台上传 `tools/icongen/icons/miniprogram-icon-144x144.png` | 同上（小程序头像在微信公众平台配置，不入代码） |

更换品牌图：替换 `tools/icongen/favicon.png` 后重新 `go run . -sync`，再 `npx cap sync android` 与重新构建 H5 即可。

## 门店与机位控制（员工）

登录后首页出现「门店 / 机位控制」入口（staff 权限）：

1. **门店列表**（`pages/stores`）调 `GET /api/servers` 显示门店与在线状态，点击进入门店页。
2. **门店详情**（`pages/store`）经 IDC 中继调用 `store.overview` / `machines.list` / `events.list` / `updates.status` / `patches.status`；点选机位后可下发控制动作（锁定/解锁/下机/重置会话/重启/关机/广播），均需二次确认（`confirm=true`），每笔自动生成 `request_id`（重放幂等），指令结果用 `command.status` 按 `command_id` 查询。

## Capacitor Android 壳

```bash
cd y-mobile
npm install                    # 含 @capacitor/core、@capacitor/android、mlkit 扫码插件
npm run build:h5               # Capacitor 的 webDir 指向 dist/h5
npx cap add android            # 首次生成 android/ 工程（已生成则跳过）
npx cap sync android           # 每次 H5 重新构建后同步 WebView 资源
# Android Studio 打开 y-mobile/android 直接 Run，或命令行：
cd android && ./gradlew assembleDebug    # 调试包 app/build/outputs/apk/debug/app-debug.apk
cd android && ./gradlew assembleRelease  # 发布包 app/build/outputs/apk/release/app-release.apk（已签名，见下）
```

发布签名（已内置，遵循 Android 官方签名流程）：`bash scripts/android-keystore.sh` 按项目信息生成 `certs/android-release.jks`（certs/ 已 gitignore），`android/keystore.properties`（不入库）配置密码后 `assembleRelease` 输出已签名 APK；`keystore.properties` 缺失时回退 debug 签名（仅本地调试）。验证：`apksigner verify --print-certs app-release.apk`。**生产发布务必替换密码并离线备份 keystore（丢失将无法再为同一应用发布更新）**。

- `android/` 工程源码随仓库提交；`.gradle/`、`app/build/`、`local.properties`、`app/src/main/assets/public/`（WebView 资源）已 gitignore。
- 原生扫码走 `@capacitor-mlkit/barcode-scanning`（渲染在 WebView 之下，页面自动隐藏）；深链 `netbar://` 经 `App.addListener('appUrlOpen')` 收口到扫码页。
- 本机无 Android SDK 时两条路：① Android Studio 首次启动向导自动下载；② 命令行安装（已在 Windows 实测）：

  ```powershell
  $sdk = "$env:LOCALAPPDATA\Android\Sdk"          # SDK 根目录
  # 下载 cmdline-tools 解压到 $sdk\cmdline-tools\latest，然后：
  $ys = 1..10 | ForEach-Object { "y" }
  $ys | & "$sdk\cmdline-tools\latest\bin\sdkmanager.bat" --licenses   # 全部接受
  & "$sdk\cmdline-tools\latest\bin\sdkmanager.bat" "platform-tools" "platforms;android-37.0" "build-tools;37.0.0"
  # 再在 y-mobile/android/local.properties 写入：sdk.dir=C:/Users/<用户>/AppData/Local/Android/Sdk
  ```

- 国内网络下载 gradle 发行版慢（services.gradle.org 可能超时）：把 zip 放进 `%USERPROFILE%\.gradle\wrapper\dists\gradle-9.8.2-all\<hash>\`，或从腾讯镜像下载 `https://mirrors.cloud.tencent.com/gradle/gradle-9.8.2-all.zip`（实测 47 秒完成）。
- JAVA_HOME 指向 Android Studio 自带 JBR：`C:\Program Files\Android\Android Studio\jbr`。
- 实测：`gradlew assembleDebug` 产出 `android/app/build/outputs/apk/debug/app-debug.apk`（约 31 MB），直接安装到安卓真机即可调试。

## H5 公网托管（扫码兜底入口）

```bash
bash scripts/build-mobile-h5.sh   # npm run build:h5 + 同步 dist/h5 -> y-IDC/web/dist/m
SKIP_BUILD=1 bash scripts/build-mobile-h5.sh   # 复用现有构建产物直接同步
```

同步后 y-IDC 内嵌托管 `/m/`（SPA fallback 到 `m/index.html`），公网二维码 `qr_payload` 统一指向 `<base>/m/scan?...`，非 App 手机浏览器可直接打开兜底确认页。
