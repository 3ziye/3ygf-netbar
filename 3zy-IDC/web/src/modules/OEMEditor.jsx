import { useEffect, useState } from 'react'
import { getConfig, setConfig, clone } from '../api.js'
import { DEFAULT_OEM } from '../presets.js'

export default function OEMEditor() {
  const [cfg, setCfg] = useState(() => clone(DEFAULT_OEM))
  const [loaded, setLoaded] = useState(false)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    getConfig('oem').then((v) => { if (v) setCfg({ ...clone(DEFAULT_OEM), ...v }) })
      .catch((e) => setMessage('加载失败：' + e.message)).finally(() => setLoaded(true))
  }, [])

  function set(k, v) { setCfg((c) => ({ ...c, [k]: v })) }

  async function save() {
    setBusy(true); setMessage('')
    try {
      const latest = await getConfig('oem') || {}
      await setConfig('oem', { ...latest, ...cfg })
      setMessage('OEM 配置已保存并下发。')
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  return (
    <div className="module">
      <section className="panel">
        <h2>OEM 配置</h2>
        <p className="hint">品牌名称、默认语言/皮肤、启动画面文案，随 bootstrap 下发到客户端。</p>
        <div className="grid">
          <label>软件名称（app_name）<input value={cfg.app_name || ''} onChange={(e) => set('app_name', e.target.value)} /></label>
          <label>图标资源 ID（icon_file）<input value={cfg.icon_file || ''} onChange={(e) => set('icon_file', e.target.value)} placeholder="上传 skin/oem 资源后的 ID" /></label>
          <label>默认语言（default_lang）<input value={cfg.default_lang || ''} onChange={(e) => set('default_lang', e.target.value)} placeholder="zh-CN" /></label>
          <label>默认皮肤（default_skin）<input value={cfg.default_skin || ''} onChange={(e) => set('default_skin', e.target.value)} placeholder="neon" /></label>
          <label className="full">启动画面文案（splash_text）<input value={cfg.splash_text || ''} onChange={(e) => set('splash_text', e.target.value)} /></label>
          <label className="full">技术支持邮箱（support_email）<input value={cfg.support_email || ''} onChange={(e) => set('support_email', e.target.value)} /></label>
        </div>
        <div className="row" style={{ marginTop: 16 }}>
          <button onClick={save} disabled={busy || !loaded}>{busy ? '保存中…' : '保存 OEM 配置'}</button>
          {message && <span className="hint">{message}</span>}
        </div>
      </section>
    </div>
  )
}
