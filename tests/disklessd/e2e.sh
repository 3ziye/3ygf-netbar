#!/usr/bin/env bash
# Standalone e2e for disklessd. URL override: DISKLESSD_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="disklessd/e2e"
URL="$DISKLESSD_URL"

rc=0
nb_require_service "$URL" "disklessd" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/status" 200
check_http GET "$URL/api/images" 200
check_http GET "$URL/api/sessions" 200
check_http GET "$URL/boot/script?machine_id=E2E-PC-01" 200

nb_summary
exit $?
