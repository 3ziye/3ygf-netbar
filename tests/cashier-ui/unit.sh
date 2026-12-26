#!/usr/bin/env bash
# Standalone unit tests for cashier-ui (module: y-client/cashier/ui).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashier-ui/unit"

go_unit "y-client/cashier/ui" "cashier-ui"

nb_summary
exit $?
