// Shared API wrapper: resource CRUD, config singletons, login/auth, patch/server management, health checks.
// All calls hit the Go backend (same origin); in Vite dev they are proxied to port 19000 via vite.config.js.

const TOKEN_KEY = 'idc_admin_token'

export function getToken() { return localStorage.getItem(TOKEN_KEY) || '' }
export function setToken(t) { if (t) localStorage.setItem(TOKEN_KEY, t); else localStorage.removeItem(TOKEN_KEY) }

function authHeaders(extra) {
  const h = { ...(extra || {}) }
  const t = getToken()
  if (t) h['X-Admin-Token'] = t
  return h
}

export async function api(path, options) {
  const opts = { ...(options || {}) }
  opts.headers = authHeaders(opts.headers)
  const res = await fetch(path, opts)
  const text = await res.text()
  let data
  try { data = text ? JSON.parse(text) : {} } catch { data = { error: text } }
  if (res.status === 401 && !path.startsWith('/api/login')) {
    setToken('')
    window.dispatchEvent(new CustomEvent('idc:unauthorized'))
  }
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`)
  return data
}

export function jsonBody(obj) {
  return {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(obj),
  }
}

// ------ Login ------
export async function login(username, password) {
  return api('/api/login', jsonBody({ username, password }))
}
export async function logout() { return api('/api/logout', { method: 'POST' }) }
export async function me() { return api('/api/me') }

// ------ Area configs (singletons, kind=config) ------

export async function getConfig(name) {
  const res = await fetch(`/api/config/${encodeURIComponent(name)}`)
  if (res.status === 404) return null
  const text = await res.text()
  if (!res.ok) throw new Error(`读取配置 ${name} 失败 HTTP ${res.status}`)
  try { return text ? JSON.parse(text) : null } catch { return null }
}

export async function setConfig(name, value) {
  return api(`/api/config/${encodeURIComponent(name)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(value),
  })
}

export async function listConfigs() {
  return api('/api/config')
}

// ------ Config as resources (each top-level menu is a JSON resource) ------
export async function listConfigResources() {
  const d = await api('/api/config-resources')
  return d.resources || []
}

// ------ Resources ------

export async function listResources(kind) {
  const q = kind ? `?kind=${encodeURIComponent(kind)}` : ''
  const data = await api(`/api/resources${q}`)
  return data.resources || []
}

export async function uploadResource(fields, file) {
  const body = new FormData()
  Object.entries(fields).forEach(([k, v]) => {
    if (v !== undefined && v !== null && v !== '') body.append(k, v)
  })
  if (file) body.append('file', file)
  return api('/api/resources', { method: 'POST', body })
}

export async function updateResourceMeta(id, meta) {
  return api(`/api/resources/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(meta),
  })
}

export async function deleteResource(id) {
  return api(`/api/resources/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export function fileURL(id) {
  return `/api/files/${encodeURIComponent(id)}`
}

// ------ Menu tree (top-level group/game list/web + submenus) ------
export async function getMenuTree() {
  const d = await api('/api/menu')
  return { tree: d.tree || [], nodes: d.nodes || [] }
}
export async function saveMenuNode(node) {
  return api('/api/menu', jsonBody(node))
}
export async function deleteMenuNode(id) {
  return api(`/api/menu/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

// ------ Sync to store servers (signed channel push; each portal re-pulls the manifest) ------
export async function syncClients() { return api('/api/sync', { method: 'POST' }) }

// ------ Patches (zip + scheduled activation) ------
export async function listPatches() { const d = await api('/api/patches'); return d.patches || [] }
export async function savePatch(fields, file) {
  const body = new FormData()
  Object.entries(fields).forEach(([k, v]) => { if (v !== undefined && v !== null && v !== '') body.append(k, v) })
  if (file) body.append('file', file)
  return api('/api/patches', { method: 'POST', body })
}
export async function deletePatch(id) { return api(`/api/patches/${encodeURIComponent(id)}`, { method: 'DELETE' }) }
export async function patchConfig() { return api('/api/patches/config') }

// ------ Special resources: update packages (client/server/cashier) + server-reported versions ------
export async function listPackages() { const d = await api('/api/packages'); return d.packages || [] }
export async function savePackage(fields, file) {
  const body = new FormData()
  Object.entries(fields).forEach(([k, v]) => { if (v !== undefined && v !== null && v !== '') body.append(k, v) })
  if (file) body.append('file', file)
  return api('/api/packages', { method: 'POST', body })
}
export async function deletePackage(id) { return api(`/api/packages/${encodeURIComponent(id)}`, { method: 'DELETE' }) }
export async function listServerUpdates() { const d = await api('/api/server-updates'); return d.updates || [] }

// ------ Server management ------
export async function listServers() { const d = await api('/api/servers'); return d.servers || [] }
export async function getServer(id) { return api(`/api/servers/${encodeURIComponent(id)}`) }

// ------ Server layer3 ------
export async function gamePackageConfig() { return api('/api/game-packages/config') }
export async function listGameProgress(serverId) {
  const q = serverId ? `?server_id=${encodeURIComponent(serverId)}` : ''
  const d = await api(`/api/server/game-progress${q}`)
  return d.progress || []
}

export async function getHealth() {
  return api('/health')
}

// ------ Licensing (built into IDC) ------
export async function listLicenses() { const d = await api('/api/licenses'); return d.licenses || [] }
export async function saveLicense(l) {
  return api('/api/licenses', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(l),
  })
}
export async function deleteLicense(serverId) {
  return api(`/api/licenses/${encodeURIComponent(serverId)}`, { method: 'DELETE' })
}

// ------ Operations reports (built into IDC) ------
export async function reportSummary(from, to) {
  const q = []
  if (from) q.push(`from=${encodeURIComponent(from)}`)
  if (to) q.push(`to=${encodeURIComponent(to)}`)
  return api(`/api/reports/summary${q.length ? '?' + q.join('&') : ''}`)
}
export function reportCSVURL(from, to) {
  const q = []
  if (from) q.push(`from=${encodeURIComponent(from)}`)
  if (to) q.push(`to=${encodeURIComponent(to)}`)
  return `/api/reports/export.csv${q.length ? '?' + q.join('&') : ''}`
}

// ------ Remote ops (built into IDC) ------
export async function opsStatus() { return api('/api/ops/status') }
export async function opsAlerts() { const d = await api('/api/ops/alerts'); return d.alerts || [] }

export function clone(v) { return JSON.parse(JSON.stringify(v)) }
