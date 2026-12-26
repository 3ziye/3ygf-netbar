const { request } = require('../../request.js');
const app = getApp();

Page({
  data: {
    logged: false, maskedPhone: '', account: '', balance: '0.00', sessionStatus: '未上机',
  },

  onShow() {
    this.refresh();
  },

  refresh() {
    const logged = !!app.globalData.token;
    const phone = app.globalData.phone || '';
    this.setData({
      logged,
      maskedPhone: phone ? phone.slice(0, 3) + '****' + phone.slice(-4) : '',
    });
    if (logged) this.loadBalance();
  },

  // 经 IDC store action 中继（member.balance）
  async loadBalance() {
    const store = app.globalData.storeId;
    if (!store) return;
    try {
      const res = await request('/api/mobile/store/' + store + '/member.balance', { method: 'POST' });
      const data = res.data || res;
      if (data.ok !== false) {
        this.setData({ balance: data.balance != null ? String(data.balance) : '0.00', account: data.account || '' });
      }
    } catch (err) { /* 静默：门店可能未配置 */ }
  },

  async onRenew() {
    wx.showToast({ icon: 'none', title: '请在客户端续费或联系收银台' });
  },

  onRecharge() {
    wx.showToast({ icon: 'none', title: '充值需微信支付，接入商户号后开放' });
  },

  onOrder() {
    wx.showToast({ icon: 'none', title: '点单功能暂未开放' });
  },

  onLogin() {
    wx.navigateTo({ url: '/pages/login/login' });
  },

  onLogout() {
    app.logout();
    this.refresh();
    wx.showToast({ title: '已退出', icon: 'success' });
  },
});
