import { Fragment, useCallback, useEffect, useMemo, useState } from 'react'
import {
  listResources, uploadResource, updateResourceMeta, deleteResource, fileURL,
  getMenuTree, saveMenuNode, deleteMenuNode, syncClients,
} from '../api.js'
import { CATEGORIES } from '../presets.js'

// 资源中心合并页：客户端菜单设计 + 游戏资源配置。
// 菜单页签按客户端左栏/内容区的真实样式渲染（所见即所得）；游戏页签沿用客户端卡片样式，
// 新增资源走弹窗。菜单节点仍在 idc_kv（/api/menu），资源仍是 /api/resources，无新增后端接口。

// 客户端左栏 glyph，与 y-client/nbclient/c-ui/renderer/app.js 的 ICONS 同一份 path。
const ICONS = {
  fire: '<path d="M8 1.5c.5 2-1.5 3-1.5 5a3.5 3.5 0 0 0 7 0c0-2.2-2-3.4-2.2-5.2C10.4 2.4 9.3 1.6 8 1.5Z"/><path d="M8 9.2a1.6 1.6 0 0 1-1.4-2.4c.2-.4.6-.7.6-1.2"/>',
  game: '<rect x="1.5" y="4.5" width="13" height="8" rx="2.5"/><path d="M4.5 7v2M3.5 8h2M11 7.5h.01M12.5 9h.01"/>',
  globe: '<circle cx="8" cy="8" r="6"/><path d="M2.5 8h11M8 2c-3.6 3.4-3.6 8.6 0 12M8 2c3.6 3.4 3.6 8.6 0 12"/>',
  tool: '<path d="M10.5 2.2a3.6 3.6 0 0 0-3.2 5.1l-4.1 4.1a1.2 1.2 0 0 0 1.7 1.7l4.1-4.1a3.6 3.6 0 0 0 5.1-3.2l-2 2-1.9-.4-.4-1.9 2-2Z"/>',
  star: '<path d="M8 1.8 9.9 5.7l4.2.6-3 3 .7 4.3L8 11.6l-3.8 2 .7-4.3-3-3 4.2-.6L8 1.8Z"/>',
  office: '<path d="M3.5 2h6l3 3v9h-9V2Z"/><path d="M9.5 2v3h3M5.5 8h5M5.5 10.5h5"/>',
  media: '<rect x="1.5" y="3.5" width="13" height="9" rx="1.5"/><path d="M7 6.2 10.2 8 7 9.8V6.2Z"/>',
  rank: '<path d="M5 2.5h6v3a3 3 0 0 1-6 0v-3Z"/><path d="M5 3.5H3a1.5 1.5 0 0 0 1.8 2.2M11 3.5h2a1.5 1.5 0 0 1-1.8 2.2M8 8.5v2.5M6 13.5h4"/>',
  home: '<path d="M2.2 7.4 8 2.4l5.8 5"/><path d="M4 7v6.2h8V7"/><path d="M6.4 13.2V9.4h3.2v3.8"/>',
  history: '<path d="M8 2.6a5.4 5.4 0 1 1-5.2 6.9"/><path d="M2.2 3.4v3.5h3.5"/><path d="M8 5v3.1l2.3 1.4"/>',
  grid: '<rect x="2.3" y="2.3" width="4.6" height="4.6" rx="1"/><rect x="9.1" y="2.3" width="4.6" height="4.6" rx="1"/><rect x="2.3" y="9.1" width="4.6" height="4.6" rx="1"/><rect x="9.1" y="9.1" width="4.6" height="4.6" rx="1"/>',
}
const ICON_NAMES = ['home', 'history', 'fire', 'rank', 'game', 'globe', 'tool', 'star', 'office', 'media', 'grid']
const TYPE_LABEL = { group: '分组（含二级菜单）', list: '游戏列表', web: '网页' }
const PLATFORM_LABEL = { windows: 'Windows', linux: 'Linux', mac: 'macOS' }
const PLATFORM_NAMES = ['windows', 'linux', 'mac']
const EMPTY_RESOURCE = { kind: 'game', code: '', name: '', version: '1.0.0', lang: '', category: '网吧游戏', platform: 'windows', launch_mode: 'file', target: '', launch_args: '', description: '', icon: '', developer: '', hot: false, file: null }
const PAGE = 60

function sortNodes(list) { return [...(list || [])].sort((a, b) => (Number(a.sort_order) || 0) - (Number(b.sort_order) || 0)) }
function findNode(list, id) {
  for (const n of list || []) {
    if (n.id === id) return n
    const hit = findNode(n.children, id)
    if (hit) return hit
  }
  return null
}
function cloneNode(n) {
  return { ...n, children: undefined, filter_cats: [...(n.filter_cats || [])], game_ids: [...(n.game_ids || [])] }
}
function emptyNode(parentID = '') {
  return { id: '', parent_id: parentID, type: parentID ? 'list' : 'group', label: '', icon: 'game', sort_order: 99, enabled: true, filter_cats: [], game_ids: [], target: '', display_mode: 'browser', display: 'grid' }
}
// 把正在编辑（尚未保存）的节点叠加到树上，左栏/内容区实时反映输入。
function withEdit(tree, editing) {
  if (!editing || !editing.id) return tree
  const walk = (list) => (list || []).map((n) => {
    if (n.id === editing.id) return { ...n, ...editing, children: n.children }
    if (n.children) return { ...n, children: walk(n.children) }
    return n
  })
  return walk(tree)
}

// 资源里的相对图标路径（spider-assets/...）由 idcd 的 /assets/ 路由提供。
function assetURL(p) {
  const s = String(p || '').trim()
  if (!s) return ''
  return /^(https?:\/\/|data:|\/)/i.test(s) ? s : '/assets/' + s.replace(/^\/+/, '')
}
function coverURL(r) { return assetURL(r.icon) || assetURL((r.screenshots || [])[0]) }
function isHot(r) { return !!r.hot || /(热门|hot|热游)/i.test(String(r.name || '')) }

// 与客户端 visibleItems 同口径：指定游戏 ID 优先，其次分类过滤，都不填即全部。
function matchedGames(list, node) {
  const ids = node.game_ids || []
  const cats = node.filter_cats || []
  if (ids.length) { const set = new Set(ids); return list.filter((r) => set.has(r.id)) }
  if (cats.length) return list.filter((r) => cats.includes(r.category || '网吧游戏'))
  return list
}
// 首页（id=home）在客户端是按分类各取头部 3 款、最多 12 款的精选视图。
function featuredGames(list) {
  const per = new Map()
  const out = []
  for (const r of list) {
    if (!r.name) continue
    const c = r.category || '网吧游戏'
    const n = per.get(c) || 0
    if (n >= 3) continue
    per.set(c, n + 1)
    out.push(r)
    if (out.length >= 12) break
  }
  return out
}
function previewFor(node, list) {
  if (!node) return { games: [], note: '' }
  if (node.type === 'web') return { games: [], note: '' }
  if (node.id === 'recent') return { games: [], note: '客户端「最近玩过」取本机点击历史，新机为空。' }
  if (node.id === 'home') return { games: featuredGames(matchedGames(list, node)), note: '首页精选：客户端按分类各取头部游戏展示。' }
  if (node.id === 'hot') return { games: matchedGames(list, node), note: '热门游戏在客户端以排行榜（日/周/月/热搜）展示，分类过滤决定榜单范围。' }
  return { games: matchedGames(list, node), note: '' }
}

function Ico({ name }) {
  const s = String(name || '').trim()
  if (/^https?:\/\//i.test(s)) return <span className="gm-ico"><img src={s} alt="" /></span>
  return <span className="gm-ico"><svg viewBox="0 0 16 16" dangerouslySetInnerHTML={{ __html: ICONS[s] || ICONS.game }} /></span>
}

function GameCard({ r, onClick }) {
  const [broken, setBroken] = useState(false)
  const src = coverURL(r)
  const kindName = r.kind === 'app' ? '软件' : r.kind === 'movie' ? '影视' : '游戏'
  return (
    <button type="button" className="gm-card" onClick={onClick} title={r.name || r.id}>
      {src && !broken
        ? <img className="gm-cover" src={src} alt="" loading="lazy" onError={() => setBroken(true)} />
        : <span className="gm-cover gm-cover-fallback">{(r.name || '?').slice(0, 1)}</span>}
      {isHot(r) && <span className="gm-hot">HOT</span>}
      <span className="gm-card-info">
        <span className="gm-card-name">{r.name || '（未命名）'}</span>
        <span className="gm-card-meta">
          <span className="gm-card-cat">{[r.category || '网吧游戏', PLATFORM_LABEL[r.platform] || ''].filter(Boolean).join(' · ')}</span>
          <span className="gm-card-dev">{r.developer || (r.launch_type === 'url' ? '网页' : kindName)}</span>
        </span>
      </span>
    </button>
  )
}

function AddResourceModal({ cats, onClose, onDone }) {
  const [form, setForm] = useState({ ...EMPTY_RESOURCE })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  function set(k, v) { setForm((f) => ({ ...f, [k]: v })) }

  async function upload(event) {
    event.preventDefault()
    const isURL = form.launch_mode === 'url'
    if (!form.name.trim()) { setErr('请填写名称'); return }
    if (isURL && !form.target.trim()) { setErr('请填写网页地址'); return }
    if (!isURL && !form.file) { setErr('请选择游戏包文件（zip），或把启动方式改为网页游戏'); return }
    setBusy(true); setErr('')
    try {
      const fields = {
        kind: form.kind, code: form.code, name: form.name, lang: form.lang, version: form.version,
        category: form.category, platform: isURL ? '' : form.platform,
        target: isURL ? form.target.trim() : '', launch_args: form.launch_args,
        description: form.description, icon: form.icon, developer: form.developer,
        hot: form.hot ? '1' : '', launch_type: isURL ? 'url' : 'file',
      }
      const res = await uploadResource(fields, isURL ? null : form.file)
      onDone(res)
    } catch (e) { setErr('上传失败：' + e.message); setBusy(false) }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card gm-modal" role="dialog" aria-modal="true" aria-label="上传游戏 / 资源" onClick={(e) => e.stopPropagation()}>
        <button className="about-close" onClick={onClose} aria-label="关闭">&times;</button>
        <h2>上传游戏 / 资源</h2>
        <form onSubmit={upload}>
          <div className="grid">
            <label>类型
              <select value={form.kind} onChange={(e) => set('kind', e.target.value)}>
                <option value="game">网吧游戏</option><option value="app">常用软件</option><option value="movie">影视资源</option>
              </select>
            </label>
            <label>启动方式
              <select value={form.launch_mode} onChange={(e) => set('launch_mode', e.target.value)}>
                <option value="file">桌面游戏（上传本地游戏包）</option>
                <option value="url">网页游戏（填写网址，无需文件）</option>
              </select>
            </label>
            {form.launch_mode !== 'url' && (
              <label>所属平台
                <select value={form.platform} onChange={(e) => set('platform', e.target.value)}>
                  {PLATFORM_NAMES.map((p) => <option key={p} value={p}>{PLATFORM_LABEL[p]}</option>)}
                </select>
              </label>
            )}
            <label>资源编号（留空自动生成）<input value={form.code} onChange={(e) => set('code', e.target.value)} placeholder="如 GAME-LOL01 / WEB-ACT01" /></label>
            <label>名称<input autoFocus value={form.name} onChange={(e) => set('name', e.target.value)} placeholder="如：英雄联盟 / 扫雷" /></label>
            <label>版本<input value={form.version} onChange={(e) => set('version', e.target.value)} /></label>
            <label>菜单分类
              <select value={form.category} onChange={(e) => set('category', e.target.value)}>
                {cats.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </label>
            <label>启动参数（桌面游戏）<input value={form.launch_args} onChange={(e) => set('launch_args', e.target.value)} placeholder="-windowed -noborder" /></label>
            <label>开发商<input value={form.developer} onChange={(e) => set('developer', e.target.value)} /></label>
            <label>图标资源 ID / URL（可选）<input value={form.icon} onChange={(e) => set('icon', e.target.value)} /></label>
            <label className="check"><input type="checkbox" checked={form.hot} onChange={(e) => set('hot', e.target.checked)} /> 显示「热」角标</label>
            <label className="full">游戏详情 / 简介<input value={form.description} onChange={(e) => set('description', e.target.value)} /></label>
            {form.launch_mode === 'url' && (
              <label className="full">网页地址<input value={form.target} onChange={(e) => set('target', e.target.value)} placeholder="https://example.com" /></label>
            )}
            {form.launch_mode !== 'url' && (
              <label className="full">游戏包文件（zip：桌面游戏执行程序 + 配置文件）<input type="file" accept=".zip,.7z,.rar" onChange={(e) => set('file', e.target.files?.[0] || null)} /></label>
            )}
          </div>
          {err && <div className="gm-err">{err}</div>}
          <div className="row gm-form-actions">
            <button type="submit" disabled={busy}>{busy ? '上传中…' : '上传到 IDC'}</button>
            <button type="button" className="gm-ghost" onClick={onClose}>取消</button>
          </div>
        </form>
      </div>
    </div>
  )
}

export default function GamesMenu() {
  const [tab, setTab] = useState('menu')
  const [tree, setTree] = useState([])
  const [nodes, setNodes] = useState([])
  const [resources, setResources] = useState([])
  const [activeTop, setActiveTop] = useState('')
  const [activeSub, setActiveSub] = useState('')
  const [editing, setEditing] = useState(null)
  const [creating, setCreating] = useState(false)
  const [gameEdit, setGameEdit] = useState(null)
  const [addOpen, setAddOpen] = useState(false)
  const [q, setQ] = useState('')
  const [kind, setKind] = useState('')
  const [cat, setCat] = useState('')
  const [plat, setPlat] = useState('')
  const [limit, setLimit] = useState(PAGE)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [syncing, setSyncing] = useState(false)

  const reloadMenu = useCallback(async () => {
    const data = await getMenuTree()
    setTree(data.tree)
    setNodes(data.nodes)
    return data
  }, [])
  const loadResources = useCallback(async () => {
    try {
      const list = await listResources()
      setResources(list.filter((r) => r.kind === 'game' || r.kind === 'app' || r.kind === 'movie'))
    } catch (e) { setMessage('加载资源失败：' + e.message) }
  }, [])

  useEffect(() => {
    loadResources()
    reloadMenu().then((data) => {
      const first = sortNodes(data.tree)[0]
      if (first) { setActiveTop(first.id); setActiveSub(sortNodes(first.children || [])[0]?.id || ''); setEditing(cloneNode(first)) }
    }).catch((e) => setMessage('加载菜单失败：' + e.message))
  }, [loadResources, reloadMenu])

  function editNode(node) { setCreating(false); setEditing(cloneNode(node)) }
  function selectTopNode(node) {
    setActiveTop(node.id)
    setActiveSub(sortNodes(node.children || [])[0]?.id || '')
    editNode(node)
  }
  function selectTop(id) { const n = findNode(tree, id); if (n) selectTopNode(n) }
  function selectSub(id) { const n = findNode(tree, id); if (n) { setActiveSub(id); editNode(n) } }

  // 正在编辑的节点实时叠加到预览树上（所见即所得）；新建节点以「新」占位项挂在末尾。
  const editTree = useMemo(() => withEdit(tree, creating ? null : editing), [tree, editing, creating])
  const roots = useMemo(() => sortNodes(editTree), [editTree])
  const ghostTop = creating && editing && !editing.parent_id ? editing : null
  const top = ghostTop || roots.find((n) => n.id === activeTop) || roots[0] || null
  const children = sortNodes(top?.children || [])
  const ghostChild = creating && editing && editing.parent_id && top && editing.parent_id === top.id ? editing : null
  const subNode = !ghostChild && top?.type === 'group' ? (children.find((c) => c.id === activeSub) || children[0] || null) : null
  const previewNode = ghostChild || subNode || top

  const liveResources = useMemo(() => (gameEdit ? resources.map((r) => (r.id === gameEdit.id ? { ...r, ...gameEdit } : r)) : resources), [resources, gameEdit])
  const preview = useMemo(() => previewFor(previewNode, liveResources), [previewNode, liveResources])
  const previewShown = preview.games.slice(0, 24)

  const catStats = useMemo(() => {
    const m = new Map()
    for (const r of resources) { const c = r.category || '网吧游戏'; m.set(c, (m.get(c) || 0) + 1) }
    return [...m.entries()].sort((a, b) => b[1] - a[1])
  }, [resources])
  function catOptions(current) {
    const out = []
    for (const c of [current, ...catStats.map(([n]) => n), ...CATEGORIES]) if (c && !out.includes(c)) out.push(c)
    return out
  }
  const chipCats = [...catStats, ...((editing?.filter_cats || []).filter((c) => !catStats.some(([n]) => n === c)).map((c) => [c, 0]))]

  const filtered = useMemo(() => {
    const needle = q.trim().toLowerCase()
    return resources.filter((r) => {
      if (kind && r.kind !== kind) return false
      if (cat && (r.category || '网吧游戏') !== cat) return false
      if (plat && (r.platform || '') !== plat) return false
      return !needle || `${r.name || ''} ${r.code || ''} ${r.category || ''} ${r.platform || ''} ${r.developer || ''}`.toLowerCase().includes(needle)
    })
  }, [resources, q, kind, cat, plat])
  useEffect(() => { setLimit(PAGE) }, [q, kind, cat, plat])
  const shownGames = filtered.slice(0, limit)

  function set(k, v) { setEditing((e) => ({ ...e, [k]: v })) }
  function toggleCat(c) {
    setEditing((e) => {
      const cur = e.filter_cats || []
      return { ...e, filter_cats: cur.includes(c) ? cur.filter((x) => x !== c) : [...cur, c] }
    })
  }
  function setGame(patch) { setGameEdit((g) => ({ ...g, ...patch })) }

  function startNewTop() { setCreating(true); setEditing(emptyNode('')) }
  function startNewChild() { if (top) { setCreating(true); setEditing(emptyNode(top.id)) } }
  function cancelEdit() {
    setCreating(false)
    if (editing && !creating) {
      const n = findNode(tree, editing.id)
      if (n) { editNode(n); return }
    }
    const n = findNode(tree, activeTop) || sortNodes(tree)[0]
    if (n) selectTopNode(n)
    else setEditing(null)
  }

  async function saveNode() {
    if (!editing) return
    const id = editing.id.trim()
    const label = editing.label.trim()
    if (!id) { setMessage('保存失败：请填写节点 ID'); return }
    if (!label) { setMessage('保存失败：请填写显示名称'); return }
    if (creating && nodes.some((n) => n.id === id)) { setMessage(`保存失败：节点 ID「${id}」已存在`); return }
    setBusy(true); setMessage('')
    try {
      await saveMenuNode({ ...editing, id, label, sort_order: Number(editing.sort_order) || 0 })
      const data = await reloadMenu()
      setMessage(`已保存菜单节点：${label}（点「同步到客户端」立即生效，否则 30 秒内自动同步）`)
      const saved = findNode(data.tree, id)
      if (saved) {
        if (saved.parent_id) { setActiveTop(saved.parent_id); setActiveSub(saved.id); editNode(saved) }
        else selectTopNode(saved)
      }
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  async function removeNode() {
    if (!editing || creating) return
    const id = editing.id
    if (!window.confirm(`删除节点 ${id} 及其所有子节点？`)) return
    setBusy(true); setMessage('')
    try {
      await deleteMenuNode(id)
      const data = await reloadMenu()
      const parent = editing.parent_id ? findNode(data.tree, editing.parent_id) : null
      const next = parent || sortNodes(data.tree)[0]
      if (next) selectTopNode(next)
      else { setEditing(null); setCreating(false); setActiveTop(''); setActiveSub('') }
      setMessage('已删除菜单节点：' + id)
    } catch (e) { setMessage('删除失败：' + e.message) } finally { setBusy(false) }
  }

  async function saveGame() {
    if (!gameEdit) return
    const { id, code, name, category, platform, launch_args, description, icon, developer, hot } = gameEdit
    setBusy(true); setMessage('')
    try {
      await updateResourceMeta(id, { code, name, category, platform, launch_args, description, icon, developer, hot: !!hot })
      setResources((list) => list.map((r) => (r.id === id ? { ...r, ...gameEdit } : r)))
      setMessage(`已更新资源：${name}`)
      setGameEdit(null)
    } catch (e) { setMessage('更新失败：' + e.message) } finally { setBusy(false) }
  }

  async function removeGame() {
    if (!gameEdit) return
    if (!window.confirm(`删除资源 ${gameEdit.name || gameEdit.id}（${gameEdit.id}）？`)) return
    setBusy(true); setMessage('')
    try {
      await deleteResource(gameEdit.id)
      setResources((list) => list.filter((r) => r.id !== gameEdit.id))
      setGameEdit(null)
      setMessage('已删除资源：' + gameEdit.id)
    } catch (e) { setMessage('删除失败：' + e.message) } finally { setBusy(false) }
  }

  function openGame(r) {
    setGameEdit({ ...r, category: r.category || '网吧游戏' })
    setTab('games')
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  async function onUploaded(res) {
    setAddOpen(false)
    setMessage(`已新增资源：${res.name}（${res.code || res.id}）`)
    await loadResources()
    setTab('games')
  }

  // 通过 IDC 签名通道通知所有在线服务端立即拉取 manifest；客户端在 guardiand 缓存（30s）过期后刷新。
  async function syncNow() {
    setSyncing(true); setMessage('')
    try {
      const res = await syncClients()
      const results = res.results || []
      if (!results.length) {
        setMessage('同步完成：当前没有在线服务端。服务端每 30 秒自动拉取，上线后客户端约 30 秒内更新。')
      } else if (!res.synced) {
        setMessage('同步失败：' + results.map((r) => `${r.server_id}（${r.error || '无响应'}）`).join('；'))
      } else {
        const detail = results.map((r) => {
          if (!r.ok) return `${r.server_id} 失败（${r.error || '无响应'}）`
          const d = r.data || {}
          return `${r.server_id} 已同步（新下载 ${d.downloaded ?? 0}，资源 ${d.resources ?? '?'}）`
        }).join('；')
        setMessage(`已同步到 ${res.synced}/${results.length} 个服务端：${detail}。客户端约 30 秒内刷新。`)
      }
    } catch (e) { setMessage('同步失败：' + e.message) } finally { setSyncing(false) }
  }

  const savedNode = !creating && editing ? findNode(tree, editing.id) : null
  const editingIsTop = editing && !editing.parent_id
  const rows = roots.length

  const sidePanel = (
    <aside className="gm-client gm-side-panel">
      <div className="gm-pane-title"><span>客户端左侧菜单</span><span>所见即所得</span></div>
      <nav className="gm-side" aria-label="客户端左侧菜单预览">
        {roots.map((n) => {
          const isActive = !!top && n.id === top.id && !ghostTop
          const isEditingThis = !!editing && !creating && editing.id === n.id
          const showSubs = isActive && n.type === 'group'
          const kids = showSubs ? sortNodes(n.children || []) : []
          return (
            <Fragment key={n.id}>
              <button type="button" className={'gm-side-item' + (isActive ? ' active' : '') + (n.enabled === false ? ' off' : '')} onClick={() => selectTop(n.id)}>
                <span className="gm-side-icon"><Ico name={n.icon} /></span>
                <span className="gm-side-label">{n.label || '（未命名）'}</span>
                {isEditingThis && <span className="gm-side-tag">编辑中</span>}
                {n.enabled === false && <span className="gm-side-tag">停用</span>}
              </button>
              {showSubs && (
                <div className="gm-side-subs" role="group" aria-label={`${n.label || '分组'}的子类`}>
                  {kids.map((c) => {
                    const subActive = !!previewNode && previewNode.id === c.id && !ghostChild
                    const subEditing = !!editing && !creating && editing.id === c.id
                    return (
                      <button type="button" key={c.id} className={'gm-side-sub' + (subActive ? ' active' : '') + (c.enabled === false ? ' off' : '')} onClick={() => selectSub(c.id)}>
                        <span className="gm-side-label">{c.label || '（未命名）'}</span>
                        {subEditing && <span className="gm-side-tag">编辑中</span>}
                        {c.enabled === false && <span className="gm-side-tag">停用</span>}
                      </button>
                    )
                  })}
                  {ghostChild && (
                    <button type="button" className="gm-side-sub active" title="新子类（未保存）">
                      <span className="gm-side-label">{ghostChild.label || '新子类'}</span>
                      <span className="gm-side-tag">新</span>
                    </button>
                  )}
                  {kids.length === 0 && !ghostChild && <p className="gm-side-sub-empty">暂无子类</p>}
                  {!creating && <button type="button" className="gm-side-sub-add" onClick={startNewChild}>＋ 添加子类</button>}
                </div>
              )}
            </Fragment>
          )
        })}
        {ghostTop && (
          <button type="button" className={'gm-side-item active' + (ghostTop.enabled === false ? ' off' : '')} title="新菜单（未保存）">
            <span className="gm-side-icon"><Ico name={ghostTop.icon} /></span>
            <span className="gm-side-label">{ghostTop.label || '新菜单'}</span>
            <span className="gm-side-tag">新</span>
          </button>
        )}
        {rows === 0 && !ghostTop && <p className="gm-side-empty">暂无一级菜单</p>}
      </nav>
      <button type="button" className="gm-add-side" onClick={startNewTop}>＋ 添加一级菜单</button>
    </aside>
  )

  const pills = top?.type === 'group' && (children.length > 0 || ghostChild) ? (
    <div className="gm-pills" role="tablist" aria-label="二级菜单">
      {children.map((c) => (
        <button type="button" key={c.id} className={'gm-pill' + (previewNode && previewNode.id === c.id && !ghostChild ? ' active' : '') + (c.enabled === false ? ' off' : '')} onClick={() => selectSub(c.id)}>
          {c.label || '（未命名）'}{c.enabled === false ? ' · 停用' : ''}
        </button>
      ))}
      {ghostChild && <button type="button" className="gm-pill active">{ghostChild.label || '新菜单'}</button>}
    </div>
  ) : null

  const nodeForm = editing && (
    <section className="panel edit-panel">
      <div className="row">
        <h2>{creating ? (editing.parent_id ? '新增二级菜单' : '新增一级菜单') : (editing.parent_id ? '编辑二级菜单' : '编辑一级菜单')}：{editing.label || '未命名'}</h2>
        {!creating && savedNode && <button type="button" className="danger" onClick={removeNode} disabled={busy}>删除节点</button>}
      </div>
      <div className="grid">
        <label>显示名称<input value={editing.label || ''} onChange={(e) => set('label', e.target.value)} placeholder="如：热门游戏" /></label>
        <label>节点 ID<input value={editing.id || ''} onChange={(e) => set('id', e.target.value)} disabled={!creating} placeholder="如 hot_games / hot_action" /></label>
        <label>类型
          <select value={editing.type} onChange={(e) => set('type', e.target.value)}>
            {Object.entries(TYPE_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
        </label>
        <label>排序<input type="number" value={editing.sort_order} onChange={(e) => set('sort_order', Number(e.target.value))} /></label>
        {editing.type !== 'web' && (
          <label>展现形式
            <select value={editing.display || 'grid'} onChange={(e) => set('display', e.target.value)}>
              <option value="grid">游戏卡片网格</option>
              <option value="rank">分类排行榜</option>
            </select>
          </label>
        )}
        {editing.type === 'web' && (
          <label>打开方式
            <select value={editing.display_mode || 'browser'} onChange={(e) => set('display_mode', e.target.value)}>
              <option value="browser">系统浏览器打开</option>
              <option value="iframe">内容区展示入口</option>
            </select>
          </label>
        )}
        <label className="check"><input type="checkbox" checked={editing.enabled !== false} onChange={(e) => set('enabled', e.target.checked)} /> 启用（停用后左栏不显示）</label>
        <div className="gm-field full">
          <span>图标（与客户端左栏同一套 SVG；保留图片地址时按图片渲染）</span>
          <div className="gm-icon-picker">
            {ICON_NAMES.map((n) => (
              <button type="button" key={n} className={'gm-icon-opt' + (editing.icon === n ? ' active' : '')} title={n} aria-label={'图标 ' + n} onClick={() => set('icon', n)}><Ico name={n} /></button>
            ))}
            {editing.icon && !ICONS[editing.icon] && (
              <span className="gm-icon-cur" title={editing.icon}><Ico name={editing.icon} /><em>自定义图片</em></span>
            )}
          </div>
        </div>
        {editing.type === 'list' && (
          <>
            <div className="gm-field full">
              <span>按分类过滤（点选即生效，可多选；不选则展示全部游戏）</span>
              <div className="gm-chips">
                {chipCats.map(([c, count]) => (
                  <button type="button" key={c} className={'gm-chip' + ((editing.filter_cats || []).includes(c) ? ' active' : '')} onClick={() => toggleCat(c)}>{c}<em>{count}</em></button>
                ))}
              </div>
            </div>
            <label className="full">指定游戏 ID（逗号分隔，填写后优先于分类）
              <input value={(editing.game_ids || []).join('，')} onChange={(e) => set('game_ids', e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean))} placeholder="如 game_xxx，game_yyy" />
            </label>
          </>
        )}
        {editing.type === 'web' && (
          <label className="full">网页地址<input value={editing.target || ''} onChange={(e) => set('target', e.target.value)} placeholder="https://www.example.com" /></label>
        )}
      </div>
      <div className="row gm-form-actions">
        <button type="button" onClick={saveNode} disabled={busy}>{busy ? '保存中…' : '保存节点'}</button>
        <button type="button" className="gm-ghost" onClick={cancelEdit} disabled={busy}>取消</button>
        {editingIsTop && editing.type === 'group' && !creating && savedNode && (
          <button type="button" className="gm-ghost" onClick={startNewChild}>＋ 添加子菜单</button>
        )}
        {creating && <span className="hint">保存后写入 IDC 菜单树；点「同步到客户端」立即推送（否则 30 秒内自动同步）。</span>}
      </div>
    </section>
  )

  const previewPanel = (
    <section className="panel gm-client gm-preview-panel">
      <div className="row">
        <h2>{previewNode?.label || '菜单内容'} {previewNode && <span className="gm-type-pill">{TYPE_LABEL[previewNode.type] || previewNode.type}</span>}</h2>
        <span className="hint">客户端内容区 · 所见即所得</span>
      </div>
      {pills}
      {top?.type === 'group' && children.length === 0 && !ghostChild && (
        <p className="gm-note">该分组还没有二级菜单：点击上方「＋ 添加子菜单」创建。</p>
      )}
      {previewNode?.type === 'web' ? (
        <div className="gm-web-card">
          <div className="gm-web-title">网页入口</div>
          <div className="gm-web-url">{previewNode.target || '（未填写网页地址）'}</div>
          <div className="gm-web-mode">{(previewNode.display_mode || 'browser') === 'iframe' ? '客户端内容区展示入口，点击后内嵌打开' : '点击后在系统浏览器打开'}</div>
        </div>
      ) : (
        <>
          {preview.note && <p className="gm-note">{preview.note}</p>}
          {previewShown.length > 0 ? (
            <>
              <div className="gm-cards">
                {previewShown.map((r) => <GameCard key={r.id} r={r} onClick={() => openGame(r)} />)}
              </div>
              <p className="gm-count">{preview.games.length > previewShown.length ? `共匹配 ${preview.games.length} 款，此处展示前 ${previewShown.length} 款` : `共匹配 ${preview.games.length} 款`} · 点击卡片到「游戏配置」编辑</p>
            </>
          ) : (
            <p className="gm-empty">{previewNode?.id === 'recent' ? '最近玩过由客户端本机记录生成，新机为空。' : previewNode ? '没有匹配到游戏：可在上方选择分类或指定游戏 ID。' : '从左侧选择一个菜单项开始设计。'}</p>
          )}
        </>
      )}
    </section>
  )

  const menuTab = (
    <div className="gm-menu-layout">
      {sidePanel}
      <div className="gm-main">
        {nodeForm}
        {previewPanel}
      </div>
    </div>
  )

  const gamesTab = (
    <>
      {gameEdit && (
        <section className="panel edit-panel">
          <div className="row">
            <h2>编辑资源：{gameEdit.name || gameEdit.id}</h2>
            <button type="button" className="danger" onClick={removeGame} disabled={busy}>删除资源</button>
          </div>
          <div className="grid">
            <label>资源编号<input value={gameEdit.code || ''} onChange={(e) => setGame({ code: e.target.value })} placeholder="如 GAME-LOL01" /></label>
            <label>名称<input value={gameEdit.name || ''} onChange={(e) => setGame({ name: e.target.value })} /></label>
            <label>菜单分类
              <select value={gameEdit.category || ''} onChange={(e) => setGame({ category: e.target.value })}>
                {catOptions(gameEdit.category).map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </label>
            <label>所属平台
              <select value={gameEdit.platform || ''} onChange={(e) => setGame({ platform: e.target.value })}>
                <option value="">网页 / 不限</option>
                {PLATFORM_NAMES.map((p) => <option key={p} value={p}>{PLATFORM_LABEL[p]}</option>)}
              </select>
            </label>
            <label>启动参数<input value={gameEdit.launch_args || ''} onChange={(e) => setGame({ launch_args: e.target.value })} placeholder="-windowed" /></label>
            <label>开发商<input value={gameEdit.developer || ''} onChange={(e) => setGame({ developer: e.target.value })} /></label>
            <label>图标 ID / URL<input value={gameEdit.icon || ''} onChange={(e) => setGame({ icon: e.target.value })} /></label>
            <label className="check"><input type="checkbox" checked={!!gameEdit.hot} onChange={(e) => setGame({ hot: e.target.checked })} /> 显示「热」角标</label>
            <label className="full">游戏详情 / 简介<textarea rows="3" value={gameEdit.description || ''} onChange={(e) => setGame({ description: e.target.value })} /></label>
          </div>
          <div className="row gm-form-actions">
            <button type="button" onClick={saveGame} disabled={busy}>{busy ? '保存中…' : '保存'}</button>
            <button type="button" className="gm-ghost" onClick={() => setGameEdit(null)}>取消</button>
            <span className="hint">文件 ID：{gameEdit.id} · <a href={fileURL(gameEdit.id)} target="_blank" rel="noreferrer">查看文件</a></span>
          </div>
        </section>
      )}
      <section className="panel gm-client gm-res-panel">
        <div className="row">
          <h2>资源列表（{filtered.length} / {resources.length}）</h2>
          <label className="filter">搜索<input value={q} onChange={(e) => setQ(e.target.value)} placeholder="名称 / 编号 / 分类 / 开发商" /></label>
          <label className="filter">类型
            <select value={kind} onChange={(e) => setKind(e.target.value)}>
              <option value="">全部</option><option value="game">游戏</option><option value="app">软件</option><option value="movie">影视</option>
            </select>
          </label>
          <label className="filter">分类
            <select value={cat} onChange={(e) => setCat(e.target.value)}>
              <option value="">全部</option>
              {catStats.map(([c, n]) => <option key={c} value={c}>{c}（{n}）</option>)}
            </select>
          </label>
          <label className="filter">平台
            <select value={plat} onChange={(e) => setPlat(e.target.value)}>
              <option value="">全部</option>
              {PLATFORM_NAMES.map((p) => <option key={p} value={p}>{PLATFORM_LABEL[p]}</option>)}
            </select>
          </label>
        </div>
        {shownGames.length > 0 ? (
          <div className="gm-cards">
            {shownGames.map((r) => <GameCard key={r.id} r={r} onClick={() => setGameEdit({ ...r, category: r.category || '网吧游戏' })} />)}
          </div>
        ) : (
          <p className="gm-empty">{resources.length === 0 ? '暂无资源，点击右上角「＋ 上传游戏 / 资源」上传。' : '没有匹配的资源，调整搜索或筛选条件。'}</p>
        )}
        {filtered.length > limit && (
          <div className="row gm-more-row">
            <button type="button" className="gm-more" onClick={() => setLimit(limit + PAGE)}>显示更多（还剩 {filtered.length - limit} 款）</button>
          </div>
        )}
      </section>
    </>
  )

  return (
    <div className="module gm">
      <div className="gm-toolbar">
        <div className="gm-tabs" role="tablist" aria-label="资源中心">
          <button type="button" role="tab" aria-selected={tab === 'menu'} className={'gm-tab' + (tab === 'menu' ? ' active' : '')} onClick={() => setTab('menu')}>菜单设计</button>
          <button type="button" role="tab" aria-selected={tab === 'games'} className={'gm-tab' + (tab === 'games' ? ' active' : '')} onClick={() => setTab('games')}>游戏配置（{resources.length}）</button>
        </div>
        <span className="gm-spacer" />
        <button type="button" onClick={syncNow} disabled={syncing} title="把当前菜单与资源配置推送到在线服务端，客户端约 30 秒内刷新">{syncing ? '同步中…' : '同步到客户端'}</button>
        <button type="button" onClick={() => setAddOpen(true)} title="上传桌面游戏（Windows/Linux/macOS 本地游戏包）或网页游戏">＋ 上传游戏 / 资源</button>
        <button type="button" className="gm-ghost" onClick={() => { loadResources(); reloadMenu().catch((e) => setMessage('加载菜单失败：' + e.message)) }}>刷新</button>
      </div>
      {message && <div className="message" role="status">{message}</div>}
      {tab === 'menu' ? menuTab : gamesTab}
      {addOpen && <AddResourceModal cats={catOptions('')} onClose={() => setAddOpen(false)} onDone={onUploaded} />}
    </div>
  )
}
