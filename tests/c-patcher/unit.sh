#!/usr/bin/env bash
# Standalone unit tests for c-patcher (module: y-client/nbclient/c-patcher).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="c-patcher/unit"

go_unit "y-client/nbclient/c-patcher" "c-patcher"

nb_summary
exit $?
