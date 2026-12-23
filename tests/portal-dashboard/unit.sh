#!/usr/bin/env bash
# Standalone unit check for the portal-dashboard Electron app.
# Uses node --check on the renderer/main JS (no Go module for this endpoint).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portal-dashboard/unit"

node_check "3zy-server/portal-ui/renderer/app.js" "portal-dashboard renderer"
node_check "3zy-server/portal-ui/main.js" "portal-dashboard main"
node_check "3zy-server/portal-ui/preload.js" "portal-dashboard preload"

nb_summary
exit $?
