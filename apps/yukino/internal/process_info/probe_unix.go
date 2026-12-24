//go:build !windows

package process_info

import (
	"errors"
	"math"
	"os"
	"syscall"
)

// Probe returns a best-effort process start identifier. Only ErrProcessDone
// proves the owner is gone, since the OS may restrict queries across users.
func Probe(pid int) (string, error) {
	if pid <= 0 || pid > math.MaxInt32 {
		return "", os.ErrProcessDone
	}
	err := syscall.Kill(pid, 0)
	if errors.Is(err, syscall.ESRCH) {
		return "", os.ErrProcessDone
	}
	if err != nil {
		return "", err
	}
	return startTick(pid), nil
}
