// 安全的渲染进程桥。
const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('dash', {
  config: () => ipcRenderer.invoke('config'),
  refresh: () => ipcRenderer.invoke('refresh'),
  layerRetry: (gameID) => ipcRenderer.invoke('layer-retry', gameID),
  openPath: (path) => ipcRenderer.invoke('open-path', path),
  api: (method, apiPath, body) => ipcRenderer.invoke('api', method, apiPath, body),
  translations: () => ipcRenderer.invoke('translations'),
  win: (action) => ipcRenderer.invoke('win', action),
  snapshotReady: (path) => ipcRenderer.invoke('snapshot-ready', path),
  openExternal: (url) => ipcRenderer.invoke('open-external', url),
  // 连接拓扑导出：截图 PNG / 循环 GIF
  topologyShot: () => ipcRenderer.invoke('topology-shot'),
  topologyGif: () => ipcRenderer.invoke('topology-gif'),
  // 主进程定时推送聚合快照
  onSnapshot: (cb) => ipcRenderer.on('snapshot', (_e, snap) => cb(snap)),
  platform: process.platform,
});
