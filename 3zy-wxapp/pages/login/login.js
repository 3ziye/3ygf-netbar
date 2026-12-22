const CONFIG = require('../../config.js');
const { request, bindPhone } = require('../../request.js');
const app = getApp();

Page({
  data: {
    demo: CONFIG.demo,
    phone: '',
    error: '',
    logging: false,
  },

  onPhoneInput(e) {
    this.setData({ phone: e.detail.value });
  },

  // 微信登录：wx.login 拿 code，换取临时身份（need_phone=true）
  async wxLogin() {
    const loginRes = await new Promise((resolve, reject) => {
      wx.login({ success: resolve, fail: reject });
    });
    if (!loginRes.code) throw new Error('wx.login 失败');
    // 先拿临时 token（IDC 侧 code2session）
    const res = await request('/api/mobile/wechat/login', {
      method: 'POST', auth: false, data: { code: loginRes.code },
    });
    app.saveSession(res.token, res.provisional_user_id || res.user_id || '');
    return res;
  },

  // 真机：getPhoneNumber 授权
  async onGetPhone(e) {
    if (this.data.logging) return;
    this.setData({ logging: true, error: '' });
    try {
      await this.wxLogin();
      if (e.detail.errMsg !== 'getPhoneNumber:ok') {
        throw new Error('未授权手机号');
      }
      const res = await bindPhone(e.detail.code, '');
      app.saveSession(res.token, res.user_id, res.phone);
      wx.showToast({ title: '登录成功', icon: 'success' });
      setTimeout(() => wx.switchTab({ url: '/pages/index/index' }), 600);
    } catch (err) {
      this.setData({ error: err.message || '登录失败' });
    } finally {
      this.setData({ logging: false });
    }
  },

  // 演示模式：手机号直接登录
  async onDemoLogin() {
    const phone = this.data.phone.trim();
    if (!/^1\d{10}$/.test(phone)) {
      this.setData({ error: '请输入 11 位手机号' });
      return;
    }
    this.setData({ logging: true, error: '' });
    try {
      await this.wxLogin();
      const res = await bindPhone('', phone);
      app.saveSession(res.token, res.user_id, res.phone);
      wx.showToast({ title: '登录成功', icon: 'success' });
      setTimeout(() => wx.switchTab({ url: '/pages/index/index' }), 600);
    } catch (err) {
      this.setData({ error: err.message || '登录失败' });
    } finally {
      this.setData({ logging: false });
    }
  },
});
