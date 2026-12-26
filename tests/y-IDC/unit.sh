#!/usr/bin/env bash
# Standalone unit tests for the IDC tier (module: y-IDC).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-IDC/unit"

go_unit "y-IDC" "y-IDC"

nb_summary
exit $?
