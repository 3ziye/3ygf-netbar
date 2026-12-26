#!/usr/bin/env bash
# Standalone unit tests for plugind (module: y-server/plugind).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="plugind/unit"

go_unit "y-server/plugind" "plugind"

nb_summary
exit $?
