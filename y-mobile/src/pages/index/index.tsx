import { useState } from 'react'
import { View, Text, Input } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import CONFIG from '../../config'
import { getSession, maskPhone, setStoreId } from '../../store'
import { isH5, scanCode } from '../../platform'
import { parseQrPayload } from '../../utils/qr'

export default function IndexPage() {
  const [logged, setLogged] = useState(false)
  const [masked, setMasked] = useState('')
  const [manual, setManual] = useState('')

  const refresh = () => {
    const s = getSession()
    setLogged(!!s.token)
    setMasked(maskPhone(s.phone))
  }
  useDidShow(refresh)

  const openScanResult = (raw: string) => {
    const p = parseQrPayload(raw)
    if (!p.ticket) {
      Taro.showToast({ icon: 'none', title: '无效二维码' })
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
    try {
      const raw = await scanCode()
      openScanResult(raw)
    } catch (err: any) {
      if (err && err.cancelled) return
      Taro.showToast({ icon: 'none', title: (err && err.message) || '扫码失败' })
    }
  }

  const onManual = () => {
    if (!manual.trim()) {
      Taro.showToast({ icon: 'none', title: '请输入二维码内容' })
      return
    }
    openScanResult(manual.trim())
  }

  const onLogin = () => Taro.navigateTo({ url: '/pages/login/login' })
  const onMember = () => Taro.switchTab({ url: '/pages/member/member' })
  const onStores = () => Taro.navigateTo({ url: '/pages/stores/stores' })

  return (
    <View className="container">
      <View className="card">
        <View className="title">{CONFIG.appName}</View>
        {logged
          ? <View className="sub mt-10">已登录：{masked}</View>
          : <View className="sub mt-10">游客模式 · 未登录</View>}

        <View className="btn-primary mt-36" onClick={onScan}>扫一扫</View>
        {isH5 && (
          <View className="mt-20">
            <Input
              className="input"
              value={manual}
              placeholder="粘贴二维码内容/链接"
              onInput={(e) => setManual(e.detail.value)}
            />
            <View className="btn-ghost" onClick={onManual}>解析二维码</View>
          </View>
        )}
        {logged
          ? <View className="btn-ghost mt-20" onClick={onMember}>我的会员</View>
          : <View className="btn-ghost mt-20" onClick={onLogin}>登录 / 绑定手机号</View>}
        {logged && <View className="btn-ghost mt-20" onClick={onStores}>门店 / 机位控制</View>}
      </View>

      <View className="card">
        <View className="title fs-30">使用说明</View>
        <Text className="muted mt-14 lh-18 pre">{'扫客户端屏幕上的二维码：\n· 上机码 → 确认后开台\n· 员工码 → 店长/收银员登录\n· 手机端码 → 进入本店会员页\n未登录时只能看到公开信息。'}</Text>
      </View>
    </View>
  )
}
