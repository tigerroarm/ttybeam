package share

import (
	"bytes"
	"testing"
)

func TestSplitLocalInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   []byte
		forward []byte
		stop    bool
	}{
		{name: "ordinary input", input: []byte("echo ok\r"), forward: []byte("echo ok\r")},
		{name: "ctrl bracket stops", input: []byte{0x1d}, forward: []byte{}, stop: true},
		{name: "bytes before stop are forwarded", input: []byte("echo ok\x1dignored"), forward: []byte("echo ok"), stop: true},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			forward, stop := splitLocalInput(test.input)
			if !bytes.Equal(forward, test.forward) {
				t.Fatalf("forward = %q, want %q", forward, test.forward)
			}
			if stop != test.stop {
				t.Fatalf("stop = %v, want %v", stop, test.stop)
			}
		})
	}
}
