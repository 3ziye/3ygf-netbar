#!/usr/bin/env bash
# Standalone unit tests for portald (module: 3zy-server/portal).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portald/unit"

go_unit "3zy-server/portal" "portald"

nb_summary
exit $?
