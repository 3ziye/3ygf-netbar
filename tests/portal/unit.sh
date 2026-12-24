#!/usr/bin/env bash
# Standalone unit tests for portal (module: 3zy-server/portal).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portal/unit"

go_unit "3zy-server/portal" "portal"

nb_summary
exit $?
