// 安全的渲染进程桥。
const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('dash', {
  config: () => ipcRenderer.invoke('config'),
  refresh: () => ipcRenderer.invoke('refresh'),
  win: (action) => ipcRenderer.invoke('win', action),
  snapshotReady: (path) => ipcRenderer.invoke('snapshot-ready', path),
  openExternal: (url) => ipcRenderer.invoke('open-external', url),
  // 主进程定时推送聚合快照
  onSnapshot: (cb) => ipcRenderer.on('snapshot', (_e, snap) => cb(snap)),
  platform: process.platform,
});
