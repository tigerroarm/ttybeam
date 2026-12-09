package share

import (
	"errors"
	"io"
	"sync"
	"syscall"

	"github.com/tigerroarm/ttybeam/internal/pty"
)

type sessionBackend interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Resize(cols, rows int) error
	Wait() int
	Close() error
	Terminate() error
}

type ptyBackend struct {
	session *pty.Session
}

func (b *ptyBackend) Read(p []byte) (int, error) {
	return b.session.Read(p)
}

func (b *ptyBackend) Write(p []byte) (int, error) {
	return b.session.Write(p)
}

func (b *ptyBackend) Resize(cols, rows int) error {
	return b.session.Resize(pty.SizeFromInts(cols, rows))
}

func (b *ptyBackend) Wait() int {
	return b.session.Wait()
}

func (b *ptyBackend) Close() error {
	return b.session.Close()
}

func (b *ptyBackend) Terminate() error {
	_ = b.session.Signal(syscall.SIGHUP)
	return b.session.Kill()
}

type streamBackend struct {
	chunks    chan []byte
	done      chan struct{}
	closeOnce sync.Once

	currentMu sync.Mutex
	current   []byte
	exitCode  int

	writeFn    func([]byte) error
	resizeFn   func(cols, rows int) error
	terminate  func() error
	closeLocal func() error
}

func newStreamBackend(
	writeFn func([]byte) error,
	resizeFn func(cols, rows int) error,
	terminate func() error,
	closeLocal func() error,
) *streamBackend {
	return &streamBackend{
		chunks:     make(chan []byte, 128),
		done:       make(chan struct{}),
		writeFn:    writeFn,
		resizeFn:   resizeFn,
		terminate:  terminate,
		closeLocal: closeLocal,
	}
}

// Push queues a chunk from an external terminal source. It never blocks Wave's
// RPC reader; a stalled viewer causes old output to be dropped instead.
func (b *streamBackend) Push(chunk []byte) bool {
	if len(chunk) == 0 {
		return true
	}
	copied := append([]byte(nil), chunk...)
	select {
	case <-b.done:
		return false
	case b.chunks <- copied:
		return true
	default:
		return false
	}
}

func (b *streamBackend) Finish(code int) {
	b.closeOnce.Do(func() {
		b.currentMu.Lock()
		b.exitCode = code
		b.currentMu.Unlock()
		close(b.done)
	})
}

func (b *streamBackend) Read(p []byte) (int, error) {
	for {
		b.currentMu.Lock()
		if len(b.current) > 0 {
			n := copy(p, b.current)
			b.current = b.current[n:]
			b.currentMu.Unlock()
			return n, nil
		}
		b.currentMu.Unlock()

		select {
		case chunk := <-b.chunks:
			b.currentMu.Lock()
			b.current = chunk
			b.currentMu.Unlock()
		case <-b.done:
			select {
			case chunk := <-b.chunks:
				b.currentMu.Lock()
				b.current = chunk
				b.currentMu.Unlock()
			default:
				return 0, io.EOF
			}
		}
	}
}

func (b *streamBackend) Write(p []byte) (int, error) {
	if b.writeFn == nil {
		return 0, errors.New("external terminal is read-only")
	}
	if err := b.writeFn(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (b *streamBackend) Resize(cols, rows int) error {
	if b.resizeFn == nil {
		return nil
	}
	return b.resizeFn(cols, rows)
}

func (b *streamBackend) Wait() int {
	<-b.done
	b.currentMu.Lock()
	defer b.currentMu.Unlock()
	return b.exitCode
}

func (b *streamBackend) Close() error {
	b.Finish(0)
	if b.closeLocal == nil {
		return nil
	}
	return b.closeLocal()
}

func (b *streamBackend) Terminate() error {
	if b.terminate == nil {
		return nil
	}
	err := b.terminate()
	b.Finish(130)
	return err
}
