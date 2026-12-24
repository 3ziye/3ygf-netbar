// v0.2.0 IDC 五大一级模块：资源中心、客户机、收银、无盘、营销。
// 各模块只做跨门店汇总与跳转，详细配置仍复用已有模块，避免重复建设。
import { useCallback, useEffect, useState } from 'react'
import {
  listServers, getServer, listPackages, listPatches, patchConfig,
  listResources, listGameProgress, reportSummary, syncClients,
} from '../api.js'
import GamesMenu from './GamesMenu.jsx'
import SpecialResources from './SpecialResources.jsx'

function fmtTime(s) {
  if (!s) return '—'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN')
}

function today(offsetDays = 0) {
  return new Date(Date.now() + offsetDays * 86400000).toISOString().slice(0, 10)
}

function Stat({ label, value, hint }) {
  return (
    <div className="stat-card">
      <div className="stat-num">{value}</div>
      <div className="stat-label">{label}</div>
      {hint && <div className="hint">{hint}</div>}
    </div>
  )
}

// 资源中心：游戏菜单 + 游戏资源上传同步（整合已有「游戏与菜单」「特殊资源」）
export function ResourceCenter() {
  const [tab, setTab] = useState('menu')
  const [msg, setMsg] = useState('')
  const [games, setGames] = useState(0)
  const [packages, setPackages] = useState(0)

  useEffect(() => {
    listResources().then((list) => setGames(list.filter((r) => r.kind === 'game' || r.kind === 'app').length)).catch(() => {})
    listPackages().then((list) => setPackages(list.length)).catch(() => {})
  }, [])

  async function sync() {
    setMsg('')
    try { const r = await syncClients(); setMsg(`同步指令已下发：${JSON.stringify(r)}`) }
    catch (e) { setMsg(e.message) }
  }

  return (
    <div className="module">
      <section className="panel">
        <div className="row">
          <h2>资源中心</h2>
          <span className="hint">{games} 个游戏/软件 · {packages} 个更新包</span>
          <button onClick={sync}>同步到门店</button>
        </div>
        <div className="row">
          <button className={tab === 'menu' ? 'active' : ''} onClick={() => setTab('menu')}>游戏菜单</button>
          <button className={tab === 'upload' ? 'active' : ''} onClick={() => setTab('upload')}>游戏资源上传与同步</button>
        </div>
        {msg && <p className="hint">{msg}</p>}
      </section>
      {tab === 'menu' ? <GamesMenu /> : <SpecialResources />}
    </div>
  )
}

// 客户机：跨门店客户机列表与在线状态汇总
export function ClientsPanel() {
  const [servers, setServers] = useState([])
  const [machines, setMachines] = useState([])
  const [msg, setMsg] = useState('')

  const load = useCallback(async () => {
    setMsg('')
    try {
      const list = await listServers()
      setServers(list)
      const details = await Promise.all(list.filter((s) => s.online).map((s) => getServer(s.server_id).catch(() => null)))
      const rows = []
      for (const d of details) {
        if (!d) continue
        for (const m of (d.machines || [])) rows.push({ ...m, server_id: d.server_id })
      }
      setMachines(rows)
    } catch (e) { setMsg(e.message) }
  }, [])

  useEffect(() => { load() }, [load])

  const online = machines.filter((m) => m.status === 'online').length
  const total = servers.reduce((n, s) => n + (s.machine_n || 0), 0)

  return (
    <div className="module">
      <section className="panel">
        <div className="row"><h2>客户机</h2><button onClick={load}>刷新</button></div>
        <div className="stat-cards">
          <Stat label="门店服务端" value={servers.length} hint={`在线 ${servers.filter((s) => s.online).length}`} />
          <Stat label="登记客户机" value={total} />
          <Stat label="在线客户机" value={online} />
        </div>
        {msg && <p className="hint">{msg}</p>}
      </section>
      <section className="panel">
        <div className="row"><h2>客户机列表</h2><span className="hint">来自各门店 portald 心跳上报</span></div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>门店</th><th>机器名</th><th>IP</th><th>客户端版本</th><th>状态</th><th>上机账号</th><th>余额</th><th>最后心跳</th></tr></thead>
            <tbody>
              {machines.map((m, i) => (
                <tr key={(m.server_id || '') + (m.machine_id || i)}>
                  <td><code>{m.server_id}</code></td>
                  <td>{m.name || m.machine_id || '-'}</td>
                  <td>{m.ip || '-'}</td>
                  <td>{m.version || '-'}</td>
                  <td><span className={'status-dot ' + (m.status === 'online' ? 'on' : 'off')} /> {m.status === 'online' ? '在线' : '离线'}</td>
                  <td>{m.account || '-'}</td>
                  <td>{m.balance != null ? `￥${Number(m.balance).toFixed(2)}` : '-'}</td>
                  <td>{fmtTime(m.last_heartbeat || m.heartbeat_at)}</td>
                </tr>
              ))}
              {machines.length === 0 && <tr><td colSpan="8" className="hint">暂无客户机心跳数据</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}

// 收银：门店收银汇总（来自 portald 每 6 小时上报的日报）
export function CashierSummary() {
  const [sum, setSum] = useState(null)
  const [msg, setMsg] = useState('')
  const [from, setFrom] = useState(today(-29))
  const [to, setTo] = useState(today())

  const load = useCallback(() => {
    reportSummary(from, to).then(setSum).catch((e) => setMsg(e.message))
  }, [from, to])
  useEffect(() => { load() }, [load])

  return (
    <div className="module">
      <section className="panel">
        <div className="row"><h2>收银汇总</h2><span className="hint">data from portald / y-server-cashier 日报上报</span></div>
        <div className="grid">
          <label>开始<input type="date" value={from} onChange={(e) => setFrom(e.target.value)} /></label>
          <label>结束<input type="date" value={to} onChange={(e) => setTo(e.target.value)} /></label>
          <label>&nbsp;<button onClick={load}>刷新</button></label>
        </div>
        {msg && <p className="hint">{msg}</p>}
        {sum && (
          <div className="stat-cards">
            <Stat label="门店数" value={sum.stores} />
            <Stat label="上机次数" value={sum.sessions} />
            <Stat label="上机流水" value={`￥${(sum.revenue || 0).toFixed(2)}`} />
            <Stat label="充值流水" value={`￥${(sum.shop_revenue || 0).toFixed(2)}`} />
            <Stat label="新增会员" value={sum.new_members} />
          </div>
        )}
      </section>
      {sum && (
        <section className="panel">
          <div className="row"><h2>门店收银明细</h2></div>
          <div className="table-wrap">
            <table className="data-table">
              <thead><tr><th>日期</th><th>门店</th><th>上机次数</th><th>上机流水</th><th>充值流水</th><th>新增会员</th><th>活跃会员</th></tr></thead>
              <tbody>
                {(sum.per_store || []).map((r, i) => (
                  <tr key={(r.server_id || '') + (r.date || '') + i}>
                    <td>{r.date}</td><td><code>{r.server_id}</code></td>
                    <td>{r.sessions}</td><td>￥{(r.revenue || 0).toFixed(2)}</td>
                    <td>￥{(r.shop_revenue || 0).toFixed(2)}</td>
                    <td>{r.new_members}</td><td>{r.active_members}</td>
                  </tr>
                ))}
                {(sum.per_store || []).length === 0 && <tr><td colSpan="7" className="hint">暂无收银日报</td></tr>}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  )
}

// 无盘：无盘系统汇总（门店上报组件与更新包、游戏分发进度）
export function DisklessSummary() {
  const [data, setData] = useState({ servers: [], packages: [], progress: [] })
  const [msg, setMsg] = useState('')

  const load = useCallback(async () => {
    setMsg('')
    try {
      const [servers, packages, progress] = await Promise.all([
        listServers().catch(() => []),
        listPackages().catch(() => []),
        listGameProgress().catch(() => []),
      ])
      setData({ servers, packages, progress })
    } catch (e) { setMsg(e.message) }
  }, [])
  useEffect(() => { load() }, [load])

  const done = data.progress.filter((p) => p.status === 'done').length
  const failed = data.progress.filter((p) => p.status === 'failed').length

  return (
    <div className="module">
      <section className="panel">
        <div className="row"><h2>无盘系统汇总</h2><button onClick={load}>刷新</button></div>
        <div className="stat-cards">
          <Stat label="门店服务端" value={data.servers.length} hint={`在线 ${data.servers.filter((s) => s.online).length}`} />
          <Stat label="更新包" value={data.packages.length} />
          <Stat label="游戏分发任务" value={data.progress.length} hint={`完成 ${done} · 失败 ${failed}`} />
        </div>
        {msg && <p className="hint">{msg}</p>}
      </section>
      <section className="panel">
        <div className="row"><h2>门店无盘状态</h2><span className="hint">y-server-diskless 与游戏分发上报汇总</span></div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>门店</th><th>版本</th><th>在线</th><th>客户机</th><th>最后同步</th><th>分发完成</th></tr></thead>
            <tbody>
              {data.servers.map((s) => (
                <tr key={s.server_id}>
                  <td><code>{s.server_id}</code></td>
                  <td>{s.version || '-'}</td>
                  <td><span className={'status-dot ' + (s.online ? 'on' : 'off')} /> {s.online ? '在线' : '离线'}</td>
                  <td>{s.machine_n ?? 0} 台</td>
                  <td>{fmtTime(s.last_sync)}</td>
                  <td>{data.progress.filter((p) => p.server_id === s.server_id && p.status === 'done').length}</td>
                </tr>
              ))}
              {data.servers.length === 0 && <tr><td colSpan="6" className="hint">暂无门店数据</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}

// 营销：通过补丁（y-server-plugin）与网吧客户端广告位配置汇总
export function MarketingSummary() {
  const [patches, setPatches] = useState([])
  const [config, setConfig] = useState(null)
  const [marketingCfg, setMarketingCfg] = useState(null)
  const [msg, setMsg] = useState('')

  const load = useCallback(async () => {
    setMsg('')
    try {
      const [p, c, m] = await Promise.all([
        listPatches().catch(() => []),
        patchConfig().catch(() => null),
        listResources('marketing').catch(() => []),
      ])
      setPatches(p)
      setConfig(c)
      setMarketingCfg(m)
    } catch (e) { setMsg(e.message) }
  }, [])
  useEffect(() => { load() }, [load])

  const slots = (config && (config.ad_slots || config.ads)) || []
  const active = (config && config.patches) || []

  return (
    <div className="module">
      <section className="panel">
        <div className="row"><h2>营销汇总</h2><button onClick={load}>刷新</button></div>
        <p className="hint">通过补丁服务（y-server-plugin）汇总网吧客户端广告位、弹窗与营销活动投放状态</p>
        <div className="stat-cards">
          <Stat label="补丁数量" value={patches.length} />
          <Stat label="生效补丁" value={Array.isArray(active) ? active.length : 0} />
          <Stat label="广告位" value={slots.length} />
          <Stat label="营销资源" value={Array.isArray(marketingCfg) ? marketingCfg.length : 0} />
        </div>
        {msg && <p className="hint">{msg}</p>}
      </section>
      <section className="panel">
        <div className="row"><h2>广告位投放</h2></div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>广告位</th><th>位置</th><th>内容</th><th>状态</th></tr></thead>
            <tbody>
              {slots.map((s, i) => (
                <tr key={s.id || i}>
                  <td>{s.name || s.id || '-'}</td>
                  <td>{s.placement || '-'}</td>
                  <td>{s.content || '-'}</td>
                  <td>{s.status || 'idle'}</td>
                </tr>
              ))}
              {slots.length === 0 && <tr><td colSpan="4" className="hint">暂无广告位配置（可在「特殊资源 → 网吧营销配置」中添加）</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="row"><h2>补丁列表</h2></div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>补丁编号</th><th>名称</th><th>生效时间</th><th>状态</th></tr></thead>
            <tbody>
              {patches.map((p) => (
                <tr key={p.id}>
                  <td><code>{p.id}</code></td>
                  <td>{p.name || '-'}</td>
                  <td>{fmtTime(p.activate_at || p.created_at)}</td>
                  <td>{p.status || '-'}</td>
                </tr>
              ))}
              {patches.length === 0 && <tr><td colSpan="4" className="hint">暂无补丁</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}
