// 移动端共享逻辑（y-mobile / 其他 H5）：二维码解析、动作清单、IDC 移动接口路径。
// 纯函数、无 DOM/平台依赖，可在小程序、H5、Capacitor 与 Node 单测中复用。

export const QR_SCENES = {
  seat_login: '扫码上机',
  staff_login: '员工登录',
  mobile_entry: '进入手机端',
  store_enroll: '绑定门店',
}

// 中继动作清单（与 y-IDC handleStoreAction 白名单、portal-ui mobile.call 保持一致）。
export const MOBILE_ACTIONS = {
  member: ['member.balance', 'member.recharge', 'session.status', 'session.renew', 'order.create', 'order.pay'],
  read: ['store.overview', 'machines.list', 'sessions.list', 'events.list', 'updates.status', 'patches.status', 'commands.list', 'command.status'],
  control: [
    'command.lock', 'command.unlock', 'command.logoff', 'command.reboot',
    'command.shutdown', 'command.broadcast', 'command.reset_session',
  ],
}

// 控制动作的界面文案与二次确认提示。
export const MOBILE_ACTION_META = {
  'command.lock': { label: '锁机', confirm: '确认锁定该机位？', needMachine: true },
  'command.unlock': { label: '解锁', confirm: '确认解锁该机位？', needMachine: true },
  'command.logoff': { label: '下机', confirm: '确认让该机位下机？', needMachine: true },
  'command.reset_session': { label: '重置会话', confirm: '确认重置该机位会话？', needMachine: true },
  'command.reboot': { label: '重启', confirm: '确认重启该机位？', needMachine: true },
  'command.shutdown': { label: '关机', confirm: '确认关闭该机位？', needMachine: true },
  'command.broadcast': { label: '广播', confirm: '确认向该机位发送广播？', needMachine: true, needMessage: true },
}

export function sceneName(scene) {
  return QR_SCENES[scene] || '扫码确认'
}

// 解析二维码文本：支持 https://host/m/scan?...、https://host/qrlogin?...、
// netbar://auth?...，以及裸 query（包含 scene/ticket/store）。
export function parseQrPayload(raw) {
  const text = String(raw == null ? '' : raw).trim()
  const empty = { scene: '', ticket: '', store: '', href: '', scheme: '' }
  if (!text) return empty
  let scheme = ''
  if (/^https?:\/\//i.test(text)) {
    scheme = 'https'
  } else if (/^netbar:\/\//i.test(text)) {
    scheme = 'netbar'
  }
  const qIndex = text.indexOf('?')
  let query = ''
  if (qIndex >= 0) {
    query = text.slice(qIndex + 1)
  } else if (scheme === '' && text.indexOf('=') >= 0) {
    // 裸 query（scene=...&ticket=...&store=...）
    query = text
  } else {
    return empty
  }
  const params = {}
  query.split('&').forEach((kv) => {
    if (!kv) return
    const i = kv.indexOf('=')
    if (i < 0) return
    const k = kv.slice(0, i)
    let v = kv.slice(i + 1)
    try {
      v = decodeURIComponent(v.replace(/\+/g, ' '))
    } catch (e) {
      /* keep raw */
    }
    params[k] = v
  })
  return {
    scene: params.scene || '',
    ticket: params.ticket || '',
    store: params.store || params.store_id || '',
    href: scheme ? text : '',
    scheme,
  }
}

// 扫码确认页 H5 URL（y-IDC 托管 /m/scan，portal-ui 兜底同名页）。
export function buildScanUrl(base, payload) {
  const root = String(base || '').replace(/\/+$/, '')
  const q = []
  if (payload.scene) q.push('scene=' + encodeURIComponent(payload.scene))
  if (payload.ticket) q.push('ticket=' + encodeURIComponent(payload.ticket))
  if (payload.store) q.push('store=' + encodeURIComponent(payload.store))
  return root + '/m/scan?' + q.join('&')
}

// App 深链（netbar://auth?...），Capacitor/小程序扫普通链接二维码兜底。
export function buildAppDeepLink(payload) {
  const q = []
  if (payload.scene) q.push('scene=' + encodeURIComponent(payload.scene))
  if (payload.ticket) q.push('ticket=' + encodeURIComponent(payload.ticket))
  if (payload.store) q.push('store=' + encodeURIComponent(payload.store))
  return 'netbar://auth?' + q.join('&')
}

// IDC 移动端接口路径（与 y-IDC/internal/auth/auth.go Register 保持一致）。
export function idcMobileEndpoints() {
  return {
    wechatLogin: '/api/mobile/wechat/login',
    wechatPhone: '/api/mobile/wechat/phone',
    otpSend: '/api/mobile/otp/send',
    otpVerify: '/api/mobile/otp/verify',
    onetapLogin: '/api/mobile/onetap/login',
    qrRedeem: '/api/mobile/qr/redeem',
    servers: '/api/servers',
    storeAction: (server, action) =>
      '/api/mobile/store/' + encodeURIComponent(server) + '/' + encodeURIComponent(action),
    logout: '/api/mobile/logout',
    me: '/api/mobile/me',
  }
}
