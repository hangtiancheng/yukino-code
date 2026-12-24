package process_info

import (
	"os"
	"strconv"
	"strings"
)

func startTick(pid int) string {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	// The command in field 2 may itself contain spaces and parentheses.
	line := string(stat)
	end := strings.LastIndexByte(line, ')')
	if end < 0 {
		return ""
	}
	fields := strings.Fields(line[end+1:])
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}
