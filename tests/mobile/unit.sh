#!/usr/bin/env bash
# Unit tests for mobile shared logic: node --test over common/js mobile tests.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="mobile/unit"

if ! command -v node >/dev/null 2>&1; then
  nb_skip "unit mobile (node not found in PATH)"
  nb_summary
  exit $?
fi

if (cd "$ROOT" && node --test common/js/mobile.test.mjs); then
  nb_pass "unit mobile.mjs (node --test)"
else
  nb_fail "unit mobile.mjs (node --test)"
fi

nb_summary
exit $?
