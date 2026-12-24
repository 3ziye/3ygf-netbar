#!/usr/bin/env bash
# Standalone unit tests for the IDC tier (module: 3zy-IDC).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="3zy-IDC/unit"

go_unit "3zy-IDC" "3zy-IDC"

nb_summary
exit $?
