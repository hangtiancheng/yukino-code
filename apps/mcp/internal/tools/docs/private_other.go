//go:build !darwin && !linux

package docs

import "os"

const openNoFollow = 0

func privateOwner(info os.FileInfo) bool { return true }
