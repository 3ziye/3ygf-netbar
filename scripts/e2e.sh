#!/usr/bin/env bash
# Full end-to-end check: IDC + 8 server programs + guardian + cashier.
# Usage: bash scripts/e2e.sh
# All services are started in this one shell invocation so they are reaped on exit.
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CURL="curl -s -m 10 --noproxy '*'"
LOG="${NETBAR_LOG:-/tmp/netbar}"
FAIL=0
SECRET="e2e-cashier-secret"
CASHIER="http://127.0.0.1:19300"

mkdir -p "$LOG"
cleanup() {
  tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid rest; do
    name="${name//\"/}"
    case "$name" in
      idcd.exe|portald.exe|guardiand.exe|billingd.exe|clientmgrd.exe|\
      layer3d.exe|disklessd.exe|cashierd.exe|patchd.exe|electron.exe)
        taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
        ;;
    esac
  done
}
cleanup
sleep 1

check() {
  local label="$1" condition="$2"
  if [ "$condition" = "1" ]; then
    echo "  PASS $label"
  else
    echo "  FAIL $label"
    FAIL=$((FAIL+1))
  fi
}
json_get() {
  python -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null
}

echo "==> 启动 IDC (:19000)"
(cd "$ROOT/3zy-IDC" && ./bin/idcd.exe -addr :19000 -db data/idcd.db \
   -server-secrets "server-01:netbar-secret,layer3-01:netbar-secret" > "$LOG/idcd.log" 2>&1 &)
sleep 3
# portald 的授权门禁在 IDC 登录成功后会严格执行，先给门店发长期授权，否则实名核验等收费接口 403。
ADMIN_TOKEN_EARLY=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:19000/api/login | json_get "d.get('token','')")
$CURL -X POST -H "X-Admin-Token: $ADMIN_TOKEN_EARLY" -H 'Content-Type: application/json' \
  -d '{"server_id":"server-01","store_name":"e2e 演示店","seats":200,"valid_until":"2099-12-31"}' \
  http://127.0.0.1:19000/api/licenses > /dev/null

echo "==> 启动服务端 6 个业务模块 + layer3 (:19220)"
for spec in "billing|billingd" "clientmgr|clientmgrd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  (cd "$ROOT/3zy-server/$dir" && ./bin/$bin.exe -db "data/$bin.db" > "$LOG/$bin.log" 2>&1 &)
done
(cd "$ROOT/3zy-layer3" && ./bin/layer3d.exe -addr :19220 -idc http://127.0.0.1:19000 \
  -server-id layer3-01 -secret netbar-secret -data data -db data/layer3d.db -chunk 4 > "$LOG/layer3d.log" 2>&1 &)
if [ ! -x "$ROOT/3zy-diskless/bin/disklessd.exe" ]; then
  (cd "$ROOT/3zy-diskless" && go build -o bin/disklessd.exe ./cmd/disklessd) || echo "    disklessd 构建失败"
fi
[ -x "$ROOT/3zy-diskless/bin/disklessd.exe" ] && \
(cd "$ROOT/3zy-diskless" && ./bin/disklessd.exe -addr :9105 -strict-auth=false -data data > "$LOG/disklessd.log" 2>&1 &)
sleep 4

echo "==> 启动 portald (:19001) + guardiand (:19100) + cashierd (:19300)"
(cd "$ROOT/3zy-server/portal" && ./bin/portald.exe -addr :19001 -idc http://127.0.0.1:19000 \
  -cache cache -lang zh-CN -db data/portald.db -server-id server-01 \
  -server-secret netbar-secret -cashier-secret "$SECRET" > "$LOG/portald.log" 2>&1 &)
sleep 4
(cd "$ROOT/3zy-client/guardian" && ./bin/guardiand.exe -addr 127.0.0.1:19100 \
  -portal http://127.0.0.1:19001 -machine-id A01 -data data -games-root games -apps-root apps \
  > "$LOG/guardiand.log" 2>&1 &)
mkdir -p "$ROOT/3zy-cashier/bin/data"
(cd "$ROOT/3zy-cashier" && ./bin/cashierd.exe -addr :19300 -portal http://127.0.0.1:19001 \
  -secret "$SECRET" -db data/cashierd.db > "$LOG/cashierd.log" 2>&1 &)
if [ -x "$ROOT/3zy-client/patcher/bin/patchd.exe" ]; then
  mkdir -p "$ROOT/3zy-client/patcher/data"
  (cd "$ROOT/3zy-client/patcher" && ./bin/patchd.exe -portal http://127.0.0.1:19001 \
    -poll 2s -db data/patchd.db > "$LOG/patchd.log" 2>&1 &)
fi
sleep 4

echo
echo "==> [1] 各端健康状态"
for spec in "IDC:19000" "billing:9101" "clientmgr:9103" \
            "layer3:19220" "diskless:9105" "portal:19001" "guardian:19100" "cashier:19300"; do
  name="${spec%%:*}"; port="${spec##*:}"
  case "$name" in
    IDC) path=/health ;; portal) path=/health ;; guardian) path=/health ;; cashier) path=/health ;;
    layer3) path=/health ;; *) path=/health ;;
  esac
  code=$($CURL -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port$path")
  check "$name :$port" "$([ "$code" = "200" ] && echo 1 || echo 0)"
done

echo
echo "==> [2] 计费费率规则 + 收银闭环"
# Clear seats left over from earlier runs so the check is repeatable.
$CURL -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E01"}' http://127.0.0.1:9101/api/checkout > /dev/null
$CURL -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E02"}' http://127.0.0.1:9101/api/checkout > /dev/null
$CURL -X POST -H 'Content-Type: application/json' \
  -d '{"id":"e2e-vip","name":"VIP 测试价","scope":"member","match":"vip","hourly_price":2,"daily_cap":100,"priority":9}' \
  http://127.0.0.1:9101/api/pricing-rules > /dev/null

TOKEN_FILE="$APPDATA/netbar/guardian.token"
[ -f "$TOKEN_FILE" ] || TOKEN_FILE="/c/Users/jacky/AppData/Roaming/netbar/guardian.token"
GTOKEN=$(cat "$TOKEN_FILE" 2>/dev/null || true)

VERIFY=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"E01","account":"e2e-user","real_name":"测试用户","id_number":"110101199001011234"}' \
  http://127.0.0.1:19300/api/verify)
VTOKEN=$(echo "$VERIFY" | json_get "d.get('verification_token','')")
check "实名核验返回一次性凭证" "$([ -n "$VTOKEN" ] && echo 1 || echo 0)"

CARD=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"e2e-user\",\"name\":\"测试用户\",\"level\":\"vip\",\"initial_balance\":50,\"verification_token\":\"$VTOKEN\"}" \
  http://127.0.0.1:19300/api/cards)
check "开卡成功" "$(echo "$CARD" | json_get "1 if d.get('ok') else 0")"

CHECKIN=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"E01","account":"e2e-user","room_type":"hall"}' \
  http://127.0.0.1:19300/api/checkin)
PRICE=$(echo "$CHECKIN" | json_get "d.get('session',{}).get('hourly_price',0)")
SID=$(echo "$CHECKIN" | json_get "d.get('session',{}).get('session_id','')")
check "按会员等级锁定 2 元/小时" "$([ "$PRICE" = "2" ] && echo 1 || echo 0)"
check "上机会话已创建" "$([ -n "$SID" ] && echo 1 || echo 0)"

SESSION=$($CURL "http://127.0.0.1:19001/api/billing/session?machine_id=E01")
check "portald 计费代理可见会话" "$(echo "$SESSION" | json_get "1 if d.get('session_id') else 0")"

BILL=$($CURL "http://127.0.0.1:19300/api/billing?machine_id=E01")
check "收银台计费查询可见会话" "$(echo "$BILL" | json_get "1 if d.get('session_id') else 0")"

RENEW=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"e2e-user\",\"amount\":20,\"reference\":\"MT-E2E-$(date +%s)-$RANDOM\"}" http://127.0.0.1:9101/api/session/renew)
check "充值续费扩展进行中会话" "$(echo "$RENEW" | json_get "1 if d.get('extended',0)>=1 else 0")"

SWITCH=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"session_id\":\"$SID\",\"new_machine_id\":\"E02\"}" http://127.0.0.1:19300/api/switch)
check "换机到 E02" "$(echo "$SWITCH" | json_get "1 if d.get('session',{}).get('machine_id')=='E02' else 0")"

$CURL -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E02"}' \
  http://127.0.0.1:19300/api/checkout > /dev/null
SESSION_CODE=$($CURL -o /dev/null -w '%{http_code}' 'http://127.0.0.1:9101/api/session?machine_id=E02')
check "下机结算完成" "$([ "$SESSION_CODE" = "404" ] && echo 1 || echo 0)"

echo
echo "==> [3] IDC 资源编号 API"
ADMIN_TOKEN=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:19000/api/login | json_get "d.get('token','')")
IMPORT=$($CURL -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"overwrite":true,"resources":[{"code":"WEB-E2E01","kind":"game","name":"端到端活动页","version":"1.0","category":"网吧游戏","target":"https://example.com","launch_type":"url"}]}' \
  http://127.0.0.1:19000/api/resources/bulk-import)
check "按编号批量导入" "$(echo "$IMPORT" | json_get "1 if d.get('created',0)==1 else 0")"
BY_CODE=$($CURL "http://127.0.0.1:19000/api/resources/by-code?code=WEB-E2E01")
check "按编号查询" "$(echo "$BY_CODE" | json_get "1 if d.get('count',0)==1 else 0")"
AUDIT=$($CURL -H "X-Admin-Token: $ADMIN_TOKEN" \
  "http://127.0.0.1:19000/api/resources/code-audits?code=WEB-E2E01")
check "编号变更审计" "$(echo "$AUDIT" | json_get "1 if d.get('count',0)>=1 else 0")"

echo
echo "==> [4] portald 聚合与指令统计"
$CURL -X POST http://127.0.0.1:19001/api/sync > /dev/null
MODULES=$($CURL http://127.0.0.1:19001/api/modules)
check "模块连接状态可读" "$(echo "$MODULES" | json_get "1 if isinstance(d,dict) and len(d)>=3 else 0")"
STATS=$($CURL http://127.0.0.1:19001/api/commands/stats)
check "指令分类统计可读" "$(echo "$STATS" | json_get "1 if 'by_status' in d else 0")"
BOOT=$($CURL "http://127.0.0.1:19001/api/bootstrap?lang=zh-CN")
check "bootstrap 聚合可用" "$(echo "$BOOT" | json_get "1 if 'menu' in d else 0")"

echo
echo "==> [4b] 无盘服务 disklessd"
check "diskless 状态可读" "$($CURL http://127.0.0.1:9105/api/status | json_get "1 if 'images' in d else 0")"
$CURL -X POST http://127.0.0.1:9105/api/images -d '{"name":"e2e-img","size_gb":1}' > /dev/null
DSESSION=$($CURL -X POST http://127.0.0.1:9105/api/session -d '{"machine_id":"E2E-PC-01"}')
check "机位挂载会话" "$(echo "$DSESSION" | json_get "1 if d.get('ok') else 0")"
DSID=$(echo "$DSESSION" | json_get "d['session']['id']")
check "差分块写入" "$($CURL -X POST --data-binary '0123456789abcdef' http://127.0.0.1:9105/api/session/$DSID/chunk/1 | json_get "1 if d.get('ok') else 0")"
check "秒级还原" "$($CURL -X POST http://127.0.0.1:9105/api/session/$DSID/reset | json_get "1 if d.get('ok') else 0")"

echo
echo "==> [5] 守护服务与收银台页面"
check "守护服务健康" "$($CURL http://127.0.0.1:19100/health | json_get "1 if d.get('ok') else 0")"
PAGE_CODE=$($CURL -o /dev/null -w '%{http_code}' http://127.0.0.1:19300/)
check "收银台页面可访问" "$([ "$PAGE_CODE" = "200" ] && echo 1 || echo 0)"

echo
echo "==> [6] 各端联通（会员计费 / 呼叫闭环 / 补丁上报）"
# 会员钱包在 billingd：开卡 → 查询 → 充值（会话续费幂等）闭环。
$CURL -X POST -H 'Content-Type: application/json' -d '{"account":"e2e-vip","name":"e2e会员","level":"vip"}' \
  http://127.0.0.1:9101/api/members > /dev/null
MEM=$($CURL "http://127.0.0.1:9101/api/members?account=e2e-vip")
check "会员钱包建卡可查（billingd）" "$(echo "$MEM" | json_get "1 if d.get('member',{}).get('level')=='vip' else 0")"
IDENT=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"E01","account":"e2e-vip","real_name":"测试","id_number":"110101199001010011","verified":true}' \
  http://127.0.0.1:9101/api/identity)
check "实名记录入 billingd" "$([[ "$IDENT" == *id_masked* ]] && echo 1 || echo 0)"

# 呼叫要求有进行中的会话：先以 guest 登录 A01，全部检查结束后注销恢复原状。
$CURL -X POST -H "X-NetBar-Token: $GTOKEN" -H 'Content-Type: application/json' \
  -d '{"machine_id":"A01","account":"guest"}' http://127.0.0.1:19100/api/session/login > /dev/null
[ -n "$GTOKEN" ] && $CURL -X POST -H "X-NetBar-Token: $GTOKEN" -H 'Content-Type: application/json' \
  -d '{"message":"e2e 联通呼叫网管"}' http://127.0.0.1:19100/api/call > /dev/null
sleep 7
CMDS=$($CURL "http://127.0.0.1:9103/api/commands?machine_id=A01")
check "呼叫事件生成网管指令（call_staff）" "$([[ "$CMDS" == *call_staff* ]] && echo 1 || echo 0)"

CALLS=$($CURL http://127.0.0.1:19300/api/calls)
check "收银台呼叫列表可见留言" "$([[ "$CALLS" == *e2e\ 联通呼叫网管* ]] && echo 1 || echo 0)"

CALL_ID=$(echo "$CALLS" | json_get "next((c.get('id') for c in d.get('calls',[]) if c.get('status')=='pending'),'')")
if [ -n "$CALL_ID" ]; then
  ACK=$($CURL -X POST -H 'Content-Type: application/json' -d '{"status":"handled","operator":"e2e"}' \
    "$CASHIER/api/calls/$CALL_ID/ack")
  check "收银台确认呼叫已处理" "$(echo "$ACK" | json_get "1 if d.get('ok') and d.get('status')=='handled' and d.get('operator')=='e2e' else 0")"
  CALLS_AFTER=$($CURL "$CASHIER/api/calls")
  check "呼叫列表反映已处理状态与操作员" "$(echo "$CALLS_AFTER" | json_get "next((1 for c in d.get('calls',[]) if c.get('id')=='$CALL_ID' and c.get('status')=='handled' and c.get('operator')=='e2e' and c.get('acked_at')),0)")"
else
  check "收银台确认呼叫已处理" 0
fi

$CURL -X POST -H "X-NetBar-Token: $GTOKEN" http://127.0.0.1:19100/api/session/logout > /dev/null

BADCMD=$($CURL -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E01","action":"reboot"}' http://127.0.0.1:19300/api/remote-command)
check "远程锁机拒绝非法动作" "$([[ "$BADCMD" == *lock\ /\ unlock* ]] && echo 1 || echo 0)"

PATCH_ZIP="3zy-client/patcher/data/e2e-patch.zip"
PATCH_VER="e2e-$(date +%s)-$RANDOM"
# 内容里嵌入唯一 version：保证每次 zip 的 hash 不同，否则 IDC 按 name+version+日期 派生同一 ID/hash，
# patchd 的 IsApplied(id,hash) 会命中旧记录而跳过应用，patch_applied 事件永远不再产生（e2e 幂等缺陷）。
python -c "import zipfile,sys; z=zipfile.ZipFile(r'$PATCH_ZIP','w'); z.writestr('e2e-patch/readme.txt','connectivity test '+sys.argv[1]); z.close()" "$PATCH_VER"
# name 必须唯一：IDC 按 name 生成稳定资源 code，同名补丁重复上传会因 code 冲突被拒（400）。
$CURL -H "X-Admin-Token: $ADMIN_TOKEN" -F "name=e2e 联通补丁 $PATCH_VER" -F "version=$PATCH_VER" -F "enabled=1" \
  -F "file=@$PATCH_ZIP" http://127.0.0.1:19000/api/patches > /dev/null
sleep 6
EVENTS=$($CURL "http://127.0.0.1:19001/api/agent/events")
check "patchd 应用结果上报落库（patch_applied）" "$([[ "$EVENTS" == *patch_applied* ]] && echo 1 || echo 0)"

echo
echo "==> [7] 收银台 P0/P1 端到端（开卡充值 / 结账挂账退款 / 押金 / 交接班 / 报表）"
P1_TAG="$(date +%s)-$RANDOM"
P1_ACC="e2e-p1-$P1_TAG"
P1_M1="P1A-$P1_TAG"   # 计费、减免/挂账/收款/退款
P1_M2="P1B-$P1_TAG"   # 上机附带押金、下机自动退押金
P1_M3="P1C-$P1_TAG"   # 押金部分退还 / 退清

# 结束遗留的未交班班次，保证脚本可重复运行。
CUR=$($CURL "$CASHIER/api/shifts/current")
OLD_SHIFT=$(echo "$CUR" | json_get "(d.get('shift') or {}).get('id','')")
if [ -n "$OLD_SHIFT" ]; then
  OLD_EXPECTED=$(echo "$CUR" | json_get "(d.get('shift',{}).get('summary') or {}).get('cash_expected',0)")
  $CURL -X POST -H 'Content-Type: application/json' \
    -d "{\"closing_cash\":$OLD_EXPECTED,\"note\":\"e2e 清理遗留班次\",\"operator\":\"e2e\"}" \
    "$CASHIER/api/shifts/$OLD_SHIFT/close" > /dev/null
fi

OPEN=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"operator":"e2e","opening_cash":100}' "$CASHIER/api/shifts/open")
SHIFT_ID=$(echo "$OPEN" | json_get "(d.get('shift') or {}).get('id','')")
check "开班并登记备用金 100" "$(echo "$OPEN" | json_get "(lambda s: 1 if s.get('id') and s.get('opening_cash')==100 and s.get('status')=='open' else 0)(d.get('shift') or {})")"

DUP_CODE=$($CURL -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
  -d '{"operator":"e2e","opening_cash":0}' "$CASHIER/api/shifts/open")
check "重复开班被拒绝（409）" "$([ "$DUP_CODE" = "409" ] && echo 1 || echo 0)"

# 实名核验 → 一次性凭证开卡 → 充值（含赠送、现金）→ 会员流水
$CURL -X POST -H 'Content-Type: application/json' \
  -d '{"id":"e2e-p1-fast","name":"P1 测试价","scope":"member","match":"p1fast","hourly_price":3600,"priority":9}' \
  http://127.0.0.1:9101/api/pricing-rules > /dev/null
VERIFY=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M1\",\"account\":\"$P1_ACC\",\"real_name\":\"E2E 顾客\",\"id_number\":\"110101199001011234\"}" \
  "$CASHIER/api/verify")
VTOKEN_P1=$(echo "$VERIFY" | json_get "d.get('verification_token','')")
CARD=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"$P1_ACC\",\"name\":\"E2E 顾客\",\"level\":\"p1fast\",\"initial_balance\":0,\"verification_token\":\"$VTOKEN_P1\"}" \
  "$CASHIER/api/cards")
check "收银台实名核验后开卡（p1fast 计价等级）" "$(echo "$CARD" | json_get "1 if d.get('ok') and d.get('member',{}).get('level')=='p1fast' else 0")"

RECHARGE=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"$P1_ACC\",\"amount\":100,\"bonus\":20,\"payment_method\":\"cash\",\"memo\":\"e2e 充值\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/recharge")
RECHARGE_ID=$(echo "$RECHARGE" | json_get "(d.get('member') or {}).get('order_id','')")
check "会员充值 100 赠送 20（现金）到账 120" "$(echo "$RECHARGE" | json_get "(lambda m: 1 if m.get('balance')==120 and m.get('order_id') else 0)(d.get('member') or {})")"

LEDGER=$($CURL "$CASHIER/api/member/ledger?account=$P1_ACC")
check "会员流水含充值 100 与赠送 20" "$(echo "$LEDGER" | json_get "(lambda ls: 1 if any(x.get('kind')=='recharge' and x.get('amount')==100 for x in ls) and any(x.get('kind')=='bonus' and x.get('amount')==20 for x in ls) else 0)(d.get('ledger') or [])")"

# 按 p1fast 费率（3600 元/小时 = 1 元/秒）上机，等 2 秒产生可结算金额，再经收银台结账。
P1_SESS=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M1\",\"account\":\"$P1_ACC\",\"balance\":50,\"member_level\":\"p1fast\"}" \
  http://127.0.0.1:9101/api/checkin)
check "计费会话按测试价锁定 3600 元/小时" "$(echo "$P1_SESS" | json_get "1 if d.get('session',{}).get('hourly_price')==3600 and d.get('session',{}).get('member_level')=='p1fast' else 0")"
sleep 2

P1_CO=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M1\",\"payment_method\":\"cash\",\"discount\":0.5,\"credit\":1,\"memo\":\"e2e 结账\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/checkout")
P1_OID=$(echo "$P1_CO" | json_get "(d.get('order') or {}).get('id','')")
check "结账订单：现金支付 + 减免 0.5 + 挂账 1（部分收款）" "$(echo "$P1_CO" | json_get "(lambda o: 1 if o.get('kind')=='checkout' and o.get('payment_method')=='cash' and o.get('status')=='partial' and o.get('amount',0)>=2 and abs(o.get('discount',0)-0.5)<1e-6 and abs(o.get('credit',0)-1)<1e-6 and abs(o.get('payable',0)-(o.get('amount',0)-0.5))<1e-4 and abs(o.get('paid',0)-(o.get('payable',0)-1))<1e-4 else 0)(d.get('order') or {})")"

ORDERS=$($CURL "$CASHIER/api/orders?kind=checkout&machine_id=$P1_M1&shift_id=$SHIFT_ID")
check "订单流水按类型/机位/班次筛选可见结账单" "$(echo "$ORDERS" | json_get "(lambda os: 1 if any(o.get('id')=='$P1_OID' for o in os) else 0)(d.get('orders') or [])")"

SETTLE=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"amount":1,"payment_method":"wechat","operator":"e2e"}' "$CASHIER/api/orders/$P1_OID/settle")
check "挂账收款 1 元（微信）后订单结清" "$(echo "$SETTLE" | json_get "(lambda o: 1 if o.get('status')=='paid' and o.get('credit')==0 and (d.get('settlement') or {}).get('payment_method')=='wechat' else 0)(d.get('order') or {})")"

REF1=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"amount":0.5,"reason":"e2e 部分退款","payment_method":"cash","operator":"e2e"}' \
  "$CASHIER/api/orders/$P1_OID/refund")
check "订单部分退款 0.5 元并生成退款单" "$(echo "$REF1" | json_get "(lambda o: 1 if o.get('status')=='partially_refunded' and abs(o.get('refunded_amount',0)-0.5)<1e-6 and (d.get('refund') or {}).get('kind')=='refund' and (d.get('refund') or {}).get('refund_of')=='$P1_OID' else 0)(d.get('order') or {})")"

REF2=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"reason":"e2e 尾款退款","payment_method":"cash","operator":"e2e"}' \
  "$CASHIER/api/orders/$P1_OID/refund")
check "订单剩余款项退清后状态 refunded" "$(echo "$REF2" | json_get "(lambda o: 1 if o.get('status')=='refunded' else 0)(d.get('order') or {})")"

RREF=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"amount":20,"reason":"e2e 充值退款","operator":"e2e"}' \
  "$CASHIER/api/orders/$RECHARGE_ID/refund")
check "充值订单退款 20 元" "$(echo "$RREF" | json_get "(lambda o: 1 if o.get('kind')=='recharge' and o.get('status')=='partially_refunded' and abs(o.get('refunded_amount',0)-20)<1e-6 else 0)(d.get('order') or {})")"
MBAL=$($CURL "$CASHIER/api/member?account=$P1_ACC")
check "充值退款扣回余额后为 100" "$(echo "$MBAL" | json_get "1 if d.get('member',{}).get('balance')==100 else 0")"

# 上机附带押金 → 下机自动退还
P1_IN2=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M2\",\"account\":\"guest\",\"balance\":30,\"deposit\":30,\"payment_method\":\"cash\",\"operator\":\"e2e\",\"memo\":\"e2e 上机押金\"}" \
  "$CASHIER/api/checkin")
P1_DEP1=$(echo "$P1_IN2" | json_get "(d.get('deposit') or {}).get('id','')")
check "上机同时收取押金 30（现金）" "$(echo "$P1_IN2" | json_get "(lambda x: 1 if (x.get('session') or {}).get('machine_id')=='$P1_M2' and (x.get('deposit') or {}).get('amount')==30 and (x.get('deposit') or {}).get('status')=='open' and not x.get('deposit_error') else 0)(d)")"

P1_CO2=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M2\",\"payment_method\":\"wechat\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/checkout")
check "下机自动退还押金 30 并生成微信结账单" "$(echo "$P1_CO2" | json_get "(lambda x: 1 if x.get('deposit_refunded')==30 and (x.get('order') or {}).get('status')=='paid' and (x.get('order') or {}).get('payment_method')=='wechat' else 0)(d)")"

DEPS=$($CURL "$CASHIER/api/deposits?machine_id=$P1_M2")
check "押金列表显示该笔已结清" "$(echo "$DEPS" | json_get "(lambda ds: 1 if any(x.get('id')=='$P1_DEP1' and x.get('status')=='closed' and x.get('remaining')==0 for x in ds) else 0)(d.get('deposits') or [])")"

# 单独收押金 → 部分退还 → 退清
DEP_NEW=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M3\",\"account\":\"$P1_ACC\",\"amount\":30,\"payment_method\":\"cash\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/deposits")
P1_DEP2=$(echo "$DEP_NEW" | json_get "(d.get('deposit') or {}).get('id','')")
check "新增押金 30 成功" "$([ -n "$P1_DEP2" ] && echo 1 || echo 0)"

DR1=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"amount":10,"memo":"e2e 部分退押","operator":"e2e"}' "$CASHIER/api/deposits/$P1_DEP2/refund")
check "押金部分退还 10 后剩 20 且仍未结清" "$(echo "$DR1" | json_get "(lambda x: 1 if (x.get('deposit') or {}).get('status')=='open' and (x.get('deposit') or {}).get('remaining')==20 else 0)(d)")"

DR2=$($CURL -X POST -H 'Content-Type: application/json' \
  -d '{"memo":"e2e 退清押金","operator":"e2e"}' "$CASHIER/api/deposits/$P1_DEP2/refund")
check "押金尾款退清后关闭" "$(echo "$DR2" | json_get "(lambda x: 1 if (x.get('deposit') or {}).get('status')=='closed' and (x.get('deposit') or {}).get('remaining')==0 else 0)(d)")"

# 交班：按应有现金点钞 → 差额 0；汇总核对押金收退、挂账收款与优惠
EXPECTED=$($CURL "$CASHIER/api/shifts/current" | json_get "(d.get('shift',{}).get('summary') or {}).get('cash_expected',0)")
CLOSE=$($CURL -X POST -H 'Content-Type: application/json' \
  -d "{\"closing_cash\":$EXPECTED,\"note\":\"e2e 交班\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/shifts/$SHIFT_ID/close")
check "交班：实点现金等于应有现金、差额为 0" "$(echo "$CLOSE" | json_get "(lambda s: 1 if s.get('status')=='closed' and (s.get('summary') or {}).get('cash_actual')==(s.get('summary') or {}).get('cash_expected') and (s.get('summary') or {}).get('cash_diff')==0 else 0)(d.get('shift') or {})")"
check "班次汇总：押金收退各 60、挂账收款 1、含减免 0.5 与退款" "$(echo "$CLOSE" | json_get "(lambda m: 1 if abs(m.get('deposit_collected',0)-60)<1e-6 and abs(m.get('deposit_refunded',0)-60)<1e-6 and abs(m.get('credit_settled',0)-1)<1e-6 and abs(m.get('discount_total',0)-0.5)<1e-6 and m.get('refunds_total',0)>=21 else 0)((d.get('shift') or {}).get('summary') or {})")"

SHIFTS=$($CURL "$CASHIER/api/shifts")
check "交班记录包含已关闭班次" "$(echo "$SHIFTS" | json_get "(lambda ss: 1 if any(s.get('id')=='$SHIFT_ID' and s.get('status')=='closed' for s in ss) else 0)(d.get('shifts') or [])")"

REPORT=$($CURL "$CASHIER/api/reports/daily?date=$(date +%Y-%m-%d)")
check "日结报表汇总当日订单与押金" "$(echo "$REPORT" | json_get "(lambda m: 1 if d.get('date') and m.get('orders_count',0)>=4 and m.get('deposit_collected',0)>=60 and isinstance(m.get('payments'), dict) else 0)(d.get('summary') or {})")"

echo
echo "==> 结果: $([ $FAIL -eq 0 ] && echo 全部通过 || echo "$FAIL 项失败")，日志: $LOG/"
exit $FAIL
