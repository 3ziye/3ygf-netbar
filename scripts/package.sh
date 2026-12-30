#!/usr/bin/env bash
# 打包各端发布产物到仓库根目录 dist/（不入库）。结构与说明见 docs/PACKAGING.md，Release 附件契约见 docs/RELEASE_PACKAGING.md。
#
# 用法：bash scripts/package.sh
#   TARGET_OS=windows|linux|darwin  目标系统（默认按本机 uname 自动识别；windows 产物带 .exe 与版本资源）
#   GOARCH=amd64|arm64|386          目标架构（默认本机架构；桌面界面仅支持 amd64 / arm64）
#   DIST_DIR=<目录>                 输出目录（默认仓库根 dist/；交叉验证时可指到别处，避免覆盖 dist）
#   SKIP_WEB=1                      跳过 IDC 管理后台构建（npm run build），直接使用现有 y-IDC/web/dist
#   SKIP_INSTALLERS=1               跳过桌面界面打包（不生成便携版/安装包；Go 跨平台/跨架构交叉编译时使用）
#   NETBAR_CERT_FILE                Windows 代码签名证书（默认 certs/netbar-codesign.pfx，不存在时自动用 scripts/sign-cert.ps1 生成开发自签名证书）
#   NETBAR_CERT_PASSWORD            证书密码（默认 netbar-dev，与开发证书一致）
#
# 产物目录与源码架构目录一一对应，每个目录内输出与目录同名的程序与 JSON 配置：
#   dist/y-IDC/                       y-IDC(.exe) + y-IDC.json
#   dist/y-client/nbclient/c-guardian/ c-guardian(.exe) + c-guardian.json
#   dist/y-client/nbclient/c-patcher/  c-patcher(.exe) + c-patcher.json
#   dist/y-client/nbclient/c-diskless/ c-diskless(.exe) + c-diskless.json
#   dist/y-client/nbclient/c-ui/       c-ui(.exe|.zip) + c-ui.json
#   dist/y-client/cashier/             cashier(.exe) + cashier.json
#   dist/y-client/cashier/ui/          cashier-ui(.exe|.zip) + cashier-ui.json
#   dist/y-server/portal-ui/           portal-ui(.exe|.zip) + portal-ui.json（门户中心 + 服务端看板）
#   dist/y-server/cashierd/            cashierd(.exe) + cashierd.json
#   dist/y-server/clientmgrd/          clientmgrd(.exe) + clientmgrd.json
#   dist/y-server/plugind/             plugind(.exe) + plugind.json
#   dist/y-server/resource-layer3d/    resource-layer3d(.exe) + resource-layer3d.json
#   dist/y-server/disklessd/           disklessd(.exe) + disklessd.json
#   dist/y-wxapp/                      微信小程序源码（导入微信开发者工具）
#   只带程序本身的文件，不携带系统运行环境：Linux 界面为原生可执行文件 + deb（不捆绑 GTK/WebKitGTK
#   运行库，目标机需自行安装系统运行库），组件更新包 zip 同样只含程序文件与配置。
#   Windows 下 Go exe 由 tools/winres 按各工程自己的 rc/ 资源目录（rc/info.json：版本、版权、
#   产品名、说明等）注入 VERSIONINFO 版本资源（右键属性 → 详细信息可见）；版本号与各模块 VERSION 一致。
#   三个 Wails 界面同样维护各自的 rc/info.json，打包前同步到 wails.yaml 供 Wails 生成版本资源。
#   dist/ 根目录另生成符合 docs/RELEASE_PACKAGING.md 的规范化附件（4 个组件包 + 分端安装包）及 SHA256SUMS.txt。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="${DIST_DIR:-$ROOT/dist}"
case "$DIST" in
  /*|[A-Za-z]:*) ;;
  *) DIST="$ROOT/$DIST" ;;
esac
GO="${GO:-go}"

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
  if [ "$TARGET_OS" != "$HOST_OS" ]; then
    echo "错误：桌面界面只能在目标系统本机打包（本机 ${HOST_OS}/${HOST_ARCH}，目标 ${TARGET_OS}/${ARCH}）；交叉打包 Go 程序请设 SKIP_INSTALLERS=1" >&2
    exit 1
  fi
  # macOS 允许 Intel/ARM 主机间交叉编译（Wake 纯 Go 后端，dmg 与架构无关），
  # 这样 arm64 托管 runner 容量不足时可改用 macos-15-intel 构建 darwin/arm64。
  if [ "$ARCH" != "$HOST_ARCH" ] && [ "$TARGET_OS" != "darwin" ]; then
    echo "错误：桌面界面只能在目标架构本机打包（本机 ${HOST_OS}/${HOST_ARCH}，目标 ${TARGET_OS}/${ARCH}）；交叉打包 Go 程序请设 SKIP_INSTALLERS=1" >&2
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
  for c in python3 python; do
    if command -v "$c" >/dev/null 2>&1 && "$c" -c 'import sys' >/dev/null 2>&1; then PYTHON="$(command -v "$c")"; break; fi
  done
fi
[ -n "$PYTHON" ] || { echo "缺少 Python 3（生成/校验 zip 需要）" >&2; exit 1; }

ver_of() { tr -d ' \r\n' < "$ROOT/$1/VERSION"; }
IDC_VERSION="$(ver_of y-IDC)"
SERVER_VERSION="$(ver_of y-server/portal-ui)"
CASHIERD_VERSION="$(ver_of y-server/cashierd)"
CLIENTMGR_VERSION="$(ver_of y-server/clientmgrd)"
PLUGIN_VERSION="$(ver_of y-server/plugind)"
LAYER3_VERSION="$(ver_of y-server/resource-layer3d)"
DISKLESS_VERSION="$(ver_of y-server/disklessd)"
CLIENT_VERSION="$(ver_of y-client/nbclient/c-guardian)"
PATCH_VERSION="$(ver_of y-client/nbclient/c-patcher)"
C_DISKLESS_VERSION="$(ver_of y-client/nbclient/c-diskless)"
CASHIER_VERSION="$(ver_of y-client/cashier)"
WXAPP_VERSION="$(ver_of y-wxapp)"

echo "==> 配置一致性校验（spec / JSON / Go 默认值 / docs/PORTS.md）"
(cd "$ROOT" && GOOS= GOARCH= CGO_ENABLED=0 $GO run ./common/go/cmd/configcheck) || exit 1

echo "==> 清理 dist（${DIST}；TARGET_OS=${TARGET_OS} GOARCH=${ARCH}，本机 ${HOST_OS}/${HOST_ARCH}）"
rm -rf "$DIST"
mkdir -p "$DIST"

echo "==> IDC 管理后台（web/dist，y-IDC 编译时内嵌）"
if [ "${SKIP_WEB:-0}" != "1" ]; then
  if [ -d "$ROOT/y-IDC/web/node_modules" ]; then
    (cd "$ROOT/y-IDC/web" && npm run build)
  else
    echo "    警告：y-IDC/web/node_modules 不存在，跳过 npm run build，使用现有 web/dist"
  fi
fi
[ -f "$ROOT/y-IDC/web/dist/index.html" ] || { echo "缺少 y-IDC/web/dist：请先在 y-IDC/web 执行 npm install && npm run build"; exit 1; }

# build <模块目录> <输出相对 dist/> <版本>
# Windows 版本资源完全取自该模块自己的 rc/ 目录（rc/info.json：版本、版权、产品名、说明等），
# tools/winres 不内置统一的产品/版权信息；rc/info.json 的版本需与模块 VERSION 一致。
rc_version() { # $1 rc/info.json
  "$PYTHON" - "$1" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(str(json.load(f).get("version", "")).strip())
PY
}
build() {
  local mod="$1" out="$2" ver="$3"
  local name="${out%/*}"
  local cmd="${name##*/}"
  local rc="$ROOT/$mod/rc"
  [ -f "$rc/info.json" ] || { echo "错误：缺少 rc 资源 $mod/rc/info.json" >&2; exit 1; }
  local rcver
  rcver="$(rc_version "$rc/info.json")"
  [ "$rcver" = "$ver" ] || {
    echo "错误：$mod/rc/info.json 版本（${rcver}）与 $mod/VERSION（${ver}）不一致；先执行 bash scripts/version.sh set <工程> $ver" >&2
    exit 1
  }
  echo "  构建 ${out}（版本 ${ver}）"
  mkdir -p "$DIST/$(dirname "$out")"
  local syso="$ROOT/$mod/cmd/$cmd/resource_windows_$ARCH.syso"
  if [ "$TARGET_OS" = "windows" ]; then
    rm -f "$syso"
    GOOS= GOARCH= CGO_ENABLED=0 $GO run ./tools/winres -o "$syso" -arch "$ARCH" -rc "$rc"
  fi
  (cd "$ROOT/$mod" && $GO build -trimpath -ldflags "-s -w" -o "$DIST/$out" "./cmd/$cmd")
  if [ "$TARGET_OS" = "windows" ]; then rm -f "$syso"; fi
}

echo "==> 构建 Go 程序（${IDC_VERSION} / ${SERVER_VERSION} / ${CASHIERD_VERSION} / ${CLIENTMGR_VERSION} / ${PLUGIN_VERSION} / ${LAYER3_VERSION} / ${DISKLESS_VERSION} / ${CLIENT_VERSION} / ${PATCH_VERSION} / ${C_DISKLESS_VERSION} / ${CASHIER_VERSION}）"
build y-IDC                          "y-IDC/y-IDC$BIN_EXT"                                          "$IDC_VERSION"
build y-server/cashierd              "y-server/cashierd/cashierd$BIN_EXT"                           "$CASHIERD_VERSION"
build y-server/clientmgrd            "y-server/clientmgrd/clientmgrd$BIN_EXT"                       "$CLIENTMGR_VERSION"
build y-server/plugind               "y-server/plugind/plugind$BIN_EXT"                             "$PLUGIN_VERSION"
build y-server/resource-layer3d      "y-server/resource-layer3d/resource-layer3d$BIN_EXT"           "$LAYER3_VERSION"
build y-server/disklessd             "y-server/disklessd/disklessd$BIN_EXT"                         "$DISKLESS_VERSION"
build y-client/nbclient/c-guardian   "y-client/nbclient/c-guardian/c-guardian$BIN_EXT"              "$CLIENT_VERSION"
build y-client/nbclient/c-patcher    "y-client/nbclient/c-patcher/c-patcher$BIN_EXT"                "$PATCH_VERSION"
build y-client/nbclient/c-diskless   "y-client/nbclient/c-diskless/c-diskless$BIN_EXT"            "$C_DISKLESS_VERSION"
build y-client/cashier               "y-client/cashier/cashier$BIN_EXT"                             "$CASHIER_VERSION"
if [ "${SKIP_INSTALLERS:-0}" = "1" ]; then
  # 交叉编译/跳过界面时，portal-ui 输出仅含门户中心后端（!wails 构建入口）。
  echo "  构建 y-server/portal-ui/portal-ui$BIN_EXT（门户中心后端，跳过界面）"
  (cd "$ROOT/y-server/portal-ui" && $GO build -trimpath -ldflags "-s -w" -o "$DIST/y-server/portal-ui/portal-ui$BIN_EXT" .)
fi

cp_file() { # $1 源（相对仓库根）  $2 目标（相对 dist/）
  mkdir -p "$DIST/$(dirname "$2")"
  cp "$ROOT/$1" "$DIST/$2"
}

echo "==> JSON 配置（与程序同目录，程序启动时自动读取）"
for name in y-IDC/y-IDC \
            y-server/cashierd/cashierd \
            y-server/clientmgrd/clientmgrd \
            y-server/plugind/plugind \
            y-server/portal-ui/portal-ui \
            y-server/resource-layer3d/resource-layer3d \
            y-server/disklessd/disklessd \
            y-client/nbclient/c-diskless/c-diskless \
            y-client/nbclient/c-guardian/c-guardian \
            y-client/nbclient/c-patcher/c-patcher \
            y-client/nbclient/c-ui/c-ui \
            y-client/cashier/cashier \
            y-client/cashier/ui/cashier-ui; do
  cp_file "$name.json" "$name.json"
done

echo "==> 移动端扩展：微信小程序源码（y-wxapp/）"
cp -r "$ROOT/y-wxapp" "$DIST/y-wxapp"

# ---------- 桌面界面：程序文件（进各端同目录）+ 分端安装包（dist/installers/） ----------
# Windows: 便携 exe + NSIS；Linux: 原生可执行文件 + deb；macOS: dmg + zip（解压得 .app）。
ui_name() { # $1 程序名
  case "$TARGET_OS" in
    windows) echo "$1.exe" ;;
    linux)   echo "$1" ;;
    darwin)  echo "$1.zip" ;;
  esac
}
UI_CLIENT="$(ui_name c-ui)"
UI_DASH="$(ui_name portal-ui)"
UI_CASH="$(ui_name cashier-ui)"
# portal-ui 产物名：macOS 桌面界面为 .app 压缩包 portal-ui.zip；其余系统/跳过界面打包时为可执行文件。
if [ "${SKIP_INSTALLERS:-0}" != "1" ] && [ "$TARGET_OS" = "darwin" ]; then
  PORTAL_UI_ARTIFACT="portal-ui.zip"
else
  PORTAL_UI_ARTIFACT="portal-ui$BIN_EXT"
fi

sync_wails_rc() { # $1 UI 目录：Wails 打包读取 wails.yaml，这里用该工程 rc/info.json 同步元数据
  "$PYTHON" - "$ROOT/$1/wails.yaml" "$ROOT/$1/rc/info.json" <<'PY'
import json, re, sys
yaml_path, rc_path = sys.argv[1], sys.argv[2]
with open(rc_path, encoding="utf-8") as f:
    info = json.load(f)
mapping = [
    ("product_name", str(info.get("product-name", "")).strip()),
    ("version", str(info.get("version", "")).strip()),
    ("company", str(info.get("company-name", "")).strip()),
    ("description", str(info.get("file-description", "")).strip()),
    ("copyright", str(info.get("legal-copyright", "")).strip()),
]
with open(yaml_path, encoding="utf-8", newline="") as f:
    text = f.read()
nl = "\r\n" if "\r\n" in text else "\n"
orig = text
def scalar(value):
    # 含 YAML 特殊字符时按 JSON 双引号字符串写入，避免说明/版权里的冒号等破坏 yaml
    if any(ch in value for ch in ":#{}[],&*!|>'\"%@`") or value[:1] in "-?":
        return json.dumps(value, ensure_ascii=False)
    return value
for key, value in mapping:
    if not value:
        continue
    value = scalar(value)
    pat = re.compile(r"(?m)^(  " + re.escape(key) + r":[ \t]*)[^\r\n]*")
    if pat.search(text):
        text = pat.sub(lambda m: m.group(1) + value, text, count=1)
    else:
        text = re.sub(r"(?m)^(project:[ \t]*(?:\r?\n))",
                      lambda m: m.group(1) + "  " + key + ": " + value + nl, text, count=1)
if text != orig:
    with open(yaml_path, "w", encoding="utf-8", newline="") as f:
        f.write(text)
PY
}
check_wails_ui_version() { # $1 UI 目录  $2 期望版本（来自 VERSION）
  [ -f "$ROOT/$1/rc/info.json" ] || { echo "错误：缺少 rc 资源 $1/rc/info.json" >&2; exit 1; }
  local rcver
  rcver="$(rc_version "$ROOT/$1/rc/info.json")"
  if [ "$rcver" != "$2" ]; then
    echo "错误：$1/rc/info.json 版本（${rcver}）与 VERSION（$2）不一致；先执行 bash scripts/version.sh set <工程> $2" >&2
    exit 1
  fi
  sync_wails_rc "$1"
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
build_wails_ui() { # $1 UI 目录  $2 程序名  $3 安装包基础名  $4 版本  $5 JSON 配置（相对仓库根）
  local dir="$1" product="$2" base="$3" ver="$4" config="$ROOT/$5"
  local ui="$ROOT/$dir"
  local out="$DIST/installers/$base"
  local log="$out/.build.log"
  local formats
  local config_path="$config"
  if [ "$TARGET_OS" = "windows" ]; then
    config_path="$(cygpath -w "$config" 2>/dev/null || echo "$config")"
  fi
  mkdir -p "$out" "$DIST/$dir"
  case "$TARGET_OS" in
    windows) formats="nsis" ;;
    linux)   formats="deb" ;;
    darwin)  formats="dmg" ;;
  esac
  command -v wails3 >/dev/null 2>&1 || {
    echo "缺少 Wails CLI：go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0" >&2
    exit 1
  }
  echo "  打包 ${base}（Wails ${TARGET_OS}/${ARCH}，格式 ${formats}）"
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
      cp -f "$portable" "$DIST/$dir/$product.exe"
      mv -f "$installer" "$out/$base-$ver-$TARGET_OS-$ARCH-setup.exe"
      local app_sig installer_sig
      app_sig="$(verify_signed "$DIST/$dir/$product.exe")"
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
      cp -f "$executable" "$DIST/$dir/$product"
      mv -f "$deb" "$out/$base-$ver-$TARGET_OS-$ARCH.deb"
      ;;
    darwin)
      local app="$ui/bin/$product.app"
      local dmg="$ui/bin/$product.dmg"
      [ -d "$app" ] || { echo "缺少 Wails macOS 应用: $app" >&2; exit 1; }
      [ -s "$dmg" ] || { echo "缺少 Wails dmg 安装包: $dmg" >&2; exit 1; }
      cp -f "$config" "$app/Contents/$(basename "$config")"
      ditto -c -k --sequesterRsrc --keepParent "$app" "$DIST/$dir/$product.zip"
      mv -f "$dmg" "$out/$base-$ver-$TARGET_OS-$ARCH.dmg"
      ;;
  esac
  rm -f "$log"
}

# 服务端多端选择安装器（Windows NSIS）：同一安装包内按端勾选 portal-ui / cashierd /
# clientmgrd / resource-layer3d / disklessd；内置 winsvc.exe 注册与防火墙规则。
build_server_installer() {
  local base="$DIST/installers/server"
  local stage="$base/stage"
  local nsi="$base/build.nsi"
  local out="$base/netbar-server-$SERVER_VERSION-windows-$ARCH-setup.exe"
  local portal="$DIST/netbar-server-$SERVER_VERSION-windows-$ARCH-setup.exe"
  rm -rf "$base"
  mkdir -p "$stage"
  echo "==> 构建服务端多端选择安装器（NSIS，5 个可选端）"
  local spec dir name target
  for spec in "y-server/portal-ui|portal-ui" "y-server/cashierd|cashierd" \
              "y-server/clientmgrd|clientmgrd" "y-server/resource-layer3d|resource-layer3d" \
              "y-server/disklessd|disklessd"; do
    dir="${spec%%|*}"
    name="${spec#*|}"
    mkdir -p "$stage/$name"
    if [ "$name" = "portal-ui" ]; then target="."; else target="./cmd/$name"; fi
    (cd "$ROOT/$dir" && GOOS=windows GOARCH="$ARCH" CGO_ENABLED=0 \
      go build -trimpath -ldflags "-s -w" -o "$stage/$name/$name.exe" "$target") || {
      echo "服务端安装器构建失败：$dir" >&2; exit 1;
    }
    cp "$ROOT/$dir/$name.json" "$stage/$name/$name.json"
  done
  (cd "$ROOT" && GOOS=windows GOARCH="$ARCH" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o "$stage/winsvc.exe" ./tools/winsvc) || {
    echo "服务端安装器构建失败：tools/winsvc" >&2; exit 1;
  }
  "$PYTHON" - "$ROOT/deploy/windows/server-installer.nsi" "$stage" "$out" "$SERVER_VERSION" <<'PY'
import subprocess, sys
tpl, stage, out, version = sys.argv[1:5]
def win(p):
    return subprocess.check_output(["cygpath", "-w", p], text=True).strip()
src = open(tpl, encoding="utf-8-sig").read()
src = src.replace("__NETBAR_VERSION__", version)
src = src.replace("__NETBAR_STAGE__", win(stage)).replace("__NETBAR_OUTFILE__", win(out))
nsi = stage + ".nsi"
with open(nsi, "w", encoding="utf-8-sig") as f:
    f.write(src)
PY
  command -v makensis.exe >/dev/null 2>&1 || { echo "缺少 NSIS（makensis.exe）" >&2; exit 1; }
  local log="$base/build.log"
  MSYS2_ARG_CONV_EXCL='*' makensis.exe "$(cygpath -w "$stage.nsi")" > "$log" 2>&1 || {
    echo "服务端安装器 NSIS 编译失败，日志末尾：" >&2; tail -25 "$log" >&2; exit 1;
  }
  [ -s "$out" ] || { echo "缺少服务端安装器产物: $out" >&2; exit 1; }
  sign_wails_binary "$out"
  [ "$(verify_signed "$out")" = "OK" ] || { echo "服务端安装器签名校验失败" >&2; exit 1; }
  cp -f "$out" "$portal"
  rm -f "$log"
}

if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  for spec in "y-client/nbclient/c-ui|$CLIENT_VERSION" "y-server/portal-ui|$SERVER_VERSION" "y-client/cashier/ui|$CASHIER_VERSION"; do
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
  build_wails_ui y-client/nbclient/c-ui c-ui c-ui "$CLIENT_VERSION" y-client/nbclient/c-ui/c-ui.json
  build_wails_ui y-client/cashier/ui cashier-ui cashier-ui "$CASHIER_VERSION" y-client/cashier/ui/cashier-ui.json
  build_wails_ui y-server/portal-ui portal-ui portal-ui "$SERVER_VERSION" y-server/portal-ui/portal-ui.json
  if [ "$TARGET_OS" = "windows" ]; then
    build_server_installer
  fi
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
zip_dir "$DIST/y-IDC"    "$DIST/packages/y-IDC-$IDC_VERSION.zip"
zip_dir "$DIST/y-client" "$DIST/packages/y-client-$CLIENT_VERSION.zip"
zip_dir "$DIST/y-server" "$DIST/packages/y-server-$SERVER_VERSION.zip"

# 单机轻量模式入门包：最小 7 个 Go 程序 + 配置模板 + 一键启停脚本 + 文档（独立归档，不作为 Release 附件）。
echo "==> 生成单机轻量模式入门包（dist/netbar-lite-$SERVER_VERSION.zip）"
LITE_STAGE="$DIST/lite"
rm -rf "$LITE_STAGE"
mkdir -p "$LITE_STAGE/bin"
cp "$DIST/y-IDC/y-IDC$BIN_EXT" "$LITE_STAGE/bin/"
for spec in "y-server/cashierd|cashierd" "y-server/clientmgrd|clientmgrd" \
            "y-server/plugind|plugind" "y-client/nbclient/c-guardian|c-guardian" \
            "y-client/cashier|cashier"; do
  dir="${spec%%|*}"
  name="${spec#*|}"
  cp "$DIST/$dir/$name$BIN_EXT" "$LITE_STAGE/bin/"
done
# portal-ui 目录中的同名可执行文件在 Windows 全量打包时可能是 Wails 看板，轻量模式需 Go 门户中心后端。
(cd "$ROOT/y-server/portal-ui" && GOOS="$TARGET_OS" GOARCH="$ARCH" CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o "$LITE_STAGE/bin/portal-ui$BIN_EXT" .) || exit 1
cp -r "$ROOT/deploy/lite/config" "$LITE_STAGE/"
cp "$ROOT/scripts/start-lite.sh" "$ROOT/scripts/stop-lite.sh" "$LITE_STAGE/"
cp "$ROOT/docs/LITE-MODE.md" "$LITE_STAGE/README.md"
zip_dir "$LITE_STAGE" "$DIST/netbar-lite-$SERVER_VERSION.zip"
rm -rf "$LITE_STAGE"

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

for spec in \
  "y-IDC|$IDC_VERSION" \
  "y-client|$CLIENT_VERSION" \
  "y-server|$SERVER_VERSION"; do
  srcdir="${spec%%|*}"
  version="${spec#*|}"
  if [ "$TARGET_OS" = "linux" ]; then
    tar_gz_dir "$DIST/$srcdir" "$DIST/$srcdir-$version-$TARGET_OS-$ARCH.tar.gz"
  else
    cp -f "$DIST/packages/$srcdir-$version.zip" \
      "$DIST/$srcdir-$version-$TARGET_OS-$ARCH.zip"
  fi
done
zip_dir "$DIST/y-wxapp" "$DIST/y-wxapp-$WXAPP_VERSION.zip"

if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  for spec in \
    "c-ui|$CLIENT_VERSION" \
    "cashier-ui|$CASHIER_VERSION" \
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
prefixes = ("y-IDC-", "y-client-", "y-server-", "y-wxapp-", "c-ui-", "cashier-ui-", "portal-ui-")
names = sorted(
    name for name in os.listdir(root)
    if name.startswith(prefixes) and os.path.isfile(os.path.join(root, name))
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
    INSTALLER_DESC='`installers/` 下的分端 NSIS 安装包（已代码签名）：`c-ui`（顾客客户端）/ `cashier-ui`（收银台）/ `portal-ui`（服务端看板）'
    UI_NOTE='便携版是单个 exe；分端 NSIS 安装包装到别处后读安装目录的 JSON。'
    ;;
  linux)
    INSTALLER_DESC='`installers/` 下的分端 deb 安装包：`c-ui`（顾客客户端）/ `cashier-ui`（收银台）/ `portal-ui`（服务端看板）'
    UI_NOTE='Linux 界面只附带原生可执行文件和 JSON 配置，不捆绑 GTK/WebKitGTK 运行环境。目标机需安装兼容的 GTK4/WebKitGTK 系统运行库（Ubuntu/Debian 包名：`libgtk-4-1`、`libwebkitgtk-6.0-4`、`libjavascriptcoregtk-6.0-1`、`libsoup-3.0-0`）；deb 可用 `sudo apt install ./<安装包>.deb` 安装。'
    ;;
  darwin)
    INSTALLER_DESC='`installers/` 下的分端 dmg：`c-ui`（顾客客户端）/ `cashier-ui`（收银台）/ `portal-ui`（服务端看板）'
    UI_NOTE='便携产物是 zip（解压得 .app，双击运行）；配置文件随包放在对应 .app/Contents/。'
    ;;
esac
cat > "$DIST/README.md" <<EOF
# 三叶芽 dist（发布产物）

由 \`bash scripts/package.sh\` 生成（不入库；本次目标 ${TARGET_OS}/${ARCH}）。打包说明见 \`docs/PACKAGING.md\`，Release 附件契约见 \`docs/RELEASE_PACKAGING.md\`，运行与端口说明见 \`docs/RUNNING.md\`。
每个目录内的程序与 JSON 配置同名同目录；Linux 界面不捆绑 GTK/WebKitGTK 等系统运行环境。
Go 程序编译时内嵌 \`VERSION\`（\`/health\` 的 \`version\` 与界面「关于」）；Windows 下 exe 右键 → 属性 → 详细信息可见版本号。

| 目录 | 端 | 内容 | 版本 |
|---|---|---|---|
| \`y-IDC/\` | IDC 中心机房 | \`y-IDC$BIN_EXT\` + \`y-IDC.json\` | $IDC_VERSION |
| \`y-client/nbclient/c-guardian/\` | 顾客机守护 | \`c-guardian$BIN_EXT\` + \`c-guardian.json\` | $CLIENT_VERSION |
| \`y-client/nbclient/c-patcher/\` | 顾客机补丁 | \`c-patcher$BIN_EXT\` + \`c-patcher.json\` | $PATCH_VERSION |
| \`y-client/nbclient/c-diskless/\` | 顾客机无盘引导代理 | \`c-diskless$BIN_EXT\` + \`c-diskless.json\` | $C_DISKLESS_VERSION |
| \`y-client/nbclient/c-ui/\` | 顾客客户端界面 | \`${UI_CLIENT}\` + \`c-ui.json\` | $CLIENT_VERSION |
| \`y-client/cashier/\` | 收银端 | \`cashier$BIN_EXT\` + \`cashier.json\` | $CASHIER_VERSION |
| \`y-client/cashier/ui/\` | 收银台界面 | \`${UI_CASH}\` + \`cashier-ui.json\` | $CASHIER_VERSION |
| \`y-server/portal-ui/\` | 门户中心 + 服务端看板 | \`${UI_DASH}\` + \`portal-ui.json\` | $SERVER_VERSION |
| \`y-server/cashierd/\` | 计费收银服务端 | \`cashierd$BIN_EXT\` + \`cashierd.json\` | $CASHIERD_VERSION |
| \`y-server/clientmgrd/\` | 客户机管理 | \`clientmgrd$BIN_EXT\` + \`clientmgrd.json\` | $CLIENTMGR_VERSION |
| \`y-server/plugind/\` | 补丁与营销 | \`plugind$BIN_EXT\` + \`plugind.json\` | $PLUGIN_VERSION |
| \`y-server/resource-layer3d/\` | 游戏同步服务器 | \`resource-layer3d$BIN_EXT\` + \`resource-layer3d.json\` | $LAYER3_VERSION |
| \`y-server/disklessd/\` | 无盘服务器 | \`disklessd$BIN_EXT\` + \`disklessd.json\` | $DISKLESS_VERSION |
| \`y-wxapp/\` | 移动端扩展 | 微信小程序源码（导入微信开发者工具） | $WXAPP_VERSION |
| \`installers/\` | 分端安装包 | $INSTALLER_DESC | $CLIENT_VERSION / $SERVER_VERSION / $CASHIER_VERSION |
| \`packages/\` | 更新包 zip | \`y-IDC-<版本>.zip\`、\`y-client-<版本>.zip\`、\`y-server-<版本>.zip\`（只含程序文件与配置） | 各组件版本 |
| 根目录发布文件 | 规范化 Release 附件 | 组件包 \`{y-IDC,y-client,y-server}-<版本>-$TARGET_OS-$ARCH.<扩展名>\`、\`y-wxapp-<版本>.zip\`、分端安装包 \`{c-ui,cashier-ui,portal-ui}-<版本>-$TARGET_OS-$ARCH.*\` | 各端版本 |
| \`SHA256SUMS.txt\` | 校验和清单 | 根目录规范化发布文件的 SHA-256（不含本清单） | — |

## 快速启动

所有程序只认 JSON 配置文件：默认读取程序同目录同名的 \`.json\`（如 \`y-IDC\` 读 \`y-IDC.json\`、\`portal-ui\` 读 \`portal-ui.json\`），也可用 \`-config <文件>\` / \`--config=<文件>\` 指定。
默认 SQLite、首次启动自动建库；数据、缓存、日志在各自运行目录下生成。按需分别在不同机器上运行：

\`\`\`bash
# IDC（管理后台 http://127.0.0.1:21000/ 由 y-IDC 内嵌提供，默认账号 admin / admin123）
cd y-IDC && ./y-IDC$BIN_EXT

# 门店服务端（cashierd :22001、clientmgrd :22002、plugind :22003、portal-ui :22000）
cd y-server/cashierd        && ./cashierd$BIN_EXT &
cd y-server/clientmgrd      && ./clientmgrd$BIN_EXT &
cd y-server/plugind         && ./plugind$BIN_EXT &
cd y-server/portal-ui       && ./portal-ui$BIN_EXT &

# 游戏同步服务器 / 无盘服务器
cd y-server/resource-layer3d && ./resource-layer3d$BIN_EXT
cd y-server/disklessd        && ./disklessd$BIN_EXT

# 顾客机（c-diskless :23002、c-guardian :23000、c-patcher :23001）
cd y-client/nbclient/c-diskless  && ./c-diskless$BIN_EXT &
cd y-client/nbclient/c-guardian && ./c-guardian$BIN_EXT &
cd y-client/nbclient/c-patcher  && ./c-patcher$BIN_EXT &

# 收银机（cashier :24000，收银台网页内嵌在程序里）
cd y-client/cashier && ./cashier$BIN_EXT &
\`\`\`

$UI_NOTE
接口地址、端口、密钥等都在各自的 \`.json\` 配置里改；\`c-guardian\` 的看门狗默认守护同目录的界面与 \`c-patcher\`（界面单独装到别处时，把 \`c-guardian.json\` 的 \`watch-ui\` / \`watch-ui-dir\` 指到界面程序及其目录）。
各程序 \`/health\` 的 \`version\` 字段与界面「关于」展示内嵌的 \`VERSION\`。

## 更新包（packages/）

上传到 IDC 后台「特殊资源 → 更新包」：\`target\` 选 \`idc\` / \`client\` / \`server\` 之一，版本号与文件名一致，文件选对应 zip；
「同步到服务端」后 portal-ui 自动安装并回报已安装版本（见 \`docs/SPECIAL-RESOURCES.md\`）。y-wxapp 走微信平台发布，不作为 IDC 更新目标。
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
for f in "y-IDC/y-IDC$BIN_EXT" y-IDC/y-IDC.json \
         "y-server/cashierd/cashierd$BIN_EXT" y-server/cashierd/cashierd.json \
         "y-server/clientmgrd/clientmgrd$BIN_EXT" y-server/clientmgrd/clientmgrd.json \
         "y-server/plugind/plugind$BIN_EXT" y-server/plugind/plugind.json \
         "y-server/portal-ui/$PORTAL_UI_ARTIFACT" y-server/portal-ui/portal-ui.json \
         "y-server/resource-layer3d/resource-layer3d$BIN_EXT" y-server/resource-layer3d/resource-layer3d.json \
         "y-server/disklessd/disklessd$BIN_EXT" y-server/disklessd/disklessd.json \
         "y-client/nbclient/c-guardian/c-guardian$BIN_EXT" y-client/nbclient/c-guardian/c-guardian.json \
         "y-client/nbclient/c-patcher/c-patcher$BIN_EXT" y-client/nbclient/c-patcher/c-patcher.json \
         "y-client/nbclient/c-diskless/c-diskless$BIN_EXT" y-client/nbclient/c-diskless/c-diskless.json \
         y-client/nbclient/c-ui/c-ui.json \
         "y-client/cashier/cashier$BIN_EXT" y-client/cashier/cashier.json \
         y-client/cashier/ui/cashier-ui.json \
         y-wxapp/app.json y-wxapp/project.config.json \
         "packages/y-IDC-$IDC_VERSION.zip" "packages/y-client-$CLIENT_VERSION.zip" \
         "packages/y-server-$SERVER_VERSION.zip" README.md; do
  [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
done
release_files=()
for pat in "y-IDC-*" "y-client-*" "y-server-*" "y-wxapp-*" "c-ui-*" "cashier-ui-*" "portal-ui-*" "netbar-server-*"; do
  for f in "$DIST"/$pat; do [ -f "$f" ] && release_files+=("$f"); done
done
[ ${#release_files[@]} -gt 0 ] || { echo "缺少规范化发布文件: dist/{y-IDC-*,y-client-*,y-server-*,c-ui-*,cashier-ui-*,portal-ui-*}" >&2; exit 1; }
expected_release_count=4   # idc / client / server 组件包 + wxapp 源码包
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then expected_release_count=8; fi   # 另加 3 个界面程序分端安装包 + 1 个服务端多端安装器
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
  "y-IDC|$IDC_VERSION|y-IDC$BIN_EXT" \
  "y-client|$CLIENT_VERSION|nbclient/c-guardian/c-guardian$BIN_EXT" \
  "y-server|$SERVER_VERSION|portal-ui/$PORTAL_UI_ARTIFACT"; do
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
[ -s "$DIST/y-wxapp-$WXAPP_VERSION.zip" ] || { echo "缺少 wxapp 源码包: dist/y-wxapp-$WXAPP_VERSION.zip"; exit 1; }
check_zip_has "$DIST/y-wxapp-$WXAPP_VERSION.zip" app.json
[ -s "$DIST/netbar-lite-$SERVER_VERSION.zip" ] || { echo "缺少单机轻量入门包: dist/netbar-lite-$SERVER_VERSION.zip"; exit 1; }
check_zip_has "$DIST/netbar-lite-$SERVER_VERSION.zip" "start-lite.sh"
check_zip_has "$DIST/netbar-lite-$SERVER_VERSION.zip" "config/y-IDC.json"
check_zip_has "$DIST/netbar-lite-$SERVER_VERSION.zip" "bin/y-IDC$BIN_EXT"
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  case "$TARGET_OS" in
    windows)
      for f in y-client/nbclient/c-ui/c-ui.exe y-server/portal-ui/portal-ui.exe \
               y-client/cashier/ui/cashier-ui.exe \
               "installers/c-ui/c-ui-$CLIENT_VERSION-windows-$ARCH-setup.exe" \
               "installers/cashier-ui/cashier-ui-$CASHIER_VERSION-windows-$ARCH-setup.exe" \
               "installers/portal-ui/portal-ui-$SERVER_VERSION-windows-$ARCH-setup.exe" \
               "c-ui-$CLIENT_VERSION-windows-$ARCH-setup.exe" \
               "cashier-ui-$CASHIER_VERSION-windows-$ARCH-setup.exe" \
               "portal-ui-$SERVER_VERSION-windows-$ARCH-setup.exe" \
               "netbar-server-$SERVER_VERSION-windows-$ARCH-setup.exe"; do
        [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
      done
      check_zip_has "$DIST/packages/y-client-$CLIENT_VERSION.zip" "nbclient/c-ui/c-ui.exe"
      check_zip_has "$DIST/packages/y-client-$CLIENT_VERSION.zip" "cashier/ui/cashier-ui.exe"
      check_zip_has "$DIST/packages/y-server-$SERVER_VERSION.zip" "portal-ui/portal-ui.exe"
      ;;
    linux)
      for f in y-client/nbclient/c-ui/c-ui y-server/portal-ui/portal-ui y-client/cashier/ui/cashier-ui; do
        [ -s "$DIST/$f" ] && [ -x "$DIST/$f" ] || { echo "缺少可执行的 Linux 界面程序: dist/$f" >&2; exit 1; }
      done
      shopt -s nullglob
      for sub in c-ui cashier-ui portal-ui; do
        debs=("$DIST/installers/$sub"/*.deb)
        [ ${#debs[@]} -gt 0 ] || { echo "缺少 deb 安装包: dist/installers/$sub/*.deb" >&2; exit 1; }
      done
      shopt -u nullglob
      for base_ver in "c-ui $CLIENT_VERSION" "cashier-ui $CASHIER_VERSION" "portal-ui $SERVER_VERSION"; do
        base="${base_ver%% *}"; ver="${base_ver#* }"
        [ -s "$DIST/$base-$ver-linux-$ARCH.deb" ] || {
          echo "缺少规范化 deb 安装包: dist/$base-$ver-linux-$ARCH.deb" >&2
          exit 1
        }
      done
      check_zip_has "$DIST/packages/y-client-$CLIENT_VERSION.zip" "nbclient/c-ui/c-ui"
      check_zip_has "$DIST/packages/y-client-$CLIENT_VERSION.zip" "cashier/ui/cashier-ui"
      check_zip_has "$DIST/packages/y-server-$SERVER_VERSION.zip" "portal-ui/portal-ui"
      check_release_archive_has "$DIST/y-client-$CLIENT_VERSION-linux-$ARCH.tar.gz" "nbclient/c-ui/c-ui"
      check_release_archive_has "$DIST/y-client-$CLIENT_VERSION-linux-$ARCH.tar.gz" "cashier/ui/cashier-ui"
      check_release_archive_has "$DIST/y-server-$SERVER_VERSION-linux-$ARCH.tar.gz" "portal-ui/portal-ui"
      ;;
    darwin)
      for f in y-client/nbclient/c-ui/c-ui.zip y-server/portal-ui/portal-ui.zip y-client/cashier/ui/cashier-ui.zip; do
        [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
      done
      check_zip_has "$DIST/y-client/nbclient/c-ui/c-ui.zip" "c-ui.app/Contents/Info.plist"
      check_zip_has "$DIST/y-server/portal-ui/portal-ui.zip" "portal-ui.app/Contents/Info.plist"
      check_zip_has "$DIST/y-client/cashier/ui/cashier-ui.zip" "cashier-ui.app/Contents/Info.plist"
      shopt -s nullglob
      for sub in c-ui cashier-ui portal-ui; do
        dmgs=("$DIST/installers/$sub"/*.dmg)
        [ ${#dmgs[@]} -gt 0 ] || { echo "缺少 dmg 安装包: dist/installers/$sub/*.dmg" >&2; exit 1; }
      done
      shopt -u nullglob
      for base_ver in "c-ui $CLIENT_VERSION" "cashier-ui $CASHIER_VERSION" "portal-ui $SERVER_VERSION"; do
        base="${base_ver%% *}"; ver="${base_ver#* }"
        [ -s "$DIST/$base-$ver-darwin-$ARCH.dmg" ] || {
          echo "缺少规范化 dmg 安装包: dist/$base-$ver-darwin-$ARCH.dmg" >&2
          exit 1
        }
      done
      check_zip_has "$DIST/packages/y-client-$CLIENT_VERSION.zip" "nbclient/c-ui/c-ui.zip"
      check_zip_has "$DIST/packages/y-server-$SERVER_VERSION.zip" "portal-ui/portal-ui.zip"
      ;;
  esac
fi
if [ "$TARGET_OS" = "windows" ] && [ "$HOST_OS" = "windows" ]; then
  echo "    校验 exe 版本资源（右键属性 → 详细信息）"
  check_file_version "y-IDC/y-IDC$BIN_EXT"                                          "$IDC_VERSION"
  check_file_version "y-server/cashierd/cashierd$BIN_EXT"                          "$CASHIERD_VERSION"
  check_file_version "y-server/clientmgrd/clientmgrd$BIN_EXT"                      "$CLIENTMGR_VERSION"
  check_file_version "y-server/plugind/plugind$BIN_EXT"                            "$PLUGIN_VERSION"
  check_file_version "y-server/resource-layer3d/resource-layer3d$BIN_EXT"          "$LAYER3_VERSION"
  check_file_version "y-server/disklessd/disklessd$BIN_EXT"                        "$DISKLESS_VERSION"
  check_file_version "y-client/nbclient/c-guardian/c-guardian$BIN_EXT"             "$CLIENT_VERSION"
  check_file_version "y-client/nbclient/c-patcher/c-patcher$BIN_EXT"               "$PATCH_VERSION"
  check_file_version "y-client/nbclient/c-diskless/c-diskless$BIN_EXT"             "$C_DISKLESS_VERSION"
  check_file_version "y-client/cashier/cashier$BIN_EXT"                            "$CASHIER_VERSION"
elif [ "$TARGET_OS" = "windows" ]; then
  echo "    跳过 exe 版本资源检查（交叉编译主机 $HOST_OS 无法读取 Windows 文件属性）"
fi

echo
echo "==> 完成，产物在 ${DIST}："
ls -1 "$DIST"
