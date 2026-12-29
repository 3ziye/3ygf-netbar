// 三叶芽 REST API v1 轻量 JS SDK（ESM，零依赖）。契约见 docs/openapi/netbar.json。
export const API_VERSION = '1'

export function createApiClient(options = {}) {
  const {
    baseURL = '',
    adminToken = '',
    operatorToken = '',
    machineToken = '',
    guardianToken = '',
    version = API_VERSION,
    requestID = '',
    fetchImpl = globalThis.fetch,
  } = options
  const base = String(baseURL).replace(/\/+$/, '')

  async function request(method, path, body) {
    const headers = { Accept: 'application/json', 'X-NB-API-Version': version }
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    if (requestID) headers['X-Request-ID'] = requestID
    if (adminToken) headers['X-Admin-Token'] = adminToken
    if (operatorToken) headers['X-Operator-Token'] = operatorToken
    if (guardianToken) headers['X-NetBar-Token'] = guardianToken
    if (machineToken) headers.Authorization = `Bearer ${machineToken}`

    const resp = await fetchImpl(base + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await resp.text()
    let data = null
    try {
      data = text ? JSON.parse(text) : null
    } catch {
      data = null
    }
    if (!resp.ok) {
      const err = new Error(data?.error || `api ${resp.status}`)
      err.status = resp.status
      err.body = data
      throw err
    }
    return {
      data,
      status: resp.status,
      requestID: resp.headers?.get?.('X-Request-ID') || '',
      apiVersion: resp.headers?.get?.('X-NB-API-Version') || '',
    }
  }

  return {
    request,
    get: (path) => request('GET', path),
    post: (path, body) => request('POST', path, body),
    health: () => request('GET', '/health'),
    async metrics() {
      const headers = { 'X-NB-API-Version': version }
      const resp = await fetchImpl(base + '/metrics', { method: 'GET', headers })
      const text = await resp.text()
      if (!resp.ok) {
        const err = new Error(`api ${resp.status}`)
        err.status = resp.status
        throw err
      }
      return text
    },
  }
}
