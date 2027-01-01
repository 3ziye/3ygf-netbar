#!/usr/bin/env bash
# 批量设置除 tools/ 外全部程序/工程的版本号：同步各模块根目录 VERSION、各工程 rc/info.json 里的版本，
# 以及界面版本元数据（wails.yaml / package.json / 界面工程 rc/info.json）。
# 底层复用 scripts/version.sh（单个工程设置、列出仍用 version.sh）。
#
# 用法：
#   bash scripts/set-version.sh <版本>                # 全部非工具工程统一设为该版本，如 0.3.0
#   bash scripts/set-version.sh 工程=版本 ...         # 按工程分别设置，如 cashier=0.3.0 portal-ui=0.3.1
#   bash scripts/set-version.sh --list                # 查看当前版本
# 工程名：y-IDC portal-ui cashierd clientmgrd plugind resource-layer3d disklessd
#         c-guardian c-patcher c-diskless cashier mobile
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION_SH="$ROOT/scripts/version.sh"

usage() {
  echo "用法: bash scripts/set-version.sh <版本> | <工程>=<版本> [...] | --list" >&2
}

if [ $# -eq 0 ]; then
  usage
  exit 1
fi

case "$1" in
  -h|--help)
    usage
    exit 0
    ;;
  --list|list)
    exec bash "$VERSION_SH" list
    ;;
esac

if [ $# -eq 1 ] && [[ "$1" != *=* ]]; then
  exec bash "$VERSION_SH" set all "$1"
fi

for spec in "$@"; do
  case "$spec" in
    *=*)
      project="${spec%%=*}"
      version="${spec#*=}"
      ;;
    *)
      echo "参数格式应为 工程=版本 或直接传入统一版本号: $spec" >&2
      usage
      exit 1
      ;;
  esac
  [ -n "$project" ] && [ -n "$version" ] || { echo "参数格式错误: $spec" >&2; exit 1; }
  bash "$VERSION_SH" set "$project" "$version"
done
