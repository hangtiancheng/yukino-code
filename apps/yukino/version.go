package yukino

import "github.com/hangtiancheng/yukino-code/apps/yukino/internal/buildinfo"

// Version returns the Yukino release embedded at build time.
func Version() string {
	return buildinfo.Version
}
