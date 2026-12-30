#!/usr/bin/env bash
# 停止单机轻量模式（按 deploy/lite/run/lite.pids 中记录的进程）。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN="${NETBAR_LITE_RUN:-$ROOT/deploy/lite/run}"
PID_FILE="$RUN/lite.pids"

if [ ! -f "$PID_FILE" ]; then
  echo "未发现轻量模式 PID 文件：$PID_FILE"
  exit 0
fi
echo "==> 停止单机轻量模式"
while IFS= read -r pid; do
  [ -n "${pid:-}" ] && kill "$pid" 2>/dev/null || true
done < "$PID_FILE"
sleep 1
while IFS= read -r pid; do
  [ -n "${pid:-}" ] && kill -9 "$pid" 2>/dev/null || true
done < "$PID_FILE"
rm -f "$PID_FILE"
echo "已停止"
