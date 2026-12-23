import { Fragment, useCallback, useEffect, useState } from 'react'
import { getHealth, getToken, setToken, logout } from './api.js'
import { MODULES } from './presets.js'
import Login from './Login.jsx'
import Dashboard from './modules/Dashboard.jsx'
import { ResourceCenter, ClientsPanel, CashierSummary, DisklessSummary, MarketingSummary } from './modules/CoreMenus.jsx'
import GamesMenu from './modules/GamesMenu.jsx'
import SpecialResources from './modules/SpecialResources.jsx'
import ServerManager from './modules/ServerManager.jsx'
import UpdatesPanel from './modules/UpdatesPanel.jsx'
import LicenseManager from './modules/LicenseManager.jsx'
import ReportsPanel from './modules/ReportsPanel.jsx'
import OpsMonitor from './modules/OpsMonitor.jsx'
import SystemPanel from './modules/SystemPanel.jsx'
import About from './components/About.jsx'

const THEME_KEY = 'idc_console_theme'

function ModIcon({ name }) {
  const map = {
    home: '⌂', game: '▣', list: '☰', patch: '⬆', server: '▤', sync: '⟳', key: '⚿',
    report: '◫', heart: '♥', gear: '⚙',
  }
  return <span className="nav-icon">{map[name] || '•'}</span>
}

export default function App() {
  const [authed, setAuthed] = useState(() => !!getToken())
  const [active, setActive] = useState('dashboard')
  const [health, setHealth] = useState(null)
  const [username, setUsername] = useState('admin')
  const [showAbout, setShowAbout] = useState(false)
  // Light is the default; the choice is remembered per browser.
  const [theme, setTheme] = useState(() => localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light')

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem(THEME_KEY, theme)
  }, [theme])

  const loadHealth = useCallback(() => {
    getHealth().then(setHealth).catch(() => setHealth(null))
  }, [])

  useEffect(() => {
    const onUnauth = () => { setAuthed(false); setToken('') }
    window.addEventListener('idc:unauthorized', onUnauth)
    return () => window.removeEventListener('idc:unauthorized', onUnauth)
  }, [])

  useEffect(() => {
    if (!authed) return
    loadHealth()
    const timer = setInterval(loadHealth, 15000)
    const onHash = () => {
      const raw = window.location.hash.replace('#', '')
      // 旧书签并入新模块：menu → 游戏与菜单；patch/oem → 特殊资源（marketing 现为一级菜单）
      const id = ({ menu: 'games', patch: 'special', oem: 'special' })[raw] || raw
      if (MODULES.some((m) => m.id === id)) setActive(id)
    }
    window.addEventListener('hashchange', onHash)
    onHash()
    return () => { clearInterval(timer); window.removeEventListener('hashchange', onHash) }
  }, [authed, loadHealth])

  function go(id) {
    setActive(id)
    window.location.hash = id
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  function onLogin(res) {
    setToken(res.token)
    setUsername(res.username || 'admin')
    setAuthed(true)
  }

  async function doLogout() {
    try { await logout() } catch { /* ignore */ }
    setToken('')
    setAuthed(false)
  }

  if (!authed) return <Login onSuccess={onLogin} />

  const current = MODULES.find((m) => m.id === active) || MODULES[0]
  const content = {
    dashboard: <Dashboard go={go} />,
    'resource-center': <ResourceCenter />,
    clients: <ClientsPanel />,
    cashier: <CashierSummary />,
    diskless: <DisklessSummary />,
    marketing: <MarketingSummary />,
    games: <GamesMenu />,
    special: <SpecialResources />,
    servers: <ServerManager />,
    updates: <UpdatesPanel />,
    license: <LicenseManager />,
    reports: <ReportsPanel />,
    ops: <OpsMonitor />,
    system: <SystemPanel />,
  }[active]

  return (
    <div className="app-shell">
      <aside className="sidebar-nav">
        <div className="brand">
          <div className="brand-logo"><img src="/icons/favicon-32x32.png" alt="3ziye" /></div>
          <div>
            <div className="brand-name">三子叶科技</div>
            <div className="brand-sub">3ziye · IDC Console</div>
          </div>
        </div>
        <nav>
          {MODULES.map((m, i) => {
            const prev = MODULES[i - 1]
            const showGroup = m.group && (!prev || prev.group !== m.group)
            return (
              <Fragment key={m.id}>
                {showGroup && <div className="nav-group">{m.group}</div>}
                <button className={'nav-item' + (m.id === active ? ' active' : '')} onClick={() => go(m.id)} title={m.desc}>
                  <ModIcon name={m.icon} />
                  <span>{m.label}</span>
                </button>
              </Fragment>
            )
          })}
          <button className="nav-item" onClick={() => setShowAbout(true)} title="关于 3ziye 三子叶科技">
            <span className="nav-icon">ⓘ</span>
            <span>关于</span>
          </button>
        </nav>
        <div className="nav-foot">
          <span className={'status-dot ' + (health ? 'on' : 'off')} />
          {health ? `后端在线 · ${health.store || 'unknown'}` : '后端离线'}
        </div>
      </aside>

      <main className="main-area">
        <header className="main-header">
          <div>
            <h1>{current.label}</h1>
            <p className="subtitle">{current.desc}</p>
          </div>
          <div className="header-right">
            <button className="theme-btn" onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
              title={theme === 'dark' ? '切换到浅色' : '切换到深色'}>
              {theme === 'dark' ? '☀ 浅色' : '☾ 深色'}
            </button>
            <div className="user-chip">管理员：{username}</div>
            <button className="logout-btn" onClick={doLogout}>退出登录</button>
          </div>
        </header>
        <div className="content">{content}</div>
      </main>
      {showAbout && <About version={health?.version} onClose={() => setShowAbout(false)} />}
    </div>
  )
}
