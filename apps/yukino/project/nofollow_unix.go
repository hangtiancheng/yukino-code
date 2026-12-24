//go:build darwin || linux

package project

import "syscall"

const openNoFollow = syscall.O_NOFOLLOW | syscall.O_NONBLOCK
