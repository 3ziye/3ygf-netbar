#!/usr/bin/env bash
# Standalone unit tests for c-guardian (module: y-client/nbclient/c-guardian).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="c-guardian/unit"

go_unit "y-client/nbclient/c-guardian" "c-guardian"

nb_summary
exit $?
