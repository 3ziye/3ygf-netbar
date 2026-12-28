#!/usr/bin/env bash
# 三层更新 P2P 性能基准：在同一台机器上用隔离端口临时启动 IDC + 多个 resource-layer3d 节点，
# 对同一游戏整包分别测量三种分块来源的端到端同步耗时（启动节点 → 校验 → 解压 → done）：
#   idc   节点 A 直接从 IDC HTTP Range 下载
#   relay 节点 B（peers 为空）全部分块经 IDC 中继 P2P（/api/server/relay/piece）
#   peer  节点 C 直连节点 A（peers=http://127.0.0.1:<L3A_PORT>）取块
# 每个包大小输出一行 BENCH_RESULT；说明与实测结果见 README.md。
# 可用环境变量：BENCH_SIZES_MB（默认 "16 64"）、BENCH_IDC_PORT/BENCH_L3A_PORT/BENCH_L3B_PORT/BENCH_L3C_PORT、
#               KEEP_BENCH=1（保留临时进程与 .run/p2p-bench-* 目录）。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IDC_PORT="${BENCH_IDC_PORT:-19700}"
L3A_PORT="${BENCH_L3A_PORT:-19720}"
L3B_PORT="${BENCH_L3B_PORT:-19721}"
L3C_PORT="${BENCH_L3C_PORT:-19722}"
SIZES="${BENCH_SIZES_MB:-16 64}"
IDC="http://127.0.0.1:$IDC_PORT"

TMP="$ROOT/.run/p2p-bench-$$"
LOGS="$TMP/logs"
mkdir -p "$TMP/idc/data" "$LOGS"

curlx() { curl -s -m 15 --noproxy '*' "$@"; }
json_get() { python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null; }
to_native() { if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s' "$1"; fi; }
now_ms() { date +%s%3N; }

stop_exe() {
  if command -v taskkill >/dev/null 2>&1; then
    taskkill //F //IM "$1" >/dev/null 2>&1 || true
  else
    pkill -f "$1" >/dev/null 2>&1 || true
  fi
}
stop_all() {
  for n in benchidc.exe benchl3a.exe benchl3b.exe benchl3c.exe; do stop_exe "$n"; done
}
cleanup() {
  if [ "${KEEP_BENCH:-0}" = "1" ]; then
    echo "  KEEP_BENCH=1 保留临时进程与目录: $TMP"
    return
  fi
  stop_all
  rm -rf "$TMP"
}
trap cleanup EXIT

fail_dump() { [ -f "$1" ] && { echo "  --- $1 (tail) ---"; tail -n 15 "$1" | sed 's/^/    /'; }; }

echo "==> 构建临时程序到 $TMP"
build_to() { local mod="$1" out="$2"; (cd "$ROOT/$mod" && CGO_ENABLED=0 go build -o "$(to_native "$out")" ./cmd/resource-layer3d); }
if ! (cd "$ROOT/y-IDC" && CGO_ENABLED=0 go build -o "$(to_native "$TMP/benchidc.exe")" ./cmd/y-IDC) > "$LOGS/build.log" 2>&1; then
  echo "构建 y-IDC 失败"; fail_dump "$LOGS/build.log"; exit 1
fi
if ! build_to y-server/resource-layer3d "$TMP/benchl3a.exe" >> "$LOGS/build.log" 2>&1; then
  echo "构建 resource-layer3d 失败"; fail_dump "$LOGS/build.log"; exit 1
fi
cp "$TMP/benchl3a.exe" "$TMP/benchl3b.exe"
cp "$TMP/benchl3a.exe" "$TMP/benchl3c.exe"

cat > "$TMP/idc/y-IDC.json" <<JSON
{"addr":":$IDC_PORT","data":"data","db":"data/idcb.db","dsn":"","admin-user":"admin","admin-pass":"admin123","server-secrets":"layer3-01:netbar-secret,layer3-02:netbar-secret,layer3-03:netbar-secret","demo":false,"wechat-appid":"","wechat-secret":"","mobile-demo":true}
JSON
l3_cfg() { # port server-id peers
  cat <<JSON
{"addr":":$1","idc":"$IDC","server-id":"$2","secret":"netbar-secret","name":"bench-$2","peers":"$3","peer-url":"http://127.0.0.1:$1","data":"data","db":"data/l3.db","dsn":"","chunk":4,"poll":1,"report":1}
JSON
}

echo "==> 启动临时 IDC ($IDC)"
(cd "$TMP/idc" && "$TMP/benchidc.exe" y-IDC.json > "$LOGS/idc.log" 2>&1 &)
for i in $(seq 1 100); do
  [ "$(curlx "$IDC/health" 2>/dev/null | json_get "1 if d.get('ok') else 0")" = "1" ] && break
  sleep 0.1
done
if [ "$(curlx "$IDC/health" 2>/dev/null | json_get "1 if d.get('ok') else 0")" != "1" ]; then
  echo "IDC 启动失败"; fail_dump "$LOGS/idc.log"; exit 1
fi

FAILS=0
# run_node <role> <size_mb_label> <exe> <port> <peers> <expect_source> <extra_note>
run_node() {
  local role="$1" label="$2" exe="$3" port="$4" peers="$5" expect="$6" extra="${7:-}"
  local dir="$TMP/$role"
  rm -rf "$dir"; mkdir -p "$dir/data"
  local sid="layer3-01"
  case "$role" in relay-b) sid="layer3-02" ;; peer-c) sid="layer3-03" ;; esac
  l3_cfg "$port" "$sid" "$peers" > "$dir/l3.json"
  local t0 t1 ok=0 h="" miss=0
  t0="$(now_ms)"
  (cd "$dir" && "$exe" -config l3.json > "$LOGS/$role.log" 2>&1 &)
  while [ $(( $(now_ms) - t0 )) -lt 30000 ]; do
    h="$(curlx "http://127.0.0.1:$port/health" 2>/dev/null || true)"
    if [ -n "$h" ] && printf '%s' "$h" | python -X utf8 -c "
import sys, json
d = json.load(sys.stdin); gid = sys.argv[1]
p = [x for x in d.get('progress', []) if x.get('game_id') == gid]
print(1 if p and p[0].get('status') == 'done' and p[0].get('percent') == 100 else 0)
" "$GID" 2>/dev/null | grep -q 1; then
      ok=1
      break
    fi
    if [ -z "$h" ]; then miss=$((miss + 1)); else miss=0; fi
    [ "$miss" -ge 30 ] && break
    sleep 0.1
  done
  t1="$(now_ms)"
  printf '%s' "$h" > "$TMP/$role/health.json"
  python -X utf8 - "$TMP/$role/health.json" "$role" "$expect" "$GID" "$t0" "$t1" "$SIZE" "$ok" "$label" "$extra" <<'PY'
import json, sys
path, role, expect, gid, t0, t1, size, ok, label, extra = sys.argv[1:11]
try:
    d = json.load(open(path, encoding="utf-8"))
except Exception:
    d = {}
p = [x for x in (d.get("progress") or []) if x.get("game_id") == gid]
wr = p[0] if p else {}
wall = (int(t1) - int(t0)) / 1000.0
mb = int(size) / (1024.0 * 1024.0)
mbps = (mb / wall) if wall > 0 else 0
used = wr.get("source", "")
df = d.get("downloads_from") or {}
chunks = wr.get("chunk_total", 0)
okflag = str(ok) == "1" and used == expect and int(chunks or 0) > 0
line = ("BENCH_RESULT mode=%s size_mb=%s chunks=%s wall_s=%.3f mbps=%.1f source=%s downloads_from=%s %sok=%s"
        % (role, label, chunks, wall, mbps, used or "-", json.dumps(df, sort_keys=True), (extra + " ") if extra else "", 1 if okflag else 0))
print(line)
if not okflag:
    print("BENCH_DETAIL progress=%s" % json.dumps(p, ensure_ascii=False))
PY
  if [ "$ok" != "1" ]; then FAILS=$((FAILS + 1)); fail_dump "$LOGS/$role.log"; fi
}

for MB in $SIZES; do
  echo "==> 基准包大小 ${MB}MB"
  ZIP="$TMP/bench-${MB}mb.zip"
  python -X utf8 - "$ZIP" "$MB" <<'PY'
import os, sys, zipfile
path, mb = sys.argv[1], int(sys.argv[2])
with zipfile.ZipFile(path, "w", zipfile.ZIP_STORED) as zf:
    zf.writestr("bench.exe", b"MZ" + b"\0" * 1022)
    zf.writestr("bench.json", '{"title":"P2P Bench","rows":9,"cols":9,"mines":10}')
    remaining = max(0, mb * 1024 * 1024 - 2048)
    with zf.open("payload.bin", "w") as f:
        while remaining > 0:
            n = min(remaining, 1 << 20)
            f.write(os.urandom(n))
            remaining -= n
PY
  TU0="$(now_ms)"
  RES="$(curlx -X POST -F kind=game -F "name=P2P-Bench-${MB}MB" -F category=Bench -F version=1 \
    -F launch_type=file -F "file=@$ZIP" "$IDC/api/resources" 2>/dev/null)"
  TU1="$(now_ms)"
  GID="$(printf '%s' "$RES" | json_get "d.get('id','')")"
  SIZE="$(printf '%s' "$RES" | json_get "d.get('size',0)")"
  HASH="$(printf '%s' "$RES" | json_get "d.get('hash','')")"
  if [ -z "$GID" ] || [ -z "$SIZE" ] || [ "$SIZE" = "0" ]; then
    echo "上传基准包失败（body: ${RES:0:200}）"; FAILS=$((FAILS + 1)); continue
  fi
  CHUNKS=$(( (SIZE + 4*1024*1024 - 1) / (4*1024*1024) ))
  UPLOAD_S="$(python -c "print('%.3f' % ((int('$TU1') - int('$TU0')) / 1000.0))")"
  echo "  上传：id=$GID size=$SIZE chunks=$CHUNKS upload_s=$UPLOAD_S"

  # 1) 节点 A：IDC 直连（HTTP Range）
  run_node "idc-a" "$MB" "$TMP/benchl3a.exe" "$L3A_PORT" "" "idc" "upload_s=$UPLOAD_S"
  # 等待节点 A 向 IDC 中继登记整包（供 relay / peer 使用）
  REG=0
  for i in $(seq 1 100); do
    if curlx "$IDC/api/server/relay/status" 2>/dev/null | python -X utf8 -c "
import sys, json
d = json.load(sys.stdin); tag = sys.argv[1] + '@' + sys.argv[2]
print(1 if any(n.get('server_id') == 'layer3-01' and tag in (n.get('packages') or []) for n in d.get('nodes', [])) else 0)
" "$GID" "$HASH" 2>/dev/null | grep -q 1; then REG=1; break; fi
    sleep 0.1
  done
  [ "$REG" = "1" ] || { echo "  节点 A 未登记到 IDC 中继目录"; FAILS=$((FAILS + 1)); }

  # 2) 节点 B：经 IDC 中继 P2P（peers 为空）
  R0="$(curlx "$IDC/api/server/relay/status" 2>/dev/null | json_get "d.get('relayed_total',0)")"
  run_node "relay-b" "$MB" "$TMP/benchl3b.exe" "$L3B_PORT" "" "relay"
  R1="$(curlx "$IDC/api/server/relay/status" 2>/dev/null | json_get "d.get('relayed_total',0)")"
  echo "  IDC 中继本次代理分块：$(( ${R1:-0} - ${R0:-0} ))"
  stop_exe benchl3b.exe

  # 3) 节点 C：直连节点 A（peers 指向 A）
  run_node "peer-c" "$MB" "$TMP/benchl3c.exe" "$L3C_PORT" "http://127.0.0.1:$L3A_PORT" "peer"
  stop_exe benchl3c.exe
  stop_exe benchl3a.exe

  curlx -X DELETE "$IDC/api/resources/$GID" > /dev/null 2>&1 || true
  rm -f "$ZIP"
done

echo "==> 基准完成：FAIL=$FAILS"
[ "$FAILS" -eq 0 ]
