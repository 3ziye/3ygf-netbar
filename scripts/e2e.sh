#!/usr/bin/env bash
# 一键启动整条链路（IDC → 服务端 7 程序 → 顾客机守护服务），并做端到端验证。
# 用法：bash scripts/e2e.sh
# 注意：所有后台进程必须在同一条命令内启动并验证，shell 退出时会被回收。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CURL="curl -s -m 10 --noproxy '*'"
LOG=/tmp/netbar

mkdir -p "$LOG"
# 清理旧进程：按 PID 精确 kill，且只匹配本项目的 exe 名。
# 注意不要用 taskkill /IM（名称匹配过宽，可能命中宿主进程）。
cleanup() {
  tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid rest; do
    name="${name//\"/}"
    case "$name" in
      idcd.exe|portald.exe|guardiand.exe|billingd.exe|shopd.exe|clientmgrd.exe|gamed.exe|opsd.exe|auditd.exe|NetBarUI.exe)
        taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
        ;;
    esac
  done
}
cleanup
sleep 1

echo "==> 启动 IDC (19000)"
(cd "$ROOT/IDC" && ./bin/idcd.exe -addr :19000 -db data/idcd.db > "$LOG/idcd.log" 2>&1 &)
sleep 3

echo "==> 启动服务端 6 个业务模块"
for spec in "billing|billingd" "shop|shopd" "clientmgr|clientmgrd" \
            "game|gamed" "ops|opsd" "审计|auditd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  (cd "$ROOT/3zy-server/$dir" && ./bin/$bin.exe -db "data/$bin.db" > "$LOG/$bin.log" 2>&1 &)
done
sleep 4

echo "==> 启动 portald portal (19001)"
(cd "$ROOT/3zy-server/portal" && ./bin/portald.exe -addr :19001 -idc http://127.0.0.1:19000 \
   -cache cache -lang zh-CN -db data/portald.db > "$LOG/portald.log" 2>&1 &)
sleep 5

echo "==> 启动顾客机守护服务 (19100)"
(cd "$ROOT/3zy-client/guardian" && ./bin/guardiand.exe -addr 127.0.0.1:19100 \
   -portal http://127.0.0.1:19001 -machine-id A01 -data data -games-root games -apps-root apps \
   > "$LOG/guardiand.log" 2>&1 &)
sleep 4

TOKEN_FILE="$APPDATA/netbar/guardian.token"
if [ ! -f "$TOKEN_FILE" ]; then
  TOKEN_FILE="/c/Users/jacky/AppData/Roaming/netbar/guardian.token"
fi
TOKEN=$(cat "$TOKEN_FILE" 2>/dev/null)
echo "==> token: ${TOKEN:0:12}…"

echo
echo "==> [1] 服务端模块连接状态"
$CURL http://127.0.0.1:19001/api/modules
echo

echo "==> [2] portald 触发 IDC 同步"
$CURL -X POST http://127.0.0.1:19001/api/sync
echo

echo "==> [3] portald 下发的统一菜单（游戏 + 常用软件 + 网页）"
$CURL "http://127.0.0.1:19001/api/bootstrap?lang=zh-CN" | python -c "
import sys, json
d = json.load(sys.stdin)
for m in d.get('menu', []):
    print(f\"  [{m.get('source','?'):6}] {m.get('category','?'):8} {m.get('name','?'):12} launch={m.get('launch_type','?'):5} target={m.get('target') or '-'}\")
print('  共', len(d.get('menu', [])), '条')
print('  分组:', {k: [x['name'] for x in v] for k, v in (d.get('categories') or {}).items()})
"
echo

echo "==> [4] 顾客机守护服务菜单（白名单）"
$CURL -H "X-NetBar-Token: $TOKEN" http://127.0.0.1:19100/api/menu | python -c "
import sys, json
d = json.load(sys.stdin)
print('  共', len(d.get('menu', [])), '条')
for m in d.get('menu', []):
    print(f\"  [{m.get('source','?'):6}] {m.get('name','?'):12} launch={m.get('launch_type','?')}\")
"
echo

echo "==> [5] 上机登录"
$CURL -X POST -H "X-NetBar-Token: $TOKEN" -H "Content-Type: application/json" \
  -d '{"machine_id":"A01","account":"guest"}' http://127.0.0.1:19100/api/session/login | head -c 160
echo
echo
echo "==> [6] 打开网页条目（菜单 launch=url）"
URL_ID=$($CURL -H "X-NetBar-Token: $TOKEN" http://127.0.0.1:19100/api/menu | tr -d '\r\n' | python -c "
import sys, json
d = json.load(sys.stdin)
for m in d.get('menu', []):
    if m.get('launch_type') == 'url':
        print(m['id'], end=''); break
")
if [ -n "$URL_ID" ]; then
  echo "  条目 $URL_ID"
  $CURL -X POST -H "X-NetBar-Token: $TOKEN" -H "Content-Type: application/json" \
    -d "{\"entry_id\":\"$URL_ID\"}" http://127.0.0.1:19100/api/menu/launch
  echo
else
  echo "  （暂无 url 条目）"
fi
echo
echo "==> 完成。日志在 $LOG/"
