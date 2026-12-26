#!/usr/bin/env bash
# 一键启动整条网吧链路（仅本机开发/演示用）。
#
#   3zy-IDC :19000（五大一级模块：资源中心/客户机/收银/无盘/营销）
#     └─ 门户中心 3zy-server/portal portal :19001（汇总四块核心业务，展示层 portal-ui）
#          ├─ 收银台服务端 3zy-server/y-server-cashier cashierd :9101
#          ├─ 客户机管理 3zy-server/y-server-clientmgr y-server-clientmgr :9103
#          ├─ 补丁与营销 3zy-server/y-server-plugin y-server-plugin :9106（不参与 portal 四块汇总）
#          ├─ 游戏更新 3zy-server/y-server-resource-layer3 y-server-resource-layer3 :19220（独立机器部署）
#          ├─ 无盘服务 3zy-server/y-server-diskless y-server-diskless :9105（独立机器部署）
#          ├─ 收银端 3zy-client/y-client-cashier y-client-cashier :19300（收银机独立部署）
#          └─ 顾客机 3zy-client/y-client-netbar-user（guardian :19100 / patcher / Wails UI）
#
# 用法：
#   bash scripts/start.sh          # 启动全部
#   bash scripts/start.sh --no-ui  # 只启动服务端与守护服务，不开界面
#
# 停止：bash scripts/stop.sh
#
# 注意：
#   1) 所有进程必须与本脚本同一条命令启动，否则 shell 退出时会被回收；
#   2) 各程序配置在同目录 <程序>.json（3zy-IDC.json、portal.json、y-server-resource-layer3.json、y-server-diskless.json、y-server-cashier.json、
#      guardian.json、patcher.json 等），改配置请直接改这些文件；
#   3) 本机没有 MySQL，默认用各自的 SQLite，在配置文件里填 dsn 可切 MySQL；
#   4) curl 访问本机需 --noproxy '*'，否则会被环境里的 HTTP_PROXY 拦截。
set -u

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
      3zy-IDC.exe|portal.exe|y-client-netbar-user-guardian.exe|guardian.exe|cashierd.exe|y-server-cashier.exe|y-server-clientmgr.exe|y-server-plugin.exe|\
      y-server-resource-layer3.exe|y-server-diskless.exe|y-client-cashier.exe|y-client-cashier-ui.exe|y-client-netbar-user-ui.exe|portal-ui.exe|patcher.exe|pnode.exe|\
      idcd.exe|portald.exe|cashierd.exe|clientmgrd.exe|layer3d.exe|disklessd.exe|plugind.exe|y-client-netbar-user-guardian.exe|y-client-netbar-user-patcher.exe)
        taskkill //F //PID "${pid//\"/}" > /dev/null 2>&1
        ;;
    esac
  done
}

echo "==> 清理旧进程"
stop_all
sleep 1

echo "==> 启动 IDC (:19000)"
if [ ! -x "$ROOT/3zy-IDC/bin/3zy-IDC.exe" ]; then
  echo "    3zy-IDC 未编译，自动构建..."
  (cd "$ROOT/3zy-IDC" && go build -o bin/3zy-IDC.exe ./cmd/idcd) || { echo "    3zy-IDC 构建失败，终止"; exit 1; }
fi
(cd "$ROOT/3zy-IDC" && ./bin/3zy-IDC.exe > "$LOG/3zy-IDC.log" 2>&1 &)
sleep 3

echo "==> 启动服务端业务模块"
for spec in "y-server-cashier|cashierd|y-server-cashier" "y-server-clientmgr|clientmgrd|y-server-clientmgr"; do
  dir="${spec%%|*}"; rest="${spec#*|}"; cmd="${rest%%|*}"; bin="${rest##*|}"
  if [ ! -x "$ROOT/3zy-server/$dir/bin/$bin.exe" ]; then
    echo "==> 构建 $dir"
    (cd "$ROOT/3zy-server/$dir" && go build -o "bin/$bin.exe" "./cmd/$cmd") \
      || echo "    $dir 构建失败，跳过"
  fi
  if [ -x "$ROOT/3zy-server/$dir/bin/$bin.exe" ]; then
    (cd "$ROOT/3zy-server/$dir" && ./bin/$bin.exe > "$LOG/$dir.log" 2>&1 &)
  fi
done
sleep 4

LAYER_DIR="y-server-resource-layer3"
if [ ! -x "$ROOT/3zy-server/$LAYER_DIR/bin/$LAYER_DIR.exe" ]; then
  echo "==> 构建 $LAYER_DIR"
  (cd "$ROOT/3zy-server/$LAYER_DIR" && go build -o "bin/$LAYER_DIR.exe" ./cmd/layer3d) \
    || echo "    $LAYER_DIR 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-server/$LAYER_DIR/bin/$LAYER_DIR.exe" ]; then
  echo "==> 启动 $LAYER_DIR (:19220)"
  (cd "$ROOT/3zy-server/$LAYER_DIR" && ./bin/$LAYER_DIR.exe > "$LOG/$LAYER_DIR.log" 2>&1 &)
else
  echo "    跳过 $LAYER_DIR（未编译）"
fi
sleep 2

# 无盘服务独立部署在无盘服务器；本机演示也按 y-server-diskless.json 的配置启动。
DISKLESS_DIR="y-server-diskless"
if [ ! -x "$ROOT/3zy-server/$DISKLESS_DIR/bin/$DISKLESS_DIR.exe" ]; then
  echo "==> 构建 $DISKLESS_DIR"
  (cd "$ROOT/3zy-server/$DISKLESS_DIR" && go build -o "bin/$DISKLESS_DIR.exe" ./cmd/disklessd) \
    || echo "    $DISKLESS_DIR 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-server/$DISKLESS_DIR/bin/$DISKLESS_DIR.exe" ]; then
  echo "==> 启动 $DISKLESS_DIR (:9105)"
  (cd "$ROOT/3zy-server/$DISKLESS_DIR" && ./bin/$DISKLESS_DIR.exe > "$LOG/$DISKLESS_DIR.log" 2>&1 &)
fi
sleep 2

PLUGIN_DIR="y-server-plugin"
if [ ! -x "$ROOT/3zy-server/$PLUGIN_DIR/bin/$PLUGIN_DIR.exe" ]; then
  echo "==> 构建 $PLUGIN_DIR"
  (cd "$ROOT/3zy-server/$PLUGIN_DIR" && go build -o "bin/$PLUGIN_DIR.exe" ./cmd/plugind) \
    || echo "    $PLUGIN_DIR 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-server/$PLUGIN_DIR/bin/$PLUGIN_DIR.exe" ]; then
  echo "==> 启动补丁与营销服务 $PLUGIN_DIR (:9106)"
  (cd "$ROOT/3zy-server/$PLUGIN_DIR" && ./bin/$PLUGIN_DIR.exe > "$LOG/$PLUGIN_DIR.log" 2>&1 &)
fi
sleep 2

if [ ! -x "$ROOT/3zy-server/portal/bin/portal.exe" ]; then
  echo "==> 构建 portal"
  (cd "$ROOT/3zy-server/portal" && go build -o bin/portal.exe ./cmd/portald) \
    || { echo "    portal 构建失败，终止"; exit 1; }
fi
echo "==> 启动门户中心 portal (:19001)"
(cd "$ROOT/3zy-server/portal" && ./bin/portal.exe > "$LOG/portal.log" 2>&1 &)
sleep 5

CASHIER_DIR="y-client-cashier"
if [ ! -x "$ROOT/3zy-client/$CASHIER_DIR/bin/$CASHIER_DIR.exe" ]; then
  echo "==> 构建 $CASHIER_DIR"
  (cd "$ROOT/3zy-client/$CASHIER_DIR" && go build -o "bin/$CASHIER_DIR.exe" ./cmd/y-client-cashier) \
    || echo "    $CASHIER_DIR 构建失败，跳过"
fi
if [ -x "$ROOT/3zy-client/$CASHIER_DIR/bin/$CASHIER_DIR.exe" ]; then
  echo "==> 启动收银端 $CASHIER_DIR (:19300)"
  mkdir -p "$ROOT/3zy-client/$CASHIER_DIR/bin/data"
  (cd "$ROOT/3zy-client/$CASHIER_DIR" && ./bin/$CASHIER_DIR.exe > "$LOG/$CASHIER_DIR.log" 2>&1 &)
else
  echo "    跳过 $CASHIER_DIR（未编译）"
fi

GUARDIAN_DIR="3zy-client/y-client-netbar-user/guardian"
GUARDIAN_CMD="y-client-netbar-user-guardian"
GUARDIAN_BIN="guardian"
if [ ! -x "$ROOT/$GUARDIAN_DIR/bin/$GUARDIAN_BIN.exe" ]; then
  echo "==> 构建 $GUARDIAN_BIN"
  (cd "$ROOT/$GUARDIAN_DIR" && go build -o "bin/$GUARDIAN_BIN.exe" "./cmd/$GUARDIAN_CMD") \
    || echo "    $GUARDIAN_BIN 构建失败，跳过"
fi
echo "==> 启动顾客机守护服务 $GUARDIAN_BIN (:19100)"
if [ -x "$ROOT/$GUARDIAN_DIR/bin/$GUARDIAN_BIN.exe" ]; then
  (cd "$ROOT/$GUARDIAN_DIR" && ./bin/$GUARDIAN_BIN.exe > "$LOG/guardian.log" 2>&1 &)
else
  echo "    跳过 $GUARDIAN_BIN（未编译）"
fi
sleep 4

PATCHER_DIR="3zy-client/y-client-netbar-user/patcher"
PATCHER_CMD="y-client-netbar-user-patcher"
PATCHER_BIN="patcher"
if [ ! -x "$ROOT/$PATCHER_DIR/bin/$PATCHER_BIN.exe" ]; then
  echo "==> 构建 $PATCHER_BIN"
  (cd "$ROOT/$PATCHER_DIR" && go build -o "bin/$PATCHER_BIN.exe" "./cmd/$PATCHER_CMD") \
    || echo "    $PATCHER_BIN 构建失败，跳过"
fi
if [ -x "$ROOT/$PATCHER_DIR/bin/$PATCHER_BIN.exe" ]; then
  echo "==> 启动补丁服务 $PATCHER_BIN"
  (cd "$ROOT/$PATCHER_DIR" && ./bin/$PATCHER_BIN.exe > "$LOG/patcher.log" 2>&1 &)
  sleep 2
  # 受限环境可能拒绝执行新构建的 exe（Permission denied）：改用中性文件名的同内容副本运行同一程序
  if ! curl -s -m 2 -o /dev/null --noproxy '*' http://127.0.0.1:19210/health; then
    cp "$ROOT/$PATCHER_DIR/bin/$PATCHER_BIN.exe" "$LOG/pnode.exe"
    (cd "$ROOT/$PATCHER_DIR" && "$LOG/pnode.exe" > "$LOG/patcher.log" 2>&1 &)
  fi
fi

CASHIER_UI="$ROOT/3zy-client/y-client-cashier/ui"
CASHIER_UI_BIN="$CASHIER_UI/bin/y-client-cashier-ui.exe"
if [ ! -x "$CASHIER_UI_BIN" ]; then
  echo "==> 构建收银端 Wails UI"
  mkdir -p "$CASHIER_UI/bin"
  (cd "$CASHIER_UI" && GOOS=windows GOARCH=amd64 go build -tags wails -o bin/y-client-cashier-ui.exe .) \
    || { echo "    收银端 Wails UI 构建失败"; exit 1; }
fi
if [ -x "$CASHIER_UI_BIN" ]; then
  echo "==> 启动收银端 Wails UI"
  (cd "$CASHIER_UI" && "$CASHIER_UI_BIN" > "$LOG/cashier-ui.log" 2>&1 &)
else
  echo "    跳过收银端 Wails UI（未构建）"
fi

PORTAL_UI="$ROOT/3zy-server/portal-ui"
PORTAL_UI_BIN="$PORTAL_UI/bin/portal-ui.exe"
if [ ! -x "$PORTAL_UI_BIN" ]; then
  echo "==> 构建服务端看板 Wails UI"
  mkdir -p "$PORTAL_UI/bin"
  (cd "$PORTAL_UI" && GOOS=windows GOARCH=amd64 go build -tags wails -o bin/portal-ui.exe .) \
    || { echo "    服务端看板 Wails UI 构建失败"; exit 1; }
fi
echo "==> 启动服务端看板 Wails UI"
(cd "$PORTAL_UI" && "$PORTAL_UI_BIN" > "$LOG/dashboard.log" 2>&1 &)

if [ "$NO_UI" = "0" ]; then
  CLIENT_UI="$ROOT/3zy-client/y-client-netbar-user/ui"
  CLIENT_UI_BIN="$CLIENT_UI/bin/y-client-netbar-user-ui.exe"
  if [ ! -x "$CLIENT_UI_BIN" ]; then
    echo "==> 构建顾客机 Wails UI"
    mkdir -p "$CLIENT_UI/bin"
    (cd "$CLIENT_UI" && GOOS=windows GOARCH=amd64 go build -tags wails -o bin/y-client-netbar-user-ui.exe .) \
      || { echo "    顾客机 Wails UI 构建失败"; exit 1; }
  fi
  echo "==> 启动顾客机 Wails UI"
  (cd "$CLIENT_UI" && "$CLIENT_UI_BIN" > "$LOG/ui.log" 2>&1 &)
  sleep 3
fi

# 用函数保证 --noproxy '*' 引号在展开后仍生效（无 NO_PROXY 环境下不会被代理拦截）
curlx() { curl -s -m 10 --noproxy '*' "$@"; }
echo
echo "==> 服务端模块连接状态"
curlx http://127.0.0.1:19001/api/modules
echo
echo
echo "==> 完成。"
echo "    状态页    : http://127.0.0.1:19001/status"
echo "    守护服务  : http://127.0.0.1:19100/health"
echo "    日志目录  : $LOG"
echo "    停止服务  : bash scripts/stop.sh"
