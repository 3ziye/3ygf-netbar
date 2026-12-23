#!/usr/bin/env bash
# Standalone unit tests for layer3d (module: 3zy-server/y-server-resource-layer3).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="layer3d/unit"

go_unit "3zy-server/y-server-resource-layer3" "layer3d"

nb_summary
exit $?
