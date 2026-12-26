#!/usr/bin/env bash
# Unit check for the Wails customer UI module and renderer scripts.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="c-ui/unit"

go_unit "y-client/nbclient/c-ui"
node_check "y-client/nbclient/c-ui/renderer/app.js" "c-ui renderer"
node_check "y-client/nbclient/c-ui/renderer/bridge.js" "c-ui Wails bridge"

nb_summary
exit $?
