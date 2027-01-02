import { useState } from 'react'
import { View, Text, Input } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import CONFIG from '../../config'
import { getSession, maskPhone, setStoreId } from '../../store'
import { isH5, scanCode } from '../../platform'
import { parseQrPayload } from '../../utils/qr'

// 登录入口：先选方式（扫码 / 手机号验证码），再进入对应登录信息页。
export default function LoginSelectPage() {
  const [masked, setMasked] = useState('')
  const [manual, setManual] = useState('')
  const [busy, setBusy] = useState(false)

  useDidShow(() => setMasked(maskPhone(getSession().phone)))

  const openTicket = (raw: string) => {
    const p = parseQrPayload(raw)
    if (!p.ticket) {
      Taro.showToast({ icon: 'none', title: '无效二维码，请扫描客户端出码页' })
      return
    }
    if (p.store) setStoreId(p.store)
    Taro.navigateTo({
      url: '/pages/scan/scan?scene=' + encodeURIComponent(p.scene) +
        '&ticket=' + encodeURIComponent(p.ticket) +
        '&store=' + encodeURIComponent(p.store),
    })
  }

  const onScan = async () => {
    if (busy) return
    setBusy(true)
    try {
      openTicket(await scanCode())
    } catch (err: any) {
      if (err && err.cancelled) return
      Taro.showToast({ icon: 'none', title: (err && err.message) || '扫码失败' })
    } finally {
      setBusy(false)
    }
  }

  const onManual = () => {
    if (!manual.trim()) {
      Taro.showToast({ icon: 'none', title: '请粘贴二维码内容' })
      return
    }
    openTicket(manual.trim())
  }

  const onPhone = () => Taro.navigateTo({ url: '/pages/login/login' })
  const onHome = () => Taro.switchTab({ url: '/pages/index/index' })

  return (
    <View className="container">
      <View className="brand-banner">
        <View className="hero-title">{CONFIG.appName}</View>
        <View className="hero-sub">请选择登录方式，开启扫码上机与会员服务</View>
        {masked && <View className="status-pill">已登录：{masked}</View>}
      </View>

      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">扫码登录</View></View>
        <Text className="muted lh-18">扫描客户端屏幕上的上机码、员工码或手机端码，自动识别门店并进入确认页。</Text>
        <View className="btn-primary mt-20" onClick={onScan}>{busy ? '打开扫码中…' : '扫一扫登录'}</View>
        {isH5 && (
          <View className="mt-20">
            <Input
              className="input"
              value={manual}
              placeholder="或粘贴二维码内容/链接"
              onInput={(e) => setManual(e.detail.value)}
            />
            <View className="btn-ghost" onClick={onManual}>解析二维码</View>
          </View>
        )}
      </View>

      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">手机号验证码登录</View></View>
        <Text className="muted lh-18">输入手机号获取短信验证码，绑定门店会员后查余额、在线续费，也可代替扫码完成确认。</Text>
        <View className="btn-ghost mt-20" onClick={onPhone}>手机号 / 验证码登录</View>
      </View>

      <View className="card tip-card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">界面说明</View></View>
        <Text className="muted lh-18 pre">{'1. 已在上机机位屏幕前：选「扫码登录」，扫屏幕二维码后按提示确认。\n2. 首次使用或需要查余额/续费：选「手机号验证码登录」。\n3. 门店机位控制需店长或收银员授权，登录后可在首页进入。'}</Text>
      </View>

      {masked && <View className="card"><View className="btn-ghost" onClick={onHome}>已登录，返回首页</View></View>}
    </View>
  )
}
