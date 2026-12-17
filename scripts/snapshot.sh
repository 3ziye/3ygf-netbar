#!/usr/bin/env bash
# 界面渲染回归验证：用ui自带的 -snapshot 能力截一张 PNG，
# 供人工或 CI 核对菜单/横幅/标签栏是否正常渲染。
#
# 用法：bash scripts/snapshot.sh [输出路径]
# 前置：整条链路需已启动（bash scripts/start.sh）。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${1:-$ROOT/.workbuddy/ui_snapshot.png}"
FRAMES="${NETBAR_SNAPSHOT_FRAMES:-120}"

mkdir -p "$(dirname "$OUT")"

echo "==> 截取界面（等待 ${FRAMES} 帧后保存）"
(cd "$ROOT/3zy-client/ui/bin" && ./NetBarUI.exe -snapshot "$OUT" -snapshot-frame "$FRAMES")
echo

if [ -f "$OUT" ]; then
  echo "==> 已保存 $OUT"
  ls -la "$OUT"
else
  echo "==> 截图失败（文件未生成）"
  exit 1
fi
