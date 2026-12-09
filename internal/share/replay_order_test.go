package share

import (
	"bytes"
	"encoding/json"
	"testing"

	wire "github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
)

func makeReplayFixture(t *testing.T, name string, bytesCount int, initial bool) *workspaceSession {
	t.Helper()
	session, err := newWorkspaceSession(name, nil, 80, 24, initial)
	if err != nil {
		t.Fatal(err)
	}
	session.ring.Write(bytes.Repeat([]byte{'x'}, bytesCount))
	return session
}

func TestShortReplayJumpsAheadWithoutChangingWorkspaceOrder(t *testing.T) {
	t.Parallel()
	const viewerID = "AAAAAAAAAAAAAAAAAAAAAA"
	codec, err := wire.NewCodec("out", "in", "room")
	if err != nil {
		t.Fatal(err)
	}
	host := newHostSession(Config{}, protocol.Material{}, codec)
	bulk := makeReplayFixture(t, "first", 5*protocol.SnapshotChunkBytes+1, true)
	short := makeReplayFixture(t, "second", 8000, false)
	if err := host.addInitialSession(bulk); err != nil {
		t.Fatal(err)
	}
	if err := host.addSession(short); err != nil {
		t.Fatal(err)
	}
	if err := host.sendWorkspaceLocked(viewerID); err != nil {
		t.Fatal(err)
	}

	type frame struct {
		T        string                 `json:"t"`
		SID      string                 `json:"sid"`
		Seq      int                    `json:"seq"`
		Last     bool                   `json:"last"`
		Sessions []protocol.SessionInfo `json:"sessions"`
	}
	var messages []frame
	for len(host.outbound) > 0 {
		id, seq, plaintext, err := codec.OpenDirectedOutput((<-host.outbound).payload)
		if err != nil || id != viewerID || seq != uint64(len(messages)) {
			t.Fatalf("invalid directed frame: target=%q seq=%d err=%v", id, seq, err)
		}
		var message frame
		if err := json.Unmarshal(plaintext, &message); err != nil {
			t.Fatal(err)
		}
		messages = append(messages, message)
	}
	if len(messages) != 10 {
		t.Fatalf("got %d frames, want 10", len(messages))
	}
	ws := messages[0]
	if ws.T != "workspace" || len(ws.Sessions) != 2 || ws.Sessions[0].ID != bulk.id || ws.Sessions[1].ID != short.id {
		t.Fatalf("workspace did not retain main tab order: %+v", ws)
	}
	if messages[1].T != "meta" || messages[1].SID != short.id || messages[2].T != "snapshot" ||
		messages[2].SID != short.id || !messages[2].Last || messages[2].Seq != 0 {
		t.Fatal("a small terminal must replay, in order, before the bulk terminal")
	}
	if messages[3].T != "meta" || messages[3].SID != bulk.id {
		t.Fatal("missing bulk-terminal metadata")
	}
	for i, msg := range messages[4:] {
		if msg.T != "snapshot" || msg.SID != bulk.id || msg.Seq != i || msg.Last != (i == 5) {
			t.Fatalf("bulk snapshot %d out of order: %+v", i, msg)
		}
	}
}

func TestShortReplayPriorityIsByteBounded(t *testing.T) {
	t.Parallel()
	const kb = 1024
	prefix := makeReplayFixture(t, "prefix", 4*kb, true)
	bulk := makeReplayFixture(t, "bulk", 150*kb, false)
	first := makeReplayFixture(t, "first", 16*kb, false)
	second := makeReplayFixture(t, "second", 12*kb, false)
	third := makeReplayFixture(t, "third", 8*kb, false)
	in := []*workspaceSession{prefix, bulk, first, second, third}
	want := []*workspaceSession{prefix, first, third, bulk, second}
	got := prioritizeShortReplays(in)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("wrong replay order at index %d", i)
		}
	}
	if in[1] != bulk {
		t.Fatal("priority selection changed the input order")
	}
}
