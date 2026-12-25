#!/usr/bin/env bash
# 查看 / 修改各工程版本号。版本源是各模块根目录的 VERSION 文件：Go 程序编译时内嵌（/health 与界面「关于」展示），
# 桌面界面版本元数据随之同步（Wails UI 在 wails.yaml 中声明版本）。
#
# 用法：
#   bash scripts/version.sh                      # 列出全部工程版本
#   bash scripts/version.sh set <工程> <版本>    # 修改单个工程，如 set portal 1.2.0
#   bash scripts/version.sh set all <版本>       # 修改全部工程
# 工程名：idc portal cashierd clientmgr layer3 diskless plugin guardian patcher cashier
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

projects() {
  case "$1" in
    idc)       echo "3zy-IDC" ;;
    portal)    echo "3zy-server/portal" ;;
    cashierd)  echo "3zy-server/y-server-cashier" ;;
    clientmgr) echo "3zy-server/y-server-clientmgr" ;;
    plugin)    echo "3zy-server/y-server-plugin" ;;
    layer3)    echo "3zy-server/y-server-resource-layer3" ;;
    diskless)  echo "3zy-server/y-server-diskless" ;;
    guardian)  echo "3zy-client/y-client-netbar-user/guardian" ;;
    patcher)   echo "3zy-client/y-client-netbar-user/patcher" ;;
    cashier)   echo "3zy-client/y-client-cashier" ;;
    wxapp)     echo "3zy-wxapp" ;;
    *) return 1 ;;
  esac
}
ALL="idc portal cashierd clientmgr layer3 diskless plugin guardian patcher cashier wxapp"

# Interface metadata follows the module version.
sync_ui_version() { # $1 project name  $2 version
  local dir file
  case "$1" in
    idc)      dir="3zy-IDC/web"; file="package.json" ;;
    portal)   dir="3zy-server/portal-ui"; file="wails.yaml" ;;
    guardian) dir="3zy-client/y-client-netbar-user/ui"; file="wails.yaml" ;;
    cashier)  dir="3zy-client/y-client-cashier/ui"; file="wails.yaml" ;;
    *) return 0 ;;
  esac
  local f="$ROOT/$dir/$file"
  [ -f "$f" ] || return 0
  if [ "$(uname -s)" = "Darwin" ]; then
    if [ "$file" = "wails.yaml" ]; then
      sed -i '' -E "s/^(  version:[[:space:]]*).*/\1$2/" "$f"
    else
      sed -i '' -E "s/(\"version\":[[:space:]]*\")[^\"]*\"/\1$2\"/" "$f"
    fi
  else
    if [ "$file" = "wails.yaml" ]; then
      sed -i -E "s/^(  version:[[:space:]]*).*/\1$2/" "$f"
    else
      sed -i -E "s/(\"version\":[[:space:]]*\")[^\"]*\"/\1$2\"/" "$f"
    fi
  fi
}

set_ver() { # $1 工程名  $2 版本
  local dir
  dir="$(projects "$1")" || { echo "未知工程: $1（可选: $ALL）" >&2; exit 1; }
  [[ "$2" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.]+)?$ ]] || { echo "版本号需为 x.y.z 形式: $2" >&2; exit 1; }
  printf '%s\n' "$2" > "$ROOT/$dir/VERSION"
  sync_ui_version "$1" "$2"
  echo "  $1 -> $2（$dir/VERSION）"
}

case "${1:-list}" in
  set)
    [ $# -eq 3 ] || { echo "用法: bash scripts/version.sh set <工程|all> <版本>" >&2; exit 1; }
    if [ "$2" = "all" ]; then
      for p in $ALL; do set_ver "$p" "$3"; done
    else
      set_ver "$2" "$3"
    fi
    ;;
  list)
    printf '%-10s %-8s %s\n' "工程" "版本" "目录"
    for p in $ALL; do
      printf '%-10s %-8s %s\n' "$p" "$(tr -d ' \r\n' < "$ROOT/$(projects "$p")/VERSION")" "$(projects "$p")"
    done
    ;;
  *)
    echo "用法: bash scripts/version.sh [list | set <工程|all> <版本>]" >&2
    exit 1
    ;;
esac
