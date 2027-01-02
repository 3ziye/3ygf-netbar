import { useState } from 'react'
import { View, Text } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import { callStoreAction, mobileLogout, mobileMe } from '../../request'
import { getSession, logout, maskPhone } from '../../store'

const RENEW_AMOUNTS = [5, 10, 20, 50]

export default function MemberPage() {
  const [logged, setLogged] = useState(false)
  const [account, setAccount] = useState('')
  const [balance, setBalance] = useState('0.00')
  const [level, setLevel] = useState('')
  const [masked, setMasked] = useState('')
  const [active, setActive] = useState(false)
  const [machineId, setMachineId] = useState('')
  const [sessionDetail, setSessionDetail] = useState('')
  const [renewing, setRenewing] = useState(false)
  const [hint, setHint] = useState('')

  // 经 IDC store action 中继（member.balance / session.status）
  const loadBalance = async (store: string) => {
    try {
      const res = await callStoreAction<any>(store, 'member.balance')
      if (res.ok !== false) {
        setBalance(res.balance != null ? String(res.balance) : '0.00')
        setAccount(res.account || '')
        setLevel(res.level != null ? String(res.level) : '')
      }
    } catch (err) {
      /* 静默：门店可能未配置会员授权 */
    }
  }

  const loadSession = async (store: string) => {
    try {
      const res = await callStoreAction<any>(store, 'session.status')
      if (res.ok === false) return
      setActive(!!res.active)
      setMachineId(res.machine_id || '')
      const s = res.session || {}
      const parts: string[] = []
      if (s.started_at || s.start_time) parts.push('开始：' + (s.started_at || s.start_time))
      if (s.rate != null) parts.push('费率：' + s.rate + ' 元/小时')
      if (s.end_at) parts.push('到期：' + s.end_at)
      setSessionDetail(parts.join(' · '))
    } catch (err) {
      /* 静默：门店可能未配置会员授权 */
    }
  }

  const refresh = () => {
    const s = getSession()
    setLogged(!!s.token)
    setMasked(maskPhone(s.phone))
    setHint(s.token && !s.storeId ? '尚未绑定门店，请先扫码或在选择门店后查看会员数据' : '')
    if (s.token && s.storeId) {
      loadBalance(s.storeId)
      loadSession(s.storeId)
    }
    mobileMe().then((me) => {
      const phone = me?.phone || me?.user?.phone
      if (phone) setMasked(maskPhone(String(phone)))
    }).catch(() => {})
  }
  useDidShow(refresh)

  // 在线续费：session.renew 需 amount>0，request_id 由 callStoreAction 自动生成保证幂等。
  const onRenew = async () => {
    const store = getSession().storeId
    if (!store) { Taro.showToast({ icon: 'none', title: '请先绑定门店' }); return }
    const choice = await Taro.showActionSheet({ itemList: RENEW_AMOUNTS.map((a) => '续费 ' + a + ' 元') })
    if (choice.tapIndex < 0) return
    const amount = RENEW_AMOUNTS[choice.tapIndex]
    setRenewing(true)
    try {
      const res = await callStoreAction<any>(store, 'session.renew', { amount })
      if (res.ok === false) {
        Taro.showToast({ icon: 'none', title: res.error || '续费失败' })
      } else {
        Taro.showToast({ title: '已续费 ' + amount + ' 元', icon: 'success' })
        refresh()
      }
    } catch (err: any) {
      Taro.showToast({ icon: 'none', title: err?.message || '续费失败' })
    } finally {
      setRenewing(false)
    }
  }

  const onRecharge = () => Taro.showToast({ icon: 'none', title: '充值需微信支付，接入商户号后开放' })
  const onOrder = () => Taro.showToast({ icon: 'none', title: '点单功能暂未开放' })
  const onLogin = () => Taro.navigateTo({ url: '/pages/login-select/login-select' })
  const onLogout = async () => {
    try { await mobileLogout() } catch (err) { /* 离线也允许清理本地登录态 */ }
    logout()
    refresh()
    Taro.showToast({ title: '已退出', icon: 'success' })
  }

  return (
    <View className="container">
      {logged ? (
        <View>
          <View className="balance-hero">
            <View className="row">
              <View className="balance-label">会员 {account || masked}</View>
              <View className="status-pill" style={{ marginTop: 0 }} onClick={refresh}>刷新</View>
            </View>
            <View className="balance-value">¥ {balance}</View>
            <View className="hero-sub">账户余额{level ? ' · 等级 ' + level : ''}</View>
          </View>

          {hint && <View className="card tip-card"><Text className="muted">{hint}</Text></View>}

          <View className="card">
            <View className="section-head"><View className="section-bar" /><View className="title fs-30">上机状态</View></View>
            <View className="divider" />
            <View className="row mb-24">
              <Text>{active ? '机位 ' + (machineId || '—') : '未上机'}</Text>
              <Text className="badge">{active ? '上机中' : '空闲'}</Text>
            </View>
            {sessionDetail && <Text className="muted lh-18 mb-24">{sessionDetail}</Text>}
            <View className="btn-primary" onClick={onRenew}>{renewing ? '续费中…' : '在线续费'}</View>
            <View className="btn-ghost mt-20" onClick={onRecharge}>充值</View>
            <View className="btn-ghost mt-20" onClick={onOrder}>点单</View>
          </View>

          <View className="card">
            <View className="btn-ghost" onClick={onLogout}>退出登录</View>
          </View>

          <View className="card tip-card">
            <View className="section-head"><View className="section-bar" /><View className="title fs-30">界面说明</View></View>
            <Text className="muted lh-18 pre">{'· 余额与等级来自所选门店的会员账目，需先扫码或选择门店绑定。\n· 上机状态实时查询当前机位与计费信息；未上机时仍可在线续费。\n· 充值与点单需商户支付/商城服务接入后开放。'}</Text>
          </View>
        </View>
      ) : (
        <View>
          <View className="brand-banner">
            <View className="hero-title">会员中心</View>
            <View className="hero-sub">登录后查看余额、上机状态、在线续费</View>
          </View>
          <View className="card">
            <View className="row"><View className="title">未登录</View><View className="badge">游客</View></View>
            <View className="sub mt-12">授权手机号即可绑定门店会员并查看余额</View>
            <View className="btn-primary mt-30" onClick={onLogin}>立即登录</View>
          </View>
        </View>
      )}
    </View>
  )
}
