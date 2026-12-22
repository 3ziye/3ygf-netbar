#!/usr/bin/env bash
# 打包各端发布产物到仓库根目录 dist/（不入库）。结构与说明见 docs/PACKAGING.md。
#
# 用法：bash scripts/package.sh
#   GOARCH=amd64|386       目标 Windows 架构（默认 amd64；本机 Go 工具链不是 amd64 也能交叉编出）
#   SKIP_WEB=1             跳过 IDC 管理后台构建（npm run build），直接使用现有 3zy-IDC/web/dist（idcd 编译时内嵌它）
#   WITH_ELECTRON=1|0      是否拷贝 Electron 运行时到 dist 的界面目录（默认 1，使 dist 内界面可直接运行）
#   SKIP_INSTALLERS=1      跳过 Electron 安装包（NSIS）打包与签名
#   NETBAR_CERT_FILE       代码签名证书（默认 certs/netbar-codesign.pfx，不存在时自动用 scripts/sign-cert.ps1 生成开发自签名证书）
#   NETBAR_CERT_PASSWORD   证书密码（默认 netbar-dev，与开发证书一致）
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="$ROOT/dist"
GO="${GO:-go}"
ARCH="${GOARCH:-amd64}"
export GOOS=windows GOARCH="$ARCH" CGO_ENABLED=0
cd "$ROOT"

ver_of() { tr -d ' \r\n' < "$ROOT/$1/VERSION"; }
IDC_VERSION="$(ver_of 3zy-IDC)"
SERVER_VERSION="$(ver_of 3zy-server/portal)"
BILLING_VERSION="$(ver_of 3zy-server/billing)"
CLIENTMGR_VERSION="$(ver_of 3zy-server/clientmgr)"
LAYER3_VERSION="$(ver_of 3zy-layer3)"
DISKLESS_VERSION="$(ver_of 3zy-diskless)"
CLIENT_VERSION="$(ver_of 3zy-client/guardian)"
PATCH_VERSION="$(ver_of 3zy-client/patcher)"
CASHIER_VERSION="$(ver_of 3zy-cashier)"

echo "==> 清理 dist/（GOOS=windows GOARCH=$ARCH）"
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

build() { # $1 模块目录（相对仓库根）  $2 cmd 名  $3 输出（相对 dist/）
  echo "  构建 $3"
  mkdir -p "$DIST/$(dirname "$3")"
  (cd "$ROOT/$1" && $GO build -trimpath -ldflags "-s -w" -o "$DIST/$3" "./cmd/$2")
}

echo "==> 构建 Go 程序（$IDC_VERSION / $SERVER_VERSION / $LAYER3_VERSION / $DISKLESS_VERSION / $CLIENT_VERSION / $PATCH_VERSION / $CASHIER_VERSION）"
build 3zy-IDC              idcd        idc/idcd.exe
build 3zy-server/portal    portald     server/portald.exe
build 3zy-server/billing   billingd    server/billingd.exe
build 3zy-server/clientmgr clientmgrd  server/clientmgrd.exe
build 3zy-layer3           layer3d     layer3/layer3d.exe
build 3zy-diskless         disklessd   diskless/disklessd.exe
build 3zy-client/guardian  guardiand   client/bin/guardiand.exe
build 3zy-client/patcher   patchd      client/bin/patchd.exe
build 3zy-cashier          cashierd    cashier/bin/cashierd.exe

cp_file() { # $1 源（相对仓库根）  $2 目标（相对 dist/）
  mkdir -p "$DIST/$(dirname "$2")"
  cp "$ROOT/$1" "$DIST/$2"
}

echo "==> 配置文件与版本文件（与程序同目录，程序启动时自动读取）"
cp_file 3zy-IDC/idcd.json                     idc/idcd.json
cp_file 3zy-IDC/VERSION                       idc/VERSION
cp_file 3zy-server/portal/portald.json        server/portald.json
cp_file 3zy-server/portal/VERSION             server/VERSION
cp_file 3zy-server/billing/billingd.json      server/billingd.json
cp_file 3zy-server/billing/VERSION            server/VERSION.billing
cp_file 3zy-server/clientmgr/clientmgrd.json  server/clientmgrd.json
cp_file 3zy-server/clientmgr/VERSION          server/VERSION.clientmgr
cp_file 3zy-server/portal/portaldgui.json     server/dashboard/portaldgui.json
cp_file 3zy-layer3/layer3d.json               layer3/layer3d.json
cp_file 3zy-layer3/VERSION                    layer3/VERSION
cp_file 3zy-diskless/disklessd.json           diskless/disklessd.json
cp_file 3zy-diskless/VERSION                  diskless/VERSION
cp_file 3zy-client/guardian/guardiand.json    client/bin/guardiand.json
cp_file 3zy-client/guardian/VERSION           client/bin/VERSION
cp_file 3zy-client/patcher/patchd.json        client/bin/patchd.json
cp_file 3zy-client/patcher/VERSION            client/bin/VERSION.patchd
cp_file 3zy-cashier/cashierd.json             cashier/bin/cashierd.json
cp_file 3zy-cashier/VERSION                   cashier/bin/VERSION

copy_ui() { # $1 源目录（相对仓库根）  $2 dist 内目标目录  其余 = 需要拷贝的文件/子目录
  local src="$1" dst="$2"; shift 2
  mkdir -p "$dst"
  for item in "$@"; do cp -r "$ROOT/$src/$item" "$dst/"; done
}
echo "==> Electron 界面（源码 + 配置；不含 node_modules）"
copy_ui 3zy-client/ui     "$DIST/client/ui"        main.js preload.js renderer assets icons package.json NetBarUI.json
copy_ui 3zy-cashier/ui    "$DIST/cashier/ui"       main.js package.json icon.ico icon.png CashierUI.json
copy_ui 3zy-server/portal "$DIST/server/dashboard" main.js preload.js renderer icons package.json

if [ "${WITH_ELECTRON:-1}" = "1" ]; then
  echo "==> 拷贝 Electron 运行时（WITH_ELECTRON=0 可跳过）"
  for spec in "3zy-client/ui|client/ui" "3zy-cashier/ui|cashier/ui" "3zy-server/portal|server/dashboard"; do
    src="${spec%%|*}"; dst="${spec##*|}"
    if [ -d "$ROOT/$src/node_modules/electron/dist" ]; then
      mkdir -p "$DIST/$dst/node_modules"
      cp -r "$ROOT/$src/node_modules/electron" "$DIST/$dst/node_modules/electron"
    else
      echo "    警告：$src/node_modules/electron 不存在，dist/$dst 不自带 Electron（需在该目录 npm install）"
    fi
  done
fi

echo "==> 生成更新包 zip（dist/packages/，可上传到 IDC 特殊资源 → 更新包）"
mkdir -p "$DIST/packages"
zip_dir() { # $1 源目录（相对仓库根）  $2 输出 zip（相对仓库根）  其余 = 排除的相对路径前缀
  local src="$1" out="$2"; shift 2
  (cd "$ROOT" && python - "$src" "$out" "$@" <<'PY'
import os, sys, zipfile
src, out, excludes = sys.argv[1], sys.argv[2], set(sys.argv[3:])
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
    for root, dirs, files in os.walk(src):
        rel = os.path.relpath(root, src).replace(os.sep, "/")
        dirs[:] = sorted(d for d in dirs if (d if rel == "." else rel + "/" + d) not in excludes)
        for name in sorted(files):
            full = os.path.join(root, name)
            z.write(full, os.path.relpath(full, src).replace(os.sep, "/"))
PY
  )
}
# 按大目录各打一个 zip：target 与目录名一致（idc / server / layer3 / diskless / client / cashier）。
zip_dir dist/idc      "dist/packages/netbar-idc-$IDC_VERSION.zip"           ""
zip_dir dist/server   "dist/packages/netbar-server-$SERVER_VERSION.zip"     "dashboard/node_modules"
zip_dir dist/layer3   "dist/packages/netbar-layer3-$LAYER3_VERSION.zip"     ""
zip_dir dist/diskless "dist/packages/netbar-diskless-$DISKLESS_VERSION.zip" ""
zip_dir dist/client   "dist/packages/netbar-client-$CLIENT_VERSION.zip"     "ui/node_modules"
zip_dir dist/cashier  "dist/packages/netbar-cashier-$CASHIER_VERSION.zip"   "ui/node_modules"

# ---------- Electron 安装包（NSIS）与代码签名 ----------
check_ui_version() { # $1 UI 目录  $2 期望版本（来自 VERSION）
  local v
  v="$(node -p "require('./$1/package.json').version" 2>/dev/null || true)"
  if [ "$v" != "$2" ]; then
    echo "错误：$1/package.json 版本（$v）与 VERSION（$2）不一致；先执行 bash scripts/version.sh set <工程> $2" >&2
    exit 1
  fi
}
verify_signed() { # $1 安装包路径；打印 OK 或 BAD:<状态>
  local f; f="$(cygpath -w "$1" 2>/dev/null || echo "$1")"
  powershell -NoProfile -Command "\$s = Get-AuthenticodeSignature -LiteralPath '$f'; if (\$s.SignerCertificate -and \$s.Status -ne 'NotSigned' -and \$s.Status -ne 'HashMismatch') { 'OK' } else { 'BAD:' + \$s.Status }" 2>/dev/null | tr -d '\r'
}
build_installer() { # $1 UI 目录（相对仓库根）  $2 输出子目录（dist/installers/ 下）  $3 安装包文件名
  local dir="$1" sub="$2" artifact="$3"
  local out="$DIST/installers/$sub"
  local outwin; outwin="$(cygpath -m "$out" 2>/dev/null || echo "$out")"
  mkdir -p "$out"
  echo "  打包 $sub/$artifact"
  if ! (cd "$ROOT/$dir" && npx electron-builder --win nsis -c.directories.output="$outwin" > "$out/.build.log" 2>&1); then
    echo "  electron-builder 失败，日志末尾：" >&2
    tail -15 "$out/.build.log" >&2
    exit 1
  fi
  rm -rf "$out/win-unpacked" "$out"/*.blockmap "$out/builder-debug.yml" "$out/builder-effective-config.yaml" "$out/.build.log"
  [ -s "$out/$artifact" ] || { echo "缺少安装包: $out/$artifact" >&2; exit 1; }
  local sig; sig="$(verify_signed "$out/$artifact")"
  [ "$sig" = "OK" ] || { echo "安装包签名校验失败: $sub/$artifact ($sig)" >&2; exit 1; }
}

INSTALLER_CLIENT="netbar-client-setup-$CLIENT_VERSION.exe"
INSTALLER_DASHBOARD="netbar-dashboard-setup-$SERVER_VERSION.exe"
INSTALLER_CASHIER="netbar-cashier-setup-$CASHIER_VERSION.exe"
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  for spec in "3zy-client/ui|$CLIENT_VERSION" "3zy-server/portal|$SERVER_VERSION" "3zy-cashier/ui|$CASHIER_VERSION"; do
    check_ui_version "${spec%%|*}" "${spec##*|}"
  done
  CERT_FILE="${NETBAR_CERT_FILE:-$ROOT/certs/netbar-codesign.pfx}"
  CERT_PASS="${NETBAR_CERT_PASSWORD:-netbar-dev}"
  if [ ! -f "$CERT_FILE" ]; then
    echo "==> 未找到签名证书，生成开发用自签名证书（scripts/sign-cert.ps1）"
    NETBAR_CERT_PASSWORD="$CERT_PASS" powershell -NoProfile -ExecutionPolicy Bypass -File "$ROOT/scripts/sign-cert.ps1"
  fi
  export CSC_LINK="$(cygpath -w "$CERT_FILE" 2>/dev/null || echo "$CERT_FILE")"
  export CSC_KEY_PASSWORD="$CERT_PASS"
  export CSC_IDENTITY_AUTO_DISCOVERY=false
  echo "==> Electron 安装包（NSIS + 代码签名，证书 $(basename "$CERT_FILE")）"
  build_installer 3zy-client/ui     client    "$INSTALLER_CLIENT"
  build_installer 3zy-server/portal dashboard "$INSTALLER_DASHBOARD"
  build_installer 3zy-cashier/ui    cashier   "$INSTALLER_CASHIER"
else
  echo "==> 跳过 Electron 安装包（SKIP_INSTALLERS=1）"
fi

echo "==> 写入 dist/README.md"
cat > "$DIST/README.md" <<EOF
# netbar dist（发布产物）

由 \`bash scripts/package.sh\` 生成（不入库）。打包说明见 \`docs/PACKAGING.md\`，运行与端口说明见 \`docs/RUNNING.md\`。
版本号来自各工程 \`VERSION\` 文件（\`bash scripts/version.sh\` 查看/修改），已内嵌进程序并随目录附带 \`VERSION\`。

| 目录 | 端 | 内容 | 版本 |
|---|---|---|---|
| \`idc/\` | IDC | \`idcd.exe\`（内嵌管理后台前端）、\`idcd.json\`、\`VERSION\` | $IDC_VERSION |
| \`server/\` | 门店服务端 | \`portald.exe\` + \`portald.json\`、\`billingd.exe\` + \`billingd.json\`、\`clientmgrd.exe\` + \`clientmgrd.json\`、\`dashboard/\`（Electron 看板 + \`portaldgui.json\`） | portald $SERVER_VERSION / billingd $BILLING_VERSION / clientmgrd $CLIENTMGR_VERSION |
| \`layer3/\` | 游戏同步服务器 | \`layer3d.exe\`、\`layer3d.json\`、\`VERSION\` | $LAYER3_VERSION |
| \`diskless/\` | 无盘服务器 | \`disklessd.exe\`、\`disklessd.json\`、\`VERSION\` | $DISKLESS_VERSION |
| \`client/\` | 顾客机 | \`bin/guardiand.exe\` + \`guardiand.json\`、\`bin/patchd.exe\` + \`patchd.json\`、\`ui/\`（Electron 界面 + \`NetBarUI.json\`） | guardiand $CLIENT_VERSION / patchd $PATCH_VERSION |
| \`cashier/\` | 收银机 | \`bin/cashierd.exe\`（内嵌收银台网页）+ \`cashierd.json\`、\`ui/\`（Electron 收银台 + \`CashierUI.json\`） | $CASHIER_VERSION |
| \`installers/\` | Electron 安装包 | \`client/\`、\`dashboard/\`、\`cashier/\` 下的 NSIS 安装包（已代码签名） | $CLIENT_VERSION / $SERVER_VERSION / $CASHIER_VERSION |
| \`packages/\` | 更新包 zip | \`netbar-{idc,server,layer3,diskless,client,cashier}-<版本>.zip\`（按大目录，不含 Electron 运行时） | 各目录版本 |

## 快速启动

所有程序只认 JSON 配置文件：默认读取程序同目录的 \`<程序>.json\`（如 \`idcd.json\`、\`portald.json\`），也可用 \`-config <文件>\` 指定。
默认 SQLite、首次启动自动建库；数据、缓存、日志在各自运行目录下生成。按需分别在不同机器上运行：

\`\`\`bash
# IDC（管理后台 http://127.0.0.1:19000/ 由 idcd 内嵌提供，默认账号 admin / admin123）
cd idc && ./idcd.exe

# 门店服务端（billingd :9101、clientmgrd :9103、portald :19001）
cd server && ./billingd.exe & ./clientmgrd.exe & ./portald.exe &
#   服务端看板（可选）：直接运行 dist 内的界面，或安装 installers/dashboard/netbar-dashboard-setup-*.exe（安装目录下编辑 portaldgui.json）
cd dashboard && ./node_modules/electron/dist/electron.exe .

# 游戏同步服务器 / 无盘服务器
cd layer3   && ./layer3d.exe
cd diskless && ./disklessd.exe

# 顾客机（guardiand :19100、patchd :19210）
cd client/bin && ./guardiand.exe & ./patchd.exe &
#   顾客机界面：直接运行或安装 installers/client/netbar-client-setup-*.exe（安装目录下编辑 NetBarUI.json）
cd ../ui && ./node_modules/electron/dist/electron.exe .

# 收银机（cashierd :19300，收银台网页内嵌在程序里）
cd cashier/bin && ./cashierd.exe &
#   收银台界面：直接运行或安装 installers/cashier/netbar-cashier-setup-*.exe（安装目录下编辑 CashierUI.json）
cd ../ui && ./node_modules/electron/dist/electron.exe .
\`\`\`

接口地址、端口、密钥等都在各自的 \`.json\` 配置里改，例如 \`server/portald.json\` 的 \`idc\`、\`server-id\`、\`server-secret\`，\`layer3/layer3d.json\` 的 \`idc\`、\`server-id\`、\`secret\`。
\`guardiand.exe\` 与 \`patchd.exe\` 同在 \`client/bin/\`：守护看门狗默认拉起同目录的 \`patchd.exe\` 和 \`../ui/node_modules/electron/dist/electron.exe\`；
若顾客机界面用安装包装到别处，把 \`guardiand.json\` 的 \`watch-netbarui\` / \`watch-ui-dir\` 指到安装目录的 \`NetBarUI.exe\` 及其目录。
各程序 \`/health\` 的 \`version\` 字段与界面「关于」展示内嵌的 \`VERSION\`。

## 更新包（packages/）

上传到 IDC 后台「特殊资源 → 更新包」：\`target\` 选 \`idc\` / \`server\` / \`layer3\` / \`diskless\` / \`client\` / \`cashier\` 之一，版本号与文件名一致，文件选对应 zip；
「同步到服务端」后 portald 自动安装到 \`<updatesDir>/<target>/<version>/\` 并回报已安装版本（见 \`docs/SPECIAL-RESOURCES.md\`）。
EOF

echo "==> 自检"
for f in idc/idcd.exe idc/idcd.json server/portald.exe server/portald.json server/billingd.exe server/billingd.json \
         server/clientmgrd.exe server/clientmgrd.json server/dashboard/main.js server/dashboard/portaldgui.json \
         layer3/layer3d.exe layer3/layer3d.json diskless/disklessd.exe diskless/disklessd.json \
         client/bin/guardiand.exe client/bin/guardiand.json client/bin/patchd.exe client/bin/patchd.json \
         client/ui/main.js client/ui/NetBarUI.json cashier/bin/cashierd.exe cashier/bin/cashierd.json \
         cashier/ui/main.js cashier/ui/CashierUI.json \
         "packages/netbar-idc-$IDC_VERSION.zip" "packages/netbar-server-$SERVER_VERSION.zip" \
         "packages/netbar-layer3-$LAYER3_VERSION.zip" "packages/netbar-diskless-$DISKLESS_VERSION.zip" \
         "packages/netbar-client-$CLIENT_VERSION.zip" "packages/netbar-cashier-$CASHIER_VERSION.zip" README.md; do
  [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
done
if [ "${SKIP_INSTALLERS:-0}" != "1" ]; then
  for f in "installers/client/$INSTALLER_CLIENT" "installers/dashboard/$INSTALLER_DASHBOARD" "installers/cashier/$INSTALLER_CASHIER"; do
    [ -s "$DIST/$f" ] || { echo "缺少产物: dist/$f"; exit 1; }
  done
fi

echo
echo "==> 完成，产物在 dist/："
ls -1 "$DIST"
