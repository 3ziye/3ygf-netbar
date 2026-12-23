#!/usr/bin/env bash
# Standalone unit tests for y-client-cashier (module: 3zy-client/y-client-cashier).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-cashier/unit"

go_unit "3zy-client/y-client-cashier" "y-client-cashier"

nb_summary
exit $?
