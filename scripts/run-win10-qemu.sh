#!/usr/bin/env bash
# 在 QEMU 界面版中同时启动多台（默认 3 台）Windows 无盘母盘实例。
#
# 用法：
#   bash scripts/run-win10-qemu.sh                 # 启动 3 台，GUI 窗口直进 Win10 桌面
#   bash scripts/run-win10-qemu.sh --count 3 --memory 2048
#   bash scripts/run-win10-qemu.sh --status
#   bash scripts/run-win10-qemu.sh --stop          # 关闭全部实例并清理临时 overlay
#
# 说明：
# - 每个实例使用独立 qcow2 overlay（挂在母盘之上，写入不落母盘）和独立 OVMF VARS 副本；
# - 需要母盘已由 DISKLESS-IMAGE / DISKLESS-WIN10-OOBE 制作完成（默认 win10-x64，已自动登录进桌面）；
# - 需要 QEMU（含 qemu-img）、OVMF CODE+VARS，以及可用图形界面（默认 -display gtk）；
# - 详细参数与排错见 docs/DISKLESS-WIN10-QEMU.md。
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE="win10-x64"
COUNT=3
MEMORY=2048
SMP=2
ACCEL="auto"
DISPLAY_MODE="gtk"
MONITOR_BASE=27421
IMAGES_DIR="${NETBAR_IMAGES_DIR:-$REPO_ROOT/y-server/disklessd/data/images}"
WORK_DIR=""
ACTION="start"

usage() {
  cat <<'EOF'
用法: bash scripts/run-win10-qemu.sh [选项]

  --image <name>        母盘名（data/images/<name>.img，默认 win10-x64）
  --count <N>           同时启动的实例数（默认 3）
  --memory <MB>         每个实例内存（默认 2048）
  --smp <N>             每个实例 vCPU 数（默认 2）
  --accel <值>          QEMU 加速器：auto|whpx|tcg|kvm（默认 auto：Windows 有 whpx 用 whpx，否则 tcg）
  --display <值>        QEMU 显示后端（默认 gtk；可改 sdl 等）
  --monitor-base <port> monitor TCP 基准端口（第 i 台用 base+i-1，默认 27421）
  --work-dir <dir>      临时目录（默认 mktemp 新建，存放 overlay/日志/pids）
  --status              查看上次启动的实例状态
  --stop                停止上次启动的全部实例并清理临时目录
  -h, --help            显示本帮助

环境变量：QEMU（qemu 可执行文件路径）、OVMF_CODE、OVMF_VARS、NETBAR_IMAGES_DIR
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --image) [ $# -ge 2 ] || { echo "缺少 --image 参数" >&2; exit 2; }; IMAGE="$2"; shift 2 ;;
    --count) [ $# -ge 2 ] || { echo "缺少 --count 参数" >&2; exit 2; }; COUNT="$2"; shift 2 ;;
    --memory) [ $# -ge 2 ] || { echo "缺少 --memory 参数" >&2; exit 2; }; MEMORY="$2"; shift 2 ;;
    --smp) [ $# -ge 2 ] || { echo "缺少 --smp 参数" >&2; exit 2; }; SMP="$2"; shift 2 ;;
    --accel) [ $# -ge 2 ] || { echo "缺少 --accel 参数" >&2; exit 2; }; ACCEL="$2"; shift 2 ;;
    --display) [ $# -ge 2 ] || { echo "缺少 --display 参数" >&2; exit 2; }; DISPLAY_MODE="$2"; shift 2 ;;
    --monitor-base) [ $# -ge 2 ] || { echo "缺少 --monitor-base 参数" >&2; exit 2; }; MONITOR_BASE="$2"; shift 2 ;;
    --work-dir) [ $# -ge 2 ] || { echo "缺少 --work-dir 参数" >&2; exit 2; }; WORK_DIR="$2"; shift 2 ;;
    --status) ACTION="status"; shift ;;
    --stop) ACTION="stop"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数：$1" >&2; usage >&2; exit 2 ;;
  esac
done

STATE_FILE="${TMPDIR:-/tmp}/nb-win10-qemu.last"

native_path() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -m "$1" 2>/dev/null || printf '%s' "$1"
  else
    printf '%s' "$1"
  fi
}

find_qemu() {
  local c
  if [ -n "${QEMU:-}" ]; then
    command -v "$QEMU" >/dev/null 2>&1 || { echo "找不到 QEMU：$QEMU" >&2; exit 1; }
    command -v "$QEMU"
    return
  fi
  for c in qemu-system-x86_64 qemu-system-x86_64.exe \
           "/c/Program Files/qemu/qemu-system-x86_64.exe" \
           "/c/Program Files (x86)/qemu/qemu-system-x86_64.exe" \
           /opt/homebrew/bin/qemu-system-x86_64; do
    if command -v "$c" >/dev/null 2>&1; then command -v "$c"; return; fi
  done
  echo "未找到 qemu-system-x86_64（可设置环境变量 QEMU，或安装 QEMU 后重试）" >&2
  exit 1
}

find_qemu_img() {
  local qdir="$1" c
  for c in qemu-img qemu-img.exe "$qdir/qemu-img.exe" "$qdir/qemu-img"; do
    if command -v "$c" >/dev/null 2>&1; then command -v "$c"; return; fi
  done
  echo "未找到 qemu-img" >&2
  exit 1
}

ovmf_vars_from_code() {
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

find_ovmf() {
  local cands=() c v qdir
  [ -n "${OVMF_CODE:-}" ] && cands+=("$OVMF_CODE")
  if [ -n "${LOCALAPPDATA:-}" ]; then
    cands+=("$(printf '%s' "$LOCALAPPDATA" | sed 's#\\#/#g')/netbar/ovmf/OVMF_CODE_4M.fd")
  fi
  cands+=(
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
  qdir="$(dirname "$QEMU_BIN")"
  cands+=(
    "$qdir/share/OVMF/OVMF_CODE_4M.fd"
    "$qdir/share/OVMF/OVMF_CODE.fd"
    "$qdir/../share/OVMF/OVMF_CODE_4M.fd"
    "$qdir/../share/OVMF/OVMF_CODE.fd"
    "$qdir/share/edk2-x86_64-code.fd"
    "$qdir/../share/qemu/edk2-x86_64-code.fd"
  )
  for c in "${cands[@]}"; do
    [ -n "$c" ] && [ -f "$c" ] || continue
    v="${OVMF_VARS:-}"
    [ -n "$v" ] || v="$(ovmf_vars_from_code "$c")"
    if [ -n "$v" ] && [ -f "$v" ]; then
      OVMF_CODE_FILE="$c"
      OVMF_VARS_FILE="$v"
      return 0
    fi
  done
  echo "未找到 OVMF CODE+VARS（可设置 OVMF_CODE/OVMF_VARS，或放到 %LOCALAPPDATA%\\netbar\\ovmf\\）" >&2
  return 1
}

is_windows() {
  case "$(uname -s 2>/dev/null || echo unknown)" in
    MINGW*|MSYS*|CYGWIN*|Windows_NT) return 0 ;;
  esac
  command -v cygpath >/dev/null 2>&1
}

detect_accel() {
  if [ "$ACCEL" != "auto" ]; then printf '%s' "$ACCEL"; return; fi
  if is_windows; then
    if MSYS2_ARG_CONV_EXCL='*' "$QEMU_BIN" -accel help 2>/dev/null | grep -qi whpx; then
      printf 'whpx'
    else
      printf 'tcg'
    fi
  elif [ -e /dev/kvm ]; then
    printf 'kvm'
  else
    printf 'tcg'
  fi
}

stop_one() {
  local pid="$1" i
  kill "$pid" >/dev/null 2>&1 || true
  for i in 1 2 3 4 5 6 7 8 9 10; do
    kill -0 "$pid" 2>/dev/null || return 0
    sleep 0.2
  done
  if command -v taskkill >/dev/null 2>&1; then
    taskkill //F //PID "$pid" >/dev/null 2>&1 || true
  fi
  kill -9 "$pid" >/dev/null 2>&1 || true
}

do_status() {
  local wd="${WORK_DIR:-$(cat "$STATE_FILE" 2>/dev/null || true)}" alive=0 total=0 pid
  if [ -z "$wd" ] || [ ! -f "$wd/pids" ]; then
    echo "没有正在运行的实例记录（$STATE_FILE）"
    return 0
  fi
  echo "工作目录：$wd"
  while read -r pid; do
    [ -n "$pid" ] || continue
    total=$((total + 1))
    if kill -0 "$pid" 2>/dev/null; then
      alive=$((alive + 1))
      echo "  PID $pid  运行中"
    else
      echo "  PID $pid  已退出"
    fi
  done < "$wd/pids"
  echo "共 $total 个实例，$alive 个运行中"
}

do_stop() {
  local wd="${WORK_DIR:-$(cat "$STATE_FILE" 2>/dev/null || true)}" pid
  if [ -z "$wd" ] || [ ! -f "$wd/pids" ]; then
    echo "没有可停止的实例记录（$STATE_FILE）"
    return 0
  fi
  while read -r pid; do
    [ -n "$pid" ] || continue
    stop_one "$pid"
  done < "$wd/pids"
  rm -rf "$wd"
  rm -f "$STATE_FILE"
  echo "已停止全部实例并清理：$wd"
}

# ---- 非启动动作 ----
if [ "$ACTION" = "status" ]; then do_status; exit 0; fi
if [ "$ACTION" = "stop" ]; then do_stop; exit 0; fi

# ---- 参数校验 ----
case "$COUNT" in ''|*[!0-9]*) echo "--count 必须是正整数" >&2; exit 2 ;; esac
[ "$COUNT" -ge 1 ] || { echo "--count 至少为 1" >&2; exit 2; }
case "$MEMORY" in ''|*[!0-9]*) echo "--memory 必须是正整数" >&2; exit 2 ;; esac
case "$SMP" in ''|*[!0-9]*) echo "--smp 必须是正整数" >&2; exit 2 ;; esac
case "$MONITOR_BASE" in ''|*[!0-9]*) echo "--monitor-base 必须是端口号" >&2; exit 2 ;; esac

IMAGE_FILE="$IMAGES_DIR/$IMAGE.img"
if [ ! -f "$IMAGE_FILE" ]; then
  echo "找不到母盘：$IMAGE_FILE（先用 scripts/build-windows-image.ps1 或 scripts/fetch-base-image.sh 准备）" >&2
  exit 1
fi

QEMU_BIN="$(find_qemu)"
QEMU_IMG="$(find_qemu_img "$(dirname "$QEMU_BIN")")"
find_ovmf || exit 1
ACCEL="$(detect_accel)"
echo "QEMU:      $QEMU_BIN"
echo "qemu-img:  $QEMU_IMG"
echo "OVMF:      $OVMF_CODE_FILE + $OVMF_VARS_FILE"
echo "加速器:    $ACCEL   显示: $DISPLAY_MODE   内存: ${MEMORY}MB   CPU: ${SMP}"

if [ -z "$WORK_DIR" ]; then
  WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/nb-win10-qemu.XXXXXX")"
fi
mkdir -p "$WORK_DIR"
WORK_DIR="$(cd "$WORK_DIR" && pwd)"
: > "$WORK_DIR/pids"

echo "工作目录：$WORK_DIR"
echo "母盘：    $IMAGE_FILE"

# ---- 逐个创建 overlay 并启动 QEMU 界面版 ----
i=1
while [ "$i" -le "$COUNT" ]; do
  port=$((MONITOR_BASE + i - 1))
  overlay="$WORK_DIR/win10-$i.qcow2"
  vars="$WORK_DIR/vars-$i.fd"
  log="$WORK_DIR/qemu-$i.log"

  MSYS2_ARG_CONV_EXCL='*' "$QEMU_IMG" create -f qcow2 -F raw \
    -b "$(native_path "$IMAGE_FILE")" "$(native_path "$overlay")" >/dev/null
  cp "$OVMF_VARS_FILE" "$vars"

  args=(
    -name "win10-$i"
    -machine pc
    -accel "$ACCEL"
    -m "$MEMORY"
    -smp "$SMP"
    -cpu max
    -drive "if=pflash,unit=0,format=raw,readonly=on,file=$(native_path "$OVMF_CODE_FILE")"
    -drive "if=pflash,unit=1,format=raw,file=$(native_path "$vars")"
    -drive "file=$(native_path "$overlay")",format=qcow2,if=none,id=vmdisk
    -device ich9-ahci,id=sata
    -device ide-hd,drive=vmdisk,bus=sata.0,bootindex=0
    -device qemu-xhci,id=xhci
    -device usb-tablet,bus=xhci.0
    -boot order=c
    -display "$DISPLAY_MODE"
    -vga std
    -monitor "tcp:127.0.0.1:$port,server=on,wait=off"
  )
  if command -v nohup >/dev/null 2>&1; then
    MSYS2_ARG_CONV_EXCL='*' nohup "$QEMU_BIN" "${args[@]}" >"$log" 2>&1 </dev/null &
  else
    MSYS2_ARG_CONV_EXCL='*' "$QEMU_BIN" "${args[@]}" >"$log" 2>&1 </dev/null &
  fi
  pid=$!
  echo "$pid" >> "$WORK_DIR/pids"
  disown "$pid" 2>/dev/null || true
  echo "启动 win10-$i：PID=$pid  monitor=127.0.0.1:$port  日志=$log"
  sleep 1
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "win10-$i 启动失败，日志末尾：" >&2
    tail -n 10 "$log" >&2 || true
    while read -r p; do stop_one "$p"; done < "$WORK_DIR/pids"
    rm -rf "$WORK_DIR"
    exit 1
  fi
  i=$((i + 1))
done

printf '%s\n' "$WORK_DIR" > "$STATE_FILE"

cat <<EOF

已启动 $COUNT 台 Windows 实例（窗口标题 win10-1 .. win10-$COUNT）。
- 每台约 75 秒登录到桌面（WHPX + 2GB 内存首次启动会稍慢），首启为无 OOBE 自动登录；
- 写入只落在临时 overlay：$WORK_DIR；
- 抓屏/发键可连各台 monitor：127.0.0.1:$MONITOR_BASE .. 127.0.0.1:$((MONITOR_BASE + COUNT - 1))；
- 查看状态：bash scripts/run-win10-qemu.sh --status
- 停止并清理：bash scripts/run-win10-qemu.sh --stop（也可直接关闭各 QEMU 窗口）
EOF
