import { useEffect, useState } from 'react'
import { getConfig, setConfig, clone } from '../api.js'
import { DEFAULT_LAYOUT } from '../presets.js'
import ClientPreview from '../ClientPreview.jsx'

export default function MarketingEditor() {
  const [layout, setLayout] = useState(() => clone(DEFAULT_LAYOUT))
  const [loaded, setLoaded] = useState(false)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    getConfig('layout').then((v) => { if (v) setLayout({ ...clone(DEFAULT_LAYOUT), ...v }) })
      .catch((e) => setMessage('加载失败：' + e.message)).finally(() => setLoaded(true))
  }, [])

  const ads = layout.ads || []
  function setAd(i, field, v) { setLayout((c) => ({ ...c, ads: (c.ads || []).map((a, idx) => idx === i ? { ...a, [field]: v } : a) })) }
  function addAd() {
    setLayout((c) => ({ ...c, ads: [...(c.ads || []), {
      id: 'ad-' + Date.now().toString(36), title: '新广告', text: '广告文案', target: '', image: '',
      position: 'footer', enabled: true, start_at: '', end_at: '', sort_order: (c.ads || []).length + 1,
    }] }))
  }
  function removeAd(i) { setLayout((c) => ({ ...c, ads: (c.ads || []).filter((_, idx) => idx !== i) })) }
  function setFooter(field, v) { setLayout((c) => ({ ...c, footer: { ...(c.footer || {}), [field]: v } })) }

  async function save() {
    setBusy(true); setMessage('')
    try {
      const latest = await getConfig('layout') || {}
      const merged = { ...latest, ads: layout.ads || [], footer: layout.footer || {} }
      await setConfig('layout', merged)
      setMessage('营销广告已保存并下发。')
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  return (
    <div className="module two-col">
      <div className="module-main">
        <section className="panel">
          <div className="row"><h2>广告位列表</h2><button onClick={addAd}>+ 添加广告位</button></div>
          <p className="hint">位置 footer=底部横幅，banner=内容区横幅，popup=弹窗。弹窗位后续版本支持。</p>
          <div className="ad-list">
            {ads.map((a, i) => (
              <div className="ad-card" key={i}>
                <div className="grid">
                  <label>标题<input value={a.title || ''} onChange={(e) => setAd(i, 'title', e.target.value)} /></label>
                  <label>位置
                    <select value={a.position || 'footer'} onChange={(e) => setAd(i, 'position', e.target.value)}>
                      <option value="footer">底部横幅</option><option value="banner">内容区横幅</option><option value="popup">弹窗</option>
                    </select>
                  </label>
                  <label className="full">广告文案<input value={a.text || ''} onChange={(e) => setAd(i, 'text', e.target.value)} /></label>
                  <label>点击跳转（URL）<input value={a.target || ''} onChange={(e) => setAd(i, 'target', e.target.value)} /></label>
                  <label>图片资源 ID/URL（可选）<input value={a.image || ''} onChange={(e) => setAd(i, 'image', e.target.value)} /></label>
                  <label>开始时间（RFC3339，可选）<input value={a.start_at || ''} onChange={(e) => setAd(i, 'start_at', e.target.value)} placeholder="2026-01-01T00:00:00Z" /></label>
                  <label>结束时间（RFC3339，可选）<input value={a.end_at || ''} onChange={(e) => setAd(i, 'end_at', e.target.value)} placeholder="2026-12-31T00:00:00Z" /></label>
                  <label>排序<input type="number" value={a.sort_order || 0} onChange={(e) => setAd(i, 'sort_order', Number(e.target.value))} /></label>
                  <label className="check"><input type="checkbox" checked={!!a.enabled} onChange={(e) => setAd(i, 'enabled', e.target.checked)} /> 启用</label>
                </div>
                <button className="danger" onClick={() => removeAd(i)}>删除该广告位</button>
              </div>
            ))}
            {ads.length === 0 && <p className="hint">暂无广告位，点「添加广告位」创建。</p>}
          </div>
        </section>

        <section className="panel">
          <h2>底部广告（兼容字段）</h2>
          <p className="hint">无启用的广告位时客户端显示这段文案。多广告位优先于此处。</p>
          <div className="grid">
            <label className="check"><input type="checkbox" checked={!!layout.footer?.enabled} onChange={(e) => setFooter('enabled', e.target.checked)} /> 启用底部广告</label>
            <label>点击跳转<input value={layout.footer?.target || ''} onChange={(e) => setFooter('target', e.target.value)} /></label>
            <label className="full">广告文字<input value={layout.footer?.text || ''} onChange={(e) => setFooter('text', e.target.value)} /></label>
          </div>
        </section>

        <div className="row" style={{ marginTop: 16 }}>
          <button onClick={save} disabled={busy || !loaded}>{busy ? '保存中…' : '保存营销配置并下发'}</button>
          {message && <span className="hint">{message}</span>}
        </div>
      </div>

      <aside className="module-side">
        <div className="preview-sticky">
          <h3>广告预览</h3>
          <div className="preview-frame"><ClientPreview layout={layout} scale={0.52} compact /></div>
          <p className="hint">底部红标「广告」条即当前投放效果。</p>
        </div>
      </aside>
    </div>
  )
}
