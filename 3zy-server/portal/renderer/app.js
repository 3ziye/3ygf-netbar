// Dashboard rendering logic: data is pushed after the main process polls; four views switch for display.
'use strict';

const DASH = window.dash;
const $ = (id) => document.getElementById(id);

const VIEW_NAMES = ['连接拓扑', '客户机列表', 'layer3 P2P', '服务状态'];
const state = { view: 0, snap: null, cfg: null };

function esc(s) { return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])); }
function fmtTime(s) { if (!s) return '-'; const d = new Date(s); return isNaN(d.getTime()) ? s : d.toLocaleTimeString('zh-CN', { hour12: false }); }
function fmtBytes(n) { n = Number(n || 0); if (n >= 1 << 30) return (n / (1 << 30)).toFixed(1) + ' GB'; if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + ' MB'; if (n >= 1 << 10) return (n / (1 << 10)).toFixed(1) + ' KB'; return n + ' B'; }
function onlineCount(machines) { return (machines || []).filter((m) => m && m.status === 'online').length; }
function badStatus(status) { return status === 'up' || status === 'online' || status === 'done'; }

function metric(label, value, kind) {
  return '<div class="metric"><div class="metric-label">' + esc(label) + '</div>' +
    '<div class="metric-value v-' + (kind || 'neutral') + '">' + esc(value) + '</div></div>';
}

function renderCards(html, cards) { $(html).innerHTML = cards.map((c) => metric(c[0], c[1], c[2])).join(''); }

// ---------- Connection topology ----------
function renderTopology(snap) {
  const conns = snap.conns;
  if (!conns) {
    $('topoCards').innerHTML = '';
    $('topoSvg').innerHTML = '<text x="580" y="270" text-anchor="middle" class="section-title">连接状态不可用：' + esc(snap.conns_err || 'portald 未响应') + '</text>';
    return;
  }
  const s = conns.summary || {};
  const onlineM = onlineCount(snap.machines), totalM = (snap.machines || []).length;
  renderCards('topoCards', [
    ['在线连接', (s.online || 0) + ' / ' + (s.total || 0), (s.offline || 0) > 0 ? 'warn' : 'good'],
    ['累计 HTTP 请求', String(s.requests || 0), 'neutral'],
    ['失败请求', String(s.failures || 0), (s.failures || 0) > 0 ? 'bad' : 'good'],
    ['客户机在线', onlineM + ' / ' + totalM, onlineM < totalM ? 'warn' : 'good'],
  ]);

  const eps = {};
  for (const e of (conns.endpoints || [])) eps[e.name] = e;
  const mapStatus = (name) => eps[name] ? (eps[name].status || '') : '';
  const latency = (name) => eps[name] ? (eps[name].latency_ms || 0) + 'ms' : '';

  const nodes = [
    { id: 'idc', label: 'IDC', sub: '上游 · HTTP', x: 50, y: 150, w: 150, h: 46, name: 'idc' },
    { id: 'diskless', label: 'disklessd', sub: 'C++ · 反向调用', x: 50, y: 232, w: 150, h: 46, name: 'disklessd' },
    { id: 'guard', label: 'guardiand', sub: '顾客机守护 · 入站', x: 50, y: 388, w: 150, h: 46, name: 'guardiand' },
    { id: 'ui', label: 'NetBarUI', sub: '本机 19100', x: 50, y: 460, w: 150, h: 46, name: '' },
    { id: 'center', label: 'portald', sub: 'portal :19001', x: 470, y: 300, w: 176, h: 58, name: '', center: true },
    { id: 'billingd', label: 'billingd', sub: '计费 9101', x: 950, y: 150, w: 150, h: 40, name: 'billingd' },
    { id: 'shopd', label: 'shopd', sub: 'shop 9102', x: 950, y: 210, w: 150, h: 40, name: 'shopd' },
    { id: 'clientmgrd', label: 'clientmgrd', sub: '客户机 9103', x: 950, y: 270, w: 150, h: 40, name: 'clientmgrd' },
    { id: 'gamed', label: 'gamed', sub: '游戏 9104', x: 950, y: 330, w: 150, h: 40, name: 'gamed' },
    { id: 'opsd', label: 'opsd', sub: '运维 9106', x: 950, y: 390, w: 150, h: 40, name: 'opsd' },
    { id: 'auditd', label: 'auditd', sub: '审计 9107', x: 950, y: 450, w: 150, h: 40, name: 'auditd' },
  ];

  const cx = 470, cy = 329, cxr = 646, cyr = 300;
  const lines = [];
  const line = (x1, y1, x2, y2, name, dashed) => {
    const st = mapStatus(name);
    lines.push('<line class="topo-line ' + (st || '') + (dashed ? ' dashed' : '') + '" x1="' + x1 + '" y1="' + y1 + '" x2="' + x2 + '" y2="' + y2 + '" />');
    if (name && st) lines.push('<text class="latency" x="' + ((x1 + x2) / 2 - 14) + '" y="' + ((y1 + y2) / 2 - 8) + '">' + esc(latency(name)) + '</text>');
  };
  line(200, 173, cx, cy - 12, 'idc');
  line(200, 255, cx, cy, 'disklessd');
  line(200, 411, cx, cy + 10, 'guardiand');
  line(200, 483, cx, cy + 20, '', true);
  for (const n of nodes.filter((n) => n.name && ['billingd', 'shopd', 'clientmgrd', 'gamed', 'opsd', 'auditd'].includes(n.name))) {
    line(cxr, cyr + 20, n.x, n.y + n.h / 2, n.name);
  }

  const boxes = nodes.map((n) => {
    const st = n.center ? '' : mapStatus(n.name);
    const cls = 'topo-node ' + (n.center ? 'center' : st);
    return '<g class="' + cls + '">' +
      '<rect x="' + n.x + '" y="' + n.y + '" width="' + n.w + '" height="' + n.h + '" rx="5" />' +
      '<text x="' + (n.x + 12) + '" y="' + (n.y + (n.center ? 26 : 20)) + '">' + esc(n.label) + '</text>' +
      '<text class="sub" x="' + (n.x + 12) + '" y="' + (n.y + (n.center ? 44 : 34)) + '">' + esc(n.sub) + '</text>' +
      '</g>';
  });

  $('topoSvg').innerHTML =
    '<text class="section-title" x="50" y="120">上游 / 客户端</text>' +
    '<text class="section-title" x="470" y="120">门店中心</text>' +
    '<text class="section-title" x="950" y="120">业务模块</text>' +
    lines.join('') + boxes.join('');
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

// ---------- layer3 P2P ----------
function renderLayer(snap) {
  const l = snap.layer || {};
  const progress = l.progress || [];
  const done = progress.filter((p) => p.status === 'done').length;
  renderCards('layerCards', [
    ['节点状态', snap.layer_err ? '异常' : (l.ok ? '在线' : '未知'), snap.layer_err || !l.ok ? 'bad' : 'good'],
    ['节点 ID', l.node_id || '-', 'neutral'],
    ['更新完成', done + ' / ' + progress.length, done < progress.length ? 'warn' : 'good'],
    ['分块大小', fmtBytes(l.chunk_size), 'neutral'],
  ]);
  const tbody = $('layerTable').querySelector('tbody');
  if (!progress.length) {
    tbody.innerHTML = '<tr class="empty-row"><td colspan="6">' + esc(snap.layer_err || '当前无更新任务') + '</td></tr>';
    return;
  }
  tbody.innerHTML = progress.map((p) => {
    const pct = Math.max(0, Math.min(100, Number(p.percent || 0)));
    return '<tr><td>' + esc(p.game_name || p.game_code || p.game_id) + '</td>' +
      '<td>' + esc(p.version || '-') + '</td>' +
      '<td><span class="badge ' + esc(p.status) + '">' + esc(p.status) + '</span></td>' +
      '<td><div class="bar"><i style="width:' + pct + '%"></i></div><span style="font-size:11px;color:var(--sub)">' + pct.toFixed(0) + '% · ' + fmtBytes(p.bytes_done) + '/' + fmtBytes(p.bytes_total) + '</span></td>' +
      '<td>' + esc(p.source || '-') + '</td>' +
      '<td>' + (p.chunk_done || 0) + ' / ' + (p.chunk_total || 0) + '</td></tr>';
  }).join('');
}

// ---------- Service status ----------
function renderServices(snap) {
  const eps = (snap.conns && snap.conns.endpoints) || [];
  const tbody = $('serviceTable').querySelector('tbody');
  if (!eps.length) {
    tbody.innerHTML = '<tr class="empty-row"><td colspan="7">' + esc(snap.conns_err || '暂无服务端点数据') + '</td></tr>';
    return;
  }
  tbody.innerHTML = eps.map((e) =>
    '<tr><td>' + esc(e.name) + '</td>' +
    '<td><span class="badge ' + esc(e.status) + '">' + esc(e.status) + '</span></td>' +
    '<td>' + (e.latency_ms || 0) + ' ms</td>' +
    '<td>' + (e.requests || 0) + '</td>' +
    '<td>' + (e.failures || 0) + '</td>' +
    '<td>' + esc(fmtTime(e.last_check)) + '</td>' +
    '<td class="err-text" title="' + esc(e.error) + '">' + esc(e.error || '-') + '</td></tr>').join('');
}

function renderSnapshot(snap) {
  state.snap = snap;
  $('updatedAt').textContent = '数据更新于 ' + fmtTime(snap.updated_at);
  const errs = [snap.conns_err && ('portald: ' + snap.conns_err), snap.machines_err && ('clientmgrd: ' + snap.machines_err), snap.layer_err && ('layer3d: ' + snap.layer_err)].filter(Boolean);
  $('statusbar').textContent = errs.length ? ('数据源异常 — ' + errs.join(' | ')) : '全部数据源正常 · portald / clientmgrd / layer3d';
  $('statusbar').style.color = errs.length ? 'var(--red)' : '';
  renderTopology(snap);
  renderMachines(snap);
  renderLayer(snap);
  renderServices(snap);
}

function setView(v) {
  state.view = v;
  document.querySelectorAll('.tab').forEach((t) => t.classList.toggle('active', Number(t.dataset.view) === v));
  document.querySelectorAll('.view').forEach((el, i) => el.classList.toggle('active', i === v));
}

async function maybeSnapshot() {
  if (!state.cfg || !state.cfg.snapshot) return;
  await new Promise((r) => setTimeout(r, 300));
  await DASH.snapshotReady(state.cfg.snapshot);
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
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !$('aboutModal').hidden) $('aboutClose').click();
  });
  document.querySelectorAll('[data-win]').forEach((b) => b.addEventListener('click', () => {
    DASH.win(b.dataset.win).then((r) => {
      if (b.dataset.win === 'maximize' && r && r.maximized !== undefined) b.title = r.maximized ? '还原' : '最大化';
    });
  }));
  document.querySelectorAll('.tab').forEach((t) => t.addEventListener('click', () => setView(Number(t.dataset.view))));
  $('refreshBtn').addEventListener('click', async () => { const s = await DASH.refresh(); if (s) renderSnapshot(s); });
  document.addEventListener('keydown', (e) => {
    if (['1', '2', '3', '4'].includes(e.key)) setView(Number(e.key) - 1);
  });
}

async function main() {
  state.cfg = await DASH.config();
  setView(Number(state.cfg.view) || 0);
  bindEvents();
  DASH.onSnapshot((snap) => {
    renderSnapshot(snap);
    maybeSnapshot();
  });
}

main().catch((e) => { $('statusbar').textContent = '界面初始化失败：' + e.message; });
