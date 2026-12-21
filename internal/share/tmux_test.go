package share

import "testing"

func TestParseTmuxPanes(t *testing.T) {
	panes, err := parseTmuxPanes("%1\t@3\t80\t24\t0\tbash\tshell\tname\n%2\t@3\t40\t24\t1\tzsh\tbuild\n")
	if err != nil {
		t.Fatalf("parseTmuxPanes: %v", err)
	}
	if len(panes) != 2 {
		t.Fatalf("pane count = %d", len(panes))
	}
	if panes[0].id != "%1" || panes[0].window != "@3" || panes[0].cols != 80 || panes[0].piped || panes[0].title != "shell\tname" {
		t.Fatalf("first pane = %+v", panes[0])
	}
	if !panes[1].piped || panes[1].command != "zsh" || panes[1].title != "build" {
		t.Fatalf("second pane = %+v", panes[1])
	}
}

func TestValidTmuxPaneID(t *testing.T) {
	if !validTmuxPaneID("%12") || validTmuxPaneID("12") || validTmuxPaneID("%") || validTmuxPaneID("%1a") {
		t.Fatal("pane id validation rejected a real id or accepted a bad id")
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote("/tmp/a'b"); got != `'/tmp/a'"'"'b'` {
		t.Fatalf("quoted = %s", got)
	}
}
