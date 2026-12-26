import { useCallback, useEffect, useState } from 'react'
import { opsStatus, opsAlerts } from '../api.js'

const HEALTH_TEXT = {
  online: '在线', offline: '离线', unknown: '未上报',
  license_disabled: '授权停用', license_expired: '授权过期',
}
const LEVEL_TEXT = { critical: '严重', warn: '警告', info: '提示' }
const COMPONENT_TEXT = { up: '正常', degraded: '降级', down: '离线' }

function fmtTime(s) {
  if (!s) return '—'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN')
}

export default function OpsMonitor() {
  const [ov, setOv] = useState(null)
  const [alerts, setAlerts] = useState([])
  const [msg, setMsg] = useState('')

  const load = useCallback(() => {
    opsStatus().then(setOv).catch((e) => setMsg(e.message))
    opsAlerts().then(setAlerts).catch(() => {})
  }, [])
  useEffect(() => {
    load()
    const t = setInterval(load, 15000)
    return () => clearInterval(t)
  }, [load])

  return (
    <div className="module">
      <section className="panel">
        <div className="row">
          <h2>远程运维 · 门店健康</h2>
          {ov && <span className="hint">在线 {ov.online_n} / 共 {ov.total_n} · 每 15 秒自动刷新</span>}
        </div>
        <p className="hint">portal-ui 每分钟上报运维心跳（组件健康 + 机器指标）；超过 15 分钟无心跳判定离线。只管理服务端与基础设施，不远程控制顾客机。</p>
        {msg && <p className="hint">{msg}</p>}
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>服务端</th><th>健康</th><th>最后心跳</th><th>组件</th><th>磁盘剩余</th><th>授权</th></tr></thead>
            <tbody>
              {(ov?.servers || []).map((s) => (
                <tr key={s.server_id}>
                  <td>
                    <code>{s.server_id}</code>
                    <div className="hint">{s.name || '-'} · v{s.version || '-'}</div>
                  </td>
                  <td>
                    <span className={'badge ' + (s.health_status === 'online' ? 'badge-active' : '')}>
                      {HEALTH_TEXT[s.health_status] || s.health_status}
                    </span>
                  </td>
                  <td>{fmtTime(s.health?.reported_at || s.last_sync)}</td>
                  <td className="hint">
                    {(s.health?.components || []).map((c) => `${c.name}:${COMPONENT_TEXT[c.status] || c.status}`).join(' · ') || '—'}
                  </td>
                  <td>{s.health?.disk_free_gb ? `${s.health.disk_free_gb.toFixed(1)} GB` : '—'}</td>
                  <td className="hint">
                    {s.license ? `${s.license.status} · ${s.license.seats} 台 · 至 ${s.license.valid_until}` : '未授权'}
                  </td>
                </tr>
              ))}
              {(ov?.servers || []).length === 0 && <tr><td colSpan="6" className="hint">暂无服务端（portal-ui 配置 -server-id 后自动出现）</td></tr>}
            </tbody>
          </table>
        </div>
      </section>

      <section className="panel">
        <div className="row"><h2>告警中心</h2><span className="hint">由 IDC 按服务端/授权/心跳数据推导</span></div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>级别</th><th>类型</th><th>服务端</th><th>内容</th><th>时间</th></tr></thead>
            <tbody>
              {alerts.map((a, i) => (
                <tr key={a.server_id + a.kind + i}>
                  <td><span className={'badge ' + (a.level === 'critical' ? 'badge-active' : '')}>{LEVEL_TEXT[a.level] || a.level}</span></td>
                  <td><code>{a.kind}</code></td>
                  <td><code>{a.server_id}</code></td>
                  <td>{a.message}</td>
                  <td className="hint">{fmtTime(a.at)}</td>
                </tr>
              ))}
              {alerts.length === 0 && <tr><td colSpan="5" className="hint">暂无告警 🎉</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}
