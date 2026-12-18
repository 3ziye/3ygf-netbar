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

mkdir -p "$LOG"
cleanup() {
  tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid rest; do
    name="${name//\"/}"
    case "$name" in
      idcd.exe|portald.exe|guardiand.exe|billingd.exe|shopd.exe|clientmgrd.exe|\
      gamed.exe|opsd.exe|auditd.exe|layer3d.exe|cashierd.exe|patchd.exe|electron.exe)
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
(cd "$ROOT/IDC" && ./bin/idcd.exe -addr :19000 -db data/idcd.db > "$LOG/idcd.log" 2>&1 &)
sleep 3

echo "==> 启动服务端 6 个业务模块 + layer3 (:19220)"
for spec in "billing|billingd" "shop|shopd" "clientmgr|clientmgrd" \
            "game|gamed" "ops|opsd" "audit|auditd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  (cd "$ROOT/3zy-server/$dir" && ./bin/$bin.exe -db "data/$bin.db" > "$LOG/$bin.log" 2>&1 &)
done
(cd "$ROOT/3zy-server/layer3" && ./bin/layer3d.exe -addr :19220 -idc http://127.0.0.1:19000 \
  -server-id layer3-01 -secret netbar-secret -data data -db data/layer3d.db -chunk 4 > "$LOG/layer3d.log" 2>&1 &)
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
for spec in "IDC:19000" "billing:9101" "shop:9102" "clientmgr:9103" "game:9104" \
            "ops:9106" "audit:9107" "layer3:19220" "portal:19001" "guardian:19100" "cashier:19300"; do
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
check "模块连接状态可读" "$(echo "$MODULES" | json_get "1 if isinstance(d,dict) and len(d)>=6 else 0")"
STATS=$($CURL http://127.0.0.1:19001/api/commands/stats)
check "指令分类统计可读" "$(echo "$STATS" | json_get "1 if 'by_status' in d else 0")"
BOOT=$($CURL "http://127.0.0.1:19001/api/bootstrap?lang=zh-CN")
check "bootstrap 聚合可用" "$(echo "$BOOT" | json_get "1 if 'menu' in d else 0")"

echo
echo "==> [5] 守护服务与收银台页面"
check "守护服务健康" "$($CURL http://127.0.0.1:19100/health | json_get "1 if d.get('ok') else 0")"
PAGE_CODE=$($CURL -o /dev/null -w '%{http_code}' http://127.0.0.1:19300/)
check "收银台页面可访问" "$([ "$PAGE_CODE" = "200" ] && echo 1 || echo 0)"

echo
echo "==> [6] 各端联通（放网断网 / 审计存档 / 呼叫闭环 / 补丁上报）"
NET=$($CURL "http://127.0.0.1:9106/api/network?machine_id=E01")
check "开台放网联动（opsd allow）" "$([[ "$NET" == *'"action":"allow"'* ]] && echo 1 || echo 0)"
NET=$($CURL "http://127.0.0.1:9106/api/network?machine_id=E02")
check "下机断网联动（opsd deny）" "$([[ "$NET" == *'"action":"deny"'* ]] && echo 1 || echo 0)"
LOGS1=$($CURL "http://127.0.0.1:9107/api/session-logs?machine_id=E01")
check "上机记录入审计（checkin）" "$([[ "$LOGS1" == *'"action":"checkin"'* ]] && echo 1 || echo 0)"
LOGS2=$($CURL "http://127.0.0.1:9107/api/session-logs?machine_id=E02")
check "下机记录入审计（checkout）" "$([[ "$LOGS2" == *'"action":"checkout"'* ]] && echo 1 || echo 0)"

[ -n "$GTOKEN" ] && $CURL -X POST -H "X-NetBar-Token: $GTOKEN" -H 'Content-Type: application/json' \
  -d '{"message":"e2e 联通呼叫网管"}' http://127.0.0.1:19100/api/call > /dev/null
sleep 7
CMDS=$($CURL "http://127.0.0.1:9103/api/commands?machine_id=A01")
check "呼叫事件生成网管指令（call_staff）" "$([[ "$CMDS" == *call_staff* ]] && echo 1 || echo 0)"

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
echo "==> 结果: $([ $FAIL -eq 0 ] && echo 全部通过 || echo "$FAIL 项失败")，日志: $LOG/"
exit $FAIL
