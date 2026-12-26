#!/usr/bin/env bash
# Standalone e2e for portal-ui (门户中心 + 看板), including the group APIs and bootstrap/diskless.
# URL override: PORTAL_UI_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portal-ui/e2e"
URL="$PORTAL_UI_URL"

rc=0
nb_require_service "$URL" "portal-ui" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/bootstrap?lang=zh-CN" 200
check_http GET "$URL/api/modules" 200
check_http GET "$URL/api/connections" 200
check_http GET "$URL/api/overview" 200

# ---- Group lifecycle (create -> games -> join -> filtered bootstrap -> leave -> delete) ----
# Unique name avoids collisions on reruns; the server assigns its own group ID,
# so we parse the returned id rather than assuming our name is the id.
GROUP_NAME="e2e-group-$(date +%s)-$$-$RANDOM"
check_http GET "$URL/api/groups" 200
CREATE="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -d "{\"name\":\"$GROUP_NAME\",\"disk_image\":\"win10-e2e\",\"description\":\"e2e\"}" \
  "$URL/api/groups" 2>/dev/null)"
GID="$(printf '%s' "$CREATE" | python -c "import sys,json; print((json.load(sys.stdin).get('group') or {}).get('id',''))" 2>/dev/null || true)"

if [ -z "$GID" ]; then
  nb_fail "create group returned no id (body: ${CREATE:0:160})"
else
  nb_pass "create group id=$GID"
  check_http GET "$URL/api/groups/games?query=" 200
  check_http GET "$URL/api/groups/$GID" 200

  # Build a game_ids list from the pool (up to 5) and assign to the group.
  GAME_IDS="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -H 'Content-Type: application/json' \
    "$URL/api/groups/games?query=" 2>/dev/null | \
    python -c "import sys,json; g=json.load(sys.stdin).get('games',[])[:5]; print(','.join('\"'+x['id']+'\"' for x in g))" 2>/dev/null || true)"
  if [ -n "$GAME_IDS" ]; then
    check_http POST "$URL/api/groups/$GID/games" 200 "{\"game_ids\":[$GAME_IDS]}"
  fi

  MACHINE="E2E-$(date +%s % 100000)"
  check_http POST "$URL/api/groups/$GID/join" 200 "{\"machine_id\":\"$MACHINE\"}"
  check_http GET "$URL/api/groups/machine?machine_id=$MACHINE" 200
  check_http GET "$URL/api/bootstrap?lang=zh-CN&machine_id=$MACHINE" 200

  # With a disk image set, diskless auth must echo it for a member machine.
  DISK="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST "$URL/api/diskless/auth?machine_id=$MACHINE" 2>/dev/null)"
  if printf '%s' "$DISK" | grep -q 'win10-e2e'; then
    nb_pass "diskless auth echoes group disk image"
  else
    nb_fail "diskless auth missing disk image (body: ${DISK:0:160})"
  fi

  check_http POST "$URL/api/groups/$GID/leave" 200 "{\"machine_id\":\"$MACHINE\"}"
  check_http DELETE "$URL/api/groups/$GID" 200
fi

nb_summary
exit $?
