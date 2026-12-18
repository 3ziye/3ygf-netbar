#!/usr/bin/env bash
# E2E for the portal-dashboard Electron app. It has no HTTP server of its
# own: verify the portald endpoints the dashboard polls via PORTALD_URL.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portal-dashboard/e2e"
URL="$PORTALD_URL"

rc=0
nb_require_service "$URL" "portal-dashboard (portald)" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/bootstrap?lang=zh-CN" 200
check_http GET "$URL/api/connections" 200
check_http GET "$URL/api/modules" 200

nb_summary
exit $?
