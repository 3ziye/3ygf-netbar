#!/usr/bin/env bash
# API 契约测试：校验各端 /health、/metrics、X-Request-ID 与关键鉴权契约。
# 由 scripts/e2e.sh 在服务存活期间调用；单独执行需先自行启动各端服务。
set -u
LOG="${NETBAR_LOG:-/tmp/netbar}"
mkdir -p "$LOG"

PASS=0
FAIL=0
pass() { PASS=$((PASS+1)); echo "  PASS $*"; }
fail() { FAIL=$((FAIL+1)); echo "  FAIL $*"; }

get() { curl -s -m 8 --noproxy '*' -D "$1" "$2" 2>/dev/null; }
header() { grep -i "^$2:" "$1" | tail -1 | tr -d '\r' | awk -F': *' '{print $2}'; }

echo "==> API 契约校验"

# 1) 健康检查契约：ok + module + version + X-Request-ID
for spec in \
  "idc:21000" "portal-ui:22000" "cashierd:22001" "clientmgrd:22002" \
  "plugind:22003" "resource-layer3d:22004" "disklessd:22005" "cashier:24000"; do
  module="${spec%%:*}"
  port="${spec##*:}"
  hdr="$LOG/contract-$module.hdr"
  body="$(get "$hdr" "http://127.0.0.1:$port/health")"
  rid="$(header "$hdr" 'X-Request-ID')"
  ver="$(header "$hdr" 'X-NB-API-Version')"
  ok="$(printf '%s' "$body" | python -c "import sys,json; d=json.load(sys.stdin); print(1 if d.get('ok') is True and d.get('module') and d.get('version') else 0)" 2>/dev/null)"
  [ "$ok" = "1" ] && [ -n "$rid" ] && [ "$ver" = "1" ] && pass "$module /health (ok/module/version/X-Request-ID=$rid/X-NB-API-Version=$ver)" \
    || fail "$module /health contract (body=$body rid=$rid ver=$ver)"
done

# 1b) API 版本协商契约
code="$(curl -s -m 8 --noproxy '*' -H 'X-NB-API-Version: 99' -o /dev/null -w '%{http_code}' http://127.0.0.1:21000/health 2>/dev/null)"
[ "$code" = "400" ] && pass "IDC 不支持的 X-NB-API-Version 返回 400" || fail "不支持的 API 版本应返回 400，实际 $code"

# 1c) SSE 实时推送与任务队列契约（portal-ui）
sse_hdr="$LOG/contract-sse.hdr"
sse_body="$(curl -s -m 2 --noproxy '*' -D "$sse_hdr" "http://127.0.0.1:22000/api/events/stream?machine_id=CONTRACT01" 2>/dev/null || true)"
sse_ct="$(header "$sse_hdr" 'Content-Type')"
case "$sse_ct" in
  text/event-stream*) sse_ok=1 ;;
  *) sse_ok=0 ;;
esac
if [ "$sse_ok" = "1" ] && printf '%s' "$sse_body" | grep -q ': connected'; then
  pass "portal-ui /api/events/stream 返回 text/event-stream 且发送 connected 帧"
else
  fail "portal-ui /api/events/stream contract (ct=$sse_ct body=$(printf '%s' "$sse_body" | head -c 120))"
fi
qbody="$(curl -s -m 8 --noproxy '*' http://127.0.0.1:22000/api/queue/stats 2>/dev/null)"
qok="$(printf '%s' "$qbody" | python -c "import sys,json; d=json.load(sys.stdin); print(1 if d.get('enabled') is True and isinstance(d.get('stats'),dict) else 0)" 2>/dev/null)"
[ "$qok" = "1" ] && pass "portal-ui /api/queue/stats 返回任务队列统计" || fail "portal-ui /api/queue/stats contract (body=$qbody)"

# 2) Prometheus 指标契约
for port in 21000 22000 22001 22002 22003 22004 22005 24000; do
  body="$(curl -s -m 8 --noproxy '*' "http://127.0.0.1:$port/metrics" 2>/dev/null)"
  ok="$(printf '%s' "$body" | grep -q 'netbar_build_info' && printf '%s' "$body" | grep -q 'netbar_go_goroutines' && echo 1)"
  [ "$ok" = "1" ] && pass ":$port /metrics (netbar_build_info + netbar_go_goroutines)" \
    || fail ":$port /metrics contract"
done

# 3) 关键鉴权契约
code="$(curl -s -m 8 --noproxy '*' -o /dev/null -w '%{http_code}' http://127.0.0.1:21000/api/ops/audit 2>/dev/null)"
[ "$code" = "401" ] && pass "IDC /api/ops/audit 匿名返回 401" || fail "IDC /api/ops/audit 匿名应返回 401，实际 $code"
code="$(curl -s -m 8 --noproxy '*' -H 'Authorization: Bearer nbp_e_invalid' -o /dev/null -w '%{http_code}' http://127.0.0.1:22000/api/files/nonexistent 2>/dev/null)"
[ "$code" = "401" ] && pass "portal-ui /api/files/{id} 无效机器令牌返回 401" || fail "portal-ui /api/files/{id} 无效机器令牌应返回 401，实际 $code"
code="$(curl -s -m 8 --noproxy '*' -o /dev/null -w '%{http_code}' http://127.0.0.1:24000/api/state 2>/dev/null)"
[ "$code" = "401" ] && pass "cashier /api/state 匿名返回 401" || fail "cashier /api/state 匿名应返回 401，实际 $code"

echo "==> 契约结果: PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
