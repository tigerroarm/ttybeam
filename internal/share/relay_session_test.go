package share

import (
	"errors"
	"net"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
)

func TestEnqueueMessageBackpressure(t *testing.T) {
	t.Parallel()

	session := newHostSession(Config{}, protocol.Material{}, nil)
	session.enqueueWait = 20 * time.Millisecond
	for index := 0; index < outboundQueueCapacity; index++ {
		if err := session.enqueueMessage(websocket.BinaryMessage, []byte{1}); err != nil {
			t.Fatalf("enqueue %d: %v", index, err)
		}
	}
	if err := session.enqueueMessage(websocket.BinaryMessage, []byte{1}); !errors.Is(err, errOutboundBackpressure) {
		t.Fatalf("full queue error = %v, want %v", err, errOutboundBackpressure)
	}
}

func TestEnqueueMessageAfterClose(t *testing.T) {
	t.Parallel()

	session := newHostSession(Config{}, protocol.Material{}, nil)
	session.close()
	if err := session.enqueueMessage(websocket.BinaryMessage, []byte{1}); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("closed queue error = %v, want %v", err, net.ErrClosed)
	}
}

func TestClampDimension(t *testing.T) {
	t.Parallel()

	if got := clampDimension(0, 20, 320, 100); got != 100 {
		t.Fatalf("zero dimension = %d", got)
	}
	if got := clampDimension(120, 20, 320, 100); got != 120 {
		t.Fatalf("valid dimension = %d", got)
	}
	if got := clampDimension(999, 20, 320, 100); got != 100 {
		t.Fatalf("oversized dimension = %d", got)
	}
}

func TestAddInitialSession(t *testing.T) {
	t.Parallel()

	codec, err := wire.NewCodec("out", "in", "room")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	host := newHostSession(Config{}, protocol.Material{}, codec)
	session, err := newWorkspaceSession("shell", nil, 120, 32, true)
	if err != nil {
		t.Fatalf("newWorkspaceSession: %v", err)
	}
	if err := host.addInitialSession(session); err != nil {
		t.Fatalf("addInitialSession: %v", err)
	}
	if got := host.initialSessionID(); got != session.id {
		t.Fatalf("initial session = %q, want %q", got, session.id)
	}
}

func TestAbortConnectKeepsWorkspaceSessions(t *testing.T) {
	t.Parallel()

	session, err := newWorkspaceSession("shell", nil, 120, 32, true)
	if err != nil {
		t.Fatalf("newWorkspaceSession: %v", err)
	}
	host := newHostSession(Config{}, protocol.Material{}, nil)
	if err := host.addInitialSession(session); err != nil {
		t.Fatalf("addInitialSession: %v", err)
	}
	host.abortConnect()
	host.resetAfterFailedConnect()
	if host.initialSessionID() != session.id {
		t.Fatal("failed relay handshake cleared the workspace session")
	}
}

func TestWriteSessionInputRequiresKnownSession(t *testing.T) {
	t.Parallel()

	var got []byte
	backend := newStreamBackend(func(data []byte) error {
		got = append(got, data...)
		return nil
	}, nil, nil, nil)
	session, err := newWorkspaceSession("shell", nil, 120, 32, true)
	if err != nil {
		t.Fatalf("newWorkspaceSession: %v", err)
	}
	session.backend = backend

	host := newHostSession(Config{}, protocol.Material{}, nil)
	if err := host.addInitialSession(session); err != nil {
		t.Fatalf("addInitialSession: %v", err)
	}
	host.writeSessionInput("unknown-session", []byte("x"))
	if len(got) != 0 {
		t.Fatalf("unknown session wrote input: %q", got)
	}
	host.writeSessionInput(session.id, []byte("ok"))
	if string(got) != "ok" {
		t.Fatalf("known session wrote %q", got)
	}
}

func TestHostResizeLeavesViewerCreatedSessionSize(t *testing.T) {
	t.Parallel()

	var initialSize, createdSize [2]int
	initialBackend := newStreamBackend(func([]byte) error { return nil }, func(cols, rows int) error {
		initialSize = [2]int{cols, rows}
		return nil
	}, nil, nil)
	createdBackend := newStreamBackend(func([]byte) error { return nil }, func(cols, rows int) error {
		createdSize = [2]int{cols, rows}
		return nil
	}, nil, nil)

	initial, err := newWorkspaceSession("shell", nil, 120, 32, true)
	if err != nil {
		t.Fatalf("initial session: %v", err)
	}
	initial.backend = initialBackend
	created, err := newExternalWorkspaceSession("phone", createdBackend, 46, 28, true, "pty")
	if err != nil {
		t.Fatalf("created session: %v", err)
	}

	host := newHostSession(Config{}, protocol.Material{}, nil)
	if err := host.addInitialSession(initial); err != nil {
		t.Fatalf("addInitialSession: %v", err)
	}
	if err := host.addSession(created); err != nil {
		t.Fatalf("addSession: %v", err)
	}
	if err := host.resizeLocalSessions(100, 30); err != nil {
		t.Fatalf("resizeLocalSessions: %v", err)
	}
	if initial.cols != 100 || initial.rows != 30 || initialSize != [2]int{100, 30} {
		t.Fatalf("initial session = %dx%d backend %v", initial.cols, initial.rows, initialSize)
	}
	if created.cols != 46 || created.rows != 28 || createdSize != [2]int{} {
		t.Fatalf("viewer-created session = %dx%d backend %v", created.cols, created.rows, createdSize)
	}
}

func TestCreateRemoteSessionTitleFollowsLocale(t *testing.T) {
	t.Setenv("TTYBEAM_LANG", "zh_CN.UTF-8")
	t.Setenv("SHELL", "/bin/sh")

	codec, err := wire.NewCodec("out", "in", "room")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	host := newHostSession(Config{}, protocol.Material{}, codec)
	t.Cleanup(host.close)

	host.createRemoteSession(80, 24)

	host.streamMu.Lock()
	defer host.streamMu.Unlock()
	if len(host.order) != 1 {
		t.Fatalf("session count = %d, want 1", len(host.order))
	}
	session := host.sessions[host.order[0]]
	if session == nil {
		t.Fatal("created session is missing")
	}
	if session.title != "终端 2" {
		t.Fatalf("title = %q, want %q", session.title, "终端 2")
	}
}

func TestNewSessionUsesConfiguredShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")

	command := (Config{NewSessionCommand: []string{"zsh"}}).commandForNewSession()
	if len(command) != 1 || command[0] != "zsh" {
		t.Fatalf("configured shell = %v", command)
	}

	command = (Config{}).commandForNewSession()
	if len(command) != 1 || command[0] != "/bin/sh" {
		t.Fatalf("default shell = %v", command)
	}
}

func TestCreateRemoteSessionRunsConfiguredCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test helper uses a POSIX shell")
	}

	dir := t.TempDir()
	marker := dir + "/started"
	script := dir + "/shell"
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf started > \"$TTYBEAM_TEST_MARKER\"\nsleep 1\n"), 0o700); err != nil {
		t.Fatalf("write helper: %v", err)
	}
	t.Setenv("TTYBEAM_TEST_MARKER", marker)

	codec, err := wire.NewCodec("out", "in", "room")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	host := newHostSession(Config{NewSessionCommand: []string{script}}, protocol.Material{}, codec)
	t.Cleanup(host.close)

	host.createRemoteSession(80, 24)

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("configured command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExternalSessionCreationReservesWorkspace(t *testing.T) {
	t.Parallel()
	for _, success := range []bool{false, true} {
		name := "failure releases idle"
		if success {
			name = "success keeps workspace alive"
		}
		t.Run(name, func(t *testing.T) {
			h := newHostSession(Config{}, protocol.Material{}, nil)
			h.noteInitialGone()
			<-h.WorkspaceIdle()
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			errs := make(chan error, 1)
			h.setCreateSessionCallback(func(cols, rows int) {
				close(started)
				<-release
				if success {
					errs <- h.addSession(&workspaceSession{id: "external"})
				}
			})
			go func() { defer close(done); h.handleRemoteControl("create", "", 120, 32) }()
			<-started
			claimed := h.claimIdleShutdown()
			close(release)
			<-done
			if claimed {
				t.Fatal("workspace claimed shutdown during external creation")
			}
			if success {
				if err := <-errs; err != nil {
					t.Fatalf("external session registration: %v", err)
				}
				if h.claimIdleShutdown() {
					t.Fatal("new terminal did not keep workspace alive")
				}
				select {
				case <-h.WorkspaceIdle():
					t.Fatal("unexpected idle event")
				default:
				}
			} else {
				select {
				case <-h.WorkspaceIdle():
				case <-time.After(time.Second):
					t.Fatal("idle was not signaled after failed create")
				}
				if !h.claimIdleShutdown() {
					t.Fatal("workspace could not claim idle after failed create")
				}
			}
		})
	}
}

func TestExternalCreateDoesNotStartAfterIdleShutdown(t *testing.T) {
	t.Parallel()
	h := newHostSession(Config{}, protocol.Material{}, nil)
	h.noteInitialGone()
	if !h.claimIdleShutdown() {
		t.Fatal("could not claim idle")
	}
	h.setCreateSessionCallback(func(int, int) { t.Fatal("external creation started after shutdown") })
	h.handleRemoteControl("create", "", 120, 32)
	if err := h.addSession(&workspaceSession{id: "late"}); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("late external registration = %v, want closed", err)
	}
}

func TestIdleShutdownDoesNotCloseLiveTransport(t *testing.T) {
	t.Parallel()
	h := newHostSession(Config{}, protocol.Material{}, nil)
	h.noteInitialGone()
	if !h.claimIdleShutdown() {
		t.Fatal("expected idle claim")
	}
	if h.closed.Load() {
		t.Fatal("idle claim closed writer before workspace end")
	}
	if !h.ending {
		t.Fatal("missing workspace end claim")
	}
}
func TestIdleShutdownDuringTransportReconnect(t *testing.T) {
	t.Parallel()
	h := newHostSession(Config{}, protocol.Material{}, nil)
	h.closed.Store(true)
	h.noteInitialGone()
	if !h.claimIdleShutdown() {
		t.Fatal("transport disconnect prevented workspace end")
	}
	h.resetAfterFailedConnect()
	if err := h.addSession(&workspaceSession{id: "late"}); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("transport reset lost ending state: %v", err)
	}
}
