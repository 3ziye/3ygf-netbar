#!/usr/bin/env bash
# Standalone unit tests for cashierd (module: 3zy-client/y-client-cashier).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashierd/unit"

go_unit "3zy-client/y-client-cashier" "cashierd"

nb_summary
exit $?
