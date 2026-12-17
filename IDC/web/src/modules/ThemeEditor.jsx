import { useEffect, useState } from 'react'
import { getConfig, setConfig, clone, listThemes, saveTheme, activateTheme, deleteTheme } from '../api.js'
import { DEFAULT_LAYOUT, THEME_PRESETS } from '../presets.js'
import ThemePreview from '../ThemePreview.jsx'

const THEME_FIELDS = [
  ['primary', '主色（选中/按钮）'], ['accent', '强调色（Logo）'], ['background', '内容区底色'],
  ['surface', '卡片底色'], ['header', '顶部栏底色'], ['sidebar', '左侧菜单底色'],
  ['text', '主文字'], ['sub_text', '次要文字'], ['border', '分隔线'], ['hot', '热角标'],
]

export default function ThemeEditor() {
  const [cfg, setCfg] = useState(() => clone(DEFAULT_LAYOUT))
  const [loaded, setLoaded] = useState(false)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [themes, setThemes] = useState([])
  const [newName, setNewName] = useState('')
  const [newCode, setNewCode] = useState('')
  const [newDesc, setNewDesc] = useState('')

  const loadThemes = () => listThemes().then(setThemes).catch(() => {})

  useEffect(() => {
    getConfig('layout').then((v) => { if (v) setCfg({ ...clone(DEFAULT_LAYOUT), ...v }) })
      .catch((e) => setMessage('加载失败：' + e.message)).finally(() => setLoaded(true))
    loadThemes()
  }, [])

  function setTheme(k, v) { setCfg((c) => ({ ...c, theme: { ...c.theme, [k]: v } })) }
  function setHeader(k, v) { setCfg((c) => ({ ...c, header: { ...c.header, [k]: v } })) }
  function setSearch(k, v) { setCfg((c) => ({ ...c, search: { ...c.search, [k]: v } })) }
  function setList(k, i, field, v) { setCfg((c) => ({ ...c, [k]: c[k].map((it, idx) => idx === i ? { ...it, [field]: v } : it) })) }
  function addList(k, item) { setCfg((c) => ({ ...c, [k]: [...(c[k] || []), item] })) }
  function removeList(k, i) { setCfg((c) => ({ ...c, [k]: c[k].filter((_, idx) => idx !== i) })) }

  function applyPreset(p) {
    setCfg((c) => ({ ...c, theme: { ...c.theme, ...p.theme } }))
    setMessage(`已套用主题「${p.name}」，点保存后下发客户端。`)
  }

  // Save the current config as a theme (the backend zips it automatically) and make it the active theme.
  async function saveAsTheme() {
    const name = newName.trim()
    if (!name) { setMessage('请先填写主题名称'); return }
    setBusy(true); setMessage('')
    try {
      await saveTheme({ code: newCode, name, description: newDesc, version: '1', active: '1', config: JSON.stringify(cfg) })
      setNewName(''); setNewCode(''); setNewDesc('')
      await loadThemes()
      setMessage(`主题「${name}」已保存为 zip 资源并设为显示主题。`)
    } catch (e) { setMessage('保存主题失败：' + e.message) } finally { setBusy(false) }
  }

  // Load a saved theme into the editor (local preview only; not delivered immediately).
  function loadTheme(t) {
    if (!t.config) { setMessage('该主题没有内嵌配置 JSON，无法加载到编辑器'); return }
    setCfg({ ...clone(DEFAULT_LAYOUT), ...t.config })
    setMessage(`已载入「${t.name}」，点“保存界面主题并下发”后生效。`)
  }

  // Activate a saved theme directly: the backend writes config:layout, which takes effect on the client's next sync.
  async function applySavedTheme(t) {
    setBusy(true); setMessage('')
    try {
      const res = await activateTheme(t.id)
      await loadThemes()
      if (res?.theme?.config) setCfg({ ...clone(DEFAULT_LAYOUT), ...res.theme.config })
      setMessage(`「${t.name}」已设为显示主题并下发客户端。`)
    } catch (e) { setMessage('应用主题失败：' + e.message) } finally { setBusy(false) }
  }

  async function removeTheme(t) {
    if (!window.confirm(`确认删除主题「${t.name}」？`)) return
    try { await deleteTheme(t.id); await loadThemes() } catch (e) { setMessage(e.message) }
  }

  async function save() {
    setBusy(true); setMessage('')
    try {
      // Merge the latest config to avoid overwriting fields just saved by other modules (marketing/menu).
      const latest = await getConfig('layout') || {}
      const merged = { ...latest, ...cfg }
      await setConfig('layout', merged)
      setMessage('界面主题已保存，portald 每 30 秒同步（或调 POST /api/sync 立即生效）。')
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  const catOptions = ['', '网吧游戏', '常用软件', '影视', '办公', '影音', '工具', '其他']

  return (
    <div className="module two-col">
      <div className="module-main">
        <section className="panel">
          <div className="row"><h2>主题预设</h2><span className="hint">点击套用配色，实时预览</span></div>
          <div className="preset-row">
            {THEME_PRESETS.map((p) => (
              <button key={p.id} className="preset-chip" onClick={() => applyPreset(p)} title={p.desc}>
                <span className="preset-dot" style={{ background: p.theme.primary }} />
                <span className="preset-dot" style={{ background: p.theme.header }} />
                <span className="preset-dot" style={{ background: p.theme.accent }} />
                {p.name}
              </button>
            ))}
          </div>
        </section>

        <section className="panel">
          <div className="row"><h2>主题库（保存为 zip 包）</h2><span className="hint">已保存 {themes.length} 套 · 只有一套是显示主题</span></div>
          <div className="grid">
            <label>资源编号（留空自动生成）<input value={newCode} onChange={(e) => setNewCode(e.target.value)} placeholder="如 THEME-SUMMER1" /></label>
            <label>新主题名称<input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="如：夏日清爽版" /></label>
            <label>资源说明<input value={newDesc} onChange={(e) => setNewDesc(e.target.value)} placeholder="这套主题的特点" /></label>
          </div>
          <div className="row" style={{ marginTop: 8 }}>
            <button onClick={saveAsTheme} disabled={busy}>保存当前配置为新主题并设为显示</button>
          </div>
          <div className="theme-lib">
            {themes.map((t) => (
              <div className={'theme-lib-item' + (t.active ? ' active' : '')} key={t.id}>
                <span className="theme-swatches">
                  <i style={{ background: t.config?.theme?.primary || '#4a90d9' }} />
                  <i style={{ background: t.config?.theme?.header || '#d4f0dd' }} />
                  <i style={{ background: t.config?.theme?.accent || '#2fa84f' }} />
                </span>
                <div className="theme-lib-body">
                  <div className="theme-lib-name">{t.name} {t.active && <span className="badge-active">显示中</span>}</div>
                  <div className="hint">{t.code ? `${t.code} · ` : ''}{t.description || t.id} · v{t.version}</div>
                </div>
                <button onClick={() => loadTheme(t)}>载入</button>
                <button onClick={() => applySavedTheme(t)} disabled={busy || t.active}>设为显示</button>
                <button className="danger" onClick={() => removeTheme(t)}>删</button>
              </div>
            ))}
            {themes.length === 0 && <p className="hint">还没有保存的主题，填写名称后点上方按钮保存当前配置。</p>}
          </div>
        </section>

        <section className="panel">
          <h2>① 整体配色（10 色）</h2>
          <div className="theme-grid">
            {THEME_FIELDS.map(([k, label]) => (
              <label key={k} className="color-field">
                <span>{label}</span>
                <span className="color-input-wrap">
                  <input type="color" value={cfg.theme[k] || '#ffffff'} onChange={(e) => setTheme(k, e.target.value)} />
                  <code>{cfg.theme[k]}</code>
                </span>
              </label>
            ))}
          </div>
        </section>

        <section className="panel">
          <h2>② 顶部菜单与用户区</h2>
          <div className="grid">
            <label>Logo 标识<input value={cfg.header.logo || ''} onChange={(e) => setHeader('logo', e.target.value)} /></label>
            <label>欢迎语<input value={cfg.header.welcome || ''} onChange={(e) => setHeader('welcome', e.target.value)} /></label>
            <label>登录文案<input value={cfg.header.login || ''} onChange={(e) => setHeader('login', e.target.value)} /></label>
            <label>注册文案<input value={cfg.header.register || ''} onChange={(e) => setHeader('register', e.target.value)} /></label>
            <label className="full">已登录用户前缀<input value={cfg.header.user_label || ''} onChange={(e) => setHeader('user_label', e.target.value)} /></label>
          </div>
        </section>

        <section className="panel">
          <h2>③ 搜索与推荐关键字区</h2>
          <div className="grid">
            <label>搜索框提示<input value={cfg.search.placeholder || ''} onChange={(e) => setSearch('placeholder', e.target.value)} /></label>
            <label>搜索按钮<input value={cfg.search.button || ''} onChange={(e) => setSearch('button', e.target.value)} /></label>
            <label className="full">推荐关键字（逗号分隔）<input value={(cfg.search.keywords || []).join('，')} onChange={(e) => setSearch('keywords', e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean))} /></label>
          </div>
        </section>

        <section className="panel">
          <div className="row"><h2>④ 左侧一级菜单（旧版兼容）</h2><button onClick={() => addList('sidebar', { label: '新菜单', category: '', icon: 'game' })}>+ 添加</button></div>
          <p className="hint">推荐在「菜单列表」配置菜单树（支持二级菜单 / 网页三种形态）；此处仅在没有 menu_tree 时生效。</p>
          <LinkList items={cfg.sidebar} options={catOptions} withIcon onChange={(i, f, v) => setList('sidebar', i, f, v)} onRemove={(i) => removeList('sidebar', i)} />
        </section>

        <section className="panel">
          <div className="row"><h2>⑤ 内容分类标签（旧版兼容）</h2><button onClick={() => addList('categories', { label: '新分类', category: '' })}>+ 添加</button></div>
          <p className="hint">若已在「菜单列表」配置菜单树（含二级菜单），此配置不再生效；仅在没有 menu_tree 时使用。</p>
          <LinkList items={cfg.categories} options={catOptions} onChange={(i, f, v) => setList('categories', i, f, v)} onRemove={(i) => removeList('categories', i)} />
        </section>

        <section className="panel">
          <h2>⑥ 排序标签（旧版兼容，当前内容区不展示）</h2>
          <input className="wide" value={(cfg.sorts || []).join('，')} onChange={(e) => setCfg((c) => ({ ...c, sorts: e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean) }))} />
        </section>

        <div className="row" style={{ marginTop: 16 }}>
          <button onClick={save} disabled={busy || !loaded}>{busy ? '保存中…' : '保存界面主题并下发'}</button>
          {message && <span className="hint">{message}</span>}
        </div>
      </div>

      <aside className="module-side">
        <div className="preview-sticky">
          <h3>实时预览</h3>
          <div className="preview-frame"><ThemePreview layout={cfg} scale={0.52} /></div>
          <p className="hint">缩略渲染客户端五大区域，配色/文案改动即时反映。</p>
        </div>
      </aside>
    </div>
  )
}

function LinkList({ items, onChange, onAdd, onRemove, options, withIcon }) {
  return (
    <div className="link-list">
      {(items || []).map((it, i) => (
        <div className="link-row" key={i}>
          <input value={it.label || ''} placeholder="显示文字" onChange={(e) => onChange(i, 'label', e.target.value)} />
          <select value={it.category || ''} onChange={(e) => onChange(i, 'category', e.target.value)}>
            {options.map((o) => <option key={o} value={o}>{o || '（全部分类）'}</option>)}
          </select>
          {withIcon && (
            <select value={it.icon || 'game'} onChange={(e) => onChange(i, 'icon', e.target.value)}>
              <option value="game">游戏</option><option value="globe">网页</option>
              <option value="tool">工具</option><option value="fire">热门</option>
            </select>
          )}
          <button className="danger" onClick={() => onRemove(i)}>删</button>
        </div>
      ))}
    </div>
  )
}
