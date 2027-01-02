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
  display: 'grid',   // 内容展现形式：grid=卡片网格 / rank=热门排行榜（菜单节点 display 字段）
  rankBoard: 'day',  // 热门榜：day=日榜 / week=周榜 / month=月榜 / hot=热搜
  rankScope: 'cat',  // 热门榜范围：cat=大类热门 / game=游戏热门
  rankStyle: 'card', // 热门榜显示风格：card=卡片榜 / list=列表榜 / grid=网格
  rankKeyword: '',   // 热搜词筛选
  webTarget: '',
  page: 1,          // 当前页码（按菜单/分类/搜索重置，刷新数据时保持）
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
const PLATFORM_LABELS = { windows: 'Windows', linux: 'Linux', mac: 'macOS' };
function platformLabel(p) {
  p = String(p || '').toLowerCase();
  return PLATFORM_LABELS[p] || '';
}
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
  out.platform = val(g, 'platform', '');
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
const SLOGAN_DEFAULT = '打开即玩，快乐不止一局';

// 顶部只展示品牌标语：不展示欢迎语，也不展示任何计费/上下机信息。
function safeWelcome(text) {
  const s = String(text == null ? '' : text).trim();
  if (!s) return SLOGAN_DEFAULT;
  if (/(欢迎|余额|剩余|时长|上机|下机|计费|充值|会员|账户|¥|元)/.test(s)) return SLOGAN_DEFAULT;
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
  $('welcome').textContent = safeWelcome(val(h, 'welcome', SLOGAN_DEFAULT));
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
  state.page = 1;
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
      if (node.id === 'hot') {
        // 热门游戏：完整榜单页（日榜/周榜/月榜/热搜），不按菜单 filter_cats 限制分类。
        state.viewMode = 'hotrank';
        state.activeFilters = [];
        state.activeGameIDs = [];
        state.rankKeyword = '';
        state.rankBoard = 'day';
      } else {
        state.activeFilters = arr(node.filter_cats);
        state.activeGameIDs = arr(node.game_ids);
        // 一级入口的内建视图由固定 id 约定，无需新增协议字段：
        // home=精选（按分类抽取头部游戏），recent=本机点击历史。
        if (node.id === 'home') state.viewMode = 'home';
        else if (node.id === 'recent') state.viewMode = 'recent';
      }
      break;
  }
  renderSidebar(); renderSubmenu(); renderGrid();
}

// 同步后菜单树可能已变：按新的菜单树刷新当前选中项（保留仍存在的二级菜单，否则回落到第一个）。
function refreshActiveNode() {
  const node = state.menuTree.find((n) => n.id === state.activeNodeID);
  if (!node) return;
  state.display = node.display === 'rank' ? 'rank' : 'grid';
  if (node.type === 'group') {
    state.subLinks = enabledNodes(node.children);
    const sub = state.subLinks.find((s) => s.id === state.activeSubID);
    if (sub) {
      state.activeFilters = arr(sub.filter_cats);
      state.activeGameIDs = arr(sub.game_ids);
    } else if (!state.activeSubID && state.display === 'rank' && state.subLinks.length > 1) {
      const cats = [];
      for (const sl of state.subLinks) for (const c of arr(sl.filter_cats)) if (!cats.includes(c)) cats.push(c);
      state.activeFilters = cats;
      state.activeGameIDs = [];
    } else if (state.subLinks.length) {
      const first = state.subLinks[0];
      state.activeSubID = first.id;
      state.activeFilters = arr(first.filter_cats);
      state.activeGameIDs = arr(first.game_ids);
    } else {
      state.activeSubID = '';
      state.activeFilters = [];
      state.activeGameIDs = [];
    }
  } else if (node.type === 'list') {
    state.activeFilters = arr(node.filter_cats);
    state.activeGameIDs = arr(node.game_ids);
  } else if (node.type === 'web' && state.webTarget) {
    state.webTarget = node.target || '';
  }
}

function onSubNode(node) {
  state.activeSubID = node.id;
  state.page = 1;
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

// 分页：每页卡片/排行榜条数。状态保留在 state.page，切换菜单/分类/搜索时回到第 1 页。
const PAGE_SIZE_GRID = 60;

function paginate(list, size) {
  const total = list.length;
  const pages = Math.max(1, Math.ceil(total / size));
  if (state.page > pages) state.page = pages;
  if (state.page < 1) state.page = 1;
  const start = (state.page - 1) * size;
  return { items: list.slice(start, start + size), total, pages, start };
}

function renderPager(total, pages, unit) {
  const bar = $('pager');
  if (!bar) return;
  if (state.webTarget || total <= 0 || pages <= 1) {
    bar.hidden = true;
    bar.innerHTML = '';
    return;
  }
  const page = state.page;
  const nums = [];
  const push = (n) => { if (n >= 1 && n <= pages && !nums.includes(n)) nums.push(n); };
  push(1);
  for (let n = page - 1; n <= page + 1; n++) push(n);
  push(pages);
  nums.sort((a, b) => a - b);
  let mid = '';
  let prev = 0;
  for (const n of nums) {
    if (prev && n - prev > 1) mid += '<span class="pager-ellipsis">…</span>';
    mid += '<button class="pager-btn' + (n === page ? ' active' : '') + '" data-page="' + n + '">' + n + '</button>';
    prev = n;
  }
  bar.hidden = false;
  bar.innerHTML = '<span class="pager-info">共 ' + total + ' ' + (unit || '款') + ' · 第 ' + page + ' / ' + pages + ' 页</span>' +
    '<div class="pager-actions">' +
    '<button class="pager-btn pager-nav" data-page="' + (page - 1) + '"' + (page <= 1 ? ' disabled' : '') + '>上一页</button>' +
    mid +
    '<button class="pager-btn pager-nav" data-page="' + (page + 1) + '"' + (page >= pages ? ' disabled' : '') + '>下一页</button>' +
    '</div>';
  bar.querySelectorAll('button[data-page]').forEach((b) => {
    b.addEventListener('click', () => {
      const p = Number(b.dataset.page);
      if (!p || p < 1 || p > pages || p === state.page) return;
      state.page = p;
      renderGrid();
      const sc = $('contentScroll');
      if (sc) sc.scrollTop = 0;
    });
  });
}

function renderGrid() {
  const grid = $('gamesGrid');
  const empty = $('emptyState');
  grid.innerHTML = '';
  grid.className = state.display === 'rank' ? 'rank-wrap' : 'games-grid';

  if (state.webTarget) {
    grid.innerHTML = '<div class="web-entry"><div class="web-card">' +
      '<h2>🌐 网页游戏</h2>' +
      '<div class="web-url">' + escapeHtml(state.webTarget) + '</div>' +
      '<button class="primary-btn" id="webOpenBtn">打开网页</button>' +
      '</div></div>';
    $('webOpenBtn').addEventListener('click', () => openTarget(state.webTarget));
    empty.hidden = true;
    renderPager(0, 1);
    return;
  }

  const list = visibleItems();
  if (state.display === 'rank') {
    const shown = renderRankBoard(grid, list);
    empty.hidden = shown > 0;
    return;
  }

  const pg = paginate(list, PAGE_SIZE_GRID);
  renderPager(pg.total, pg.pages);
  for (const item of pg.items) {
    const card = document.createElement('div');
    card.className = 'game-card';
    const tags = arr(item.tags).slice(0, 2).map((t) => '<span class="game-tag">' + escapeHtml(t) + '</span>').join('');
    const hot = /(热门|hot|热游)/i.test(String(item.name || '')) ? '<span class="hot-badge">HOT</span>' : '';
    card.innerHTML = coverHTML(item) + hot +
      '<div class="game-info">' +
      '<div class="game-name" title="' + escapeHtml(item.name) + '">' + escapeHtml(item.name) + '</div>' +
      '<div class="game-meta"><span class="game-cat">' + escapeHtml(item.category || '网吧游戏') + '</span>' +
      (platformLabel(item.platform) ? '<span class="game-tag">' + escapeHtml(platformLabel(item.platform)) + '</span>' : '') +
      '<span class="game-tag">' + escapeHtml(item.developer || (item.source === 'app' ? '软件' : '游戏')) + '</span></div>' +
      (tags ? '<div class="game-tags">' + tags + '</div>' : '') +
      '</div>';
    card.addEventListener('click', () => openDetail(item));
    grid.appendChild(card);
  }
  empty.hidden = pg.total > 0;
}

// ---------- 热门游戏榜（display=rank，仿 17yoo 排行榜） ----------
// 日榜 / 周榜 / 月榜 / 热搜 四个榜单；每个榜单可切换「大类热门 / 游戏热门」与
// 「卡片榜 / 列表榜 / 网格」三种显示风格。排序基于资源字段 + 周期种子，不新增服务端字段。
const RANK_BOARDS = [
  { id: 'day', label: '日榜', tip: '每日更新的小游戏热门排行榜！精选当下最热门、最上头的趣味小游戏，让你随时掌握最新游戏动态～' },
  { id: 'week', label: '周榜', tip: '本周人气最高的小游戏排行榜！一周热度尽收眼底，轻松找到属于你的快乐源泉～' },
  { id: 'month', label: '月榜', tip: '本月最受欢迎的小游戏排行榜！长期霸榜的口碑之作都在这里～' },
  { id: 'hot', label: '热搜', tip: '大家都在搜的热门关键词与热门游戏，实时掌握游戏风向～' },
];
const RANK_SCOPES = [{ id: 'cat', label: '大类热门' }, { id: 'game', label: '游戏热门' }];
const RANK_STYLES = [{ id: 'card', label: '卡片榜' }, { id: 'list', label: '列表榜' }, { id: 'grid', label: '网格' }];
// 分页规格：大类热门按「每页分类数 + 每类展示款数」，游戏热门按每页款数。
const RB_SPEC = {
  cat: { card: { cats: 9, top: 10 }, list: { cats: 12, top: 8 }, grid: { cats: 6, top: 6 } },
  game: { card: 30, list: 40, grid: 60 },
};

function fnv1a(str) {
  let h = 0x811c9dc5;
  const s = String(str || '');
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}
function hashUnit(seed) {
  let x = seed >>> 0;
  x ^= x >>> 15; x = Math.imul(x, 2246822507);
  x ^= x >>> 13; x = Math.imul(x, 3266489909);
  x ^= x >>> 16;
  return (x >>> 0) / 4294967296;
}
function pad2(n) { return (n < 10 ? '0' : '') + n; }
// 周期键：同一天/周/月内排序稳定，切换周期后热度波动。
function rankPeriodKey(board) {
  const d = new Date();
  const y = d.getFullYear();
  const m = d.getMonth() + 1;
  if (board === 'day' || board === 'hot') return y + '-' + pad2(m) + '-' + pad2(d.getDate());
  if (board === 'month') return y + '-' + pad2(m);
  const t = new Date(Date.UTC(y, d.getMonth(), d.getDate()));
  const wd = t.getUTCDay() || 7;
  t.setUTCDate(t.getUTCDate() + 4 - wd);
  const yearStart = new Date(Date.UTC(t.getUTCFullYear(), 0, 1));
  const week = Math.ceil((((t - yearStart) / 86400000) + 1) / 7);
  return t.getUTCFullYear() + '-W' + pad2(week);
}
function rankHeat(item, board, key) {
  const id = String(item.id || item.code || item.name || '');
  const wave = hashUnit(fnv1a(id + '|' + board + '|' + key)) * 1000;
  const clicks = ((state.uiConfig.clicks || {})[item.id] || 0);
  const base = (Number(item.hot_score) || 0) * 10000 + (Number(item.sales) || 0) * 100;
  if (board === 'hot') return clicks * 600 + arr(item.tags).length * 15 + wave * 0.6;
  return base + clicks * 300 + wave;
}
function rankSortHeat(list, heat) {
  return list.slice().sort((a, b) => {
    const d = (heat.get(b) || 0) - (heat.get(a) || 0);
    if (d) return d;
    return String(a.id || '').localeCompare(String(b.id || ''));
  });
}
// 分类顺序：沿用 IDC「游戏大全」子菜单顺序（按数量排序），其余分类按数量补在后面。
function categoryOrder() {
  const order = [];
  const allNode = enabledNodes(state.menuTree).find((n) => n.id === 'all');
  if (allNode) {
    for (const c of enabledNodes(allNode.children)) {
      const cat = arr(c.filter_cats)[0] || c.label;
      if (cat && !order.includes(cat)) order.push(cat);
    }
  }
  const counts = {};
  for (const it of state.items) {
    const cat = it.category || '网吧游戏';
    counts[cat] = (counts[cat] || 0) + 1;
  }
  const rest = Object.keys(counts).filter((c) => !order.includes(c)).sort((a, b) => counts[b] - counts[a]);
  return order.concat(rest);
}
function matchRankKeyword(e, kw) {
  const k = String(kw || '').toLowerCase();
  if (!k) return true;
  return String(e.name || '').toLowerCase().includes(k) ||
    String(e.description || '').toLowerCase().includes(k) ||
    String(e.category || '').toLowerCase().includes(k) ||
    arr(e.tags).some((t) => String(t).toLowerCase().includes(k));
}
function hotKeywords(list) {
  const freq = new Map();
  for (const it of list) {
    for (const t of arr(it.tags)) {
      const w = String(t || '').trim();
      if (w.length < 2 || w.length > 12) continue;
      freq.set(w, (freq.get(w) || 0) + 1);
    }
  }
  return [...freq.entries()].sort((a, b) => b[1] - a[1]).slice(0, 16).map((x) => x[0]);
}
// 正方形图标容器：图标/封面均按 1:1 裁切展示，加载失败显示首字占位。
function squareCoverHTML(item, cls) {
  const src = item.cover || (isImageURL(item.icon) ? item.icon : '') || arr(item.screenshots)[0] || '';
  const letter = escapeHtml(String(item.name || '?')[0]);
  if (isImageURL(src)) {
    return '<span class="' + cls + '"><span class="rb-fb">' + letter + '</span>' +
      '<img src="' + escapeHtml(src) + '" alt="" loading="lazy" onerror="this.style.display=\'none\'" /></span>';
  }
  return '<span class="' + cls + '"><span class="rb-fb">' + letter + '</span></span>';
}
// 榜单简介：过滤 17yoo 的 SEO 模板文案；标签只有分类时给一句通用简介，避免卡片只剩两个字。
function rankDesc(item) {
  const d = String(item.description || '').trim();
  const tags = arr(item.tags).map(String).filter((t) => t && t !== item.category);
  if (!d || /17yoo为您提供|在线免费玩\s*[,，].*下载/.test(d)) {
    const bits = [];
    if (item.category) bits.push(item.category);
    for (const t of tags) if (!bits.includes(t)) bits.push(t);
    if (bits.length > 1) return bits.slice(0, 5).join(' / ');
    return (item.category || '热门') + '分类热门小游戏，点击秒玩立即开玩';
  }
  return d;
}
function rbRowHTML(item, rankNo, ri, compact) {
  let desc;
  if (compact) {
    const bits = [];
    if (item.category) bits.push(item.category);
    for (const t of arr(item.tags).map(String).slice(0, 2)) {
      if (t && t !== item.category && !bits.includes(t)) bits.push(t);
    }
    if (bits.length === 1 && item.developer) bits.push(String(item.developer));
    desc = bits.join(' · ');
  } else {
    desc = rankDesc(item);
  }
  const bg = item.cover || (isImageURL(item.icon) ? item.icon : '');
  return '<div class="rb-row' + (compact ? ' compact' : '') + '" data-ri="' + ri + '" title="' + escapeHtml(item.name) + '">' +
    (!compact && isImageURL(bg) ? '<img class="rb-row-bg" src="' + escapeHtml(bg) + '" alt="" loading="lazy" onerror="this.remove()" />' : '') +
    '<div class="rb-rank r' + Math.min(rankNo, 4) + '">' + rankNo + '</div>' +
    squareCoverHTML(item, 'rb-cover') +
    '<div class="rb-info"><div class="rb-name">' + escapeHtml(item.name || '未命名') + '</div>' +
    '<div class="rb-desc">' + escapeHtml(desc) + '</div></div>' +
    '<button class="rb-play" type="button" data-play="' + ri + '">秒玩</button>' +
    '</div>';
}
function rbTileHTML(item, rankNo, ri) {
  return '<div class="rb-tile" data-ri="' + ri + '" title="' + escapeHtml(item.name) + '">' +
    squareCoverHTML(item, 'rb-cover rb-cover-tile') +
    '<span class="rb-tile-rank r' + Math.min(rankNo, 4) + '">' + rankNo + '</span>' +
    '<button class="rb-play rb-tile-play" type="button" data-play="' + ri + '">秒玩</button>' +
    '<div class="rb-tile-info"><div class="rb-tile-name">' + escapeHtml(item.name || '未命名') + '</div>' +
    '<div class="rb-tile-meta">' + escapeHtml(item.category || '') + '</div></div>' +
    '</div>';
}
function rbCardHeadHTML(title, cat) {
  return '<div class="rb-card-head"><span class="rb-head-deco">✦</span>' +
    '<h2 class="rb-card-title">' + escapeHtml(title) + '</h2>' +
    '<span class="rb-head-deco">✦</span>' +
    (cat ? '<button class="rb-more" type="button" data-cat="' + escapeHtml(cat) + '">更多 ›</button>' : '') +
    '</div>';
}
function rbSectionHeadHTML(cat) {
  return '<div class="rb-section-head"><span class="rb-section-line left"></span>' +
    '<h3 class="rb-section-title">' + escapeHtml(cat) + '排行榜</h3>' +
    '<span class="rb-section-line"></span>' +
    '<button class="rb-more" type="button" data-cat="' + escapeHtml(cat) + '">更多 ›</button></div>';
}
function quickPlay(item) {
  state.detailItem = item;
  launchCurrent(); // 内部会累加点击统计并调用 /api/games/launch
}
// 点击分类标题「更多」：跳到游戏大全对应分类网格（复用现有 all 节点与二级菜单）。
function openCategory(cat) {
  const allNode = enabledNodes(state.menuTree).find((n) => n.id === 'all');
  if (!allNode) return;
  state.activeNodeID = 'all';
  state.viewMode = '';
  state.activeFilters = [cat];
  state.activeGameIDs = [];
  state.activeCategory = '';
  state.subLinks = enabledNodes(allNode.children);
  const child = state.subLinks.find((n) => arr(n.filter_cats).includes(cat));
  state.activeSubID = child ? child.id : '';
  state.webTarget = '';
  state.rankKeyword = '';
  state.display = 'grid';
  state.page = 1;
  renderSidebar(); renderSubmenu(); renderGrid();
  const sc = $('contentScroll'); if (sc) sc.scrollTop = 0;
}

function bindRankItems(root, rendered) {
  root.querySelectorAll('.rb-row, .rb-tile').forEach((row) => {
    const it = rendered[Number(row.dataset.ri)];
    if (!it) return;
    row.addEventListener('click', () => openDetail(it));
  });
  root.querySelectorAll('[data-play]').forEach((btn) => {
    const it = rendered[Number(btn.dataset.play)];
    if (!it) return;
    btn.addEventListener('click', (e) => { e.stopPropagation(); quickPlay(it); });
  });
  root.querySelectorAll('.rb-more').forEach((btn) => {
    const cat = btn.dataset.cat;
    btn.addEventListener('click', (e) => { e.stopPropagation(); if (cat) openCategory(cat); });
  });
}

// 渲染热门游戏榜；返回当前页展示的条目数（用于空状态判断）。
function renderRankBoard(grid, list) {
  grid.className = 'rank-board';
  const board = RANK_BOARDS.find((b) => b.id === state.rankBoard) || RANK_BOARDS[0];
  const scope = state.rankScope === 'game' ? 'game' : 'cat';
  const style = RANK_STYLES.some((s) => s.id === state.rankStyle) ? state.rankStyle : 'card';
  const periodKey = rankPeriodKey(board.id);
  const heat = new Map();
  for (const it of list) heat.set(it, rankHeat(it, board.id, periodKey));
  const kw = state.rankKeyword || '';
  const filtered = kw ? list.filter((e) => matchRankKeyword(e, kw)) : list;

  const tabs = RANK_BOARDS.map((b) =>
    '<button class="rb-tab' + (b.id === board.id ? ' active' : '') + '" type="button" data-board="' + b.id + '">' +
    (b.id === 'hot' ? '🔥 ' : '') + escapeHtml(b.label) + '</button>').join('');
  const scopes = RANK_SCOPES.map((s) =>
    '<button class="rb-seg-btn' + (s.id === scope ? ' active' : '') + '" type="button" data-scope="' + s.id + '">' + s.label + '</button>').join('');
  const styles = RANK_STYLES.map((s) =>
    '<button class="rb-seg-btn' + (s.id === style ? ' active' : '') + '" type="button" data-style="' + s.id + '">' + s.label + '</button>').join('');
  grid.innerHTML =
    '<div class="rb-toolbar">' +
      '<div class="rb-tabs">' + tabs + '</div>' +
      '<div class="rb-controls">' +
        '<div class="rb-seg" title="大类热门 / 游戏热门">' + scopes + '</div>' +
        '<div class="rb-seg" title="显示风格">' + styles + '</div>' +
      '</div>' +
    '</div>' +
    '<div class="rb-tip">' + escapeHtml(board.tip) + (kw ? '（当前筛选：' + escapeHtml(kw) + '）' : '') + '</div>';

  const resetAndRender = () => {
    state.page = 1;
    renderGrid();
    const sc = $('contentScroll'); if (sc) sc.scrollTop = 0;
  };
  grid.querySelectorAll('[data-board]').forEach((btn) => btn.addEventListener('click', () => {
    state.rankBoard = btn.dataset.board;
    state.rankKeyword = '';
    resetAndRender();
  }));
  grid.querySelectorAll('[data-scope]').forEach((btn) => btn.addEventListener('click', () => {
    state.rankScope = btn.dataset.scope === 'game' ? 'game' : 'cat';
    saveUi({ rankScope: state.rankScope });
    resetAndRender();
  }));
  grid.querySelectorAll('[data-style]').forEach((btn) => btn.addEventListener('click', () => {
    state.rankStyle = btn.dataset.style;
    saveUi({ rankStyle: state.rankStyle });
    resetAndRender();
  }));

  // 热搜词条（热搜榜专属，点击筛选当前榜单）
  if (board.id === 'hot') {
    const words = hotKeywords(list);
    if (words.length) {
      const box = document.createElement('div');
      box.className = 'rb-hotwords';
      box.innerHTML = '<div class="rb-hotwords-title">🔥 热搜词</div><div class="rb-hotwords-list">' +
        words.map((w, i) => '<button class="rb-hotword' + (kw === w ? ' active' : '') + '" type="button" data-kw="' + escapeHtml(w) + '">' +
          '<span class="rb-hotword-no' + (i < 3 ? ' n' + (i + 1) : '') + '">' + (i + 1) + '</span>' + escapeHtml(w) + '</button>').join('') +
        (kw ? '<button class="rb-hotword" type="button" data-kw=""><span class="rb-hotword-no">×</span>清除筛选</button>' : '') +
        '</div>';
      grid.appendChild(box);
      box.querySelectorAll('[data-kw]').forEach((btn) => btn.addEventListener('click', () => {
        const w = btn.dataset.kw || '';
        state.rankKeyword = (w && state.rankKeyword === w) ? '' : w;
        resetAndRender();
      }));
    }
  }

  const content = document.createElement('div');
  content.className = 'rb-content';
  grid.appendChild(content);
  const rendered = [];
  const addItem = (it) => { rendered.push(it); return rendered.length - 1; };

  if (scope === 'cat') {
    const catOrder = categoryOrder();
    const groups = [];
    for (const cat of catOrder) {
      const items = filtered.filter((e) => (e.category || '网吧游戏') === cat);
      if (!items.length) continue;
      groups.push({ cat, items: rankSortHeat(items, heat) });
    }
    const spec = RB_SPEC.cat[style];
    const pg = paginate(groups, spec.cats);
    renderPager(groups.length, pg.pages, '个分类');
    if (style === 'card') {
      const gridEl = document.createElement('div');
      gridEl.className = 'rb-cat-grid';
      for (const g of pg.items) {
        const card = document.createElement('div');
        card.className = 'rb-card';
        const rows = g.items.slice(0, spec.top).map((it, i) => rbRowHTML(it, i + 1, addItem(it), false)).join('');
        card.innerHTML = rbCardHeadHTML(g.cat + '排行榜', g.cat) + '<div class="rb-card-body">' + rows + '</div>';
        gridEl.appendChild(card);
      }
      content.appendChild(gridEl);
    } else if (style === 'list') {
      const wrap = document.createElement('div');
      wrap.className = 'rb-list-grid';
      for (const g of pg.items) {
        const sec = document.createElement('section');
        sec.className = 'rb-section';
        const rows = g.items.slice(0, spec.top).map((it, i) => rbRowHTML(it, i + 1, addItem(it), true)).join('');
        sec.innerHTML = rbSectionHeadHTML(g.cat) + '<div class="rb-two-col">' + rows + '</div>';
        wrap.appendChild(sec);
      }
      content.appendChild(wrap);
    } else {
      const wrap = document.createElement('div');
      wrap.className = 'rb-tile-sections';
      for (const g of pg.items) {
        const sec = document.createElement('section');
        sec.className = 'rb-tile-section';
        sec.innerHTML = rbSectionHeadHTML(g.cat) +
          '<div class="rb-tile-grid">' + g.items.slice(0, spec.top).map((it, i) => rbTileHTML(it, i + 1, addItem(it))).join('') + '</div>';
        wrap.appendChild(sec);
      }
      content.appendChild(wrap);
    }
    bindRankItems(content, rendered);
    return rendered.length;
  }

  // 游戏热门：全站游戏总榜
  const sorted = rankSortHeat(filtered, heat);
  const size = RB_SPEC.game[style];
  const pg = paginate(sorted, size);
  renderPager(sorted.length, pg.pages, '款');
  const startRank = pg.start;
  if (style === 'card') {
    const card = document.createElement('div');
    card.className = 'rb-card rb-card-wide';
    const rows = pg.items.map((it, i) => rbRowHTML(it, startRank + i + 1, addItem(it), false)).join('');
    card.innerHTML = rbCardHeadHTML('游戏热门排行榜', '') + '<div class="rb-card-body"><div class="rb-two-col">' + rows + '</div></div>';
    content.appendChild(card);
  } else if (style === 'list') {
    const sec = document.createElement('section');
    sec.className = 'rb-section';
    const rows = pg.items.map((it, i) => rbRowHTML(it, startRank + i + 1, addItem(it), true)).join('');
    sec.innerHTML = '<div class="rb-section-head"><span class="rb-section-line left"></span>' +
      '<h3 class="rb-section-title">游戏热门排行榜</h3><span class="rb-section-line"></span></div>' +
      '<div class="rb-two-col">' + rows + '</div>';
    content.appendChild(sec);
  } else {
    const gridEl = document.createElement('div');
    gridEl.className = 'rb-tile-grid rb-tile-grid-lg';
    gridEl.innerHTML = pg.items.map((it, i) => rbTileHTML(it, startRank + i + 1, addItem(it))).join('');
    content.appendChild(gridEl);
  }
  bindRankItems(content, rendered);
  return rendered.length;
}

// ---------- 详情 ----------
function openDetail(item) {
  state.detailItem = item;
  bumpClick(item.id); // 点击统计：参与排行榜排序
  $('detailName').textContent = val(item, 'name', '');
  $('detailDesc').textContent = val(item, 'description', '暂无介绍');
  $('detailReq').textContent = val(item, 'requirements', '暂无配置要求');
  $('detailUrl').textContent = val(item, 'game_url', val(item, 'target', '暂无游戏地址'));

  const badges = [platformLabel(item.platform), item.category, item.developer, item.version ? 'v' + item.version : '']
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
const LAUNCH_RETRY_CODES = new Set(['E_START_FAILED', 'E_INTERNAL', 'E_PORTAL']);
const LAUNCH_MAX_RETRIES = 2;
async function launchCurrent() {
  const item = state.detailItem;
  if (!item) return;
  bumpClick(item.id); // 真正启动游戏时累加，供最近玩过视图与排行榜排序使用
  const isGame = item.source === 'game' || String(item.id).startsWith('game_');
  const path = isGame ? '/api/games/launch' : '/api/menu/launch';
  const body = isGame ? { game_id: item.id } : { entry_id: item.id };
  for (let attempt = 0; attempt <= LAUNCH_MAX_RETRIES; attempt++) {
    let r;
    try { r = await NET.api('POST', path, body); }
    catch (err) { r = { ok: false, code: 'E_PORTAL', error: String(err.message || err) }; }
    if (r.ok) { toast('已启动：' + (item.name || item.id)); return; }
    const retryable = LAUNCH_RETRY_CODES.has(r.code);
    if (!retryable || attempt === LAUNCH_MAX_RETRIES) {
      const code = r.code || '';
      const msg = String(r.error || '未知错误').replace(/^\[[A-Z_]+\]\s*/, '');
      const hint = retryable ? '（已重试 ' + LAUNCH_MAX_RETRIES + ' 次仍失败）' : '';
      toast('启动失败：' + (code ? '[' + code + '] ' : '') + msg + hint, true);
      return;
    }
    await new Promise(resolve => setTimeout(resolve, 600 * (attempt + 1)));
  }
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
    const rev = String(bootR.data.idc_revision || '');
    const dataChanged = !firstBoot && state.rev !== rev;
    state.rev = rev;
    state.boot = bootR.data;
    state.layout = bootR.data.layout || state.layout;
    state.menuTree = arr(bootR.data.menu_tree);
    state.items = buildItems(bootR.data);
    applyTheme(state.layout);
    state.connected = true;
    $('titleStatus').textContent = '守护服务已连接 · ' + (bootR.data.idc_revision || '本地数据');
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
    } else if (dataChanged) {
      // 仅在资源版本变化时重绘，避免每 5 秒轮询重建整个分页网格（引起图片闪烁与选中丢失）。
      // 菜单同步后子类可能增删改：按新菜单树刷新当前选中项后重绘。
      refreshActiveNode();
      renderSidebar(); renderSubmenu(); renderGrid();
    }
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

async function endActiveSession() {
  const cur = await apiGet('/api/session');
  if (!cur.ok || !cur.data) return;
  if (cur.data.status === 'active' || cur.data.status === 'locked') {
    // 结束上一会话（如首启默认 guest 会话），便于以新账号重新计费上机。
    await apiPost('/api/session/logout', {});
    await new Promise((r) => setTimeout(r, 300));
  }
}

async function login() {
  // 客户机唯一标识取守护进程的机器名，避免 UI 硬编码机位号导致身份不一致。
  let machineID = '';
  try {
    const h = await apiGet('/health');
    if (h && h.ok && h.data && h.data.machine_id) machineID = String(h.data.machine_id);
  } catch (e) { logDebug('读取机器名失败，使用守护进程默认值'); }
  const cur = await apiGet('/api/session');
  if (cur.ok && cur.data && (cur.data.status === 'active' || cur.data.status === 'locked')) {
    state.loggedIn = true;
    state.session = cur.data;
    return;
  }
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
  if (!$('billingMask').hidden) renderBillingInfo();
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
  await new Promise((r) => setTimeout(r, 4500));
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
function openAbout() {
  $('aboutMask').hidden = false;
  apiGet('/health').then((h) => {
    const d = h && h.data ? h.data : h;
    if (d && d.version) $('aboutVersion').textContent = d.version;
  }).catch(() => {});
}
function closeAbout() { $('aboutMask').hidden = true; }

// ---------- 会员登录：会员账号 + 手机扫码（扫码票据通道） ----------
const LOGIN = { ticket: '', timer: null, machineID: '' };
function setLoginQrState(msg, isErr) {
  const el = $('loginQrState');
  el.textContent = msg || '';
  el.style.color = isErr ? 'var(--danger)' : 'var(--sub)';
}
function stopLoginQr() {
  if (LOGIN.timer) { clearInterval(LOGIN.timer); LOGIN.timer = null; }
  LOGIN.ticket = '';
}
function switchLoginTab(tab) {
  const isQr = tab === 'qr';
  $('loginPaneAccount').hidden = isQr;
  $('loginPaneQr').hidden = !isQr;
  document.querySelectorAll('.login-tab').forEach((b) => {
    b.classList.toggle('active', b.dataset.loginTab === tab);
  });
  if (isQr) startLoginQr(); else stopLoginQr();
}
function openLogin(tab) {
  $('qrMask').hidden = false;
  $('loginAccountErr').textContent = '';
  switchLoginTab(tab || 'account');
  if (!tab || tab === 'account') setTimeout(() => $('loginAccount').focus(), 0);
}
function closeLogin() {
  stopLoginQr();
  $('qrMask').hidden = true;
}
async function loginAccount(account) {
  const acc = String(account || '').trim();
  if (!acc) { $('loginAccountErr').textContent = '请输入会员账号'; return; }
  await endActiveSession();
  const r = await apiPost('/api/session/login', { account: acc });
  if (!r.ok || !r.data) { $('loginAccountErr').textContent = r.error || '登录失败'; return; }
  state.session = r.data;
  state.loggedIn = true;
  renderBillingInfo();
  await pollSession();
  closeLogin();
  toast('会员登录成功：' + acc);
}
async function startLoginQr() {
  stopLoginQr();
  $('loginQrImg').removeAttribute('src');
  setLoginQrState('正在生成二维码…');
  const h = await apiGet('/health');
  LOGIN.machineID = (h && h.ok && h.data && h.data.machine_id) ? String(h.data.machine_id) : 'client';
  const r = await NET.qr('create', { scene: 'mobile_entry', end_ref: 'seat-login-' + LOGIN.machineID });
  if (!r || !r.ok || !r.data || !r.data.ticket) {
    setLoginQrState('出码失败：' + ((r && r.error) || '服务未就绪'), true);
    return;
  }
  LOGIN.ticket = r.data.ticket;
  const portal = ((state.cfg && state.cfg.portal) || 'http://127.0.0.1:22000').replace(/\/$/, '');
  $('loginQrImg').src = portal + (r.data.qr_image || ('/api/auth/qr/png?ticket=' + encodeURIComponent(LOGIN.ticket)));
  setLoginQrState('待手机扫码确认 · 120 秒有效');
  const deadline = Date.now() + 120000;
  let done = false;
  LOGIN.timer = setInterval(async () => {
    if ($('qrMask').hidden || done || !LOGIN.ticket) { stopLoginQr(); return; }
    if (Date.now() > deadline) { setLoginQrState('二维码已过期，请刷新', true); stopLoginQr(); return; }
    const p = await NET.qr('poll', { ticket: LOGIN.ticket });
    if (!p || !p.ok || !p.data) return;
    if (p.data.status === 'approved') {
      done = true;
      const ticket = LOGIN.ticket;
      stopLoginQr();
      await endActiveSession();
      const lr = await apiPost('/api/session/login', {
        machine_id: LOGIN.machineID, account: p.data.account || p.data.user_id || 'guest', ticket: ticket,
      });
      if (!lr.ok) { setLoginQrState('登录失败：' + lr.error, true); return; }
      state.session = lr.data;
      state.loggedIn = true;
      renderBillingInfo();
      await pollSession();
      closeLogin();
      toast('扫码登录成功');
    } else if (p.data.status === 'expired' || p.data.status === 'consumed') {
      setLoginQrState('二维码已失效，请刷新', true);
      stopLoginQr();
    }
  }, 2000);
}

// ---------- 呼叫网管：标题栏图标 + 应用内弹窗 ----------
function openCallStaff() {
  $('callStaffInput').value = '';
  updateCallStaffCount();
  document.querySelectorAll('.call-chip').forEach((c) => c.classList.remove('active'));
  $('callStaffMask').hidden = false;
  setTimeout(() => $('callStaffInput').focus(), 0);
}

function closeCallStaff() {
  $('callStaffMask').hidden = true;
}

// ---------- 计费信息：标题栏图标 + 会话余额/时长 ----------
const formatRemain = (seconds) => globalThis.NetbarCommon.fmtDuration(seconds);

function renderBillingInfo() {
  const s = state.session || {};
  const active = s.status === 'active';
  const status = $('billingStatus');
  status.textContent = active ? '计费中' : (s.status === 'locked' ? '已锁定' : '未上机');
  status.classList.toggle('offline', !active);
  $('billingBalance').textContent = '¥' + Number(s.balance || 0).toFixed(2);
  $('billingTime').textContent = active ? formatRemain(s.remaining_seconds) : '--:--:--';
  $('billingAccount').textContent = val(s, 'account', '--') || '--';
  $('billingMachine').textContent = val(s, 'machine_id', '--') || '--';
  $('billingSession').textContent = val(s, 'session_id', '--') || '--';
  $('billingUpdated').textContent = val(s, 'last_seen', '--') || '--';
}

async function refreshBilling() {
  const btn = $('billingRefresh');
  if (btn.disabled) return;
  btn.disabled = true;
  try {
    const r = await apiGet('/api/session');
    if (r.ok && r.data) {
      state.session = r.data;
      renderBillingInfo();
    }
  } finally {
    btn.disabled = false;
  }
}

async function openBilling() {
  renderBillingInfo();
  $('billingMask').hidden = false;
  await refreshBilling();
}

function closeBilling() {
  $('billingMask').hidden = true;
}

function updateCallStaffCount() {
  $('callStaffCount').textContent = $('callStaffInput').value.length + ' / 100';
}

async function sendCallStaff() {
  const btn = $('callStaffSend');
  if (btn.disabled) return;
  const message = $('callStaffInput').value.trim() || '顾客呼叫网管';
  btn.disabled = true;
  try {
    const r = await apiPost('/api/call', { message });
    if (!r.ok) { toast('呼叫失败：' + r.error, true); return; }
    const brief = message.length > 18 ? message.slice(0, 18) + '…' : message;
    toast('已呼叫网管：' + brief);
    closeCallStaff();
  } catch (err) {
    toast('呼叫失败：' + (err && err.message ? err.message : err), true);
  } finally {
    btn.disabled = false;
  }
}

// ---------- 挂机锁：全屏锁定 + 密码 / 手机扫码解锁或登录 ----------
const LOCK = { active: false, mode: 'unlock', ticket: '', timer: null, clock: null, machineID: '' };

function lockHash(pin) {
  const s = '3ziye-lock:' + String(pin);
  let h1 = 0x811c9dc5, h2 = 0x01000193;
  for (let i = 0; i < s.length; i++) {
    h1 = Math.imul(h1 ^ s.charCodeAt(i), 16777619) >>> 0;
    h2 = Math.imul(h2 + s.charCodeAt(i), 2246822519) >>> 0;
  }
  return h1.toString(16).padStart(8, '0') + h2.toString(16).padStart(8, '0');
}

function setLockQrState(text, cls) {
  const el = $('lockQrState');
  el.textContent = text;
  el.className = 'lock-qr-state' + (cls ? ' ' + cls : '');
}

function stopLockQr() {
  if (LOCK.timer) { clearInterval(LOCK.timer); LOCK.timer = null; }
  LOCK.ticket = '';
}

function updateLockClock() {
  const d = new Date();
  $('lockClock').textContent = d.toLocaleTimeString('zh-CN', { hour12: false });
  $('lockDate').textContent = d.toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', weekday: 'long' });
}

// 点击挂机锁：先输入/确认解锁密码，确认后才真正进入全屏锁屏。
function requestLock() {
  if (LOCK.active) return;
  const hasPin = !!state.uiConfig.lockPinHash;
  $('lockSetupNewFields').hidden = hasPin;
  $('lockSetupVerifyField').hidden = !hasPin;
  $('lockSetupDesc').textContent = hasPin
    ? '输入当前解锁密码验证后，立即锁定本机。'
    : '设置解锁密码后，离开时本机将保持锁定状态。';
  $('lockSetupNew').value = '';
  $('lockSetupConfirm').value = '';
  $('lockSetupCurrent').value = '';
  $('lockSetupMask').hidden = false;
  setTimeout(() => { $(hasPin ? 'lockSetupCurrent' : 'lockSetupNew').focus(); }, 80);
}

function cancelLockSetup() { $('lockSetupMask').hidden = true; }

function confirmLock() {
  const hasPin = !!state.uiConfig.lockPinHash;
  if (hasPin) {
    const pin = $('lockSetupCurrent').value.trim();
    if (!pin) { toast('请输入解锁密码', true); $('lockSetupCurrent').focus(); return; }
    if (lockHash(pin) !== state.uiConfig.lockPinHash) {
      toast('密码错误，无法锁定', true);
      $('lockSetupCurrent').value = '';
      $('lockSetupCurrent').focus();
      return;
    }
  } else {
    const a = $('lockSetupNew').value.trim(), b = $('lockSetupConfirm').value.trim();
    if (a.length < 4 || a.length > 20) { toast('密码长度需 4-20 位', true); $('lockSetupNew').focus(); return; }
    if (a !== b) { toast('两次输入不一致', true); $('lockSetupConfirm').value = ''; $('lockSetupConfirm').focus(); return; }
    saveUi({ lockPinHash: lockHash(a) });
  }
  cancelLockSetup();
  enterLockScreen();
}

function enterLockScreen() {
  if (LOCK.active) return;
  LOCK.active = true;
  $('lockScreen').hidden = false;
  // 锁屏时关闭其他弹窗，底层界面不再可操作。
  ['qrMask', 'aboutMask', 'settingsMask', 'detailMask'].forEach((id) => { $(id).hidden = true; });
  updateLockClock();
  LOCK.clock = setInterval(updateLockClock, 1000);
  const s = state.session || {};
  $('lockAccount').textContent = '当前会话：' + (s.account || '未登录') + (s.status === 'active' ? ' · 计费中' : '');
  $('lockPinHint').textContent = state.uiConfig.lockPinHash
    ? '输入挂机锁密码解锁本机'
    : '尚未设置密码，可先设置密码或用手机扫码解锁';
  $('lockPinSetupBox').hidden = true;
  $('lockPinInput').value = '';
  if (NET.win) NET.win('fullscreen');
  const beginQr = () => startLockQr();
  apiGet('/health').then((h) => {
    LOCK.machineID = (h && h.ok && h.data && h.data.machine_id) ? String(h.data.machine_id) : 'client';
    beginQr();
  }).catch(() => { LOCK.machineID = 'client'; beginQr(); });
  setTimeout(() => { if (LOCK.active) $('lockPinInput').focus(); }, 120);
}

function closeLock() {
  if (!LOCK.active) return;
  LOCK.active = false;
  stopLockQr();
  if (LOCK.clock) { clearInterval(LOCK.clock); LOCK.clock = null; }
  $('lockScreen').hidden = true;
  $('lockQrImg').removeAttribute('src');
  if (NET.win) NET.win('unfullscreen');
}

function unlockDone(message) {
  closeLock();
  toast(message || '已解锁');
}

function verifyPin() {
  const pin = $('lockPinInput').value.trim();
  const hash = state.uiConfig.lockPinHash;
  if (!hash) {
    toast('请先设置挂机锁密码，或使用扫码解锁', true);
    $('lockPinSetupBox').hidden = false;
    return;
  }
  if (!pin) { toast('请输入密码', true); return; }
  if (lockHash(pin) === hash) unlockDone('密码正确，已解锁');
  else { toast('密码错误', true); $('lockPinInput').value = ''; $('lockPinInput').focus(); }
}

function savePin() {
  const a = $('lockPinNew').value.trim(), b = $('lockPinConfirm').value.trim();
  if (a.length < 4 || a.length > 20) { toast('密码长度需 4-20 位', true); return; }
  if (a !== b) { toast('两次输入不一致', true); return; }
  saveUi({ lockPinHash: lockHash(a) });
  $('lockPinSetupBox').hidden = true;
  $('lockPinNew').value = ''; $('lockPinConfirm').value = '';
  $('lockPinHint').textContent = '密码已设置，输入密码解锁本机';
  toast('挂机锁密码已保存');
}

async function startLockQr() {
  stopLockQr();
  setLockQrState('正在生成二维码…');
  $('lockQrImg').removeAttribute('src');
  const mode = LOCK.mode;
  const endRef = 'lock-' + (LOCK.machineID || 'client') + '-' + mode;
  const r = await NET.qr('create', { scene: 'mobile_entry', end_ref: endRef });
  if (!r || !r.ok || !r.data || !r.data.ticket) {
    setLockQrState('出码失败：' + ((r && r.error) || '服务未就绪'), 'err');
    return;
  }
  LOCK.ticket = r.data.ticket;
  const portal = ((state.cfg && state.cfg.portal) || 'http://127.0.0.1:22000').replace(/\/$/, '');
  $('lockQrImg').src = portal + '/api/auth/qr/png?ticket=' + encodeURIComponent(LOCK.ticket);
  setLockQrState('待手机扫码确认 · 120 秒有效');
  const deadline = Date.now() + 120000;
  let done = false;
  LOCK.timer = setInterval(async () => {
    if (!LOCK.active || done || !LOCK.ticket) { stopLockQr(); return; }
    if (Date.now() > deadline) { setLockQrState('二维码已过期，请换一张', 'err'); stopLockQr(); return; }
    const p = await NET.qr('poll', { ticket: LOCK.ticket });
    if (!p || !p.ok || !p.data) return;
    if (p.data.status === 'approved') {
      done = true;
      const ticket = LOCK.ticket;
      stopLockQr();
      if (mode === 'login') {
        const uid = p.data.account || p.data.user_id || 'guest';
        await endActiveSession();
        const lr = await apiPost('/api/session/login', { machine_id: LOCK.machineID, account: uid, ticket: ticket });
        if (!lr.ok) { setLockQrState('登录失败：' + lr.error, 'err'); return; }
        state.loggedIn = true;
        await pollSession();
        unlockDone('扫码登录成功，已解锁');
      } else {
        unlockDone('扫码确认成功，已解锁');
      }
    } else if (p.data.status === 'expired' || p.data.status === 'consumed') {
      setLockQrState('二维码已失效，请换一张', 'err');
      stopLockQr();
    }
  }, 2000);
}

function switchLockMode(mode) {
  LOCK.mode = mode;
  document.querySelectorAll('.lock-tab').forEach((b) => b.classList.toggle('active', b.dataset.lockMode === mode));
  startLockQr();
}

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
    state.page = 1;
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

  // 挂机锁：标题栏按钮、全屏锁屏、密码与扫码解锁/登录。
  $('lockBtn').addEventListener('click', requestLock);
  $('lockSetupConfirmBtn').addEventListener('click', confirmLock);
  $('lockSetupCancel').addEventListener('click', cancelLockSetup);
  $('lockSetupCancel2').addEventListener('click', cancelLockSetup);
  ['lockSetupNew', 'lockSetupConfirm', 'lockSetupCurrent'].forEach((id) => {
    $(id).addEventListener('keydown', (e) => { if (e.key === 'Enter') confirmLock(); });
  });
  $('lockPinUnlock').addEventListener('click', verifyPin);
  $('lockPinInput').addEventListener('keydown', (e) => { if (e.key === 'Enter') verifyPin(); });
  $('lockPinSetup').addEventListener('click', () => { $('lockPinSetupBox').hidden = !$('lockPinSetupBox').hidden; });
  $('lockPinSave').addEventListener('click', savePin);
  $('lockQrRefresh').addEventListener('click', startLockQr);
  document.querySelectorAll('.lock-tab').forEach((b) => {
    b.addEventListener('click', () => switchLockMode(b.dataset.lockMode));
  });

  // 会员登录：账号登录 + 手机扫码登录（票据通道）。
  $('qrBtn').addEventListener('click', () => openLogin());
  $('qrClose').addEventListener('click', closeLogin);
  $('qrMask').addEventListener('click', (e) => { if (e.target === $('qrMask')) closeLogin(); });
  document.querySelectorAll('.login-tab').forEach((b) => {
    b.addEventListener('click', () => switchLoginTab(b.dataset.loginTab));
  });
  $('loginAccountForm').addEventListener('submit', (e) => {
    e.preventDefault(); loginAccount($('loginAccount').value);
  });
  $('loginQrRefresh').addEventListener('click', startLoginQr);
  $('billingLogin').addEventListener('click', () => { $('billingMask').hidden = true; openLogin(); });
  // 关于 / 产品说明
  $('infoBtn').addEventListener('click', openAbout);
  $('aboutClose').addEventListener('click', closeAbout);
  $('aboutDone').addEventListener('click', closeAbout);
  $('aboutMask').addEventListener('click', (e) => { if (e.target === $('aboutMask')) closeAbout(); });
  $('aboutSite').addEventListener('click', (e) => {
    e.preventDefault();
    NET.openExternal('https://3ziye.com');
  });

  // 呼叫网管：标题栏图标打开弹窗，支持快捷留言与自定义留言。
  $('callStaffBtn').addEventListener('click', openCallStaff);
  $('callStaffClose').addEventListener('click', closeCallStaff);
  $('callStaffCancel').addEventListener('click', closeCallStaff);
  $('callStaffMask').addEventListener('click', (e) => {
    if (e.target === $('callStaffMask')) closeCallStaff();
  });
  $('callStaffSend').addEventListener('click', sendCallStaff);
  $('callStaffInput').addEventListener('input', updateCallStaffCount);
  $('callStaffInput').addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') sendCallStaff();
  });
  document.querySelectorAll('.call-chip').forEach((chip) => {
    chip.addEventListener('click', () => {
      document.querySelectorAll('.call-chip').forEach((c) => c.classList.remove('active'));
      chip.classList.add('active');
      $('callStaffInput').value = chip.dataset.message || '';
      updateCallStaffCount();
      $('callStaffInput').focus();
    });
  });

  // 计费信息：标题栏图标打开弹窗，打开时立即拉取一次会话数据。
  $('billingBtn').addEventListener('click', openBilling);
  $('billingClose').addEventListener('click', closeBilling);
  $('billingDone').addEventListener('click', closeBilling);
  $('billingRefresh').addEventListener('click', refreshBilling);
  $('billingMask').addEventListener('click', (e) => {
    if (e.target === $('billingMask')) closeBilling();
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
    if (LOCK.active) {
      // 锁屏期间禁止 Esc 退出、刷新与开发者快捷键；密码输入框仍可正常输入。
      if (e.key === 'Escape' || e.key === 'F5' ||
          ((e.ctrlKey || e.metaKey) && /^[rRtTlLwW]$/.test(e.key))) {
        e.preventDefault();
        return;
      }
    }
    if (e.key === 'Escape' && !$('lockSetupMask').hidden) { cancelLockSetup(); return; }
    if (e.key === 'Escape') {
      if (!$('qrMask').hidden) closeLogin();
      else       if (!$('callStaffMask').hidden) closeCallStaff();
      else if (!$('billingMask').hidden) closeBilling();
      else if (!$('aboutMask').hidden) closeAbout();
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
    rankStyle: RANK_STYLES.some((s) => s.id === ui.rankStyle) ? ui.rankStyle : 'card',
    rankScope: ui.rankScope === 'game' ? 'game' : 'cat',
    lockPinHash: typeof ui.lockPinHash === 'string' ? ui.lockPinHash : '',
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
