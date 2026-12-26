#!/usr/bin/env bash
# Unit check for the Wails dashboard module and renderer scripts.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portal-ui/unit"

go_unit "y-server/portal-ui"
node_check "y-server/portal-ui/renderer/app.js" "portal-ui renderer"
node_check "y-server/portal-ui/renderer/bridge.js" "portal-ui Wails bridge"
node_check "y-server/portal-ui/renderer/capture.js" "portal-ui capture"
node_check "y-server/portal-ui/renderer/gifenc.js" "portal-ui GIF encoder"

nb_summary
exit $?
