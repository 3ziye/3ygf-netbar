import { useEffect, useState } from 'react'
import { getConfig, listConfigs, listResources, getHealth, listServers } from '../api.js'
import { DEFAULT_LAYOUT } from '../presets.js'

export default function Dashboard({ go }) {
  const [configs, setConfigs] = useState({})
  const [counts, setCounts] = useState({ games: 0, ads: 0, servers: 0 })
  const [health, setHealth] = useState(null)

  function loadData() {
    getConfig('layout')
      .then((v) => setCounts((c) => ({ ...c, ads: ((v || DEFAULT_LAYOUT).ads || []).length })))
      .catch(() => {})
    listConfigs().then((d) => setConfigs(d.configs || {})).catch(() => {})
    listResources()
      .then((list) => setCounts((c) => ({ ...c, games: list.filter((r) => r.kind === 'game' || r.kind === 'app').length })))
      .catch(() => {})
    listServers().then((list) => setCounts((c) => ({ ...c, servers: list.length }))).catch(() => {})
    getHealth().then(setHealth).catch(() => setHealth(null))
  }

  useEffect(() => { loadData() }, [])

  const cards = [
    { id: 'games', label: '游戏资源', desc: `${counts.games} 个游戏/软件`, configured: counts.games > 0, color: '#059669' },
    { id: 'menu', label: '菜单列表', desc: '一级菜单/详情/启动参数', configured: !!configs.menu, color: '#db2777' },
    { id: 'patch', label: '补丁管理', desc: 'zip 补丁/预约生效', configured: false, color: '#0d9488' },
    { id: 'marketing', label: '网吧营销', desc: `${counts.ads} 个广告位`, configured: counts.ads > 0, color: '#ea580c' },
    { id: 'oem', label: 'OEM配置', desc: '软件名/语言/皮肤', configured: !!configs.oem, color: '#7c3aed' },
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
