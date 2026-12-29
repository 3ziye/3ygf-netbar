#!/usr/bin/env bash
# Standalone unit tests for disklessd (module: y-server/disklessd):
# go test + 起真实服务冒烟（建母盘 → 挂载会话 → 差分写读 → 秒级还原）。
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="disklessd/unit"

go_unit "y-server/disklessd" "disklessd"

# ---- 功能冒烟：独立起 disklessd（不依赖 portal，关严格授权）----
# curl 封装成函数：变量形式的 CURL 里的 '*' 会在展开时被 glob 掉，导致代理劫持。
capic() { curl -s -m 5 --noproxy '*' "$@"; }
PORT=27205
DATA="$(mktemp -d)/data"
BIN="$ROOT/y-server/disklessd/bin/disklessd.exe"
if [ ! -x "$BIN" ]; then
  (cd "$ROOT/y-server/disklessd" && go build -o bin/disklessd.exe ./cmd/disklessd) || nb_fail "构建 disklessd"
fi
if [ -x "$BIN" ]; then
  CFG="$(mktemp -d)/disklessd-unit.json"
  DATA_WIN="$(cygpath -m "$DATA" 2>/dev/null || echo "$DATA")"
  printf '{"addr":"127.0.0.1:%s","portal":"http://127.0.0.1:22000","data":"%s","chunk":4,"strict-auth":false,"iscsi-addr":"127.0.0.1:27260","pxe-addr":"","tftp-addr":""}\n' "$PORT" "$DATA_WIN" > "$CFG"
  "$BIN" -config "$CFG" > /tmp/disklessd-unit.log 2>&1 &
  DPID=$!
  trap 'kill $DPID 2>/dev/null' EXIT
  for i in $(seq 1 10); do
    capic "http://127.0.0.1:$PORT/health" >/dev/null 2>&1 && break
    sleep 0.3
  done

  capic http://127.0.0.1:$PORT/health | grep -q '"ok":true' && nb_pass "health 可用" || nb_fail "health 可用"

  # iPXE 引导脚本：按机位生成 initiator-iqn 与 sanboot
  BOOT=$(capic "http://127.0.0.1:$PORT/boot/script?machine_id=UT-PC-01")
  [[ "$BOOT" == *"#!ipxe"* && "$BOOT" == *"sanboot --no-describe iscsi:"*":0:iqn.2024-01.netbar:diskless"* ]] && nb_pass "iPXE 引导脚本可用" || nb_fail "iPXE 引导脚本可用"

  # 建空白母盘 + 挂载会话
  capic -X POST http://127.0.0.1:$PORT/api/images -d '{"name":"ut-img","size_gb":1}' >/dev/null
  SID=$(capic -X POST http://127.0.0.1:$PORT/api/session -d '{"machine_id":"UT-PC-01"}' | python -c "import json,sys;print(json.load(sys.stdin)['session']['id'])" 2>/dev/null)
  [ "${#SID}" -ge 8 ] && nb_pass "挂载会话返回 id" || nb_fail "挂载会话返回 id"

  # 差分写块 → 读回一致
  head -c 1048576 /dev/urandom > /tmp/ut-chunk.bin
  capic -X POST --data-binary @/tmp/ut-chunk.bin "http://127.0.0.1:$PORT/api/session/$SID/chunk/0" >/dev/null
  capic "http://127.0.0.1:$PORT/api/session/$SID/chunk/0" -o /tmp/ut-chunk-read.bin
  cmp -s /tmp/ut-chunk.bin /tmp/ut-chunk-read.bin && nb_pass "差分块写读一致" || nb_fail "差分块写读一致"

  # 秒级还原清空脏块
  capic -X POST "http://127.0.0.1:$PORT/api/session/$SID/reset" >/dev/null
  dirty=$(capic http://127.0.0.1:$PORT/api/sessions | python -c "import json,sys;print(json.load(sys.stdin)['sessions'][0]['dirty_chunks'])" 2>/dev/null)
  [ "$dirty" = "0" ] && nb_pass "还原后脏块为 0" || nb_fail "还原后脏块为 0 (got $dirty)"

  # 单配置多母盘：iscsi-image 为空时，iSCSI 登录应复用机位既有会话的母盘。
  capic -X POST http://127.0.0.1:$PORT/api/images -d '{"name":"ut-img2","size_gb":2}' >/dev/null
  capic -X POST http://127.0.0.1:$PORT/api/session -d '{"machine_id":"UT-MULTI","image":"ut-img2"}' >/dev/null
  (cd "$ROOT/y-server/disklessd" && go build -o "$ROOT/y-server/disklessd/bin/nbdproxy.exe" ./cmd/nbdproxy) >/dev/null 2>&1
  "$ROOT/y-server/disklessd/bin/nbdproxy.exe" -addr 127.0.0.1:27265 -portal 127.0.0.1:27260 \
    -target iqn.2024-01.netbar:diskless -initiator iqn.2024-01.netbar:UT-MULTI >/tmp/nbdproxy-unit.log 2>&1 &
  NPID=$!
  trap 'kill $NPID $DPID 2>/dev/null' EXIT
  for i in $(seq 1 20); do grep -q "NBD 监听" /tmp/nbdproxy-unit.log 2>/dev/null && break; sleep 0.1; done
  multi=$(capic http://127.0.0.1:$PORT/api/sessions | python -c "import json,sys;print(' '.join(s['image'] for s in json.load(sys.stdin)['sessions'] if s['machine_id']=='UT-MULTI'))" 2>/dev/null)
  [ "$multi" = "ut-img2" ] && nb_pass "单配置多母盘：iSCSI 登录复用机位既有会话母盘" || nb_fail "单配置多母盘：机位 UT-MULTI 会话母盘应为 ut-img2（实际 $multi）"
  kill $NPID 2>/dev/null; wait $NPID 2>/dev/null; NPID=""
  trap 'kill $DPID 2>/dev/null' EXIT
else
  nb_skip "disklessd 未编译，跳过功能冒烟"
fi

# ---- 虚拟机测试配套检查（不依赖 QEMU）----
# 1) vmprobe：生成 512 字节探针引导扇区镜像
VM_BIN="$(mktemp -d)/vmprobe.exe"
VM_PROBE="$(mktemp -d)/vm-probe.img"
VM_PROBE_ARG="$(cygpath -m "$VM_PROBE" 2>/dev/null || echo "$VM_PROBE")"
if (cd "$ROOT/y-server/disklessd" && go build -o "$VM_BIN" ./cmd/vmprobe) >/dev/null 2>&1; then
  if "$VM_BIN" -out "$VM_PROBE_ARG" >/dev/null 2>&1; then
    vm_size=$(wc -c < "$VM_PROBE" | tr -d ' ')
    [ "$vm_size" = "1048576" ] && nb_pass "vmprobe 生成 1 MiB 探针镜像" || nb_fail "vmprobe 生成 1 MiB 探针镜像 (size=$vm_size)"
    vm_ok=$(python -c "d=open(r'$VM_PROBE_ARG','rb').read();print(1 if d[510:512]==b'\x55\xaa' and b'NETBAR-DISKLESS-BOOT-OK' in d[:64] else 0)" 2>/dev/null)
    [ "$vm_ok" = "1" ] && nb_pass "探针镜像含 MBR 55aa 与引导标记" || nb_fail "探针镜像含 MBR 55aa 与引导标记"
  else
    nb_fail "vmprobe 运行失败"
  fi
else
  nb_fail "构建 vmprobe"
fi

# 2) vm-test.sh 语法、帮助与预检（有 QEMU 预检返回 0，无 QEMU 返回 2）
bash -n "$ROOT/tests/disklessd/vm-test.sh" && nb_pass "vm-test.sh 语法检查" || nb_fail "vm-test.sh 语法检查"
bash "$ROOT/tests/disklessd/vm-test.sh" --help 2>/dev/null | grep -q -- "--image" && nb_pass "vm-test.sh --help 可用" || nb_fail "vm-test.sh --help 可用"
vm_help="$(bash "$ROOT/tests/disklessd/vm-test.sh" --help 2>/dev/null)"
for opt in --boot-seconds --disk-bus --memory --cpu; do
  if printf '%s\n' "$vm_help" | grep -q -- "$opt"; then
    nb_pass "vm-test.sh --help 含 $opt"
  else
    nb_fail "vm-test.sh --help 含 $opt"
  fi
done
bash "$ROOT/tests/disklessd/vm-test.sh" --disk-bus ide >/dev/null 2>&1
if [ "$?" = "2" ]; then nb_pass "vm-test.sh --disk-bus 非法值返回 2"; else nb_fail "vm-test.sh --disk-bus 非法值返回 2"; fi
bash "$ROOT/tests/disklessd/vm-test.sh" --memory abc >/dev/null 2>&1
if [ "$?" = "2" ]; then nb_pass "vm-test.sh --memory 非法值返回 2"; else nb_fail "vm-test.sh --memory 非法值返回 2"; fi
bash "$ROOT/tests/disklessd/vm-test.sh" --check >/tmp/disklessd-vm-check.log 2>&1
vm_rc=$?
if [ "$vm_rc" = "0" ] || [ "$vm_rc" = "2" ]; then
  nb_pass "vm-test.sh --check 预检可运行（rc=$vm_rc）"
else
  nb_fail "vm-test.sh --check 预检可运行（rc=$vm_rc）"
fi
# 无 QEMU 时必须按约定 SKIP 且退出 0
if ! command -v qemu-system-x86_64 >/dev/null 2>&1 && [ -z "${QEMU:-}" ] && [ -z "${VM_SKIP_QEMU_CHECK:-}" ]; then
  bash "$ROOT/tests/disklessd/vm-test.sh" >/tmp/disklessd-vm-skip.log 2>&1
  vm_skip_rc=$?
  if [ "$vm_skip_rc" = "0" ] && grep -q "SKIP" /tmp/disklessd-vm-skip.log; then
    nb_pass "无 QEMU 时 vm-test.sh 记 SKIP 并退出 0"
  else
    nb_fail "无 QEMU 时 vm-test.sh 记 SKIP 并退出 0（rc=$vm_skip_rc）"
  fi
fi

nb_summary
exit $?
