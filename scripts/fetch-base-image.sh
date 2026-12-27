#!/usr/bin/env bash
# 下载一个可用的无盘母盘原始磁盘镜像（Linux 示例，OpenWrt x86-64），校验 SHA-256 后解压到
# disklessd 的母盘目录（默认 y-server/disklessd/data/images）。
# 用法：bash scripts/fetch-base-image.sh [--uefi] [--name 名称] [--dest 目录] [--force]
# 环境变量：OPENWRT_BASE_URL 覆盖下载源（默认官方 downloads.openwrt.org，镜像加速时可用）。
# 说明：下载的是 Linux 示例母盘，用于验证「下载→导入→挂载/挂成块设备」链路；
#       Windows 母盘需按 docs/DISKLESS-IMAGE.md 用官方 ISO 在虚拟机中安装后导出 raw。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="$ROOT/y-server/disklessd/data/images"
UEFI=0
FORCE=0
NAME=""

usage() {
  cat <<'EOF'
用法：bash scripts/fetch-base-image.sh [选项]
  --uefi         下载 UEFI（combined-efi）版本，默认下载 BIOS 版本
  --name 名称    母盘名称（只允许字母数字下划线中划线，默认 openwrt-x86-64 / openwrt-x86-64-efi）
  --dest 目录    目标目录（默认 y-server/disklessd/data/images）
  --force        覆盖已存在的同名母盘（有会话占用时不要覆盖）
  -h, --help     显示帮助
环境变量 OPENWRT_BASE_URL 可指向镜像站（需保持相同文件名与内容）。
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --uefi) UEFI=1; shift ;;
    --name)
      [ $# -ge 2 ] || { echo "错误：--name 需要参数" >&2; exit 2; }
      NAME="$2"; shift 2 ;;
    --dest)
      [ $# -ge 2 ] || { echo "错误：--dest 需要参数" >&2; exit 2; }
      DEST="$2"; shift 2 ;;
    --force) FORCE=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "错误：未知参数 $1" >&2; usage >&2; exit 2 ;;
  esac
done

BASE_URL="${OPENWRT_BASE_URL:-https://downloads.openwrt.org/releases/24.10.0/targets/x86/64}"
if [ "$UEFI" = 1 ]; then
  FILE="openwrt-24.10.0-x86-64-generic-ext4-combined-efi.img.gz"
  SHA256="b0f3ba38bd9d6274fcf7868c02704eaa2c2caee62629b22828f6543dc27d6092"
  : "${NAME:=openwrt-x86-64-efi}"
else
  FILE="openwrt-24.10.0-x86-64-generic-ext4-combined.img.gz"
  SHA256="a873d9f2e6e667d03dd06f75ed1f1b580beb7ce4337d5a44b60911a266965fb5"
  : "${NAME:=openwrt-x86-64}"
fi

if ! [[ "$NAME" =~ ^[A-Za-z0-9_-]{1,64}$ ]]; then
  echo "错误：母盘名只允许字母、数字、下划线、中划线，1..64 字符：$NAME" >&2
  exit 2
fi

mkdir -p "$DEST"
TARGET="$DEST/$NAME.img"
if [ -e "$TARGET" ] && [ "$FORCE" != 1 ]; then
  echo "错误：母盘已存在 $TARGET（如需覆盖请加 --force，或改用 --name 新名称；有会话在用时不要覆盖）" >&2
  exit 1
fi

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    python -c 'import hashlib,sys;print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "$1"
  fi
}

TMP="$(mktemp -d "$DEST/.fetch-base.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

URL="$BASE_URL/$FILE"
echo "==> 下载 $FILE"
echo "    $URL"
curl -fL --retry 3 --connect-timeout 10 -o "$TMP/$FILE" "$URL"

echo "==> 校验 SHA-256"
ACTUAL="$(sha256_of "$TMP/$FILE")"
if [ "$ACTUAL" != "$SHA256" ]; then
  echo "错误：SHA-256 不匹配（期望 $SHA256，实际 $ACTUAL），已中止" >&2
  exit 1
fi
echo "    通过 $ACTUAL"

echo "==> 解压 $NAME.img"
# OpenWrt 官方 .img.gz 末尾附带防病毒误报的填充字节，gzip 会报 trailing garbage 但解压数据完整。
if ! gzip -dc "$TMP/$FILE" > "$TMP/$NAME.img" 2>"$TMP/gzip.log"; then
  if [ ! -s "$TMP/$NAME.img" ] || ! grep -q "trailing garbage" "$TMP/gzip.log"; then
    cat "$TMP/gzip.log" >&2
    exit 1
  fi
fi

SIZE="$(wc -c < "$TMP/$NAME.img" | tr -d ' ')"
if [ "$SIZE" -lt 1048576 ] || [ $((SIZE % 512)) -ne 0 ]; then
  echo "错误：解压结果异常（大小 $SIZE 字节，应为 512 的整数倍且不小于 1MiB）" >&2
  exit 1
fi
mv -f "$TMP/$NAME.img" "$TARGET"

echo "==> 完成：$TARGET（$SIZE 字节）"
echo "验证：curl --noproxy '*' http://127.0.0.1:9105/api/images | grep $NAME"
echo "说明：OpenWrt 镜像为链路验证用 Linux 示例母盘；生产 Windows 母盘制作流程见 docs/DISKLESS-IMAGE.md"
