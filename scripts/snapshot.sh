#!/usr/bin/env bash
# 界面渲染回归验证：用 Electron UI 自带的 --snapshot 能力截一张 PNG，
# 供人工或 CI 核对菜单/横幅/标签栏是否正常渲染。
#
# 用法：bash scripts/snapshot.sh [输出路径]
# 前置：y-client-netbar-user-guardian 已启动（bash scripts/start.sh）。
set -u

# 同 start.sh：清掉宿主泄漏的 ELECTRON_RUN_AS_NODE，否则 electron.exe 被当纯 Node
unset ELECTRON_RUN_AS_NODE

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${1:-$ROOT/.workbuddy/ui_snapshot.png}"

mkdir -p "$(dirname "$OUT")"

echo "==> 截取界面（Electron --snapshot，数据就绪后自动保存并退出）"
(cd "$ROOT/3zy-client/y-client-netbar-user/ui" && ./node_modules/electron/dist/electron.exe . --snapshot "$OUT")
echo

if [ -f "$OUT" ]; then
  echo "==> 已保存 $OUT"
  ls -la "$OUT"
else
  echo "==> 截图失败（文件未生成）"
  exit 1
fi
