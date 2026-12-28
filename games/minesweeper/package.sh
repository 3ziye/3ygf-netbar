#!/usr/bin/env bash
# Build the Minesweeper desktop game (Go + Wails) and package exe + config into a zip.
# Usage: bash games/minesweeper/package.sh
# Output: games/minesweeper/dist/minesweeper.zip (zip root: minesweeper.exe + minesweeper.json)
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

BIN_EXT=""
case "$(uname -s)" in
  *MINGW*|*MSYS*|*CYGWIN*) BIN_EXT=".exe" ;;
esac

mkdir -p bin dist
echo "==> go build -tags wails -o bin/minesweeper$BIN_EXT ."
CGO_ENABLED=0 go build -tags wails -trimpath -ldflags "-s -w" -o "bin/minesweeper$BIN_EXT" .

STAGE="dist/minesweeper"
rm -rf "$STAGE"
mkdir -p "$STAGE"
cp "bin/minesweeper$BIN_EXT" "$STAGE/"
cp minesweeper.json "$STAGE/"

ZIP="dist/minesweeper.zip"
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
