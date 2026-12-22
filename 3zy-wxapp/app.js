const CONFIG = require('./config.js');

App({
  globalData: {
    token: '',      // nbi_u_ 手机身份令牌
    userId: '',
    phone: '',
    storeId: '',    // 当前扫码进入的门店
  },

  onLaunch() {
    const token = wx.getStorageSync('nb_token');
    if (token) {
      this.globalData.token = token;
      this.globalData.userId = wx.getStorageSync('nb_user_id') || '';
      this.globalData.phone = wx.getStorageSync('nb_phone') || '';
    }
  },

  saveSession(token, userId, phone) {
    this.globalData.token = token;
    this.globalData.userId = userId;
    if (phone) this.globalData.phone = phone;
    wx.setStorageSync('nb_token', token);
    wx.setStorageSync('nb_user_id', userId);
    if (phone) wx.setStorageSync('nb_phone', phone);
  },

  logout() {
    this.globalData.token = '';
    this.globalData.userId = '';
    this.globalData.phone = '';
    wx.removeStorageSync('nb_token');
    wx.removeStorageSync('nb_user_id');
    wx.removeStorageSync('nb_phone');
  },
});

module.exports = CONFIG;
