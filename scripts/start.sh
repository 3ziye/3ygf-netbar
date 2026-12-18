#!/usr/bin/env bash
# 一键启动整条网吧链路（仅本机开发/演示用）。
#
#   IDC :19000
#     └─ 服务端 8 个 Go 程序（billingd/shopd/clientmgrd/gamed/opsd/auditd/layer3d + portald :19001）
#          ├─ 收银端 cashierd :19300（经 portald 代理访问各业务模块）
#          └─ 顾客机 Go 守护服务 guardiand :19100
#               └─ 顾客机 Electron UI（3zy-client/ui）
#
# 用法：
#   bash scripts/start.sh          # 启动全部
#   bash scripts/start.sh --no-ui  # 只启动服务端与守护服务，不开界面
#
# 停止：bash scripts/stop.sh
#
# 注意：
#   1) 所有进程必须与本脚本同一条命令启动，否则 shell 退出时会被回收；
#   2) 本机没有 MySQL，各程序默认用各自的 SQLite（-db），加 -dsn 可切 MySQL；
#   3) curl 访问本机需 --noproxy '*'，否则会被环境里的 HTTP_PROXY 拦截。
set -u

# 宿主环境可能是 Electron 应用，会泄漏 ELECTRON_RUN_AS_NODE=1，
# 导致 electron.exe 被当作纯 Node 运行、主进程 app 未定义。启动前必须清掉。
unset ELECTRON_RUN_AS_NODE

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOG="${NETBAR_LOG:-/tmp/netbar}"
NO_UI=0
[ "${1:-}" = "--no-ui" ] && NO_UI=1

mkdir -p "$LOG"

# 停止残留进程：按进程名精确匹配后按 PID 结束。
# 不要用 taskkill /IM（名称匹配过宽，可能误杀无关进程）。
stop_all() {
  tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid _rest; do
    name="${name//\"/}"
    case "$name" in
      idcd.exe|portald.exe|guardiand.exe|billingd.exe|shopd.exe|clientmgrd.exe|\
      gamed.exe|opsd.exe|auditd.exe|layer3d.exe|cashierd.exe|electron.exe)
        taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
        ;;
    esac
  done
}

echo "==> 清理旧进程"
stop_all
sleep 1

echo "==> 启动 IDC (:19000)"
if [ ! -x "$ROOT/IDC/bin/idcd.exe" ]; then
  echo "    idcd 未编译，自动构建..."
  (cd "$ROOT/IDC" && go build -o bin/idcd.exe ./cmd/idcd) || { echo "    idcd 构建失败，终止"; exit 1; }
fi
(cd "$ROOT/IDC" && ./bin/idcd.exe -addr :19000 -db data/idcd.db > "$LOG/idcd.log" 2>&1 &)
sleep 3

echo "==> 启动服务端 6 个业务模块"
for spec in "billing|billingd" "shop|shopd" "clientmgr|clientmgrd" \
            "game|gamed" "ops|opsd" "audit|auditd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  if [ ! -x "$ROOT/3zy-server/$dir/bin/$bin.exe" ]; then
    echo "    跳过 $bin（未编译，先执行 go build -o bin/$bin.exe ./cmd/$bin）"
    continue
  fi
  (cd "$ROOT/3zy-server/$dir" && ./bin/$bin.exe -db "data/$bin.db" > "$LOG/$bin.log" 2>&1 &)
done
sleep 4
if [ -x "$ROOT/3zy-server/layer3/bin/layer3d.exe" ]; then
  echo "==> 启动 layer3d (:19220)"
  (cd "$ROOT/3zy-server/layer3" && ./bin/layer3d.exe -addr :19220 -idc http://127.0.0.1:19000 \
     -server-id layer3-01 -secret netbar-secret -data data -db data/layer3d.db -chunk 4 \
     > "$LOG/layer3d.log" 2>&1 &)
else
  echo "    跳过 layer3d（未编译）"
fi
sleep 2

echo "==> 启动 portald portal (:19001)"
(cd "$ROOT/3zy-server/portal" && ./bin/portald.exe -addr :19001 \
   -idc http://127.0.0.1:19000 -cache cache -lang zh-CN -db data/portald.db \
   -cashier-secret "${NETBAR_CASHIER_SECRET:-}" > "$LOG/portald.log" 2>&1 &)
sleep 5

if [ -x "$ROOT/3zy-cashier/bin/cashierd.exe" ]; then
  echo "==> 启动收银端 cashierd (:19300)"
  mkdir -p "$ROOT/3zy-cashier/bin/data"
  (cd "$ROOT/3zy-cashier" && ./bin/cashierd.exe -addr :19300 \
     -portal http://127.0.0.1:19001 -secret "${NETBAR_CASHIER_SECRET:-}" \
     -db data/cashierd.db > "$LOG/cashierd.log" 2>&1 &)
else
  echo "    跳过 cashierd（未编译）"
fi

echo "==> 启动顾客机守护服务 guardiand (:19100)"
(cd "$ROOT/3zy-client/guardian" && ./bin/guardiand.exe -addr 127.0.0.1:19100 \
   -portal http://127.0.0.1:19001 -data data -games-root games -apps-root apps \
   > "$LOG/guardiand.log" 2>&1 &)
sleep 4

if [ -x "$ROOT/3zy-client/patcher/bin/patchd.exe" ]; then
  echo "==> 启动补丁服务 patchd"
  (cd "$ROOT/3zy-client/patcher" && ./bin/patchd.exe -portal http://127.0.0.1:19001 \
     -poll 2s -db data/patchd.db > "$LOG/patchd.log" 2>&1 &)
fi

if [ -f "$ROOT/3zy-server/portal/node_modules/electron/dist/electron.exe" ]; then
  echo "==> 启动服务端看板（Electron）"
  (cd "$ROOT/3zy-server/portal" && ./node_modules/electron/dist/electron.exe . > "$LOG/dashboard.log" 2>&1 &)
fi

if [ "$NO_UI" = "0" ]; then
  echo "==> 启动顾客机 Electron UI（3zy-client/ui）"
  (cd "$ROOT/3zy-client/ui" && ./node_modules/electron/dist/electron.exe . > "$LOG/ui.log" 2>&1 &)
  sleep 3
fi

CURL="curl -s -m 10 --noproxy '*'"
echo
echo "==> 服务端模块连接状态"
$CURL http://127.0.0.1:19001/api/modules
echo
echo
echo "==> 完成。"
echo "    状态页    : http://127.0.0.1:19001/status"
echo "    守护服务  : http://127.0.0.1:19100/health"
echo "    日志目录  : $LOG"
echo "    停止服务  : bash scripts/stop.sh"
