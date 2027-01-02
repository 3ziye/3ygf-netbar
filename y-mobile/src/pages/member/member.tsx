import { useState } from 'react'
import { View, Text } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import { request } from '../../request'
import { getSession, logout, maskPhone } from '../../store'

export default function MemberPage() {
  const [logged, setLogged] = useState(false)
  const [account, setAccount] = useState('')
  const [balance, setBalance] = useState('0.00')
  const [masked, setMasked] = useState('')
  const [sessionStatus, setSessionStatus] = useState('未上机')

  // 经 IDC store action 中继（member.balance）
  const loadBalance = async () => {
    const store = getSession().storeId
    if (!store) return
    try {
      const res = await request<any>('/api/mobile/store/' + store + '/member.balance', { method: 'POST' })
      const data = res.data || res
      if (data.ok !== false) {
        setBalance(data.balance != null ? String(data.balance) : '0.00')
        setAccount(data.account || '')
      }
    } catch (err) {
      /* 静默：门店可能未配置 */
    }
  }

  const refresh = () => {
    const s = getSession()
    setLogged(!!s.token)
    setMasked(maskPhone(s.phone))
    if (s.token) loadBalance()
  }
  useDidShow(refresh)

  const onRenew = () => Taro.showToast({ icon: 'none', title: '请在客户端续费或联系收银台' })
  const onRecharge = () => Taro.showToast({ icon: 'none', title: '充值需微信支付，接入商户号后开放' })
  const onOrder = () => Taro.showToast({ icon: 'none', title: '点单功能暂未开放' })
  const onLogin = () => Taro.navigateTo({ url: '/pages/login/login' })
  const onLogout = () => {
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
            <View className="hero-sub">账户余额</View>
          </View>

          <View className="card">
            <View className="section-head"><View className="section-bar" /><View className="title fs-30">快捷操作</View></View>
            <View className="divider" />
            <View className="row mb-24"><Text>上机状态</Text><Text className="badge">{sessionStatus}</Text></View>
            <View className="btn-primary" onClick={onRenew}>续费</View>
            <View className="btn-ghost mt-20" onClick={onRecharge}>充值</View>
            <View className="btn-ghost mt-20" onClick={onOrder}>点单</View>
          </View>

          <View className="card">
            <View className="btn-ghost" onClick={onLogout}>退出登录</View>
          </View>
        </View>
      ) : (
        <View>
          <View className="brand-banner">
            <View className="hero-title">会员中心</View>
            <View className="hero-sub">登录后查看余额、充值、续费、点单</View>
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
