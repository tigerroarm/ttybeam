//go:build darwin

package share

import "golang.org/x/sys/unix"

const (
	ioctlRead  = unix.TIOCGETA
	ioctlWrite = unix.TIOCSETA
)
