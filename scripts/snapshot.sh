#!/usr/bin/env bash
# 界面渲染回归验证：启动 Wails UI 并通过 WebView 调试端口截取 PNG。
#
# 用法：bash scripts/snapshot.sh [输出路径]
# 前置：y-client-netbar-user-guardian 已启动（bash scripts/start.sh）。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${1:-$ROOT/.workbuddy/ui_snapshot.png}"
PORT=9238
APP="$ROOT/3zy-client/y-client-netbar-user/ui"
BIN="$APP/bin/y-client-netbar-user-ui.exe"

mkdir -p "$(dirname "$OUT")"

if [ ! -x "$BIN" ]; then
  echo "==> 构建顾客机 Wails UI"
  mkdir -p "$APP/bin"
  (cd "$APP" && GOOS=windows GOARCH=amd64 go build -tags wails -o bin/y-client-netbar-user-ui.exe .) || exit 1
fi

echo "==> 启动 Wails UI 并等待界面就绪"
(cd "$APP" && "$BIN" --snapshot "$OUT" --remote-debugging-port="$PORT" >/dev/null 2>&1 &)
for _ in $(seq 1 30); do
  curl -s -m 2 --noproxy '*' "http://127.0.0.1:$PORT/json" >/dev/null 2>&1 && break
  sleep 1
done
curl -s -m 2 --noproxy '*' "http://127.0.0.1:$PORT/json" >/dev/null 2>&1 || {
  echo "==> WebView 调试端口未就绪"; exit 1;
}
node "$ROOT/tools/uisnap/capture.mjs" --cdp "$PORT" --out "$OUT" --wait 5000
echo

if [ -f "$OUT" ]; then
  echo "==> 已保存 $OUT"
  ls -la "$OUT"
else
  echo "==> 截图失败（文件未生成）"
  exit 1
fi
