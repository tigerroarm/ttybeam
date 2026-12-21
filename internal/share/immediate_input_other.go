//go:build !darwin && !linux

package share

import "io"

func enableImmediateInput(io.Reader) func() {
	return func() {}
}
