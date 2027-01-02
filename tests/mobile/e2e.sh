#!/usr/bin/env bash
# E2E for the mobile relay chain: IDC 手机端登录 -> /m/scan H5 托管 ->
# mobile.call 中继（读/控制/二次确认/幂等/指令结果查询）。
# Depends on the scripts/e2e.sh environment: IDC (:21000) + portal-ui (:22000)
# connected as server-01 (portal reports to IDC via server-secret).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="mobile/e2e"
IDC="$IDC_URL"
PORTAL="$PORTAL_UI_URL"

rc=0
nb_require_service "$IDC" "IDC" || rc=$?
nb_require_service "$PORTAL" "portal-ui" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

jget() { python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null; }
post()  { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' -d "$2" "$1" 2>/dev/null; }
get()   { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$1" 2>/dev/null; }
mcall() { # <server> <action> <body> <token> -> IDC 中继调用
  curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $4" -d "$3" "$IDC/api/mobile/store/$1/$2" 2>/dev/null
}

echo "==> [1] IDC 公网入口 /m/* H5 托管（未构建时按脚本提示失败）"
check_http GET "$IDC/m/" 200
check_http GET "$IDC/m/scan?scene=mobile_entry&ticket=x&store=server-01" 200

echo
echo "==> [2] portal 二维码 payload 统一指向 /m/scan"
CREATED="$(post "$PORTAL/api/auth/qr/console" '{"scene":"mobile_entry","end_ref":"mobile-e2e"}')"
PAYLOAD="$(printf '%s' "$CREATED" | jget "d.get('qr_payload','')")"
if [[ "$PAYLOAD" == *"/m/scan?"* ]]; then
  nb_pass "qr_payload 指向 /m/scan"
else
  nb_fail "qr_payload 未指向 /m/scan ($PAYLOAD)"
fi

echo
echo "==> [3] 手机端 OTP 登录（mobile-demo 验证码）"
PHONE="13800138077"
OTP="$(post "$IDC/api/mobile/otp/send" "{\"phone\":\"$PHONE\"}")"
CODE="$(printf '%s' "$OTP" | jget "d.get('demo_code','')")"
if [ -n "$CODE" ]; then
  nb_pass "OTP 下发返回 demo_code"
else
  nb_fail "OTP 下发无 demo_code (body: ${OTP:0:120})"
fi
LOGIN="$(post "$IDC/api/mobile/otp/verify" "{\"phone\":\"$PHONE\",\"code\":\"$CODE\"}")"
MTOK="$(printf '%s' "$LOGIN" | jget "d.get('token','')")"
MUID="$(printf '%s' "$LOGIN" | jget "d.get('user_id','')")"
if [ -n "$MTOK" ]; then
  nb_pass "OTP 校验换取手机令牌"
else
  nb_fail "OTP 校验失败 (body: ${LOGIN:0:160})"
  nb_summary
  exit 1
fi

echo
echo "==> [3.5] 本机号码一键登录（mobile-demo：token 即手机号）"
OT="$(post "$IDC/api/mobile/onetap/login" '{"token":"13800138077"}')"
OT_UID="$(printf '%s' "$OT" | jget "d.get('user_id','')")"
if [ "$(printf '%s' "$OT" | jget "1 if d.get('token','').startswith('nbi_u_') else 0")" = "1" ] && [ "$OT_UID" = "$MUID" ]; then
  nb_pass "一键登录与 OTP 登录派生同一 user_id"
else
  nb_fail "一键登录异常 (body: ${OT:0:160})"
fi

echo
echo "==> [4] mobile.call 中继：角色门禁（无授权顾客被拒）"
NOGRANT_PHONE="13800138078"
OTP2="$(post "$IDC/api/mobile/otp/send" "{\"phone\":\"$NOGRANT_PHONE\"}")"
CODE2="$(printf '%s' "$OTP2" | jget "d.get('demo_code','')")"
LOGIN2="$(post "$IDC/api/mobile/otp/verify" "{\"phone\":\"$NOGRANT_PHONE\",\"code\":\"$CODE2\"}")"
TOK2="$(printf '%s' "$LOGIN2" | jget "d.get('token','')")"
# IDC 通道回包为 {ok:true, data:{<portal 原始回包>}}：断言取 data 内层。
DENIED="$(mcall server-01 store.overview '{}' "$TOK2")"
if [ "$(printf '%s' "$DENIED" | jget "1 if (d.get('data') or {}).get('ok') is False else 0")" = "1" ]; then
  nb_pass "无本店授权的顾客调用被拒"
else
  nb_fail "无授权调用未被拒 (body: ${DENIED:0:160})"
fi

echo
echo "==> [5] 建立授权（店长）后中继读动作"
post "$PORTAL/api/auth/grants" "{\"phone\":\"$PHONE\",\"role\":\"manager\",\"account\":\"mbs\",\"secret\":\"pw123\"}" >/dev/null
OVERVIEW="$(mcall server-01 store.overview '{}' "$MTOK")"
ME_CODE="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -H "Authorization: Bearer $MTOK" -o /dev/null -w '%{http_code}' "$IDC/api/mobile/me")"
[ "$ME_CODE" = "200" ] && nb_pass "GET /api/mobile/me [200]" || nb_fail "GET /api/mobile/me (got $ME_CODE)"
if [ "$(printf '%s' "$OVERVIEW" | jget "1 if (d.get('data') or {}).get('ok') else 0")" = "1" ]; then
  nb_pass "store.overview 中继返回门店概览"
else
  nb_fail "store.overview 中继失败 (body: ${OVERVIEW:0:200})"
fi
MACHINES="$(mcall server-01 machines.list '{}' "$MTOK")"
if [ "$(printf '%s' "$MACHINES" | jget "1 if isinstance((d.get('data') or {}).get('machines'), (list, dict)) else 0")" = "1" ]; then
  nb_pass "machines.list 返回机位列表"
else
  nb_fail "machines.list 失败 (body: ${MACHINES:0:160})"
fi

echo
echo "==> [6] 控制动作：缺确认被拒 -> 确认后下发 -> 幂等重放 -> 结果可查"
RID="mb-e2e-$(date +%s)-$RANDOM"
NOCONFIRM="$(mcall server-01 command.lock "{\"params\":{\"machine_id\":\"A01\"}}" "$MTOK")"
if [ "$(printf '%s' "$NOCONFIRM" | jget "1 if (d.get('data') or {}).get('ok') is False else 0")" = "1" ]; then
  nb_pass "控制动作缺 confirm 被拒"
else
  nb_fail "缺 confirm 未被拒 (body: ${NOCONFIRM:0:160})"
fi
CMD="$(mcall server-01 command.lock "{\"params\":{\"machine_id\":\"A01\"},\"request_id\":\"$RID\",\"confirm\":true}" "$MTOK")"
CMD_ID="$(printf '%s' "$CMD" | jget "(d.get('data') or {}).get('command_id','')")"
if [ -n "$CMD_ID" ]; then
  nb_pass "command.lock 确认后下发（command_id=$CMD_ID）"
else
  nb_fail "command.lock 失败 (body: ${CMD:0:200})"
fi
REPLAY="$(mcall server-01 command.lock "{\"params\":{\"machine_id\":\"A01\"},\"request_id\":\"$RID\",\"confirm\":true}" "$MTOK")"
if [ "$(printf '%s' "$REPLAY" | jget "1 if (d.get('data') or {}).get('idempotent') else 0")" = "1" ] && \
   [ "$(printf '%s' "$REPLAY" | jget "(d.get('data') or {}).get('command_id','')")" = "$CMD_ID" ]; then
  nb_pass "同 request_id 重放命中幂等缓存"
else
  nb_fail "幂等重放不符 (body: ${REPLAY:0:160})"
fi
STATUS="$(mcall server-01 command.status "{\"params\":{\"command_id\":\"$CMD_ID\"}}" "$MTOK")"
if [ "$(printf '%s' "$STATUS" | jget "1 if (d.get('data') or {}).get('ok') else 0")" = "1" ]; then
  nb_pass "command.status 可查指令执行结果"
else
  nb_fail "command.status 失败 (body: ${STATUS:0:160})"
fi

echo
echo "==> [7] 会员上机状态、在线会话与服务端注销"
SESS="$(mcall server-01 session.status '{}' "$MTOK")"
if [ "$(printf '%s' "$SESS" | jget "1 if (d.get('data') or {}).get('ok') else 0")" = "1" ]; then
  nb_pass "session.status 中继返回上机状态"
else
  nb_fail "session.status 失败 (body: ${SESS:0:160})"
fi
SLIST="$(mcall server-01 sessions.list '{}' "$MTOK")"
if [ "$(printf '%s' "$SLIST" | jget "1 if isinstance((d.get('data') or {}).get('sessions'), list) else 0")" = "1" ]; then
  nb_pass "sessions.list 中继返回在线会话列表"
else
  nb_fail "sessions.list 失败 (body: ${SLIST:0:160})"
fi
LOGOUT="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOK2" -d '{}' "$IDC/api/mobile/logout")"
LOGOUT_CODE="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -H "Authorization: Bearer $TOK2" -o /dev/null -w '%{http_code}' "$IDC/api/mobile/me")"
if [ "$(printf '%s' "$LOGOUT" | jget "1 if d.get('ok') else 0")" = "1" ] && [ "$LOGOUT_CODE" = "401" ]; then
  nb_pass "POST /api/mobile/logout 吊销令牌（/api/mobile/me 401）"
else
  nb_fail "mobile.logout 未吊销令牌 (me=$LOGOUT_CODE)"
fi

nb_summary
exit $?
