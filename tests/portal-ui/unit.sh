#!/usr/bin/env bash
# Standalone unit check for the portal-ui Electron dashboard.
# Uses node --check on the renderer/main JS (no Go module for this endpoint).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="portal-ui/unit"

node_check "3zy-server/portal-ui/renderer/app.js" "portal-ui renderer"
node_check "3zy-server/portal-ui/main.js" "portal-ui main"
node_check "3zy-server/portal-ui/preload.js" "portal-ui preload"

nb_summary
exit $?
