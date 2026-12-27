#!/usr/bin/env bash
# Standalone e2e for disklessd. URL override: DISKLESSD_URL
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="disklessd/e2e"
URL="$DISKLESSD_URL"

rc=0
nb_require_service "$URL" "disklessd" || rc=$?
if [ "$rc" -ne 0 ]; then
  nb_summary
  exit $?
fi

if ! wait_health "$URL" "$HEALTH_WAIT"; then
  echo "  WARN: $URL/health not ready within ${HEALTH_WAIT}s; running checks anyway"
fi

check_http GET "$URL/health" 200
check_http GET "$URL/api/status" 200
check_http GET "$URL/api/images" 200
check_http GET "$URL/api/sessions" 200
check_http GET "$URL/boot/script?machine_id=E2E-PC-01" 200

# 无盘 iSCSI/PXE 引导链路（虚拟机测试依赖这些端点与字段）
HEALTH="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL/health" 2>/dev/null)"
if printf '%s' "$HEALTH" | grep -q '"iscsi"'; then
  nb_pass "health 汇报 iSCSI 目标信息"
else
  nb_fail "health 汇报 iSCSI 目标信息（缺少 iscsi 字段）"
fi
if printf '%s' "$HEALTH" | grep -q '"boot"'; then
  nb_pass "health 汇报 PXE/TFTP/HTTP 引导信息"
else
  nb_fail "health 汇报 PXE/TFTP/HTTP 引导信息（缺少 boot 字段）"
fi

BOOT="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' "$URL/boot/script?machine_id=E2E-VM-01&mac=aa:bb:cc:dd:ee:ff" 2>/dev/null)"
if [[ "$BOOT" == *"#!ipxe"* && "$BOOT" == *"set initiator-iqn iqn.2024-01.netbar:E2E-VM-01"* ]]; then
  nb_pass "iPXE 引导脚本按机位生成 initiator-iqn"
else
  nb_fail "iPXE 引导脚本按机位生成 initiator-iqn（响应：$(printf '%s' "$BOOT" | head -c 120)）"
fi
if [[ "$BOOT" == *"sanboot --no-describe iscsi:"*":0:iqn.2024-01.netbar:diskless"* ]]; then
  nb_pass "iPXE 引导脚本含 iSCSI sanboot 目标"
else
  nb_fail "iPXE 引导脚本含 iSCSI sanboot 目标（响应：$(printf '%s' "$BOOT" | head -c 120)）"
fi

nb_summary
exit $?
