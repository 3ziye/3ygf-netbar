#!/usr/bin/env bash
# Self-contained three-layer update P2P end-to-end test (temporary services only):
#   1. Upload the Minesweeper game zip (exe + config) to IDC.
#   2. Store node A (portal-ui A + layer3d A) downloads the package from IDC,
#      extracts it, writes launch.json and announces it to the IDC relay.
#   3. Store node B (portal-ui B + layer3d B, direct `peers` disabled) downloads
#      every chunk through the IDC relay (P2P with IDC as the relay server).
#   4. portal-ui /api/overview on both stores shows the game distribution progress.
#   5. Client virtual disk mapping: c-diskless mounts a disklessd session and exposes
#      the local iSCSI virtual disk; block write/flush/read-back is verified.
#
# Ports are isolated (196xx / 136xx) and every temporary process/data dir is cleaned up.
# Set KEEP_P2P=1 to keep the temporary processes/dir for inspection/debugging.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="resource-layer3d/p2p-e2e"

curlx() { curl -s -m "${HTTP_TIMEOUT}" --noproxy '*' "$@"; }
json_get() { python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null; }
to_native() { if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s' "$1"; fi; }

IDC="http://127.0.0.1:19600"
L3A="http://127.0.0.1:19620"
L3B="http://127.0.0.1:19621"
PA="http://127.0.0.1:19601"
PB="http://127.0.0.1:19602"
DSK="http://127.0.0.1:19605"
CD="http://127.0.0.1:19610"

TMP="$ROOT/.run/p2p-e2e-$$"
LOGS="$TMP/logs"
mkdir -p "$TMP/idc" "$TMP/l3a" "$TMP/l3b" "$TMP/pa" "$TMP/pb" "$TMP/dsk" "$TMP/cd" "$LOGS"

cleanup() {
  if [ "${KEEP_P2P:-0}" = "1" ]; then
    echo "  KEEP_P2P=1 保留临时进程与目录: $TMP"
    return
  fi
  for name in p2pidc.exe p2pl3a.exe p2pl3b.exe p2ppa.exe p2ppb.exe p2pdsk.exe p2pcd.exe; do
    if command -v taskkill >/dev/null 2>&1; then
      taskkill //F //IM "$name" >/dev/null 2>&1 || true
    else
      pkill -f "$name" >/dev/null 2>&1 || true
    fi
  done
  rm -rf "$TMP"
}
trap cleanup EXIT

fail_dump() {
  local log="$1"
  if [ -f "$log" ]; then
    echo "  --- $log (tail) ---"
    tail -n 20 "$log" | sed 's/^/    /'
  fi
}

# ---- 1. Build temporary binaries with unique names (easy cleanup) ----
echo "==> 构建临时程序到 $TMP"
build_to() { # module_dir target out_posix
  local mod="$1" target="$2" out="$3"
  (cd "$ROOT/$mod" && CGO_ENABLED=0 go build -o "$(to_native "$out")" "$target") 2>&1
}
if ! build_to "y-IDC" "./cmd/y-IDC" "$TMP/p2pidc.exe" > "$LOGS/build-idc.log" 2>&1; then
  nb_fail "build y-IDC"; fail_dump "$LOGS/build-idc.log"; nb_summary; exit 1
fi
if ! build_to "y-server/resource-layer3d" "./cmd/resource-layer3d" "$TMP/p2pl3a.exe" > "$LOGS/build-layer3d.log" 2>&1; then
  nb_fail "build resource-layer3d"; fail_dump "$LOGS/build-layer3d.log"; nb_summary; exit 1
fi
cp "$TMP/p2pl3a.exe" "$TMP/p2pl3b.exe"
if ! build_to "y-server/portal-ui" "." "$TMP/p2ppa.exe" > "$LOGS/build-portal.log" 2>&1; then
  nb_fail "build portal-ui"; fail_dump "$LOGS/build-portal.log"; nb_summary; exit 1
fi
cp "$TMP/p2ppa.exe" "$TMP/p2ppb.exe"
if ! build_to "y-server/disklessd" "./cmd/disklessd" "$TMP/p2pdsk.exe" > "$LOGS/build-disklessd.log" 2>&1; then
  nb_fail "build disklessd"; fail_dump "$LOGS/build-disklessd.log"; nb_summary; exit 1
fi
if ! build_to "y-client/nbclient/c-diskless" "./cmd/c-diskless" "$TMP/p2pcd.exe" > "$LOGS/build-c-diskless.log" 2>&1; then
  nb_fail "build c-diskless"; fail_dump "$LOGS/build-c-diskless.log"; nb_summary; exit 1
fi
nb_pass "temp binaries built (IDC/layer3d/portal-ui/disklessd/c-diskless)"

# ---- 2. Temporary configs (relative paths inside each working dir) ----
cat > "$TMP/idc/y-IDC.json" <<'JSON'
{"addr":":19600","data":"data","db":"data/idct.db","dsn":"","admin-user":"admin","admin-pass":"admin123","server-secrets":"server-01:netbar-secret,server-02:netbar-secret,layer3-01:netbar-secret,layer3-02:netbar-secret","demo":false,"wechat-appid":"","wechat-secret":"","mobile-demo":true}
JSON
cat > "$TMP/l3a/l3a.json" <<'JSON'
{"addr":":19620","idc":"http://127.0.0.1:19600","server-id":"layer3-01","secret":"netbar-secret","name":"store-a","peers":"","peer-url":"http://127.0.0.1:19620","data":"data","db":"data/l3a.db","dsn":"","chunk":4,"poll":2,"report":2}
JSON
cat > "$TMP/l3b/l3b.json" <<'JSON'
{"addr":":19621","idc":"http://127.0.0.1:19600","server-id":"layer3-02","secret":"netbar-secret","name":"store-b","peers":"","peer-url":"http://127.0.0.1:19621","data":"data","db":"data/l3b.db","dsn":"","chunk":4,"poll":2,"report":2}
JSON
portal_cfg() { # port layer3 server-id server-name db
  cat <<JSON
{"addr":":$1","idc":"http://127.0.0.1:19600","cache":"cache","updates-dir":"updates","lang":"zh-CN","db":"$5","dsn":"","cashier":"http://127.0.0.1:9101","clientmgr":"http://127.0.0.1:9103","diskless":"http://127.0.0.1:19605","layer3":"$2","cashier-secret":"e2e-secret","server-id":"$3","server-name":"$4","server-secret":"netbar-secret","report-interval":"30s","auth-mode":"compat","qr-base":""}
JSON
}
portal_cfg 19601 "$L3A" server-01 "store-a" data/pa.db > "$TMP/pa/pa.json"
portal_cfg 19602 "$L3B" server-02 "store-b" data/pb.db > "$TMP/pb/pb.json"
cat > "$TMP/dsk/dsk.json" <<'JSON'
{"addr":":19605","portal":"http://127.0.0.1:19601","data":"data","chunk":4,"strict-auth":false,"iscsi-addr":"127.0.0.1:13660","iscsi-iqn":"iqn.2024-01.netbar:diskless","iscsi-initiator-prefix":"iqn.2024-01.netbar:","iscsi-image":"","iscsi-chap-user":"","iscsi-chap-secret":"","pxe-addr":"127.0.0.1:13667","tftp-addr":"127.0.0.1:13669","boot-dir":"data/boot","boot-http":"http://127.0.0.1:19605","boot-bios-file":"undionly.kpxe","boot-efi-file":"ipxe.efi","boot-machine-prefix":"PXE-"}
JSON
cat > "$TMP/cd/cd.json" <<'JSON'
{"addr":"127.0.0.1:19610","diskless":"http://127.0.0.1:19605","machine-id":"E2E-P2P-CLIENT","image":"p2p-img","cache-mb":8,"flush-interval":"100ms","retry-count":2,"retry-interval":"200ms","request-timeout":"5s","auto-mount":false,"unmount-on-exit":true,"iscsi-addr":"127.0.0.1:13661","iscsi-iqn":"iqn.2024-01.netbar:c-diskless","iscsi-chap-user":"","iscsi-chap-secret":""}
JSON
mkdir -p "$TMP/pa/data" "$TMP/pb/data" "$TMP/dsk/data" "$TMP/idc/data"

start_svc() { # cwd exe config log
  (cd "$1" && "$2" -config "$3" > "$4" 2>&1 &)
}
wait_url() { # url label log
  if ! wait_health "$1" 15; then
    nb_fail "service $2 not ready at $1"
    fail_dump "$3"
    return 1
  fi
  return 0
}

# ---- 3. Start IDC + store node A (portal A + layer3d A) + disklessd + c-diskless ----
echo "==> 启动临时 IDC / 门店节点 A / 无盘服务"
start_svc "$TMP/idc" "$TMP/p2pidc.exe" y-IDC.json "$LOGS/idc.log"
if ! wait_health "$IDC" 15; then
  nb_fail "IDC not ready at $IDC"; fail_dump "$LOGS/idc.log"; nb_summary; exit 1
fi
nb_pass "临时 IDC 启动 ($IDC)"
start_svc "$TMP/l3a" "$TMP/p2pl3a.exe" l3a.json "$LOGS/l3a.log"
start_svc "$TMP/pa" "$TMP/p2ppa.exe" pa.json "$LOGS/pa.log"
start_svc "$TMP/dsk" "$TMP/p2pdsk.exe" dsk.json "$LOGS/dsk.log"
start_svc "$TMP/cd" "$TMP/p2pcd.exe" cd.json "$LOGS/cd.log"
wait_url "$L3A" "layer3d A" "$LOGS/l3a.log" || { nb_summary; exit 1; }
wait_url "$PA" "portal-ui A" "$LOGS/pa.log" || { nb_summary; exit 1; }
wait_url "$DSK" "disklessd" "$LOGS/dsk.log" || { nb_summary; exit 1; }
wait_url "$CD" "c-diskless" "$LOGS/cd.log" || { nb_summary; exit 1; }
nb_pass "门店节点 A（portal-ui A + layer3d A）与无盘服务就绪"

# ---- 4. Upload Minesweeper game zip (exe + config) to IDC ----
ZIP="$ROOT/games/minesweeper/dist/minesweeper.zip"
if [ -f "$ZIP" ]; then
  ZIP_OK="$(python - "$ZIP" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as zf:
    names = set(zf.namelist())
print(1 if {"minesweeper.exe", "minesweeper.json"} <= names else 0)
PY
)"
  if [ "$ZIP_OK" = "1" ]; then
    nb_pass "使用扫雷游戏包 games/minesweeper/dist/minesweeper.zip（minesweeper.exe + minesweeper.json）"
  else
    nb_fail "games/minesweeper/dist/minesweeper.zip missing minesweeper.exe or minesweeper.json"
  fi
else
  ZIP="$TMP/minesweeper-fallback.zip"
  python - "$ZIP" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_STORED) as zf:
    zf.writestr("minesweeper.exe", b"MZ-fallback-" + bytes(range(256)) * 18000)
    zf.writestr("minesweeper.json", '{"title":"Minesweeper","rows":9,"cols":9,"mines":10}')
PY
  nb_skip "games/minesweeper/dist/minesweeper.zip not built; using fallback game zip"
fi

RES="$(curlx -X POST -F kind=game -F "name=Minesweeper-P2P-$$" -F "category=Puzzle" -F version=0.2.0 \
  -F launch_type=file -F "file=@$ZIP" "$IDC/api/resources" 2>/dev/null)"
GID="$(echo "$RES" | json_get "d.get('id','')")"
HASH="$(echo "$RES" | json_get "d.get('hash','')")"
SIZE="$(echo "$RES" | json_get "d.get('size',0)")"
if [ -z "$GID" ] || [ -z "$HASH" ]; then
  nb_fail "upload Minesweeper zip to IDC (body: ${RES:0:200})"
  nb_summary
  exit 1
fi
CHUNKS=$(( (SIZE + 4*1024*1024 - 1) / (4*1024*1024) ))
nb_pass "游戏上传到 IDC：id=$GID size=$SIZE hash=${HASH:0:12}... chunks=$CHUNKS"

# ---- 5. Node A downloads from IDC (first layer) ----
A_OK=0
for i in $(seq 1 40); do
  H="$(curlx "$L3A/health" 2>/dev/null)"
  if echo "$H" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); gid=sys.argv[1]; p=[x for x in d.get('progress',[]) if x.get('game_id')==gid]; ok=bool(p) and p[0].get('status')=='done' and p[0].get('percent')==100 and p[0].get('chunk_done')==p[0].get('chunk_total') and p[0].get('source')=='idc' and d.get('downloads_from',{}).get('idc',0)==p[0].get('chunk_total') and d.get('downloads_from',{}).get('relay',0)==0; print(1 if ok else 0)" "$GID" 2>/dev/null | grep -q 1; then
    A_OK=1
    break
  fi
  sleep 1
done
if [ "$A_OK" = "1" ]; then
  nb_pass "节点 A 从 IDC 下载完成：source=idc，全部分块来自 IDC"
else
  nb_fail "节点 A 未在超时内从 IDC 完成下载"
  curlx "$L3A/health" | head -c 600; echo
  fail_dump "$LOGS/l3a.log"
fi

if curlx "$L3A/health" 2>/dev/null | python -X utf8 -c "
import sys, json, os
d = json.load(sys.stdin); gid = sys.argv[1]
p = [x for x in d.get('progress', []) if x.get('game_id') == gid]
ok = False
if p:
    inst = p[0].get('install_dir', '')
    launch = os.path.join(inst, 'launch.json')
    if inst and os.path.exists(launch):
        lc = json.load(open(launch, encoding='utf-8'))
        ok = lc.get('exe') == 'minesweeper.exe' and os.path.exists(os.path.join(inst, 'minesweeper.json'))
print(1 if ok else 0)
" "$GID" 2>/dev/null | grep -q 1; then
  nb_pass "节点 A 解压并生成 launch.json（exe=minesweeper.exe，配置 minesweeper.json 存在）"
else
  nb_fail "节点 A 解压/launch.json 校验失败"
fi

if curlx "$IDC/api/server/relay/status" 2>/dev/null | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); tag=sys.argv[1]+'@'+sys.argv[2]; print(1 if any(n.get('server_id')=='layer3-01' and tag in (n.get('packages') or []) for n in d.get('nodes',[])) else 0)" "$GID" "$HASH" 2>/dev/null | grep -q 1; then
  nb_pass "IDC 中继目录已登记 layer3-01 持有 $GID"
else
  nb_fail "IDC 中继目录未登记 layer3-01 持有 $GID"
fi

# ---- 6. Store node B (portal-ui B + layer3d B): P2P through IDC relay ----
echo "==> 启动门店节点 B（peers 为空，只能经 IDC 中继 P2P）"
start_svc "$TMP/l3b" "$TMP/p2pl3b.exe" l3b.json "$LOGS/l3b.log"
start_svc "$TMP/pb" "$TMP/p2ppb.exe" pb.json "$LOGS/pb.log"
wait_url "$L3B" "layer3d B" "$LOGS/l3b.log" || { nb_summary; exit 1; }
wait_url "$PB" "portal-ui B" "$LOGS/pb.log" || { nb_summary; exit 1; }

B_OK=0
for i in $(seq 1 40); do
  H="$(curlx "$L3B/health" 2>/dev/null)"
  if echo "$H" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); gid=sys.argv[1]; p=[x for x in d.get('progress',[]) if x.get('game_id')==gid]; ok=bool(p) and p[0].get('status')=='done' and p[0].get('percent')==100 and p[0].get('chunk_done')==p[0].get('chunk_total') and p[0].get('source')=='relay' and d.get('downloads_from',{}).get('relay',0)==p[0].get('chunk_total') and d.get('downloads_from',{}).get('idc',0)==0; print(1 if ok else 0)" "$GID" 2>/dev/null | grep -q 1; then
    B_OK=1
    break
  fi
  sleep 1
done
if [ "$B_OK" = "1" ]; then
  nb_pass "节点 B 经 IDC 中继完成 P2P：source=relay，全部分块来自中继（IDC 直连=0）"
else
  nb_fail "节点 B 未在超时内经 IDC 中继完成下载"
  curlx "$L3B/health" | head -c 600; echo
  fail_dump "$LOGS/l3b.log"
fi

RSTATUS="$(curlx "$IDC/api/server/relay/status" 2>/dev/null)"
if echo "$RSTATUS" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print(1 if d.get('relayed_total',0)>=int(sys.argv[1]) and d.get('by_node',{}).get('layer3-01',0)>=int(sys.argv[1]) and any(n.get('server_id')=='layer3-02' for n in d.get('nodes',[])) else 0)" "$CHUNKS" 2>/dev/null | grep -q 1; then
  nb_pass "IDC 中继统计：relayed_total>= $CHUNKS，by_node.layer3-01 计数正确，节点 B 已注册"
else
  nb_fail "IDC 中继统计不符合预期（body: ${RSTATUS:0:200}）"
fi

if curlx "$L3B/health" 2>/dev/null | python -X utf8 -c "
import sys, json, os
d = json.load(sys.stdin); gid = sys.argv[1]
p = [x for x in d.get('progress', []) if x.get('game_id') == gid]
ok = False
if p:
    inst = p[0].get('install_dir', '')
    launch = os.path.join(inst, 'launch.json')
    if inst and os.path.exists(launch):
        lc = json.load(open(launch, encoding='utf-8'))
        ok = lc.get('exe') == 'minesweeper.exe' and os.path.exists(os.path.join(inst, 'minesweeper.json'))
print(1 if ok else 0)
" "$GID" 2>/dev/null | grep -q 1; then
  nb_pass "节点 B 解压并生成 launch.json（exe=minesweeper.exe，配置 minesweeper.json 存在）"
else
  nb_fail "节点 B 解压/launch.json 校验失败"
fi

# ---- 7. portal-ui overview shows the layer3d distribution on both stores ----
for spec in "A|$PA|layer3-01" "B|$PB|layer3-02"; do
  label="${spec%%|*}"; rest="${spec#*|}"; purl="${rest%%|*}"; node="${rest##*|}"
  OV="$(curlx "$purl/api/overview" 2>/dev/null)"
  if echo "$OV" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); b=[x for x in d.get('blocks',[]) if x.get('module')=='resource-layer3d']; m=(b[0].get('metrics') or {}) if b else {}; print(1 if b and b[0].get('online') and m.get('node_id')==sys.argv[1] and m.get('done',0)>=1 and m.get('progress_total',0)>=1 else 0)" "$node" 2>/dev/null | grep -q 1; then
    nb_pass "portal-ui $label /api/overview 展示游戏分发完成（node=$node，done>=1）"
  else
    nb_fail "portal-ui $label /api/overview 未展示游戏分发（body: ${OV:0:200}）"
  fi
done

# ---- 8. Virtual disk mapping to the client (disklessd session <-> c-diskless iSCSI virtual disk) ----
echo "==> 验证虚拟盘映射到客户端（c-diskless）"
curlx -X POST -H 'Content-Type: application/json' -d '{"name":"p2p-img","size_gb":1}' "$DSK/api/images" > /dev/null 2>&1
MOUNT="$(curlx -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E2E-P2P-CLIENT","image":"p2p-img"}' "$CD/api/mount" 2>/dev/null)"
if echo "$MOUNT" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print(1 if d.get('ok') and len((d.get('session') or {}).get('id',''))>=8 else 0)" 2>/dev/null | grep -q 1; then
  nb_pass "c-diskless 挂载 disklessd 会话（机位 E2E-P2P-CLIENT）"
else
  nb_fail "c-diskless 挂载失败（body: ${MOUNT:0:200}）"
fi
MARK="minesweeper.exe|launch.json|virtual-disk-ready"
curlx -X POST --data-binary "$MARK" "$CD/api/block/3" > /dev/null 2>&1
curlx -X POST "$CD/api/flush" > /dev/null 2>&1
READ="$(curlx "$CD/api/block/3" 2>/dev/null)"
if [ "$READ" = "$MARK" ]; then
  nb_pass "客户端虚拟盘块读写/回写成功（block 3 内容一致）"
else
  nb_fail "客户端虚拟盘块读写不一致（got: ${READ:0:80}）"
fi
if curlx "$CD/health" 2>/dev/null | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print(1 if d.get('mounted') and d.get('iscsi_addr')=='127.0.0.1:13661' and d.get('iscsi_iqn')=='iqn.2024-01.netbar:c-diskless' else 0)" 2>/dev/null | grep -q 1; then
  nb_pass "c-diskless 本机 iSCSI 虚拟盘已映射（127.0.0.1:13661）"
else
  nb_fail "c-diskless 本机 iSCSI 虚拟盘信息不符合预期"
fi
if curlx "$DSK/health" 2>/dev/null | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); i=d.get('iscsi') or {}; print(1 if i.get('enabled') and i.get('addr')=='127.0.0.1:13660' else 0)" 2>/dev/null | grep -q 1; then
  nb_pass "disklessd iSCSI target 已启用（127.0.0.1:13660）"
else
  nb_fail "disklessd iSCSI target 未按预期启用"
fi
if curlx "$DSK/api/status" 2>/dev/null | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print(1 if any(s.get('machine_id')=='E2E-P2P-CLIENT' and s.get('image')=='p2p-img' for s in d.get('sessions',[])) else 0)" 2>/dev/null | grep -q 1; then
  nb_pass "disklessd 会话列表可见客户端机位与母盘映射"
else
  nb_fail "disklessd 会话列表缺少 E2E-P2P-CLIENT/p2p-img"
fi

echo "---- 临时栈地址：IDC=$IDC L3A=$L3A L3B=$L3B portalA=$PA portalB=$PB disklessd=$DSK c-diskless=$CD ----"
nb_summary
exit $?
