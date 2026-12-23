#!/usr/bin/env bash
# Standalone unit tests for y-server-resource-layer3 (module: 3zy-server/y-server-resource-layer3).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-server-resource-layer3/unit"

go_unit "3zy-server/y-server-resource-layer3" "y-server-resource-layer3"

nb_summary
exit $?
