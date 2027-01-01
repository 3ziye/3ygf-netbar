import Taro from '@tarojs/taro'
import CONFIG from './config'
import { getSession, logout } from './store'

export type Method = 'GET' | 'POST' | 'PUT' | 'DELETE'

export interface RequestOptions {
  method?: Method
  data?: Record<string, any>
  auth?: boolean
}

// 统一请求封装：自动带 Bearer nbi_u_，处理 401 清登录态并跳登录页。
export function request<T = any>(path: string, opts: RequestOptions = {}): Promise<T> {
  const { method = 'GET', data = {}, auth = true } = opts
  const header: Record<string, string> = { 'content-type': 'application/json' }
  const token = getSession().token
  if (auth && token) {
    header.Authorization = 'Bearer ' + token
  }
  const base = CONFIG.idcBase.trim().replace(/\/$/, '')
  return new Promise<T>((resolve, reject) => {
    Taro.request({
      url: base + path,
      method,
      data,
      header,
      timeout: 15000,
      success(res) {
        if (res.statusCode === 401) {
          logout()
          Taro.showToast({ icon: 'none', title: '请重新登录' })
          setTimeout(() => {
            Taro.navigateTo({ url: '/pages/login/login' }).catch(() => {})
          }, 600)
          reject(new Error('401'))
          return
        }
        if (res.statusCode >= 200 && res.statusCode < 300) {
          resolve(res.data as T)
        } else {
          const err = (res.data && (res.data as any).error) || ('HTTP ' + res.statusCode)
          reject(new Error(String(err)))
        }
      },
      fail(err) {
        reject(new Error((err && (err as any).errMsg) || '网络请求失败'))
      },
    } as any)
  })
}

export function bindPhone(phoneCode: string, phone: string) {
  return request<any>('/api/mobile/wechat/phone', {
    method: 'POST',
    auth: true,
    data: { phone_code: phoneCode || '', phone: phone || '' },
  })
}

export function sendOtp(phone: string) {
  return request<any>('/api/mobile/otp/send', {
    method: 'POST',
    auth: false,
    data: { phone },
  })
}

export function verifyOtp(phone: string, code: string) {
  return request<any>('/api/mobile/otp/verify', {
    method: 'POST',
    auth: false,
    data: { phone, code },
  })
}

// 本机号码一键登录：手机端 SDK 从运营商网关取到 access_token，IDC 用换号服务
// （NETBAR_ONETAP_URL）换明文手机号后签发令牌；未配置时 IDC 返回 503，前端降级 OTP。
export function oneTapLogin(token: string) {
  return request<any>('/api/mobile/onetap/login', {
    method: 'POST',
    auth: false,
    data: { token },
  })
}

// 经 IDC 中继调用门店动作（mobile.call 白名单：读/控制/会员等，见 common/js/mobile.mjs）。
// request_id 用于幂等（portal-ui 侧 5 分钟缓存）；confirm=true 用于控制动作二次确认。
export function callStoreAction<T = any>(server: string, action: string, params: Record<string, any> = {}) {
  const requestId = 'mb-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 8)
  return request<T>('/api/mobile/store/' + encodeURIComponent(server) + '/' + encodeURIComponent(action), {
    method: 'POST',
    data: { params, request_id: requestId, confirm: !!params.confirm },
  })
}
