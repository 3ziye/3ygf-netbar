#!/usr/bin/env bash
# Standalone unit tests for cashierd (module: y-server/cashierd).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="cashierd/unit"

go_unit "y-server/cashierd" "cashierd"

nb_summary
exit $?
