//go:build linux

package share

import "golang.org/x/sys/unix"

const (
	ioctlRead  = unix.TCGETS
	ioctlWrite = unix.TCSETS
)
