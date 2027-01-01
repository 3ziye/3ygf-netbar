// 移动端配置：IDC 网关地址、登录方式与应用名。
// 开发期：微信开发者工具里勾选「不校验合法域名」，H5 开发服务器直接请求本机 IDC。
// 上线：填已 ICP 备案的 HTTPS 域名（小程序 request 合法域名）。
const CONFIG = {
  // 版本号由 scripts/version.sh set mobile <版本> 同步，与 y-mobile/VERSION 一致。
  version: '0.6.0',
  // 微信小程序必须填完整地址（模拟器可用 127.0.0.1，真机预览需改电脑局域网 IP）；
  // H5/App 走同源部署时可留空（相对路径），开发期默认直连本机 IDC。
  idcBase: 'http://127.0.0.1:21000',
  // 小程序演示模式：登录页直接输入手机号，不调 getPhoneNumber（测试号/未认证主体可用）。
  // 改为 false 会显示「微信一键登录」，需非个人且已认证的小程序。
  demo: true,
  // 登录方式：auto 微信小程序走微信登录、H5/App 走短信验证码；也可强制 'otp'。
  loginMode: 'auto' as 'auto' | 'wechat' | 'otp',
  appName: '网吧服务',
}

export default CONFIG
