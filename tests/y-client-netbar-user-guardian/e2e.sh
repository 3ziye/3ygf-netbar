#!/usr/bin/env bash
# Standalone e2e for y-client-netbar-user-guardian. URL override: Y_CLIENT_NETBAR_USER_GUARDIAN_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-netbar-user-guardian/e2e"
URL="$Y_CLIENT_NETBAR_USER_GUARDIAN_URL"

rc=0
nb_require_service "$URL" "y-client-netbar-user-guardian" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http_auth GET "$URL/api/bootstrap" 200
check_http_auth GET "$URL/api/watchdog" 200

nb_summary
exit $?
