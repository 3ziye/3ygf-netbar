#!/usr/bin/env bash
# Standalone e2e for layer3d. URL override: RESOURCE_LAYER3D_URL (IDC_URL for the relay/upload flow).
# Live-stack checks: health/ping, IDC relay directory, upload a generated game zip to IDC,
# wait for layer3d to sync it (IDC download -> cache/extract/launch.json), and verify the
# node is registered on the IDC relay.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="resource-layer3d/e2e"
URL="$RESOURCE_LAYER3D_URL"
IDC="${IDC_URL:-http://127.0.0.1:21000}"

curlx() { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$@"; }
json_get() { python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null; }

rc=0
nb_require_service "$URL" "resource-layer3d" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/ping" 200

if ! nb_reachable "$IDC"; then
  nb_skip "IDC ($IDC) unreachable; skip relay/upload checks"
  nb_summary
  exit $?
fi

check_http GET "$IDC/api/server/relay/status" 200
RSTATUS="$(curlx "$IDC/api/server/relay/status" 2>/dev/null)"
if [ "$(echo "$RSTATUS" | json_get "1 if d.get('role')=='relay' and 'nodes' in d and 'relayed_total' in d else 0")" = "1" ]; then
  nb_pass "IDC relay status exposes role/nodes/relayed_total"
else
  nb_fail "IDC relay status malformed (body: ${RSTATUS:0:160})"
fi

HEALTH="$(curlx "$URL/health" 2>/dev/null)"
NODE_ID="$(echo "$HEALTH" | json_get "d.get('server_id','')")"
RELAY_SERVER="$(echo "$HEALTH" | json_get "d.get('relay_server','')")"
if [ -n "$NODE_ID" ] && [ "$RELAY_SERVER" = "$IDC" ]; then
  nb_pass "layer3d health reports relay_server=$IDC node=$NODE_ID"
else
  nb_fail "layer3d health relay_server mismatch (node=$NODE_ID relay_server=$RELAY_SERVER want=$IDC)"
fi

# Generate a >4MB stored zip so the upload uses multiple chunks (chunk size 4MB).
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
ZIP="$TMP/resource-layer3d-e2e.zip"
python - "$ZIP" <<'PY'
import os, sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_STORED) as zf:
    zf.writestr("e2e-game.exe", os.urandom(5 * 1024 * 1024))
    zf.writestr("e2e-config.json", '{"title":"e2e"}')
PY
if [ ! -f "$ZIP" ]; then
  nb_fail "generate test game zip"
  nb_summary
  exit $?
fi

ADMIN_PASS="${NETBAR_ADMIN_PASS:-admin123}"
ADMIN_TOKEN="$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$ADMIN_PASS\"}" "$IDC/api/login" | json_get "d.get('token','')")"

CODE="E2E-L3-$(date +%s)-$$"
RES="$(curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -F kind=game -F "name=$CODE" -F "category=e2e" -F version=1.0 -F launch_type=file \
  -F "file=@$ZIP" "$IDC/api/resources" 2>/dev/null)"
GID="$(echo "$RES" | json_get "d.get('id','')")"
if [ -z "$GID" ]; then
  nb_fail "upload game zip to IDC (body: ${RES:0:160})"
  nb_summary
  exit $?
fi
nb_pass "upload game zip to IDC id=$GID"

# Trigger an immediate async poll (also covers nodes whose poll interval is longer).
curlx -X POST -H 'Content-Type: application/json' -d '{}' "$URL/api/retry" > /dev/null 2>&1 || true

STATUS_OK=0
for i in $(seq 1 40); do
  H="$(curlx "$URL/health" 2>/dev/null)"
  if echo "$H" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); gid=sys.argv[1]; p=[x for x in d.get('progress',[]) if x.get('game_id')==gid]; print(1 if p and p[0].get('status')=='done' and p[0].get('percent')==100 and p[0].get('chunk_done')==p[0].get('chunk_total') and p[0].get('chunk_total',0)>=2 else 0)" "$GID" 2>/dev/null | grep -q 1; then
    STATUS_OK=1
    break
  fi
  # Poll interval may be 10s; retry every few seconds to speed it up.
  if [ $((i % 4)) -eq 0 ]; then
    curlx -X POST -H 'Content-Type: application/json' -d '{}' "$URL/api/retry" > /dev/null 2>&1 || true
  fi
  sleep 1
done
if [ "$STATUS_OK" = "1" ]; then
  nb_pass "layer3d synced uploaded game (done/100%/multi-chunk)"
else
  nb_fail "layer3d did not finish syncing $GID within timeout"
fi

PING="$(curlx "$URL/api/ping" 2>/dev/null)"
HASH="$(echo "$RES" | json_get "d.get('hash','')")"
if echo "$PING" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); tag=sys.argv[1]+'@'+sys.argv[2]; print(1 if tag in d.get('packages',[]) else 0)" "$GID" "$HASH" 2>/dev/null | grep -q 1; then
  nb_pass "layer3d /api/ping lists $GID@${HASH:0:8}..."
else
  nb_fail "layer3d /api/ping missing $GID@${HASH:0:8}..."
fi

# syncPackage writes launch.json and extracts the package; check via health's install_dir.
if curlx "$URL/health" 2>/dev/null | python -X utf8 -c "
import sys, json, os
d = json.load(sys.stdin)
gid = sys.argv[1]
p = [x for x in d.get('progress', []) if x.get('game_id') == gid]
ok = False
if p:
    inst = p[0].get('install_dir', '')
    if inst and os.path.exists(os.path.join(inst, 'launch.json')):
        launch = json.load(open(os.path.join(inst, 'launch.json'), encoding='utf-8'))
        ok = launch.get('exe') == 'e2e-game.exe' and os.path.exists(os.path.join(inst, 'e2e-config.json'))
print(1 if ok else 0)
" "$GID" 2>/dev/null | grep -q 1; then
  nb_pass "extracted game + launch.json (exe=e2e-game.exe)"
else
  nb_fail "extracted game or launch.json missing for $GID"
fi

# The node registers its cached package with the IDC relay after syncing.
REG_OK=0
for i in $(seq 1 10); do
  RS="$(curlx "$IDC/api/server/relay/status" 2>/dev/null)"
  if echo "$RS" | python -X utf8 -c "import sys,json; d=json.load(sys.stdin); nid=sys.argv[1]; tag=sys.argv[2]+'@'+sys.argv[3]; print(1 if any(n.get('server_id')==nid and tag in (n.get('packages') or []) for n in d.get('nodes',[])) else 0)" "$NODE_ID" "$GID" "$HASH" 2>/dev/null | grep -q 1; then
    REG_OK=1
    break
  fi
  sleep 1
done
if [ "$REG_OK" = "1" ]; then
  nb_pass "IDC relay directory lists $NODE_ID owning $GID"
else
  nb_fail "IDC relay directory did not list $NODE_ID owning $GID"
fi

# Cleanup the temporary resource on IDC (the install stays in the layer3d e2e data dir).
curlx -X DELETE -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/resources/$GID" > /dev/null 2>&1 || true

nb_summary
exit $?
