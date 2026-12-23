#!/usr/bin/env bash
# Standalone unit check for the netbar-ui Electron client app.
# Uses node --check on the renderer/main JS (no Go module for this endpoint).
set -u
. "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
NB_NAME="netbar-ui/unit"

node_check "3zy-client/y-client-netbar-user/ui/renderer/app.js" "netbar-ui renderer"
node_check "3zy-client/y-client-netbar-user/ui/main.js" "netbar-ui main"
node_check "3zy-client/y-client-netbar-user/ui/preload.js" "netbar-ui preload"

nb_summary
exit $?
