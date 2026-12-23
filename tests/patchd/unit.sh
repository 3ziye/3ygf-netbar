#!/usr/bin/env bash
# Standalone unit tests for patchd (module: 3zy-client/y-client-netbar-user/patcher).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="patchd/unit"

go_unit "3zy-client/y-client-netbar-user/patcher" "patchd"

nb_summary
exit $?
