import { useEffect, useState } from 'react'
import { getConfig, listResources, updateResourceMeta, getMenuTree, saveMenuNode, deleteMenuNode } from '../api.js'
import { DEFAULT_LAYOUT, CATEGORIES } from '../presets.js'
import ClientPreview from '../ClientPreview.jsx'

// Menu list: IDC menu tree (top-level + submenus) plus game resource entry editing.
// Three top-level menu kinds: group (holds submenus), list (direct game list), web (web page).
// Menus live in the idc_kv table (one row per node) and reach clients via manifest → portald → guardiand.

const TYPE_LABEL = { group: '分组（含二级菜单）', list: '游戏列表', web: '网页' }
const ICONS = ['game', 'fire', 'globe', 'tool']

function emptyNode(parentID = '') {
  return {
    id: '', parent_id: parentID, type: parentID ? 'list' : 'group', label: '',
    icon: 'game', sort_order: 99, enabled: true,
    filter_cats: [], game_ids: [], target: '', display_mode: 'browser', display: 'grid',
  }
}

export default function MenuEditor() {
  const [layout, setLayout] = useState(() => cloneLayout())
  const [tree, setTree] = useState([])
  const [nodes, setNodes] = useState([])
  const [editing, setEditing] = useState(null)
  const [entries, setEntries] = useState([])
  const [selected, setSelected] = useState(null)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  function cloneLayout() { return JSON.parse(JSON.stringify(DEFAULT_LAYOUT)) }

  async function reloadMenu() {
    const data = await getMenuTree()
    setTree(data.tree)
    setNodes(data.nodes)
  }

  useEffect(() => {
    getConfig('layout').then((v) => { if (v) setLayout({ ...cloneLayout(), ...v }) }).catch(() => {})
    listResources().then((list) => setEntries(list.filter((r) => r.kind === 'game' || r.kind === 'app' || r.kind === 'movie'))).catch((e) => setMessage(e.message))
    reloadMenu().catch((e) => setMessage(e.message))
  }, [])

  async function saveNode() {
    if (!editing) return
    setBusy(true); setMessage('')
    try {
      await saveMenuNode(editing)
      await reloadMenu()
      setMessage(`已保存菜单节点：${editing.label}`)
      setEditing(null)
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  async function removeNode(id) {
    if (!window.confirm(`删除节点 ${id} 及其所有子节点？`)) return
    setBusy(true); setMessage('')
    try {
      await deleteMenuNode(id)
      await reloadMenu()
      setEditing(null)
      setMessage('已删除菜单节点')
    } catch (e) { setMessage('删除失败：' + e.message) } finally { setBusy(false) }
  }

  async function saveEntry() {
    if (!selected) return
    setBusy(true); setMessage('')
    try {
      await updateResourceMeta(selected.id, {
        code: selected.code, name: selected.name, category: selected.category, launch_args: selected.launch_args,
        description: selected.description, icon: selected.icon, developer: selected.developer, hot: selected.hot,
      })
      setMessage(`已更新菜单项：${selected.name}`)
      setEntries((list) => list.map((r) => r.id === selected.id ? { ...r, ...selected } : r))
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  function renderNode(node, depth = 0) {
    const childCount = node.children?.length || 0
    return (
      <div key={node.id}>
        <div className="menu-tree-row" style={{ paddingLeft: depth * 18 }}>
          <span className="menu-tree-icon">{node.icon === 'fire' ? '🔥' : node.icon === 'globe' ? '🌐' : node.icon === 'tool' ? '🛠' : '🎮'}</span>
          <span className="menu-tree-label">{node.label}</span>
          <span className="menu-tree-cat">{TYPE_LABEL[node.type] || node.type}</span>
          <span className="menu-tree-count">{node.type === 'web' ? node.target : `${childCount || node.filter_cats?.length || 0} 项`}</span>
          <button type="button" onClick={() => setEditing({ ...node, filter_cats: [...(node.filter_cats || [])], game_ids: [...(node.game_ids || [])], children: undefined })}>编辑</button>
          <button type="button" onClick={() => setEditing(emptyNode(node.id))}>+ 二级</button>
          <button type="button" className="danger" onClick={() => removeNode(node.id)}>删除</button>
        </div>
        {(node.children || []).map((c) => renderNode(c, depth + 1))}
      </div>
    )
  }

  return (
    <div className="module two-col">
      <div className="module-main">
        <section className="panel">
          <div className="row">
            <h2>菜单树（一级菜单 / 二级菜单）</h2>
            <button type="button" onClick={() => setEditing(emptyNode())}>+ 添加一级菜单</button>
            <button type="button" onClick={reloadMenu}>重新加载</button>
          </div>
          <p className="hint">一级菜单三种形态：分组（下挂二级菜单 → 游戏列表）、直接游戏列表、网页。修改保存后 portald 每 30 秒同步，或调 POST /api/sync 立即生效。</p>
          <div className="menu-tree">
            {tree.map((n) => renderNode(n))}
            {tree.length === 0 && <p className="hint">菜单树为空，请添加一级菜单。</p>}
          </div>
        </section>

        {editing && (
          <section className="panel edit-panel">
            <h2>{editing.parent_id ? '编辑二级菜单' : '编辑一级菜单'}：{editing.label || '新建'}</h2>
            <div className="grid">
              <label>节点 ID<input value={editing.id} onChange={(e) => setEditing({ ...editing, id: e.target.value })} placeholder="如 hot_games / hot_action" disabled={nodes.some((n) => n.id === editing.id) && !!editing.label} /></label>
              <label>显示名称<input value={editing.label} onChange={(e) => setEditing({ ...editing, label: e.target.value })} /></label>
              <label>类型
                <select value={editing.type} onChange={(e) => setEditing({ ...editing, type: e.target.value })}>
                  {Object.entries(TYPE_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
                </select>
              </label>
              <label>图标
                <select value={editing.icon} onChange={(e) => setEditing({ ...editing, icon: e.target.value })}>
                  {ICONS.map((i) => <option key={i} value={i}>{i}</option>)}
                </select>
              </label>
              {editing.type !== 'web' && (
                <label>展现形式
                  <select value={editing.display || 'grid'} onChange={(e) => setEditing({ ...editing, display: e.target.value })}>
                    <option value="grid">游戏卡片网格</option>
                    <option value="rank">分类排行榜</option>
                  </select>
                </label>
              )}
              <label>排序<input type="number" value={editing.sort_order} onChange={(e) => setEditing({ ...editing, sort_order: Number(e.target.value) })} /></label>
              <label className="check"><input type="checkbox" checked={!!editing.enabled} onChange={(e) => setEditing({ ...editing, enabled: e.target.checked })} /> 启用</label>
              {editing.type === 'list' && (
                <>
                  <label className="full">游戏分类过滤（逗号分隔，如 动作,射击）<input value={(editing.filter_cats || []).join('，')} onChange={(e) => setEditing({ ...editing, filter_cats: e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean) })} /></label>
                  <label className="full">指定游戏 ID（逗号分隔，优先于分类）<input value={(editing.game_ids || []).join('，')} onChange={(e) => setEditing({ ...editing, game_ids: e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean) })} /></label>
                </>
              )}
              {editing.type === 'web' && (
                <>
                  <label className="full">网页地址<input value={editing.target} onChange={(e) => setEditing({ ...editing, target: e.target.value })} placeholder="https://www.4399.com" /></label>
                  <label>显示方式
                    <select value={editing.display_mode} onChange={(e) => setEditing({ ...editing, display_mode: e.target.value })}>
                      <option value="iframe">内容区展示入口</option>
                      <option value="browser">系统浏览器打开</option>
                    </select>
                  </label>
                </>
              )}
            </div>
            <div className="row">
              <button onClick={saveNode} disabled={busy}>{busy ? '保存中…' : '保存节点'}</button>
              <button onClick={() => setEditing(null)}>取消</button>
            </div>
          </section>
        )}

        <section className="panel">
          <div className="row"><h2>游戏列表（{entries.length}）</h2><span className="hint">点选一项编辑详情与启动参数</span></div>
          <div className="menu-entries">
            {entries.map((e) => (
              <div className={'menu-entry' + (selected?.id === e.id ? ' selected' : '')} key={e.id} onClick={() => setSelected({ ...e })}>
                <span className="menu-entry-icon" style={{ background: e.icon ? 'transparent' : undefined }}>{e.name?.slice(0, 1)}</span>
                <div className="menu-entry-info">
                  <div className="menu-entry-name">{e.name} {e.hot && <span className="inline-hot">热</span>}</div>
                  <div className="menu-entry-meta">{e.code ? `${e.code} · ` : ''}{e.category || '网吧游戏'} · v{e.version || '1'} · {e.launch_type === 'url' ? '网页' : '本机'}</div>
                </div>
              </div>
            ))}
            {entries.length === 0 && <p className="hint">暂无游戏条目，请先在「游戏资源」添加。</p>}
          </div>
        </section>

        {selected && (
          <section className="panel edit-panel">
            <h2>游戏详情 / 启动参数：{selected.name}</h2>
            <div className="grid">
              <label>资源编号<input value={selected.code || ''} onChange={(e) => setSelected({ ...selected, code: e.target.value })} placeholder="如 GAME-LOL01 / MOV-HOT001" /></label>
              <label>名称<input value={selected.name || ''} onChange={(e) => setSelected({ ...selected, name: e.target.value })} /></label>
              <label>分类
                <select value={selected.category || ''} onChange={(e) => setSelected({ ...selected, category: e.target.value })}>
                  {CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </label>
              <label className="full">启动参数<input value={selected.launch_args || ''} onChange={(e) => setSelected({ ...selected, launch_args: e.target.value })} placeholder="-windowed -noborder" /></label>
              <label>开发商<input value={selected.developer || ''} onChange={(e) => setSelected({ ...selected, developer: e.target.value })} /></label>
              <label>图标 ID / URL<input value={selected.icon || ''} onChange={(e) => setSelected({ ...selected, icon: e.target.value })} /></label>
              <label className="check"><input type="checkbox" checked={!!selected.hot} onChange={(e) => setSelected({ ...selected, hot: e.target.checked })} /> 热角标</label>
              <label className="full">详情简介<textarea rows="3" value={selected.description || ''} onChange={(e) => setSelected({ ...selected, description: e.target.value })} /></label>
            </div>
            <div className="row">
              <button onClick={saveEntry} disabled={busy}>{busy ? '保存中…' : '保存'}</button>
              <button onClick={() => setSelected(null)}>取消</button>
            </div>
          </section>
        )}

        {message && <div className="message">{message}</div>}
      </div>

      <aside className="module-side">
        <div className="preview-sticky">
          <h3>菜单预览</h3>
          <div className="preview-frame"><ClientPreview layout={layout} games={entries} scale={0.52} compact /></div>
          <p className="hint">用真实游戏条目渲染，核对分类与角标。</p>
        </div>
      </aside>
    </div>
  )
}
