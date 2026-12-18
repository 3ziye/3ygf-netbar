#!/usr/bin/env bash
# Standalone unit tests for gamed (module: 3zy-server/game).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="gamed/unit"

go_unit "3zy-server/game" "gamed"

nb_summary
exit $?
