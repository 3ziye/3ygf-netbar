#!/usr/bin/env bash
# 无盘虚拟机加速器对比基准：同一 Ubuntu 母盘、同一参数分别用 tcg / whpx 启动到 login:，
# 输出各自全流程耗时与 vm-test.sh 的 NB_RESULT。详细说明见 README.md。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="${BENCH_IMAGE:-ubuntu-24-04}"
MEMORY="${BENCH_MEMORY:-2048}"
TIMEOUT="${BENCH_TIMEOUT:-240}"
ACCELS="${BENCH_ACCELS:-tcg whpx}"

echo "== disklessd/vm-accel: image=$IMAGE memory=${MEMORY}MB expect=login: =="
for accel in $ACCELS; do
  mid="BENCH-${accel^^}-$$"
  start=$(date +%s)
  echo "---- accel=$accel ----"
  bash "$ROOT/tests/disklessd/vm-test.sh" \
    --image "$IMAGE" --firmware uefi --memory "$MEMORY" --cpu max \
    --expect 'login:' --timeout "$TIMEOUT" \
    --machine-id "$mid" --accel "$accel" 2>&1 | tail -8
  rc=${PIPESTATUS[0]}
  echo "BENCH_RESULT accel=$accel wall_s=$(( $(date +%s) - start )) rc=$rc"
done
