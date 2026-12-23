#!/usr/bin/env bash
# Standalone e2e for y-client-cashier: console page, local validations, call ack, and
# the license-gated P1 proxies (orders / deposits / shifts / reports).
# URL override: CASHIERUI_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-cashier/e2e"
URL="$CASHIERUI_URL"

rc=0
nb_require_service "$URL" "y-client-cashier" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

nb_json() {
  python -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null
}

check_http GET "$URL/health" 200
check_http GET "$URL/api/state" 200
check_http GET "$URL/api/operations" 200
check_http GET "$URL/api/calls" 200
check_http GET "$URL/" 200

# Console page serves the redesigned workbench (machine map + grouped nav + collapsed debug).
PAGE="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL/" 2>/dev/null)"
for kw in 'data-page="desk"' '营业台' '订单流水' '交接班' '调试 / 原始响应'; do
  if printf '%s' "$PAGE" | grep -qF "$kw"; then
    nb_pass "console page contains $kw"
  else
    nb_fail "console page missing $kw"
  fi
done

# Local request validation runs before the portal call and needs no license.
check_http POST "$URL/api/deposits" 400 '{}'
check_http GET "$URL/api/member/ledger" 400
check_http POST "$URL/api/calls/e2e-selftest/ack" 400 '{"status":"bogus"}'
check_http POST "$URL/api/remote-command" 400 '{"machine_id":"A01","action":"reboot"}'
check_http POST "$URL/api/orders/e2e-missing/refund" 400 'not-json'
check_http POST "$URL/api/orders/e2e-missing/settle" 400 'not-json'
check_http POST "$URL/api/shifts/open" 400 'not-json'
check_http POST "$URL/api/checkout" 400 '{}'

# Call ack is stored locally in y-client-cashier SQLite: mark one pending call handled,
# verify the list reflects it, then restore the original pending state.
CALLS="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL/api/calls" 2>/dev/null)"
CALL_ID="$(printf '%s' "$CALLS" | nb_json "next((c.get('id') for c in d.get('calls',[]) if c.get('status')=='pending'),'')")"
if [ -n "$CALL_ID" ]; then
  ACK_CODE="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -o /dev/null -w '%{http_code}' \
    -X POST -H 'Content-Type: application/json' -d '{"status":"handled","operator":"e2e"}' \
    "$URL/api/calls/$CALL_ID/ack" 2>/dev/null)"
  if [ "$ACK_CODE" = "200" ]; then
    nb_pass "POST /api/calls/$CALL_ID/ack [200]"
  else
    nb_fail "POST /api/calls/$CALL_ID/ack (expected 200, got $ACK_CODE)"
  fi
  CALLS_ACKED="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL/api/calls" 2>/dev/null)"
  SEEN="$(printf '%s' "$CALLS_ACKED" | nb_json "next((1 for c in d.get('calls',[]) if c.get('id')=='$CALL_ID' and c.get('status')=='handled' and c.get('operator')=='e2e'),0)")"
  if [ "$SEEN" = "1" ]; then
    nb_pass "GET /api/calls reflects handled status for $CALL_ID"
  else
    nb_fail "GET /api/calls did not reflect handled status for $CALL_ID"
  fi
  curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' \
    -d '{"status":"pending","operator":"e2e"}' "$URL/api/calls/$CALL_ID/ack" > /dev/null 2>&1
else
  nb_skip "call ack persistence (no pending call available)"
fi

# P1 proxies go through portal and are rejected (403) when the store license is invalid.
# Probe once: when the license gate blocks them, report a SKIP instead of false failures.
ORD_CODE="$(nb_http_code "$URL/api/orders" "$HTTP_TIMEOUT")"
if [ "$ORD_CODE" = "403" ]; then
  nb_skip "license-gated P1 proxies (orders/deposits/shifts/reports): portal returned 403 (invalid or missing store license)"
else
  TODAY="$(date +%Y-%m-%d)"
  check_http GET "$URL/api/orders" 200
  check_http GET "$URL/api/orders?kind=checkout" 200
  check_http GET "$URL/api/orders?status=paid" 200
  check_http GET "$URL/api/orders?account=e2e-user" 200
  check_http GET "$URL/api/orders?machine_id=E01&date=$TODAY" 200
  check_http GET "$URL/api/member/ledger?account=e2e-user" 200
  check_http GET "$URL/api/deposits" 200
  check_http GET "$URL/api/deposits?status=open" 200
  check_http GET "$URL/api/deposits?machine_id=E01" 200
  check_http GET "$URL/api/shifts/current" 200
  check_http GET "$URL/api/shifts" 200
  check_http GET "$URL/api/reports/daily" 200
  check_http GET "$URL/api/reports/daily?date=$TODAY" 200
  # Nonexistent orders/deposits surface as 409 from y-server-cashier through the proxy chain.
  check_http POST "$URL/api/orders/e2e-missing/refund" 409 '{"amount":1,"reason":"e2e","operator":"e2e"}'
  check_http POST "$URL/api/orders/e2e-missing/settle" 409 '{"amount":1,"payment_method":"cash","operator":"e2e"}'
  check_http POST "$URL/api/deposits/e2e-missing/refund" 409 '{"amount":1,"operator":"e2e"}'
fi

nb_summary
exit $?
