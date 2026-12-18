#!/usr/bin/env bash
# Standalone unit tests for auditd (module: 3zy-server/audit).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="auditd/unit"

go_unit "3zy-server/audit" "auditd"

nb_summary
exit $?
