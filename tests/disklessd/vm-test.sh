#!/usr/bin/env bash
# QEMU 虚拟机测试：验证 disklessd 的无盘启动链路。
#
# 默认（探针模式）：
#   自建最小 512 字节引导探针镜像，启动临时 disklessd（iSCSI target），
#   用 QEMU 作为 iSCSI 发起端直接挂载 disklessd 的 LUN 0 并启动，校验：
#   - 虚拟机固件读取 iSCSI 磁盘并执行引导扇区（debugcon 标记 + 退出码 33）
#   - iSCSI 发起端 IQN 自动映射为机位会话（两个机位得到两个独立会话）
#   - HTTP /api/sessions 可见会话，秒级还原后 dirty_chunks 为 0
#
# 真实母盘模式（--image <name>）：
#   直接使用 $DATA_ROOT/images/<name>.img（默认 y-server/disklessd/data），
#   QEMU 从 disklessd 的 iSCSI 目标启动该母盘，等待串口日志匹配启动特征
#   （--expect，默认 Linux 内核/GRUB 输出），并校验机位会话自动创建与还原。
#
# 用法：
#   bash tests/disklessd/vm-test.sh [选项]
#   bash tests/disklessd/vm-test.sh --image ubuntu-24-04 --firmware bios
#   bash tests/disklessd/vm-test.sh --check
#
# 选项：
#   --image <name>       使用已有母盘启动真实系统（默认生成探针镜像）
#   --firmware bios|uefi 虚拟机固件（默认 bios；uefi 需要 OVMF 的 CODE 与配套 VARS）
#   --transport auto|iscsi|nbd  QEMU 连接 disklessd 的方式（默认 auto：QEMU 支持
#                        libiscsi 直连；Windows 官方 QEMU 无 iSCSI 驱动时自动改用
#                        nbdproxy：以 iSCSI 发起端登录 disklessd，经内置 NBD 给 QEMU）
#   --accel <加速器>     QEMU -accel 值（默认 tcg；Windows 可试 whpx，Linux kvm）
#   --memory <MB>        虚拟机内存（默认 1024；Windows 11 建议 4096）
#   --cpu <模型>         QEMU -cpu 值（默认空：真实母盘+Tcg 自动用 max，Windows 11 需要 SSE4.2/POPCNT）
#   --timeout <秒>       单次虚拟机启动超时（默认 60）
#   --machine-id <id>    探针模式首个机位（默认 VM-PC-01，第二机位追加 -B）
#   --expect <正则>      真实母盘模式的串口启动日志匹配（grep -E）
#   --boot-seconds <秒>  真实母盘无串口日志时（如 Windows）：改为确认 QEMU 持续运行 N 秒
#                       且无引导错误（0=按 --expect 匹配串口）
#   --disk-bus virtio|sata  真实母盘磁盘控制器（默认 virtio；Windows 母盘用 sata：
#                       Windows 自带 AHCI 驱动，没有 VirtIO 块驱动，用 virtio 会在内核阶段退出）
#   --data-dir <目录>    母盘所在数据目录（默认 y-server/disklessd/data）
#   --port-http <端口>   临时 disklessd HTTP 端口（默认 27305）
#   --port-iscsi <端口>  临时 disklessd iSCSI 端口（默认 27360）
#   --keep               结束后保留临时目录（日志、配置、探针镜像）
#   --check              仅预检并打印环境状态（就绪退出 0，缺项退出 2）
#   -h, --help           显示帮助
#
# 环境变量：QEMU（qemu-system-x86_64 路径）、OVMF_CODE / OVMF_VARS（UEFI 固件
#           与变量模板路径）、VM_TEST_DATA（默认数据目录）、VM_TEST_ACCEL（默认加速器）。
#
# 未安装 QEMU 时按 tests/common.sh 约定记 SKIP 并退出 0。
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="disklessd/vm"

IMAGE_NAME=""
FIRMWARE="bios"
ACCEL="${VM_TEST_ACCEL:-tcg}"
TIMEOUT=60
MACHINE_ID="${VM_TEST_MACHINE_ID:-VM-PC-01}"
EXPECT='Linux version|Booting Linux|Welcome to GRUB|Welcome to|OpenWrt|iPXE'
BOOT_SECONDS=0
DATA_ROOT="${VM_TEST_DATA:-$ROOT/y-server/disklessd/data}"
HTTP_PORT="${VM_TEST_PORT_HTTP:-27305}"
ISCSI_PORT="${VM_TEST_PORT_ISCSI:-27360}"
KEEP=0
CHECK_ONLY=0
TRANSPORT="auto"
DISK_BUS="virtio"
MEMORY=1024
CPU_MODEL=""

usage() {
  sed -n '2,/^set -u/p' "${BASH_SOURCE[0]}" | sed '$d' | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
  case "$1" in
    --image) [ $# -ge 2 ] || { echo "缺少 --image 参数" >&2; exit 2; }; IMAGE_NAME="$2"; shift 2 ;;
    --firmware) [ $# -ge 2 ] || { echo "缺少 --firmware 参数" >&2; exit 2; }; FIRMWARE="$2"; shift 2 ;;
    --transport) [ $# -ge 2 ] || { echo "缺少 --transport 参数" >&2; exit 2; }; TRANSPORT="$2"; shift 2 ;;
    --accel) [ $# -ge 2 ] || { echo "缺少 --accel 参数" >&2; exit 2; }; ACCEL="$2"; shift 2 ;;
    --timeout) [ $# -ge 2 ] || { echo "缺少 --timeout 参数" >&2; exit 2; }; TIMEOUT="$2"; shift 2 ;;
    --machine-id) [ $# -ge 2 ] || { echo "缺少 --machine-id 参数" >&2; exit 2; }; MACHINE_ID="$2"; shift 2 ;;
    --expect) [ $# -ge 2 ] || { echo "缺少 --expect 参数" >&2; exit 2; }; EXPECT="$2"; shift 2 ;;
    --boot-seconds) [ $# -ge 2 ] || { echo "缺少 --boot-seconds 参数" >&2; exit 2; }; BOOT_SECONDS="$2"; shift 2 ;;
    --disk-bus) [ $# -ge 2 ] || { echo "缺少 --disk-bus 参数" >&2; exit 2; }; DISK_BUS="$2"; shift 2 ;;
    --memory) [ $# -ge 2 ] || { echo "缺少 --memory 参数" >&2; exit 2; }; MEMORY="$2"; shift 2 ;;
    --cpu) [ $# -ge 2 ] || { echo "缺少 --cpu 参数" >&2; exit 2; }; CPU_MODEL="$2"; shift 2 ;;
    --data-dir) [ $# -ge 2 ] || { echo "缺少 --data-dir 参数" >&2; exit 2; }; DATA_ROOT="$2"; shift 2 ;;
    --port-http) [ $# -ge 2 ] || { echo "缺少 --port-http 参数" >&2; exit 2; }; HTTP_PORT="$2"; shift 2 ;;
    --port-iscsi) [ $# -ge 2 ] || { echo "缺少 --port-iscsi 参数" >&2; exit 2; }; ISCSI_PORT="$2"; shift 2 ;;
    --keep) KEEP=1; shift ;;
    --check) CHECK_ONLY=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数：$1（--help 查看用法）" >&2; exit 2 ;;
  esac
done

case "$FIRMWARE" in
  bios|uefi) ;;
  *) echo "--firmware 只支持 bios 或 uefi：$FIRMWARE" >&2; exit 2 ;;
esac
case "$TRANSPORT" in
  auto|iscsi|nbd) ;;
  *) echo "--transport 只支持 auto / iscsi / nbd：$TRANSPORT" >&2; exit 2 ;;
esac
case "$DISK_BUS" in
  virtio|sata) ;;
  *) echo "--disk-bus 只支持 virtio / sata：$DISK_BUS" >&2; exit 2 ;;
esac
PROBE_MODE=1
[ -n "$IMAGE_NAME" ] && PROBE_MODE=0
case "$TIMEOUT" in
  ''|*[!0-9]*) echo "--timeout 必须是正整数：$TIMEOUT" >&2; exit 2 ;;
esac
case "$BOOT_SECONDS" in
  ''|*[!0-9]*) echo "--boot-seconds 必须是非负整数：$BOOT_SECONDS" >&2; exit 2 ;;
esac
case "$MEMORY" in
  ''|*[!0-9]*) echo "--memory 必须是正整数（MB）：$MEMORY" >&2; exit 2 ;;
esac
# 真实母盘 + TCG 默认用 max CPU（qemu64 缺 SSE4.2/POPCNT，Windows 11 会引导失败）
if [ -z "$CPU_MODEL" ] && [ "$PROBE_MODE" = "0" ] && [ "$ACCEL" = "tcg" ]; then
  CPU_MODEL="max"
fi
case "$HTTP_PORT" in ''|*[!0-9]*) echo "--port-http 必须是数字：$HTTP_PORT" >&2; exit 2 ;; esac
case "$ISCSI_PORT" in ''|*[!0-9]*) echo "--port-iscsi 必须是数字：$ISCSI_PORT" >&2; exit 2 ;; esac

EXE=""
case "$(uname -s 2>/dev/null)" in
  MINGW*|MSYS*|CYGWIN*) EXE=".exe" ;;
esac

native_path() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -m "$1" 2>/dev/null || printf '%s' "$1"
  else
    printf '%s' "$1"
  fi
}

# ---- 定位 QEMU / OVMF / python ----
QEMU_BIN="${QEMU:-}"
if [ -n "$QEMU_BIN" ]; then
  command -v "$QEMU_BIN" >/dev/null 2>&1 || QEMU_BIN="$(command -v "$QEMU_BIN" 2>/dev/null || true)"
else
  for c in qemu-system-x86_64 qemu-system-x86_64.exe \
           "/c/Program Files/qemu/qemu-system-x86_64.exe" \
           "/c/Program Files (x86)/qemu/qemu-system-x86_64.exe"; do
    if command -v "$c" >/dev/null 2>&1; then QEMU_BIN="$(command -v "$c")"; break; fi
  done
fi

OVMF_CODE_FILE=""
OVMF_VARS_FILE=""
ovmf_vars_from_code() { # <code_path>：按常见命名推导配套 VARS 模板
  local code="$1" d base v=""
  d="$(dirname "$code")"
  base="$(basename "$code")"
  case "$base" in
    *CODE*) v="$d/$(printf '%s' "$base" | sed 's/CODE/VARS/')" ;;
    edk2-x86_64-code.fd) v="$d/edk2-x86_64-vars.fd" ;;
    edk2-x86_64-secure-code.fd) v="$d/edk2-i386-vars.fd" ;;
    ovmf-x86_64-code.bin) v="$d/ovmf-x86_64-vars.bin" ;;
  esac
  if [ -n "$v" ] && [ -f "$v" ]; then printf '%s\n' "$v"; fi
}
if [ "$FIRMWARE" = "uefi" ]; then
  ovmf_candidates=()
  [ -n "${OVMF_CODE:-}" ] && ovmf_candidates+=("$OVMF_CODE")
  if [ -n "${LOCALAPPDATA:-}" ]; then
    ovmf_candidates+=("$(printf '%s' "$LOCALAPPDATA" | sed 's#\\#/#g')/netbar/ovmf/OVMF_CODE_4M.fd")
  fi
  ovmf_candidates+=(
    "$HOME/.local/share/netbar/ovmf/OVMF_CODE_4M.fd"
    /usr/share/OVMF/OVMF_CODE_4M.fd
    /usr/share/OVMF/OVMF_CODE.fd
    /usr/share/ovmf/OVMF_CODE.fd
    /usr/share/edk2/x64/OVMF_CODE.4m.fd
    /usr/share/edk2/x64/OVMF_CODE.fd
    /usr/share/edk2-ovmf/x64/OVMF_CODE.fd
    /usr/share/qemu/ovmf-x86_64-code.bin
    /usr/local/share/ovmf/OVMF_CODE.fd
    /opt/homebrew/share/qemu/edk2-x86_64-code.fd
  )
  if [ -n "$QEMU_BIN" ]; then
    qdir="$(dirname "$QEMU_BIN")"
    ovmf_candidates+=(
      "$qdir/share/OVMF/OVMF_CODE_4M.fd"
      "$qdir/share/OVMF/OVMF_CODE.fd"
      "$qdir/../share/OVMF/OVMF_CODE_4M.fd"
      "$qdir/../share/OVMF/OVMF_CODE.fd"
      "$qdir/share/edk2-x86_64-code.fd"
      "$qdir/../share/qemu/edk2-x86_64-code.fd"
    )
  fi
  ovmf_first_code=""
  for c in "${ovmf_candidates[@]}"; do
    [ -n "$c" ] && [ -f "$c" ] || continue
    [ -n "$ovmf_first_code" ] || ovmf_first_code="$c"
    v="${OVMF_VARS:-}"
    [ -n "$v" ] || v="$(ovmf_vars_from_code "$c")"
    if [ -n "$v" ] && [ -f "$v" ]; then
      OVMF_CODE_FILE="$c"
      OVMF_VARS_FILE="$v"
      break
    fi
  done
  if [ -z "$OVMF_CODE_FILE" ] && [ -n "$ovmf_first_code" ]; then
    OVMF_CODE_FILE="$ovmf_first_code"
    OVMF_VARS_FILE="${OVMF_VARS:-}"
  fi
fi

qemu_iscsi_supported() {
  local img="" c out
  [ -n "$QEMU_BIN" ] || return 1
  for c in qemu-img qemu-img.exe \
           "$(dirname "$QEMU_BIN")/qemu-img.exe" \
           "$(dirname "$QEMU_BIN")/qemu-img"; do
    if command -v "$c" >/dev/null 2>&1; then img="$(command -v "$c")"; break; fi
  done
  [ -n "$img" ] || return 1
  out="$("$img" info 'iscsi://127.0.0.1:1/iqn.2024-01.netbar:diskless/0' 2>&1 || true)"
  case "$out" in
    *"Unknown protocol"*|*"Unknown driver"*) return 1 ;;
  esac
  return 0
}

TRANSPORT_MODE="nbd"
if [ "$TRANSPORT" = "iscsi" ]; then
  qemu_iscsi_supported && TRANSPORT_MODE="iscsi"
elif [ "$TRANSPORT" = "auto" ]; then
  if qemu_iscsi_supported; then TRANSPORT_MODE="iscsi"; fi
fi
if [ "$TRANSPORT_MODE" = "iscsi" ]; then
  TRANSPORT_LABEL="iSCSI 直连（QEMU driver=iscsi）"
else
  TRANSPORT_LABEL="NBD 适配（nbdproxy 以 iSCSI 发起端登录 disklessd，QEMU 用内置 NBD 客户端）"
fi

PY=""
for c in python python3; do
  p="$(command -v "$c" 2>/dev/null)" || continue
  case "$p" in *WindowsApps*) continue ;; esac
  if "$p" -c "import sys" >/dev/null 2>&1; then PY="$p"; break; fi
done

GO_BIN="$(command -v go 2>/dev/null || true)"
REAL_IMAGE_FILE="$DATA_ROOT/images/$IMAGE_NAME.img"
REAL_IMAGE_SIZE=""
[ -n "$IMAGE_NAME" ] && [ -f "$REAL_IMAGE_FILE" ] && REAL_IMAGE_SIZE="$(wc -c < "$REAL_IMAGE_FILE" | tr -d ' ')"

# ---- 预检 ----
if [ "$CHECK_ONLY" = "1" ]; then
  rc=0
  if [ -n "$QEMU_BIN" ]; then echo "[OK] QEMU: $QEMU_BIN"; else echo "[MISSING] QEMU: 未找到 qemu-system-x86_64（Windows 可 winget install SoftwareFreedomConservancy.QEMU）"; rc=2; fi
  if [ "$FIRMWARE" = "uefi" ]; then
    if [ -n "$OVMF_CODE_FILE" ] && [ -n "$OVMF_VARS_FILE" ]; then
      echo "[OK] OVMF: code=$OVMF_CODE_FILE vars=$OVMF_VARS_FILE"
    elif [ -n "$OVMF_CODE_FILE" ]; then
      echo "[MISSING] OVMF VARS: 找到 code=$OVMF_CODE_FILE 但缺少配套 VARS 模板（设置 OVMF_VARS 或放置 OVMF_VARS_4M.fd）"; rc=2
    else
      echo "[MISSING] OVMF: 未找到 UEFI 固件（设置 OVMF_CODE/OVMF_VARS 或安装 ovmf/edk2）"; rc=2
    fi
  else
    echo "[OK] 固件模式: BIOS（SeaBIOS）"
  fi
  if [ -n "$GO_BIN" ]; then echo "[OK] Go: $GO_BIN"; else echo "[MISSING] Go: 需要 go 构建 disklessd/vmprobe"; rc=2; fi
  if [ "$TRANSPORT" = "iscsi" ] && [ "$TRANSPORT_MODE" != "iscsi" ]; then
    echo "[MISSING] 传输方式: 当前 QEMU 不支持 iSCSI 块驱动（driver=iscsi 未知），请改用 --transport nbd 或 auto"
    rc=2
  else
    echo "[OK] 虚拟磁盘传输: $TRANSPORT_LABEL"
  fi
  if [ -n "$IMAGE_NAME" ]; then
    if [ -n "$REAL_IMAGE_SIZE" ]; then echo "[OK] 母盘: $REAL_IMAGE_FILE（$REAL_IMAGE_SIZE 字节）"; else echo "[MISSING] 母盘: $REAL_IMAGE_FILE（先运行 scripts/fetch-base-image.sh 或导入母盘）"; rc=2; fi
  else
    echo "[OK] 探针模式: 运行时生成 1 MiB 引导探针镜像"
  fi
  if [ -n "$PY" ]; then echo "[OK] Python: $PY（会话 JSON 断言）"; else echo "[WARN] Python: 未找到，会话 JSON 断言将跳过"; fi
  exit "$rc"
fi

if [ -z "$QEMU_BIN" ]; then
  nb_skip "QEMU 未安装（qemu-system-x86_64 不在 PATH）；跳过虚拟机测试（安装方法见 docs/DISKLESS-VM-TEST.md）"
  nb_summary
  exit $?
fi
if [ "$FIRMWARE" = "uefi" ] && { [ -z "$OVMF_CODE_FILE" ] || [ -z "$OVMF_VARS_FILE" ]; }; then
  nb_skip "缺少 UEFI 固件 OVMF（需 OVMF_CODE 与配套 OVMF_VARS；安装 ovmf/edk2 或设置环境变量）；跳过 UEFI 虚拟机测试"
  nb_summary
  exit $?
fi
if [ -z "$GO_BIN" ]; then
  nb_skip "未找到 go，无法构建 disklessd/vmprobe"
  nb_summary
  exit $?
fi
if [ "$TRANSPORT" = "iscsi" ] && [ "$TRANSPORT_MODE" != "iscsi" ]; then
  nb_fail "当前 QEMU 不支持 iSCSI 块驱动（driver=iscsi 未知）；请改用 --transport auto 或 nbd"
  nb_summary
  exit 1
fi
if [ -n "$IMAGE_NAME" ] && [ ! -f "$REAL_IMAGE_FILE" ]; then
  nb_fail "母盘不存在：$REAL_IMAGE_FILE（先运行 scripts/fetch-base-image.sh 或导入母盘）"
  nb_summary
  exit 1
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/nb-vmtest.XXXXXX")" || { nb_fail "创建临时目录失败"; nb_summary; exit 1; }
LOGS="$WORK/logs"
mkdir -p "$LOGS" || { nb_fail "创建日志目录失败"; nb_summary; exit 1; }

DPID=""
NPIDS=""
DATA_RUNTIME=""
BEFORE_IDS=""
SESSIONS_TO_CLEAN=""

cleanup() {
  # 真实母盘模式复用仓库 data 目录：只删除本次新产生的会话，不动既有会话。
  # 必须先于停服执行，否则会话已无法通过 API 删除。
  if [ -n "$SESSIONS_TO_CLEAN" ]; then
    for sid in $SESSIONS_TO_CLEAN; do
      curl -s -m 5 --noproxy '*' -X DELETE "$HTTP_BASE/api/session/$sid" >/dev/null 2>&1
    done
  fi
  for p in $NPIDS; do
    kill "$p" 2>/dev/null
    wait "$p" 2>/dev/null
  done
  if [ -n "$DPID" ] && kill -0 "$DPID" 2>/dev/null; then
    kill "$DPID" 2>/dev/null
    wait "$DPID" 2>/dev/null
  fi
  if [ "${KEEP:-0}" = "1" ]; then
    echo "  INFO 保留测试目录：$WORK（日志：$LOGS）"
  else
    case "$WORK" in
      *nb-vmtest.*) rm -rf "$WORK" ;;
    esac
  fi
}
trap cleanup EXIT

api_get() { curl -s -m 5 --noproxy '*' "$HTTP_BASE$1"; }

session_query() {
  "$PY" -c 'import json,sys
try:
    d = json.load(sys.stdin)
except Exception:
    sys.exit(1)
mid, field = sys.argv[1], sys.argv[2]
for s in d.get("sessions") or []:
    if s.get("machine_id") == mid:
        v = s.get(field, "")
        print("" if v is None else v)
        break' "$1" "$2"
}

session_field() { # <machine_id> <field> <sessions_json>
  [ -n "$PY" ] || return 0
  printf '%s' "$3" | session_query "$1" "$2" 2>/dev/null
}

all_session_ids() {
  [ -n "$PY" ] || return 0
  printf '%s' "$1" | "$PY" -c 'import json,sys
try:
    d = json.load(sys.stdin)
    print(" ".join(str(s.get("id","")) for s in d.get("sessions") or []))
except Exception:
    pass' 2>/dev/null
}

# ---- 构建临时二进制与准备数据目录 ----
if ! (cd "$ROOT/y-server/disklessd" && "$GO_BIN" build -o "$WORK/disklessd-vmtest$EXE" ./cmd/disklessd) >"$LOGS/build-disklessd.log" 2>&1; then
  nb_fail "构建 disklessd 失败：$(tail -n 3 "$LOGS/build-disklessd.log" 2>/dev/null | tr '\n' ' ')"
  nb_summary
  exit 1
fi
if [ "$TRANSPORT_MODE" = "nbd" ]; then
  if ! (cd "$ROOT/y-server/disklessd" && "$GO_BIN" build -o "$WORK/nbdproxy$EXE" ./cmd/nbdproxy) >"$LOGS/build-nbdproxy.log" 2>&1; then
    nb_fail "构建 nbdproxy 失败：$(tail -n 3 "$LOGS/build-nbdproxy.log" 2>/dev/null | tr '\n' ' ')"
    nb_summary
    exit 1
  fi
fi

if [ -n "$IMAGE_NAME" ]; then
  DATA_RUNTIME="$DATA_ROOT"
  mode_label="真实母盘 $IMAGE_NAME"
else
  IMAGE_NAME="vm-probe"
  DATA_RUNTIME="$WORK/data"
  mkdir -p "$DATA_RUNTIME/images" "$DATA_RUNTIME/sessions" "$WORK/boot"
  if ! (cd "$ROOT/y-server/disklessd" && "$GO_BIN" build -o "$WORK/vmprobe$EXE" ./cmd/vmprobe) >"$LOGS/build-vmprobe.log" 2>&1; then
    nb_fail "构建 vmprobe 失败：$(tail -n 3 "$LOGS/build-vmprobe.log" 2>/dev/null | tr '\n' ' ')"
    nb_summary
    exit 1
  fi
  if ! "$WORK/vmprobe$EXE" -out "$(native_path "$DATA_RUNTIME/images/$IMAGE_NAME.img")" >"$LOGS/vmprobe.log" 2>&1; then
    nb_fail "生成探针镜像失败：$(tail -n 3 "$LOGS/vmprobe.log" 2>/dev/null | tr '\n' ' ')"
    nb_summary
    exit 1
  fi
  mode_label="引导探针（$IMAGE_NAME）"
fi

BOOT_DIR="${DATA_RUNTIME%/}/boot"
if [ -n "$IMAGE_NAME" ] && [ ! -d "$BOOT_DIR" ]; then
  mkdir -p "$WORK/boot"
  BOOT_DIR="$WORK/boot"
fi

CFG="$WORK/disklessd-vmtest.json"
cat > "$CFG" <<JSON
{"addr":"127.0.0.1:$HTTP_PORT","portal":"http://127.0.0.1:1","data":"$(native_path "$DATA_RUNTIME")","chunk":4,"strict-auth":false,"iscsi-addr":"127.0.0.1:$ISCSI_PORT","iscsi-iqn":"iqn.2024-01.netbar:diskless","iscsi-initiator-prefix":"iqn.2024-01.netbar:","iscsi-image":"$IMAGE_NAME","iscsi-chap-user":"","iscsi-chap-secret":"","pxe-addr":"","tftp-addr":"","boot-dir":"$(native_path "$BOOT_DIR")","boot-http":"http://127.0.0.1:$HTTP_PORT","boot-bios-file":"undionly.kpxe","boot-efi-file":"ipxe.efi","boot-machine-prefix":"PXE-"}
JSON

"$WORK/disklessd-vmtest$EXE" -config "$(native_path "$CFG")" >"$LOGS/disklessd.log" 2>&1 &
DPID=$!
HTTP_BASE="http://127.0.0.1:$HTTP_PORT"

ready=0
for _ in $(seq 1 50); do
  if curl -s -m 1 --noproxy '*' "$HTTP_BASE/health" 2>/dev/null | grep -q '"ok":true'; then ready=1; break; fi
  kill -0 "$DPID" 2>/dev/null || break
  sleep 0.2
done
if [ "$ready" != "1" ]; then
  nb_fail "临时 disklessd 启动失败（$HTTP_BASE/health 不可用）"
  tail -n 5 "$LOGS/disklessd.log" 2>/dev/null | sed 's/^/    /'
  nb_summary
  exit 1
fi
nb_pass "临时 disklessd 已启动（HTTP :$HTTP_PORT / iSCSI :$ISCSI_PORT，模式：$mode_label）"
sleep 0.3

HEALTH_JSON="$(api_get /health)"
if [ -n "$PY" ]; then
  ISC_ENABLED="$(printf '%s' "$HEALTH_JSON" | "$PY" -c 'import json,sys
try:
    d=json.load(sys.stdin); print(1 if d.get("iscsi",{}).get("enabled") else 0)
except Exception: print(0)' 2>/dev/null)"
  [ "$ISC_ENABLED" = "1" ] && nb_pass "/health 报告 iSCSI 目标已启用" || nb_fail "/health 报告 iSCSI 目标已启用"
fi
# 真实母盘模式复用仓库 data 目录：记录已有会话，测试结束后只清理本次新增的会话。
if [ "$PROBE_MODE" = "0" ] && [ -n "$PY" ]; then
  BEFORE_IDS="$(all_session_ids "$(api_get /api/sessions)")"
fi

run_vm() { # <machine_id> <probe|real>
  local mid="$1" mode="$2"
  local dbg="$LOGS/debug-$mid.log"
  local ser="$LOGS/serial-$mid.log"
  local qlog="$LOGS/qemu-$mid.log"
  : > "$dbg"
  : > "$ser"
  local npid="" nbd_addr="$LOGS/nbd-$mid.addr" nbd_log="$LOGS/nbd-$mid.log"
  local blockdev
  if [ "$TRANSPORT_MODE" = "nbd" ]; then
    rm -f "$nbd_addr"
    "$WORK/nbdproxy$EXE" -addr 127.0.0.1:0 -portal "127.0.0.1:$ISCSI_PORT" \
      -target "iqn.2024-01.netbar:diskless" -initiator "iqn.2024-01.netbar:$mid" \
      -addr-file "$(native_path "$nbd_addr")" >"$nbd_log" 2>&1 &
    npid=$!
    NPIDS="$NPIDS $npid"
    local nw=0
    while [ ! -s "$nbd_addr" ] && [ "$nw" -lt 50 ]; do
      kill -0 "$npid" 2>/dev/null || break
      sleep 0.1
      nw=$((nw + 1))
    done
    if [ ! -s "$nbd_addr" ]; then
      echo "nbdproxy 启动失败：$(tail -n 2 "$nbd_log" 2>/dev/null | tr '\n' ' ')" > "$qlog"
      kill "$npid" 2>/dev/null
      wait "$npid" 2>/dev/null
      LAST_QRC="nbd-error"
      return
    fi
    local nbd_port
    nbd_port="$(tr -d '\r\n' < "$nbd_addr" | sed 's/.*://')"
    blockdev="$(printf '{"driver":"nbd","node-name":"vmdisk","server":{"type":"inet","host":"127.0.0.1","port":"%s"},"export":"vmdisk"}' "$nbd_port")"
  else
    blockdev="$(printf '{"driver":"iscsi","node-name":"vmdisk","transport":"tcp","portal":"127.0.0.1:%s","target":"iqn.2024-01.netbar:diskless","lun":0,"initiator-name":"iqn.2024-01.netbar:%s"}' "$ISCSI_PORT" "$mid")"
  fi
  local args=(
    -name "netbar-vm-$mid"
    -machine pc
    -accel "$ACCEL"
    -m "$MEMORY"
    -smp 2
    -display none
    -no-reboot
    -chardev "file,id=dbg,path=$(native_path "$dbg")"
    -device isa-debugcon,iobase=0xe9,chardev=dbg
    -device isa-debug-exit,iobase=0xf4,iosize=0x04
    -serial "file:$(native_path "$ser")"
    -blockdev "$blockdev"
    -boot order=c
  )
  if [ -n "$CPU_MODEL" ]; then
    args+=( -cpu "$CPU_MODEL" )
  fi
  if [ "$DISK_BUS" = "sata" ]; then
    # Windows 内置 AHCI 驱动（storahci），无 VirtIO 块驱动；用 ICH9 AHCI 控制器挂盘。
    args+=( -device ich9-ahci,id=sata -device ide-hd,drive=vmdisk,bus=sata.0,bootindex=0 )
  else
    args+=( -device virtio-blk-pci,drive=vmdisk,bootindex=0 )
  fi
  if [ "$FIRMWARE" = "uefi" ]; then
    local ovmf_vars_copy="$WORK/ovmf-vars-$mid.fd"
    if ! cp "$OVMF_VARS_FILE" "$ovmf_vars_copy" 2>"$qlog"; then
      LAST_QRC="ovmf-error"
      return
    fi
    args+=(
      -drive "if=pflash,unit=0,format=raw,readonly=on,file=$(native_path "$OVMF_CODE_FILE")"
      -drive "if=pflash,unit=1,format=raw,file=$(native_path "$ovmf_vars_copy")"
    )
  fi
  MSYS2_ARG_CONV_EXCL='*' "$QEMU_BIN" "${args[@]}" >"$qlog" 2>&1 &
  local qpid=$!
  local waited=0 i=0 rc="" timedout=0
  if [ "$mode" = "probe" ]; then
    while [ "$waited" -lt $((TIMEOUT * 10)) ]; do
      grep -q "$MARKER" "$dbg" 2>/dev/null && break
      kill -0 "$qpid" 2>/dev/null || break
      sleep 0.1
      waited=$((waited + 1))
    done
    # 给 QEMU 一点时间执行 isa-debug-exit 退出。
    for i in 1 2 3 4 5 6 7 8 9 10; do
      kill -0 "$qpid" 2>/dev/null || break
      sleep 0.1
    done
    if kill -0 "$qpid" 2>/dev/null; then
      kill "$qpid" 2>/dev/null
      timedout=1
    fi
    wait "$qpid" 2>/dev/null
    rc=$?
    if [ "$timedout" = "1" ]; then
      LAST_QRC="timeout"
    else
      LAST_QRC="$rc"
    fi
  else
    if [ "$BOOT_SECONDS" -gt 0 ]; then
      while [ "$waited" -lt $((BOOT_SECONDS * 10)) ]; do
        kill -0 "$qpid" 2>/dev/null || break
        sleep 0.1
        waited=$((waited + 1))
      done
      if kill -0 "$qpid" 2>/dev/null; then
        if grep -Eiq "No bootable device|Boot Failed|INACCESSIBLE_BOOT_DEVICE" "$ser" "$qlog" 2>/dev/null; then
          LAST_QRC="boot-error"
        else
          LAST_QRC="alive"
        fi
      else
        LAST_QRC="exited"
      fi
    else
      while [ "$waited" -lt $((TIMEOUT * 10)) ]; do
        if grep -Eq "$EXPECT" "$ser" 2>/dev/null; then break; fi
        kill -0 "$qpid" 2>/dev/null || break
        sleep 0.1
        waited=$((waited + 1))
      done
      if grep -Eq "$EXPECT" "$ser" 2>/dev/null; then
        LAST_QRC="matched"
      elif kill -0 "$qpid" 2>/dev/null; then
        LAST_QRC="timeout"
      else
        LAST_QRC="exited"
      fi
    fi
    kill "$qpid" 2>/dev/null
    wait "$qpid" 2>/dev/null
  fi
  if [ -n "$npid" ]; then
    kill "$npid" 2>/dev/null
    wait "$npid" 2>/dev/null
  fi
}

MARKER="NETBAR-DISKLESS-BOOT-OK"

if [ "$PROBE_MODE" = "1" ]; then
  # ---- 探针模式：两个机位依次启动，验证独立会话 ----
  MID2="${MACHINE_ID}-B"
  for mid in "$MACHINE_ID" "$MID2"; do
    run_vm "$mid" probe
    dbg="$LOGS/debug-$mid.log"
    if grep -q "$MARKER" "$dbg" 2>/dev/null; then
      nb_pass "虚拟机 $mid 经 iSCSI 启动并输出探针标记（$MARKER）"
    else
      nb_fail "虚拟机 $mid 未输出探针标记（QEMU 状态=$LAST_QRC）"
      echo "    debug: $(tr -d '\r\n' < "$dbg" 2>/dev/null | head -c 120)"
      echo "    qemu:  $(tail -n 2 "$LOGS/qemu-$mid.log" 2>/dev/null | tr '\n' ' ' | head -c 200)"
    fi
    if [ "$LAST_QRC" = "33" ]; then
      nb_pass "虚拟机 $mid 触发 isa-debug-exit 退出码 33"
    else
      nb_fail "虚拟机 $mid 退出码应为 33，实际 $LAST_QRC"
      echo "    qemu:  $(tail -n 2 "$LOGS/qemu-$mid.log" 2>/dev/null | tr '\n' ' ' | head -c 200)"
    fi
  done

  SESS_JSON="$(api_get /api/sessions)"
  MID1_SID="$(session_field "$MACHINE_ID" id "$SESS_JSON")"
  MID2_SID="$(session_field "$MID2" id "$SESS_JSON")"
  MID1_IMG="$(session_field "$MACHINE_ID" image "$SESS_JSON")"
  if [ -n "$PY" ]; then
    if [ -n "$MID1_SID" ] && [ -n "$MID2_SID" ] && [ "$MID1_SID" != "$MID2_SID" ]; then
      nb_pass "iSCSI 登录自动为两个机位建立独立会话（$MACHINE_ID=$MID1_SID，$MID2=$MID2_SID）"
    else
      nb_fail "两个机位应各有独立会话（$MACHINE_ID=$MID1_SID，$MID2=$MID2_SID）"
    fi
    if [ "$MID1_IMG" = "vm-probe" ] && [ "$(session_field "$MACHINE_ID" dirty_chunks "$SESS_JSON")" = "0" ]; then
      nb_pass "探针会话镜像为 vm-probe 且无脏块"
    else
      nb_fail "探针会话状态异常（image=$MID1_IMG，dirty_chunks=$(session_field "$MACHINE_ID" dirty_chunks "$SESS_JSON")）"
    fi
    RESET_RESP="$(curl -s -m 5 --noproxy '*' -X POST "$HTTP_BASE/api/session/$MID1_SID/reset" 2>/dev/null)"
    if [[ "$RESET_RESP" == *'"ok":true'* ]]; then
      nb_pass "探针会话秒级还原成功"
    else
      nb_fail "探针会话秒级还原失败：$(printf '%s' "$RESET_RESP" | head -c 160)"
    fi
  else
    nb_skip "未找到 Python，跳过会话 JSON 断言（QEMU 启动结果已校验）"
  fi
else
  # ---- 真实母盘模式：从 disklessd iSCSI 启动真实系统 ----
  run_vm "$MACHINE_ID" real
  ser="$LOGS/serial-$MACHINE_ID.log"
  if [ "$LAST_QRC" = "matched" ] || [ "$LAST_QRC" = "alive" ]; then
    if [ "$LAST_QRC" = "alive" ]; then
      nb_pass "虚拟机从 disklessd iSCSI 启动 $IMAGE_NAME 并稳定运行 ${BOOT_SECONDS}s（无串口日志，按存活且无引导错误判定）"
    else
      matched="$(grep -E -m1 "$EXPECT" "$ser" 2>/dev/null | tr -d '\r' | head -c 120)"
      nb_pass "虚拟机从 disklessd iSCSI 启动 $IMAGE_NAME 并输出启动日志（$matched）"
    fi
  else
    if [ "$BOOT_SECONDS" -gt 0 ]; then
      nb_fail "虚拟机启动 $IMAGE_NAME 未在 ${BOOT_SECONDS}s 内稳定运行（状态=$LAST_QRC，模式=$FIRMWARE，加速器=$ACCEL）"
    else
      nb_fail "虚拟机启动 $IMAGE_NAME 未在 ${TIMEOUT}s 内匹配启动特征（状态=$LAST_QRC，模式=$FIRMWARE，加速器=$ACCEL）"
    fi
    echo "    serial 尾部：$(tail -c 400 "$ser" 2>/dev/null | tr '\r\n' ' ' | head -c 240)"
    echo "    qemu 日志：$(tail -n 2 "$LOGS/qemu-$MACHINE_ID.log" 2>/dev/null | tr '\n' ' ' | head -c 200)"
  fi

  SESS_JSON="$(api_get /api/sessions)"
  if [ -n "$PY" ]; then
    SID="$(session_field "$MACHINE_ID" id "$SESS_JSON")"
    IMG="$(session_field "$MACHINE_ID" image "$SESS_JSON")"
    if [ -n "$SID" ] && [ "$IMG" = "$IMAGE_NAME" ]; then
      nb_pass "虚拟机 iSCSI 登录自动挂载机位会话（$MACHINE_ID → $SID，镜像 $IMAGE_NAME）"
    else
      nb_fail "未找到机位 $MACHINE_ID 对应的 $IMAGE_NAME 会话（id=$SID image=$IMG）"
    fi
    if [ -n "$SID" ]; then
      # 复用仓库 data 目录时，既有会话只校验不还原/不删除，避免破坏已有数据。
      case " $BEFORE_IDS " in
        *" $SID "*)
          nb_skip "会话 $SID 为既有会话，跳过还原以免影响已有数据（建议更换 --machine-id）"
          ;;
        *)
          RESET_RESP="$(curl -s -m 5 --noproxy '*' -X POST "$HTTP_BASE/api/session/$SID/reset" 2>/dev/null)"
          if [[ "$RESET_RESP" == *'"ok":true'* ]]; then
            nb_pass "机位会话秒级还原成功"
          else
            nb_fail "机位会话秒级还原失败：$(printf '%s' "$RESET_RESP" | head -c 160)"
          fi
          DIRTY="$(session_field "$MACHINE_ID" dirty_chunks "$(api_get /api/sessions)")"
          [ "$DIRTY" = "0" ] && nb_pass "还原后机位会话脏块为 0" || nb_fail "还原后机位会话脏块应为 0，实际 $DIRTY"
          SESSIONS_TO_CLEAN="$SESSIONS_TO_CLEAN $SID"
          ;;
      esac
    fi
  else
    nb_skip "未找到 Python，跳过会话 JSON 断言（QEMU 启动结果已校验）"
  fi
fi

if [ "$KEEP" = "1" ]; then
  echo "  日志目录：$LOGS"
  ls -1 "$LOGS" 2>/dev/null | sed 's/^/    /'
fi

nb_summary
exit $?
