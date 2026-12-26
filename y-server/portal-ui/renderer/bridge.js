const dashboardBridgeCall = async (action, payload) => {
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

window.dash = {
  config: async () => {
    const config = await dashboardBridgeCall('config');
    window.__dashboardConfig = config;
    return config;
  },
  refresh: () => dashboardBridgeCall('refresh'),
  layerRetry: (gameID) => dashboardBridgeCall('layer-retry', { gameID }),
  openPath: (target) => dashboardBridgeCall('open-path', { target }),
  api: (method, apiPath, body) => dashboardBridgeCall('api', { method, path: apiPath, body }),
  translations: () => dashboardBridgeCall('translations'),
  win: (action) => dashboardBridgeCall('win', { action }),
  snapshotReady: (path) => dashboardBridgeCall('snapshot-ready', { path }),
  openExternal: (url) => dashboardBridgeCall('open-external', { url }),
  topologyShot: () => dashboardBridgeCall('topology-shot'),
  topologyGif: () => dashboardBridgeCall('topology-gif'),
  onSnapshot(callback) {
    let stopped = false;
    const update = async () => {
      if (stopped) return;
      const snapshot = await dashboardBridgeCall('snapshot');
      if (!stopped && snapshot && snapshot.updated_at) callback(snapshot);
    };
    update();
    const timer = setInterval(update, Math.max(500, Number(window.__dashboardConfig?.interval) || 2000));
    window.addEventListener('pagehide', () => {
      stopped = true;
      clearInterval(timer);
    }, { once: true });
  },
  ready: () => dashboardBridgeCall('ready'),
  platform: navigator.platform,
};
