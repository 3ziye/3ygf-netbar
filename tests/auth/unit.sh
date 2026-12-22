#!/usr/bin/env bash
# Unit tests for portal identity (tokens, end login, QR state machine, PNG).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="auth/unit"

go_unit "3zy-server/portal" "auth"

nb_summary
exit $?
