package share

import "testing"

func TestWorkspaceSessionClosePolicy(t *testing.T) {
	t.Parallel()

	initial, err := newWorkspaceSession("initial", nil, 100, 32, true)
	if err != nil {
		t.Fatalf("new initial session: %v", err)
	}
	if initial.closable {
		t.Fatal("initial session must stay under host control")
	}

	remote, err := newWorkspaceSession("remote", nil, 100, 32, false)
	if err != nil {
		t.Fatalf("new remote session: %v", err)
	}
	if !remote.closable {
		t.Fatal("remote-created PTY session must be closable")
	}

	existingWave, err := newExternalWorkspaceSession("existing wave", &streamBackend{}, 100, 32, false, "wave")
	if err != nil {
		t.Fatalf("new wave session: %v", err)
	}
	if existingWave.closable {
		t.Fatal("existing Wave pane must not be closable from the viewer")
	}
	if existingWave.info().Kind != "wave" {
		t.Fatalf("kind = %q", existingWave.info().Kind)
	}
}
