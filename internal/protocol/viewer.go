package protocol

const (
	ViewerIDEncodedBytes = 22
	MaxTrackedViewerIDs  = 4096
)

// ValidViewerID matches the relay's 16-byte random, unpadded base64url viewer
// identity. Empty, truncated, padded, and oversized values are rejected.
func ValidViewerID(viewerID string) bool {
	if len(viewerID) != ViewerIDEncodedBytes {
		return false
	}
	for index := 0; index < len(viewerID); index++ {
		character := viewerID[index]
		if (character >= 'A' && character <= 'Z') ||
			(character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			character == '-' ||
			character == '_' {
			continue
		}
		return false
	}
	return true
}

type viewerSequence struct {
	active  bool
	seen    bool
	lastSeq uint64
	retired bool
}

// ViewerSequenceTracker binds authenticated input sequences to viewer
// connections announced by the relay. A departed identity remains a permanent
// tombstone in this host session, so a replayed peer join cannot resurrect its
// old sequence state. It is intended to be used from the host's serial relay
// read loop.
type ViewerSequenceTracker struct {
	entries map[string]*viewerSequence
	active  int
}

func NewViewerSequenceTracker() *ViewerSequenceTracker {
	return &ViewerSequenceTracker{entries: make(map[string]*viewerSequence)}
}

// Join records a newly announced viewer. It returns false for invalid or
// previously seen ids. The latter intentionally ignores duplicate and retired
// peer events.
func (tracker *ViewerSequenceTracker) Join(viewerID string) bool {
	if !ValidViewerID(viewerID) || tracker == nil {
		return false
	}
	if tracker.entries == nil {
		tracker.entries = make(map[string]*viewerSequence)
	}
	if _, exists := tracker.entries[viewerID]; exists {
		return false
	}
	if len(tracker.entries) >= MaxTrackedViewerIDs {
		return false
	}
	tracker.entries[viewerID] = &viewerSequence{active: true}
	tracker.active++
	return true
}

func (tracker *ViewerSequenceTracker) Leave(viewerID string) bool {
	if tracker == nil {
		return false
	}
	entry := tracker.entries[viewerID]
	if entry == nil || !entry.active {
		return false
	}
	entry.active = false
	entry.retired = true
	tracker.active--
	return true
}

// Accept returns true only for a strictly increasing authenticated sequence
// from a currently joined viewer. Sequence zero is accepted exactly once per
// relay-assigned viewer id.
func (tracker *ViewerSequenceTracker) Accept(viewerID string, seq uint64) bool {
	if tracker == nil {
		return false
	}
	entry := tracker.entries[viewerID]
	if entry == nil || !entry.active {
		return false
	}
	if entry.seen && seq <= entry.lastSeq {
		return false
	}
	entry.seen = true
	entry.lastSeq = seq
	return true
}

func (tracker *ViewerSequenceTracker) IsActive(viewerID string) bool {
	if tracker == nil {
		return false
	}
	entry := tracker.entries[viewerID]
	return entry != nil && entry.active
}

func (tracker *ViewerSequenceTracker) ActiveCount() int {
	if tracker == nil {
		return 0
	}
	return tracker.active
}
