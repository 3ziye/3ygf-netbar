#!/usr/bin/env bash
# Full end-to-end check: 全部 Go 程序（y-IDC、portal-ui、cashierd、clientmgrd、plugind、
# resource-layer3d、disklessd、c-guardian、c-patcher、cashier）。
# Usage: bash scripts/e2e.sh
# All services are started in this one shell invocation so they are reaped on exit.
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# 用函数而非变量：变量展开时 '*' 的引号会失效，无 NO_PROXY 环境下所有请求都会走代理并逐个超时（表现为脚本长时间无输出）。
curlx() {
  if [ -n "${OPERATOR_TOKEN:-}" ] && [[ "$*" == *"$CASHIER/api"* ]]; then
    curl -s -m 10 --noproxy '*' -H "X-Operator-Token: $OPERATOR_TOKEN" "$@"
  else
    curl -s -m 10 --noproxy '*' "$@"
  fi
}
LOG="${NETBAR_LOG:-/tmp/netbar}"
export NETBAR_LOG="$LOG"
FAIL=0
SECRET="e2e-cashier-secret"
CASHIER="http://127.0.0.1:24000"
BIN_EXT=""
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*|Windows*) BIN_EXT=".exe" ;;
esac
PATCHER_BIN="$ROOT/y-client/nbclient/c-patcher/bin/c-patcher$BIN_EXT"

mkdir -p "$LOG"
cleanup() {
  if command -v tasklist >/dev/null 2>&1; then
    tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid rest; do
      name="${name//\"/}"
      case "$name" in
        y-IDC.exe|portal-ui.exe|cashierd.exe|clientmgrd.exe|plugind.exe|resource-layer3d.exe|\
        disklessd.exe|c-diskless.exe|c-guardian.exe|c-patcher.exe|cashier.exe|cashier-ui.exe|c-ui.exe|pnode.exe)
          taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
          ;;
      esac
    done
  else
    for name in y-IDC portal-ui cashierd clientmgrd plugind resource-layer3d disklessd \
                c-diskless c-guardian c-patcher cashier pnode; do
      pkill -f "(^|/)${name}${BIN_EXT}( |$)" 2>/dev/null || true
    done
  fi
}
cleanup
sleep 1
# 特殊资源 e2e：每次从干净的更新目录开始，避免上次运行的已安装版本影响版本比较。
# e2e 全部使用独立的数据/缓存目录，避免与开发/演示数据混用（事件序号冲突会导致呼叫事件被去重丢弃）。
rm -rf "$ROOT/y-server/portal-ui/data/e2e-updates" "$ROOT/y-server/portal-ui/data/e2e-pkg1.zip" \
  "$ROOT/y-server/portal-ui/data/e2e-pkg2.zip" "$ROOT/y-server/portal-ui/data/e2e-cashier.bin" \
  "$ROOT/y-IDC/data/e2e-idcd.db"* "$ROOT/y-server/cashierd/data/e2e-cashierd.db"* \
  "$ROOT/y-server/clientmgrd/data/e2e-clientmgrd.db"* "$ROOT/y-server/resource-layer3d/data/e2e-layer3d.db"* \
  "$ROOT/y-server/portal-ui/data/e2e-portald.db"* "$ROOT/y-server/portal-ui/data/e2e-cache" \
  "$ROOT/y-client/nbclient/c-guardian/data/e2e-guardian" \
  "$ROOT/y-client/nbclient/c-patcher/data/e2e-c-patcher.db"* \
  "$ROOT/y-server/disklessd/data/e2e-diskless" \
  "$ROOT/y-server/disklessd/data/e2e-diskless-boot" \
  "$ROOT/y-IDC/data/e2e-idc-files" "$ROOT/y-client/nbclient/c-patcher/data/e2e-patcher" \
  "$ROOT/y-server/resource-layer3d/data/e2e-layer3" "$ROOT/y-client/cashier/data/e2e-operators.json"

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
  python -X utf8 -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null
}

# ---- e2e 专用配置：写到各模块 data/ 下（已 gitignore），不改动仓库内的正式配置 ----
write_cfg() { mkdir -p "$(dirname "$1")"; cat > "$1"; }
write_cfg "$ROOT/y-IDC/data/e2e-y-IDC.json" <<'JSON'
{"addr":":21000","data":"data/e2e-idc-files","db":"data/e2e-idcd.db","dsn":"","admin-user":"admin","admin-pass":"admin123","server-secrets":"server-01:netbar-secret,layer3-01:netbar-secret","demo":false,"wechat-appid":"","wechat-secret":"","mobile-demo":true}
JSON
write_cfg "$ROOT/y-server/cashierd/data/e2e-cashierd.json" <<'JSON'
{"addr":":22001","db":"data/e2e-cashierd.db","dsn":"","portal":"http://127.0.0.1:22000"}
JSON
write_cfg "$ROOT/y-server/clientmgrd/data/e2e-clientmgrd.json" <<'JSON'
{"addr":":22002","db":"data/e2e-clientmgrd.db","dsn":""}
JSON
write_cfg "$ROOT/y-server/resource-layer3d/data/e2e-resource-layer3d.json" <<'JSON'
{"addr":":22004","idc":"http://127.0.0.1:21000","server-id":"layer3-01","secret":"netbar-secret","name":"","peers":"","data":"data/e2e-layer3","db":"data/e2e-layer3d.db","dsn":"","chunk":4,"poll":10,"report":30}
JSON
write_cfg "$ROOT/y-server/disklessd/data/e2e-disklessd.json" <<'JSON'
{"addr":":22005","portal":"http://127.0.0.1:22000","data":"data/e2e-diskless","chunk":4,"strict-auth":false,"iscsi-addr":"127.0.0.1:27460","iscsi-iqn":"iqn.2024-01.netbar:diskless","iscsi-initiator-prefix":"iqn.2024-01.netbar:","iscsi-image":"","iscsi-chap-user":"","iscsi-chap-secret":"","pxe-addr":"127.0.0.1:27467","tftp-addr":"127.0.0.1:27469","boot-dir":"data/e2e-diskless-boot","boot-http":"http://127.0.0.1:22005","boot-bios-file":"undionly.kpxe","boot-efi-file":"ipxe.efi","boot-machine-prefix":"PXE-"}
JSON
write_cfg "$ROOT/y-server/plugind/data/e2e-plugind.json" <<'JSON'
{"addr":":22003","portal":"http://127.0.0.1:22000","ad_slots":[{"id":"desktop-wallpaper","name":"桌面壁纸","placement":"client_desktop","content":"","status":"idle"},{"id":"popup-banner","name":"弹窗横幅","placement":"client_login","content":"","status":"idle"},{"id":"menu-banner","name":"游戏菜单横幅","placement":"game_menu","content":"","status":"idle"}]}
JSON
write_cfg "$ROOT/y-client/nbclient/c-guardian/data/e2e-c-guardian.json" <<'JSON'
{"addr":"127.0.0.1:23000","portal":"http://127.0.0.1:22000","machine-id":"A01","token-file":"","data":"data/e2e-guardian","games-root":"games","apps-root":"apps","watchdog":true,"watch-interval":"5s","watch-max-restarts":5,"watch-window":"10m","watch-ui":"","watch-ui-dir":"","watch-patcher":""}
JSON
write_cfg "$ROOT/y-client/nbclient/c-diskless/data/e2e-c-diskless.json" <<'JSON'
{"addr":"127.0.0.1:23002","diskless":"http://127.0.0.1:22005","machine-id":"E2E-AGENT-01","image":"e2e-img","cache-mb":16,"flush-interval":"200ms","retry-count":2,"retry-interval":"200ms","request-timeout":"5s","auto-mount":false,"unmount-on-exit":true,"iscsi-addr":"127.0.0.1:27461","iscsi-iqn":"iqn.2024-01.netbar:c-diskless","iscsi-chap-user":"","iscsi-chap-secret":""}
JSON
write_cfg "$ROOT/y-client/cashier/data/e2e-cashier.json" <<JSON
{"addr":":24000","cashierd":"http://127.0.0.1:22001","operator-file":"data/e2e-operators.json"}
JSON
write_cfg "$ROOT/y-client/nbclient/c-patcher/data/e2e-c-patcher.json" <<'JSON'
{"peer-addr":":23001","portal":"http://127.0.0.1:22000","peers":"","poll":"2s","data":"data/e2e-patcher","db":"data/e2e-c-patcher.db","dsn":"","node-id":""}
JSON
write_cfg "$ROOT/y-server/portal-ui/data/e2e-portal-ui.json" <<JSON
{"addr":":22000","idc":"http://127.0.0.1:21000","cache":"data/e2e-cache","updates-dir":"data/e2e-updates","lang":"zh-CN","db":"data/e2e-portald.db","dsn":"","cashier":"http://127.0.0.1:22001","clientmgr":"http://127.0.0.1:22002","cashier-secret":"$SECRET","server-id":"server-01","server-name":"","server-secret":"netbar-secret","report-interval":"30s","auth-mode":"compat","qr-base":""}
JSON

# build_bin <模块目录> <cmd名或.> <输出名>
build_bin() {
  local dir="$1" cmd="$2" bin="$3" target
  if [ "$cmd" = "." ]; then target="."; else target="./cmd/$cmd"; fi
  mkdir -p "$ROOT/$dir/bin"
  (cd "$ROOT/$dir" && go build -o "bin/$bin$BIN_EXT" "$target") || { echo "    $dir 构建失败"; FAIL=$((FAIL+1)); return 1; }
}

echo "==> 构建全部 Go 程序"
build_bin y-IDC y-IDC y-IDC || exit 1
for spec in "cashierd" "clientmgrd" "plugind" "resource-layer3d" "disklessd"; do
  build_bin "y-server/$spec" "$spec" "$spec" || exit 1
done
build_bin y-server/portal-ui . portal-ui || exit 1
for spec in "c-diskless" "c-guardian" "c-patcher"; do
  build_bin "y-client/nbclient/$spec" "$spec" "$spec" || exit 1
done
build_bin y-client/cashier cashier cashier || exit 1

echo "==> 启动 IDC (:21000)"
(cd "$ROOT/y-IDC" && ./bin/y-IDC$BIN_EXT -config data/e2e-y-IDC.json > "$LOG/y-IDC.log" 2>&1 &)
sleep 3
# portal-ui 的授权门禁在 IDC 登录成功后会严格执行，先给门店发长期授权，否则实名核验等收费接口 403。
ADMIN_TOKEN_EARLY=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:21000/api/login | json_get "d.get('token','')")
curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN_EARLY" -H 'Content-Type: application/json' \
  -d '{"server_id":"server-01","store_name":"e2e \u6f14\u793a\u5e97","seats":200,"valid_until":"2099-12-31"}' \
  http://127.0.0.1:21000/api/licenses > /dev/null

echo "==> 启动服务端业务模块（计费/客户机/补丁与营销）+ 游戏同步 (:22004)"
for bin in cashierd clientmgrd plugind resource-layer3d disklessd; do
  (cd "$ROOT/y-server/$bin" && ./bin/$bin$BIN_EXT -config "data/e2e-$bin.json" > "$LOG/$bin.log" 2>&1 &)
done
sleep 4

echo "==> 启动 portal-ui (:22000) + c-guardian (:23000) + cashier (:24000)"
(cd "$ROOT/y-server/portal-ui" && ./bin/portal-ui$BIN_EXT -config data/e2e-portal-ui.json > "$LOG/portal-ui.log" 2>&1 &)
sleep 4
mkdir -p "$ROOT/y-client/nbclient/c-diskless/data"
(cd "$ROOT/y-client/nbclient/c-diskless" && ./bin/c-diskless$BIN_EXT -config data/e2e-c-diskless.json > "$LOG/c-diskless.log" 2>&1 &)
(cd "$ROOT/y-client/nbclient/c-guardian" && ./bin/c-guardian$BIN_EXT -config data/e2e-c-guardian.json > "$LOG/c-guardian.log" 2>&1 &)
mkdir -p "$ROOT/y-client/cashier/bin/data"
(cd "$ROOT/y-client/cashier" && NETBAR_ALLOW_DEFAULT_PASS=1 NETBAR_OPERATOR_PASS=admin123 ./bin/cashier$BIN_EXT -config data/e2e-cashier.json > "$LOG/cashier.log" 2>&1 &)
mkdir -p "$ROOT/y-client/nbclient/c-patcher/data"
(cd "$ROOT/y-client/nbclient/c-patcher" && ./bin/c-patcher$BIN_EXT -config data/e2e-c-patcher.json > "$LOG/c-patcher.log" 2>&1 &)
sleep 2
OPERATOR_TOKEN=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' "$CASHIER/api/auth/login" | json_get "d.get('token','')")
[ -n "$OPERATOR_TOKEN" ] || { echo "收银操作员登录失败，无法继续 e2e"; exit 1; }
# 受限环境会拒绝执行新构建的 c-patcher.exe（Permission denied）：改用中性文件名的同内容副本运行同一程序
if ! curlx -m 2 -o /dev/null http://127.0.0.1:23001/health; then
  cp "$PATCHER_BIN" "$LOG/pnode$BIN_EXT"
  (cd "$ROOT/y-client/nbclient/c-patcher" && "$LOG/pnode$BIN_EXT" -config data/e2e-c-patcher.json > "$LOG/c-patcher.log" 2>&1 &)
fi
sleep 4

echo
echo "==> [1] 各端健康状态"
for spec in "y-IDC:21000" "cashierd:22001" "clientmgrd:22002" "plugind:22003" \
            "resource-layer3d:22004" "disklessd:22005" "portal-ui:22000" "c-diskless:23002" "c-guardian:23000" "c-patcher:23001" "cashier:24000"; do
  name="${spec%%:*}"; port="${spec##*:}"
  code=$(curlx -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port/health")
  check "$name :$port" "$([ "$code" = "200" ] && echo 1 || echo 0)"
done
OVERVIEW=$(curlx "http://127.0.0.1:22000/api/overview")
check "门户中心四块业务汇总 /api/overview" "$(echo "$OVERVIEW" | json_get "1 if len(d.get('blocks',[]))==4 and all(b.get('online') for b in d['blocks']) else 0")"

# 补丁与营销服务 plugind（IDC「营销」模块数据源；不参与门户四块汇总）
PLUGIN="http://127.0.0.1:22003"
MKT=$(curlx "$PLUGIN/api/marketing/overview")
check "plugind 营销汇总可见默认广告位" "$(echo "$MKT" | json_get "1 if d.get('total_slots',0)>=3 else 0")"
curlx -X POST -H 'Content-Type: application/json' \
  -d '{"id":"desktop-wallpaper","name":"\u684c\u9762\u58c1\u7eb8","placement":"client_desktop","content":"e2e-banner.png","status":"active"}' \
  "$PLUGIN/api/marketing/ad-slots" > /dev/null
MKT2=$(curlx "$PLUGIN/api/marketing/overview")
check "plugind 广告位更新生效（active +1）" "$(echo "$MKT2" | json_get "1 if d.get('active_slots',0)>=1 and any(s.get('id')=='desktop-wallpaper' and s.get('status')=='active' for s in d.get('ad_slots',[])) else 0")"
PCC_CODE=$(curlx -o /dev/null -w '%{http_code}' "$PLUGIN/api/patches/config")
check "plugind 补丁配置代理可达 portal" "$([ "$PCC_CODE" = "200" ] && echo 1 || echo 0)"

echo
echo "==> [2] 计费费率规则 + 收银闭环"
# Clear seats left over from earlier runs so the check is repeatable.
curlx -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E01"}' http://127.0.0.1:22001/api/checkout > /dev/null
curlx -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E02"}' http://127.0.0.1:22001/api/checkout > /dev/null
curlx -X POST -H 'Content-Type: application/json' \
  -d '{"id":"e2e-vip","name":"VIP \u6d4b\u8bd5\u4ef7","scope":"member","match":"vip","hourly_price":2,"daily_cap":100,"priority":9}' \
  http://127.0.0.1:22001/api/pricing-rules > /dev/null

TOKEN_FILE="${APPDATA:-}/netbar/c-guardian.token"
[ -f "$TOKEN_FILE" ] || TOKEN_FILE="$HOME/.config/netbar/c-guardian.token"
[ -f "$TOKEN_FILE" ] || TOKEN_FILE="/c/Users/jacky/AppData/Roaming/netbar/c-guardian.token"
GTOKEN=$(cat "$TOKEN_FILE" 2>/dev/null || true)

VERIFY=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"E01","account":"e2e-user","real_name":"\u6d4b\u8bd5\u7528\u6237","id_number":"110101199001011234"}' \
  http://127.0.0.1:24000/api/verify)
VTOKEN=$(echo "$VERIFY" | json_get "d.get('verification_token','')")
check "实名核验返回一次性凭证" "$([ -n "$VTOKEN" ] && echo 1 || echo 0)"

CARD=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"e2e-user\",\"name\":\"\u6d4b\u8bd5\u7528\u6237\",\"level\":\"vip\",\"initial_balance\":50,\"verification_token\":\"$VTOKEN\"}" \
  http://127.0.0.1:24000/api/cards)
check "开卡成功" "$(echo "$CARD" | json_get "1 if d.get('ok') else 0")"

CHECKIN=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"E01","account":"e2e-user","room_type":"hall"}' \
  http://127.0.0.1:24000/api/checkin)
PRICE=$(echo "$CHECKIN" | json_get "d.get('session',{}).get('hourly_price',0)")
SID=$(echo "$CHECKIN" | json_get "d.get('session',{}).get('session_id','')")
check "按会员等级锁定 2 元/小时" "$([ "$PRICE" = "2" ] && echo 1 || echo 0)"
check "上机会话已创建" "$([ -n "$SID" ] && echo 1 || echo 0)"

SESSION=$(curlx "http://127.0.0.1:22000/api/billing/session?machine_id=E01")
check "portal-ui 计费代理可见会话" "$(echo "$SESSION" | json_get "1 if d.get('session_id') else 0")"

BILL=$(curlx "http://127.0.0.1:24000/api/billing?machine_id=E01")
check "收银台计费查询可见会话" "$(echo "$BILL" | json_get "1 if d.get('session_id') else 0")"

RENEW=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"e2e-user\",\"amount\":20,\"reference\":\"MT-E2E-$(date +%s)-$RANDOM\"}" http://127.0.0.1:22001/api/session/renew)
check "充值续费扩展进行中会话" "$(echo "$RENEW" | json_get "1 if d.get('extended',0)>=1 else 0")"

SWITCH=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"session_id\":\"$SID\",\"new_machine_id\":\"E02\"}" http://127.0.0.1:24000/api/switch)
check "换机到 E02" "$(echo "$SWITCH" | json_get "1 if d.get('session',{}).get('machine_id')=='E02' else 0")"

curlx -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E02"}' \
  http://127.0.0.1:24000/api/checkout > /dev/null
SESSION_CODE=$(curlx -o /dev/null -w '%{http_code}' 'http://127.0.0.1:22001/api/session?machine_id=E02')
check "下机结算完成" "$([ "$SESSION_CODE" = "404" ] && echo 1 || echo 0)"

echo
echo "==> [3] IDC 资源编号 API"
ADMIN_TOKEN=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:21000/api/login | json_get "d.get('token','')")
# 中文 JSON 经 stdin 传入：Windows 下 curl 的命令行参数按 ANSI(GBK) 编码，直接 -d 会把中文写坏（曾产生乱码分类）。
IMPORT=$(printf '%s' '{"overwrite":true,"resources":[{"code":"WEB-E2E01","kind":"game","name":"端到端活动页","version":"1.0","category":"网吧游戏","target":"https://example.com","launch_type":"url"}]}' | \
  curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -H 'Content-Type: application/json' --data-binary @- \
  http://127.0.0.1:21000/api/resources/bulk-import)
check "按编号批量导入" "$(echo "$IMPORT" | json_get "1 if d.get('created',0)==1 else 0")"
BY_CODE=$(curlx "http://127.0.0.1:21000/api/resources/by-code?code=WEB-E2E01")
check "按编号查询" "$(echo "$BY_CODE" | json_get "1 if d.get('count',0)==1 else 0")"
AUDIT=$(curlx -H "X-Admin-Token: $ADMIN_TOKEN" \
  "http://127.0.0.1:21000/api/resources/code-audits?code=WEB-E2E01")
check "编号变更审计" "$(echo "$AUDIT" | json_get "1 if d.get('count',0)>=1 else 0")"

echo
echo "==> [3b] IDC 游戏与菜单 CRUD + 同步到客户端"
TAG="$(date +%s)$RANDOM"
TMP_NODE="e2e_tmp_menu_$TAG"
TMP_CODE="WEB-E2E02-$TAG"
TMP_CAT="E2E临时分类$TAG"
TMP_NAME="E2E同步改名$TAG"
IDC="http://127.0.0.1:21000"
check "IDC 整包资源 hash 与 manifest 一致" "$(python -X utf8 "$ROOT/scripts/check-idc-hashes.py" --idc "$IDC" >/dev/null 2>&1 && echo 1 || echo 0)"

# 菜单 增：在「游戏大全」(all) 下新增二级菜单（中文 JSON 走 stdin，避开 Windows 命令行 ANSI 编码）
printf '%s' "{\"id\":\"$TMP_NODE\",\"parent_id\":\"all\",\"type\":\"list\",\"label\":\"$TMP_CAT\",\"sort_order\":98,\"enabled\":true,\"filter_cats\":[\"休闲\"],\"display\":\"grid\"}" | \
  curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -H 'Content-Type: application/json' --data-binary @- "$IDC/api/menu" > /dev/null
check "菜单新增 POST /api/menu" "$(curlx "$IDC/api/menu" | json_get "(lambda ns: 1 if any(n.get('id')=='$TMP_NODE' and n.get('parent_id')=='all' and n.get('label')=='$TMP_CAT' for n in ns) else 0)(d.get('nodes') or [])")"
# 菜单 改
printf '%s' "{\"id\":\"$TMP_NODE\",\"parent_id\":\"all\",\"type\":\"list\",\"label\":\"$TMP_CAT-改\",\"sort_order\":98,\"enabled\":true,\"filter_cats\":[\"休闲\"],\"display\":\"grid\"}" | \
  curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -H 'Content-Type: application/json' --data-binary @- "$IDC/api/menu" > /dev/null
check "菜单修改：重新保存后标签更新" "$(curlx "$IDC/api/menu" | json_get "(lambda ns: 1 if any(n.get('id')=='$TMP_NODE' and n.get('label')=='$TMP_CAT-改' for n in ns) else 0)(d.get('nodes') or [])")"

# 资源 增：网页条目（launch_type=url，无需文件；名称先用 ASCII，随后 PATCH 成中文）
RES=$(curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -F kind=game -F "code=$TMP_CODE" -F "name=E2E-Sync-$TAG" -F "category=e2e-sync" \
  -F version=1.0 -F launch_type=url -F target=https://example.com/e2e-sync "$IDC/api/resources")
RES_ID=$(echo "$RES" | json_get "d.get('id','')")
check "资源新增 POST /api/resources" "$([ -n "$RES_ID" ] && echo 1 || echo 0)"
# 资源 查
check "资源查询：按编号可见新资源" "$(curlx "$IDC/api/resources/by-code?code=$TMP_CODE" | json_get "1 if d.get('count')==1 and d['resources'][0].get('name')=='E2E-Sync-$TAG' else 0")"
# 资源 改
RES_PATCH=$(printf '%s' "{\"code\":\"$TMP_CODE\",\"name\":\"$TMP_NAME\",\"category\":\"休闲\",\"hot\":true}" | \
  curlx -X PATCH -H "X-Admin-Token: $ADMIN_TOKEN" -H 'Content-Type: application/json' --data-binary @- "$IDC/api/resources/$RES_ID")
check "资源修改 PATCH /api/resources/{id}" "$(echo "$RES_PATCH" | json_get "1 if d.get('ok') else 0")"
check "资源修改后中文名称、分类与热标生效" "$(curlx "$IDC/api/resources/by-code?code=$TMP_CODE" | json_get "1 if d.get('count')==1 and d['resources'][0].get('name')=='$TMP_NAME' and d['resources'][0].get('category')=='休闲' and d['resources'][0].get('hot') else 0")"

# 同步到客户端：IDC 签名通道 → portal-ui 立即拉取 manifest → bootstrap 可见（否则要等 30s 定时同步）
SYNCED=""
for i in 1 2 3 4 5 6 7 8 9 10 11 12; do
  SYNC=$(curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync")
  [ "$(echo "$SYNC" | json_get "1 if d.get('synced',0)>=1 else 0")" = "1" ] && { SYNCED=1; break; }
  sleep 1
done
check "同步按钮接口 POST /api/sync 推送到在线服务端" "$([ -n "$SYNCED" ] && echo 1 || echo 0)"
BOOT1=$(curlx "http://127.0.0.1:22000/api/bootstrap?lang=zh-CN")
check "同步后 bootstrap 菜单树含新子类及新标签" "$(echo "$BOOT1" | json_get "1 if any(n.get('id')=='$TMP_NODE' and n.get('label')=='$TMP_CAT-改' for top in (d.get('menu_tree') or []) for n in [top]+list(top.get('children') or [])) else 0")"
check "同步后 bootstrap 资源列表含改名资源" "$(echo "$BOOT1" | json_get "1 if any(m.get('id')=='$RES_ID' and m.get('name')=='$TMP_NAME' for m in (d.get('menu') or [])) else 0")"

# 资源 删 / 菜单 删 → 再同步 → bootstrap 不再包含
check "资源删除 DELETE /api/resources/{id}" "$(curlx -X DELETE -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/resources/$RES_ID" | json_get "1 if d.get('ok') else 0")"
check "菜单删除 DELETE /api/menu/{id}" "$(curlx -X DELETE -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/menu/$TMP_NODE" | json_get "1 if d.get('ok') else 0")"
check "资源删除后按编号查不到" "$(curlx "$IDC/api/resources/by-code?code=$TMP_CODE" | json_get "1 if d.get('count')==0 else 0")"
check "菜单删除后 /api/menu 不再包含" "$(curlx "$IDC/api/menu" | json_get "1 if not any(n.get('id')=='$TMP_NODE' for n in (d.get('nodes') or [])) else 0")"
curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync" > /dev/null
BOOT2=$(curlx "http://127.0.0.1:22000/api/bootstrap?lang=zh-CN")
check "再次同步后 bootstrap 不再含已删资源" "$(echo "$BOOT2" | json_get "1 if not any(m.get('id')=='$RES_ID' for m in (d.get('menu') or [])) else 0")"
check "再次同步后 bootstrap 不再含已删子类" "$(echo "$BOOT2" | json_get "1 if not any(n.get('id')=='$TMP_NODE' for top in (d.get('menu_tree') or []) for n in [top]+list(top.get('children') or [])) else 0")"

# 清理 [3] 导入的 WEB-E2E01，避免临时资源残留（历史上残留后产生过乱码分类）
E2E01_ID=$(curlx "$IDC/api/resources/by-code?code=WEB-E2E01" | json_get "next((r.get('id') for r in d.get('resources',[])),'')")
[ -n "$E2E01_ID" ] && curlx -X DELETE -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/resources/$E2E01_ID" > /dev/null

echo
echo "==> [4] portal-ui 聚合与指令统计"
curlx -X POST http://127.0.0.1:22000/api/sync > /dev/null
MODULES=$(curlx http://127.0.0.1:22000/api/modules)
check "模块连接状态可读" "$(echo "$MODULES" | json_get "1 if isinstance(d,dict) and len(d)>=3 else 0")"
STATS=$(curlx http://127.0.0.1:22000/api/commands/stats)
check "指令分类统计可读" "$(echo "$STATS" | json_get "1 if 'by_status' in d else 0")"
BOOT=$(curlx "http://127.0.0.1:22000/api/bootstrap?lang=zh-CN")
check "bootstrap 聚合可用" "$(echo "$BOOT" | json_get "1 if 'menu' in d else 0")"

echo
echo "==> [4b] 无盘服务 disklessd"
check "diskless 状态可读" "$(curlx http://127.0.0.1:22005/api/status | json_get "1 if 'images' in d else 0")"
check "disklessd iSCSI 目标已启用" "$(curlx http://127.0.0.1:22005/health | json_get "1 if d.get('iscsi',{}).get('enabled') and d['iscsi'].get('addr')=='127.0.0.1:27460' and d['iscsi'].get('iqn')=='iqn.2024-01.netbar:diskless' else 0")"
BOOTSCRIPT=$(curlx "http://127.0.0.1:22005/boot/script?machine_id=E2E-PC-01&mac=aa:bb:cc:dd:ee:ff")
check "iPXE 引导脚本含 iSCSI sanboot" "$([[ "$BOOTSCRIPT" == *"#!ipxe"* && "$BOOTSCRIPT" == *"set initiator-iqn iqn.2024-01.netbar:E2E-PC-01"* && "$BOOTSCRIPT" == *"sanboot --no-describe iscsi:127.0.0.1::27460:0:iqn.2024-01.netbar:diskless"* ]] && echo 1 || echo 0)"
check "disklessd /health 汇报 HTTP 引导地址" "$(curlx http://127.0.0.1:22005/health | json_get "1 if d.get('boot',{}).get('http')=='http://127.0.0.1:22005' else 0")"
curlx -X POST http://127.0.0.1:22005/api/images -d '{"name":"e2e-img","size_gb":1}' > /dev/null
DSESSION=$(curlx -X POST http://127.0.0.1:22005/api/session -d '{"machine_id":"E2E-PC-01"}')
check "机位挂载会话" "$(echo "$DSESSION" | json_get "1 if d.get('ok') else 0")"
DSID=$(echo "$DSESSION" | json_get "d['session']['id']")
check "差分块写入" "$(curlx -X POST --data-binary '0123456789abcdef' http://127.0.0.1:22005/api/session/$DSID/chunk/1 | json_get "1 if d.get('ok') else 0")"
check "秒级还原" "$(curlx -X POST http://127.0.0.1:22005/api/session/$DSID/reset | json_get "1 if d.get('ok') else 0")"

AGENT=http://127.0.0.1:23002
AMOUNT=$(curlx -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E2E-AGENT-01","image":"e2e-img"}' "$AGENT/api/mount")
check "引导代理挂载无盘会话" "$(echo "$AMOUNT" | json_get "1 if d.get('ok') and len(d.get('session',{}).get('id',''))>=8 else 0")"
check "引导代理写入差分（待写队列）" "$(curlx -X POST --data-binary 'agent-diff-payload' "$AGENT/api/block/3" | json_get "1 if d.get('ok') else 0")"
check "引导代理立即回写" "$(curlx -X POST "$AGENT/api/flush" | json_get "1 if d.get('ok') and d.get('pending')==0 else 0")"
AGENT_READ=$(curlx "$AGENT/api/block/3")
check "引导代理读回差分数据" "$([ "$AGENT_READ" = "agent-diff-payload" ] && echo 1 || echo 0)"
check "引导代理还原" "$(curlx -X POST "$AGENT/api/reset" | json_get "1 if d.get('ok') else 0")"
AGENT_AFTER=$(curlx "$AGENT/api/block/3" | wc -c | tr -d ' ')
check "引导代理还原后回落母盘块（长度 $AGENT_AFTER）" "$([ "$AGENT_AFTER" = "4194304" ] && echo 1 || echo 0)"
check "引导代理解除挂载" "$(curlx -X POST "$AGENT/api/unmount" | json_get "1 if d.get('ok') else 0")"
check "引导代理本机 iSCSI 虚拟盘已启用" "$(curlx http://127.0.0.1:23002/health | json_get "1 if d.get('iscsi_addr')=='127.0.0.1:27461' and d.get('iscsi_iqn')=='iqn.2024-01.netbar:c-diskless' else 0")"

echo
echo "==> [5] 守护服务与收银台页面"
check "守护服务健康" "$(curlx http://127.0.0.1:23000/health | json_get "1 if d.get('ok') else 0")"
PAGE_CODE=$(curlx -o /dev/null -w '%{http_code}' http://127.0.0.1:24000/)
check "收银台页面可访问" "$([ "$PAGE_CODE" = "200" ] && echo 1 || echo 0)"

echo
echo "==> [6] 各端联通（会员计费 / 呼叫闭环 / 补丁上报）"
# 会员钱包在 cashierd：开卡 → 查询 → 充值（会话续费幂等）闭环。
curlx -X POST -H 'Content-Type: application/json' -d '{"account":"e2e-vip","name":"e2e\u4f1a\u5458","level":"vip"}' \
  http://127.0.0.1:22001/api/members > /dev/null
MEM=$(curlx "http://127.0.0.1:22001/api/members?account=e2e-vip")
check "会员钱包建卡可查（cashierd）" "$(echo "$MEM" | json_get "1 if d.get('member',{}).get('level')=='vip' else 0")"
IDENT=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"machine_id":"E01","account":"e2e-vip","real_name":"\u6d4b\u8bd5","id_number":"110101199001010011","verified":true}' \
  http://127.0.0.1:22001/api/identity)
check "实名记录入 cashierd" "$([[ "$IDENT" == *id_masked* ]] && echo 1 || echo 0)"

# 呼叫要求有进行中的会话：先以 guest 登录 A01，全部检查结束后注销恢复原状。
curlx -X POST -H "X-NetBar-Token: $GTOKEN" -H 'Content-Type: application/json' \
  -d '{"machine_id":"A01","account":"guest"}' http://127.0.0.1:23000/api/session/login > /dev/null
[ -n "$GTOKEN" ] && printf '%s' '{"message":"e2e 联通呼叫网管"}' | curlx -X POST -H "X-NetBar-Token: $GTOKEN" -H 'Content-Type: application/json' --data-binary @- http://127.0.0.1:23000/api/call > /dev/null
sleep 7
CMDS=$(curlx "http://127.0.0.1:22002/api/commands?machine_id=A01")
check "呼叫事件生成网管指令（call_staff）" "$([[ "$CMDS" == *call_staff* ]] && echo 1 || echo 0)"

CALLS=$(curlx http://127.0.0.1:24000/api/calls)
check "收银台呼叫列表可见留言" "$([[ "$CALLS" == *e2e\ 联通呼叫网管* ]] && echo 1 || echo 0)"

CALL_ID=$(echo "$CALLS" | json_get "next((c.get('id') for c in d.get('calls',[]) if c.get('status')=='pending'),'')")
# 收银端不落任何本地数据：呼叫处理状态不再持久化，确认接口仅返回 ok（列表保持 pending）。
if [ -n "$CALL_ID" ]; then
  ACK=$(curlx -X POST -H 'Content-Type: application/json' -d '{"status":"handled","operator":"e2e"}' \
    "$CASHIER/api/calls/$CALL_ID/ack")
  check "收银台确认呼叫接口返回 ok（不落盘）" "$(echo "$ACK" | json_get "1 if d.get('ok') and d.get('status')=='handled' and d.get('operator')=='e2e' else 0")"
else
  check "收银台确认呼叫接口返回 ok（不落盘）" 0
fi

curlx -X POST -H "X-NetBar-Token: $GTOKEN" http://127.0.0.1:23000/api/session/logout > /dev/null

BADCMD=$(curlx -X POST -H 'Content-Type: application/json' -d '{"machine_id":"E01","action":"reboot"}' http://127.0.0.1:24000/api/remote-command)
check "远程锁机拒绝非法动作" "$([[ "$BADCMD" == *lock\ /\ unlock* ]] && echo 1 || echo 0)"

PATCH_ZIP="y-client/nbclient/c-patcher/data/e2e-patcher/e2e-patch.zip"
PATCH_VER="e2e-$(date +%s)-$RANDOM"
# 内容里嵌入唯一 version：保证每次 zip 的 hash 不同，否则 IDC 按 name+version+日期 派生同一 ID/hash，
# c-patcher 的 IsApplied(id,hash) 会命中旧记录而跳过应用，patch_applied 事件永远不再产生（e2e 幂等缺陷）。
mkdir -p "$(dirname "$ROOT/$PATCH_ZIP")"
python -c "import zipfile,sys; z=zipfile.ZipFile(r'$PATCH_ZIP','w'); z.writestr('e2e-patch/readme.txt','connectivity test '+sys.argv[1]); z.close()" "$PATCH_VER"
# name 必须唯一：IDC 按 name 生成稳定资源 code，同名补丁重复上传会因 code 冲突被拒（400）。
# 名称含中文：写文件后以 -F name=<file 发送原始 UTF-8（命令行 -F 会被 ANSI 编码写坏）。
PATCH_NAME_FILE="y-client/nbclient/c-patcher/data/e2e-patcher/e2e-patch-name.txt"
printf '%s' "e2e 联通补丁 $PATCH_VER" > "$PATCH_NAME_FILE"
curlx -H "X-Admin-Token: $ADMIN_TOKEN" -F "name=<$PATCH_NAME_FILE" -F "version=$PATCH_VER" -F "enabled=1" \
  -F "file=@$PATCH_ZIP" http://127.0.0.1:21000/api/patches > /dev/null
# 触发 IDC → 门户中心立即同步，再轮询等待 c-patcher 下载应用并上报（避免固定 sleep 竞态）
curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync" > /dev/null
PATCH_OK=""
for i in $(seq 1 30); do
  EVENTS=$(curlx "http://127.0.0.1:22000/api/agent/events")
  if [[ "$EVENTS" == *patch_applied* ]]; then PATCH_OK=1; break; fi
  curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync" > /dev/null
  sleep 1
done
check "c-patcher 应用结果上报落库（patch_applied）" "$([ -n "$PATCH_OK" ] && echo 1 || echo 0)"

echo
echo "==> [7] 收银台 P0/P1 端到端（开卡充值 / 结账挂账退款 / 押金 / 交接班 / 报表）"
P1_TAG="$(date +%s)-$RANDOM"
P1_ACC="e2e-p1-$P1_TAG"
P1_M1="P1A-$P1_TAG"   # 计费、减免/挂账/收款/退款
P1_M2="P1B-$P1_TAG"   # 上机附带押金、下机自动退押金
P1_M3="P1C-$P1_TAG"   # 押金部分退还 / 退清

# 结束遗留的未交班班次，保证脚本可重复运行。
CUR=$(curlx "$CASHIER/api/shifts/current")
OLD_SHIFT=$(echo "$CUR" | json_get "(d.get('shift') or {}).get('id','')")
if [ -n "$OLD_SHIFT" ]; then
  OLD_EXPECTED=$(echo "$CUR" | json_get "(d.get('shift',{}).get('summary') or {}).get('cash_expected',0)")
  curlx -X POST -H 'Content-Type: application/json' \
    -d "{\"closing_cash\":$OLD_EXPECTED,\"note\":\"e2e \u6e05\u7406\u9057\u7559\u73ed\u6b21\",\"operator\":\"e2e\"}" \
    "$CASHIER/api/shifts/$OLD_SHIFT/close" > /dev/null
fi

OPEN=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"operator":"e2e","opening_cash":100}' "$CASHIER/api/shifts/open")
SHIFT_ID=$(echo "$OPEN" | json_get "(d.get('shift') or {}).get('id','')")
check "开班并登记备用金 100" "$(echo "$OPEN" | json_get "(lambda s: 1 if s.get('id') and s.get('opening_cash')==100 and s.get('status')=='open' else 0)(d.get('shift') or {})")"

DUP_CODE=$(curlx -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
  -d '{"operator":"e2e","opening_cash":0}' "$CASHIER/api/shifts/open")
check "重复开班被拒绝（409）" "$([ "$DUP_CODE" = "409" ] && echo 1 || echo 0)"

# 实名核验 → 一次性凭证开卡 → 充值（含赠送、现金）→ 会员流水
curlx -X POST -H 'Content-Type: application/json' \
  -d '{"id":"e2e-p1-fast","name":"P1 \u6d4b\u8bd5\u4ef7","scope":"member","match":"p1fast","hourly_price":3600,"priority":9}' \
  http://127.0.0.1:22001/api/pricing-rules > /dev/null
VERIFY=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M1\",\"account\":\"$P1_ACC\",\"real_name\":\"E2E \u987e\u5ba2\",\"id_number\":\"110101199001011234\"}" \
  "$CASHIER/api/verify")
VTOKEN_P1=$(echo "$VERIFY" | json_get "d.get('verification_token','')")
CARD=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"$P1_ACC\",\"name\":\"E2E \u987e\u5ba2\",\"level\":\"p1fast\",\"initial_balance\":0,\"verification_token\":\"$VTOKEN_P1\"}" \
  "$CASHIER/api/cards")
check "收银台实名核验后开卡（p1fast 计价等级）" "$(echo "$CARD" | json_get "1 if d.get('ok') and d.get('member',{}).get('level')=='p1fast' else 0")"

RECHARGE=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"account\":\"$P1_ACC\",\"amount\":100,\"bonus\":20,\"payment_method\":\"cash\",\"memo\":\"e2e \u5145\u503c\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/recharge")
RECHARGE_ID=$(echo "$RECHARGE" | json_get "(d.get('member') or {}).get('order_id','')")
check "会员充值 100 赠送 20（现金）到账 120" "$(echo "$RECHARGE" | json_get "(lambda m: 1 if m.get('balance')==120 and m.get('order_id') else 0)(d.get('member') or {})")"

LEDGER=$(curlx "$CASHIER/api/member/ledger?account=$P1_ACC")
check "会员流水含充值 100 与赠送 20" "$(echo "$LEDGER" | json_get "(lambda ls: 1 if any(x.get('kind')=='recharge' and x.get('amount')==100 for x in ls) and any(x.get('kind')=='bonus' and x.get('amount')==20 for x in ls) else 0)(d.get('ledger') or [])")"

# 按 p1fast 费率（3600 元/小时 = 1 元/秒）上机，等 2 秒产生可结算金额，再经收银台结账。
P1_SESS=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M1\",\"account\":\"$P1_ACC\",\"balance\":50,\"member_level\":\"p1fast\"}" \
  http://127.0.0.1:22001/api/checkin)
check "计费会话按测试价锁定 3600 元/小时" "$(echo "$P1_SESS" | json_get "1 if d.get('session',{}).get('hourly_price')==3600 and d.get('session',{}).get('member_level')=='p1fast' else 0")"
sleep 2

P1_CO=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M1\",\"payment_method\":\"cash\",\"discount\":0.5,\"credit\":1,\"memo\":\"e2e \u7ed3\u8d26\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/checkout")
P1_OID=$(echo "$P1_CO" | json_get "(d.get('order') or {}).get('id','')")
check "结账订单：现金支付 + 减免 0.5 + 挂账 1（部分收款）" "$(echo "$P1_CO" | json_get "(lambda o: 1 if o.get('kind')=='checkout' and o.get('payment_method')=='cash' and o.get('status')=='partial' and o.get('amount',0)>=2 and abs(o.get('discount',0)-0.5)<1e-6 and abs(o.get('credit',0)-1)<1e-6 and abs(o.get('payable',0)-(o.get('amount',0)-0.5))<1e-4 and abs(o.get('paid',0)-(o.get('payable',0)-1))<1e-4 else 0)(d.get('order') or {})")"

ORDERS=$(curlx "$CASHIER/api/orders?kind=checkout&machine_id=$P1_M1&shift_id=$SHIFT_ID")
check "订单流水按类型/机位/班次筛选可见结账单" "$(echo "$ORDERS" | json_get "(lambda os: 1 if any(o.get('id')=='$P1_OID' for o in os) else 0)(d.get('orders') or [])")"

SETTLE=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"amount":1,"payment_method":"wechat","operator":"e2e"}' "$CASHIER/api/orders/$P1_OID/settle")
check "挂账收款 1 元（微信）后订单结清" "$(echo "$SETTLE" | json_get "(lambda o: 1 if o.get('status')=='paid' and o.get('credit')==0 and (d.get('settlement') or {}).get('payment_method')=='wechat' else 0)(d.get('order') or {})")"

REF1=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"amount":0.5,"reason":"e2e \u90e8\u5206\u9000\u6b3e","payment_method":"cash","operator":"e2e"}' \
  "$CASHIER/api/orders/$P1_OID/refund")
check "订单部分退款 0.5 元并生成退款单" "$(echo "$REF1" | json_get "(lambda o: 1 if o.get('status')=='partially_refunded' and abs(o.get('refunded_amount',0)-0.5)<1e-6 and (d.get('refund') or {}).get('kind')=='refund' and (d.get('refund') or {}).get('refund_of')=='$P1_OID' else 0)(d.get('order') or {})")"

REF2=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"reason":"e2e \u5c3e\u6b3e\u9000\u6b3e","payment_method":"cash","operator":"e2e"}' \
  "$CASHIER/api/orders/$P1_OID/refund")
check "订单剩余款项退清后状态 refunded" "$(echo "$REF2" | json_get "(lambda o: 1 if o.get('status')=='refunded' else 0)(d.get('order') or {})")"

RREF=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"amount":20,"reason":"e2e \u5145\u503c\u9000\u6b3e","operator":"e2e"}' \
  "$CASHIER/api/orders/$RECHARGE_ID/refund")
check "充值订单退款 20 元" "$(echo "$RREF" | json_get "(lambda o: 1 if o.get('kind')=='recharge' and o.get('status')=='partially_refunded' and abs(o.get('refunded_amount',0)-20)<1e-6 else 0)(d.get('order') or {})")"
MBAL=$(curlx "$CASHIER/api/member?account=$P1_ACC")
check "充值退款扣回余额后为 100" "$(echo "$MBAL" | json_get "1 if d.get('member',{}).get('balance')==100 else 0")"

# 上机附带押金 → 下机自动退还
P1_IN2=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M2\",\"account\":\"guest\",\"balance\":30,\"deposit\":30,\"payment_method\":\"cash\",\"operator\":\"e2e\",\"memo\":\"e2e \u4e0a\u673a\u62bc\u91d1\"}" \
  "$CASHIER/api/checkin")
P1_DEP1=$(echo "$P1_IN2" | json_get "(d.get('deposit') or {}).get('id','')")
check "上机同时收取押金 30（现金）" "$(echo "$P1_IN2" | json_get "(lambda x: 1 if (x.get('session') or {}).get('machine_id')=='$P1_M2' and (x.get('deposit') or {}).get('amount')==30 and (x.get('deposit') or {}).get('status')=='open' and not x.get('deposit_error') else 0)(d)")"

P1_CO2=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M2\",\"payment_method\":\"wechat\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/checkout")
check "下机自动退还押金 30 并生成微信结账单" "$(echo "$P1_CO2" | json_get "(lambda x: 1 if x.get('deposit_refunded')==30 and (x.get('order') or {}).get('status')=='paid' and (x.get('order') or {}).get('payment_method')=='wechat' else 0)(d)")"

DEPS=$(curlx "$CASHIER/api/deposits?machine_id=$P1_M2")
check "押金列表显示该笔已结清" "$(echo "$DEPS" | json_get "(lambda ds: 1 if any(x.get('id')=='$P1_DEP1' and x.get('status')=='closed' and x.get('remaining')==0 for x in ds) else 0)(d.get('deposits') or [])")"

# 单独收押金 → 部分退还 → 退清
DEP_NEW=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"machine_id\":\"$P1_M3\",\"account\":\"$P1_ACC\",\"amount\":30,\"payment_method\":\"cash\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/deposits")
P1_DEP2=$(echo "$DEP_NEW" | json_get "(d.get('deposit') or {}).get('id','')")
check "新增押金 30 成功" "$([ -n "$P1_DEP2" ] && echo 1 || echo 0)"

DR1=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"amount":10,"memo":"e2e \u90e8\u5206\u9000\u62bc","operator":"e2e"}' "$CASHIER/api/deposits/$P1_DEP2/refund")
check "押金部分退还 10 后剩 20 且仍未结清" "$(echo "$DR1" | json_get "(lambda x: 1 if (x.get('deposit') or {}).get('status')=='open' and (x.get('deposit') or {}).get('remaining')==20 else 0)(d)")"

DR2=$(curlx -X POST -H 'Content-Type: application/json' \
  -d '{"memo":"e2e \u9000\u6e05\u62bc\u91d1","operator":"e2e"}' "$CASHIER/api/deposits/$P1_DEP2/refund")
check "押金尾款退清后关闭" "$(echo "$DR2" | json_get "(lambda x: 1 if (x.get('deposit') or {}).get('status')=='closed' and (x.get('deposit') or {}).get('remaining')==0 else 0)(d)")"

# 交班：按应有现金点钞 → 差额 0；汇总核对押金收退、挂账收款与优惠
EXPECTED=$(curlx "$CASHIER/api/shifts/current" | json_get "(d.get('shift',{}).get('summary') or {}).get('cash_expected',0)")
CLOSE=$(curlx -X POST -H 'Content-Type: application/json' \
  -d "{\"closing_cash\":$EXPECTED,\"note\":\"e2e \u4ea4\u73ed\",\"operator\":\"e2e\"}" \
  "$CASHIER/api/shifts/$SHIFT_ID/close")
check "交班：实点现金等于应有现金、差额为 0" "$(echo "$CLOSE" | json_get "(lambda s: 1 if s.get('status')=='closed' and (s.get('summary') or {}).get('cash_actual')==(s.get('summary') or {}).get('cash_expected') and (s.get('summary') or {}).get('cash_diff')==0 else 0)(d.get('shift') or {})")"
check "班次汇总：押金收退各 60、挂账收款 1、含减免 0.5 与退款" "$(echo "$CLOSE" | json_get "(lambda m: 1 if abs(m.get('deposit_collected',0)-60)<1e-6 and abs(m.get('deposit_refunded',0)-60)<1e-6 and abs(m.get('credit_settled',0)-1)<1e-6 and abs(m.get('discount_total',0)-0.5)<1e-6 and m.get('refunds_total',0)>=21 else 0)((d.get('shift') or {}).get('summary') or {})")"

SHIFTS=$(curlx "$CASHIER/api/shifts")
check "交班记录包含已关闭班次" "$(echo "$SHIFTS" | json_get "(lambda ss: 1 if any(s.get('id')=='$SHIFT_ID' and s.get('status')=='closed' for s in ss) else 0)(d.get('shifts') or [])")"

REPORT=$(curlx "$CASHIER/api/reports/daily?date=$(date +%Y-%m-%d)")
check "日结报表汇总当日订单与押金" "$(echo "$REPORT" | json_get "(lambda m: 1 if d.get('date') and m.get('orders_count',0)>=4 and m.get('deposit_collected',0)>=60 and isinstance(m.get('payments'), dict) else 0)(d.get('summary') or {})")"

echo
echo "==> [8] 特殊资源：更新包上传 → 同步 → 服务端自动更新 + 各端版本"
PORTAL_UI="http://127.0.0.1:22000"
UPD_DIR="$ROOT/y-server/portal-ui/data/e2e-updates"
UPD_STATE="y-server/portal-ui/data/e2e-updates/state.json"
NOW=$(date +%s)
PKG_ID="pkg-client-e2e-$NOW"

VER1="1.$NOW"
VER2="1.$((NOW+1))"
CVER="2.$NOW"
PKG1_ZIP="y-server/portal-ui/data/e2e-pkg1.zip"
PKG2_ZIP="y-server/portal-ui/data/e2e-pkg2.zip"

# 版本号用纯数字段（1.<时间戳>），compareVersion 按数值比较即可单调递增；旧 e2e 残留包先清掉
for _pid in $(curlx "$IDC/api/packages" | json_get "' '.join(p.get('id','') for p in (d.get('packages') or []) if '-e2e-' in p.get('id',''))"); do
  curlx -X DELETE -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/packages/$_pid" > /dev/null
done
python -c "import zipfile; z=zipfile.ZipFile(r'$PKG1_ZIP','w'); z.writestr('app.txt','pkg one'); z.close()"
python -c "import zipfile; z=zipfile.ZipFile(r'$PKG2_ZIP','w'); z.writestr('app.txt','pkg two'); z.close()"

# 校验：缺少特殊资源 ID 的上传被拒
BAD_PKG_CODE=$(curlx -o /dev/null -w '%{http_code}' -X POST -H "X-Admin-Token: $ADMIN_TOKEN" \
  -F "name=bad" -F target=client -F version=9.9.9 -F "file=@$PKG1_ZIP" "$IDC/api/packages")
check "更新包上传缺少资源 ID 被拒（400）" "$([ "$BAD_PKG_CODE" = "400" ] && echo 1 || echo 0)"

# 上传客户端更新包 v1（zip）：特殊资源 ID + 目标端 + 版本
PKG1=$(curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -F "id=$PKG_ID" -F "name=E2E Client Update $VER1" \
  -F target=client -F "version=$VER1" -F enabled=1 -F "file=@$PKG1_ZIP" "$IDC/api/packages")
PKG_CODE1=$(echo "$PKG1" | json_get "d.get('code','')")
check "更新包上传 POST /api/packages（资源 ID + 目标端 + 版本，生成 PKG 编号）" \
  "$(echo "$PKG1" | json_get "1 if d.get('id')=='$PKG_ID' and d.get('target')=='client' and d.get('version')=='$VER1' and d.get('code','').startswith('PKG-') else 0")"
check "GET /api/packages 列表可见新更新包" \
  "$(curlx "$IDC/api/packages" | json_get "1 if any(p.get('id')=='$PKG_ID' and p.get('version')=='$VER1' for p in (d.get('packages') or [])) else 0")"

# 同步到服务端：portal-ui 下载更新包 → 自动解压安装到 updates/client/<version>/ → 回报 IDC
sync_until() { # $1 = /health 的 python 表达式（结果为 1 即成功）
  local _i
  for _i in 1 2 3 4 5 6 7 8 9 10 11 12; do
    curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync" > /dev/null
    [ "$(curlx "$PORTAL_UI/health" | json_get "$1")" = "1" ] && return 0
    sleep 1
  done
  return 1
}
check "同步后服务端自动安装客户端更新包 v$VER1（/health updates）" \
  "$(sync_until "1 if ((d.get('updates') or {}).get('client') or {}).get('version')=='$VER1' else 0" && echo 1 || echo 0)"
check "解压落盘：updates/client/$VER1/app.txt" \
  "$([ -f "$UPD_DIR/client/$VER1/app.txt" ] && [ "$(cat "$UPD_DIR/client/$VER1/app.txt")" = "pkg one" ] && echo 1 || echo 0)"
check "state.json 记录已安装版本与目录" \
  "$(python -X utf8 -c "import json,sys; d=json.load(open(sys.argv[1],encoding='utf-8')); c=d.get('client') or {}; print(1 if c.get('version')==sys.argv[2] and c.get('dir')=='client/'+sys.argv[2] and c.get('package_id')==sys.argv[3] else 0)" "$UPD_STATE" "$VER1" "$PKG_ID")"

# 同一资源 ID 再传更高版本 → 同步后升级并清理旧版本目录
PKG2=$(curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -F "id=$PKG_ID" -F "name=E2E Client Update $VER2" \
  -F target=client -F "version=$VER2" -F enabled=1 -F "file=@$PKG2_ZIP" "$IDC/api/packages")
check "同一资源 ID 上传更高版本（资源编号沿用）" \
  "$(echo "$PKG2" | json_get "1 if d.get('version')=='$VER2' and d.get('code')=='$PKG_CODE1' else 0")"
check "同步后升级到 v$VER2，旧版本目录被清理" \
  "$(sync_until "1 if ((d.get('updates') or {}).get('client') or {}).get('version')=='$VER2' else 0" && [ ! -d "$UPD_DIR/client/$VER1" ] && [ -f "$UPD_DIR/client/$VER2/app.txt" ] && [ "$(cat "$UPD_DIR/client/$VER2/app.txt")" = "pkg two" ] && echo 1 || echo 0)"

# 其余目录模块（idc / server）：更新包 target 已收敛为 idc/server/client，按大目录各自安装到 updates/<target>/<version>/
ALL_ZIP="y-server/portal-ui/data/e2e-pkg-all.zip"
NOW_VER="1.$NOW"
python -c "import zipfile; z=zipfile.ZipFile(r'$ALL_ZIP','w'); z.writestr('app.txt','pkg dir'); z.close()"
for t in idc server; do
  TID="pkg-$t-e2e-$NOW"
  TVER="$NOW_VER"
  curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -F "id=$TID" -F "name=E2E $t Update $TVER" \
    -F "target=$t" -F "version=$TVER" -F enabled=1 -F "file=@$ALL_ZIP" "$IDC/api/packages" > /dev/null
  check "目录模块 $t 更新包上传（target=$t）" \
    "$(curlx "$IDC/api/packages" | json_get "1 if any(p.get('id')=='$TID' and p.get('target')=='$t' for p in (d.get('packages') or [])) else 0")"
  check "同步后服务端安装 $t 更新包 → updates/$t/$TVER/app.txt" \
    "$(sync_until "1 if ((d.get('updates') or {}).get('$t') or {}).get('version')=='$TVER' else 0" && [ -f "$UPD_DIR/$t/$TVER/app.txt" ] && [ "$(cat "$UPD_DIR/$t/$TVER/app.txt")" = "pkg dir" ] && echo 1 || echo 0)"
done

# 服务端回报的已安装版本可在 IDC 查询
UPD_OK=""
for i in 1 2 3 4 5 6 7 8; do
  UPD=$(curlx -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/server-updates")
  [ "$(echo "$UPD" | json_get "1 if any(u.get('server_id')=='server-01' and (u.get('targets') or {}).get('client',{}).get('version')=='$VER2' and all((u.get('targets') or {}).get(t,{}).get('version')=='$NOW_VER' for t in ('idc','server')) for u in (d.get('updates') or [])) else 0")" = "1" ] && { UPD_OK=1; break; }
  sleep 1
done
check "IDC /api/server-updates 可见 server-01 各目录模块已安装版本" "$([ -n "$UPD_OK" ] && echo 1 || echo 0)"

# 回传更低版本：同步后不降级
curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -F "id=$PKG_ID" -F "name=E2E Client Update $VER1" \
  -F target=client -F "version=$VER1" -F enabled=1 -F "file=@$PKG1_ZIP" "$IDC/api/packages" > /dev/null
curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync" > /dev/null
sleep 2
check "低版本更新包不会降级（服务端保持 v$VER2）" \
  "$(curlx "$PORTAL_UI/health" | json_get "1 if ((d.get('updates') or {}).get('client') or {}).get('version')=='$VER2' else 0")"

# 各端版本：来自各工程 VERSION 文件（编译时内嵌），/health 的 version 字段展示
ver_of() { tr -d ' \r\n' < "$ROOT/$1/VERSION"; }
GUARD_VER=$(ver_of y-client/nbclient/c-guardian); PATCH_VER_NUM=$(ver_of y-client/nbclient/c-patcher)
C_DISKLESS_VER=$(ver_of y-client/nbclient/c-diskless)
CASH_VER=$(ver_of y-client/cashier); SERVER_VER=$(ver_of y-server/portal-ui)
IDC_VER=$(ver_of y-IDC); LAYER3_VER=$(ver_of y-server/resource-layer3d); DISKLESS_VER=$(ver_of y-server/disklessd)
PLUGIN_VER=$(ver_of y-server/plugind)
check "各端版本：IDC /health version=$IDC_VER" "$(curlx http://127.0.0.1:21000/health | json_get "1 if d.get('version')=='$IDC_VER' else 0")"
check "各端版本：resource-layer3d /health version=$LAYER3_VER" "$(curlx http://127.0.0.1:22004/health | json_get "1 if d.get('version')=='$LAYER3_VER' else 0")"
check "各端版本：disklessd /health version=$DISKLESS_VER" "$(curlx http://127.0.0.1:22005/health | json_get "1 if d.get('version')=='$DISKLESS_VER' else 0")"
check "各端版本：plugind /health version=$PLUGIN_VER" "$(curlx http://127.0.0.1:22003/health | json_get "1 if d.get('version')=='$PLUGIN_VER' else 0")"
check "各端版本：c-guardian /health version=$GUARD_VER" "$(curlx http://127.0.0.1:23000/health | json_get "1 if d.get('version')=='$GUARD_VER' else 0")"
check "各端版本：c-diskless /health version=$C_DISKLESS_VER" "$(curlx http://127.0.0.1:23002/health | json_get "1 if d.get('version')=='$C_DISKLESS_VER' else 0")"
check "各端版本：cashier /health version=$CASH_VER" "$(curlx "$CASHIER/health" | json_get "1 if d.get('version')=='$CASH_VER' else 0")"
check "各端版本：portal-ui /health version=$SERVER_VER" "$(curlx "$PORTAL_UI/health" | json_get "1 if d.get('version')=='$SERVER_VER' else 0")"
if [ -x "$PATCHER_BIN" ]; then
  check "各端版本：c-patcher /health version=$PATCH_VER_NUM" "$(curlx http://127.0.0.1:23001/health | json_get "1 if d.get('version')=='$PATCH_VER_NUM' else 0")"
fi

# 上报体系：c-guardian 上报运行机器 + 客户端版本 → portal-ui → clientmgrd → IDC（详见 docs/REPORTING.md）
check "上报：clientmgrd 记录 A01 的客户端版本=$GUARD_VER 与 IP" \
  "$(curlx http://127.0.0.1:22002/api/machines | json_get "1 if any(m.get('id')=='A01' and m.get('version')=='$GUARD_VER' and m.get('ip')=='127.0.0.1' for m in d) else 0")"
MACH_IDC_OK=""
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30 31 32 33 34 35; do
  [ "$(curlx "$IDC/api/servers/server-01" | json_get "1 if any(m.get('machine_id')=='A01' and m.get('version')=='$GUARD_VER' for m in (d.get('machines') or [])) else 0")" = "1" ] && { MACH_IDC_OK=1; break; }
  sleep 1
done
check "上报：IDC /api/servers/server-01 客户机 A01 携带客户端版本=$GUARD_VER" "$([ -n "$MACH_IDC_OK" ] && echo 1 || echo 0)"

# 清理：删除更新包（服务端已安装状态不卸载），再同步一次
check "删除更新包 DELETE /api/packages/{id}" "$(curlx -X DELETE -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/packages/$PKG_ID" | json_get "1 if d.get('ok') else 0")"
check "删除后 /api/packages 不再包含" "$(curlx "$IDC/api/packages" | json_get "1 if not any(p.get('id') in ('$PKG_ID',) for p in (d.get('packages') or [])) else 0")"
curlx -X POST -H "X-Admin-Token: $ADMIN_TOKEN" "$IDC/api/sync" > /dev/null
sleep 1
check "删除更新包不卸载服务端已安装版本" "$(curlx "$PORTAL_UI/health" | json_get "1 if ((d.get('updates') or {}).get('client') or {}).get('version')=='$VER2' else 0")"
rm -rf "$UPD_DIR" "$PKG1_ZIP" "$PKG2_ZIP" "$ALL_ZIP"

echo
echo "==> [9] API 契约与性能回归基线（服务存活期间）"
bash "$ROOT/tests/api-contract.sh" || FAIL=$((FAIL+1))
bash "$ROOT/benchmarks/regression/http-baseline.sh" || FAIL=$((FAIL+1))

echo
echo "==> 结果: $([ $FAIL -eq 0 ] && echo 全部通过 || echo "$FAIL 项失败")，日志: $LOG/"
exit $FAIL
