import { useCallback, useEffect, useState } from 'react'
import {
  listPackages, savePackage, deletePackage,
  listPatches, savePatch, deletePatch,
  listServerUpdates, syncClients,
} from '../api.js'

const TARGETS = { idc: 'IDC', server: '服务端', layer3: '游戏更新', diskless: '无盘', client: '客户端', cashier: '收银端' }
const emptyPkg = { id: '', name: '', target: 'client', version: '', description: '', enabled: true }
const emptyPatch = { code: '', name: '', version: '1', description: '', effective_at: '', mode: 'ondemand', enabled: true }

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
  if (!s) return '-'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN')
}

function fmtSize(n) {
  if (!n) return '-'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

export default function SpecialResources() {
  const [tab, setTab] = useState('package')
  const [packages, setPackages] = useState([])
  const [patches, setPatches] = useState([])
  const [serverUpdates, setServerUpdates] = useState([])
  const [pkgForm, setPkgForm] = useState(emptyPkg)
  const [pkgFile, setPkgFile] = useState(null)
  const [patchForm, setPatchForm] = useState(emptyPatch)
  const [patchFile, setPatchFile] = useState(null)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)

  const load = useCallback(() => {
    listPackages().then(setPackages).catch((e) => setMsg(e.message))
    listPatches().then(setPatches).catch((e) => setMsg(e.message))
    listServerUpdates().then(setServerUpdates).catch(() => {})
  }, [])

  useEffect(() => { load() }, [load])

  // 通过 IDC 签名通道通知在线服务端立即拉取清单：下载新更新包并自动安装，再回报已安装版本。
  async function syncNow() {
    setSyncing(true); setMsg('')
    try {
      const res = await syncClients()
      const results = res.results || []
      if (!results.length) {
        setMsg('同步完成：当前没有在线服务端。服务端每 30 秒自动拉取，上线后约 30 秒内完成自动更新。')
      } else if (!res.synced) {
        setMsg('同步失败：' + results.map((r) => `${r.server_id}（${r.error || '无响应'}）`).join('；'))
      } else {
        const detail = results.map((r) => {
          if (!r.ok) return `${r.server_id} 失败（${r.error || '无响应'}）`
          const d = r.data || {}
          return `${r.server_id} 已同步（新下载 ${d.downloaded ?? 0}）`
        }).join('；')
        setMsg(`已同步到 ${res.synced}/${results.length} 个服务端：${detail}。更新包已在服务端自动安装，可点「刷新」查看已安装版本。`)
        setTimeout(load, 1200)
      }
    } catch (e) { setMsg('同步失败：' + e.message) } finally { setSyncing(false) }
  }

  function setPkg(k, v) { setPkgForm((f) => ({ ...f, [k]: v })) }
  function setPatch(k, v) { setPatchForm((f) => ({ ...f, [k]: v })) }

  async function submitPkg(e) {
    e.preventDefault()
    setMsg('')
    if (!pkgForm.id.trim()) { setMsg('请填写资源 ID（特殊资源唯一标识）'); return }
    if (!pkgForm.name.trim()) { setMsg('请填写名称'); return }
    if (!pkgForm.version.trim()) { setMsg('请填写版本号'); return }
    if (!pkgFile) { setMsg('请选择更新包文件'); return }
    setBusy(true)
    try {
      await savePackage({
        id: pkgForm.id.trim(), name: pkgForm.name, target: pkgForm.target, version: pkgForm.version.trim(),
        description: pkgForm.description, enabled: pkgForm.enabled ? '1' : '0',
      }, pkgFile)
      setPkgForm(emptyPkg); setPkgFile(null); load()
      setMsg('更新包已保存。点击「同步到服务端」或等下次自动同步，服务端会下载并自动安装（仅升级，不降级）。')
    } catch (err) { setMsg(err.message) } finally { setBusy(false) }
  }

  async function removePkg(id) {
    if (!window.confirm(`确认删除更新包 ${id}？`)) return
    try { await deletePackage(id); load() } catch (e) { setMsg(e.message) }
  }

  async function submitPatch(e) {
    e.preventDefault()
    setMsg('')
    if (!patchForm.name.trim()) { setMsg('请填写补丁名称'); return }
    if (!patchFile) { setMsg('请选择 zip 补丁文件'); return }
    setBusy(true)
    try {
      await savePatch({
        code: patchForm.code, name: patchForm.name, version: patchForm.version, description: patchForm.description,
        effective_at: toRFC3339(patchForm.effective_at), mode: patchForm.mode,
        enabled: patchForm.enabled ? '1' : '0',
      }, patchFile)
      setPatchForm(emptyPatch); setPatchFile(null); load()
      setMsg('补丁已保存，客户端patcher下一轮轮询（默认 1 小时）按需下载。')
    } catch (err) { setMsg(err.message) } finally { setBusy(false) }
  }

  async function removePatch(id) {
    if (!window.confirm(`确认删除补丁 ${id}？`)) return
    try { await deletePatch(id); load() } catch (e) { setMsg(e.message) }
  }

  const installed = (u, target) => {
    const t = (u.targets || {})[target]
    return t && t.version ? `v${t.version}` : '-'
  }

  return (
    <div className="module">
      <div className="gm-toolbar">
        <div className="gm-tabs" role="tablist" aria-label="特殊资源">
          <button type="button" role="tab" aria-selected={tab === 'package'} className={'gm-tab' + (tab === 'package' ? ' active' : '')} onClick={() => setTab('package')}>更新包（{packages.length}）</button>
          <button type="button" role="tab" aria-selected={tab === 'patch'} className={'gm-tab' + (tab === 'patch' ? ' active' : '')} onClick={() => setTab('patch')}>客户机补丁（{patches.length}）</button>
          <button type="button" role="tab" aria-selected={tab === 'marketing'} className={'gm-tab' + (tab === 'marketing' ? ' active' : '')} onClick={() => setTab('marketing')}>网吧营销配置</button>
        </div>
        <span className="gm-spacer" />
        <button type="button" onClick={syncNow} disabled={syncing} title="通知在线服务端立即拉取清单，下载并自动安装更新包">{syncing ? '同步中…' : '同步到服务端'}</button>
        <button type="button" className="gm-ghost" onClick={load}>刷新</button>
      </div>
      {msg && <div className="message" role="status">{msg}</div>}

      {tab === 'package' && (
        <>
          <section className="panel">
            <h2>上传更新包（IDC / 服务端 / 游戏更新 / 无盘 / 客户端 / 收银端）</h2>
            <p className="hint">每个更新包都有唯一资源 ID，并按目标端区版本号。上传后同步到服务端，服务端自动下载并把最高版本安装到对应端目录；版本只升不降。zip 包自动解压，其他文件（如 exe）原样保存为 package.bin。</p>
            <form className="form-grid" onSubmit={submitPkg}>
              <label>资源 ID（必填，唯一）<input value={pkgForm.id} onChange={(e) => setPkg('id', e.target.value)} placeholder="如 pkg-client-1.2.3" /></label>
              <label>名称<input value={pkgForm.name} onChange={(e) => setPkg('name', e.target.value)} placeholder="如：客户端 1.2.3 更新包" /></label>
              <label>目标端<select value={pkgForm.target} onChange={(e) => setPkg('target', e.target.value)}>
                {Object.entries(TARGETS).map(([k, v]) => <option key={k} value={k}>{v}（{k}）</option>)}
              </select></label>
              <label>版本号<input value={pkgForm.version} onChange={(e) => setPkg('version', e.target.value)} placeholder="如 1.2.3" /></label>
              <label className="full">说明<input value={pkgForm.description} onChange={(e) => setPkg('description', e.target.value)} placeholder="这个版本包含什么" /></label>
              <label className="checkbox-label"><input type="checkbox" checked={pkgForm.enabled} onChange={(e) => setPkg('enabled', e.target.checked)} /> 启用（停用后不随清单下发）</label>
              <label className="full">更新包文件（zip / exe 等）<input type="file" onChange={(e) => setPkgFile(e.target.files?.[0] || null)} /></label>
              <div className="full row">
                <button type="submit" disabled={busy}>{busy ? '上传中…' : '保存更新包'}</button>
              </div>
            </form>
          </section>

          <section className="panel">
            <div className="row"><h2>更新包列表</h2><span className="hint">共 {packages.length} 个</span></div>
            <div className="table-wrap">
              <table className="data-table">
                <thead><tr><th>资源 ID</th><th>资源编号</th><th>名称</th><th>目标端</th><th>版本</th><th>大小</th><th>状态</th><th>说明</th><th>操作</th></tr></thead>
                <tbody>
                  {packages.map((p) => (
                    <tr key={p.id}>
                      <td><code>{p.id}</code></td>
                      <td><code>{p.code || '-'}</code></td>
                      <td>{p.name}</td>
                      <td>{TARGETS[p.target] || p.target}</td>
                      <td>v{p.version}</td>
                      <td>{fmtSize(p.size)}</td>
                      <td><span className={'status-dot ' + (p.enabled ? 'on' : 'off')} /> {p.enabled ? '启用' : '停用'}</td>
                      <td className="ellipsis" title={p.description}>{p.description || '-'}</td>
                      <td><button className="danger" onClick={() => removePkg(p.id)}>删除</button></td>
                    </tr>
                  ))}
                  {packages.length === 0 && <tr><td colSpan="9" className="hint">暂无更新包</td></tr>}
                </tbody>
              </table>
            </div>
          </section>

          <section className="panel">
            <h2>服务端已安装版本</h2>
            <p className="hint">门店服务端同步后自动安装更新包，并回报各端当前安装的版本。</p>
            <div className="table-wrap">
              <table className="data-table">
                <thead><tr><th>服务端</th>{Object.keys(TARGETS).map((k) => <th key={k}>{TARGETS[k]}</th>)}<th>更新时间</th></tr></thead>
                <tbody>
                  {serverUpdates.map((u) => (
                    <tr key={u.server_id}>
                      <td><code>{u.server_id}</code></td>
                      {Object.keys(TARGETS).map((k) => <td key={k}>{installed(u, k)}</td>)}
                      <td>{fmtTime(u.updated_at)}</td>
                    </tr>
                  ))}
                  {serverUpdates.length === 0 && <tr><td colSpan={Object.keys(TARGETS).length + 2} className="hint">暂无服务端上报</td></tr>}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      {tab === 'patch' && (
        <>
          <section className="panel">
            <h2>上传补丁（zip 压缩包）</h2>
            <p className="hint">补丁打包成 zip 上传，可设预约生效时间。客户端patcher每 1 小时拉一次配置，按生效时间下载解压；顾客机之间 P2P 互传，减少 IDC 请求。</p>
            <form className="form-grid" onSubmit={submitPatch}>
              <label>资源编号（留空自动生成）<input value={patchForm.code} onChange={(e) => setPatch('code', e.target.value)} placeholder="如 PATCH-HOTFIX1" /></label>
              <label>补丁名称<input value={patchForm.name} onChange={(e) => setPatch('name', e.target.value)} placeholder="如：LOL 2.4 更新补丁" /></label>
              <label>版本号<input value={patchForm.version} onChange={(e) => setPatch('version', e.target.value)} /></label>
              <label className="full">资源说明<input value={patchForm.description} onChange={(e) => setPatch('description', e.target.value)} placeholder="这个补丁包含什么、修复了什么" /></label>
              <label>预约生效时间<input type="datetime-local" value={patchForm.effective_at} onChange={(e) => setPatch('effective_at', e.target.value)} /></label>
              <label>生效模式<select value={patchForm.mode} onChange={(e) => setPatch('mode', e.target.value)}>
                <option value="ondemand">按需（ondemand）</option>
                <option value="force">强制（force）</option>
              </select></label>
              <label className="checkbox-label"><input type="checkbox" checked={patchForm.enabled} onChange={(e) => setPatch('enabled', e.target.checked)} /> 启用</label>
              <label className="full">zip 文件<input type="file" accept=".zip,application/zip" onChange={(e) => setPatchFile(e.target.files?.[0] || null)} /></label>
              <div className="full row">
                <button type="submit" disabled={busy}>{busy ? '上传中…' : '保存补丁'}</button>
              </div>
            </form>
          </section>

          <section className="panel">
            <div className="row"><h2>补丁列表</h2><span className="hint">共 {patches.length} 条</span></div>
            <div className="table-wrap">
              <table className="data-table">
                <thead><tr><th>资源编号</th><th>内部 ID</th><th>名称</th><th>版本</th><th>生效时间</th><th>模式</th><th>状态</th><th>说明</th><th>操作</th></tr></thead>
                <tbody>
                  {patches.map((p) => (
                    <tr key={p.id}>
                      <td><code>{p.code || '-'}</code></td>
                      <td><code>{p.id}</code></td>
                      <td>{p.name}</td>
                      <td>v{p.version}</td>
                      <td>{p.effective_at ? fmtTime(p.effective_at) : '立即'}</td>
                      <td>{p.mode === 'force' ? '强制' : '按需'}</td>
                      <td><span className={'status-dot ' + (p.enabled ? 'on' : 'off')} /> {p.enabled ? '启用' : '停用'}</td>
                      <td className="ellipsis" title={p.description}>{p.description || '-'}</td>
                      <td><button className="danger" onClick={() => removePatch(p.id)}>删除</button></td>
                    </tr>
                  ))}
                  {patches.length === 0 && <tr><td colSpan="9" className="hint">暂无补丁</td></tr>}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      {tab === 'marketing' && (
        <section className="panel">
          <h2>网吧营销配置</h2>
          <p className="hint">后续补充：营销活动、广告位与轮播配置将在这里维护，同样按特殊资源 ID 管理并随同步下发。</p>
        </section>
      )}
    </div>
  )
}
