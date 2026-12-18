#!/usr/bin/env bash
# Standalone unit tests for billingd (module: 3zy-server/billing).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="billingd/unit"

go_unit "3zy-server/billing" "billingd"

nb_summary
exit $?
