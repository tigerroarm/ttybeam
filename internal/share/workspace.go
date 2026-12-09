package share

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/pty"
)

const (
	maxWorkspaceSessions   = 24
	workspaceSessionIDSize = 8
)

type workspaceSession struct {
	id       string
	title    string
	backend  sessionBackend
	ring     *protocol.Ring
	cols     int
	rows     int
	initial  bool
	closable bool
	kind     string
	closed   bool
}

func newWorkspaceSession(title string, terminal *pty.Session, cols, rows int, initial bool) (*workspaceSession, error) {
	var backend sessionBackend
	if terminal != nil {
		backend = &ptyBackend{session: terminal}
	}
	return newSessionWithBackend(title, backend, cols, rows, initial, !initial, "pty")
}

func newExternalWorkspaceSession(
	title string,
	backend sessionBackend,
	cols, rows int,
	closable bool,
	kind string,
) (*workspaceSession, error) {
	return newSessionWithBackend(title, backend, cols, rows, false, closable, kind)
}

func newSessionWithBackend(
	title string,
	backend sessionBackend,
	cols, rows int,
	initial bool,
	closable bool,
	kind string,
) (*workspaceSession, error) {
	id, err := randomWorkspaceSessionID()
	if err != nil {
		return nil, err
	}
	if title == "" {
		title = "terminal"
	}
	return &workspaceSession{
		id:       id,
		title:    title,
		backend:  backend,
		ring:     protocol.NewRing(protocol.RingCapacity),
		cols:     cols,
		rows:     rows,
		initial:  initial,
		closable: closable,
		kind:     kind,
	}, nil
}

func (s *workspaceSession) info() protocol.SessionInfo {
	return protocol.SessionInfo{
		ID:       s.id,
		Title:    s.title,
		Cols:     s.cols,
		Rows:     s.rows,
		Closable: s.closable,
		Kind:     s.kind,
	}
}

func randomWorkspaceSessionID() (string, error) {
	raw := make([]byte, workspaceSessionIDSize)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
