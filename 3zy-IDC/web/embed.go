// Package webdist embeds the built IDC admin frontend (web/dist) into idcd.
// Run `npm run build` in 3zy-IDC/web before `go build` (scripts/package.sh does this).
package webdist

import "embed"

//go:embed all:dist
var Dist embed.FS
