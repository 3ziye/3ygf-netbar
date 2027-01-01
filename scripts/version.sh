#!/usr/bin/env bash
# 查看 / 修改各工程版本号。版本源是各模块根目录的 VERSION 文件：程序编译时内嵌（/health 与界面「关于」展示），
# 界面元数据随之同步（各工程 rc/info.json 的 version 字段、桌面界面在 wails.yaml、IDC 后台在 package.json）。
# 批量设置全部工程也可用 bash scripts/set-version.sh <版本>。
#
# 用法：
#   bash scripts/version.sh                      # 列出全部工程版本
#   bash scripts/version.sh set <工程> <版本>    # 修改单个工程，如 set portal-ui 1.2.0
#   bash scripts/version.sh set all <版本>       # 修改全部工程
# 工程名与目录同名：y-IDC portal-ui cashierd clientmgrd plugind resource-layer3d
#                   disklessd c-guardian c-patcher c-diskless cashier mobile
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

projects() {
  case "$1" in
    y-IDC)             echo "y-IDC" ;;
    portal-ui)         echo "y-server/portal-ui" ;;
    cashierd)          echo "y-server/cashierd" ;;
    clientmgrd)        echo "y-server/clientmgrd" ;;
    plugind)           echo "y-server/plugind" ;;
    resource-layer3d)  echo "y-server/resource-layer3d" ;;
    disklessd)         echo "y-server/disklessd" ;;
    c-guardian)        echo "y-client/nbclient/c-guardian" ;;
    c-patcher)         echo "y-client/nbclient/c-patcher" ;;
    c-diskless)        echo "y-client/nbclient/c-diskless" ;;
    cashier)           echo "y-client/cashier" ;;
    mobile)             echo "y-mobile" ;;
    *) return 1 ;;
  esac
}
ALL="y-IDC portal-ui cashierd clientmgrd plugind resource-layer3d disklessd c-guardian c-patcher c-diskless cashier mobile"

# 界面元数据跟随各自模块版本（wails.yaml / package.json / mobile src/config.ts / 界面工程的 rc/info.json）。
sync_rc_version() { # $1 rc/info.json 相对仓库根  $2 版本
  local f="$ROOT/$1"
  [ -f "$f" ] || return 1
  if [ "$(uname -s)" = "Darwin" ]; then
    sed -i '' -E 's/("version"[[:space:]]*:[[:space:]]*")[^"]*"/\1'"$2"'"/' "$f"
  else
    sed -i -E 's/("version"[[:space:]]*:[[:space:]]*")[^"]*"/\1'"$2"'"/' "$f"
  fi
}
rc_info() { # $1 工程名 -> rc/info.json 相对仓库根路径（无 rc 的工程返回非 0）
  case "$1" in
    y-IDC)             echo "y-IDC/rc/info.json" ;;
    portal-ui)         echo "y-server/portal-ui/rc/info.json" ;;
    cashierd)          echo "y-server/cashierd/rc/info.json" ;;
    clientmgrd)        echo "y-server/clientmgrd/rc/info.json" ;;
    plugind)           echo "y-server/plugind/rc/info.json" ;;
    resource-layer3d)  echo "y-server/resource-layer3d/rc/info.json" ;;
    disklessd)         echo "y-server/disklessd/rc/info.json" ;;
    c-guardian)        echo "y-client/nbclient/c-guardian/rc/info.json" ;;
    c-patcher)         echo "y-client/nbclient/c-patcher/rc/info.json" ;;
    c-diskless)        echo "y-client/nbclient/c-diskless/rc/info.json" ;;
    c-ui)              echo "y-client/nbclient/c-ui/rc/info.json" ;;
    cashier)           echo "y-client/cashier/rc/info.json" ;;
    cashier-ui)        echo "y-client/cashier/ui/rc/info.json" ;;
    *) return 1 ;;
  esac
}
sync_ui_version() { # $1 工程名  $2 版本
  local dir file
  case "$1" in
    y-IDC)      dir="y-IDC/web"; file="package.json" ;;
    portal-ui)  dir="y-server/portal-ui"; file="wails.yaml" ;;
    c-guardian) dir="y-client/nbclient/c-ui"; file="wails.yaml" ;;
    cashier)    dir="y-client/cashier/ui"; file="wails.yaml" ;;
    mobile)      dir="y-mobile/src"; file="config.ts" ;;
    *) return 0 ;;
  esac
  local f="$ROOT/$dir/$file"
  [ -f "$f" ] || return 0
  if [ "$(uname -s)" = "Darwin" ]; then
    case "$file" in
      wails.yaml) sed -i '' -E "s/^(  version:[[:space:]]*).*/\1$2/" "$f" ;;
      config.ts)  sed -i '' -E "s/^(  version:[[:space:]]*')[^']*'/\1$2'/" "$f" ;;
      *)          sed -i '' -E "s/(\"version\":[[:space:]]*\")[^\"]*\"/\1$2\"/" "$f" ;;
    esac
  else
    case "$file" in
      wails.yaml) sed -i -E "s/^(  version:[[:space:]]*).*/\1$2/" "$f" ;;
      config.ts)  sed -i -E "s/^(  version:[[:space:]]*')[^']*'/\1$2'/" "$f" ;;
      *)          sed -i -E "s/(\"version\":[[:space:]]*\")[^\"]*\"/\1$2\"/" "$f" ;;
    esac
  fi
  if [ "$1" = "mobile" ]; then
    local pkg="$ROOT/y-mobile/package.json"
    if [ -f "$pkg" ]; then
      if [ "$(uname -s)" = "Darwin" ]; then
        sed -i '' -E "s/(\"version\":[[:space:]]*\")[^\"]*\"/\1$2\"/" "$pkg"
      else
        sed -i -E "s/(\"version\":[[:space:]]*\")[^\"]*\"/\1$2\"/" "$pkg"
      fi
    fi
    # Capacitor Android 工程：versionName 跟随语义版本，versionCode 取 major*10000+minor*100+patch。
    local gradle="$ROOT/y-mobile/android/app/build.gradle"
    if [ -f "$gradle" ]; then
      local major minor patch code
      major="$(printf '%s' "$2" | cut -d. -f1)"
      minor="$(printf '%s' "$2" | cut -d. -f2)"
      patch="$(printf '%s' "$2" | cut -d. -f3)"
      code=$(( ${major:-0} * 10000 + ${minor:-0} * 100 + ${patch:-0} ))
      sed -i -E "s/(versionCode[[:space:]]+)[0-9]+/\1$code/" "$gradle"
      sed -i -E "s/(versionName[[:space:]]+\")[^\"]*\"/\1$2\"/" "$gradle"
    fi
  fi
  case "$1" in
    c-guardian) sync_rc_version "y-client/nbclient/c-ui/rc/info.json" "$2" || true ;;
    cashier)    sync_rc_version "y-client/cashier/ui/rc/info.json" "$2" || true ;;
  esac
}

set_ver() { # $1 工程名  $2 版本
  local dir rcpath
  dir="$(projects "$1")" || { echo "未知工程: $1（可选: $ALL）" >&2; exit 1; }
  [[ "$2" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.]+)?$ ]] || { echo "版本号需为 x.y.z 形式: $2" >&2; exit 1; }
  printf '%s\n' "$2" > "$ROOT/$dir/VERSION"
  if rcpath="$(rc_info "$1")"; then
    sync_rc_version "$rcpath" "$2" || { echo "缺少 rc 资源: $rcpath" >&2; exit 1; }
  fi
  sync_ui_version "$1" "$2"
  echo "  $1 -> $2（$dir/VERSION${rcpath:+，$rcpath}）"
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
    printf '%-20s %-8s %s\n' "工程" "版本" "目录"
    for p in $ALL; do
      printf '%-20s %-8s %s\n' "$p" "$(tr -d ' \r\n' < "$ROOT/$(projects "$p")/VERSION")" "$(projects "$p")"
    done
    ;;
  *)
    echo "用法: bash scripts/version.sh [list | set <工程|all> <版本>]" >&2
    exit 1
    ;;
esac
