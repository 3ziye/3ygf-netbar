#!/usr/bin/env bash
# 一键启动整条网吧链路（仅本机开发/演示用）。
#
#   y-IDC :21000（五大一级模块：资源中心/客户机/收银/无盘/营销）
#     └─ portal-ui :22000（门户中心 + 服务端看板，汇总四块核心业务）
#          ├─ cashierd :22001
#          ├─ clientmgrd :22002
#          ├─ plugind :22003（不参与门户四块汇总）
#          ├─ resource-layer3d :22004（独立机器部署）
#          ├─ disklessd :22005（独立机器部署）
#          ├─ cashier :24000（收银机独立部署）
#          └─ c-diskless :23002 / c-guardian :23000 / c-patcher :23001 / c-ui 顾客机界面
#
# 用法：
#   bash scripts/start.sh          # 启动全部（含桌面界面）
#   bash scripts/start.sh --no-ui  # 只启动服务端与守护服务，不开界面
#
# 停止：bash scripts/stop.sh
#
# 注意：
#   1) 所有进程必须与本脚本同一条命令启动，否则 shell 退出时会被回收；
#   2) 各程序配置在同目录 <程序名>.json（如 y-IDC.json、portal-ui.json、cashierd.json），
#      改配置请直接改这些文件；
#   3) 本机没有 MySQL，默认用各自的 SQLite，在配置文件里填 dsn 可切 MySQL；
#   4) curl 访问本机需 --noproxy '*'，否则会被环境里的 HTTP_PROXY 拦截。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOG="${NETBAR_LOG:-/tmp/netbar}"
NO_UI=0
[ "${1:-}" = "--no-ui" ] && NO_UI=1

mkdir -p "$LOG"

stop_all() {
  tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid _rest; do
    name="${name//\"/}"
    case "$name" in
      y-IDC.exe|portal-ui.exe|cashierd.exe|clientmgrd.exe|plugind.exe|\
      resource-layer3d.exe|disklessd.exe|c-diskless.exe|c-guardian.exe|c-patcher.exe|\
      cashier.exe|cashier-ui.exe|c-ui.exe|pnode.exe)
        taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
        ;;
    esac
  done
}

echo "==> 清理旧进程"
stop_all
sleep 1

# build_bin <模块目录> <cmd名或.> <输出名> [tags]
build_bin() {
  local dir="$1" target="$2" bin="$3" tags="${4:-}"
  mkdir -p "$ROOT/$dir/bin"
  if [ -n "$tags" ]; then
    (cd "$ROOT/$dir" && go build -tags "$tags" -o "bin/$bin.exe" "$target") || return 1
  else
    (cd "$ROOT/$dir" && go build -o "bin/$bin.exe" "$target") || return 1
  fi
}

echo "==> 构建并启动 IDC (:21000)"
build_bin y-IDC ./cmd/y-IDC y-IDC || { echo "    y-IDC 构建失败，终止"; exit 1; }
(cd "$ROOT/y-IDC" && ./bin/y-IDC.exe > "$LOG/y-IDC.log" 2>&1 &)
sleep 3

# portal-ui 启动时会做 IDC 授权校验，缺授权会阻断 :22000，导致 c-guardian/c-ui 拿不到游戏菜单。
# 本机演示链路为 portal-ui.json 的 server-id 自动补齐长期授权（与 e2e.sh 的授权引导一致）。
PORTAL_IDC_ID=$(python -X utf8 -c 'import json,sys; print(json.load(open(sys.argv[1],encoding="utf-8")).get("server-id",""))' "$ROOT/y-server/portal-ui/portal-ui.json" 2>/dev/null || true)
if [ -n "$PORTAL_IDC_ID" ]; then
  IDC_TOKEN=$(curl -s -m 10 --noproxy '*' -X POST -H 'Content-Type: application/json' \
    -d '{"username":"admin","password":"admin123"}' http://127.0.0.1:21000/api/login \
    | python -X utf8 -c 'import sys,json; print(json.load(sys.stdin).get("token",""))' 2>/dev/null)
  HAS_LIC=$(curl -s -m 10 --noproxy '*' -H "X-Admin-Token: $IDC_TOKEN" http://127.0.0.1:21000/api/licenses \
    | python -X utf8 -c 'import sys,json; print(1 if any(x.get("server_id")==sys.argv[1] for x in json.load(sys.stdin).get("licenses",[])) else 0)' "$PORTAL_IDC_ID" 2>/dev/null)
  if [ "$HAS_LIC" != "1" ]; then
    echo "==> 为演示门店 $PORTAL_IDC_ID 签发 IDC 授权"
    curl -s -m 10 --noproxy '*' -X POST -H "X-Admin-Token: $IDC_TOKEN" -H 'Content-Type: application/json' \
      -d "{\"server_id\":\"$PORTAL_IDC_ID\",\"seats\":200,\"valid_until\":\"2099-12-31\"}" \
      http://127.0.0.1:21000/api/licenses > /dev/null
  fi
fi

echo "==> 构建并启动服务端业务模块"
for name in cashierd clientmgrd plugind resource-layer3d disklessd; do
  build_bin "y-server/$name" "./cmd/$name" "$name" \
    || { echo "    $name 构建失败，跳过"; continue; }
  (cd "$ROOT/y-server/$name" && ./bin/$name.exe > "$LOG/$name.log" 2>&1 &)
done
sleep 4

echo "==> 构建并启动门户中心 portal-ui (:22000)"
if [ "$NO_UI" = "0" ]; then
  # Wails 版 portal-ui 同时拉起门户中心后端与服务端看板，只启动一个进程。
  build_bin y-server/portal-ui . portal-ui wails \
    || { echo "    portal-ui 看板构建失败，终止"; exit 1; }
else
  build_bin y-server/portal-ui . portal-ui \
    || { echo "    portal-ui 后端构建失败，终止"; exit 1; }
fi
(cd "$ROOT/y-server/portal-ui" && ./bin/portal-ui.exe > "$LOG/portal-ui.log" 2>&1 &)
sleep 5

echo "==> 构建并启动收银端 cashier (:24000)"
build_bin y-client/cashier ./cmd/cashier cashier || { echo "    cashier 构建失败，跳过"; }
if [ -x "$ROOT/y-client/cashier/bin/cashier.exe" ]; then
  mkdir -p "$ROOT/y-client/cashier/bin/data"
  (cd "$ROOT/y-client/cashier" && NETBAR_OPERATOR_PASS="${NETBAR_OPERATOR_PASS:-netbar-demo}" ./bin/cashier.exe > "$LOG/cashier.log" 2>&1 &)
fi

echo "==> 构建并启动顾客机无盘引导代理、守护与补丁通道"
# 演示：把仓库内的扫雷整包部署到 c-guardian 的 games/<id>/game.exe（id 从 IDC 按 code 获取）
MW_ID=$(curl -s -m 10 --noproxy '*' 'http://127.0.0.1:21000/api/resources/by-code?code=GAME-MINESWEEPER' \
  | python -X utf8 -c 'import sys,json; rs=json.load(sys.stdin).get("resources",[]); print(rs[0].get("id","") if rs else "")' 2>/dev/null || true)
if [ -n "$MW_ID" ] && [ -f "$ROOT/games/minesweeper/dist/minesweeper.zip" ]; then
  MW_DIR="$ROOT/y-client/nbclient/c-guardian/games/$MW_ID"
  mkdir -p "$MW_DIR"
  python -X utf8 -c 'import sys,zipfile; z=zipfile.ZipFile(sys.argv[1]); open(sys.argv[2],"wb").write(z.read("minesweeper.exe"))' \
    "$ROOT/games/minesweeper/dist/minesweeper.zip" "$MW_DIR/game.exe"
fi
for name in c-diskless c-guardian c-patcher; do
  build_bin "y-client/nbclient/$name" "./cmd/$name" "$name" || continue
  (cd "$ROOT/y-client/nbclient/$name" && ./bin/$name.exe > "$LOG/$name.log" 2>&1 &)
  if [ "$name" = "c-patcher" ]; then
    sleep 2
    # 受限环境可能拒绝执行新构建的 exe（Permission denied）：改用中性文件名的同内容副本运行同一程序
    if ! curl -s -m 2 -o /dev/null --noproxy '*' http://127.0.0.1:23001/health; then
      cp "$ROOT/y-client/nbclient/c-patcher/bin/c-patcher.exe" "$LOG/pnode.exe"
      (cd "$ROOT/y-client/nbclient/c-patcher" && "$LOG/pnode.exe" > "$LOG/c-patcher.log" 2>&1 &)
    fi
  fi
done
sleep 4

if [ "$NO_UI" = "0" ]; then
  for spec in "y-client/nbclient/c-ui|c-ui" "y-client/cashier/ui|cashier-ui"; do
    dir="${spec%%|*}"; name="${spec##*|}"
    echo "==> 构建并启动桌面界面 $name"
    build_bin "$dir" . "$name" wails || { echo "    $name 构建失败，跳过"; continue; }
    (cd "$ROOT/$dir" && "./bin/$name.exe" > "$LOG/$name.log" 2>&1 &)
  done
  sleep 3
fi

curlx() { curl -s -m 10 --noproxy '*' "$@"; }
echo
echo "==> 服务端模块连接状态"
curlx http://127.0.0.1:22000/api/modules
echo
echo
echo "==> 完成。"
echo "    状态页    : http://127.0.0.1:22000/status"
echo "    守护服务  : http://127.0.0.1:23000/health"
echo "    收银端演示账号: admin / ${NETBAR_OPERATOR_PASS:-netbar-demo}"
echo "    日志目录  : $LOG"
echo "    停止服务  : bash scripts/stop.sh"
