#!/usr/bin/env bash
# Standalone unit tests for billingd (module: 3zy-server/y-server-cashier).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="billingd/unit"

go_unit "3zy-server/y-server-cashier" "billingd"

nb_summary
exit $?
