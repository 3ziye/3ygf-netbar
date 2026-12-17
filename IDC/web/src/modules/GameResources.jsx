import { useCallback, useEffect, useState } from 'react'
import { listResources, uploadResource, updateResourceMeta, deleteResource, fileURL } from '../api.js'
import { CATEGORIES } from '../presets.js'

const EMPTY = { kind: 'game', code: '', name: '', version: '1.0.0', lang: '', category: '网吧游戏', target: '', launch_args: '', description: '', icon: '', developer: '', hot: false, file: null }
const KIND_LABELS = { game: '游戏', app: '软件', movie: '影视' }

export default function GameResources() {
  const [resources, setResources] = useState([])
  const [filter, setFilter] = useState('')
  const [form, setForm] = useState({ ...EMPTY })
  const [edit, setEdit] = useState(null)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      const list = await listResources()
      setResources(list.filter((r) => r.kind === 'game' || r.kind === 'app' || r.kind === 'movie'))
    } catch (e) { setMessage('加载失败：' + e.message) }
  }, [])
  useEffect(() => { load() }, [load])

  const shown = resources.filter((r) => !filter || r.kind === filter)

  function set(k, v) { setForm((f) => ({ ...f, [k]: v })) }

  async function upload(event) {
    event.preventDefault()
    const isURL = form.target.trim() !== ''
    if (!isURL && !form.file) { setMessage('请选择文件，或填写网页地址'); return }
    setBusy(true); setMessage('')
    try {
      const fields = { kind: form.kind, code: form.code, name: form.name, lang: form.lang, version: form.version,
        category: form.category, target: form.target, launch_args: form.launch_args,
        description: form.description, icon: form.icon, developer: form.developer,
        hot: form.hot ? '1' : '', launch_type: isURL ? 'url' : '' }
      const res = await uploadResource(fields, isURL ? null : form.file)
      setMessage(`已上传：${res.name}（${res.code || res.id}）`)
      setForm({ ...EMPTY })
      event.target.reset()
      await load()
    } catch (e) { setMessage('上传失败：' + e.message) } finally { setBusy(false) }
  }

  async function remove(id) {
    if (!window.confirm('删除资源 ' + id + '？')) return
    try { await deleteResource(id); setMessage('已删除：' + id); await load() }
    catch (e) { setMessage('删除失败：' + e.message) }
  }

  async function saveEdit() {
    if (!edit) return
    setBusy(true); setMessage('')
    try {
      await updateResourceMeta(edit.id, {
        code: edit.code, name: edit.name, category: edit.category, launch_args: edit.launch_args,
        description: edit.description, icon: edit.icon, developer: edit.developer, hot: edit.hot,
      })
      setMessage(`已更新：${edit.name}`)
      setEdit(null)
      await load()
    } catch (e) { setMessage('更新失败：' + e.message) } finally { setBusy(false) }
  }

  return (
    <div className="module">
      <section className="panel">
        <h2>新增游戏 / 软件</h2>
        <form onSubmit={upload}>
          <div className="grid">
            <label>类型
              <select value={form.kind} onChange={(e) => set('kind', e.target.value)}>
                <option value="game">网吧游戏</option><option value="app">常用软件</option><option value="movie">影视资源</option>
              </select>
            </label>
            <label>资源编号（留空自动生成）<input value={form.code} onChange={(e) => set('code', e.target.value)} placeholder="如 GAME-LOL01 / MOV-HOT001 / WEB-ACT01" /></label>
            <label>名称<input value={form.name} onChange={(e) => set('name', e.target.value)} placeholder="如：英雄联盟" required /></label>
            <label>版本<input value={form.version} onChange={(e) => set('version', e.target.value)} /></label>
            <label>菜单分类
              <select value={form.category} onChange={(e) => set('category', e.target.value)}>
                {CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </label>
            <label>启动参数（file 类型）<input value={form.launch_args} onChange={(e) => set('launch_args', e.target.value)} placeholder="-windowed -noborder" /></label>
            <label>开发商<input value={form.developer} onChange={(e) => set('developer', e.target.value)} /></label>
            <label>图标资源 ID / URL（可选）<input value={form.icon} onChange={(e) => set('icon', e.target.value)} /></label>
            <label className="check"><input type="checkbox" checked={form.hot} onChange={(e) => set('hot', e.target.checked)} /> 显示「热」角标</label>
            <label className="full">游戏详情 / 简介<input value={form.description} onChange={(e) => set('description', e.target.value)} /></label>
            <label className="full">网页地址（填了即网页条目，无需文件）<input value={form.target} onChange={(e) => set('target', e.target.value)} placeholder="https://example.com" /></label>
            <label className="full">安装文件<input type="file" onChange={(e) => set('file', e.target.files?.[0] || null)} /></label>
          </div>
          <button type="submit" disabled={busy}>{busy ? '上传中…' : '上传资源'}</button>
        </form>
      </section>

      <section className="panel">
        <div className="row">
          <h2>资源列表（{shown.length}）</h2>
          <label className="filter">筛选
            <select value={filter} onChange={(e) => setFilter(e.target.value)}>
              <option value="">全部</option><option value="game">网吧游戏</option><option value="app">常用软件</option><option value="movie">影视资源</option>
            </select>
          </label>
          <button onClick={load}>刷新</button>
        </div>
        <table>
          <thead><tr><th>编号</th><th>类型</th><th>名称</th><th>分类</th><th>版本</th><th>打开方式</th><th>启动参数</th><th>热</th><th>操作</th></tr></thead>
          <tbody>
            {shown.map((r) => (
              <tr key={r.id}>
                <td><code>{r.code || '-'}</code></td>
                <td>{KIND_LABELS[r.kind] || r.kind}</td>
                <td>{r.name}</td>
                <td>{r.category || '-'}</td>
                <td>{r.version}</td>
                <td>{r.launch_type === 'url' ? '网页' : '本机'}</td>
                <td><code>{r.launch_args || '-'}</code></td>
                <td>{r.hot ? '🔥' : '-'}</td>
                <td className="ops">
                  <button onClick={() => setEdit({ ...r })}>编辑</button>
                  <button className="danger" onClick={() => remove(r.id)}>删除</button>
                </td>
              </tr>
            ))}
            {shown.length === 0 && <tr><td colSpan="9" className="empty">暂无资源</td></tr>}
          </tbody>
        </table>
      </section>

      {edit && (
        <section className="panel edit-panel">
          <h2>编辑资源：{edit.name}</h2>
          <div className="grid">
            <label>资源编号<input value={edit.code || ''} onChange={(e) => setEdit({ ...edit, code: e.target.value })} placeholder="如 GAME-LOL01" /></label>
            <label>名称<input value={edit.name || ''} onChange={(e) => setEdit({ ...edit, name: e.target.value })} /></label>
            <label>菜单分类
              <select value={edit.category || ''} onChange={(e) => setEdit({ ...edit, category: e.target.value })}>
                {CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </label>
            <label className="full">启动参数<input value={edit.launch_args || ''} onChange={(e) => setEdit({ ...edit, launch_args: e.target.value })} placeholder="-windowed" /></label>
            <label>开发商<input value={edit.developer || ''} onChange={(e) => setEdit({ ...edit, developer: e.target.value })} /></label>
            <label>图标 ID / URL<input value={edit.icon || ''} onChange={(e) => setEdit({ ...edit, icon: e.target.value })} /></label>
            <label className="check"><input type="checkbox" checked={!!edit.hot} onChange={(e) => setEdit({ ...edit, hot: e.target.checked })} /> 热角标</label>
            <label className="full">游戏详情<input value={edit.description || ''} onChange={(e) => setEdit({ ...edit, description: e.target.value })} /></label>
          </div>
          <div className="row">
            <button onClick={saveEdit} disabled={busy}>{busy ? '保存中…' : '保存'}</button>
            <button onClick={() => setEdit(null)}>取消</button>
            <span className="hint">资源编号：{edit.code || '未设置'} · 文件 ID：{edit.id} · <a href={fileURL(edit.id)} target="_blank" rel="noreferrer">查看文件</a></span>
          </div>
        </section>
      )}

      {message && <div className="message">{message}</div>}
    </div>
  )
}
