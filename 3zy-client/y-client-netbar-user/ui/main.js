// Internet-cafe client machine UI (Electron main process)
// Responsibilities: create a frameless window (custom game-style title bar), native window controls, system tray,
//   persist local UI config (language/skin/touch mode/click stats), and proxy HTTP requests to the local y-client-netbar-user-guardian.
// The renderer only handles the UI: it never touches the token file or connects directly to any backend.
// Connects only to the local daemon y-client-netbar-user-guardian :19100; a missing token isn't fatal — the file is reread on every
// request, so the UI connects automatically even if the daemon starts late.

const { app, BrowserWindow, ipcMain, shell, screen, Tray, Menu, nativeImage } = require('electron');
const http = require('http');
const https = require('https');
const fs = require('fs');
const path = require('path');

const APP_DIR = __dirname;
const DEFAULT_BASE = 'http://127.0.0.1:19100';

// ---------- Config (--config > y-client-netbar-user-ui.json next to the exe > defaults) ----------
// 便携版 exe（PORTABLE_EXECUTABLE_DIR）/ AppImage（APPIMAGE）取自身同目录；macOS 配置在 .app/Contents；其余安装版取 exe 同目录。
function configDir() {
  if (process.env.PORTABLE_EXECUTABLE_DIR) return process.env.PORTABLE_EXECUTABLE_DIR;
  if (process.env.APPIMAGE) return path.dirname(process.env.APPIMAGE);
  if (app.isPackaged) return process.platform === 'darwin' ? path.join(path.dirname(process.execPath), '..') : path.dirname(process.execPath);
  return APP_DIR;
}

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
  const cfgPath = args.config || path.join(configDir(), 'y-client-netbar-user-ui.json');
  let fileCfg = {};
  try {
    if (fs.existsSync(cfgPath)) fileCfg = JSON.parse(fs.readFileSync(cfgPath, 'utf8'));
  } catch (e) {
    log('配置文件解析失败: ' + e.message);
  }
  const pick = (name, def) => (args[name] !== undefined ? args[name] : (fileCfg[name] !== undefined ? fileCfg[name] : def));
  return {
    base: String(pick('base', DEFAULT_BASE)),
    portal: String(pick('portal', fileCfg.portal || 'http://127.0.0.1:19001')),
    tokenFile: String(pick('token-file', fileCfg['token-file'] || '')),
    logFile: String(pick('log-file', fileCfg['log-file'] || '')),
    width: Number(pick('width', fileCfg.width || 1280)),
    height: Number(pick('height', fileCfg.height || 760)),
    lang: String(pick('lang', fileCfg.lang || 'zh-CN')),
    snapshot: args.snapshot || '',
    sidebar: args.sidebar || '',
    detail: args.detail || '',
    debug: Boolean(args.debug || fileCfg.debug || false),
  };
}

const CFG = loadConfig();

// ---------- Logging ----------

let logTarget = '';
function log(msg) {
  const line = '[' + new Date().toISOString() + '] [y-client-netbar-user-ui] ' + msg + '\n';
  process.stdout.write(line);
  if (!logTarget) return;
  try {
    fs.mkdirSync(path.dirname(logTarget), { recursive: true });
    fs.appendFileSync(logTarget, line);
  } catch (_) { /* a file-log failure must not affect the app */ }
}
if (CFG.logFile) {
  logTarget = path.isAbsolute(CFG.logFile) ? CFG.logFile : path.resolve(process.cwd(), CFG.logFile);
}

// ---------- Local UI config persistence (language/skin/touch mode/click stats) ----------

const uiCfgPath = path.join(process.env.APPDATA || APP_DIR, 'netbar', 'ui-config.json');
function loadUiConfig() {
  try {
    if (fs.existsSync(uiCfgPath)) return JSON.parse(fs.readFileSync(uiCfgPath, 'utf8'));
  } catch (e) {
    log('ui-config 解析失败: ' + e.message);
  }
  return {};
}
function saveUiConfig(patch) {
  const next = Object.assign(loadUiConfig(), patch || {});
  try {
    fs.mkdirSync(path.dirname(uiCfgPath), { recursive: true });
    fs.writeFileSync(uiCfgPath, JSON.stringify(next, null, 2), 'utf8');
  } catch (e) {
    log('ui-config 写入失败: ' + e.message);
  }
  return next;
}
const UI_CFG = loadUiConfig();

// ---------- token: multiple candidate paths, reread on every request, tolerates a late daemon ----------

function tokenCandidates() {
  const list = [];
  if (CFG.tokenFile) list.push(CFG.tokenFile);
  // Prefer paths near the app (daemon co-deployed beside it); fall back to global APPDATA last.
  list.push(path.join(process.cwd(), 'data', 'guardian.token'));
  list.push(path.join(APP_DIR, '..', 'output', 'data', 'guardian.token'));
  list.push(path.join(APP_DIR, 'data', 'guardian.token'));
  if (process.env.APPDATA) list.push(path.join(process.env.APPDATA, 'netbar', 'guardian.token'));
  if (process.env.HOME) list.push(path.join(process.env.HOME, '.config', 'netbar', 'guardian.token'));
  return list;
}

const badTokens = new Set(); // tokens known to be stale (old values from before a daemon restart)
function readToken() {
  for (const p of tokenCandidates()) {
    try {
      const t = fs.readFileSync(p, 'utf8').trim();
      if (t && !badTokens.has(t)) return { token: t, file: p };
    } catch (_) { /* try the next candidate */ }
  }
  return { token: '', file: '' };
}

function diagnostic() {
  const t = readToken();
  if (!t.token) return '守护服务未就绪（找不到 guardian.token），请先启动 y-client-netbar-user-guardian';
  return '';
}

// ---------- HTTP proxy: system proxy explicitly disabled, 2s timeout, reread token and retry once on 401 ----------

function requestJSON(method, urlPath, body, token, timeoutMs) {
  return new Promise((resolve) => {
    let target;
    try { target = new URL(urlPath, CFG.base); } catch (e) { resolve({ ok: false, status: 0, error: 'URL 无效: ' + e.message }); return; }
    const mod = target.protocol === 'https:' ? https : http;
    const payload = body === undefined || body === null ? null : Buffer.from(JSON.stringify(body), 'utf8');
    const req = mod.request({
      hostname: target.hostname,
      port: target.port || (target.protocol === 'https:' ? 443 : 80),
      path: target.pathname + target.search,
      method: method || 'GET',
      headers: Object.assign(
        { 'Content-Type': 'application/json', 'X-NetBar-Token': token || '' },
        payload ? { 'Content-Length': payload.length } : {}
      ),
      timeout: timeoutMs || 2000,
      agent: false, // bypass the system proxy to keep 127.0.0.1 direct
    }, (res) => {
      const chunks = [];
      res.on('data', (c) => chunks.push(c));
      res.on('end', () => {
        const raw = Buffer.concat(chunks).toString('utf8');
        let data = {};
        if (raw) { try { data = JSON.parse(raw); } catch (_) { data = {}; } }
        resolve({ ok: res.statusCode === 200, status: res.statusCode, data: data });
      });
    });
    req.on('timeout', () => req.destroy(new Error('请求超时')));
    req.on('error', (e) => resolve({ ok: false, status: 0, error: e.message }));
    if (payload) req.write(payload);
    req.end();
  });
}

async function apiCall(method, urlPath, body) {
  let t = readToken().token;
  if (!t) return { ok: false, status: 0, error: diagnostic() };
  let r = await requestJSON(method, urlPath, body, t, 2000);
  if (r.status === 401) {
    // The current token is stale: mark it bad and try the next candidate (daemon token rotation).
    badTokens.add(t);
    t = readToken().token;
    if (t) r = await requestJSON(method, urlPath, body, t, 2000);
  }
  if (!r.ok && !r.error) {
    const msg = (r.data && (r.data.error || r.data.message)) || '';
    r.error = 'HTTP ' + r.status + (msg ? ': ' + msg : '');
  }
  return r;
}

// ---------- Portal QR proxy: renderer never talks to the backend directly ----------
// Used by the full-screen idle lock: create a phone-confirmable ticket and poll its result.
function portalRequest(method, urlPath, body) {
  return new Promise((resolve) => {
    let target;
    try { target = new URL(urlPath, CFG.portal); } catch (e) { resolve({ ok: false, status: 0, error: 'URL 无效: ' + e.message }); return; }
    const mod = target.protocol === 'https:' ? https : http;
    const payload = body === undefined || body === null ? null : Buffer.from(JSON.stringify(body), 'utf8');
    const req = mod.request({
      hostname: target.hostname,
      port: target.port || (target.protocol === 'https:' ? 443 : 80),
      path: target.pathname + target.search,
      method: method || 'GET',
      headers: Object.assign(
        { 'Content-Type': 'application/json' },
        payload ? { 'Content-Length': payload.length } : {}
      ),
      timeout: 3000,
      agent: false,
    }, (res) => {
      const chunks = [];
      res.on('data', (c) => chunks.push(c));
      res.on('end', () => {
        const raw = Buffer.concat(chunks).toString('utf8');
        let data = {};
        if (raw) { try { data = JSON.parse(raw); } catch (_) { data = {}; } }
        resolve({ ok: res.statusCode === 200, status: res.statusCode, data: data });
      });
    });
    req.on('timeout', () => req.destroy(new Error('请求超时')));
    req.on('error', (e) => resolve({ ok: false, status: 0, error: e.message }));
    if (payload) req.write(payload);
    req.end();
  });
}

// ---------- System tray: right-click menu shows live balance and remaining time ----------

let tray = null;
let trayInfo = { balance: '¥--.--', time: '--:--', low: false, account: '' };
let quitting = false;

function trayMenuTemplate() {
  return [
    { label: '会员：' + (trayInfo.account || '未登录'), enabled: false },
    { label: '余额：' + trayInfo.balance, enabled: false },
    { label: '剩余时长：' + trayInfo.time, enabled: false },
    { type: 'separator' },
    { label: '显示主界面', click: () => showWindow() },
    { label: '退出', click: () => { quitting = true; app.quit(); } },
  ];
}

function refreshTray() {
  if (!tray) return;
  tray.setContextMenu(Menu.buildFromTemplate(trayMenuTemplate()));
  tray.setToolTip('余额 ' + trayInfo.balance + ' · 剩余 ' + trayInfo.time);
}

function createTray() {
  try {
    // 品牌图标优先（已复制到 ui/icons），缺失时回退旧托盘图，避免托盘失效。
    const brandPath = path.join(APP_DIR, 'icons', 'favicon-32x32.png');
    const legacyPath = path.join(APP_DIR, 'assets', 'tray.png');
    const iconPath = fs.existsSync(brandPath) ? brandPath : legacyPath;
    const img = fs.existsSync(iconPath) ? nativeImage.createFromPath(iconPath) : nativeImage.createEmpty();
    tray = new Tray(img.isEmpty() ? nativeImage.createEmpty() : img);
    tray.on('double-click', () => showWindow());
    refreshTray();
    log('系统托盘已创建');
  } catch (e) {
    log('托盘创建失败: ' + e.message);
    tray = null;
  }
}

// ---------- Window ----------

let win = null;
let snapshotDone = false;

// 应用窗口图标：优先 ico，缺失时回退 png；仅用于窗口/任务栏，不影响截图内容。
function appIcon() {
  const dir = path.join(APP_DIR, 'icons');
  let img = nativeImage.createFromPath(path.join(dir, 'favicon.ico'));
  if (img.isEmpty()) img = nativeImage.createFromPath(path.join(dir, 'favicon-128x128.png'));
  return img.isEmpty() ? undefined : img;
}

function showWindow() {
  if (!win) { createWindow(); return; }
  if (win.isMinimized()) win.restore();
  win.show();
  win.focus();
}

function createWindow() {
  const primary = screen.getPrimaryDisplay().workAreaSize;
  const w = Math.min(CFG.width, primary.width - 40);
  const h = Math.min(CFG.height, primary.height - 40);
  win = new BrowserWindow({
    width: w,
    height: h,
    minWidth: 960,
    minHeight: 540,
    frame: false, // custom game-style title bar; maximize/minimize use native Electron APIs
    icon: appIcon(),
    backgroundColor: '#070b16',
    show: false,
    webPreferences: {
      preload: path.join(APP_DIR, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: false,
    },
  });

  win.loadFile(path.join(APP_DIR, 'renderer', 'index.html'));
  win.once('ready-to-show', () => win.show());
  // Close doesn't quit: hide to the tray and keep billing monitoring running (tray right-click truly exits).
  win.on('close', (e) => {
    if (!quitting && !CFG.snapshot) {
      e.preventDefault();
      win.hide();
      log('窗口已隐藏到托盘');
    }
  });
  win.on('closed', () => { win = null; });

  if (CFG.debug) win.webContents.openDevTools({ mode: 'detach' });
  log('窗口已创建 ' + w + 'x' + h + ' base=' + CFG.base + ' token=' + (readToken().file || '(none)'));
}

app.whenReady().then(() => {
  createWindow();
  if (!CFG.snapshot) createTray(); // no tray in snapshot mode, to avoid stray processes
  app.on('activate', () => { if (BrowserWindow.getAllWindows().length === 0) createWindow(); });
});

app.on('before-quit', () => { quitting = true; });
app.on('window-all-closed', () => {
  // Keep running in the background when a tray exists; quit when there is none (snapshot mode).
  if (!tray && process.platform !== 'darwin') app.quit();
});

// ---------- IPC ----------

ipcMain.handle('api', async (_e, method, urlPath, body) => apiCall(method, urlPath, body));

ipcMain.handle('config', () => ({
  base: CFG.base,
  portal: CFG.portal,
  lang: CFG.lang,
  sidebar: CFG.sidebar,
  detail: CFG.detail,
  snapshot: CFG.snapshot,
  uiConfig: UI_CFG,
  uiConfigPath: uiCfgPath,
}));

ipcMain.handle('ui-config-set', (_e, patch) => {
  const next = saveUiConfig(patch);
  Object.assign(UI_CFG, next);
  return { ok: true, config: next };
});

ipcMain.handle('win', (_e, action) => {
  if (!win) return { ok: false };
  switch (action) {
    case 'minimize': win.minimize(); return { ok: true };
    case 'maximize': win.isMaximized() ? win.restore() : win.maximize(); return { ok: true, maximized: win.isMaximized() };
    case 'close': win.close(); return { ok: true };
    case 'hide': win.hide(); return { ok: true };
    case 'state': return { ok: true, maximized: win.isMaximized() };
    case 'devtools': win.webContents.toggleDevTools(); return { ok: true };
    case 'fullscreen': if (!win.isFullScreen()) win.setFullScreen(true); return { ok: true, fullscreen: true };
    case 'unfullscreen': if (win.isFullScreen()) win.setFullScreen(false); return { ok: true, fullscreen: false };
    default: return { ok: false, error: '未知窗口操作: ' + action };
  }
});

// QR tickets for the idle lock: create via the public scene, poll for phone approval.
ipcMain.handle('qr', async (_e, action, payload) => {
  const p = payload || {};
  if (action === 'create') {
    return portalRequest('POST', '/api/auth/qr/console', {
      scene: p.scene || 'mobile_entry',
      end_ref: p.end_ref || 'client',
    });
  }
  if (action === 'poll') {
    const ticket = String(p.ticket || '');
    if (!/^[A-Za-z0-9_-]+$/.test(ticket)) return { ok: false, error: '票据无效' };
    return portalRequest('GET', '/api/auth/qr/challenges/' + encodeURIComponent(ticket));
  }
  return { ok: false, error: '未知二维码操作: ' + action };
});

ipcMain.handle('open-external', async (_e, url) => {
  if (typeof url !== 'string' || !/^https?:\/\//i.test(url)) return { ok: false, error: '仅允许 http/https 链接' };
  try { await shell.openExternal(url); return { ok: true }; }
  catch (e) { return { ok: false, error: e.message }; }
});

// The renderer pushes billing info after each session poll to refresh the tray menu.
ipcMain.on('tray-update', (_e, info) => {
  if (!info) return;
  trayInfo = {
    balance: String(info.balance || trayInfo.balance),
    time: String(info.time || trayInfo.time),
    low: Boolean(info.low),
    account: String(info.account || trayInfo.account),
  };
  refreshTray();
});

// Snapshot mode: the renderer calls this once data is ready; saves a PNG and exits for end-to-end visual checks.
ipcMain.handle('snapshot-ready', async (_e, targetPath) => {
  if (snapshotDone || !win || !targetPath) return { ok: false };
  snapshotDone = true;
  try {
    const img = await win.webContents.capturePage();
    fs.mkdirSync(path.dirname(targetPath), { recursive: true });
    fs.writeFileSync(targetPath, img.toPNG());
    log('截图已保存: ' + targetPath);
  } catch (e) {
    log('截图失败: ' + e.message);
  }
  setTimeout(() => { quitting = true; app.quit(); }, 150);
  return { ok: true };
});
