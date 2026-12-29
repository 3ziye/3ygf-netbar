#!/usr/bin/env bash
# E2E for the cashier-ui desktop client. It talks to cashier locally:
# verify the cashier endpoints the UI consumes via CASHIER_URL.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashier-ui/e2e"
URL="$CASHIER_URL"

rc=0
nb_require_service "$URL" "cashier-ui (cashier)" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

nb_cashier_token >/dev/null
check_http GET "$URL/health" 200
check_http GET "$URL/api/calls" 200
check_http GET "$URL/api/shifts/current" 200

nb_summary
exit $?
