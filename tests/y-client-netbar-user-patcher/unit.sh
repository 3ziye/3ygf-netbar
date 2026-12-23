#!/usr/bin/env bash
# Standalone unit tests for patcher (module: 3zy-client/y-client-netbar-user/patcher).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-netbar-user-patcher/unit"

go_unit "3zy-client/y-client-netbar-user/patcher" "y-client-netbar-user-patcher"

nb_summary
exit $?
