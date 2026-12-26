const CONFIG = require('./config.js');

// 统一请求封装：自动带 Bearer nbi_u_，处理 401 跳登录。
function request(path, { method = 'GET', data = {}, auth = true } = {}) {
  const app = getApp();
  const header = { 'content-type': 'application/json' };
  if (auth && app && app.globalData.token) {
    header['Authorization'] = 'Bearer ' + app.globalData.token;
  }
  return new Promise((resolve, reject) => {
    wx.request({
      url: CONFIG.idcBase + path,
      method,
      data,
      header,
      timeout: 15000,
      success(res) {
        if (res.statusCode === 401) {
          // 令牌失效：清登录态，回登录页
          if (app) app.logout();
          wx.showToast({ icon: 'none', title: '请重新登录' });
          setTimeout(() => wx.navigateTo({ url: '/pages/login/login' }), 600);
          return reject(new Error('401'));
        }
        if (res.statusCode >= 200 && res.statusCode < 300) {
          resolve(res.data);
        } else {
          reject(new Error((res.data && res.data.error) || ('HTTP ' + res.statusCode)));
        }
      },
      fail(err) { reject(err); },
    });
  });
}

function bindPhone(phoneCode, phone) {
  return request('/api/mobile/wechat/phone', {
    method: 'POST', auth: true,
    data: { phone_code: phoneCode || '', phone: phone || '' },
  });
}

module.exports = { request, bindPhone };
