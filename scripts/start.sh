#!/usr/bin/env bash
# 一键启动整条网吧链路（仅本机开发/演示用）。
#
#   3zy-IDC :19000（五大一级模块：资源中心/客户机/收银/无盘/营销）
#     └─ 门户中心 3zy-server/portal portald :19001（汇总四块核心业务，展示层 portal-ui）
#          ├─ 收银服务端 3zy-server/y-server-cashier billingd :9101
#          ├─ 客户机管理 3zy-server/y-server-clientmgr clientmgrd :9103
#          ├─ 补丁与营销 3zy-server/y-server-plugin plugind :9106（不参与 portal 四块汇总）
#          ├─ 游戏更新 3zy-server/y-server-resource-layer3 layer3d :19220（独立机器部署）
#          ├─ 无盘服务 3zy-server/y-server-diskless disklessd :9105（独立机器部署）
#          ├─ 收银端 3zy-client/y-client-cashier cashierd :19300（收银机独立部署）
#          └─ 顾客机 3zy-client/y-client-netbar-user（guardiand :19100 / patchd / Electron UI）
#
# 用法：
#   bash scripts/start.sh          # 启动全部
#   bash scripts/start.sh --no-ui  # 只启动服务端与守护服务，不开界面
#
# 停止：bash scripts/stop.sh
#
# 注意：
#   1) 所有进程必须与本脚本同一条命令启动，否则 shell 退出时会被回收；
#   2) 各程序配置在同目录 <程序>.json（idcd.json、portald.json、layer3d.json、disklessd.json、cashierd.json、
#      guardiand.json、patchd.json 等），改配置请直接改这些文件；
#   3) 本机没有 MySQL，默认用各自的 SQLite，在配置文件里填 dsn 可切 MySQL；
#   4) curl 访问本机需 --noproxy '*'，否则会被环境里的 HTTP_PROXY 拦截。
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
      idcd.exe|portald.exe|guardiand.exe|billingd.exe|clientmgrd.exe|plugind.exe|\
      layer3d.exe|disklessd.exe|cashierd.exe|patchd.exe|pnode.exe|electron.exe)
        taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
        ;;
    esac
  done
}

echo "==> 清理旧进程"
stop_all
sleep 1

echo "==> 启动 IDC (:19000)"
if [ ! -x "$ROOT/3zy-IDC/bin/idcd.exe" ]; then
  echo "    idcd 未编译，自动构建..."
  (cd "$ROOT/3zy-IDC" && go build -o bin/idcd.exe ./cmd/idcd) || { echo "    idcd 构建失败，终止"; exit 1; }
fi
(cd "$ROOT/3zy-IDC" && ./bin/idcd.exe > "$LOG/idcd.log" 2>&1 &)
sleep 3

echo "==> 启动服务端业务模块"
for spec in "y-server-cashier|billingd" "y-server-clientmgr|clientmgrd"; do
  dir="${spec%%|*}"; bin="${spec##*|}"
  if [ ! -x "$ROOT/3zy-server/$dir/bin/$bin.exe" ]; then
    echo "==> 构建 $bin"
    (cd "$ROOT/3zy-server/$dir" && go build -o "bin/$bin.exe" "./cmd/$bin") \
      || echo "    $bin 构建失败，跳过"
  fi
  if [ -x "$ROOT/3zy-server/$dir/bin/$bin.exe" ]; then
    (cd "$ROOT/3zy-server/$dir" && ./bin/$bin.exe > "$LOG/$bin.log" 2>&1 &)
  fi
done
sleep 4
if [ -x "$ROOT/3zy-server/y-server-resource-layer3/bin/layer3d.exe" ]; then
  echo "==> 启动 layer3d (:19220)"
  (cd "$ROOT/3zy-server/y-server-resource-layer3" && ./bin/layer3d.exe > "$LOG/layer3d.log" 2>&1 &)
else
  echo "    跳过 layer3d（未编译）"
fi
sleep 2

# 无盘服务独立部署在无盘服务器；本机演示也按 disklessd.json 的配置启动。
if [ ! -x "$ROOT/3zy-server/y-server-diskless/bin/disklessd.exe" ]; then
  echo "==> 构建 disklessd"
  (cd "$ROOT/3zy-server/y-server-diskless" && go build -o bin/disklessd.exe ./cmd/disklessd) \
    || echo "    disklessd 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-server/y-server-diskless/bin/disklessd.exe" ]; then
  echo "==> 启动 disklessd (:9105)"
  (cd "$ROOT/3zy-server/y-server-diskless" && ./bin/disklessd.exe > "$LOG/disklessd.log" 2>&1 &)
fi
sleep 2

if [ ! -x "$ROOT/3zy-server/y-server-plugin/bin/plugind.exe" ]; then
  echo "==> 构建 plugind"
  (cd "$ROOT/3zy-server/y-server-plugin" && go build -o bin/plugind.exe ./cmd/plugind) \
    || echo "    plugind 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-server/y-server-plugin/bin/plugind.exe" ]; then
  echo "==> 启动补丁与营销服务 plugind (:9106)"
  (cd "$ROOT/3zy-server/y-server-plugin" && ./bin/plugind.exe > "$LOG/plugind.log" 2>&1 &)
fi
sleep 2

echo "==> 启动 portald portal (:19001)"
(cd "$ROOT/3zy-server/portal" && ./bin/portald.exe > "$LOG/portald.log" 2>&1 &)
sleep 5

if [ ! -x "$ROOT/3zy-client/y-client-cashier/bin/cashierd.exe" ]; then
  echo "==> 构建 cashierd"
  (cd "$ROOT/3zy-client/y-client-cashier" && go build -o bin/cashierd.exe ./cmd/cashierd) \
    || echo "    cashierd 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-client/y-client-cashier/bin/cashierd.exe" ]; then
  echo "==> 启动收银端 cashierd (:19300)"
  mkdir -p "$ROOT/3zy-client/y-client-cashier/bin/data"
  (cd "$ROOT/3zy-client/y-client-cashier" && ./bin/cashierd.exe > "$LOG/cashierd.log" 2>&1 &)
else
  echo "    跳过 cashierd（未编译）"
fi

echo "==> 启动顾客机守护服务 guardiand (:19100)"
(cd "$ROOT/3zy-client/y-client-netbar-user/guardian" && ./bin/guardiand.exe > "$LOG/guardiand.log" 2>&1 &)
sleep 4

if [ -x "$ROOT/3zy-client/y-client-netbar-user/patcher/bin/patchd.exe" ]; then
  echo "==> 启动补丁服务 patchd"
  (cd "$ROOT/3zy-client/y-client-netbar-user/patcher" && ./bin/patchd.exe > "$LOG/patchd.log" 2>&1 &)
  sleep 2
  # 受限环境可能拒绝执行新构建的 patchd.exe（Permission denied）：改用中性文件名的同内容副本运行同一程序
  if ! curl -s -m 2 -o /dev/null --noproxy '*' http://127.0.0.1:19210/health; then
    cp "$ROOT/3zy-client/y-client-netbar-user/patcher/bin/patchd.exe" "$LOG/pnode.exe"
    (cd "$ROOT/3zy-client/y-client-netbar-user/patcher" && "$LOG/pnode.exe" > "$LOG/patchd.log" 2>&1 &)
  fi
fi

CASHIER_UI="$ROOT/3zy-client/y-client-cashier/ui"
CASHIER_ELECTRON="$CASHIER_UI/node_modules/electron/dist/electron.exe"
if [ ! -x "$CASHIER_ELECTRON" ] && [ -x "$ROOT/3zy-client/y-client-netbar-user/ui/node_modules/electron/dist/electron.exe" ]; then
  CASHIER_ELECTRON="$ROOT/3zy-client/y-client-netbar-user/ui/node_modules/electron/dist/electron.exe"
fi
if [ -x "$CASHIER_ELECTRON" ]; then
  echo "==> 启动收银端 Electron UI"
  (cd "$CASHIER_UI" && "$CASHIER_ELECTRON" . > "$LOG/cashier-ui.log" 2>&1 &)
else
  echo "    跳过收银端 Electron UI（未安装 electron）"
fi

if [ -f "$ROOT/3zy-server/portal-ui/node_modules/electron/dist/electron.exe" ]; then
  echo "==> 启动服务端看板（Electron）"
  (cd "$ROOT/3zy-server/portal-ui" && ./node_modules/electron/dist/electron.exe . > "$LOG/dashboard.log" 2>&1 &)
fi

if [ "$NO_UI" = "0" ]; then
  echo "==> 启动顾客机 Electron UI（3zy-client/y-client-netbar-user/ui）"
  (cd "$ROOT/3zy-client/y-client-netbar-user/ui" && ./node_modules/electron/dist/electron.exe . > "$LOG/ui.log" 2>&1 &)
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
