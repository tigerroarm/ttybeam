package protocol

import "sync"

const RingCapacity = 2 * 1024 * 1024

// Ring stores the most recent PTY bytes. It is safe for concurrent snapshotting
// while the host is writing terminal output.
type Ring struct {
	mu    sync.Mutex
	buf   []byte
	start int
	size  int
}

func NewRing(capacity int) *Ring {
	if capacity <= 0 {
		capacity = RingCapacity
	}
	return &Ring{buf: make([]byte, capacity)}
}

func (r *Ring) Write(p []byte) {
	if len(p) == 0 {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	capacity := len(r.buf)
	if len(p) >= capacity {
		copy(r.buf, p[len(p)-capacity:])
		r.start = 0
		r.size = capacity
		return
	}

	if r.size+len(p) <= capacity {
		end := (r.start + r.size) % capacity
		written := copy(r.buf[end:], p)
		copy(r.buf, p[written:])
		r.size += len(p)
		return
	}

	overflow := r.size + len(p) - capacity
	oldEnd := (r.start + r.size) % capacity
	written := copy(r.buf[oldEnd:], p)
	copy(r.buf, p[written:])
	r.start = (r.start + overflow) % capacity
	r.size = capacity
}

func (r *Ring) Snapshot() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.size == 0 {
		return nil
	}
	out := make([]byte, r.size)
	copied := copy(out, r.buf[r.start:min(r.start+r.size, len(r.buf))])
	copy(out[copied:], r.buf[:r.size-copied])
	return out
}

func (r *Ring) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.size
}
