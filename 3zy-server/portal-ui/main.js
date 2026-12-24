// 3zy-server dashboard (Electron main process)
// Three data sources: portald /api/connections (connection topology), clientmgrd /api/machines (clients), layer3d /health (layer3).
// The main process handles concurrent HTTP fetching and snapshot aggregation; the renderer only displays. Any failed source only records an error without blocking the others.

const { app, BrowserWindow, ipcMain, screen, shell, nativeImage, Tray, Menu, dialog } = require('electron');
const http = require('http');
const https = require('https');
const fs = require('fs');
const path = require('path');
const { encodeGif } = require('./gifenc');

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
  // 便携版 exe（PORTABLE_EXECUTABLE_DIR）/ AppImage（APPIMAGE）取自身同目录；macOS 配置在 .app/Contents；其余安装版取 exe 同目录；开发取源码目录。
  let cfgDir;
  if (process.env.PORTABLE_EXECUTABLE_DIR) cfgDir = process.env.PORTABLE_EXECUTABLE_DIR;
  else if (process.env.APPIMAGE) cfgDir = path.dirname(process.env.APPIMAGE);
  else if (app.isPackaged) cfgDir = process.platform === 'darwin' ? path.join(path.dirname(process.execPath), '..') : path.dirname(process.execPath);
  else cfgDir = APP_DIR;
  const cfgPath = args.config || path.join(cfgDir, 'portal-ui.json');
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
    bigscreen: Boolean(args.bigscreen || f.bigscreen || false),
    gamesAll: Boolean(args['games-all'] || f.gamesAll || false),
    snapshot: args.snapshot || '',
    // 拓扑 GIF 主动导出模式：--export-gif=<路径> [--gif-frames=N] [--gif-interval=ms] [--gif-width=px]
    exportGif: args['export-gif'] || '',
    gifFrames: Number(pick('gif-frames', 24)),
    gifInterval: Number(pick('gif-interval', 100)),
    gifWidth: Number(pick('gif-width', 720)),
    gifColors: Number(pick('gif-colors', 256)),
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

// 通用请求：支持 method / body，返回 {ok,status,data,error}。仅放行 http/https（白名单）。
function requestJSON(method, url, body, timeoutMs) {
  return new Promise((resolve) => {
    let target;
    try { target = new URL(url); } catch (e) { resolve({ ok: false, status: 0, error: 'URL 无效: ' + e.message }); return; }
    if (target.protocol !== 'http:' && target.protocol !== 'https:') {
      resolve({ ok: false, status: 0, error: '仅允许 http/https 请求' }); return;
    }
    const mod = target.protocol === 'https:' ? https : http;
    let payload = null;
    if (body !== undefined && body !== null) {
      try { payload = JSON.stringify(body); }
      catch (e) { resolve({ ok: false, status: 0, error: '请求体序列化失败: ' + e.message }); return; }
    }
    const headers = {};
    if (payload !== null) {
      headers['Content-Type'] = 'application/json';
      headers['Content-Length'] = Buffer.byteLength(payload);
    }
    const req = mod.request({
      hostname: target.hostname,
      port: target.port || (target.protocol === 'https:' ? 443 : 80),
      path: target.pathname + target.search,
      method: method || 'GET',
      timeout: timeoutMs || CFG.timeout,
      headers,
      agent: false,
    }, (res) => {
      const chunks = [];
      res.on('data', (c) => chunks.push(c));
      res.on('end', () => {
        const raw = Buffer.concat(chunks).toString('utf8');
        const status = res.statusCode || 0;
        let data = null;
        try { data = raw ? JSON.parse(raw) : null; }
        catch (e) { resolve({ ok: false, status, error: '解析失败: ' + e.message }); return; }
        if (status < 200 || status >= 300) { resolve({ ok: false, status, data, error: 'HTTP ' + status }); return; }
        resolve({ ok: true, status, data, error: '' });
      });
    });
    req.on('timeout', () => req.destroy(new Error('请求超时')));
    req.on('error', (e) => resolve({ ok: false, status: 0, error: e.message }));
    if (payload !== null) req.write(payload);
    req.end();
  });
}

// 轮询用的便捷封装（保持原有行为）。
function fetchJSON(url, timeoutMs) {
  return requestJSON('GET', url, null, timeoutMs);
}

// 程序名中英文显示的内置回退副本；唯一来源为 docs/translations.json。
const BUILTIN_TRANSLATIONS = {
  idc: { zh: '数据中心', en: 'IDC' },
  disklessd: { zh: '无盘服务', en: 'Diskless Service' },
  'y-client-netbar-user-guardian': { zh: '顾客机守护', en: 'Guardian Service' },
  portald: { zh: '门户中心', en: 'Portal Center' },
  clientmgrd: { zh: '客户机管理', en: 'Client Manager' },
  layer3d: { zh: '游戏更新服务', en: 'Game Update Service' },
  'y-client-netbar-user-patcher': { zh: '补丁服务', en: 'Patch Service' },
  cashierd: { zh: '收银台服务端', en: 'Cashier Server' },
  'y-client-netbar-user-ui': { zh: '顾客客户端', en: 'Client UI' },
  'y-client-cashier': { zh: '收银台', en: 'Cashier Terminal' },
  clients: { zh: '客户机', en: 'Clients' },
};

async function pollOnce() {
  const [conns, machines, layer, overview] = await Promise.all([
    fetchJSON(CFG.portald.replace(/\/$/, '') + '/api/connections'),
    fetchJSON(CFG.clientmgr.replace(/\/$/, '') + '/api/machines'),
    fetchJSON(CFG.layer3d.replace(/\/$/, '') + '/health'),
    fetchJSON(CFG.portald.replace(/\/$/, '') + '/api/overview'),
  ]);
  return {
    updated_at: new Date().toISOString(),
    conns: conns.ok ? conns.data : null,
    conns_err: conns.ok ? '' : conns.error,
    overview: overview.ok ? overview.data : null,
    overview_err: overview.ok ? '' : overview.error,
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
let tray = null;
let lastSnapshot = null;
let quitting = false;

// 托盘整体状态：复用主进程已聚合的快照，不额外请求数据源。
function statusText() {
  const s = lastSnapshot || {};
  const conns = s.conns || {};
  const sum = conns.summary || {};
  const eps = conns.endpoints || [];
  const machines = s.machines || [];
  const online = machines.filter((m) => m && m.status === 'online').length;
  const progress = ((s.layer && s.layer.progress) || []);
  const done = progress.filter((p) => p.status === 'done').length;
  const failed = progress.filter((p) => p.status === 'failed').length;
  const badEps = eps.filter((e) => e.status && e.status !== 'up');
  const errs = [s.conns_err && ('portald: ' + s.conns_err), s.machines_err && ('clientmgrd: ' + s.machines_err), s.layer_err && ('layer3d: ' + s.layer_err)].filter(Boolean);
  const stamp = s.updated_at ? new Date(s.updated_at).toLocaleString('zh-CN', { hour12: false }) : '-';
  return [
    '三叶芽 服务端整体状态',
    '更新时间：' + stamp,
    '数据源：' + (errs.length ? ('异常 - ' + errs.join(' | ')) : '正常'),
    '连接：' + (sum.online || 0) + ' / ' + (sum.total || 0) + '，请求 ' + (sum.requests || 0) + '，失败 ' + (sum.failures || 0),
    '端点：' + (eps.length - badEps.length) + ' / ' + eps.length + ' 正常',
    '客户机：' + online + ' / ' + machines.length + ' 在线',
    '游戏分发：' + done + ' / ' + progress.length + ' 完成，' + failed + ' 失败',
    '分发节点：' + ((s.layer && s.layer.node_id) || '-'),
  ].join('\n');
}

function refreshTray() {
  if (!tray) return;
  // 菜单内容固定、状态实时读取；仅更新 tooltip，避免每 2 秒重建菜单导致闪烁。
  tray.setToolTip(statusText().split('\n').slice(0, 7).join(' | '));
}

function buildTrayMenu() {
  tray.setContextMenu(Menu.buildFromTemplate([
    { label: '显示 / 隐藏看板', click: () => { if (win && !win.isDestroyed()) win.isVisible() ? win.hide() : win.show(); } },
    { label: '查看整体状态', click: () => {
      dialog.showMessageBox({ type: 'info', title: '整体状态', message: statusText(), buttons: ['知道了'], noLink: true }).catch((e) => log('状态弹窗失败: ' + e.message));
    } },
    { label: '立即刷新', click: async () => { applySnapshot(await pollOnce()); } },
    { type: 'separator' },
    { label: '退出', click: () => { quitting = true; app.quit(); } },
  ]));
}

function createTray() {
  try {
    tray = new Tray(nativeImage.createFromPath(ICON_PATH));
    buildTrayMenu();
    refreshTray();
    tray.on('double-click', () => { if (win && !win.isDestroyed()) win.isVisible() ? win.hide() : win.show(); });
    log('系统托盘已创建');
  } catch (e) {
    tray = null;
    log('系统托盘不可用: ' + e.message);
  }
}

function applySnapshot(s) {
  lastSnapshot = s;
  if (win && !win.isDestroyed()) win.webContents.send('snapshot', s);
  refreshTray();
}

function createWindow() {
  const area = screen.getPrimaryDisplay().workAreaSize;
  win = new BrowserWindow({
    width: Math.min(CFG.width, area.width - 40),
    height: Math.min(CFG.height, area.height - 40),
    minWidth: 900, minHeight: 560,
    frame: false,
    backgroundColor: '#f4f7fb',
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
  // 有托盘时关闭按钮仅隐藏窗口，托盘可再次唤出；快照模式仍由 snapshot-ready 强制退出。
  win.on('close', (e) => { if (tray && !quitting) { e.preventDefault(); win.hide(); } });
  win.on('closed', () => { win = null; });
  if (CFG.debug) win.webContents.openDevTools({ mode: 'detach' });
  log('窗口已创建，数据源 portald=' + CFG.portald + ' clientmgr=' + CFG.clientmgr + ' layer3d=' + CFG.layer3d);
}

// ---------- 拓扑导出：截图 / GIF（CLI --export-gif 与工具栏按钮共用） ----------
// 把 .topo-wrap 内全部动画统一到同一周期（帧数 × 帧间隔），逐帧设定负延迟相位并暂停，
// capturePage 按帧取画面，内置编码器（gifenc.js）合成无缝循环 GIF。
async function waitRendererReady(timeoutMs = 30000) {
  const t0 = Date.now();
  for (;;) {
    if (await win.webContents.executeJavaScript('window.__appReady === true').catch(() => false)) return;
    if (Date.now() - t0 > timeoutMs) throw new Error('等待界面初始化超时');
    await new Promise((r) => setTimeout(r, 200));
  }
}

// 等待真实拓扑渲染完成（出现门户中心节点；连接不可用时 svg 只有错误文本，继续等待并重推快照）
async function waitTopologyRendered(timeoutMs = 90000) {
  const t0 = Date.now();
  for (;;) {
    if (await win.webContents.executeJavaScript(`!!document.querySelector('.topo-wrap svg .topo-node.center')`).catch(() => false)) return;
    if (Date.now() - t0 > timeoutMs) throw new Error('等待拓扑渲染超时');
    await new Promise((r) => setTimeout(r, 500));
    applySnapshot(lastSnapshot || (await pollOnce()));
  }
}

async function captureTopologyFrames(frames, interval) {
  const js = (expr) => win.webContents.executeJavaScript(expr);
  const loopSec = ((frames * interval) / 1000).toFixed(4);
  await js(`(() => { const t = document.querySelector('.tab[data-view="0"]'); if (t) t.click(); return 1; })()`);
  await new Promise((r) => setTimeout(r, 500));
  const rect = await js(`(() => { const r = document.querySelector('.topo-wrap').getBoundingClientRect(); return { x: Math.round(r.x), y: Math.round(r.y), width: Math.round(r.width), height: Math.round(r.height) }; })()`);
  const pngs = [];
  for (let i = 0; i < frames; i++) {
    const phase = ((i * interval) / 1000).toFixed(4);
    await js(`(() => {
      if (window.__gifPhase) window.__gifPhase.remove();
      const s = document.createElement('style');
      s.textContent = '.topo-wrap, .topo-wrap * { animation-duration: ${loopSec}s !important; animation-delay: -${phase}s !important; animation-play-state: paused !important; }';
      document.head.appendChild(s);
      window.__gifPhase = s;
      return 1;
    })()`);
    await js('new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))');
    const img = await win.webContents.capturePage(rect);
    pngs.push(img.toPNG());
    log('GIF 帧 ' + (i + 1) + '/' + frames + '（' + pngs[pngs.length - 1].length + ' B）');
  }
  await js(`(() => { if (window.__gifPhase) { window.__gifPhase.remove(); window.__gifPhase = null; } return 1; })()`);
  return pngs;
}

function stopPolling() { if (pollTimer) { clearInterval(pollTimer); pollTimer = null; } }
function resumePolling() {
  if (pollTimer) return;
  pollOnce().then(applySnapshot).catch(() => {});
  pollTimer = setInterval(async () => applySnapshot(await pollOnce()), Math.max(500, CFG.interval));
}

async function encodeTopologyGif(frames, interval) {
  const pngs = await captureTopologyFrames(frames, interval);
  return encodeGif(pngs, { delayMs: interval, targetWidth: CFG.gifWidth, maxColors: CFG.gifColors });
}

// CLI 导出模式（--export-gif=<路径>）：导出完成后自动退出
async function exportTopologyGif() {
  await waitRendererReady();
  stopPolling();
  await waitTopologyRendered();
  const frames = Math.max(8, CFG.gifFrames);
  const interval = Math.max(40, CFG.gifInterval);
  const gif = await encodeTopologyGif(frames, interval);
  fs.mkdirSync(path.dirname(CFG.exportGif), { recursive: true });
  fs.writeFileSync(CFG.exportGif, gif);
  log('拓扑 GIF 已导出: ' + CFG.exportGif + '（' + gif.length + ' B，' + frames + ' 帧 @ ' + interval + 'ms）');
  setTimeout(() => app.quit(), 150);
}

app.whenReady().then(() => {
  createWindow();
  if (CFG.exportGif) {
    exportTopologyGif().catch((e) => { log('拓扑 GIF 导出失败: ' + (e && e.message)); app.exit(1); });
    return;
  }
  createTray();
  app.on('activate', () => {
    if (win && !win.isDestroyed()) win.show();
    else if (BrowserWindow.getAllWindows().length === 0) createWindow();
  });
  pollOnce().then((snap) => {
    applySnapshot(snap);
    pollTimer = setInterval(async () => applySnapshot(await pollOnce()), Math.max(500, CFG.interval));
  });
});

app.on('window-all-closed', () => {
  if (pollTimer) clearInterval(pollTimer);
  if (tray || process.platform === 'darwin') return;
  app.quit();
});
app.on('before-quit', () => { quitting = true; });

ipcMain.handle('config', () => ({
  view: CFG.view,
  bigscreen: CFG.bigscreen,
  gamesAll: CFG.gamesAll,
  snapshot: CFG.snapshot,
  endpoints: { portald: CFG.portald, clientmgr: CFG.clientmgr, layer3d: CFG.layer3d },
}));
ipcMain.handle('refresh', async () => { const s = await pollOnce(); applySnapshot(s); return s; });
// 游戏分发重试：无 gameID 重试全部失败任务，有 gameID 仅重试该游戏。
// 走 layer3d（默认 127.0.0.1:19220），与 config 暴露的 layer3d 地址保持一致。
ipcMain.handle('layer-retry', async (_e, gameID) => {
  const base = String(CFG.layer3d || DEFAULT.layer3d).replace(/\/$/, '');
  const body = gameID ? { game_id: gameID } : {};
  const r = await requestJSON('POST', base + '/api/retry', body, CFG.timeout);
  if (r && r.ok) {
    const data = r.data || {};
    return { ok: true, retried: Number(data.retried || 0), error: '' };
  }
  return { ok: false, retried: 0, error: (r && r.error) || '重试请求失败' };
});
// 打开游戏目录：仅允许当前快照中 layer3d 回报的 install_dir，避免任意路径访问。
ipcMain.handle('open-path', async (_e, target) => {
  const p = String(target || '');
  const allowed = (((lastSnapshot && lastSnapshot.layer && lastSnapshot.layer.progress) || []).some((x) => x.install_dir === p));
  if (!p || !allowed) return { ok: false, error: '路径不在白名单内' };
  try { await shell.showItemInFolder(p); return { ok: true }; }
  catch (e) { return { ok: false, error: e.message }; }
});
// 渲染层通过 DASH.api(method, path, body) 调用 portald 上的分组等 API。
ipcMain.handle('api', (_e, method, apiPath, body) => {
  const p = String(apiPath == null ? '' : apiPath);
  if (!p.startsWith('/') || p.includes('..')) return { ok: false, status: 0, error: '非法 API 路径' };
  const url = CFG.portald.replace(/\/$/, '') + p;
  return requestJSON(String(method || 'GET').toUpperCase(), url, body, CFG.timeout);
});
// 程序名中英文显示：优先读取 docs/translations.json，失败回退内置副本。
ipcMain.handle('translations', () => {
  const file = path.join(APP_DIR, '..', '..', 'docs', 'translations.json');
  try {
    if (fs.existsSync(file)) {
      const data = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (data && typeof data === 'object' && !Array.isArray(data)) return data;
    }
  } catch (e) { log('翻译文件读取失败，使用内置副本: ' + e.message); }
  return BUILTIN_TRANSLATIONS;
});
ipcMain.handle('open-external', (_e, url) => openExternalSafe(url));
ipcMain.handle('win', (_e, action) => {
  if (!win) return { ok: false };
  switch (action) {
    case 'minimize': win.minimize(); return { ok: true };
    case 'maximize': win.isMaximized() ? win.restore() : win.maximize(); return { ok: true, maximized: win.isMaximized() };
    case 'fullscreen': win.setFullScreen(true); return { ok: true };
    case 'restore': win.setFullScreen(false); if (win.isMaximized()) win.restore(); return { ok: true };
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

// 工具栏按钮：保存连接拓扑画布截图（PNG）
ipcMain.handle('topology-shot', async () => {
  try {
    if (!win || win.isDestroyed()) return { ok: false, error: '窗口未就绪' };
    const r = await dialog.showSaveDialog(win, {
      title: '保存连接拓扑截图',
      defaultPath: 'portal-topology.png',
      filters: [{ name: 'PNG 图片', extensions: ['png'] }],
    });
    if (r.canceled || !r.filePath) return { ok: true, canceled: true };
    await waitRendererReady(10000);
    await waitTopologyRendered(30000);
    const rect = await win.webContents.executeJavaScript(`(() => { const r = document.querySelector('.topo-wrap').getBoundingClientRect(); return { x: Math.round(r.x), y: Math.round(r.y), width: Math.round(r.width), height: Math.round(r.height) }; })()`);
    const img = await win.webContents.capturePage(rect);
    fs.writeFileSync(r.filePath, img.toPNG());
    log('拓扑截图已保存: ' + r.filePath);
    return { ok: true, path: r.filePath };
  } catch (e) { return { ok: false, error: e && e.message }; }
});

// 工具栏按钮：导出连接拓扑循环 GIF（导出期间暂停快照轮询，完成后恢复）
ipcMain.handle('topology-gif', async () => {
  try {
    if (!win || win.isDestroyed()) return { ok: false, error: '窗口未就绪' };
    const r = await dialog.showSaveDialog(win, {
      title: '导出连接拓扑 GIF',
      defaultPath: 'portal-topology.gif',
      filters: [{ name: 'GIF 动画', extensions: ['gif'] }],
    });
    if (r.canceled || !r.filePath) return { ok: true, canceled: true };
    await waitRendererReady(10000);
    stopPolling();
    try {
      await waitTopologyRendered(60000);
      const frames = Math.max(8, CFG.gifFrames);
      const interval = Math.max(40, CFG.gifInterval);
      const gif = await encodeTopologyGif(frames, interval);
      fs.writeFileSync(r.filePath, gif);
      log('拓扑 GIF 已导出: ' + r.filePath + '（' + gif.length + ' B，' + frames + ' 帧 @ ' + interval + 'ms）');
      return { ok: true, path: r.filePath };
    } finally {
      resumePolling();
    }
  } catch (e) { return { ok: false, error: e && e.message }; }
});
