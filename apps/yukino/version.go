// Package yukino exposes build information shared by the CLI and SDK.
package yukino

import (
	_ "embed"
	"strings"
)

//go:embed VERSION.md
var version string

// Version returns the Yukino release embedded at build time.
func Version() string {
	return strings.TrimSpace(version)
}
