#!/usr/bin/env bash
# Standalone unit tests for clientmgrd (module: 3zy-server/y-server-clientmgr).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="clientmgrd/unit"

go_unit "3zy-server/y-server-clientmgr" "clientmgrd"

nb_summary
exit $?
