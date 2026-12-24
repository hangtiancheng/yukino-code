//go:build !darwin && !linux && !windows

package process_info

func startTick(int) string { return "" }
