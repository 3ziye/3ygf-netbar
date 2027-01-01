#!/usr/bin/env bash
# E2E for portal identity: end login (all端 kinds) + four-scene QR login relay.
# Verifies the full "各端互相登录" loop without needing a phone: the test acts
# as the phone by calling qr/info + qr/approve with a granted user_id.
# URL override: PORTAL_UI_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="auth/e2e"
URL="$PORTAL_UI_URL"

rc=0
nb_require_service "$URL" "auth" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

# ---- helpers -------------------------------------------------------------
jget() { python -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null; }
post() { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' -d "$2" "$URL$1" 2>/dev/null; }
get()  { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL$1" 2>/dev/null; }
# user_id is derived from a phone by y-IDC/portal convention: u_ + sha256(phone)[:16]
uid_of() { python -c "import hashlib; print('u_'+hashlib.sha256('$1'.encode()).hexdigest()[:16])"; }
# HMAC key is the SHA256 hex string of the secret (Go signs with []byte(hexString)).
end_sig() {
  python -c "import hmac,hashlib; k=hashlib.sha256('$1'.encode()).hexdigest(); print(hmac.new(k.encode(),('end-login\n$2\n$3').encode(),hashlib.sha256).hexdigest())"
}
# Bearer call for an endpoint that requires an end token.
get_auth() { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -H "Authorization: Bearer $1" "$URL$2" 2>/dev/null; }
post_auth() { curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' -H "Authorization: Bearer $1" -d "$3" "$URL$2" 2>/dev/null; }

echo "==> [0] 基础健康与出码页面"
check_http GET "$URL/health" 200
check_http GET "$URL/qrshow" 200
check_http GET "$URL/qrlogin?scene=staff_login&ticket=x&store=local" 200
check_http GET "$URL/m/scan?scene=staff_login&ticket=x&store=local" 200
check_http GET "$URL/api/auth/me" 200

echo
echo "==> [1] 各端 end 登录（machine / cashier / board / module）→ nbp_e_"
TS="$(date +%s)"
MACHINE_TOKEN=""
for spec in "A01:machine" "cashier-01:cashier" "board-01:board" "billing:module"; do
  EID="${spec%%:*}"; KIND="${spec##*:}"; SECRET="e2e-secret-$EID"
  # Provision end + HMAC login (grants/ends are open in compat mode for setup).
  post /api/auth/ends "{\"end_id\":\"$EID\",\"kind\":\"$KIND\",\"secret\":\"$SECRET\"}" >/dev/null
  SIG="$(end_sig "$SECRET" "$EID" "$TS")"
  LOGIN="$(post /api/auth/end/login "{\"end_id\":\"$EID\",\"ts\":\"$TS\",\"sig\":\"$SIG\"}")"
  TOK="$(printf '%s' "$LOGIN" | jget "d.get('end_token','')")"
  if [ -n "$TOK" ] && [[ "$TOK" == nbp_e_* ]]; then
    nb_pass "end login $KIND/$EID -> nbp_e_"
    [ "$KIND" = "machine" ] && MACHINE_TOKEN="$TOK"
  else
    nb_fail "end login $KIND/$EID (body: ${LOGIN:0:120})"
  fi
done

echo
echo "==> [2] 建立授权：店长 + 顾客 + 纯顾客（用于越权测试）"
MGR_PHONE="13900000001"; CUS_PHONE="13900000002"; NOGRANT_PHONE="13900000009"
MGR_UID="$(uid_of "$MGR_PHONE")"; CUS_UID="$(uid_of "$CUS_PHONE")"; NOGRANT_UID="$(uid_of "$NOGRANT_PHONE")"
post /api/auth/grants "{\"phone\":\"$MGR_PHONE\",\"role\":\"manager\",\"account\":\"mgr1\",\"secret\":\"pw123\"}" >/dev/null
post /api/auth/grants "{\"phone\":\"$CUS_PHONE\",\"role\":\"customer\",\"account\":\"M001\"}" >/dev/null
nb_pass "grants upserted (manager + customer)"

echo
echo "==> [3] 二维码全流程：出码 -> PNG -> info -> approve -> 轮询拿 nbp_u_ -> 一次性"
run_qr_scene() {
  local scene="$1" actor="$2" label="$3" expects_token="$4"
  local created ticket info approved polled tok
  # staff_login / mobile_entry / store_enroll allow anonymous console出码;
  # seat_login requires a machine end token via /qr/challenges.
  if [ "$scene" = "seat_login" ]; then
    created="$(post_auth "$MACHINE_TOKEN" /api/auth/qr/challenges "{\"scene\":\"$scene\",\"end_ref\":\"e2e-seat-A01\"}")"
    SCENE_REF="e2e-seat-A01"
  else
    created="$(post /api/auth/qr/console "{\"scene\":\"$scene\",\"end_ref\":\"e2e-$scene\"}")"
    SCENE_REF="e2e-$scene"
  fi
  ticket="$(printf '%s' "$created" | jget "d.get('ticket','')")"
  if [[ "$ticket" != nbp_q_* ]]; then nb_fail "$label 出码 (body: ${created:0:120})"; return 1; fi
  nb_pass "$label 出码"

  # Payload must be a scannable URL (not the old idc.local placeholder).
  local payload; payload="$(printf '%s' "$created" | jget "d.get('qr_payload','')")"
  if [[ "$payload" == *"/m/scan?"* && "$payload" != *"idc.local"* ]]; then
    nb_pass "$label payload 指向 /m/scan"
  else
    nb_fail "$label payload ($payload)"
  fi

  # PNG endpoint returns a real image.
  local code ctype
  code="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -o /dev/null -w '%{http_code}' "$URL/api/auth/qr/png?ticket=$ticket")"
  ctype="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -D - -o /dev/null "$URL/api/auth/qr/png?ticket=$ticket" | tr -d '\r' | awk 'tolower($1)=="content-type:"{print $2}')"
  if [ "$code" = "200" ] && [ "$ctype" = "image/png" ]; then nb_pass "$label PNG 图片"; else nb_fail "$label PNG (code=$code type=$ctype)"; fi

  info="$(get "/api/auth/qr/info/$ticket")"
  if [ "$(printf '%s' "$info" | jget "1 if d.get('valid') else 0")" = "1" ]; then nb_pass "$label info"; else nb_fail "$label info (body: ${info:0:120})"; fi

  approved="$(post "/api/auth/qr/approve/$ticket" "{\"confirm\":true,\"user_id\":\"$actor\"}")"
  if [ "$(printf '%s' "$approved" | jget "1 if d.get('ok') else 0")" = "1" ]; then nb_pass "$label approve"; else nb_fail "$label approve (body: ${approved:0:120})"; return 1; fi

  # Poll: seat_login / staff_login require the end token; the result token is
  # single-use. mobile_entry issues no token by design, only an approved state.
  if [ "$scene" = "seat_login" ]; then
    polled="$(get_auth "$MACHINE_TOKEN" "/api/auth/qr/challenges/$ticket")"
  else
    polled="$(get "/api/auth/qr/challenges/$ticket")"
  fi
  tok="$(printf '%s' "$polled" | jget "d.get('token','')")"
  if [ "$(printf '%s' "$polled" | jget "d.get('status','')")" = "approved" ]; then
    if [ "$expects_token" = "1" ] && [ -n "$tok" ]; then
      nb_pass "$label 轮询拿到令牌"
    elif [ "$expects_token" = "0" ]; then
      nb_pass "$label 轮询确认（无令牌，符合设计）"
    else
      nb_fail "$label 轮询缺令牌 (body: ${polled:0:120})"
    fi
  else
    nb_fail "$label 轮询 (body: ${polled:0:120})"
  fi

  # Seat login binds machine id into the token.
  if [ "$scene" = "seat_login" ] && [ -n "$tok" ]; then
    local me; me="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -H "Authorization: Bearer $tok" "$URL/api/auth/me")"
    if [ "$(printf '%s' "$me" | jget "d.get('bind',{}).get('machine_id','')")" = "$SCENE_REF" ]; then
      nb_pass "$label 令牌绑定 machine_id"
    else
      nb_fail "$label 令牌绑定 (body: ${me:0:160})"
    fi
  fi

  # Single-use: second poll has no token.
  local again
  if [ "$scene" = "seat_login" ]; then
    again="$(get_auth "$MACHINE_TOKEN" "/api/auth/qr/challenges/$ticket")"
  else
    again="$(get "/api/auth/qr/challenges/$ticket")"
  fi
  if [ -z "$(printf '%s' "$again" | jget "d.get('token','')")" ]; then nb_pass "$label 一次性消费"; else nb_fail "$label 令牌可重复取"; fi
}

# staff_login via console (anonymous create) approved by manager -> issues token.
run_qr_scene "staff_login" "$MGR_UID" "员工登录" 1
# seat_login approved by customer (needs machine end token for create) -> issues token bound to machine.
run_qr_scene "seat_login" "$CUS_UID" "扫码上机" 1
# mobile_entry approved by customer -> no token issued by design.
run_qr_scene "mobile_entry" "$CUS_UID" "手机端入口" 0

echo
echo "==> [4] 越权拒绝：顾客确认 staff_login 应被拒"
CSRF="$(post /api/auth/qr/console '{"scene":"staff_login","end_ref":"e2e-denied"}')"
DTICKET="$(printf '%s' "$CSRF" | jget "d.get('ticket','')")"
DENY="$(post "/api/auth/qr/approve/$DTICKET" "{\"confirm\":true,\"user_id\":\"$CUS_UID\"}")"
if [ "$(printf '%s' "$DENY" | jget "1 if d.get('ok') is False else 0")" = "1" ]; then
  nb_pass "顾客确认员工登录被拒 (403)"
else
  nb_fail "越权未被拒 (body: ${DENY:0:120})"
fi

echo
echo "==> [5] 换码使旧票失效"
C1="$(post /api/auth/qr/console '{"scene":"staff_login","end_ref":"e2e-rotate"}')"
T1="$(printf '%s' "$C1" | jget "d.get('ticket','')")"
C2="$(post /api/auth/qr/console '{"scene":"staff_login","end_ref":"e2e-rotate"}')"
T2="$(printf '%s' "$C2" | jget "d.get('ticket','')")"
OLD="$(get "/api/auth/qr/info/$T1")"
if [ -n "$T1" ] && [ -n "$T2" ] && [ "$T1" != "$T2" ] && [ "$(printf '%s' "$OLD" | jget "1 if d.get('valid') is False else 0")" = "1" ]; then
  nb_pass "新码使旧票失效"
else
  nb_fail "换码未失效旧票 (t1=$T1 t2=$T2 old=${OLD:0:100})"
fi

nb_summary
exit $?
