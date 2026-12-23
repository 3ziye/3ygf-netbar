#!/usr/bin/env bash
# Standalone unit tests for y-server-cashier (module: 3zy-server/y-server-cashier).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-server-cashier/unit"

go_unit "3zy-server/y-server-cashier" "y-server-cashier"

nb_summary
exit $?
