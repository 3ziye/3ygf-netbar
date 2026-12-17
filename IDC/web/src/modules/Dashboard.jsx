import { useEffect, useState } from 'react'
import { getConfig, listConfigs, listResources, getHealth, listThemes, activateTheme } from '../api.js'
import { DEFAULT_LAYOUT, THEME_PRESETS } from '../presets.js'
import ThemePreview from '../ThemePreview.jsx'

export default function Dashboard({ go }) {
  const [layout, setLayout] = useState(() => JSON.parse(JSON.stringify(DEFAULT_LAYOUT)))
  const [curTheme, setCurTheme] = useState(null)
  const [configs, setConfigs] = useState({})
  const [gameCount, setGameCount] = useState(0)
  const [health, setHealth] = useState(null)
  const [adCount, setAdCount] = useState(0)
  const [themes, setThemes] = useState([])
  const [msg, setMsg] = useState('')

  function loadData() {
    getConfig('layout').then((v) => { if (v) setLayout({ ...JSON.parse(JSON.stringify(DEFAULT_LAYOUT)), ...v }) }).catch(() => {})
    listConfigs().then((d) => setConfigs(d.configs || {})).catch(() => {})
    listResources().then((list) => setGameCount(list.filter((r) => r.kind === 'game' || r.kind === 'app').length)).catch(() => {})
    getHealth().then(setHealth).catch(() => setHealth(null))
    listThemes().then(setThemes).catch(() => {})
  }

  useEffect(() => { loadData() }, [])

  useEffect(() => { setAdCount((layout.ads || []).length) }, [layout])

  function previewTheme(t) {
    if (!t) return
    setCurTheme(t)
    const theme = t.theme || t.config?.theme
    if (theme) setLayout((l) => ({ ...l, theme: { ...l.theme, ...theme } }))
  }

  function restoreTheme() {
    setCurTheme(null)
    getConfig('layout').then((v) => setLayout({ ...JSON.parse(JSON.stringify(DEFAULT_LAYOUT)), ...(v || {}) })).catch(() => {})
  }

  async function activate(t) {
    if (!t.config) {
      setMsg(`「${t.name}」没有内嵌主题 JSON，请在「界面主题」载入后重新保存。`)
      return
    }
    try {
      const res = await activateTheme(t.id)
      setMsg(res?.applied ? `「${t.name}」已设为显示主题并下发。` : `「${t.name}」已标记显示。`)
      restoreTheme()
      loadData()
    } catch (e) { setMsg(e.message) }
  }

  const savedThemes = themes.filter((t) => t.config?.theme)
  const gallery = savedThemes.length > 0
    ? savedThemes.map((t) => ({ id: t.id, name: t.name, desc: t.description || `v${t.version}`, theme: t.config.theme, raw: t, active: t.active }))
    : THEME_PRESETS.map((p) => ({ ...p, raw: null, active: false }))

  const cards = [
    { id: 'theme', label: '界面主题', desc: `${themes.length} 套已保存主题`, configured: themes.length > 0, color: '#4a90d9' },
    { id: 'oem', label: 'OEM配置', desc: '软件名/语言/皮肤', configured: !!configs.oem, color: '#7c3aed' },
    { id: 'marketing', label: '网吧营销', desc: `${adCount} 个广告位`, configured: adCount > 0, color: '#ea580c' },
    { id: 'games', label: '游戏资源', desc: `${gameCount} 个游戏/软件`, configured: gameCount > 0, color: '#059669' },
    { id: 'menu', label: '菜单列表', desc: '一级菜单/详情/启动参数', configured: (layout.sidebar || []).length > 0, color: '#db2777' },
    { id: 'patch', label: '补丁管理', desc: 'zip 补丁/预约生效', configured: false, color: '#0d9488' },
    { id: 'servers', label: '3zy-server', desc: '编号/在线/客户机列表', configured: false, color: '#b45309' },
    { id: 'updates', label: 'layer3', desc: '服务端游戏资源更新情况', configured: false, color: '#4338ca' },
    { id: 'system', label: '系统与工具', desc: '语言包/清单/服务状态', configured: true, color: '#64748b' },
  ]

  return (
    <div className="module">
      <div className="overview-banner">
        <div>
          <h2>IDC 配置总览</h2>
          <p className="hint">
            {health ? `后端在线 · 存储 ${health.store || 'unknown'}` : '后端离线'} ·
            当前主题：{curTheme ? curTheme.name : (themes.find((t) => t.active)?.name || (configs.layout ? '云端配置' : '内置默认'))}
          </p>
        </div>
        <button onClick={loadData}>刷新数据</button>
      </div>

      <section className="panel">
        <div className="row"><h2>客户端界面预览</h2><span className="hint">按当前配置等比例渲染，“所见即所得”</span></div>
        <div className="preview-frame big"><ThemePreview layout={layout} scale={0.82} /></div>
      </section>

      <section className="panel">
        <div className="row">
          <h2>{savedThemes.length > 0 ? '已保存的主题' : '内置主题方案'}</h2>
          <span className="hint">{savedThemes.length > 0 ? '点击查看效果，点“设为显示”下发' : '先在「界面主题」保存一套，之后在这里统一管理'}</span>
        </div>
        <div className="theme-gallery">
          {gallery.map((p) => (
            <div className={'theme-card' + (curTheme?.id === p.id || p.active ? ' active' : '')} key={p.id} onClick={() => previewTheme(p)}>
              <div className="theme-card-preview"><ThemePreview layout={{ ...layout, theme: p.theme }} scale={0.24} compact /></div>
              <div className="theme-card-name">{p.name}{p.active && <span className="badge-active">显示中</span>}</div>
              <div className="theme-card-desc">{p.desc}</div>
              {p.raw && (
                <button className="theme-card-act" onClick={(e) => { e.stopPropagation(); activate(p.raw) }} disabled={p.active}>设为显示主题</button>
              )}
            </div>
          ))}
        </div>
        {curTheme && (
          <div className="row" style={{ marginTop: 12 }}>
            <button onClick={() => go('theme')}>在「界面主题」中编辑「{curTheme.name}」</button>
            <button onClick={restoreTheme}>恢复为当前配置</button>
          </div>
        )}
        {msg && <p className="hint">{msg}</p>}
      </section>

      <section className="panel">
        <h2>配置区域</h2>
        <div className="overview-cards">
          {cards.map((c) => (
            <div className="overview-card" key={c.id} onClick={() => go(c.id)}>
              <div className="overview-card-icon" style={{ background: c.color }}>{c.label.slice(0, 1)}</div>
              <div className="overview-card-body">
                <div className="overview-card-title">{c.label} <span className={'status-dot ' + (c.configured ? 'on' : 'off')} /></div>
                <div className="overview-card-desc">{c.desc}</div>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}
