#!/usr/bin/env bash
# 下载 iPXE 引导固件到 disklessd 的 boot-dir（默认 y-server/disklessd/data/boot）。
# 用法：bash scripts/fetch-ipxe.sh [目标目录]
# 产物：undionly.kpxe（BIOS PXE 链式加载）与 ipxe.efi（x64 UEFI PXE 链式加载）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="${1:-$ROOT/y-server/disklessd/data/boot}"
mkdir -p "$DEST"

fetch() {
  local name="$1" url="$2" out="$DEST/$1"
  echo "==> 下载 $name <- $url"
  curl -fL --retry 3 --connect-timeout 10 -o "$out.part" "$url"
  mv -f "$out.part" "$out"
  ls -l "$out"
}

fetch "undionly.kpxe" "https://boot.ipxe.org/undionly.kpxe"
fetch "ipxe.efi" "https://boot.ipxe.org/x86_64-efi/ipxe.efi"

echo "完成：固件已保存到 $DEST"
echo "提示：可在 $DEST/machines.json 配置 MAC→机位映射，例如 {\"aa:bb:cc:dd:ee:ff\":\"A01\"}"
