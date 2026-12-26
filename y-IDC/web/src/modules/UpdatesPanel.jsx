import { useCallback, useEffect, useState } from 'react'
import { gamePackageConfig, listGameProgress, listServers, fileURL } from '../api.js'

function fmtSize(n) {
  if (!n) return '—'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`
}

function fmtTime(s) {
  if (!s) return '—'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN')
}

const STATUS = {
  pending: ['待更新', '#64748b'], syncing: ['同步中', '#2563eb'],
  done: ['已完成', '#22c55e'], failed: ['失败', '#ef4444'],
}

export default function UpdatesPanel() {
  const [cfg, setCfg] = useState(null)
  const [progress, setProgress] = useState([])
  const [servers, setServers] = useState([])
  const [filter, setFilter] = useState('')
  const [msg, setMsg] = useState('')

  const load = useCallback(() => {
    gamePackageConfig().then(setCfg).catch((e) => setMsg(e.message))
    listGameProgress().then(setProgress).catch((e) => setMsg(e.message))
    listServers().then(setServers).catch(() => {})
  }, [])

  useEffect(() => {
    load()
    const t = setInterval(load, 15000)
    return () => clearInterval(t)
  }, [load])

  const shown = filter ? progress.filter((p) => p.server_id === filter) : progress
  const doneN = shown.filter((p) => p.status === 'done').length
  const syncingN = shown.filter((p) => p.status === 'syncing').length
  const failedN = shown.filter((p) => p.status === 'failed').length
  const peerN = shown.filter((p) => p.source === 'peer').length

  return (
    <div className="module">
      <section className="panel">
        <div className="row">
          <h2>游戏资源包清单</h2>
          <span className="hint">共 {(cfg?.packages || []).length} 个 · 分块 {fmtSize(cfg?.chunk_size || 4 << 20)} · 整体 zip + launch.json 启动配置</span>
        </div>
        <p className="hint">服务端layer3程序 layer3d 从 IDC 拉此清单，按分块断点续传下载 zip；服务端之间 P2P 互传，减少 IDC 带宽。</p>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>资源编号</th><th>游戏</th><th>版本</th><th>分类</th><th>大小</th><th>启动参数</th><th>Hash</th><th>文件</th></tr></thead>
            <tbody>
              {(cfg?.packages || []).map((p) => (
                <tr key={p.id}>
                  <td><code>{p.code || '-'}</code></td>
                  <td>{p.name}{p.hot && <span className="badge-active">热</span>}</td>
                  <td>v{p.version}</td>
                  <td>{p.category || '网吧游戏'}</td>
                  <td>{fmtSize(p.size)}</td>
                  <td className="ellipsis" title={p.launch?.args}>{p.launch?.args || '—'}</td>
                  <td><code title={p.hash}>{(p.hash || '').slice(0, 12)}…</code></td>
                  <td><a href={fileURL(p.id)} target="_blank" rel="noreferrer">下载</a></td>
                </tr>
              ))}
              {(cfg?.packages || []).length === 0 && <tr><td colSpan="8" className="hint">暂无游戏资源包（在「游戏资源」上传 zip）</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="row">
          <h2>服务端游戏资源更新情况</h2>
          <span className="hint">已完成 {doneN} · 同步中 {syncingN} · 失败 {failedN} · P2P 来源 {peerN}</span>
        </div>
        <div className="filter" style={{ marginBottom: 12 }}>
          <label>服务端筛选</label>
          <select value={filter} onChange={(e) => setFilter(e.target.value)}>
            <option value="">全部服务端</option>
            {servers.map((s) => <option key={s.server_id} value={s.server_id}>{s.server_id}{s.name ? ` (${s.name})` : ''}</option>)}
            {progress.filter((p) => !servers.some((s) => s.server_id === p.server_id)).map((p) => <option key={p.server_id} value={p.server_id}>{p.server_id}</option>)}
          </select>
          <button onClick={load}>刷新</button>
        </div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>服务端</th><th>资源编号</th><th>游戏</th><th>版本</th><th>状态</th><th>进度</th><th>来源</th><th>分块</th><th>更新时间</th><th>备注</th></tr></thead>
            <tbody>
              {shown.map((p, i) => {
                const st = STATUS[p.status] || [p.status, '#64748b']
                return (
                  <tr key={`${p.server_id}-${p.game_id}-${i}`}>
                    <td><code>{p.server_id}</code></td>
                    <td><code>{p.game_code || '-'}</code></td>
                    <td>{p.game_name || p.game_id}</td>
                    <td>v{p.version}</td>
                    <td><span className="status-dot" style={{ background: st[1], marginRight: 6 }} />{st[0]}</td>
                    <td>
                      <div className="progress-cell">
                        <div className="progress-track"><div className="progress-fill" style={{ width: `${Math.max(0, Math.min(100, p.percent || 0))}%` }} /></div>
                        <span className="progress-num">{(p.percent || 0).toFixed(0)}%</span>
                      </div>
                    </td>
                    <td>{p.source === 'peer' ? 'P2P 互传' : p.source === 'idc' ? 'IDC' : '—'}</td>
                    <td>{p.chunk_done}/{p.chunk_total}</td>
                    <td>{fmtTime(p.updated_at)}</td>
                    <td className="ellipsis" title={p.error}>{p.error || '—'}</td>
                  </tr>
                )
              })}
              {shown.length === 0 && <tr><td colSpan="10" className="hint">暂无上报（启动 layer3d 后每 30 秒上报一次）</td></tr>}
            </tbody>
          </table>
        </div>
        {msg && <p className="hint">{msg}</p>}
      </section>
    </div>
  )
}
