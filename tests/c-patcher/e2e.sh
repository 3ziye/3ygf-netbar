#!/usr/bin/env bash
# Standalone e2e for c-patcher's peer HTTP endpoint. URL override: C_PATCHER_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="c-patcher/e2e"
URL="$C_PATCHER_URL"

rc=0
nb_require_service "$URL" "c-patcher" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/ping" 200

nb_summary
exit $?
