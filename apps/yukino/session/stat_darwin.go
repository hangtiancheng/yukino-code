//go:build darwin

package session

import (
	"os"
	"syscall"
)

const enforceOwner = true

const noFollowFlag = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|noFollowFlag, 0)
}

type statDetails struct {
	dev, ino, nlink           uint64
	uid                       uint32
	mtimeNs, ctimeNs, birthNs int64
	ok                        bool
}

func detailsOf(info os.FileInfo) statDetails {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return statDetails{}
	}
	return statDetails{
		dev:     uint64(st.Dev),
		ino:     st.Ino,
		nlink:   uint64(st.Nlink),
		uid:     st.Uid,
		mtimeNs: st.Mtimespec.Sec*1e9 + int64(st.Mtimespec.Nsec),
		ctimeNs: st.Ctimespec.Sec*1e9 + int64(st.Ctimespec.Nsec),
		birthNs: st.Birthtimespec.Sec*1e9 + int64(st.Birthtimespec.Nsec),
		ok:      true,
	}
}
