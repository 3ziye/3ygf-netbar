#!/usr/bin/env bash
# E2E for the c-ui Wails client. It talks to c-guardian locally:
# verify the c-guardian endpoints the UI consumes via C_GUARDIAN_URL.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="c-ui/e2e"
URL="$C_GUARDIAN_URL"

rc=0
nb_require_service "$URL" "c-ui (c-guardian)" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http_auth GET "$URL/api/bootstrap" 200
check_http_auth GET "$URL/api/menu" 200
check_http_auth GET "$URL/api/watchdog" 200

nb_summary
exit $?
