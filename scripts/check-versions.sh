#!/usr/bin/env bash
# 校验各工程版本号一致性：各模块 VERSION 为唯一事实源，
# rc/info.json、wails.yaml、y-IDC/web/package.json、y-mobile/src/config.ts、y-mobile/package.json 等伴随元数据必须与之一致。
# CI（测试作业）与 make check-version 调用；修改版本统一走 scripts/version.sh / scripts/set-version.sh。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PYTHON="${PYTHON:-}"
if [ -z "$PYTHON" ]; then
  for c in python3 python; do
    if command -v "$c" >/dev/null 2>&1 && "$c" -c 'import sys' >/dev/null 2>&1; then PYTHON="$(command -v "$c")"; break; fi
  done
fi
[ -n "$PYTHON" ] || { echo "缺少 Python 3（解析 rc/info.json 与 package.json 需要）" >&2; exit 1; }

ERR=0
fail() { echo "::error::$*" >&2; ERR=$((ERR + 1)); }

json_version() {
  "$PYTHON" - "$1" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(str(json.load(f).get("version", "")).strip())
PY
}
yaml_version() { # wails.yaml 中 `  version:` 行
  sed -n -E 's/^  version:[[:space:]]*([^[:space:]]+).*/\1/p' "$1" | head -1
}
js_version() { # y-mobile/src/config.ts 中 `  version: 'x.y.z',`
  sed -n -E "s/^  version:[[:space:]]*'([^']+)'.*/\1/p" "$1" | head -1
}
check_same() { # $1 说明  $2 文件  $3 实际版本  $4 期望版本
  [ "$3" = "$4" ] || fail "$1 版本（$3）与 VERSION（$4）不一致：$2"
}

COUNT=0
while read -r proj ver dir; do
  [ -n "${proj:-}" ] || continue
  [ "$proj" = "工程" ] && continue
  COUNT=$((COUNT + 1))
  [[ "$ver" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.]+)?$ ]] || fail "$proj 版本格式非法：$ver"
  [ -f "$ROOT/$dir/VERSION" ] || { fail "$proj 缺少 $dir/VERSION"; continue; }
  rf="$(tr -d ' \r\n' < "$ROOT/$dir/VERSION")"
  [ "$rf" = "$ver" ] || fail "$proj 列表版本（$ver）与 $dir/VERSION（$rf）不一致"

  if [ -f "$ROOT/$dir/rc/info.json" ]; then
    check_same "$proj rc/info.json" "$dir/rc/info.json" "$(json_version "$ROOT/$dir/rc/info.json")" "$ver"
  fi

  case "$proj" in
    y-IDC)
      check_same "y-IDC web/package.json" "y-IDC/web/package.json" \
        "$(json_version "$ROOT/y-IDC/web/package.json")" "$ver" ;;
    portal-ui)
      check_same "portal-ui wails.yaml" "y-server/portal-ui/wails.yaml" \
        "$(yaml_version "$ROOT/y-server/portal-ui/wails.yaml")" "$ver" ;;
    c-guardian)
      check_same "c-ui wails.yaml" "y-client/nbclient/c-ui/wails.yaml" \
        "$(yaml_version "$ROOT/y-client/nbclient/c-ui/wails.yaml")" "$ver" ;;
    cashier)
      check_same "cashier-ui wails.yaml" "y-client/cashier/ui/wails.yaml" \
        "$(yaml_version "$ROOT/y-client/cashier/ui/wails.yaml")" "$ver" ;;
    mobile)
      check_same "y-mobile src/config.ts" "y-mobile/src/config.ts" \
        "$(js_version "$ROOT/y-mobile/src/config.ts")" "$ver"
      check_same "y-mobile package.json" "y-mobile/package.json" \
        "$(json_version "$ROOT/y-mobile/package.json")" "$ver"
      if [ -f "$ROOT/y-mobile/android/app/build.gradle" ]; then
        check_same "y-mobile android versionName" "y-mobile/android/app/build.gradle" \
          "$(sed -n -E 's/.*versionName[[:space:]]+"([^"]+)".*/\1/p' "$ROOT/y-mobile/android/app/build.gradle" | head -1)" "$ver"
      fi
      [ -f "$ROOT/y-mobile/src/app.config.ts" ] || fail "y-mobile 缺少 src/app.config.ts"
      [ -f "$ROOT/y-mobile/project.config.json" ] || fail "y-mobile 缺少 project.config.json" ;;
  esac
done < <(bash "$ROOT/scripts/version.sh" list)

[ "$COUNT" -ge 12 ] || fail "version.sh list 输出工程数异常：$COUNT"
if [ "$ERR" -ne 0 ]; then
  echo "版本校验失败：$ERR 项" >&2
  exit 1
fi
echo "版本校验通过：$COUNT 个工程（VERSION / rc/info.json / wails.yaml / package.json / config.ts）"
