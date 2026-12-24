package utils

import (
	"os/exec"
	"runtime"
)

func DefaultShell() string {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("bash"); err != nil {
			return "sh"
		}
	}
	return "bash"
}
