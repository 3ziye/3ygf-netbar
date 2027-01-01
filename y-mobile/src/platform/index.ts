import Taro from '@tarojs/taro'
import { Capacitor } from '@capacitor/core'

const ENV = (process.env.TARO_ENV as string) || 'weapp'

export const isH5 = ENV === 'h5'
export const isWeapp = ENV === 'weapp'
// Capacitor Android/iOS 壳内跑的是 H5 构建；用 isNativePlatform 区分浏览器与原生壳。
export const isNative = typeof Capacitor?.isNativePlatform === 'function' && Capacitor.isNativePlatform()

// 扫码适配：
// - 微信小程序：Taro.scanCode（wx.scanCode）
// - Capacitor 原生壳：@capacitor-mlkit/barcode-scanning（相机渲染在 WebView 之后，
//   用 body.barcode-scanner-active 隐藏页面内容，取消按钮保持在最上层）
// - 浏览器 H5：BarcodeDetector + getUserMedia；不支持时提示粘贴二维码内容
export async function scanCode(): Promise<string> {
  if (isNative) {
    return scanNative()
  }
  if (!isH5) {
    const res = await Taro.scanCode({ onlyFromCamera: false })
    return res.result
  }
  return scanH5()
}

type NativeBarcode = { rawValue?: string }
type NativeEvent = { barcodes?: NativeBarcode[] }

async function scanNative(): Promise<string> {
  const mod: any = await import('@capacitor-mlkit/barcode-scanning')
  const BarcodeScanner = mod.BarcodeScanner
  const BarcodeFormat = mod.BarcodeFormat
  const perm = await BarcodeScanner.checkPermissions()
  if (perm?.camera !== 'granted' && perm?.camera !== 'limited') {
    const req = await BarcodeScanner.requestPermissions()
    if (req?.camera !== 'granted' && req?.camera !== 'limited') {
      throw new Error('未授权相机，无法扫码')
    }
  }
  return new Promise<string>((resolve, reject) => {
    let done = false
    let listener: { remove: () => Promise<void> } | null = null
    let cancelBtn: HTMLButtonElement | null = null

    const finish = async (value?: string, err?: Error) => {
      if (done) return
      done = true
      try {
        if (listener) await listener.remove()
        await BarcodeScanner.stopScan()
      } catch (e) {
        /* ignore */
      }
      document.body.classList.remove('barcode-scanner-active')
      if (cancelBtn) cancelBtn.remove()
      if (value) resolve(value)
      else reject(err || Object.assign(new Error('已取消扫码'), { cancelled: true }))
    }

    // 取消按钮：页面内容隐藏后仍需可点。
    cancelBtn = document.createElement('button')
    cancelBtn.textContent = '取消扫码'
    cancelBtn.className = 'barcode-cancel'
    cancelBtn.onclick = () => finish(undefined)
    document.body.appendChild(cancelBtn)
    document.body.classList.add('barcode-scanner-active')

    BarcodeScanner.addListener('barcodeScanned', async (event: NativeEvent) => {
      const raw = event?.barcodes?.[0]?.rawValue
      if (raw) finish(String(raw))
    }).then((l: any) => {
      listener = l
    })

    BarcodeScanner.startScan({ formats: [BarcodeFormat?.QrCode ?? 'QR_CODE'] }).catch((e: any) => {
      finish(undefined, new Error('无法启动扫码：' + (e?.message || '请检查相机权限')))
    })
  })
}

// ===== 本机号码一键登录（运营商网关取号） =====
// 原生壳内可安装运营商/聚合认证的 Capacitor 插件（注册名 OneTapLogin，方法 getToken）；
// 未安装或非原生环境时返回 false，登录页降级短信 OTP / 微信 getPhoneNumber。
// 拿到的 access_token 经 IDC POST /api/mobile/onetap/login 换手机号签发令牌。

type OneTapPlugin = { getToken: () => Promise<{ token: string }> }

async function oneTapPlugin(): Promise<OneTapPlugin | null> {
  if (!isNative) return null
  try {
    const { registerPlugin } = await import('@capacitor/core')
    const mod: any = registerPlugin('OneTapLogin')
    if (mod && typeof mod.getToken === 'function') return mod as OneTapPlugin
  } catch (e) {
    /* plugin not installed */
  }
  return null
}

export async function oneTapAvailable(): Promise<boolean> {
  return (await oneTapPlugin()) !== null
}

// oneTapToken 返回运营商取号 access_token；失败抛错（调用方降级）。
export async function oneTapToken(): Promise<string> {
  const plugin = await oneTapPlugin()
  if (!plugin) throw new Error('当前环境不支持一键登录')
  const res = await plugin.getToken()
  if (!res?.token) throw new Error('取号失败，请使用短信验证码登录')
  return String(res.token)
}

function scanH5(): Promise<string> {
  return new Promise((resolve, reject) => {
    const w = (typeof window !== 'undefined' ? window : null) as any
    const nav = (typeof navigator !== 'undefined' ? navigator : null) as any
    const BarcodeDetector = w && w.BarcodeDetector
    if (!nav || !nav.mediaDevices || !nav.mediaDevices.getUserMedia || !BarcodeDetector) {
      reject(new Error('当前浏览器不支持摄像头扫码，请粘贴二维码内容'))
      return
    }

    let stream: any = null
    let raf = 0
    let closed = false

    const overlay = document.createElement('div')
    overlay.style.cssText = 'position:fixed;inset:0;background:#000;z-index:9999;display:flex;flex-direction:column;align-items:center;justify-content:center'
    const video = document.createElement('video')
    video.setAttribute('playsinline', 'true')
    video.style.cssText = 'width:100%;max-height:70vh;object-fit:contain'
    const tip = document.createElement('div')
    tip.textContent = '对准二维码…'
    tip.style.cssText = 'color:#fff;font-size:14px;padding:12px;text-align:center'
    const cancel = document.createElement('button')
    cancel.textContent = '取消'
    cancel.style.cssText = 'padding:10px 28px;margin-top:8px;border:0;border-radius:8px;background:#1a73e8;color:#fff;font-size:15px'
    overlay.appendChild(video)
    overlay.appendChild(tip)
    overlay.appendChild(cancel)
    document.body.appendChild(overlay)

    const cleanup = () => {
      if (closed) return
      closed = true
      cancelAnimationFrame(raf)
      if (stream) stream.getTracks().forEach((t: any) => t.stop())
      overlay.remove()
    }
    const finish = (value: string | null, err?: Error) => {
      cleanup()
      if (value) resolve(value)
      else reject(err || new Error('已取消扫码'))
    }
    cancel.onclick = () => finish(null, Object.assign(new Error('已取消扫码'), { cancelled: true }))

    nav.mediaDevices
      .getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false })
      .then((s: any) => {
        stream = s
        video.srcObject = s
        return video.play()
      })
      .then(() => {
        const detector = new BarcodeDetector({ formats: ['qr_code'] })
        const tick = async () => {
          if (closed) return
          try {
            if (video.readyState >= 2 && video.videoWidth > 0) {
              const codes = await detector.detect(video)
              if (codes && codes.length && codes[0].rawValue) {
                finish(String(codes[0].rawValue))
                return
              }
            }
          } catch (e) {
            /* ignore one frame */
          }
          raf = requestAnimationFrame(tick)
        }
        raf = requestAnimationFrame(tick)
      })
      .catch((err: any) => finish(null, new Error('无法打开摄像头：' + (err && err.message ? err.message : '请检查相机权限'))))
  })
}
