import { useState } from 'react'
import { login } from './api.js'

export default function Login({ onSuccess }) {
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e) {
    e.preventDefault()
    setError('')
    if (!username || !password) { setError('请输入账号与密码'); return }
    setBusy(true)
    try {
      const res = await login(username.trim(), password)
      onSuccess(res)
    } catch (err) {
      setError(err.message || '登录失败')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="login-page">
      <form className="login-card" onSubmit={submit}>
        <div className="login-logo"><img src="/icons/favicon-32x32.png" alt="3ziye" /></div>
        <h1>网吧资源管理后台</h1>
        <p className="hint">请登录后管理界面主题、游戏资源与门店服务端</p>
        <label>账号</label>
        <input value={username} onChange={(e) => setUsername(e.target.value)} placeholder="管理员账号" autoFocus />
        <label>密码</label>
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="登录密码" />
        {error && <div className="login-error">{error}</div>}
        <button type="submit" disabled={busy} className="login-btn">{busy ? '登录中…' : '登 录'}</button>
        <div className="login-foot">默认账号 admin / admin123（可通过 -admin-user/-admin-pass 修改）</div>
      </form>
    </div>
  )
}
