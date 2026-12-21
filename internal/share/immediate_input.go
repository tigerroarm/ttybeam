//go:build darwin || linux

package share

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// enableImmediateInput lets a shortcut arrive without waiting for Enter.
// ISIG stays on so Ctrl-C still stops an attach session.
func enableImmediateInput(input io.Reader) func() {
	file, ok := input.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return func() {}
	}
	fd := int(file.Fd())
	old, err := unix.IoctlGetTermios(fd, ioctlRead)
	if err != nil {
		return func() {}
	}
	next := *old
	next.Lflag &^= unix.ICANON | unix.ECHO
	if err := unix.IoctlSetTermios(fd, ioctlWrite, &next); err != nil {
		return func() {}
	}
	return func() {
		_ = unix.IoctlSetTermios(fd, ioctlWrite, old)
	}
}
