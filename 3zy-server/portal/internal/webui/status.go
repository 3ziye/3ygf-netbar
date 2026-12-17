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
  .panel { background:#111b2e; border:1px solid #1e293b; border-radius:10px; padding:16px; }
  svg { width:100%; height:auto; }
  .edge { stroke:#334155; stroke-width:2; fill:none; }
  .edge.online { stroke:#22c55e; } .edge.offline { stroke:#ef4444; stroke-dasharray:5 4; }
  .node rect { fill:#1e293b; stroke:#475569; stroke-width:1.5; rx:8; }
  .node.online rect { fill:#052e2b; stroke:#22c55e; }
  .node.offline rect { fill:#3b1518; stroke:#ef4444; }
  .node.center rect { fill:#1e3a8a; stroke:#60a5fa; stroke-width:2.5; }
  .node text { fill:#e2e8f0; font-size:13px; text-anchor:middle; dominant-baseline:middle; }
  .node .meta { font-size:10px; fill:#94a3b8; }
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
  <h1>portald 连接状态</h1>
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
<svg viewBox="0 0 920 430" xmlns="http://www.w3.org/2000/svg">
  <defs><marker id="arrow" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto"><path d="M0,0 L0,6 L7,3 z" fill="#64748b"/></marker></defs>
  <path class="edge" data-edge="idc" d="M170 70 L355 190" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="billingd" d="M505 190 L705 45" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="shopd" d="M505 195 L705 100" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="clientmgrd" d="M505 200 L705 155" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="gamed" d="M505 205 L705 210" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="opsd" d="M505 210 L705 265" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="auditd" d="M505 215 L705 320" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="disklessd" d="M170 140 L355 205" marker-end="url(#arrow)"/>
  <path class="edge" data-edge="guardiand" d="M170 265 L355 225" marker-end="url(#arrow)"/>
  <path class="edge" d="M100 310 L100 350" marker-end="url(#arrow)"/>

  <g class="node" data-node="idc" transform="translate(100,70)"><rect x="-70" y="-19" width="140" height="38"/><text y="0">IDC</text><text class="meta" y="30">上游 · HTTP</text></g>
  <g class="node" data-node="disklessd" transform="translate(100,140)"><rect x="-70" y="-19" width="140" height="38"/><text y="0">disklessd</text><text class="meta" y="30">C++ · 反向调用</text></g>
  <g class="node" data-node="guardiand" transform="translate(100,265)"><rect x="-70" y="-19" width="140" height="38"/><text y="0">guardiand</text><text class="meta" y="30">顾客机 · 入站</text></g>
  <g class="node" transform="translate(100,360)"><rect x="-70" y="-19" width="140" height="38"/><text y="0">Godot 界面</text><text class="meta" y="30">本机 19100</text></g>
  <g class="node center" transform="translate(430,205)"><rect x="-75" y="-26" width="150" height="52"/><text y="-4">portald</text><text class="meta" y="15">portal :19001</text></g>
  <g class="node" data-node="billingd" transform="translate(770,45)"><rect x="-65" y="-17" width="130" height="34"/><text y="0">billingd</text></g>
  <g class="node" data-node="shopd" transform="translate(770,100)"><rect x="-65" y="-17" width="130" height="34"/><text y="0">shopd</text></g>
  <g class="node" data-node="clientmgrd" transform="translate(770,155)"><rect x="-65" y="-17" width="130" height="34"/><text y="0">clientmgrd</text></g>
  <g class="node" data-node="gamed" transform="translate(770,210)"><rect x="-65" y="-17" width="130" height="34"/><text y="0">gamed</text></g>
  <g class="node" data-node="opsd" transform="translate(770,265)"><rect x="-65" y="-17" width="130" height="34"/><text y="0">opsd</text></g>
  <g class="node" data-node="auditd" transform="translate(770,320)"><rect x="-65" y="-17" width="130" height="34"/><text y="0">auditd</text></g>
</svg>
<div id="direction-note" class="sub" style="margin-top:8px"></div>
<table>
  <thead><tr><th>连接</th><th>方向</th><th>地址</th><th>探测接口</th><th>状态</th><th>延迟</th><th>最后成功</th><th>请求/失败</th><th>错误</th></tr></thead>
  <tbody id="rows"><tr><td colspan="9">加载中...</td></tr></tbody>
</table>
</div>
</div>
<footer>状态：绿色在线 / 红色离线 / 灰色为入站或本机连接（不由 portald 主动探测）。disklessd 无监听端口属正常。</footer>
<script>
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
    });
    var inbound = d.endpoints.filter(function(e){ return e.direction.indexOf('inbound') >= 0; }).length;
    document.getElementById('direction-note').textContent =
      '主动探测 ' + d.summary.total + ' 条（IDC + 6 个 Go 模块 + 无盘探测），其中入站方向 ' + inbound + ' 条；顾客机守护服务与 Godot 为本机入站连接。';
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
