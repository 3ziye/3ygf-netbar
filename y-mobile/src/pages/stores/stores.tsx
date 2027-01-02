import { useState } from 'react'
import { View, Text } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import { request } from '../../request'
import { getSession, setStoreId } from '../../store'

interface ServerItem {
  server_id: string
  name?: string
  online?: boolean
  version?: string
  machine_n?: number
}

export default function StoresPage() {
  const [stores, setStores] = useState<ServerItem[]>([])
  const [current, setCurrent] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const load = async () => {
    setCurrent(getSession().storeId)
    setLoading(true)
    setError('')
    try {
      const res = await request<{ servers: ServerItem[] }>('/api/servers', { method: 'GET', auth: true })
      setStores(res.servers || [])
    } catch (err: any) {
      setError((err && err.message) || '门店列表获取失败')
    } finally {
      setLoading(false)
    }
  }
  useDidShow(load)

  const onPick = (item: ServerItem) => {
    setStoreId(item.server_id)
    setCurrent(item.server_id)
    Taro.showToast({ title: '已选择门店', icon: 'success' })
    setTimeout(() => {
      Taro.navigateTo({ url: '/pages/store/store' }).catch(() => {})
    }, 400)
  }

  return (
    <View className="container">
      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title">选择门店</View></View>
        <View className="sub">当前门店：{current || '未选择'}</View>
        {loading && <View className="muted mt-16">加载中…</View>}
        {error && <View className="muted mt-16 text-danger">{error}</View>}
        {!loading && stores.length === 0 && !error && (
          <View className="muted mt-16">暂无门店，请联系店长绑定门店到 IDC。</View>
        )}
      </View>

      {stores.map((item) => (
        <View key={item.server_id} className="card" onClick={() => onPick(item)}>
          <View className="row">
            <View>
              <View className="title fs-30">{item.name || item.server_id}</View>
              <View className="muted mt-10">{item.server_id}{item.version ? ' · v' + item.version : ''}</View>
            </View>
            <Text className={item.online ? '' : 'muted'}>{item.online ? '在线' : '离线'}</Text>
          </View>
        </View>
      ))}
    </View>
  )
}
