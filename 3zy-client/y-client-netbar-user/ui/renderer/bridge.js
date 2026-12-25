// Keep the renderer-facing API stable while the desktop shell is hosted by Wails.
const bridgeCall = async (action, payload) => {
  try {
    const response = await fetch('/_bridge/' + action, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload || {}),
    });
    return await response.json();
  } catch (error) {
    return { ok: false, status: 0, error: error.message };
  }
};

window.netbar = {
  api: (method, path, body) => bridgeCall('api', { method, path, body }),
  config: () => bridgeCall('config'),
  setUiConfig: (patch) => bridgeCall('ui-config-set', { patch }),
  win: (action) => bridgeCall('win', { action }),
  qr: (action, payload) => bridgeCall('qr', Object.assign({ action }, payload || {})),
  openExternal: (url) => bridgeCall('open-external', { url }),
  trayUpdate: (info) => bridgeCall('tray-update', { info }),
  snapshotReady: (path) => bridgeCall('snapshot-ready', { path }),
  platform: navigator.platform,
};
