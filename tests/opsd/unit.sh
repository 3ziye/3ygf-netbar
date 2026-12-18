#!/usr/bin/env bash
# Standalone unit tests for opsd (module: 3zy-server/ops).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="opsd/unit"

go_unit "3zy-server/ops" "opsd"

nb_summary
exit $?
