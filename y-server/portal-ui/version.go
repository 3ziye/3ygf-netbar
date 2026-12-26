// Package main exposes the module version from the VERSION file.
package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var rawVersion string

// Version is the module version declared in VERSION (edit that file or run scripts/version.sh).
var Version = strings.TrimSpace(rawVersion)
