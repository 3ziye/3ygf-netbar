#!/usr/bin/env bash
# 生成 README 展示图：界面小体积截图（JPEG）+ 服务端连接拓扑 GIF，替换 docs/images 下的截图。
# 截图一律 960x600、JPEG 质量 72；GIF 640 宽、统一调色板，控制流量。
#
# 用法：bash scripts/readme-images.sh
# 前置：门店服务端已启动（bash scripts/start.sh 或 scripts/start.ps1，需 19000/19001/19100/19300 在线）；
#       Wails UI 已构建；Node >= 22（内置 fetch/WebSocket）。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMG="$ROOT/docs/images"
TMP="${TMPDIR:-/tmp}/netbar-uisnap-$$"
FRAMES="$TMP/frames"
mkdir -p "$IMG" "$FRAMES" "$TMP/chrome"

capture() { node "$ROOT/tools/uisnap/capture.mjs" "$@"; }

PORT_UI=9231 PORT_CASHIER=9232 PORT_DASH=9233 PORT_IDC=9234

# ---------- 前置检查 ----------
for p in 19000 19001 19100 19300; do
  code=$(curl -s -m 3 -o /dev/null -w '%{http_code}' --noproxy '*' "http://127.0.0.1:$p/health" || true)
  [ "$code" = "200" ] || { echo "==> 端口 $p 未在线（$code），请先 bash scripts/start.sh"; exit 1; }
done
command -v node >/dev/null || { echo "==> 需要 node >= 22"; exit 1; }

CHROME=""
for c in "/c/Program Files/Google/Chrome/Application/chrome.exe" \
         "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" \
         "/c/Program Files (x86)/Google/Chrome/Application/chrome.exe"; do
  [ -f "$c" ] && { CHROME="$c"; break; }
done
[ -n "$CHROME" ] || { echo "==> 未找到 Chrome/Edge，无法截 IDC 管理后台"; exit 1; }

kill_cdp() { # kill_cdp <port> 结束监听该调试端口的进程树（bash $! 是 MSYS pid，不能直接喂 taskkill）
  local pid
  pid=$(netstat -ano 2>/dev/null | awk -v p=":$1\$" '$2 ~ p && /LISTENING/ {print $NF; exit}')
  [ -n "${pid:-}" ] && taskkill //PID "$pid" //T //F >/dev/null 2>&1 || true
}
cleanup() {
  for p in "$PORT_UI" "$PORT_CASHIER" "$PORT_DASH" "$PORT_IDC"; do kill_cdp "$p"; done
}
trap cleanup EXIT

wait_cdp() { # wait_cdp <port> 等调试端口就绪
  for _ in $(seq 1 30); do
    curl -s -m 2 --noproxy '*' "http://127.0.0.1:$1/json" >/dev/null 2>&1 && return 0
    sleep 1
  done
  echo "==> CDP 端口 $1 就绪超时"; return 1
}

launch_wails() { # launch_wails <app-dir> <binary> <port> [wait-ms]
  local dir="$1" binary="$2" port="$3" wm="${4:-5000}"
  if [ ! -x "$ROOT/$dir/bin/$binary" ]; then
    (cd "$ROOT/$dir" && GOOS=windows GOARCH=amd64 go build -tags wails -o "bin/$binary" .) || return 1
  fi
  (cd "$ROOT/$dir" && "./bin/$binary" --remote-debugging-port="$port" \
    >/dev/null 2>&1 &)
  wait_cdp "$port" || return 1
  echo "==> $dir 已启动（cdp:$port）"
  sleep "$((wm / 1000))"
}

# ---------- 1. 顾客客户端界面：游戏菜单 ----------
launch_wails "3zy-client/y-client-netbar-user/ui" "y-client-netbar-user-ui.exe" "$PORT_UI" 4000
capture --cdp "$PORT_UI" --out "$IMG/client-menu.jpg" --wait 10000

# ---------- 2. 收银台界面 ----------
launch_wails "3zy-client/y-client-cashier/ui" "y-client-cashier-ui.exe" "$PORT_CASHIER" 4000
capture --cdp "$PORT_CASHIER" --out "$IMG/cashier.jpg" --wait 6000

# ---------- 3. 服务端看板：连接拓扑 / 客户机列表 / 业务汇总 ----------
launch_wails "3zy-server/portal-ui" "portal-ui.exe" "$PORT_DASH" 5000
capture --cdp "$PORT_DASH" --out "$IMG/portal-status.jpg" --wait 5000
capture --cdp "$PORT_DASH" --click '.tab[data-view="5"]' --out "$IMG/server-dashboard.jpg" --wait 2500
capture --cdp "$PORT_DASH" --click '.tab[data-view="1"]' --out "$IMG/server-clients.jpg" --wait 2500
kill_cdp "$PORT_DASH"

# ---------- 4. 拓扑 GIF：portal-ui 主动导出（统一动画周期逐帧渲染，无缝循环） ----------
echo "==> portal-ui 导出连接拓扑 GIF"
rm -f "$IMG/portal-topology.gif"
(cd "$ROOT/3zy-server/portal-ui" && ./bin/portal-ui.exe \
  --export-gif="$IMG/portal-topology.gif" --gif-frames=36 --gif-interval=70 --gif-width=800 \
  --gif-colors=256 --interval=60000 --remote-debugging-port="$PORT_DASH" >/dev/null 2>&1 &)
for _ in $(seq 1 90); do [ -f "$IMG/portal-topology.gif" ] && break; sleep 1; done
kill_cdp "$PORT_DASH"
[ -f "$IMG/portal-topology.gif" ] || { echo "==> 拓扑 GIF 导出失败"; exit 1; }

# ---------- 5. IDC 管理后台（Chrome headless）：总览 / 网吧服务端 / 游戏与菜单 ----------
cat > "$TMP/idc-login.js" <<'EOF'
(async () => {
  const r = await fetch('/api/login', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: 'admin', password: 'admin123' }),
  });
  const d = await r.json();
  if (!d.token) throw new Error('IDC 登录失败: ' + JSON.stringify(d));
  localStorage.setItem('idc_admin_token', d.token);
  return 'ok';
})()
EOF
"$CHROME" --headless=new --disable-gpu --hide-scrollbars --remote-debugging-port="$PORT_IDC" \
  --user-data-dir="$TMP/chrome" about:blank >/dev/null 2>&1 &
wait_cdp "$PORT_IDC"
capture --cdp "$PORT_IDC" --goto "http://127.0.0.1:19000/" --eval "@$TMP/idc-login.js" \
  --reload --out "$IMG/idc-overview.jpg" --wait 4000
capture --cdp "$PORT_IDC" --hash '#servers' --out "$IMG/idc-servers.jpg" --wait 2500
capture --cdp "$PORT_IDC" --hash '#games' --out "$IMG/idc-games.jpg" --wait 3000

# ---------- 6. 替换旧 PNG 截图（保留 banner.png） ----------
for f in client-menu cashier portal-status server-dashboard server-clients idc-overview idc-servers idc-games; do
  rm -f "$IMG/$f.png"
done

echo
echo "==> docs/images 现状："
ls -la "$IMG"
