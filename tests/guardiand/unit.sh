#!/usr/bin/env bash
# Standalone unit tests for guardiand (module: 3zy-client/y-client-netbar-user/guardian).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="guardiand/unit"

go_unit "3zy-client/y-client-netbar-user/guardian" "guardiand"

nb_summary
exit $?
