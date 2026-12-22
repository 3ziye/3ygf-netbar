const { request } = require('../../request.js');
const app = getApp();

const SCENE_NAMES = {
  seat_login: '扫码上机',
  staff_login: '员工登录',
  mobile_entry: '进入手机端',
  store_enroll: '绑定门店',
};

Page({
  data: {
    scene: '', ticket: '', store: '', endRef: '',
    sceneName: '', statusText: '待确认', logged: false, error: '',
  },

  onLoad(query) {
    const scene = query.scene || '';
    this.setData({
      scene, ticket: query.ticket || '', store: query.store || '',
      sceneName: SCENE_NAMES[scene] || '扫码确认', logged: !!app.globalData.token,
    });
    this.lookup();
  },

  // 从登录页返回后（已拿到 nbi_u_）重新查票。
  onShow() {
    if (app.globalData.token && !this._lookedUp) this.lookup();
  },

  // 经 IDC 中继向门店 portal 查票（qr.lookup）；该接口要求 nbi_u_ 令牌。
  async lookup() {
    if (!app.globalData.token) {
      this.setData({ logged: false, statusText: '未登录' });
      return;
    }
    this._lookedUp = true;
    try {
      const res = await request('/api/mobile/qr/redeem', {
        method: 'POST',
        data: { server_id: this.data.store, ticket: this.data.ticket, action: 'info' },
        auth: true,
      });
      this.setData({
        logged: true,
        statusText: res.valid ? '待确认' : (res.status === 'approved' ? '已确认' : '已失效'),
        endRef: res.end_ref || '',
      });
    } catch (err) {
      this._lookedUp = false;
      this.setData({ error: err.message });
    }
  },

  // 经 IDC 中继确认（qr.approve）
  async onApprove() {
    if (!app.globalData.token) {
      wx.navigateTo({ url: '/pages/login/login' });
      return;
    }
    wx.showLoading({ title: '确认中' });
    try {
      const res = await request('/api/mobile/qr/redeem', {
        method: 'POST',
        data: { server_id: this.data.store, ticket: this.data.ticket, action: 'approve', confirm: true },
      });
      wx.hideLoading();
      if (res.ok === false) {
        wx.showToast({ icon: 'none', title: res.error || '确认失败' });
        return;
      }
      this.setData({ statusText: '已确认' });
      wx.showToast({ title: '已确认，请回到屏幕', icon: 'success', duration: 2500 });
      setTimeout(() => wx.navigateBack(), 2500);
    } catch (err) {
      wx.hideLoading();
      wx.showToast({ icon: 'none', title: err.message });
    }
  },

  onEntry() {
    wx.switchTab({ url: '/pages/member/member' });
  },
});
