#!/usr/bin/env bash
# 个人多设备「单机轻量模式」一键启动：IDC + 门户中心 + 计费/客户机/营销 + 守护服务 + 收银端。
# 全部使用 SQLite，数据、日志与配置副本集中在 deploy/lite/run/，不触碰开发/演示数据。
#
# 用法：
#   bash scripts/start-lite.sh            # 启动并前台等待（Ctrl+C 自动清理）
#   bash scripts/start-lite.sh --rebuild  # 强制重新编译 Go 程序
#   bash scripts/stop-lite.sh             # 或 Ctrl+C 停止
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN="${NETBAR_LITE_RUN:-$ROOT/deploy/lite/run}"
LOG="${NETBAR_LOG:-/tmp/netbar}"
CONF="$ROOT/deploy/lite/config"
REBUILD=0
[ "${1:-}" = "--rebuild" ] && REBUILD=1
BIN_EXT=""
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*|Windows*) BIN_EXT=".exe" ;;
esac

mkdir -p "$RUN/bin" "$RUN/data" "$RUN/games" "$RUN/apps" "$LOG"
PID_FILE="$RUN/lite.pids"

stop_lite() {
  [ -f "$PID_FILE" ] || return 0
  while IFS= read -r pid; do
    [ -n "${pid:-}" ] && kill "$pid" 2>/dev/null || true
  done < "$PID_FILE"
  sleep 1
  while IFS= read -r pid; do
    [ -n "${pid:-}" ] && kill -9 "$pid" 2>/dev/null || true
  done < "$PID_FILE"
  rm -f "$PID_FILE"
}
trap 'stop_lite' EXIT INT TERM
stop_lite

# 优先使用入门包中已编译的程序（bin/），否则从源码构建。
build_bin() { # $1 模块目录  $2 构建目标  $3 输出名
  local out="$RUN/bin/$3$BIN_EXT"
  if [ "$REBUILD" -eq 0 ] && [ -x "$out" ]; then return 0; fi
  echo "==> 编译 $3"
  (cd "$ROOT/$1" && go build -trimpath -ldflags "-s -w" -o "$out" "$2") || {
    echo "轻量模式编译失败：$1" >&2; exit 1;
  }
}

build_bin y-IDC "./cmd/y-IDC" y-IDC
build_bin y-server/cashierd "./cmd/cashierd" cashierd
build_bin y-server/clientmgrd "./cmd/clientmgrd" clientmgrd
build_bin y-server/plugind "./cmd/plugind" plugind
build_bin y-server/portal-ui "." portal-ui
build_bin y-client/nbclient/c-guardian "./cmd/c-guardian" c-guardian
build_bin y-client/cashier "./cmd/cashier" cashier

# 配置文件副本：运行时所有相对路径都落在 $RUN 下。
cp "$CONF"/*.json "$RUN/"

start_one() { # $1 程序名
  local bin="$RUN/bin/$1$BIN_EXT"
  (cd "$RUN" && exec "$bin" -config "$RUN/$1.json" > "$LOG/lite-$1.log" 2>&1) &
  echo "$!" >> "$PID_FILE"
}

echo "==> 启动单机轻量模式（数据目录：$RUN）"
start_one y-IDC

check_health() { # $1 程序名  $2 端口
  local code=""
  for _ in $(seq 1 40); do
    code="$(curl -s --noproxy '*' -m 1 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$2/health" || true)"
    [ "$code" = "200" ] && return 0
    sleep 0.5
  done
  echo "轻量模式启动失败：$1 (:$2) 健康检查未通过，日志末尾：" >&2
  tail -20 "$LOG/lite-$1.log" >&2
  return 1
}

check_health y-IDC 21000

# portal-ui 启动时会执行 IDC 授权校验，首次运行需为门店签发授权，否则阻断启动。
read -r ADMIN_USER ADMIN_PASS < <(python -c 'import json,sys; d=json.load(open(sys.argv[1],encoding="utf-8")); print(d.get("admin-user","admin"), d.get("admin-pass","admin123"))' "$RUN/y-IDC.json" | tr -d '\r')
LOGIN_BODY="$(python -c 'import json,sys; print(json.dumps({"username":sys.argv[1],"password":sys.argv[2]}))' "$ADMIN_USER" "$ADMIN_PASS" | tr -d '\r')"
ADMIN_TOKEN="$(curl -s --noproxy '*' -m 5 -X POST -H 'Content-Type: application/json' \
  -d "$LOGIN_BODY" http://127.0.0.1:21000/api/login | \
  python -c 'import sys,json; print(json.load(sys.stdin).get("token",""))' 2>/dev/null | tr -d '\r')"
[ -n "$ADMIN_TOKEN" ] || { echo "轻量模式失败：IDC 管理员登录失败，请检查 y-IDC.json 的 admin-user/admin-pass" >&2; exit 1; }
LICENSE_BODY="$(python -c 'import json,sys; print(json.dumps({"server_id":sys.argv[1],"store_name":"个人轻量模式","seats":50,"valid_until":"2099-12-31"}))' \
  "$(python -c 'import json,sys; print(json.load(open(sys.argv[1],encoding="utf-8")).get("server-id","portal-01"))' "$RUN/portal-ui.json" | tr -d '\r')" | tr -d '\r')"
curl -s --noproxy '*' -m 5 -X POST -H "X-Admin-Token: $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d "$LICENSE_BODY" http://127.0.0.1:21000/api/licenses > /dev/null

start_one cashierd
start_one clientmgrd
start_one plugind
start_one portal-ui
start_one c-guardian
start_one cashier

check_health cashierd 22001
check_health clientmgrd 22002
check_health plugind 22003
check_health portal-ui 22000
check_health c-guardian 23000
check_health cashier 24000

echo "==> 轻量模式已就绪（Ctrl+C 停止）"
echo "    IDC 管理后台：http://127.0.0.1:21000（admin / admin123，局域网使用前请修改）"
echo "    门户中心：    http://127.0.0.1:22000/status"
echo "    收银端页面：  http://127.0.0.1:24000（admin / lite123456，局域网使用前请修改）"
echo "    日志目录：    $LOG/lite-*.log"
wait
