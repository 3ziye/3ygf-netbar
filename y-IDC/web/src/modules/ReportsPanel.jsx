import { useCallback, useEffect, useState } from 'react'
import { reportSummary, reportCSVURL } from '../api.js'

function today(offsetDays = 0) {
  const d = new Date(Date.now() + offsetDays * 86400000)
  return d.toISOString().slice(0, 10)
}

export default function ReportsPanel() {
  const [from, setFrom] = useState(today(-29))
  const [to, setTo] = useState(today())
  const [sum, setSum] = useState(null)
  const [msg, setMsg] = useState('')

  const load = useCallback(() => {
    reportSummary(from, to).then(setSum).catch((e) => setMsg(e.message))
  }, [from, to])
  useEffect(() => { load() }, [load])

  return (
    <div className="module">
      <section className="panel">
        <div className="row">
          <h2>运营报表</h2>
          <span className="hint">门店日报经 portal-ui 每 6 小时上报一次，IDC 只汇总不反写门店业务库</span>
        </div>
        <div className="grid">
          <label>开始日期<input type="date" value={from} onChange={(e) => setFrom(e.target.value)} /></label>
          <label>结束日期<input type="date" value={to} onChange={(e) => setTo(e.target.value)} /></label>
          <label>&nbsp;<a href={reportCSVURL(from, to)} className="button-like">导出 CSV（Excel 可开）</a></label>
        </div>
        {msg && <p className="hint">{msg}</p>}
        {sum && (
          <div className="stat-cards">
            <div className="stat-card"><div className="stat-num">{sum.stores}</div><div className="stat-label">门店数</div></div>
            <div className="stat-card"><div className="stat-num">{sum.sessions}</div><div className="stat-label">上机次数</div></div>
            <div className="stat-card"><div className="stat-num">￥{(sum.revenue || 0).toFixed(2)}</div><div className="stat-label">上机流水</div></div>
            <div className="stat-card"><div className="stat-num">￥{(sum.shop_revenue || 0).toFixed(2)}</div><div className="stat-label">商品充值流水</div></div>
            <div className="stat-card"><div className="stat-num">{(sum.seat_hours || 0).toFixed(1)} h</div><div className="stat-label">上机总时长</div></div>
            <div className="stat-card"><div className="stat-num">{sum.new_members}</div><div className="stat-label">新增会员</div></div>
          </div>
        )}
      </section>

      {sum && (
        <section className="panel">
          <div className="row"><h2>门店明细</h2><span className="hint">上座率 = 上机时长 ÷（机位数 × 24h）</span></div>
          <div className="table-wrap">
            <table className="data-table">
              <thead><tr><th>日期</th><th>门店</th><th>上机次数</th><th>上机流水</th><th>商品充值</th><th>新增会员</th><th>活跃会员</th><th>时长(h)</th><th>机位</th><th>上座率</th><th>上报时间</th></tr></thead>
              <tbody>
                {(sum.per_store || []).map((r, i) => (
                  <tr key={r.server_id + r.date + i}>
                    <td>{r.date}</td>
                    <td><code>{r.server_id}</code></td>
                    <td>{r.sessions}</td>
                    <td>￥{(r.revenue || 0).toFixed(2)}</td>
                    <td>￥{(r.shop_revenue || 0).toFixed(2)}</td>
                    <td>{r.new_members}</td>
                    <td>{r.active_members}</td>
                    <td>{(r.seat_hours || 0).toFixed(1)}</td>
                    <td>{r.seats}</td>
                    <td>{(r.seat_rate ?? (r.seats ? (r.seat_hours / r.seats / 24) * 100 : 0)).toFixed(1)}%</td>
                    <td className="hint">{r.reported_at || '—'}</td>
                  </tr>
                ))}
                {(sum.per_store || []).length === 0 && <tr><td colSpan="11" className="hint">该时间段暂无上报数据</td></tr>}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  )
}
