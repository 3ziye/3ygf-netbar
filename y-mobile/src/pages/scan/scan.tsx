import { useRef, useState } from 'react'
import { View, Text } from '@tarojs/components'
import Taro, { useDidShow, useLoad } from '@tarojs/taro'
import { request } from '../../request'
import { getSession } from '../../store'

const SCENE_NAMES: Record<string, string> = {
  seat_login: '扫码上机',
  staff_login: '员工登录',
  mobile_entry: '进入手机端',
  store_enroll: '绑定门店',
}

export default function ScanPage() {
  const [scene, setScene] = useState('')
  const [ticket, setTicket] = useState('')
  const [store, setStore] = useState('')
  const [endRef, setEndRef] = useState('')
  const [sceneName, setSceneName] = useState('扫码确认')
  const [statusText, setStatusText] = useState('待确认')
  const [logged, setLogged] = useState(false)
  const [error, setError] = useState('')

  const paramsRef = useRef({ scene: '', ticket: '', store: '' })
  const lookedUp = useRef(false)

  // 经 IDC 中继向门店 portal 查票（qr.lookup）；该接口要求 nbi_u_ 令牌。
  const lookup = async () => {
    const s = getSession()
    if (!s.token) {
      setLogged(false)
      setStatusText('未登录')
      return
    }
    const p = paramsRef.current
    lookedUp.current = true
    try {
      const res = await request<any>('/api/mobile/qr/redeem', {
        method: 'POST',
        data: { server_id: p.store, ticket: p.ticket, action: 'info' },
        auth: true,
      })
      setLogged(true)
      setStatusText(res.valid ? '待确认' : (res.status === 'approved' ? '已确认' : '已失效'))
      setEndRef(res.end_ref || '')
    } catch (err: any) {
      lookedUp.current = false
      setError((err && err.message) || '查询失败')
    }
  }

  useLoad((options: Record<string, string>) => {
    const p = {
      scene: options.scene || '',
      ticket: options.ticket || '',
      store: options.store || '',
    }
    paramsRef.current = p
    setScene(p.scene)
    setTicket(p.ticket)
    setStore(p.store)
    setSceneName(SCENE_NAMES[p.scene] || '扫码确认')
    lookup()
  })

  // 从登录页返回后（已拿到 nbi_u_）重新查票。
  useDidShow(() => {
    const s = getSession()
    setLogged(!!s.token)
    if (s.token && !lookedUp.current) lookup()
  })

  // 经 IDC 中继确认（qr.approve）：mobile_entry（客户端扫码登录/解锁）同样需要确认，
  // 确认后客户端轮询才能拿到 approved 状态；随后 mobile_entry 进入本店会员页。
  const onApprove = async () => {
    if (!getSession().token) {
      Taro.navigateTo({ url: '/pages/login-select/login-select' })
      return
    }
    Taro.showLoading({ title: '确认中' })
    try {
      const p = paramsRef.current
      const res = await request<any>('/api/mobile/qr/redeem', {
        method: 'POST',
        data: { server_id: p.store, ticket: p.ticket, action: 'approve', confirm: true },
      })
      Taro.hideLoading()
      if (res.ok === false) {
        Taro.showToast({ icon: 'none', title: res.error || '确认失败' })
        return
      }
      setStatusText('已确认')
      const isEntry = p.scene === 'mobile_entry'
      Taro.showToast({
        title: isEntry ? '已确认，正在进入本店' : '已确认，请回到屏幕',
        icon: 'success',
        duration: 2000,
      })
      setTimeout(() => {
        if (isEntry) Taro.switchTab({ url: '/pages/member/member' }).catch(() => {})
        else Taro.navigateBack().catch(() => {})
      }, 1500)
    } catch (err: any) {
      Taro.hideLoading()
      Taro.showToast({ icon: 'none', title: (err && err.message) || '确认失败' })
    }
  }

  const onGoLogin = () => Taro.navigateTo({ url: '/pages/login-select/login-select' })

  return (
    <View className="container">
      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title">{sceneName}</View></View>
        <View className="divider" />
        <View className="row"><Text className="sub">门店</Text><Text>{store}</Text></View>
        <View className="row mt-16"><Text className="sub">界面/座位</Text><Text>{endRef || '—'}</Text></View>
        <View className="row mt-16"><Text className="sub">状态</Text><Text>{statusText}</Text></View>

        {!logged && (
          <View>
            <View className="muted mt-24 text-danger">请先登录后再确认</View>
            <View className="btn-primary mt-20" onClick={onGoLogin}>去登录 / 选择方式</View>
          </View>
        )}
        {logged && (
          <View className="btn-primary mt-36" onClick={onApprove}>
            确认{scene === 'seat_login' ? '上机' : scene === 'mobile_entry' ? '并进入本店' : '登录'}
          </View>
        )}

        {error && <View className="muted mt-20 text-danger">{error}</View>}
      </View>

      <View className="card tip-card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">界面说明</View></View>
        <Text className="muted lh-18 pre">{'1. 本页显示扫码得到的门店、座位与票据状态。\n2. 未登录时先选手机号验证码登录，返回本页后再点确认。\n3. 确认后回到客户端屏幕等待开台或登录完成。'}</Text>
      </View>
    </View>
  )
}
