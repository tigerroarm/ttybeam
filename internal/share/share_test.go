package share

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestSplitLocalInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   []byte
		forward []byte
		stop    bool
		reprint bool
		cycle   bool
		extend  bool
	}{
		{name: "ordinary input", input: []byte("echo ok\r"), forward: []byte("echo ok\r")},
		{name: "ctrl bracket stops", input: []byte{0x1d}, forward: []byte{}, stop: true},
		{name: "bytes before stop are forwarded", input: []byte("echo ok\x1dignored"), forward: []byte("echo ok"), stop: true},
		{name: "ctrl caret reprints links", input: []byte{0x1e}, forward: []byte{}, reprint: true},
		{name: "bytes before reprint are forwarded", input: []byte("echo ok\x1e"), forward: []byte("echo ok"), reprint: true},
		{name: "bytes after reprint stay available", input: []byte("\x1eecho later"), forward: []byte{}, reprint: true},
		{name: "ctrl backslash cycles local view", input: []byte{0x1c}, forward: []byte{}, cycle: true},
		{name: "ctrl underscore extends the share", input: []byte{0x1f}, forward: []byte{}, extend: true},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			forward, stop, reprint, cycle, extend := splitLocalInput(test.input)
			if !bytes.Equal(forward, test.forward) {
				t.Fatalf("forward = %q, want %q", forward, test.forward)
			}
			if stop != test.stop {
				t.Fatalf("stop = %v, want %v", stop, test.stop)
			}
			if reprint != test.reprint {
				t.Fatalf("reprint = %v, want %v", reprint, test.reprint)
			}
			if cycle != test.cycle {
				t.Fatalf("cycle = %v, want %v", cycle, test.cycle)
			}
			if extend != test.extend {
				t.Fatalf("extend = %v, want %v", extend, test.extend)
			}
		})
	}
}

func TestNormalizeTruncatesFractionalTTL(t *testing.T) {
	t.Parallel()

	cfg := Config{TTL: 1500 * time.Millisecond, Name: "host"}
	if err := cfg.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if cfg.TTL != time.Second {
		t.Fatalf("ttl = %s, want 1s", cfg.TTL)
	}
}

func TestWorkspaceStaysOpenWhileAnotherTerminalLives(t *testing.T) {
	t.Parallel()

	host := &hostSession{
		sessions:      map[string]*workspaceSession{"live": {id: "live"}},
		workspaceIdle: make(chan struct{}, 1),
	}
	host.noteInitialGone()
	select {
	case <-host.WorkspaceIdle():
		t.Fatal("share ended while another terminal was still open")
	default:
	}

	host.streamMu.Lock()
	delete(host.sessions, "live")
	host.streamMu.Unlock()
	host.noteWorkspaceIdle()
	select {
	case <-host.WorkspaceIdle():
	default:
		t.Fatal("share stayed open after the last terminal exited")
	}

	host.creating = 1
	if host.claimIdleShutdown() {
		t.Fatal("share ended while a terminal was still being created")
	}
	host.creating = 0
	if !host.claimIdleShutdown() {
		t.Fatal("share did not end after the workspace became idle")
	}
}

func TestNormalizeRejectsLongHostName(t *testing.T) {
	t.Parallel()

	cfg := Config{TTL: time.Minute, Name: strings.Repeat("a", 129)}
	if err := cfg.Normalize(); err == nil {
		t.Fatal("expected long host name to fail")
	}
}

func TestHostResumeWindowMatchesRelayGrace(t *testing.T) {
	t.Parallel()
	if hostResumeWindow != 60*time.Second {
		t.Fatalf("host resume window = %s, want 60s", hostResumeWindow)
	}
}

func TestAttachShortcutsReprintExtendStop(t *testing.T) {
	t.Parallel()
	events := make(chan string, 4)
	stop := make(chan struct{}, 1)
	restore := watchAttachShortcuts(context.Background(), strings.NewReader("normal\x1e\x1f\x1d\x1e"), stop,
		func() { events <- "reprint" }, func() { events <- "extend" })
	defer restore()
	select {
	case <-stop:
	case <-time.After(time.Second):
		t.Fatal("stop shortcut was not received")
	}
	for _, want := range []string{"reprint", "extend"} {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("shortcut = %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("missing %s shortcut", want)
		}
	}
	select {
	case <-events:
		t.Fatal("processed a shortcut after stop")
	default:
	}
}

func TestAttachShortcutsIgnoreDisabledStop(t *testing.T) {
	t.Parallel()
	extended := make(chan struct{}, 1)
	restore := watchAttachShortcuts(context.Background(), strings.NewReader("\x1d\x1f"), nil, nil, func() { extended <- struct{}{} })
	defer restore()
	select {
	case <-extended:
	case <-time.After(time.Second):
		t.Fatal("disabled stop swallowed an enabled extend shortcut")
	}
}

func TestIdleSignalDoesNotCloseNewlyOpenedTerminal(t *testing.T) {
	t.Parallel()
	host := &hostSession{
		sessions:      map[string]*workspaceSession{},
		workspaceIdle: make(chan struct{}, 1),
	}
	host.noteInitialGone()
	<-host.WorkspaceIdle()
	host.streamMu.Lock()
	host.sessions["new"] = &workspaceSession{id: "new"}
	host.streamMu.Unlock()
	if host.claimIdleShutdown() {
		t.Fatal("stale idle signal closed a newly opened terminal")
	}
	if host.closed.Load() {
		t.Fatal("stale idle signal marked workspace closed")
	}
}
