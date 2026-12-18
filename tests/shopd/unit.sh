#!/usr/bin/env bash
# Standalone unit tests for shopd (module: 3zy-server/shop).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="shopd/unit"

go_unit "3zy-server/shop" "shopd"

nb_summary
exit $?
