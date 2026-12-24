// Package version exposes the module version from the VERSION file.
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string

// Version is the module version declared in VERSION (edit that file or run scripts/version.sh).
var Version = strings.TrimSpace(raw)
