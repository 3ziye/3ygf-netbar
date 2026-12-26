#!/usr/bin/env bash
# 打包各端发布产物到仓库根目录 dist/（不入库）。结构与说明见 docs/PACKAGING.md，Release 附件契约见 docs/RELEASE_PACKAGING.md。
#
# 用法：bash scripts/package.sh
#   TARGET_OS=windows|linux|darwin  目标系统（默认按本机 uname 自动识别；windows 产物带 .exe 与版本资源）
#   GOARCH=amd64|arm64|386          目标架构（默认本机架构；Wails 界面仅支持 amd64 / arm64）
#   DIST_DIR=<目录>                 输出目录（默认仓库根 dist/；交叉验证时可指到别处，避免覆盖 dist）
#   SKIP_WEB=1                      跳过 IDC 管理后台构建（npm run build），直接使用现有 3zy-IDC/web/dist（idcd 编译时内嵌它）
#   SKIP_INSTALLERS=1               跳过桌面界面打包（不生成便携版/安装包；Go 跨平台/跨架构交叉编译时使用）
#   NETBAR_CERT_FILE                Windows 代码签名证书（默认 certs/netbar-codesign.pfx，不存在时自动用 scripts/sign-cert.ps1 生成开发自签名证书）
#   NETBAR_CERT_PASSWORD            证书密码（默认 netbar-dev，与开发证书一致）
#
# 产物形态（顶层只保留 4 个大目录，与源码工程一一对应，子目录名与工程目录名一致）：
#   dist/3zy-IDC/                  IDC 中心机房（单程序 + 配置）
#   dist/3zy-client/               顾客侧：y-client-netbar-user（守护 + 补丁 + 顾客客户端界面）、y-client-cashier（收银端）
#   dist/3zy-server/               门店侧：portal（门户中心 + 计费 + 客户机管理 + 营销）、portal-ui（服务端看板）、
#                                  y-server-resource-layer3（游戏同步）、y-server-diskless（无盘）
#   dist/3zy-wxapp/                移动端扩展：微信小程序源码（导入微信开发者工具）
#   每个子目录都是可直接运行的绿色版：程序 + 同目录 JSON 配置 + 桌面界面程序文件（放同目录）。
#   只带程序本身的文件，不携带系统运行环境：Linux 界面为原生可执行文件 + deb（不捆绑 GTK/WebKitGTK
#   运行库，目标机需自行安装系统运行库），组件更新包 zip 同样只含程序文件与配置。
#   Go 程序可用 GOOS/GOARCH 交叉编译到任意 TARGET_OS/GOARCH；桌面界面需在目标系统本机打包
#   （Windows: 便携 exe + NSIS；Linux: 原生可执行文件 + deb；macOS: dmg + zip），要求 TARGET_OS/GOARCH 与本机一致。
#   Windows 下 Go exe 由 tools/winres 注入 VERSIONINFO 版本资源（右键属性 → 详细信息可见版本号），
#   版本号取自各工程源码里的 VERSION（编译内嵌，/health 的 version）。
#   dist/ 根目录另生成符合 docs/RELEASE_PACKAGING.md 的规范化附件（4 个组件包 + 分端安装包）及 SHA256SUMS.txt。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="${DIST_DIR:-$ROOT/dist}"
case "$DIST" in
  /*|[A-Za-z]:*) ;;
  *) DIST="$ROOT/$DIST" ;;
esac
GO="${GO:-go}"

# 本机系统 / 架构（默认目标取本机；设置 TARGET_OS / GOARCH 可交叉编译 Go 程序）
HOST_OS="$(uname -s)"
case "$HOST_OS" in
  MINGW*|MSYS*|CYGWIN*) HOST_OS=windows ;;
  Linux*) HOST_OS=linux ;;
  Darwin*) HOST_OS=darwin ;;
  *) HOST_OS=unknown ;;
esac
HOST_MACHINE="$(uname -m)"
case "$HOST_MACHINE" in
  x86_64|amd64) HOST_ARCH=amd64 ;;
  aarch64|arm64) HOST_ARCH=arm64 ;;
  i386|i686) HOST_ARCH=386 ;;
  *) HOST_ARCH="$HOST_MACHINE" ;;
esac
TARGET_OS="${TARGET_OS:-$HOST_OS}"
[ "$TARGET_OS" = "auto" ] && TARGET_OS="$HOST_OS"
ARCH="${GOARCH:-$HOST_ARCH}"
case "$TARGET_OS" in
  windows) BIN_EXT=".exe" ;;
  linux|darwin) BIN_EXT="" ;;
  *) echo "TARGET_OS 仅支持 windows / linux / darwin（当前: ${TARGET_OS}）" >&2; exit 1 ;;
esac
export GOOS="$TARGET_OS" GOARCH="$ARCH" CGO_ENABLED=0
cd "$ROOT"
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  if [ "$TARGET_OS" != "$HOST_OS" ] || [ "$ARCH" != "$HOST_ARCH" ]; then
    echo "错误：桌面界面只能在目标系统本机打包（本机 ${HOST_OS}/${HOST_ARCH}，目标 ${TARGET_OS}/${ARCH}）；交叉打包 Go 程序请设 SKIP_INSTALLERS=1" >&2
    exit 1
  fi
fi
if [ "$TARGET_OS" = "windows" ] && [ "${SKIP_INSTALLERS:-0}" != "1" ] && ! command -v makensis.exe >/dev/null 2>&1; then
  for nsis_dir in "/c/Program Files (x86)/NSIS" "/c/Program Files/NSIS"; do
    if [ -x "$nsis_dir/makensis.exe" ]; then
      PATH="$nsis_dir:$PATH"
      export PATH
      break
    fi
  done
  command -v makensis.exe >/dev/null 2>&1 || {
    echo "缺少 NSIS（makensis.exe）；请安装 NSIS 3，或将其目录添加到 PATH" >&2
    exit 1
  }
fi

PYTHON="${PYTHON:-}"
if [ -z "$PYTHON" ]; then
  # Windows 的 python3 可能只是应用商店占位符，逐个试跑确认可用。
  for c in python3 python; do
    if command -v "$c" >/dev/null 2>&1 && "$c" -c 'import sys' >/dev/null 2>&1; then PYTHON="$(command -v "$c")"; break; fi
  done
fi
[ -n "$PYTHON" ] || { echo "缺少 Python 3（生成/校验 zip 需要）" >&2; exit 1; }

ver_of() { tr -d ' \r\n' < "$ROOT/$1/VERSION"; }
IDC_VERSION="$(ver_of 3zy-IDC)"
SERVER_VERSION="$(ver_of 3zy-server/portal)"
CASHIERD_VERSION="$(ver_of 3zy-server/y-server-cashier)"
CLIENTMGR_VERSION="$(ver_of 3zy-server/y-server-clientmgr)"
PLUGIN_VERSION="$(ver_of 3zy-server/y-server-plugin)"
LAYER3_VERSION="$(ver_of 3zy-server/y-server-resource-layer3)"
DISKLESS_VERSION="$(ver_of 3zy-server/y-server-diskless)"
CLIENT_VERSION="$(ver_of 3zy-client/y-client-netbar-user/guardian)"
PATCH_VERSION="$(ver_of 3zy-client/y-client-netbar-user/patcher)"
CASHIER_VERSION="$(ver_of 3zy-client/y-client-cashier)"
WXAPP_VERSION="$(ver_of 3zy-wxapp)"

echo "==> 清理 dist（${DIST}；TARGET_OS=${TARGET_OS} GOARCH=${ARCH}，本机 ${HOST_OS}/${HOST_ARCH}）"
rm -rf "$DIST"
mkdir -p "$DIST"

echo "==> IDC 管理后台（web/dist，idcd 编译时内嵌）"
if [ "${SKIP_WEB:-0}" != "1" ]; then
  if [ -d "$ROOT/3zy-IDC/web/node_modules" ]; then
    (cd "$ROOT/3zy-IDC/web" && npm run build)
  else
    echo "    警告：3zy-IDC/web/node_modules 不存在，跳过 npm run build，使用现有 web/dist"
  fi
fi
[ -f "$ROOT/3zy-IDC/web/dist/index.html" ] || { echo "缺少 3zy-IDC/web/dist：请先在 3zy-IDC/web 执行 npm install && npm run build"; exit 1; }

build() { # $1 模块目录（相对仓库根）  $2 cmd 名  $3 输出（相对 dist/）  $4 产品名  $5 文件说明  $6 版本
  local mod="$1" cmd="$2" out="$3" product="$4" desc="$5" ver="$6"
  echo "  构建 ${out}（版本 ${ver}）"
  mkdir -p "$DIST/$(dirname "$out")"
  local syso="$ROOT/$mod/cmd/$cmd/resource_windows_$ARCH.syso"
  if [ "$TARGET_OS" = "windows" ]; then
    rm -f "$syso"
    GOOS= GOARCH= CGO_ENABLED=0 $GO run ./tools/winres -o "$syso" -arch "$ARCH" \
      -product-name "$product" -file-description "$desc" -file-version "$ver" \
      -internal-name "$(basename "$out" "$BIN_EXT")" -original-filename "$(basename "$out")"
  fi
  (cd "$ROOT/$mod" && $GO build -trimpath -ldflags "-s -w" -o "$DIST/$out" "./cmd/$cmd")
  if [ "$TARGET_OS" = "windows" ]; then rm -f "$syso"; fi
}

echo "==> 构建 Go 程序（${IDC_VERSION} / ${SERVER_VERSION} / ${CASHIERD_VERSION} / ${CLIENTMGR_VERSION} / ${PLUGIN_VERSION} / ${LAYER3_VERSION} / ${DISKLESS_VERSION} / ${CLIENT_VERSION} / ${PATCH_VERSION} / ${CASHIER_VERSION}）"
build 3zy-IDC              idcd        "3zy-IDC/3zy-IDC$BIN_EXT"                                  "NetBarIDC"            "IDC 资源管理服务（内嵌管理后台）"       "$IDC_VERSION"
build 3zy-server/portal    portald     "3zy-server/portal/portal$BIN_EXT"                        "NetBarPortal"         "门店服务端 portal（同步/聚合/自动更新）" "$SERVER_VERSION"
build 3zy-server/y-server-cashier   cashierd    "3zy-server/portal/y-server-cashier$BIN_EXT"                       "y-server-cashier"  "门店收银台服务端"                       "$CASHIERD_VERSION"
build 3zy-server/y-server-clientmgr clientmgrd  "3zy-server/portal/y-server-clientmgr$BIN_EXT"             "NetBarClientMgr"      "门店客户机管理服务"                     "$CLIENTMGR_VERSION"
build 3zy-server/y-server-plugin   plugind     "3zy-server/portal/y-server-plugin$BIN_EXT"                "NetBarPlugin"         "补丁与营销服务"                         "$PLUGIN_VERSION"
build 3zy-server/y-server-resource-layer3           layer3d     "3zy-server/y-server-resource-layer3/y-server-resource-layer3$BIN_EXT"  "NetBarLayer3"    "游戏同步服务器"                         "$LAYER3_VERSION"
build 3zy-server/y-server-diskless         disklessd   "3zy-server/y-server-diskless/y-server-diskless$BIN_EXT"   "NetBarDiskless"       "无盘服务器"                             "$DISKLESS_VERSION"
build 3zy-client/y-client-netbar-user/guardian  y-client-netbar-user-guardian "3zy-client/y-client-netbar-user/guardian$BIN_EXT"                              "NetBarGuardian"       "顾客机守护服务"                         "$CLIENT_VERSION"
build 3zy-client/y-client-netbar-user/patcher   y-client-netbar-user-patcher      "3zy-client/y-client-netbar-user/patcher$BIN_EXT"          "NetBarPatcher"        "顾客机更新服务"                         "$PATCH_VERSION"
build 3zy-client/y-client-cashier          y-client-cashier "3zy-client/y-client-cashier/y-client-cashier$BIN_EXT"     "y-client-cashier" "收银服务（内嵌收银台网页）"             "$CASHIER_VERSION"

cp_file() { # $1 源（相对仓库根）  $2 目标（相对 dist/）
  mkdir -p "$DIST/$(dirname "$2")"
  cp "$ROOT/$1" "$DIST/$2"
}

echo "==> JSON 配置（与程序同目录，程序启动时自动读取）"
cp_file 3zy-IDC/3zy-IDC.json                                            3zy-IDC/3zy-IDC.json
cp_file 3zy-server/portal/portal.json                               3zy-server/portal/portal.json
cp_file 3zy-server/y-server-cashier/y-server-cashier.json                    3zy-server/portal/y-server-cashier.json
cp_file 3zy-server/y-server-clientmgr/y-server-clientmgr.json                3zy-server/portal/y-server-clientmgr.json
cp_file 3zy-server/y-server-plugin/y-server-plugin.json                       3zy-server/portal/y-server-plugin.json
cp_file 3zy-server/portal-ui/portal-ui.json                         3zy-server/portal-ui/portal-ui.json
cp_file 3zy-server/y-server-resource-layer3/y-server-resource-layer3.json             3zy-server/y-server-resource-layer3/y-server-resource-layer3.json
cp_file 3zy-server/y-server-diskless/y-server-diskless.json                  3zy-server/y-server-diskless/y-server-diskless.json
cp_file 3zy-client/y-client-netbar-user/guardian/guardian.json      3zy-client/y-client-netbar-user/guardian.json
cp_file 3zy-client/y-client-netbar-user/patcher/patcher.json          3zy-client/y-client-netbar-user/patcher.json
cp_file 3zy-client/y-client-netbar-user/ui/y-client-netbar-user-ui.json             3zy-client/y-client-netbar-user/y-client-netbar-user-ui.json
cp_file 3zy-client/y-client-cashier/y-client-cashier.json            3zy-client/y-client-cashier/y-client-cashier.json
cp_file 3zy-client/y-client-cashier/ui/y-client-cashier-ui.json                3zy-client/y-client-cashier/y-client-cashier-ui.json

echo "==> 移动端扩展：微信小程序源码（3zy-wxapp/）"
cp -r "$ROOT/3zy-wxapp" "$DIST/3zy-wxapp"

# ---------- 桌面界面：程序文件（进各端子目录）+ 分端安装包（dist/installers/） ----------
# 桌面程序按系统：Windows 便携 exe / Linux 原生可执行文件 / macOS zip（解压得 .app）；
# 安装包按界面程序名命名：y-client-netbar-user-ui（顾客客户端）、y-client-cashier-ui（收银台）、portal-ui（服务端看板）。
ui_name() { # $1 productName → 放在各端的程序文件名
  case "$TARGET_OS" in
    windows) echo "$1.exe" ;;
    linux)   echo "$1" ;;
    darwin)  echo "$1.zip" ;;
  esac
}
UI_CLIENT="$(ui_name y-client-netbar-user-ui)"
UI_DASH="$(ui_name portal-ui)"
UI_CASH="$(ui_name y-client-cashier-ui)"

check_wails_ui_version() { # $1 UI 目录  $2 期望版本（来自 VERSION）
  local v
  v="$(sed -n 's/^  version:[[:space:]]*//p' "$ROOT/$1/wails.yaml" | head -1 | tr -d "'\"[:space:]")"
  if [ "$v" != "$2" ]; then
    echo "错误：$1/wails.yaml 版本（${v}）与 VERSION（$2）不一致；先执行 bash scripts/version.sh set <工程> $2" >&2
    exit 1
  fi
}
verify_signed() { # $1 安装包/便携版 exe 路径；打印 OK 或 BAD:<状态>
  local f; f="$(cygpath -w "$1" 2>/dev/null || echo "$1")"
  powershell -NoProfile -Command "\$s = Get-AuthenticodeSignature -LiteralPath '$f'; if (\$s.SignerCertificate -and \$s.Status -ne 'NotSigned' -and \$s.Status -ne 'HashMismatch') { 'OK' } else { 'BAD:' + \$s.Status }" 2>/dev/null | tr -d '\r'
}
sign_wails_binary() { # $1 executable or installer path
  local input signtool
  input="$(cygpath -w "$1" 2>/dev/null || echo "$1")"
  signtool="$(powershell -NoProfile -Command '
$ErrorActionPreference = "Stop"
$root = Join-Path ${env:ProgramFiles(x86)} "Windows Kits\10\bin"
$tool = Get-ChildItem -LiteralPath $root -Directory |
  Where-Object { $_.Name -match "^\d+(\.\d+)*$" } |
  Sort-Object { [version]$_.Name } -Descending |
  ForEach-Object { Join-Path $_.FullName "x64\signtool.exe" } |
  Where-Object { Test-Path -LiteralPath $_ } |
  Select-Object -First 1
if (-not $tool) { throw "Windows SDK signtool.exe not found under $root" }
$tool
')" || {
    echo "找不到 Windows SDK SignTool；请安装 Windows SDK 后重试" >&2
    return 1
  }
  MSYS2_ARG_CONV_EXCL='*' "$signtool" sign /f "$CERT_PATH" /p "$CERT_PASS" /fd SHA256 "$input"
}
build_wails_ui() { # $1 UI 目录  $2 installers 子目录  $3 产品名  $4 安装包基础名  $5 版本  $6 dist 端子目录  $7 JSON 配置
  local dir="$1" sub="$2" product="$3" base="$4" ver="$5" bigdir="$6" config="$ROOT/$7"
  local ui="$ROOT/$dir"
  local out="$DIST/installers/$sub"
  local log="$out/.build.log"
  local formats
  local config_path="$config"
  if [ "$TARGET_OS" = "windows" ]; then
    config_path="$(cygpath -w "$config" 2>/dev/null || echo "$config")"
  fi
  mkdir -p "$out" "$DIST/$bigdir"
  case "$TARGET_OS" in
    windows) formats="nsis" ;;
    linux)   formats="deb" ;;
    darwin)  formats="dmg" ;;
  esac
  command -v wails3 >/dev/null 2>&1 || {
    echo "缺少 Wails CLI：go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0" >&2
    exit 1
  }
  echo "  打包 ${sub}（Wails ${TARGET_OS}/${ARCH}，格式 ${formats}）"
  if ! (cd "$ui" && WAILS_EXP_USE_WAKE=1 wails3 build --targets "$TARGET_OS/$ARCH" > "$log" 2>&1); then
    echo "  Wails 程序构建失败，日志末尾：" >&2
    tail -25 "$log" >&2
    exit 1
  fi
  if [ "$TARGET_OS" = "windows" ]; then
    rm -rf "$ui/.wails/build/default/$TARGET_OS-$ARCH/package/nsis"
  fi
  if ! (cd "$ui" && NETBAR_UI_CONFIG="$config_path" WAILS_EXP_USE_WAKE=1 wails3 build --force --targets "$TARGET_OS/$ARCH" --formats "$formats" > "$log" 2>&1); then
    echo "  Wails 打包失败，日志末尾：" >&2
    tail -25 "$log" >&2
    exit 1
  fi
  case "$TARGET_OS" in
    windows)
      local portable="$ui/bin/$product.exe"
      local installer="$ui/bin/$product-installer.exe"
      [ -s "$portable" ] || { echo "缺少 Wails 便携版 exe: $portable" >&2; exit 1; }
      [ -s "$installer" ] || { echo "缺少 Wails NSIS 安装包: $installer" >&2; exit 1; }
      sign_wails_binary "$portable"
      sign_wails_binary "$installer"
      cp -f "$portable" "$DIST/$bigdir/$product.exe"
      mv -f "$installer" "$out/$base-$ver-$TARGET_OS-$ARCH-setup.exe"
      local app_sig installer_sig
      app_sig="$(verify_signed "$DIST/$bigdir/$product.exe")"
      installer_sig="$(verify_signed "$out/$base-$ver-$TARGET_OS-$ARCH-setup.exe")"
      [ "$app_sig" = "OK" ] || { echo "Wails 便携版签名校验失败 ($app_sig)" >&2; exit 1; }
      [ "$installer_sig" = "OK" ] || { echo "Wails 安装包签名校验失败 ($installer_sig)" >&2; exit 1; }
      ;;
    linux)
      local executable deb
      executable="$ui/bin/$product"
      [ -s "$executable" ] || { echo "缺少 Wails Linux 可执行文件: $executable" >&2; exit 1; }
      shopt -s nullglob
      local debs=("$ui/bin"/*.deb)
      shopt -u nullglob
      [ ${#debs[@]} -gt 0 ] || { echo "缺少 Wails deb 安装包: $ui/bin/*.deb" >&2; exit 1; }
      deb="${debs[0]}"
      cp -f "$executable" "$DIST/$bigdir/$product"
      mv -f "$deb" "$out/$base-$ver-$TARGET_OS-$ARCH.deb"
      ;;
    darwin)
      local app="$ui/bin/$product.app"
      local dmg="$ui/bin/$product.dmg"
      [ -d "$app" ] || { echo "缺少 Wails macOS 应用: $app" >&2; exit 1; }
      [ -s "$dmg" ] || { echo "缺少 Wails dmg 安装包: $dmg" >&2; exit 1; }
      cp -f "$config" "$app/Contents/$(basename "$config")"
      ditto -c -k --sequesterRsrc --keepParent "$app" "$DIST/$bigdir/$product.zip"
      mv -f "$dmg" "$out/$base-$ver-$TARGET_OS-$ARCH.dmg"
      ;;
  esac
  rm -f "$log"
}

if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  for spec in "3zy-client/y-client-netbar-user/ui|$CLIENT_VERSION" "3zy-server/portal-ui|$SERVER_VERSION" "3zy-client/y-client-cashier/ui|$CASHIER_VERSION"; do
    check_wails_ui_version "${spec%%|*}" "${spec##*|}"
  done
  if [ "$TARGET_OS" = "windows" ]; then
    CERT_FILE="${NETBAR_CERT_FILE:-$ROOT/certs/netbar-codesign.pfx}"
    CERT_PASS="${NETBAR_CERT_PASSWORD:-netbar-dev}"
    CERT_PATH="$(cygpath -w "$CERT_FILE" 2>/dev/null || echo "$CERT_FILE")"
    echo "提示：签名不包含可信时间戳，Windows 将按本机时间校验证书有效期。"
    if [ ! -f "$CERT_FILE" ]; then
      echo "==> 未找到签名证书，生成开发用自签名证书（scripts/sign-cert.ps1）"
      NETBAR_CERT_PASSWORD="$CERT_PASS" powershell -NoProfile -ExecutionPolicy Bypass -File "$ROOT/scripts/sign-cert.ps1"
    fi
    echo "==> Windows Wails 界面打包（代码签名，证书 $(basename "$CERT_FILE")）"
  elif [ "$TARGET_OS" = "linux" ]; then
    echo "==> 桌面界面原生可执行文件 + deb（不捆绑 GTK/WebKitGTK 环境）"
  else
    echo "==> 桌面界面 dmg + zip"
  fi
  build_wails_ui 3zy-client/y-client-netbar-user/ui y-client-netbar-user-ui y-client-netbar-user-ui y-client-netbar-user-ui "$CLIENT_VERSION" 3zy-client/y-client-netbar-user 3zy-client/y-client-netbar-user/ui/y-client-netbar-user-ui.json
  build_wails_ui 3zy-client/y-client-cashier/ui y-client-cashier-ui y-client-cashier-ui y-client-cashier-ui "$CASHIER_VERSION" 3zy-client/y-client-cashier 3zy-client/y-client-cashier/ui/y-client-cashier-ui.json
  build_wails_ui 3zy-server/portal-ui portal-ui portal-ui portal-ui "$SERVER_VERSION" 3zy-server/portal-ui 3zy-server/portal-ui/portal-ui.json
else
  echo "==> 跳过桌面界面打包（SKIP_INSTALLERS=1：不生成便携产物与安装包）"
fi

echo "==> 生成更新包 zip（dist/packages/，可上传到 IDC 特殊资源 → 更新包；target = idc / client / server）"
mkdir -p "$DIST/packages"
zip_dir() { # $1 源目录  $2 输出 zip
  "$PYTHON" - "$1" "$2" <<'PY'
import os, sys, zipfile
src, out = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
    for root, dirs, files in os.walk(src):
        dirs.sort()
        for name in sorted(files):
            full = os.path.join(root, name)
            z.write(full, os.path.relpath(full, src).replace(os.sep, "/"))
PY
}
# 按组件大目录各打一个 zip（整目录：程序 + 配置 + 便携界面产物），target 与组件名一致。
zip_dir "$DIST/3zy-IDC"    "$DIST/packages/3zy-IDC-$IDC_VERSION.zip"
zip_dir "$DIST/3zy-client" "$DIST/packages/3zy-client-$CLIENT_VERSION.zip"
zip_dir "$DIST/3zy-server" "$DIST/packages/3zy-server-$SERVER_VERSION.zip"

echo "==> 生成规范化发布文件（dist/ 根目录；4 个组件包 + 分端安装包）"
tar_gz_dir() { # $1 源目录  $2 输出 tar.gz
  "$PYTHON" - "$1" "$2" <<'PY'
import os, sys, tarfile
src, out = sys.argv[1], sys.argv[2]
with tarfile.open(out, "w:gz") as archive:
    for root, dirs, files in os.walk(src):
        dirs.sort()
        for name in sorted(files):
            full = os.path.join(root, name)
            archive.add(full, os.path.relpath(full, src).replace(os.sep, "/"), recursive=False)
PY
}
zip_files() { # $1 源目录  $2 输出 zip  $3... 相对文件名
  "$PYTHON" - "$1" "$2" "${@:3}" <<'PY'
import os, sys, zipfile
src, out, names = sys.argv[1], sys.argv[2], sys.argv[3:]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as archive:
    for name in names:
        archive.write(os.path.join(src, name), name)
PY
}
tar_gz_files() { # $1 源目录  $2 输出 tar.gz  $3... 相对文件名
  "$PYTHON" - "$1" "$2" "${@:3}" <<'PY'
import os, sys, tarfile
src, out, names = sys.argv[1], sys.argv[2], sys.argv[3:]
with tarfile.open(out, "w:gz") as archive:
    for name in names:
        archive.add(os.path.join(src, name), name, recursive=False)
PY
}

# 组件归档：3zy-IDC / 3zy-client / 3zy-server（Linux 用 tar.gz，其余用 zip）。
for spec in \
  "3zy-IDC|$IDC_VERSION" \
  "3zy-client|$CLIENT_VERSION" \
  "3zy-server|$SERVER_VERSION"; do
  srcdir="${spec%%|*}"
  rest="${spec#*|}"
  version="${rest#*|}"
  if [ "$TARGET_OS" = "linux" ]; then
    tar_gz_dir "$DIST/$srcdir" "$DIST/$srcdir-$version-$TARGET_OS-$ARCH.tar.gz"
  else
    cp -f "$DIST/packages/$srcdir-$version.zip" \
      "$DIST/$srcdir-$version-$TARGET_OS-$ARCH.zip"
  fi
done
# 移动端扩展（3zy-wxapp 小程序源码）：平台无关，仅 zip。
zip_dir "$DIST/3zy-wxapp" "$DIST/3zy-wxapp-$WXAPP_VERSION.zip"

if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  for spec in \
    "y-client-netbar-user-ui|$CLIENT_VERSION" \
    "y-client-cashier-ui|$CASHIER_VERSION" \
    "portal-ui|$SERVER_VERSION"; do
    base="${spec%%|*}"
    version="${spec#*|}"
    installer_dir="$DIST/installers/$base"
    case "$TARGET_OS" in
      windows) name="$base-$version-$TARGET_OS-$ARCH-setup.exe" ;;
      linux)   name="$base-$version-$TARGET_OS-$ARCH.deb" ;;
      darwin)  name="$base-$version-$TARGET_OS-$ARCH.dmg" ;;
    esac
    cp -f "$installer_dir/$name" "$DIST/$name"
  done
fi

"$PYTHON" - "$DIST" <<'PY'
import hashlib, os, sys
root = sys.argv[1]
names = sorted(
    name for name in os.listdir(root)
    if name.startswith(("3zy-", "y-client-", "portal-ui-")) and os.path.isfile(os.path.join(root, name))
)
if not names:
    raise SystemExit("没有生成规范化发布文件")
with open(os.path.join(root, "SHA256SUMS.txt"), "w", encoding="ascii", newline="\n") as sums:
    for name in names:
        digest = hashlib.sha256()
        with open(os.path.join(root, name), "rb") as artifact:
            for block in iter(lambda: artifact.read(1024 * 1024), b""):
                digest.update(block)
        sums.write("{}  {}\n".format(digest.hexdigest(), name))
PY

echo "==> 写入 dist/README.md"
case "$TARGET_OS" in
  windows)
    INSTALLER_DESC='`installers/` 下的分端 NSIS 安装包（已代码签名）：`y-client-netbar-user-ui`（顾客客户端）/ `y-client-cashier-ui`（收银台）/ `portal-ui`（服务端看板）'
    UI_NOTE='便携版是单个 exe；分端 NSIS 安装包装到别处后读安装目录的 JSON。'
    RUN_UI_CLIENT='./y-client-netbar-user-ui.exe  # 顾客客户端界面（便携版，配置 y-client-netbar-user-ui.json）'
    RUN_UI_DASH='./portal-ui.exe      # 服务端看板（便携版，配置 portal-ui.json）'
    RUN_UI_CASH='./y-client-cashier-ui.exe  # 收银台界面（便携版，配置 y-client-cashier-ui.json）'
    ;;
  linux)
    INSTALLER_DESC='`installers/` 下的分端 deb 安装包：`y-client-netbar-user-ui`（顾客客户端）/ `y-client-cashier-ui`（收银台）/ `portal-ui`（服务端看板）'
    UI_NOTE='Linux 界面只附带原生可执行文件和 JSON 配置，不捆绑 GTK/WebKitGTK 运行环境。目标机需安装兼容的 GTK4/WebKitGTK 系统运行库（Ubuntu/Debian 包名：`libgtk-4-1`、`libwebkitgtk-6.0-4`、`libjavascriptcoregtk-6.0-1`、`libsoup-3.0-0`）；deb 可用 `sudo apt install ./<安装包>.deb` 安装。'
    RUN_UI_CLIENT='./y-client-netbar-user-ui  # 顾客客户端界面（读取同目录 y-client-netbar-user-ui.json）'
    RUN_UI_DASH='./portal-ui  # 服务端看板（读取同目录 portal-ui.json）'
    RUN_UI_CASH='./y-client-cashier-ui  # 收银台界面（读取同目录 y-client-cashier-ui.json）'
    ;;
  darwin)
    INSTALLER_DESC='`installers/` 下的分端 dmg：`y-client-netbar-user-ui`（顾客客户端）/ `y-client-cashier-ui`（收银台）/ `portal-ui`（服务端看板）'
    UI_NOTE='便携产物是 zip（解压得 .app，双击运行）；配置文件随包放在 y-client-netbar-user-ui.app/Contents/ 等同目录。'
    RUN_UI_CLIENT='unzip -o y-client-netbar-user-ui.zip  # 解压出 y-client-netbar-user-ui.app，双击运行（配置在 .app/Contents/y-client-netbar-user-ui.json）'
    RUN_UI_DASH='unzip -o portal-ui.zip  # 解压出 portal-ui.app（配置在 .app/Contents/portal-ui.json）'
    RUN_UI_CASH='unzip -o y-client-cashier-ui.zip  # 解压出 y-client-cashier-ui.app（配置在 .app/Contents/y-client-cashier-ui.json）'
    ;;
esac
cat > "$DIST/README.md" <<EOF
# netbar dist（发布产物）

由 \`bash scripts/package.sh\` 生成（不入库；本次目标 ${TARGET_OS}/${ARCH}）。打包说明见 \`docs/PACKAGING.md\`，Release 附件契约见 \`docs/RELEASE_PACKAGING.md\`，运行与端口说明见 \`docs/RUNNING.md\`。
顶层只保留 4 个大目录（与源码工程一一对应），每个端子目录只包含程序文件与同目录 JSON 配置；Linux Wails 界面不捆绑 GTK/WebKitGTK 等系统运行环境。
Go 程序编译时内嵌 \`VERSION\`（\`/health\` 的 \`version\` 与界面「关于」）；Windows 下 exe 右键 → 属性 → 详细信息可见版本号。
版本号来源是各工程源码里的 \`VERSION\` 与 Wails 界面的 \`wails.yaml\`（\`bash scripts/version.sh\` 查看/修改）。

| 目录 | 端 | 内容 | 版本 |
|---|---|---|---|
| \`3zy-IDC/\` | IDC 中心机房 | \`3zy-IDC$BIN_EXT\`（内嵌管理后台前端）、\`3zy-IDC.json\` | $IDC_VERSION |
| \`3zy-client/y-client-netbar-user/\` | 顾客客户端 | \`guardian$BIN_EXT\` + \`guardian.json\`、\`patcher$BIN_EXT\` + \`patcher.json\`、\`${UI_CLIENT}\`（界面程序）+ \`y-client-netbar-user-ui.json\` | guardian $CLIENT_VERSION / patcher $PATCH_VERSION |
| \`3zy-client/y-client-cashier/\` | 收银端 | \`y-client-cashier$BIN_EXT\`（内嵌收银台网页）+ \`y-client-cashier.json\`、\`${UI_CASH}\`（收银台程序）+ \`y-client-cashier-ui.json\` | $CASHIER_VERSION |
| \`3zy-server/portal/\` | 门店服务端 | \`portal$BIN_EXT\` + \`portal.json\`、\`y-server-cashier$BIN_EXT\` + \`y-server-cashier.json\`、\`y-server-clientmgr$BIN_EXT\` + \`y-server-clientmgr.json\`、\`y-server-plugin$BIN_EXT\` + \`y-server-plugin.json\` | portal $SERVER_VERSION / y-server-cashier $CASHIERD_VERSION / y-server-clientmgr $CLIENTMGR_VERSION / y-server-plugin $PLUGIN_VERSION |
| \`3zy-server/portal-ui/\` | 服务端看板 | \`${UI_DASH}\`（看板程序）+ \`portal-ui.json\` | $SERVER_VERSION |
| \`3zy-server/y-server-resource-layer3/\` | 游戏同步服务器 | \`y-server-resource-layer3$BIN_EXT\`、\`y-server-resource-layer3.json\` | $LAYER3_VERSION |
| \`3zy-server/y-server-diskless/\` | 无盘服务器 | \`y-server-diskless$BIN_EXT\`、\`y-server-diskless.json\` | $DISKLESS_VERSION |
| \`3zy-wxapp/\` | 移动端扩展 | 微信小程序源码（导入微信开发者工具） | $WXAPP_VERSION |
| \`installers/\` | 分端安装包 | $INSTALLER_DESC | $CLIENT_VERSION / $SERVER_VERSION / $CASHIER_VERSION |
| \`packages/\` | 更新包 zip | \`3zy-{IDC,client,server}-<版本>.zip\`（按组件打包程序文件与配置，不含 GTK/WebKitGTK 等系统运行环境） | 各组件版本 |
| 根目录发布文件 | 规范化 Release 附件 | 组件包 \`3zy-{IDC,client,server}-<版本>-$TARGET_OS-$ARCH.<扩展名>\`、\`3zy-wxapp-<版本>.zip\`、分端安装包 \`{y-client-netbar-user-ui,y-client-cashier-ui,portal-ui}-<版本>-$TARGET_OS-$ARCH.*\` | 各端版本 |
| \`SHA256SUMS.txt\` | 校验和清单 | 根目录规范化发布文件的 SHA-256（不含本清单） | — |

## 快速启动

所有程序只认 JSON 配置文件：输出程序名与工程目录名一致，默认读取程序同目录对应的 \`.json\`（程序名与配置文件同名，仅后缀不同；如 \`3zy-IDC\` 读 \`3zy-IDC.json\`、\`portal\` 读 \`portal.json\`、\`y-client-netbar-user-ui\` 读 \`y-client-netbar-user-ui.json\`），也可用 \`-config <文件>\` / \`--config=<文件>\` 指定。
默认 SQLite、首次启动自动建库；数据、缓存、日志在各自运行目录下生成。按需分别在不同机器上运行：

\`\`\`bash
# IDC（管理后台 http://127.0.0.1:19000/ 由 3zy-IDC 内嵌提供，默认账号 admin / admin123）
cd 3zy-IDC && ./3zy-IDC$BIN_EXT

# 门店服务端（y-server-cashier :9101、y-server-clientmgr :9103、portal :19001）
cd 3zy-server/portal && ./y-server-cashier$BIN_EXT & ./y-server-clientmgr$BIN_EXT & ./portal$BIN_EXT &
$RUN_UI_DASH

# 游戏同步服务器 / 无盘服务器
cd 3zy-server/y-server-resource-layer3 && ./y-server-resource-layer3$BIN_EXT
cd 3zy-server/y-server-diskless        && ./y-server-diskless$BIN_EXT

# 顾客机（guardian :19100、patcher :19210）
cd 3zy-client/y-client-netbar-user && ./guardian$BIN_EXT & ./patcher$BIN_EXT &
$RUN_UI_CLIENT

# 收银机（y-client-cashier :19300，收银台网页内嵌在程序里）
cd 3zy-client/y-client-cashier && ./y-client-cashier$BIN_EXT &
$RUN_UI_CASH
\`\`\`

$UI_NOTE
接口地址、端口、密钥等都在各自的 \`.json\` 配置里改，例如 \`3zy-server/portal/portal.json\` 的 \`idc\`、\`server-id\`、\`server-secret\`，\`3zy-server/y-server-resource-layer3/y-server-resource-layer3.json\` 的 \`idc\`、\`server-id\`、\`secret\`。
界面程序读自身同目录的 JSON（macOS 便携版读 \`.app/Contents/\`）；Linux 目标机需自行提供 GTK4/WebKitGTK 系统运行库；\`guardian\` 的看门狗默认守护同目录的界面与 \`patcher\`（界面单独装到别处时，把 \`guardian.json\` 的 \`watch-ui\` / \`watch-ui-dir\` 指到界面程序及其目录）。
各程序 \`/health\` 的 \`version\` 字段与界面「关于」展示内嵌的 \`VERSION\`。

## 更新包（packages/）

上传到 IDC 后台「特殊资源 → 更新包」：\`target\` 选 \`idc\` / \`client\` / \`server\` 之一，版本号与文件名一致，文件选对应 zip；
「同步到服务端」后 portal 自动安装并回报已安装版本（见 \`docs/SPECIAL-RESOURCES.md\`）。3zy-wxapp 走微信平台发布，不作为 IDC 更新目标。
EOF

echo "==> 自检"
check_file_version() { # $1 exe（相对 dist）  $2 期望版本
  local f got
  f="$(cygpath -w "$DIST/$1" 2>/dev/null || echo "$DIST/$1")"
  got="$(powershell -NoProfile -Command "[Console]::OutputEncoding=[Text.Encoding]::UTF8; (Get-Item -LiteralPath '$f').VersionInfo.FileVersion" 2>/dev/null | tr -d '\r')"
  [ "$got" = "$2" ] || { echo "版本资源不符: dist/$1 FileVersion='$got'，期望 $2" >&2; exit 1; }
}
check_zip_has() { # $1 zip  $2 内部路径
  "$PYTHON" - "$1" "$2" <<'PY' || { echo "zip 缺少 $2: $1" >&2; exit 1; }
import sys, zipfile
sys.exit(0 if sys.argv[2] in zipfile.ZipFile(sys.argv[1]).namelist() else 1)
PY
}
check_release_archive_has() { # $1 zip/tar.gz  $2 内部路径
  "$PYTHON" - "$1" "$2" <<'PY' || { echo "发布归档缺少 $2: $1" >&2; exit 1; }
import sys, tarfile, zipfile
path, expected = sys.argv[1:]
if path.endswith(".tar.gz"):
    with tarfile.open(path, "r:gz") as archive:
        names = archive.getnames()
else:
    with zipfile.ZipFile(path) as archive:
        names = archive.namelist()
sys.exit(0 if expected in names else 1)
PY
}
for f in "3zy-IDC/3zy-IDC$BIN_EXT" 3zy-IDC/3zy-IDC.json \
         "3zy-server/portal/portal$BIN_EXT" 3zy-server/portal/portal.json \
         "3zy-server/portal/y-server-cashier$BIN_EXT" 3zy-server/portal/y-server-cashier.json \
         "3zy-server/portal/y-server-clientmgr$BIN_EXT" 3zy-server/portal/y-server-clientmgr.json \
         "3zy-server/portal/y-server-plugin$BIN_EXT" 3zy-server/portal/y-server-plugin.json \
         3zy-server/portal-ui/portal-ui.json \
         "3zy-server/y-server-resource-layer3/y-server-resource-layer3$BIN_EXT" 3zy-server/y-server-resource-layer3/y-server-resource-layer3.json \
         "3zy-server/y-server-diskless/y-server-diskless$BIN_EXT" 3zy-server/y-server-diskless/y-server-diskless.json \
         "3zy-client/y-client-netbar-user/guardian$BIN_EXT" 3zy-client/y-client-netbar-user/guardian.json \
         "3zy-client/y-client-netbar-user/patcher$BIN_EXT" 3zy-client/y-client-netbar-user/patcher.json \
         3zy-client/y-client-netbar-user/y-client-netbar-user-ui.json \
         "3zy-client/y-client-cashier/y-client-cashier$BIN_EXT" 3zy-client/y-client-cashier/y-client-cashier.json \
         3zy-client/y-client-cashier/y-client-cashier-ui.json \
         3zy-wxapp/app.json 3zy-wxapp/project.config.json \
         "packages/3zy-IDC-$IDC_VERSION.zip" "packages/3zy-client-$CLIENT_VERSION.zip" \
         "packages/3zy-server-$SERVER_VERSION.zip" README.md; do
  [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
done
release_files=()
for pat in "3zy-*" "y-client-*" "portal-ui-*"; do
  for f in "$DIST"/$pat; do [ -f "$f" ] && release_files+=("$f"); done
done
[ ${#release_files[@]} -gt 0 ] || { echo "缺少规范化发布文件: dist/{3zy-*,y-client-*,portal-ui-*}" >&2; exit 1; }
expected_release_count=4   # idc / client / server 组件包 + wxapp 源码包
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then expected_release_count=7; fi   # 另加 3 个界面程序分端安装包
[ ${#release_files[@]} -eq "$expected_release_count" ] || {
  echo "规范化发布文件数量错误: ${#release_files[@]}（期望 $expected_release_count）" >&2
  exit 1
}
[ -s "$DIST/SHA256SUMS.txt" ] || { echo "缺少发布校验和: dist/SHA256SUMS.txt" >&2; exit 1; }
"$PYTHON" - "$DIST" "$expected_release_count" <<'PY'
import hashlib, os, sys
root = sys.argv[1]
expected_count = int(sys.argv[2])
with open(os.path.join(root, "SHA256SUMS.txt"), encoding="ascii") as sums:
    entries = [line.rstrip("\n").split("  ", 1) for line in sums if line.strip()]
if len(entries) != expected_count:
    raise SystemExit("SHA256SUMS.txt 项数错误: {}（期望 {}）".format(len(entries), expected_count))
for expected, name in entries:
    path = os.path.join(root, name)
    if os.path.basename(name) != name or not os.path.isfile(path):
        raise SystemExit("校验和清单中的文件不存在或路径无效: " + name)
    digest = hashlib.sha256()
    with open(path, "rb") as artifact:
        for block in iter(lambda: artifact.read(1024 * 1024), b""):
            digest.update(block)
    if digest.hexdigest() != expected:
        raise SystemExit("校验和不匹配: " + name)
PY
for spec in \
  "3zy-IDC|$IDC_VERSION|3zy-IDC$BIN_EXT" \
  "3zy-client|$CLIENT_VERSION|y-client-netbar-user/guardian$BIN_EXT" \
  "3zy-server|$SERVER_VERSION|portal/portal$BIN_EXT"; do
  srcdir="${spec%%|*}"
  rest="${spec#*|}"
  version="${rest%%|*}"
  binary="${rest#*|}"
  if [ "$TARGET_OS" = "linux" ]; then
    archive="$DIST/$srcdir-$version-$TARGET_OS-$ARCH.tar.gz"
  else
    archive="$DIST/$srcdir-$version-$TARGET_OS-$ARCH.zip"
  fi
  [ -s "$archive" ] || { echo "缺少规范化组件包: $archive" >&2; exit 1; }
  check_release_archive_has "$archive" "$binary"
done
[ -s "$DIST/3zy-wxapp-$WXAPP_VERSION.zip" ] || { echo "缺少 wxapp 源码包: dist/3zy-wxapp-$WXAPP_VERSION.zip"; exit 1; }
check_zip_has "$DIST/3zy-wxapp-$WXAPP_VERSION.zip" app.json
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  case "$TARGET_OS" in
    windows)
      for f in 3zy-client/y-client-netbar-user/y-client-netbar-user-ui.exe 3zy-server/portal-ui/portal-ui.exe 3zy-client/y-client-cashier/y-client-cashier-ui.exe \
               "installers/y-client-netbar-user-ui/y-client-netbar-user-ui-$CLIENT_VERSION-windows-$ARCH-setup.exe" \
               "installers/y-client-cashier-ui/y-client-cashier-ui-$CASHIER_VERSION-windows-$ARCH-setup.exe" \
               "installers/portal-ui/portal-ui-$SERVER_VERSION-windows-$ARCH-setup.exe" \
               "y-client-netbar-user-ui-$CLIENT_VERSION-windows-$ARCH-setup.exe" \
               "y-client-cashier-ui-$CASHIER_VERSION-windows-$ARCH-setup.exe" \
               "portal-ui-$SERVER_VERSION-windows-$ARCH-setup.exe"; do
        [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
      done
      check_zip_has "$DIST/packages/3zy-client-$CLIENT_VERSION.zip" y-client-netbar-user/y-client-netbar-user-ui.exe
      check_zip_has "$DIST/packages/3zy-client-$CLIENT_VERSION.zip" y-client-cashier/y-client-cashier-ui.exe
      check_zip_has "$DIST/packages/3zy-server-$SERVER_VERSION.zip" portal-ui/portal-ui.exe
      ;;
    linux)
      for f in 3zy-client/y-client-netbar-user/y-client-netbar-user-ui 3zy-server/portal-ui/portal-ui 3zy-client/y-client-cashier/y-client-cashier-ui; do
        [ -s "$DIST/$f" ] && [ -x "$DIST/$f" ] || { echo "缺少可执行的 Linux 界面程序: dist/$f" >&2; exit 1; }
      done
      shopt -s nullglob
      for sub in y-client-netbar-user-ui y-client-cashier-ui portal-ui; do
        debs=("$DIST/installers/$sub"/*.deb)
        [ ${#debs[@]} -gt 0 ] || { echo "缺少 deb 安装包: dist/installers/$sub/*.deb" >&2; exit 1; }
      done
      shopt -u nullglob
      for base_ver in "y-client-netbar-user-ui $CLIENT_VERSION" "y-client-cashier-ui $CASHIER_VERSION" "portal-ui $SERVER_VERSION"; do
        base="${base_ver%% *}"; ver="${base_ver#* }"
        [ -s "$DIST/$base-$ver-linux-$ARCH.deb" ] || {
          echo "缺少规范化 deb 安装包: dist/$base-$ver-linux-$ARCH.deb" >&2
          exit 1
        }
      done
      check_zip_has "$DIST/packages/3zy-client-$CLIENT_VERSION.zip" y-client-netbar-user/y-client-netbar-user-ui
      check_zip_has "$DIST/packages/3zy-client-$CLIENT_VERSION.zip" y-client-cashier/y-client-cashier-ui
      check_zip_has "$DIST/packages/3zy-server-$SERVER_VERSION.zip" portal-ui/portal-ui
      check_release_archive_has "$DIST/3zy-client-$CLIENT_VERSION-linux-$ARCH.tar.gz" y-client-netbar-user/y-client-netbar-user-ui
      check_release_archive_has "$DIST/3zy-client-$CLIENT_VERSION-linux-$ARCH.tar.gz" y-client-cashier/y-client-cashier-ui
      check_release_archive_has "$DIST/3zy-server-$SERVER_VERSION-linux-$ARCH.tar.gz" portal-ui/portal-ui
      ;;
    darwin)
      for f in 3zy-client/y-client-netbar-user/y-client-netbar-user-ui.zip 3zy-server/portal-ui/portal-ui.zip 3zy-client/y-client-cashier/y-client-cashier-ui.zip; do
        [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
      done
      check_zip_has "$DIST/3zy-client/y-client-netbar-user/y-client-netbar-user-ui.zip" "y-client-netbar-user-ui.app/Contents/Info.plist"
      check_zip_has "$DIST/3zy-server/portal-ui/portal-ui.zip" "portal-ui.app/Contents/Info.plist"
      check_zip_has "$DIST/3zy-client/y-client-cashier/y-client-cashier-ui.zip" "y-client-cashier-ui.app/Contents/Info.plist"
      shopt -s nullglob
      for sub in y-client-netbar-user-ui y-client-cashier-ui portal-ui; do
        dmgs=("$DIST/installers/$sub"/*.dmg)
        [ ${#dmgs[@]} -gt 0 ] || { echo "缺少 dmg 安装包: dist/installers/$sub/*.dmg" >&2; exit 1; }
      done
      shopt -u nullglob
      for base_ver in "y-client-netbar-user-ui $CLIENT_VERSION" "y-client-cashier-ui $CASHIER_VERSION" "portal-ui $SERVER_VERSION"; do
        base="${base_ver%% *}"; ver="${base_ver#* }"
        [ -s "$DIST/$base-$ver-darwin-$ARCH.dmg" ] || {
          echo "缺少规范化 dmg 安装包: dist/$base-$ver-darwin-$ARCH.dmg" >&2
          exit 1
        }
      done
      check_zip_has "$DIST/packages/3zy-client-$CLIENT_VERSION.zip" y-client-netbar-user/y-client-netbar-user-ui.zip
      check_zip_has "$DIST/packages/3zy-server-$SERVER_VERSION.zip" portal-ui/portal-ui.zip
      ;;
  esac
fi
if [ "$TARGET_OS" = "windows" ] && [ "$HOST_OS" = "windows" ]; then
  echo "    校验 exe 版本资源（右键属性 → 详细信息）"
  check_file_version "3zy-IDC/3zy-IDC$BIN_EXT"                                        "$IDC_VERSION"
  check_file_version "3zy-server/portal/portal$BIN_EXT"                              "$SERVER_VERSION"
  check_file_version "3zy-server/portal/y-server-cashier$BIN_EXT"                         "$CASHIERD_VERSION"
  check_file_version "3zy-server/portal/y-server-clientmgr$BIN_EXT"                   "$CLIENTMGR_VERSION"
  check_file_version "3zy-server/portal/y-server-plugin$BIN_EXT"                      "$PLUGIN_VERSION"
  check_file_version "3zy-server/y-server-resource-layer3/y-server-resource-layer3$BIN_EXT"  "$LAYER3_VERSION"
  check_file_version "3zy-server/y-server-diskless/y-server-diskless$BIN_EXT"         "$DISKLESS_VERSION"
  check_file_version "3zy-client/y-client-netbar-user/guardian$BIN_EXT"               "$CLIENT_VERSION"
  check_file_version "3zy-client/y-client-netbar-user/patcher$BIN_EXT"                "$PATCH_VERSION"
  check_file_version "3zy-client/y-client-cashier/y-client-cashier$BIN_EXT"           "$CASHIER_VERSION"
elif [ "$TARGET_OS" = "windows" ]; then
  echo "    跳过 exe 版本资源检查（交叉编译主机 $HOST_OS 无法读取 Windows 文件属性）"
fi

echo
echo "==> 完成，产物在 ${DIST}："
ls -1 "$DIST"
