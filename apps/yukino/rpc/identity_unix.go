//go:build !windows

package rpc

import (
	"golang.org/x/sys/unix"
	"os"
)

const noFollowFlag = unix.O_NOFOLLOW

type fileIdentity struct {
	dev, ino, nlink uint64
	size            int64
	mtime, ctime    int64
}

func identityFromStat(st *unix.Stat_t) fileIdentity {
	return fileIdentity{
		dev:   uint64(st.Dev),
		ino:   st.Ino,
		nlink: uint64(st.Nlink),
		size:  st.Size,
		mtime: st.Mtim.Nano(),
		ctime: st.Ctim.Nano(),
	}
}

func statIdentity(path string) (fileIdentity, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return fileIdentity{}, err
	}
	return identityFromStat(&st), nil
}

func fdIdentity(f *os.File) (fileIdentity, error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return fileIdentity{}, err
	}
	var st unix.Stat_t
	var statErr error
	if err := conn.Control(func(fd uintptr) { statErr = unix.Fstat(int(fd), &st) }); err != nil {
		return fileIdentity{}, err
	}
	return identityFromStat(&st), statErr
}

func sameIdentity(a, b fileIdentity) bool { return a.dev == b.dev && a.ino == b.ino }
