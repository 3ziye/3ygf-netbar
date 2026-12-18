// 客户端渲染逻辑：只通过 preload 暴露的 netbar 桥调用本机守护服务。
// 界面状态全部在渲染进程维护；token、HTTP、窗口控制在主进程。
'use strict';

const $ = (id) => document.getElementById(id);
const NET = window.netbar;
const POLL_MS = 5000;

// 默认 17yoo 明亮风：浅色背景 + 白卡片 + 橙红强调色。
const DEFAULT_THEME = {
  primary: '#ff5a36', accent: '#ff9f2e', background: '#f5f6fa', surface: '#ffffff',
  header: '#ffffff', sidebar: '#ffffff', text: '#2b2f38', sub_text: '#8a909c',
  border: '#eceff4', hot: '#ff3b30',
};

// 服务端 layout.theme 只允许覆盖强调色类变量，背景/表面等结构色保持明亮不被改回深色。
const ACCENT_KEYS = ['primary', 'accent', 'hot'];

// 皮肤预设：server=跟随服务端下发色值，yiyoo=默认明亮风，其余为可选的深色皮肤。
// 选择持久化到本机 ui-config。
const SKINS = {
  yiyoo: { primary: '#ff5a36', accent: '#ff9f2e', background: '#f5f6fa', surface: '#ffffff', header: '#ffffff', sidebar: '#ffffff', text: '#2b2f38', sub_text: '#8a909c', border: '#eceff4', hot: '#ff3b30' },
  server: { primary: '#ff5a36', accent: '#ff9f2e', background: '#f5f6fa', surface: '#ffffff', header: '#ffffff', sidebar: '#ffffff', text: '#2b2f38', sub_text: '#8a909c', border: '#eceff4', hot: '#ff3b30' },
  deepsea: { primary: '#22d3ee', accent: '#a855f7', background: '#070b16', surface: '#101a2e', header: '#0d1526', sidebar: '#0b1220', text: '#e6f1ff', sub_text: '#8ba3c7', border: '#1e3a5f', hot: '#f472b6' },
  violet: { primary: '#a855f7', accent: '#22d3ee', background: '#0b0716', surface: '#171029', header: '#120c22', sidebar: '#0e0a1c', text: '#e6f1ff', sub_text: '#8ba3c7', border: '#3b2170', hot: '#f472b6' },
  emerald: { primary: '#34d399', accent: '#22d3ee', background: '#04120e', surface: '#0c221b', header: '#081a14', sidebar: '#061610', text: '#e6f1ff', sub_text: '#8ba3c7', border: '#17493a', hot: '#fbbf24' },
  ember: { primary: '#fb7185', accent: '#fbbf24', background: '#140708', surface: '#241012', header: '#1b0a0c', sidebar: '#150809', text: '#e6f1ff', sub_text: '#8ba3c7', border: '#5c2229', hot: '#f97316' },
  amber: { primary: '#fbbf24', accent: '#f472b6', background: '#120d04', surface: '#221a0c', header: '#191206', sidebar: '#140e05', text: '#e6f1ff', sub_text: '#8ba3c7', border: '#5c4713', hot: '#fb7185' },
};

const state = {
  cfg: null,
  boot: null,
  items: [],          // 统一条目（menu + games 去重合并）
  menuTree: [],       // IDC 菜单树
  layout: null,
  lang: 'zh-CN',
  connected: false,
  tokenErr: '',
  loggedIn: false,
  alert: '',
  lastCmd: '',
  activeNodeID: '',   // 左侧唯一选中节点 ID
  viewMode: '',       // 一级入口内建视图：home=精选 / recent=点击历史 / ''=按 filter_cats 正常过滤
  activeFilters: [],
  activeGameIDs: [],
  activeSubID: '',
  subLinks: [],
  display: 'grid',   // 内容展现形式：grid=卡片网格 / rank=分类排行榜（菜单节点 display 字段）
  webTarget: '',
  query: '',
  activeKeyword: '',
  detailItem: null,
  lastStatus: '',
  snapshotPath: '',
  // 本机持久化配置（主进程 ui-config.json）：语言/皮肤/触屏/大字体/点击统计
  uiConfig: { skin: 'yiyoo', touchMode: false, bigFont: false, clicks: {} },
  session: null,      // 最近一次会话信息（仅托盘展示，界面不显示计费数据）
};

// ---------- 工具 ----------
function escapeHtml(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, (c) =>
    ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
function val(o, k, def) { return o && o[k] !== undefined && o[k] !== null && o[k] !== '' ? o[k] : def; }
function arr(v) { return Array.isArray(v) ? v : []; }

// 图片地址判定：本地代理 http(s) 与 data: 都算图片；glyph 名（fire/game/globe 等）不算。
function isImageURL(s) {
  return typeof s === 'string' && /^(https?:\/\/|data:)/i.test(s.trim());
}

// 渲染前统一游戏字段：图标保留原值，封面取图片图标或 screenshots[0]，其余字段规整后原样保留。
function normalizeGame(item) {
  const g = item || {};
  const out = Object.assign({}, g);
  const icon = val(g, 'icon', '');
  const shots = arr(g.screenshots).filter(isImageURL);
  out.icon = icon;
  out.cover = isImageURL(icon) ? icon : (shots[0] || '');
  out.screenshots = shots;
  out.name = val(g, 'name', '');
  out.category = val(g, 'category', '网吧游戏');
  out.tags = arr(g.tags);
  out.description = val(g, 'description', '');
  out.launch_args = val(g, 'launch_args', '');
  return out;
}

function toast(msg, isErr) {
  const stack = $('toastStack');
  const el = document.createElement('div');
  el.className = 'toast' + (isErr ? ' err' : '');
  el.textContent = msg;
  stack.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .25s'; }, 3200);
  setTimeout(() => el.remove(), 3500);
}

function setStatus(msg, warn) {
  if (msg === state.lastStatus && !warn) return;
  state.lastStatus = msg;
  const line = $('statusLine');
  line.textContent = msg || '';
  line.classList.toggle('warn', !!warn);
}

// ---------- 主题 ----------
const WELCOME_DEFAULT = '欢迎光临，游戏愉快';

// 欢迎语不展示任何计费/上下机信息，服务端若下发相关内容则回退到中性文案。
function safeWelcome(text) {
  const s = String(text == null ? '' : text).trim();
  if (!s) return WELCOME_DEFAULT;
  if (/(余额|剩余|时长|上机|下机|计费|充值|会员|账户|¥|元)/.test(s)) return WELCOME_DEFAULT;
  return s;
}

function applyTheme(layout) {
  // 基础为 17yoo 明亮风；皮肤预设可整体覆盖，服务端只覆盖强调色。
  const t = Object.assign({}, DEFAULT_THEME);
  const skin = SKINS[state.uiConfig.skin];
  if (skin) Object.assign(t, skin);
  const server = (layout && layout.theme) || {};
  for (const k of ACCENT_KEYS) {
    if (server[k] !== undefined && server[k] !== null && server[k] !== '') t[k] = server[k];
  }
  const root = document.documentElement.style;
  root.setProperty('--primary', val(t, 'primary', DEFAULT_THEME.primary));
  root.setProperty('--accent', val(t, 'accent', DEFAULT_THEME.accent));
  root.setProperty('--bg', val(t, 'background', DEFAULT_THEME.background));
  root.setProperty('--surface', val(t, 'surface', DEFAULT_THEME.surface));
  root.setProperty('--header', val(t, 'header', DEFAULT_THEME.header));
  root.setProperty('--sidebar', val(t, 'sidebar', DEFAULT_THEME.sidebar));
  root.setProperty('--text', val(t, 'text', DEFAULT_THEME.text));
  root.setProperty('--sub', val(t, 'sub_text', DEFAULT_THEME.sub_text));
  root.setProperty('--border', val(t, 'border', DEFAULT_THEME.border));
  root.setProperty('--hot', val(t, 'hot', DEFAULT_THEME.hot));
  const h = (layout && layout.header) || {};
  const s = (layout && layout.search) || {};
  const f = (layout && layout.footer) || {};
  $('logo').textContent = val(h, 'logo', '游戏菜单');
  $('welcome').textContent = safeWelcome(val(h, 'welcome', WELCOME_DEFAULT));
  $('searchInput').placeholder = val(s, 'placeholder', '搜索游戏 / 软件');
  $('searchBtn').textContent = val(s, 'button', '搜 索');
  document.title = val(h, 'logo', '游戏菜单');
  const ftxt = val(f, 'text', '');
  $('footerText').textContent = ftxt;
  $('footerAd').hidden = !(f.enabled !== false && ftxt);
}

// ---------- 触屏 / 大字体模式（持久化） ----------
function applyUiMode() {
  document.body.classList.toggle('touch-mode', !!state.uiConfig.touchMode);
  document.body.classList.toggle('big-font', !!state.uiConfig.bigFont);
}

function saveUi(patch) {
  Object.assign(state.uiConfig, patch || {});
  if (NET.setUiConfig) NET.setUiConfig(patch || {});
  applyUiMode();
}

// ---------- 点击统计（排行榜排序第三关键字，持久化） ----------
function bumpClick(id) {
  if (!id) return;
  const clicks = state.uiConfig.clicks || {};
  clicks[id] = (clicks[id] || 0) + 1;
  saveUi({ clicks });
}

// 排行榜排序：热度分 > 销量 > 本地点击量 > 原列表序。
function rankSort(list) {
  const clicks = state.uiConfig.clicks || {};
  return list.map((it, i) => ({ it, i })).sort((a, b) => {
    const ha = Number(a.it.hot_score) || 0, hb = Number(b.it.hot_score) || 0;
    if (ha !== hb) return hb - ha;
    const sa = Number(a.it.sales) || 0, sb = Number(b.it.sales) || 0;
    if (sa !== sb) return sb - sa;
    const ca = clicks[a.it.id] || 0, cb = clicks[b.it.id] || 0;
    if (ca !== cb) return cb - ca;
    return a.i - b.i;
  }).map((x) => x.it);
}

// ---------- 数据合并 ----------
function buildItems(boot) {
  const map = new Map();
  for (const g of arr(boot.games)) if (g && g.id) map.set(g.id, Object.assign({}, g));
  for (const m of arr(boot.menu)) {
    if (!m || !m.id) continue;
    const prev = map.get(m.id) || {};
    // menu 中的非空字段覆盖，空字段保留 games 的详情数据
    const merged = Object.assign({}, prev);
    for (const k of Object.keys(m)) if (m[k] !== '' && m[k] != null) merged[k] = m[k];
    map.set(m.id, merged);
  }
  return Array.from(map.values()).map(normalizeGame);
}

function sortNodes(nodes) {
  return arr(nodes).slice().sort((a, b) => (Number(a.sort_order) || 0) - (Number(b.sort_order) || 0));
}

function enabledNodes(nodes) {
  return sortNodes(nodes).filter((n) => n && n.enabled !== false && n.label);
}

// ---------- 左侧菜单 ----------
function renderSidebar() {
  const nav = $('sidebarNav');
  nav.innerHTML = '';
  const roots = enabledNodes(state.menuTree);
  const links = roots.length ? roots.map((n) => ({
    id: n.id, label: n.label, icon: n.icon || 'game', node: n,
  })) : arr(state.layout && state.layout.sidebar).filter((l) => l && l.label).map((l) => ({
    id: l.id || l.category, label: l.label, icon: l.icon || 'game',
    filters: arr(l.filter_cats), category: l.category || '', target: l.target || '',
  }));

  for (const link of links) {
    const btn = document.createElement('button');
    btn.className = 'side-item' + (state.activeNodeID === link.id ? ' active' : '');
    btn.dataset.id = link.id;
    btn.innerHTML = '<span class="side-icon">' + sideIconHTML(link.icon) + '</span>' +
      '<span class="side-label">' + escapeHtml(link.label) + '</span>';
    btn.addEventListener('click', () => {
      if (link.node) onMenuNode(link.node);
      else onLegacyLink(link);
    });
    nav.appendChild(btn);
  }
}

// 单色描边图标（currentColor），比彩色 emoji 更融入科技风侧栏
const ICONS = {
  fire: '<svg viewBox="0 0 16 16"><path d="M8 1.5c.5 2-1.5 3-1.5 5a3.5 3.5 0 0 0 7 0c0-2.2-2-3.4-2.2-5.2C10.4 2.4 9.3 1.6 8 1.5Z"/><path d="M8 9.2a1.6 1.6 0 0 1-1.4-2.4c.2-.4.6-.7.6-1.2"/></svg>',
  game: '<svg viewBox="0 0 16 16"><rect x="1.5" y="4.5" width="13" height="8" rx="2.5"/><path d="M4.5 7v2M3.5 8h2M11 7.5h.01M12.5 9h.01"/></svg>',
  globe: '<svg viewBox="0 0 16 16"><circle cx="8" cy="8" r="6"/><path d="M2.5 8h11M8 2c-3.6 3.4-3.6 8.6 0 12M8 2c3.6 3.4 3.6 8.6 0 12"/></svg>',
  tool: '<svg viewBox="0 0 16 16"><path d="M10.5 2.2a3.6 3.6 0 0 0-3.2 5.1l-4.1 4.1a1.2 1.2 0 0 0 1.7 1.7l4.1-4.1a3.6 3.6 0 0 0 5.1-3.2l-2 2-1.9-.4-.4-1.9 2-2Z"/></svg>',
  star: '<svg viewBox="0 0 16 16"><path d="M8 1.8 9.9 5.7l4.2.6-3 3 .7 4.3L8 11.6l-3.8 2 .7-4.3-3-3 4.2-.6L8 1.8Z"/></svg>',
  office: '<svg viewBox="0 0 16 16"><path d="M3.5 2h6l3 3v9h-9V2Z"/><path d="M9.5 2v3h3M5.5 8h5M5.5 10.5h5"/></svg>',
  media: '<svg viewBox="0 0 16 16"><rect x="1.5" y="3.5" width="13" height="9" rx="1.5"/><path d="M7 6.2 10.2 8 7 9.8V6.2Z"/></svg>',
  rank: '<svg viewBox="0 0 16 16"><path d="M5 2.5h6v3a3 3 0 0 1-6 0v-3Z"/><path d="M5 3.5H3a1.5 1.5 0 0 0 1.8 2.2M11 3.5h2a1.5 1.5 0 0 1-1.8 2.2M8 8.5v2.5M6 13.5h4"/></svg>',
  home: '<svg viewBox="0 0 16 16"><path d="M2.2 7.4 8 2.4l5.8 5"/><path d="M4 7v6.2h8V7"/><path d="M6.4 13.2V9.4h3.2v3.8"/></svg>',
  history: '<svg viewBox="0 0 16 16"><path d="M8 2.6a5.4 5.4 0 1 1-5.2 6.9"/><path d="M2.2 3.4v3.5h3.5"/><path d="M8 5v3.1l2.3 1.4"/></svg>',
  grid: '<svg viewBox="0 0 16 16"><rect x="2.3" y="2.3" width="4.6" height="4.6" rx="1"/><rect x="9.1" y="2.3" width="4.6" height="4.6" rx="1"/><rect x="2.3" y="9.1" width="4.6" height="4.6" rx="1"/><rect x="9.1" y="9.1" width="4.6" height="4.6" rx="1"/></svg>',
};
function iconOf(name) {
  return ICONS[name] || ICONS.game;
}

// 菜单图标：图片地址走 <img>，加载失败回退内置 glyph；其余沿用 SVG glyph。
function sideIconHTML(icon) {
  if (isImageURL(icon)) {
    return '<img class="side-icon-img" src="' + escapeHtml(icon) + '" alt="" ' +
      'onerror="this.style.display=\'none\';this.nextElementSibling.style.display=\'inline-flex\'" />' +
      '<span class="side-icon-glyph" style="display:none">' + iconOf('game') + '</span>';
  }
  return iconOf(icon);
}

function onLegacyLink(link) {
  if (link.target) { openTarget(link.target); return; }
  state.activeNodeID = link.id;
  state.viewMode = '';
  state.activeFilters = arr(link.filters);
  state.activeGameIDs = [];
  state.activeCategory = link.category || '';
  state.subLinks = [];
  state.activeSubID = '';
  state.webTarget = '';
  renderSidebar(); renderSubmenu(); renderGrid();
}

// 三种形态：group（二级菜单+列表）/ list（直接列表）/ web（网页入口）
function onMenuNode(node) {
  state.activeNodeID = node.id;
  state.viewMode = '';
  state.activeFilters = [];
  state.activeGameIDs = [];
  state.activeSubID = '';
  state.subLinks = [];
  state.webTarget = '';
  state.display = node.display === 'rank' ? 'rank' : 'grid';
  switch (node.type) {
    case 'web':
      if ((node.display_mode || 'browser') === 'browser' || !node.target) {
        openTarget(node.target || '');
        renderSidebar(); renderSubmenu(); renderGrid();
        return;
      }
      state.webTarget = node.target;
      break;
    case 'group':
      state.subLinks = enabledNodes(node.children);
      if (state.subLinks.length) {
        if (state.display === 'rank') {
          // 排行榜形态：一级菜单点开直接展示全部分类的排行榜，二级菜单筛选单分类。
          const cats = [];
          for (const sl of state.subLinks) for (const c of arr(sl.filter_cats)) if (!cats.includes(c)) cats.push(c);
          state.activeFilters = cats;
          renderSidebar(); renderSubmenu(); renderGrid();
          return;
        }
        onSubNode(state.subLinks[0]); return;
      }
      break;
    default: // list
      state.activeFilters = arr(node.filter_cats);
      state.activeGameIDs = arr(node.game_ids);
      // 一级入口的内建视图由固定 id 约定，无需新增协议字段：
      // home=精选（按分类抽取头部游戏），recent=本机点击历史。
      if (node.id === 'home') state.viewMode = 'home';
      else if (node.id === 'recent') state.viewMode = 'recent';
      break;
  }
  renderSidebar(); renderSubmenu(); renderGrid();
}

function onSubNode(node) {
  state.activeSubID = node.id;
  state.viewMode = '';
  state.activeFilters = arr(node.filter_cats);
  state.activeGameIDs = arr(node.game_ids);
  if (node.display) state.display = node.display === 'rank' ? 'rank' : 'grid';
  renderSidebar(); renderSubmenu(); renderGrid();
}

function renderSubmenu() {
  const bar = $('submenuBar');
  bar.innerHTML = '';
  if (!state.subLinks.length) return;
  // 排行榜形态下提供 "全部" 入口，回到全部分类排行。
  if (state.display === 'rank' && state.subLinks.length > 1) {
    const all = document.createElement('button');
    all.className = 'sub-pill' + (state.activeSubID === '' ? ' active' : '');
    all.textContent = '全部';
    all.addEventListener('click', () => {
      state.activeSubID = '';
      const cats = [];
      for (const sl of state.subLinks) for (const c of arr(sl.filter_cats)) if (!cats.includes(c)) cats.push(c);
      state.activeFilters = cats;
      state.activeGameIDs = [];
      renderSubmenu(); renderGrid();
    });
    bar.appendChild(all);
  }
  for (const node of state.subLinks) {
    const b = document.createElement('button');
    b.className = 'sub-pill' + (state.activeSubID === node.id ? ' active' : '');
    b.textContent = node.label;
    b.addEventListener('click', () => onSubNode(node));
    bar.appendChild(b);
  }
}

// ---------- 内容区 ----------
// 首页精选（id=home）：按分类各取头部若干款，保证分类分布；跳过空名称的残缺抓取数据。
const FEATURED_PER_CAT = 3;
const FEATURED_LIMIT = 12;
const RECENT_LIMIT = 12;

function pickFeatured(list) {
  const cats = [];
  for (const e of list) {
    if (e && e.name && !cats.includes(e.category)) cats.push(e.category);
  }
  const out = [];
  for (const cat of cats) {
    out.push(...rankSort(list.filter((e) => e && e.name && e.category === cat)).slice(0, FEATURED_PER_CAT));
  }
  return out.slice(0, FEATURED_LIMIT);
}

// 最近玩过（id=recent）：只取本机点击历史中 >0 的游戏，按次数降序。
function pickRecent(list) {
  const clicks = state.uiConfig.clicks || {};
  return list.filter((e) => e && e.name && (clicks[e.id] || 0) > 0)
    .sort((a, b) => (clicks[b.id] || 0) - (clicks[a.id] || 0))
    .slice(0, RECENT_LIMIT);
}

function visibleItems() {
  const q = (state.query || state.activeKeyword || '').trim().toLowerCase();
  const list = state.items.filter((e) => {
    const cat = e.category || '网吧游戏';
    if (state.activeGameIDs.length) {
      if (!state.activeGameIDs.includes(e.id)) return false;
    } else if (state.activeFilters.length) {
      if (!state.activeFilters.includes(cat)) return false;
    } else if (state.activeCategory && cat !== state.activeCategory) {
      return false;
    }
    if (q && !String(e.name || '').toLowerCase().includes(q)) return false;
    return true;
  });
  if (state.viewMode === 'home') return pickFeatured(list);
  if (state.viewMode === 'recent') return pickRecent(list);
  return list;
}

function coverHTML(item) {
  const src = item.cover || (isImageURL(item.icon) ? item.icon : '') || (arr(item.screenshots)[0]);
  if (isImageURL(src)) {
    return '<img class="game-cover" src="' + escapeHtml(src) + '" alt="" loading="lazy" ' +
      'onerror="this.style.display=\'none\';this.nextElementSibling.style.display=\'flex\'" />' +
      '<div class="game-cover-fallback" style="display:none">' + escapeHtml(String(item.name || '?')[0]) + '</div>';
  }
  return '<div class="game-cover-fallback">' + escapeHtml(String(item.name || '?')[0]) + '</div>';
}

function renderGrid() {
  const grid = $('gamesGrid');
  const empty = $('emptyState');
  grid.innerHTML = '';
  grid.className = state.display === 'rank' ? 'rank-wrap' : '';

  if (state.webTarget) {
    grid.innerHTML = '<div class="web-entry"><div class="web-card">' +
      '<h2>🌐 网页游戏</h2>' +
      '<div class="web-url">' + escapeHtml(state.webTarget) + '</div>' +
      '<button class="primary-btn" id="webOpenBtn">打开网页</button>' +
      '</div></div>';
    $('webOpenBtn').addEventListener('click', () => openTarget(state.webTarget));
    empty.hidden = true;
    return;
  }

  const list = visibleItems();
  if (state.display === 'rank') { renderRank(grid, list); empty.hidden = list.length > 0; return; }

  for (const item of list) {
    const card = document.createElement('div');
    card.className = 'game-card';
    const tags = arr(item.tags).slice(0, 2).map((t) => '<span class="game-tag">' + escapeHtml(t) + '</span>').join('');
    const hot = /(热门|hot|热游)/i.test(String(item.name || '')) ? '<span class="hot-badge">HOT</span>' : '';
    card.innerHTML = coverHTML(item) + hot +
      '<div class="game-info">' +
      '<div class="game-name" title="' + escapeHtml(item.name) + '">' + escapeHtml(item.name) + '</div>' +
      '<div class="game-meta"><span class="game-cat">' + escapeHtml(item.category || '网吧游戏') + '</span>' +
      '<span class="game-tag">' + escapeHtml(item.developer || (item.source === 'app' ? '软件' : '游戏')) + '</span></div>' +
      (tags ? '<div class="game-tags">' + tags + '</div>' : '') +
      '</div>';
    card.addEventListener('click', () => openDetail(item));
    grid.appendChild(card);
  }
  empty.hidden = list.length > 0;
}

// ---------- 分类排行榜展现（display=rank） ----------
// 按分类分组，每分类一个排行榜区块：名次徽章 + 封面 + 名称 + 标签。
// 分类顺序：优先 activeFilters / 二级菜单 filter_cats 的配置顺序，其余按出现顺序。
function renderRank(grid, list) {
  const order = [];
  if (state.activeFilters.length) order.push(...state.activeFilters);
  else for (const sl of state.subLinks) for (const c of arr(sl.filter_cats)) if (!order.includes(c)) order.push(c);

  const groups = new Map();
  for (const item of list) {
    const cat = item.category || '网吧游戏';
    if (!groups.has(cat)) groups.set(cat, []);
    groups.get(cat).push(item);
  }
  const cats = [...groups.keys()].sort((a, b) => {
    const ia = order.indexOf(a); const ib = order.indexOf(b);
    return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib);
  });

  for (const cat of cats) {
    // 分类内按 热度 > 销量 > 点击量 排出真实名次
    const items = rankSort(groups.get(cat));
    const sec = document.createElement('div');
    sec.className = 'rank-section';
    sec.innerHTML = '<div class="rank-head"><span class="rank-head-line"></span>' +
      '<span class="rank-head-name">' + escapeHtml(cat) + '</span>' +
      '<span class="rank-head-line long"></span></div>';
    const body = document.createElement('div');
    body.className = 'rank-list';
    items.forEach((item, i) => {
      const row = document.createElement('div');
      row.className = 'rank-row' + (i < 3 ? ' top' : '');
      const tags = arr(item.tags).slice(0, 2).map((t) => '<span class="game-tag">' + escapeHtml(t) + '</span>').join('');
      const src = item.cover || (isImageURL(item.icon) ? item.icon : '') || (arr(item.screenshots)[0]);
      const letter = escapeHtml(String(item.name || '?')[0]);
      const cover = isImageURL(src)
        ? '<span class="rank-cover-wrap">' +
          '<span class="rank-cover rank-cover-fb">' + letter + '</span>' +
          '<img class="rank-cover rank-cover-img" src="' + escapeHtml(src) + '" loading="lazy" ' +
          'onerror="this.style.display=\'none\'" /></span>'
        : '<div class="rank-cover rank-cover-fb">' + letter + '</div>';
      row.innerHTML = '<div class="rank-no r' + Math.min(i + 1, 4) + '">' + (i + 1) + '</div>' + cover +
        '<div class="rank-info"><div class="rank-name" title="' + escapeHtml(item.name) + '">' + escapeHtml(item.name) + '</div>' +
        (tags ? '<div class="game-tags">' + tags + '</div>' : '') + '</div>' +
        '<div class="rank-cat">' + escapeHtml(item.category || '') + '</div>';
      row.addEventListener('click', () => openDetail(item));
      body.appendChild(row);
    });
    sec.appendChild(body);
    grid.appendChild(sec);
  }
}

// ---------- 详情 ----------
function openDetail(item) {
  state.detailItem = item;
  bumpClick(item.id); // 点击统计：参与排行榜排序
  $('detailName').textContent = val(item, 'name', '');
  $('detailDesc').textContent = val(item, 'description', '暂无介绍');
  $('detailReq').textContent = val(item, 'requirements', '暂无配置要求');
  $('detailUrl').textContent = val(item, 'game_url', val(item, 'target', '暂无游戏地址'));

  const badges = [item.category, item.developer, item.version ? 'v' + item.version : '']
    .filter(Boolean).map((b) => '<span class="detail-badge">' + escapeHtml(b) + '</span>').join('');
  $('detailBadges').innerHTML = badges;

  const tags = arr(item.tags).map((t) => '<span class="detail-tag">' + escapeHtml(t) + '</span>').join('');
  $('detailTags').innerHTML = tags || '<span style="color:var(--sub)">无</span>';

  const shots = arr(item.screenshots).filter(isImageURL);
  $('detailShotsSection').hidden = shots.length === 0;
  $('detailShots').innerHTML = shots.map((s) =>
    '<img class="detail-shot" src="' + escapeHtml(s) + '" alt="截图" loading="lazy" ' +
    'onerror="this.style.display=\'none\'" />').join('');

  const cover = item.cover || (isImageURL(item.icon) ? item.icon : '') || shots[0];
  const coverEl = $('detailCover');
  coverEl.onerror = function () { this.style.display = 'none'; };
  if (isImageURL(cover)) { coverEl.style.display = 'block'; coverEl.src = cover; }
  else coverEl.style.display = 'none';

  $('detailMask').hidden = false;
}

function closeDetail() { state.detailItem = null; $('detailMask').hidden = true; }

// ---------- 启动 / 打开网页 ----------
async function launchCurrent() {
  const item = state.detailItem;
  if (!item) return;
  bumpClick(item.id); // 真正启动游戏时累加，供最近玩过视图与排行榜排序使用
  const isGame = item.source === 'game' || String(item.id).startsWith('game_');
  const path = isGame ? '/api/games/launch' : '/api/menu/launch';
  const body = isGame ? { game_id: item.id } : { entry_id: item.id };
  const r = await NET.api('POST', path, body);
  if (r.ok) toast('已启动：' + (item.name || item.id));
  else toast('启动失败：' + (r.error || '未知错误'), true);
}

async function openTarget(target) {
  if (!target) return;
  const r = await NET.api('POST', '/api/open-url', { url: target });
  if (r.ok) toast('已打开网页：' + target);
  else {
    // 守护服务不可用时回退到系统浏览器（仍受主进程 http/https 白名单限制）
    const local = await NET.openExternal(target);
    toast(local.ok ? '已打开网页：' + target : ('打开失败：' + (local.error || r.error)), !local.ok);
  }
}

// ---------- 轮询 ----------
async function apiGet(path) { return NET.api('GET', path); }
async function apiPost(path, body) { return NET.api('POST', path, body === undefined ? {} : body); }

async function poll() {
  const bootR = await apiGet('/api/bootstrap?lang=' + encodeURIComponent(state.lang));
  if (bootR.ok && bootR.data && Object.keys(bootR.data).length) {
    const firstBoot = !state.boot;
    state.boot = bootR.data;
    state.layout = bootR.data.layout || state.layout;
    state.menuTree = arr(bootR.data.menu_tree);
    state.items = buildItems(bootR.data);
    applyTheme(state.layout);
    if (firstBoot) {
      renderSidebar();
      // 默认选中第一个一级菜单；验证参数可指定任一菜单
      const roots = enabledNodes(state.menuTree);
      const wanted = roots.find((n) => n.id === state.pendingSidebar);
      if (wanted) onMenuNode(wanted);
      else if (roots.length) onMenuNode(roots[0]);
      else renderGrid();
      if (state.pendingDetail) {
        const d = state.items.find((i) => i.id === state.pendingDetail);
        if (d) openDetail(d);
      }
      await login();
      await maybeSnapshot();
    } else {
      renderSidebar(); renderSubmenu(); renderGrid();
    }
    state.connected = true;
    $('titleStatus').textContent = '守护服务已连接 · ' + (bootR.data.idc_revision || '本地数据');
  } else {
    state.connected = false;
    state.tokenErr = bootR.error || '';
    $('titleStatus').textContent = bootR.error || '守护服务未连接，正在重试…';
  }

  if (state.connected) {
    await apiPost('/api/heartbeat');
    await pollSession();
    await pollCommands();
    await pollAlert();
    await pollUpdates();
  }
}

async function login() {
  // 客户机唯一标识取守护进程的机器名，避免 UI 硬编码机位号导致身份不一致。
  let machineID = '';
  try {
    const h = await apiGet('/health');
    if (h && h.ok && h.data && h.data.machine_id) machineID = String(h.data.machine_id);
  } catch (e) { logDebug('读取机器名失败，使用守护进程默认值'); }
  const r = await apiPost('/api/session/login', { machine_id: machineID, account: 'guest' });
  if (r.ok) state.loggedIn = true;
  else logDebug('登录失败: ' + r.error);
}

async function pollSession() {
  const r = await apiGet('/api/session');
  if (!r.ok || !r.data) return;
  const s = r.data;
  state.session = s;
  const balance = Number(s.balance || 0);
  const remain = Number(s.remaining_seconds || 0);
  const balanceText = '¥' + balance.toFixed(2);
  const timeText = s.status === 'active'
    ? String(Math.floor(remain / 60)).padStart(2, '0') + ':' + String(remain % 60).padStart(2, '0')
    : '--:--';
  const low = balance < 5 || (s.status === 'active' && remain < 300);
  // 系统托盘右键菜单仍需要计费与时长数据；界面本身不再展示这些信息。
  NET.trayUpdate && NET.trayUpdate({ balance: balanceText, time: timeText, low, account: val(s, 'account', '') });
}

async function pollCommands() {
  const r = await apiGet('/api/commands');
  if (!r.ok) return;
  const cmds = arr(r.data && r.data.commands);
  for (const cmd of cmds) {
    if (!cmd || !cmd.id || cmd.id === state.lastCmd) continue;
    const payload = cmd.payload || {};
    const msg = payload.message || '收到远程指令';
    toast(msg);
    state.lastCmd = cmd.id;
    await apiPost('/api/commands/' + encodeURIComponent(cmd.id) + '/ack');
  }
}

async function pollAlert() {
  const r = await apiGet('/api/alert');
  if (!r.ok) return;
  const msg = (r.data && r.data.message) || '';
  if (msg && msg !== state.alert) { toast(msg, true); }
  state.alert = msg;
  // 预警仅以浮动提示呈现，不占用内容区，也不展示计费信息。
}

async function pollUpdates() {
  const r = await apiGet('/api/updates');
  if (!r.ok) return;
  const tasks = arr(r.data && r.data.tasks).filter((t) => t && t.status !== 'done');
  setStatus(tasks.length ? '更新任务进行中：' + tasks.length + ' 项' : '就绪');
}

function logDebug(msg) {
  if (state.cfg && state.cfg.debug) console.log(msg);
}

// ---------- 截图模式 ----------
async function maybeSnapshot() {
  if (!state.snapshotPath) return;
  // 快照需等异步封面图加载完（lazy loading），否则截到占位符。
  await new Promise((r) => setTimeout(r, 2500));
  await NET.snapshotReady(state.snapshotPath);
}

// ---------- 配置面板 ----------
function openSettings() {
  $('setLang').value = state.lang;
  $('setSkin').value = state.uiConfig.skin || 'yiyoo';
  $('setTouch').checked = !!state.uiConfig.touchMode;
  $('setBigFont').checked = !!state.uiConfig.bigFont;
  $('settingsMask').hidden = false;
}
function closeSettings() { $('settingsMask').hidden = true; }

// ---------- 关于 / 产品说明 ----------
function openAbout() { $('aboutMask').hidden = false; }
function closeAbout() { $('aboutMask').hidden = true; }

// ---------- 事件绑定 ----------
function bindEvents() {
  document.querySelectorAll('[data-win]').forEach((b) => {
    b.addEventListener('click', () => {
      const action = b.dataset.win;
      NET.win(action).then((r) => {
        if (action === 'maximize' && r && r.maximized !== undefined) {
          b.title = r.maximized ? '还原' : '最大化';
        }
      });
    });
  });

  $('searchBtn').addEventListener('click', () => {
    state.query = $('searchInput').value.trim();
    state.activeKeyword = '';
    renderGrid();
  });
  $('searchInput').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') $('searchBtn').click();
    if (e.key === 'Escape') e.target.blur();
  });

  // 配置面板
  $('settingsBtn').addEventListener('click', openSettings);
  $('settingsClose').addEventListener('click', closeSettings);
  $('settingsDone').addEventListener('click', closeSettings);
  $('settingsMask').addEventListener('click', (e) => { if (e.target === $('settingsMask')) closeSettings(); });
  $('setLang').addEventListener('change', (e) => {
    state.lang = e.target.value;
    saveUi({ lang: state.lang });
    state.boot = null; // 强制重新拉 bootstrap 应用新语言
    poll();
  });
  $('setSkin').addEventListener('change', (e) => {
    saveUi({ skin: e.target.value });
    applyTheme(state.layout);
  });
  $('setTouch').addEventListener('change', (e) => saveUi({ touchMode: e.target.checked }));
  $('setBigFont').addEventListener('change', (e) => saveUi({ bigFont: e.target.checked }));

  // 关于 / 产品说明
  $('infoBtn').addEventListener('click', openAbout);
  $('aboutClose').addEventListener('click', closeAbout);
  $('aboutDone').addEventListener('click', closeAbout);
  $('aboutMask').addEventListener('click', (e) => { if (e.target === $('aboutMask')) closeAbout(); });
  $('aboutSite').addEventListener('click', (e) => {
    e.preventDefault();
    NET.openExternal('https://3ziye.com');
  });

  $('callStaffBtn').addEventListener('click', async () => {
    const r = await apiPost('/api/call', { message: '顾客呼叫网管' });
    toast(r.ok ? '已呼叫网管' : ('呼叫失败：' + r.error), !r.ok);
  });

  $('detailClose').addEventListener('click', closeDetail);
  $('detailMask').addEventListener('click', (e) => { if (e.target === $('detailMask')) closeDetail(); });
  $('detailLaunch').addEventListener('click', launchCurrent);
  $('detailWeb').addEventListener('click', () => {
    const item = state.detailItem;
    if (!item) return;
    openTarget(val(item, 'game_url', val(item, 'target', '')));
  });

  // 底部广告位点击
  $('footerAd').addEventListener('click', () => {
    const f = (state.layout && state.layout.footer) || {};
    if (f.target) openTarget(f.target);
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (!$('aboutMask').hidden) closeAbout();
      else if (!$('settingsMask').hidden) closeSettings();
      else if (!$('detailMask').hidden) closeDetail();
    }
  });
}

// ---------- 启动 ----------
async function main() {
  state.cfg = await NET.config();
  // 语言优先级：本机持久化 > 启动配置
  const ui = state.cfg.uiConfig || {};
  state.uiConfig = {
    skin: ui.skin || 'yiyoo',
    touchMode: ui.touchMode !== undefined ? !!ui.touchMode : (navigator.maxTouchPoints > 0),
    bigFont: !!ui.bigFont,
    clicks: ui.clicks || {},
  };
  state.lang = ui.lang || state.cfg.lang || 'zh-CN';
  state.snapshotPath = state.cfg.snapshot || '';
  if (state.cfg.sidebar) {
    // 供验证：启动后优先选中指定左侧菜单 ID，在首次 boot 时应用
    state.pendingSidebar = state.cfg.sidebar;
  }
  if (state.cfg.detail) state.pendingDetail = state.cfg.detail;

  applyUiMode();
  applyTheme(null);
  bindEvents();
  await poll();
  setInterval(poll, POLL_MS);
}

main().catch((e) => {
  setStatus('界面初始化失败：' + e.message, true);
});
