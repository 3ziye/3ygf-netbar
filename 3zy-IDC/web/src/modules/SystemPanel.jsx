import { useEffect, useState } from 'react'
import { api, getConfig, setConfig, listResources, listConfigs, getHealth, clone } from '../api.js'

export default function SystemPanel() {
  const [health, setHealth] = useState(null)
  const [configs, setConfigs] = useState({})
  const [resources, setResources] = useState([])
  const [i18nText, setI18nText] = useState('{}')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    getHealth().then(setHealth).catch(() => setHealth(null))
    listConfigs().then((d) => setConfigs(d.configs || {})).catch(() => {})
    listResources().then(setResources).catch(() => {})
    getConfig('i18n').then((v) => { if (v) setI18nText(JSON.stringify(v, null, 2)) }).catch(() => {})
  }, [])

  async function saveI18n() {
    setBusy(true); setMessage('')
    try {
      const obj = JSON.parse(i18nText)
      await setConfig('i18n', obj)
      setMessage('语言包已保存。注意：config_i18n 以 zh-CN 下发，如需多语言请用 kind=i18n 资源上传。')
    } catch (e) { setMessage('保存失败：' + e.message) } finally { setBusy(false) }
  }

  const byKind = resources.reduce((m, r) => { m[r.kind] = (m[r.kind] || 0) + 1; return m }, {})

  return (
    <div className="module">
      <section className="panel">
        <h2>服务状态</h2>
        <div className="stat-grid">
          <div className="stat"><div className="stat-label">IDC 后端</div><div className="stat-value">{health ? '在线' : '离线'}</div></div>
          <div className="stat"><div className="stat-label">存储模式</div><div className="stat-value">{health?.store || '-'}</div></div>
          <div className="stat"><div className="stat-label">资源总数</div><div className="stat-value">{resources.length}</div></div>
          <div className="stat"><div className="stat-label">已配置项</div><div className="stat-value">{Object.keys(configs).length}</div></div>
        </div>
        <p className="hint"> Manifest：<a href="/api/manifest" target="_blank" rel="noreferrer">/api/manifest</a> · 健康检查：<a href="/health" target="_blank" rel="noreferrer">/health</a></p>
      </section>

      <section className="panel">
        <h2>资源类型分布</h2>
        <div className="kind-chips">
          {Object.entries(byKind).map(([k, n]) => <span className="kind-chip" key={k}>{k} <b>{n}</b></span>)}
          {Object.keys(byKind).length === 0 && <span className="hint">暂无资源</span>}
        </div>
      </section>

      <section className="panel">
        <h2>默认语言包（zh-CN）</h2>
        <p className="hint">JSON 词条，客户端用 i18n.T(key, 默认值) 读取。多语言请用「游戏资源」以外的方式上传 kind=i18n 资源。</p>
        <textarea className="json-area" rows="10" value={i18nText} onChange={(e) => setI18nText(e.target.value)} spellCheck={false} />
        <div className="row" style={{ marginTop: 10 }}>
          <button onClick={saveI18n} disabled={busy}>{busy ? '保存中…' : '保存语言包'}</button>
          {message && <span className="hint">{message}</span>}
        </div>
      </section>
    </div>
  )
}
