import { useCallback, useEffect, useState } from 'react'

// Kept in sync with the client's default layout in internal/ui/layout.go: the client uses these values when IDC has no config.
export const DEFAULT_LAYOUT = {
  theme: {
    primary: '#4a90d9',
    accent: '#2fa84f',
    background: '#ffffff',
    surface: '#f5f9f6',
    header: '#d4f0dd',
    sidebar: '#eef7f1',
    text: '#1f2937',
    sub_text: '#6b7280',
    border: '#d1e7d8',
    hot: '#e53935',
  },
  header: {
    logo: '游戏菜单',
    welcome: '欢迎来到云海！请',
    login: '登录',
    register: '注册',
    user_label: '欢迎回来',
  },
  sidebar: [
    { label: '热门游戏', category: '网吧游戏', icon: 'fire' },
    { label: '游戏排行', category: '网吧游戏', icon: 'game' },
    { label: '网络游戏', category: '网吧游戏', icon: 'globe' },
    { label: '人气热游', category: '网吧游戏', icon: 'fire' },
    { label: '网页游戏', category: '网吧游戏', icon: 'globe' },
    { label: '实用软件', category: '常用软件', icon: 'tool' },
    { label: '办公软件', category: '办公', icon: 'tool' },
    { label: '影音娱乐', category: '影音', icon: 'game' },
    { label: '其他工具', category: '工具', icon: 'tool' },
  ],
  search: {
    placeholder: '搜索游戏 / 软件',
    button: '搜 索',
    keywords: ['英雄联盟', '穿越火线', '微信'],
  },
  categories: [
    { label: '精选新游', category: '网吧游戏' },
    { label: '热门网游', category: '网吧游戏' },
    { label: '网吧最爱', category: '网吧游戏' },
    { label: '常用软件', category: '常用软件' },
    { label: '办公工具', category: '办公' },
  ],
  sorts: ['精品', '热门', '最新', '好评'],
  footer: {
    enabled: true,
    text: '4399巨制，经典传奇页游《七杀》',
    target: 'https://www.4399.com',
  },
}

const THEME_FIELDS = [
  ['primary', '主色（选中/按钮）'],
  ['accent', '强调色（Logo）'],
  ['background', '内容区底色'],
  ['surface', '卡片底色'],
  ['header', '顶部栏底色'],
  ['sidebar', '左侧菜单底色'],
  ['text', '主文字'],
  ['sub_text', '次要文字'],
  ['border', '分隔线'],
  ['hot', '热角标'],
]

async function api(path, options) {
  const res = await fetch(path, options)
  const text = await res.text()
  let data
  try { data = text ? JSON.parse(text) : {} } catch { data = { error: text } }
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`)
  return data
}

function clone(v) { return JSON.parse(JSON.stringify(v)) }

export default function LayoutEditor() {
  const [cfg, setCfg] = useState(() => clone(DEFAULT_LAYOUT))
  const [mode, setMode] = useState('form') // form | json
  const [jsonText, setJsonText] = useState('')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [loadedID, setLoadedID] = useState('')

  const load = useCallback(async () => {
    setMessage('')
    try {
      const data = await api('/api/resources?kind=layout')
      const list = data.resources || []
      if (list.length === 0) {
        setMessage('尚未配置界面布局，当前展示内置默认布局。可修改后点「保存布局」下发到客户端。')
        return
      }
      const res = list[list.length - 1]
      const raw = await fetch(`/api/files/${encodeURIComponent(res.id)}`)
      if (!raw.ok) throw new Error(`读取布局文件失败 HTTP ${raw.status}`)
      const parsed = await raw.json()
      setCfg(parsed)
      setLoadedID(res.id)
      setMessage(`已加载云端布局配置（${res.id}）`)
    } catch (err) {
      setMessage(`加载布局失败：${err.message}`)
    }
  }, [])

  useEffect(() => { load() }, [load])

  useEffect(() => {
    if (mode === 'json') setJsonText(JSON.stringify(cfg, null, 2))
  }, [mode, cfg])

  function setTheme(key, value) {
    setCfg((c) => ({ ...c, theme: { ...c.theme, [key]: value } }))
  }
  function setHeader(key, value) {
    setCfg((c) => ({ ...c, header: { ...c.header, [key]: value } }))
  }
  function setSearch(key, value) {
    setCfg((c) => ({ ...c, search: { ...c.search, [key]: value } }))
  }
  function setFooter(key, value) {
    setCfg((c) => ({ ...c, footer: { ...c.footer, [key]: value } }))
  }
  function setLinks(key, index, field, value) {
    setCfg((c) => ({ ...c, [key]: c[key].map((it, i) => i === index ? { ...it, [field]: value } : it) }))
  }
  function addLink(key) {
    const empty = key === 'categories' ? { label: '新分类', category: '' } : { label: '新菜单', category: '', icon: 'game' }
    setCfg((c) => ({ ...c, [key]: [...c[key], empty] }))
  }
  function removeLink(key, index) {
    setCfg((c) => ({ ...c, [key]: c[key].filter((_, i) => i !== index) }))
  }

  function applyJson() {
    try {
      const parsed = JSON.parse(jsonText)
      setCfg(parsed)
      setMessage('JSON 已应用，点「保存布局」下发。')
    } catch (err) {
      setMessage(`JSON 解析失败：${err.message}`)
    }
  }

  async function save() {
    setBusy(true)
    setMessage('')
    try {
      const body = new FormData()
      body.append('kind', 'layout')
      body.append('name', '客户端界面布局')
      body.append('version', '1')
      const blob = new Blob([JSON.stringify(cfg, null, 2)], { type: 'application/json' })
      body.append('file', blob, 'layout.json')
      const res = await api('/api/resources', { method: 'POST', body })
      setLoadedID(res.id)
      setMessage(`布局已保存（${res.id}）。portald 每 30 秒同步一次，或在portal调 POST /api/sync 立即生效。`)
    } catch (err) {
      setMessage(`保存失败：${err.message}`)
    } finally {
      setBusy(false)
    }
  }

  function reset() {
    setCfg(clone(DEFAULT_LAYOUT))
    setMessage('已恢复内置默认布局（尚未保存）。')
  }

  const categoryOptions = ['', '网吧游戏', '常用软件', '办公', '影音', '工具', '其他']

  return (
    <section className="panel">
      <div className="row">
        <h2>界面布局配置（客户端五大区域 + 整体配色）</h2>
        <button type="button" onClick={() => setMode(mode === 'form' ? 'json' : 'form')}>
          {mode === 'form' ? 'JSON 编辑' : '表单编辑'}
        </button>
        <button type="button" onClick={reset}>恢复默认</button>
        <button type="button" onClick={load}>重新加载</button>
      </div>

      {mode === 'json' ? (
        <div className="json-editor">
          <textarea value={jsonText} onChange={(e) => setJsonText(e.target.value)} spellCheck={false} />
          <div className="row" style={{ marginTop: 10 }}>
            <button type="button" onClick={applyJson}>应用 JSON</button>
            <span className="hint">可直接编辑完整配置；应用后再保存下发。</span>
          </div>
        </div>
      ) : (
        <div className="layout-form">
          <div className="group">
            <h3>① 整体配色（主题）</h3>
            <div className="theme-grid">
              {THEME_FIELDS.map(([key, label]) => (
                <label key={key} className="color-field">
                  <span>{label}</span>
                  <span className="color-input-wrap">
                    <input type="color" value={cfg.theme[key] || '#ffffff'} onChange={(e) => setTheme(key, e.target.value)} />
                    <code>{cfg.theme[key]}</code>
                  </span>
                </label>
              ))}
            </div>
          </div>

          <div className="group">
            <h3>② 顶部菜单与用户区</h3>
            <div className="grid">
              <label>Logo 标识<input value={cfg.header.logo} onChange={(e) => setHeader('logo', e.target.value)} /></label>
              <label>欢迎语<input value={cfg.header.welcome} onChange={(e) => setHeader('welcome', e.target.value)} /></label>
              <label>登录文案<input value={cfg.header.login} onChange={(e) => setHeader('login', e.target.value)} /></label>
              <label>注册文案<input value={cfg.header.register} onChange={(e) => setHeader('register', e.target.value)} /></label>
              <label className="full">已登录用户前缀<input value={cfg.header.user_label} onChange={(e) => setHeader('user_label', e.target.value)} /></label>
            </div>
          </div>

          <div className="group">
            <h3>③ 搜索与推荐关键字区</h3>
            <div className="grid">
              <label>搜索框提示<input value={cfg.search.placeholder} onChange={(e) => setSearch('placeholder', e.target.value)} /></label>
              <label>搜索按钮<input value={cfg.search.button} onChange={(e) => setSearch('button', e.target.value)} /></label>
              <label className="full">推荐关键字（逗号分隔）<input value={(cfg.search.keywords || []).join('，')} onChange={(e) => setSearch('keywords', e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean))} /></label>
            </div>
          </div>

          <div className="group">
            <h3>④ 左侧菜单区</h3>
            <LinkList items={cfg.sidebar} onChange={(i, f, v) => setLinks('sidebar', i, f, v)} onAdd={() => addLink('sidebar')} onRemove={(i) => removeLink('sidebar', i)} options={categoryOptions} withIcon />
          </div>

          <div className="group">
            <h3>⑤ 内容区顶部分类标签（旧版兼容）</h3>
            <p className="hint">若已在「菜单列表」配置菜单树（含二级菜单），此配置不再生效；仅在没有 menu_tree 时使用。</p>
            <LinkList items={cfg.categories} onChange={(i, f, v) => setLinks('categories', i, f, v)} onAdd={() => addLink('categories')} onRemove={(i) => removeLink('categories', i)} options={categoryOptions} />
          </div>

          <div className="group">
            <h3>⑥ 排序标签（旧版兼容，当前内容区不展示）</h3>
            <input className="wide" value={(cfg.sorts || []).join('，')} onChange={(e) => setCfg((c) => ({ ...c, sorts: e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean) }))} />
          </div>

          <div className="group">
            <h3>⑦ 底部广告区</h3>
            <div className="grid">
              <label>启用广告
                <select value={cfg.footer.enabled ? '1' : '0'} onChange={(e) => setFooter('enabled', e.target.value === '1')}>
                  <option value="1">启用</option>
                  <option value="0">关闭</option>
                </select>
              </label>
              <label>点击跳转（URL 或条目 ID）<input value={cfg.footer.target} onChange={(e) => setFooter('target', e.target.value)} /></label>
              <label className="full">广告文字<input value={cfg.footer.text} onChange={(e) => setFooter('text', e.target.value)} /></label>
            </div>
          </div>
        </div>
      )}

      <div className="row" style={{ marginTop: 16 }}>
        <button type="button" onClick={save} disabled={busy}>{busy ? '保存中…' : '保存布局并下发'}</button>
        {loadedID && <span className="hint">当前云端配置 ID：{loadedID}</span>}
      </div>
      {message && <div className="message">{message}</div>}
    </section>
  )
}

function LinkList({ items, onChange, onAdd, onRemove, options, withIcon }) {
  return (
    <div className="link-list">
      {(items || []).map((it, i) => (
        <div className="link-row" key={i}>
          <input value={it.label} placeholder="显示文字" onChange={(e) => onChange(i, 'label', e.target.value)} />
          <select value={it.category || ''} onChange={(e) => onChange(i, 'category', e.target.value)}>
            {options.map((o) => <option key={o} value={o}>{o || '（全部分类）'}</option>)}
          </select>
          {withIcon && (
            <select value={it.icon || 'game'} onChange={(e) => onChange(i, 'icon', e.target.value)}>
              <option value="game">游戏</option>
              <option value="globe">网页</option>
              <option value="tool">工具</option>
              <option value="fire">热门</option>
            </select>
          )}
          <button type="button" className="danger" onClick={() => onRemove(i)}>删除</button>
        </div>
      ))}
      <button type="button" onClick={onAdd}>+ 添加一项</button>
    </div>
  )
}
