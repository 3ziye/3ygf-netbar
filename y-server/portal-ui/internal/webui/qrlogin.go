// Package webui provides portal-ui's ops status page and the phone-side QR login page.
package webui

// QRShowPage is the on-screen QR display shared by all four ends (client UI,
// cashier, dashboard, portal console). It creates a ticket, renders the PNG,
// and polls for approval. The phone opens the payload (/qrlogin) to confirm.
func QRShowPage() string {
	return `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>扫码登录 · 网吧服务端</title>
<style>
  :root { color-scheme: light; }
  * { box-sizing:border-box; }
  body { margin:0; min-height:100vh; background:#0f172a; color:#e2e8f0; font-family:system-ui,-apple-system,"Segoe UI",sans-serif; display:flex; align-items:center; justify-content:center; padding:24px; }
  .card { width:100%; max-width:520px; background:#111b2e; border:1px solid #1e293b; border-radius:16px; padding:26px; }
  h1 { margin:0 0 4px; font-size:20px; }
  .sub { color:#94a3b8; font-size:12px; margin-bottom:18px; }
  .tabs { display:flex; gap:8px; flex-wrap:wrap; margin-bottom:18px; }
  .tab { padding:7px 13px; border:1px solid #334155; border-radius:20px; background:transparent; color:#94a3b8; font-size:13px; cursor:pointer; }
  .tab.active { background:#4338ca; border-color:#4338ca; color:#fff; }
  .qr { display:flex; align-items:center; justify-content:center; min-height:280px; background:#fff; border-radius:12px; padding:12px; }
  .qr img { width:256px; height:256px; image-rendering:pixelated; }
  .state { margin-top:16px; text-align:center; font-size:14px; }
  .state.pending { color:#fbbf24; } .state.ok { color:#4ade80; } .state.err { color:#f87171; }
  .meta { margin-top:10px; font-size:11px; color:#64748b; text-align:center; word-break:break-all; }
  .note { margin-top:14px; padding:12px; border-radius:10px; background:#0b1120; color:#94a3b8; font-size:12px; line-height:1.7; }
  button.refresh { width:100%; margin-top:14px; padding:11px; border:1px solid #334155; border-radius:10px; background:#1e293b; color:#e2e8f0; font-size:14px; cursor:pointer; }
  /* embed=1：被各端以应用内弹窗 iframe 内嵌时去掉外层留白与大标题 */
  body.embed { padding:10px; align-items:flex-start; min-height:0; }
  body.embed .card { max-width:none; border:0; background:transparent; padding:8px 12px 4px; }
  body.embed h1, body.embed .sub { display:none; }
  body.embed .qr { min-height:250px; }
  body.embed .qr img { width:232px; height:232px; }
</style>
</head>
<body>
<div class="card">
  <h1>扫码登录</h1>
  <div class="sub">选择场景生成二维码，用手机扫码（微信小程序 / H5）确认</div>
  <div class="tabs" id="tabs"></div>
  <div class="qr"><img id="qrimg" alt="二维码" style="display:none"></div>
  <div class="state" id="state">正在生成二维码…</div>
  <div class="meta" id="meta"></div>
  <button class="refresh" onclick="newTicket()">换一张二维码</button>
  <div class="note" id="note"></div>
</div>
<script>
var SCENES = [
  {id:'staff_login', name:'员工登录', note:'本店店长/收银员扫码确认后，收银台、看板、控制台进入管理界面。'},
  {id:'mobile_entry', name:'进入手机端', note:'游客也可扫码，仅打开本店手机端公开页，不签发令牌。'},
  {id:'store_enroll', name:'绑定门店', note:'IDC 超级管理员扫码确认，把本门店绑定到 IDC。'},
  {id:'seat_login', name:'扫码上机（客户机）', note:'由客户机守护进程持 machine 令牌出码（见 tests/auth/e2e.sh）。匿名演示页仅展示说明。'}
];
if (new URLSearchParams(location.search).get('embed') === '1') document.body.classList.add('embed');
var scene = new URLSearchParams(location.search).get('scene') || 'staff_login';
var ticket = '', pollTimer = null;
var $ = function(id){ return document.getElementById(id); };
function esc(s){ return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];}); }

function renderTabs(){
  $('tabs').innerHTML = SCENES.map(function(s){
    return '<button class="tab' + (s.id===scene?' active':'') + '" data-scene="' + s.id + '">' + esc(s.name) + '</button>';
  }).join('');
  Array.prototype.forEach.call($('tabs').children, function(b){
    b.onclick = function(){ scene = b.dataset.scene; history.replaceState(null,'','?scene='+scene); renderTabs(); newTicket(); };
  });
  var cur = SCENES.filter(function(s){return s.id===scene;})[0] || SCENES[0];
  $('note').textContent = cur.note;
}

function newTicket(){
  if (pollTimer) { clearInterval(pollTimer); pollTimer=null; }
  $('qrimg').style.display='none';
  if (scene === 'seat_login') {
    $('state').className='state err'; $('state').textContent='扫码上机由客户机守护进程自动出码';
    $('meta').textContent=''; return;
  }
  $('state').className='state'; $('state').textContent='正在生成二维码…';
  fetch('/api/auth/qr/console', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({scene:scene,end_ref:'show-'+scene})})
    .then(function(r){return r.json();}).then(function(d){
      ticket = d.ticket;
      $('qrimg').src = '/api/auth/qr/png?ticket=' + encodeURIComponent(ticket);
      $('qrimg').style.display='block';
      $('state').className='state pending'; $('state').textContent='待扫码确认 · 120 秒有效';
      $('meta').textContent = d.qr_payload || '';
      pollTimer = setInterval(poll, 2000);
    }).catch(function(e){ $('state').className='state err'; $('state').textContent='出码失败: '+e.message; });
}

function poll(){
  if (!ticket) return;
  fetch('/api/auth/qr/info/' + encodeURIComponent(ticket)).then(function(r){return r.json();}).then(function(d){
    if (d.status === 'approved') {
      clearInterval(pollTimer); pollTimer=null;
      $('state').className='state ok'; $('state').textContent='已确认，登录完成';
    } else if (d.valid === false && d.status !== 'pending') {
      clearInterval(pollTimer); pollTimer=null;
      $('state').className='state err'; $('state').textContent='二维码已失效，请换一张';
    }
  }).catch(function(){});
}

renderTabs(); newTicket();
</script>
</body>
</html>`
}


// QRLoginPage returns the self-contained page a phone opens after scanning a
// on-screen QR. It is the single confirmation UI shared by all four scenes
// (seat_login / staff_login / mobile_entry / store_enroll). The on-screen ends
// poll /api/auth/qr/challenges/{ticket} for the result.
func QRLoginPage() string {
	return `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>扫码确认 · 网吧服务端</title>
<style>
  :root { color-scheme: light; }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100vh; background:#f1f5f9; color:#0f172a; font-family:system-ui,-apple-system,"Segoe UI",sans-serif; display:flex; align-items:center; justify-content:center; padding:20px; }
  .card { width:100%; max-width:420px; background:#fff; border:1px solid #e2e8f0; border-radius:16px; padding:24px; box-shadow:0 10px 30px rgba(15,23,42,.08); }
  h1 { margin:0 0 4px; font-size:20px; }
  .scene { display:inline-block; margin-bottom:14px; padding:3px 10px; border-radius:20px; background:#eef2ff; color:#4338ca; font-size:12px; }
  .row { display:flex; justify-content:space-between; gap:12px; padding:9px 0; border-bottom:1px solid #f1f5f9; font-size:14px; }
  .row .k { color:#64748b; } .row .v { font-weight:600; text-align:right; }
  .msg { margin:16px 0; padding:12px; border-radius:10px; background:#f8fafc; color:#475569; font-size:13px; line-height:1.6; }
  .msg.ok { background:#ecfdf5; color:#047857; } .msg.err { background:#fef2f2; color:#b91c1c; }
  label { display:block; margin:14px 0 6px; font-size:12px; color:#64748b; }
  input { width:100%; padding:11px 12px; border:1px solid #cbd5e1; border-radius:9px; font-size:14px; }
  button { width:100%; margin-top:16px; padding:13px; border:0; border-radius:10px; background:#4338ca; color:#fff; font-size:15px; font-weight:600; cursor:pointer; }
  button:disabled { background:#94a3b8; cursor:default; }
  .hint { margin-top:12px; font-size:12px; color:#94a3b8; text-align:center; }
</style>
</head>
<body>
<div class="card">
  <h1>扫码确认登录</h1>
  <span class="scene" id="sceneName">处理中…</span>
  <div class="row"><span class="k">门店</span><span class="v" id="store">-</span></div>
  <div class="row"><span class="k">目标</span><span class="v" id="endRef">-</span></div>
  <div class="row"><span class="k">状态</span><span class="v" id="state">-</span></div>
  <div class="msg" id="msg">正在读取票据…</div>
  <div id="approveBox" style="display:none">
    <label for="userId">确认人 user_id（员工/会员，演示用；生产由微信小程序经 IDC 中继带入）</label>
    <input id="userId" placeholder="u_7f3a2c9b1d0e4a55" autocomplete="off">
    <button id="okBtn" onclick="approve()">确认登录</button>
  </div>
  <div class="hint">本页由门店服务端提供 · 二维码 120 秒有效且一次性</div>
</div>
<script>
var SCENES = { seat_login:'扫码上机', staff_login:'员工登录', mobile_entry:'进入手机端', store_enroll:'绑定门店' };
var q = new URLSearchParams(location.search);
var ticket = q.get('ticket') || '', scene = q.get('scene') || '', store = q.get('store') || '';
var $ = function(id){ return document.getElementById(id); };
function esc(s){ return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];}); }
$('sceneName').textContent = SCENES[scene] || '扫码确认';
$('store').textContent = store || '-';

fetch('/api/auth/qr/info/' + encodeURIComponent(ticket)).then(function(r){return r.json();}).then(function(d){
  if (!d.valid) { $('state').textContent = d.status || '已失效'; $('msg').className='msg err'; $('msg').textContent = '二维码已失效或已被使用，请回到屏幕重新出码。'; return; }
  $('state').textContent = '待确认';
  $('endRef').textContent = d.end_ref || '-';
  $('msg').textContent = scene==='staff_login' ? '请用本店员工（店长/收银员）身份确认。' :
                          scene==='seat_login' ? '请用本店会员身份确认上机。' :
                          scene==='mobile_entry' ? '确认后即可打开本店手机端。' : '确认将门店绑定到 IDC。';
  $('approveBox').style.display = 'block';
}).catch(function(e){ $('msg').className='msg err'; $('msg').textContent = '读取票据失败: ' + e.message; });

function approve(){
  var uid = $('userId').value.trim();
  if (!uid) { $('msg').className='msg err'; $('msg').textContent='请填写确认人 user_id。'; return; }
  $('okBtn').disabled = true;
  fetch('/api/auth/qr/approve/' + encodeURIComponent(ticket), {
    method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({confirm:true, user_id:uid})
  }).then(function(r){return r.json();}).then(function(d){
    if (d.ok === false) { $('msg').className='msg err'; $('msg').textContent = d.error || '确认失败'; $('okBtn').disabled=false; return; }
    $('msg').className='msg ok'; $('msg').textContent = '已确认，请回到屏幕等待登录完成。';
    $('state').textContent = '已确认';
  }).catch(function(e){ $('msg').className='msg err'; $('msg').textContent='确认失败: '+e.message; $('okBtn').disabled=false; });
}
</script>
</body>
</html>`
}
