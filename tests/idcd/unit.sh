#!/usr/bin/env bash
# Standalone unit tests for the IDC service (module: IDC).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="idcd/unit"

go_unit "3zy-IDC" "idcd"

nb_summary
exit $?
