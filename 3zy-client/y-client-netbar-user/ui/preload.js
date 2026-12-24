// 安全的渲染进程桥：只暴露白名单方法，渲染进程拿不到 Node/fs/进程能力。
const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('netbar', {
  // 调用本机守护服务：netbar.api(method, path, body)
  api: (method, path, body) => ipcRenderer.invoke('api', method, path, body),
  // 启动配置（含 uiConfig 本机持久化的语言/皮肤/触屏/点击统计）
  config: () => ipcRenderer.invoke('config'),
  // 持久化 UI 配置（部分更新，主进程合并写入 ui-config.json）
  setUiConfig: (patch) => ipcRenderer.invoke('ui-config-set', patch),
  // 窗口控制：minimize / maximize / close / hide / state
  win: (action) => ipcRenderer.invoke('win', action),
  // 挂机锁二维码：create 创建票据 / poll 轮询手机确认结果（由主进程代理 portal）
  qr: (action, payload) => ipcRenderer.invoke('qr', action, payload),
  // 用系统浏览器打开白名单链接（守护服务侧同样校验）
  openExternal: (url) => ipcRenderer.invoke('open-external', url),
  // 推送计费信息到系统托盘右键菜单
  trayUpdate: (info) => ipcRenderer.send('tray-update', info),
  // 截图模式就绪通知
  snapshotReady: (path) => ipcRenderer.invoke('snapshot-ready', path),
  platform: process.platform,
});
