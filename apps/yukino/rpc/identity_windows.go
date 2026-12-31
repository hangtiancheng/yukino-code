//go:build windows

package rpc

import (
	"golang.org/x/sys/windows"
	"os"
)

const noFollowFlag = 0

type fileIdentity struct {
	volume, indexHigh, indexLow, links uint32
	size                               uint64
	modified                           windows.Filetime
}

func statIdentity(path string) (fileIdentity, error) {
	f, err := os.Open(path)
	if err != nil {
		return fileIdentity{}, err
	}
	defer f.Close()
	return fdIdentity(f)
}

func fdIdentity(f *os.File) (fileIdentity, error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return fileIdentity{}, err
	}
	var info windows.ByHandleFileInformation
	var statErr error
	if err := conn.Control(func(fd uintptr) { statErr = windows.GetFileInformationByHandle(windows.Handle(fd), &info) }); err != nil {
		return fileIdentity{}, err
	}
	return fileIdentity{info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow, info.NumberOfLinks, uint64(info.FileSizeHigh)<<32 | uint64(info.FileSizeLow), info.LastWriteTime}, statErr
}
func sameIdentity(a, b fileIdentity) bool {
	return a.volume == b.volume && a.indexHigh == b.indexHigh && a.indexLow == b.indexLow
}
