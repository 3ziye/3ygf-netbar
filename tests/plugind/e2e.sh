#!/usr/bin/env bash
# Standalone e2e for plugind. URL override: PLUGIND_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="plugind/e2e"
: "${PLUGIND_URL:=http://127.0.0.1:22003}"
export PLUGIND_URL
URL="$PLUGIND_URL"

rc=0
nb_require_service "$URL" "plugind" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/marketing/overview" 200
check_http GET "$URL/api/patches/config" 200

nb_summary
exit $?
