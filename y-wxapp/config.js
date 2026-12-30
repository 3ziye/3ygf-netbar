// 小程序配置：IDC 网关地址与门店信息。
// 开发期：微信开发者工具里勾选「不校验合法域名」，填本机可达的 IDC 地址。
// 上线：填已 ICP 备案的 HTTPS 域名（小程序 request 合法域名）。
const CONFIG = {
  // 版本号由 scripts/version.sh set wxapp <版本> 同步，与 y-wxapp/VERSION 一致。
  version: '0.6.0',
  // 改成你的 IDC 地址。开发时可用 http://192.168.x.x:21000（需关掉域名校验）。
  // 模拟器用 127.0.0.1 即可；真机预览必须改成电脑的局域网 IP。
  idcBase: 'http://127.0.0.1:21000',
  // 演示模式：登录页直接输入手机号，不调 getPhoneNumber（测试号/未认证主体可用）。
  // 改为 false 会显示「微信一键登录」，需非个人且已认证的小程序。
  demo: true,
  appName: '网吧服务',
};

module.exports = CONFIG;
