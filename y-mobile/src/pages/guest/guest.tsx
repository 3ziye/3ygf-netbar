import { View, Text } from '@tarojs/components'
import Taro from '@tarojs/taro'

export default function GuestPage() {
  const onLogin = () => Taro.navigateTo({ url: '/pages/login-select/login-select' })
  return (
    <View className="container">
      <View className="brand-banner">
        <View className="hero-title">欢迎光临</View>
        <View className="hero-sub">你是游客，登录后可使用完整服务</View>
      </View>
      <View className="card">
        <View className="btn-primary" onClick={onLogin}>登录 / 绑定手机号</View>
      </View>
      <View className="card tip-card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">使用说明</View></View>
        <Text className="muted lh-18">游客可查看门店公开信息与上网须知，登录后可扫码上机、查余额、充值、续费、点单。</Text>
      </View>
    </View>
  )
}
