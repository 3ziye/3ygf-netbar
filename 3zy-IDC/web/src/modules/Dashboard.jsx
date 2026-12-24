import { useEffect, useState } from 'react'
import { listResources, getHealth, listServers, listPackages, listPatches } from '../api.js'

export default function Dashboard({ go }) {
  const [counts, setCounts] = useState({ games: 0, packages: 0, patches: 0, servers: 0 })
  const [health, setHealth] = useState(null)

  function loadData() {
    listResources()
      .then((list) => setCounts((c) => ({ ...c, games: list.filter((r) => r.kind === 'game' || r.kind === 'app').length })))
      .catch(() => {})
    listPackages().then((list) => setCounts((c) => ({ ...c, packages: list.length }))).catch(() => {})
    listPatches().then((list) => setCounts((c) => ({ ...c, patches: list.length }))).catch(() => {})
    listServers().then((list) => setCounts((c) => ({ ...c, servers: list.length }))).catch(() => {})
    getHealth().then(setHealth).catch(() => setHealth(null))
  }

  useEffect(() => { loadData() }, [])

  const cards = [
    { id: 'resource-center', label: '资源中心', desc: `${counts.games} 个游戏/软件 · 游戏菜单与资源上传同步`, configured: counts.games > 0, color: '#059669' },
    { id: 'clients', label: '客户机', desc: '客户机列表与在线状态汇总', configured: counts.servers > 0, color: '#dc143c' },
    { id: 'cashier', label: '收银', desc: '收银汇总（y-server-cashier 日报）', configured: false, color: '#ea580c' },
    { id: 'diskless', label: '无盘', desc: '无盘系统汇总（y-server-diskless）', configured: false, color: '#0d9488' },
    { id: 'marketing', label: '营销', desc: `${counts.patches} 个补丁 · 客户端广告位投放汇总`, configured: counts.patches > 0, color: '#2563eb' },
    { id: 'games', label: '游戏与菜单', desc: `${counts.games} 个游戏/软件 · 客户端菜单与游戏配置`, configured: counts.games > 0, color: '#059669' },
    { id: 'special', label: '特殊资源', desc: `${counts.packages} 个更新包 · ${counts.patches} 个补丁 · 营销配置`, configured: counts.packages + counts.patches > 0, color: '#0d9488' },
    { id: 'servers', label: '网吧服务端', desc: `${counts.servers} 台门店服务端`, configured: counts.servers > 0, color: '#b45309' },
    { id: 'updates', label: '游戏分发', desc: '服务端游戏资源更新情况', configured: false, color: '#4338ca' },
    { id: 'license', label: '授权管理', desc: '门店授权/有效期/宽限', configured: false, color: '#be123c' },
    { id: 'reports', label: '运营报表', desc: '流水/上座率/CSV 导出', configured: false, color: '#0e7490' },
    { id: 'ops', label: '远程运维', desc: '健康心跳/组件状态/告警', configured: false, color: '#9333ea' },
    { id: 'system', label: '系统与工具', desc: '语言包/清单/服务状态', configured: true, color: '#64748b' },
  ]

  return (
    <div className="module">
      <div className="overview-banner">
        <div>
          <h2>IDC 配置总览</h2>
          <p className="hint">{health ? `后端在线 · 存储 ${health.store || 'unknown'}` : '后端离线'}</p>
        </div>
        <button onClick={loadData}>刷新数据</button>
      </div>

      <section className="panel">
        <h2>功能模块</h2>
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
