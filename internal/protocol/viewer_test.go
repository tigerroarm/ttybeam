package protocol

import "testing"

const (
	trackedViewerA = "AAAAAAAAAAAAAAAAAAAAAA"
	trackedViewerB = "BBBBBBBBBBBBBBBBBBBBBB"
)

func TestViewerSequenceTrackerRejectsReplayAndOutOfOrder(t *testing.T) {
	tracker := NewViewerSequenceTracker()
	if !tracker.Join(trackedViewerA) {
		t.Fatal("viewer join was rejected")
	}
	if !tracker.Accept(trackedViewerA, 0) {
		t.Fatal("first input sequence was rejected")
	}
	if tracker.Accept(trackedViewerA, 0) {
		t.Fatal("replayed input sequence was accepted")
	}
	if !tracker.Accept(trackedViewerA, 5) {
		t.Fatal("gap sequence was rejected")
	}
	if tracker.Accept(trackedViewerA, 4) {
		t.Fatal("out-of-order sequence was accepted")
	}
	if !tracker.Accept(trackedViewerA, 6) {
		t.Fatal("next sequence was rejected")
	}
}

func TestViewerSequenceTrackerRejectsUnknownAndInvalidIDs(t *testing.T) {
	tracker := NewViewerSequenceTracker()
	if tracker.Accept(trackedViewerA, 0) {
		t.Fatal("unknown viewer was accepted")
	}
	for _, invalid := range []string{"", "short", trackedViewerA + "A", trackedViewerA + "=", "AAAAAAAAAAAAAAAAAAAAA/"} {
		if tracker.Join(invalid) {
			t.Fatalf("invalid viewer id %q was joined", invalid)
		}
		if tracker.Accept(invalid, 0) {
			t.Fatalf("invalid viewer id %q was accepted", invalid)
		}
	}
	if !tracker.Join(trackedViewerA) {
		t.Fatal("valid viewer join was rejected")
	}
	if tracker.Accept(trackedViewerB, 0) {
		t.Fatal("a different viewer used another viewer's sequence state")
	}
}

func TestViewerSequenceTrackerRetiresIdentity(t *testing.T) {
	tracker := NewViewerSequenceTracker()
	if !tracker.Join(trackedViewerA) || !tracker.Accept(trackedViewerA, 9) {
		t.Fatal("initial viewer setup failed")
	}
	if !tracker.Leave(trackedViewerA) {
		t.Fatal("viewer leave was rejected")
	}
	if tracker.Accept(trackedViewerA, 10) {
		t.Fatal("departed viewer input was accepted")
	}
	if tracker.Join(trackedViewerA) {
		t.Fatal("replayed peer join resurrected a departed viewer")
	}
	if tracker.Accept(trackedViewerA, 10) {
		t.Fatal("replayed join made old viewer active")
	}
	if tracker.ActiveCount() != 0 {
		t.Fatalf("active count = %d", tracker.ActiveCount())
	}
}

func TestViewerSequenceTrackerBoundsIdentityTable(t *testing.T) {
	tracker := NewViewerSequenceTracker()
	for index := 0; index < MaxTrackedViewerIDs; index++ {
		id := deterministicViewerID(index)
		if !tracker.Join(id) {
			t.Fatalf("join %d failed", index)
		}
	}
	if tracker.Join("zzzzzzzzzzzzzzzzzzzzzz") {
		t.Fatal("tracker exceeded its identity bound")
	}
}

func deterministicViewerID(index int) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	id := make([]byte, ViewerIDEncodedBytes)
	value := index
	for position := range id {
		id[position] = alphabet[value%len(alphabet)]
		value /= len(alphabet)
	}
	return string(id)
}
