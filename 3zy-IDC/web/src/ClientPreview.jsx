import { DEFAULT_LAYOUT } from './presets.js'

// The customer client renders with its own built-in palette; this preview only mirrors
// the text/entry configuration IDC delivers, so the colors here are fixed.
const PREVIEW_COLORS = {
  primary: '#4a90d9', accent: '#2fa84f', background: '#ffffff', surface: '#f5f9f6',
  header: '#d4f0dd', sidebar: '#eef7f1', text: '#1f2937', sub_text: '#6b7280',
  border: '#d1e7d8', hot: '#e53935',
}

// Miniature of the client's five-area layout, rendered proportionally with DOM/CSS.
// props: layout, games (menu entry array), scale (zoom), compact (omit search/ad details)
export default function ClientPreview({ layout, games = [], scale = 1, compact = false }) {
  const L = { ...DEFAULT_LAYOUT, ...(layout || {}) }
  const t = PREVIEW_COLORS
  const header = L.header || {}
  const sidebar = L.sidebar || []
  const search = L.search || {}
  const categories = L.categories || []
  const sorts = L.sorts || []
  const footer = L.footer || {}
  const ads = L.ads || []
  const activeAd = ads.find((a) => a.enabled && a.position !== 'popup') || null

  const cards = (games && games.length ? games : [
    { name: '英雄联盟', version: '1.0', category: '网吧游戏', hot: true },
    { name: '穿越火线', version: '2.0', category: '网吧游戏' },
    { name: '绝地求生', version: '1.5', category: '网吧游戏', hot: true },
    { name: '微信', version: '3.9', category: '常用软件' },
    { name: '英雄联盟', version: '1.0', category: '网吧游戏' },
    { name: 'QQ', version: '9.0', category: '常用软件' },
    { name: '办公软件', version: '1.0', category: '办公' },
    { name: '影音娱乐', version: '1.0', category: '影音' },
  ]).slice(0, compact ? 6 : 12)

  const cell = (g, i) => (
    <div className="tp-card" key={i} style={{ background: t.surface, borderColor: t.border }}>
      <div className="tp-card-icon" style={{ background: t.primary }}>{(g.name || '?').slice(0, 1)}</div>
      <div className="tp-card-name" style={{ color: t.text }}>{g.name}</div>
      <div className="tp-card-sub" style={{ color: t.sub_text }}>{g.version ? 'v' + g.version : (g.category || '')}</div>
      {g.hot && <span className="tp-hot" style={{ background: t.hot }}>热</span>}
    </div>
  )

  return (
    <div className="tp-root" style={{ transform: `scale(${scale})`, transformOrigin: 'top left', background: t.background, color: t.text }}>
      {/* Top bar */}
      <div className="tp-header" style={{ background: t.header, borderBottomColor: t.border }}>
        <span className="tp-logo" style={{ color: t.accent }}>{header.logo || '游戏菜单'}</span>
        <span className="tp-welcome" style={{ color: t.text }}>{header.welcome || '欢迎光临！请'} </span>
        <span className="tp-auth" style={{ color: t.primary }}>{header.login || '登录'}</span>
        <span className="tp-sep">|</span>
        <span className="tp-auth" style={{ color: t.primary }}>{header.register || '注册'}</span>
        <span className="tp-user" style={{ color: t.sub_text }}>{header.user_label || '欢迎回来'}，active　余额 ￥28.50 · 剩余 02:15</span>
      </div>

      <div className="tp-body">
        {/* Left menu */}
        <div className="tp-sidebar" style={{ background: t.sidebar, borderRightColor: t.border }}>
          {sidebar.map((s, i) => (
            <div className={'tp-side-item' + (i === 0 ? ' active' : '')} key={i}
              style={i === 0 ? { background: t.primary, color: '#fff' } : { color: t.text }}>
              <span className="tp-side-icon">{s.icon === 'fire' ? '🔥' : s.icon === 'globe' ? '🌐' : s.icon === 'tool' ? '🛠' : '🎮'}</span>
              {s.label}
            </div>
          ))}
        </div>

        {/* Content area */}
        <div className="tp-content">
          {!compact && (
            <div className="tp-search-row">
              <div className="tp-search" style={{ borderColor: t.border, background: t.surface, color: t.sub_text }}>
                🔍 {search.placeholder || '搜索游戏 / 软件'}
              </div>
              <div className="tp-search-btn" style={{ background: t.primary }}>{search.button || '搜 索'}</div>
              <div className="tp-keywords" style={{ color: t.sub_text }}>
                {(search.keywords || []).map((k, i) => <span key={i}>{k}</span>)}
              </div>
            </div>
          )}
          <div className="tp-tabs" style={{ borderBottomColor: t.border }}>
            {categories.map((c, i) => (
              <span className={'tp-tab' + (i === 0 ? ' active' : '')} key={i}
                style={i === 0 ? { color: t.primary, borderBottomColor: t.primary } : { color: t.sub_text }}>{c.label}</span>
            ))}
          </div>
          <div className="tp-sorts" style={{ color: t.sub_text }}>
            {sorts.map((s, i) => <span className={'tp-sort' + (i === 0 ? ' active' : '')} key={i} style={i === 0 ? { color: t.primary } : {}}>{s}</span>)}
          </div>
          <div className="tp-grid">{cards.map(cell)}</div>
        </div>
      </div>

      {/* Bottom ad */}
      {footer.enabled !== false && (activeAd || footer.text) && (
        <div className="tp-footer" style={{ background: t.header, borderTopColor: t.border }}>
          <span className="tp-ad-tag" style={{ background: t.hot }}>广告</span>
          <span style={{ color: t.text }}>{activeAd ? (activeAd.title ? activeAd.title + ' · ' : '') + activeAd.text : footer.text}</span>
        </div>
      )}
    </div>
  )
}
