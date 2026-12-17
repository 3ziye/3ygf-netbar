import { useCallback, useEffect, useState } from 'react'
import { listPatches, savePatch, deletePatch, patchConfig, api } from '../api.js'

const empty = { code: '', name: '', version: '1', description: '', effective_at: '', mode: 'ondemand', enabled: true }

// Convert datetime-local to RFC3339 (local time zone)
function toRFC3339(v) {
  if (!v) return ''
  const d = new Date(v)
  if (isNaN(d.getTime())) return ''
  const off = -d.getTimezoneOffset()
  const sign = off >= 0 ? '+' : '-'
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:00${sign}${pad(Math.floor(Math.abs(off) / 60))}:${pad(Math.abs(off) % 60)}`
}

function fmtTime(s) {
  if (!s) return '立即'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN')
}

export default function PatchManager() {
  const [patches, setPatches] = useState([])
  const [form, setForm] = useState(empty)
  const [file, setFile] = useState(null)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)
  const [cfg, setCfg] = useState(null)

  const load = useCallback(() => {
    listPatches().then(setPatches).catch((e) => setMsg(e.message))
    patchConfig().then(setCfg).catch(() => setCfg(null))
  }, [])

  useEffect(() => { load() }, [load])

  function set(k, v) { setForm((f) => ({ ...f, [k]: v })) }

  async function submit(e) {
    e.preventDefault()
    setMsg('')
    if (!form.name.trim()) { setMsg('请填写补丁名称'); return }
    if (!file) { setMsg('请选择 zip 补丁文件'); return }
    setBusy(true)
    try {
      await savePatch({
        code: form.code, name: form.name, version: form.version, description: form.description,
        effective_at: toRFC3339(form.effective_at), mode: form.mode,
        enabled: form.enabled ? '1' : '0',
      }, file)
      setForm(empty); setFile(null); load()
      setMsg('补丁已保存，客户端patcher下一轮轮询（默认 1 小时）按需下载。')
    } catch (err) { setMsg(err.message) } finally { setBusy(false) }
  }

  async function remove(id) {
    if (!window.confirm(`确认删除补丁 ${id}？`)) return
    try { await api(`/api/patches/${encodeURIComponent(id)}`, { method: 'DELETE' }); load() } catch (e) { setMsg(e.message) }
  }

  const shown = cfg?.patches || patches

  return (
    <div className="module">
      <section className="panel">
        <h2>上传补丁（zip 压缩包）</h2>
        <p className="hint">补丁打包成 zip 上传，可设预约生效时间。客户端patcher每 1 小时拉一次配置，按生效时间下载解压；顾客机之间 P2P 互传，减少 IDC 请求。</p>
        <form className="form-grid" onSubmit={submit}>
          <label>资源编号（留空自动生成）<input value={form.code} onChange={(e) => set('code', e.target.value)} placeholder="如 PATCH-HOTFIX1" /></label>
          <label>补丁名称<input value={form.name} onChange={(e) => set('name', e.target.value)} placeholder="如：LOL 2.4 更新补丁" /></label>
          <label>版本号<input value={form.version} onChange={(e) => set('version', e.target.value)} /></label>
          <label className="full">资源说明<input value={form.description} onChange={(e) => set('description', e.target.value)} placeholder="这个补丁包含什么、修复了什么" /></label>
          <label>预约生效时间<input type="datetime-local" value={form.effective_at} onChange={(e) => set('effective_at', e.target.value)} /></label>
          <label>生效模式<select value={form.mode} onChange={(e) => set('mode', e.target.value)}>
            <option value="ondemand">按需（ondemand）</option>
            <option value="force">强制（force）</option>
          </select></label>
          <label className="checkbox-label"><input type="checkbox" checked={form.enabled} onChange={(e) => set('enabled', e.target.checked)} /> 启用</label>
          <label className="full">zip 文件<input type="file" accept=".zip,application/zip" onChange={(e) => setFile(e.target.files?.[0] || null)} /></label>
          <div className="full row">
            <button type="submit" disabled={busy}>{busy ? '上传中…' : '保存补丁'}</button>
            {msg && <span className="hint">{msg}</span>}
          </div>
        </form>
      </section>

      <section className="panel">
        <div className="row"><h2>补丁列表</h2><span className="hint">共 {shown.length} 条{cfg ? '（来自下发配置）' : ''}</span></div>
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>资源编号</th><th>内部 ID</th><th>名称</th><th>版本</th><th>生效时间</th><th>模式</th><th>状态</th><th>说明</th><th>操作</th></tr></thead>
            <tbody>
              {shown.map((p) => (
                <tr key={p.id}>
                  <td><code>{p.code || '-'}</code></td>
                  <td><code>{p.id}</code></td>
                  <td>{p.name}</td>
                  <td>v{p.version}</td>
                  <td>{fmtTime(p.effective_at)}</td>
                  <td>{p.mode === 'force' ? '强制' : '按需'}</td>
                  <td><span className={'status-dot ' + (p.enabled ? 'on' : 'off')} /> {p.enabled ? '启用' : '停用'}</td>
                  <td className="ellipsis" title={p.description}>{p.description || '-'}</td>
                  <td><button className="danger" onClick={() => remove(p.id)}>删除</button></td>
                </tr>
              ))}
              {shown.length === 0 && <tr><td colSpan="9" className="hint">暂无补丁</td></tr>}
            </tbody>
          </table>
        </div>
      </section>

      {cfg && (
        <section className="panel">
          <h2>当前下发配置</h2>
          <p className="hint">生成时间：{fmtTime(cfg.generated_at)} · 建议轮询：{cfg.poll_seconds || 3600} 秒</p>
          <details><summary>查看 JSON</summary><pre className="code-block">{JSON.stringify(cfg, null, 2)}</pre></details>
        </section>
      )}
    </div>
  )
}
