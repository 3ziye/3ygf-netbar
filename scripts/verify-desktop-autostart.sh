#!/usr/bin/env bash
# 桌面安装包自动启动验证（c-ui / cashier-ui / portal-ui）。
#
# 用法：
#   bash scripts/verify-desktop-autostart.sh          # 静态检查 + NSIS 桩编译（CI 可跑）
#   bash scripts/verify-desktop-autostart.sh --live   # 追加静默安装/开机自启项/进程拉起/卸载清理实测（Windows）
set -u
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LIVE=0
[ "${1:-}" = "--live" ] && LIVE=1

FAIL=0
check() { # $1 描述  $2 条件(0=成功)
  if [ "$2" = "0" ]; then echo "  PASS $1"; else echo "  FAIL $1"; FAIL=1; fi
}

SPECS=(
  "y-client/nbclient/c-ui|c-ui"
  "y-client/cashier/ui|cashier-ui"
  "y-server/portal-ui|portal-ui"
)

echo "==> 检查桌面 NSIS 安装模板（自动启动 + 开机自启）"
for spec in "${SPECS[@]}"; do
  dir="${spec%%|*}"; name="${spec##*|}"
  nsi="$ROOT/$dir/packaging/windows/installer.nsi"
  [ -f "$nsi" ] || { echo "  FAIL 缺少 $nsi"; FAIL=1; continue; }
  txt="$(cat "$nsi")"
  echo "$txt" | grep -q 'MUI_FINISHPAGE_RUN "\$INSTDIR\\\${PRODUCT_EXECUTABLE}"' && run_ok=0 || run_ok=1
  echo "$txt" | grep -q 'WriteRegStr HKCU "Software\\Microsoft\\Windows\\CurrentVersion\\Run"' && reg_ok=0 || reg_ok=1
  echo "$txt" | grep -q 'DeleteRegValue HKCU "Software\\Microsoft\\Windows\\CurrentVersion\\Run"' && del_ok=0 || del_ok=1
  echo "$txt" | grep -q 'SectionIn RO' && main_ok=0 || main_ok=1
  check "$name 完成页自动运行" "$run_ok"
  check "$name 开机自启项写入" "$reg_ok"
  check "$name 卸载清理自启项" "$del_ok"
  check "$name 主程序必选" "$main_ok"
done

MAKENSIS=""
if command -v makensis.exe >/dev/null 2>&1; then
  MAKENSIS="$(command -v makensis.exe)"
else
  for nsis_dir in "/c/Program Files (x86)/NSIS" "/c/Program Files/NSIS"; do
    [ -x "$nsis_dir/makensis.exe" ] && MAKENSIS="$nsis_dir/makensis.exe" && break
  done
fi
if [ -n "$MAKENSIS" ]; then
  echo "==> NSIS 桩编译验证（3 个模板）"
  for spec in "${SPECS[@]}"; do
    dir="${spec%%|*}"; name="${spec##*|}"
    wails_dir="$ROOT/$dir/.wails/build/default/windows-amd64/assets/windows/nsis"
    ico="$ROOT/$dir/.wails/build/default/windows-amd64/assets/windows/icon.ico"
    [ -f "$wails_dir/wails_tools.nsh" ] || { echo "  SKIP $name 缺少 wails_tools.nsh（先执行一次 wails3 build）"; continue; }
    [ -f "$ico" ] || ico="$ROOT/y-client/cashier/ui/icon.ico"
    tmp="$(mktemp -d /tmp/netbar-nsis.XXXXXX)"
    mkdir -p "$tmp/par" "$tmp/work"
    cp "$ico" "$tmp/par/icon.ico"
    cp "$wails_dir/wails_tools.nsh" "$tmp/work/"
    python -X utf8 -c '
import sys
src,dst,ico=sys.argv[1:]
t=open(src,encoding="utf-8").read()
t=t.replace("OutFile \"..\\..\\..\\bin\\${INFO_PROJECTNAME}-${ARCH}-installer.exe\"","OutFile \"out.exe\"")
t=t.replace("!define MUI_ICON \"..\\icon.ico\"","!define MUI_ICON \""+ico+"\"")
t=t.replace("!define MUI_UNICON \"..\\icon.ico\"","!define MUI_UNICON \""+ico+"\"")
open(dst,"w",encoding="utf-8").write(t)
' "$ROOT/$dir/packaging/windows/installer.nsi" "$tmp/work/installer.nsi" "$(cygpath -w "$tmp/par/icon.ico")"
    touch "$tmp/work/dummy.exe" "$tmp/work/MicrosoftEdgeWebview2Setup.exe" "$tmp/work/config.json"
    (cd "$tmp/work" && NETBAR_UI_CONFIG="$(cygpath -w "$tmp/work/config.json")" MSYS2_ARG_CONV_EXCL='*' \
      "$MAKENSIS" /NOCONFIG /V1 \
      -DINFO_PRODUCTVERSION=0.6.0 -DINFO_COMPANYNAME=3ziye -DINFO_PRODUCTNAME="$name" \
      -DINFO_COPYRIGHT=MIT -DINFO_PROJECTNAME="$name" -DPRODUCT_EXECUTABLE="$name.exe" \
      -DARG_WAILS_AMD64_BINARY="$(cygpath -w "$tmp/work/dummy.exe")" installer.nsi > "$tmp/build.log" 2>&1)
    rc=$?
    [ "$rc" = "0" ] && [ -s "$tmp/work/out.exe" ] && check "$name NSIS 编译" 0 || {
      echo "  FAIL $name NSIS 编译"; tail -12 "$tmp/build.log"; FAIL=1;
    }
    rm -rf "$tmp"
  done
else
  echo "  SKIP 未安装 makensis.exe"
fi

if [ "$LIVE" = "1" ]; then
  echo "==> 静默安装与自动启动实测"
  for spec in "${SPECS[@]}"; do
    dir="${spec%%|*}"; name="${spec##*|}"
    inst="$ROOT/$dir/bin/$name-installer.exe"
    [ -f "$inst" ] || { echo "  SKIP $name 缺少 $inst（先执行 scripts/package.sh）"; continue; }
    target="$(mktemp -d /tmp/netbar-ui-install.XXXXXX)"
    MSYS2_ARG_CONV_EXCL='*' "$inst" /S "/D=$(cygpath -w "$target")"
    exe="$target/$name.exe"
    [ -f "$exe" ] && [ -f "$target/$name.json" ] && check "$name 静默安装文件" 0 || check "$name 静默安装文件" 1
    reg=$(powershell -NoProfile -Command "(Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -ErrorAction SilentlyContinue).'$name'" 2>/dev/null | tr -d '\r')
    echo "$reg" | grep -q "$name.exe" && check "$name 开机自启注册表项" 0 || check "$name 开机自启注册表项" 1
    "$exe" >/dev/null 2>&1 &
    pid=$!
    sleep 3
    kill -0 "$pid" 2>/dev/null && check "$name 启动后进程存活" 0 || check "$name 启动后进程存活" 1
    kill "$pid" 2>/dev/null || true
    uninst="$(find "$target" -maxdepth 1 -iname 'unins*.exe' | head -1)"
    if [ -n "$uninst" ]; then
      MSYS2_ARG_CONV_EXCL='*' "$uninst" /S
      reg2=$(powershell -NoProfile -Command "(Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -ErrorAction SilentlyContinue).'$name'" 2>/dev/null | tr -d '\r')
      [ -z "$reg2" ] && check "$name 卸载清理自启项" 0 || check "$name 卸载清理自启项" 1
    fi
    rm -rf "$target"
  done
fi

[ "$FAIL" = "0" ] && echo "桌面安装包自动启动验证通过" || { echo "桌面安装包自动启动验证失败" >&2; exit 1; }
