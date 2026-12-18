#!/usr/bin/env bash
# Standalone unit tests for guardiand (module: 3zy-client/guardian).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="guardiand/unit"

go_unit "3zy-client/guardian" "guardiand"

nb_summary
exit $?
