#!/usr/bin/env bash
# 构建 y-mobile H5 并同步到 y-IDC 内嵌目录 web/dist/m（由 web/embed.go 内嵌，
# 供 IDC 公网入口 /m/scan 兜底页与 /m/* SPA 托管使用）。
#
# 用法：bash scripts/build-mobile-h5.sh
#   SKIP_BUILD=1  跳过 npm 构建，直接同步现有 y-mobile/dist/h5
#
# 前置：cd y-mobile && npm install（依赖已在 package.json 固定）
# 产物：y-IDC/web/dist/m/（index.html + css/ + js/ + static/，随仓库提交）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/y-mobile/dist/h5"
DST="$ROOT/y-IDC/web/dist/m"

if [ "${SKIP_BUILD:-0}" != "1" ]; then
  echo "==> 构建 y-mobile H5（publicPath=/m/）"
  (cd "$ROOT/y-mobile" && npm run build:h5)
fi

if [ ! -f "$SRC/index.html" ]; then
  echo "错误：未找到 $SRC/index.html，请先 cd y-mobile && npm run build:h5" >&2
  exit 1
fi

echo "==> 同步 $SRC -> $DST"
rm -rf "$DST"
mkdir -p "$DST"
cp -r "$SRC/." "$DST/"

# Capacitor WebView 从根路径加载 index.html，而 H5 资源引用 /m/...；
# 在 npx cap sync android 之后运行本脚本可补齐 /m/ 资源，避免白屏。
ANDROID_PUB="$ROOT/y-mobile/android/app/src/main/assets/public"
if [ -d "$ANDROID_PUB" ]; then
  echo "==> 同步 $SRC -> $ANDROID_PUB/m"
  rm -rf "$ANDROID_PUB/m"
  mkdir -p "$ANDROID_PUB/m"
  cp -r "$SRC/." "$ANDROID_PUB/m/"
  cp "$SRC/index.html" "$ANDROID_PUB/index.html"
fi

echo "==> 完成：$DST（IDC 重启后 /m/ 即生效）"
