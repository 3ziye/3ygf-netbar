#!/usr/bin/env bash
# Standalone unit tests for guardian (module: 3zy-client/y-client-netbar-user/guardian).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-netbar-user-guardian/unit"

go_unit "3zy-client/y-client-netbar-user/guardian" "y-client-netbar-user-guardian"

nb_summary
exit $?
