#!/bin/sh
# 根据 APP_MODULE 选择门店服务端二进制；首次启动复制默认 JSON 到 /data/<module>/。
set -e
mod="${APP_MODULE:-portal-ui}"
bin="/app/bin/$mod"
if [ ! -x "$bin" ]; then
  echo "unknown APP_MODULE: $mod" >&2
  exit 1
fi
dir="/data/$mod"
mkdir -p "$dir"
conf="$dir/$mod.json"
if [ ! -f "$conf" ] && [ -f "/app/conf/$mod.json" ]; then
  cp "/app/conf/$mod.json" "$conf"
fi
cd "$dir"
exec "$bin" -config "$conf"
