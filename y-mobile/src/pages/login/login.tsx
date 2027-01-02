import { useState, useEffect } from 'react'
import { View, Text, Button, Input } from '@tarojs/components'
import Taro from '@tarojs/taro'
import CONFIG from '../../config'
import { request, bindPhone, sendOtp, verifyOtp, oneTapLogin } from '../../request'
import { saveSession } from '../../store'
import { isH5, oneTapAvailable, oneTapToken } from '../../platform'

export default function LoginPage() {
  const [phone, setPhone] = useState('')
  const [code, setCode] = useState('')
  const [otpHint, setOtpHint] = useState('')
  const [error, setError] = useState('')
  const [logging, setLogging] = useState(false)
  const [onetap, setOnetap] = useState(false)

  const useOtp = isH5 || CONFIG.loginMode === 'otp'
  const demo = CONFIG.demo

  // 原生壳内安装了取号插件时显示「本机号码一键登录」。
  useEffect(() => {
    oneTapAvailable().then(setOnetap).catch(() => {})
  }, [])

  const finishLogin = (res: any) => {
    saveSession(res.token, res.user_id, res.phone)
    Taro.showToast({ title: '登录成功', icon: 'success' })
    setTimeout(() => {
      Taro.switchTab({ url: '/pages/index/index' }).catch(() => {})
    }, 600)
  }

  // 微信登录：wx.login 拿 code，换取临时身份（need_phone=true）
  const wxLogin = async () => {
    const loginRes: any = await Taro.login()
    if (!loginRes.code) throw new Error('wx.login 失败')
    const res = await request<any>('/api/mobile/wechat/login', {
      method: 'POST',
      auth: false,
      data: { code: loginRes.code },
    })
    saveSession(res.token, res.provisional_user_id || res.user_id || '')
    return res
  }

  // 真机：getPhoneNumber 授权
  const onGetPhone = async (e: any) => {
    if (logging) return
    setLogging(true)
    setError('')
    try {
      await wxLogin()
      if (e.detail.errMsg !== 'getPhoneNumber:ok') {
        throw new Error('未授权手机号')
      }
      const res = await bindPhone(e.detail.code, '')
      finishLogin(res)
    } catch (err: any) {
      setError((err && err.message) || '登录失败')
    } finally {
      setLogging(false)
    }
  }

  // 小程序演示模式：手机号直接登录
  const onDemoLogin = async () => {
    const p = phone.trim()
    if (!/^1\d{10}$/.test(p)) {
      setError('请输入 11 位手机号')
      return
    }
    setLogging(true)
    setError('')
    try {
      await wxLogin()
      const res = await bindPhone('', p)
      finishLogin(res)
    } catch (err: any) {
      setError((err && err.message) || '登录失败')
    } finally {
      setLogging(false)
    }
  }

  // H5/移动端：短信验证码登录（IDC demo 模式会直接返回 demo_code）
  const onSendOtp = async () => {
    const p = phone.trim()
    if (!/^1\d{10}$/.test(p)) {
      setError('请输入 11 位手机号')
      return
    }
    setError('')
    try {
      const res = await sendOtp(p)
      if (res.demo_code) {
        setCode(String(res.demo_code))
        setOtpHint('演示验证码：' + res.demo_code)
      } else {
        setOtpHint('验证码已发送，请查收短信')
      }
      Taro.showToast({ icon: 'none', title: '验证码已发送' })
    } catch (err: any) {
      setError((err && err.message) || '发送验证码失败')
    }
  }

  const onOtpLogin = async () => {
    const p = phone.trim()
    if (!/^1\d{10}$/.test(p)) {
      setError('请输入 11 位手机号')
      return
    }
    if (!code.trim()) {
      setError('请输入验证码')
      return
    }
    setLogging(true)
    setError('')
    try {
      const res = await verifyOtp(p, code.trim())
      finishLogin(res)
    } catch (err: any) {
      setError((err && err.message) || '登录失败')
    } finally {
      setLogging(false)
    }
  }

  // 本机号码一键登录（Android 原生壳 + 取号插件）：token 经 IDC 换手机号后签发令牌；
  // IDC 未配置取号服务（NETBAR_ONETAP_URL）或取号失败时自动降级短信 OTP。
  const onOneTapLogin = async () => {
    if (logging) return
    setLogging(true)
    setError('')
    try {
      const token = await oneTapToken()
      try {
        const res = await oneTapLogin(token)
        finishLogin(res)
      } catch (err: any) {
        if (String(err?.message || '').includes('503')) {
          setOtpHint('一键登录未开通，请使用短信验证码登录')
        }
        throw err
      }
    } catch (err: any) {
      setError((err && err.message) || '一键登录失败')
    } finally {
      setLogging(false)
    }
  }

  return (
    <View className="container">
      <View className="brand-banner">
        <View className="hero-title">登录三芽叶</View>
        <View className="hero-sub">授权手机号后即可扫码上机、查余额、充值、续费</View>
      </View>

      <View className="card">
        {useOtp ? (
          <View className="mt-20">
            {onetap && (
              <View className="btn-primary" onClick={onOneTapLogin}>{logging ? '登录中…' : '本机号码一键登录'}</View>
            )}
            <Input
              className={onetap ? 'input mt-20' : 'input mt-20'}
              type="number"
              maxlength={11}
              placeholder="请输入手机号"
              value={phone}
              onInput={(e) => setPhone(e.detail.value)}
            />
            <View className="btn-ghost" onClick={onSendOtp}>获取验证码</View>
            <Input
              className="input mt-20"
              type="number"
              maxlength={6}
              placeholder="请输入 6 位验证码"
              value={code}
              onInput={(e) => setCode(e.detail.value)}
            />
            <View className="btn-primary mt-20" onClick={onOtpLogin}>{logging ? '登录中…' : '登录'}</View>
            {otpHint && <View className="muted mt-12">{otpHint}</View>}
          </View>
        ) : !demo ? (
          <Button
            className="btn-primary mt-40"
            openType="getPhoneNumber"
            onGetPhoneNumber={onGetPhone}
          >
            微信一键登录
          </Button>
        ) : (
          <View>
            <View className="divider" />
            <View className="muted mb-20">演示模式：未配置微信 AppID，输入手机号即可登录</View>
            <Input
              className="input"
              type="number"
              maxlength={11}
              placeholder="请输入手机号"
              value={phone}
              onInput={(e) => setPhone(e.detail.value)}
            />
            <View className="btn-primary" onClick={onDemoLogin}>登录</View>
          </View>
        )}

        {error && <View className="muted mt-20 text-danger">{error}</View>}
      </View>

      <View className="card tip-card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">说明</View></View>
        <Text className="muted lh-18 pre">{'1. 手机号即你的账号，全店通用；本页为手机号登录，若要扫二维码请返回登录入口选「扫码登录」。\n2. 获取验证码后输入 6 位数字即可登录；演示环境验证码会自动填入。\n3. 首次使用会自动绑定门店会员（若门店允许），登录后可在会员页查余额与在线续费。'}</Text>
      </View>
    </View>
  )
}
