#!/usr/bin/env bash
# Standalone e2e for 3zy-IDC (IDC). URL override: IDC_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="3zy-IDC/e2e"
URL="$IDC_URL"

rc=0
nb_require_service "$URL" "3zy-IDC" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/servers" 200
check_http GET "$URL/api/menu" 200

nb_summary
exit $?
