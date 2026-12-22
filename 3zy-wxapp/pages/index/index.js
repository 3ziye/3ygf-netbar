const CONFIG = require('../../config.js');
const app = getApp();

Page({
  data: {
    appName: CONFIG.appName,
    logged: false,
    maskedPhone: '',
  },

  onShow() {
    this.refresh();
  },

  refresh() {
    const token = app.globalData.token;
    const phone = app.globalData.phone || '';
    this.setData({
      logged: !!token,
      maskedPhone: phone ? phone.slice(0, 3) + '****' + phone.slice(-4) : '',
    });
  },

  onLogin() {
    wx.navigateTo({ url: '/pages/login/login' });
  },

  onMember() {
    wx.switchTab({ url: '/pages/member/member' });
  },

  onScan() {
    wx.scanCode({
      onlyFromCamera: false,
      success: (res) => this.handleScan(res.result),
      fail: () => {},
    });
  },

  // 解析二维码：https://idc/m/scan?scene=...&ticket=...&store=...
  // 不用 URL（小程序基础库差异），手工解析 query，兼容 netbar://auth?... 形式。
  handleScan(raw) {
    const q = raw.indexOf('?') >= 0 ? raw.slice(raw.indexOf('?') + 1) : '';
    const params = {};
    q.split('&').forEach(kv => {
      const i = kv.indexOf('=');
      if (i < 0) return;
      let v = kv.slice(i + 1);
      try { v = decodeURIComponent(v); } catch (e) { /* keep raw */ }
      params[kv.slice(0, i)] = v;
    });
    const scene = params.scene || '';
    const ticket = params.ticket || '';
    const store = params.store || '';
    if (!ticket) {
      wx.showToast({ icon: 'none', title: '无效二维码' });
      return;
    }
    app.globalData.storeId = store;
    wx.navigateTo({
      url: '/pages/scan/scan?scene=' + encodeURIComponent(scene) +
           '&ticket=' + encodeURIComponent(ticket) +
           '&store=' + encodeURIComponent(store),
    });
  },
});
