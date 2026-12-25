#!/usr/bin/env bash
# Unit check for the Wails customer UI module and renderer scripts.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-netbar-user-ui/unit"

go_unit "3zy-client/y-client-netbar-user/ui"
node_check "3zy-client/y-client-netbar-user/ui/renderer/app.js" "y-client-netbar-user-ui renderer"
node_check "3zy-client/y-client-netbar-user/ui/renderer/bridge.js" "y-client-netbar-user-ui Wails bridge"

nb_summary
exit $?
