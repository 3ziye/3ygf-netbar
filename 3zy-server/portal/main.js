// 3zy-server dashboard (Electron main process)
// Three data sources: portald /api/connections (connection topology), clientmgrd /api/machines (clients), layer3d /health (layer3).
// The main process handles concurrent HTTP fetching and snapshot aggregation; the renderer only displays. Any failed source only records an error without blocking the others.

const { app, BrowserWindow, ipcMain, screen, shell, nativeImage } = require('electron');
const http = require('http');
const https = require('https');
const fs = require('fs');
const path = require('path');

const APP_DIR = __dirname;
const ICON_PATH = path.join(APP_DIR, 'icons', 'favicon.ico');
const DEFAULT = {
  portald: 'http://127.0.0.1:19001',
  clientmgr: 'http://127.0.0.1:9103',
  layer3d: 'http://127.0.0.1:19220',
};

function parseArgs() {
  const out = {};
  const args = process.argv.slice(app.isPackaged ? 1 : 2);
  for (const a of args) {
    const m = /^--([^=]+)(?:=(.*))?$/.exec(a);
    if (m) out[m[1]] = m[2] === undefined ? true : m[2];
  }
  return out;
}

function loadConfig() {
  const args = parseArgs();
  const cfgPath = args.config || path.join(APP_DIR, 'portaldgui.json');
  let f = {};
  try { if (fs.existsSync(cfgPath)) f = JSON.parse(fs.readFileSync(cfgPath, 'utf8')); }
  catch (e) { console.error('配置解析失败: ' + e.message); }
  const pick = (n, d) => (args[n] !== undefined ? args[n] : (f[n] !== undefined ? f[n] : d));
  return {
    portald: String(pick('portald', DEFAULT.portald)),
    clientmgr: String(pick('clientmgr', DEFAULT.clientmgr)),
    layer3d: String(pick('layer3d', DEFAULT.layer3d)),
    interval: Number(pick('interval', f.interval || 2000)),
    timeout: Number(pick('timeout', f.timeout || 2000)),
    width: Number(pick('width', f.width || 1200)),
    height: Number(pick('height', f.height || 760)),
    view: Number(pick('view', f.view || 0)),
    snapshot: args.snapshot || '',
    debug: Boolean(args.debug || f.debug || false),
  };
}

const CFG = loadConfig();

function log(msg) { console.log('[' + new Date().toISOString() + '] [Dashboard] ' + msg); }

// http/https 白名单，防止 file/javascript 等协议被当作外链打开。
function openExternalSafe(url) {
  let u;
  try { u = new URL(url); } catch (e) { return { ok: false, error: 'URL 无效' }; }
  if (u.protocol !== 'http:' && u.protocol !== 'https:') return { ok: false, error: '仅允许 http/https 链接' };
  shell.openExternal(u.href).catch((e) => log('打开外链失败: ' + e.message));
  return { ok: true };
}

function fetchJSON(url, timeoutMs) {
  return new Promise((resolve) => {
    let target;
    try { target = new URL(url); } catch (e) { resolve({ ok: false, error: 'URL 无效: ' + e.message }); return; }
    const mod = target.protocol === 'https:' ? https : http;
    const req = mod.request({
      hostname: target.hostname,
      port: target.port || (target.protocol === 'https:' ? 443 : 80),
      path: target.pathname + target.search,
      method: 'GET',
      timeout: timeoutMs || CFG.timeout,
      agent: false,
    }, (res) => {
      const chunks = [];
      res.on('data', (c) => chunks.push(c));
      res.on('end', () => {
        const raw = Buffer.concat(chunks).toString('utf8');
        if (res.statusCode !== 200) { resolve({ ok: false, error: 'HTTP ' + res.statusCode }); return; }
        try { resolve({ ok: true, data: JSON.parse(raw) }); }
        catch (e) { resolve({ ok: false, error: '解析失败: ' + e.message }); }
      });
    });
    req.on('timeout', () => req.destroy(new Error('请求超时')));
    req.on('error', (e) => resolve({ ok: false, error: e.message }));
    req.end();
  });
}

async function pollOnce() {
  const [conns, machines, layer] = await Promise.all([
    fetchJSON(CFG.portald.replace(/\/$/, '') + '/api/connections'),
    fetchJSON(CFG.clientmgr.replace(/\/$/, '') + '/api/machines'),
    fetchJSON(CFG.layer3d.replace(/\/$/, '') + '/health'),
  ]);
  return {
    updated_at: new Date().toISOString(),
    conns: conns.ok ? conns.data : null,
    conns_err: conns.ok ? '' : conns.error,
    machines: machines.ok ? machines.data : [],
    machines_err: machines.ok ? '' : machines.error,
    layer: layer.ok ? layer.data : null,
    layer_err: layer.ok ? '' : layer.error,
    endpoints: {
      portald: CFG.portald,
      clientmgr: CFG.clientmgr,
      layer3d: CFG.layer3d,
    },
  };
}

let win = null;
let snapshotDone = false;
let pollTimer = null;

function createWindow() {
  const area = screen.getPrimaryDisplay().workAreaSize;
  win = new BrowserWindow({
    width: Math.min(CFG.width, area.width - 40),
    height: Math.min(CFG.height, area.height - 40),
    minWidth: 900, minHeight: 560,
    frame: false,
    backgroundColor: '#0b1120',
    icon: nativeImage.createFromPath(ICON_PATH),
    show: false,
    webPreferences: {
      preload: path.join(APP_DIR, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: false,
    },
  });
  win.loadFile(path.join(APP_DIR, 'renderer', 'index.html'));
  // 外链统一交给系统浏览器，仅放行 http/https（白名单）。
  win.webContents.setWindowOpenHandler(({ url }) => {
    openExternalSafe(url);
    return { action: 'deny' };
  });
  win.once('ready-to-show', () => win.show());
  win.on('closed', () => { win = null; });
  if (CFG.debug) win.webContents.openDevTools({ mode: 'detach' });
  log('窗口已创建，数据源 portald=' + CFG.portald + ' clientmgr=' + CFG.clientmgr + ' layer3d=' + CFG.layer3d);
}

app.whenReady().then(() => {
  createWindow();
  app.on('activate', () => { if (BrowserWindow.getAllWindows().length === 0) createWindow(); });
  pollOnce().then((snap) => {
    pollTimer = setInterval(async () => {
      const s = await pollOnce();
      if (win && !win.isDestroyed()) win.webContents.send('snapshot', s);
    }, Math.max(500, CFG.interval));
    if (win && !win.isDestroyed()) win.webContents.send('snapshot', snap);
  });
});

app.on('window-all-closed', () => {
  if (pollTimer) clearInterval(pollTimer);
  if (process.platform !== 'darwin') app.quit();
});

ipcMain.handle('config', () => ({
  view: CFG.view,
  snapshot: CFG.snapshot,
  endpoints: { portald: CFG.portald, clientmgr: CFG.clientmgr, layer3d: CFG.layer3d },
}));
ipcMain.handle('refresh', () => pollOnce());
ipcMain.handle('open-external', (_e, url) => openExternalSafe(url));
ipcMain.handle('win', (_e, action) => {
  if (!win) return { ok: false };
  switch (action) {
    case 'minimize': win.minimize(); return { ok: true };
    case 'maximize': win.isMaximized() ? win.restore() : win.maximize(); return { ok: true, maximized: win.isMaximized() };
    case 'close': win.close(); return { ok: true };
    case 'state': return { ok: true, maximized: win.isMaximized() };
    default: return { ok: false, error: '未知窗口操作: ' + action };
  }
});
ipcMain.handle('snapshot-ready', async (_e, targetPath) => {
  if (snapshotDone || !win || !targetPath) return { ok: false };
  snapshotDone = true;
  try {
    const img = await win.webContents.capturePage();
    fs.mkdirSync(path.dirname(targetPath), { recursive: true });
    fs.writeFileSync(targetPath, img.toPNG());
    log('截图已保存: ' + targetPath);
  } catch (e) { log('截图失败: ' + e.message); }
  setTimeout(() => app.quit(), 150);
  return { ok: true };
});
