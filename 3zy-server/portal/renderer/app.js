// Dashboard rendering logic: data is pushed after the main process polls; five views switch for display.
'use strict';

const DASH = window.dash;
const $ = (id) => document.getElementById(id);

const VIEW_NAMES = ['连接拓扑', '客户机列表', '游戏分发', '服务状态', '客户机分组'];
const state = {
  view: 0, snap: null, cfg: null, bigScreen: false,
  lang: 'zh', translations: {},
  groups: [], groupsLoaded: false, selectedGroupId: null, groupDetail: null,
  groupDetails: {}, machineGroup: {}, dragMachine: null, dragGame: null,
  allGames: [], gameTreeQuery: '', gameTreePage: 0, gameTreeOpen: {}, gameTreeGamePage: {},
  gameListQuery: '', gameListPage: 0, gameListShowAll: false, modalHandlers: [], layerMsgTimer: null,
};

// 拓扑分组端点：用于连接数统计与服务状态列表对齐。
const UPSTREAM_NAMES = ['idc', 'disklessd', 'guardiand', 'netbarui'];
const BUSINESS_NAMES = ['billingd', 'shopd', 'clientmgrd', 'gamed', 'opsd', 'auditd', 'layer3d', 'patchd', 'cashierd'];

function esc(s) { return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])); }
function fmtTime(s) { if (!s) return '-'; const d = new Date(s); return isNaN(d.getTime()) ? s : d.toLocaleTimeString('zh-CN', { hour12: false }); }
function fmtBytes(n) { n = Number(n || 0); if (n >= 1 << 30) return (n / (1 << 30)).toFixed(1) + ' GB'; if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + ' MB'; if (n >= 1 << 10) return (n / (1 << 10)).toFixed(1) + ' KB'; return n + ' B'; }
function onlineCount(machines) { return (machines || []).filter((m) => m && m.status === 'online').length; }
function badStatus(status) { return status === 'up' || status === 'online' || status === 'done'; }

// opts: { sub, action } —— action 用于事件委托（例如失败卡片点击查看明细）。
function metric(label, value, kind, opts) {
  opts = opts || {};
  const tag = opts.action ? 'button' : 'div';
  const cls = 'metric' + (opts.action ? ' metric-clickable' : '');
  const attr = opts.action ? ' data-metric="' + esc(opts.action) + '"' : '';
  const sub = opts.sub ? '<div class="metric-sub">' + esc(opts.sub) + '</div>' : '';
  return '<' + tag + ' class="' + cls + '"' + attr + '>' +
    '<div class="metric-label">' + esc(label) + '</div>' +
    '<div class="metric-value v-' + (kind || 'neutral') + '">' + esc(value) + '</div>' + sub +
    '</' + tag + '>';
}

function renderCards(html, cards) { $(html).innerHTML = cards.map((c) => metric(c[0], c[1], c[2], c[3])).join(''); }

// 统计某组端点中“有数据”的连接数（name 出现在 endpoints 中即算一个连接）。
function groupConnectionCount(names, eps) {
  return names.filter((n) => n && eps[n]).length;
}

// ---------- Connection topology ----------
// 内置 SVG glyph（无外链 / 无 CDN），坐标基于 24x24，描边由 CSS 控制。
const ICONS = {
  idc: '<path d="M6 18h11a4 4 0 0 0 .5-8 6 6 0 0 0-11.6-1A4.5 4.5 0 0 0 6 18z"/>',
  disklessd: '<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="7.5" cy="12" r="2"/><line x1="12" y1="12" x2="18" y2="12"/>',
  guardiand: '<path d="M12 2l8 3v6c0 5-3.4 8.6-8 11-4.6-2.4-8-6-8-11V5z"/><path d="M9 12l2 2 4-4"/>',
  portald: '<circle cx="12" cy="12" r="3.5"/><circle cx="12" cy="3" r="1.5"/><circle cx="12" cy="21" r="1.5"/><circle cx="3" cy="12" r="1.5"/><circle cx="21" cy="12" r="1.5"/><path d="M12 4.5v4M12 15.5v4M4.5 12h4M15.5 12h4"/>',
  billingd: '<circle cx="12" cy="12" r="9"/><path d="M8 8h8M8 12h8M12 8v9M9 17h6"/>',
  shopd: '<path d="M2 4h3l2.6 11h11L21 7H6"/><circle cx="9" cy="19" r="1.5"/><circle cx="17" cy="19" r="1.5"/>',
  clientmgrd: '<rect x="2" y="3" width="13" height="10" rx="1"/><rect x="9" y="11" width="13" height="10" rx="1"/><path d="M8.5 13.5h3"/>',
  gamed: '<path d="M7 8h10a4 4 0 0 1 4 4v1a3 3 0 0 1-5.2 2L14 14h-4l-1.8 1A3 3 0 0 1 3 13v-1a4 4 0 0 1 4-4z"/><line x1="7" y1="12" x2="10" y2="12"/><line x1="8.5" y1="10.5" x2="8.5" y2="13.5"/>',
  opsd: '<path d="M14.5 3.5a5 5 0 0 0-5.8 6.3L3 15.5l3 3 5.7-5.7a5 5 0 0 0 6.3-5.8l-3 3-2.4-.6-.6-2.4z"/>',
  auditd: '<path d="M6 2h8l4 4v16H6z"/><path d="M14 2v5h4M9 12h6M9 16h6"/>',
  layer3d: '<circle cx="12" cy="4" r="2"/><circle cx="4" cy="19" r="2"/><circle cx="20" cy="19" r="2"/><path d="M11 6L5 17M13 6l6 11M6 19h12"/>',
  patchd: '<rect x="3" y="9" width="18" height="7" rx="3.5" transform="rotate(-45 12 12)"/><circle cx="9" cy="9" r="0.9"/><circle cx="12" cy="12" r="0.9"/><circle cx="15" cy="15" r="0.9"/>',
  cashierd: '<rect x="3" y="3" width="18" height="14" rx="2"/><path d="M7 7h10M7 11h6M8 21h8"/>',
  netbarui: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M7 6.5h1M10 6.5h1"/>',
};

// 程序显示名：仅用于展示，不影响后端标识 / API 路径 / 日志名。
function tName(id, fallback) {
  const t = state.translations[id];
  if (!t) return fallback || id || '';
  const v = state.lang === 'en' ? t.en : t.zh;
  return v || fallback || id || '';
}

function topoNodes() {
  return [
    { program: 'idc', cx: 130, cy: 160, sw: 172, sh: 50, name: 'idc' },
    { program: 'disklessd', cx: 130, cy: 270, sw: 172, sh: 50, name: 'disklessd' },
    { program: 'guardiand', cx: 130, cy: 380, sw: 172, sh: 50, name: 'guardiand' },
    { program: 'netbarui', cx: 130, cy: 490, sw: 172, sh: 50, name: '' },
    { program: 'portald', cx: 580, cy: 320, sw: 210, sh: 70, name: 'portald', center: true },
    { program: 'billingd', cx: 1010, cy: 100, sw: 168, sh: 34, name: 'billingd' },
    { program: 'shopd', cx: 1010, cy: 146, sw: 168, sh: 34, name: 'shopd' },
    { program: 'clientmgrd', cx: 1010, cy: 192, sw: 168, sh: 34, name: 'clientmgrd' },
    { program: 'gamed', cx: 1010, cy: 238, sw: 168, sh: 34, name: 'gamed' },
    { program: 'opsd', cx: 1010, cy: 284, sw: 168, sh: 34, name: 'opsd' },
    { program: 'auditd', cx: 1010, cy: 330, sw: 168, sh: 34, name: 'auditd' },
    { program: 'layer3d', cx: 1010, cy: 376, sw: 168, sh: 34, name: 'layer3d' },
    { program: 'patchd', cx: 1010, cy: 422, sw: 168, sh: 34, name: 'patchd' },
    { program: 'cashierd', cx: 1010, cy: 468, sw: 168, sh: 34, name: 'cashierd' },
  ];
}

function computerNode(n, eps) {
  const ep = n.name && eps[n.name] ? eps[n.name] : null;
  const st = ep ? (ep.status || '') : '';
  const cls = n.center ? 'center' : (st || 'none');
  const label = tName(n.program);
  const x = n.cx - n.sw / 2;
  const screenTop = n.cy - n.sh / 2 - 10;
  const screenBottom = screenTop + n.sh;
  const gs = n.center ? 1.5 : (n.sh <= 40 ? 0.85 : 1.1);
  const gx = n.cx - 12 * gs;
  const gy = screenTop + 3;
  const glyph = ICONS[n.program] || '';
  // 右侧业务模块节点：label 放在屏幕内图标右侧同一行，彻底避开下方节点重叠。
  const inline = !n.center && n.cx > 900;
  const labelHtml = inline
    ? '<text class="pc-label inline-label" x="' + (n.cx + 16) + '" y="' + (screenTop + n.sh / 2 + 4) + '" text-anchor="start">' + esc(label) + '</text>'
    : '<text class="pc-label' + (n.center ? ' center-label' : '') + '" x="' + n.cx + '" y="' + (screenBottom + 26) + '" text-anchor="middle">' + esc(label) + '</text>';
  // 中心节点加旋转光环（CSS 动画），并给所有节点 title 标注连接数。
  const halo = n.center
    ? '<circle class="portald-halo" cx="' + n.cx + '" cy="' + (screenTop + n.sh / 2) + '" r="' + (n.sw / 2 + 14) + '" />' +
      '<circle class="portald-halo portald-halo-inner" cx="' + n.cx + '" cy="' + (screenTop + n.sh / 2) + '" r="' + (n.sw / 2 + 6) + '" />'
    : '';
  const connInfo = ep ? (' · 连接请求 ' + (ep.requests || 0)) : '';
  return '<g class="topo-node ' + cls + '" data-program="' + esc(n.program) + '">' +
    '<title>' + esc(label) + (n.name ? ' - ' + esc(st || 'unknown') + connInfo : '') + '</title>' + halo +
    '<rect class="pc-glow" x="' + (x - 3) + '" y="' + (screenTop - 3) + '" width="' + (n.sw + 6) + '" height="' + (n.sh + 6) + '" rx="9" />' +
    '<rect class="pc-screen' + (n.center ? ' center-screen' : '') + '" x="' + x + '" y="' + screenTop + '" width="' + n.sw + '" height="' + n.sh + '" rx="6" />' +
    '<rect class="pc-display" x="' + (x + 5) + '" y="' + (screenTop + 5) + '" width="' + (n.sw - 10) + '" height="' + (n.sh - 10) + '" rx="3" />' +
    '<g class="topo-glyph" transform="translate(' + gx + ',' + gy + ') scale(' + gs + ')">' + glyph + '</g>' +
    '<path class="pc-stand" d="M' + (n.cx - 9) + ' ' + screenBottom + ' L' + (n.cx + 9) + ' ' + screenBottom +
      ' L' + (n.cx + 14) + ' ' + (screenBottom + 10) + ' L' + (n.cx - 14) + ' ' + (screenBottom + 10) + ' Z" />' +
    '<line class="pc-base" x1="' + (n.cx - 24) + '" y1="' + (screenBottom + 11) + '" x2="' + (n.cx + 24) + '" y2="' + (screenBottom + 11) + '" />' +
    labelHtml + '</g>';
}

function flowLine(x1, y1, x2, y2, name, dashed, eps) {
  const e = name && eps[name] ? eps[name] : null;
  const st = e ? (e.status || '') : '';
  const cls = st || 'none';
  let out = '<line class="topo-link ' + cls + (dashed ? ' dashed' : '') + '" x1="' + x1 + '" y1="' + y1 + '" x2="' + x2 + '" y2="' + y2 + '" />';
  out += '<line class="topo-flow ' + cls + '" x1="' + x1 + '" y1="' + y1 + '" x2="' + x2 + '" y2="' + y2 + '" />';
  if (e) out += '<text class="latency" x="' + ((x1 + x2) / 2 - 14) + '" y="' + ((y1 + y2) / 2 - 8) + '">' + esc((e.latency_ms || 0) + 'ms') + '</text>';
  return out;
}

// ---------- Connection topology ----------
// 拓扑 SVG 内容由页面与大屏共用；compact 模式省略分区标题，只保留连接图。
function topoSVGContent(snap, compact) {
  const conns = snap.conns;
  if (!conns) return '<text x="580" y="270" text-anchor="middle" class="section-title">连接状态不可用：' + esc(snap.conns_err || 'portald 未响应') + '</text>';
  const eps = {};
  for (const e of (conns.endpoints || [])) eps[e.name] = e;
  const upConn = groupConnectionCount(UPSTREAM_NAMES, eps);
  const bizConn = groupConnectionCount(BUSINESS_NAMES, eps) + (eps.portald ? 1 : 0);
  const defs =
    '<defs>' +
      '<radialGradient id="pcCenter" cx="50%" cy="50%" r="50%">' +
        '<stop offset="0%" stop-color="#3b82f6" stop-opacity=".9" />' +
        '<stop offset="65%" stop-color="#1e3a8a" stop-opacity=".85" />' +
        '<stop offset="100%" stop-color="#0b1120" stop-opacity=".95" />' +
      '</radialGradient>' +
      '<filter id="pcGlow" x="-70%" y="-70%" width="240%" height="240%">' +
        '<feGaussianBlur stdDeviation="2.5" result="b" />' +
        '<feMerge><feMergeNode in="b" /><feMergeNode in="SourceGraphic" /></feMerge>' +
      '</filter>' +
    '</defs>';
  const out = [];
  const rightNodes = topoNodes().filter((n) => n.cx > 900);
  out.push(flowLine(216, 152, 475, 300, 'idc', false, eps));
  out.push(flowLine(216, 262, 475, 310, 'disklessd', false, eps));
  out.push(flowLine(216, 372, 475, 318, 'guardiand', false, eps));
  out.push(flowLine(216, 482, 475, 326, '', true, eps));
  for (const n of rightNodes) out.push(flowLine(685, 316, 926, n.cy - 6, n.name, false, eps));
  for (const n of topoNodes()) out.push(computerNode(n, eps));

  return defs + (compact ? '' :
    '<text class="section-title" x="40" y="96">上游 / 客户端 · ' + upConn + ' 个连接</text>' +
    '<text class="section-title" x="520" y="96">门店中心</text>' +
    '<text class="section-title" x="930" y="60">业务模块 · ' + bizConn + ' 个连接</text>') + out.join('');
}

function renderTopology(snap) {
  $('topoSvg').innerHTML = topoSVGContent(snap, false);
}

// ---------- 游戏更新状态（连接拓扑页） ----------
function gameUpdateStats(layer) {
  const progress = ((layer && layer.progress) || []).slice();
  const done = progress.filter((p) => p.status === 'done').length;
  const failed = progress.filter((p) => p.status === 'failed').length;
  const active = progress.length - done - failed;
  const avg = progress.length
    ? Math.round(progress.reduce((sum, p) => sum + Number(p.percent || 0), 0) / progress.length)
    : 0;
  return { progress, done, failed, active, avg };
}

// ---------- 大屏模式：五个页面的整体状态（全屏、可点击跳转） ----------
function bsPanel(cls, title, view, badge, body) {
  return '<section class="bs-panel ' + cls + '" data-bs-view="' + view + '" title="点击进入' + esc(VIEW_NAMES[view]) + '">' +
    '<div class="bs-panel-head"><h2>' + esc(title) + '</h2><span>' + badge + '</span></div>' +
    '<div class="bs-panel-body">' + body + '</div></section>';
}

function bsKV(label, value, kind) {
  return '<div class="bs-kv"><span>' + esc(label) + '</span><b class="v-' + (kind || 'neutral') + '">' + esc(value) + '</b></div>';
}

function bsBar(label, pct) {
  const v = Math.max(0, Math.min(100, Number(pct) || 0));
  return '<div class="bs-barline"><span>' + esc(label) + '</span><div class="bar"><i style="width:' + v + '%"></i></div><b>' + v + '%</b></div>';
}

function renderBigScreen() {
  if (!state.bigScreen) return;
  const snap = state.snap || {};
  const s = (snap.conns && snap.conns.summary) || {};
  const eps = (snap.conns && snap.conns.endpoints) || [];
  const machines = snap.machines || [];
  const st = gameUpdateStats(snap.layer);
  const online = onlineCount(machines);
  const bad = eps.filter((e) => e.status && !badStatus(e.status));
  const groups = state.groups || [];
  const groupMembers = groups.reduce((sum, g) => sum + (((state.groupDetails[String(g.id)] || g).members || []).length), 0);
  const assigned = {};
  for (const g of groups) {
    for (const m of ((state.groupDetails[String(g.id)] || g).members || [])) {
      const id = memberIdOf(m);
      if (id != null && id !== '') assigned[String(id)] = true;
    }
  }
  const unassigned = machines.filter((m) => !assigned[String(m.id)]).length;
  const errs = [snap.conns_err && ('portald: ' + snap.conns_err), snap.machines_err && ('clientmgrd: ' + snap.machines_err), snap.layer_err && ('layer3d: ' + snap.layer_err)].filter(Boolean);
  const connPct = s.total ? Math.round(100 * (s.online || 0) / s.total) : 0;
  const epsPct = eps.length ? Math.round(100 * (eps.length - bad.length) / eps.length) : 0;
  const clientPct = machines.length ? Math.round(100 * online / machines.length) : 0;
  const groupPct = machines.length ? Math.round(100 * (machines.length - unassigned) / machines.length) : 0;

  const topoBody = '<div class="bs-kvs">' + bsKV('在线连接', (s.online || 0) + ' / ' + (s.total || 0)) + bsKV('累计请求', s.requests || 0) +
    bsKV('失败请求', s.failures || 0, (s.failures || 0) ? 'bad' : 'good') + bsKV('异常端点', bad.length, bad.length ? 'warn' : 'good') + '</div>' +
    bsBar('连接在线率', connPct) + bsBar('端点健康率', epsPct) +
    '<svg class="bs-topo-svg" viewBox="0 0 1160 560" preserveAspectRatio="xMidYMid meet">' + topoSVGContent(snap, true) + '</svg>';
  const clientBody = '<div class="bs-kvs">' + bsKV('在线', online, 'good') + bsKV('离线', machines.length - online, machines.length - online ? 'warn' : 'good') +
    bsKV('总数', machines.length) + bsKV('数据源', snap.machines_err ? '异常' : '正常', snap.machines_err ? 'bad' : 'good') + '</div>' + bsBar('客户机在线率', clientPct);
  const updateBody = '<div class="bs-kvs">' + bsKV('完成', st.done, 'good') + bsKV('进行中', st.active, 'warn') +
    bsKV('失败', st.failed, st.failed ? 'bad' : 'good') + bsKV('平均进度', st.avg + '%') + '</div>' + bsBar('游戏更新整体进度', st.avg);
  const serviceBody = '<div class="bs-kvs">' + bsKV('端点数', eps.length) + bsKV('正常', eps.length - bad.length, 'good') +
    bsKV('异常', bad.length, bad.length ? 'bad' : 'good') + bsKV('节点', (snap.layer && snap.layer.node_id) || '-') + '</div>' + bsBar('服务健康率', epsPct);
  const groupBody = '<div class="bs-kvs">' + bsKV('分组数', groups.length) + bsKV('已入组', groupMembers) +
    bsKV('未分组', unassigned, unassigned ? 'warn' : 'good') + bsKV('客户机总数', machines.length) + '</div>' + bsBar('客户机入组率', groupPct);

  $('bsGrid').innerHTML =
    bsPanel('bs-topo', '连接拓扑', 0, (s.online || 0) + ' / ' + (s.total || 0), topoBody) +
    bsPanel('bs-clients', '客户机列表', 1, online + ' / ' + machines.length, clientBody) +
    bsPanel('bs-update', '游戏分发', 2, st.done + ' / ' + st.progress.length, updateBody) +
    bsPanel('bs-service', '服务状态', 3, bad.length ? bad.length + ' 异常' : '全部正常', serviceBody) +
    bsPanel('bs-groups', '客户机分组', 4, groups.length + ' 组', groupBody);
  $('bsTime').textContent = '数据更新于 ' + fmtTime(snap.updated_at);
  $('bsFoot').innerHTML = '<span>' + esc(errs.length ? ('数据源异常 — ' + errs.join(' | ')) : '全部数据源正常 · portald / clientmgrd / layer3d') + '</span>' +
    '<span>点击任意模块返回对应页面 · 3ziye 三子叶科技</span>';
}

async function toggleBigScreen(on) {
  state.bigScreen = (on === undefined) ? !state.bigScreen : !!on;
  $('bigscreen').hidden = !state.bigScreen;
  if (DASH.win) DASH.win(state.bigScreen ? 'fullscreen' : 'restore').catch(() => {});
  if (state.bigScreen) {
    if (!state.groupsLoaded) loadGroups().then(() => renderBigScreen());
    renderBigScreen();
  }
}

// ---------- Client list ----------
function renderMachines(snap) {
  const list = snap.machines || [];
  renderCards('machineCards', [
    ['在线客户机', String(onlineCount(list)), onlineCount(list) < list.length ? 'warn' : 'good'],
    ['客户机总数', String(list.length), 'neutral'],
    ['离线客户机', String(list.length - onlineCount(list)), (list.length - onlineCount(list)) > 0 ? 'warn' : 'good'],
    ['数据源', snap.machines_err ? '异常' : '正常', snap.machines_err ? 'bad' : 'good'],
  ]);
  const tbody = $('machineTable').querySelector('tbody');
  if (!list.length) {
    tbody.innerHTML = '<tr class="empty-row"><td colspan="4">' + esc(snap.machines_err || '暂无客户机数据') + '</td></tr>';
    return;
  }
  tbody.innerHTML = list.slice().sort((a, b) => String(a.id).localeCompare(String(b.id))).map((m) =>
    '<tr><td>' + esc(m.id) + '</td><td>' + esc(m.ip || '-') + '</td>' +
    '<td><span class="badge ' + esc(m.status) + '">' + esc(m.status) + '</span></td>' +
    '<td>' + esc(fmtTime(m.last_heartbeat)) + '</td></tr>').join('');
}

// ---------- 游戏分发（layer3d P2P） ----------
function renderLayer(snap) {
  const l = snap.layer || {};
  const progress = l.progress || [];
  const failed = progress.filter((p) => p.status === 'failed').length;
  const done = progress.filter((p) => p.status === 'done').length;
  renderCards('layerCards', [
    ['节点状态', snap.layer_err ? '异常' : (l.ok ? '在线' : '未知'), snap.layer_err || !l.ok ? 'bad' : 'good'],
    ['节点 ID', l.node_id || '-', 'neutral'],
    ['更新完成', done + ' / ' + progress.length, done < progress.length ? 'warn' : 'good'],
    ['分块大小', fmtBytes(l.chunk_size), 'neutral'],
  ]);
  const retryBtn = $('layerRetryBtn');
  if (retryBtn) retryBtn.textContent = failed ? ('重试失败任务 (' + failed + ')') : '重试失败任务';
  const tbody = $('layerTable').querySelector('tbody');
  if (!progress.length) {
    tbody.innerHTML = '<tr class="empty-row"><td colspan="7">' + esc(snap.layer_err || '当前无更新任务') + '</td></tr>';
    return;
  }
  tbody.innerHTML = progress.map((p) => {
    const pct = Math.max(0, Math.min(100, Number(p.percent || 0)));
    const isFailed = p.status === 'failed';
    const gname = p.game_name || p.game_code || p.game_id;
    return '<tr><td>' + esc(gname) + '</td>' +
      '<td>' + esc(p.version || '-') + '</td>' +
      '<td><span class="badge ' + esc(p.status) + '"' + (p.error ? ' title="' + esc(p.error) + '"' : '') + '>' + esc(p.status) + '</span>' +
        (p.error ? '<div class="row-err" title="' + esc(p.error) + '">' + esc(p.error) + '</div>' : '') + '</td>' +
      '<td><div class="bar' + (isFailed ? ' failed' : '') + '"><i style="width:' + pct + '%"></i></div><span style="font-size:11px;color:var(--sub)">' + pct.toFixed(0) + '% · ' + fmtBytes(p.bytes_done) + '/' + fmtBytes(p.bytes_total) + '</span></td>' +
      '<td>' + esc(p.source || '-') + '</td>' +
      '<td>' + (p.chunk_done || 0) + ' / ' + (p.chunk_total || 0) + '</td>' +
      '<td>' + (isFailed
        ? '<button class="btn-mini layer-retry" data-game-id="' + esc(p.game_id || gname) + '" title="重试该游戏">重试</button> '
        : '') + (p.install_dir
        ? '<button class="btn-mini layer-open" data-path="' + esc(p.install_dir) + '" title="打开游戏目录：' + esc(p.install_dir) + '">打开路径</button>'
        : '') + '</td></tr>';
  }).join('');
}

function showLayerMsg(msg, bad) {
  const el = $('layerRetryMsg');
  if (!el) return;
  el.textContent = msg;
  el.className = 'layer-msg' + (bad ? ' bad' : '');
  clearTimeout(state.layerMsgTimer);
  state.layerMsgTimer = setTimeout(() => { el.textContent = ''; }, 5000);
}

async function doLayerRetry(gameID) {
  if (!DASH.layerRetry) { showLayerMsg('当前环境不支持重试', true); return; }
  const btn = $('layerRetryBtn');
  if (btn) btn.disabled = true;
  showLayerMsg(gameID ? ('正在重试 ' + gameID + ' ...') : '正在重试全部失败任务 ...');
  try {
    const r = await DASH.layerRetry(gameID || undefined);
    if (!r || !r.ok) { showLayerMsg('重试失败：' + apiError(r), true); return; }
    const n = (r.retried != null) ? r.retried : (gameID ? 1 : '全部');
    showLayerMsg('已重试 ' + n + ' 个任务，正在刷新 ...');
    const s = await DASH.refresh();
    if (s) renderSnapshot(s);
  } catch (e) {
    showLayerMsg('重试异常：' + e.message, true);
  } finally {
    if (btn) btn.disabled = false;
  }
}

async function openGamePath(path) {
  if (!DASH.openPath) { showLayerMsg('当前环境不支持打开路径', true); return; }
  try {
    const r = await DASH.openPath(path);
    if (!r || !r.ok) showLayerMsg('打开路径失败：' + apiError(r), true);
    else showLayerMsg('已打开游戏目录');
  } catch (e) {
    showLayerMsg('打开路径异常：' + e.message, true);
  }
}

// ---------- Service status ----------
function renderServices(snap) {
  const eps = (snap.conns && snap.conns.endpoints) || [];
  const tbody = $('serviceTable').querySelector('tbody');
  if (!tbody) return;
  // 与拓扑节点集合对齐：endpoints 中的全部列出，拓扑有但 endpoints 缺失的补一行“未连接/无数据”。
  const byName = {};
  for (const e of eps) byName[e.name] = e;
  const rows = eps.slice();
  for (const n of topoNodes()) {
    if (n.name && !byName[n.name]) rows.push({ name: n.name, missing: true });
  }
  if (!rows.length) {
    tbody.innerHTML = '<tr class="empty-row"><td colspan="7">' + esc(snap.conns_err || '暂无服务端点数据') + '</td></tr>';
    return;
  }
  tbody.innerHTML = rows.map((e) => {
    const name = e.name;
    const disp = tName(name, name);
    const missing = !!e.missing;
    const err = missing ? '未连接/无数据' : (e.error || '');
    return '<tr' + (missing ? ' class="row-missing"' : '') + '>' +
      '<td title="' + esc(name) + '">' + esc(disp) + '<span class="svc-id">' + esc(name) + '</span></td>' +
      '<td><span class="badge ' + (missing ? 'none' : esc(e.status)) + '">' + esc(missing ? '未连接' : (e.status || '-')) + '</span></td>' +
      '<td>' + (missing ? '-' : ((e.latency_ms || 0) + ' ms')) + '</td>' +
      '<td>' + (missing ? '-' : (e.requests || 0)) + '</td>' +
      '<td>' + (missing ? '-' : (e.failures || 0)) + '</td>' +
      '<td>' + (missing ? '-' : esc(fmtTime(e.last_check))) + '</td>' +
      '<td class="err-text' + (err ? ' err-click' : '') + '"' + (err ? ' data-svc="' + esc(name) + '" data-err="' + esc(err) + '" title="' + esc(err) + '（点击查看/复制）"' : '') + '>' + esc(err || '-') + '</td></tr>';
  }).join('');
}

function showServiceError(name, err) {
  showModal({
    title: '错误详情 · ' + tName(name, name),
    body: '<p class="dm-sub">端点 id：<code>' + esc(name) + '</code></p>' +
      '<textarea class="dm-textarea" readonly rows="5">' + esc(err) + '</textarea>',
    note: '错误原因来自 portald /api/connections',
    actions: [
      { label: '复制错误', kind: 'primary', onClick: () => {
        const box = document.querySelector('.dm-textarea');
        if (!box) return;
        try {
          box.select();
          if (navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(err).then(() => {}).catch(() => { document.execCommand('copy'); });
          } else { document.execCommand('copy'); }
        } catch (e) { /* file:// 环境可能禁用剪贴板，保留手动选中 */ }
      } },
      { label: '关闭', onClick: () => {} },
    ],
  });
}

function renderSnapshot(snap) {
  state.snap = snap;
  $('updatedAt').textContent = '数据更新于 ' + fmtTime(snap.updated_at);
  const errs = [snap.conns_err && ('portald: ' + snap.conns_err), snap.machines_err && ('clientmgrd: ' + snap.machines_err), snap.layer_err && ('layer3d: ' + snap.layer_err)].filter(Boolean);
  const s = (snap.conns && snap.conns.summary) || {};
  const onlineM = onlineCount(snap.machines), totalM = (snap.machines || []).length;
  const left = errs.length ? ('数据源异常 — ' + errs.join(' | ')) : '全部数据源正常 · portald / clientmgrd / layer3d';
  $('statusbar').innerHTML =
    '<span class="statusbar-left"' + (errs.length ? ' style="color:var(--red)"' : '') + '>' + esc(left) + '</span>' +
    '<span class="statusbar-right">' +
      '<button class="status-chip" data-status="conns" title="点击查看连接明细">在线连接 ' + esc((s.online || 0) + ' / ' + (s.total || 0)) + '</button>' +
      '<span class="status-dot">·</span>' +
      '<button class="status-chip" data-status="machines" title="点击查看客户机明细">客户机 ' + onlineM + ' / ' + totalM + '</button>' +
    '</span>';
  renderTopology(snap);
  renderMachines(snap);
  renderLayer(snap);
  renderServices(snap);
  renderClientPool();
  renderBigScreen();
}

function setView(v) {
  state.view = v;
  document.querySelectorAll('.tab').forEach((t) => t.classList.toggle('active', Number(t.dataset.view) === v));
  document.querySelectorAll('.view').forEach((el, i) => el.classList.toggle('active', i === v));
  if (v === 4 && !state.groupsLoaded) loadGroups();
}

// ---------- Client groups ----------
function apiError(r) {
  if (!r) return '无响应';
  if (r.error) return r.error;
  if (r.data && r.data.error) return r.data.error;
  return '请求失败';
}

let toastTimer = null;
function flash(msg, bad) {
  const el = $('grpToast');
  if (!el) return;
  el.textContent = msg;
  el.className = 'grp-toast' + (bad ? ' bad' : '');
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 3200);
}

async function loadGroups(selectId) {
  const r = await DASH.api('GET', '/api/groups');
  if (!r || !r.ok) {
    state.groupsLoaded = false;
    $('groupList').innerHTML = '<div class="empty-hint">分组列表加载失败：' + esc(apiError(r)) + '</div>';
    return;
  }
  state.groups = (r.data && r.data.groups) || [];
  state.groupsLoaded = true;
  // 拉全部分组详情：既用于客户机归属标注（避免重复加入），也避免详情页重复请求。
  state.groupDetails = {};
  state.machineGroup = {};
  await Promise.all(state.groups.map(async (g) => {
    const d = await DASH.api('GET', '/api/groups/' + encodeURIComponent(g.id));
    const detail = (d && d.ok && d.data && d.data.group) || g;
    state.groupDetails[String(g.id)] = detail;
  }));
  for (const g of state.groups) {
    const detail = state.groupDetails[String(g.id)] || g;
    for (const m of (detail.members || [])) {
      const mid = memberIdOf(m);
      if (mid != null && mid !== '') state.machineGroup[String(mid)] = g;
    }
  }
  renderGroupList();
  renderClientPool();
  const wanted = selectId || state.selectedGroupId;
  const chosen = (wanted && state.groups.some((g) => g.id === wanted)) ? wanted : (state.groups[0] && state.groups[0].id);
  if (chosen) {
    state.selectedGroupId = chosen;
    state.groupDetail = state.groupDetails[String(chosen)] || null;
    renderGroupDetail();
  } else {
    state.selectedGroupId = null; state.groupDetail = null; renderGroupDetail();
  }
  if (!state.allGames.length) loadGameTree();
}

// 游戏全量根树：来自 portald /api/bootstrap 的 categories，按 id 去重；不依赖是否已加入分组。
async function loadGameTree() {
  const box = $('gameTree');
  if (box) box.innerHTML = '<div class="empty-hint small">游戏树加载中...</div>';
  const r = await DASH.api('GET', '/api/bootstrap');
  if (!r || !r.ok) {
    if (box) box.innerHTML = '<div class="empty-hint small">游戏树加载失败：' + esc(apiError(r)) + '</div>';
    return;
  }
  const cats = (r.data && r.data.categories) || {};
  const byId = {};
  for (const [cat, list] of Object.entries(cats)) {
    for (const gm of (list || [])) {
      const id = gameIdOf(gm);
      if (id == null || id === '') continue;
      if (!byId[String(id)]) byId[String(id)] = { id, name: gameNameOf(gm), category: cat || gm.category || '' };
    }
  }
  state.allGames = Object.values(byId);
  renderGameTree();
  if (state.gameListShowAll) renderGameList();
}

function renderGroupList() {
  const q = ($('grpSearch').value || '').trim().toLowerCase();
  const list = state.groups.filter((g) => String(g.name || '').toLowerCase().includes(q));
  $('groupList').innerHTML = list.length
    ? list.map((g) => {
        const isDefault = g.id === 'all';
        return '<div class="group-item' + (g.id === state.selectedGroupId ? ' selected' : '') + (isDefault ? ' default-group' : '') + '" data-id="' + esc(g.id) + '"' +
          (isDefault ? ' title="默认分组：包含全量游戏，不可删除"' : ' title="拖入客户机可加入该分组"') + '>' +
          '<div class="group-item-name">' + esc(g.name) + (isDefault ? ' <span class="tag-default">默认分组</span>' : '') + '</div>' +
          '<div class="group-item-meta">镜像 ' + esc(g.disk_image || 'default') + '</div>' +
          '<div class="group-item-meta">' + (g.member_count || 0) + ' 成员 · ' + (g.game_count || 0) + ' 游戏</div>' +
          '</div>';
      }).join('')
    : '<div class="empty-hint">' + (q ? '没有匹配的分组' : '暂无分组，点击「新建分组」开始') + '</div>';
}

async function refreshGroup() {
  await loadGroups(state.selectedGroupId);
}

async function saveGames(ids) {
  const seen = {};
  const unique = [];
  for (const id of (ids || []).map(String)) {
    if (id && !seen[id]) { seen[id] = 1; unique.push(id); }
  }
  const r = await DASH.api('POST', '/api/groups/' + encodeURIComponent(state.selectedGroupId) + '/games', { game_ids: unique });
  if (!r || !r.ok) { flash('保存游戏失败：' + apiError(r), true); return; }
  await refreshGroup();
}

function gameIdOf(g) { return g.game_id != null ? g.game_id : (g.id != null ? g.id : g.game); }
function gameNameOf(g) { return g.game_name || g.name || g.game_code || g.game_id || g.id || ''; }
function memberIdOf(m) {
  if (m == null) return undefined;
  if (typeof m === 'string') return m;
  return m.machine_id != null ? m.machine_id : (m.id != null ? m.id : m.machine);
}

function renderGroupDetail() {
  const g = state.groupDetail;
  if (!g) { $('groupDetail').innerHTML = '<div class="empty-hint">从左侧选择一个分组以查看和编辑详情</div>'; renderGameTree(); return; }
  const isDefault = g.id === 'all';
  const members = g.members || [];
  state.gameListQuery = '';
  state.gameListPage = 0;
  $('groupDetail').innerHTML =
    '<div class="detail-head"><h3>' + esc(g.name) + '</h3>' +
      (isDefault ? '<span class="tag-default">默认分组</span>' : '') +
      '<span class="detail-desc">' + esc(g.description || '暂无描述') + '</span></div>' +
    // 三段顺序：成员 → 无盘系统镜像 → 游戏
    '<div class="section-head">成员 <span class="hint">' + members.length + ' 台客户机 · 可拖入客户机池中的机器</span></div>' +
    '<div class="member-drop-zone" id="memberDropZone">' +
      (members.length
        ? '<ul class="member-list" id="memberList">' + members.map((m) => {
            const mid = memberIdOf(m);
            return '<li class="member-item"><span class="member-id">' + esc(mid) + '</span>' +
              '<button class="btn-mini member-leave" data-machine="' + esc(mid) + '">退出分组</button></li>';
          }).join('') + '</ul>'
        : '<div class="empty-hint small">暂无成员，可从左侧客户机池拖入</div>') +
    '</div>' +
    '<div class="join-row"><input id="joinMachineId" class="grp-input" placeholder="输入客户机机器名" />' +
      '<button id="joinBtn" class="btn-primary">加入分组</button></div>' +
    '<div class="section-head">无盘系统镜像</div>' +
    '<div class="detail-row"><label for="grpImageInput">镜像文件</label>' +
      '<input id="grpImageInput" class="grp-input" value="' + esc(g.disk_image || 'default') + '" placeholder="例如 win10-x64.vhd" />' +
      '<button id="grpImageSave" class="btn-primary">保存</button></div>' +
    '<div class="section-head">游戏 <span class="hint" id="gameListHint">' +
      (state.gameListShowAll ? '全部游戏去重 · 搜索 / 分页 · 点击加入' : '仅显示从左侧游戏树拖入的游戏') + '</span></div>' +
    (state.gameListShowAll
      ? '<div class="grp-search-row"><input id="gameListSearch" class="grp-input" placeholder="搜索游戏名称 / 分类..." />' +
        '<button id="gameListSearchBtn" class="btn-ghost">搜索</button>' +
        '<button id="gameListAllBtn" class="btn-ghost">仅看已拖入</button></div>'
      : '<div class="grp-search-row"><span class="hint">已拖入 ' + (g.games || []).length + ' 款，全部游戏可在「显示全部」中查看</span>' +
        '<button id="gameListAllBtn" class="btn-ghost">显示全部游戏</button></div>') +
    '<div id="gameListWrap"></div>' +
    '<p class="note">提示：一个客户机只能属于一个分组，加入新分组会自动从原分组移出。' +
      (isDefault ? '默认分组不可删除，镜像可编辑。' : '') + '</p>';
  bindGroupDetailEvents();
  renderGameList();
  renderGameTree();
}

const GAME_PAGE_SIZE = 20;
const CAT_PAGE_SIZE = 6;

function pageBar(page, pages, kind, cat) {
  if (pages <= 1) return '';
  return '<div class="tree-pager" data-pager="' + kind + '"' + (cat ? ' data-cat="' + esc(cat) + '"' : '') + '>' +
    '<button data-step="-1"' + (page === 0 ? ' disabled' : '') + '>上一页</button>' +
    '<span>' + (page + 1) + ' / ' + pages + '</span>' +
    '<button data-step="1"' + (page >= pages - 1 ? ' disabled' : '') + '>下一页</button></div>';
}

function gameInCurrentGroup(id) {
  return ((state.groupDetail && state.groupDetail.games) || []).some((gm) => String(gameIdOf(gm)) === String(id));
}

// 组内游戏：默认显示从左侧游戏树拖入的组内游戏；「显示全部」切换到全量去重游戏池。
function renderGameList() {
  const box = $('gameListWrap');
  if (!box) return;
  const showAll = !!state.gameListShowAll;
  const seen = {};
  const source = showAll
    ? state.allGames.map((gm) => ({ id: gm.id, name: gm.name, category: gm.category }))
    : ((state.groupDetail && state.groupDetail.games) || []);
  const games = source.filter((gm) => {
    const id = String(gameIdOf(gm));
    if (!id || seen[id]) return false;
    seen[id] = 1;
    return true;
  });
  const q = (state.gameListQuery || '').trim().toLowerCase();
  const filtered = q ? games.filter((gm) =>
    String(gameNameOf(gm)).toLowerCase().includes(q) || String(gm.category || '').toLowerCase().includes(q)) : games;
  const pages = Math.max(1, Math.ceil(filtered.length / GAME_PAGE_SIZE));
  if (state.gameListPage >= pages) state.gameListPage = 0;
  const shown = filtered.slice(state.gameListPage * GAME_PAGE_SIZE, (state.gameListPage + 1) * GAME_PAGE_SIZE);
  let html = shown.length
    ? '<ul class="game-list" id="gameList">' + shown.map((gm) => {
        const gid = gameIdOf(gm);
        const added = gameInCurrentGroup(gid);
        return '<li class="game-item' + (showAll && !added ? ' not-added' : '') + '"' +
          (showAll ? '' : ' draggable="true"') + ' data-game-id="' + esc(gid) + '">' +
          (showAll ? '<span class="drag-handle">·</span>' : '<span class="drag-handle">::</span>') +
          '<span class="game-name">' + esc(gameNameOf(gm)) + '</span>' +
          '<span class="game-cat">' + esc(gm.category || '') + '</span>' +
          (showAll
            ? (added ? '<button class="btn-mini game-remove" data-game-id="' + esc(gid) + '">移除</button>'
                     : '<button class="btn-mini game-add" data-game-id="' + esc(gid) + '">加入</button>')
            : '<button class="btn-mini game-remove" data-game-id="' + esc(gid) + '">移除</button>') + '</li>';
      }).join('') + '</ul>'
    : '<div class="empty-hint small">' + (q ? '没有匹配的游戏' : (showAll ? '游戏池暂无游戏' : '该分组还没有游戏，可从左侧游戏树拖入')) + '</div>';
  html += pageBar(state.gameListPage, pages, 'list');
  box.innerHTML = html;
  const hint = $('gameListHint');
  if (hint) hint.textContent = showAll
    ? '全部游戏去重 ' + games.length + ' 款 · 搜索 / 分页 · 点击加入'
    : '仅显示从左侧游戏树拖入的游戏';
  bindGameListEvents();
}

// 左侧客户机池：全部 snap.machines，可拖拽；已入组标注所在组名。
function renderClientPool() {
  const box = $('clientPool');
  if (!box || state.dragMachine) return; // 拖拽中不要重建 DOM，避免 drag 中断
  const machines = (state.snap && state.snap.machines) || [];
  const q = ($('clientPoolSearch') ? $('clientPoolSearch').value || '' : '').trim().toLowerCase();
  const list = machines.filter((m) => !q || String(m.id).toLowerCase().includes(q) || String(m.ip || '').toLowerCase().includes(q));
  const countEl = $('clientPoolCount');
  if (countEl) countEl.textContent = list.length + ' / ' + machines.length;
  if (!list.length) {
    box.innerHTML = '<div class="empty-hint small">' + (machines.length ? '没有匹配的客户机' : ((state.snap && state.snap.machines_err) || '暂无客户机数据')) + '</div>';
    return;
  }
  box.innerHTML = list.slice().sort((a, b) => String(a.id).localeCompare(String(b.id))).map((m) => {
    const grp = state.machineGroup[String(m.id)];
    return '<div class="client-chip' + (grp ? ' grouped' : '') + '" draggable="true" data-machine="' + esc(m.id) + '"' +
      ' title="' + esc(m.id) + (grp ? ' 已加入：' + esc(grp.name) : ' 拖入分组即可加入') + '">' +
      '<div class="client-chip-top"><span class="client-id">' + esc(m.id) + '</span>' +
      '<span class="badge ' + esc(m.status) + '">' + esc(m.status) + '</span></div>' +
      '<div class="client-chip-bottom"><span class="client-ip">' + esc(m.ip || '-') + '</span>' +
      (grp ? '<span class="client-group">' + esc(grp.name) + '</span>' : '<span class="client-free">未分组</span>') + '</div>' +
      '</div>';
  }).join('');
}

async function joinMachine(machineID, groupID) {
  const mid = String(machineID || '').trim();
  if (!mid) return;
  const cur = state.machineGroup[mid];
  if (cur && String(cur.id) === String(groupID)) { flash(mid + ' 已在「' + cur.name + '」中'); return; }
  const r = await DASH.api('POST', '/api/groups/' + encodeURIComponent(groupID) + '/join', { machine_id: mid });
  if (!r || !r.ok) { flash('加入失败：' + apiError(r), true); return; }
  await refreshGroup();
  flash(mid + ' 已加入分组（一个客户机只能属于一个分组）');
}

// 游戏分组树：根「全部游戏」+ 分类节点 + 游戏；已加入当前分组的显示灰色。
function renderGameTree() {
  const box = $('gameTree');
  if (!box) return;
  if (!state.allGames.length) { box.innerHTML = '<div class="empty-hint small">游戏树加载中...</div>'; return; }
  const q = (state.gameTreeQuery || '').trim().toLowerCase();
  const all = state.allGames.filter((gm) => !q ||
    String(gameNameOf(gm)).toLowerCase().includes(q) || String(gm.category || '').toLowerCase().includes(q));
  const cats = {};
  for (const gm of all) { const c = gm.category || '未分类'; (cats[c] = cats[c] || []).push(gm); }
  const names = Object.keys(cats).sort((a, b) => a.localeCompare(b, 'zh-CN'));
  const catPages = Math.max(1, Math.ceil(names.length / CAT_PAGE_SIZE));
  if (state.gameTreePage >= catPages) state.gameTreePage = 0;
  const shownCats = names.slice(state.gameTreePage * CAT_PAGE_SIZE, (state.gameTreePage + 1) * CAT_PAGE_SIZE);
  const allAdded = all.length > 0 && all.every((gm) => gameInCurrentGroup(gm.id));
  let html = '<div class="tree-node tree-root' + (allAdded ? ' added' : '') + '" draggable="true" data-tree-kind="all" title="拖动可把全部游戏加入分组">' +
    '<span class="tree-icon">▣</span><b>全部游戏</b><span class="tree-count">' + all.length + '</span><span class="tree-hint">整树拖入分组</span></div>';
  for (const c of shownCats) {
    const games = cats[c];
    const open = !!state.gameTreeOpen[c];
    const catAdded = games.length > 0 && games.every((gm) => gameInCurrentGroup(gm.id));
    html += '<div class="tree-node tree-cat' + (catAdded ? ' added' : '') + '" draggable="true" data-tree-kind="cat" data-cat="' + esc(c) + '">' +
      '<span class="tree-toggle">' + (open ? '▾' : '▸') + '</span><b>' + esc(c) + '</b><span class="tree-count">' + games.length + '</span>' +
      '<span class="tree-hint">拖入=整组加入</span></div>';
    if (open) {
      const gp = state.gameTreeGamePage[c] || 0;
      const gpages = Math.max(1, Math.ceil(games.length / GAME_PAGE_SIZE));
      const shownGames = games.slice(gp * GAME_PAGE_SIZE, (gp + 1) * GAME_PAGE_SIZE);
      html += '<div class="tree-children">' + shownGames.map((gm) => {
        const added = gameInCurrentGroup(gm.id);
        return '<div class="tree-game' + (added ? ' added' : '') + '" draggable="true" data-game-id="' + esc(gm.id) + '" title="' + (added ? '已加入当前分组' : '点击或拖入分组') + '">' +
          '<span class="tree-leaf">·</span>' + esc(gameNameOf(gm)) + '</div>';
      }).join('') + '</div>' + pageBar(gp, gpages, 'game', c);
    }
  }
  html += pageBar(state.gameTreePage, catPages, 'cat');
  box.innerHTML = html;
}

function onTreeClick(e) {
  const btn = e.target.closest('.tree-pager button');
  if (btn) {
    const bar = btn.closest('.tree-pager');
    const step = Number(btn.dataset.step);
    if (bar.dataset.pager === 'cat') state.gameTreePage = Math.max(0, state.gameTreePage + step);
    else if (bar.dataset.pager === 'game') {
      const c = bar.dataset.cat;
      state.gameTreeGamePage[c] = Math.max(0, (state.gameTreeGamePage[c] || 0) + step);
    } else state.gameListPage = Math.max(0, state.gameListPage + step);
    renderGameTree();
    renderGameList();
    return;
  }
  const cat = e.target.closest('.tree-cat');
  if (cat) { const c = cat.dataset.cat; state.gameTreeOpen[c] = !state.gameTreeOpen[c]; renderGameTree(); return; }
  const gm = e.target.closest('.tree-game');
  if (gm) addGame(gm.dataset.gameId, gm.textContent.trim());
}

function onTreeDragStart(e) {
  const root = e.target.closest('[data-tree-kind]');
  const gm = e.target.closest('.tree-game');
  if (root) {
    const ids = root.dataset.treeKind === 'all'
      ? state.allGames.map((g) => g.id)
      : state.allGames.filter((g) => (g.category || '未分类') === root.dataset.cat).map((g) => g.id);
    if (!ids.length) return;
    state.dragGame = { ids, from: 'tree', name: root.dataset.treeKind === 'all' ? '全部游戏' : root.dataset.cat };
  } else if (gm) {
    state.dragGame = { ids: [gm.dataset.gameId], from: 'tree', name: gm.textContent.trim() };
  }
  if (state.dragGame) {
    e.dataTransfer.setData('text/plain', state.dragGame.name);
    e.dataTransfer.effectAllowed = 'copy';
  }
}

async function addGamesToGroup(ids, groupID, label) {
  const list = (ids || []).map(String).filter(Boolean);
  if (!list.length || !groupID) return;
  const detail = state.groupDetails[String(groupID)] || {};
  const seen = {};
  const merged = [];
  for (const id of ((detail.games || []).map(gameIdOf).map(String)).concat(list)) {
    if (!id || seen[id]) continue;
    seen[id] = 1;
    merged.push(id);
  }
  const r = await DASH.api('POST', '/api/groups/' + encodeURIComponent(groupID) + '/games', { game_ids: merged });
  if (!r || !r.ok) { flash('加入失败：' + apiError(r), true); return; }
  await refreshGroup();
  flash('已加入 ' + list.length + ' 款游戏' + (label ? '：' + label : ''));
}

function addGame(id, name) {
  if (!id) return;
  if (gameInCurrentGroup(id)) { flash('该游戏已在分组中', true); return; }
  addGamesToGroup([id], state.selectedGroupId, name);
}

function bindGameListEvents() {
  const box = $('gameListWrap');
  if (!box) return;
  // 移除：基于完整游戏列表操作，避免过滤/截断后丢失未显示的游戏。
  box.querySelectorAll('.game-remove').forEach((b) => b.addEventListener('click', () => {
    const id = b.dataset.gameId;
    const ids = ((state.groupDetail && state.groupDetail.games) || []).map(gameIdOf).filter((x) => String(x) !== String(id));
    saveGames(ids).then(() => flash('已移除游戏'));
  }));
  // 全量视图：按 id 加入，重复由后端/前端共同去重。
  box.querySelectorAll('.game-add').forEach((b) => b.addEventListener('click', () => {
    const gm = state.allGames.find((g) => String(g.id) === String(b.dataset.gameId));
    addGame(b.dataset.gameId, gm ? gm.name : b.dataset.gameId);
  }));
  const gl = $('gameList');
  if (gl) {
    gl.querySelectorAll('.game-item').forEach((li) => {
      li.addEventListener('dragstart', (e) => {
        state.dragGame = { ids: [li.dataset.gameId], from: 'list' };
        li.classList.add('dragging');
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', li.dataset.gameId);
      });
      li.addEventListener('dragend', () => li.classList.remove('dragging'));
      li.addEventListener('dragover', (e) => e.preventDefault());
      li.addEventListener('drop', (e) => {
        e.preventDefault();
        const drag = state.dragGame;
        state.dragGame = null;
        if (!drag) return;
        // 在完整列表上重排 / 插入，显示过滤/分页不影响数据；整组拖入时按 id 去重。
        const ids = ((state.groupDetail && state.groupDetail.games) || []).map(gameIdOf).map(String);
        const dragIds = (drag.ids || [drag.id]).map(String);
        const target = li.dataset.gameId;
        const to = ids.findIndex((x) => String(x) === String(target));
        if (drag.from === 'list') {
          const from = ids.findIndex((x) => String(x) === String(dragIds[0]));
          if (from < 0 || to < 0 || from === to) return;
          ids.splice(from, 1);
          ids.splice(to, 0, dragIds[0]);
        } else {
          const fresh = dragIds.filter((id) => id && !ids.some((x) => String(x) === id));
          if (!fresh.length) return;
          ids.splice(to < 0 ? ids.length : to, 0, ...fresh);
        }
        saveGames(ids).then(() => flash('游戏已加入或顺序已保存'));
      });
    });
  }
}

function bindGroupDetailEvents() {
  const save = $('grpImageSave');
  if (save) save.addEventListener('click', async () => {
    const g = state.groupDetail;
    const r = await DASH.api('PUT', '/api/groups/' + encodeURIComponent(state.selectedGroupId), {
      name: g.name, disk_image: $('grpImageInput').value || 'default', description: g.description || '',
    });
    if (!r || !r.ok) { flash('保存失败：' + apiError(r), true); return; }
    await refreshGroup();
    flash('镜像已保存');
  });

  document.querySelectorAll('.member-leave').forEach((b) => b.addEventListener('click', async () => {
    const mid = b.dataset.machine;
    const r = await DASH.api('POST', '/api/groups/' + encodeURIComponent(state.selectedGroupId) + '/leave', { machine_id: mid });
    if (!r || !r.ok) { flash('退出分组失败：' + apiError(r), true); return; }
    await refreshGroup();
    flash(mid + ' 已退出分组');
  }));

  const join = $('joinBtn');
  if (join) join.addEventListener('click', async () => {
    const input = $('joinMachineId');
    joinMachine(input.value, state.selectedGroupId);
    input.value = '';
  });

  const doListSearch = () => {
    state.gameListQuery = ($('gameListSearch').value || '').trim();
    state.gameListPage = 0;
    renderGameList();
  };
  if ($('gameListSearch')) {
    $('gameListSearch').addEventListener('input', doListSearch);
    $('gameListSearchBtn').addEventListener('click', doListSearch);
  }
  const allBtn = $('gameListAllBtn');
  if (allBtn) allBtn.addEventListener('click', () => {
    state.gameListShowAll = !state.gameListShowAll;
    state.gameListPage = 0;
    state.gameListQuery = '';
    const input = $('gameListSearch');
    if (input) input.value = '';
    renderGroupDetail();
  });
  // 游戏树拖到组内游戏列表空白处 -> 加入当前分组（拖到具体条目上走排序插入）。
  const detail = $('groupDetail');
  detail.addEventListener('dragover', (e) => {
    const wrap = e.target.closest('#gameListWrap');
    if (!wrap || !state.dragGame || e.target.closest('.game-item')) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'copy';
    wrap.classList.add('drop-active');
  });
  detail.addEventListener('dragleave', (e) => {
    const wrap = e.target.closest('#gameListWrap');
    if (wrap) wrap.classList.remove('drop-active');
  });
  detail.addEventListener('drop', (e) => {
    const wrap = e.target.closest('#gameListWrap');
    if (!wrap || e.target.closest('.game-item')) return;
    e.preventDefault();
    wrap.classList.remove('drop-active');
    const drag = state.dragGame;
    state.dragGame = null;
    if (drag) addGamesToGroup(drag.ids, state.selectedGroupId, drag.name);
  });
}

function bindGroupList() {
  $('grpSearch').addEventListener('input', renderGroupList);
  $('grpSearchBtn').addEventListener('click', renderGroupList);
  $('grpNewBtn').addEventListener('click', () => { $('grpCreateForm').hidden = false; $('newGroupName').focus(); });
  $('newGroupCancel').addEventListener('click', () => { $('grpCreateForm').hidden = true; $('grpCreateForm').reset(); });
  $('grpCreateForm').addEventListener('submit', async (e) => {
    e.preventDefault();
    const name = ($('newGroupName').value || '').trim();
    if (!name) { flash('请输入分组名称', true); return; }
    const r = await DASH.api('POST', '/api/groups', {
      name, disk_image: ($('newGroupImage').value || '').trim(), description: ($('newGroupDesc').value || '').trim(),
    });
    if (!r || !r.ok) { flash('新建分组失败：' + apiError(r), true); return; }
    $('grpCreateForm').reset();
    $('grpCreateForm').hidden = true;
    const id = r.data && r.data.group && r.data.group.id;
    state.selectedGroupId = id || null;
    await loadGroups(id);
    flash('分组已创建');
  });
  $('groupList').addEventListener('click', (e) => {
    const item = e.target.closest('.group-item');
    if (!item) return;
    state.selectedGroupId = item.dataset.id;
    state.groupDetail = state.groupDetails[String(item.dataset.id)] || null;
    state.gameListShowAll = false;
    renderGroupList();
    renderGroupDetail();
  });

  // 客户机池：搜索 + 拖拽（dragstart 委托，条目每次快照都会被重建）。
  const clientSearch = $('clientPoolSearch');
  if (clientSearch) clientSearch.addEventListener('input', renderClientPool);
  const pool = $('clientPool');
  pool.addEventListener('dragstart', (e) => {
    const chip = e.target.closest('.client-chip');
    if (!chip) return;
    state.dragMachine = { id: chip.dataset.machine };
    e.dataTransfer.setData('text/plain', chip.dataset.machine);
    e.dataTransfer.effectAllowed = 'copy';
  });
  pool.addEventListener('dragend', () => { state.dragMachine = null; });

  // 拖到分组列表项 -> 加入该分组。
  const gl = $('groupList');
  gl.addEventListener('dragover', (e) => {
    const item = e.target.closest('.group-item');
    if (!item || (!state.dragMachine && !state.dragGame)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'copy';
    item.classList.add('drop-target');
  });
  gl.addEventListener('dragleave', (e) => {
    const item = e.target.closest('.group-item');
    if (item) item.classList.remove('drop-target');
  });
  gl.addEventListener('drop', (e) => {
    const item = e.target.closest('.group-item');
    if (!item) return;
    e.preventDefault();
    item.classList.remove('drop-target');
    const machine = state.dragMachine;
    const game = state.dragGame;
    state.dragMachine = null;
    state.dragGame = null;
    if (machine) joinMachine(machine.id, item.dataset.id);
    if (game) addGamesToGroup(game.ids, item.dataset.id, game.name);
  });

  // 拖到详情成员区 -> 加入当前分组。
  const detail = $('groupDetail');
  detail.addEventListener('dragover', (e) => {
    const zone = e.target.closest('#memberDropZone');
    if (!zone || !state.dragMachine) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'copy';
    zone.classList.add('drop-active');
  });
  detail.addEventListener('dragleave', (e) => {
    const zone = e.target.closest('#memberDropZone');
    if (zone) zone.classList.remove('drop-active');
  });
  detail.addEventListener('drop', (e) => {
    const zone = e.target.closest('#memberDropZone');
    if (!zone) return;
    e.preventDefault();
    zone.classList.remove('drop-active');
    const drag = state.dragMachine;
    state.dragMachine = null;
    if (drag && state.selectedGroupId) joinMachine(drag.id, state.selectedGroupId);
  });
}

// 游戏树面板：静态容器，事件只绑定一次；分隔条上下拖动调整客户机池 / 游戏树高度。
function bindGameTreePanel() {
  const doTreeSearch = () => {
    const input = $('gameTreeSearch');
    if (!input) return;
    state.gameTreeQuery = (input.value || '').trim();
    state.gameTreePage = 0;
    renderGameTree();
  };
  if ($('gameTreeSearch')) {
    $('gameTreeSearch').addEventListener('input', doTreeSearch);
    $('gameTreeSearchBtn').addEventListener('click', doTreeSearch);
  }
  const tree = $('gameTree');
  if (tree) {
    tree.addEventListener('click', onTreeClick);
    tree.addEventListener('dragstart', onTreeDragStart);
    tree.addEventListener('dragend', () => { state.dragGame = null; });
  }

  const splitter = $('grpSplitter');
  const pool = $('clientPool');
  if (!splitter || !pool || !tree) return;
  const KEY = 'netbar.grp.split';
  const applyGrow = (a, b) => {
    pool.style.flex = '1 1 0';
    tree.style.flex = '1 1 0';
    pool.style.flexGrow = String(a);
    tree.style.flexGrow = String(b);
  };
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) || 'null');
    if (Array.isArray(saved) && saved.length === 2 && saved[0] > 0 && saved[1] > 0) applyGrow(saved[0], saved[1]);
  } catch (e) { /* 忽略损坏的本地布局 */ }
  let dragging = false;
  let startY = 0;
  let growA = 1;
  let growB = 1;
  splitter.addEventListener('pointerdown', (e) => {
    e.preventDefault();
    dragging = true;
    startY = e.clientY;
    growA = parseFloat(pool.style.flexGrow) || 1;
    growB = parseFloat(tree.style.flexGrow) || 1;
    splitter.setPointerCapture(e.pointerId);
    document.body.style.cursor = 'row-resize';
    document.body.style.userSelect = 'none';
  });
  splitter.addEventListener('pointermove', (e) => {
    if (!dragging) return;
    const total = pool.getBoundingClientRect().height + tree.getBoundingClientRect().height;
    if (total <= 0) return;
    const delta = (e.clientY - startY) / total * (growA + growB);
    applyGrow(Math.max(0.2, growA + delta), Math.max(0.2, growB - delta));
  });
  const stop = (e) => {
    if (!dragging) return;
    dragging = false;
    try { splitter.releasePointerCapture(e.pointerId); } catch (err) { /* 指针已释放 */ }
    document.body.style.cursor = '';
    document.body.style.userSelect = '';
    try { localStorage.setItem(KEY, JSON.stringify([parseFloat(pool.style.flexGrow) || 1, parseFloat(tree.style.flexGrow) || 1])); } catch (err) { /* 忽略存储失败 */ }
  };
  splitter.addEventListener('pointerup', stop);
  splitter.addEventListener('pointercancel', stop);
}

// ---------- 通用详情弹窗 ----------
function showModal(opts) {
  $('dmTitle').textContent = opts.title || '详情';
  $('dmBody').innerHTML = opts.body || '';
  $('dmNote').textContent = opts.note || '';
  state.modalHandlers = (opts.actions || []).map((a) => a.onClick);
  $('dmActions').innerHTML = (opts.actions || []).map((a, i) =>
    '<button class="' + (a.kind === 'primary' ? 'modal-ok' : 'btn-ghost') + '" data-dm="' + i + '">' + esc(a.label) + '</button>').join('');
  $('dataModal').hidden = false;
  const first = $('dmActions').querySelector('button') || $('dmClose');
  first.focus();
}
function hideModal() { $('dataModal').hidden = true; }

function detailTable(headers, rows) {
  return '<table class="data-table detail-table"><thead><tr>' +
    headers.map((h) => '<th>' + esc(h) + '</th>').join('') +
    '</tr></thead><tbody>' + rows.join('') + '</tbody></table>';
}

// 状态栏「在线连接」：所有 endpoint 明细 + 跳转服务状态。
function openConnsModal() {
  const eps = (state.snap && state.snap.conns && state.snap.conns.endpoints) || [];
  const rows = eps.length
    ? eps.map((e) => '<tr><td title="' + esc(e.name) + '">' + esc(tName(e.name, e.name)) + '</td>' +
        '<td><span class="badge ' + esc(e.status) + '">' + esc(e.status || '-') + '</span></td>' +
        '<td>' + (e.latency_ms || 0) + ' ms</td><td>' + (e.requests || 0) + '</td></tr>')
    : ['<tr class="empty-row"><td colspan="4">暂无连接数据</td></tr>'];
  showModal({
    title: '在线连接明细',
    body: detailTable(['名称', '状态', '延迟', '请求数'], rows),
    note: '数据来源：portald /api/connections',
    actions: [
      { label: '查看服务状态', kind: 'primary', onClick: () => setView(3) },
      { label: '关闭', onClick: () => {} },
    ],
  });
}

// 状态栏「客户机在线」：snap.machines 明细 + 跳转客户机列表。
function openMachinesModal() {
  const machines = (state.snap && state.snap.machines) || [];
  const rows = machines.length
    ? machines.slice().sort((a, b) => String(a.id).localeCompare(String(b.id))).map((m) =>
        '<tr><td>' + esc(m.id) + '</td><td>' + esc(m.ip || '-') + '</td>' +
        '<td><span class="badge ' + esc(m.status) + '">' + esc(m.status) + '</span></td>' +
        '<td>' + esc(fmtTime(m.last_heartbeat)) + '</td></tr>')
    : ['<tr class="empty-row"><td colspan="4">暂无客户机数据</td></tr>'];
  showModal({
    title: '客户机明细',
    body: detailTable(['客户机', 'IP', '状态', '最近心跳'], rows),
    note: '数据来源：clientmgrd /api/machines',
    actions: [
      { label: '查看客户机列表', kind: 'primary', onClick: () => setView(1) },
      { label: '关闭', onClick: () => {} },
    ],
  });
}

// 顶部「失败请求」卡片：列出所有 failures>0 的 endpoint。
function openFailuresModal() {
  const eps = (state.snap && state.snap.conns && state.snap.conns.endpoints) || [];
  const failed = eps.filter((e) => Number(e.failures) > 0);
  const rows = failed.length
    ? failed.map((e) => '<tr><td title="' + esc(e.name) + '">' + esc(tName(e.name, e.name)) + '</td>' +
        '<td class="v-bad">' + Number(e.failures) + '</td><td class="err-text">' + esc(e.error || '-') + '</td></tr>')
    : ['<tr class="empty-row"><td colspan="3">当前无失败请求</td></tr>'];
  showModal({
    title: '失败请求明细',
    body: detailTable(['名称', '失败数', '原因'], rows),
    note: '共 ' + failed.length + ' 个端点存在失败请求',
    actions: [{ label: '关闭', kind: 'primary', onClick: () => {} }],
  });
}

function applyLang() {
  const html = '<span class="' + (state.lang === 'zh' ? 'on' : '') + '">中</span>' +
    '<span class="sep">/</span><span class="' + (state.lang === 'en' ? 'on' : '') + '">EN</span>';
  if ($('langBtn')) $('langBtn').innerHTML = html;
  if ($('serviceLangBtn')) $('serviceLangBtn').innerHTML = html;
  if (state.snap) { renderTopology(state.snap); renderServices(state.snap); }
}

// ---------- About / product info modal ----------
function bindAbout() {
  const modal = $('aboutModal');
  const open = () => { modal.hidden = false; $('aboutClose').focus(); };
  const close = () => { modal.hidden = true; $('infoBtn').focus(); };
  $('infoBtn').addEventListener('click', open);
  $('aboutClose').addEventListener('click', close);
  $('aboutOk').addEventListener('click', close);
  modal.addEventListener('click', (e) => { if (e.target === modal) close(); });
  const site = $('siteLink');
  if (site) site.addEventListener('click', (e) => {
    e.preventDefault();
    if (DASH.openExternal) DASH.openExternal(site.href);
  });
}

function bindEvents() {
  bindAbout();
  bindGroupList();
  bindGameTreePanel();

  const toggleLang = () => { state.lang = state.lang === 'zh' ? 'en' : 'zh'; applyLang(); };
  $('langBtn').addEventListener('click', toggleLang);
  $('serviceLangBtn').addEventListener('click', toggleLang);

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (state.bigScreen) toggleBigScreen(false);
      else if (!$('dataModal').hidden) hideModal();
      else if (!$('aboutModal').hidden) $('aboutClose').click();
    }
  });

  // 状态栏两个可点击指标。
  $('statusbar').addEventListener('click', (e) => {
    const chip = e.target.closest('[data-status]');
    if (!chip) return;
    if (chip.dataset.status === 'conns') openConnsModal();
    else if (chip.dataset.status === 'machines') openMachinesModal();
  });

  // 通用详情弹窗。
  $('dmClose').addEventListener('click', hideModal);
  $('dataModal').addEventListener('click', (e) => { if (e.target === $('dataModal')) hideModal(); });
  $('dmActions').addEventListener('click', (e) => {
    const b = e.target.closest('[data-dm]');
    if (!b) return;
    const fn = state.modalHandlers[Number(b.dataset.dm)];
    hideModal();
    if (fn) fn();
  });

  // 服务状态错误列：点击展开完整原因 / 复制。
  $('serviceTable').addEventListener('click', (e) => {
    const cell = e.target.closest('.err-click');
    if (cell) showServiceError(cell.dataset.svc, cell.dataset.err);
  });

  // layer3 重试：全部 / 单游戏。
  $('layerRetryBtn').addEventListener('click', () => doLayerRetry());
  $('layerTable').addEventListener('click', (e) => {
    const b = e.target.closest('.layer-retry');
    if (b) { doLayerRetry(b.dataset.gameId); return; }
    const p = e.target.closest('.layer-open');
    if (p) openGamePath(p.dataset.path);
  });

  document.querySelectorAll('[data-win]').forEach((b) => b.addEventListener('click', () => {
    DASH.win(b.dataset.win).then((r) => {
      if (b.dataset.win === 'maximize' && r && r.maximized !== undefined) b.title = r.maximized ? '还原' : '最大化';
    });
  }));
  $('bigScreenBtn').addEventListener('click', () => toggleBigScreen(true));
  $('bsExit').addEventListener('click', () => toggleBigScreen(false));
  $('bsGrid').addEventListener('click', (e) => {
    const panel = e.target.closest('.bs-panel');
    if (!panel) return;
    const v = Number(panel.dataset.bsView);
    toggleBigScreen(false);
    setView(v);
  });

  document.querySelectorAll('.tab').forEach((t) => t.addEventListener('click', () => setView(Number(t.dataset.view))));
  $('refreshBtn').addEventListener('click', async () => { const s = await DASH.refresh(); if (s) renderSnapshot(s); });
  document.addEventListener('keydown', (e) => {
    if (['1', '2', '3', '4', '5'].includes(e.key)) setView(Number(e.key) - 1);
  });
}

async function maybeSnapshot() {
  if (!state.cfg || !state.cfg.snapshot) return;
  await new Promise((r) => setTimeout(r, 300));
  await DASH.snapshotReady(state.cfg.snapshot);
}

async function main() {
  state.cfg = await DASH.config();
  state.gameListShowAll = !!state.cfg.gamesAll;
  try { state.translations = (await DASH.translations()) || {}; } catch (e) { state.translations = {}; }
  setView(Number(state.cfg.view) || 0);
  if (state.cfg.bigscreen) await toggleBigScreen(true);
  applyLang();
  bindEvents();
  DASH.onSnapshot((snap) => {
    renderSnapshot(snap);
    maybeSnapshot();
  });
}

main().catch((e) => { $('statusbar').textContent = '界面初始化失败：' + e.message; });
