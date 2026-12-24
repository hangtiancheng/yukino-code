//go:build !darwin && !linux

package session

import "os"

const enforceOwner = false

const noFollowFlag = 0

func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY, 0)
}

type statDetails struct {
	dev, ino, nlink           uint64
	uid                       uint32
	mtimeNs, ctimeNs, birthNs int64
	ok                        bool
}

func detailsOf(info os.FileInfo) statDetails {
	return statDetails{nlink: 1, mtimeNs: info.ModTime().UnixNano(), ok: true}
}
