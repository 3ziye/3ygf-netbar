import Taro from '@tarojs/taro'

export interface Session {
  token: string
  userId: string
  phone: string
  storeId: string
}

const KEYS = {
  token: 'nb_token',
  userId: 'nb_user_id',
  phone: 'nb_phone',
  storeId: 'nb_store_id',
}

let loaded = false
let session: Session = { token: '', userId: '', phone: '', storeId: '' }

export function loadSession(): Session {
  if (loaded) return session
  loaded = true
  const token = Taro.getStorageSync(KEYS.token)
  if (token) {
    session = {
      token: String(token),
      userId: String(Taro.getStorageSync(KEYS.userId) || ''),
      phone: String(Taro.getStorageSync(KEYS.phone) || ''),
      storeId: String(Taro.getStorageSync(KEYS.storeId) || ''),
    }
  }
  return session
}

export function getSession(): Session {
  return loadSession()
}

export function saveSession(token: string, userId: string, phone = ''): void {
  loaded = true
  session = {
    token: token || '',
    userId: userId || '',
    phone: phone || session.phone || '',
    storeId: session.storeId,
  }
  Taro.setStorageSync(KEYS.token, session.token)
  Taro.setStorageSync(KEYS.userId, session.userId)
  if (session.phone) Taro.setStorageSync(KEYS.phone, session.phone)
}

export function setStoreId(storeId: string): void {
  if (!storeId) return
  loaded = true
  session.storeId = storeId
  Taro.setStorageSync(KEYS.storeId, storeId)
}

export function logout(): void {
  loaded = true
  const storeId = session.storeId
  session = { token: '', userId: '', phone: '', storeId }
  Taro.removeStorageSync(KEYS.token)
  Taro.removeStorageSync(KEYS.userId)
  Taro.removeStorageSync(KEYS.phone)
}

export function maskPhone(phone: string): string {
  if (!phone) return ''
  return phone.slice(0, 3) + '****' + phone.slice(-4)
}
