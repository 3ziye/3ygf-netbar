#!/usr/bin/env bash
# 发布桌面端签名更新清单到 IDC 更新通道。
#
# 用法：
#   NETBAR_UPDATE_PRIV_KEY=<私钥 hex 或文件> bash scripts/publish-desktop-updates.sh [dist 目录] [通道]
# 默认 dist 目录为 dist/，通道为 stable；发布目录由 NETBAR_DESKTOP_UPDATES_DIR 控制
# （默认 y-IDC/data/desktop-updates）。私钥不入库，公钥见 deploy/keys/update.pub。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="${1:-$ROOT/dist}"
CHANNEL="${2:-stable}"
DEST_ROOT="${NETBAR_DESKTOP_UPDATES_DIR:-$ROOT/y-IDC/data/desktop-updates}"
PRIV="${NETBAR_UPDATE_PRIV_KEY:-}"
PUB="${NETBAR_UPDATE_PUB_KEY:-$ROOT/deploy/keys/update.pub}"

[ -n "$PRIV" ] || { echo "错误：需要设置 NETBAR_UPDATE_PRIV_KEY（私钥 hex 或文件路径）" >&2; exit 1; }
[ -d "$DIST" ] || { echo "错误：缺少打包目录 $DIST" >&2; exit 1; }
[[ "$CHANNEL" =~ ^[a-zA-Z0-9_-]{1,32}$ ]] || { echo "错误：通道名非法：$CHANNEL" >&2; exit 1; }

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    DIST="$(cygpath -w "$DIST")"
    DEST_ROOT="$(cygpath -w "$DEST_ROOT")"
    [ -f "$PRIV" ] && PRIV="$(cygpath -w "$PRIV")"
    [ -f "$PUB" ] && PUB="$(cygpath -w "$PUB")"
    ;;
esac

CHANNEL_DIR="$DEST_ROOT/$CHANNEL"
FILES_DIR="$CHANNEL_DIR/files"
mkdir -p "$FILES_DIR"

TMP="$(mktemp -d)"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) TMP="$(cygpath -w "$TMP")" ;;
esac
trap 'rm -rf "$TMP"' EXIT
PYTHON="${PYTHON:-}"
if [ -z "$PYTHON" ]; then
  for c in python3 python; do
    if command -v "$c" >/dev/null 2>&1 && "$c" -c 'import sys' >/dev/null 2>&1; then PYTHON="$(command -v "$c")"; break; fi
  done
fi
[ -n "$PYTHON" ] || { echo "缺少 Python 3" >&2; exit 1; }
TOOL="$TMP/usign.exe"
(cd "$ROOT/common/go" && GOOS= GOARCH= CGO_ENABLED=0 go build -o "$TOOL" ./cmd/updatesign)

"$PYTHON" - "$DIST" "$FILES_DIR" "$TMP/manifest.json" "$CHANNEL" <<'PY'
import hashlib, json, os, re, shutil, sys, datetime
dist, files_dir, out, channel = sys.argv[1:5]
pat = re.compile(r"^(c-ui|cashier-ui|portal-ui|netbar-server)-(\d+\.\d+\.\d+[^-]*)-"
                 r"(?:windows|linux|darwin)-[A-Za-z0-9_-]+(?:-setup\.exe|\.deb|\.dmg)$")
releases = []
for name in sorted(os.listdir(dist)):
    m = pat.match(name)
    src = os.path.join(dist, name)
    if not m or not os.path.isfile(src):
        continue
    shutil.copy2(src, os.path.join(files_dir, name))
    h = hashlib.sha256()
    with open(src, "rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    releases.append({
        "product": m.group(1),
        "version": m.group(2),
        "file": name,
        "sha256": h.hexdigest(),
        "size": os.path.getsize(src),
        "published": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
    })
if not releases:
    raise SystemExit("dist 中未找到桌面端安装包（c-ui/cashier-ui/portal-ui/netbar-server）")
with open(out, "w", encoding="utf-8") as f:
    json.dump({"channel": channel, "updated_at": releases[0]["published"], "releases": releases}, f, ensure_ascii=False, indent=2)
print("发现 %d 个安装包" % len(releases))
PY

"$TOOL" sign -in "$TMP/manifest.json" -priv "$PRIV" -out "$CHANNEL_DIR/manifest.json"
if [ -f "$PUB" ] || [[ "$PUB" =~ ^[0-9a-fA-F]{64}$ ]]; then
  "$TOOL" verify -in "$CHANNEL_DIR/manifest.json" -pub "$PUB"
fi
echo "已发布更新通道：$CHANNEL_DIR（ID 接口 GET /api/desktop-updates/manifest.json?channel=$CHANNEL）"
