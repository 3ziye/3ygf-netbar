import { View, Text } from '@tarojs/components'
import Taro from '@tarojs/taro'

export default function GuestPage() {
  const onLogin = () => Taro.navigateTo({ url: '/pages/login/login' })
  return (
    <View className="container">
      <View className="card">
        <View className="title">欢迎光临</View>
        <View className="sub mt-12">你是游客，登录后可使用完整服务</View>
        <View className="btn-primary mt-36" onClick={onLogin}>登录 / 绑定手机号</View>
      </View>
      <View className="card">
        <Text className="muted lh-18">游客可查看门店公开信息与上网须知，登录后可扫码上机、查余额、充值、续费、点单。</Text>
      </View>
    </View>
  )
}
