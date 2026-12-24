#!/usr/bin/env bash
# Standalone unit check for the y-client-netbar-user-ui Electron client app.
# Uses node --check on the renderer/main JS (no Go module for this endpoint).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="y-client-netbar-user-ui/unit"

node_check "3zy-client/y-client-netbar-user/ui/renderer/app.js" "y-client-netbar-user-ui renderer"
node_check "3zy-client/y-client-netbar-user/ui/main.js" "y-client-netbar-user-ui main"
node_check "3zy-client/y-client-netbar-user/ui/preload.js" "y-client-netbar-user-ui preload"

nb_summary
exit $?
