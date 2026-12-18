#!/usr/bin/env bash
# Standalone unit tests for cashierd (module: 3zy-cashier).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashierd/unit"

go_unit "3zy-cashier" "cashierd"

nb_summary
exit $?
