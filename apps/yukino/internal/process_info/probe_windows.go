package process_info

import (
	"errors"
	"math"
	"os"
	"strconv"

	"golang.org/x/sys/windows"
)

func Probe(pid int) (string, error) {
	if pid <= 0 || uint64(pid) > math.MaxUint32 {
		return "", os.ErrProcessDone
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return "", os.ErrProcessDone
	}
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	event, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return "", err
	}
	if event == windows.WAIT_OBJECT_0 {
		return "", os.ErrProcessDone
	}
	var creation, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user) != nil {
		return "", nil
	}
	return strconv.FormatInt(creation.Nanoseconds(), 10), nil
}
