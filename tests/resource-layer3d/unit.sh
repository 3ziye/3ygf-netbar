#!/usr/bin/env bash
# Standalone unit tests for resource-layer3d (module: y-server/resource-layer3d).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="resource-layer3d/unit"

go_unit "y-server/resource-layer3d" "resource-layer3d"

nb_summary
exit $?
