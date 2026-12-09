package share

import (
	"io"
	"testing"
)

func TestStreamBackendDrainsQueuedOutput(t *testing.T) {
	t.Parallel()

	backend := newStreamBackend(nil, nil, nil, nil)
	if !backend.Push([]byte("first")) {
		t.Fatal("Push rejected the first chunk")
	}
	if !backend.Push([]byte("second")) {
		t.Fatal("Push rejected the second chunk")
	}
	backend.Finish(0)

	buffer := make([]byte, 64)
	var output []byte
	for {
		n, err := backend.Read(buffer)
		output = append(output, buffer[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
	}
	if string(output) != "firstsecond" {
		t.Fatalf("output = %q", output)
	}
}

func TestStreamBackendWriteAndTerminate(t *testing.T) {
	t.Parallel()

	var written []byte
	terminated := false
	backend := newStreamBackend(
		func(data []byte) error {
			written = append(written, data...)
			return nil
		},
		nil,
		func() error {
			terminated = true
			return nil
		},
		nil,
	)
	if _, err := backend.Write([]byte("ls\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if string(written) != "ls\n" {
		t.Fatalf("written = %q", written)
	}
	if err := backend.Terminate(); err != nil {
		t.Fatalf("Terminate: %v", err)
	}
	if !terminated {
		t.Fatal("Terminate callback was not called")
	}
	if code := backend.Wait(); code != 130 {
		t.Fatalf("exit code = %d", code)
	}
}
