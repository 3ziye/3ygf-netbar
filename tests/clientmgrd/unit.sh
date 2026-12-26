#!/usr/bin/env bash
# Standalone unit tests for clientmgrd (module: y-server/clientmgrd).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="clientmgrd/unit"

go_unit "y-server/clientmgrd" "clientmgrd"

nb_summary
exit $?
