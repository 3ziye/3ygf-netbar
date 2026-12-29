#!/usr/bin/env bash
# 将 common/js/format.js 同步到 Wails renderer（go:embed 不能引用模块外的 .. 路径）。
# 用法：bash scripts/sync-common-js.sh        同步副本
#       bash scripts/sync-common-js.sh -check CI 校验副本一致（不修改文件）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/common/js/format.js"
CHECK=0
[ "${1:-}" = "-check" ] && CHECK=1

TARGETS=(
  "$ROOT/y-server/portal-ui/renderer/common.js"
  "$ROOT/y-client/nbclient/c-ui/renderer/common.js"
)

for dst in "${TARGETS[@]}"; do
  if [ "$CHECK" = "1" ]; then
    if ! cmp -s "$SRC" "$dst"; then
      echo "前端公共库副本过期：$dst（请运行 bash scripts/sync-common-js.sh）" >&2
      exit 1
    fi
  else
    cp "$SRC" "$dst"
  fi
done

if [ "$CHECK" = "1" ]; then
  echo "前端公共库副本一致（${#TARGETS[@]} 处）"
else
  echo "前端公共库已同步（${#TARGETS[@]} 处）"
fi
