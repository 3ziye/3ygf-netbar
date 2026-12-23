// Package webui provides portald's ops status page.
package webui

// StatusPage returns the connection status page HTML. Data comes from /api/connections and auto-refreshes every 5 seconds.
func StatusPage() string {
	return `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>portald 连接状态</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body { margin:0; background:#0b1120; color:#e2e8f0; font-family:system-ui,-apple-system,"Segoe UI",sans-serif; }
  header { padding:18px 24px 8px; }
  h1 { margin:0; font-size:20px; }
  .sub { color:#94a3b8; font-size:12px; margin-top:4px; }
  .cards { display:grid; grid-template-columns:repeat(4,1fr); gap:12px; padding:12px 24px; }
  .card { background:#111b2e; border:1px solid #1e293b; border-radius:10px; padding:14px 16px; }
  .card .label { color:#94a3b8; font-size:12px; }
  .card .value { font-size:26px; font-weight:700; margin-top:4px; }
  .green { color:#22c55e; } .red { color:#ef4444; } .blue { color:#3b82f6; }
  .wrap { padding:0 24px 24px; }
  .panel { background:#111b2e; border:1px solid #1e293b; border-radius:10px; padding:16px; position:relative; overflow:hidden; }
  .panel::before { content:""; position:absolute; inset:0; pointer-events:none;
    background-image:linear-gradient(rgba(96,165,250,.045) 1px, transparent 1px),
                     linear-gradient(90deg, rgba(96,165,250,.045) 1px, transparent 1px);
    background-size:26px 26px; }
  svg { width:100%; height:auto; display:block; }
  .edge { stroke:#334155; stroke-width:2; fill:none; }
  .edge.online { stroke:#22c55e; filter:drop-shadow(0 0 3px rgba(34,197,94,.55)); }
  .edge.offline { stroke:#ef4444; stroke-dasharray:5 4; }
  .edge.idle { stroke:#475569; stroke-dasharray:2 5; }
  .edge.dashed { stroke-dasharray:6 5; }
  .edge-label { font-size:10px; fill:#64748b; text-anchor:middle; }
  .node rect { fill:#1e293b; stroke:#475569; stroke-width:1.5; rx:8; }
  .node.online rect { fill:#052e2b; stroke:#22c55e; filter:drop-shadow(0 0 5px rgba(34,197,94,.35)); }
  .node.offline rect { fill:#3b1518; stroke:#ef4444; }
  .node.center rect { fill:#12224a; stroke:#60a5fa; stroke-width:2.5; filter:drop-shadow(0 0 8px rgba(96,165,250,.35)); }
  .node text { fill:#e2e8f0; font-size:13px; text-anchor:middle; dominant-baseline:middle; }
  .node .meta { font-size:10px; fill:#94a3b8; }
  .node .chip rect { fill:#0f1a30; stroke:#334155; stroke-width:1; rx:6; }
  .node.online .chip rect { stroke:#14532d; }
  .node .chip text { font-size:11px; fill:#cbd5e1; }
  .node .chip .meta { font-size:9px; fill:#64748b; }
  .chip .dot { fill:#64748b; }
  .chip .dot.online { fill:#22c55e; } .chip .dot.offline { fill:#ef4444; }
  .count-num { font-size:18px; font-weight:700; fill:#475569; }
  .node.online .count-num { fill:#4ade80; }
  table { width:100%; border-collapse:collapse; font-size:13px; margin-top:16px; }
  th,td { text-align:left; padding:9px 10px; border-bottom:1px solid #1e293b; white-space:nowrap; }
  th { color:#94a3b8; font-weight:500; }
  .pill { padding:2px 8px; border-radius:10px; font-size:11px; }
  .pill.online { background:#052e2b; color:#4ade80; } .pill.offline { background:#3b1518; color:#f87171; }
  .err { color:#f87171; max-width:320px; overflow:hidden; text-overflow:ellipsis; }
  footer { color:#64748b; font-size:11px; padding:0 24px 20px; }
</style>
</head>
<body>
<header>
  <h1>portald 连接状态　<button type="button" id="qrOpen" style="font-family:inherit;font-size:13px;color:#60a5fa;background:transparent;border:1px solid #334155;border-radius:8px;padding:5px 10px;vertical-align:middle;cursor:pointer">▦ 扫码登录</button></h1>
  <div class="sub">3zy-server内部统一 HTTP/JSON · 自动刷新 5 秒 · <span id="ts">--</span></div>
</header>
<div class="cards">
  <div class="card"><div class="label">在线连接</div><div class="value green" id="online">--</div></div>
  <div class="card"><div class="label">离线连接</div><div class="value red" id="offline">--</div></div>
  <div class="card"><div class="label">累计 HTTP 请求</div><div class="value blue" id="requests">--</div></div>
  <div class="card"><div class="label">失败请求</div><div class="value red" id="failures">--</div></div>
</div>
<div class="wrap">
<div class="panel">
<svg viewBox="0 0 1080 660" xmlns="http://www.w3.org/2000/svg">
  <defs><marker id="arrow" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto"><path d="M0,0 L0,6 L7,3 z" fill="#64748b"/></marker></defs>

  <!-- 上下结构：上=数据中心；中=无盘服务 | 门户中心 | 收银台 | 游戏更新；下=客户端 -->
  <path class="edge" data-edge="idc" d="M480 97 L480 238" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="disklessd" d="M195 300 L348 300" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="y-client-cashier" d="M760 300 L612 300" marker-end="url(#arrow)"/>
  <path class="edge dashed" data-edge="layer3d" d="M920 278 L548 100" marker-end="url(#arrow)"/>
  <path class="edge idle" data-edge="client" d="M480 362 L480 503" marker-end="url(#arrow)"/>
  <text class="edge-label" x="500" y="175">同步 / 探测</text>
  <text class="edge-label" x="770" y="180">更新源下载</text>

  <g class="node" data-node="idc" transform="translate(480,75)"><rect x="-85" y="-22" width="170" height="44"/><text y="-3">数据中心</text><text class="meta" y="14">IDC · 资源 / 授权</text></g>

  <g class="node" data-node="disklessd" transform="translate(125,300)"><rect x="-70" y="-22" width="140" height="44"/><text y="-3">无盘服务</text><text class="meta" y="14">disklessd · 反向调用</text></g>
  <g class="node center" data-node="portald" transform="translate(480,300)">
    <rect x="-130" y="-60" width="260" height="120"/>
    <text y="-40" style="font-size:15px;font-weight:700">门户中心</text>
    <text class="meta" y="-22">portald · :19001</text>
    <g class="chip" data-chip="cashierd"><rect x="-118" y="2" width="118" height="44"/><circle class="dot" cx="-106" cy="14" r="4"/><text x="-54" y="16">cashierd</text><text class="meta" x="-54" y="34">计费 · 会员 · 实名</text></g>
    <g class="chip" data-chip="clientmgrd"><rect x="0" y="2" width="118" height="44"/><circle class="dot" cx="12" cy="14" r="4"/><text x="64" y="16">clientmgrd</text><text class="meta" x="64" y="34">客户机 · 指令</text></g>
  </g>
  <g class="node" data-node="y-client-cashier" transform="translate(830,300)"><rect x="-70" y="-22" width="140" height="44"/><text y="-3">收银台</text><text class="meta" y="14">y-client-cashier · 入站</text></g>
  <g class="node" data-node="layer3d" transform="translate(990,300)"><rect x="-70" y="-22" width="140" height="44"/><text y="-3">游戏更新</text><text class="meta" y="14">layer3d · 三层更新</text></g>

  <g class="node" data-node="client" transform="translate(480,550)"><rect x="-120" y="-45" width="240" height="90"/><text y="-25" style="font-size:15px;font-weight:700">客户端</text><text class="meta" y="-6">y-client-netbar-user-guardian + 顾客客户端</text><text y="24"><tspan id="client-count" class="count-num">0</tspan><tspan class="meta"> 台在线</tspan></text></g>
</svg>
<div id="direction-note" class="sub" style="margin-top:8px"></div>
<table>
  <thead><tr><th>连接</th><th>方向</th><th>地址</th><th>探测接口</th><th>状态</th><th>延迟</th><th>最后成功</th><th>请求/失败</th><th>错误</th></tr></thead>
  <tbody id="rows"><tr><td colspan="9">加载中...</td></tr></tbody>
</table>
</div>
</div>
<footer>状态：绿色在线 / 红色离线 / 蓝色为门户中心 / 灰色虚线为入站或本机连接（不由 portald 主动探测）。cashierd 与 clientmgrd 为门户中心内置业务模块。</footer>
<div id="qrModal" style="display:none;position:fixed;inset:0;z-index:50;background:rgba(3,7,18,.72);align-items:center;justify-content:center;padding:16px">
  <div style="width:min(500px,100%);background:#111b2e;border:1px solid #1e293b;border-radius:12px;overflow:hidden;box-shadow:0 20px 60px rgba(0,0,0,.55)">
    <div style="display:flex;align-items:center;justify-content:space-between;padding:12px 16px;border-bottom:1px solid #1e293b;font-weight:700;font-size:14px">扫码登录<button id="qrClose" aria-label="关闭" style="border:0;background:transparent;color:#94a3b8;font-size:20px;line-height:1;cursor:pointer">×</button></div>
    <iframe id="qrFrame" title="扫码登录" style="display:block;width:100%;height:620px;max-height:calc(100vh - 140px);border:0;background:#111b2e"></iframe>
  </div>
</div>
<script>
var qrModal = document.getElementById('qrModal'), qrFrame = document.getElementById('qrFrame');
function openQr() { qrFrame.src = '/qrshow?scene=staff_login&embed=1'; qrModal.style.display = 'flex'; }
function closeQr() { qrModal.style.display = 'none'; qrFrame.src = 'about:blank'; }
document.getElementById('qrOpen').addEventListener('click', openQr);
document.getElementById('qrClose').addEventListener('click', closeQr);
qrModal.addEventListener('click', function(e){ if (e.target === qrModal) closeQr(); });
document.addEventListener('keydown', function(e){ if (e.key === 'Escape' && qrModal.style.display === 'flex') closeQr(); });
function esc(s) { return String(s == null ? '' : s).replace(/[&<>"]/g, function(c){ return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]; }); }
function load() {
  fetch('/api/connections').then(function(r){ return r.json(); }).then(function(d) {
    document.getElementById('ts').textContent = d.generated_at;
    document.getElementById('online').textContent = d.summary.online + ' / ' + d.summary.total;
    document.getElementById('offline').textContent = d.summary.offline;
    document.getElementById('requests').textContent = d.summary.requests;
    document.getElementById('failures').textContent = d.summary.failures;
    var map = {};
    d.endpoints.forEach(function(e){ map[e.name] = e; });
    Object.keys(map).forEach(function(name) {
      var e = map[name];
      var node = document.querySelector('[data-node="' + name + '"]');
      var edge = document.querySelector('[data-edge="' + name + '"]');
      if (node) { node.classList.remove('online','offline'); node.classList.add(e.status); }
      if (edge) { edge.classList.remove('online','offline'); edge.classList.add(e.status); }
      var chip = document.querySelector('[data-chip="' + name + '"] .dot');
      if (chip) chip.setAttribute('class', 'dot ' + e.status);
    });
    // 客户端：守护 + 顾客客户端合并节点，按心跳在线数着色（有客户端在线=绿）。
    var clients = Number(d.clients_online || 0);
    document.getElementById('client-count').textContent = clients;
    var cNode = document.querySelector('[data-node="client"]');
    var cEdge = document.querySelector('[data-edge="client"]');
    var cSt = clients > 0 ? 'online' : 'idle';
    if (cNode) { cNode.classList.remove('online','offline','idle'); cNode.classList.add(cSt); }
    if (cEdge) { cEdge.classList.remove('online','offline','idle'); cEdge.classList.add(cSt); }
    var inbound = d.endpoints.filter(function(e){ return e.direction.indexOf('inbound') >= 0; }).length;
    document.getElementById('direction-note').textContent =
      '上下结构：数据中心（上游）→ 门户中心（cashierd / clientmgrd 为其业务模块→ 客户端（守护 + 顾客客户端合并，当前 ' + clients + ' 台在线）；平行服务：无盘服务、收银台、游戏更新。主动探测 ' + d.summary.total + ' 条，其中入站方向 ' + inbound + ' 条。';
    var html = d.endpoints.map(function(e) {
      return '<tr><td>' + esc(e.name) + '</td><td>' + esc(e.direction) + '</td><td>' + esc(e.url) + '</td><td>' + esc(e.path) +
        '</td><td><span class="pill ' + e.status + '">' + e.status + '</span></td><td>' + e.latency_ms + ' ms</td><td>' + esc(e.last_ok || '-') +
        '</td><td>' + e.requests + ' / ' + e.failures + '</td><td class="err" title="' + esc(e.error) + '">' + esc(e.error) + '</td></tr>';
    }).join('');
    document.getElementById('rows').innerHTML = html;
  }).catch(function(err) {
    document.getElementById('rows').innerHTML = '<tr><td colspan="9">连接状态接口不可用: ' + esc(err) + '</td></tr>';
  });
}
load();
setInterval(load, 5000);
</script>
</body>
</html>`
}
