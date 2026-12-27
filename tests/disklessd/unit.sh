#!/usr/bin/env bash
# Standalone unit tests for disklessd (module: y-server/disklessd):
# go test + 起真实服务冒烟（建母盘 → 挂载会话 → 差分写读 → 秒级还原）。
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="disklessd/unit"

go_unit "y-server/disklessd" "disklessd"

# ---- 功能冒烟：独立起 disklessd（不依赖 portal，关严格授权）----
# curl 封装成函数：变量形式的 CURL 里的 '*' 会在展开时被 glob 掉，导致代理劫持。
capic() { curl -s -m 5 --noproxy '*' "$@"; }
PORT=19105
DATA="$(mktemp -d)/data"
BIN="$ROOT/y-server/disklessd/bin/disklessd.exe"
if [ ! -x "$BIN" ]; then
  (cd "$ROOT/y-server/disklessd" && go build -o bin/disklessd.exe ./cmd/disklessd) || nb_fail "构建 disklessd"
fi
if [ -x "$BIN" ]; then
  CFG="$(mktemp -d)/disklessd-unit.json"
  DATA_WIN="$(cygpath -m "$DATA" 2>/dev/null || echo "$DATA")"
  printf '{"addr":"127.0.0.1:%s","portal":"http://127.0.0.1:19001","data":"%s","chunk":4,"strict-auth":false,"iscsi-addr":"","pxe-addr":"","tftp-addr":""}\n' "$PORT" "$DATA_WIN" > "$CFG"
  "$BIN" -config "$CFG" > /tmp/disklessd-unit.log 2>&1 &
  DPID=$!
  trap 'kill $DPID 2>/dev/null' EXIT
  for i in $(seq 1 10); do
    capic "http://127.0.0.1:$PORT/health" >/dev/null 2>&1 && break
    sleep 0.3
  done

  capic http://127.0.0.1:$PORT/health | grep -q '"ok":true' && nb_pass "health 可用" || nb_fail "health 可用"

  # iPXE 引导脚本：按机位生成 initiator-iqn 与 sanboot
  BOOT=$(capic "http://127.0.0.1:$PORT/boot/script?machine_id=UT-PC-01")
  [[ "$BOOT" == *"#!ipxe"* && "$BOOT" == *"sanboot --no-describe iscsi:"*":0:iqn.2024-01.netbar:diskless"* ]] && nb_pass "iPXE 引导脚本可用" || nb_fail "iPXE 引导脚本可用"

  # 建空白母盘 + 挂载会话
  capic -X POST http://127.0.0.1:$PORT/api/images -d '{"name":"ut-img","size_gb":1}' >/dev/null
  SID=$(capic -X POST http://127.0.0.1:$PORT/api/session -d '{"machine_id":"UT-PC-01"}' | python -c "import json,sys;print(json.load(sys.stdin)['session']['id'])" 2>/dev/null)
  [ "${#SID}" -ge 8 ] && nb_pass "挂载会话返回 id" || nb_fail "挂载会话返回 id"

  # 差分写块 → 读回一致
  head -c 1048576 /dev/urandom > /tmp/ut-chunk.bin
  capic -X POST --data-binary @/tmp/ut-chunk.bin "http://127.0.0.1:$PORT/api/session/$SID/chunk/0" >/dev/null
  capic "http://127.0.0.1:$PORT/api/session/$SID/chunk/0" -o /tmp/ut-chunk-read.bin
  cmp -s /tmp/ut-chunk.bin /tmp/ut-chunk-read.bin && nb_pass "差分块写读一致" || nb_fail "差分块写读一致"

  # 秒级还原清空脏块
  capic -X POST "http://127.0.0.1:$PORT/api/session/$SID/reset" >/dev/null
  dirty=$(capic http://127.0.0.1:$PORT/api/sessions | python -c "import json,sys;print(json.load(sys.stdin)['sessions'][0]['dirty_chunks'])" 2>/dev/null)
  [ "$dirty" = "0" ] && nb_pass "还原后脏块为 0" || nb_fail "还原后脏块为 0 (got $dirty)"
else
  nb_skip "disklessd 未编译，跳过功能冒烟"
fi

nb_summary
exit $?
