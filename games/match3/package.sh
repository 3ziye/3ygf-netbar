#!/usr/bin/env bash
# Build the match-3 desktop game (三叶芽 · 消消乐, Go + Wails) and package exe + config into a zip.
# Usage: bash games/match3/package.sh
# Output: games/match3/dist/match3.zip (zip root: match3.exe + match3.json)
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

BIN_EXT=""
case "$(uname -s)" in
  *MINGW*|*MSYS*|*CYGWIN*) BIN_EXT=".exe" ;;
esac

mkdir -p bin dist
echo "==> go build -tags wails -o bin/match3$BIN_EXT ."
CGO_ENABLED=0 go build -tags wails -trimpath -ldflags "-s -w" -o "bin/match3$BIN_EXT" .

STAGE="dist/match3"
rm -rf "$STAGE"
mkdir -p "$STAGE"
cp "bin/match3$BIN_EXT" "$STAGE/"
cp match3.json "$STAGE/"

ZIP="dist/match3.zip"
rm -f "$ZIP"
python - "$STAGE" "$ZIP" <<'PY'
import os, sys, zipfile

stage, out = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as zf:
    for name in sorted(os.listdir(stage)):
        zf.write(os.path.join(stage, name), arcname=name)
print(f"packaged {out}")
PY

echo "==> 打包完成: $DIR/$ZIP"
python - "$ZIP" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as zf:
    for info in zf.infolist():
        print(f"  {info.filename}  {info.file_size} bytes")
PY
