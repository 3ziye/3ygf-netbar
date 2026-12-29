#!/usr/bin/env bash
# Standalone e2e for cashier: console page, local validations, and
# the license-gated P1 proxies (orders / deposits / shifts / reports).
# URL override: CASHIER_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashier/e2e"
URL="$CASHIER_URL"

rc=0
nb_require_service "$URL" "cashier" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

nb_cashier_token >/dev/null
OP_TOKEN="$NB_CASHIER_TOKEN"
check_http GET "$URL/health" 200
check_http GET "$URL/" 200
for p in /api/state /api/operations /api/calls; do
  code="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -o /dev/null -w '%{http_code}' \
    -H "X-Operator-Token: $OP_TOKEN" "$URL$p" 2>/dev/null)"
  if [ "$code" = "200" ]; then nb_pass "GET $p"; else nb_fail "GET $p ($code)"; fi
done

# Console page serves the redesigned workbench (machine map + grouped nav + theme switch + status bar).
PAGE="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL/" 2>/dev/null)"
for kw in 'data-page="desk"' '营业台' '订单流水' '交接班' 'id="themeBtn"' 'id="statusbar"' 'netbar.cashier.theme' '/__cashier-ui/theme' '--header-a:#ffffff' '--accent-rgb:2,132,199' 'id="orders-pager"' 'id="shifts-pager"' 'ORDERS_PAGE_OVERHEAD = 340' 'SHIFTS_PAGE_OVERHEAD = 560'; do
  if printf '%s' "$PAGE" | grep -qF -- "$kw"; then
    nb_pass "console page contains $kw"
  else
    nb_fail "console page missing $kw"
  fi
done
for kw in '调试 / 原始响应' 'showDebug'; do
  if printf '%s' "$PAGE" | grep -qF -- "$kw"; then
    nb_fail "console page still contains $kw"
  else
    nb_pass "console page removed $kw"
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
  # Nonexistent orders/deposits surface as 409 from cashierd through the proxy chain.
  check_http POST "$URL/api/orders/e2e-missing/refund" 409 '{"amount":1,"reason":"e2e","operator":"e2e"}'
  check_http POST "$URL/api/orders/e2e-missing/settle" 409 '{"amount":1,"payment_method":"cash","operator":"e2e"}'
  check_http POST "$URL/api/deposits/e2e-missing/refund" 409 '{"amount":1,"operator":"e2e"}'
fi

nb_summary
exit $?
