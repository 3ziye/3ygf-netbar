#!/usr/bin/env bash
# Standalone unit tests for y-server-clientmgr (module: 3zy-server/y-server-clientmgr).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-server-clientmgr/unit"

go_unit "3zy-server/y-server-clientmgr" "y-server-clientmgr"

nb_summary
exit $?
