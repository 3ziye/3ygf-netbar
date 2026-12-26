import { useCallback, useEffect, useState } from 'react'
import { listLicenses, saveLicense, deleteLicense } from '../api.js'

const MODULE_OPTIONS = ['billing', 'shop', 'game', 'diskless', 'ops', 'audit']
const MODULE_TEXT = {
  billing: '计费', shop: 'shop', game: 'game',
  diskless: '无盘', ops: 'ops', audit: '审计',
}

const empty = {
  server_id: '', store_name: '', seats: 50,
  modules: ['billing', 'shop', 'game'],
  valid_from: '', valid_until: '', grace_days: 7,
  status: 'active', machine_fingerprint: '', note: '',
}

export default function LicenseManager() {
  const [list, setList] = useState([])
  const [form, setForm] = useState(empty)
  const [msg, setMsg] = useState('')
  const [editing, setEditing] = useState(false)

  const load = useCallback(() => {
    listLicenses().then(setList).catch((e) => setMsg(e.message))
  }, [])
  useEffect(() => { load() }, [load])

  const set = (k, v) => setForm({ ...form, [k]: v })
  const toggleModule = (m) => {
    const has = form.modules.includes(m)
    set('modules', has ? form.modules.filter((x) => x !== m) : [...form.modules, m])
  }

  async function submit(e) {
    e.preventDefault()
    setMsg('')
    try {
      await saveLicense(form)
      setMsg(`已保存：${form.server_id}`)
      setForm(empty); setEditing(false)
      load()
    } catch (err) { setMsg('保存失败：' + err.message) }
  }

  async function del(serverId) {
    if (!window.confirm(`确定删除门店 ${serverId} 的授权？删除后该门店校验将返回未授权。`)) return
    try { await deleteLicense(serverId); load() } catch (e) { setMsg('删除失败：' + e.message) }
  }

  function editOne(l) {
    setEditing(true)
    setForm({
      ...empty, ...l,
      modules: l.modules || [],
    })
  }

  return (
    <div className="module">
      <section className="panel">
        <div className="row">
          <h2>{editing ? '编辑授权' : '新增授权'}</h2>
          {editing && <button onClick={() => { setEditing(false); setForm(empty) }}>取消编辑</button>}
        </div>
        <form onSubmit={submit} className="license-form">
          <div className="grid">
            <label>服务端编号<input value={form.server_id} onChange={(e) => set('server_id', e.target.value)} placeholder="portal-ui 的 -server-id" required /></label>
            <label>门店名称<input value={form.store_name} onChange={(e) => set('store_name', e.target.value)} placeholder="如：云海网咖" /></label>
            <label>机位数量<input type="number" min="1" value={form.seats} onChange={(e) => set('seats', Number(e.target.value))} /></label>
            <label>有效期截止<input value={form.valid_until} onChange={(e) => set('valid_until', e.target.value)} placeholder="2027-12-31 或 RFC3339" required /></label>
            <label>生效日期<input value={form.valid_from} onChange={(e) => set('valid_from', e.target.value)} placeholder="可空 = 立即生效" /></label>
            <label>离线宽限（天）<input type="number" min="0" value={form.grace_days} onChange={(e) => set('grace_days', Number(e.target.value))} /></label>
            <label>状态
              <select value={form.status} onChange={(e) => set('status', e.target.value)}>
                <option value="active">active（启用）</option>
                <option value="disabled">disabled（停用）</option>
              </select>
            </label>
            <label>机器指纹<input value={form.machine_fingerprint} onChange={(e) => set('machine_fingerprint', e.target.value)} placeholder="可空 = 不绑定" /></label>
          </div>
          <div className="license-modules">
            <span className="hint">功能模块：</span>
            {MODULE_OPTIONS.map((m) => (
              <label key={m} className="license-module">
                <input type="checkbox" checked={form.modules.includes(m)} onChange={() => toggleModule(m)} />
                {MODULE_TEXT[m]}（{m}）
              </label>
            ))}
          </div>
          <label>备注<input value={form.note} onChange={(e) => set('note', e.target.value)} /></label>
          <button type="submit">保存授权</button>
        </form>
        {msg && <p className="hint">{msg}</p>}
      </section>

      <section className="panel">
        <div className="row"><h2>门店授权列表</h2><span className="hint">共 {list.length} 条</span></div>
        <p className="hint">授权控制门店能否开业、机位数与功能模块；portal-ui 登录后每 30 分钟向 IDC 校验一次，过期按宽限天数放行。</p>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>服务端</th><th>门店</th><th>机位</th><th>模块</th><th>有效期</th><th>宽限</th><th>状态</th><th>操作</th></tr></thead>
            <tbody>
              {list.map((l) => (
                <tr key={l.server_id}>
                  <td><code>{l.server_id}</code></td>
                  <td>{l.store_name || '-'}</td>
                  <td>{l.seats} 台</td>
                  <td className="hint">{(l.modules || []).map((m) => MODULE_TEXT[m] || m).join(' / ') || '-'}</td>
                  <td>{(l.valid_from || '—') + ' ~ ' + l.valid_until}</td>
                  <td>{l.grace_days} 天</td>
                  <td><span className={'badge ' + (l.status === 'active' ? 'badge-active' : '')}>{l.status}</span></td>
                  <td>
                    <button onClick={() => editOne(l)}>编辑</button>
                    <button onClick={() => del(l.server_id)}>删除</button>
                  </td>
                </tr>
              ))}
              {list.length === 0 && <tr><td colSpan="8" className="hint">暂无授权记录</td></tr>}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}
