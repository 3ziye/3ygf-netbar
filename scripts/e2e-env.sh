#!/usr/bin/env bash
# Start the e2e service subset needed for tests/mobile + tests/auth e2e, then wait.
set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LOG=/tmp/netbar
mkdir -p "$LOG"
cd "$ROOT/y-IDC" && ./bin/y-IDC.exe -config data/e2e-y-IDC.json > "$LOG/y-IDC.log" 2>&1 &
P1=$!
sleep 3
(cd "$ROOT/y-server/cashierd" && ./bin/cashierd.exe -config data/e2e-cashierd.json > "$LOG/cashierd.log" 2>&1) &
P2=$!
(cd "$ROOT/y-server/clientmgrd" && ./bin/clientmgrd.exe -config data/e2e-clientmgrd.json > "$LOG/clientmgrd.log" 2>&1) &
P3=$!
(cd "$ROOT/y-server/plugind" && ./bin/plugind.exe -config data/e2e-plugind.json > "$LOG/plugind.log" 2>&1) &
P4=$!
sleep 4
(cd "$ROOT/y-server/portal-ui" && ./bin/portal-ui.exe -config data/e2e-portal-ui.json > "$LOG/portal-ui.log" 2>&1) &
P5=$!
wait $P1 $P2 $P3 $P4 $P5
