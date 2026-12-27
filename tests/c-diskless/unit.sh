#!/usr/bin/env bash
# Standalone unit tests for c-diskless (module: y-client/nbclient/c-diskless).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="c-diskless/unit"

go_unit "y-client/nbclient/c-diskless" "c-diskless"

nb_summary
exit $?
