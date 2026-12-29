#!/usr/bin/env bash
# 下载可用的无盘母盘原始磁盘镜像并放入 disklessd 的母盘目录（默认 y-server/disklessd/data/images）。
# 支持来源：
#   openwrt（默认）OpenWrt 24.10.0 x86-64 generic ext4 combined（BIOS，或 --uefi 选 UEFI）
#   ubuntu2404      Ubuntu 24.04 LTS (noble) amd64 云镜像 qcow2 → 校验 SHA-256 → 转为 raw
# 用法：bash scripts/fetch-base-image.sh [--source openwrt|ubuntu2404] [--uefi] [--name 名称] [--dest 目录] [--force]
# 原始下载文件（*.img.gz / qcow2 云镜像 / SHA256SUMS）保留在 <目标目录>/originals/，与母盘一一对应；
# 已有且 SHA-256 相符时直接复用，不重复下载。
# 环境变量：
#   OPENWRT_BASE_URL        覆盖 OpenWrt 下载源（默认官方 downloads.openwrt.org）
#   UBUNTU_IMAGE_BASE_URL   覆盖 Ubuntu 镜像下载源（默认官方 cloud-images.ubuntu.com；
#                           国内可用 https://mirrors.tuna.tsinghua.edu.cn/ubuntu-cloud-images/noble/current）
#   UBUNTU_SHA256SUMS_URL   指定 Ubuntu SHA256SUMS 地址（默认官方）
# 说明：下载的是 Linux 母盘示例；Windows 母盘需按 docs/DISKLESS-IMAGE.md 制作（scripts/build-windows-image.ps1）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="$ROOT/y-server/disklessd/data/images"
SOURCE="openwrt"
UEFI=0
FORCE=0
NAME=""

usage() {
  cat <<'EOF'
用法：bash scripts/fetch-base-image.sh [选项]
  --source 名称  下载来源：openwrt（默认）或 ubuntu2404
  --uefi         仅 openwrt：下载 UEFI（combined-efi）版本，默认 BIOS 版本
  --name 名称    母盘名称（字母数字下划线中划线，默认 openwrt-x86-64 / openwrt-x86-64-efi / ubuntu-24-04）
  --dest 目录    目标目录（默认 y-server/disklessd/data/images）
                 原始下载文件保留在 <目标目录>/originals/（gzip 包 / qcow2 云镜像 / SHA256SUMS），
                 与转换出的母盘一一对应；已有且 SHA-256 相符时直接复用，不重复下载
  --force        覆盖已存在的同名母盘（有会话占用时不要覆盖）
  -h, --help     显示帮助
环境变量：
  OPENWRT_BASE_URL       OpenWrt 镜像站（默认官方）
  UBUNTU_IMAGE_BASE_URL  Ubuntu 云镜像站（默认官方；国内可用清华镜像）
  UBUNTU_SHA256SUMS_URL  Ubuntu 校验和文件地址（默认官方）
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --source)
      [ $# -ge 2 ] || { echo "错误：--source 需要参数" >&2; exit 2; }
      SOURCE="$2"; shift 2 ;;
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

case "$SOURCE" in
  openwrt)
    OPENWRT_BASE_URL="${OPENWRT_BASE_URL:-https://downloads.openwrt.org/releases/24.10.0/targets/x86/64}"
    if [ "$UEFI" = 1 ]; then
      FILE="openwrt-24.10.0-x86-64-generic-ext4-combined-efi.img.gz"
      SHA256="b0f3ba38bd9d6274fcf7868c02704eaa2c2caee62629b22828f6543dc27d6092"
      : "${NAME:=openwrt-x86-64-efi}"
    else
      FILE="openwrt-24.10.0-x86-64-generic-ext4-combined.img.gz"
      SHA256="a873d9f2e6e667d03dd06f75ed1f1b580beb7ce4337d5a44b60911a266965fb5"
      : "${NAME:=openwrt-x86-64}"
    fi
    URL="$OPENWRT_BASE_URL/$FILE"
    ;;
  ubuntu2404)
    if [ "$UEFI" = 1 ]; then
      echo "错误：--uefi 仅适用于 --source openwrt（Ubuntu 云镜像是 BIOS+UEFI 通用 GPT 镜像）" >&2
      exit 2
    fi
    UBUNTU_IMAGE_BASE_URL="${UBUNTU_IMAGE_BASE_URL:-https://cloud-images.ubuntu.com/noble/current}"
    UBUNTU_SHA256SUMS_URL="${UBUNTU_SHA256SUMS_URL:-https://cloud-images.ubuntu.com/noble/current/SHA256SUMS}"
    FILE="noble-server-cloudimg-amd64.img"
    : "${NAME:=ubuntu-24-04}"
    URL="$UBUNTU_IMAGE_BASE_URL/$FILE"
    ;;
  *)
    echo "错误：不支持的 --source $SOURCE（可选 openwrt、ubuntu2404）" >&2
    exit 2
    ;;
esac

if ! [[ "$NAME" =~ ^[A-Za-z0-9_-]{1,64}$ ]]; then
  echo "错误：母盘名只允许字母、数字、下划线、中划线，1..64 字符：$NAME" >&2
  exit 2
fi

mkdir -p "$DEST"
ORIG_DIR="$DEST/originals"
TARGET="$DEST/$NAME.img"
if [ -e "$TARGET" ] && [ "$FORCE" != 1 ]; then
  echo "错误：母盘已存在 $TARGET（如需覆盖请加 --force，或改用 --name 新名称；有会话在用时不要覆盖）" >&2
  exit 1
fi

native_path() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -m "$1"
  else
    printf '%s\n' "$1"
  fi
}

find_python() {
  local c py
  for c in python3 python; do
    py="$(command -v "$c" 2>/dev/null)" || continue
    # 跳过 Windows 应用商店的 python3 占位别名（能 command -v 到但执行失败）
    if "$py" -c "import sys" >/dev/null 2>&1; then
      printf '%s\n' "$py"
      return 0
    fi
  done
  return 1
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    local py
    py="$(find_python)" || { echo "错误：缺少 sha256sum/shasum/python，无法校验" >&2; return 1; }
    "$py" -c 'import hashlib,sys;print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "$(native_path "$1")"
  fi
}

TMP="$(mktemp -d "$DEST/.fetch-base.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

if [ "$SOURCE" = "ubuntu2404" ]; then
  echo "==> 获取官方 SHA-256 校验和 $UBUNTU_SHA256SUMS_URL"
  curl -fsSL --retry 3 --connect-timeout 10 -o "$TMP/SHA256SUMS" "$UBUNTU_SHA256SUMS_URL"
  SHA256="$(awk -v f="$FILE" '$2==("*" f) || $2==f {print $1}' "$TMP/SHA256SUMS" | head -1)"
  if [ -z "$SHA256" ]; then
    echo "错误：在 SHA256SUMS 中找不到 $FILE" >&2
    exit 1
  fi
  mkdir -p "$ORIG_DIR"
  cp -f "$TMP/SHA256SUMS" "$ORIG_DIR/SHA256SUMS"
fi

ORIG="$ORIG_DIR/$FILE"
if [ -f "$ORIG" ] && [ "$(sha256_of "$ORIG")" = "$SHA256" ]; then
  echo "==> 复用已保留的原始镜像 $ORIG（SHA-256 通过）"
else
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
  mkdir -p "$ORIG_DIR"
  mv -f "$TMP/$FILE" "$ORIG"
fi

if [ "$SOURCE" = "ubuntu2404" ]; then
  echo "==> 转换为原始镜像 $NAME.img（qcow2 → raw）"
  if command -v qemu-img >/dev/null 2>&1; then
    qemu-img convert -f qcow2 -O raw "$ORIG" "$TMP/$NAME.img"
  else
    PY="$(find_python)" || { echo "错误：未找到 qemu-img 或 python，无法转换 qcow2" >&2; exit 1; }
    echo "    未检测到 qemu-img，使用内置转换器 scripts/qcow2-to-raw.py（$PY）"
    "$PY" "$(native_path "$ROOT/scripts/qcow2-to-raw.py")" \
      "$(native_path "$ORIG")" "$(native_path "$TMP/$NAME.img")"
  fi
else
  echo "==> 解压 $NAME.img"
  # OpenWrt 官方 .img.gz 末尾附带防病毒误报的填充字节，gzip 会报 trailing garbage 但解压数据完整。
  if ! gzip -dc "$ORIG" > "$TMP/$NAME.img" 2>"$TMP/gzip.log"; then
    if [ ! -s "$TMP/$NAME.img" ] || ! grep -q "trailing garbage" "$TMP/gzip.log"; then
      cat "$TMP/gzip.log" >&2
      exit 1
    fi
  fi
fi

SIZE="$(wc -c < "$TMP/$NAME.img" | tr -d ' ')"
if [ "$SIZE" -lt 1048576 ] || [ $((SIZE % 512)) -ne 0 ]; then
  echo "错误：输出镜像大小异常（$SIZE 字节，应为 512 的整数倍且不小于 1MiB）" >&2
  exit 1
fi
mv -f "$TMP/$NAME.img" "$TARGET"

echo "==> 完成：$TARGET（$SIZE 字节 = $(awk -v s="$SIZE" 'BEGIN{printf "%.2f", s/1073741824}') GiB）"
echo "原始下载保留：$ORIG"
echo "验证：curl --noproxy '*' http://127.0.0.1:22005/api/images | grep $NAME"
if [ "$SOURCE" = "ubuntu2404" ]; then
  echo "说明：Ubuntu 24.04 云镜像是通用基础镜像（首次启动由 cloud-init 初始化，可按需定制后再导入）；制作与使用见 docs/DISKLESS-IMAGE.md"
else
  echo "说明：OpenWrt 镜像为链路验证用 Linux 示例母盘；Windows 母盘制作见 docs/DISKLESS-IMAGE.md"
fi
