#!/usr/bin/env bash
# Run unit then e2e for every endpoint and aggregate PASS / FAIL / SKIP.
# Usage:
#   bash tests/run-all.sh
#   ONLY=3zy-IDC bash tests/run-all.sh
#   SKIP_UNREACHABLE=0 bash tests/run-all.sh
set -u
. "$(dirname "${BASH_SOURCE[0]}")/common.sh" || exit 1
NB_NAME="run-all"

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENDPOINTS="3zy-IDC portal auth y-server-cashier y-server-clientmgr y-server-resource-layer3 y-server-diskless y-client-netbar-user-patcher y-client-netbar-user-guardian y-client-cashier portal-ui y-client-netbar-user-ui"

TOTAL_PASS=0
TOTAL_FAIL=0
TOTAL_SKIP=0
LAST_PASS=0
LAST_FAIL=0
LAST_SKIP=0
declare -a RESULTS=()

if [ -n "${ONLY:-}" ]; then
  valid=0
  for ep in $ENDPOINTS; do
    [ "$ONLY" = "$ep" ] && valid=1
  done
  if [ "$valid" -eq 0 ]; then
    echo "ERROR: unknown ONLY=$ONLY (valid: $ENDPOINTS)" >&2
    exit 1
  fi
fi

# run_one <endpoint> <unit|e2e>; results are returned via LAST_* globals.
run_one() {
  local ep="$1" kind="$2" script="$TESTS_DIR/$1/$2.sh"
  local out rc line namef passf failf skipf found=0
  local p=0 f=0 s=0
  echo "====> $ep/$kind"
  out="$(bash "$script" 2>&1)"
  rc=$?
  printf '%s\n' "$out"
  while IFS= read -r line; do
    case "$line" in
      NB_RESULT\ *)
        read -r _ namef passf failf skipf <<< "$line"
        p=$((p + ${passf#pass=}))
        f=$((f + ${failf#fail=}))
        s=$((s + ${skipf#skip=}))
        found=1
        ;;
    esac
  done <<< "$out"
  if [ "$found" -eq 0 ] && [ "$rc" -ne 0 ]; then
    echo "  FAIL $ep/$kind produced no result (exit $rc)"
    f=$((f+1))
  fi
  LAST_PASS=$p
  LAST_FAIL=$f
  LAST_SKIP=$s
}

for ep in $ENDPOINTS; do
  if [ -n "${ONLY:-}" ] && [ "$ONLY" != "$ep" ]; then
    echo "---- SKIP $ep (filtered by ONLY=$ONLY)"
    TOTAL_SKIP=$((TOTAL_SKIP+1))
    RESULTS+=("SKIP $ep (ONLY filter)")
    continue
  fi

  ep_pass=0
  ep_fail=0
  ep_skip=0

  run_one "$ep" unit
  ep_pass=$((ep_pass + LAST_PASS))
  ep_fail=$((ep_fail + LAST_FAIL))
  ep_skip=$((ep_skip + LAST_SKIP))

  run_one "$ep" e2e
  ep_pass=$((ep_pass + LAST_PASS))
  ep_fail=$((ep_fail + LAST_FAIL))
  ep_skip=$((ep_skip + LAST_SKIP))

  if [ "$ep_fail" -gt 0 ]; then
    echo "==== $ep: FAIL (pass=$ep_pass fail=$ep_fail skip=$ep_skip)"
    RESULTS+=("FAIL $ep")
    TOTAL_FAIL=$((TOTAL_FAIL+1))
  elif [ "$ep_skip" -gt 0 ]; then
    echo "==== $ep: SKIP (pass=$ep_pass fail=$ep_fail skip=$ep_skip)"
    RESULTS+=("SKIP $ep")
    TOTAL_SKIP=$((TOTAL_SKIP+1))
  else
    echo "==== $ep: PASS (pass=$ep_pass fail=$ep_fail skip=$ep_skip)"
    RESULTS+=("PASS $ep")
    TOTAL_PASS=$((TOTAL_PASS+1))
  fi
done

echo
echo "======== SUMMARY ========"
if [ "${#RESULTS[@]}" -gt 0 ]; then
  for row in "${RESULTS[@]}"; do
    echo "  $row"
  done
fi
echo "TOTAL: PASS=$TOTAL_PASS FAIL=$TOTAL_FAIL SKIP=$TOTAL_SKIP"
[ "$TOTAL_FAIL" -eq 0 ]
