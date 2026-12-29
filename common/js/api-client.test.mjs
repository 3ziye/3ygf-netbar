import test from 'node:test'
import assert from 'node:assert/strict'
import { API_VERSION, createApiClient } from './api-client.mjs'

function fakeFetch(handler) {
  return async (url, init) => handler(url, init)
}

function reply(status, body, headers = {}) {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => (typeof body === 'string' ? body : JSON.stringify(body)),
    headers: { get: (k) => headers[k] || '' },
  }
}

test('health 携带版本与请求 ID 头', async () => {
  let seen
  const client = createApiClient({
    baseURL: 'http://127.0.0.1:21000/',
    requestID: 'req-js-1',
    fetchImpl: fakeFetch((url, init) => {
      seen = { url, init }
      return reply(200, { ok: true, module: 'idc', version: '0.5.0' }, {
        'X-Request-ID': 'req-js-1',
        'X-NB-API-Version': API_VERSION,
      })
    }),
  })
  const res = await client.health()
  assert.equal(seen.url, 'http://127.0.0.1:21000/health')
  assert.equal(seen.init.headers['X-NB-API-Version'], '1')
  assert.equal(seen.init.headers['X-Request-ID'], 'req-js-1')
  assert.equal(res.data.module, 'idc')
  assert.equal(res.requestID, 'req-js-1')
  assert.equal(res.apiVersion, '1')
})

test('各类鉴权头与 JSON body', async () => {
  let seen
  const client = createApiClient({
    adminToken: 'a', operatorToken: 'o', machineToken: 'm', guardianToken: 'g',
    fetchImpl: fakeFetch((url, init) => {
      seen = { url, init }
      return reply(200, { ok: true })
    }),
  })
  await client.post('/api/resources', { code: 'demo' })
  assert.equal(seen.init.headers['Content-Type'], 'application/json')
  assert.equal(seen.init.headers['X-Admin-Token'], 'a')
  assert.equal(seen.init.headers['X-Operator-Token'], 'o')
  assert.equal(seen.init.headers['X-NetBar-Token'], 'g')
  assert.equal(seen.init.headers.Authorization, 'Bearer m')
  assert.equal(seen.init.body, '{"code":"demo"}')
})

test('非 2xx 抛出带 status 的错误', async () => {
  const client = createApiClient({
    version: '99',
    fetchImpl: fakeFetch(() => reply(400, { ok: false, error: 'unsupported API version: 99', supported: '1' })),
  })
  await assert.rejects(
    () => client.get('/health'),
    (err) => err.status === 400 && err.message.includes('unsupported API version'),
  )
})

test('metrics 返回原始文本', async () => {
  const client = createApiClient({
    fetchImpl: fakeFetch(() => reply(200, 'netbar_build_info{module="idc"} 1\n')),
  })
  const text = await client.metrics()
  assert.match(text, /netbar_build_info/)
})
