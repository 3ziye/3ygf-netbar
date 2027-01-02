import { PropsWithChildren } from 'react'
import Taro, { useLaunch } from '@tarojs/taro'
import './app.css'
import { loadSession, setStoreId } from './store'
import { isNative } from './platform'
import { parseQrPayload } from './utils/qr'

function openScanPayload(raw: string) {
  const p = parseQrPayload(raw)
  if (!p.ticket) return
  if (p.store) setStoreId(p.store)
  Taro.navigateTo({
    url: '/pages/scan/scan?scene=' + encodeURIComponent(p.scene) +
      '&ticket=' + encodeURIComponent(p.ticket) +
      '&store=' + encodeURIComponent(p.store),
  }).catch(() => {})
}

function App({ children }: PropsWithChildren) {
  useLaunch(() => {
    loadSession()
    // Capacitor 壳：netbar://auth?... 深链直达扫码确认页。
    if (isNative) {
      import('@capacitor/app').then(({ App }) => {
        App.addListener('appUrlOpen', ({ url }: { url: string }) => {
          openScanPayload(url)
        })
        // 冷启动深链：listener 注册前收到的首个 URL 需要主动读取一次。
        App.getLaunchUrl().then((res) => {
          if (res?.url) openScanPayload(res.url)
        }).catch(() => {})
      }).catch(() => {})
    }
  })
  return children
}

export default App
