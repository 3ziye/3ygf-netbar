// 收银端 Electron 主进程（与顾客机/服务端看板同一套约定）：
// 只负责开窗口并加载本机 y-client-cashier :19300 收银台页面；业务数据全部在 cashierd（服务端），
// 渲染进程不持有任何密钥。y-client-cashier 未就绪时自动重试，避免启动顺序竞态。
//
// 托盘常驻：点关闭最小化到托盘，右键托盘提供常用操作
//（显示收银台 / 刷新页面 / 服务连接状态 / 开机自启 / 退出）。

const { app, BrowserWindow, Tray, Menu, nativeImage } = require('electron');
const path = require('path');

const DEFAULT_BASE = 'http://127.0.0.1:19300';

function parseArgs() {
  const out = {};
  for (const a of process.argv.slice(app.isPackaged ? 1 : 2)) {
    const m = /^--([^=]+)(?:=(.*))?$/.exec(a);
    if (m) out[m[1]] = m[2] === undefined ? true : m[2];
  }
  return out;
}

function resolveBase() {
  const args = parseArgs();
  if (args.base) return String(args.base);
  if (process.env.NETBAR_CASHIER_URL) return process.env.NETBAR_CASHIER_URL;
  // 默认取程序同目录 y-client-cashier-ui.json（可选）；便携版 / AppImage 取自身同目录，macOS 配置在 .app/Contents。
  try {
    let cfgDir;
    if (process.env.PORTABLE_EXECUTABLE_DIR) cfgDir = process.env.PORTABLE_EXECUTABLE_DIR;
    else if (process.env.APPIMAGE) cfgDir = path.dirname(process.env.APPIMAGE);
    else if (app.isPackaged) cfgDir = process.platform === 'darwin' ? path.join(path.dirname(process.execPath), '..') : path.dirname(process.execPath);
    else cfgDir = __dirname;
    const cfgPath = args.config || path.join(cfgDir, 'y-client-cashier-ui.json');
    const cfg = JSON.parse(require('fs').readFileSync(cfgPath, 'utf8'));
    if (cfg.base) return String(cfg.base);
  } catch (_) { /* 无配置文件属正常 */ }
  return DEFAULT_BASE;
}

const BASE = resolveBase();

let win = null;
let tray = null;
let quitting = false; // 区分"点关闭进托盘"与托盘菜单里的"退出"

function showWindow(loadUrl) {
  if (!win || win.isDestroyed()) { createWindow(loadUrl); return; }
  if (win.isMinimized()) win.restore();
  win.show();
  win.focus();
  if (loadUrl) win.loadURL(loadUrl).catch(() => {});
}

function createWindow(loadUrl) {
  win = new BrowserWindow({
    width: 1360,
    height: 900,
    minWidth: 1024,
    minHeight: 680,
    title: '三叶芽 · 收银台',
    // 琥珀棕三叶图标（tools/icongen -sync-apps 同步生成，随主题更新）。
    icon: path.join(__dirname, 'icon.ico'),
    backgroundColor: '#0b1120',
    autoHideMenuBar: true,
    webPreferences: {
      nodeIntegration: false,
      contextIsolation: true,
      sandbox: true,
    },
  });
  win.removeMenu();

  const load = () => win.loadURL(loadUrl || BASE).catch(() => {
    // y-client-cashier 还没起来：2 秒后重试。
    if (!win || win.isDestroyed()) return;
    setTimeout(() => { if (win && !win.isDestroyed()) load(); }, 2000);
  });
  load();
  win.on('page-title-updated', (e) => e.preventDefault());
  // 点关闭 = 最小化到托盘（收银机常驻），真正退出走托盘菜单"退出"。
  win.on('close', (e) => {
    if (!quitting) {
      e.preventDefault();
      win.hide();
    }
  });
  win.on('closed', () => { win = null; });
}

function createTray() {
  const icon = nativeImage.createFromPath(path.join(__dirname, 'icon.ico'));
  tray = new Tray(icon);
  tray.setToolTip('三叶芽 · 收银台');
  tray.setContextMenu(Menu.buildFromTemplate([
    { label: '显示收银台', click: () => showWindow(BASE) },
    { label: '刷新页面', click: () => { if (win && !win.isDestroyed()) win.reload(); } },
    { type: 'separator' },
    { label: '服务连接状态', click: () => showWindow(`${BASE}/health`) },
    {
      label: '开机自启',
      type: 'checkbox',
      checked: app.getLoginItemSettings().openAtLogin,
      click: (item) => app.setLoginItemSettings({ openAtLogin: item.checked }),
    },
    { type: 'separator' },
    { label: '退出', click: () => { quitting = true; app.quit(); } },
  ]));
  tray.on('double-click', () => showWindow());
}

app.whenReady().then(() => {
  createWindow();
  try { createTray(); } catch (_) { /* 托盘不可用时退化为普通窗口 */ }
});
// 托盘常驻：关窗不退出；仅当托盘也没建成时才随窗口关闭退出。
app.on('window-all-closed', () => { if (!tray) app.quit(); });
