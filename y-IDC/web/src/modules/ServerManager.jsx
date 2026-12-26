import { useCallback, useEffect, useState } from 'react'
import { listServers, getServer } from '../api.js'

function fmtTime(s) {
  if (!s) return '—'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN')
}

const STATUS_TEXT = {
  online: '在线', offline: '离线', active: '上机中', locked: '锁定', ended: '已下机',
}

export default function ServerManager() {
  const [servers, setServers] = useState([])
  const [detail, setDetail] = useState(null)
  const [msg, setMsg] = useState('')
  const [loading, setLoading] = useState(false)

  const load = useCallback(() => {
    listServers().then(setServers).catch((e) => setMsg(e.message))
  }, [])

  useEffect(() => { load() }, [load])

  async function openDetail(id) {
    setLoading(true); setMsg('')
    try { setDetail(await getServer(id)) } catch (e) { setMsg(e.message) }
    finally { setLoading(false) }
  }

  const onlineN = servers.filter((s) => s.online).length
  const machineN = servers.reduce((n, s) => n + (s.machine_n || 0), 0)

  return (
    <div className="module">
      <section className="panel">
        <div className="row">
          <h2>y-server</h2>
          <span className="hint">共 {servers.length} 个 · 在线 {onlineN} · 客户机 {machineN} 台</span>
        </div>
        <p className="hint">portal-ui 启动后向 IDC 登录并定时上报客户机列表、客户端版本与状态；在线状态按最后心跳判定。</p>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>服务端编号</th><th>名称</th><th>版本</th><th>在线状态</th><th>最后登录</th><th>最后同步</th><th>客户机</th><th>操作</th></tr></thead>
            <tbody>
              {servers.map((s) => (
                <tr key={s.server_id}>
                  <td><code>{s.server_id}</code></td>
                  <td>{s.name || '-'}</td>
                  <td>{s.version || '-'}</td>
                  <td><span className={'status-dot ' + (s.online ? 'on' : 'off')} /> {s.online ? '在线' : '离线'}</td>
                  <td>{fmtTime(s.last_login)}</td>
                  <td>{fmtTime(s.last_sync)}</td>
                  <td>{s.machine_n ?? 0} 台</td>
                  <td><button onClick={() => openDetail(s.server_id)}>查看客户机</button></td>
                </tr>
              ))}
              {servers.length === 0 && <tr><td colSpan="8" className="hint">暂无服务端登记（portal-ui 配置 -server-id 登录后自动出现）</td></tr>}
            </tbody>
          </table>
        </div>
        {msg && <p className="hint">{msg}</p>}
      </section>

      {detail && (
        <section className="panel">
          <div className="row"><h2>客户机列表 · {detail.server_id}</h2><button onClick={() => setDetail(null)}>关闭</button></div>
          <p className="hint">最后上报：{fmtTime(detail.reported_at)} · 共 {(detail.machines || []).length} 台</p>
          {loading && <p className="hint">加载中…</p>}
          <div className="table-wrap">
            <table className="data-table">
              <thead><tr><th>机器编号</th><th>名称</th><th>IP</th><th>客户端版本</th><th>状态</th><th>上机账号</th><th>余额</th><th>剩余</th><th>最后心跳</th></tr></thead>
              <tbody>
                {(detail.machines || []).map((m) => (
                  <tr key={m.machine_id}>
                    <td><code>{m.machine_id}</code></td>
                    <td>{m.name || '-'}</td>
                    <td>{m.ip || '-'}</td>
                    <td>{m.version || '-'}</td>
                    <td>{STATUS_TEXT[m.status] || m.status}</td>
                    <td>{m.account || '-'}</td>
                    <td>{m.balance ? `￥${m.balance.toFixed(2)}` : '-'}</td>
                    <td>{m.remaining ? `${Math.floor(m.remaining / 60)}分${m.remaining % 60}秒` : '-'}</td>
                    <td>{fmtTime(m.last_seen)}</td>
                  </tr>
                ))}
                {(detail.machines || []).length === 0 && <tr><td colSpan="9" className="hint">暂无客户机上报</td></tr>}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  )
}
