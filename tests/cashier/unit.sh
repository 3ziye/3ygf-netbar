#!/usr/bin/env bash
# Standalone unit tests for cashier (module: y-client/cashier).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashier/unit"

go_unit "y-client/cashier" "cashier"

nb_summary
exit $?
