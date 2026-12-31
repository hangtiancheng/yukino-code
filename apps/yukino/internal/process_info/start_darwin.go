package process_info

import (
	"strconv"

	"golang.org/x/sys/unix"
)

func startTick(pid int) string {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	start := info.Proc.P_starttime
	if start.Sec == 0 {
		return ""
	}
	return strconv.FormatInt(start.Nano(), 10)
}
