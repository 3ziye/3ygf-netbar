import { useState } from 'react'
import { View, Text, Input } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import { callStoreAction } from '../../request'
import { getSession } from '../../store'
import { ACTION_META } from '../../utils/qr'

const CONTROL_ACTIONS = [
  'command.lock', 'command.unlock', 'command.logoff', 'command.reset_session',
  'command.reboot', 'command.shutdown', 'command.broadcast',
]

interface MachineItem { machine_id?: string; status?: string; group?: string; [k: string]: any }

export default function StorePage() {
  const [storeId, setStoreId] = useState('')
  const [overview, setOverview] = useState('')
  const [machines, setMachines] = useState<MachineItem[]>([])
  const [sessions, setSessions] = useState<any[]>([])
  const [machineId, setMachineId] = useState('')
  const [broadcast, setBroadcast] = useState('')
  const [events, setEvents] = useState<any[]>([])
  const [updates, setUpdates] = useState('')
  const [patches, setPatches] = useState('')
  const [commands, setCommands] = useState<any[]>([])
  const [commandId, setCommandId] = useState('')
  const [commandInfo, setCommandInfo] = useState('')
  const [error, setError] = useState('')

  useDidShow(() => setStoreId(getSession().storeId))

  const store = storeId
  const needLogin = () => {
    if (!getSession().token) {
      Taro.navigateTo({ url: '/pages/login-select/login-select' })
      return true
    }
    if (!store) {
      Taro.showToast({ icon: 'none', title: '请先选择门店' })
      return true
    }
    return false
  }

  const show = (data: any) => {
    const lines: string[] = []
    const blocks = data?.overview?.blocks || []
    for (const b of blocks) {
      lines.push(`${b.label}：${b.online ? '在线' : '离线'}` + (b.error ? `（${b.error}）` : ''))
      const m = b.metrics || {}
      for (const k of Object.keys(m)) {
        const v = m[k]
        if (v == null || typeof v === 'object') continue
        lines.push(`  ${k}: ${v}`)
      }
    }
    setOverview(lines.join('\n') || '暂无数据')
  }

  const loadOverview = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'store.overview')
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      show(res)
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const loadMachines = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'machines.list')
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      setMachines(res.machines || [])
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const loadSessions = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'sessions.list')
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      setSessions(res.sessions || [])
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const loadEvents = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'events.list', { limit: 10 })
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      setEvents(res.events || [])
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const loadUpdates = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'updates.status')
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      const items = Object.entries(res.updates || {}).map(([k, v]: any) => `${k}: ${v.installed_version || v.installed || '未安装'}`)
      setUpdates(items.join('\n') || '暂无更新状态')
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const loadPatches = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'patches.status')
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      setPatches(JSON.stringify(res.patches || {}).slice(0, 400))
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const loadCommands = async () => {
    if (needLogin()) return
    try {
      const res = await callStoreAction(store, 'commands.list', machineId ? { machine_id: machineId } : {})
      if (res.ok === false) { setError(res.error || '查询失败'); return }
      setError('')
      setCommands(res.commands || [])
    } catch (err: any) { setError(err?.message || '查询失败') }
  }

  const queryCommand = async () => {
    if (needLogin()) return
    if (!commandId.trim()) { Taro.showToast({ icon: 'none', title: '请输入指令 ID' }); return }
    try {
      const res = await callStoreAction(store, 'command.status', { command_id: commandId.trim() })
      if (res.ok === false) { setCommandInfo(res.error || '查询失败'); return }
      const c = res.command || {}
      setCommandInfo(`${c.id} · ${c.action} · ${c.status}${c.result ? ' · ' + c.result : ''}`)
    } catch (err: any) { setCommandInfo(err?.message || '查询失败') }
  }

  const sendControl = async (action: string) => {
    if (needLogin()) return
    if (!machineId) { Taro.showToast({ icon: 'none', title: '请先选择机位' }); return }
    const meta = ACTION_META[action]
    if (meta?.needMessage && !broadcast.trim()) { Taro.showToast({ icon: 'none', title: '请输入广播内容' }); return }
    const confirmed = await Taro.showModal({
      title: '二次确认',
      content: meta?.confirm || '确认执行该操作？',
    })
    if (!confirmed.confirm) return
    const params: Record<string, any> = { machine_id: machineId, confirm: true }
    if (meta?.needMessage) params.message = broadcast.trim()
    try {
      const res = await callStoreAction(store, action, params)
      if (res.ok === false) { Taro.showToast({ icon: 'none', title: res.error || '执行失败' }); return }
      Taro.showToast({ icon: 'success', title: '已下发指令 ' + (res.command_id || '') })
      setCommandId(String(res.command_id || ''))
    } catch (err: any) { Taro.showToast({ icon: 'none', title: err?.message || '执行失败' }) }
  }

  return (
    <View className="container">
      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title">门店 {store || '未选择'}</View></View>
        <View className="muted">内容查看与控制需本店店长/收银员权限；控制操作需二次确认。</View>
        {error && <View className="muted mt-16 text-danger">{error}</View>}
        <View className="btn-ghost mt-20" onClick={loadOverview}>门店总览</View>
        {overview && <Text className="muted mt-16 lh-18 pre">{overview}</Text>}
        <View className="divider" />
        <Text className="muted lh-18 pre">{'界面说明：本页仅供店长/收银员使用。先刷新在线会话或机位列表，点选机位后再下发控制指令（均有二次确认与幂等 request_id）；重启/关机延迟 60 秒执行。'}</Text>
      </View>

      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">在线会话</View></View>
        <View className="btn-ghost" onClick={loadSessions}>刷新在线会话</View>
        {sessions.map((s, idx) => (
          <View key={s.session_id || s.id || idx} className="row mt-16" onClick={() => setMachineId(s.machine_id || '')}>
            <Text>{s.machine_id || '—'}</Text>
            <Text className="sub">{s.account || s.member || '游客'} · {s.started_at || s.start_time || ''}</Text>
          </View>
        ))}
        {sessions.length === 0 && <Text className="muted mt-16">暂无在线会话</Text>}
      </View>

      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">机位</View></View>
        <View className="btn-ghost mt-20" onClick={loadMachines}>刷新机位列表</View>
        {machines.map((m) => (
          <View key={m.machine_id} className="row mt-16" onClick={() => setMachineId(m.machine_id || '')}>
            <Text>{m.machine_id}</Text>
            <Text className="sub">{m.machine_id === machineId ? '已选择' : (m.status || '')}</Text>
          </View>
        ))}
        {machineId && <View className="muted mt-16">已选择机位：{machineId}</View>}

        <View className="divider" />
        <Input className="input" placeholder="广播内容（command.broadcast 用）" value={broadcast} onInput={(e) => setBroadcast(e.detail.value)} />
        <View className="row mt-10" style={{ flexWrap: 'wrap', gap: '12rpx' }}>
          {CONTROL_ACTIONS.map((a) => (
            <View key={a} className="btn-ghost" style={{ flex: '1 1 40%' }} onClick={() => sendControl(a)}>
              {ACTION_META[a]?.label || a}
            </View>
          ))}
        </View>
        <View className="btn-ghost mt-20" onClick={loadCommands}>刷新指令列表</View>
        {commands.slice(0, 8).map((c) => (
          <View key={c.id} className="row mt-16">
            <Text className="muted">{c.id}</Text>
            <Text className="sub">{c.action} · {c.status}{c.result ? ' · ' + c.result : ''}</Text>
          </View>
        ))}
        <Input className="input mt-20" placeholder="指令 ID（查询执行结果）" value={commandId} onInput={(e) => setCommandId(e.detail.value)} />
        <View className="btn-ghost" onClick={queryCommand}>查询指令结果</View>
        {commandInfo && <Text className="muted mt-16 pre">{commandInfo}</Text>}
      </View>

      <View className="card">
        <View className="section-head"><View className="section-bar" /><View className="title fs-30">事件 / 更新 / 补丁</View></View>
        <View className="btn-ghost mt-20" onClick={loadEvents}>最近事件</View>
        {events.slice(0, 10).map((e) => (
          <View key={e.id} className="row mt-16">
            <Text className="muted">{e.created_at}</Text>
            <Text className="sub">{e.machine_id} · {e.type}</Text>
          </View>
        ))}
        <View className="btn-ghost mt-20" onClick={loadUpdates}>更新状态</View>
        {updates && <Text className="muted mt-16 lh-18 pre">{updates}</Text>}
        <View className="btn-ghost mt-20" onClick={loadPatches}>补丁状态</View>
        {patches && <Text className="muted mt-16 lh-18 pre">{patches}</Text>}
      </View>
    </View>
  )
}
